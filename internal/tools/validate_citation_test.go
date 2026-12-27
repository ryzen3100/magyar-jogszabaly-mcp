package tools

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/statute"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store/storetest"
)

func TestParseCitation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		citation    string
		wantNil     bool
		documentRef string
		sectionRef  string
		structured  bool
	}{
		{name: "hungarian full", citation: "2011. évi CXII. törvény 3. §",
			documentRef: "2011. évi CXII. törvény", sectionRef: "3", structured: true},
		{name: "hungarian full with colon", citation: "2013. évi V. törvény 6:272. §",
			documentRef: "2013. évi V. törvény", sectionRef: "6:272", structured: true},
		{name: "hungarian full with slash", citation: "2012. évi I. törvény 116/A. §",
			documentRef: "2012. évi I. törvény", sectionRef: "116/A", structured: true},
		{name: "hungarian doc only", citation: "2012. évi I. törvény", documentRef: "2012. évi I. törvény", structured: true},
		{name: "db id with section", citation: "hu-law-2012-1-00-00 s116",
			documentRef: "hu-law-2012-1-00-00", sectionRef: "116", structured: true},
		{name: "db id with colon section", citation: "hu-law-2013-5-00-00 s6:272",
			documentRef: "hu-law-2013-5-00-00", sectionRef: "6:272", structured: true},
		{name: "db id only", citation: "hu-law-2012-1-00-00", documentRef: "hu-law-2012-1-00-00", structured: true},
		{name: "section first with comma", citation: "Section 3, Infotörvény", documentRef: "Infotörvény", sectionRef: "3"},
		{name: "section first plain", citation: "Section 999 In Force Act", documentRef: "In Force Act", sectionRef: "999"},
		{name: "section last s", citation: "Infotörvény s 3", documentRef: "Infotörvény", sectionRef: "3"},
		{name: "section last comma s", citation: "Infotörvény, s 3", documentRef: "Infotörvény", sectionRef: "3"},
		{name: "section last s dot", citation: "In Force Act s. 3", documentRef: "In Force Act", sectionRef: "3"},
		{name: "section last Section word", citation: "In Force Act Section 3", documentRef: "In Force Act", sectionRef: "3"},
		{name: "plain document", citation: "Infotörvény", documentRef: "Infotörvény"},
		{name: "decree shorthand with section", citation: "210/2009. Korm. rendelet 1. §",
			documentRef: "210/2009. Korm. rendelet", sectionRef: "1", structured: true},
		{name: "decree shorthand with date and section", citation: "210/2009. (IX. 29.) Korm. rendelet 1. §",
			documentRef: "210/2009. (IX. 29.) Korm. rendelet", sectionRef: "1", structured: true},
		{name: "decree full title with section", citation: "210/2009. (IX. 29.) Korm. rendelet a kereskedelmi tevékenységek végzésének feltételeiről 1. §",
			documentRef: "210/2009. (IX. 29.) Korm. rendelet a kereskedelmi tevékenységek végzésének feltételeiről", sectionRef: "1", structured: true},
		{name: "article of a promulgated treaty", citation: "2005. évi CXXXIV. törvény 3. cikk",
			documentRef: "2005. évi CXXXIV. törvény", sectionRef: "3. cikk", structured: true},
		{name: "decree article", citation: "76/2015. (III. 31.) Korm. rendelet 4. Cikk",
			documentRef: "76/2015. (III. 31.) Korm. rendelet", sectionRef: "4. cikk", structured: true},
		{name: "decree document only stays unstructured", citation: "210/2009. Korm. rendelet",
			documentRef: "210/2009. Korm. rendelet"},
		{name: "empty is nil", citation: "   ", wantNil: true},
		{name: "trims whitespace", citation: "  Infotörvény s 3  ", documentRef: "Infotörvény", sectionRef: "3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parsed := ParseCitation(tc.citation)
			if tc.wantNil {
				if parsed != nil {
					t.Fatalf("expected nil, got %+v", parsed)
				}
				return
			}
			if parsed == nil {
				t.Fatalf("expected parse, got nil")
			}
			if parsed.DocumentRef != tc.documentRef || parsed.SectionRef != tc.sectionRef || parsed.Structured != tc.structured {
				t.Errorf("got %+v, want ref=%q section=%q structured=%v", parsed, tc.documentRef, tc.sectionRef, tc.structured)
			}
		})
	}
}

// FuzzParseCitation pins ParseCitation's documented contract: nil only for an
// empty/whitespace string, a non-nil parse otherwise.
func FuzzParseCitation(f *testing.F) {
	for _, seed := range []string{
		"2011. évi CXII. törvény 3. §",
		"2013. évi V. törvény 6:272. §",
		"2012. évi I. törvény 116/A. §",
		"2011. évi CXII. törvény",
		"hu-law-2012-1-00-00 s116",
		"hu-law-2013-5-00-00 s6:272",
		"Section 3, Infotörvény",
		"Infotörvény s 3",
		"In Force Act Section 3",
		"Infotörvény",
		"   ",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, citation string) {
		got := ParseCitation(citation)
		if strings.TrimSpace(citation) == "" {
			if got != nil {
				t.Fatalf("ParseCitation(%q) = %+v, want nil for empty/whitespace input", citation, got)
			}
			return
		}
		if got == nil {
			t.Fatalf("ParseCitation(%q) = nil, want a parse for non-empty input", citation)
		}
	})
}

