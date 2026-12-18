package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://x")
	t.Setenv("ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("UPSTREAM_ALLOW_CIDRS", "172.28.0.10/32")
	c, err := Load()
	if err != nil || c.ControlPlanePort != "8081" || len(c.UpstreamAllowCIDR) != 1 {
		t.Fatalf("unexpected: %+v %v", c, err)
	}
	t.Setenv("UPSTREAM_ALLOW_CIDRS", "nope")
	if _, err := Load(); err == nil {
		t.Fatal("expected CIDR error")
	}
	t.Setenv("UPSTREAM_ALLOW_CIDRS", "")
	t.Setenv("REDIS_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing REDIS_URL error")
	}
	t.Setenv("REDIS_URL", "redis://x")
	t.Setenv("ENCRYPTION_KEY", "short")
	if _, err := Load(); err == nil {
		t.Fatal("expected bad ENCRYPTION_KEY error")
	}
}

func TestLoadDefaultsAndNewVars(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://x")
	t.Setenv("ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.MaxBodyBytes != 2<<20 || c.CacheMaxBodyBytes != 1<<20 || c.ReadHeaderTimeout.Seconds() != 5 {
		t.Errorf("defaults: body %d cache %d rht %v", c.MaxBodyBytes, c.CacheMaxBodyBytes, c.ReadHeaderTimeout)
	}
	if c.BreakerMinRequests != 5 || c.BreakerFailureRatio != 0.5 || c.BreakerOpenFor.Seconds() != 30 || c.BreakerHalfOpenMax != 3 {
		t.Errorf("breaker defaults: %+v", c)
	}
	if c.ShieldBurstLimit < 100 || len(c.TrustedProxies) != 0 || len(c.ShieldAllowlist) != 0 {
		t.Errorf("shield defaults: %+v", c)
	}
	t.Setenv("TRUSTED_PROXIES", "10.0.0.1, 192.168.0.0/16")
	t.Setenv("SHIELD_BAN_DURATION", "5m")
	if c, err = Load(); err != nil || len(c.TrustedProxies) != 2 || c.ShieldBanFor.Minutes() != 5 {
		t.Fatalf("parsed: %+v %v", c, err)
	}
	t.Setenv("SHIELD_BAN_DURATION", "soon")
	if _, err = Load(); err == nil {
		t.Fatal("expected duration error")
	}
}

func TestConfigRejectsRiskySettings(t *testing.T) {
	base := func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("REDIS_URL", "redis://x")
		t.Setenv("ENCRYPTION_KEY", "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=")
	}
	for name, env := range map[string][2]string{
		"wildcard origin":     {"ALLOWED_ORIGINS", "*"},
		"bare host origin":    {"ALLOWED_ORIGINS", "localhost:5173"},
		"trust everyone":      {"TRUSTED_PROXIES", "0.0.0.0/0"},
		"allow metadata":      {"UPSTREAM_ALLOW_CIDRS", "169.254.0.0/16"},
		"allow everything v4": {"UPSTREAM_ALLOW_CIDRS", "0.0.0.0/0"},
	} {
		t.Run(name, func(t *testing.T) {
			base(t)
			t.Setenv(env[0], env[1])
			if _, err := Load(); err == nil {
				t.Errorf("Load accepted %s=%s", env[0], env[1])
			}
		})
	}
	t.Run("warns on weakened settings", func(t *testing.T) {
		base(t)
		t.Setenv("ALLOWED_ORIGINS", "http://localhost:5173")
		t.Setenv("COOKIE_SECURE", "false")
		c, err := Load()
		if err != nil || len(c.Warnings) == 0 {
			t.Fatalf("err=%v config=%+v", err, c)
		}
	})
}
