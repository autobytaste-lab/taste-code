// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sort"
	"strings"
)

// renderSmallImagePreview implements the render small image preview operation.
func renderSmallImagePreview(path string, maxWidth, maxHeight int) []string {
	if maxWidth <= 0 {
		maxWidth = 32
	}
	if maxHeight <= 0 {
		maxHeight = 10
	}
	file, err := os.Open(strings.TrimSpace(path))
	if err != nil {
		return nil
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	outW := maxWidth
	if w < outW {
		outW = w
	}
	outH := max(1, (outW*h)/(w*2))
	if outH > maxHeight {
		outH = maxHeight
		outW = max(1, (outH*w*2)/h)
		if outW > maxWidth {
			outW = maxWidth
		}
	}
	if outW <= 0 || outH <= 0 {
		return nil
	}
	const ramp = " .:-=+*#%@"
	lines := make([]string, 0, outH+1)
	lines = append(lines, fmt.Sprintf("image preview (%dx%d):", w, h))
	for y := 0; y < outH; y++ {
		var line strings.Builder
		for x := 0; x < outW; x++ {
			sx := b.Min.X + (x*w)/outW
			sy := b.Min.Y + (y*h)/outH
			r, g, bl, _ := img.At(sx, sy).RGBA()
			luma := (299*int(r>>8) + 587*int(g>>8) + 114*int(bl>>8)) / 1000
			idx := (luma * (len(ramp) - 1)) / 255
			line.WriteByte(ramp[idx])
		}
		lines = append(lines, line.String())
	}
	return lines
}

// parseJSONMap implements the parse json map operation.
func parseJSONMap(content string) (map[string]interface{}, bool) {
	trimmed := strings.TrimSpace(content)
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
		return parsed, true
	}
	if err := json.Unmarshal([]byte(escapeLiteralJSONControlCharsInStrings(trimmed)), &parsed); err != nil {
		return nil, false
	}
	return parsed, true
}

