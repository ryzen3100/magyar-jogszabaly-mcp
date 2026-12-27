// validate_citation — Validate an Hungarian legal citation against the
// database. Port of src/tools/validate-citation.ts.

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

// validateCitationArgs mirrors ValidateCitationInput.
type validateCitationArgs struct {
	Citation *string `json:"citation"`
}

// ValidateCitationResult — singular object result. normalized/document_id/
// document_title/provision_ref/status are omitted when unset (the TS
// interface's optional fields dropped by JSON.stringify). Field order matches
// the TS interface.
type ValidateCitationResult struct {
	Valid         bool     `json:"valid"`
	Citation      string   `json:"citation"`
	Normalized    string   `json:"normalized,omitempty"`
	DocumentID    string   `json:"document_id,omitempty"`
	DocumentTitle string   `json:"document_title,omitempty"`
	ProvisionRef  string   `json:"provision_ref,omitempty"`
	Status        string   `json:"status,omitempty"`
	Warnings      []string `json:"warnings"`
}

// ParsedCitation is the parse outcome; SectionRef is "" when the citation
// carries no section.
type ParsedCitation struct {
	DocumentRef string
	SectionRef  string
	// SectionMark is true when the section was typed with "§". It then means
	// neither an article nor a point of a resolution.
	SectionMark bool
	// Structured is true when DocumentRef is a formal Hungarian reference or
	// a database ID.
	Structured bool
	// LawName is the text between the reference of the law and the section,
	// such as "(Mt.)" or the title. The section belongs to the law only if
	// lawNameFits accepts it.
	LawName string
	// ProvisionRef is set when the citation names a stored provision_ref;
	// SectionRef is then the way that provision is cited.
	ProvisionRef string
	// Further is true when more sections, articles or annexes follow the one
	// in SectionRef.
	Further bool
}

