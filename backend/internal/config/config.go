// Package config parses and validates environment configuration.
package config

import (
	"encoding/base64"
	"fmt"
	"net/netip"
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

	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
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

	key, err := base64.StdEncoding.DecodeString(os.Getenv("ENCRYPTION_KEY"))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("ENCRYPTION_KEY must be 32 random bytes, base64-encoded (openssl rand -base64 32)")
	}
	c.EncryptionKey = key

	for _, s := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, strings.TrimRight(s, "/"))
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
		c.UpstreamAllowCIDR = append(c.UpstreamAllowCIDR, p)
	}
	return c, nil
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
