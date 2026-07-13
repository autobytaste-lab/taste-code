// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const (
	defaultAudioInferenceHost = "127.0.0.1"
	defaultAudioInferencePort = "8766"
	defaultAudioSTTModel      = "mlx-community/whisper-large-v3-turbo"
	defaultAudioTTSModel      = "mlx-community/Kokoro-82M-bf16"
	defaultAudioTTSVoice      = "af_heart"
	defaultAudioServerModel   = defaultAudioTTSModel
)

type audioInferenceConfig struct {
	Enabled     bool     `json:"enabled"`
	AutoStart   bool     `json:"autoStart"`
	Host        string   `json:"host"`
	Port        string   `json:"port"`
	BaseURL     string   `json:"baseUrl"`
	CWD         string   `json:"cwd"`
	Command     []string `json:"command"`
	STTModel    string   `json:"sttModel"`
	TTSModel    string   `json:"ttsModel"`
	TTSVoice    string   `json:"ttsVoice"`
	MaxUploadMB int      `json:"maxAudioUploadMb"`
}

func resolveAudioInferenceConfig(workspaceRoot string) audioInferenceConfig {
	host := firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_INFERENCE_HOST"), defaultAudioInferenceHost)
	port := firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_INFERENCE_PORT"), defaultAudioInferencePort)
	baseURL := strings.TrimRight(firstNonEmptyBundledService(
		getenvTrimmed("TASTECODE_AUDIO_INFERENCE_URL"),
		getenvTrimmed("TASTECODE_WHISPER_MLX_URL"),
		"http://"+net.JoinHostPort(host, port),
	), "/")
	if parsed, err := url.Parse(baseURL); err == nil && parsed.Host != "" {
		baseURL = strings.TrimRight(parsed.String(), "/")
	}

	cwd := firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_INFERENCE_CWD"), defaultAudioInferenceCWD(workspaceRoot))
	maxUploadMB := 64
	if raw := getenvTrimmed("TASTECODE_AUDIO_MAX_UPLOAD_MB"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			maxUploadMB = parsed
		}
	}

	cfg := audioInferenceConfig{
		Enabled:     parseAudioBoolEnv("TASTECODE_AUDIO_INFERENCE_ENABLED", true),
		AutoStart:   parseAudioBoolEnv("TASTECODE_AUDIO_INFERENCE_AUTOSTART", true),
		Host:        host,
		Port:        port,
		BaseURL:     baseURL,
		CWD:         filepath.Clean(cwd),
		STTModel:    firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_STT_MODEL"), defaultAudioSTTModel),
		TTSModel:    firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_TTS_MODEL"), defaultAudioTTSModel),
		TTSVoice:    firstNonEmptyBundledService(getenvTrimmed("TASTECODE_AUDIO_TTS_VOICE"), defaultAudioTTSVoice),
		MaxUploadMB: maxUploadMB,
	}
	if raw := getenvTrimmed("TASTECODE_AUDIO_INFERENCE_COMMAND"); raw != "" {
		cfg.Command = parseAudioInferenceCommand(raw)
	} else {
		cfg.Command = []string{"uv", "run", "vllm-mlx", "serve", defaultAudioServerModel, "--host", host, "--port", port, "--lazy-load-model", "--max-audio-upload-mb", strconv.Itoa(maxUploadMB)}
	}
	return cfg
}

func defaultAudioInferenceCWD(workspaceRoot string) string {
	candidates := make([]string, 0, 2)
	if strings.TrimSpace(workspaceRoot) != "" {
		candidates = append(candidates, filepath.Join(workspaceRoot, "go", "internal", "inference"))
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Clean(filepath.Join(filepath.Dir(file), "..", "inference")))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return filepath.Join(workspaceRoot, "go", "internal", "inference")
}

func parseAudioBoolEnv(name string, fallback bool) bool {
	raw := strings.ToLower(getenvTrimmed(name))
	if raw == "" {
		return fallback
	}
	switch raw {
	case "1", "true", "yes", "on", "enabled":
		return true
	case "0", "false", "no", "off", "disabled":
		return false
	default:
		return fallback
	}
}

func getenvTrimmed(name string) string {
	return strings.TrimSpace(os.Getenv(name))
}

func parseAudioInferenceCommand(raw string) []string {
	var out []string
	var current strings.Builder
	var quote rune
	escaped := false
	for _, r := range raw {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t' || r == '\n':
			if current.Len() > 0 {
				out = append(out, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}
	if escaped {
		current.WriteRune('\\')
	}
	if current.Len() > 0 {
		out = append(out, current.String())
	}
	return out
}