func escapeLiteralJSONControlCharsInStrings(content string) string {
	var out strings.Builder
	out.Grow(len(content))
	inString := false
	escaped := false
	for _, r := range content {
		if escaped {
			out.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && inString {
			out.WriteRune(r)
			escaped = true
			continue
		}
		if r == '"' {
			inString = !inString
			out.WriteRune(r)
			continue
		}
		if inString {
			switch r {
			case '\n':
				out.WriteString(`\n`)
				continue
			case '\r':
				out.WriteString(`\r`)
				continue
			case '\t':
				out.WriteString(`\t`)
				continue
			}
		}
		out.WriteRune(r)
	}
	return out.String()
}

// askUserQuestionAnswer implements the ask user question answer operation.
func askUserQuestionAnswer(content string) string {
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(stringField(parsed, "answer"))
}

// videoToolHeaderDetail implements the video tool header detail operation.
func videoToolHeaderDetail(input, output map[string]interface{}, running bool) string {
	action := firstToolHeaderString(output, input, "action")
	if action == "" && running {
		action = "processing"
	}
	if status := firstToolHeaderString(output, input, "status"); status != "" && status != "complete" && status != "ready" {
		action = strings.TrimSpace(action + " " + status)
	}
	if outputPath := firstToolHeaderString(output, input, "output_path", "output"); outputPath != "" {
		return strings.TrimSpace(defaultString(action, "output") + " " + compactToolHeaderPath(outputPath))
	}
	if session := firstToolHeaderString(output, input, "session"); session != "" {
		return strings.TrimSpace(defaultString(action, "session") + " " + shortenMiddle(session, 36))
	}
	if objective := firstToolHeaderString(output, input, "objective", "prompt", "topic", "args"); objective != "" {
		return strings.TrimSpace(defaultString(action, "plan") + " " + shortenMiddle(objective, 48))
	}
	return action
}

// formatVideoToolRunning implements the format video tool running operation.
func formatVideoToolRunning(input string, frame int) []string {
	parsed, _ := parseJSONMap(input)
	action := firstStringField(parsed, "action", "mode")
	if action == "" {
		action = "video"
	}
	lines := []string{"preparing without interrupting the current turn"}
	if target := firstStringField(parsed, "input_path", "url", "source_url", "video_url", "product_url", "objective", "prompt", "topic"); target != "" {
		lines = append(lines, "target: "+shortenMiddle(target, 96))
	}
	lines = append(lines, "stage: "+strings.ReplaceAll(action, "_", " "))
	return lines
}

// formatVideoToolOutput implements the format video tool output operation.
func formatVideoToolOutput(parsed map[string]interface{}, showFull bool) []string {
	if !boolField(parsed, "ok") && firstStringField(parsed, "error") != "" {
		return []string{"error: " + firstStringField(parsed, "error")}
	}
	action := firstStringField(parsed, "action")
	status := firstStringField(parsed, "status")
	if action == "" && status == "" {
		return nil
	}
	lines := []string{strings.TrimSpace("video " + defaultString(action, "result") + " " + status)}
	if output := firstStringField(parsed, "output_path"); output != "" {
		lines = append(lines, "output: "+output)
	}
	if report := firstStringField(parsed, "report"); report != "" {
		lines = append(lines, "report: "+report)
	}
	if session := firstStringField(parsed, "session"); session != "" {
		lines = append(lines, "session: "+session)
	}
	if objective := firstStringField(parsed, "objective"); objective != "" && (action == "plan" || action == "status") {
		lines = append(lines, "objective: "+objective)
	}
	if width, height := intField(parsed, "target_width"), intField(parsed, "target_height"); width > 0 && height > 0 {
		lines = append(lines, fmt.Sprintf("target: %dx%d", width, height))
	}
	if action == "demo" && showFull {
		lines = append(lines, "demo assets:")
		if subtitle := firstStringField(parsed, "subtitle_path"); subtitle != "" {
			lines = append(lines, "  captions: "+subtitle)
		}
		if narration := firstStringField(parsed, "narration_path"); narration != "" {
			lines = append(lines, "  narration: "+narration)
		}
		lines = append(lines, fmt.Sprintf("  subtitles: burned=%t muxed=%t", boolField(parsed, "subtitles_burned"), boolField(parsed, "subtitle_track_muxed")))
		lines = append(lines, fmt.Sprintf("  audio: generated=%t muxed=%t", boolField(parsed, "audio_generated"), boolField(parsed, "audio_muxed")))
	}
	if method := firstStringField(parsed, "method"); method != "" {
		lines = append(lines, "method: "+strings.ReplaceAll(method, "_", " "))
	}
	if frames := intField(parsed, "frames_processed"); frames > 0 {
		detections := intField(parsed, "detections")
		lines = append(lines, fmt.Sprintf("tracking: %d frames  ·  %d detections", frames, detections))
	}
	if action == "demo" && showFull {
		focus := firstStringField(parsed, "focus_mode")
		zoomMode := firstStringField(parsed, "zoom_mode")
		fitMode := firstStringField(parsed, "fit_mode")
		if focus != "" || zoomMode != "" || fitMode != "" {
			lines = append(lines, "smooth reframe:")
			if focus != "" {
				lines = append(lines, "  focus: "+focus)
			}
			if zoomMode != "" || fitMode != "" {
				lines = append(lines, "  framing: zoom="+defaultString(zoomMode, "auto")+" fit="+defaultString(fitMode, "auto"))
			}
		}
		if tracking := mapField(parsed, "tracking"); len(tracking) > 0 {
			parts := []string{}
			for _, key := range []string{"subject_hits", "cursor_hits", "window_hits", "motion_hits"} {
				if value, ok := tracking[key]; ok {
					parts = append(parts, fmt.Sprintf("%s=%v", strings.TrimSuffix(key, "_hits"), value))
				}
			}
			if len(parts) > 0 {
				lines = append(lines, "  tracking: "+strings.Join(parts, "  ·  "))
			}
		}
		if zoom := mapField(parsed, "zoom"); len(zoom) > 0 {
			parts := []string{}
			for _, key := range []string{"min_zoom", "max_zoom", "avg_zoom"} {
				if value, ok := zoom[key]; ok {
					parts = append(parts, fmt.Sprintf("%s=%v", strings.TrimSuffix(key, "_zoom"), value))
				}
			}
			if len(parts) > 0 {
				lines = append(lines, "  zoom: "+strings.Join(parts, "  ·  "))
			}
		}
	}
	if script := strings.TrimSpace(firstStringField(parsed, "script")); script != "" {
		lines = append(lines, "script: "+shortenMiddle(script, 120))
	}
	warnings := stringArrayField(parsed, "warnings")
	if len(warnings) > 0 {
		lines = append(lines, fmt.Sprintf("warnings: %d", len(warnings)))
		if showFull {
			for _, warning := range warnings {
				lines = append(lines, "- "+warning)
			}
		}
	}
	if !showFull {
		if len(arrayField(parsed, "pipeline")) > 0 {
			lines = append(lines, fmt.Sprintf("pipeline: %d steps", len(arrayField(parsed, "pipeline"))))
		}
		return lines
	}
	for _, key := range []string{"subtitle_path", "narration_path", "video_dir", "planning_dir"} {
		if action == "demo" && (key == "subtitle_path" || key == "narration_path") {
			continue
		}
		if value := firstStringField(parsed, key); value != "" {
			lines = append(lines, strings.ReplaceAll(key, "_", " ")+": "+value)
		}
	}
	return lines
}

// formatTodoToolOutput implements the format todo tool output operation.
func formatTodoToolOutput(parsed map[string]interface{}) []string {
	todos := arrayField(parsed, "newTodos", "new_todos", "todos")
	oldTodos := arrayField(parsed, "oldTodos", "old_todos")
	if todos == nil {
		return nil
	}
	done, inProgress, pending := 0, 0, 0
	for _, todo := range todos {
		item, _ := todo.(map[string]interface{})
		switch stringField(item, "status") {
		case "completed":
			done++
		case "in_progress":
			inProgress++
		default:
			pending++
		}
	}
	lines := []string{fmt.Sprintf("todos updated  %d tasks  ○ %d  ◆ %d  ✓ %d", len(todos), pending, inProgress, done)}
	if len(oldTodos) > 0 {
		lines = append(lines, fmt.Sprintf("previous saved state: %d tasks", len(oldTodos)))
	}
	for _, todo := range todos {
		item, _ := todo.(map[string]interface{})
		content := defaultString(stringField(item, "content"), "?")
		icon := "○"
		switch stringField(item, "status") {
		case "completed":
			icon = "✓"
		case "in_progress":
			icon = "◆"
		}
		if active := strings.TrimSpace(stringField(item, "activeForm")); active != "" && icon == "◆" {
			lines = append(lines, icon+" "+content+"  ("+active+")")
			continue
		}
		lines = append(lines, icon+" "+content)
	}
	if boolField(parsed, "verificationNudgeNeeded", "verification_nudge_needed") {
		lines = append(lines, "tip: verification needed before final handoff")
	}
	return lines
}

// formatAskUserQuestionPrompt implements the format ask user question prompt operation.
func formatAskUserQuestionPrompt(input string) []string {
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(input)), &parsed); err != nil {
		if strings.TrimSpace(input) == "" {
			return nil
		}
		return []string{"? " + fitLine(strings.TrimSpace(input), 120)}
	}
	question := strings.TrimSpace(stringField(parsed, "question"))
	if question == "" {
		return nil
	}
	lines := []string{"? " + question}
	for i, option := range arrayField(parsed, "options") {
		label := strings.TrimSpace(fmt.Sprint(option))
		if label == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, label))
	}
	return lines
}

