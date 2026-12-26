// Command query-report summarizes the tool-call log that the server writes
// when HUNGARIAN_LAW_QUERY_LOG_DIR is set.
//
// Usage: go run ./tools/query-report [-gap 5m] [-n 10] <log directory>
//
// The log does not know where one question ends and the next begins, so calls
// of one session count as one run until a pause of -gap.
package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type call struct {
	Time    time.Time `json:"time"`
	Session string    `json:"session"`
	Tool    string    `json:"tool"`
	Args    struct {
		Query      string `json:"query"`
		DocumentID string `json:"document_id"`
	} `json:"args"`
	Results int      `json:"results"`
	Hits    []string `json:"hits"`
}

func (c call) isSearch() bool {
	return c.Tool == "search_legislation" || c.Tool == "build_legal_stance"
}

func main() {
	gap := flag.Duration("gap", 5*time.Minute, "pause that starts a new run")
	n := flag.Int("n", 10, "how many of the longest runs to list")
	flag.Parse()
	files, err := filepath.Glob(filepath.Join(flag.Arg(0), "queries-*.jsonl"))
	if err != nil {
		log.Fatal(err)
	}
	if flag.NArg() != 1 || len(files) == 0 {
		log.Fatal("usage: query-report [-gap 5m] [-n 10] <directory with queries-*.jsonl>")
	}
	var calls []call
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			log.Fatal(err)
		}
		read, err := readCalls(f)
		f.Close()
		if err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		calls = append(calls, read...)
	}
	report(os.Stdout, splitRuns(calls, *gap), *n)
}

func readCalls(r io.Reader) ([]call, error) {
	var calls []call
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 4<<20) // arguments can be as large as a request body
	for lines.Scan() {
		var c call
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			return nil, err
		}
		calls = append(calls, c)
	}
	return calls, lines.Err()
}

// splitRuns groups the calls by session and pause.
func splitRuns(calls []call, gap time.Duration) [][]call {
	slices.SortStableFunc(calls, func(a, b call) int {
		return cmp.Or(cmp.Compare(a.Session, b.Session), a.Time.Compare(b.Time))
	})
	var runs [][]call
	for i, c := range calls {
		if i == 0 || calls[i-1].Session != c.Session || c.Time.Sub(calls[i-1].Time) > gap {
			runs = append(runs, nil)
		}
		runs[len(runs)-1] = append(runs[len(runs)-1], c)
	}
	return runs
}

type stats struct {
	runs, searches, empty, repeated, opened int
	perRun                                  []int
}

// measure counts, over the runs that search at all, the searches that found
// nothing, were followed by another search, or had a hit's law opened later
// in the run.
func measure(runs [][]call) stats {
	var s stats
	for _, run := range runs {
		n := 0
		for i, c := range run {
			if !c.isSearch() {
				continue
			}
			n++
			if c.Results == 0 {
				s.empty++
			}
			if slices.ContainsFunc(run[i+1:], call.isSearch) {
				s.repeated++
			}
			if slices.ContainsFunc(run[i+1:], func(later call) bool {
				return later.Tool == "get_provision" && slices.ContainsFunc(c.Hits, func(hit string) bool {
					doc, _, _ := strings.Cut(hit, " ")
					return doc == later.Args.DocumentID
				})
			}) {
				s.opened++
			}
		}
		if n > 0 {
			s.runs++
			s.searches += n
			s.perRun = append(s.perRun, n)
		}
	}
	slices.Sort(s.perRun)
	return s
}

func searches(run []call) []call {
	return slices.DeleteFunc(slices.Clone(run), func(c call) bool { return !c.isSearch() })
}

func report(w io.Writer, runs [][]call, n int) {
	s := measure(runs)
	if s.runs == 0 {
		fmt.Fprintln(w, "no searches in the log")
		return
	}
	percent := func(k int) string { return fmt.Sprintf("%d (%d%%)", k, 100*k/s.searches) }
	fmt.Fprintf(w, "runs with searches     %d\n", s.runs)
	fmt.Fprintf(w, "searches per run       mean %.1f, median %d, max %d\n",
		float64(s.searches)/float64(s.runs), s.perRun[len(s.perRun)/2], s.perRun[len(s.perRun)-1])
	fmt.Fprintf(w, "searches               %d\n", s.searches)
	fmt.Fprintf(w, "  found nothing        %s\n", percent(s.empty))
	fmt.Fprintf(w, "  searched again       %s\n", percent(s.repeated))
	fmt.Fprintf(w, "  law of a hit opened  %s\n", percent(s.opened))

	slices.SortStableFunc(runs, func(a, b []call) int { return cmp.Compare(len(searches(b)), len(searches(a))) })
	fmt.Fprintln(w, "\nlongest runs")
	for _, run := range runs[:min(n, len(runs))] {
		found := searches(run)
		if len(found) < 2 {
			break
		}
		fmt.Fprintf(w, "%s, %d searches\n", run[0].Time.Format(time.DateTime), len(found))
		for _, c := range found {
			fmt.Fprintf(w, "    %3d results  %s\n", c.Results, c.Args.Query)
		}
	}
}
