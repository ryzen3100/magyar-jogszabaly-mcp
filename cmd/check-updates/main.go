// Command check-updates reports whether the local law database is out of date,
// so CI and developers can decide when to re-run ingestion. It started as a
// port of scripts/check-updates.ts and additionally compares the database with
// njt.hu's per-day change listings: a database built today from old seed files
// is still old.
//
// Exit codes (same contract as the TypeScript original):
//
//	0 = database is fresh, no updates detected
//	1 = updates detected (stale DB, missing documents, or new content upstream)
//	2 = check failed (DB missing, portal unreachable, unexpected error)
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/ingest"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store"
)

// Paths are cwd-relative: the TypeScript original resolves them against its
// own script directory (the repo root when run via npm), which for a compiled
// binary translates to running from the repository root.
const (
	dbPath     = "data/database.db"
	censusPath = "data/census.json"

	maxDBAgeDays = 90
	// maxCorpusLagDays is how long upstream changes may stay unimported.
	// njt.hu changes almost daily, so any smaller lag is normal operation.
	maxCorpusLagDays = 14
	// maxCompareDays bounds the change listings read per check (two requests
	// a day at the ingest rate limit); older corpora get a lower bound.
	maxCompareDays = 30
	portalURL      = "https://njt.hu"
	portalName     = "Nemzeti Jogszabalytár (National Legislation Database)"
	portalAgent    = "@ansvar/hungarian-law-mcp/1.0 (data-freshness-check)"
)

// censusData mirrors the TS CensusData interface; pointers distinguish absent
// keys (undefined in TS) from present zeroes.
type censusData struct {
	TotalLaws       *int `json:"total_laws"`
	TotalProvisions *int `json:"total_provisions"`
	// Generated is the day (YYYY-MM-DD) the seed corpus was last synced
	// with njt.hu.
	Generated string `json:"generated"`
}

// changesFunc lists the laws that changed upstream between two days.
type changesFunc func(ctx context.Context, from, to time.Time) ([]ingest.DiscoveredLaw, error)

func upstreamChanges(ctx context.Context, from, to time.Time) ([]ingest.DiscoveredLaw, error) {
	return ingest.NewPipeline("", "").DiscoverChanges(ctx, from, to, to)
}

func main() {
	os.Exit(run(dbPath, censusPath, time.Now, portalClient(), upstreamChanges, os.Stdout, os.Stderr))
}

