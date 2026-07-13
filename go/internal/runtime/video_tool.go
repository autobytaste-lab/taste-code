// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
)

// videoToolInputSchema implements the video tool input schema operation.
func videoToolInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"action": map[string]interface{}{
				"type": "string",
				"enum": []string{
					"list", "load", "run", "search", "new", "plan", "short", "shorts", "generate",
					"ugc", "ai_short", "ai_shorts", "clip", "clip_generator", "youtube", "youtube_studio",
					"storyboard", "render_plan", "reframe", "smart_reframe", "demo", "app_demo", "desktop_demo", "status", "scaffold",
				},
				"description": "Video workflow action. Use plan/new/ugc/clip/storyboard/render_plan/status for planning, reframe for local 9:16 video reframing, or demo for a mobile-ready desktop recording with captions and narration.",
			},
			"type":               map[string]interface{}{"type": "string", "enum": []string{"command", "workflow", "agent", "reference"}, "description": "Bundled asset type for load/search."},
			"name":               map[string]interface{}{"type": "string", "description": "Asset or workflow name such as ai-shorts, clip-generator, render-pipeline, or youtube-studio."},
			"query":              map[string]interface{}{"type": "string", "description": "Search query for bundled video assets."},
			"args":               map[string]interface{}{"type": "string", "description": "Free-form workflow arguments or focus."},
			"objective":          map[string]interface{}{"type": "string", "description": "Short-form video objective, campaign, content idea, or implementation target."},
			"prompt":             map[string]interface{}{"type": "string", "description": "Alias for objective."},
			"topic":              map[string]interface{}{"type": "string", "description": "Topic for a short or YouTube metadata workflow."},
			"mode":               map[string]interface{}{"type": "string", "enum": []string{"short", "ugc", "clip", "youtube", "render", "reframe", "demo", "implementation"}},
			"url":                map[string]interface{}{"type": "string", "description": "Source URL for website/product analysis, source video, or reference page."},
			"source_url":         map[string]interface{}{"type": "string", "description": "Alias for url."},
			"video_url":          map[string]interface{}{"type": "string", "description": "Source long-form video URL for clip generation."},
			"product_url":        map[string]interface{}{"type": "string", "description": "Product or website URL for AI UGC shorts."},
			"input_path":         map[string]interface{}{"type": "string", "description": "Local source video path for clip generation, reframing, or desktop demo processing."},
			"output_path":        map[string]interface{}{"type": "string", "description": "Output path for reframed or mobile demo video."},
			"output":             map[string]interface{}{"type": "string", "description": "Alias for output_path."},
			"duration":           map[string]interface{}{"type": "integer", "minimum": 5, "maximum": 600},
			"aspect_ratio":       map[string]interface{}{"type": "string", "description": "Target aspect ratio, usually 9:16."},
			"target_width":       map[string]interface{}{"type": "integer", "minimum": 120, "maximum": 4320},
			"target_height":      map[string]interface{}{"type": "integer", "minimum": 120, "maximum": 7680},
			"strategy":           map[string]interface{}{"type": "string", "enum": []string{"smart", "auto", "background", "fallback", "blur", "letterbox"}},
			"focus_mode":         map[string]interface{}{"type": "string", "enum": []string{"auto", "subject", "action", "cursor", "motion", "window"}, "description": "Smart reframe focus target. auto follows faces/people first, then mouse/cursor, keyboard typing changes, active windows, and screen action/motion for desktop recordings."},
			"sample_interval":    map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 120},
			"smoothing":          map[string]interface{}{"type": "number", "minimum": 0.01, "maximum": 1},
			"dead_zone":          map[string]interface{}{"type": "number", "minimum": 0, "maximum": 0.5},
			"zoom_mode":          map[string]interface{}{"type": "string", "enum": []string{"auto", "fit", "off"}, "description": "Smart zoom behavior. auto/fit adjusts crop scale to keep subject or active window visible; off keeps a fixed crop."},
			"fit_mode":           map[string]interface{}{"type": "string", "enum": []string{"auto", "contain", "fit", "crop", "off"}, "description": "How to handle focus regions too large for a vertical crop. auto/contain can place the subject/window over a blurred background so it fits the frame."},
			"window_fit":         map[string]interface{}{"type": "boolean", "description": "Alias for fit_mode=contain when true, fit_mode=crop when false."},
			"subject_padding":    map[string]interface{}{"type": "number", "minimum": 0, "maximum": 2, "description": "Padding around detected subject/window before computing zoom. Defaults to 0.22."},
			"min_zoom":           map[string]interface{}{"type": "number", "minimum": 1, "maximum": 8, "description": "Minimum smart zoom. Defaults to 1.0."},
			"max_zoom":           map[string]interface{}{"type": "number", "minimum": 1, "maximum": 8, "description": "Maximum smart zoom-in. Defaults to 2.4."},
			"zoom_smoothing":     map[string]interface{}{"type": "number", "minimum": 0.01, "maximum": 1, "description": "Smoothing factor for zoom changes. Defaults from smoothing."},
			"zoom_dead_zone":     map[string]interface{}{"type": "number", "minimum": 0, "maximum": 0.5, "description": "Relative zoom-change tolerance before resizing the crop. Defaults to 0.04."},
			"detect_people":      map[string]interface{}{"type": "boolean"},
			"script":             map[string]interface{}{"type": "string", "description": "Narration/subtitle script for demo videos."},
			"narration":          map[string]interface{}{"type": "string", "description": "Alias for script."},
			"voiceover":          map[string]interface{}{"type": "string", "description": "Alias for script."},
			"subtitle_text":      map[string]interface{}{"type": "string", "description": "Alias for script when generating subtitles."},
			"caption_text":       map[string]interface{}{"type": "string", "description": "Alias for script when generating captions."},
			"caption_max_chars":  map[string]interface{}{"type": "integer", "minimum": 24, "maximum": 80, "description": "Maximum characters per generated subtitle line. Defaults to 44."},
			"generate_subtitles": map[string]interface{}{"type": "boolean", "description": "Generate a sidecar SRT subtitle file for demo videos. Defaults to true."},
			"burn_subtitles":     map[string]interface{}{"type": "boolean", "description": "Burn generated subtitles into the demo video when FFmpeg supports it. Defaults to true."},
			"mux_subtitles":      map[string]interface{}{"type": "boolean", "description": "Mux generated SRT subtitles as an MP4 timed-text track when subtitles are not burned. Defaults to true."},
			"generate_audio":     map[string]interface{}{"type": "boolean", "description": "Generate local text-to-speech narration for demo videos using macOS say or espeak. Defaults to true."},
			"voice":              map[string]interface{}{"type": "string", "description": "Optional local TTS voice name."},
			"crf":                map[string]interface{}{"type": "integer", "minimum": 0, "maximum": 51},
			"preset":             map[string]interface{}{"type": "string"},
			"platform":           map[string]interface{}{"type": "string"},
			"planning_dir":       map[string]interface{}{"type": "string", "description": "Planning directory path. Defaults to .planning."},
			"workspace":          map[string]interface{}{"type": "string", "description": "Optional workspace override. Defaults to active TasteCode workspace."},
			"cwd":                map[string]interface{}{"type": "string", "description": "Alias for workspace."},
			"session":            map[string]interface{}{"type": "string", "description": "Existing video session id for status operations."},
			"max_results":        map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 50},
		},
	}
}

