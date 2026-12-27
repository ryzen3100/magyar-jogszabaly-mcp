// Package statute provides statute ID resolution for Hungarian Law MCP.
//
// Resolves fuzzy document references (titles, IDs) to database document IDs.
// Port of src/utils/statute-id.ts.
package statute

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// FundamentalLawID is the database ID of the Fundamental Law.
const FundamentalLawID = "hu-law-2011-4301-02-00"

// FundamentalLawNames is the pattern of the names the Fundamental Law is cited by. It has no formal reference like
// "2012. évi I. törvény", and its name also stands in the titles of decrees.
const FundamentalLawNames = `(?:az\s+)?(?:Magyarország\s+Alaptörvénye|Alaptörvény)(?:\s*\(2011\.\s*április\s*25\.\))?`

var fundamentalLawRe = regexp.MustCompile(`(?i)^` + FundamentalLawNames + `$`)

var hungarianRefRe = regexp.MustCompile(`(?i)(\d{4})\.\s*évi\s+([IVXLCDM]+)\.\s*törvény`)

// Unanchored: matches a hu-law ID prefix, so trailing extra characters are stripped.
var huLawPrefixRe = regexp.MustCompile(`^hu-law-\d{4}-\d+-[0-9a-z]{2}-[0-9a-z]{2}`)

// Escapes SQL LIKE wildcards in user input so % and _ match literally; paired
// with the ESCAPE '\' clause of the substring search below (unescaped
// wildcards turn a title search into a corpus-wide scan).
var likeWildcards = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

var romanValues = map[byte]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}

// RomanToArabic converts a Roman numeral string to an Arabic number.
// Unknown characters count as 0 (preserved TS quirk).
func RomanToArabic(roman string) int {
	upper := strings.ToUpper(roman)
	result := 0
	for i := range len(upper) {
		current := romanValues[upper[i]]
		next := 0
		if i+1 < len(upper) {
			next = romanValues[upper[i+1]]
		}
		if current < next {
			result -= current
		} else {
			result += current
		}
	}
	return result
}

// ParseHungarianReference tries to parse a Hungarian formal reference like
// "2012. évi I. törvény" and convert it to the database ID format
// "hu-law-2012-1-00-00". Returns "" when the input does not match
// (TS null equivalent; a match can never produce an empty string).
func ParseHungarianReference(input string) string {
	m := hungarianRefRe.FindStringSubmatch(input)
	if m == nil {
		return ""
	}
	return fmt.Sprintf("hu-law-%s-%d-00-00", m[1], RomanToArabic(m[2]))
}

// ResolveDocumentID resolves a document identifier to a database document ID.
// Supports:
// - Direct ID match (e.g., "hu-law-2012-1-00-00")
// - Hungarian formal format (e.g., "2012. évi I. törvény")
// - Title match (e.g., "Infotörvény", "Data Protection Act")
// - Short name/abbreviation match (e.g., "Ptk.", "Btk.")
// - Identifier at the start of the title (e.g., "210/2009. Korm. rendelet")
// - Fuzzy title substring match
//
// A cited law, decree, resolution or instruction that is not in the database
// is not found, even if the title of another document mentions it.
//
// Returns "" (TS null equivalent) with a nil error when nothing matches.
func ResolveDocumentID(ctx context.Context, db *sql.DB, input string) (string, error) {
	return NewResolver(db).Resolve(ctx, input)
}

// Resolver resolves the references that one citation can be read as. They all
// start with the same document ("9999/2016. Korm. rendelet", "9999/2016. Korm.
// rendelet 1. § és"), so all titles are read at most twice: for one that starts
// with it, and for one that mentions it. A Resolver is not safe for concurrent
// use.
type Resolver struct {
	db    *sql.DB
	found map[string][]document // by condition and text
}

// document is a row found by searchTitles. The text columns can be empty.
type document struct{ id, title, shortName, titleEN string }

