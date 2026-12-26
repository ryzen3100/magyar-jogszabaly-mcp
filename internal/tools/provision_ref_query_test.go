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