// formatAskUserQuestionResult implements the format ask user question result operation.
func formatAskUserQuestionResult(parsed map[string]interface{}, input string) []string {
	lines := formatAskUserQuestionPrompt(input)
	answer := strings.TrimSpace(stringField(parsed, "answer"))
	status := strings.TrimSpace(stringField(parsed, "status"))
	if answer != "" {
		lines = append(lines, "answer: "+answer)
	} else if status != "" {
		lines = append(lines, "status: "+status)
	}
	if len(lines) == 0 {
		return nil
	}
	return lines
}

// formatBashRunningToolLines implements the format bash running tool lines operation.
func formatBashRunningToolLines(input string) []string {
	lines := make([]string, 0, 2)
	if command := bashCommandForDisplay(nil, input); command != "" {
		lines = append(lines, "$ "+command)
	}
	lines = append(lines, "running")
	return lines
}

// formatBashToolOutput implements the format bash tool output operation.
func formatBashToolOutput(parsed map[string]interface{}, input string, showFull bool) []string {
	view := bashToolOutputView(parsed, input)
	var lines []string
	if view.Command != "" {
		lines = append(lines, "$ "+view.Command)
	}
	if summary := bashSummaryLine(view); summary != "" {
		lines = append(lines, summary)
	}
	if view.RawOutputPath != "" {
		lines = append(lines, "output saved "+view.RawOutputPath)
	}
	if view.PersistedOutputPath != "" && view.PersistedOutputPath != view.RawOutputPath {
		lines = append(lines, "output saved "+view.PersistedOutputPath)
	}
	return lines
}

type bashOutputView struct {
	Command             string
	Status              string
	OK                  bool
	Duration            string
	StdoutLines         []string
	StderrLines         []string
	NoOutputExpected    bool
	BackgroundTaskID    string
	RawOutputPath       string
	PersistedOutputPath string
	SandboxDisabled     bool
	AutoInstall         string
}

// bashToolOutputView implements the bash tool output view operation.
func bashToolOutputView(parsed map[string]interface{}, input string) bashOutputView {
	status, ok := bashExitStatus(parsed)
	return bashOutputView{
		Command:             bashCommandForDisplay(parsed, input),
		Status:              status,
		OK:                  ok,
		Duration:            bashDurationText(parsed),
		StdoutLines:         bashOutputLines(stringField(parsed, "stdout")),
		StderrLines:         bashOutputLines(stringField(parsed, "stderr")),
		NoOutputExpected:    boolField(parsed, "noOutputExpected", "no_output_expected"),
		BackgroundTaskID:    firstStringField(parsed, "backgroundTaskId", "background_task_id"),
		RawOutputPath:       firstStringField(parsed, "rawOutputPath", "raw_output_path"),
		PersistedOutputPath: firstStringField(parsed, "persistedOutputPath", "persisted_output_path"),
		SandboxDisabled:     boolField(parsed, "dangerouslyDisableSandbox", "dangerously_disable_sandbox"),
		AutoInstall:         bashAutoInstallSummary(parsed),
	}
}

// bashSummaryLine implements the bash summary line operation.
func bashSummaryLine(view bashOutputView) string {
	var parts []string
	if view.BackgroundTaskID != "" {
		parts = append(parts, "background pid "+view.BackgroundTaskID)
	} else if view.Status != "" {
		parts = append(parts, view.Status)
	}
	if view.Duration != "" {
		parts = append(parts, view.Duration)
	}
	if view.AutoInstall != "" {
		parts = append(parts, view.AutoInstall)
	}
	if view.SandboxDisabled {
		parts = append(parts, "sandbox disabled")
	}
	stdoutCount := len(view.StdoutLines)
	stderrCount := len(view.StderrLines)
	if stdoutCount > 0 {
		parts = append(parts, pluralCount("stdout", stdoutCount, "line"))
	}
	if stderrCount > 0 {
		parts = append(parts, pluralCount("stderr", stderrCount, "line"))
	}
	if stdoutCount == 0 && stderrCount == 0 && view.NoOutputExpected {
		parts = append(parts, "no output")
	}
	return strings.Join(parts, " · ")
}