// NewResolver returns a Resolver for one citation.
func NewResolver(db *sql.DB) *Resolver { return &Resolver{db, map[string][]document{}} }

// Resolve is ResolveDocumentID.
func (r *Resolver) Resolve(ctx context.Context, input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", nil
	}

	// "a 210/2009. Korm. rendelet"
	if m := articleBeforeNumberRe.FindStringSubmatch(trimmed); m != nil {
		trimmed = m[1]
	}
	cited := citedReference(trimmed)
	number := identifierNumberRe.FindString(trimmed)
	if number != "" {
		// The number has digits and a slash only, so there is nothing to escape.
		docs, err := r.searchTitles(ctx, "title LIKE ?1", number+"%", -1)
		if err != nil {
			return "", err
		}
		if id, known := resolveIdentifier(docs, trimmed); known {
			return id, nil
		}
	}

	// Exact-ID candidates in priority order: trimmed input, Hungarian formal
	// reference ("2012. évi I. törvény" → "hu-law-2012-1-00-00"), hu-law
	// prefix with trailing extra characters stripped.
	candidates := []string{trimmed}
	// Titles of decrees and decisions often name a law ("… a 2012. évi I.
	// törvény 3. §-áról"). They mean themselves, not that law. A title that
	// starts with a number was looked for above, and none starts with an ID.
	databaseID := huLawPrefixRe.FindString(trimmed)
	if loc := hungarianRefRe.FindStringIndex(trimmed); loc != nil && loc[0] > 0 && number == "" && databaseID == "" {
		docs, err := r.searchTitles(ctx, "LOWER(title) = LOWER(?1)", trimmed, 1)
		if err != nil {
			return "", err
		}
		if len(docs) > 0 {
			return docs[0].id, nil
		}
	}
	// A decree that is not in the database is not the law in its title either.
	if hungarianID := ParseHungarianReference(trimmed); hungarianID != "" && !strings.Contains(cited.number, "/") {
		candidates = append(candidates, hungarianID)
	}
	if databaseID != "" {
		candidates = append(candidates, databaseID)
	}
	if fundamentalLawRe.MatchString(trimmed) {
		candidates = append(candidates, FundamentalLawID)
	}

	for _, candidate := range candidates {
		var id string
		err := r.db.QueryRowContext(ctx, `SELECT id FROM legal_documents WHERE id = ?`, candidate).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}

	if databaseID != "" {
		return "", nil // no title mentions one
	}

	// Title/short_name substring match. The search is for the part that the
	// other readings of a citation start with too.
	search, limit := trimmed, 1
	switch {
	case number != "":
		search, limit = number, -1
	case cited.number != "":
		limit = -1 // the first title can be one that only mentions the document
		if cited.start == 0 {
			search = trimmed[:cited.end]
		}
	}
	// Case-insensitive: LOWER() folds ASCII case like LIKE does, whatever the
	// pragma case_sensitive_like says.
	docs, err := r.searchTitles(ctx, `LOWER(title) LIKE LOWER(?1) ESCAPE '\'
		OR LOWER(short_name) LIKE LOWER(?1) ESCAPE '\'
		OR LOWER(title_en) LIKE LOWER(?1) ESCAPE '\'`, "%"+likeWildcards.Replace(search)+"%", limit)
	if err != nil {
		return "", err
	}
	var own []string
	for _, doc := range docs {
		if !doc.mentions(trimmed, number != "") {
			continue
		}
		if cited.number == "" || strings.EqualFold(doc.title, trimmed) {
			return doc.id, nil
		}
		if cited.isOwnOf(doc.id, doc.title) {
			own = append(own, doc.id)
		}
	}
	if len(own) != 1 {
		return "", nil
	}
	return own[0], nil
}

