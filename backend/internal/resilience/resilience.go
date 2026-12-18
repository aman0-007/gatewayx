// Package resilience holds the per-route bulkhead (concurrency cap) and circuit
// breaker. State is per process and keyed by route ID plus config version, so
// editing a route starts it from a clean slate.
package resilience

import (
	"sync"
	"time"

	"github.com/sony/gobreaker"
)

// Config sets the breaker thresholds.
type Config struct {
	MinRequests  uint32        // requests in the window before the breaker may trip
	FailureRatio float64       // trip at or above this failed fraction
	OpenFor      time.Duration // how long the circuit stays open
	HalfOpenMax  uint32        // probe requests allowed while half-open
	Window       time.Duration // closed-state counting window
}

func (c Config) withDefaults() Config {
	if c.MinRequests == 0 {
		c.MinRequests = 5
	}
	if c.FailureRatio <= 0 {
		c.FailureRatio = 0.5
	}
	if c.OpenFor <= 0 {
		c.OpenFor = 30 * time.Second
	}
	if c.HalfOpenMax == 0 {
		c.HalfOpenMax = 3
	}
	if c.Window <= 0 {
		c.Window = 60 * time.Second
	}
	return c
}

// Guard is the bulkhead and breaker of one route.
type Guard struct {
	ver string
	sem chan struct{}
	cb  *gobreaker.TwoStepCircuitBreaker
}

// Registry hands out one Guard per route.
type Registry struct {
	cfg Config
	mu  sync.Mutex
	m   map[string]*Guard
}

func New(cfg Config) *Registry {
	return &Registry{cfg: cfg.withDefaults(), m: map[string]*Guard{}}
}

// For returns the guard for a route, replacing it when the config version or
// the concurrency cap changed.
func (r *Registry) For(routeID, ver string, maxConcurrent int) *Guard {
	r.mu.Lock()
	defer r.mu.Unlock()
	if g, ok := r.m[routeID]; ok && g.ver == ver {
		return g
	}
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	cfg := r.cfg
	g := &Guard{
		ver: ver,
		sem: make(chan struct{}, maxConcurrent),
		cb: gobreaker.NewTwoStepCircuitBreaker(gobreaker.Settings{
			Name:        routeID,
			MaxRequests: cfg.HalfOpenMax,
			Interval:    cfg.Window,
			Timeout:     cfg.OpenFor,
			ReadyToTrip: func(c gobreaker.Counts) bool {
				return c.Requests >= cfg.MinRequests && float64(c.TotalFailures)/float64(c.Requests) >= cfg.FailureRatio
			},
		}),
	}
	r.m[routeID] = g
	return g
}

// State reports "closed", "open" or "half-open" (closed for unknown routes).
func (r *Registry) State(routeID string) string {
	r.mu.Lock()
	g := r.m[routeID]
	r.mu.Unlock()
	if g == nil {
		return "closed"
	}
	switch g.cb.State() {
	case gobreaker.StateOpen:
		return "open"
	case gobreaker.StateHalfOpen:
		return "half-open"
	}
	return "closed"
}

// Acquire takes a bulkhead slot without blocking. The returned func releases it.
func (g *Guard) Acquire() (release func(), ok bool) {
	select {
	case g.sem <- struct{}{}:
		return func() { <-g.sem }, true
	default:
		return nil, false
	}
}

// Allow asks the breaker for permission. ok=false means the circuit is open
// (or the half-open probe quota is used up). done must be called exactly once.
func (g *Guard) Allow() (done func(success bool), ok bool) {
	d, err := g.cb.Allow()
	if err != nil {
		return nil, false
	}
	return d, true
}
