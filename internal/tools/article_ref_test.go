package tools

import (
	"encoding/json"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store/storetest"
)

// A law promulgating a treaty can hold both a 1. § and a 1. cikk. Either must
// be found by its own name, and never be answered with the other.
func TestArticleAndSectionWithTheSameNumber(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	if _, err := db.Exec(`INSERT INTO legal_provisions (document_id, provision_ref, section, title, content) VALUES
		('doc-inforce', 's1cikk', '1. cikk', '1. Cikk', 'Az egyezmény célja.'),
		('doc-inforce', 's7', '7', '7. Cikk', 'Csak cikk van.')`); err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]string{
		"1. §": "s1", "1": "s1", "s1": "s1", // the section
		"1. cikk": "s1cikk", "s1cikk": "s1cikk", // the article
		"7. cikk": "s7", // no 7. § in the way
		"2. cikk": "",   // only a 2. § exists
	} {
		args, _ := json.Marshal(map[string]string{"document_id": "doc-inforce", "section": typed})
		out, err := runHandlerJSON(t, GetProvision, db, string(args))
		if err != nil {
			t.Fatal(err)
		}
		var env struct {
			Results []ProvisionResult `json:"results"`
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Fatal(err)
		}
		got := ""
		if len(env.Results) > 0 {
			got = env.Results[0].ProvisionRef
		}
		if got != want {
			t.Errorf("section %q found %q, want %q", typed, got, want)
		}
	}
}
