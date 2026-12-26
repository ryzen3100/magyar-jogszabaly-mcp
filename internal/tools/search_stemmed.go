// Search over the stemmed index: one ranked query instead of the exact
// index's fallback tiers.

package tools

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/fts"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store"
)

const (
	// stemmedPoolLimit is how many provisions are kept for
	// re-ranking by law.
	stemmedPoolLimit = 500

	// maxMatchedRows bounds the provisions one query scores, and so its time.
	// Terms are added rarest first until their document counts add up to it;
	// what is left out ("nap", "év") hardly tells provisions apart.
	maxMatchedRows = 70_000

	// minTerms is how many terms are used even above maxMatchedRows.
	minTerms = 2

	// formWeight is the weight of the other forms of a word.
	formWeight = 0.9

	// otherTermsShare is how much the terms for the same word count besides the
	// best matching one.
	otherTermsShare = 0.3

	// termQueries is how many terms of one search are looked up at a time.
	termQueries = 3

	// lawWeight is the weight of a provision's law in its score: the mean of
	// the law's lawTop best provisions. A law that answers the question tends
	// to match in several places.
	lawWeight = 0.5
	lawTop    = 3

	// excerptScanChars bounds how much of a provision is searched for the
	// best excerpt; some annexes hold megabytes of tables.
	excerptScanChars = 60_000

	// The bm25 weights are for the columns law, chapter, heading and content.
	stemmedRankSQL = `
      SELECT rowid, -bm25(provisions_stem_fts, 0.3, 0.5, 1.0, 1.0)
      FROM provisions_stem_fts
      WHERE provisions_stem_fts MATCH ?`

	stemmedAmendedSQL = ` AND provisions_stem_fts.rowid IN (
        SELECT lp.id FROM legal_documents ld JOIN legal_provisions lp ON lp.document_id = ld.id
        WHERE ld.status = 'amended')`

	provisionRowsSQL = `
      SELECT lp.id, lp.document_id, ld.title, ld.status, lp.provision_ref, lp.chapter, lp.heading,
        lp.section, lp.title, 0
      FROM legal_provisions lp
      JOIN legal_documents ld ON ld.id = lp.document_id
      WHERE lp.id IN (`
)

// useStemmedSearch reports whether the stemmed index can answer the query. It
// holds no repealed laws, and words are stemmed, so boolean, wildcard and
// quoted queries stay with the exact index.
func useStemmedSearch(ctx context.Context, db *sql.DB, args searchArgs) bool {
	if args.Status != nil && *args.Status == "repealed" {
		return false
	}
	return !fts.HasBooleanOperators(*args.Query) && !strings.ContainsAny(*args.Query, `*"„”`) &&
		store.TableAvailable(ctx, db, "provision_rank")
}

// searchStemmed returns the best provisions for a query, best first, with
// their excerpts. No rows and no error means the exact index should try.
func searchStemmed(ctx context.Context, db *sql.DB, args searchArgs, documentID string, limit int) ([]rankedRow, error) {
	stemmer := fts.NewStemmer()
	counts := stemCounter{ctx: ctx, db: db, counts: map[string]int{}}
	question, err := fts.ParseQuery(stemmer, *args.Query, counts.count)
	if err != nil {
		return nil, err
	}
	terms, err := weighTerms(&counts, question, documentID != "")
	if err != nil || len(terms) == 0 {
		return nil, err
	}

	filter := ""
	var params []any
	if documentID != "" {
		// The provisions of a document have consecutive ids.
		var first, last sql.Null[int64]
		if err := db.QueryRowContext(ctx, `SELECT min(id), max(id) FROM legal_provisions WHERE document_id = ?`,
			documentID).Scan(&first, &last); err != nil {
			return nil, fmt.Errorf("find document provisions: %w", err)
		}
		filter += " AND provisions_stem_fts.rowid BETWEEN ? AND ?"
		params = append(params, first.V, last.V)
	}
	if args.Status != nil && *args.Status == "amended" {
		filter += stemmedAmendedSQL
	}
	pool, err := scoreTerms(ctx, db, terms, filter, params)
	if err != nil {
		return nil, err
	}
	addLawScores(pool)
	weights := counts.weights(terms)

	// Read more rows than needed: duplicates and filtered rows drop out.
	var out []rankedRow
	seen := map[string]bool{}
	for chunk := range slices.Chunk(pool, limit+10) {
		rows, err := loadProvisionRows(ctx, db, chunk)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key := row.documentTitle + "::" + row.provisionRef
			if seen[key] || documentID != "" && row.documentID != documentID ||
				args.Status != nil && !statusMatches(*args.Status, row.status) {
				continue
			}
			seen[key] = true
			if out = append(out, row); len(out) == limit {
				return out, addExcerpts(ctx, db, stemmer, out, weights)
			}
		}
	}
	return out, addExcerpts(ctx, db, stemmer, out, weights)
}

// statusMatches applies the status filter. A law marked "amended" is in force
// as well, so "in_force" includes it.
func statusMatches(filter, status string) bool {
	return filter == "" || filter == status || filter == "in_force" && status == "amended"
}