// toolExecutor.handleVideo implements the handle video operation for the toolExecutor receiver.
func (t *toolExecutor) handleVideo(ctx context.Context, input string) (string, error) {
	return handleVideoBuiltinWithWorkspace(ctx, input, t.baseDir)
}

// handleVideoBuiltin implements the handle video builtin operation.
func handleVideoBuiltin(input string) (string, error) {
	cwd, _ := os.Getwd()
	return handleVideoBuiltinWithWorkspace(context.Background(), input, cwd)
}

// handleVideoBuiltinWithWorkspace implements the handle video builtin with workspace operation.
func handleVideoBuiltinWithWorkspace(ctx context.Context, input string, workspace string) (string, error) {
	payload, err := videoPayload(input)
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

	script, root, err := findVideoToolScript(workspace)
	if err != nil {
		return "", err
	}
	python, err := findPythonForVideoTool()
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal video input: %w", err)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, python, script)
	if workspace != "" {
		cmd.Dir = workspace
	}
	cmd.Stdin = bytes.NewReader(payloadBytes)
	cmd.Env = append(os.Environ(),
		"TASTECODE_PLUGIN_ROOT="+root,
		"TASTECODE_WORKSPACE="+workspace,
		"TASTECODE_CWD="+workspace,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	out := strings.TrimSpace(stdout.String())
	errText := strings.TrimSpace(stderr.String())
	if ctx.Err() != nil {
		return "", fmt.Errorf("video tool cancelled: %w", ctx.Err())
	}
	if err != nil {
		if out != "" {
			return out, nil
		}
		if errText != "" {
			return "", fmt.Errorf("video tool failed: %v: %s", err, truncateForError(errText, 1200))
		}
		return "", fmt.Errorf("video tool failed: %w", err)
	}
	if out == "" && errText != "" {
		return "", fmt.Errorf("video tool produced no JSON output: %s", truncateForError(errText, 1200))
	}
	return out, nil
}

// videoPayload implements the video payload operation.
func videoPayload(input string) (map[string]interface{}, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return map[string]interface{}{"action": "status"}, nil
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(input), &payload); err != nil {
		return nil, fmt.Errorf("invalid video input: %w", err)
	}
	if payload == nil {
		payload = map[string]interface{}{}
	}
	if _, ok := payload["action"]; !ok {
		payload["action"] = "status"
	}
	return payload, nil
}

