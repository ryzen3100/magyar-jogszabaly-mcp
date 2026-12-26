// Opt-in log of tool calls, for finding out which questions take many
// searches (tools/query-report reads it).

package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// queryLogDirEnv names the directory of the log. Unset means no logging:
	// questions can reveal a client's matter.
	queryLogDirEnv = "HUNGARIAN_LAW_QUERY_LOG_DIR"

	queryLogRetention = 30 * 24 * time.Hour
	queryLogName      = "queries-2006-01-02.jsonl"
	queryLogMaxHits   = 10
)

// queryLogEntry is one line of the log.
type queryLogEntry struct {
	Time    time.Time       `json:"time"`
	Session string          `json:"session"`
	Tool    string          `json:"tool"`
	Args    json.RawMessage `json:"args,omitempty"`
	Millis  int64           `json:"ms"`
	Results int             `json:"results"`
	Hits    []string        `json:"hits,omitempty"` // "document_id provision_ref", best first
	Error   bool            `json:"error,omitempty"`
}

// queryLog appends entries to one file per day and deletes its files once they
// are older than queryLogRetention.
type queryLog struct {
	dir string
	// session stands in for the missing session id of stdio, where one process
	// serves one client.
	session string

	mu   sync.Mutex
	name string // of the open file
	file *os.File
}

// addQueryLog makes the server log its tool calls if the operator asked for it.
// A log that cannot be written is reported, but does not stop the server.
func addQueryLog(s *mcp.Server) {
	dir := os.Getenv(queryLogDirEnv)
	if dir == "" {
		return
	}
	l := &queryLog{dir: dir, session: newSessionID()}
	if err := l.open(time.Now()); err != nil {
		logf("Query log is off, %s: %v", queryLogDirEnv, err)
		return
	}
	s.AddReceivingMiddleware(l.middleware)
	logf("Logging tool calls to %s for %d days", dir, int(queryLogRetention.Hours()/24))
}

func (l *queryLog) middleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		start := time.Now()
		result, err := next(ctx, method, req)
		call, ok := req.(*mcp.CallToolRequest)
		if !ok {
			return result, err
		}
		entry := queryLogEntry{
			Time:    start.UTC(),
			Session: l.session,
			Tool:    call.Params.Name,
			Args:    call.Params.Arguments,
			Millis:  time.Since(start).Milliseconds(),
			Error:   err != nil,
		}
		if call.Session != nil && call.Session.ID() != "" {
			entry.Session = call.Session.ID()
		}
		if r, ok := result.(*mcp.CallToolResult); ok && r != nil {
			entry.Error = entry.Error || r.IsError
			entry.Results, entry.Hits = countResults(r)
		}
		// A full disk must not fail the call itself.
		if werr := l.write(start, entry); werr != nil {
			logf("Query log: %v", werr)
		}
		return result, err
	}
}

// countResults reads the number of results and the first hits from a tool
// response. Tools with a single result object count as one.
func countResults(r *mcp.CallToolResult) (int, []string) {
	if r.IsError || len(r.Content) == 0 {
		return 0, nil
	}
	text, ok := r.Content[0].(*mcp.TextContent)
	if !ok {
		return 0, nil
	}
	var response struct {
		Results json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal([]byte(text.Text), &response); err != nil || response.Results == nil {
		return 0, nil
	}
	var rows []struct {
		DocumentID   string `json:"document_id"`
		ProvisionRef string `json:"provision_ref"`
	}
	if err := json.Unmarshal(response.Results, &rows); err != nil {
		return 1, nil
	}
	var hits []string
	for _, row := range rows[:min(len(rows), queryLogMaxHits)] {
		if row.DocumentID != "" {
			hits = append(hits, row.DocumentID+" "+row.ProvisionRef)
		}
	}
	return len(rows), hits
}

func (l *queryLog) write(now time.Time, entry queryLogEntry) error {
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.open(now); err != nil {
		return err
	}
	_, err = l.file.Write(append(line, '\n'))
	return err
}

// open switches to the file of the day and deletes expired files.
func (l *queryLog) open(now time.Time) error {
	name := now.UTC().Format(queryLogName)
	if name == l.name {
		return nil
	}
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(l.dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if l.file != nil {
		l.file.Close()
	}
	l.file, l.name = file, name

	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		// Parse accepts nothing but this log's own file names.
		day, err := time.Parse(queryLogName, e.Name())
		if err != nil || now.Sub(day) <= queryLogRetention+24*time.Hour {
			continue
		}
		if err := os.Remove(filepath.Join(l.dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
