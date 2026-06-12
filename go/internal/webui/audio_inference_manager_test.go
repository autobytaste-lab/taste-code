package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
