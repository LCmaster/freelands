package server

import "time"

type ServerConfig struct {
	Host            string        `env:"SERVER_HOST"`
	Port            int           `env:"SERVER_PORT"`
	ShutdownTimeout time.Duration `env:"SERVER_SHUTDOWN_TIMEOUT"`
	AllowedOrigins  []string      `env:"SERVER_CORS_ALLOWED_ORIGINS" envSeparator:","`
}
