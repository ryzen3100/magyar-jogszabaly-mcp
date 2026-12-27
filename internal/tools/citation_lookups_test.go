package tools

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store/storetest"
)

// titleSearches opens a copy of db that counts the queries that read all
// titles: every query of the documents that does not name an ID.
func titleSearches(t *testing.T, db *sql.DB) (*sql.DB, *atomic.Int64) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	mustInsert(t, db, "VACUUM INTO '"+path+"'")
	n := new(atomic.Int64)
	counted := sql.OpenDB(countingConnector{db.Driver(), "file:" + path, n})
	t.Cleanup(func() { counted.Close() })
	return counted, n
}

type countingConnector struct {
	sqlite driver.Driver
	dsn    string
	n      *atomic.Int64
}

func (c countingConnector) Driver() driver.Driver { return c.sqlite }

func (c countingConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.sqlite.Open(c.dsn)
	return countingConn{conn, c.n}, err
}

// countingConn has only the methods of driver.Conn, so that database/sql
// prepares every query.
type countingConn struct {
	driver.Conn
	n *atomic.Int64
}

func (c countingConn) Prepare(query string) (driver.Stmt, error) {
	if strings.Contains(query, "FROM legal_documents") && !strings.Contains(query, "WHERE id = ?") {
		c.n.Add(1)
	}
	return c.Conn.Prepare(query)
}

// Reading all titles is what makes a citation slow, so the number of sections
// and annexes in it must not matter: one search for a title that starts with
// the document, and one for a title that mentions it.
func TestCitationSearchesTitlesTwice(t *testing.T) {
	t.Parallel()
	memory := storetest.NewTestDb(t)
	annexFixtures(t, memory)
	db, searches := titleSearches(t, memory)

	list := func(format string) string {
		var b strings.Builder
		for i := 1; b.Len() < 380; i++ {
			fmt.Fprintf(&b, format, i)
		}
		return b.String()
	}
	for _, document := range []string{
		"9999/2016. (XII. 2.) Korm. rendelet", // missing
		"9999/2016. Korm. határozat a 2012. évi I. törvény végrehajtásáról",
		"3/1990. (I. 1.) MT rendelet", // only mentioned
		"6/2017. (XII. 20.) BM rendelet",
		"7/1995. (II. 1.) FM rendelet",
		"8/2001. (I. 5.) Korm. rendelet az Egyezmény 1. melléklete hatálybalépéséről",
		"1992. évi I. törvény",
		"2099. évi I. törvény (X.)",
		"1959. évi IV. törvény",
		"2012. évi I. törvény",
		"hu-law-2099-1-00-00",
		"hu-law-2099-1-00-00 a 2012. évi I. törvény",
		"a 2012. évi I. törvény",
		"a 2099. évi I. törvény",
		"Section 1 9999/2016. (XII. 2.) Korm. rendelet",
		"Alaptörvény",
		"ismeretlen törvény",
	} {
		for _, sections := range []string{
			"", " 1. §", " 1. melléklet",
			list(" %d. §,"), list(" %d. melléklet,"), list(" %d. § és"), list(" %d. § 1. melléklet és"), list(" %d. cikk,"),
		} {
			citation := document + sections
			for name, tool := range map[string]func(context.Context, *sql.DB, map[string]any) (any, ResponseMetadata, error){
				"validate_citation": ValidateCitation, "format_citation": FormatCitation,
			} {
				searches.Store(0)
				if _, _, err := tool(t.Context(), db, map[string]any{"citation": citation}); err != nil {
					t.Fatal(err)
				}
				if n := searches.Load(); n > 2 {
					t.Errorf("%s searched all titles %d times for %q", name, n, citation)
				}
			}
		}
	}
}
