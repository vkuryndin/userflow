package main

import (
	"github.com/vkuryndin/userflow/config"
	"io"
	"log/slog"
	"testing"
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
