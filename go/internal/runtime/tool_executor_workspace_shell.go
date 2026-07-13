// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Workspace file/search and Bash execution adapters used by toolExecutor.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// toolExecutor.handleReadFile implements the handle read file operation for the toolExecutor receiver.
func (t *toolExecutor) handleReadFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		path := strings.TrimSpace(input)
		if path == "" {
			return "", fmt.Errorf("read_file requires a file path")
		}
		output, err := t.fileOps.ReadFile(path, nil, nil)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	if path == "" {
		return "", fmt.Errorf("read_file requires a file path")
	}

	var offset *int
	if v, ok := intPointerFromToolNumber(params["offset"]); ok {
		offset = v
	}
	var limit *int
	if v, ok := intPointerFromToolNumber(params["limit"]); ok {
		limit = v
	}

	output, err := t.fileOps.ReadFile(path, offset, limit)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleWriteFile implements the handle write file operation for the toolExecutor
// receiver.
func (t *toolExecutor) handleWriteFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("write_file requires path and content")
		}
		path := strings.TrimSpace(parts[0])
		content := parts[1]
		output, err := t.fileOps.WriteFile(path, content)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	content, _ := params["content"].(string)
	output, err := t.fileOps.WriteFile(path, content)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleEditFile implements the handle edit file operation for the toolExecutor receiver.
func (t *toolExecutor) handleEditFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("edit_file requires path, old_string, and new_string")
		}
		path := strings.TrimSpace(parts[0])
		oldStr := parts[1]
		newStr := parts[2]
		output, err := t.fileOps.EditFile(path, oldStr, newStr, false)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	oldStr, _ := params["old_string"].(string)
	newStr, _ := params["new_string"].(string)
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("edit_file requires path, old_string, and new_string")
	}
	replaceAll := boolFromToolValue(params["replace_all"])
	output, err := t.fileOps.EditFile(path, oldStr, newStr, replaceAll)
	if err != nil {
		return "", annotateEditFileError(err)
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleGlobSearch implements the handle glob search operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleGlobSearch(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		pattern := strings.TrimSpace(input)
		if pattern == "" {
			return "", fmt.Errorf("glob_search requires a glob pattern")
		}
		output, err := t.fileOps.GlobFiles(pattern, nil)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	pattern, _ := params["pattern"].(string)
	if pattern == "" {
		return "", fmt.Errorf("glob_search requires a glob pattern")
	}
	var path *string
	if p, ok := params["path"].(string); ok && p != "" {
		path = &p
	}
	output, err := t.fileOps.GlobFiles(pattern, path)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleGrepSearch implements the handle grep search operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleGrepSearch(ctx context.Context, input string) (string, error) {
	_ = ctx
	var grepInput tools.GrepSearchInput
	normalizedInput := input
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err == nil {
		coerceToolStringFields(params, "pattern", "path", "glob", "output_mode", "intent", "symbol", "type")
		coerceToolBoolFields(params, "-n", "-i", "multiline")
		coerceToolUintFields(params, "-B", "-A", "-C", "context", "head_limit", "offset", "before", "after")
		if data, err := json.Marshal(params); err == nil {
			normalizedInput = string(data)
		}
	}
	if err := json.Unmarshal([]byte(normalizedInput), &grepInput); err != nil {
		parts := strings.SplitN(input, "\n", 3)
		if len(parts) < 2 {
			pattern := strings.TrimSpace(input)
			if pattern == "" {
				return "", fmt.Errorf("grep_search requires a pattern")
			}
			grepInput = tools.GrepSearchInput{Pattern: pattern}
		} else {
			pattern := strings.TrimSpace(parts[0])
			globPattern := strings.TrimSpace(parts[1])
			beforeCtx := uint(0)
			afterCtx := uint(0)
			if len(parts) >= 3 {
				fmt.Sscanf(parts[2], "%d,%d", &beforeCtx, &afterCtx)
			}
			grepInput = tools.GrepSearchInput{
				Pattern: pattern,
				Glob:    &globPattern,
				Before:  &beforeCtx,
				After:   &afterCtx,
			}
		}
	} else {
		// Accept legacy friendly aliases in addition to the ripgrep-style -A/-B
		// JSON keys exposed in the schema.
		if params != nil {
			if grepInput.Before == nil {
				if v, ok := uintPointerFromToolNumber(params["before"]); ok {
					grepInput.Before = v
				}
			}
			if grepInput.After == nil {
				if v, ok := uintPointerFromToolNumber(params["after"]); ok {
					grepInput.After = v
				}
			}
		}
	}
	if strings.TrimSpace(grepInput.Pattern) == "" {
		return "", fmt.Errorf("grep_search requires a pattern")
	}
	applyPromptSearchDefaults(searchPromptFromContext(ctx), &grepInput)

	policy := applySearchPolicyToGrepInput(t.baseDir, &grepInput)
	output, err := t.fileOps.GrepSearch(&grepInput)
	if err != nil {
		return "", err
	}
	applySearchPolicyToGrepOutput(policy, output)
	result, _ := toJSON(output)
	return result, nil
}

func intPointerFromToolNumber(value interface{}) (*int, bool) {
	switch v := value.(type) {
	case float64:
		n := int(v)
		return &n, true
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, false
		}
		return &parsed, true
	default:
		return nil, false
	}
}

func uintPointerFromToolNumber(value interface{}) (*uint, bool) {
	switch v := value.(type) {
	case float64:
		if v < 0 {
			return nil, false
		}
		n := uint(v)
		return &n, true
	case string:
		parsed, err := strconv.ParseUint(strings.TrimSpace(v), 10, 0)
		if err != nil {
			return nil, false
		}
		n := uint(parsed)
		return &n, true
	default:
		return nil, false
	}
}

func coerceToolStringFields(params map[string]interface{}, fields ...string) {
	for _, field := range fields {
		value, ok := params[field]
		if !ok || value == nil {
			continue
		}
		if _, ok := value.(string); ok {
			continue
		}
		params[field] = fmt.Sprint(value)
	}
}

func coerceToolBoolFields(params map[string]interface{}, fields ...string) {
	for _, field := range fields {
		value, ok := params[field]
		if !ok {
			continue
		}
		parsed, ok := boolPointerFromToolValue(value)
		if !ok {
			continue
		}
		params[field] = *parsed
	}
}

func boolFromToolValue(value interface{}) bool {
	parsed, ok := boolPointerFromToolValue(value)
	return ok && *parsed
}

func boolPointerFromToolValue(value interface{}) (*bool, bool) {
	switch v := value.(type) {
	case bool:
		return &v, true
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return nil, false
		}
		return &parsed, true
	default:
		return nil, false
	}
}

