package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/alexflint/go-arg"
	"github.com/joho/godotenv"
)

var ErrHelp = arg.ErrHelp

type Env string

const (
	EnvDevelopment Env = "development"
	EnvStaging     Env = "staging"
	EnvProduction  Env = "production"
)

type AppConfig struct {
	Name  string `arg:"--app-name,env:APP_NAME" default:"Freelands" help:"application display name"`
	Env   Env    `arg:"--env,env:APP_ENV" default:"development" help:"application environment (development, staging, production)"`
	Debug bool   `arg:"--debug,env:APP_DEBUG" default:"false" help:"enable debug diagnostics"`
}

type LogConfig struct {
	Level  string `arg:"--log-level,env:LOG_LEVEL" default:"info" help:"log level (debug, info, warn, error)"`
	Format string `arg:"--log-format,env:LOG_FORMAT" default:"text" help:"log format (text, json)"`
}

type AuthConfig struct {
	TokenTTL time.Duration `arg:"--auth-token-ttl,env:AUTH_TOKEN_TTL" default:"24h" help:"auth session token lifetime"`
}

type DatabaseConfig struct {
	DBDriver string `arg:"--db-driver,env:DB_DRIVER" default:"sqlite" help:"storage driver (sqlite, memory)"`
	DBDSN    string `arg:"--db-dsn,env:DB_DSN" default:"var/freelands.db" help:"database connection string or SQLite file path"`
}

type ServerConfig struct {
	Host              string        `arg:"-H,--host,env:SERVER_HOST" default:"localhost" help:"server host interface"`
	Port              int           `arg:"-p,--port,env:SERVER_PORT" default:"4321" help:"server listening port"`
	ShutdownTimeout   time.Duration `arg:"--shutdown-timeout,env:SERVER_SHUTDOWN_TIMEOUT" default:"10s" help:"graceful shutdown timeout"`
	AllowedOrigins    []string      `arg:"--cors,env:SERVER_CORS_ALLOWED_ORIGINS" envSeparator:"," help:"comma-separated or repeated allowed CORS origins"`
	APIEndpoint       string        `arg:"--api-endpoint,env:SERVER_API_ENDPOINT" default:"/api" help:"HTTP API base path"`
	WebsocketEndpoint string        `arg:"--ws-endpoint,env:SERVER_WEBSOCKET_ENDPOINT" default:"/ws" help:"WebSocket endpoint path"`
	WSAuthTimeout     time.Duration `arg:"--ws-auth-timeout,env:SERVER_WS_AUTH_TIMEOUT" default:"5s" help:"WebSocket authentication handshake timeout"`
	ReadHeaderTimeout time.Duration `arg:"--read-header-timeout,env:SERVER_READ_HEADER_TIMEOUT" default:"5s" help:"HTTP read header timeout"`
	IdleTimeout       time.Duration `arg:"--idle-timeout,env:SERVER_IDLE_TIMEOUT" default:"60s" help:"HTTP keep-alive idle timeout"`
	WSWriteTimeout    time.Duration `arg:"--ws-write-timeout,env:SERVER_WS_WRITE_TIMEOUT" default:"5s" help:"WebSocket per-frame write timeout"`
	WSSendBufferSize  int           `arg:"--ws-send-buffer,env:SERVER_WS_SEND_BUFFER_SIZE" default:"64" help:"WebSocket reliable outbound buffer size per client"`
}

type GameConfig struct {
	TickRateHz         int     `arg:"--tick-rate,env:GAME_TICK_RATE_HZ" default:"20" help:"game world simulation tick rate in Hz"`
	DataDir            string  `arg:"--data-dir,env:GAME_DATA_DIR" default:"data" help:"path to game data directory"`
	DefaultStage       string  `arg:"--default-stage,env:GAME_DEFAULT_STAGE" default:"coastal_town_square" help:"default stage slug or UUID"`
	InboxBufferSize    int     `arg:"--game-inbox-buffer,env:GAME_INBOX_BUFFER_SIZE" default:"256" help:"game simulation inbox channel capacity"`
	TickLagWarnPercent float64 `arg:"--tick-lag-warn-percent,env:GAME_TICK_LAG_WARN_PERCENT" default:"0.5" help:"fraction of tick duration before logging a lag warning (0 < x <= 1)"`
	UnarmedNoviceBase  float64 `arg:"--unarmed-novice-base,env:GAME_UNARMED_NOVICE_BASE" default:"0" help:"optional finalized Unarmed Novice base damage endpoint (0 uses built-in fallback)"`
	UnarmedEliteBase   float64 `arg:"--unarmed-elite-base,env:GAME_UNARMED_ELITE_BASE" default:"0" help:"optional finalized Unarmed Elite base damage endpoint (0 uses built-in fallback)"`
}