// stemCounter counts and remembers how many provisions hold a stem.
type stemCounter struct {
	ctx    context.Context
	db     *sql.DB
	counts map[string]int
}

func (c *stemCounter) count(stem string) (int, error) {
	stem = fts.Fold(stem)
	if n, ok := c.counts[stem]; ok {
		return n, nil
	}
	var n int
	err := c.db.QueryRowContext(c.ctx, `SELECT doc FROM provisions_stem_vocab WHERE term = ?`, stem).Scan(&n)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("count stem: %w", err)
	}
	c.counts[stem] = n
	return n, nil
}

// weights returns how telling each stem of the terms is, for the excerpts.
func (c *stemCounter) weights(terms []weightedTerm) map[string]float64 {
	total := store.CachedCount(c.ctx, c.db, "SELECT COUNT(*) FROM provision_rank")
	weights := map[string]float64{}
	for _, t := range terms {
		for _, stem := range t.term.Stems {
			weights[stem] = math.Log(1 + float64(total)/float64(max(c.counts[fts.Fold(stem)], 1)))
		}
	}
	return weights
}

// phraseGroup is the group of the phrase of a query, which is no word.
const phraseGroup = -1

// weightedTerm is a term to search, the word it stands for, and the factor for
// its bm25 score.
type weightedTerm struct {
	term   fts.Term
	group  int
	weight float64
	count  int // for a phrase: of its rarest word
}

