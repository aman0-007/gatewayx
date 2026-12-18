// Package logstream is an in-process pub/sub hub that fans request events out
// to per-tenant live-log subscribers. Publishing never blocks.
package logstream

import (
	"sync"
	"time"
)

const (
	SubBuffer  = 16
	MaxPerUser = 5
)

// Event is the SSE payload. It never carries query strings or key material.
type Event struct {
	Time       time.Time `json:"time"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	Status     int       `json:"status"`
	LatencyMs  int       `json:"latency_ms"`
	CacheHit   bool      `json:"cache_hit"`
	ClientIP   string    `json:"client_ip"`
	PathPrefix string    `json:"path_prefix"`
	RequestID  string    `json:"request_id"`
}

type Sub struct {
	C    chan Event
	user string
}

type Hub struct {
	mu   sync.RWMutex
	subs map[string]map[*Sub]struct{}
	done chan struct{}
	once sync.Once
}

func New() *Hub { return &Hub{subs: map[string]map[*Sub]struct{}{}, done: make(chan struct{})} }

// Done is closed by Close; streams end when it fires (graceful shutdown).
func (h *Hub) Done() <-chan struct{} { return h.done }

// Close tells every stream to end. Safe to call more than once.
func (h *Hub) Close() { h.once.Do(func() { close(h.done) }) }

// Subscribe registers a subscriber for userID; false when the per-user limit is reached.
func (h *Hub) Subscribe(userID string) (*Sub, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.subs[userID]
	if len(m) >= MaxPerUser {
		return nil, false
	}
	if m == nil {
		m = map[*Sub]struct{}{}
		h.subs[userID] = m
	}
	s := &Sub{C: make(chan Event, SubBuffer), user: userID}
	m[s] = struct{}{}
	return s, true
}

func (h *Hub) Unsubscribe(s *Sub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m := h.subs[s.user]; m != nil {
		delete(m, s)
		if len(m) == 0 {
			delete(h.subs, s.user)
		}
	}
}

// Publish delivers e to userID's subscribers only. A full subscriber buffer
// drops the event for that subscriber; the call never blocks. Empty userID
// (unmatched route) is never delivered.
func (h *Hub) Publish(userID string, e Event) {
	if userID == "" {
		return
	}
	h.mu.RLock()
	for s := range h.subs[userID] {
		select {
		case s.C <- e:
		default:
		}
	}
	h.mu.RUnlock()
}

// Count returns the number of live subscriptions (all users).
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	n := 0
	for _, m := range h.subs {
		n += len(m)
	}
	return n
}