type Config struct {
	AppConfig
	LogConfig
	AuthConfig
	DatabaseConfig
	ServerConfig
	GameConfig
}

func Load() (Config, error) {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("server/.env")

	var cfg Config
	p, err := arg.NewParser(arg.Config{}, &cfg)
	if err != nil {
		return cfg, err
	}
	if err := p.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, arg.ErrHelp) {
			p.WriteHelp(os.Stdout)
			return cfg, ErrHelp
		}
		return cfg, err
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	c.Name = strings.TrimSpace(c.Name)
	c.Env = Env(strings.ToLower(strings.TrimSpace(string(c.Env))))
	c.Level = strings.ToLower(strings.TrimSpace(c.Level))
	c.Format = strings.ToLower(strings.TrimSpace(c.Format))
	c.Host = strings.TrimSpace(c.Host)
	c.DBDriver = strings.ToLower(strings.TrimSpace(c.DBDriver))
	c.DBDSN = strings.TrimSpace(c.DBDSN)
	c.DataDir = strings.TrimSpace(c.DataDir)
	c.DefaultStage = strings.TrimSpace(c.DefaultStage)

	origins := make([]string, 0, len(c.AllowedOrigins))
	for _, raw := range c.AllowedOrigins {
		if o := strings.TrimSpace(raw); o != "" {
			origins = append(origins, o)
		}
	}
	c.AllowedOrigins = origins

	var errs []error
	if c.Name == "" {
		errs = append(errs, errors.New("APP_NAME cannot be empty"))
	}

	switch c.Env {
	case EnvDevelopment, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be development, staging, or production (got %q)", c.Env))
	}

	switch c.Level {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error (got %q)", c.Level))
	}

	switch c.Format {
	case "text", "json":
	default:
		errs = append(errs, fmt.Errorf("LOG_FORMAT must be text or json (got %q)", c.Format))
	}

	if c.TokenTTL <= 0 {
		errs = append(errs, fmt.Errorf("AUTH_TOKEN_TTL must be > 0 (got %s)", c.TokenTTL))
	}

	switch c.DBDriver {
	case "sqlite", "memory":
	default:
		errs = append(errs, fmt.Errorf("DB_DRIVER must be sqlite or memory (got %q)", c.DBDriver))
	}
	if c.Env == EnvProduction && c.DBDriver == "memory" {
		errs = append(errs, errors.New("DB_DRIVER cannot be memory in production"))
	}
	if c.DBDriver == "sqlite" && c.DBDSN == "" {
		errs = append(errs, errors.New("DB_DSN cannot be empty when DB_DRIVER=sqlite"))
	}

	if c.Host == "" {
		errs = append(errs, errors.New("SERVER_HOST cannot be empty"))
	}
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, fmt.Errorf("SERVER_PORT must be between 1 and 65535 (got %d)", c.Port))
	}
	if c.ShutdownTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SERVER_SHUTDOWN_TIMEOUT must be > 0 (got %s)", c.ShutdownTimeout))
	}

	apiEP, apiErr := normalizeEndpoint(c.APIEndpoint)
	if apiErr != nil {
		errs = append(errs, fmt.Errorf("SERVER_API_ENDPOINT %w", apiErr))
	} else {
		c.APIEndpoint = apiEP
	}

	wsEP, wsErr := normalizeEndpoint(c.WebsocketEndpoint)
	if wsErr != nil {
		errs = append(errs, fmt.Errorf("SERVER_WEBSOCKET_ENDPOINT %w", wsErr))
	} else {
		c.WebsocketEndpoint = wsEP
	}

	if apiErr == nil && wsErr == nil && c.APIEndpoint == c.WebsocketEndpoint {
		errs = append(errs, fmt.Errorf("SERVER_API_ENDPOINT and SERVER_WEBSOCKET_ENDPOINT cannot both be %q", c.APIEndpoint))
	}

	if c.WSAuthTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SERVER_WS_AUTH_TIMEOUT must be > 0 (got %s)", c.WSAuthTimeout))
	}
	if c.ReadHeaderTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SERVER_READ_HEADER_TIMEOUT must be > 0 (got %s)", c.ReadHeaderTimeout))
	}
	if c.IdleTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SERVER_IDLE_TIMEOUT must be > 0 (got %s)", c.IdleTimeout))
	}
	if c.WSWriteTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SERVER_WS_WRITE_TIMEOUT must be > 0 (got %s)", c.WSWriteTimeout))
	}
	if c.WSSendBufferSize <= 0 {
		errs = append(errs, fmt.Errorf("SERVER_WS_SEND_BUFFER_SIZE must be > 0 (got %d)", c.WSSendBufferSize))
	}

	if c.TickRateHz <= 0 {
		errs = append(errs, fmt.Errorf("GAME_TICK_RATE_HZ must be > 0 (got %d)", c.TickRateHz))
	}
	if c.DataDir == "" {
		errs = append(errs, errors.New("GAME_DATA_DIR cannot be empty"))
	}
	if c.DefaultStage == "" {
		errs = append(errs, errors.New("GAME_DEFAULT_STAGE cannot be empty"))
	}
	if c.InboxBufferSize <= 0 {
		errs = append(errs, fmt.Errorf("GAME_INBOX_BUFFER_SIZE must be > 0 (got %d)", c.InboxBufferSize))
	}
	if math.IsNaN(c.TickLagWarnPercent) || c.TickLagWarnPercent <= 0 || c.TickLagWarnPercent > 1 {
		errs = append(errs, fmt.Errorf("GAME_TICK_LAG_WARN_PERCENT must be in (0, 1] (got %v)", c.TickLagWarnPercent))
	}
	if math.IsNaN(c.UnarmedNoviceBase) || math.IsInf(c.UnarmedNoviceBase, 0) {
		errs = append(errs, fmt.Errorf("GAME_UNARMED_NOVICE_BASE must be a finite number (got %v)", c.UnarmedNoviceBase))
	}
	if math.IsNaN(c.UnarmedEliteBase) || math.IsInf(c.UnarmedEliteBase, 0) {
		errs = append(errs, fmt.Errorf("GAME_UNARMED_ELITE_BASE must be a finite number (got %v)", c.UnarmedEliteBase))
	}
	if !math.IsNaN(c.UnarmedNoviceBase) && !math.IsInf(c.UnarmedNoviceBase, 0) &&
		!math.IsNaN(c.UnarmedEliteBase) && !math.IsInf(c.UnarmedEliteBase, 0) &&
		(c.UnarmedNoviceBase != 0 || c.UnarmedEliteBase != 0) {
		if c.UnarmedNoviceBase <= 0 || c.UnarmedEliteBase < c.UnarmedNoviceBase {
			errs = append(errs, fmt.Errorf("GAME_UNARMED_NOVICE_BASE (%v) and GAME_UNARMED_ELITE_BASE (%v) must both be 0 (fallback) or satisfy 0 < novice <= elite", c.UnarmedNoviceBase, c.UnarmedEliteBase))
		}
	}
	if c.Env == EnvProduction && slices.Contains(c.AllowedOrigins, "*") {
		errs = append(errs, errors.New("SERVER_CORS_ALLOWED_ORIGINS cannot contain wildcard '*' in production"))
	}

	return errors.Join(errs...)
}

func normalizeEndpoint(raw string) (string, error) {
	ep := strings.TrimSpace(raw)
	if ep == "" {
		return "", errors.New("cannot be empty")
	}
	if strings.ContainsAny(ep, " \t\r\n") {
		return "", errors.New("cannot contain whitespace")
	}
	if !strings.HasPrefix(ep, "/") {
		return "", fmt.Errorf("must start with '/' (got %q)", raw)
	}
	if len(ep) > 1 {
		ep = strings.TrimRight(ep, "/")
		if ep == "" {
			ep = "/"
		}
	}
	return ep, nil
}
