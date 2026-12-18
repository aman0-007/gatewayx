// Package config parses and validates environment configuration.
package config

import (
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
	DataPlanePort     string // not listened on until Step 2
	ControlPlanePort  string
	DepTimeout        time.Duration
	UpstreamAllowCIDR []netip.Prefix // used from Step 2
}

func Load() (*Config, error) {
	c := &Config{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RedisURL:         os.Getenv("REDIS_URL"),
		DataPlanePort:    getenv("DATA_PLANE_PORT", "8080"),
		ControlPlanePort: getenv("CONTROL_PLANE_PORT", "8081"),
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
	ms, err := strconv.Atoi(getenv("DEP_TIMEOUT_MS", "1000"))
	if err != nil || ms <= 0 {
		return nil, fmt.Errorf("DEP_TIMEOUT_MS must be a positive integer")
	}
	c.DepTimeout = time.Duration(ms) * time.Millisecond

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

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
