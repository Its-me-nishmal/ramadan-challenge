package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// DefaultHeartbeat is the `: ping` comment interval.
const DefaultHeartbeat = 15 * time.Second

// Snapshot is the initial event of a stream.
type Snapshot struct {
	Type string // defaults to "snapshot"
	Data any
	// Done closes the stream right after the snapshot (e.g. terminal order).
	Done bool
}

// Stream configures one SSE response.
type Stream struct {
	Hub   ports.Hub
	Scope string
	// Snapshot builds the initial state. Called on first connect and after a replay gap.
	Snapshot func(ctx context.Context) (*Snapshot, error)
	// Terminal closes the stream after an event for which it returns true.
	Terminal func(ev domain.Event) bool
	// Heartbeat overrides DefaultHeartbeat (tests).
	Heartbeat time.Duration
}

// Serve writes the SSE wire format from CONTRACT section 5 until the client leaves,
// the consumer is dropped, or a terminal event is sent.
func Serve(w http.ResponseWriter, r *http.Request, st Stream) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, `{"error":{"code":"internal","message":"streaming unsupported"}}`, http.StatusInternalServerError)
		return
	}
	hb := st.Heartbeat
	if hb <= 0 {
		hb = DefaultHeartbeat
	}
	lastID := parseLastID(r)

	// Subscribe before building the snapshot so no event is lost in between.
	events, gap, cancel := st.Hub.Subscribe(st.Scope, lastID)
	defer cancel()

	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, "retry: 2000\n\n"); err != nil {
		return
	}
	fl.Flush()

	if (lastID == 0 || gap) && st.Snapshot != nil {
		snap, err := st.Snapshot(r.Context())
		if err != nil || snap == nil {
			return
		}
		typ := snap.Type
		if typ == "" {
			typ = "snapshot"
		}
		raw, _ := json.Marshal(snap.Data)
		// Snapshot carries no id so the client's Last-Event-ID stays on the last real event.
		if writeEvent(w, fl, 0, typ, raw) != nil || snap.Done {
			return
		}
	}

	tick := time.NewTicker(hb)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-events:
			if !open {
				return // dropped as slow consumer or hub cancel; client reconnects with Last-Event-ID
			}
			if writeEvent(w, fl, ev.ID, ev.Type, ev.Data) != nil {
				return
			}
			if st.Terminal != nil && st.Terminal(ev) {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func writeEvent(w http.ResponseWriter, fl http.Flusher, id int64, typ string, data []byte) error {
	var b strings.Builder
	if id > 0 {
		b.WriteString("id: " + strconv.FormatInt(id, 10) + "\n")
	}
	b.WriteString("event: " + sanitize(typ) + "\n")
	if len(data) == 0 {
		data = []byte("null")
	}
	// JSON from Marshal has no raw newlines, but guard anyway: one data line per line.
	for _, line := range strings.Split(string(data), "\n") {
		b.WriteString("data: " + line + "\n")
	}
	b.WriteString("\n")
	if _, err := fmt.Fprint(w, b.String()); err != nil {
		return err
	}
	fl.Flush()
	return nil
}

func sanitize(s string) string {
	return strings.NewReplacer("\n", "", "\r", "").Replace(s)
}

func parseLastID(r *http.Request) int64 {
	v := r.Header.Get("Last-Event-ID")
	if v == "" {
		v = r.URL.Query().Get("last_event_id")
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