// bashAutoInstallSummary implements the bash auto install summary operation.
func bashAutoInstallSummary(parsed map[string]interface{}) string {
	install := mapField(parsed, "autoInstall", "auto_install")
	if len(install) == 0 {
		return ""
	}
	missing := strings.TrimSpace(firstStringField(install, "missingCommand", "missing_command"))
	pkg := strings.TrimSpace(stringField(install, "package"))
	manager := strings.TrimSpace(stringField(install, "manager"))
	target := missing
	if target == "" {
		target = pkg
	}
	if target == "" {
		target = "tool"
	}
	if boolField(install, "succeeded") {
		if manager != "" {
			return "installed " + target + " with " + manager
		}
		return "installed " + target
	}
	if reason := strings.TrimSpace(firstStringField(install, "skippedReason", "skipped_reason")); reason != "" {
		return "install skipped " + target + ": " + bashPreviewLine(reason, 80)
	}
	if err := strings.TrimSpace(stringField(install, "error")); err != "" {
		return "install failed " + target + ": " + bashPreviewLine(err, 80)
	}
	if boolField(install, "attempted") {
		return "install attempted " + target
	}
	return ""
}

// bashPreviewLine implements the bash preview line operation.
func bashPreviewLine(value string, limit int) string {
	text := strings.Join(strings.Fields(value), " ")
	if limit <= 0 || len(text) <= limit {
		return text
	}
	return strings.TrimSpace(text[:limit]) + "..."
}

// bashStatusMeta implements the bash status meta operation.
func bashStatusMeta(parsed map[string]interface{}) string {
	if bg := firstStringField(parsed, "backgroundTaskId", "background_task_id"); bg != "" {
		return "background " + bg
	}
	status, _ := bashExitStatus(parsed)
	return status
}

// bashExitStatus implements the bash exit status operation.
func bashExitStatus(parsed map[string]interface{}) (string, bool) {
	if parsed == nil {
		return "", true
	}
	if boolField(parsed, "interrupted") {
		reason := strings.TrimSpace(firstStringField(parsed, "returnCodeInterpretation", "return_code_interpretation"))
		switch reason {
		case "idle_timeout":
			return "idle timeout", false
		case "timeout":
			return "timeout", false
		case "":
			return "interrupted", false
		default:
			return "interrupted · " + strings.ReplaceAll(reason, "_", " "), false
		}
	}
	if _, ok := parsed["exitCode"]; ok {
		code := intField(parsed, "exitCode", "exit_code")
		return fmt.Sprintf("exit %d", code), code == 0
	}
	if _, ok := parsed["exit_code"]; ok {
		code := intField(parsed, "exitCode", "exit_code")
		return fmt.Sprintf("exit %d", code), code == 0
	}
	reason := strings.TrimSpace(firstStringField(parsed, "returnCodeInterpretation", "return_code_interpretation"))
	if strings.HasPrefix(reason, "exit_code:") {
		code := strings.TrimSpace(strings.TrimPrefix(reason, "exit_code:"))
		return "exit " + code, code == "0"
	}
	switch reason {
	case "idle_timeout":
		return "idle timeout", false
	case "timeout":
		return "timeout", false
	case "":
		return "exit 0", true
	default:
		return strings.ReplaceAll(reason, "_", " "), false
	}
}

// bashDurationText implements the bash duration text operation.
func bashDurationText(parsed map[string]interface{}) string {
	durationMs := intField(parsed, "durationMs", "duration_ms")
	if durationMs <= 0 {
		return ""
	}
	if durationMs < 1000 {
		return fmt.Sprintf("%dms", durationMs)
	}
	return fmt.Sprintf("%.1fs", float64(durationMs)/1000)
}

// bashOutputLines implements the bash output lines operation.
func bashOutputLines(output string) []string {
	output = strings.TrimRight(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	if strings.TrimSpace(output) == "" {
		return nil
	}
	return strings.Split(output, "\n")
}

// bashCompactOutputPreview implements the bash compact output preview operation.
func bashCompactOutputPreview(stdoutLines, stderrLines []string, limit int) ([]string, int) {
	if limit <= 0 {
		limit = 1
	}
	lines := make([]string, 0, limit+2)
	hidden := 0
	add := func(label string, source []string) {
		if len(source) == 0 {
			return
		}
		if len(lines) >= limit {
			hidden += len(source)
			return
		}
		lines = append(lines, label)
		remaining := max(0, limit-len(lines))
		if remaining == 0 {
			hidden += len(source)
			return
		}
		take := min(len(source), remaining)
		lines = append(lines, source[:take]...)
		hidden += len(source) - take
	}
	add("stdout", stdoutLines)
	add("stderr", stderrLines)
	return lines, hidden
}

// pluralCount implements the plural count operation.
func pluralCount(prefix string, count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("%s %d %s", prefix, count, noun)
	}
	return fmt.Sprintf("%s %d %ss", prefix, count, noun)
}

