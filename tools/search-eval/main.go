// Command search-eval ranks the expected section for every question of a
// question file with the repo's current search code.
//
// Usage: go run ./tools/search-eval [-db path] [-j n] [-v] questions.json...
//
// questions.json and tuning.json are the sets to tune on; unseen.json and
// hidden.json are control sets; chatbots of several providers wrote hidden.json. check_questions.py verifies new questions against the database.
// Check the control set's totals only, and never tune against
// its individual questions. The same author wrote both sets and the word list, so
// even the control set flatters the word list somewhat.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/tools"
)

type question struct {
	Q   string `json:"q"`
	Doc string `json:"doc"`
	Sec string `json:"sec"`
	// Also lists other sections of the same law that answer the question.
	Also []string `json:"also"`
	// docs holds Doc and the other copies of the same law: a few laws are
	// stored under two IDs.
	docs []string
}

func sameLaw(db *sql.DB, doc string) ([]string, error) {
	rows, err := db.Query(`SELECT id FROM legal_documents
		WHERE title = (SELECT title FROM legal_documents WHERE id = ?)`, doc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	docs := []string{doc}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		docs = append(docs, id)
	}
	return docs, rows.Err()
}

// outcome holds 1-based ranks; 0 means not found in the top 50.
type outcome struct {
	section, law int
	elapsed      time.Duration
	err          error
}

func main() {
	dbPath := flag.String("db", "data/database.db", "database path")
	workers := flag.Int("j", 4, "parallel searches; use 1 for reliable timings")
	verbose := flag.Bool("v", false, "print the ranks of every question")
	flag.Parse()

	db, err := store.OpenReadOnly(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	for _, path := range flag.Args() {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		var questions []question
		if err := json.Unmarshal(data, &questions); err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		for i := range questions {
			if questions[i].docs, err = sameLaw(db, questions[i].Doc); err != nil {
				log.Fatal(err)
			}
		}
		outcomes := make([]outcome, len(questions))
		var wg sync.WaitGroup
		slots := make(chan struct{}, max(*workers, 1))
		for i, q := range questions {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				outcomes[i] = rank(func() (any, error) {
					results, _, err := tools.SearchLegislation(context.Background(), db,
						map[string]any{"query": q.Q, "limit": 50.0})
					return results, err
				}, q)
			})
		}
		wg.Wait()
		report(path, questions, outcomes, *verbose)
	}
}

func rank(search func() (any, error), q question) outcome {
	start := time.Now()
	results, err := search()
	out := outcome{elapsed: time.Since(start), err: err}
	rows, _ := results.([]tools.SearchLegislationResult)
	for i, row := range rows {
		if !slices.Contains(q.docs, row.DocumentID) {
			continue
		}
		if out.law == 0 {
			out.law = i + 1
		}
		if row.Section == q.Sec || slices.Contains(q.Also, row.Section) {
			out.section = i + 1
			break
		}
	}
	return out
}

func report(path string, questions []question, outcomes []outcome, verbose bool) {
	within := func(pick func(outcome) int, k int) int {
		n := 0
		for _, o := range outcomes {
			if r := pick(o); r > 0 && r <= k {
				n++
			}
		}
		return n
	}
	section := func(o outcome) int { return o.section }
	law := func(o outcome) int { return o.law }
	var times []time.Duration
	var total time.Duration
	for i, o := range outcomes {
		if o.err != nil {
			log.Fatalf("%s: %v", questions[i].Q, o.err)
		}
		if verbose {
			fmt.Printf("section#%-3d law#%-3d %5dms %s\n", o.section, o.law, o.elapsed.Milliseconds(), questions[i].Q)
		}
		times = append(times, o.elapsed)
		total += o.elapsed
	}
	if len(times) == 0 {
		return
	}
	slices.Sort(times)
	fmt.Printf("%s n=%d | section @3 %d @10 %d @50 %d | law @3 %d @10 %d @50 %d | mean %dms median %dms max %dms\n",
		path, len(outcomes), within(section, 3), within(section, 10), within(section, 50),
		within(law, 3), within(law, 10), within(law, 50),
		total.Milliseconds()/int64(len(times)), times[len(times)/2].Milliseconds(), times[len(times)-1].Milliseconds())
}
