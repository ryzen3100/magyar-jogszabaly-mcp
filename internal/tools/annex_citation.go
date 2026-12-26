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
	// The start of a decree, resolution or instruction. The type is searched
	// before the annex only. The group is the type.
	decreeStartRe = regexp.MustCompile(`(?i)^\d+/\d{4}\b.*?(` + decreeTypePattern + `)`)
	decreeDateRe  = regexp.MustCompile(`^(\d+/\d{4})\.?(?:\s*\([^)]*\))?`)
	// What the title of a cited law or decree starts with.
	documentNumberRe = regexp.MustCompile(`(?i)^(?:\d+/\d{4}\b|\d{4}\.\s*évi\s+[IVXLCDM]+\.)`)
	// "A Kormány 1936/2020. (XII. 17.) Korm. határozata": the issuer comes
	// before the number. "határozata" and not "határozat", which could be one
	// that the title only mentions.
	issuerFirstRe = regexp.MustCompile(`(?i)^az?\s\D+\s(\d+/\d{4})\b\.?\s*(?:\([^)]*\)\s*)?(?:\S+\s+){0,8}?(?:határozata|utasítása)(?:\P{L}|$)`)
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
	parsed := ParseCitation(citation)
	other, err := namesOtherSection(ctx, db, citation, parsed)
	if err != nil {
		return nil, err
	}
	if other {
		return &ParsedCitation{DocumentRef: strings.TrimSpace(citation)}, nil
	}
	return parsed, nil
}

// namesOtherSection reports whether the section that was read after a
// resolution or an instruction is not one of the document found for it. Either
// the title of that document mentions the section ("… törvény 1. § (6)
// bekezdéséről"), or it only mentions the resolution, which is not in the
// database itself.
func namesOtherSection(ctx context.Context, db *sql.DB, citation string, parsed *ParsedCitation) (bool, error) {
	if parsed == nil || parsed.SectionRef == "" {
		return false, nil
	}
	m := decreeStartRe.FindStringSubmatch(parsed.DocumentRef)
	if m == nil || strings.EqualFold(m[1], "rendelet") {
		return false, nil
	}
	id, title, err := findCited(ctx, db, parsed.DocumentRef)
	if id == "" || err != nil {
		return false, err
	}
	return !carriesNumberOf(title, parsed.DocumentRef) || containsFold(withoutDate(title), withoutDate(strings.TrimSpace(citation))), nil
}

// readAnnex reads the annex cited after a law, a decree, a resolution, an
// instruction or a database ID. It returns nil when there is none: no annex is
// mentioned, the title mentions it, or the text before it does not name the
// document.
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
		if id != statute.ParseHungarianReference(parses[i].DocumentRef) && !carriesNumberOf(title, parses[i].DocumentRef) {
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

// carriesNumberOf reports whether title has the number and year that ref starts
// with as its own: at the start, or after the issuer. A database ID has none,
// and fits every title.
func carriesNumberOf(title, ref string) bool {
	compact := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }
	number := compact(documentNumberRe.FindString(ref))
	if m := issuerFirstRe.FindStringSubmatch(title); m != nil && m[1] == number {
		return true
	}
	return strings.HasPrefix(compact(title), number)
}

// withoutDate drops the date after the number of a decree.
func withoutDate(s string) string { return decreeDateRe.ReplaceAllString(s, "$1") }
