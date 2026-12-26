package server

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store/storetest"
	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/tools"
)

// callTools runs the calls against a server set up like the real ones.
func callTools(t *testing.T, calls ...*mcp.CallToolParams) {
	t.Helper()
	s := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	tools.Register(s, storetest.NewTestDb(t), nil)
	addQueryLog(s)
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "client"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for _, call := range calls {
		if _, err := client.CallTool(t.Context(), call); err != nil {
			t.Fatal(err)
		}
	}
}

func TestQueryLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "log")
	t.Setenv(queryLogDirEnv, dir)
	callTools(t,
		&mcp.CallToolParams{Name: "get_provision", Arguments: map[string]any{"document_id": "doc-inforce"}},
		&mcp.CallToolParams{Name: "get_provision"}, // missing document_id
	)

	files, err := filepath.Glob(filepath.Join(dir, "queries-*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("log files = %v, %v, want one", files, err)
	}
	if info, err := os.Stat(files[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("log file mode = %v, %v, want 0600", info.Mode(), err)
	}
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var entries []queryLogEntry
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var e queryLogEntry
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want 2 tool calls and nothing else", entries)
	}
	first, second := entries[0], entries[1]
	if first.Tool != "get_provision" || string(first.Args) != `{"document_id":"doc-inforce"}` ||
		first.Results == 0 || len(first.Hits) == 0 || first.Error {
		t.Errorf("first entry = %+v", first)
	}
	if !second.Error || second.Results != 0 {
		t.Errorf("second entry = %+v, want an error without results", second)
	}
	if first.Session == "" || first.Session != second.Session {
		t.Errorf("sessions %q and %q, want the same", first.Session, second.Session)
	}
}

func TestQueryLogIsOffByDefault(t *testing.T) {
	t.Setenv(queryLogDirEnv, "")
	t.Chdir(t.TempDir())
	callTools(t, &mcp.CallToolParams{Name: "list_sources"})
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Errorf("wrote %v, %v without being asked", entries, err)
	}
}

func TestQueryLogExpiry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	for _, name := range []string{"queries-2026-11-01.jsonl", "queries-2026-12-01.jsonl", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l := &queryLog{dir: dir}
	if err := l.open(now); err != nil {
		t.Fatal(err)
	}
	defer l.file.Close()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	want := []string{"notes.txt", "queries-2026-12-01.jsonl", "queries-2026-12-26.jsonl"}
	if len(names) != len(want) || names[0] != want[0] || names[1] != want[1] || names[2] != want[2] {
		t.Errorf("files = %v, want %v", names, want)
	}
}
