package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Autumn-27/artex/internal/data/db"
)

// streamActivity is the live SSE tail: it replays history after ?since=<seq>, then
// pushes each newly appended activity for the task. The seq cursor makes history +
// live join gap-free; on reconnect the client passes its last seq to catch any
// dropped events. Optional ?intent=<id> scopes the stream to one worker session.
// getLogs returns recent backend log lines (Seq > since), newest-last.
func (s *Server) getLogs(w http.ResponseWriter, r *http.Request) {
	since := int64(atoiDefault(r.URL.Query().Get("since"), 0))
	limit := atoiDefault(r.URL.Query().Get("limit"), 500)
	lines, cursor := logSink.recent(since, limit)
	writeJSON(w, 200, map[string]any{"items": lines, "cursor": cursor})
}

// getLogsHistory returns older log lines from the DB (before a given db_id).
// GET /api/logs/history?before=<db_id>&limit=200
// Returns {items:[LogLine], has_more: bool}.
func (s *Server) getLogsHistory(w http.ResponseWriter, r *http.Request) {
	if s.m.pg == nil {
		writeJSON(w, 200, map[string]any{"items": []any{}, "has_more": false})
		return
	}
	query := r.URL.Query()
	before, err := strconv.ParseInt(query.Get("before"), 10, 64)
	if err != nil {
		before = 0
	}
	limit := min(atoiDefault(query.Get("limit"), 200), 500)
	if limit <= 0 {
		limit = 200
	}
	// Fetch one extra row to distinguish a full final page from one with more
	// history. IDs can have gaps, so the oldest ID alone cannot tell us.
	ctx, cancel := context.WithTimeout(r.Context(), logDatabaseTimeout)
	defer cancel()
	var rows []*db.DBLog
	if before <= 0 {
		rows, err = s.m.pg.RecentLogsContext(ctx, limit+1)
	} else {
		rows, err = s.m.pg.ListLogsBeforeContext(ctx, before, limit+1)
	}
	if err != nil {
		switch {
		case r.Context().Err() == context.Canceled:
			return // The client has gone away.
		case ctx.Err() == context.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded):
			writeErr(w, http.StatusGatewayTimeout, "log history query timed out")
		default:
			// Keep database diagnostics out of both the response and the log sink.
			fmt.Fprintln(os.Stderr, "[logsink] history read: failed")
			writeErr(w, http.StatusInternalServerError, "log history unavailable")
		}
		return
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[1:] // Both queries return oldest first.
	}
	items := make([]LogLine, len(rows))
	for i, row := range rows {
		items[i] = logLineFromDB(row)
	}
	writeJSON(w, 200, map[string]any{"items": items, "has_more": hasMore})
}

// streamLogs is the live SSE tail of the backend log: replays history after
// ?since=<seq>, then pushes each new line.
func (s *Server) streamLogs(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "streaming unsupported")
		return
	}
	if _, ok := requestPrincipal(r); !ok {
		writeErr(w, 401, "Unauthorized")
		return
	}
	tok := extractToken(r) // checked again on every line and keep-alive
	since := int64(atoiDefault(r.URL.Query().Get("since"), 0))
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, unsub := logSink.subscribe()
	defer unsub()
	send := func(l LogLine) {
		b, _ := json.Marshal(l)
		fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}
	lines, cursor := logSink.recent(since, 1000)
	for _, l := range lines {
		if !s.sessionOK(tok) {
			return
		}
		send(l)
	}
	if cursor > since {
		since = cursor
	}
	flusher.Flush()

	ctx := r.Context()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case l, ok := <-ch:
			if !ok || !s.sessionOK(tok) {
				return
			}
			if l.Seq <= since {
				continue
			}
			since = l.Seq
			send(l)
		case <-ping.C:
			if !s.sessionOK(tok) {
				return
			}
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
