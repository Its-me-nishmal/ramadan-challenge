// Package realtime is the in-process SSE broadcast hub and HTTP SSE writer.
package realtime

import (
	"encoding/json"
	"sync"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

const (
	// RingSize is the per-scope replay buffer length.
	RingSize = 256
	// subBuffer must hold a full replay plus live headroom.
	subBuffer = RingSize + 64
)

// Options tunes a Hub. Zero values pick defaults.
type Options struct {
	// IdleTTL is how long a scope with no subscribers is kept after its last publish.
	IdleTTL time.Duration
	// Now is injectable for tests.
	Now func() time.Time
}

type subscriber struct {
	ch   chan domain.Event
	dead bool
}

type scope struct {
	nextID   int64
	ring     []domain.Event // oldest first, len <= RingSize
	subs     map[*subscriber]struct{}
	lastUsed time.Time
}

// Hub implements ports.Hub.
type Hub struct {
	mu     sync.Mutex
	scopes map[string]*scope
	ttl    time.Duration
	now    func() time.Time
	// dropped counts slow consumers that were disconnected.
	dropped int64
}

var _ ports.Hub = (*Hub)(nil)

// NewHub creates a hub.
func NewHub(o Options) *Hub {
	if o.IdleTTL <= 0 {
		o.IdleTTL = 10 * time.Minute
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Hub{scopes: map[string]*scope{}, ttl: o.IdleTTL, now: o.Now}
}

func (h *Hub) scopeLocked(name string) *scope {
	s := h.scopes[name]
	if s == nil {
		// Seeding from the clock keeps ids monotonic across scope GC and process restarts,
		// so a stale Last-Event-ID is always detected as a gap.
		s = &scope{nextID: h.now().UnixMilli() * 1000, subs: map[*subscriber]struct{}{}}
		h.scopes[name] = s
	}
	s.lastUsed = h.now()
	return s
}

// Publish assigns the next id, stores the event and fans it out without ever blocking.
func (h *Hub) Publish(scopeName, eventType string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		raw = []byte(`null`)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.scopeLocked(scopeName)
	s.nextID++
	ev := domain.Event{ID: s.nextID, Type: eventType, Data: raw}
	if len(s.ring) >= RingSize {
		copy(s.ring, s.ring[1:])
		s.ring[len(s.ring)-1] = ev
	} else {
		s.ring = append(s.ring, ev)
	}
	for sub := range s.subs {
		select {
		case sub.ch <- ev:
		default:
			// Slow consumer: drop it. It reconnects with Last-Event-ID.
			h.dropLocked(s, sub)
		}
	}
}

func (h *Hub) dropLocked(s *scope, sub *subscriber) {
	if sub.dead {
		return
	}
	sub.dead = true
	delete(s.subs, sub)
	close(sub.ch)
	h.dropped++
}

// Subscribe registers a subscriber. lastID==0 means "live only". If lastID is older than the
// ring (or from a previous process), replayGap is true and nothing is replayed.
func (h *Hub) Subscribe(scopeName string, lastID int64) (<-chan domain.Event, bool, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.scopeLocked(scopeName)
	sub := &subscriber{ch: make(chan domain.Event, subBuffer)}
	gap := false
	if lastID > 0 {
		switch {
		case lastID > s.nextID:
			gap = true // from a previous incarnation
		case lastID == s.nextID:
			// fully caught up
		case len(s.ring) == 0 || lastID+1 < s.ring[0].ID:
			gap = true
		default:
			for _, ev := range s.ring {
				if ev.ID > lastID {
					sub.ch <- ev
				}
			}
		}
	}
	s.subs[sub] = struct{}{}
	cancel := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if cur := h.scopes[scopeName]; cur != nil {
			if _, ok := cur.subs[sub]; ok {
				delete(cur.subs, sub)
			}
			cur.lastUsed = h.now()
		}
		if !sub.dead {
			sub.dead = true
			close(sub.ch)
		}
	}
	return sub.ch, gap, cancel
}

// GC removes scopes with no subscribers that were idle longer than the TTL. Returns removed count.
func (h *Hub) GC() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	cutoff := h.now().Add(-h.ttl)
	for name, s := range h.scopes {
		if len(s.subs) == 0 && s.lastUsed.Before(cutoff) {
			delete(h.scopes, name)
			n++
		}
	}
	return n
}

// RunGC calls GC every interval until stop is closed.
func (h *Hub) RunGC(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			h.GC()
		case <-stop:
			return
		}
	}
}

// Stats is for tests and diagnostics.
func (h *Hub) Stats() (scopes int, subscribers int, dropped int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.scopes {
		subscribers += len(s.subs)
	}
	return len(h.scopes), subscribers, h.dropped
}
