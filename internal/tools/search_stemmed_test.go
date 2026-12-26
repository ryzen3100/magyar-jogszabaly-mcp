package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/builddb"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store"
)

// newStemmedDB builds a small database with the real build, so these tests
// cover the stemmed index from the seed files to the tool result.
func newStemmedDB(t *testing.T) func(args string) ([]SearchLegislationResult, ResponseMetadata) {
	t.Helper()
	type provision struct {
		Ref     string `json:"provision_ref"`
		Heading string `json:"heading"`
		Section string `json:"section"`
		Content string `json:"content"`
	}
	dir := t.TempDir()
	for id, doc := range map[string]struct {
		title, status string
		provisions    []provision
	}{
		"mt": {"2012. évi I. törvény a munka törvénykönyvéről", "in_force", []provision{
			{"s1", "", "1", "1. § E törvény a munkavégzés szabályait állapítja meg."},
			{"s107", "", "107", "107. § " + strings.Repeat("Bevezető rendelkezés. ", 40) + "Rendkívüli munkaidő a munkaidő-beosztástól eltérő munkaidő."},
			{"s117", "58. Az alapszabadság", "117", "117. § A munkavállalónak évente húsz munkanap jár."},
			{"s1mellklet", "", "1. melléklet", "Rendkívüli munkaidő, rendkívüli munkaidő, rendkívüli munkaidő."},
		}},
		"szja": {"1995. évi CXVII. törvény a személyi jövedelemadóról", "amended", []provision{
			{"s8", "", "8", "8. § Az adó mértéke az adóalap 15 százaléka."},
		}},
		"regi": {"1992. évi XXII. törvény a Munka Törvénykönyvéről", "repealed", []provision{
			{"s127", "", "127", "127. § A rendkívüli munkaidő a túlmunka."},
		}},
	} {
		data, err := json.Marshal(map[string]any{"id": id, "type": "statute", "title": doc.title,
			"status": doc.status, "provisions": doc.provisions})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "test.db")
	if err := builddb.Build(path, dir, filepath.Join(dir, "none"), func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return func(args string) ([]SearchLegislationResult, ResponseMetadata) {
		t.Helper()
		results, meta, err := SearchLegislation(t.Context(), db, testArgs(t, args))
		if err != nil {
			t.Fatal(err)
		}
		return results.([]SearchLegislationResult), meta
	}
}

func TestStemmedSearch(t *testing.T) {
	t.Parallel()
	search := newStemmedDB(t)

	t.Run("everyday word finds the legal term and shows the match", func(t *testing.T) {
		got, _ := search(`{"query": "Mennyi túlórát rendelhetnek el?"}`)
		if len(got) == 0 || got[0].ProvisionRef != "s107" {
			t.Fatalf("got %+v, want s107 first, above the annex", got)
		}
		if !strings.Contains(got[0].Snippet, ">>>Rendkívüli<<< >>>munkaidő<<<") {
			t.Errorf("snippet %q does not show the match", got[0].Snippet)
		}
		if got[0].Status != "in_force" {
			t.Errorf("status = %q, want in_force", got[0].Status)
		}
		for _, r := range got {
			if r.DocumentID == "regi" {
				t.Error("a repealed law is among the results")
			}
		}
	})
	t.Run("the heading finds its section", func(t *testing.T) {
		got, _ := search(`{"query": "alapszabadság"}`)
		if len(got) == 0 || got[0].ProvisionRef != "s117" || got[0].Heading == nil || *got[0].Heading != "58. Az alapszabadság" {
			t.Errorf("got %+v, want s117 with its heading", got)
		}
	})
	t.Run("amended laws are in force", func(t *testing.T) {
		for _, args := range []string{`{"query": "adó mértéke"}`, `{"query": "adó mértéke", "status": "in_force"}`,
			`{"query": "adók mértékét", "status": "amended"}`} {
			if got, _ := search(args); len(got) != 1 || got[0].DocumentID != "szja" || got[0].Status != "amended" {
				t.Errorf("%s: got %+v, want the amended act", args, got)
			}
		}
	})
	t.Run("repealed laws only on request", func(t *testing.T) {
		for _, args := range []string{`{"query": "rendkívüli munkaidő", "status": "repealed"}`,
			`{"query": "rendkívüli munkaidő", "document_id": "regi"}`, `{"query": "túlmunka"}`} {
			if got, _ := search(args); len(got) != 1 || got[0].DocumentID != "regi" {
				t.Errorf("%s: got %+v, want the repealed act", args, got)
			}
		}
	})
	t.Run("document filter", func(t *testing.T) {
		if got, _ := search(`{"query": "rendkívüli munkaidő mértéke", "document_id": "szja"}`); len(got) != 1 || got[0].DocumentID != "szja" {
			t.Errorf("got %+v, want only the chosen act", got)
		}
	})
	t.Run("quotes search the exact words", func(t *testing.T) {
		if got, _ := search(`{"query": "\"munkavégzés szabályait\""}`); len(got) != 1 || got[0].ProvisionRef != "s1" {
			t.Errorf("got %+v, want the exact phrase", got)
		}
	})
}
