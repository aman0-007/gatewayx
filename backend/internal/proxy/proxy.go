// Package proxy is the data plane: route resolution and the reverse proxy.
package proxy

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"gatewayx/internal/cache"
	"gatewayx/internal/httpx"
	"gatewayx/internal/logger"
	"gatewayx/internal/middleware"
	"gatewayx/internal/resilience"
	"gatewayx/internal/routecache"
	"gatewayx/internal/secrets"
	"gatewayx/internal/shield"
	"gatewayx/internal/ssrf"
)

// RouteSource looks up a workspace's active routes.
type RouteSource interface {
	Get(ctx context.Context, slug string) ([]routecache.Route, error)
}

type Options struct {
	Routes       RouteSource
	Keys         KeySource
	Limiter      Limiter
	Box          *secrets.Box
	AllowCIDRs   []netip.Prefix
	MaxBodyBytes int64
	Log          *slog.Logger
	Cache        *cache.Cache         // nil disables the response cache
	Guards       *resilience.Registry // bulkheads and breakers; nil uses defaults
	Shield       *shield.Shield       // nil disables failed-auth and key-block tracking
	// Transport overrides the SSRF-safe transport (tests only).
	Transport http.RoundTripper
}

type target struct {
	url    *url.URL
	rest   string
	secret string
	err    error // set by the error handler; read by the circuit breaker
}

type ctxKey struct{}

type Handler struct {
	opts Options
	rp   *httputil.ReverseProxy
}

const maxRouteTimeout = 30 * time.Second

func New(o Options) *Handler {
	if o.Guards == nil {
		o.Guards = resilience.New(resilience.Config{})
	}
	h := &Handler{opts: o}
	var rt http.RoundTripper = o.Transport
	if rt == nil {
		rt = ssrf.NewTransport(o.AllowCIDRs, maxRouteTimeout)
	}
	h.rp = &httputil.ReverseProxy{
		Transport: rt,
		Rewrite: func(pr *httputil.ProxyRequest) {
			t := pr.In.Context().Value(ctxKey{}).(*target)
			out := pr.Out
			out.URL.Scheme = t.url.Scheme
			out.URL.Host = t.url.Host
			out.URL.Path = joinPath(t.url.Path, t.rest)
			out.URL.RawPath = ""
			out.Host = t.url.Host
			// Never forward credentials meant for the gateway or a client-chosen gateway secret.
			out.Header.Del("X-API-Key")
			out.Header.Del("X-Gateway-Secret")
			if t.secret != "" {
				out.Header.Set("X-Gateway-Secret", t.secret)
			}
			out.Header.Set("X-Request-ID", middleware.GetRequestID(pr.In.Context()))
			// Client-set "real IP" headers must not reach the upstream as if trusted.
			for _, k := range []string{"X-Real-Ip", "True-Client-Ip", "X-Client-Ip"} {
				out.Header.Del(k)
			}
			pr.SetXForwarded()
			if ip, ok := shield.IPFrom(pr.In.Context()); ok && ip.IsValid() {
				out.Header.Set("X-Forwarded-For", ip.String()) // client IP resolved with TRUSTED_PROXIES
			}
		},
		ErrorHandler: h.errorHandler,
	}
	return h
}

