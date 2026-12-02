package server

import "time"

type ServerConfig struct {
	Host            string        `arg:"-H,--host,env:SERVER_HOST" default:"localhost" help:"server host interface"`
	Port            int           `arg:"-p,--port,env:SERVER_PORT" default:"4321" help:"server listening port"`
	ShutdownTimeout time.Duration `arg:"--shutdown-timeout,env:SERVER_SHUTDOWN_TIMEOUT" default:"10s" help:"graceful shutdown timeout"`
	AllowedOrigins  []string      `arg:"--cors,env:SERVER_CORS_ALLOWED_ORIGINS" envSeparator:"," help:"comma-separeted or repeated allowed CORS origins"`
	LogLevel        string        `arg:"--log-level,env:LOG_LEVEL" default:"debug" help:"log level"`
	LogFormat       string        `arg:"--log-format,env:LOG_FORMAT" default:"text" help:"log format"`
	TickRateHz      int           `arg:"--tick-rate,env:GAME_TICK_RATE_HZ" default:"20" help:"game world simulation tick rate in Hz"`
}
