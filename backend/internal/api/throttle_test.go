package api

import (
	"context"
	"testing"
	"time"
)

func TestAuthThrottleIPLimit(t *testing.T) {
	th := newAuthThrottle()
	now := time.Now()
	th.now = func() time.Time { return now }
	for i := 0; i < authIPLimit; i++ {
		if !th.allowIP("1.2.3.4") {
			t.Fatalf("attempt %d refused early", i)
		}
	}
	if th.allowIP("1.2.3.4") {
		t.Fatal("attempt over the limit was allowed")
	}
	if !th.allowIP("5.6.7.8") {
		t.Fatal("other IP must be unaffected")
	}
	now = now.Add(authIPWindow)
	if !th.allowIP("1.2.3.4") {
		t.Fatal("window did not reset")
	}
}

func TestAuthThrottleEmailLockout(t *testing.T) {
	th := newAuthThrottle()
	for i := 0; i < authFailLimit; i++ {
		if th.emailLocked("a@b.c") {
			t.Fatalf("locked after %d failures", i)
		}
		th.recordFailure("a@b.c")
	}
	if !th.emailLocked("a@b.c") {
		t.Fatal("not locked after limit")
	}
	th.clearFailures("a@b.c")
	if th.emailLocked("a@b.c") {
		t.Fatal("still locked after clear")
	}
}

func TestAuthThrottleBoundsConcurrentHashes(t *testing.T) {
	th := newAuthThrottle()
	var rel []func()
	for i := 0; i < maxConcurrentHash; i++ {
		r, ok := th.acquire(context.Background())
		if !ok {
			t.Fatal("slot refused")
		}
		rel = append(rel, r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, ok := th.acquire(ctx); ok {
		t.Fatal("slot granted beyond the cap")
	}
	rel[0]()
	if _, ok := th.acquire(context.Background()); !ok {
		t.Fatal("slot not freed")
	}
}
