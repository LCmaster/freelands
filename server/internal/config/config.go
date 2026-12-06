package config

import (
	"errors"
	"fmt"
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
	Env   Env  `arg:"--env,env:APP_ENV" default:"development" help:"application environment (development, staging, production)"`
	Debug bool `arg:"--debug,env:APP_DEBUG" default:"false" help:"enable debug diagnostics"`
}

type LogConfig struct {
	Level  string `arg:"--log-level,env:LOG_LEVEL" default:"info" help:"log level (debug, info, warn, error)"`
	Format string `arg:"--log-format,env:LOG_FORMAT" default:"text" help:"log format (text, json)"`
}

type ServerConfig struct {
	Host            string        `arg:"-H,--host,env:SERVER_HOST" default:"localhost" help:"server host interface"`
	Port            int           `arg:"-p,--port,env:SERVER_PORT" default:"4321" help:"server listening port"`
	ShutdownTimeout time.Duration `arg:"--shutdown-timeout,env:SERVER_SHUTDOWN_TIMEOUT" default:"10s" help:"graceful shutdown timeout"`
	AllowedOrigins  []string      `arg:"--cors,env:SERVER_CORS_ALLOWED_ORIGINS" envSeparator:"," help:"comma-separated or repeated allowed CORS origins"`
}

type GameConfig struct {
	TickRateHz   int    `arg:"--tick-rate,env:GAME_TICK_RATE_HZ" default:"20" help:"game world simulation tick rate in Hz"`
	DataDir      string `arg:"--data-dir,env:GAME_DATA_DIR" default:"data" help:"path to game data directory"`
	DefaultStage string `arg:"--default-stage,env:GAME_DEFAULT_STAGE" default:"town_square" help:"default stage slug or UUID"`
}

type Config struct {
	AppConfig
	LogConfig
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
	c.Env = Env(strings.ToLower(strings.TrimSpace(string(c.Env))))
	c.Level = strings.ToLower(strings.TrimSpace(c.Level))
	c.Format = strings.ToLower(strings.TrimSpace(c.Format))
	c.Host = strings.TrimSpace(c.Host)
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

	if c.Host == "" {
		errs = append(errs, errors.New("SERVER_HOST cannot be empty"))
	}
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, fmt.Errorf("SERVER_PORT must be between 1 and 65535 (got %d)", c.Port))
	}
	if c.ShutdownTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SERVER_SHUTDOWN_TIMEOUT must be > 0 (got %s)", c.ShutdownTimeout))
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
	if c.Env == EnvProduction && slices.Contains(c.AllowedOrigins, "*") {
		errs = append(errs, errors.New("SERVER_CORS_ALLOWED_ORIGINS cannot contain wildcard '*' in production"))
	}

	return errors.Join(errs...)
}