// searchTitles returns the documents that meet a condition on the title and ?1,
// which is text. It reads all titles, unless it was asked for the same before.
func (r *Resolver) searchTitles(ctx context.Context, where, text string, limit int) ([]document, error) {
	key := where + text
	if found, ok := r.found[key]; ok {
		return found, nil
	}
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, title, COALESCE(short_name, ''), COALESCE(title_en, '') FROM legal_documents WHERE "+where+" LIMIT ?2",
		text, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []document
	for rows.Next() {
		var doc document
		if err := rows.Scan(&doc.id, &doc.title, &doc.shortName, &doc.titleEN); err != nil {
			return nil, err
		}
		found = append(found, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	r.found[key] = found
	return found, nil
}

// mentions reports whether text is part of a title, in any case of the letters
// A to Z. The number that a text starts with must not be the end of a longer
// one: "6/2017." is also part of "206/2017.".
func (doc document) mentions(text string, startsWithNumber bool) bool {
	text = lowerASCII(text)
	for _, title := range []string{doc.title, doc.shortName, doc.titleEN} {
		title = lowerASCII(title)
		for i := 0; ; i++ {
			next := strings.Index(title[i:], text)
			if next < 0 {
				break
			}
			i += next
			if !startsWithNumber || i == 0 || title[i-1] < '0' || title[i-1] > '9' {
				return true
			}
		}
	}
	return false
}

func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// The number of a document inside a longer text.
var (
	articleBeforeNumberRe = regexp.MustCompile(`(?i)^az?\s+(\d+/\d{4}\b.*)$`)
	// "1992. évi I. törvény", "1959. IV. TÖRVÉNY", "1960. évi 11. számú
	// törvényerejű rendelet", "1975. évi II. tv."
	lawNumberRe = regexp.MustCompile(`(?i)\b(\d{4})\.?\s*(?:évi\.?\s*)?([IVXLCDM]+|\d+)\.\s*(?:számú\s+)?(?:törvény(?:erejű\s+rendelet)?|t(?:vr|v|c)\b)`)
	// "143/1991. (XI. 8.) Korm. rendelet", also without the date, or with the
	// date only. The words between must not be about a year: "2019/2020. tanév".
	decreeNumberRe = regexp.MustCompile(`(?i)(?:^|[^\d/.])(\d+/\d{4})\b(?:\.?\s*\([^)]*\)(?:[^\d()]{0,60}?(?:rendelet|határozat|utasítás))?|([^\d()]{0,60}?)(?:rendelet|határozat|utasítás)|\.?$)`)
	yearWordRe     = regexp.MustCompile(`(?i)(?:^|\P{L})(?:tan)?év`)
	beforeCitedRe  = regexp.MustCompile(`(?i)^\s*(?:az?\s+)?$`)
	// What can follow a document that ends the text: the ending of the word,
	// and a section or annex.
	afterCitedRe = regexp.MustCompile(`(?i)^\p{L}*\.?(?:\s+\d+(?:[:/]\w+)*\s*\.?\s*(?:számú\s+)?(?:§|cikk|melléklet)[\p{L}-]*(?:\s*\(\d+\))?(?:\s*bekezdés\p{L}*)?)?\.?$`)

	// The number that an ID is made of. Corrections (type 40) have that of the
	// gazette instead.
	decreeIDRe = regexp.MustCompile(`^hu-law-(\d{4})-(\d+)-(?:20|30|b0)-`)
	// "A Kormány 1936/2020. (XII. 17.) Korm. határozata": the issuer comes
	// before the number. "határozata" and not "határozat", which could be one
	// that the title only mentions.
	issuerFirstRe = regexp.MustCompile(`(?i)^az?\s\D+\s(\d+/\d{4})\b\.?\s*(?:\([^)]*\)\s*)?(?:\S+\s+){0,8}?(?:határozata|utasítása)(?:\P{L}|$)`)
)

// reference is a law, decree, resolution or instruction named in a text by its
// number: "143/1991", or "1992 1" for a law and "1960 tvr 11" for a law-decree.
type reference struct {
	number     string
	start, end int
}

func references(text string) []reference {
	var refs []reference
	for _, m := range lawNumberRe.FindAllStringSubmatchIndex(text, -1) {
		year, number := text[m[2]:m[3]], text[m[4]:m[5]]
		if number[0] <= '9' {
			number = "tvr " + number
		} else {
			number = fmt.Sprint(RomanToArabic(number))
		}
		refs = append(refs, reference{year + " " + number, m[0], m[1]})
	}
	for _, m := range decreeNumberRe.FindAllStringSubmatchIndex(text, -1) {
		if m[4] >= 0 && yearWordRe.MatchString(text[m[4]:m[5]]) {
			continue
		}
		// A number alone cites a document only if it is the whole text.
		if m[2] > 0 && strings.TrimSuffix(text[m[2]:m[1]], ".") == text[m[2]:m[3]] {
			continue
		}
		refs = append(refs, reference{text[m[2]:m[3]], m[2], m[1]})
	}
	return refs
}

// citedReference returns the document that text cites: one that it starts or
// ends with. A reference in the middle ("szóló 1992. évi I. törvény
// módosításáról") makes the text a part of a title.
func citedReference(text string) reference {
	refs := references(text)
	for _, ref := range refs {
		if beforeCitedRe.MatchString(text[:ref.start]) {
			return ref
		}
	}
	for _, ref := range refs {
		if afterCitedRe.MatchString(text[ref.end:]) {
			return ref
		}
	}
	return reference{}
}

// isOwnOf reports whether the document has the cited number itself, and does
// not only mention it.
func (cited reference) isOwnOf(id, title string) bool {
	if !strings.Contains(cited.number, "/") {
		own := references(title)
		return len(own) > 0 && own[0].start == 0 && own[0].number == cited.number
	}
	// resolveIdentifier has already looked at the start of the titles.
	if identifierNumberRe.MatchString(title) {
		return false
	}
	if m := issuerFirstRe.FindStringSubmatch(title); m != nil {
		return m[1] == cited.number
	}
	m := decreeIDRe.FindStringSubmatch(id)
	return m != nil && m[2]+"/"+m[1] == cited.number
}

// Identifier of a decree, resolution, instruction or notice: number and year,
// date, then issuer and type. "210/2009. (IX. 29.) Korm. rendelet"
var (
	identifierNumberRe = regexp.MustCompile(`^\d+/\d{4}\b`)
	identifierRe       = regexp.MustCompile(`^(\d+/\d{4})\b\.?\s*(\([^)]*\))?\s*(.*)$`)
	issuerAndTypeRe    = regexp.MustCompile(`^.{1,60}?\s(?:rendelet|határozat|utasítás|közlemény)`)
)

// identifier is a title or a citation split up for comparison: white space and
// letter case are evened out.
type identifier struct {
	number, date string
	rest         string // issuer, type and what follows
}

func parseIdentifier(s string) identifier {
	m := identifierRe.FindStringSubmatch(strings.ToLower(strings.Join(strings.Fields(s), " ")))
	if m == nil {
		return identifier{}
	}
	return identifier{number: m[1], date: m[2], rest: m[3]}
}

// resolveIdentifier finds the one of docs whose title starts with input, which
// starts with a number and year. The date can be left out, but a typed date
// must be the one in the title.
//
// If several titles start with input, only an exact title resolves. Ministries
// number their decrees separately, so "1/2017." alone names many documents.
//
// known reports that the identifier belongs to a document, even if none was
// chosen: id is "" when input fits several titles, or goes on differently than
// the title. A document that only mentions the identifier is wrong then.
func resolveIdentifier(docs []document, input string) (id string, known bool) {
	typed := parseIdentifier(input)
	typed.rest = strings.TrimSuffix(typed.rest, ".")
	issuerAndType := issuerAndTypeRe.FindString(typed.rest)

	var fits, exact []string
	for _, doc := range docs {
		title := parseIdentifier(doc.title)
		if title.number != typed.number || typed.date != "" && title.date != typed.date {
			continue
		}
		if issuerAndType != "" && strings.HasPrefix(title.rest, issuerAndType) {
			known = true
		}
		if strings.HasPrefix(title.rest, typed.rest) {
			fits = append(fits, doc.id)
		}
		if doc.title == input {
			exact = append(exact, doc.id)
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0], true
	case len(fits) == 1:
		return fits[0], true
	}
	return "", known || len(fits) > 0
}

// Section-ref grammar after punctuation stripping: plain ("3"),
// colon-structured ("6:272", "3:99/A"), letter-suffixed ("116/A"),
// ranges ("1–290"), and the Ptk structure prefix ("Ptk4:1").
var sectionRefGrammarRe = regexp.MustCompile(`^(?:[Pp]tk)?\d+(?::\d+)*(?:/[A-Za-z])?(?:[–-]\d+(?::\d+)*)*$`)

// Annex refs: "4. melléklet", "4 melléklet", "3/A. melléklet", "3A. melléklet",
// "6. számú melléklet" (old layout) — the forms the parser stores annex
// provisions under (section "<n>. melléklet").
var annexRefRe = regexp.MustCompile(`(?i)^(\d+(?:/?[A-Za-z])?)\s*\.?\s*(?:számú\s+)?melléklet\.?$`)

// Article refs of treaties and of the Fundamental Law: "3. cikk", "XX. cikk",
// "s3cikk". The database builder stores an article as section "3. cikk" where
// the document also has a 3. § of its own.
var articleRefRe = regexp.MustCompile(`(?i)^(\d+(?:/[A-Z])?|[IVXLCDM]+|[A-Z])[.)]*\s*cikk(?:ely|e)?\.?$`)

// Lettered articles of the Fundamental Law: "B) cikk", "B)". The parenthesis
// is part of the name: "I) cikk" is the coat of arms, "I. cikk" the
// fundamental rights.
var letteredArticleRe = regexp.MustCompile(`(?i)^([A-Z])\)\s*(?:cikke?\.?)?$`)

// LetteredArticleRef returns the provision_ref of a lettered article ("I)" →
// "sibetu"). "si" is article I., and "sicikk" is tried for "I. cikk".
func LetteredArticleRef(letter string) string { return "s" + strings.ToLower(letter) + "betu" }

// ArticleSection returns the section label of an article that shares its
// number with a section of the same document.
func ArticleSection(number string) string { return number + articleSuffix }

// ArticleNumber returns the number in an ArticleSection label.
func ArticleNumber(section string) (number string, ok bool) {
	return strings.CutSuffix(section, articleSuffix)
}

const articleSuffix = ". cikk"

// Collapses annex refs to the parser's provision_ref shape ("s" + lowercased
// ASCII alnum, i.e. the toProvisionRef form: "4. melléklet" → "s4mellklet").
var annexRefCompactRe = regexp.MustCompile(`[^0-9A-Za-z]`)

// Matches a trailing subsection marker: "3. § (2)" → "3. §".
var trailingSubsectionRe = regexp.MustCompile(`^(.+?)\s*\(\d+\)$`)

// Removed when building the compact provision_ref form ("6:272" → "s6272").
var compactSectionRe = strings.NewReplacer(":", "", "/", "", "–", "")

// cutset for stripping citation punctuation around the reference itself.
const sectionRefPunctuation = " \t\u00a0§."

// Matches a Btk-style part prefix: "6:272" → "272".
var partPrefixRe = regexp.MustCompile(`^\d+:(.+)$`)

// SectionRefCandidates normalizes a user-typed section/provision reference —
// "3", "3. §", "3.§ (2)", "s13", "116/A. §", "6:272. §", "1-290" — into the
// section column ("3", "116/A", "6:272", "1–290", "Ptk4:1") and
// provision_ref ("s" + the section with ':', '/' and '–' removed and
// lowercased: "s3", "s11a", "s6272", "s1290"). Part-prefixed forms
// ("6:272") also yield the prefix-dropped form ("272"), which is how
// part-prefixed acts (Btk) store the same section in the corpus.
// Candidates come back exact-match ready and deduplicated; a nil result
// means the input carries no usable reference, and callers answer "not
// found" instead of guessing (zero-hallucination: candidates only narrow to
// canonical stored forms, never widen to fuzzy matches).
func SectionRefCandidates(input string) []string {
	clean := strings.Trim(strings.TrimSpace(input), sectionRefPunctuation)
	if m := trailingSubsectionRe.FindStringSubmatch(clean); m != nil {
		clean = strings.Trim(m[1], sectionRefPunctuation)
	}
	if clean == "" {
		return nil
	}
	if m := letteredArticleRe.FindStringSubmatch(clean); m != nil {
		return []string{strings.ToUpper(m[1]) + ")", LetteredArticleRef(m[1])}
	}
	if m := articleRefRe.FindStringSubmatch(clean); m != nil {
		return articleCandidates(m[1])
	}
	// Typed as a provision ref: strip the leading "s" marker ("s13" → "13").
	base := clean
	if len(base) >= 2 && (base[0] == 's' || base[0] == 'S') {
		base = strings.Trim(base[1:], sectionRefPunctuation)
	}
	if m := articleRefRe.FindStringSubmatch(base); m != nil {
		return articleCandidates(m[1])
	}
	// Annex ref: emit the stored section label ("<n>. melléklet") and the
	// parser's provision_ref shape so either column resolves ("4. melléklet"
	// and case-variant labels "3/A" resolve via the ref form).
	if m := annexRefRe.FindStringSubmatch(base); m != nil {
		section := m[1] + ". melléklet"
		ref := "s" + strings.ToLower(annexRefCompactRe.ReplaceAllString(section, ""))
		return dedupe([]string{section, ref})
	}
	tidy := strings.NewReplacer(" ", "", "\u00a0", "", "-", "–", ".", "").Replace(base)
	if strings.HasPrefix(strings.ToLower(tidy), "ptk") {
		tidy = "Ptk" + tidy[3:] // the corpus stores the structure prefix capitalized
	}
	if !sectionRefGrammarRe.MatchString(tidy) {
		// Not a known section form: keep the typed text (and its "s"-marked
		// variant) as exact candidates so valid stored provision_refs that
		// fall outside the grammar ("s13a" style) still resolve.
		lower := strings.ToLower(strings.NewReplacer(" ", "", "\u00a0", "").Replace(base))
		return dedupe([]string{lower, "s" + lower})
	}
	compact := compactSectionRe.Replace(strings.ToLower(tidy))
	candidates := []string{tidy, "s" + compact}
	if colon := strings.ReplaceAll(tidy, ":", ""); colon != tidy {
		candidates = append(candidates, colon)
	}
	// Part-prefixed acts (Btk) store sections without the "6:" part
	// prefix, so also try the prefix-dropped canonical form.
	if m := partPrefixRe.FindStringSubmatch(tidy); m != nil {
		dropped := m[1]
		candidates = append(candidates, dropped, "s"+compactSectionRe.Replace(strings.ToLower(dropped)))
	}
	return dedupe(candidates)
}

func articleCandidates(number string) []string {
	number = strings.ToUpper(number)
	return []string{ArticleSection(number), "s" + compactSectionRe.Replace(strings.ToLower(number)) + "cikk"}
}

// dedupe removes duplicates preserving first-seen order (candidate lists are
// bounded, so a map is not worth it).
func dedupe(candidates []string) []string {
	out := candidates[:0]
	for i, c := range candidates {
		if !slices.Contains(candidates[:i], c) {
			out = append(out, c)
		}
	}
	return out
}
