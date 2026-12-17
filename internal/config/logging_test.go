package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestLoggerTextDefaults(t *testing.T) {
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("LOG_FORMAT", "")
	var out bytes.Buffer
	logger := NewLogger(&out)
	logger.Debug("不应输出")
	logger.Info("就绪", "component", "web")
	if strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "level=INFO msg=就绪 component=web") {
		t.Fatalf("unexpected default output: %q", out.String())
	}
}

func TestLoggerJSON(t *testing.T) {
	t.Setenv("LOG_LEVEL", "WARN")
	t.Setenv("LOG_FORMAT", "json")
	var out bytes.Buffer
	logger := NewLogger(&out).With("component", "eval")
	logger.Info("不应输出")
	logger.Warn("文件读取失败", "file", "a\nb", "error", errors.New("missing"))
	var entry map[string]string
	if err := json.Unmarshal(out.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["level"] != "WARN" || entry["component"] != "eval" || entry["msg"] != "文件读取失败" ||
		entry["file"] != "a\nb" || entry["error"] != "missing" || entry["time"] == "" {
		t.Fatalf("unexpected fields: %v", entry)
	}
}

func TestLoggerInvalidSettings(t *testing.T) {
	t.Setenv("LOG_LEVEL", "invalid")
	t.Setenv("LOG_FORMAT", "invalid")
	var out bytes.Buffer
	logger := NewLogger(&out)
	logger.Info("就绪")
	if !strings.Contains(out.String(), "LOG_LEVEL") || !strings.Contains(out.String(), "LOG_FORMAT") ||
		!strings.Contains(out.String(), "level=INFO msg=就绪") {
		t.Fatalf("expected warnings and text output: %q", out.String())
	}
}