// bashCommandForDisplay implements the bash command for display operation.
func bashCommandForDisplay(output map[string]interface{}, input string) string {
	if output != nil {
		for _, key := range []string{"command", "cmd"} {
			if command := strings.TrimSpace(stringField(output, key)); command != "" {
				return command
			}
		}
	}
	if strings.TrimSpace(input) == "" {
		return ""
	}
	var parsedInput map[string]interface{}
	if err := json.Unmarshal([]byte(input), &parsedInput); err != nil {
		return ""
	}
	for _, key := range []string{"command", "cmd"} {
		if command := strings.TrimSpace(stringField(parsedInput, key)); command != "" {
			return command
		}
	}
	return ""
}

// formatWriteToolOutput implements the format write tool output operation.
func formatWriteToolOutput(parsed map[string]interface{}, showFull bool) []string {
	return formatWriteToolOutputWithInput(parsed, nil, showFull)
}

// formatWriteToolOutputWithInput implements the format write tool output with input operation.
func formatWriteToolOutputWithInput(parsed map[string]interface{}, input map[string]interface{}, showFull bool) []string {
	path := firstToolHeaderString(parsed, input, "path", "filePath", "file_path", "filename", "filepath")
	if path == "" {
		return nil
	}
	content := firstStringField(parsed, "content", "text", "body")
	if content == "" && input != nil {
		content = firstStringField(input, "content", "text", "body")
	}
	summary := path + "  written"
	lineCount := countWrittenContentLines(content)
	if lineCount > 0 {
		summary = fmt.Sprintf("%s  wrote %d lines", path, lineCount)
	}
	lines := []string{summary}
	lines = append(lines, formatWriteToolResultDataInfoLines(parsed)...)
	if patchLines := formatStructuredPatchLines(parsed, showFull); len(patchLines) > 0 {
		lines = append(lines, "Code changes")
		lines = append(lines, patchLines...)
	}
	if len(lines) > 1 || !showFull || content == "" {
		return lines
	}
	lines = append(lines, "Code changes")
	for _, line := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
		lines = append(lines, "+  "+line)
	}
	return lines
}

// formatWriteToolResultDataInfoLines implements the format write tool result data info lines
// operation.
func formatWriteToolResultDataInfoLines(parsed map[string]interface{}) []string {
	if parsed == nil {
		return nil
	}
	lines := make([]string, 0, 2)
	for _, key := range []string{"data", "info"} {
		value, ok := parsed[key]
		if !ok {
			continue
		}
		summary := summarizeGenericToolValue(value)
		if summary == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s %s", humanizeToolKey(key), summary))
	}
	return lines
}

// countWrittenContentLines implements the count written content lines operation.
func countWrittenContentLines(content string) int {
	if content == "" {
		return 0
	}
	trimmed := strings.TrimRight(content, "\n")
	if trimmed == "" {
		return 0
	}
	return len(strings.Split(trimmed, "\n"))
}

// formatEditToolOutput implements the format edit tool output operation.
func formatEditToolOutput(parsed map[string]interface{}, showFull bool) []string {
	return formatEditToolOutputWithInput(parsed, nil, showFull)
}

// formatEditToolOutputWithInput implements the format edit tool output with input operation.
func formatEditToolOutputWithInput(parsed map[string]interface{}, input map[string]interface{}, showFull bool) []string {
	path := firstToolHeaderString(parsed, input, "path", "filePath", "file_path", "filename", "filepath")
	if path == "" {
		path = "file"
	}
	summary := path + "  updated"
	if patch, ok := parsed["structuredPatch"].([]interface{}); ok && len(patch) > 0 {
		summary = fmt.Sprintf("%s  updated with %d hunks", path, len(patch))
	}
	lines := []string{summary}
	patchLines := formatStructuredPatchLines(parsed, showFull)
	if len(patchLines) == 0 {
		patchLines = formatEditToolInputDiffLines(input, showFull)
	}
	if len(patchLines) > 0 {
		lines = append(lines, "Code changes")
		lines = append(lines, patchLines...)
	}
	return lines
}

// formatEditToolInputDiffLines implements the format edit tool input diff lines operation.
func formatEditToolInputDiffLines(input map[string]interface{}, showFull bool) []string {
	if input == nil {
		return nil
	}
	oldText := firstStringField(input, "old_string", "oldString", "old", "before")
	newText := firstStringField(input, "new_string", "newString", "new", "after")
	if oldText == "" && newText == "" {
		return nil
	}
	oldLines := strings.Split(strings.TrimRight(oldText, "\n"), "\n")
	newLines := strings.Split(strings.TrimRight(newText, "\n"), "\n")
	if oldText == "" {
		oldLines = nil
	}
	if newText == "" {
		newLines = nil
	}
	lines := []string{fmt.Sprintf("@@ -1,%d +1,%d @@", max(1, len(oldLines)), max(1, len(newLines)))}
	const previewLimit = 18
	limit := previewLimit
	if showFull {
		limit = int(^uint(0) >> 1)
	}
	hidden := 0
	oldNo := 1
	for _, line := range oldLines {
		if len(lines) < limit {
			lines = append(lines, fmt.Sprintf("- %4d | %s", oldNo, line))
		} else {
			hidden++
		}
		oldNo++
	}
	newNo := 1
	for _, line := range newLines {
		if len(lines) < limit {
			lines = append(lines, fmt.Sprintf("+ %4d | %s", newNo, line))
		} else {
			hidden++
		}
		newNo++
	}
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("... %d diff lines hidden (ctrl+o)", hidden))
	}
	return lines
}

