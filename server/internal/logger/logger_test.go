package logger_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
)

func TestJSONAndTextOutputFormatting(t *testing.T) {
	t.Run("json format", func(t *testing.T) {
		var buf bytes.Buffer
		log := logger.New(logger.Options{
			Level:  "debug",
			Format: "json",
			Output: &buf,
		})

		log.Info("server started", logger.Int("port", 4321), logger.Bool("ready", true))

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("expected valid JSON output, got %q: %v", buf.String(), err)
		}
		if entry["msg"] != "server started" {
			t.Fatalf("unexpected msg: %v", entry["msg"])
		}
		if entry["port"] != float64(4321) || entry["ready"] != true {
			t.Fatalf("unexpected structured fields: %+v", entry)
		}
	})

	t.Run("text format", func(t *testing.T) {
		var buf bytes.Buffer
		log := logger.New(logger.Options{
			Level:  "info",
			Format: "text",
			Output: &buf,
		})

		log.Info("tick", logger.Duration("elapsed", 15*time.Millisecond))

		out := buf.String()
		if !strings.Contains(out, "level=INFO") || !strings.Contains(out, "msg=tick") || !strings.Contains(out, "elapsed=15ms") {
			t.Fatalf("unexpected text log output: %q", out)
		}
	})
}

func TestLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(logger.Options{
		Level:  "warn",
		Format: "text",
		Output: &buf,
	})

	log.Debug("ignored debug")
	log.Info("ignored info")
	log.Warn("kept warn")
	log.Error("kept error")

	out := buf.String()
	if strings.Contains(out, "ignored debug") || strings.Contains(out, "ignored info") {
		t.Fatalf("expected debug/info to be filtered at warn level, got %q", out)
	}
	if !strings.Contains(out, "kept warn") || !strings.Contains(out, "kept error") {
		t.Fatalf("expected warn/error to be logged, got %q", out)
	}
}

func TestWithWithModuleAndErr(t *testing.T) {
	var buf bytes.Buffer
	base := logger.New(logger.Options{
		Level:  "info",
		Format: "json",
		Output: &buf,
	})

	modLog := base.WithModule("network").With(logger.String("client_id", "c-1"))
	modLog.Error("write failed", logger.Err(errors.New("broken pipe")))

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal log line: %v", err)
	}
	if entry["module"] != "network" || entry["client_id"] != "c-1" || entry["error"] != "broken pipe" {
		t.Fatalf("unexpected scoped log entry: %+v", entry)
	}
}

func TestContextHelpersAndNopNilSafety(t *testing.T) {
	if got := logger.FromContext(context.Background()); got == nil {
		t.Fatal("expected FromContext to return non-nil Nop logger")
	}

	var buf bytes.Buffer
	log := logger.New(logger.Options{Output: &buf})
	ctx := logger.WithContext(context.Background(), log)
	logger.FromContext(ctx).Info("hello ctx")

	if !strings.Contains(buf.String(), "hello ctx") {
		t.Fatalf("expected context logger output, got %q", buf.String())
	}

	var nilLog *logger.Logger
	nilLog.Info("safe")
	nilLog.WithModule("x").With(logger.String("k", "v")).Error("still safe")
	logger.Nop().Warn("nop safe")
}

func TestAddSourceReportsRealCaller(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(logger.Options{
		Level:     "debug",
		Format:    "text",
		AddSource: true,
		Output:    &buf,
	})

	log.Info("source check")

	out := buf.String()
	if !strings.Contains(out, "logger_test.go:") {
		t.Fatalf("expected source to reference logger_test.go, got %q", out)
	}
	if strings.Contains(out, "logger.go:") {
		t.Fatalf("expected source not to reference internal logger.go, got %q", out)
	}
}
