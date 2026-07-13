// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/plugins/voice"
)

// voiceToolInputSchema implements the voice tool input schema operation.
func voiceToolInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"action": map[string]interface{}{
				"type": "string",
				"enum": []string{
					"list", "load", "search", "run", "new", "plan", "status", "scaffold", "build", "doctor",
					"stt", "transcribe", "translate", "tts", "voice_clone", "clone", "dub", "dubbing",
					"isolate", "separate", "youtube", "download", "extract_audio", "extract", "extract-audio", "batch",
				},
				"description": "Voice/audio workflow action for transcription, translation, TTS, voice cloning planning, dubbing planning, vocal isolation, YouTube audio extraction, and batch production.",
			},
			"type":                        map[string]interface{}{"type": "string", "enum": []string{"command", "workflow", "agent", "reference"}, "description": "Bundled asset type for load/search."},
			"name":                        map[string]interface{}{"type": "string", "description": "Asset name without .md, such as speech-to-text, tts, dub-video, or voice-pro-reference."},
			"query":                       map[string]interface{}{"type": "string", "description": "Search query for bundled voice assets."},
			"args":                        map[string]interface{}{"type": "string", "description": "Free-form voice workflow arguments or focus."},
			"objective":                   map[string]interface{}{"type": "string", "description": "Voice workflow objective, media processing request, or implementation target."},
			"prompt":                      map[string]interface{}{"type": "string", "description": "Alias for objective."},
			"input_path":                  map[string]interface{}{"type": "string", "description": "Local source audio, video, subtitle, or text file path."},
			"output_path":                 map[string]interface{}{"type": "string", "description": "Output artifact path. Defaults under .planning/voice."},
			"output":                      map[string]interface{}{"type": "string", "description": "Alias for output_path."},
			"url":                         map[string]interface{}{"type": "string", "description": "Source URL, commonly a YouTube/video URL."},
			"source_url":                  map[string]interface{}{"type": "string", "description": "Alias for url."},
			"video_url":                   map[string]interface{}{"type": "string", "description": "Source long-form video URL for download or dubbing."},
			"text":                        map[string]interface{}{"type": "string", "description": "Text for TTS or translation."},
			"text_path":                   map[string]interface{}{"type": "string", "description": "Path to text/script file for TTS or translation."},
			"engine":                      map[string]interface{}{"type": "string", "description": "Engine such as edge-tts, kokoro, whisper, faster-whisper, whisperx, demucs, f5, e2, or cosyvoice."},
			"stt_engine":                  map[string]interface{}{"type": "string", "description": "Speech-to-text engine for transcription/dubbing."},
			"tts_engine":                  map[string]interface{}{"type": "string", "description": "Text-to-speech engine for dubbing."},
			"translator":                  map[string]interface{}{"type": "string", "description": "Translation backend, such as deep-translator, azure, or local."},
			"language":                    map[string]interface{}{"type": "string", "description": "Input language or auto."},
			"source_language":             map[string]interface{}{"type": "string", "description": "Source language for translation/dubbing."},
			"target_language":             map[string]interface{}{"type": "string", "description": "Target language for translation/dubbing."},
			"model_size":                  map[string]interface{}{"type": "string", "description": "Whisper model size or equivalent model profile."},
			"compute_type":                map[string]interface{}{"type": "string", "description": "Runtime compute type, such as float16, int8, or auto."},
			"voice":                       map[string]interface{}{"type": "string", "description": "TTS voice identifier, for example en-US-AriaNeural."},
			"rate":                        map[string]interface{}{"type": "string", "description": "TTS speaking rate."},
			"pitch":                       map[string]interface{}{"type": "string", "description": "TTS pitch adjustment."},
			"volume":                      map[string]interface{}{"type": "string", "description": "TTS volume adjustment."},
			"reference_audio":             map[string]interface{}{"type": "string", "description": "Reference voice audio path for consent-gated voice cloning workflows."},
			"reference_text":              map[string]interface{}{"type": "string", "description": "Transcript for reference voice audio."},
			"target_text":                 map[string]interface{}{"type": "string", "description": "Target text for voice clone generation."},
			"consent_confirmed":           map[string]interface{}{"type": "boolean", "description": "Explicit confirmation that the user has rights/consent for voice cloning or dubbing with likeness."},
			"stems":                       map[string]interface{}{"type": "string", "description": "Requested audio stems, such as vocals,accompaniment."},
			"format":                      map[string]interface{}{"type": "string", "description": "Output format, such as mp3, wav, srt, vtt, txt, json."},
			"dry_run":                     map[string]interface{}{"type": "boolean", "description": "Validate and plan commands without running heavy external tools."},
			"validate":                    map[string]interface{}{"type": "boolean", "description": "Alias for planning-only validation; checks inputs, formats, and dependencies without heavy model execution."},
			"workspace":                   map[string]interface{}{"type": "string", "description": "Optional project workspace override. Defaults to active TasteCode workspace."},
			"cwd":                         map[string]interface{}{"type": "string", "description": "Alias for workspace."},
			"planning_dir":                map[string]interface{}{"type": "string", "description": "Planning directory path. Defaults to .planning."},
			"session":                     map[string]interface{}{"type": "string", "description": "Existing voice session id for status operations."},
			"profile":                     map[string]interface{}{"type": "string", "enum": []string{"core", "stt", "isolation", "clone", "full"}, "description": "Production build dependency profile for action=build."},
			"install":                     map[string]interface{}{"type": "boolean", "description": "For action=build, scaffold a local optional audio runtime environment."},
			"download_heavy_models":       map[string]interface{}{"type": "boolean", "description": "For action=build, prefetch heavy STT/separation models where supported after installing dependencies."},
			"download_models":             map[string]interface{}{"type": "boolean", "description": "Alias for download_heavy_models."},
			"allow_clone_model_downloads": map[string]interface{}{"type": "boolean", "description": "Consent-gated acknowledgment for manual clone model download guidance."},
			"max_results":                 map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 50},
		},
	}
}

