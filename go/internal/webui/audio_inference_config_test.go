// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAudioInferenceConfigDefaults(t *testing.T) {
	t.Setenv("TASTECODE_AUDIO_INFERENCE_ENABLED", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_HOST", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_PORT", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_COMMAND", "")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_CWD", "")
	t.Setenv("TASTECODE_AUDIO_STT_MODEL", "")
	t.Setenv("TASTECODE_AUDIO_TTS_MODEL", "")
	t.Setenv("TASTECODE_AUDIO_TTS_VOICE", "")
	t.Setenv("TASTECODE_WHISPER_MLX_URL", "")

	workspace := t.TempDir()
	wantCWD := filepath.Join(workspace, "go", "internal", "inference")
	if err := os.MkdirAll(wantCWD, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := resolveAudioInferenceConfig(workspace)

	if !cfg.Enabled {
		t.Fatalf("Enabled = false, want true")
	}
	if !cfg.AutoStart {
		t.Fatalf("AutoStart = false, want true")
	}
	if cfg.Host != "127.0.0.1" {
		t.Fatalf("Host = %q, want 127.0.0.1", cfg.Host)
	}
	if cfg.Port != "8766" {
		t.Fatalf("Port = %q, want 8766", cfg.Port)
	}
	if cfg.BaseURL != "http://127.0.0.1:8766" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.CWD != wantCWD {
		t.Fatalf("CWD = %q, want %q", cfg.CWD, wantCWD)
	}
	if cfg.STTModel != defaultAudioSTTModel {
		t.Fatalf("STTModel = %q", cfg.STTModel)
	}
	if cfg.TTSModel != defaultAudioTTSModel {
		t.Fatalf("TTSModel = %q", cfg.TTSModel)
	}
	if cfg.TTSVoice != defaultAudioTTSVoice {
		t.Fatalf("TTSVoice = %q", cfg.TTSVoice)
	}
	wantCommand := []string{"uv", "run", "vllm-mlx", "serve", defaultAudioServerModel, "--host", "127.0.0.1", "--port", "8766", "--lazy-load-model", "--max-audio-upload-mb", "64"}
	if !reflect.DeepEqual(cfg.Command, wantCommand) {
		t.Fatalf("Command = %#v, want %#v", cfg.Command, wantCommand)
	}
}

func TestAudioInferenceConfigEnvOverrides(t *testing.T) {
	t.Setenv("TASTECODE_AUDIO_INFERENCE_ENABLED", "false")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", "0")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", "http://127.0.0.1:9999/")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_HOST", "localhost")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_PORT", "9999")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_COMMAND", "python -m vllm_mlx.server --host localhost --port 9999")
	t.Setenv("TASTECODE_AUDIO_INFERENCE_CWD", "/tmp/inference")
	t.Setenv("TASTECODE_AUDIO_STT_MODEL", "custom-stt")
	t.Setenv("TASTECODE_AUDIO_TTS_MODEL", "custom-tts")
	t.Setenv("TASTECODE_AUDIO_TTS_VOICE", "custom-voice")

	cfg := resolveAudioInferenceConfig("/repo")

	if cfg.Enabled {
		t.Fatalf("Enabled = true, want false")
	}
	if cfg.AutoStart {
		t.Fatalf("AutoStart = true, want false")
	}
	if cfg.BaseURL != "http://127.0.0.1:9999" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.Host != "localhost" || cfg.Port != "9999" || cfg.CWD != "/tmp/inference" {
		t.Fatalf("host/port/cwd = %q/%q/%q", cfg.Host, cfg.Port, cfg.CWD)
	}
	wantCommand := []string{"python", "-m", "vllm_mlx.server", "--host", "localhost", "--port", "9999"}
	if !reflect.DeepEqual(cfg.Command, wantCommand) {
		t.Fatalf("Command = %#v, want %#v", cfg.Command, wantCommand)
	}
	if cfg.STTModel != "custom-stt" || cfg.TTSModel != "custom-tts" || cfg.TTSVoice != "custom-voice" {
		t.Fatalf("models/voice = %q/%q/%q", cfg.STTModel, cfg.TTSModel, cfg.TTSVoice)
	}
}

func TestAudioInferenceConfigLegacyWhisperAlias(t *testing.T) {
	t.Setenv("TASTECODE_AUDIO_INFERENCE_URL", "")
	t.Setenv("TASTECODE_WHISPER_MLX_URL", "http://127.0.0.1:7777/")

	cfg := resolveAudioInferenceConfig("/repo")

	if cfg.BaseURL != "http://127.0.0.1:7777" {
		t.Fatalf("BaseURL = %q, want legacy alias", cfg.BaseURL)
	}
}

func TestAudioInferenceConfigFallsBackToBundledInferenceCWD(t *testing.T) {
	t.Setenv("TASTECODE_AUDIO_INFERENCE_CWD", "")
	workspace := t.TempDir()

	cfg := resolveAudioInferenceConfig(workspace)

	wantSuffix := filepath.Join("go", "internal", "inference")
	if filepath.Base(cfg.CWD) != "inference" || !strings.HasSuffix(filepath.ToSlash(cfg.CWD), filepath.ToSlash(wantSuffix)) {
		t.Fatalf("CWD = %q, want bundled %s", cfg.CWD, wantSuffix)
	}
	if cfg.CWD == filepath.Join(workspace, wantSuffix) {
		t.Fatalf("CWD unexpectedly used unrelated workspace: %q", cfg.CWD)
	}
}

func TestParseAudioCommandQuotes(t *testing.T) {
	got := parseAudioInferenceCommand(`python -m vllm_mlx.server --name "two words" --flag='single quoted'`)
	want := []string{"python", "-m", "vllm_mlx.server", "--name", "two words", "--flag=single quoted"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parse = %#v, want %#v", got, want)
	}
}