// findPythonForVideoTool implements the find python for video tool operation.
func findPythonForVideoTool() (string, error) {
	if value := strings.TrimSpace(os.Getenv("TASTECODE_PYTHON")); value != "" {
		return value, nil
	}
	for _, name := range []string{"python3", "python"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("video tool requires python3 or python on PATH")
}

// findVideoToolScript implements the find video tool script operation.
func findVideoToolScript(workspace string) (string, string, error) {
	var candidates []string
	if value := strings.TrimSpace(os.Getenv("TASTECODE_VIDEO_TOOL_PATH")); value != "" {
		candidates = append(candidates, value)
	}
	if workspace != "" {
		for _, ancestor := range pathAncestors(workspace) {
			candidates = append(candidates,
				filepath.Join(ancestor, "go", "plugins", "video", "tools", "video.py"),
				filepath.Join(ancestor, "plugins", "video", "tools", "video.py"),
			)
		}
	}
	if _, file, _, ok := goruntime.Caller(0); ok {
		runtimeDir := filepath.Dir(file)
		candidates = append(candidates,
			filepath.Clean(filepath.Join(runtimeDir, "..", "..", "plugins", "video", "tools", "video.py")),
			filepath.Clean(filepath.Join(runtimeDir, "..", "..", "..", "plugins", "video", "tools", "video.py")),
		)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "plugins", "video", "tools", "video.py"),
			filepath.Join(exeDir, "..", "plugins", "video", "tools", "video.py"),
			filepath.Join(exeDir, "..", "..", "plugins", "video", "tools", "video.py"),
		)
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".tastecode", "plugins", "bundled", "video", "tools", "video.py"),
			filepath.Join(home, ".codex", "plugins", "bundled", "video", "tools", "video.py"),
		)
	}
	if configHome := strings.TrimSpace(os.Getenv("TASTECODE_CONFIG_HOME")); configHome != "" {
		candidates = append(candidates, filepath.Join(configHome, "plugins", "bundled", "video", "tools", "video.py"))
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
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		root := filepath.Clean(filepath.Join(filepath.Dir(candidate), ".."))
		return candidate, root, nil
	}
	return "", "", fmt.Errorf("bundled video tool not found; expected go/plugins/video/tools/video.py or installed bundled video plugin")
}

// pathAncestors implements the path ancestors operation.
func pathAncestors(path string) []string {
	path = filepath.Clean(path)
	var out []string
	for path != "" {
		out = append(out, path)
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	return out
}

// truncateForError implements the truncate for error operation.
func truncateForError(value string, max int) string {
	value = strings.TrimSpace(value)
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max] + "..."
}