// Citation grammars, ported regex for regex from validate-citation.ts,
// except those from lawRefRe on.
// All are RE2-safe; (?i) matches the JS /i flag.
var (
	hungarianFullRe = regexp.MustCompile(`(?i)^(\d{4}\.\s*évi\s+[IVXLCDM]+\.\s*törvény)\s+` +
		`(\d+(?::\d+)?(?:\/[A-Za-z])?)\.\s*(§|cikk)`)
	hungarianDocRe = regexp.MustCompile(`(?i)^(\d{4}\.\s*évi\s+[IVXLCDM]+\.\s*törvény)$`)
	// Decree + section: "210/2009. Korm. rendelet 1. §",
	// "210/2009. (IX. 29.) Korm. rendelet 1. §" and the full-title form
	// "…rendelet a kereskedelmi tevékenységek végzésének feltételeiről 1. §".
	// Greedy group 1 keeps everything up to the LAST trailing "N. §" (decree
	// titles are long and carry the promulgation date); the section grammar
	// matches hungarianFullRe. Resolutions and instructions are read the same
	// way; their numbers can have more digits ("107027/1989. (XI. 22.) MM
	// határozat").
	decreeFullRe   = regexp.MustCompile(`(?i)^(\d+/\d{4}\.?.*` + decreeTypePattern + `.*)\s+(\d+(?::\d+)?(?:\/[A-Za-z])?)\s*\.?\s*(§|cikk)$`)
	dbIDWithSecRe  = regexp.MustCompile(`(?i)^(hu-law-\d{4}-\d+-[0-9a-z]{2}-[0-9a-z]{2})\s+s?(\d+(?::\d+)?(?:\/[A-Za-z])?)$`)
	dbIDOnlyRe     = regexp.MustCompile(`^(hu-law-\d{4}-\d+-[0-9a-z]{2}-[0-9a-z]{2})$`)
	sectionFirstRe = regexp.MustCompile(`(?i)^Section\s+(\d+[A-Za-z]*(?:\(\d+\))?)\s*[,;]?\s+(.+)$`)
	sectionLastRe  = regexp.MustCompile(`(?i)^(.+?)\s*[,;]?\s+(?:s\.?\s+|Section\s+)(\d+[A-Za-z]*(?:\(\d+\))?)$`)

	// The laws whose sections and articles are read in the forms below.
	lawRefRe = regexp.MustCompile(`(?i)^(\d{4}\.\s*évi\s+[IVXLCDM]+\.\s*törvény(?:-?cz?ikk)?|hu-law-\d{4}-\d+-[0-9a-z]{2}-[0-9a-z]{2})([\s,;].*)$`)
	// It has articles only, so "Alaptörvény 5. §" is not read as article 5.
	fundamentalLawArticleRe = regexp.MustCompile(`(?i)^(` + statute.FundamentalLawNames + `)[,;]?\s+` + articlePattern + `(?:\P{L}.*)?$`)
	// "116 §", "I. cikk", "B) cikk (2) bekezdés" right after the law.
	sectionNextRe = regexp.MustCompile(`(?i)^[,;]?\s+(?:` + sectionPattern + `|` + articlePattern + `(?:\P{L}.*)?$)`)
	// "a munka törvénykönyvéről 116. §", "(Mt.) 116. § (2) bekezdés". The
	// section ends the citation: titles also cite sections ("… 3. §-ának
	// módosításáról").
	sectionAfterNameRe = regexp.MustCompile(`(?i)^[,;]?\s+(\S.*?)[,;]?\s+(?:` + sectionPattern + suffixPattern + `|` + articlePattern + `)` + subsectionPattern + `$`)
	// "210/2009. Korm. rendelet 1. § (2) bekezdés"
	decreeSubsectionRe = regexp.MustCompile(`(?i)^(\d+/\d{4}\.?.*` + decreeTypePattern + `.*\s\d+(?::\d+)?(?:/[A-Za-z])?\s*\.?\s*(?:§|cikk))` + subsectionPattern + `$`)

	// Text after a database ID.
	afterDBIDRe = regexp.MustCompile(`^hu-law-\d{4}-\d+-[0-9a-z]{2}-[0-9a-z]{2}(.+)$`)
	// A section, an article or an annex is mentioned. "törvénycikk" is a kind
	// of law.
	sectionMarkRe = regexp.MustCompile(`(?i)§|(?:^|\P{L})(?:cikk|melléklet)`)
	parenthesisRe = regexp.MustCompile(`\([^()\d§]*\)`)

	// Where a cited section, article or annex ends.
	citedEndRe = regexp.MustCompile(`(?i)(?:§` + suffixPattern + `|(?:cikk|melléklet)\p{L}*)` + subsectionPattern)
	// What joins it to a further one: "3. § és 5. §", "3. §, 5. §", "3. § 5. §".
	listGoesOnRe = regexp.MustCompile(`(?i)^(?:\s*[,;–-]|\s+(?:és|vagy|illetve|valamint)\s|\s+\d)`)
)

const (
	// What is cited by number and year: decrees, resolutions, instructions.
	decreeTypePattern = `(?:rendelet|határozat|utasítás)`

	sectionPattern = `(\d+(?::\d+)?(?:/[A-Za-z])?)\s*\.?\s*§`
	suffixPattern  = `(?:-\p{L}+)?`
	// Three groups: a letter, a number, a Roman numeral.
	articlePattern = `(?:([A-Z])\)|(\d+(?:/[A-Z])?)\s*\.?|([IVXLCDM]+|[A-Z])\s*\.)\s*cikke?`
	// "(2) bekezdés a) pontja", "(1)-(3) bekezdése"
	subsectionPattern = `(?:\s*\(\d+[a-z]?\)(?:\s*[–-]\s*\(\d+[a-z]?\))?)?(?:\s*bek(?:ezdés\p{L}*|\.))?(?:\s*\p{L}{1,3}\))?(?:\s*(?:al)?pont\p{L}*)?\.?`
)