func joinPath(base, rest string) string {
	return strings.TrimRight(base, "/") + rest
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if !strings.HasPrefix(p, "/") {
		httpx.Error(w, http.StatusBadRequest, "bad request path")
		return
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			httpx.Error(w, http.StatusBadRequest, "bad request path")
			return
		}
	}
	trim := p[1:]
	slug, after, _ := strings.Cut(trim, "/")
	if !validSlug(slug) {
		httpx.Error(w, http.StatusNotFound, "route not found")
		return
	}
	routes, err := h.opts.Routes.Get(r.Context(), slug)
	if err != nil {
		h.opts.Log.Error("route lookup failed", "request_id", middleware.GetRequestID(r.Context()))
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	route, rest, ok := routecache.Match(routes, "/"+after)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "route not found")
		return
	}
	if !h.authorize(w, r, route, logger.MetaFrom(r.Context())) {
		return
	}
	if r.ContentLength > h.opts.MaxBodyBytes {
		// Declared size is already over the cap: refuse without contacting the upstream.
		httpx.Error(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	u, err := url.Parse(route.TargetURL)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "bad upstream")
		return
	}
	t := &target{url: u, rest: rest}
	if len(route.SecretEnc) > 0 {
		sec, err := h.opts.Box.Open(route.SecretEnc)
		if err != nil {
			h.opts.Log.Error("cannot decrypt upstream secret", "request_id", middleware.GetRequestID(r.Context()))
			httpx.Error(w, http.StatusBadGateway, "bad upstream")
			return
		}
		t.secret = string(sec)
	}
	timeout := time.Duration(route.TimeoutMs) * time.Millisecond
	if timeout <= 0 || timeout > maxRouteTimeout {
		timeout = maxRouteTimeout
	}
	ctx, cancel := context.WithTimeout(context.WithValue(r.Context(), ctxKey{}, t), timeout)
	defer cancel()
	r = r.WithContext(ctx)
	r.Body = http.MaxBytesReader(w, r.Body, h.opts.MaxBodyBytes)
	meta := logger.MetaFrom(r.Context())
	serve := func(w http.ResponseWriter, r *http.Request) { h.guarded(w, r, route, t) }
	if h.opts.Cache == nil {
		serve(w, r)
		return
	}
	h.opts.Cache.Serve(w, r, route, func() { meta.CacheHit = true }, serve)
}

// guarded applies the per-route bulkhead and circuit breaker around the
// upstream call. Rejected requests never reach the upstream.
func (h *Handler) guarded(w http.ResponseWriter, r *http.Request, route routecache.Route, t *target) {
	g := h.opts.Guards.For(route.ID, cache.Version(route), int(route.MaxConcurrent))
	release, ok := g.Acquire()
	if !ok {
		w.Header().Set("Retry-After", "1")
		httpx.Error(w, http.StatusServiceUnavailable, "route is at capacity")
		return
	}
	defer release()
	done, ok := g.Allow()
	if !ok {
		httpx.Error(w, http.StatusServiceUnavailable, "upstream circuit open")
		return
	}
	sr := &statusRecorder{ResponseWriter: w}
	success := false // stays false if the proxy panics
	defer func() { done(success || abortedByClient(r)) }()
	h.rp.ServeHTTP(sr, r)
	success = !isFailure(sr.status, t.err)
}

// abortedByClient is true when the client went away (not a route timeout), so
// a copy error that aborted the response is not the upstream's fault.
func abortedByClient(r *http.Request) bool {
	return errors.Is(r.Context().Err(), context.Canceled)
}

// validSlug is a cheap shape check so junk slugs never reach Redis or PostgreSQL.
func validSlug(s string) bool {
	if len(s) < 3 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// isFailure decides what the breaker counts: upstream 5xx, timeouts and
// connection errors. 4xx, client cancellations and oversized request bodies
// are not the upstream's fault.
func isFailure(status int, err error) bool {
	if err != nil {
		var mbe *http.MaxBytesError
		return !errors.Is(err, context.Canceled) && !errors.As(err, &mbe)
	}
	return status >= 500
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(c int) {
	if w.status == 0 && (c >= 200 || c == http.StatusSwitchingProtocols) {
		w.status = c
	}
	w.ResponseWriter.WriteHeader(c)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer.
func (w *statusRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (h *Handler) errorHandler(w http.ResponseWriter, r *http.Request, err error) {
	var mbe *http.MaxBytesError
	var ne net.Error
	if t, ok := r.Context().Value(ctxKey{}).(*target); ok {
		t.err = err
	}
	switch {
	case errors.As(err, &mbe):
		httpx.Error(w, http.StatusRequestEntityTooLarge, "request body too large")
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		httpx.Error(w, http.StatusGatewayTimeout, "upstream timeout")
	case errors.Is(err, context.Canceled):
		// client went away; nothing to write
	default:
		if errors.Is(err, ssrf.ErrBlocked) {
			h.opts.Log.Warn("upstream blocked by SSRF policy", "request_id", middleware.GetRequestID(r.Context()))
		}
		httpx.Error(w, http.StatusBadGateway, "upstream unavailable")
	}
}
