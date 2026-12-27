package storetest

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// TestNewTestDbSmoke verifies the fixture builds a queryable database with
// the seeded fixture data, including Hungarian content round-tripping
// through FTS5 and the rowid linkage between provisions and the FTS table.
func TestNewTestDbSmoke(t *testing.T) {
	t.Parallel()
	db := NewTestDb(t)

	count := func(query string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	if got := count("SELECT COUNT(*) FROM legal_documents"); got != 4 {
		t.Fatalf("legal_documents = %d, want 4", got)
	}
	if got := count("SELECT COUNT(*) FROM legal_provisions"); got != 3 {
		t.Fatalf("legal_provisions = %d, want 3", got)
	}
	if got := count("SELECT COUNT(*) FROM definitions"); got != 1 {
		t.Fatalf("definitions = %d, want 1", got)
	}
	if got := count("SELECT COUNT(*) FROM eu_documents"); got != 2 {
		t.Fatalf("eu_documents = %d, want 2", got)
	}
	if got := count("SELECT COUNT(*) FROM eu_references"); got != 3 {
		t.Fatalf("eu_references = %d, want 3", got)
	}

	var builtAt string
	if err := db.QueryRow("SELECT value FROM db_metadata WHERE key = 'built_at'").Scan(&builtAt); err != nil || builtAt != "2026-02-21T00:00:00Z" {
		t.Fatalf("built_at = %q (err %v), want 2026-02-21T00:00:00Z", builtAt, err)
	}

	var content string
	if err := db.QueryRow(
		"SELECT content FROM provisions_fts WHERE provisions_fts MATCH 'személyes adat' LIMIT 1",
	).Scan(&content); err != nil {
		t.Fatalf("fts match: %v", err)
	}
	if !strings.Contains(content, "személyes adat") {
		t.Fatalf("fts content = %q", content)
	}

	var ftsRowid, provisionID int
	if err := db.QueryRow("SELECT rowid FROM provisions_fts WHERE title = '1. §'").Scan(&ftsRowid); err != nil {
		t.Fatalf("fts rowid: %v", err)
	}
	if err := db.QueryRow("SELECT id FROM legal_provisions WHERE provision_ref = 's1'").Scan(&provisionID); err != nil {
		t.Fatalf("provision id: %v", err)
	}
	if ftsRowid != provisionID {
		t.Fatalf("fts rowid %d != provision id %d", ftsRowid, provisionID)
	}
}

func TestRealDBPath(t *testing.T) {
	t.Parallel()
	if !strings.HasSuffix(realDBPath, filepath.Join("data", "database.db")) {
		t.Fatalf("realDBPath = %s, want .../data/database.db", realDBPath)
	}
}

// fakeTB records how a helper ended the test it was given. Like the real one,
// Skipf and Fatalf do not return.
type fakeTB struct {
	testing.TB
	skipped, failed string
	cleanups        []func()
}

func (f *fakeTB) Helper()          {}
func (f *fakeTB) Cleanup(c func()) { f.cleanups = append(f.cleanups, c) }

func (f *fakeTB) Skipf(format string, args ...any) {
	f.skipped = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func (f *fakeTB) Fatalf(format string, args ...any) {
	f.failed = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// openWith runs openRealDB to its end, also if it stops the test.
func openWith(path string) (*fakeTB, *sql.DB) {
	tb := &fakeTB{}
	var db *sql.DB
	var wg sync.WaitGroup
	wg.Go(func() { db = openRealDB(tb, path) })
	wg.Wait()
	return tb, db
}

// writeDB creates a database with one table and returns its path.
func writeDB(t *testing.T, table string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "law.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE " + table + " (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	return path
}

// An unusable database skips the test, and fails it with HU_REQUIRE_DB=1.
func TestOpenRealDBUnusable(t *testing.T) {
	notADB := filepath.Join(t.TempDir(), "text.db")
	if err := os.WriteFile(notADB, []byte(strings.Repeat("not a database ", 100)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, path, reason string }{
		{"missing", filepath.Join(t.TempDir(), "missing.db"), "no such file"},
		{"unreadable", notADB, "not a database"},
		{"no legal_documents", writeDB(t, "other"), "no legal_documents table"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			explains := func(msg string) bool {
				return strings.Contains(msg, tc.path) && strings.Contains(msg, tc.reason)
			}

			t.Setenv("HU_REQUIRE_DB", "")
			before := skippedTests.Load()
			if tb, _ := openWith(tc.path); !explains(tb.skipped) || tb.failed != "" {
				t.Errorf("without HU_REQUIRE_DB: skipped %q, failed %q, want a skip with path and reason", tb.skipped, tb.failed)
			}
			if got := skippedTests.Load() - before; got != 1 {
				t.Errorf("counted %d skipped tests, want 1", got)
			}

			t.Setenv("HU_REQUIRE_DB", "1")
			if tb, _ := openWith(tc.path); !explains(tb.failed) || tb.skipped != "" {
				t.Errorf("with HU_REQUIRE_DB=1: skipped %q, failed %q, want a failure with path and reason", tb.skipped, tb.failed)
			}
		})
	}
}

// A usable database is open during the test and closed by its cleanup.
func TestOpenRealDBUsable(t *testing.T) {
	t.Setenv("HU_REQUIRE_DB", "1")
	tb, db := openWith(writeDB(t, "legal_documents"))
	if db == nil {
		t.Fatalf("not opened: skipped %q, failed %q", tb.skipped, tb.failed)
	}
	if err := db.Ping(); err != nil {
		t.Errorf("not usable: %v", err)
	}
	for _, cleanup := range tb.cleanups {
		cleanup()
	}
	if err := db.Ping(); err == nil {
		t.Error("still open after the cleanup")
	}
}
