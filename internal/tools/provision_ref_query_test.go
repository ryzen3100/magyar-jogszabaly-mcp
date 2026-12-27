package tools

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store/storetest"
)

// sectionOf returns the section get_provision answers with, or "".
func sectionOf(t *testing.T, db *sql.DB, doc, ref string) string {
	t.Helper()
	got, _, err := GetProvision(t.Context(), db, map[string]any{"document_id": doc, "section": ref})
	if err != nil {
		t.Fatal(err)
	}
	if rows := got.([]ProvisionResult); len(rows) > 0 {
		return rows[0].Section
	}
	return ""
}

func TestSectionWithBookIsNotConfused(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	if _, err := db.Exec(`INSERT INTO legal_documents (id, type, title, status) VALUES
		('ptk', 'statute', '2013. évi V. törvény a Polgári Törvénykönyvről', 'in_force')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
		('ptk', 's22', '2:2', '2:2. §', 'Jogképesség.'),
		('ptk', 's622', '6:22', '6:22. §', 'Elévülés.'),
		('doc-amended', 's272', '272', '272. §', 'Büntető szakasz.')`); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ doc, ref, want string }{
		{"ptk", "6:22", "6:22"},
		{"ptk", "6:22. § (1)", "6:22"},
		{"ptk", "s622", "6:22"},
		{"ptk", "s22", "2:2"},
		{"ptk", "2:2", "2:2"},
		{"ptk", "9:22", ""}, // does not exist
		{"ptk", "22", ""},   // no such section either
		{"doc-amended", "6:272", "272"},
	} {
		if got := sectionOf(t, db, tt.doc, tt.ref); got != tt.want {
			t.Errorf("%s %q found %q, want %q", tt.doc, tt.ref, got, tt.want)
		}
	}
	for citation, valid := range map[string]bool{"2013. évi V. törvény 6:22. §": true, "2013. évi V. törvény 9:22. §": false} {
		got, _, err := ValidateCitation(t.Context(), db, map[string]any{"citation": citation})
		if err != nil {
			t.Fatal(err)
		}
		r, ok := got.(ValidateCitationResult)
		if !ok || r.Valid != valid || valid && r.ProvisionRef != "s622" {
			t.Errorf("%q: %+v, want valid = %v", citation, got, valid)
		}
	}
}