func annotateEditFileError(err error) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if strings.Contains(strings.ToLower(message), "old_string not found") {
		return fmt.Errorf("%s (file content may have changed since it was read; re-read the file and retry with an exact current snippet)", message)
	}
	return err
}

func coerceToolUintFields(params map[string]interface{}, fields ...string) {
	for _, field := range fields {
		value, ok := params[field]
		if !ok {
			continue
		}
		parsed, ok := uintPointerFromToolNumber(value)
		if !ok {
			continue
		}
		params[field] = *parsed
	}
}

// toolExecutor.handleBash implements the handle bash operation for the toolExecutor receiver.
func (t *toolExecutor) handleBash(ctx context.Context, input string) (string, error) {
	bashInput := parseBashToolInput(input)
	if strings.TrimSpace(bashInput.Command) == "" {
		return "", fmt.Errorf("bash requires a command")
	}
	bashInput = disableModelBashTimeouts(bashInput)
	if DangerouslyDisableSandboxFromContext(ctx) {
		disable := true
		bashInput.DangerouslyDisableSandbox = &disable
	}
	if strings.TrimSpace(t.baseDir) != "" {
		bashInput.Command = normalizeAssistantBashPathOperands(bashInput.Command, t.baseDir)
		bashInput.Command = "cd " + shellQuote(t.baseDir) + " && " + bashInput.Command
	}
	if _, err := t.prepareInteractiveBashStdin(ctx, &bashInput); err != nil {
		return "", err
	}
	output, err := tools.ExecuteBash(ctx, bashInput)
	if err != nil {
		result, _ := toJSON(output)
		if strings.TrimSpace(result) == "" || result == "null" {
			result = output.Stderr
		}
		return result, err
	}
	result, err := toJSON(output)
	if err != nil {
		return "", err
	}
	if err := shellOutputFailure(output, "bash command"); err != nil {
		return result, err
	}
	return result, nil
}