// toolExecutor.handleVoice implements the handle voice operation for the toolExecutor receiver.
func (t *toolExecutor) handleVoice(ctx context.Context, input string) (string, error) {
	return handleVoiceBuiltinWithWorkspace(ctx, input, t.baseDir)
}

// handleVoiceBuiltin implements the handle voice builtin operation.
func handleVoiceBuiltin(input string) (string, error) {
	cwd, _ := os.Getwd()
	return handleVoiceBuiltinWithWorkspace(context.Background(), input, cwd)
}

// handleVoiceBuiltinWithWorkspace implements the handle voice builtin with workspace operation.
func handleVoiceBuiltinWithWorkspace(ctx context.Context, input string, workspace string) (string, error) {
	payload, err := voicePayload(input)
	if err != nil {
		return "", err
	}
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		workspace, _ = os.Getwd()
	}
	if workspace != "" {
		if abs, err := filepath.Abs(workspace); err == nil {
			workspace = filepath.Clean(abs)
		}
	}
	if _, ok := payload["workspace"]; !ok && workspace != "" {
		payload["workspace"] = workspace
	}
	if _, ok := payload["cwd"]; !ok && workspace != "" {
		payload["cwd"] = workspace
	}

	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-ctx.Done():
		return "", fmt.Errorf("voice tool cancelled: %w", ctx.Err())
	default:
	}
	root := findVoicePluginRoot(workspace)
	result, err := voice.Handle(payload, root)
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal voice output: %w", err)
	}
	return string(payloadBytes), nil
}

// voicePayload implements the voice payload operation.
func voicePayload(input string) (map[string]interface{}, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return map[string]interface{}{"action": "status"}, nil
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(input), &payload); err != nil {
		return nil, fmt.Errorf("invalid voice input: %w", err)
	}
	if payload == nil {
		payload = map[string]interface{}{}
	}
	if _, ok := payload["action"]; !ok {
		payload["action"] = "status"
	}
	return payload, nil
}

// findVoicePluginRoot implements the find voice plugin root operation.
func findVoicePluginRoot(workspace string) string {
	var candidates []string
	if value := strings.TrimSpace(os.Getenv("TASTECODE_VOICE_PLUGIN_ROOT")); value != "" {
		candidates = append(candidates, value)
	}
	if workspace != "" {
		for _, ancestor := range pathAncestors(workspace) {
			candidates = append(candidates,
				filepath.Join(ancestor, "go", "plugins", "voice"),
				filepath.Join(ancestor, "plugins", "voice"),
			)
		}
	}
	if _, file, _, ok := goruntime.Caller(0); ok {
		runtimeDir := filepath.Dir(file)
		candidates = append(candidates,
			filepath.Clean(filepath.Join(runtimeDir, "..", "..", "plugins", "voice")),
			filepath.Clean(filepath.Join(runtimeDir, "..", "..", "..", "plugins", "voice")),
		)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "plugins", "voice"),
			filepath.Join(exeDir, "..", "plugins", "voice"),
			filepath.Join(exeDir, "..", "..", "plugins", "voice"),
		)
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".tastecode", "plugins", "bundled", "voice"),
			filepath.Join(home, ".codex", "plugins", "bundled", "voice"),
		)
	}
	if configHome := strings.TrimSpace(os.Getenv("TASTECODE_CONFIG_HOME")); configHome != "" {
		candidates = append(candidates, filepath.Join(configHome, "plugins", "bundled", "voice"))
	}

	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		candidate = filepath.Clean(strings.TrimSpace(candidate))
		if candidate == "." || candidate == "" {
			continue
		}
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		info, err := os.Stat(filepath.Join(candidate, "plugin.json"))
		if err != nil || info.IsDir() {
			continue
		}
		return candidate
	}
	return ""
}
