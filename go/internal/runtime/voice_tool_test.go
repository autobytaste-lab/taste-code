// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestToolExecutorVoiceBuiltinStatusUsesWorkspace verifies the behavior covered by tool
// executor voice builtin status uses workspace.
func TestToolExecutorVoiceBuiltinStatusUsesWorkspace(t *testing.T) {
	baseDir := t.TempDir()
	exec := NewToolExecutor(baseDir)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	output, err := exec.Execute(ctx, "voice", `{"action":"status"}`)
	if err != nil {
		t.Fatalf("voice status failed: %v; output=%s", err, output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("voice output is not JSON: %v; output=%s", err, output)
	}
	expectedWorkspace := baseDir
	if resolved, err := filepath.EvalSymlinks(baseDir); err == nil {
		expectedWorkspace = resolved
	}
	if parsed["action"] != "status" || parsed["workspace"] != expectedWorkspace {
		t.Fatalf("unexpected voice status output: %#v", parsed)
	}
}

// TestVoiceToolDryRunWorkflows verifies the behavior covered by voice tool dry run workflows.
func TestVoiceToolDryRunWorkflows(t *testing.T) {
	baseDir := t.TempDir()
	media := filepath.Join(baseDir, "clip.mp4")
	if err := os.WriteFile(media, []byte("not really media"), 0o644); err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(baseDir, "clip.wav")
	if err := os.WriteFile(audio, []byte("not really audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	exec := NewToolExecutor(baseDir)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cases := []struct {
		name   string
		input  string
		action string
	}{
		{"build", `{"action":"build","profile":"core"}`, "build"},
		{"extract", `{"action":"extract_audio","input_path":"clip.mp4","dry_run":true}`, "extract-audio"},
		{"dub", `{"action":"dub","input_path":"clip.mp4","target_language":"en","dry_run":true}`, "dub-video"},
		{"clone", `{"action":"clone","consent_confirmed":true,"text":"hello","dry_run":true}`, "voice-clone"},
		{"stt-audio", `{"action":"stt","input_path":"clip.wav","format":"txt","dry_run":true}`, "speech-to-text"},
		{"transcribe-video-validate", `{"action":"transcribe","input_path":"clip.mp4","format":"vtt","validate":true}`, "speech-to-text"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			output, err := exec.Execute(ctx, "voice", tc.input)
			if err != nil {
				t.Fatalf("voice %s failed: %v; output=%s", tc.name, err, output)
			}
			var parsed map[string]interface{}
			if err := json.Unmarshal([]byte(output), &parsed); err != nil {
				t.Fatalf("voice output is not JSON: %v; output=%s", err, output)
			}
			wantMode := "planned"
			if tc.action == "build" {
				wantMode = "scaffolded"
			}
			if parsed["action"] != tc.action || parsed["mode"] != wantMode {
				t.Fatalf("unexpected dry-run output: %#v", parsed)
			}
		})
	}
}

// TestVoiceToolSchemaExposesProductionOptions verifies the behavior covered by voice tool
// schema exposes production options.
func TestVoiceToolSchemaExposesProductionOptions(t *testing.T) {
	schema := voiceToolInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("voice schema properties missing: %#v", schema)
	}
	for _, key := range []string{"stt_engine", "tts_engine", "translator", "source_language", "target_language", "model_size", "compute_type", "reference_audio", "reference_text", "target_text", "consent_confirmed", "dry_run", "validate", "profile", "install", "download_heavy_models", "download_models", "allow_clone_model_downloads"} {
		if _, ok := properties[key]; !ok {
			t.Fatalf("voice schema missing %s", key)
		}
	}
	action, ok := properties["action"].(map[string]interface{})
	if !ok {
		t.Fatalf("action schema missing: %#v", properties["action"])
	}
	values, ok := action["enum"].([]string)
	if !ok {
		t.Fatalf("action enum missing: %#v", action)
	}
	want := map[string]bool{"stt": false, "tts": false, "translate": false, "clone": false, "dub": false, "isolate": false, "youtube": false, "extract_audio": false, "batch": false, "build": false, "doctor": false}
	for _, value := range values {
		if _, ok := want[value]; ok {
			want[value] = true
		}
	}
	for value, found := range want {
		if !found {
			t.Fatalf("voice action enum missing %s: %#v", value, values)
		}
	}
}