// toolExecutor.prepareInteractiveBashStdin prompts the active chat UI for stdin when the
// bash call explicitly asks for interactive input and did not already provide stdin.
func (t *toolExecutor) prepareInteractiveBashStdin(ctx context.Context, input *tools.BashCommandInput) (bool, error) {
	if t == nil || input == nil || input.Interactive == nil || !*input.Interactive {
		return false, nil
	}
	if input.Stdin != nil || input.Input != nil {
		return false, nil
	}
	if t.askUserQuestion == nil {
		return false, fmt.Errorf("bash interactive input requested but no chat prompt handler is available; provide stdin/input explicitly")
	}
	question := strings.TrimSpace(derefString(input.InteractivePrompt))
	if question == "" {
		question = "The bash command is requesting interactive input (for example a password, secret, token, or confirmation). Enter the text to send to stdin."
	}
	payload, _ := toJSON(map[string]interface{}{"question": question})
	answerJSON, err := t.askUserQuestion(ctx, payload)
	if err != nil {
		return false, err
	}
	stdin := extractAskUserAnswer(answerJSON)
	if stdin != "" && !strings.HasSuffix(stdin, "\n") {
		stdin += "\n"
	}
	input.Stdin = &stdin
	input.Interactive = nil
	return true, nil
}

func extractAskUserAnswer(answer string) string {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return ""
	}
	var decoded struct {
		Answer string `json:"answer"`
	}
	if err := json.Unmarshal([]byte(answer), &decoded); err == nil && decoded.Answer != "" {
		return decoded.Answer
	}
	return answer
}

func mustMarshalBashInput(input tools.BashCommandInput) string {
	data, err := json.Marshal(input)
	if err != nil {
		return input.Command
	}
	return string(data)
}

// normalizeAssistantBashPathOperands implements the normalize assistant bash path operands operation.
func normalizeAssistantBashPathOperands(command string, workspaceRoot string) string {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if strings.TrimSpace(command) == "" || workspaceRoot == "" {
		return command
	}
	gitRoot := nearestGitRoot(workspaceRoot)
	if gitRoot == "" {
		gitRoot = workspaceRoot
	}
	return rewriteShellCommandWords(command, func(word string) string {
		return normalizeAssistantBashPathWord(word, workspaceRoot, gitRoot)
	})
}

// normalizeAssistantBashPathWord implements the normalize assistant bash path word operation.
func normalizeAssistantBashPathWord(word string, workspaceRoot string, gitRoot string) string {
	trimmed := strings.TrimSpace(word)
	if trimmed == "" || filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "-") {
		return word
	}
	if strings.ContainsAny(trimmed, "$`*?[]{};|&<>()\n\r") {
		return word
	}
	if trimmed == "." || trimmed == ".." || strings.HasPrefix(trimmed, "../") || strings.Contains(trimmed, "/../") {
		return word
	}
	if strings.Contains(trimmed, "=") && !strings.Contains(trimmed, "/") {
		return word
	}
	if !looksLikeWorkspacePathOperand(trimmed) {
		return word
	}
	workspaceCandidate := filepath.Clean(filepath.Join(workspaceRoot, trimmed))
	if pathExists(workspaceCandidate) {
		return workspaceCandidate
	}
	if gitRoot != "" && gitRoot != workspaceRoot {
		gitCandidate := filepath.Clean(filepath.Join(gitRoot, trimmed))
		if pathExists(gitCandidate) {
			return gitCandidate
		}
	}
	return word
}

// looksLikeWorkspacePathOperand implements the looks like workspace path operand operation.
func looksLikeWorkspacePathOperand(word string) bool {
	if strings.Contains(word, "/") {
		return true
	}
	if strings.HasPrefix(word, ".") {
		return true
	}
	switch word {
	case "app", "apps", "client", "clients", "lib", "src", "test", "tests", "web":
		return true
	default:
		return false
	}
}

// nearestGitRoot implements the nearest git root operation.
func nearestGitRoot(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return ""
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return filepath.Clean(root)
}

