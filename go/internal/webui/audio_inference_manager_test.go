// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAudioInferenceStatusDisabled(t *testing.T) {
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: false, BaseURL: "http://127.0.0.1:8766"})
	status := m.Status(context.Background())
	if status.State != "disabled" {
		t.Fatalf("State = %q, want disabled", status.State)
	}
	if status.Dependency.Detail == "" || !strings.Contains(status.Dependency.Detail, "disabled") {
		t.Fatalf("Dependency detail = %q", status.Dependency.Detail)
	}
}

func TestAudioInferenceStatusHealthyExternal(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "healthy"})
	}))
	defer sidecar.Close()

	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"uv"}})
	status := m.Status(context.Background())

	if status.State != "running" {
		t.Fatalf("State = %q, want running", status.State)
	}
	if status.Ownership != "external" {
		t.Fatalf("Ownership = %q, want external", status.Ownership)
	}
	if !status.Health.OK {
		t.Fatalf("Health.OK = false")
	}
}

func TestAudioInferenceStatusMissingCWD(t *testing.T) {
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:1", CWD: "/definitely/missing/tastecode/inference", Command: []string{"uv"}})
	status := m.Status(context.Background())
	if status.State != "setup_required" {
		t.Fatalf("State = %q, want setup_required", status.State)
	}
	if len(status.Dependency.Missing) == 0 || status.Dependency.Missing[0] != "cwd" {
		t.Fatalf("Missing = %#v", status.Dependency.Missing)
	}
	if !status.Dependency.Retryable {
		t.Fatalf("Retryable = false, want true")
	}
}

func TestAudioInferenceRecentLogsBounded(t *testing.T) {
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:1"})
	for i := 0; i < 200; i++ {
		m.appendLogForTest(strings.Repeat("x", 100))
	}
	status := m.Status(context.Background())
	if len(strings.Join(status.Logs, "")) > 16*1024 {
		t.Fatalf("logs not bounded: %d", len(strings.Join(status.Logs, "")))
	}
}

func TestAudioInferenceHealthTimeout(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer sidecar.Close()

	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"uv"}})
	m.healthTimeout = 10 * time.Millisecond
	status := m.Status(context.Background())
	if status.Health.OK {
		t.Fatalf("Health.OK = true, want false")
	}
}

func TestAudioInferenceStartReusesHealthyExternal(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	}))
	defer sidecar.Close()

	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: true, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"definitely-not-run"}})
	status := m.Start(context.Background())
	if status.State != "running" || status.Ownership != "external" {
		t.Fatalf("status = %+v", status)
	}
	stopped := m.Stop(context.Background())
	if stopped.State != "running" || stopped.Ownership != "external" {
		t.Fatalf("external stop changed service: %+v", stopped)
	}
}

func TestAudioInferenceStartTimeoutIncludesLogs(t *testing.T) {
	cmd := []string{os.Args[0], "-test.run=TestAudioInferenceHelperProcess", "--", "helper-sleep"}
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: true, BaseURL: "http://127.0.0.1:1", CWD: t.TempDir(), Command: cmd})
	m.startTimeout = 150 * time.Millisecond
	status := m.Start(context.Background())
	if status.State != "unhealthy" && status.State != "exited" {
		t.Fatalf("State = %q, want unhealthy or exited; status=%+v", status.State, status)
	}
	if !strings.Contains(strings.Join(status.Logs, "\n"), "helper ready") {
		t.Fatalf("logs = %#v, want helper output", status.Logs)
	}
	_ = m.Stop(context.Background())
}

func TestAudioInferenceStopOwnedProcess(t *testing.T) {
	cmd := []string{os.Args[0], "-test.run=TestAudioInferenceHelperProcess", "--", "helper-sleep"}
	m := NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: true, BaseURL: "http://127.0.0.1:1", CWD: t.TempDir(), Command: cmd})
	m.startTimeout = 100 * time.Millisecond
	_ = m.Start(context.Background())
	status := m.Stop(context.Background())
	if status.Ownership == "tastecode" || status.PID != 0 {
		t.Fatalf("owned process still tracked after stop: %+v", status)
	}
}

func TestAudioInferenceHelperProcess(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-1] != "helper-sleep" {
		return
	}
	fmt.Println("helper ready")
	time.Sleep(30 * time.Second)
}
