// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	ServerName    = "voice-mcp"
	ServerCommand = "./bin/tastecode-voice-mcp"
)

var MCPToolNames = []string{"voice_list", "voice_search", "voice_load", "voice_plan", "voice_status"}

func NewServer(root, version string) *server.MCPServer {
	if version == "" {
		version = "0.1.0"
	}
	if root == "" {
		root = discoverRoot("voice")
	}
	store := NewStore(root)
	s := server.NewMCPServer(ServerName, version, server.WithToolCapabilities(false), server.WithRecovery())
	s.AddTool(mcp.NewTool("voice_status", mcp.WithDescription("Inspect bundled Voice workflow assets.")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		res, err := Handle(map[string]any{"action": "status"}, root)
		if err != nil {
			return nil, err
		}
		return result(res)
	})
	s.AddTool(mcp.NewTool("voice_list", mcp.WithDescription("List bundled Voice assets."), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		assets, err := store.List(req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"assets": assets, "count": len(assets)})
	})
	s.AddTool(mcp.NewTool("voice_search", mcp.WithDescription("Search bundled Voice assets."), mcp.WithString("query", mcp.Required()), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		matches, err := store.Search(req.GetString("query", ""), req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"matches": matches, "count": len(matches)})
	})
	s.AddTool(mcp.NewTool("voice_load", mcp.WithDescription("Load a bundled Voice asset."), mcp.WithString("name", mcp.Required())), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		asset, err := store.Load(req.GetString("name", ""))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"asset": asset})
	})
	s.AddTool(mcp.NewTool("voice_plan", mcp.WithDescription("Compose a local voice workflow plan from bundled guidance."), mcp.WithString("objective"), mcp.WithString("args"), mcp.WithString("input_path"), mcp.WithString("output_path"), mcp.WithString("engine")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		res, err := Handle(map[string]any{
			"action":      "plan",
			"objective":   req.GetString("objective", req.GetString("args", "")),
			"input_path":  req.GetString("input_path", ""),
			"output_path": req.GetString("output_path", ""),
			"engine":      req.GetString("engine", ""),
		}, root)
		if err != nil {
			return nil, err
		}
		return result(res)
	})
	return s
}

type Store struct{ root string }

func NewStore(root string) Store { return Store{root: root} }

type Asset struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Path    string `json:"path"`
	Content string `json:"content,omitempty"`
}

func (s Store) List(max int) ([]Asset, error) {
	base := filepath.Join(s.root, "assets")
	var out []Asset
	filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		rel, _ := filepath.Rel(base, path)
		parts := strings.Split(rel, string(os.PathSeparator))
		typ := "reference"
		if len(parts) > 1 {
			typ = parts[0]
		}
		out = append(out, Asset{Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Type: typ, Path: path})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Type+out[i].Name < out[j].Type+out[j].Name })
	if max <= 0 {
		max = 20
	}
	if len(out) > max {
		out = out[:max]
	}
	return out, nil
}
func (s Store) Search(query string, max int) ([]Asset, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	all, _ := s.List(1000)
	var matches []Asset
	for _, a := range all {
		b, _ := os.ReadFile(a.Path)
		if strings.Contains(strings.ToLower(a.Name+"\n"+string(b)), query) {
			matches = append(matches, a)
		}
	}
	if max <= 0 {
		max = 20
	}
	if len(matches) > max {
		matches = matches[:max]
	}
	return matches, nil
}
func (s Store) Load(name string) (Asset, error) {
	all, _ := s.List(1000)
	for _, a := range all {
		if a.Name == name {
			b, err := os.ReadFile(a.Path)
			if err != nil {
				return Asset{}, err
			}
			a.Content = string(b)
			return a, nil
		}
	}
	return Asset{}, os.ErrNotExist
}

