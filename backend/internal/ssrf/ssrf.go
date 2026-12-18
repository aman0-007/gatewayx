// Package ssrf validates upstream targets and builds a dialer that checks
// the resolved IP on every connection.
package ssrf

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

var ErrBlocked = errors.New("upstream address is not allowed")

// Extra ranges not covered by netip's helpers (all private/loopback/link-local
// are covered by IsPrivate etc.; these catch CGNAT, benchmarking, etc.).
var extraBlocked = mustPrefixes(
	"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4",
	"169.254.169.254/32", "fd00:ec2::254/128", // cloud metadata
	"64:ff9b::/96", "2002::/16", // NAT64 / 6to4 can smuggle v4 targets
)

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(ss))
	for _, s := range ss {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// IPAllowed reports whether a connection to ip is permitted. Addresses in
// allow (operator-controlled UPSTREAM_ALLOW_CIDRS) are permitted even if private.
func IPAllowed(ip netip.Addr, allow []netip.Prefix) bool {
	ip = ip.Unmap()
	for _, p := range allow {
		if p.Contains(ip) {
			return true
		}
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, p := range extraBlocked {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// ValidateTargetURL checks scheme, host and credentials. It returns the
// normalized URL (no trailing slash). IP checks happen at dial time.
func ValidateTargetURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("target_url is not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("target_url must use http or https")
	}
	if u.User != nil {
		return nil, errors.New("target_url must not contain credentials")
	}
	if u.Hostname() == "" {
		return nil, errors.New("target_url must have a host")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("target_url must not contain a query or fragment")
	}
	return u, nil
}

// NewTransport returns a Transport that ignores environment proxies and
// refuses to connect to disallowed IPs. The check runs in the dialer's Control
// hook, i.e. on the actual IP being connected to, after resolution, for every
// connection (DNS rebinding cannot swap the address between check and use).
func NewTransport(allow []netip.Prefix, responseHeaderTimeout time.Duration) *http.Transport {
	d := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: ControlFunc(allow),
	}
	return &http.Transport{
		Proxy:                 nil, // never use HTTP(S)_PROXY from the environment
		DialContext:           d.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		DisableCompression:    true,
	}
}

// ControlFunc validates the final remote address of each connection attempt.
func ControlFunc(allow []netip.Prefix) func(network, address string, c syscall.RawConn) error {
	return func(network, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("%w", ErrBlocked)
		}
		if !IPAllowed(ap.Addr(), allow) {
			return ErrBlocked
		}
		return nil
	}
}