func TestValidateCitationParseFailure(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	out, err := runHandlerJSON(t, ValidateCitation, db, `{"citation": "   "}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `"results":{"valid":false,"citation":"   ","warnings":["Could not parse citation format"]}`
	if !strings.Contains(out, want) {
		t.Errorf("got %s\nwant substring %s", out, want)
	}
}

func TestValidateCitationUnknownDocument(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	results, meta, err := ValidateCitation(t.Context(), db, testArgs(t, `{"citation": "Section 1 Missing Act"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Note) != 0 {
		t.Errorf("unexpected note %q", meta.Note)
	}
	res, ok := results.(ValidateCitationResult)
	if !ok {
		t.Fatalf("unexpected results type %T", results)
	}
	if res.Valid {
		t.Error("expected valid=false")
	}
	if len(res.Warnings) != 1 || res.Warnings[0] != `Document not found: "Missing Act"` {
		t.Errorf("warnings = %#v", res.Warnings)
	}
}

func TestValidateCitationValidSection(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	out, err := runHandlerJSON(t, ValidateCitation, db, `{"citation": "In Force Act s 1"}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"valid":true`,
		`"provision_ref":"s1"`,
		`"normalized":"In Force Act 1. § (Section 1)"`,
		`"document_id":"doc-inforce"`,
		`"status":"in_force"`,
		`"warnings":[]`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
}

func TestValidateCitationSectionWord(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	out, err := runHandlerJSON(t, ValidateCitation, db, `{"citation": "In Force Act Section 1"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"provision_ref":"s1"`) || !strings.Contains(out, `"valid":true`) {
		t.Errorf("got %s", out)
	}
}

func TestValidateCitationProvisionNotFound(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	results, _, err := ValidateCitation(t.Context(), db, testArgs(t, `{"citation": "Section 999 In Force Act"}`))
	if err != nil {
		t.Fatal(err)
	}
	res, ok := results.(ValidateCitationResult)
	if !ok {
		t.Fatalf("unexpected results type %T", results)
	}
	if res.Valid {
		t.Error("expected valid=false")
	}
	if res.DocumentID != "doc-inforce" || res.DocumentTitle != "In Force Act" {
		t.Errorf("doc = %q/%q", res.DocumentID, res.DocumentTitle)
	}
	if len(res.Warnings) != 1 || res.Warnings[0] != `Provision "999. §" not found in In Force Act` {
		t.Errorf("warnings = %#v", res.Warnings)
	}
}

func TestValidateCitationStatusWarnings(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	out, err := runHandlerJSON(t, ValidateCitation, db, `{"citation": "Amended Act"}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `Note: This statute has been amended. Verify you are referencing the current version.`
	if !strings.Contains(out, want) || !strings.Contains(out, `"valid":true`) {
		t.Errorf("got %s", out)
	}

	out, err = runHandlerJSON(t, ValidateCitation, db, `{"citation": "Repealed Act"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "WARNING: This statute has been repealed.") {
		t.Errorf("got %s", out)
	}
}

func TestValidateCitationStatusWarningBeforeProvisionCheck(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	results, _, err := ValidateCitation(t.Context(), db, testArgs(t, `{"citation": "Repealed Act s 99"}`))
	if err != nil {
		t.Fatal(err)
	}
	res, ok := results.(ValidateCitationResult)
	if !ok {
		t.Fatalf("unexpected results type %T", results)
	}
	if res.Valid {
		t.Error("expected valid=false")
	}
	if len(res.Warnings) != 2 {
		t.Fatalf("warnings = %#v", res.Warnings)
	}
	if res.Warnings[0] != "WARNING: This statute has been repealed." {
		t.Errorf("warnings[0] = %q", res.Warnings[0])
	}
	if res.Warnings[1] != `Provision "99. §" not found in Repealed Act` {
		t.Errorf("warnings[1] = %q — status warning must come before provision check", res.Warnings[1])
	}
}

func TestValidateCitationMissingRequiredArg(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	_, _, err := ValidateCitation(t.Context(), db, testArgs(t, `{}`))
	if err == nil || err.Error() != `missing required argument "citation"` {
		t.Errorf("err = %v, want missing required argument", err)
	}
}

// mustInsert adds fixture rows to a storetest DB for the decree/annex tests.
func mustInsert(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("seed %q: %v", query, err)
	}
}

// decreeTestFixtures mirrors the real corpus shapes: a Korm. rendelet whose
// title carries the promulgation date, a plain § and an annex provision
// stored the way the ingest parser emits them (section "4. melléklet",
// provision_ref "s4mellklet").
func decreeTestFixtures(t *testing.T, db *sql.DB) {
	t.Helper()
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('hu-law-2009-210-20-22', 'statute',
		 '210/2009. (IX. 29.) Korm. rendelet a kereskedelmi tevékenységek végzésének feltételeiről', 'in_force')`)
	mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
		('hu-law-2009-210-20-22', 's1', '1', '1. §', 'A kereskedelmi tevékenység folytatása bejelentéshez kötött.'),
		('hu-law-2009-210-20-22', 's4mellklet', '4. melléklet', '4. melléklet',
		 'Vendéglátóhely üzlettípusok és azok jellemzői: Étterem, Büfé, Cukrászda.')`)
}

func TestValidateCitationDecreeSection(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	decreeTestFixtures(t, db)

	tests := []struct {
		name      string
		citation  string
		wantValid bool
		wantRef   string
	}{
		// The PR #20 follow-up: decree + section citations did not resolve at
		// all while document-only ones did.
		{name: "decree shorthand with section", citation: "210/2009. Korm. rendelet 1. §", wantValid: true, wantRef: "s1"},
		{name: "decree shorthand with date and section", citation: "210/2009. (IX. 29.) Korm. rendelet 1. §", wantValid: true, wantRef: "s1"},
		{name: "decree full title with section", citation: "210/2009. (IX. 29.) Korm. rendelet a kereskedelmi tevékenységek végzésének feltételeiről 1. §", wantValid: true, wantRef: "s1"},
		// The proven-nonexistent decree must answer not-found, not guess
		// (zero-hallucination contract), and so must a missing section.
		{name: "nonexistent decree number", citation: "73/2016. (XII. 2.) Korm. rendelet 2. §", wantValid: false},
		{name: "existing decree, missing section", citation: "210/2009. (IX. 29.) Korm. rendelet 99. §", wantValid: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			results, _, err := ValidateCitation(t.Context(), db, testArgs(t, `{"citation": "`+tc.citation+`"}`))
			if err != nil {
				t.Fatal(err)
			}
			res, ok := results.(ValidateCitationResult)
			if !ok {
				t.Fatalf("unexpected results type %T", results)
			}
			if res.Valid != tc.wantValid {
				t.Fatalf("valid = %v (warnings %#v), want %v", res.Valid, res.Warnings, tc.wantValid)
			}
			if tc.wantRef != "" && res.ProvisionRef != tc.wantRef {
				t.Errorf("provision_ref = %q, want %q", res.ProvisionRef, tc.wantRef)
			}
			if res.DocumentID != "" && res.DocumentID != "hu-law-2009-210-20-22" {
				t.Errorf("document_id = %q", res.DocumentID)
			}
		})
	}
}

