package config_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/config"
)

func validConfig() config.Config {
	return config.Config{
		AppConfig: config.AppConfig{
			Name: "Freelands",
			Env:  config.EnvDevelopment,
		},
		LogConfig: config.LogConfig{
			Level:  "info",
			Format: "text",
		},
		AuthConfig: config.AuthConfig{
			TokenTTL: 24 * time.Hour,
		},
		DatabaseConfig: config.DatabaseConfig{
			DBDriver: "sqlite",
			DBDSN:    "var/freelands.db",
		},
		ServerConfig: config.ServerConfig{
			Host:              "localhost",
			Port:              4321,
			ShutdownTimeout:   10 * time.Second,
			AllowedOrigins:    []string{"http://localhost:5173"},
			APIEndpoint:       "/api",
			WebsocketEndpoint: "/ws",
			WSAuthTimeout:     5 * time.Second,
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       60 * time.Second,
			WSWriteTimeout:    5 * time.Second,
			WSSendBufferSize:  64,
		},
		GameConfig: config.GameConfig{
			TickRateHz:         20,
			DataDir:            "data",
			DefaultStage:       "coastal_town_square",
			InboxBufferSize:    256,
			TickLagWarnPercent: 0.5,
		},
	}
}

func TestValidateBaselineAndNormalization(t *testing.T) {
	cfg := validConfig()
	cfg.APIEndpoint = " /api/ "
	cfg.WebsocketEndpoint = "/ws/"
	cfg.AllowedOrigins = []string{" http://localhost:5173 ", ""}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
	if cfg.APIEndpoint != "/api" || cfg.WebsocketEndpoint != "/ws" {
		t.Fatalf("expected normalized endpoints (/api, /ws), got (%q, %q)", cfg.APIEndpoint, cfg.WebsocketEndpoint)
	}
	if len(cfg.AllowedOrigins) != 1 || cfg.AllowedOrigins[0] != "http://localhost:5173" {
		t.Fatalf("expected trimmed AllowedOrigins, got %+v", cfg.AllowedOrigins)
	}
}

func TestValidateRejectsInvalidFields(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*config.Config)
		wantErr string
	}{
		{
			name:    "empty app name",
			mutate:  func(c *config.Config) { c.Name = "  " },
			wantErr: "APP_NAME",
		},
		{
			name:    "non-positive token TTL",
			mutate:  func(c *config.Config) { c.TokenTTL = 0 },
			wantErr: "AUTH_TOKEN_TTL",
		},
		{
			name:    "api endpoint missing leading slash",
			mutate:  func(c *config.Config) { c.APIEndpoint = "api" },
			wantErr: "SERVER_API_ENDPOINT",
		},
		{
			name: "colliding endpoints",
			mutate: func(c *config.Config) {
				c.APIEndpoint = "/gateway"
				c.WebsocketEndpoint = "/gateway/"
			},
			wantErr: "cannot both be",
		},
		{
			name:    "non-positive ws auth timeout",
			mutate:  func(c *config.Config) { c.WSAuthTimeout = -time.Second },
			wantErr: "SERVER_WS_AUTH_TIMEOUT",
		},
		{
			name:    "non-positive read header timeout",
			mutate:  func(c *config.Config) { c.ReadHeaderTimeout = 0 },
			wantErr: "SERVER_READ_HEADER_TIMEOUT",
		},
		{
			name:    "non-positive idle timeout",
			mutate:  func(c *config.Config) { c.IdleTimeout = 0 },
			wantErr: "SERVER_IDLE_TIMEOUT",
		},
		{
			name:    "non-positive ws write timeout",
			mutate:  func(c *config.Config) { c.WSWriteTimeout = 0 },
			wantErr: "SERVER_WS_WRITE_TIMEOUT",
		},
		{
			name:    "non-positive ws send buffer",
			mutate:  func(c *config.Config) { c.WSSendBufferSize = 0 },
			wantErr: "SERVER_WS_SEND_BUFFER_SIZE",
		},
		{
			name:    "non-positive inbox buffer",
			mutate:  func(c *config.Config) { c.InboxBufferSize = 0 },
			wantErr: "GAME_INBOX_BUFFER_SIZE",
		},
		{
			name:    "tick lag warn percent zero",
			mutate:  func(c *config.Config) { c.TickLagWarnPercent = 0 },
			wantErr: "GAME_TICK_LAG_WARN_PERCENT",
		},
		{
			name:    "tick lag warn percent > 1",
			mutate:  func(c *config.Config) { c.TickLagWarnPercent = 1.5 },
			wantErr: "GAME_TICK_LAG_WARN_PERCENT",
		},
		{
			name:    "tick lag warn percent NaN",
			mutate:  func(c *config.Config) { c.TickLagWarnPercent = math.NaN() },
			wantErr: "GAME_TICK_LAG_WARN_PERCENT",
		},
		{
			name: "production wildcard CORS",
			mutate: func(c *config.Config) {
				c.Env = config.EnvProduction
				c.AllowedOrigins = []string{"*"}
			},
			wantErr: "wildcard '*'",
		},
		{
			name:    "unsupported db driver",
			mutate:  func(c *config.Config) { c.DBDriver = "mysql" },
			wantErr: "DB_DRIVER",
		},
		{
			name:    "empty sqlite dsn",
			mutate:  func(c *config.Config) { c.DBDriver = "sqlite"; c.DBDSN = "  " },
			wantErr: "DB_DSN",
		},
		{
			name: "memory db in production",
			mutate: func(c *config.Config) {
				c.Env = config.EnvProduction
				c.DBDriver = "memory"
			},
			wantErr: "DB_DRIVER cannot be memory",
		},
		{
			name: "half-configured unarmed novice only",
			mutate: func(c *config.Config) {
				c.UnarmedNoviceBase = 8
				c.UnarmedEliteBase = 0
			},
			wantErr: "GAME_UNARMED_NOVICE_BASE",
		},
		{
			name: "half-configured unarmed elite only",
			mutate: func(c *config.Config) {
				c.UnarmedNoviceBase = 0
				c.UnarmedEliteBase = 16
			},
			wantErr: "GAME_UNARMED_NOVICE_BASE",
		},
		{
			name: "negative unarmed novice endpoint",
			mutate: func(c *config.Config) {
				c.UnarmedNoviceBase = -2
				c.UnarmedEliteBase = 10
			},
			wantErr: "GAME_UNARMED_NOVICE_BASE",
		},
		{
			name: "inverted unarmed endpoints",
			mutate: func(c *config.Config) {
				c.UnarmedNoviceBase = 16
				c.UnarmedEliteBase = 8
			},
			wantErr: "GAME_UNARMED_NOVICE_BASE",
		},
		{
			name: "unarmed novice NaN",
			mutate: func(c *config.Config) {
				c.UnarmedNoviceBase = math.NaN()
			},
			wantErr: "GAME_UNARMED_NOVICE_BASE must be a finite",
		},
		{
			name: "unarmed elite Inf",
			mutate: func(c *config.Config) {
				c.UnarmedEliteBase = math.Inf(1)
			},
			wantErr: "GAME_UNARMED_ELITE_BASE must be a finite",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestValidateAcceptsConfiguredUnarmedEndpoints(t *testing.T) {
	cfg := validConfig()
	cfg.UnarmedNoviceBase = 8
	cfg.UnarmedEliteBase = 16
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid unarmed endpoint pair, got %v", err)
	}
}