// typedArticle is the SectionRef for the three groups of articlePattern.
func typedArticle(letter, number, roman string) string {
	if letter != "" {
		return strings.ToUpper(letter) + letteredArticleSuffix
	}
	return statute.ArticleSection(strings.ToUpper(number + roman))
}

const letteredArticleSuffix = ") cikk"

// parseLawSection reads the section or article cited after a law, in the forms
// that the older patterns leave out. It returns nil when there is none.
func parseLawSection(citation string) *ParsedCitation {
	if m := fundamentalLawArticleRe.FindStringSubmatch(citation); m != nil {
		return &ParsedCitation{DocumentRef: m[1], SectionRef: typedArticle(m[2], m[3], m[4]), Structured: true}
	}
	if m := decreeSubsectionRe.FindStringSubmatch(citation); m != nil {
		return ParseCitation(m[1])
	}
	law := lawRefRe.FindStringSubmatch(citation)
	if law == nil {
		return nil
	}
	name := ""
	m := sectionNextRe.FindStringSubmatch(law[2])
	if m == nil {
		if m = sectionAfterNameRe.FindStringSubmatch(law[2]); m == nil {
			return nil
		}
		name, m = m[1], m[1:]
	}
	section := m[1]
	hasMark := section != ""
	if !hasMark {
		section = typedArticle(m[2], m[3], m[4])
	}
	return &ParsedCitation{DocumentRef: law[1], SectionRef: section, SectionMark: hasMark, Structured: true, LawName: name}
}

// lawNameFits reports whether the text between a law and a section names that
// law: its title, or part of it, and short names in parentheses. In "2012. évi
// I. törvény és a Ptk. 6:22. §" the section is one of another law.
func lawNameFits(name, title string) bool {
	plain := func(s string) string {
		s = parenthesisRe.ReplaceAllStringFunc(s, func(p string) string {
			if sectionMarkRe.MatchString(p) {
				return p
			}
			return " "
		})
		return strings.Trim(s, " ,;")
	}
	return containsFold(title, name) || containsFold(plain(title), plain(name))
}

// containsFold ignores letter case and the amount of white space.
func containsFold(s, part string) bool { return strings.Contains(fold(s), fold(part)) }

