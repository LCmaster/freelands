package logger

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/LCmaster/freelands/server/internal/config"
)

type ctxKey struct{}

func Init(cfg config.Config) {
	var level slog.Level
	switch strings.ToLower(strings.TrimSpace(cfg.LogConfig.Level)) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	format := strings.ToLower(strings.TrimSpace(cfg.LogConfig.Format))
	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: cfg.Debug || level == slog.LevelDebug,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && format != "json" {
				return slog.String(slog.TimeKey, a.Value.Time().Format("15:04:05.000"))
			}

			if a.Key == slog.SourceKey {
				source, ok := a.Value.Any().(*slog.Source)
				if ok && source != nil {
					shortFile := filepath.Base(source.File)
					return slog.String(slog.SourceKey, fmt.Sprintf("%s:%d", shortFile, source.Line))
				}
			}
			return a
		},
	}

	var handler slog.Handler
	if format == "json" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	slog.SetDefault(slog.New(handler))
	slog.Info("Configuration loaded",
		slog.String("env", string(cfg.Env)),
		slog.Bool("debug", cfg.Debug),
	)
}

func WithContext(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

func Error(msg string, err any) {
	slog.Error(msg, slog.Any("error", err))
}
