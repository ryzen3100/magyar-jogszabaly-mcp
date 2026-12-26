// Search over the stemmed index: one ranked query instead of the exact
// index's fallback tiers.

package tools

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/fts"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store"
)

const (
	// stemmedPoolLimit is how many provisions the index query returns for
	// re-ranking by law.
	stemmedPoolLimit = 500

	// maxMatchedRows bounds the provisions one query scores, and so its time.
	// Terms are added rarest first until their document counts add up to it;
	// what is left out ("nap", "év") hardly tells provisions apart.
	maxMatchedRows = 40_000

	// minTerms is how many terms are used even above maxMatchedRows.
	minTerms = 2

	// lawWeight is the weight of a provision's law in its score: the mean of
	// the law's lawTop best provisions. A law that answers the question tends
	// to match in several places.
	lawWeight = 0.5
	lawTop    = 3

	// excerptScanChars bounds how much of a provision is searched for the
	// best excerpt; some annexes hold megabytes of tables.
	excerptScanChars = 60_000

	// The bm25 weights are for the columns law, chapter and content.
	stemmedRankSQL = `
      SELECT r.provision_id, r.law, r.prior - bm25(provisions_stem_fts, 0.3, 0.5, 1.0) AS score
      FROM provisions_stem_fts
      JOIN provision_rank r ON r.provision_id = provisions_stem_fts.rowid
      WHERE provisions_stem_fts MATCH ?`

	stemmedAmendedSQL = ` AND provisions_stem_fts.rowid IN (
        SELECT lp.id FROM legal_documents ld JOIN legal_provisions lp ON lp.document_id = ld.id
        WHERE ld.status = 'amended')`

	provisionRowsSQL = `
      SELECT lp.id, lp.document_id, ld.title, ld.status, lp.provision_ref, lp.chapter,
        lp.section, lp.title, 0
      FROM legal_provisions lp
      JOIN legal_documents ld ON ld.id = lp.document_id
      WHERE lp.id IN (`
)

// useStemmedSearch reports whether the stemmed index can answer the query. It
// holds no repealed laws, and words are stemmed, so boolean, wildcard and
// quoted queries stay with the exact index.
func useStemmedSearch(ctx context.Context, db *sql.DB, args searchArgs) bool {
	if args.Status != nil && *args.Status == "repealed" {
		return false
	}
	return !fts.HasBooleanOperators(*args.Query) && !strings.ContainsAny(*args.Query, `*"„”`) &&
		store.TableAvailable(ctx, db, "provision_rank")
}

// searchStemmed returns the best provisions for a query, best first, with
// their excerpts. No rows and no error means the exact index should try.
func searchStemmed(ctx context.Context, db *sql.DB, args searchArgs, documentID string, limit int) ([]rankedRow, error) {
	stemmer := fts.NewStemmer()
	terms, weights, err := selectTerms(ctx, db, fts.SearchTerms(stemmer, *args.Query), documentID != "")
	if err != nil || len(terms) == 0 {
		return nil, err
	}

	matches := make([]string, len(terms))
	for i, t := range terms {
		matches[i] = t.Match()
	}
	query := stemmedRankSQL
	params := []any{strings.Join(matches, " OR ")}
	if documentID != "" {
		// The provisions of a document have consecutive ids.
		var first, last sql.Null[int64]
		if err := db.QueryRowContext(ctx, `SELECT min(id), max(id) FROM legal_provisions WHERE document_id = ?`,
			documentID).Scan(&first, &last); err != nil {
			return nil, fmt.Errorf("find document provisions: %w", err)
		}
		query += " AND provisions_stem_fts.rowid BETWEEN ? AND ?"
		params = append(params, first.V, last.V)
	}
	if args.Status != nil && *args.Status == "amended" {
		query += stemmedAmendedSQL
	}
	pool, err := queryStemmedPool(ctx, db, query+" ORDER BY score DESC LIMIT ?", append(params, stemmedPoolLimit))
	if err != nil {
		return nil, err
	}
	addLawScores(pool)

	// Read more rows than needed: duplicates and filtered rows drop out.
	var out []rankedRow
	seen := map[string]bool{}
	for chunk := range slices.Chunk(pool, limit+10) {
		rows, err := loadProvisionRows(ctx, db, chunk)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key := row.documentTitle + "::" + row.provisionRef
			if seen[key] || documentID != "" && row.documentID != documentID ||
				args.Status != nil && !statusMatches(*args.Status, row.status) {
				continue
			}
			seen[key] = true
			if out = append(out, row); len(out) == limit {
				return out, addExcerpts(ctx, db, stemmer, out, weights)
			}
		}
	}
	return out, addExcerpts(ctx, db, stemmer, out, weights)
}

// statusMatches applies the status filter. A law marked "amended" is in force
// as well, so "in_force" includes it.
func statusMatches(filter, status string) bool {
	return filter == "" || filter == status || filter == "in_force" && status == "amended"
}

