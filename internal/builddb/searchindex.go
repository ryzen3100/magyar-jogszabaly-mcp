package builddb

import (
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/fts"
)

// Weights of the ranking prior: how likely a provision is to answer a
// question, whatever the question is. bm25 scores are on the same scale, so
// changing these needs a run of tools/search-eval.
const (
	priorAct      = 3.0  // acts
	priorDecree   = 1.5  // decrees
	priorNoise    = -3.0 // decisions, instructions, notices, corrections
	priorAnnex    = -3.0 // annex tables repeat words without regulating them
	priorNotYet   = -2.0 // not in force yet
	priorCitation = 1.0  // per e-fold of citing documents
)

// indexBatch is how many provisions are read and stemmed at a time.
const indexBatch = 4000

// currentLaw reports whether documents with this status are in the stemmed
// index. The importer marks laws in force that have a pending change, or no
// listed version, as "amended".
func currentLaw(status string) bool { return status != "repealed" }

type lawInfo struct {
	rowid int64
	title string // title and short name, stemmed
	prior float64
}

// buildSearchIndex fills provisions_stem_fts and provision_rank from the
// loaded documents. citedBy maps a lawKey to the number of documents citing it.
func buildSearchIndex(db *sql.DB, citedBy map[string]int) error {
	laws, err := loadLawInfo(db, citedBy)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin search index transaction: %w", err)
	}
	defer tx.Rollback() // no-op once committed
	insertText, err := tx.Prepare(`INSERT INTO provisions_stem_fts (rowid, law, chapter, heading, content) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare stemmed text insert: %w", err)
	}
	insertRank, err := tx.Prepare(`INSERT INTO provision_rank (provision_id, law, prior) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare rank insert: %w", err)
	}

	stemmers := make([]*fts.Stemmer, max(runtime.GOMAXPROCS(0), 1))
	for i := range stemmers {
		stemmers[i] = fts.NewStemmer()
	}
	for last := int64(0); ; {
		batch, err := readProvisions(tx, last)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		last = batch[len(batch)-1].id

		var wg sync.WaitGroup
		for worker, stemmer := range stemmers {
			wg.Go(func() {
				for i := worker; i < len(batch); i += len(stemmers) {
					p := &batch[i]
					if _, ok := laws[p.documentID]; ok {
						p.chapter, p.heading = stemmer.Text(p.chapter), stemmer.Text(p.heading)
						p.content = stemmer.Text(p.content)
					}
				}
			})
		}
		wg.Wait()

		for _, p := range batch {
			law, ok := laws[p.documentID]
			if !ok {
				continue
			}
			if _, err := insertText.Exec(p.id, law.title, p.chapter, p.heading, p.content); err != nil {
				return fmt.Errorf("index provision %d: %w", p.id, err)
			}
			prior := law.prior
			if strings.HasSuffix(p.ref, "mellklet") {
				prior += priorAnnex
			}
			if _, err := insertRank.Exec(p.id, law.rowid, prior); err != nil {
				return fmt.Errorf("rank provision %d: %w", p.id, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit search index: %w", err)
	}
	if _, err := db.Exec(`INSERT INTO provisions_stem_fts (provisions_stem_fts) VALUES ('optimize')`); err != nil {
		return fmt.Errorf("optimize search index: %w", err)
	}
	return nil
}

type provisionText struct {
	id                                         int64
	documentID, ref, chapter, heading, content string
}

func readProvisions(tx *sql.Tx, after int64) ([]provisionText, error) {
	rows, err := tx.Query(`SELECT id, document_id, provision_ref, coalesce(chapter, ''),
		coalesce(heading, ''), content
		FROM legal_provisions WHERE id > ? ORDER BY id LIMIT ?`, after, indexBatch)
	if err != nil {
		return nil, fmt.Errorf("read provisions: %w", err)
	}
	defer rows.Close()
	batch := make([]provisionText, 0, indexBatch)
	for rows.Next() {
		var p provisionText
		if err := rows.Scan(&p.id, &p.documentID, &p.ref, &p.chapter, &p.heading, &p.content); err != nil {
			return nil, fmt.Errorf("scan provision: %w", err)
		}
		batch = append(batch, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read provisions: %w", err)
	}
	return batch, nil
}

// loadLawInfo returns the documents that belong in the stemmed index.
func loadLawInfo(db *sql.DB, citedBy map[string]int) (map[string]lawInfo, error) {
	rows, err := db.Query(`SELECT rowid, id, title, coalesce(short_name, ''), status FROM legal_documents`)
	if err != nil {
		return nil, fmt.Errorf("read documents: %w", err)
	}
	defer rows.Close()
	stemmer := fts.NewStemmer()
	laws := map[string]lawInfo{}
	for rows.Next() {
		var rowid int64
		var id, title, shortName, status string
		if err := rows.Scan(&rowid, &id, &title, &shortName, &status); err != nil {
			return nil, fmt.Errorf("scan document: %w", err)
		}
		if !currentLaw(status) {
			continue
		}
		laws[id] = lawInfo{
			rowid: rowid,
			title: stemmer.Text(title + " " + shortName),
			prior: lawPrior(title, status, citedBy[lawKey(title)]),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read documents: %w", err)
	}
	return laws, nil
}

func lawPrior(title, status string, citations int) float64 {
	prior := priorCitation * math.Log1p(float64(citations))
	lower := strings.ToLower(title)
	switch {
	case isNoiseTitle(lower):
		prior += priorNoise
	case actKeyRe.MatchString(title):
		prior += priorAct
	case strings.Contains(lower, "rendelet"):
		prior += priorDecree
	}
	if status == "not_yet_in_force" {
		prior += priorNotYet
	}
	return prior
}

// isNoiseTitle reports whether a lowercase title names a document type that
// rarely answers a question about the law.
func isNoiseTitle(lower string) bool {
	for _, kind := range []string{"utasítás", "határozat", "közlemény", "helyesbítés"} {
		if strings.Contains(lower, kind) {
			return true
		}
	}
	return false
}

var (
	// actKeyRe matches the start of "2012. évi I. törvény" and "2012. évi I. tv."
	actKeyRe = regexp.MustCompile(`^(\d{4})\. évi ([IVXLCDM]+)\. (?:törv|tv)`)
	// decreeKeyRe matches the start of "210/2009. (IX. 29.) Korm. rendelet".
	decreeKeyRe = regexp.MustCompile(`^(\d{1,3}/\d{4})\. \([IVX]+\. ?\d+\.\) (\p{Lu}[\p{L}\d–-]*)`)
)

// lawKey returns the citation at the start of text in a form that is equal
// for all its spellings, or "".
func lawKey(text string) string {
	if m := actKeyRe.FindStringSubmatch(text); m != nil {
		return m[1] + " " + m[2]
	}
	if m := decreeKeyRe.FindStringSubmatch(text); m != nil {
		return m[1] + " " + m[2]
	}
	return ""
}

// collectCitations adds the lawKey of every law cited in text to keys. It
// looks for the fixed part of a citation first: a regexp over the whole
// corpus would take minutes.
func collectCitations(text string, keys map[string]bool) {
	add := func(start int) {
		if start >= 0 {
			if key := lawKey(text[start:min(start+80, len(text))]); key != "" {
				keys[key] = true
			}
		}
	}
	for pos := 0; ; {
		i := strings.Index(text[pos:], ". évi ")
		if i < 0 {
			break
		}
		add(pos + i - 4)
		pos += i + 1
	}
	for pos := 0; ; {
		i := strings.Index(text[pos:], ". (")
		if i < 0 {
			break
		}
		end := pos + i
		start := end
		for start > 0 && (text[start-1] == '/' || text[start-1] >= '0' && text[start-1] <= '9') {
			start--
		}
		if start < end {
			add(start)
		}
		pos = end + 1
	}
}
