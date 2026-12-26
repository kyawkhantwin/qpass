package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	Messaging                 Messaging
	Environment               string        `env:"APP_ENV" envDefault:"development"`
	Name                      string        `env:"APP_NAME" envDefault:"qms-backend"`
	Version                   string        `env:"APP_VERSION" envDefault:"2.0.2"`
	Host                      string        `env:"HTTP_HOST" envDefault:"127.0.0.1"`
	Port                      uint16        `env:"HTTP_PORT" envDefault:"8080"`
	ReadHeaderTimeout         time.Duration `env:"HTTP_READ_HEADER_TIMEOUT" envDefault:"5s"`
	ReadTimeout               time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"15s"`
	WriteTimeout              time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"30s"`
	IdleTimeout               time.Duration `env:"HTTP_IDLE_TIMEOUT" envDefault:"60s"`
	ShutdownTimeout           time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"15s"`
	MaxHeaderBytes            int           `env:"HTTP_MAX_HEADER_BYTES" envDefault:"32768"`
	RateLimitEnabled          bool          `env:"RATE_LIMIT_ENABLED" envDefault:"true"`
	DatabaseURL               string        `env:"DATABASE_URL"`
	MaxConnections            int32         `env:"DATABASE_MAX_CONNECTIONS" envDefault:"20"`
	MinConnections            int32         `env:"DATABASE_MIN_CONNECTIONS" envDefault:"2"`
	MaxConnLifetime           time.Duration `env:"DATABASE_MAX_CONN_LIFETIME" envDefault:"30m"`
	MaxConnIdleTime           time.Duration `env:"DATABASE_MAX_CONN_IDLE_TIME" envDefault:"5m"`
	ConnectTimeout            time.Duration `env:"DATABASE_CONNECT_TIMEOUT" envDefault:"5s"`
	QueryTimeout              time.Duration `env:"DATABASE_QUERY_TIMEOUT" envDefault:"5s"`
	Timezone                  string        `env:"DEFAULT_TIMEZONE" envDefault:"Asia/Yangon"`
	LogLevel                  string        `env:"LOG_LEVEL" envDefault:"info"`
	LogFormat                 string        `env:"LOG_FORMAT" envDefault:"json"`
	EncodedJWTSecret          string        `env:"JWT_SECRET"`
	JWTIssuer                 string        `env:"JWT_ISSUER" envDefault:"qms-backend"`
	JWTAudience               string        `env:"JWT_AUDIENCE" envDefault:"qms-api"`
	UserTTL                   time.Duration `env:"JWT_ACCESS_TOKEN_TTL" envDefault:"15m"`
	DeviceTTL                 time.Duration `env:"JWT_DEVICE_TOKEN_TTL" envDefault:"60m"`
	DeviceRefreshTTL          time.Duration `env:"JWT_DEVICE_REFRESH_TTL" envDefault:"720h"`
	DeviceFile                string        `env:"DEVICE_CREDENTIALS_FILE"`
	MaxBodyBytes              int64         `env:"HTTP_MAX_BODY_BYTES" envDefault:"1048576"`
	CORSOrigins               []string      `env:"CORS_ALLOWED_ORIGINS"`
	TrustedProxies            []string      `env:"TRUSTED_PROXIES"`
	WSAllowedOrigins          []string      `env:"WS_ALLOWED_ORIGINS"`
	WSPingInterval            time.Duration `env:"WS_PING_INTERVAL" envDefault:"25s"`
	WSPingTimeout             time.Duration `env:"WS_PING_TIMEOUT" envDefault:"10s"`
	WSWriteTimeout            time.Duration `env:"WS_WRITE_TIMEOUT" envDefault:"10s"`
	WSReadLimit               int64         `env:"WS_READ_LIMIT" envDefault:"4096"`
	WSSendBuffer              int           `env:"WS_SEND_BUFFER" envDefault:"64"`
	WSTicketTTL               time.Duration `env:"WS_TICKET_TTL" envDefault:"30s"`
	WSMaxConnectionsPerBranch int           `env:"WS_MAX_CONNECTIONS_PER_BRANCH" envDefault:"100"`
	ArgonMemory               uint32        `env:"PASSWORD_ARGON2_MEMORY" envDefault:"19456"`
	ArgonIterations           uint32        `env:"PASSWORD_ARGON2_ITERATIONS" envDefault:"2"`
	ArgonParallelism          uint8         `env:"PASSWORD_ARGON2_PARALLELISM" envDefault:"1"`
	ArgonConcurrency          int           `env:"PASSWORD_HASH_CONCURRENCY" envDefault:"4"`
}

func Load() (Config, error) {
	var c Config
	if err := env.Parse(&c); err != nil {
		return c, errors.New("invalid environment configuration")
	}
	if err := c.Messaging.Validate(); err != nil {
		return c, err
	}
	return c, c.validate()
}

func (c Config) Address() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(int(c.Port)))
}

func (c Config) PoolConfig() (*pgxpool.Config, error) {
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.ParseConfig(c.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	pool.MaxConns, pool.MinConns = c.MaxConnections, c.MinConnections
	pool.MaxConnLifetime, pool.MaxConnIdleTime = c.MaxConnLifetime, c.MaxConnIdleTime
	pool.ConnConfig.ConnectTimeout = c.ConnectTimeout
	pool.ConnConfig.RuntimeParams["timezone"] = "UTC"
	return pool, nil
}

func (c Config) validate() error {
	switch c.Environment {
	case "development", "test", "production":
	default:
		return errors.New("APP_ENV must be development, test or production")
	}
	if c.Port == 0 || c.Host == "" {
		return errors.New("HTTP_HOST and a valid HTTP_PORT are required")
	}
	if c.MaxConnections < 1 || c.MinConnections < 0 || c.MinConnections > c.MaxConnections {
		return errors.New("invalid database connection limits")
	}
	for _, setting := range []struct {
		name  string
		value time.Duration
	}{
		{"HTTP_READ_HEADER_TIMEOUT", c.ReadHeaderTimeout}, {"HTTP_READ_TIMEOUT", c.ReadTimeout},
		{"HTTP_WRITE_TIMEOUT", c.WriteTimeout}, {"HTTP_IDLE_TIMEOUT", c.IdleTimeout},
		{"HTTP_SHUTDOWN_TIMEOUT", c.ShutdownTimeout}, {"DATABASE_CONNECT_TIMEOUT", c.ConnectTimeout},
		{"DATABASE_QUERY_TIMEOUT", c.QueryTimeout}, {"DATABASE_MAX_CONN_LIFETIME", c.MaxConnLifetime},
		{"DATABASE_MAX_CONN_IDLE_TIME", c.MaxConnIdleTime},
		{"WS_PING_INTERVAL", c.WSPingInterval}, {"WS_PING_TIMEOUT", c.WSPingTimeout},
		{"WS_WRITE_TIMEOUT", c.WSWriteTimeout}, {"WS_TICKET_TTL", c.WSTicketTTL},
	} {
		if setting.value <= 0 {
			return fmt.Errorf("%s must be positive", setting.name)
		}
	}
	if c.MaxHeaderBytes < 1024 || c.MaxHeaderBytes > 1<<20 {
		return errors.New("HTTP_MAX_HEADER_BYTES must be between 1024 and 1048576")
	}
	if c.WSReadLimit < 256 || c.WSReadLimit > 65536 || c.WSSendBuffer < 1 || c.WSSendBuffer > 1024 ||
		c.WSMaxConnectionsPerBranch < 1 || c.WSMaxConnectionsPerBranch > 10000 || c.WSTicketTTL > 5*time.Minute {
		return errors.New("invalid WebSocket configuration")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil || c.Timezone == "" || c.Timezone == "Local" {
		return errors.New("DEFAULT_TIMEZONE must be an IANA timezone")
	}
	secret, err := base64.StdEncoding.DecodeString(c.EncodedJWTSecret)
	if err != nil || len(secret) < 32 {
		return errors.New("JWT_SECRET must be standard base64 encoding of at least 32 random bytes")
	}
	if c.JWTIssuer == "" || c.JWTAudience == "" || c.UserTTL < time.Second || c.UserTTL > time.Hour ||
		c.DeviceTTL < time.Second || c.DeviceTTL > 24*time.Hour ||
		c.DeviceRefreshTTL < time.Minute || c.DeviceRefreshTTL > 365*24*time.Hour ||
		c.MaxBodyBytes < 1 || c.MaxBodyBytes > 16<<20 {
		return errors.New("invalid token or HTTP body limits")
	}
	if c.ArgonMemory < 19456 || c.ArgonMemory > 65536 || c.ArgonIterations < 2 || c.ArgonIterations > 6 ||
		c.ArgonParallelism < 1 || c.ArgonParallelism > 4 || c.ArgonConcurrency < 1 || c.ArgonConcurrency > 16 {
		return errors.New("invalid Argon2id configuration")
	}
	if err := validateOrigins("CORS_ALLOWED_ORIGINS", c.CORSOrigins); err != nil {
		return err
	}
	if err := validateOrigins("WS_ALLOWED_ORIGINS", c.WSAllowedOrigins); err != nil {
		return err
	}
	if _, err := c.ParsedTrustedProxies(); err != nil {
		return err
	}
	return nil
}

func validateOrigins(name string, origins []string) error {
	for _, origin := range origins {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Hostname() == "" || parsed.User != nil ||
			(parsed.Scheme != "https" && parsed.Scheme != "http") ||
			parsed.Scheme+"://"+parsed.Host != origin || strings.Contains(origin, "*") {
			return fmt.Errorf("%s requires exact HTTP origins", name)
		}
	}
	return nil
}

func (c Config) ParsedTrustedProxies() ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(c.TrustedProxies))
	for _, raw := range c.TrustedProxies {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if p, err := netip.ParsePrefix(raw); err == nil {
			prefixes = append(prefixes, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(raw); err == nil {
			bits := 32
			if a.Is6() {
				bits = 128
			}
			prefixes = append(prefixes, netip.PrefixFrom(a, bits))
			continue
		}
		return nil, errors.New("TRUSTED_PROXIES must contain valid IP addresses or CIDRs")
	}
	return prefixes, nil
}