// citationFixtures adds a law whose title cites a section, an amending law, a
// treaty with Roman articles and the Fundamental Law.
func citationFixtures(t *testing.T, db *sql.DB) {
	t.Helper()
	decreeTestFixtures(t, db)
	for _, q := range []string{
		`INSERT INTO legal_documents (id, type, title, status) VALUES
			('hu-law-2012-1-00-00', 'statute', '2012. évi I. törvény a munka törvénykönyvéről', 'in_force'),
			('hu-law-2013-5-00-00', 'statute', '2013. évi V. törvény a Polgári Törvénykönyvről', 'in_force'),
			('hu-law-2019-7-00-00', 'statute', '2019. évi VII. törvény a 2012. évi I. törvény 3. §-ának módosításáról', 'in_force'),
			('hu-law-2006-75-00-00', 'statute', '2006. évi LXXV. törvény az ENSZ Szervezete (FAO) keretében kelt egyezményről', 'in_force'),
			('hu-law-1876-2-00-00', 'statute', '1876. évi II. törvénycikk a méter-mérték ügyében', 'in_force'),
			('hu-law-2011-4301-02-00', 'statute', 'Magyarország Alaptörvénye (2011. április 25.)', 'in_force')`,
		`INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
			('hu-law-2012-1-00-00', 's116', '116', '116. §', 'x'),
			('hu-law-2013-5-00-00', 's622', '6:22', '6:22. §', 'x'),
			('hu-law-2019-7-00-00', 's5', '5', '5. §', 'x'),
			('hu-law-2006-75-00-00', 's1', '1', '1. §', 'x'),
			('hu-law-1876-2-00-00', 'si', 'I', 'I. Cikk', 'x'),
			('hu-law-1876-2-00-00', 's2', '2', '2. §', 'x'),
			('hu-law-2011-4301-02-00', 'sibetu', 'I)', 'I) Cikk', 'x'),
			('hu-law-2011-4301-02-00', 'sbbetu', 'B)', 'B) Cikk', 'x'),
			('hu-law-2011-4301-02-00', 'si', 'I', 'I. Cikk', 'x'),
			('hu-law-2011-4301-02-00', 's5', '5', '5. Cikk', 'x')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func validate(t *testing.T, db *sql.DB, citation string) ValidateCitationResult {
	t.Helper()
	got, _, err := ValidateCitation(t.Context(), db, map[string]any{"citation": citation})
	if err != nil {
		t.Fatal(err)
	}
	return got.(ValidateCitationResult)
}

func TestValidateCitationForms(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	citationFixtures(t, db)
	for _, tt := range []struct{ citation, doc, ref string }{ // ref "" = not valid
		// Read before this change; must stay the same.
		{"2012. évi I. törvény 116. §", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény 116. § (2) bekezdés a) pont", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény 116.§-a szerint", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény 999. §", "hu-law-2012-1-00-00", ""},
		{"hu-law-2012-1-00-00 s116", "hu-law-2012-1-00-00", "s116"},
		{"hu-law-2013-5-00-00 6:22", "hu-law-2013-5-00-00", "s622"},

		{"2012. évi I. törvény a munka törvénykönyvéről 116. §", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény a munka törvénykönyvéről 116. § (2) bekezdés a) pontja", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény a munka törvénykönyvéről 999. §", "hu-law-2012-1-00-00", ""},
		{"2012. évi I. törvény (Mt.) 116. §", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény (Mt.) 116. §-ának (1)-(3) bekezdése", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény 116 §", "hu-law-2012-1-00-00", "s116"},
		{"2012. évi I. törvény 999 §", "hu-law-2012-1-00-00", ""},
		{"hu-law-2012-1-00-00 116. §", "hu-law-2012-1-00-00", "s116"},
		{"hu-law-2012-1-00-00 999. §", "hu-law-2012-1-00-00", ""},
		{"2013. évi V. törvény a Polgári Törvénykönyvről 6:22. §", "hu-law-2013-5-00-00", "s622"},
		{"1876. évi II. törvény I. cikk", "hu-law-1876-2-00-00", "si"},
		{"1876. évi II. törvénycikk I. cikk", "hu-law-1876-2-00-00", "si"},
		{"1876. évi II. törvénycikk 2. §", "hu-law-1876-2-00-00", "s2"},
		{"1876. évi II. törvény-czikk 2. §", "hu-law-1876-2-00-00", "s2"},
		{"1876. évi II. törvény V. cikk", "hu-law-1876-2-00-00", ""},
		{"210/2009. Korm. rendelet 1. § (2) bekezdés", "hu-law-2009-210-20-22", "s1"},
		{"210/2009. Korm. rendelet 99. § (2) bekezdés", "hu-law-2009-210-20-22", ""},

		// A title that cites another law, and the section after it.
		{"2019. évi VII. törvény a 2012. évi I. törvény 3. §-ának módosításáról 5. §", "hu-law-2019-7-00-00", "s5"},
		{"2019. évi VII. törvény a 2012. évi I. törvény 3. §-ának módosításáról 9. §", "hu-law-2019-7-00-00", ""},

		{"2006. évi LXXV. törvény az ENSZ Szervezete (FAO) keretében kelt egyezményről 1. §", "hu-law-2006-75-00-00", "s1"},
		{"2006. évi LXXV. törvény az ENSZ Szervezete keretében kelt egyezményről 1. §", "hu-law-2006-75-00-00", "s1"},

		{"Alaptörvény B) cikk", statute.FundamentalLawID, "sbbetu"},
		{"Az Alaptörvény I) cikke", statute.FundamentalLawID, "sibetu"},
		{"Alaptörvény I. cikk (1) bekezdés", statute.FundamentalLawID, "si"},
		{"alaptörvény, i. cikk", statute.FundamentalLawID, "si"},
		{"Magyarország Alaptörvénye (2011. április 25.) 5. cikk", statute.FundamentalLawID, "s5"},
		{"hu-law-2011-4301-02-00 B) cikk", statute.FundamentalLawID, "sbbetu"},
		{"hu-law-2011-4301-02-00 I. cikk", statute.FundamentalLawID, "si"},
		{"hu-law-2011-4301-02-00 999. cikk", statute.FundamentalLawID, ""},
		{"Alaptörvény Z) cikk", statute.FundamentalLawID, ""},
		{"Alaptörvény B. cikk", statute.FundamentalLawID, ""},
		{"Alaptörvény 999. cikk", statute.FundamentalLawID, ""},
		{"Alaptörvény 5. §", "", ""}, // it has articles, no sections
	} {
		r := validate(t, db, tt.citation)
		if r.Valid != (tt.ref != "") || r.ProvisionRef != tt.ref || r.DocumentID != tt.doc {
			t.Errorf("%q: %+v, want %s %q", tt.citation, r, tt.doc, tt.ref)
		}
	}
	const want = "Magyarország Alaptörvénye (2011. április 25.) B) cikk (Article B)"
	if r := validate(t, db, "Alaptörvény B) cikk"); r.Normalized != want {
		t.Errorf("normalized = %q, want %q", r.Normalized, want)
	}
}

// A citation is never "valid" for the law alone when it names a section that
// was not understood.
func TestValidateCitationUnreadSection(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	citationFixtures(t, db)
	for _, citation := range []string{
		"2012. évi I. törvény 116-118. §",
		"2012. évi I. törvény §",
		"hu-law-2012-1-00-00 116-118. §",
		"hu-law-2011-4301-02-00 cikk",
		// 6:22 is cited from the second law, not from the first.
		"2012. évi I. törvény és a 2013. évi V. törvény 6:22. §",
		"2012. évi I. törvény 116-118. § és 116. §",
		"2012. évi I. törvény és a Ptk. 116. §",
		"2012. évi I. törvény a Polgári Törvénykönyvről 116. §", // not its title
	} {
		r := validate(t, db, citation)
		if r.Valid || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "could not be read") {
			t.Errorf("%q: %+v, want not valid with a warning", citation, r)
		}
	}
	for citation, doc := range map[string]string{
		"2012. évi I. törvény": "hu-law-2012-1-00-00",
		"2019. évi VII. törvény a 2012. évi I. törvény 3. §-ának módosításáról":  "hu-law-2019-7-00-00",
		"2019. évi VII. törvény  a 2012. ÉVI I. törvény 3. §-ának módosításáról": "hu-law-2019-7-00-00",
		"1876. évi II. törvénycikk": "hu-law-1876-2-00-00",
	} {
		if r := validate(t, db, citation); !r.Valid || r.DocumentID != doc || r.ProvisionRef != "" {
			t.Errorf("%q: %+v, want %s to be valid", citation, r, doc)
		}
	}
}

// annexFixtures adds annexes to the laws of citationFixtures, and titles that
// mention an annex of another law.
func annexFixtures(t *testing.T, db *sql.DB) {
	t.Helper()
	citationFixtures(t, db)
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('hu-law-2020-9-00-00', 'statute', '2020. évi IX. törvény a 2012. évi I. törvény 1. melléklete (díjak) módosításáról', 'in_force'),
		('hu-law-1959-4-00-00', 'statute', '1959. IV. TÖRVÉNY a Polgári Törvénykönyvről', 'in_force'),
		('hu-law-1995-7-20-2e', 'statute', '7/1995. (II. 1.) FM rendelet a borokról', 'in_force'),
		('hu-law-2001-8-20-22', 'statute', '8/2001. (I. 5.) Korm. rendelet az Egyezmény 1. melléklete hatálybalépéséről', 'in_force'),
		('hu-law-2002-9-20-22', 'statute', '9/2002. (I. 5.) Korm. rendelet a 3/1990. (I. 1.) MT rendelet módosításáról', 'in_force'),
		('shared-1', 'statute', '6/2017. (XII. 20.) BM rendelet az 1. melléklet közzétételéről', 'in_force'),
		('shared-2', 'statute', '6/2017. (XII. 20.) BM rendelet Az 1. melléklet közzétételéről', 'in_force')`)
	mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
		('hu-law-2012-1-00-00', 's1mellklet', '1. melléklet', '1. melléklet', 'x'),
		('hu-law-2012-1-00-00', 's3amellklet', '3/A. melléklet', '3/A. melléklet', 'x'),
		('hu-law-2020-9-00-00', 's1mellklet', '1. melléklet', '1. melléklet', 'x'),
		('hu-law-2020-9-00-00', 's2mellklet', '2. melléklet', '2. melléklet', 'x'),
		('hu-law-1959-4-00-00', 's1mellklet', '1. melléklet', '1. melléklet', 'x'),
		('hu-law-1995-7-20-2e', 's3amellklet', '3A. melléklet', '3A. melléklet', 'x'),
		('hu-law-2001-8-20-22', 's1mellklet', '1. melléklet', '1. melléklet', 'x'),
		('hu-law-2001-8-20-22', 's2mellklet', '2. melléklet', '2. melléklet', 'x'),
		('hu-law-2002-9-20-22', 's1mellklet', '1. melléklet', '1. melléklet', 'x')`)
}

func TestValidateCitationAnnex(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	annexFixtures(t, db)

	// Every way to write an annex, after every way to name its document.
	const mt, wine = "hu-law-2012-1-00-00", "hu-law-1995-7-20-2e"
	for _, law := range []struct{ name, doc, number, ref string }{
		{"2012. évi I. törvény", mt, "1", "s1mellklet"},
		{"2012. évi I. törvény", mt, "3/A", "s3amellklet"},
		{"2012. évi I. törvény,", mt, "3/a", "s3amellklet"},
		{"2012. évi I. törvény a munka törvénykönyvéről", mt, "1", "s1mellklet"},
		{"2012. évi I. törvény (Mt.)", mt, "1", "s1mellklet"},
		{mt, mt, "1", "s1mellklet"},
		{"7/1995. FM rendelet", wine, "3/A", "s3amellklet"},
		{"7/1995. (II. 1.) FM rendelet", wine, "3A", "s3amellklet"},
		{"7/1995. (II. 1.) FM rendelet a borokról", wine, "3/A", "s3amellklet"},
		{wine, wine, "3/A", "s3amellklet"},
	} {
		for _, form := range []string{
			". melléklet", ". számú melléklet", ". melléklete", ". számú melléklete", " melléklet", ". MELLÉKLET",
			". melléklet 2. pont", ". melléklete, 3. §", ". melléklet 2. pontja és 99. melléklet",
		} {
			citation := law.name + " " + law.number + form
			if r := validate(t, db, citation); !r.Valid || r.DocumentID != law.doc || r.ProvisionRef != law.ref {
				t.Errorf("%q: %+v, want %s %s", citation, r, law.doc, law.ref)
			}
			citation = law.name + " 98" + form
			if r := validate(t, db, citation); r.Valid || r.DocumentID != law.doc ||
				len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], `"98. melléklet" not found`) {
				t.Errorf("%q: %+v, want no such annex in %s", citation, r, law.doc)
			}
		}
	}

	const amending = "2020. évi IX. törvény a 2012. évi I. törvény 1. melléklete (díjak) módosításáról"
	const treaty = "8/2001. (I. 5.) Korm. rendelet az Egyezmény 1. melléklete hatálybalépéséről"
	for _, tt := range []struct {
		citation, doc, ref string
		valid              bool
	}{
		// The annex in a title is not the cited one.
		{amending, "hu-law-2020-9-00-00", "", true},
		{"2020. évi IX. törvény a 2012. évi I. törvény 1. melléklete módosításáról", "hu-law-2020-9-00-00", "", true},
		{amending + " 2. melléklet", "hu-law-2020-9-00-00", "s2mellklet", true},
		{amending + " 2. melléklet 1. pont és 5. melléklet", "hu-law-2020-9-00-00", "s2mellklet", true},
		{"2020. évi IX. törvény 1. melléklet", "hu-law-2020-9-00-00", "s1mellklet", true},
		{treaty, "hu-law-2001-8-20-22", "", true},
		{"8/2001. Korm. rendelet az Egyezmény 1. melléklete hatálybalépéséről", "hu-law-2001-8-20-22", "", true},
		{treaty + " 2. melléklet", "hu-law-2001-8-20-22", "s2mellklet", true},
		{treaty + " 9. melléklet", "hu-law-2001-8-20-22", "", false},
		{treaty + " szóló", "", "", false},
		{"6/2017. (XII. 20.) BM rendelet Az 1. melléklet közzétételéről", "shared-2", "", true},

		// The number finds the law, although the title writes it differently.
		{"1959. évi IV. törvény 1. melléklet", "hu-law-1959-4-00-00", "s1mellklet", true},
		{"1959. évi IV. törvény 9. melléklet", "hu-law-1959-4-00-00", "", false},

		// The section right after the law comes first.
		{"2012. évi I. törvény 116. § és 1. melléklet", mt, "s116", true},
		// Not an annex of the document that mentions the decree.
		{"3/1990. (I. 1.) MT rendelet 1. melléklet", "", "", false},
		{"73/2016. (XII. 2.) Korm. rendelet 1. melléklet", "", "", false},
		{"2099. évi I. törvény 1. melléklet", "", "", false},
	} {
		if r := validate(t, db, tt.citation); r.Valid != tt.valid || r.DocumentID != tt.doc || r.ProvisionRef != tt.ref {
			t.Errorf("%q: %+v, want %v %s %q", tt.citation, r, tt.valid, tt.doc, tt.ref)
		}
	}

	const want = "2012. évi I. törvény a munka törvénykönyvéről 1. melléklet (Annex 1)"
	if r := validate(t, db, "2012. évi I. törvény 1. számú melléklete"); r.Normalized != want {
		t.Errorf("normalized = %q, want %q", r.Normalized, want)
	}
}

// Resolutions and instructions are read like decrees.
func TestValidateCitationResolution(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	annexFixtures(t, db)
	const (
		energy   = "hu-law-2006-23-b0-0l"
		church   = "hu-law-1989-107027-30-2b"
		ferry    = "hu-law-2020-1936-30-22"
		amending = "hu-law-2011-4-b0-0a"
		court    = "hu-law-2012-25-30-75"

		amendingTitle = "4/2011. (V. 6.) BM utasítás a 2/2010. (I. 5.) BM utasítás módosításáról és az Egyezmény 1. melléklete, 3. §-a végrehajtásáról"
		courtTitle    = "25/2012. (V. 18.) AB határozat a 2006. évi LXV. törvény 1. § (6) bekezdéséről"
	)
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('`+energy+`', 'statute', '23/2006. (MK 120.) GKM utasítás a Magyar Energia Hivatal Szabályzatáról', 'in_force'),
		('`+church+`', 'statute', '107027/1989. (XI. 22.) MM határozat az Evangéliumi Szabad Eklézsiáról', 'in_force'),
		('`+ferry+`', 'statute', 'A Kormány 1936/2020. (XII. 17.) Korm. határozata a kompkapcsolatról', 'in_force'),
		('`+amending+`', 'statute', '`+amendingTitle+`', 'in_force'),
		('`+court+`', 'statute', '`+courtTitle+`', 'in_force')`)
	for _, doc := range []string{energy, church, ferry, amending, court} {
		mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
			('`+doc+`', 's1', '1', '1. §', 'x'),
			('`+doc+`', 's5a', '5/A', '5/A. §', 'x'),
			('`+doc+`', 's1mellklet', '1. melléklet', '1. melléklet', 'x')`)
	}

	for _, law := range []struct{ name, doc string }{
		{"23/2006. (MK 120.) GKM utasítás", energy},
		{"23/2006. GKM utasítás", energy},
		{"23/2006. (MK 120.) GKM utasítás a Magyar Energia Hivatal Szabályzatáról", energy},
		{energy, energy},
		{"107027/1989. (XI. 22.) MM határozat", church},
		{"107027/1989. MM HATÁROZAT", church},
		{"107027/1989. (XI. 22.) MM határozat az Evangéliumi Szabad Eklézsiáról", church},
		{church, church},
		{"1936/2020. (XII. 17.) Korm. határozat", ferry}, // the issuer comes first in the title
		{"4/2011. (V. 6.) BM utasítás", amending},
		{amendingTitle, amending},
		{courtTitle, court},
	} {
		for section, ref := range map[string]string{
			"1. §": "s1", "5/A. §": "s5a", "1. § (2) bekezdés a) pont": "s1", "98. §": "", "98. § (2) bekezdés": "",
			"1. melléklet": "s1mellklet", "1. számú melléklete 2. pont": "s1mellklet", "98. melléklet": "",
		} {
			citation := law.name + " " + section
			if r := validate(t, db, citation); r.Valid != (ref != "") || r.DocumentID != law.doc || r.ProvisionRef != ref {
				t.Errorf("%q: %+v, want %s %q", citation, r, law.doc, ref)
			}
		}
	}

	// The section or annex in a title is not the cited one, not even at its end.
	for citation, doc := range map[string]string{
		amendingTitle: amending,
		courtTitle:    court,
	} {
		if r := validate(t, db, citation); !r.Valid || r.DocumentID != doc || r.ProvisionRef != "" {
			t.Errorf("%q: %+v, want only the document", citation, r)
		}
	}
	const undated = "25/2012. AB határozat a 2006. évi LXV. törvény 1. § (6) bekezdéséről"
	if r := validate(t, db, undated); r.DocumentID != court || r.ProvisionRef != "" {
		t.Errorf("%q: %+v, want no section of %s", undated, r, court)
	}
	// Not in the database. The section is not one of the document that
	// mentions the instruction.
	for _, citation := range []string{
		"2/2010. (I. 5.) BM utasítás 1. §", "2/2010. (I. 5.) BM utasítás 1. § (2) bekezdés",
		"2/2010. (I. 5.) BM utasítás 1. melléklet", "73/2016. (XII. 2.) Korm. határozat 1. §",
	} {
		if r := validate(t, db, citation); r.Valid || r.DocumentID != "" {
			t.Errorf("%q: %+v, want not found", citation, r)
		}
	}
}

// What the tools return as provision_ref can be cited after the database ID.
func TestValidateCitationStoredRef(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	annexFixtures(t, db)
	mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
		('hu-law-2012-1-00-00', 's11a', '11/A', '11/A. §', 'x'),
		('hu-law-2013-5-00-00', 's22', '2:2', '2:2. §', 'x'),
		('hu-law-2013-5-00-00', 'sptk1', 'Ptk1', 'Ptk1. §', 'x'),
		('hu-law-1876-2-00-00', 's3', '3', '3. §', 'x'),
		('hu-law-1876-2-00-00', 's3cikk', '3. cikk', '3. Cikk', 'x'),
		('hu-law-2002-9-20-22', 'sii', 'II', 'II', 'x'),
		('hu-law-1995-7-20-2e', 's1', '1', '1. §', 'x')`)
	for _, tt := range []struct{ doc, ref, normalized string }{
		{"hu-law-2012-1-00-00", "s11a", "11/A. § (Section 11/A)"},
		{"hu-law-2012-1-00-00", "s116", "116. § (Section 116)"},
		{"hu-law-2012-1-00-00", "s1mellklet", "1. melléklet (Annex 1)"},
		{"hu-law-2012-1-00-00", "s3amellklet", "3/A. melléklet (Annex 3/A)"},
		{"hu-law-2013-5-00-00", "s622", "6:22. § (Section 6:22)"},
		{"hu-law-2013-5-00-00", "s22", "2:2. § (Section 2:2)"},
		{"hu-law-2013-5-00-00", "sptk1", "Ptk1. § (Section Ptk1)"},
		{"hu-law-1876-2-00-00", "si", "I. cikk (Article I)"},
		{"hu-law-1876-2-00-00", "s3", "3. § (Section 3)"},
		{"hu-law-1876-2-00-00", "s3cikk", "3. cikk (Article 3)"},
		{"hu-law-2011-4301-02-00", "sbbetu", "B) cikk (Article B)"},
		{"hu-law-2011-4301-02-00", "s5", "5. cikk (Article 5)"},
		{"hu-law-2002-9-20-22", "sii", "sii (Provision sii)"}, // a point: neither § nor article
		{"hu-law-1995-7-20-2e", "s1", "1. § (Section 1)"},
	} {
		for _, citation := range []string{tt.doc + " " + tt.ref, tt.doc + ", " + strings.ToUpper(tt.ref)} {
			r := validate(t, db, citation)
			if !r.Valid || r.DocumentID != tt.doc || r.ProvisionRef != tt.ref || r.Normalized != r.DocumentTitle+" "+tt.normalized {
				t.Errorf("%q: %+v, want %s %q", citation, r, tt.ref, tt.normalized)
			}
		}
	}
	for _, citation := range []string{
		"hu-law-2012-1-00-00 s9999a", "hu-law-2012-1-00-00 s9999", "hu-law-2012-1-00-00 s99mellklet",
		"hu-law-2012-1-00-00 sbbetu", "hu-law-2013-5-00-00 s99999", "hu-law-1995-7-20-2e s9999b",
	} {
		r := validate(t, db, citation)
		if r.Valid || r.DocumentID == "" || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "not found in") {
			t.Errorf("%q: %+v, want no such provision", citation, r)
		}
	}
}