func Handle(input map[string]any, root string) (map[string]any, error) {
	if root == "" {
		root = discoverRoot("voice")
	}
	in := copyInput(input)
	action := strings.ToLower(firstText(in["action"], "status"))
	aliases := map[string]string{
		"new":           "plan",
		"transcribe":    "stt",
		"voice_clone":   "clone",
		"dubbing":       "dub",
		"download":      "youtube",
		"separate":      "isolate",
		"extract":       "extract_audio",
		"extract-audio": "extract_audio",
	}
	if mapped := aliases[action]; mapped != "" {
		action = mapped
	}
	store := NewStore(root)
	switch action {
	case "list":
		assets, err := store.List(maxResults(in, 20))
		if err != nil {
			return nil, err
		}
		return map[string]any{"action": "list", "assets": assets, "count": len(assets)}, nil
	case "load":
		name := firstText(in["name"], in["args"])
		if name == "" {
			return nil, fmt.Errorf("name is required for load")
		}
		asset, err := store.Load(cleanName(name))
		if err != nil {
			return nil, err
		}
		return map[string]any{"action": "load", "asset": asset}, nil
	case "search":
		query := firstText(in["query"], in["args"], in["objective"])
		if query == "" {
			return nil, fmt.Errorf("query is required for search")
		}
		matches, err := store.Search(query, maxResults(in, 20))
		if err != nil {
			return nil, err
		}
		return map[string]any{"action": "search", "query": query, "matches": matches, "count": len(matches)}, nil
	case "run":
		name := cleanName(firstText(in["name"], in["args"], "batch-pipeline"))
		asset, err := store.Load(name)
		if err != nil {
			return nil, err
		}
		return map[string]any{"action": "run", "name": name, "workflow": asset, "instructions": "Apply the bundled Voice workflow guidance to the current task."}, nil
	case "status", "doctor":
		return statusPayload(in, root), nil
	case "scaffold":
		paths := planningPaths(in)
		for _, path := range []string{paths.voiceDir, paths.sessionsDir, paths.outputsDir, filepath.Join(paths.voiceDir, "cache")} {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return nil, err
			}
		}
		return map[string]any{"action": "scaffold", "planning_dir": paths.voiceDir, "created": true}, nil
	case "build":
		return buildPayload(in)
	case "plan":
		objective := firstText(in["objective"], in["prompt"], in["args"], "Voice workflow")
		workflow := cleanName(firstText(in["name"], in["workflow"], "batch-pipeline"))
		session, err := writeSessionFiles(in, workflow, objective)
		if err != nil {
			return nil, err
		}
		return map[string]any{"action": "plan", "objective": objective, "workflow": workflow, "session": session}, nil
	case "stt":
		return sttPayload(in)
	case "translate":
		return dryPlanPayload(in, "translate-subtitles", "Translate text or subtitle artifacts", map[string]any{
			"source_language": firstText(in["source_language"], in["language"], "auto"),
			"target_language": firstText(in["target_language"], "en"),
			"translator":      firstText(in["translator"], in["engine"], "deep-translator"),
		})
	case "tts":
		text := firstText(in["text"], in["target_text"])
		if text == "" && firstText(in["text_path"]) == "" {
			return nil, fmt.Errorf("text or text_path is required for tts")
		}
		return dryPlanPayload(in, "tts", "Generate text-to-speech audio", map[string]any{
			"engine": firstText(in["engine"], in["tts_engine"], "edge-tts"),
			"voice":  firstText(in["voice"], "en-US-AriaNeural"),
		})
	case "youtube":
		url := firstText(in["url"], in["source_url"], in["video_url"])
		if url == "" {
			return nil, fmt.Errorf("url, source_url, or video_url is required")
		}
		return dryPlanPayload(in, "youtube-audio", "Download or extract media from a URL", map[string]any{"url": url})
	case "clone":
		if !boolValue(in["consent_confirmed"]) {
			return nil, fmt.Errorf("consent_confirmed=true is required for voice cloning planning")
		}
		extra := map[string]any{
			"engine":                  firstText(in["engine"], in["tts_engine"], "f5-tts"),
			"reference_text_provided": firstText(in["reference_text"]) != "",
			"target_text_provided":    firstText(in["target_text"], in["text"]) != "",
			"safety":                  "Execution is planning-only unless a vetted local cloning adapter is added and consent remains confirmed.",
		}
		if firstText(in["reference_audio"]) != "" {
			path, err := resolveExistingInput(in, "reference_audio")
			if err != nil {
				return nil, err
			}
			extra["reference_audio"] = path
		}
		return dryPlanPayload(in, "voice-clone", "Plan consent-gated zero-shot voice cloning", extra)
	case "dub":
		extra := map[string]any{
			"source_language": firstText(in["source_language"], in["language"], "auto"),
			"target_language": firstText(in["target_language"], "en"),
			"stt_engine":      firstText(in["stt_engine"], "faster-whisper"),
			"tts_engine":      firstText(in["tts_engine"], in["engine"], "edge-tts"),
		}
		if firstText(in["input_path"]) != "" {
			path, err := resolveExistingInput(in, "input_path")
			if err != nil {
				return nil, err
			}
			extra["input_path"] = path
		}
		return dryPlanPayload(in, "dub-video", "Create translated/dubbed media pipeline", extra)
	case "extract_audio":
		source, err := resolveExistingInput(in, "input_path")
		if err != nil {
			return nil, err
		}
		format := strings.ToLower(firstText(in["format"], "wav"))
		if format != "wav" && format != "mp3" && format != "m4a" {
			return nil, fmt.Errorf("format for extract_audio must be wav, mp3, or m4a")
		}
		return dryPlanPayload(in, "extract-audio", "Extract audio from media with ffmpeg", map[string]any{"input_path": source, "format": format})
	case "isolate":
		source, err := resolveExistingInput(in, "input_path")
		if err != nil {
			return nil, err
		}
		return dryPlanPayload(in, "isolate-vocals", "Separate vocals/accompaniment stems", map[string]any{"input_path": source})
	case "batch":
		return dryPlanPayload(in, "batch-pipeline", firstText(in["objective"], "Run batch voice production"), nil)
	default:
		return nil, fmt.Errorf("unknown action: %s", action)
	}
}