// weighTerms drops terms that match nothing and, unless all are wanted, terms
// too common to be worth their time. The forms of a word are weighed by how
// often all of them occur: a rare form says no more than a common one.
func weighTerms(counts *stemCounter, q fts.Query, all bool) ([]weightedTerm, error) {
	total := store.CachedCount(counts.ctx, counts.db, "SELECT COUNT(*) FROM provision_rank")
	var found []weightedTerm
	add := func(t fts.Term, group int, weight float64) error {
		rarest := math.MaxInt
		for _, stem := range t.Stems {
			n, err := counts.count(stem)
			if err != nil {
				return err
			}
			rarest = min(rarest, n)
		}
		if rarest > 0 {
			found = append(found, weightedTerm{t, group, weight, rarest})
		}
		return nil
	}
	for i, g := range q.Groups {
		first, union := len(found), 0
		for j, t := range g.Forms {
			weight := 1.0
			if j > 0 {
				weight = formWeight
			}
			if err := add(t, i, weight); err != nil {
				return nil, err
			}
		}
		for _, t := range found[first:] {
			union += t.count
		}
		for j := first; j < len(found); j++ {
			found[j].weight *= bm25IDF(total, union) / bm25IDF(total, found[j].count)
		}
		for _, t := range g.Legal {
			if err := add(t, i, 1); err != nil {
				return nil, err
			}
		}
	}
	if len(q.Phrase.Stems) > 0 {
		if err := add(q.Phrase, phraseGroup, 1); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(found, func(a, b weightedTerm) int { return cmp.Compare(a.count, b.count) })
	if all {
		return found, nil
	}

	kept := found[:0]
	words, matched := 0, 0
	for _, t := range found {
		if len(t.term.Stems) == 1 {
			if words >= minTerms && matched+t.count > maxMatchedRows {
				continue
			}
			words++
			matched += t.count
		}
		kept = append(kept, t)
	}
	return kept, nil
}

// bm25IDF is the inverse document frequency as FTS5 computes it.
func bm25IDF(total, count int) float64 {
	return max(math.Log((float64(total-count)+0.5)/(float64(count)+0.5)), 1e-6)
}

type stemmedHit struct {
	provisionID, law int64
	score            float64
}

// provisionRank is a row of the provision_rank table.
type provisionRank struct {
	law   int32
	prior float32
}

// rankTables holds the provision_rank table of every open database, indexed by
// provision id: 8 bytes for each. Every search needs tens of thousands of its
// rows, which takes longer to read than to score.
var rankTables sync.Map // *sql.DB → *rankTable

type rankTable struct {
	mu    sync.Mutex
	ranks []provisionRank
}

func loadRanks(ctx context.Context, db *sql.DB) ([]provisionRank, error) {
	entry, _ := rankTables.LoadOrStore(db, &rankTable{})
	table := entry.(*rankTable)
	table.mu.Lock()
	defer table.mu.Unlock()
	if table.ranks != nil {
		return table.ranks, nil
	}
	var last sql.Null[int64]
	if err := db.QueryRowContext(ctx, `SELECT max(provision_id) FROM provision_rank`).Scan(&last); err != nil {
		return nil, fmt.Errorf("read ranks: %w", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT provision_id, law, prior FROM provision_rank`)
	if err != nil {
		return nil, fmt.Errorf("read ranks: %w", err)
	}
	defer rows.Close()
	ranks := make([]provisionRank, last.V+1)
	for rows.Next() {
		var id int64
		var r provisionRank
		if err := rows.Scan(&id, &r.law, &r.prior); err != nil {
			return nil, fmt.Errorf("scan rank: %w", err)
		}
		ranks[id] = r
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read ranks: %w", err)
	}
	table.ranks = ranks
	return ranks, nil
}

// termMatch is a provision that holds a term, with its bm25 score.
type termMatch struct {
	provisionID int64
	score       float64
}

func matchTerm(ctx context.Context, db *sql.DB, query string, params []any) ([]termMatch, error) {
	rows, err := db.QueryContext(ctx, query, params...)
	if err != nil {
		return nil, fmt.Errorf("query stemmed index: %w", err)
	}
	defer rows.Close()
	var matches []termMatch
	for rows.Next() {
		var m termMatch
		if err := rows.Scan(&m.provisionID, &m.score); err != nil {
			return nil, fmt.Errorf("scan stemmed hit: %w", err)
		}
		matches = append(matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query stemmed index: %w", err)
	}
	return matches, nil
}

// scoreTerms returns the best provisions for the terms, best first. For each
// word of the query a provision gets the score of its best matching term and
// otherTermsShare of the others.
func scoreTerms(ctx context.Context, db *sql.DB, terms []weightedTerm, filter string, params []any) ([]stemmedHit, error) {
	ranks, err := loadRanks(ctx, db)
	if err != nil {
		return nil, err
	}
	matches := make([][]termMatch, len(terms))
	errs := make([]error, len(terms))
	slots := make(chan struct{}, termQueries)
	var wg sync.WaitGroup
	for i, t := range terms {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			matches[i], errs[i] = matchTerm(ctx, db, stemmedRankSQL+filter, append([]any{t.term.Match()}, params...))
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	type candidate struct {
		score       float64 // finished groups
		best, total float64 // of the current group
		group       int
	}
	found := map[int64]candidate{}
	finish := func(c candidate) float64 { return c.score + c.best + otherTermsShare*(c.total-c.best) }
	order := make([]int, len(terms))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(terms[a].group, terms[b].group) })
	for _, i := range order {
		for _, m := range matches[i] {
			c := found[m.provisionID]
			if c.group != terms[i].group {
				c = candidate{score: finish(c), group: terms[i].group}
			}
			score := m.score * terms[i].weight
			c.best = max(c.best, score)
			c.total += score
			found[m.provisionID] = c
		}
	}
	pool := make([]stemmedHit, 0, len(found))
	for id, c := range found {
		if id < int64(len(ranks)) {
			pool = append(pool, stemmedHit{id, int64(ranks[id].law), finish(c) + float64(ranks[id].prior)})
		}
	}
	slices.SortFunc(pool, compareHits)
	return pool[:min(len(pool), stemmedPoolLimit)], nil
}

// compareHits orders hits best first, and equal ones by position.
func compareHits(a, b stemmedHit) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.provisionID, b.provisionID))
}

// addLawScores adds the law's share to every score and sorts the pool, which
// must arrive best first.
func addLawScores(pool []stemmedHit) {
	sums, counts := map[int64]float64{}, map[int64]int{}
	for _, h := range pool {
		if counts[h.law] < lawTop {
			counts[h.law]++
			sums[h.law] += h.score
		}
	}
	for i := range pool {
		pool[i].score += lawWeight * sums[pool[i].law] / lawTop
	}
	slices.SortFunc(pool, compareHits)
}

// loadProvisionRows reads the rows of the hits, in the order of the hits.
// Relevance keeps the convention of the exact index: lower is better.
func loadProvisionRows(ctx context.Context, db *sql.DB, hits []stemmedHit) ([]rankedRow, error) {
	params := make([]any, len(hits))
	scores := make(map[int64]float64, len(hits))
	for i, h := range hits {
		params[i] = h.provisionID
		scores[h.provisionID] = h.score
	}
	rows, err := queryRankedRows(ctx, db, provisionRowsSQL+placeholders(len(hits))+")", params)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].relevance = -scores[rows[i].provisionID]
	}
	slices.SortStableFunc(rows, func(a, b rankedRow) int { return cmp.Compare(a.relevance, b.relevance) })
	return rows, nil
}

// addExcerpts sets each row's snippet to the part of its text that matches the
// weighted stems best.
func addExcerpts(ctx context.Context, db *sql.DB, stemmer *fts.Stemmer, found []rankedRow, weights map[string]float64) error {
	if len(found) == 0 {
		return nil
	}
	params := make([]any, 0, len(found)+1)
	params = append(params, excerptScanChars)
	index := make(map[int64]int, len(found))
	for i, row := range found {
		params = append(params, row.provisionID)
		index[row.provisionID] = i
	}
	rows, err := db.QueryContext(ctx, `SELECT id, substr(content, 1, ?) FROM legal_provisions WHERE id IN (`+
		placeholders(len(found))+`)`, params...)
	if err != nil {
		return fmt.Errorf("fetch excerpts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var content string
		if err := rows.Scan(&id, &content); err != nil {
			return fmt.Errorf("fetch excerpts: %w", err)
		}
		found[index[id]].snippet = fts.Excerpt(stemmer, content, weights)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("fetch excerpts: %w", err)
	}
	return nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
