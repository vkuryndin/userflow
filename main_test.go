package main

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/vkuryndin/userflow/config"
)

func TestRunRejectsInvalidConfig(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Defaults()
	if err := run(logger, cfg); err == nil {
		t.Fatal("expected missing MinIO credentials error")
	}
	cfg.Audit.Storage = "invalid"
	if err := run(logger, cfg); err == nil {
		t.Fatal("expected invalid storage error")
	}
}

func TestConfiguredRateLimiter(t *testing.T) {
	for _, rps := range []int{1000, 100000} {
		limiter := newRateLimiter(config.RateLimit{Enabled: true, RPS: rps, Burst: rps})
		if limiter == nil || int(limiter.Limit()) != rps || limiter.Burst() != rps {
			t.Fatalf("incorrect limiter for %d RPS", rps)
		}
		start := time.Now()
		if !limiter.AllowN(start, rps) || limiter.AllowN(start, 1) {
			t.Fatalf("incorrect burst at %d RPS", rps)
		}
		if !limiter.AllowN(start.Add(time.Second), rps) || limiter.AllowN(start.Add(time.Second), 1) {
			t.Fatalf("incorrect refill at %d RPS", rps)
		}
	}
	if newRateLimiter(config.RateLimit{Enabled: false, RPS: 1000, Burst: 5000}) != nil {
		t.Fatal("disabled limiter must be nil")
	}
}
