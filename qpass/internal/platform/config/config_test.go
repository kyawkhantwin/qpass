package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("JWT_SECRET", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32))))
	for _, tc := range []struct{ key, value string }{
		{"APP_ENV", "unknown"}, {"HTTP_PORT", "0"}, {"HTTP_PORT", "65536"},
		{"DATABASE_MAX_CONNECTIONS", "1"}, {"DATABASE_QUERY_TIMEOUT", "0s"},
		{"DEFAULT_TIMEZONE", "Mars/Olympus"}, {"JWT_SECRET", "short"},
		{"CORS_ALLOWED_ORIGINS", "https://*.example.com"},
		{"WS_ALLOWED_ORIGINS", "https://*.example.com"},
		{"TRUSTED_PROXIES", "not-an-ip"},
		{"WS_TICKET_TTL", "10m"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DatabaseURL = ""
	if _, err := cfg.PoolConfig(); err == nil {
		t.Fatal("expected missing database error")
	}
	cfg.DatabaseURL = "postgres://localhost/qms"
	pool, err := cfg.PoolConfig()
	if err != nil {
		t.Fatal(err)
	}
	if pool.ConnConfig.RuntimeParams["timezone"] != "UTC" {
		t.Fatal("database session timezone must be UTC")
	}
}

func TestMessagingConfig(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("JWT_SECRET", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32))))
	t.Setenv("REALTIME_TRANSPORT", "jetstream")
	t.Setenv("NATS_PASSWORD", "test-isolated-pass")
	t.Setenv("REALTIME_EPOCH", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing boundary")
	}
	t.Setenv("REALTIME_EPOCH", "pilot")
	c, err := Load()
	if err != nil || c.Messaging.Mode != "jetstream" || c.Messaging.Stream != "QPASS_EVENTS" {
		t.Fatal("messaging configuration", err)
	}
	for _, key := range []string{"OUTBOX_WORKERS", "NATS_PUBLISH_TIMEOUT", "NATS_MAX_BYTES", "NATS_REPLICAS", "NATS_URL", "REALTIME_TRANSPORT"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "0")
			if _, err := Load(); err == nil {
				t.Fatal("accepted invalid setting")
			}
		})
	}
}