type paths struct {
	workspace   string
	planningDir string
	voiceDir    string
	sessionsDir string
	outputsDir  string
}

func statusPayload(input map[string]any, root string) map[string]any {
	p := planningPaths(input)
	assets, _ := NewStore(root).List(1000)
	return map[string]any{
		"action":       strings.ToLower(firstText(input["action"], "status")),
		"state":        "ready",
		"plugin_root":  root,
		"workspace":    p.workspace,
		"planning_dir": p.voiceDir,
		"asset_count":  len(assets),
		"dependencies": dependencyStatus(),
		"mcp_server":   ServerName,
		"mcp_tools":    MCPToolNames,
	}
}

func buildPayload(input map[string]any) (map[string]any, error) {
	profile := strings.ToLower(firstText(input["profile"], input["name"], input["args"], "full"))
	profiles := map[string][]string{
		"core":      {"edge-tts", "deep-translator", "yt-dlp"},
		"stt":       {"faster-whisper", "openai-whisper", "whisper-timestamped"},
		"isolation": {"demucs"},
		"clone":     {"torch"},
		"full":      {"edge-tts", "deep-translator", "yt-dlp", "faster-whisper", "openai-whisper", "whisper-timestamped", "demucs", "torch"},
	}
	deps, ok := profiles[profile]
	if !ok {
		return nil, fmt.Errorf("unknown build profile: %s", profile)
	}
	p := planningPaths(input)
	buildDir := filepath.Join(p.voiceDir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return nil, err
	}
	dependencyList := strings.Join(deps, "\n")
	if dependencyList != "" {
		dependencyList += "\n"
	}
	files := map[string]string{
		"voice-dependencies.txt": dependencyList,
		"install_voice_runtime.sh": strings.Join([]string{
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			"cd \"$(dirname \"$0\")\"",
			"echo 'Review voice-dependencies.txt and install the selected local audio engines for your platform.'",
			"echo 'The bundled Voice plugin now provides planning and MCP surfaces in Go; heavyweight audio runtimes are external.'",
		}, "\n") + "\n",
		"README.md": "# Voice Production Build\n\nGenerated by the Go Voice plugin. Review dependencies and model licenses before running heavyweight local audio jobs.\n",
	}
	written := make([]string, 0, len(files)+1)
	for name, content := range files {
		path := filepath.Join(buildDir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return nil, err
		}
		if strings.HasSuffix(name, ".sh") {
			_ = os.Chmod(path, 0o755)
		}
		written = append(written, name)
	}
	sort.Strings(written)
	manifest := map[string]any{
		"created":               utcNow(),
		"profile":               profile,
		"build_dir":             buildDir,
		"optional_dependencies": deps,
		"dependency_status":     dependencyStatus(),
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(buildDir, "BUILD_MANIFEST.json"), data, 0o644); err != nil {
		return nil, err
	}
	written = append(written, "BUILD_MANIFEST.json")
	return map[string]any{"action": "build", "profile": profile, "mode": "scaffolded", "build_dir": buildDir, "files": written, "dependencies": dependencyStatus()}, nil
}

func sttPayload(input map[string]any) (map[string]any, error) {
	source, err := resolveExistingInput(input, "input_path")
	if err != nil {
		return nil, err
	}
	format := strings.TrimPrefix(strings.ToLower(firstText(input["format"], "srt")), ".")
	if format != "txt" && format != "json" && format != "srt" && format != "vtt" {
		return nil, fmt.Errorf("format for stt/transcribe must be one of: txt, json, srt, vtt")
	}
	return dryPlanPayload(input, "speech-to-text", "Transcribe local audio/video to text/subtitles", map[string]any{
		"input_path":   source,
		"format":       format,
		"engine":       firstText(input["engine"], input["stt_engine"], "faster-whisper"),
		"language":     firstText(input["language"], input["source_language"], "auto"),
		"model_size":   firstText(input["model_size"], "base"),
		"dependencies": dependencyStatus(),
	})
}

func dryPlanPayload(input map[string]any, workflow, objective string, extra map[string]any) (map[string]any, error) {
	session, err := writeSessionFiles(input, workflow, objective)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"action": workflow, "mode": "planned", "session": session, "dependencies": dependencyStatus()}
	for key, value := range extra {
		payload[key] = value
	}
	return payload, nil
}

