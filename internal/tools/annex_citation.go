// Annexes in citations: "2012. évi I. törvény 1. melléklet".

package tools

import (
	"context"
	"database/sql"
	"errors"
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
	// before the annex only.
	decreeStartRe = regexp.MustCompile(`(?i)^\d+/\d{4}\b.*?` + decreeTypePattern)
	decreeDateRe  = regexp.MustCompile(`^(\d+/\d{4})\.?(?:\s*\([^)]*\))?`)
	// A database ID with a provision_ref, as the tools return them.
	storedRefRe = regexp.MustCompile(`(?i)^(` + dbIDPattern + `)[\s,;]+(s[0-9a-z]+)$`)
)

const (
	annexSuffix = ". melléklet"
	// No title mentions more than 8.
	maxAnnexes = 10
)

// citationReader reads one citation. Titles mention sections and annexes too, so
// telling the cited ones apart takes the database.
type citationReader struct {
	db        *sql.DB
	documents *statute.Resolver
}

func newCitationReader(db *sql.DB) citationReader {
	return citationReader{db, statute.NewResolver(db)}
}

// read is ParseCitation for citations that can also name an annex or a stored
// reference.
func (r citationReader) read(ctx context.Context, citation string) (*ParsedCitation, error) {
	citation = strings.TrimSpace(citation)
	stored, err := r.readStoredRef(ctx, citation)
	if stored != nil || err != nil {
		return stored, err
	}
	annex, err := r.readAnnex(ctx, citation)
	if annex != nil || err != nil {
		return annex, err
	}
	parsed := ParseCitation(citation)
	other, err := r.namesOtherSection(ctx, citation, parsed)
	if err != nil {
		return nil, err
	}
	if other {
		return &ParsedCitation{DocumentRef: citation}, nil
	}
	return parsed, nil
}

// readStoredRef reads a provision_ref after a database ID: "s11a", "s1mellklet".
// It returns nil when there is none, or when ParseCitation reads one that is
// not stored ("s9999").
func (r citationReader) readStoredRef(ctx context.Context, citation string) (*ParsedCitation, error) {
	m := storedRefRe.FindStringSubmatch(citation)
	if m == nil {
		return nil, nil
	}
	parsed := &ParsedCitation{DocumentRef: m[1], SectionRef: strings.ToLower(m[2]), Structured: true}
	var section, title string
	err := r.db.QueryRowContext(ctx,
		"SELECT section, COALESCE(title, '') FROM legal_provisions WHERE document_id = ? AND provision_ref = ?",
		parsed.DocumentRef, parsed.SectionRef).Scan(&section, &title)
	if errors.Is(err, sql.ErrNoRows) {
		if dbIDWithSecRe.MatchString(citation) {
			return nil, nil
		}
		return parsed, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query stored reference: %w", err)
	}
	parsed.ProvisionRef = parsed.SectionRef
	parsed.SectionRef = citedAs(parsed.ProvisionRef, section, title)
	return parsed, nil
}

// citedAs returns the SectionRef of a stored provision. A numbered point is
// cited by its reference, since "1. §" would be a section.
func citedAs(ref, section, title string) string {
	_, isArticle := statute.ArticleNumber(section)
	switch {
	case isArticle || strings.HasSuffix(section, annexSuffix) || strings.HasSuffix(title, "§"):
		return section
	case strings.HasSuffix(title, ") Cikk"):
		return section + " cikk"
	case strings.HasSuffix(title, " Cikk"):
		return statute.ArticleSection(section)
	}
	return ref
}

// findProvision returns the provision_ref of the cited section, article or
// annex, or "" if the document has none. A number typed without "§" can turn
// out to be a point or an article; SectionRef then becomes the way that is
// cited.
//
// The candidates are the ones of get_provision: "6:272" is section "6:272" or
// "6272", or provision_ref "s6272".
func (r citationReader) findProvision(ctx context.Context, docID string, parsed *ParsedCitation) (string, error) {
	if parsed.ProvisionRef != "" {
		return parsed.ProvisionRef, nil // found when it was read
	}
	where, args, ok := provisionRefQuery(docID, parsed.SectionRef)
	if !ok {
		return "", nil
	}
	from := "legal_provisions"
	if parsed.SectionMark {
		from = "(SELECT * FROM legal_provisions WHERE title LIKE '%§')"
	}
	var ref, section, title string
	err := r.db.QueryRowContext(ctx,
		"SELECT provision_ref, section, COALESCE(title, '') FROM "+from+" WHERE "+where, args...,
	).Scan(&ref, &section, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query provision: %w", err)
	}
	if isPlainNumber(parsed.SectionRef) && !strings.HasSuffix(title, "§") {
		parsed.SectionRef = citedAs(ref, section, title)
	}
	return ref, nil
}

// namesOtherSection reports whether the section that was read after a decree,
// a resolution or an instruction is part of its title ("… törvény 1. § (6)
// bekezdéséről"), and so not cited.
func (r citationReader) namesOtherSection(ctx context.Context, citation string, parsed *ParsedCitation) (bool, error) {
	if parsed == nil || parsed.SectionRef == "" {
		return false, nil
	}
	// No title goes on with a section right after its own type.
	if start := decreeStartRe.FindString(parsed.DocumentRef); start == "" || start == parsed.DocumentRef {
		return false, nil
	}
	id, title, err := r.findDocument(ctx, parsed.DocumentRef)
	if id == "" || err != nil {
		return false, err
	}
	return containsFold(withoutDate(title), withoutDate(citation)), nil
}

// readAnnex reads the annex cited after a law, a decree, a resolution, an
// instruction or a database ID. It returns nil when there is none: no annex is
// mentioned, the title mentions it, or the text before it does not name the
// document.
//
// The text before the annex can be a title that mentions annexes, and the text
// after it can name further ones. So the last annex that directly follows the
// document is the cited one.
func (r citationReader) readAnnex(ctx context.Context, citation string) (*ParsedCitation, error) {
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
		id, title, err := r.findDocument(ctx, parses[i].DocumentRef)
		if err != nil {
			return nil, err
		}
		if id == "" {
			continue
		}
		documentFound = true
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
	id, err := r.documents.Resolve(ctx, citation)
	if err != nil {
		return nil, fmt.Errorf("resolve document: %w", err)
	}
	if id != "" {
		return nil, nil
	}
	return parses[0], nil
}

// findDocument returns the ID and title of a document, or "" if there is none.
func (r citationReader) findDocument(ctx context.Context, ref string) (id, title string, err error) {
	id, err = r.documents.Resolve(ctx, ref)
	if err != nil {
		return "", "", fmt.Errorf("resolve document: %w", err)
	}
	if id == "" {
		return "", "", nil
	}
	if err := r.db.QueryRowContext(ctx, "SELECT title FROM legal_documents WHERE id = ?", id).Scan(&title); err != nil {
		return "", "", fmt.Errorf("query document title: %w", err)
	}
	return id, title, nil
}

// withoutDate drops the date after the number of a decree.
func withoutDate(s string) string { return decreeDateRe.ReplaceAllString(s, "$1") }
