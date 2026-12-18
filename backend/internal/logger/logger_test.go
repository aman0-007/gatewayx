package logger

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

type blockedStore struct{ release chan struct{} }

func (s blockedStore) InsertLogs(context.Context, []Entry) error { <-s.release; return nil }
func (blockedStore) UpsertStats(context.Context, StatRow) error  { return nil }
func (blockedStore) TouchKeys(context.Context, []string, []time.Time) error {
	return nil
}
func (blockedStore) DeleteLogsBefore(context.Context, time.Time) (int64, error) { return 0, nil }

func TestRecordNeverBlocksWhenFull(t *testing.T) {
	st := blockedStore{release: make(chan struct{})}
	r := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{Buffer: 2, BatchSize: 1})
	r.Start()
	defer func() { close(st.release); r.Close() }()

	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			r.Record(Entry{RequestID: "x"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Record blocked on a full writer")
	}
	// writer holds at most 1 row (blocked insert) + 2 buffered
	if d := r.Dropped(); d < 990 {
		t.Errorf("dropped = %d, want most of 1000", d)
	}
}

func TestCountersSurviveDrops(t *testing.T) {
	st := blockedStore{release: make(chan struct{})}
	r := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{Buffer: 1})
	// counters are independent of the log channel
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); r.Count("route", 200, 12, false, time.Now()) }()
	}
	wg.Wait()
	total := int64(0)
	for _, s := range r.stats {
		total += s.requests
		if s.buckets[2] != s.requests { // 12ms -> bucket "<=25"
			t.Errorf("bucket: %v", s.buckets)
		}
	}
	if total != 50 {
		t.Errorf("counted %d", total)
	}
}

func TestBucketFor(t *testing.T) {
	for ms, want := range map[int]int{0: 0, 5: 0, 6: 1, 25: 2, 5000: 9, 5001: 10, 99999: 10} {
		if got := bucketFor(ms); got != want {
			t.Errorf("bucketFor(%d) = %d, want %d", ms, got, want)
		}
	}
}

func TestMiddlewareRecordsStatusAndPathOnly(t *testing.T) {
	st := &captureStore{}
	r := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{BatchEvery: 10 * time.Millisecond})
	r.Start()
	h := r.Middleware(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		MetaFrom(req.Context()).RouteID = ""
		w.WriteHeader(http.StatusTeapot)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/a/b?secret=1", nil))
	r.Close()
	if len(st.logs) != 1 || st.logs[0].Status != 418 || st.logs[0].Path != "/a/b" {
		t.Fatalf("%+v", st.logs)
	}
}

type captureStore struct {
	mu   sync.Mutex
	logs []Entry
}

func (s *captureStore) InsertLogs(_ context.Context, e []Entry) error {
	s.mu.Lock()
	s.logs = append(s.logs, e...)
	s.mu.Unlock()
	return nil
}
func (*captureStore) UpsertStats(context.Context, StatRow) error { return nil }
func (*captureStore) TouchKeys(context.Context, []string, []time.Time) error {
	return nil
}
func (*captureStore) DeleteLogsBefore(context.Context, time.Time) (int64, error) { return 0, nil }

func TestSanitizePathIsSafeForPostgres(t *testing.T) {
	long := "/" + strings.Repeat("é", maxPathLen) // multi-byte: byte cut lands mid-rune
	for _, in := range []string{"/a\x00b", "/bad\xff\xfe", long} {
		got := sanitizePath(in)
		if !utf8.ValidString(got) || strings.ContainsRune(got, 0) || len(got) > maxPathLen+4 {
			t.Fatalf("unsafe path %q from %q", got, in)
		}
	}
	if sanitizePath("/ok/path") != "/ok/path" {
		t.Fatal("clean path changed")
	}
}

func TestMiddlewareStoresSafePathForNULRequest(t *testing.T) {
	st := &captureStore{}
	r := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{BatchEvery: 10 * time.Millisecond})
	r.Start()
	h := r.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x/%00%ff", nil))
	r.Close()
	if len(st.logs) != 1 || strings.ContainsRune(st.logs[0].Path, 0) || !utf8.ValidString(st.logs[0].Path) {
		t.Fatalf("%q", st.logs[0].Path)
	}
}

func TestDroppedRowsAreLogged(t *testing.T) {
	var buf bytes.Buffer
	st := blockedStore{release: make(chan struct{})}
	r := New(st, slog.New(slog.NewTextHandler(&buf, nil)), Options{Buffer: 1, BatchSize: 1, StatsEvery: 10 * time.Millisecond})
	r.Start()
	for i := 0; i < 50; i++ {
		r.Record(Entry{})
	}
	time.Sleep(100 * time.Millisecond)
	close(st.release)
	r.Close()
	if !strings.Contains(buf.String(), "request log rows dropped") {
		t.Fatalf("drops not logged: %s", buf.String())
	}
}
