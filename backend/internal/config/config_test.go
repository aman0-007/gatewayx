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