// pathExists implements the path exists operation.
func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// rewriteShellCommandWords implements the rewrite shell command words operation.
func rewriteShellCommandWords(command string, rewrite func(string) string) string {
	var out strings.Builder
	var word strings.Builder
	quote := rune(0)
	escaped := false
	flush := func() {
		if word.Len() == 0 {
			return
		}
		out.WriteString(rewrite(word.String()))
		word.Reset()
	}
	for _, r := range command {
		if escaped {
			word.WriteRune(r)
			escaped = false
			continue
		}
		if quote == 0 && r == '\\' {
			word.WriteRune(r)
			escaped = true
			continue
		}
		if r == '\'' || r == '"' {
			if quote == 0 {
				flush()
				quote = r
				out.WriteRune(r)
				continue
			}
			if quote == r {
				flush()
				quote = 0
				out.WriteRune(r)
				continue
			}
		}
		if quote == 0 && (r == ' ' || r == '\t' || r == '\n' || r == '\r') {
			flush()
			out.WriteRune(r)
			continue
		}
		if quote == 0 && strings.ContainsRune(";|&<>()", r) {
			flush()
			out.WriteRune(r)
			continue
		}
		word.WriteRune(r)
	}
	flush()
	return out.String()
}

// parseBashToolInput implements the parse bash tool input operation.
func parseBashToolInput(input string) tools.BashCommandInput {
	trimmed := strings.TrimSpace(input)
	var bashInput tools.BashCommandInput
	if err := json.Unmarshal([]byte(trimmed), &bashInput); err == nil {
		return bashInput
	}
	var nested string
	if err := json.Unmarshal([]byte(trimmed), &nested); err == nil {
		return parseBashToolInput(nested)
	}
	if command := malformedJSONToolStringField(trimmed, "command"); command != "" {
		bashInput.Command = command
		return bashInput
	}
	if command := malformedJSONToolStringField(trimmed, "cmd"); command != "" {
		bashInput.Command = command
		return bashInput
	}
	if looksLikeJSONToolInput(trimmed) {
		return bashInput
	}
	bashInput.Command = trimmed
	return bashInput
}

// looksLikeJSONToolInput implements the looks like json tool input operation.
func looksLikeJSONToolInput(input string) bool {
	trimmed := strings.TrimSpace(input)
	return strings.HasPrefix(trimmed, "{") ||
		strings.Contains(trimmed, `"command"`) ||
		strings.Contains(trimmed, `"cmd"`) ||
		strings.Contains(trimmed, `"allowedMounts"`) ||
		strings.Contains(trimmed, `"allowed_mounts"`)
}

// malformedJSONToolStringField implements the malformed json tool string field operation.
func malformedJSONToolStringField(input string, key string) string {
	needle := `"` + key + `"`
	offset := 0
	for {
		index := strings.Index(input[offset:], needle)
		if index < 0 {
			return ""
		}
		index += offset + len(needle)
		index = skipJSONWhitespace(input, index)
		if index >= len(input) || input[index] != ':' {
			offset = index
			continue
		}
		index = skipJSONWhitespace(input, index+1)
		if index >= len(input) || input[index] != '"' {
			offset = index
			continue
		}
		end := index + 1
		escaped := false
		for end < len(input) {
			ch := input[end]
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				var value string
				if err := json.Unmarshal([]byte(input[index:end+1]), &value); err == nil {
					return strings.TrimSpace(value)
				}
				return ""
			}
			end++
		}
		return ""
	}
}

// skipJSONWhitespace implements the skip json whitespace operation.
func skipJSONWhitespace(input string, index int) int {
	for index < len(input) {
		switch input[index] {
		case ' ', '\n', '\r', '\t':
			index++
		default:
			return index
		}
	}
	return index
}

// disableModelBashTimeouts implements the disable model bash timeouts operation.
func disableModelBashTimeouts(input tools.BashCommandInput) tools.BashCommandInput {
	// Chat tools should keep running until the process exits or the user stops
	// the turn. Model-supplied hard/idle timeouts are too eager for builds,
	// tests, installs, and ordinary searches in large workspaces.
	input.Timeout = nil
	input.IdleTimeoutMs = nil
	return input
}

// shellQuote implements the shell quote operation.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