// Text after a database ID, or an annex after a law, that was not understood.
func TestValidateCitationUnreadText(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	annexFixtures(t, db)
	for _, citation := range []string{
		"hu-law-2012-1-00-00 anything",
		"hu-law-2012-1-00-00 (anything)",
		"hu-law-2012-1-00-00 munka",
		"hu-law-2012-1-00-00 11a",
		"hu-law-2012-1-00-001",
		"hu-law-1995-7-20-2e anything",
		"hu-law-2012-1-00-00 1. mellékletének",
		"2012. évi I. törvény 1. mellékletének 2. pontja",
		"2012. évi I. törvény 1-2. melléklet",
		"2012. évi I. törvény melléklete",
		"2012. évi I. törvény (melléklet)",
		"a 2012. évi I. törvény 1. melléklete",
		"Alaptörvény 1. melléklet",
	} {
		if r := validate(t, db, citation); r.Valid {
			t.Errorf("%q: %+v, want not valid", citation, r)
		}
	}
	for _, citation := range []string{
		"hu-law-2012-1-00-00", "hu-law-2012-1-00-00.", "hu-law-1995-7-20-2e",
		"hu-law-2012-1-00-00 2012. évi I. törvény a munka törvénykönyvéről",
	} {
		if r := validate(t, db, citation); !r.Valid || r.ProvisionRef != "" {
			t.Errorf("%q: %+v, want the law to be valid", citation, r)
		}
	}
}

