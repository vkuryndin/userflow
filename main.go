package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/vkuryndin/userflow/config"
	"github.com/vkuryndin/userflow/handlers"
	"github.com/vkuryndin/userflow/metrics"
	"github.com/vkuryndin/userflow/services"
	"github.com/vkuryndin/userflow/utils"
	"golang.org/x/time/rate"
)

func newRateLimiter(cfg config.RateLimit) *rate.Limiter {
	if !cfg.Enabled {
		return nil
	}
	return rate.NewLimiter(rate.Limit(cfg.RPS), cfg.Burst)
}

func run(logger *slog.Logger, cfg config.Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	workers, capacity := cfg.Audit.Workers, cfg.Audit.QueueSize
	limiter := newRateLimiter(cfg.RateLimit)
	var sink utils.AuditSink
	mode := cfg.Audit.Storage
	switch mode {
	case "minio":
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		audit, err := services.NewMinIOAudit(ctx, services.MinIOConfig{Endpoint: cfg.MinIO.Endpoint, AccessKey: cfg.MinIO.AccessKey, SecretKey: cfg.MinIO.SecretKey, Bucket: cfg.MinIO.Bucket, Secure: cfg.MinIO.Secure})
		if err != nil {
			return err
		}
		sink = audit
	case "log":
		logger.Warn("local audit mode: MinIO disabled")
	default:
		return fmt.Errorf("audit.storage must be minio or log")
	}
	m := metrics.New()
	pool := utils.NewWorkerPool(workers, capacity, sink, logger, m.AuditError)
	defer pool.Close()
	server := &http.Server{Addr: cfg.HTTPAddr, Handler: handlers.NewRouter(services.NewUserService(), pool, m, limiter, logger), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	logger.Info("server started", "address", server.Addr, "rate_limit_enabled", cfg.RateLimit.Enabled, "rate_limit_rps", cfg.RateLimit.RPS, "burst", cfg.RateLimit.Burst, "audit_storage", mode)
	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return fmt.Errorf("HTTP shutdown: %w", err)
		}
	}
	return nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	path := flag.String("config", "config.json", "configuration file")
	flag.Parse()
	cfg, err := config.Load(*path)
	if err == nil {
		err = run(logger, cfg)
	}
	if err != nil {
		logger.Error("service stopped", "error", err)
		os.Exit(1)
	}
}