// run executes the freshness check and returns the process exit code:
// 0 = fresh, 1 = updates detected, 2 = check failed (same contract as the
// TypeScript original). Progress lines go to stdout, "ERROR:" lines to
// stderr, so CI summaries stay on stdout. The clock, portal HTTP client and
// output streams are parameters so the classification is testable offline.
func run(dbPath, censusPath string, now func() time.Time, portal *http.Client, changes changesFunc, stdout, stderr io.Writer) int {
	fmt.Fprintln(stdout, "Hungarian Law MCP — Data Freshness Check")
	fmt.Fprintf(stdout, "Portal: %s (%s)\n", portalName, portalURL)
	fmt.Fprintln(stdout)

	// --- 1. Database existence ---
	if _, err := os.Stat(dbPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(stderr, "ERROR: Database not found at", dbPath)
			fmt.Fprintln(stderr, `Run "go run ./cmd/build-db" first.`)
		} else {
			// Not a missing-file problem (permissions, ...): report the real
			// cause instead of mislabeling it "not found". The err is a
			// *fs.PathError and already names the path.
			fmt.Fprintln(stderr, "Unexpected error:", err)
		}
		return 2
	}

	ctx := context.Background()

	updatesNeeded := false
	checkError := false

	db, err := store.OpenReadOnly(dbPath)
	if err != nil {
		fmt.Fprintln(stderr, "Unexpected error:", err)
		return 2
	}
	// The TS original opens eagerly (better-sqlite3 throws on a corrupt or
	// unopenable file); sql.Open is lazy, so ping to surface that here.
	if err := db.Ping(); err != nil {
		fmt.Fprintln(stderr, "Unexpected error:", err)
		return 2
	}

	// --- 2. Database age check ---
	builtAt, err := readBuiltAt(db)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		checkError = true
		fmt.Fprintln(stderr, "ERROR: No built_at in db_metadata — cannot assess age")
	case err != nil:
		checkError = true
		// Keep the TS message prefix, but show the underlying error: it may
		// be a missing table, or something else entirely (locked/corrupt DB).
		fmt.Fprintln(stderr, "ERROR: db_metadata table is missing:", err)
	default:
		if age, ok := daysSince(now(), builtAt); !ok {
			checkError = true
			fmt.Fprintln(stderr, "ERROR: Database built_at metadata is invalid")
		} else if age > maxDBAgeDays {
			fmt.Fprintf(stdout, "STALE: Database is %d days old (threshold: %d days)\n", age, maxDBAgeDays)
			updatesNeeded = true
		} else {
			fmt.Fprintf(stdout, "OK: Database is %d days old (threshold: %d days)\n", age, maxDBAgeDays)
		}
	}

	// --- 3. Document and provision count check ---
	dbDocCount := countTable(ctx, db, "legal_documents", &checkError, stdout, stderr)
	dbProvCount := countTable(ctx, db, "legal_provisions", &checkError, stdout, stderr)

	if dbDocCount < 1 || dbProvCount < 1 {
		checkError = true
		fmt.Fprintln(stderr, "ERROR: Database contains no legal data")
	}

	// Compare against census if available
	census, censusErr := readCensus(censusPath)
	switch {
	case errors.Is(censusErr, fs.ErrNotExist):
		checkError = true
		fmt.Fprintln(stderr, "ERROR: census.json is missing")
	case censusErr != nil:
		// TS folds read errors and JSON errors into one catch.
		checkError = true
		fmt.Fprintln(stderr, "ERROR: Could not parse census.json")
	default:
		expectedDocuments := census.TotalLaws
		expectedProvisions := census.TotalProvisions

		if expectedDocuments == nil {
			checkError = true
			fmt.Fprintln(stderr, "ERROR: census.json has no expected document count")
		} else if dbDocCount < *expectedDocuments {
			fmt.Fprintf(stdout, "MISSING: DB has %d documents but census expects %d\n", dbDocCount, *expectedDocuments)
			updatesNeeded = true
		} else {
			fmt.Fprintf(stdout, "OK: DB documents (%d) >= census expected (%d)\n", dbDocCount, *expectedDocuments)
		}

		if expectedProvisions != nil {
			if dbProvCount < *expectedProvisions {
				fmt.Fprintf(stdout, "MISSING: DB has %d provisions but census expects %d\n", dbProvCount, *expectedProvisions)
				updatesNeeded = true
			} else {
				fmt.Fprintf(stdout, "OK: DB provisions (%d) >= census expected (%d)\n", dbProvCount, *expectedProvisions)
			}
		}
	}

	defer db.Close()

	// --- 4. Source portal reachability ---
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "Checking portal: %s\n", portalURL)
	if err := checkPortal(portal, portalURL); err != nil {
		checkError = true
		fmt.Fprintf(stderr, "ERROR: %s is unreachable: %v\n", portalName, err)
	} else {
		fmt.Fprintf(stdout, "OK: %s is reachable\n", portalName)

		// --- 5. Comparison with upstream changes ---
		if censusErr == nil {
			stale, err := compareUpstream(ctx, db, census.Generated, now(), changes, stdout)
			if err != nil {
				checkError = true
				fmt.Fprintln(stderr, "ERROR: Cannot compare with upstream:", err)
			}
			updatesNeeded = updatesNeeded || stale
		}
	}

	// --- Result ---
	fmt.Fprintln(stdout)
	switch {
	case checkError:
		fmt.Fprintln(stdout, "RESULT: Freshness check failed")
		return 2
	case updatesNeeded:
		fmt.Fprintln(stdout, "RESULT: Updates detected — re-ingestion recommended")
		return 1
	}
	fmt.Fprintln(stdout, "RESULT: Database appears current — no updates needed")
	return 0
}

