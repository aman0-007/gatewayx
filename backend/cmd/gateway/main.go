// Command gateway runs the GateWayX control plane and data plane.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"gatewayx/internal/api"
	"gatewayx/internal/config"
	"gatewayx/internal/database/db"
	"gatewayx/internal/keycache"
	"gatewayx/internal/logger"
	"gatewayx/internal/logstream"
	"gatewayx/internal/middleware"
	"gatewayx/internal/proxy"
	"gatewayx/internal/ratelimit"
	"gatewayx/internal/routecache"
	"gatewayx/internal/secrets"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		// Used by the container healthcheck (no shell in the image).
		os.Exit(healthcheck())
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		log.Error("config error", "err", err.Error())
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// pgxpool connects lazily; /healthz pings it.
	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Error("invalid DATABASE_URL") // never log the URL: it contains credentials
		os.Exit(1)
	}
	pcfg.MaxConns = cfg.DBMaxConns // bounded: this is what the auth fallback hits when Redis is down
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		log.Error("cannot create database pool")
		os.Exit(1)
	}
	defer pool.Close()

	ropts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		log.Error("invalid REDIS_URL")
		os.Exit(1)
	}
	ropts.DialTimeout = cfg.DepTimeout
	ropts.ReadTimeout = cfg.DepTimeout
	ropts.WriteTimeout = cfg.DepTimeout
	rdb := redis.NewClient(ropts)
	defer rdb.Close()

	box, err := secrets.New(cfg.EncryptionKey)
	if err != nil {
		log.Error("invalid ENCRYPTION_KEY")
		os.Exit(1)
	}
	spec, err := os.ReadFile(cfg.OpenAPIPath)
	if err != nil {
		log.Error("cannot read OpenAPI file", "path", cfg.OpenAPIPath)
		os.Exit(1)
	}

	q := db.New(pool)
	routes := routecache.New(rdb, q, cfg.DepTimeout)
	keys := keycache.New(rdb, q, cfg.RedisTimeout)
	hub := logstream.New()
	rec := logger.New(logger.PGStore{Q: q}, log, logger.Options{Buffer: cfg.LogBuffer, BatchSize: cfg.LogBatchSize, Hub: hub})
	rec.Start()
	var allow []string
	for _, p := range cfg.UpstreamAllowCIDR {
		allow = append(allow, p.String())
	}

	control := api.New(api.Deps{
		Pool: pool, Redis: rdb, Box: box, Routes: routes, Keys: keys, Log: log, DepTimeout: cfg.DepTimeout,
		SessionTTL: cfg.SessionTTL, CookieSecure: cfg.CookieSecure, AllowedOrigins: cfg.AllowedOrigins,
		OpenAPI: spec, AllowCIDRs: allow, Hub: hub,
	})
	// Order: request ID, then logging (outside auth, so every outcome is recorded), then recover.
	data := middleware.RequestID(rec.Middleware(middleware.Recover(log)(proxy.New(proxy.Options{
		Routes: routes, Keys: keys, Limiter: ratelimit.New(rdb, cfg.RedisTimeout),
		Box: box, AllowCIDRs: cfg.UpstreamAllowCIDR, MaxBodyBytes: cfg.MaxBodyBytes, Log: log,
	}))))

	newSrv := func(port string, h http.Handler) *http.Server {
		return &http.Server{
			Addr: ":" + port, Handler: h,
			ReadHeaderTimeout: cfg.ReadHeaderTimeout, ReadTimeout: cfg.ReadTimeout,
			WriteTimeout: cfg.WriteTimeout, IdleTimeout: cfg.IdleTimeout,
		}
	}
	srvs := []*http.Server{newSrv(cfg.ControlPlanePort, control), newSrv(cfg.DataPlanePort, data)}
	errc := make(chan error, len(srvs))
	for _, sv := range srvs {
		go func() {
			log.Info("listening", "addr", sv.Addr)
			errc <- sv.ListenAndServe()
		}()
	}
	shutdownDone := make(chan struct{})
	go func() {
		<-ctx.Done()
		defer close(shutdownDone)
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, sv := range srvs {
			_ = sv.Shutdown(sctx)
		}
	}()
	err = <-errc
	if errors.Is(err, http.ErrServerClosed) {
		<-shutdownDone // wait until in-flight requests finished, then flush logs and counters
	}
	rec.Close()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server error", "err", err.Error())
		os.Exit(1)
	}
}

func healthcheck() int {
	port := os.Getenv("CONTROL_PLANE_PORT")
	if port == "" {
		port = "8081"
	}
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
