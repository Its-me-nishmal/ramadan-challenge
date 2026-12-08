package realtime

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ramadanchallenge/internal/domain"
)

func recv(t *testing.T, ch <-chan domain.Event) domain.Event {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("channel closed")
		}
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for event")
	}
	return domain.Event{}
}

func TestFanOutAndMonotonic(t *testing.T) {
	h := NewHub(Options{})
	a, _, ca := h.Subscribe("s", 0)
	b, _, cb := h.Subscribe("s", 0)
	other, _, co := h.Subscribe("other", 0)
	defer ca()
	defer cb()
	defer co()
	for i := 0; i < 5; i++ {
		h.Publish("s", "total", map[string]int{"i": i})
	}
	var prev int64
	for i := 0; i < 5; i++ {
		ea, eb := recv(t, a), recv(t, b)
		if ea.ID != eb.ID || ea.ID <= prev {
			t.Fatalf("ids not monotonic/equal: %d %d prev %d", ea.ID, eb.ID, prev)
		}
		prev = ea.ID
		if ea.Type != "total" || string(ea.Data) != fmt.Sprintf(`{"i":%d}`, i) {
			t.Fatalf("bad event %+v", ea)
		}
	}
	select {
	case <-other:
		t.Fatal("scope leak")
	default:
	}
}

func TestReplayAndGap(t *testing.T) {
	h := NewHub(Options{})
	var ids []int64
	_, _, c := h.Subscribe("s", 0)
	for i := 0; i < 10; i++ {
		h.Publish("s", "e", i)
	}
	c()
	// grab ids via replay-from-start trick
	ch, _, c2 := h.Subscribe("s", 1) // too old => gap
	c2()
	_ = ch
	h.mu.Lock()
	for _, e := range h.scopes["s"].ring {
		ids = append(ids, e.ID)
	}
	h.mu.Unlock()

	ch, gap, cancel := h.Subscribe("s", ids[6])
	defer cancel()
	if gap {
		t.Fatal("unexpected gap")
	}
	for _, want := range ids[7:] {
		if got := recv(t, ch); got.ID != want {
			t.Fatalf("replay got %d want %d", got.ID, want)
		}
	}
	// caught up: no replay, no gap
	ch2, gap, c3 := h.Subscribe("s", ids[9])
	defer c3()
	if gap || len(ch2) != 0 {
		t.Fatal("caught-up subscribe should be empty")
	}
	// overflow ring -> gap for old id
	for i := 0; i < RingSize+10; i++ {
		h.Publish("s", "e", i)
	}
	_, gap, c4 := h.Subscribe("s", ids[3])
	defer c4()
	if !gap {
		t.Fatal("expected gap after ring overflow")
	}
	// future id (restart) -> gap
	_, gap, c5 := h.Subscribe("s", 1<<62)
	defer c5()
	if !gap {
		t.Fatal("expected gap for future id")
	}
}

func TestSlowConsumerDropped(t *testing.T) {
	h := NewHub(Options{})
	slow, _, cs := h.Subscribe("s", 0)
	defer cs()
	fast, _, cf := h.Subscribe("s", 0)
	defer cf()
	done := make(chan struct{})
	go func() {
		for i := 0; i < subBuffer+50; i++ {
			h.Publish("s", "e", i)
			select { // drain fast
			case <-fast:
			default:
			}
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("publisher blocked by slow consumer")
	}
	n := 0
	for range slow {
		n++
	}
	if n == 0 || n > subBuffer {
		t.Fatalf("slow consumer drained %d", n)
	}
	if _, subs, dropped := h.Stats(); dropped != 1 || subs != 1 {
		t.Fatalf("subs=%d dropped=%d", subs, dropped)
	}
}

func TestCancelCleansUpAndGC(t *testing.T) {
	now := time.Now()
	var mu sync.Mutex
	h := NewHub(Options{IdleTTL: time.Minute, Now: func() time.Time { mu.Lock(); defer mu.Unlock(); return now }})
	ch, _, cancel := h.Subscribe("s", 0)
	h.Publish("s", "e", 1)
	cancel()
	cancel() // idempotent
	if _, ok := <-ch; !ok {
		// drained the buffered event or closed; ensure closed eventually
	}
	if _, subs, _ := h.Stats(); subs != 0 {
		t.Fatal("subscriber not removed")
	}
	if h.GC() != 0 {
		t.Fatal("gc too eager")
	}
	mu.Lock()
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	if h.GC() != 1 {
		t.Fatal("idle scope not collected")
	}
	if sc, _, _ := h.Stats(); sc != 0 {
		t.Fatal("scope still present")
	}
	// scope with a subscriber survives
	_, _, c2 := h.Subscribe("keep", 0)
	defer c2()
	mu.Lock()
	now = now.Add(time.Hour)
	mu.Unlock()
	if h.GC() != 0 {
		t.Fatal("scope with subscriber collected")
	}
}

func TestConcurrentPublish(t *testing.T) {
	h := NewHub(Options{})
	ch, _, c := h.Subscribe("s", 0)
	defer c()
	var wg sync.WaitGroup
	const P, N = 8, 20
	for p := 0; p < P; p++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < N; i++ {
				h.Publish("s", "e", i)
			}
		}()
	}
	// concurrent subscribe/cancel churn
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			_, _, cc := h.Subscribe("s", 0)
			cc()
		}
	}()
	wg.Wait()
	var prev int64
	for i := 0; i < P*N; i++ {
		ev := recv(t, ch)
		if ev.ID <= prev {
			t.Fatalf("out of order %d <= %d", ev.ID, prev)
		}
		prev = ev.ID
	}
}