// A document that is not in the database is not the one that mentions it.
func TestValidateCitationMissingDocument(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	annexFixtures(t, db)
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('hu-law-1992-2-00-00', 'statute', '1992. évi II. törvény az 1992. évi I. törvény, a 4/1990. (I. 1.) MT rendelet 1. melléklete, az 5/1990. (I. 1.) BM utasítás 1. §-a és a 6/1990. (I. 1.) OGY határozat módosításáról', 'in_force'),
		('hu-law-2003-1-20-22', 'statute', '1/2003. (I. 5.) Korm. rendelet a 2012. évi I. törvény 1. §', 'in_force')`)
	mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
		('hu-law-1992-2-00-00', 's1', '1', '1. §', 'x'),
		('hu-law-1992-2-00-00', 's1mellklet', '1. melléklet', '1. melléklet', 'x'),
		('hu-law-2003-1-20-22', 's1', '1', '1. §', 'x')`)
	for _, document := range []string{
		"1992. évi I. törvény", "4/1990. (I. 1.) MT rendelet", "5/1990. (I. 1.) BM utasítás", "6/1990. (I. 1.) OGY határozat",
	} {
		for _, section := range []string{"", " 1. §", " 1. §-a", " 1. § (2) bekezdés", " 1. melléklet", " 1. melléklete"} {
			if r := validate(t, db, document+section); r.Valid || r.DocumentID != "" ||
				len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "Document not found") {
				t.Errorf("%q: %+v, want not found", document+section, r)
			}
		}
	}
	if r := validate(t, db, "1959. évi IV. törvény"); !r.Valid || r.DocumentID != "hu-law-1959-4-00-00" {
		t.Errorf("law with another spelling: %+v", r)
	}
	// The section at the end of a decree's title is not a cited one.
	const title = "1/2003. (I. 5.) Korm. rendelet a 2012. évi I. törvény 1. §"
	if r := validate(t, db, title); !r.Valid || r.ProvisionRef != "" {
		t.Errorf("%q: %+v, want only the document", title, r)
	}
}