// formatStructuredPatchLines implements the format structured patch lines operation.
func formatStructuredPatchLines(parsed map[string]interface{}, showFull bool) []string {
	patch, ok := parsed["structuredPatch"].([]interface{})
	if !ok || len(patch) == 0 {
		return nil
	}
	const previewLimit = 18
	limit := previewLimit
	if showFull {
		limit = int(^uint(0) >> 1)
	}
	var lines []string
	hidden := 0
	for _, rawHunk := range patch {
		hunk, _ := rawHunk.(map[string]interface{})
		if hunk == nil {
			continue
		}
		hunkLines := stringArrayField(hunk, "lines")
		if len(hunkLines) == 0 {
			continue
		}
		oldStart := intField(hunk, "oldStart", "old_start")
		newStart := intField(hunk, "newStart", "new_start")
		meta := fmt.Sprintf("@@ -%d,%d +%d,%d @@",
			oldStart,
			intField(hunk, "oldLines", "old_lines"),
			newStart,
			intField(hunk, "newLines", "new_lines"),
		)
		if len(lines) < limit {
			lines = append(lines, meta)
		} else {
			hidden++
		}
		numberedLines := numberStructuredPatchLines(hunkLines, oldStart, newStart)
		numberedLines = trimStructuredPatchContext(numberedLines, 3)
		for _, patchLine := range numberedLines {
			if len(lines) < limit {
				lines = append(lines, patchLine.display())
			} else {
				hidden++
			}
		}
	}
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("... %d diff lines hidden (ctrl+o)", hidden))
	}
	return lines
}

type structuredPatchLine struct {
	kind    byte
	oldLine int
	newLine int
	content string
	hidden  int
}

// numberStructuredPatchLines implements the number structured patch lines operation.
func numberStructuredPatchLines(lines []string, oldStart int, newStart int) []structuredPatchLine {
	if oldStart <= 0 {
		oldStart = 1
	}
	if newStart <= 0 {
		newStart = 1
	}
	oldLine := oldStart
	newLine := newStart
	result := make([]structuredPatchLine, 0, len(lines))
	for _, line := range lines {
		kind := byte(' ')
		content := line
		if line != "" {
			switch line[0] {
			case '+', '-', ' ':
				kind = line[0]
				content = line[1:]
			}
		}
		item := structuredPatchLine{kind: kind, content: content}
		switch kind {
		case '+':
			item.newLine = newLine
			newLine++
		case '-':
			item.oldLine = oldLine
			oldLine++
		default:
			item.oldLine = oldLine
			item.newLine = newLine
			oldLine++
			newLine++
		}
		result = append(result, item)
	}
	return result
}

// trimStructuredPatchContext implements the trim structured patch context operation.
func trimStructuredPatchContext(lines []structuredPatchLine, padding int) []structuredPatchLine {
	if padding < 0 {
		padding = 0
	}
	changed := make([]int, 0)
	for idx, line := range lines {
		if line.kind == '+' || line.kind == '-' {
			changed = append(changed, idx)
		}
	}
	if len(changed) == 0 {
		return lines
	}
	keep := make([]bool, len(lines))
	for _, idx := range changed {
		start := idx - padding
		if start < 0 {
			start = 0
		}
		end := idx + padding
		if end >= len(lines) {
			end = len(lines) - 1
		}
		for i := start; i <= end; i++ {
			keep[i] = true
		}
	}
	result := make([]structuredPatchLine, 0, len(lines))
	hidden := 0
	for idx, line := range lines {
		if keep[idx] {
			if hidden > 0 {
				result = append(result, structuredPatchLine{hidden: hidden})
				hidden = 0
			}
			result = append(result, line)
			continue
		}
		hidden++
	}
	if hidden > 0 {
		result = append(result, structuredPatchLine{hidden: hidden})
	}
	return result
}

// structuredPatchLine.display implements the display operation for the structuredPatchLine receiver.
func (line structuredPatchLine) display() string {
	if line.hidden > 0 {
		return fmt.Sprintf("... %d unchanged lines hidden", line.hidden)
	}
	switch line.kind {
	case '+':
		return fmt.Sprintf("+ %4d | %s", line.newLine, line.content)
	case '-':
		return fmt.Sprintf("- %4d | %s", line.oldLine, line.content)
	default:
		number := line.newLine
		if number == 0 {
			number = line.oldLine
		}
		return fmt.Sprintf("  %4d | %s", number, line.content)
	}
}

// formatReadToolOutput implements the format read tool output operation.
func formatReadToolOutput(parsed map[string]interface{}) []string {
	path := firstStringField(parsed, "path", "filePath", "file_path")
	if file, ok := parsed["file"].(map[string]interface{}); ok {
		path = firstStringField(file, "path", "filePath", "file_path")
	}
	if path == "" {
		return nil
	}
	start := intField(parsed, "startLine", "start_line")
	count := intField(parsed, "numLines", "num_lines")
	if file, ok := parsed["file"].(map[string]interface{}); ok {
		start = intField(file, "startLine", "start_line")
		count = intField(file, "numLines", "num_lines")
	}
	if count > 0 {
		end := start + count - 1
		if start <= 0 {
			start = 1
			end = count
		}
		return []string{fmt.Sprintf("%s  lines %d-%d", path, start, end)}
	}
	return []string{path}
}

