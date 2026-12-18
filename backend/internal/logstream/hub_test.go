package logstream

import "testing"

func TestCloseSignalsStreamsAndIsIdempotent(t *testing.T) {
	h := New()
	select {
	case <-h.Done():
		t.Fatal("done before Close")
	default:
	}
	h.Close()
	h.Close()
	select {
	case <-h.Done():
	default:
		t.Fatal("Done not closed")
	}
}
