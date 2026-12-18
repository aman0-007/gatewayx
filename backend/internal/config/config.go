// Package config parses and validates environment configuration.
package config

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL       string
	RedisURL          string
	DataPlanePort     string
	ControlPlanePort  string
	DepTimeout        time.Duration
	UpstreamAllowCIDR []netip.Prefix

	EncryptionKey  []byte // 32 bytes, AES-256-GCM key for upstream secrets
	CookieSecure   bool
	SessionTTL     time.Duration
	AllowedOrigins []string // extra Origins (e.g. the Vite dev server) accepted on state-changing requests
	MaxBodyBytes   int64
	OpenAPIPath    string

	RedisTimeout time.Duration // short timeout for data plane Redis calls (auth cache, rate limiter)
	DBMaxConns   int32         // bounded PostgreSQL pool
	LogBuffer    int           // request log channel capacity
	LogBatchSize int           // rows per request_logs insert

	CacheMaxBodyBytes int64

	BreakerMinRequests  uint32
	BreakerFailureRatio float64
	BreakerOpenFor      time.Duration
	BreakerHalfOpenMax  uint32
	BreakerWindow       time.Duration

	TrustedProxies   []netip.Prefix
	ShieldAllowlist  []netip.Prefix
	ShieldMaxConns   int
	ShieldBurstLimit int
	ShieldBurstWin   time.Duration
	ShieldBanFor     time.Duration
	ShieldAuthFails  int
	ShieldAuthWindow time.Duration

	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration

	// Warnings lists weakened-but-allowed settings; main logs them at startup.
	Warnings []string
}

