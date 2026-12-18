package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"gatewayx/internal/httpx"
)

const (
	heartbeatEvery = 15 * time.Second
	maxStreamAge   = time.Hour // the browser's EventSource reconnects on its own
)

// logStream is the tenant's live request feed (SSE). Events come from the
// in-process hub and are filtered by the session user.
func (s *Server) logStream(w http.ResponseWriter, r *http.Request) {
	if s.Hub == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "live stream disabled")
		return
	}
	rc := http.NewResponseController(w)
	sub, ok := s.Hub.Subscribe(sessionFrom(r).UserID)
	if !ok {
		httpx.Error(w, http.StatusTooManyRequests, "too many open streams")
		return
	}
	defer s.Hub.Unsubscribe(sub)
	_ = rc.SetWriteDeadline(time.Time{}) // long-lived: no server write timeout
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil || rc.Flush() != nil {
		return
	}
	hb := time.NewTicker(heartbeatEvery)
	defer hb.Stop()
	maxAge := time.NewTimer(maxStreamAge)
	defer maxAge.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.Hub.Done():
			return
		case <-maxAge.C:
			return
		case <-hb.C:
			// End the stream once the session is gone (logout, expiry). A Redis
			// error is not proof of that, so only a definite "no session" ends it.
			if _, err := s.sess.get(r.Context(), r); err == errNoSession {
				return
			}
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case e := <-sub.C:
			b, _ := json.Marshal(e)
			if _, err := fmt.Fprintf(w, "event: log\ndata: %s\n\n", b); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}
