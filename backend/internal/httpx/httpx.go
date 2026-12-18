// Package httpx holds small JSON response helpers shared by both planes.
package httpx

import (
	"encoding/json"
	"net/http"
	"time"
)

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"error": msg})
}

// Timeouts are the HTTP server timeouts (slowloris and slow-body protection).
type Timeouts struct {
	ReadHeader, Read, Write, Idle time.Duration
}

// maxHeaderBytes caps request headers (net/http default is 1 MB).
const maxHeaderBytes = 32 << 10

// NewServer builds an http.Server with the gateway's timeouts applied.
func NewServer(addr string, h http.Handler, t Timeouts) *http.Server {
	return &http.Server{
		Addr: addr, Handler: h,
		MaxHeaderBytes:    maxHeaderBytes,
		ReadHeaderTimeout: t.ReadHeader, ReadTimeout: t.Read,
		WriteTimeout: t.Write, IdleTimeout: t.Idle,
	}
}