// "1. §" cites a section. A point of a resolution and an article of a treaty
// with that number are something else.
func TestValidateCitationSectionMark(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('hu-law-2001-1001-30-22', 'statute', '1001/2001. (I. 5.) Korm. határozat egyes feladatokról', 'in_force'),
		('hu-law-2002-2-00-00', 'statute', '2002. évi II. törvény az Egyezmény kihirdetéséről', 'in_force')`)
	mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
		('hu-law-2001-1001-30-22', 's1', '1', '1', 'x'),
		('hu-law-2002-2-00-00', 's13', '13', '13. Cikk', 'x'),
		('hu-law-2002-2-00-00', 's3cikk', '3. cikk', '3. Cikk', 'x'),
		('hu-law-2002-2-00-00', 's3', '3', '3. §', 'x'),
		('hu-law-2002-2-00-00', 's4', '4', '4. Cikk', 'x')`)

	const (
		resolution = "1001/2001. (I. 5.) Korm. határozat"
		law        = "2002. évi II. törvény"
	)
	for _, tt := range []struct{ citation, warning string }{
		{resolution + " 1. §", `s1`},
		{"1001/2001. Korm. határozat 1. § (2) bekezdés", `s1`},
		{resolution + " egyes feladatokról 1. §", `s1`},
		{"hu-law-2001-1001-30-22 1. §", `s1`},
		{"hu-law-2001-1001-30-22 1 § (1) bekezdés", `s1`},
		{law + " 4. §", `"4. cikk"`},
		{law + " 4 §", `"4. cikk"`},
		{law + " az Egyezmény kihirdetéséről 4. §", `"4. cikk"`},
		{"hu-law-2002-2-00-00 4. §", `"4. cikk"`},
	} {
		r := validate(t, db, tt.citation)
		if r.Valid || r.DocumentID == "" || r.ProvisionRef != "" || len(r.Warnings) != 1 ||
			!strings.Contains(r.Warnings[0], "not found in") || !strings.Contains(r.Warnings[0], tt.warning) {
			t.Errorf("%q: %+v, want not valid and a warning with %s", tt.citation, r, tt.warning)
		}
	}
	for _, tt := range []struct{ citation, ref string }{
		{law + " 3. §", "s3"},
		{"hu-law-2002-2-00-00 3. §", "s3"},
		{law + " 1:3. §", "s3"}, // the book is dropped; article 13 is stored first
		{law + " 3. cikk", "s3cikk"},
		{law + " 4. cikk", "s4"},
		{"hu-law-2002-2-00-00 s4", "s4"},
		{"hu-law-2002-2-00-00 4", "s4"},
		{law + " Section 4", "s4"},
		{"hu-law-2001-1001-30-22 s1", "s1"},
		{"hu-law-2001-1001-30-22 1", "s1"},
		{"Section 1 " + resolution, "s1"},
	} {
		if r := validate(t, db, tt.citation); !r.Valid || r.ProvisionRef != tt.ref || len(r.Warnings) != 0 {
			t.Errorf("%q: %+v, want %s", tt.citation, r, tt.ref)
		}
	}
	// Without "§" the normalized citation must not be one that is refused above.
	const treaty, point = "hu-law-2002-2-00-00", "hu-law-2001-1001-30-22"
	for citation, want := range map[string]string{
		point + " 1":                    "s1 (Provision s1)",
		point + " s1":                   "s1 (Provision s1)",
		"Section 1 " + resolution:       "s1 (Provision s1)",
		treaty + " 4":                   "4. cikk (Article 4)",
		treaty + " s4":                  "4. cikk (Article 4)",
		law + " Section 4":              "4. cikk (Article 4)",
		treaty + " 3":                   "3. § (Section 3)",
		"Section 4 " + law + " és 9. §": "4. cikk (Article 4)",
	} {
		if r := validate(t, db, citation); !r.Valid || r.Normalized != r.DocumentTitle+" "+want {
			t.Errorf("%q: normalized = %q, want … %s", citation, r.Normalized, want)
		}
		label, _, _ := strings.Cut(want, " (")
		got, _, err := FormatCitation(t.Context(), db, map[string]any{"citation": citation, "format": "pinpoint"})
		if err != nil {
			t.Fatal(err)
		}
		if r := got.(FormatCitationResult); r.Formatted != label {
			t.Errorf("%q: formatted = %q, want %q", citation, r.Formatted, label)
		}
	}
	// A number that the document does not have gets no such hint.
	if r := validate(t, db, resolution+" 9. §"); r.Valid || len(r.Warnings) != 1 || strings.Contains(r.Warnings[0], "number") {
		t.Errorf("missing number: %+v", r)
	}
}