// formatCountToolOutput implements the format count tool output operation.
func formatCountToolOutput(parsed map[string]interface{}, field string, label string) []string {
	count := intField(parsed, field)
	if count == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d %s", count, label)}
}

func formatSearchToolOutput(parsed map[string]interface{}) []string {
	matches := intField(parsed, "numMatches", "num_matches", "matches")
	files := intField(parsed, "numFiles", "num_files", "files")
	lines := intField(parsed, "numLines", "num_lines")
	if matches > 0 {
		if files > 0 {
			return []string{fmt.Sprintf("Found %s in %s.", countLabel(matches, "match", "matches"), countLabel(files, "file", "files"))}
		}
		return []string{fmt.Sprintf("Found %s.", countLabel(matches, "match", "matches"))}
	}
	if files > 0 && lines > 0 {
		return []string{fmt.Sprintf("Found %s across %s.", countLabel(lines, "line", "lines"), countLabel(files, "file", "files"))}
	}
	if files > 0 {
		return []string{fmt.Sprintf("Found results in %s.", countLabel(files, "file", "files"))}
	}
	if lines > 0 {
		return []string{fmt.Sprintf("Found %s.", countLabel(lines, "line", "lines"))}
	}
	if names := arrayField(parsed, "filenames", "fileNames", "file_names"); len(names) > 0 {
		return []string{fmt.Sprintf("Found results in %s.", countLabel(len(names), "file", "files"))}
	}
	if content := strings.TrimSpace(firstStringField(parsed, "content")); content != "" {
		return []string{firstNonEmptySearchContentLine(content)}
	}
	if note := strings.TrimSpace(firstStringField(parsed, "note", "summary", "message")); note != "" {
		return []string{humanizeSearchToolNote(note)}
	}
	return nil
}

func firstNonEmptySearchContentLine(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = compactWhitespace(strings.TrimSpace(line))
		if line != "" {
			return line
		}
	}
	return "Search completed."
}

func humanizeSearchToolNote(note string) string {
	note = compactWhitespace(note)
	if strings.Contains(strings.ToLower(note), "search narrowed") {
		return "Search was narrowed to the relevant project files."
	}
	return note
}

// formatMarkdownToolOutput implements the format markdown tool output operation.
func formatMarkdownToolOutput(parsed map[string]interface{}) []string {
	markdown := markdownToolText(parsed)
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	return renderMarkdownToolLines(markdown)
}

// markdownToolText implements the markdown tool text operation.
func markdownToolText(parsed map[string]interface{}) string {
	if len(parsed) == 0 {
		return ""
	}
	for _, key := range []string{"markdown", "displayMarkdown", "display_markdown"} {
		if value := strings.TrimSpace(stringField(parsed, key)); value != "" {
			return value
		}
	}
	contentType := strings.ToLower(strings.TrimSpace(firstStringField(parsed, "contentType", "content_type", "mimeType", "mime_type", "format")))
	if contentType == "" {
		return ""
	}
	if contentType != "markdown" && contentType != "md" && !strings.Contains(contentType, "markdown") {
		return ""
	}
	for _, key := range []string{"content", "text", "body", "output", "result", "message"} {
		if value := strings.TrimSpace(stringField(parsed, key)); value != "" {
			return value
		}
	}
	return ""
}

// renderMarkdownToolLines implements the render markdown tool lines operation.
func renderMarkdownToolLines(markdown string) []string {
	markdown = strings.ReplaceAll(strings.TrimRight(markdown, "\r\n"), "\r\n", "\n")
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	var lines []string
	inFence := false
	for _, raw := range strings.Split(markdown, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			lang := strings.TrimSpace(strings.TrimLeft(trimmed, "`~"))
			if lang == "" || !inFence {
				lines = append(lines, "┄")
			} else {
				lines = append(lines, "┄ "+lang)
			}
			continue
		}
		if inFence {
			lines = append(lines, "  "+line)
			continue
		}
		lines = append(lines, renderMarkdownToolLine(line))
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// renderMarkdownToolLine implements the render markdown tool line operation.
func renderMarkdownToolLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "#") {
		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		if level > 0 && level < len(trimmed) && trimmed[level] == ' ' {
			return "● " + strings.TrimSpace(trimmed[level:])
		}
	}
	if strings.HasPrefix(trimmed, ">") {
		return "│ " + strings.TrimSpace(strings.TrimLeft(trimmed, ">"))
	}
	if isMarkdownHorizontalRule(trimmed) {
		return "────────"
	}
	if bullet, rest, ok := splitMarkdownBullet(trimmed); ok {
		return bullet + " " + rest
	}
	return strings.TrimSpace(line)
}