// selectTerms drops terms that match nothing and, unless the search is
// limited to one document, terms too common to be worth their time. weights
// holds how telling each stem is, for the excerpts.
func selectTerms(ctx context.Context, db *sql.DB, terms []fts.Term, all bool) ([]fts.Term, map[string]float64, error) {
	total := store.CachedCount(ctx, db, "SELECT COUNT(*) FROM provision_rank")
	counted := map[string]int{}
	type countedTerm struct {
		term  fts.Term
		count int // for a phrase: of its rarest word
	}
	var found []countedTerm
	for _, t := range terms {
		rarest := math.MaxInt
		for _, stem := range t.Stems {
			n, ok := counted[stem]
			if !ok {
				err := db.QueryRowContext(ctx, `SELECT doc FROM provisions_stem_vocab WHERE term = ?`,
					fts.Fold(stem)).Scan(&n)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return nil, nil, fmt.Errorf("count stem: %w", err)
				}
				counted[stem] = n
			}
			rarest = min(rarest, n)
		}
		if rarest > 0 {
			found = append(found, countedTerm{t, rarest})
		}
	}
	slices.SortStableFunc(found, func(a, b countedTerm) int { return cmp.Compare(a.count, b.count) })

	var kept []fts.Term
	weights := map[string]float64{}
	words, matched := 0, 0
	for _, f := range found {
		if len(f.term.Stems) == 1 {
			if !all && words >= minTerms && matched+f.count > maxMatchedRows {
				continue
			}
			words++
			matched += f.count
		}
		kept = append(kept, f.term)
		for _, stem := range f.term.Stems {
			weights[stem] = math.Log(1 + float64(total)/float64(counted[stem]))
		}
	}
	return kept, weights, nil
}

type stemmedHit struct {
	provisionID, law int64
	score            float64
}

func queryStemmedPool(ctx context.Context, db *sql.DB, query string, params []any) ([]stemmedHit, error) {
	rows, err := db.QueryContext(ctx, query, params...)
	if err != nil {
		return nil, fmt.Errorf("query stemmed index: %w", err)
	}
	defer rows.Close()
	var pool []stemmedHit
	for rows.Next() {
		var h stemmedHit
		if err := rows.Scan(&h.provisionID, &h.law, &h.score); err != nil {
			return nil, fmt.Errorf("scan stemmed hit: %w", err)
		}
		pool = append(pool, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query stemmed index: %w", err)
	}
	return pool, nil
}

// addLawScores adds the law's share to every score and sorts the pool, which
// must arrive best first.
func addLawScores(pool []stemmedHit) {
	sums, counts := map[int64]float64{}, map[int64]int{}
	for _, h := range pool {
		if counts[h.law] < lawTop {
			counts[h.law]++
			sums[h.law] += h.score
		}
	}
	for i := range pool {
		pool[i].score += lawWeight * sums[pool[i].law] / lawTop
	}
	slices.SortStableFunc(pool, func(a, b stemmedHit) int { return cmp.Compare(b.score, a.score) })
}

// loadProvisionRows reads the rows of the hits, in the order of the hits.
// Relevance keeps the convention of the exact index: lower is better.
func loadProvisionRows(ctx context.Context, db *sql.DB, hits []stemmedHit) ([]rankedRow, error) {
	params := make([]any, len(hits))
	scores := make(map[int64]float64, len(hits))
	for i, h := range hits {
		params[i] = h.provisionID
		scores[h.provisionID] = h.score
	}
	rows, err := queryRankedRows(ctx, db, provisionRowsSQL+placeholders(len(hits))+")", params)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].relevance = -scores[rows[i].provisionID]
	}
	slices.SortStableFunc(rows, func(a, b rankedRow) int { return cmp.Compare(a.relevance, b.relevance) })
	return rows, nil
}

// addExcerpts sets each row's snippet to the part of its text that matches the
// weighted stems best.
func addExcerpts(ctx context.Context, db *sql.DB, stemmer *fts.Stemmer, found []rankedRow, weights map[string]float64) error {
	if len(found) == 0 {
		return nil
	}
	params := make([]any, 0, len(found)+1)
	params = append(params, excerptScanChars)
	index := make(map[int64]int, len(found))
	for i, row := range found {
		params = append(params, row.provisionID)
		index[row.provisionID] = i
	}
	rows, err := db.QueryContext(ctx, `SELECT id, substr(content, 1, ?) FROM legal_provisions WHERE id IN (`+
		placeholders(len(found))+`)`, params...)
	if err != nil {
		return fmt.Errorf("fetch excerpts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var content string
		if err := rows.Scan(&id, &content); err != nil {
			return fmt.Errorf("fetch excerpts: %w", err)
		}
		found[index[id]].snippet = fts.Excerpt(stemmer, content, weights)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("fetch excerpts: %w", err)
	}
	return nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
