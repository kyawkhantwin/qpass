package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	"qpass/internal/app"
	"qpass/internal/platform/config"
	"qpass/internal/platform/observability"
)

func main() {
	if err := run(); err != nil {
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{ReplaceAttr: observability.SafeAttribute})))
		observability.Log(context.Background(), slog.Default(), slog.LevelError, "process.failed", "Application could not start or continue", observability.ErrorFields(err)...)
		os.Exit(1)
	}
}

func run() error {
	if os.Getenv("APP_ENV") != "production" {
		if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New("could not load .env")
		}
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return errors.New("invalid LOG_LEVEL")
	}
	options := &slog.HandlerOptions{Level: level, ReplaceAttr: observability.SafeAttribute}
	var handler slog.Handler
	switch cfg.LogFormat {
	case "json":
		handler = slog.NewJSONHandler(os.Stdout, options)
	case "text":
		handler = slog.NewTextHandler(os.Stdout, options)
	default:
		return errors.New("LOG_FORMAT must be text or json")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	instance, _ := os.Hostname()
	return app.Run(ctx, cfg, slog.New(handler).With("service", cfg.Name, "service_version", cfg.Version,
		"environment", cfg.Environment, "instance_id", instance, "schema_version", 1))
}
