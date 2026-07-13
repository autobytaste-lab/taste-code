// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package logger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoggerWritesJSONL verifies the behavior covered by logger writes jsonl.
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

// TestLoggerDisabledDoesNotCreateFile verifies the behavior covered by logger disabled does
// not create file.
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

// TestDefaultTracePathSanitizesSessionID verifies the behavior covered by default trace path
// sanitizes session id.
func TestDefaultTracePathSanitizesSessionID(t *testing.T) {
	path := DefaultTracePath("../session:123")
	if strings.Contains(path, "..") || strings.Contains(filepath.Base(path), ":") {
		t.Fatalf("trace path should sanitize session id: %s", path)
	}
	if !strings.HasSuffix(path, ".jsonl") {
		t.Fatalf("trace path should be jsonl: %s", path)
	}
}

// TestSessionLoggerWritesDifferentFilePerSession verifies the behavior covered by session
// logger writes different file per session.
func TestSessionLoggerWritesDifferentFilePerSession(t *testing.T) {
	root := t.TempDir()
	base, err := New(Config{Path: filepath.Join(root, "tastecode.jsonl")})
	if err != nil {
		t.Fatalf("New base logger: %v", err)
	}
	defer base.Close()

	sessionA, err := base.ForSession("session/a")
	if err != nil {
		t.Fatalf("ForSession a: %v", err)
	}
	sessionB, err := base.ForSession("session/b")
	if err != nil {
		t.Fatalf("ForSession b: %v", err)
	}
	defer sessionA.Close()
	defer sessionB.Close()

	sessionA.Info("session.log", "session_id", "session/a")
	sessionB.Info("session.log", "session_id", "session/b")
	if sessionA.Path() == sessionB.Path() {
		t.Fatalf("session log paths should differ: %s", sessionA.Path())
	}
	if filepath.Base(sessionA.Path()) != "tastecode.jsonl" || filepath.Base(sessionB.Path()) != "tastecode.jsonl" {
		t.Fatalf("session logs should keep tastecode.jsonl filename: %s %s", sessionA.Path(), sessionB.Path())
	}
	if !strings.Contains(sessionA.Path(), filepath.Join("sessions", "session_a")) {
		t.Fatalf("session A path should include sanitized session dir: %s", sessionA.Path())
	}
	if _, err := os.Stat(sessionA.Path()); err != nil {
		t.Fatalf("session A log missing: %v", err)
	}
	if _, err := os.Stat(sessionB.Path()); err != nil {
		t.Fatalf("session B log missing: %v", err)
	}
}