// isMarkdownHorizontalRule implements the is markdown horizontal rule operation.
func isMarkdownHorizontalRule(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	r := rune(trimmed[0])
	if r != '-' && r != '*' && r != '_' {
		return false
	}
	for _, ch := range trimmed {
		if ch != r && ch != ' ' && ch != '\t' {
			return false
		}
	}
	return true
}

// splitMarkdownBullet implements the split markdown bullet operation.
func splitMarkdownBullet(trimmed string) (string, string, bool) {
	if len(trimmed) >= 2 {
		marker := trimmed[0]
		if (marker == '-' || marker == '*' || marker == '+') && trimmed[1] == ' ' {
			return "•", strings.TrimSpace(trimmed[2:]), true
		}
	}
	idx := 0
	for idx < len(trimmed) && trimmed[idx] >= '0' && trimmed[idx] <= '9' {
		idx++
	}
	if idx > 0 && idx+1 < len(trimmed) && trimmed[idx] == '.' && trimmed[idx+1] == ' ' {
		return trimmed[:idx+1], strings.TrimSpace(trimmed[idx+2:]), true
	}
	return "", "", false
}

// formatGenericToolOutput implements the format generic tool output operation.
func formatGenericToolOutput(parsed map[string]interface{}) []string {
	if len(parsed) == 0 {
		return nil
	}
	keys := make([]string, 0, len(parsed))
	seen := map[string]bool{}
	for _, key := range []string{
		"message",
		"status",
		"summary",
		"result",
		"error",
		"path",
		"filePath",
		"output_path",
		"url",
		"id",
	} {
		if _, ok := parsed[key]; ok {
			keys = append(keys, key)
			seen[key] = true
		}
	}
	remaining := make([]string, 0, len(parsed))
	for key := range parsed {
		if !seen[key] {
			remaining = append(remaining, key)
		}
	}
	sort.Strings(remaining)
	keys = append(keys, remaining...)

	lines := make([]string, 0, min(5, len(keys)))
	for _, key := range keys {
		if len(lines) >= 5 {
			break
		}
		value := summarizeGenericToolValue(parsed[key])
		if value == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s %s", humanizeToolKey(key), value))
	}
	return lines
}

// summarizeGenericToolValue implements the summarize generic tool value operation.
func summarizeGenericToolValue(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return ""
		}
		if strings.Contains(trimmed, "\n") {
			return fmt.Sprintf("%d lines", len(strings.Split(strings.TrimRight(trimmed, "\n"), "\n")))
		}
		return shortenMiddle(trimmed, 72)
	case float64:
		if typed == float64(int64(typed)) {
			return fmt.Sprintf("%d", int64(typed))
		}
		return fmt.Sprintf("%.3f", typed)
	case int:
		return fmt.Sprintf("%d", typed)
	case bool:
		return fmt.Sprintf("%t", typed)
	case []interface{}:
		return fmt.Sprintf("%d items", len(typed))
	case map[string]interface{}:
		return fmt.Sprintf("%d fields", len(typed))
	default:
		return shortenMiddle(fmt.Sprint(typed), 72)
	}
}

// humanizeToolKey implements the humanize tool key operation.
func humanizeToolKey(key string) string {
	key = strings.ReplaceAll(key, "_", " ")
	var b strings.Builder
	var previous rune
	for i, r := range key {
		if i > 0 && previous >= 'a' && previous <= 'z' && r >= 'A' && r <= 'Z' {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
		previous = r
	}
	return strings.ToLower(b.String())
}

// arrayField implements the array field operation.
func arrayField(parsed map[string]interface{}, names ...string) []interface{} {
	for _, name := range names {
		if values, ok := parsed[name].([]interface{}); ok {
			return values
		}
	}
	return nil
}

// mapField implements the map field operation.
func mapField(parsed map[string]interface{}, names ...string) map[string]interface{} {
	for _, name := range names {
		if values, ok := parsed[name].(map[string]interface{}); ok {
			return values
		}
	}
	return nil
}

// stringArrayField implements the string array field operation.
func stringArrayField(parsed map[string]interface{}, names ...string) []string {
	values := arrayField(parsed, names...)
	if len(values) == 0 {
		return nil
	}
	lines := make([]string, 0, len(values))
	for _, value := range values {
		line, ok := value.(string)
		if !ok {
			line = fmt.Sprint(value)
		}
		lines = append(lines, line)
	}
	return lines
}

// firstStringField implements the first string field operation.
func firstStringField(parsed map[string]interface{}, names ...string) string {
	for _, name := range names {
		if value := stringField(parsed, name); value != "" {
			return value
		}
	}
	return ""
}

// stringField implements the string field operation.
func stringField(parsed map[string]interface{}, name string) string {
	if parsed == nil {
		return ""
	}
	value, ok := parsed[name]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	default:
		return fmt.Sprint(typed)
	}
}

// intField implements the int field operation.
func intField(parsed map[string]interface{}, names ...string) int {
	for _, name := range names {
		value, ok := parsed[name]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case json.Number:
			n, _ := typed.Int64()
			return int(n)
		}
	}
	return 0
}

// boolField implements the bool field operation.
func boolField(parsed map[string]interface{}, names ...string) bool {
	for _, name := range names {
		value, ok := parsed[name]
		if !ok {
			continue
		}
		if typed, ok := value.(bool); ok {
			return typed
		}
	}
	return false
}
