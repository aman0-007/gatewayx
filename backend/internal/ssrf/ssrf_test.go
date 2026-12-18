package ssrf

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestIPAllowed(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1": false, "::1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "169.254.1.1": false, "fd00:ec2::254": false, "0.0.0.0": false, "::": false,
		"224.0.0.1": false, "ff02::1": false, "100.64.0.1": false, "::ffff:127.0.0.1": false, "fc00::1": false,
		"8.8.8.8": true, "93.184.216.34": true, "2606:4700:4700::1111": true,
	}
	for s, want := range cases {
		if got := IPAllowed(netip.MustParseAddr(s), nil); got != want {
			t.Errorf("IPAllowed(%s)=%v want %v", s, got, want)
		}
	}
	allow := []netip.Prefix{netip.MustParsePrefix("172.28.0.10/32")}
	if !IPAllowed(netip.MustParseAddr("172.28.0.10"), allow) {
		t.Error("allowlisted IP refused")
	}
	if IPAllowed(netip.MustParseAddr("172.28.0.11"), allow) {
		t.Error("neighbour of allowlisted IP allowed")
	}
}

func TestValidateTargetURL(t *testing.T) {
	bad := []string{"ftp://x.com", "file:///etc/passwd", "http://user:pw@x.com", "http://", "javascript:alert(1)", "http://x.com/?a=b", "x.com"}
	for _, u := range bad {
		if _, err := ValidateTargetURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	for _, u := range []string{"http://x.com", "https://x.com:8443/base"} {
		if _, err := ValidateTargetURL(u); err != nil {
			t.Errorf("%q rejected: %v", u, err)
		}
	}
}

func get(t *testing.T, tr http.RoundTripper, url string) error {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	resp, err := (&http.Client{Transport: tr, Timeout: 3 * time.Second}).Do(req)
	if err == nil {
		resp.Body.Close()
	}
	return err
}

func TestTransportRefusesAtDialTime(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]

	tr := NewTransport(nil, time.Second)
	// Literal loopback, a name that DNS-resolves to loopback (rebinding-style: the
	// hostname looks harmless, only the resolved IP is bad) and IPv6 loopback.
	for _, u := range []string{srv.URL, "http://localhost" + port, "http://[::1]" + port, "http://169.254.169.254/latest/meta-data"} {
		err := get(t, tr, u)
		if err == nil || !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: want ErrBlocked, got %v", u, err)
		}
	}
	// Allowing the exact loopback address makes it reachable (operator allowlist).
	ok := NewTransport([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, time.Second)
	if err := get(t, ok, srv.URL); err != nil {
		t.Errorf("allowlisted target failed: %v", err)
	}
}

func TestTransportIgnoresEnvProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	if NewTransport(nil, time.Second).Proxy != nil {
		t.Fatal("transport must not use environment proxies")
	}
}
