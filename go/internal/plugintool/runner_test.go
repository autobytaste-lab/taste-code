// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugintool

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunnerDispatchesJSONObject(t *testing.T) {
	r := NewRunner(Config{Plugin: "demo", Actions: map[string]Handler{
		"echo": func(ctx Context) (any, error) {
			return map[string]any{"message": ctx.Input.String("message")}, nil
		},
	}})
	var stdout, stderr bytes.Buffer
	code := r.Run(bytes.NewBufferString(`{"action":"echo","message":"hello"}`), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q, stdout = %q", code, stderr.String(), stdout.String())
	}
	var payload struct {
		OK     bool           `json:"ok"`
		Action string         `json:"action"`
		Plugin string         `json:"plugin"`
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("decode stdout: %v", err)
	}
	if !payload.OK || payload.Action != "echo" || payload.Plugin != "demo" || payload.Result["message"] != "hello" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestRunnerRejectsInvalidJSON(t *testing.T) {
	r := NewRunner(Config{Plugin: "demo", Actions: map[string]Handler{"status": func(ctx Context) (any, error) { return nil, nil }}})
	var stdout bytes.Buffer
	code := r.Run(bytes.NewBufferString(`{"action":`), &stdout, &bytes.Buffer{})
	if code == 0 {
		t.Fatalf("expected non-zero exit, stdout = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"ok":false`) || !strings.Contains(stdout.String(), "invalid JSON input") {
		t.Fatalf("expected JSON invalid input error, got %q", stdout.String())
	}
}

func TestRunnerRejectsNonObjectJSON(t *testing.T) {
	r := NewRunner(Config{Plugin: "demo", Actions: map[string]Handler{"status": func(ctx Context) (any, error) { return nil, nil }}})
	var stdout bytes.Buffer
	code := r.Run(bytes.NewBufferString(`["status"]`), &stdout, &bytes.Buffer{})
	if code == 0 || !strings.Contains(stdout.String(), "input must be a JSON object") {
		t.Fatalf("expected object error, code=%d stdout=%q", code, stdout.String())
	}
}

func TestRunnerRejectsUnknownActionAndListsSupportedActions(t *testing.T) {
	r := NewRunner(Config{Plugin: "demo", Actions: map[string]Handler{"status": func(ctx Context) (any, error) { return nil, nil }}})
	var stdout bytes.Buffer
	code := r.Run(bytes.NewBufferString(`{"action":"missing"}`), &stdout, &bytes.Buffer{})
	if code == 0 || !strings.Contains(stdout.String(), "unknown action: missing") || !strings.Contains(stdout.String(), `"supported_actions":["status"]`) {
		t.Fatalf("expected unknown action payload, code=%d stdout=%q", code, stdout.String())
	}
}

func TestRunnerRedactsHandlerErrors(t *testing.T) {
	r := NewRunner(Config{Plugin: "demo", Actions: map[string]Handler{
		"load": func(ctx Context) (any, error) { return nil, errors.New(`token="secret-token"`) },
	}})
	var stdout bytes.Buffer
	code := r.Run(bytes.NewBufferString(`{"action":"load"}`), &stdout, &bytes.Buffer{})
	if code == 0 {
		t.Fatalf("expected non-zero exit")
	}
	if strings.Contains(stdout.String(), "secret-token") || !strings.Contains(stdout.String(), "[REDACTED]") {
		t.Fatalf("expected redacted error, got %q", stdout.String())
	}
}

func TestInputHelpers(t *testing.T) {
	in := Input{"name": "documents", "max_results": float64(100), "objective": "find docs"}
	if got := in.String("name"); got != "documents" {
		t.Fatalf("String(name) = %q", got)
	}
	if got := in.StringAlias("query", "objective"); got != "find docs" {
		t.Fatalf("StringAlias(query, objective) = %q", got)
	}
	if got := in.MaxResults(20); got != 50 {
		t.Fatalf("MaxResults = %d, want 50", got)
	}
}

func TestResolvePluginRootUsesEnvironment(t *testing.T) {
	t.Setenv("TASTECODE_PLUGIN_ROOT", filepath.Join("tmp", "plugin"))
	root := ResolvePluginRoot("officeskills")
	if !strings.HasSuffix(filepath.ToSlash(root), "tmp/plugin") {
		t.Fatalf("root = %q", root)
	}
}

func TestResolvePluginRootFallsBackFromExecutableLocation(t *testing.T) {
	t.Setenv("TASTECODE_PLUGIN_ROOT", "")
	bin := filepath.Join(t.TempDir(), "go", "plugins", "officeskills", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	root := ResolvePluginRootFromExecutable(filepath.Join(bin, "office-skill-tool"), "officeskills")
	if filepath.Base(root) != "officeskills" {
		t.Fatalf("root = %q", root)
	}
}