func Load() (*Config, error) {
	c := &Config{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RedisURL:         os.Getenv("REDIS_URL"),
		DataPlanePort:    getenv("DATA_PLANE_PORT", "8080"),
		ControlPlanePort: getenv("CONTROL_PLANE_PORT", "8081"),
		OpenAPIPath:      getenv("OPENAPI_PATH", "docs/openapi.yaml"),
	}
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if c.RedisURL == "" {
		return nil, fmt.Errorf("REDIS_URL is required")
	}
	for _, p := range []struct{ name, v string }{{"DATA_PLANE_PORT", c.DataPlanePort}, {"CONTROL_PLANE_PORT", c.ControlPlanePort}} {
		if n, err := strconv.Atoi(p.v); err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("%s must be a port number", p.name)
		}
	}

	var err error
	if c.DepTimeout, err = durMs("DEP_TIMEOUT_MS", "1000"); err != nil {
		return nil, err
	}
	if c.ReadHeaderTimeout, err = durMs("READ_HEADER_TIMEOUT_MS", "5000"); err != nil {
		return nil, err
	}
	if c.ReadTimeout, err = durMs("READ_TIMEOUT_MS", "15000"); err != nil {
		return nil, err
	}
	if c.WriteTimeout, err = durMs("WRITE_TIMEOUT_MS", "30000"); err != nil {
		return nil, err
	}
	if c.IdleTimeout, err = durMs("IDLE_TIMEOUT_MS", "60000"); err != nil {
		return nil, err
	}
	if c.RedisTimeout, err = durMs("REDIS_TIMEOUT_MS", "50"); err != nil {
		return nil, err
	}
	maxConns, err := posInt("DB_MAX_CONNS", "20")
	if err != nil {
		return nil, err
	}
	c.DBMaxConns = int32(maxConns)
	if c.LogBuffer, err = posInt("LOG_BUFFER_SIZE", "10000"); err != nil {
		return nil, err
	}
	if c.LogBatchSize, err = posInt("LOG_BATCH_SIZE", "200"); err != nil {
		return nil, err
	}
	secs, err := strconv.Atoi(getenv("SESSION_TTL_SEC", "604800"))
	if err != nil || secs <= 0 {
		return nil, fmt.Errorf("SESSION_TTL_SEC must be a positive integer")
	}
	c.SessionTTL = time.Duration(secs) * time.Second

	mb, err := strconv.ParseInt(getenv("MAX_BODY_BYTES", "2097152"), 10, 64)
	if err != nil || mb <= 0 {
		return nil, fmt.Errorf("MAX_BODY_BYTES must be a positive integer")
	}
	c.MaxBodyBytes = mb

	secure, err := strconv.ParseBool(getenv("COOKIE_SECURE", "true"))
	if err != nil {
		return nil, fmt.Errorf("COOKIE_SECURE must be true or false")
	}
	c.CookieSecure = secure
	if !secure {
		c.Warnings = append(c.Warnings, "COOKIE_SECURE=false: session cookies are sent over plain HTTP (local development only)")
	}

	key, err := base64.StdEncoding.DecodeString(os.Getenv("ENCRYPTION_KEY"))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("ENCRYPTION_KEY must be 32 random bytes, base64-encoded (openssl rand -base64 32)")
	}
	c.EncryptionKey = key

	for _, s := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			s = strings.TrimRight(s, "/")
			if u, err := url.Parse(s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.User != nil {
				return nil, fmt.Errorf("ALLOWED_ORIGINS: %q must look like https://app.example.com (no wildcards)", s)
			}
			c.AllowedOrigins = append(c.AllowedOrigins, s)
		}
	}

	for _, s := range strings.Split(os.Getenv("UPSTREAM_ALLOW_CIDRS"), ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return nil, fmt.Errorf("UPSTREAM_ALLOW_CIDRS: invalid CIDR %q", s)
		}
		// The operator allowlist overrides the SSRF block list, so it must never reopen cloud metadata.
		for _, meta := range []string{"169.254.169.254", "fd00:ec2::254"} {
			if p.Contains(netip.MustParseAddr(meta)) {
				return nil, fmt.Errorf("UPSTREAM_ALLOW_CIDRS: %q includes the cloud metadata address %s", s, meta)
			}
		}
		c.UpstreamAllowCIDR = append(c.UpstreamAllowCIDR, p)
	}

	if c.CacheMaxBodyBytes, err = posInt64("CACHE_MAX_BODY_BYTES", "1048576"); err != nil {
		return nil, err
	}
	n, err := posInt("BREAKER_MIN_REQUESTS", "5")
	if err != nil {
		return nil, err
	}
	c.BreakerMinRequests = uint32(n)
	if n, err = posInt("BREAKER_HALF_OPEN_REQUESTS", "3"); err != nil {
		return nil, err
	}
	c.BreakerHalfOpenMax = uint32(n)
	c.BreakerFailureRatio, err = strconv.ParseFloat(getenv("BREAKER_FAILURE_RATIO", "0.5"), 64)
	if err != nil || c.BreakerFailureRatio <= 0 || c.BreakerFailureRatio > 1 {
		return nil, fmt.Errorf("BREAKER_FAILURE_RATIO must be a number in (0, 1]")
	}
	if c.BreakerOpenFor, err = posDur("BREAKER_OPEN_DURATION", "30s"); err != nil {
		return nil, err
	}
	if c.BreakerWindow, err = posDur("BREAKER_WINDOW", "60s"); err != nil {
		return nil, err
	}

	// Shield. A limit of 0 disables that check.
	if c.ShieldMaxConns, err = nonNegInt("SHIELD_MAX_CONNS_PER_IP", "200"); err != nil {
		return nil, err
	}
	if c.ShieldBurstLimit, err = nonNegInt("SHIELD_BURST_LIMIT", "500"); err != nil {
		return nil, err
	}
	if c.ShieldAuthFails, err = nonNegInt("SHIELD_AUTH_FAIL_LIMIT", "30"); err != nil {
		return nil, err
	}
	if c.ShieldBurstWin, err = posDur("SHIELD_BURST_WINDOW", "10s"); err != nil {
		return nil, err
	}
	if c.ShieldBanFor, err = posDur("SHIELD_BAN_DURATION", "60s"); err != nil {
		return nil, err
	}
	if c.ShieldAuthWindow, err = posDur("SHIELD_AUTH_FAIL_WINDOW", "60s"); err != nil {
		return nil, err
	}
	if c.TrustedProxies, err = prefixes("TRUSTED_PROXIES"); err != nil {
		return nil, err
	}
	if c.ShieldAllowlist, err = prefixes("SHIELD_ALLOWLIST_CIDRS"); err != nil {
		return nil, err
	}
	for _, p := range c.TrustedProxies {
		if p.Bits() == 0 {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %s would trust X-Forwarded-For from every address", p)
		}
	}
	for _, d := range []struct {
		name string
		v    int
	}{{"SHIELD_MAX_CONNS_PER_IP", c.ShieldMaxConns}, {"SHIELD_BURST_LIMIT", c.ShieldBurstLimit}, {"SHIELD_AUTH_FAIL_LIMIT", c.ShieldAuthFails}} {
		if d.v == 0 {
			c.Warnings = append(c.Warnings, d.name+"=0: this shield protection is disabled")
		}
	}
	if len(c.ShieldAllowlist) > 0 {
		c.Warnings = append(c.Warnings, "SHIELD_ALLOWLIST_CIDRS is set: those clients bypass every shield limit")
	}
	return c, nil
}

// prefixes parses a comma-separated list of CIDRs or bare IPs.
func prefixes(name string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range strings.Split(os.Getenv(name), ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p.Masked())
		} else if a, err := netip.ParseAddr(s); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		} else {
			return nil, fmt.Errorf("%s: invalid CIDR or IP %q", name, s)
		}
	}
	return out, nil
}

func posInt64(name, def string) (int64, error) {
	n, err := strconv.ParseInt(getenv(name, def), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func nonNegInt(name, def string) (int, error) {
	n, err := strconv.Atoi(getenv(name, def))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", name)
	}
	return n, nil
}

// posDur parses a Go duration such as "30s" or "5m".
func posDur(name, def string) (time.Duration, error) {
	d, err := time.ParseDuration(getenv(name, def))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 30s", name)
	}
	return d, nil
}

func posInt(name, def string) (int, error) {
	n, err := strconv.Atoi(getenv(name, def))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func durMs(name, def string) (time.Duration, error) {
	n, err := strconv.Atoi(getenv(name, def))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return time.Duration(n) * time.Millisecond, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