// ---- SSE handler ----

type sseClient struct {
	resp *http.Response
	rd   *bufio.Reader
}

func dial(t *testing.T, ctx context.Context, url, lastID string) *sseClient {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return &sseClient{resp: resp, rd: bufio.NewReader(resp.Body)}
}

// frame reads until a blank line, returns lines.
func (c *sseClient) frame(t *testing.T) []string {
	t.Helper()
	var lines []string
	for {
		l, err := c.rd.ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v (got %v)", err, lines)
		}
		l = strings.TrimRight(l, "\n")
		if l == "" {
			return lines
		}
		lines = append(lines, l)
	}
}

func TestSSEWireFormatSnapshotAndEvents(t *testing.T) {
	h := NewHub(Options{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Serve(w, r, Stream{Hub: h, Scope: "camp:1", Heartbeat: 30 * time.Millisecond,
			Snapshot: func(ctx context.Context) (*Snapshot, error) {
				return &Snapshot{Data: map[string]int{"total_paise": 5}}, nil
			}})
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	c := dial(t, ctx, srv.URL, "")
	defer c.resp.Body.Close()
	if ct := c.resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatal(ct)
	}
	if c.resp.Header.Get("Cache-Control") != "no-cache, no-transform" || c.resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("bad headers", c.resp.Header)
	}
	if f := c.frame(t); len(f) != 1 || f[0] != "retry: 2000" {
		t.Fatalf("first frame %v", f)
	}
	if f := c.frame(t); len(f) != 2 || f[0] != "event: snapshot" || f[1] != `data: {"total_paise":5}` {
		t.Fatalf("snapshot frame %v", f)
	}
	h.Publish("camp:1", "total", map[string]int{"total_paise": 10})
	var got []string
	for { // skip pings
		f := c.frame(t)
		if f[0] == ": ping" {
			continue
		}
		got = f
		break
	}
	if len(got) != 3 || !strings.HasPrefix(got[0], "id: ") || got[1] != "event: total" || got[2] != `data: {"total_paise":10}` {
		t.Fatalf("event frame %v", got)
	}
	// heartbeat observed
	sawPing := false
	for i := 0; i < 5 && !sawPing; i++ {
		sawPing = c.frame(t)[0] == ": ping"
	}
	if !sawPing {
		t.Fatal("no heartbeat")
	}
	cancel()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, subs, _ := h.Stats(); subs == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("context cancel did not unsubscribe")
}

func TestSSEReplayAndGapSnapshot(t *testing.T) {
	h := NewHub(Options{})
	snaps := 0
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Serve(w, r, Stream{Hub: h, Scope: "s", Heartbeat: time.Hour,
			Snapshot: func(ctx context.Context) (*Snapshot, error) {
				mu.Lock()
				snaps++
				mu.Unlock()
				return &Snapshot{Data: 1}, nil
			}})
	}))
	defer srv.Close()
	for i := 0; i < 3; i++ {
		h.Publish("s", "e", i)
	}
	h.mu.Lock()
	first := h.scopes["s"].ring[0].ID
	h.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := dial(t, ctx, srv.URL, fmt.Sprint(first))
	c.frame(t) // retry
	for want := first + 1; want <= first+2; want++ {
		f := c.frame(t)
		if f[0] != fmt.Sprintf("id: %d", want) {
			t.Fatalf("replay frame %v want id %d", f, want)
		}
	}
	mu.Lock()
	if snaps != 0 {
		t.Fatal("snapshot sent on clean replay")
	}
	mu.Unlock()
	c.resp.Body.Close()

	// gap => snapshot
	c2 := dial(t, ctx, srv.URL, "5")
	defer c2.resp.Body.Close()
	c2.frame(t)
	if f := c2.frame(t); f[0] != "event: snapshot" {
		t.Fatalf("expected snapshot on gap, got %v", f)
	}
}

func TestSSETerminalCloses(t *testing.T) {
	h := NewHub(Options{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Serve(w, r, Stream{Hub: h, Scope: "o", Heartbeat: time.Hour,
			Terminal: func(ev domain.Event) bool {
				return ev.Type == "status" && strings.Contains(string(ev.Data), "collected")
			}})
	}))
	defer srv.Close()
	c := dial(t, context.Background(), srv.URL, "")
	defer c.resp.Body.Close()
	c.frame(t)
	h.Publish("o", "status", map[string]string{"status": "collected"})
	c.frame(t)
	if _, err := c.rd.ReadString('\n'); err == nil {
		t.Fatal("stream should be closed after terminal event")
	}
}
