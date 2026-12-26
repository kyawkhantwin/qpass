package app

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"qpass/internal/modules/auth"
	"qpass/internal/modules/branch"
	"qpass/internal/modules/counter"
	queueapp "qpass/internal/modules/queue/application"
	queuehttp "qpass/internal/modules/queue/http"
	queuepostgres "qpass/internal/modules/queue/postgres"
	"qpass/internal/modules/report"
	"qpass/internal/modules/service"
	"qpass/internal/modules/user"
	"qpass/internal/platform/config"
	"qpass/internal/platform/httpapi"
	"qpass/internal/platform/messaging"
	"qpass/internal/platform/outbox"
	"qpass/internal/platform/realtime"
	"qpass/internal/platform/security"
	"qpass/internal/platform/validation"
)

func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	poolCfg, err := cfg.PoolConfig()
	if err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(startup, poolCfg)
	if err != nil {
		return errors.New("database pool initialization failed")
	}
	defer pool.Close()
	if err := pool.Ping(startup); err != nil {
		return errors.New("database startup connection failed")
	}

	var ready atomic.Bool
	secret, err := base64.StdEncoding.DecodeString(cfg.EncodedJWTSecret)
	if err != nil {
		return errors.New("invalid JWT signing key")
	}
	passwords := security.NewPasswords(cfg.ArgonMemory, cfg.ArgonIterations, cfg.ArgonParallelism, cfg.ArgonConcurrency)
	tokens := security.Tokens{Key: secret, Issuer: cfg.JWTIssuer, Audience: cfg.JWTAudience, Now: time.Now}
	authentication, err := auth.New(startup, auth.Postgres{DB: pool}, passwords, tokens, cfg.DeviceFile, cfg.UserTTL, cfg.DeviceTTL, cfg.DeviceRefreshTTL)
	if err != nil {
		return err
	}
	cancel()

	validator := validation.New()
	var limiter *httpapi.RateLimiter
	if cfg.RateLimitEnabled {
		limiter = httpapi.NewRateLimiter(10000, 10*time.Minute)
	}
	hub := realtime.NewHub(cfg.WSMaxConnectionsPerBranch)
	tickets := realtime.NewSharedTicketStore(pool, cfg.WSTicketTTL, 10000)
	route := outbox.Route{Mode: cfg.Messaging.Mode, Epoch: cfg.Messaging.Epoch}
	broker := messaging.New(pool, cfg.Messaging, logger, hub)
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); broker.Run(run) }()
	defer func() { stop(); <-done }()

	router := healthRouter(pool.Ping, &ready, cfg.QueryTimeout, cfg.Version)
	guard := auth.Register(router, authentication, logger, cfg.QueryTimeout, cfg.MaxBodyBytes, cfg.RateLimitEnabled)

	router.HandleFunc("GET /health/messaging", broker.Health)
	router.Handle("GET /metrics", guard.Require("branch.manage", broker.Metrics))
	branch.Register(router, guard.Require, branch.Service{Repo: branch.Postgres{DB: pool}}, logger, cfg.MaxBodyBytes)
	user.Register(router, guard.Require, user.Service{Repo: user.Postgres{DB: pool, Logger: logger}, Passwords: passwords}, validator, logger, cfg.MaxBodyBytes)
	service.Register(router, guard.Require, service.Service{Repo: service.Postgres{DB: pool, Logger: logger}}, validator, logger, cfg.MaxBodyBytes)
	counter.Register(router, guard.Require, counter.Service{Repo: counter.Postgres{Delivery: route, DB: pool, Logger: logger}}, validator, logger, cfg.MaxBodyBytes)

	queueSvc := queueapp.Service{
		Repo:      queuepostgres.Repository{Delivery: route, DB: pool, Logger: logger},
		Publisher: broker.Direct(),
		Logger:    logger,
		Now:       time.Now,
	}
	queuehttp.NewHandler(queueSvc, validator, logger, limiter, cfg.MaxBodyBytes).Register(router, guard.Require)
	report.Register(router, guard.Require, report.Service{Repo: report.Postgres{DB: pool, Logger: logger}, Now: time.Now}, limiter, logger)
	realtime.NewHandler(hub, tickets, authentication, limiter, logger, cfg).Register(router, guard.Require)

	server := &http.Server{
		Addr:              cfg.Address(),
		Handler:           httpapi.Middleware(httpapi.CORS(router, cfg.CORSOrigins), logger),
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
	}

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	ready.Store(true)
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	logger.Info("server listening", "address", listener.Addr().String(), "environment", cfg.Environment, "version", cfg.Version)

	select {
	case err := <-result:
		ready.Store(false)
		hub.Shutdown(context.Background())
		return err
	case <-ctx.Done():
		ready.Store(false)
		logger.Info("server draining")
		hub.StopAccepting()
		shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		var errs []error
		if err := server.Shutdown(shutdown); err != nil {
			errs = append(errs, err, server.Close())
		}
		hub.Shutdown(shutdown)
		return errors.Join(errs...)
	}
}
