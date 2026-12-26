// Annexes in citations: "2012. évi I. törvény 1. melléklet".

package tools

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/statute"
)

var (
	// "1. melléklet", "1. számú melléklet", "3/A. melléklete". The last group
	// is the ending: only none and "e" are read.
	annexRe = regexp.MustCompile(`(?i)[\s,;](\d+(?:/?[A-Z])?)\s*\.?\s*(?:számú\s+)?melléklet(\p{L}*)`)
	// The start of a decree. The type is searched before the annex only.
	decreeStartRe = regexp.MustCompile(`(?i)^\d+/\d{4}\b.*rendelet`)
	decreeDateRe  = regexp.MustCompile(`^(\d+/\d{4})\.?(?:\s*\([^)]*\))?`)
	// What the title of a cited law or decree starts with.
	documentNumberRe = regexp.MustCompile(`(?i)^(?:\d+/\d{4}\b|\d{4}\.\s*évi\s+[IVXLCDM]+\.)`)
)

const (
	annexSuffix = ". melléklet"
	// Each annex can cost a search of all titles. No title mentions more than 8.
	maxAnnexes = 10
)

// readCitation is ParseCitation for citations that can also name an annex.
// Titles mention annexes too, so telling a cited one apart takes the database.
func readCitation(ctx context.Context, db *sql.DB, citation string) (*ParsedCitation, error) {
	annex, err := readAnnex(ctx, db, strings.TrimSpace(citation))
	if annex != nil || err != nil {
		return annex, err
	}
	return ParseCitation(citation), nil
}

// readAnnex reads the annex cited after a law, a decree or a database ID. It
// returns nil when there is none: no annex is mentioned, the title mentions it,
// or the text before it does not name the document.
//
// The text before the annex can be a title that mentions annexes, and the text
// after it can name further ones. So the last annex that directly follows the
// document is the cited one.
func readAnnex(ctx context.Context, db *sql.DB, citation string) (*ParsedCitation, error) {
	law := lawRefRe.FindStringSubmatch(citation)
	if law != nil && sectionNextRe.MatchString(law[2]) {
		return nil, nil // "3. § és 1. melléklet" cites the section first
	}
	// parses holds one reading for each annex, ends where its annex ends.
	var parses []*ParsedCitation
	var ends []int
	for _, m := range annexRe.FindAllStringSubmatchIndex(citation, maxAnnexes) {
		if ending := citation[m[4]:m[5]]; ending != "" && !strings.EqualFold(ending, "e") {
			continue
		}
		before := strings.TrimRight(citation[:m[0]], " ,;")
		parsed := &ParsedCitation{DocumentRef: before, SectionRef: citation[m[2]:m[3]] + annexSuffix, Structured: true}
		if law != nil {
			parsed.DocumentRef = law[1]
			parsed.LawName = strings.Trim(before[len(law[1]):], " ,;")
		} else if !decreeStartRe.MatchString(before) {
			continue
		}
		parses, ends = append(parses, parsed), append(ends, m[5])
	}

	documentFound := false
	for i := len(parses) - 1; i >= 0; i-- {
		id, title, err := findCited(ctx, db, parses[i].DocumentRef)
		if err != nil {
			return nil, err
		}
		if id == "" {
			continue
		}
		documentFound = true
		// A law that is not in the database can still be found in the title
		// of a document that mentions it. The annex is not one of that.
		if id != statute.ParseHungarianReference(parses[i].DocumentRef) && !startsWithNumberOf(title, parses[i].DocumentRef) {
			return nil, nil
		}
		if !lawNameFits(parses[i].LawName, title) {
			continue
		}
		// The title goes on with this very annex. The date can be left out of
		// a cited decree.
		if lawNameFits(withoutDate(citation[:ends[i]]), withoutDate(title)) {
			return nil, nil
		}
		return parses[i], nil
	}
	if len(parses) == 0 || documentFound {
		return nil, nil
	}
	// Several decrees can share a number; then only the whole title is found.
	id, err := statute.ResolveDocumentID(ctx, db, citation)
	if err != nil {
		return nil, fmt.Errorf("resolve document: %w", err)
	}
	if id != "" {
		return nil, nil
	}
	return parses[0], nil
}

// findCited returns the ID and title of a document, or "" if there is none.
func findCited(ctx context.Context, db *sql.DB, ref string) (id, title string, err error) {
	id, err = statute.ResolveDocumentID(ctx, db, ref)
	if err != nil {
		return "", "", fmt.Errorf("resolve document: %w", err)
	}
	if id == "" {
		return "", "", nil
	}
	if err := db.QueryRowContext(ctx, "SELECT title FROM legal_documents WHERE id = ?", id).Scan(&title); err != nil {
		return "", "", fmt.Errorf("query document title: %w", err)
	}
	return id, title, nil
}

// startsWithNumberOf reports whether title starts with the number and year that
// ref starts with. A database ID has none, and fits every title.
func startsWithNumberOf(title, ref string) bool {
	compact := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }
	return strings.HasPrefix(compact(title), compact(documentNumberRe.FindString(ref)))
}

// withoutDate drops the date after the number of a decree.
func withoutDate(s string) string { return decreeDateRe.ReplaceAllString(s, "$1") }