// Only the first section or annex is checked. A warning says so when the
// citation names further ones.
func TestValidateCitationFurtherSections(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	annexFixtures(t, db)
	const (
		instruction    = "hu-law-2006-23-b0-0l"
		resolution     = "hu-law-2012-25-30-75"
		amending       = "hu-law-2021-8-00-00"
		resolutionName = "25/2012. (V. 18.) AB határozat a 2006. évi LXV. törvény 1. § (6) bekezdéséről és 2. §-áról"
		amendingName   = "2021. évi VIII. törvény a 2012. évi I. törvény 1. §, 3. §-ának és 1. mellékletének módosításáról"
	)
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('`+instruction+`', 'statute', '23/2006. (MK 120.) GKM utasítás a Szabályzatról', 'repealed'),
		('`+resolution+`', 'statute', '`+resolutionName+`', 'in_force'),
		('`+amending+`', 'statute', '`+amendingName+`', 'in_force')`)
	for _, doc := range []string{"hu-law-2012-1-00-00", "hu-law-1995-7-20-2e", instruction, resolution, amending} {
		mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
			('`+doc+`', 's5a', '5/A', '5/A. §', 'x'),
			('`+doc+`', 's7mellklet', '7. melléklet', '7. melléklet', 'x')`)
	}

	warned := func(r ValidateCitationResult, checked string) bool {
		n := 0
		for _, w := range r.Warnings {
			if strings.Contains(w, "was checked") && strings.Contains(w, `"`+checked+`"`) {
				n++
			}
		}
		return n == 1
	}
	documents := []struct{ name, doc string }{
		{"2012. évi I. törvény", "hu-law-2012-1-00-00"},
		{"2012. évi I. törvény a munka törvénykönyvéről", "hu-law-2012-1-00-00"},
		{"2012. évi I. törvény (Mt.)", "hu-law-2012-1-00-00"},
		{"hu-law-2012-1-00-00", "hu-law-2012-1-00-00"},
		{"7/1995. FM rendelet", "hu-law-1995-7-20-2e"},
		{"7/1995. (II. 1.) FM rendelet a borokról", "hu-law-1995-7-20-2e"},
		{"hu-law-1995-7-20-2e", "hu-law-1995-7-20-2e"},
		{"23/2006. (MK 120.) GKM utasítás", instruction},
		{"23/2006. (MK 120.) GKM utasítás a Szabályzatról", instruction},
		{"25/2012. (V. 18.) AB határozat", resolution},
		{resolutionName, resolution},
		{resolution, resolution},
		{amendingName, amending},
		{amending, amending},
	}
	for _, d := range documents {
		statusWarnings := 0
		if d.doc == instruction {
			statusWarnings = 1
		}
		for _, tt := range []struct{ sections, checked, ref string }{
			{"5/A. § és 9999. §", "5/A. §", "s5a"},
			{"5/A. §, 6. §", "5/A. §", "s5a"},
			{"5/A. §; 6. § és 7. §", "5/A. §", "s5a"},
			{"5/A. § - 6. §", "5/A. §", "s5a"},
			{"5/A. § 6. §", "5/A. §", "s5a"},
			{"5/A. § (2) bekezdés a) pont és 6. § (1) bekezdés", "5/A. §", "s5a"},
			{"5/A. § és 1. melléklet", "5/A. §", "s5a"},
			{"5/A. § és 3. cikk", "5/A. §", "s5a"},
			{"5/A. § és a Ptk. 6:22. §", "5/A. §", "s5a"},
			{"7. melléklet és 8. melléklet", "7. melléklet", "s7mellklet"},
			{"7. melléklet 2. pont és 8. számú melléklete", "7. melléklet", "s7mellklet"},
			{"7. melléklet, 5/A. §", "7. melléklet", "s7mellklet"},
		} {
			citation := d.name + " " + tt.sections
			r := validate(t, db, citation)
			if !r.Valid || r.DocumentID != d.doc || r.ProvisionRef != tt.ref || len(r.Warnings) != 1+statusWarnings || !warned(r, tt.checked) {
				t.Errorf("%q: %+v, want %s and a warning", citation, r, tt.ref)
			}
		}
		for _, tt := range []struct{ sections, ref string }{
			{"", ""},
			{"5/A. §", "s5a"},
			{"5/A. § (2) bekezdés a) pont", "s5a"},
			{"7. melléklet", "s7mellklet"},
			{"7. melléklet 2. pont", "s7mellklet"},
		} {
			citation := strings.TrimSpace(d.name + " " + tt.sections)
			if r := validate(t, db, citation); !r.Valid || r.DocumentID != d.doc || r.ProvisionRef != tt.ref || len(r.Warnings) != statusWarnings {
				t.Errorf("%q: %+v, want %q without a warning", citation, r, tt.ref)
			}
		}
		// The first section decides whether the citation is valid.
		citation := d.name + " 9999. § és 5/A. §"
		if r := validate(t, db, citation); r.Valid || r.DocumentID != d.doc || !strings.Contains(strings.Join(r.Warnings, " "), `"9999. §" not found`) {
			t.Errorf("%q: %+v, want no such section", citation, r)
		}
	}

	for _, tt := range []struct{ citation, checked, ref string }{
		{"Alaptörvény I. cikk és II. cikk", "I. cikk", "si"},
		{"Alaptörvény B) cikk, C) cikk", "B) cikk", "sbbetu"},
		{"1876. évi II. törvénycikk 2. §-a és 3. §-a", "2. §", "s2"},
		{"Section 116 2012. évi I. törvény és 5. §", "116. §", "s116"},
	} {
		if r := validate(t, db, tt.citation); !r.Valid || r.ProvisionRef != tt.ref || len(r.Warnings) != 1 || !warned(r, tt.checked) {
			t.Errorf("%q: %+v, want %s and a warning", tt.citation, r, tt.ref)
		}
	}
	// "törvénycikk" is a kind of law, and the title is behind the section.
	for _, citation := range []string{
		"1876. évi II. törvénycikk 2. §", "Section 5 2019. évi VII. törvény a 2012. évi I. törvény 3. §-ának módosításáról",
	} {
		if r := validate(t, db, citation); !r.Valid || r.ProvisionRef == "" || len(r.Warnings) != 0 {
			t.Errorf("%q: %+v, want no warning", citation, r)
		}
	}
	// A title that mentions several sections, in full and behind a section.
	const noticeName = "3/2026. (VI. 5.) KÜM közlemény a 450/2024. (XII. 23.) Korm. rendelet 1. § (2) bekezdése, valamint 2. § (2) bekezdése alkalmazásáról"
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES ('hu-law-2026-3-40-06', 'statute', '`+noticeName+`', 'in_force')`)
	mustInsert(t, db, `INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES ('`+amending+`', 's5', '5', '5. §', 'x')`)
	for citation, ref := range map[string]string{noticeName: "", "Section 5 " + amendingName: "s5"} {
		if r := validate(t, db, citation); !r.Valid || r.ProvisionRef != ref || len(r.Warnings) != 0 {
			t.Errorf("%q: %+v, want %q without a warning", citation, r, ref)
		}
	}
	// A title cut off at a section that it mentions. Only that of a decree, a
	// resolution or an instruction is known to go on.
	for citation, checked := range map[string]string{
		noticeName[:strings.Index(noticeName, " (2) bekezdése,")]:          `"1. §" not found`,
		"2021. évi VIII. törvény a 2012. évi I. törvény 1. §":              `"1. §" not found`,
		"25/2012. (V. 18.) AB határozat a 2006. évi LXV. törvény 1. § (6)": "",
	} {
		if r := validate(t, db, citation); r.Valid != (checked == "") || !strings.Contains(strings.Join(r.Warnings, " "), checked) {
			t.Errorf("%q: %+v, want %s", citation, r, checked)
		}
	}
	// What follows the first section is neither its subsection nor a further one.
	if r := validate(t, db, "2012. évi I. törvény (Mt.) 5/A. § szóló 7. §"); r.Valid {
		t.Errorf("unread text between sections: %+v, want not valid", r)
	}
	// Forms that are not read are still not valid.
	for _, d := range documents {
		for _, sections := range []string{"4-5/A. §", "4. és 5/A. §", "4-5/A. § és 7. §", "4. és 5/A. §, 7. §", "6. és 7. melléklet"} {
			if r := validate(t, db, d.name+" "+sections); r.Valid {
				t.Errorf("%q: %+v, want not valid", d.name+" "+sections, r)
			}
		}
	}
}

// The faults listed under "Current behaviour" in
// spec/SPEC-decree-annex-citations.md, on the laws where they were found.
func TestDecreeAndAnnexCitationsRealDb(t *testing.T) {
	t.Parallel()
	db := storetest.OpenRealDB(t)

	const mt, shops = "hu-law-2012-1-00-00", "hu-law-2009-210-20-22"
	for _, tt := range []struct {
		citation, doc, ref string
		warning            string // "" when there must be none
	}{
		{"45/2014. (II. 26.) Korm. rendelet 1. §", "hu-law-2014-45-20-22", "s1", ""},
		{"87/2007. (IV. 25.) Korm. rendelet 1. §", "hu-law-2007-87-20-22", "s1", "has been repealed"},
		{"2012. évi I. törvény 99. melléklet", mt, "", `"99. melléklet" not found`},
		{mt + " s9999a", mt, "", `"s9999a" not found`},
		{"210/2009. (IX. 29.) Korm. rendelet 1. melléklet", shops, "s1mellklet", ""},
		{shops + " 1. melléklet", shops, "s1mellklet", ""},
		{"2012. évi I. törvény 3. § és 9999. §", mt, "s3", `Only "3. §" was checked`},
		{"2012. évi I. törvény 116. §", mt, "s116", ""},
	} {
		r := validate(t, db, tt.citation)
		warnings := strings.Join(r.Warnings, " ")
		if r.Valid != (tt.ref != "") || r.DocumentID != tt.doc || r.ProvisionRef != tt.ref ||
			(warnings == "") != (tt.warning == "") || !strings.Contains(warnings, tt.warning) {
			t.Errorf("%q: %+v, want document %q, reference %q, warning %q", tt.citation, r, tt.doc, tt.ref, tt.warning)
		}
	}
}
