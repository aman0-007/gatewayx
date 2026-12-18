package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"gatewayx/internal/routecache"
)

func TestValidSlug(t *testing.T) {
	for _, ok := range []string{"abc", "aman", "a-b-c", "u1234567890"} {
		if !validSlug(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	long := make([]byte, 5000)
	for i := range long {
		long[i] = 'a'
	}
	for _, bad := range []string{"", "ab", "Aman", "a_b", "a.b", "a%00", string(long)} {
		if validSlug(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

type countingRoutes struct{ n int }

func (c *countingRoutes) Get(context.Context, string) ([]routecache.Route, error) {
	c.n++
	return nil, nil
}

func TestJunkSlugNeverReachesRouteLookup(t *testing.T) {
	cr := &countingRoutes{}
	h := New(Options{Routes: cr})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/NOT_A_SLUG/x", nil))
	if rec.Code != http.StatusNotFound || cr.n != 0 {
		t.Fatalf("code=%d lookups=%d", rec.Code, cr.n)
	}
}

func TestAbortedByClient(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	if abortedByClient(r) {
		t.Fatal("live request reported as aborted")
	}
	cancel()
	if !abortedByClient(r) {
		t.Fatal("cancelled request not reported as aborted")
	}
	dctx, dcancel := context.WithTimeout(context.Background(), 0)
	defer dcancel()
	if abortedByClient(httptest.NewRequest("GET", "/", nil).WithContext(dctx)) {
		t.Fatal("a route timeout must still count as an upstream failure")
	}
}