func fold(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// hasUnreadText reports whether a citation in which no section was read has
// text that was not understood: a mention of a section or an annex that is not
// in the title, or anything but the title after a database ID.
func hasUnreadText(documentRef, title string) bool {
	if m := afterDBIDRe.FindStringSubmatch(documentRef); m != nil {
		rest := fold(strings.Trim(m[1], " .,;"))
		return rest != "" && rest != fold(title)
	}
	return sectionMarkRe.MatchString(documentRef) && !lawNameFits(withoutDate(documentRef), withoutDate(title))
}

// maxCitedEnds limits how many sections are tried as the first cited one, since
// each can cost a search of all titles. No title mentions more than 8.
const maxCitedEnds = 10

// readFirstSection is readCitation for citations that can name several
// sections, articles or annexes. It reads the first one and sets Further.
//
// The first one mentioned can be part of the title, so each is tried as the
// end of the citation until one names a section of the document.
func readFirstSection(ctx context.Context, db *sql.DB, citation string) (*ParsedCitation, error) {
	whole, err := readCitation(ctx, db, citation)
	if whole == nil || err != nil {
		return whole, err
	}
	citation = strings.TrimSpace(citation)
	ends := citedEndRe.FindAllStringIndex(citation, maxCitedEnds)
	if len(ends) == 0 || !sectionMarkRe.MatchString(citation[ends[0][1]:]) {
		return whole, nil
	}
	if whole.SectionRef == "" {
		id, title, err := findCited(ctx, db, whole.DocumentRef)
		if err != nil {
			return nil, err
		}
		if id != "" && !hasUnreadText(whole.DocumentRef, title) {
			return whole, nil // a title that mentions sections
		}
	}
	for _, end := range ends {
		typed, rest := citation[:end[1]], citation[end[1]:]
		if !sectionMarkRe.MatchString(rest) {
			break
		}
		first, err := readCitation(ctx, db, typed)
		if err != nil {
			return nil, err
		}
		// Any other text after a section is accepted only where it was before.
		if first == nil || first.SectionRef == "" || !first.Structured || storedRefRe.MatchString(typed) ||
			!listGoesOnRe.MatchString(rest) && (first.DocumentRef != whole.DocumentRef || first.SectionRef != whole.SectionRef) {
			continue
		}
		id, title, err := findCited(ctx, db, first.DocumentRef)
		if err != nil {
			return nil, err
		}
		if id == "" || !lawNameFits(first.LawName, title) ||
			first.LawName != "" && containsFold(title, strings.TrimPrefix(typed, first.DocumentRef)) {
			continue
		}
		first.Further = true
		return first, nil
	}
	return whole, nil
}

// typedSection is the SectionRef for a number cited with "§" or "cikk".
func typedSection(number, kind string) string {
	if kind == "§" {
		return number
	}
	return statute.ArticleSection(number)
}

// sectionLabel writes a SectionRef the way it is cited.
func sectionLabel(ref string) string {
	if _, ok := statute.ArticleNumber(ref); ok || strings.HasSuffix(ref, letteredArticleSuffix) || strings.HasSuffix(ref, annexSuffix) || isStoredRef(ref) {
		return ref
	}
	return ref + ". §"
}

// isStoredRef reports whether a SectionRef is a provision_ref, kept as typed.
// A section never starts with a small letter.
func isStoredRef(ref string) bool { return strings.HasPrefix(ref, "s") }

// otherProvision describes what a document without the cited § has under that
// number: an article or a point. It returns "" when there is nothing.
func otherProvision(ctx context.Context, db *sql.DB, docID, sectionRef string) (string, error) {
	where, args, ok := provisionRefQuery(docID, sectionRef)
	if !ok {
		return "", nil
	}
	var ref, section, title string
	err := db.QueryRowContext(ctx,
		"SELECT provision_ref, section, COALESCE(title, '') FROM legal_provisions WHERE "+where, args...,
	).Scan(&ref, &section, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query other provision: %w", err)
	}
	if strings.HasSuffix(title, " Cikk") {
		return fmt.Sprintf(". The number %s is an article there, not a section (§): cite it as \"%s\".", section, statute.ArticleSection(section)), nil
	}
	return fmt.Sprintf(". The number %s is a point or paragraph there, not a section (§): cite it as \"%s %s\".", section, docID, ref), nil
}

// ParseCitation parses an Hungarian legal citation. Returns nil only for an
// empty/whitespace string (the TS null). It does not read annexes; readCitation
// does.
func ParseCitation(citation string) *ParsedCitation {
	trimmed := strings.TrimSpace(citation)
	if trimmed == "" {
		return nil
	}

	// Hungarian formal: "2012. évi I. törvény 116. §" / "6:272. §" / "116/A. §",
	// or an article of a treaty: "2005. évi CXXXIV. törvény 3. cikk"
	if m := hungarianFullRe.FindStringSubmatch(trimmed); m != nil {
		return &ParsedCitation{DocumentRef: strings.TrimSpace(m[1]), SectionRef: typedSection(m[2], m[3]), SectionMark: m[3] == "§", Structured: true}
	}

	// Hungarian document only: "2012. évi I. törvény" (no section)
	if m := hungarianDocRe.FindStringSubmatch(trimmed); m != nil {
		return &ParsedCitation{DocumentRef: strings.TrimSpace(m[1]), Structured: true}
	}

	// Decree, resolution or instruction + section: "210/2009. Korm. rendelet 1. §"
	if m := decreeFullRe.FindStringSubmatch(trimmed); m != nil {
		return &ParsedCitation{DocumentRef: strings.TrimSpace(m[1]), SectionRef: typedSection(m[2], m[3]), SectionMark: m[3] == "§", Structured: true}
	}

	// Database ID + section: "hu-law-2012-1-00-00 s116" / "… s6:272"
	if m := dbIDWithSecRe.FindStringSubmatch(trimmed); m != nil {
		return &ParsedCitation{DocumentRef: m[1], SectionRef: m[2], Structured: true}
	}

	// Database ID only: "hu-law-2012-1-00-00"
	if m := dbIDOnlyRe.FindStringSubmatch(trimmed); m != nil {
		return &ParsedCitation{DocumentRef: m[1], Structured: true}
	}

	if parsed := parseLawSection(trimmed); parsed != nil {
		return parsed
	}

	// "Section N <Act>" or "Section N, <Act>"
	if m := sectionFirstRe.FindStringSubmatch(trimmed); m != nil {
		return &ParsedCitation{DocumentRef: strings.TrimSpace(m[2]), SectionRef: m[1]}
	}

	// "<Act> s N" / "<Act>, s N" / "<Act> s. N" / "<Act> Section N"
	if m := sectionLastRe.FindStringSubmatch(trimmed); m != nil {
		return &ParsedCitation{DocumentRef: strings.TrimSpace(m[1]), SectionRef: m[2]}
	}

	// Just a document reference (no section)
	return &ParsedCitation{DocumentRef: trimmed}
}

// ValidateCitation is the exported handler for validate_citation. It always
// returns a singular result — unparseable citations and unknown documents
// come back as valid:false plus warnings, not errors — and _metadata.note
// stays unset.
func ValidateCitation(ctx context.Context, db *sql.DB, args map[string]any) (any, ResponseMetadata, error) {
	var parsed validateCitationArgs
	if err := decodeArgs(args, &parsed); err != nil {
		return nil, ResponseMetadata{}, err
	}
	if err := validateArgs(
		checkRequired("citation", parsed.Citation),
		checkMaxLength("citation", parsed.Citation, maxCitationLength),
	); err != nil {
		return nil, ResponseMetadata{}, err
	}

	warnings := []string{}
	parsedCitation, err := readFirstSection(ctx, db, *parsed.Citation)
	if err != nil {
		return nil, ResponseMetadata{}, err
	}
	if parsedCitation == nil {
		return ValidateCitationResult{
			Valid:    false,
			Citation: *parsed.Citation,
			Warnings: []string{"Could not parse citation format"},
		}, GenerateResponseMetadata(ctx, db), nil
	}

	docID, err := statute.ResolveDocumentID(ctx, db, parsedCitation.DocumentRef)
	if err != nil {
		return nil, ResponseMetadata{}, fmt.Errorf("resolve document: %w", err)
	}
	if docID == "" {
		return ValidateCitationResult{
			Valid:    false,
			Citation: *parsed.Citation,
			Warnings: []string{fmt.Sprintf("Document not found: \"%s\"", parsedCitation.DocumentRef)},
		}, GenerateResponseMetadata(ctx, db), nil
	}

	var title, status string
	err = db.QueryRowContext(ctx, "SELECT title, status FROM legal_documents WHERE id = ?",
		docID).Scan(&title, &status)
	if err != nil {
		return nil, ResponseMetadata{}, fmt.Errorf("query document: %w", err)
	}

	switch status {
	case "repealed":
		warnings = append(warnings, "WARNING: This statute has been repealed.")
	case "amended":
		warnings = append(warnings, "Note: This statute has been amended. Verify you are referencing the current version.")
	}

	// A section that was not understood must not pass as a citation of the law.
	// Titles can mention sections too.
	unread := hasUnreadText(parsedCitation.DocumentRef, title)
	if parsedCitation.SectionRef != "" {
		unread = !lawNameFits(parsedCitation.LawName, title)
	}
	if unread {
		warnings = append(warnings, fmt.Sprintf(
			"The section, annex or other text after the document could not be read, so only the document was found: %s. Cite one section or annex, e.g. \"2012. évi I. törvény 116. §\".", title))
		return ValidateCitationResult{
			Valid:         false,
			Citation:      *parsed.Citation,
			DocumentID:    docID,
			DocumentTitle: title,
			Warnings:      warnings,
		}, GenerateResponseMetadata(ctx, db), nil
	}

	if parsedCitation.SectionRef != "" {
		// Same normalized exact-match candidates as get_provision (shared
		// tolerance — audit E5): "6:272" → section "6:272"/"6272",
		// provision_ref "s6272".
		provisionRef := parsedCitation.ProvisionRef
		err := sql.ErrNoRows
		if provisionRef != "" {
			err = nil // found when it was read
		} else if where, args, ok := provisionRefQuery(docID, parsedCitation.SectionRef); ok {
			from := "legal_provisions"
			if parsedCitation.SectionMark {
				from = "(SELECT * FROM legal_provisions WHERE title LIKE '%§')"
			}
			err = db.QueryRowContext(ctx,
				"SELECT provision_ref FROM "+from+" WHERE "+where, args...,
			).Scan(&provisionRef)
		}
		if errors.Is(err, sql.ErrNoRows) {
			warning := fmt.Sprintf("Provision \"%s\" not found in %s", sectionLabel(parsedCitation.SectionRef), title)
			if parsedCitation.SectionMark {
				other, err := otherProvision(ctx, db, docID, parsedCitation.SectionRef)
				if err != nil {
					return nil, ResponseMetadata{}, err
				}
				warning += other
			}
			warnings = append(warnings, warning)
			return ValidateCitationResult{
				Valid:         false,
				Citation:      *parsed.Citation,
				DocumentID:    docID,
				DocumentTitle: title,
				Warnings:      warnings,
			}, GenerateResponseMetadata(ctx, db), nil
		}
		if err != nil {
			return nil, ResponseMetadata{}, fmt.Errorf("query provision: %w", err)
		}

		// "Section 3 <Act> és 5. §" has the further section after the document.
		if parsedCitation.Further || sectionMarkRe.MatchString(parsedCitation.DocumentRef) && hasUnreadText(parsedCitation.DocumentRef, title) {
			warnings = append(warnings, fmt.Sprintf(
				"Only \"%s\" was checked. The citation names further sections, articles or annexes: validate each of them in a citation of its own.",
				sectionLabel(parsedCitation.SectionRef)))
		}

		english := "Section " + parsedCitation.SectionRef
		if number, ok := statute.ArticleNumber(parsedCitation.SectionRef); ok {
			english = "Article " + number
		} else if letter, ok := strings.CutSuffix(parsedCitation.SectionRef, letteredArticleSuffix); ok {
			english = "Article " + letter
		} else if number, ok := strings.CutSuffix(parsedCitation.SectionRef, annexSuffix); ok {
			english = "Annex " + number
		} else if isStoredRef(parsedCitation.SectionRef) {
			english = "Provision " + parsedCitation.SectionRef
		}
		return ValidateCitationResult{
			Valid:         true,
			Citation:      *parsed.Citation,
			Normalized:    fmt.Sprintf("%s %s (%s)", title, sectionLabel(parsedCitation.SectionRef), english),
			DocumentID:    docID,
			DocumentTitle: title,
			ProvisionRef:  provisionRef,
			Status:        status,
			Warnings:      warnings,
		}, GenerateResponseMetadata(ctx, db), nil
	}

	return ValidateCitationResult{
		Valid:         true,
		Citation:      *parsed.Citation,
		Normalized:    title,
		DocumentID:    docID,
		DocumentTitle: title,
		Status:        status,
		Warnings:      warnings,
	}, GenerateResponseMetadata(ctx, db), nil
}
