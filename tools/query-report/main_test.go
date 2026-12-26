package main

import (
	"strings"
	"testing"
	"time"
)

func TestReport(t *testing.T) {
	t.Parallel()
	calls, err := readCalls(strings.NewReader(`{"time":"2026-12-26T10:00:00Z","session":"a","tool":"search_legislation","args":{"query":"túlóra"},"results":0}
{"time":"2026-12-26T10:00:20Z","session":"b","tool":"search_legislation","args":{"query":"más"},"results":1,"hits":["doc-2 s1"]}
{"time":"2026-12-26T10:01:00Z","session":"a","tool":"search_legislation","args":{"query":"rendkívüli munkaidő"},"results":2,"hits":["doc-1 s109","doc-1 s107"]}
{"time":"2026-12-26T10:01:30Z","session":"a","tool":"get_provision","args":{"document_id":"doc-1","section":"109"},"results":1}
{"time":"2026-12-26T11:00:00Z","session":"a","tool":"about","results":0}
`))
	if err != nil {
		t.Fatal(err)
	}
	runs := splitRuns(calls, 5*time.Minute)
	if len(runs) != 3 {
		t.Fatalf("runs = %d, want 3 (session a before and after the pause, session b)", len(runs))
	}
	s := measure(runs)
	if s.runs != 2 || s.searches != 3 || s.empty != 1 || s.repeated != 1 || s.opened != 1 {
		t.Errorf("stats = %+v, want 2 runs, 3 searches, 1 empty, 1 repeated, 1 opened", s)
	}
	var out strings.Builder
	report(&out, runs, 10)
	if !strings.Contains(out.String(), "2 searches\n") || !strings.Contains(out.String(), "rendkívüli munkaidő") {
		t.Errorf("report does not list the run with two searches:\n%s", &out)
	}
}