// "4–6. §" is stored as "s46". A single number must not find it (D11).
func TestNumberDoesNotFindRange(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	const doc = "hu-law-2009-91-00-00"
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('hu-law-2009-91-00-00', 'statute', '2009. évi XCI. törvény az Egyezmény kihirdetéséről', 'in_force')`)
	mustInsert(t, db, `INSERT INTO legal_provisions (id, document_id, provision_ref, section, title, content) VALUES
		(9001, 'hu-law-2009-91-00-00', 's46', '4–6', '4–6. §', 'x'),
		(9002, 'hu-law-2009-91-00-00', 's46cikk', '46. cikk', '46. Cikk', 'x'),
		(9003, 'hu-law-2009-91-00-00', 's3738', '37-38', '37-38. §', 'x'),
		(9004, 'hu-law-2009-91-00-00', 's2425', '24—25', '24—25. §', 'x'),
		(9005, 'hu-law-2009-91-00-00', 's1415a', '14–15/A', '14–15/A. §', 'x'),
		(9006, 'hu-law-2009-91-00-00', 's256b256e', '256/B–256/E', '256/B–256/E. §', 'x'),
		(9007, 'hu-law-2009-91-00-00', 's65736578', '6:573–6:578', '6:573–6:578. §', 'x'),
		(9008, 'hu-law-2009-91-00-00', 'sptk179180', 'Ptk179–180', 'Ptk179–180. §', 'x'),
		(9009, 'hu-law-2009-91-00-00', 's48', '48', '48. §', 'x')`)
	mustInsert(t, db, `INSERT INTO eu_references (document_id, provision_id, eu_document_id, reference_type)
		SELECT 'hu-law-2009-91-00-00', 9001, id, 'implements' FROM eu_documents LIMIT 1`)

	for typed, want := range map[string]string{
		"46": "", "46. §": "", "3738": "", "2425": "", "1415/A": "", "1415a": "", "256b256e": "", "65736578": "", "Ptk179180": "",
		"4–6": "4–6", "4-6. §": "4–6", "37-38": "37-38", "24—25": "24—25", "6:573–6:578": "6:573–6:578", "Ptk179-180": "Ptk179–180",
		"s46": "4–6", "S46": "4–6", "s3738": "37-38", "s2425": "24—25", "s1415a": "14–15/A", "s256b256e": "256/B–256/E",
		"s65736578": "6:573–6:578", "sptk179180": "Ptk179–180",
		"46. cikk": "46. cikk", "48": "48", "s48": "48",
	} {
		if got := sectionOf(t, db, doc, typed); got != want {
			t.Errorf("get_provision %q found %q, want %q", typed, got, want)
		}
	}

	for _, typed := range []string{"46. §", "46"} {
		r := validate(t, db, doc+" "+typed)
		if r.Valid || !strings.Contains(strings.Join(r.Warnings, " "), `The number 46 is an article there, not a section (§): cite it as "46. cikk".`) {
			t.Errorf("validate_citation %q: %+v, want not valid, for an article", typed, r)
		}
	}
	for typed, ref := range map[string]string{"s46": "s46", "s1415a": "s1415a", "s256b256e": "s256b256e", "46. cikk": "s46cikk", "48. §": "s48"} {
		if r := validate(t, db, doc+" "+typed); !r.Valid || r.ProvisionRef != ref {
			t.Errorf("validate_citation %q: %+v, want %s", typed, r, ref)
		}
	}

	for typed, found := range map[string]bool{"46": false, "s46": true, "4-6": true} {
		got, _, err := GetProvisionEUBasis(t.Context(), db, map[string]any{"document_id": doc, "provision_ref": typed})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(got.([]provisionEUBasisResult)); (n > 0) != found {
			t.Errorf("get_provision_eu_basis %q: %d results, want some = %v", typed, n, found)
		}
	}
}

// Every section of the Civil Code and the Labour Code must be found by its own
// number.
func TestEverySectionFindsItselfRealDb(t *testing.T) {
	if !storetest.RealDBAvailable() {
		dbSkippedTests++
		t.Skip("real database not available")
	}
	db, err := store.OpenReadOnly(storetest.RealDBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, doc := range []string{"hu-law-2013-5-00-00", "hu-law-2012-1-00-00", "hu-law-2012-100-00-00"} {
		rows, err := db.Query(`SELECT section FROM legal_provisions WHERE document_id = ?`, doc)
		if err != nil {
			t.Fatal(err)
		}
		var sections []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			sections = append(sections, s)
		}
		rows.Close()
		if len(sections) < 100 {
			t.Fatalf("%s has only %d sections", doc, len(sections))
		}
		for _, s := range sections {
			if got := sectionOf(t, db, doc, s); got != s {
				t.Errorf("%s %q found %q", doc, s, got)
			}
		}
	}
}

// Every article of the Fundamental Law is found and validated by its own name.
func TestFundamentalLawArticlesRealDb(t *testing.T) {
	if !storetest.RealDBAvailable() {
		dbSkippedTests++
		t.Skip("real database not available")
	}
	db, err := store.OpenReadOnly(storetest.RealDBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	articles := map[string]string{"I. cikk": "si", "XXXI. cikk": "sxxxi", "56. cikk": "s56"}
	for letter := 'A'; letter <= 'U'; letter++ {
		articles[string(letter)+") cikk"] = "s" + strings.ToLower(string(letter)) + "betu"
	}
	for article, ref := range articles {
		got, _, err := GetProvision(t.Context(), db, map[string]any{"document_id": "Alaptörvény", "section": article})
		if err != nil {
			t.Fatal(err)
		}
		rows := got.([]ProvisionResult)
		if len(rows) != 1 || rows[0].ProvisionRef != ref || !strings.HasPrefix(rows[0].Content, article) {
			t.Errorf("get_provision %q: %+v, want %s", article, rows, ref)
		}
		if r := validate(t, db, "Alaptörvény "+article); !r.Valid || r.ProvisionRef != ref {
			t.Errorf("validate_citation %q: %+v, want %s", article, r, ref)
		}
	}
	if sectionOf(t, db, "Alaptörvény", "V) cikk") != "" || validate(t, db, "Alaptörvény V) cikk").Valid {
		t.Error("article V) does not exist, only V.")
	}
	got, _, err := GetProvision(t.Context(), db, map[string]any{"document_id": "Alaptörvény", "section": "I) cikk"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.([]ProvisionResult)[0].Content, "Magyarország címere") {
		t.Error("article I) is not the coat of arms")
	}
}