// compareUpstream reports whether laws changed upstream since the corpus was
// last synced (syncedOn) and that sync is more than maxCorpusLagDays old.
func compareUpstream(ctx context.Context, db *sql.DB, syncedOn string, now time.Time, changes changesFunc, stdout io.Writer) (bool, error) {
	from, err := time.Parse(time.DateOnly, syncedOn)
	if err != nil {
		return false, fmt.Errorf("census.json has no valid generated date: %w", err)
	}
	today := now.UTC().Truncate(24 * time.Hour)
	lag := int(today.Sub(from).Hours() / 24)
	if lag <= maxCorpusLagDays {
		fmt.Fprintf(stdout, "OK: Corpus synced %d days ago (threshold: %d days)\n", lag, maxCorpusLagDays)
		return false, nil
	}

	to, bound := today, ""
	if limit := from.AddDate(0, 0, maxCompareDays-1); limit.Before(today) {
		to, bound = limit, "at least "
	}
	laws, err := changes(ctx, from, to)
	if err != nil {
		return false, err
	}
	known, err := knownDocumentIDs(ctx, db)
	if err != nil {
		return false, err
	}
	missing := 0
	for _, law := range laws {
		if !known[law.DocumentID] {
			missing++
		}
	}
	if len(laws) == 0 {
		fmt.Fprintf(stdout, "OK: No upstream changes since %s\n", syncedOn)
		return false, nil
	}
	fmt.Fprintf(stdout, "OUTDATED: Corpus synced %d days ago; since %s njt.hu has %s%d new and %d changed laws\n",
		lag, syncedOn, bound, missing, len(laws)-missing)
	return true, nil
}

// knownDocumentIDs returns the njt.hu ids of every law in the database.
func knownDocumentIDs(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT url FROM legal_documents WHERE url IS NOT NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]bool{}
	for rows.Next() {
		var url string
		if err := rows.Scan(&url); err != nil {
			return nil, err
		}
		known[ingest.ExtractNjtDocumentID(url)] = true
	}
	return known, rows.Err()
}

// readBuiltAt ports the TS "SELECT value FROM db_metadata WHERE key =
// 'built_at'". It returns sql.ErrNoRows when the row is missing (or the value
// is empty, which TS treats as falsy) so the caller can print the exact TS
// message, and the raw query error when the table itself is missing — a
// distinction store.ReadDBMetadata deliberately collapses.
func readBuiltAt(db *sql.DB) (string, error) {
	var v string
	if err := db.QueryRow("SELECT value FROM db_metadata WHERE key = 'built_at'").Scan(&v); err != nil {
		return "", err
	}
	if v == "" {
		return "", sql.ErrNoRows
	}
	return v, nil
}

// daysSince ports daysSince(): whole days from isoDate to now, floored, with
// ok=false for unparseable input (TS returns null). The extra layouts cover
// SQLite-style timestamps that new Date() also accepts.
func daysSince(now time.Time, isoDate string) (int, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if dt, err := time.Parse(layout, isoDate); err == nil {
			return int(math.Floor(now.Sub(dt).Hours() / 24)), true
		}
	}
	return 0, false
}

// countTable ports one TS COUNT(*) try/catch block: print the count, or flag a
// check error. SafeCount collapses query errors to 0, so a missing table is
// detected separately to keep the TS "Cannot count ..." message distinct from
// a genuine count of zero (TS prints both messages in the error case).
func countTable(ctx context.Context, db *sql.DB, table string, checkError *bool, stdout, stderr io.Writer) int {
	n := store.SafeCount(ctx, db, "SELECT COUNT(*) AS count FROM "+table)
	if n > 0 || tableExists(db, table) {
		fmt.Fprintf(stdout, "DB %s: %d\n", strings.TrimPrefix(table, "legal_"), n)
		return n
	}
	*checkError = true
	fmt.Fprintln(stderr, "ERROR: Cannot count "+table)
	return n
}

func tableExists(db *sql.DB, name string) bool {
	var n int
	err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&n)
	return err == nil && n > 0
}

// readCensus reads census.json; the returned error is fs.ErrNotExist when the
// file is missing (TS checks existsSync first) and a parse error otherwise,
// matching the TS catch around readFileSync + JSON.parse.
func readCensus(path string) (censusData, error) {
	var c censusData
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	return c, nil
}

// portalClient ports the TS fetch options: a 15s abort timeout and Node's
// default of following up to 20 redirects (Go's default client stops at 10).
func portalClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 20 {
				return errors.New("stopped after 20 redirects")
			}
			return nil
		},
	}
}

// checkPortal ports checkPortal(): a HEAD request counts as reachable when
// the final status is <400 or one of the explicitly tolerated codes (301/302
// redirects, and 403, which portals return when bot-blocked). It returns the
// underlying failure instead of a bare false so the caller's ERROR line can
// say why the portal is unreachable — DNS failure vs timeout vs HTTP status
// (client.Do errors are *url.Error and already name the operation and cause).
func checkPortal(client *http.Client, url string) error {
	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", portalAgent)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 400 ||
		res.StatusCode == 301 || res.StatusCode == 302 || res.StatusCode == 403 {
		return nil
	}
	return fmt.Errorf("unexpected HTTP status %s", res.Status)
}
