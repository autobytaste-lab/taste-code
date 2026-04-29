package logger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerWritesJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tastecode.jsonl")
	l, err := New(Config{Path: path, Level: "debug"})
	if err != nil {
		t.Fatalf("New logger: %v", err)
	}
	l.Info("monitor.started", "session_id", "session-1")
	l.Debug("monitor.debug", "value", 42)
	l.Error("monitor.failed", os.ErrNotExist, "component", "test")
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 3\n%s", len(lines), string(data))
	}
	var record map[string]interface{}
	if err := json.Unmarshal([]byte(lines[2]), &record); err != nil {
		t.Fatalf("unmarshal log line: %v", err)
	}
	if record["msg"] != "monitor.failed" || record["component"] != "test" {
		t.Fatalf("record = %#v", record)
	}
	if _, ok := record["error"]; !ok {
		t.Fatalf("record missing error: %#v", record)
	}
}

func TestLoggerDisabledDoesNotCreateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tastecode.jsonl")
	l, err := New(Config{Path: path, Disabled: true})
	if err != nil {
		t.Fatalf("New disabled logger: %v", err)
	}
	l.Info("ignored")
	if err := l.Close(); err != nil {
		t.Fatalf("Close disabled: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("disabled logger should not create file, stat err=%v", err)
	}
}

func TestDefaultTracePathSanitizesSessionID(t *testing.T) {
	path := DefaultTracePath("../session:123")
	if strings.Contains(path, "..") || strings.Contains(filepath.Base(path), ":") {
		t.Fatalf("trace path should sanitize session id: %s", path)
	}
	if !strings.HasSuffix(path, ".jsonl") {
		t.Fatalf("trace path should be jsonl: %s", path)
	}
}
