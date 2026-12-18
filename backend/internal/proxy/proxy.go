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

	"gatewayx/internal/httpx"
	"gatewayx/internal/logger"
	"gatewayx/internal/middleware"
	"gatewayx/internal/routecache"
	"gatewayx/internal/secrets"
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
	// Transport overrides the SSRF-safe transport (tests only).
	Transport http.RoundTripper
}

type target struct {
	url    *url.URL
	rest   string
	secret string
}

type ctxKey struct{}

type Handler struct {
	opts Options
	rp   *httputil.ReverseProxy
}

const maxRouteTimeout = 30 * time.Second

func New(o Options) *Handler {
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
			pr.SetXForwarded()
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
	if slug == "" {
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
	h.rp.ServeHTTP(w, r)
}

func (h *Handler) errorHandler(w http.ResponseWriter, r *http.Request, err error) {
	var mbe *http.MaxBytesError
	var ne net.Error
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