func writeSessionFiles(input map[string]any, workflow, objective string) (map[string]any, error) {
	p := planningPaths(input)
	sessionID := safeSlug(firstText(input["session"]))
	if sessionID == "" {
		sessionID = time.Now().UTC().Format("20060102T150405Z") + "-" + safeSlug(objective)
	}
	sessionDir := filepath.Join(p.sessionsDir, sessionID)
	for _, dir := range []string{sessionDir, filepath.Join(sessionDir, "artifacts"), filepath.Join(sessionDir, "audio"), filepath.Join(sessionDir, "media"), filepath.Join(sessionDir, "subtitles")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	now := utcNow()
	inputs := copyInput(input)
	inputs["objective"] = objective
	inputs["workflow"] = workflow
	data, _ := json.MarshalIndent(inputs, "", "  ")
	if err := os.WriteFile(filepath.Join(sessionDir, "INPUTS.json"), data, 0o644); err != nil {
		return nil, err
	}
	plan := fmt.Sprintf("# Voice Workflow Plan: %s\n\n- Created: %s\n- Workflow: `%s`\n- Workspace: `%s`\n\n## Goal\n\n%s\n", objective, now, workflow, p.workspace, objective)
	if err := os.WriteFile(filepath.Join(sessionDir, "PLAN.md"), []byte(plan), 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(sessionDir, "STATUS.md"), []byte("# Status\n\nCreated: "+now+"\nState: planned\n"), 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(sessionDir, "OUTPUTS.json"), []byte("{\n  \"artifacts\": []\n}\n"), 0o644); err != nil {
		return nil, err
	}
	return map[string]any{"id": sessionID, "path": sessionDir, "plan": filepath.Join(sessionDir, "PLAN.md")}, nil
}

func planningPaths(input map[string]any) paths {
	workspace := firstText(input["workspace"], input["cwd"], os.Getenv("TASTECODE_WORKSPACE"), os.Getenv("TASTECODE_CWD"))
	if workspace == "" {
		workspace, _ = os.Getwd()
	}
	workspace, _ = filepath.Abs(workspace)
	workspace = filepath.Clean(workspace)
	if resolved, err := filepath.EvalSymlinks(workspace); err == nil {
		workspace = resolved
	}
	planning := firstText(input["planning_dir"], ".planning")
	if !filepath.IsAbs(planning) {
		planning = filepath.Join(workspace, planning)
	}
	planning = filepath.Clean(planning)
	voiceDir := filepath.Join(planning, "voice")
	return paths{
		workspace:   workspace,
		planningDir: planning,
		voiceDir:    voiceDir,
		sessionsDir: filepath.Join(voiceDir, "sessions"),
		outputsDir:  filepath.Join(voiceDir, "outputs"),
	}
}

func resolveExistingInput(input map[string]any, key string) (string, error) {
	raw := firstText(input[key])
	if raw == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	p := planningPaths(input)
	path := raw
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.workspace, path)
	}
	path = filepath.Clean(path)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("%s does not exist: %s", key, path)
	}
	return path, nil
}

func dependencyStatus() map[string]any {
	commands := map[string][]string{
		"ffmpeg": {"ffmpeg", "-version"},
		"yt-dlp": {"yt-dlp", "--version"},
		"espeak": {"espeak", "--version"},
		"say":    {"say", "--version"},
	}
	out := map[string]any{}
	for name, command := range commands {
		path, err := exec.LookPath(command[0])
		out[name] = map[string]any{"available": err == nil, "path": path}
	}
	return out
}

func copyInput(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func firstText(values ...any) string {
	for _, value := range values {
		text := strings.TrimSpace(fmt.Sprint(value))
		if text != "" && text != "<nil>" {
			return text
		}
	}
	return ""
}

func boolValue(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes", "y", "on":
			return true
		}
	}
	return false
}

func maxResults(input map[string]any, fallback int) int {
	switch value := input["max_results"].(type) {
	case float64:
		if value > 0 {
			return int(value)
		}
	case int:
		if value > 0 {
			return value
		}
	}
	return fallback
}

func cleanName(name string) string {
	name = strings.TrimSpace(strings.TrimSuffix(name, ".md"))
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.Contains(name, "/") || name == "" || name == "." || name == ".." {
		return "batch-pipeline"
	}
	return name
}

func safeSlug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func utcNow() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func discoverRoot(plugin string) string {
	wd, _ := os.Getwd()
	for _, c := range []string{wd, filepath.Join(wd, "plugins", plugin), filepath.Join(wd, "go", "plugins", plugin)} {
		if st, err := os.Stat(filepath.Join(c, "plugin.json")); err == nil && !st.IsDir() {
			return c
		}
	}
	return wd
}
func result(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return mcp.NewToolResultText(string(b)), nil
}
