// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Built-in skill, agent, notebook, user-message, config, and shell handlers.
package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/tools/notebook"
)

// handleSkillBuiltin loads a skill definition from the filesystem.
func handleSkillBuiltin(input string) (string, error) {
	var params tools.SkillInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Skill = input
	}
	if params.Skill == "" {
		return "", fmt.Errorf("skill requires a skill name")
	}
	output, err := tools.ExecuteSkill(params)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// handleAgentBuiltin launches a sub-agent subprocess.
func handleAgentBuiltin(input string) (string, error) {
	var params tools.AgentInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid agent input: %w", err)
	}
	_ = routeAgentInputForWorkspace(&params, "")
	output, err := tools.ExecuteAgent(params)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// handleToolSearchBuiltin searches for tools by keyword.
func handleToolSearchBuiltin(input string) (string, error) {
	var params struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Query = input
	}
	if params.Query == "" {
		return "", fmt.Errorf("tool_search requires a query")
	}
	if params.MaxResults < 1 {
		params.MaxResults = 5
	}
	reg := NewGlobalToolRegistry()
	out := reg.Search(params.Query, params.MaxResults)
	result, _ := toJSON(out)
	return result, nil
}

// handleNotebookEditBuiltin handles Jupyter notebook cell edits.
func handleNotebookEditBuiltin(input string) (string, error) {
	var params struct {
		NotebookPath string  `json:"notebook_path"`
		CellID       *string `json:"cell_id,omitempty"`
		NewSource    *string `json:"new_source,omitempty"`
		CellType     *string `json:"cell_type,omitempty"`
		EditMode     *string `json:"edit_mode,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid notebook_edit input: %w", err)
	}
	if params.NotebookPath == "" {
		return "", fmt.Errorf("notebook_edit requires notebook_path")
	}

	editInput := notebook.NotebookEditInput{
		NotebookPath: params.NotebookPath,
		CellID:       params.CellID,
		NewSource:    params.NewSource,
		CellType:     params.CellType,
		EditMode:     params.EditMode,
	}

	output, err := notebook.ExecuteNotebookEdit(editInput)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// handleSendUserMessageBuiltin sends a message to the user, resolving attachments.
func handleSendUserMessageBuiltin(input string) (string, error) {
	var params struct {
		Message     string   `json:"message"`
		Attachments []string `json:"attachments,omitempty"`
		Status      string   `json:"status,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Message = input
	}
	if strings.TrimSpace(params.Message) == "" {
		return "", fmt.Errorf("send_user_message requires a message")
	}

	// Resolve attachments: canonicalize paths and check for image types.
	type resolvedAttachment struct {
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		IsImage bool   `json:"is_image"`
	}

	var attachments []resolvedAttachment
	if len(params.Attachments) > 0 {
		for _, p := range params.Attachments {
			a, err := resolveAttachment(p)
			if err != nil {
				return "", fmt.Errorf("failed to resolve attachment %q: %w", p, err)
			}
			attachments = append(attachments, *a)
		}
	}

	status := strings.ToLower(params.Status)
	if status == "" {
		status = "normal"
	}

	sentAt := time.Now().UTC().Format(time.RFC3339)
	result, _ := toJSON(map[string]interface{}{
		"message":     params.Message,
		"attachments": attachments,
		"sent_at":     sentAt,
	})
	return result, nil
}

// resolveAttachment canonicalizes a file path and returns metadata about the attachment.
func resolveAttachment(path string) (*struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	IsImage bool   `json:"is_image"`
}, error) {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}
	meta, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(resolved))
	isImage := isImagePath(ext)

	return &struct {
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		IsImage bool   `json:"is_image"`
	}{
		Path:    resolved,
		Size:    meta.Size(),
		IsImage: isImage,
	}, nil
}

// isImagePath returns true if the file extension indicates an image.
func isImagePath(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return true
	default:
		return false
	}
}

// handleConfigBuiltin handles config get/set operations with disk persistence.
func handleConfigBuiltin(input string) (string, error) {
	var params struct {
		Setting string `json:"setting"`
		Value   any    `json:"value,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Setting = input
	}
	if params.Setting == "" {
		return "", fmt.Errorf("config requires a setting name")
	}

	// Determine config file path (~/.tastecode/config.json).
	configPath, err := configFilePath()
	if err != nil {
		return "", fmt.Errorf("resolve config path: %w", err)
	}

	doc := readJSONObject(configPath)

	if params.Value != nil {
		// SET operation.
		previousValue := getNestedValue(doc, params.Setting)
		setNestedValue(doc, params.Setting, params.Value)
		if err := writeJSONObject(configPath, doc); err != nil {
			return "", fmt.Errorf("write config: %w", err)
		}
		result, _ := toJSON(map[string]interface{}{
			"setting":        params.Setting,
			"value":          params.Value,
			"previous_value": previousValue,
			"operation":      "set",
		})
		return result, nil
	}

	// GET operation.
	val := getNestedValue(doc, params.Setting)
	if val == nil {
		result, _ := toJSON(map[string]interface{}{
			"setting":   params.Setting,
			"value":     nil,
			"operation": "get",
		})
		return result, nil
	}
	result, _ := toJSON(map[string]interface{}{
		"setting":   params.Setting,
		"value":     val,
		"operation": "get",
	})
	return result, nil
}

// configFilePath returns the path to the tastecode config file.
func configFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	configDir := filepath.Join(home, ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", fmt.Errorf("create config dir: %w", err)
	}
	return filepath.Join(configDir, "config.json"), nil
}

// readJSONObject reads a JSON file and returns it as a map.
func readJSONObject(path string) map[string]interface{} {
	doc := make(map[string]interface{})
	data, err := os.ReadFile(path)
	if err != nil {
		return doc // return empty on error (file may not exist yet).
	}
	_ = json.Unmarshal(data, &doc)
	return doc
}

// writeJSONObject writes a map as formatted JSON to a file.
func writeJSONObject(path string, doc map[string]interface{}) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create dir for config: %w", err)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	// Write atomically via temp file + rename.
	tmpFile, err := os.CreateTemp(filepath.Dir(path), ".config-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	name := tmpFile.Name()
	if _, writeErr := tmpFile.Write(data); writeErr != nil {
		tmpFile.Close()
		os.Remove(name)
		return fmt.Errorf("write temp config: %w", writeErr)
	}
	if closeErr := tmpFile.Close(); closeErr != nil {
		os.Remove(name)
		return fmt.Errorf("close temp config: %w", closeErr)
	}
	if renameErr := os.Rename(name, path); renameErr != nil {
		os.Remove(name)
		return fmt.Errorf("rename config: %w", renameErr)
	}
	return nil
}

// getNestedValue retrieves a value from a map using dot-separated keys.
func getNestedValue(doc map[string]interface{}, key string) interface{} {
	parts := strings.Split(key, ".")
	curr := interface{}(doc)
	for _, part := range parts {
		switch m := curr.(type) {
		case map[string]interface{}:
			curr = m[part]
		default:
			return nil
		}
	}
	return curr
}

// setNestedValue sets a value in a map using dot-separated keys, creating intermediate maps as needed.
func setNestedValue(doc map[string]interface{}, key string, value interface{}) {
	parts := strings.Split(key, ".")
	curr := doc
	for _, part := range parts[:len(parts)-1] {
		if _, ok := curr[part]; !ok {
			curr[part] = make(map[string]interface{})
		}
		var next map[string]interface{}
		switch v := curr[part].(type) {
		case map[string]interface{}:
			next = v
		default:
			newMap := make(map[string]interface{})
			curr[part] = newMap
			next = newMap
		}
		curr = next
	}
	lastKey := parts[len(parts)-1]
	curr[lastKey] = value
}

// handleReplBuiltin handles REPL code execution by delegating to ExecuteREPL.
func handleReplBuiltin(input string) (string, error) {
	var params struct {
		Code      string `json:"code"`
		Language  string `json:"language"`
		TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid repl input: %w", err)
	}

	replInput := ReplInput{
		Code:     params.Code,
		Language: params.Language,
	}

	out, err := ExecuteREPL(context.Background(), replInput)
	if err != nil {
		return "", fmt.Errorf("repl execution failed: %w", err)
	}

	s, err := out.ToJSON()
	if err != nil {
		return "", fmt.Errorf("marshal repl output: %w", err)
	}
	return s, nil
}

// handlePowershellBuiltin handles PowerShell command execution.
func handlePowershellBuiltin(input string) (string, error) {
	var params struct {
		Command         string `json:"command"`
		Timeout         int    `json:"timeout,omitempty"`
		Description     string `json:"description,omitempty"`
		RunInBackground bool   `json:"run_in_background,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Command = input
	}
	if params.Command == "" {
		return "", fmt.Errorf("powershell requires a command")
	}
	cmd := fmt.Sprintf("pwsh -Command %q", params.Command)
	bashInput := fmt.Sprintf(`{"command":%q}`, cmd)
	return handleBashBuiltin(bashInput)
}

func handleCmdBuiltin(input string) (string, error) {
	exec := NewToolExecutor(".").(*toolExecutor)
	return exec.handleCmd(context.Background(), input)
}

// handleAskUserQuestionBuiltin renders a question with numbered options to stdout and reads user input.
func handleAskUserQuestionBuiltin(input string) (string, error) {
	var params struct {
		Question string   `json:"question"`
		Options  []string `json:"options,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Question = input
	}
	if params.Question == "" {
		return "", fmt.Errorf("ask_user_question requires a question")
	}

	stdout := os.Stdout
	stdin := os.Stdin

	// Display the question to the user via stdout.
	fmt.Fprintf(stdout, "\n[Question] %s\n", params.Question)

	var answer string
	if len(params.Options) > 0 {
		for i, opt := range params.Options {
			fmt.Fprintf(stdout, "  %d. %s\n", i+1, opt)
		}
		fmt.Fprintf(stdout, "Enter choice (1-%d): ", len(params.Options))
	} else {
		fmt.Fprint(stdout, "Your answer: ")
	}

	// Read user response from stdin.
	reader := bufio.NewReader(stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("failed to read user input: %w", err)
	}
	answer = strings.TrimSpace(response)

	// If options were provided, resolve the numeric choice.
	resolvedAnswer := answer
	if len(params.Options) > 0 {
		idx, parseErr := strconv.Atoi(answer)
		if parseErr == nil && idx >= 1 && idx <= len(params.Options) {
			resolvedAnswer = params.Options[idx-1]
		}
	}

	result, _ := toJSON(map[string]interface{}{
		"question": params.Question,
		"answer":   resolvedAnswer,
		"status":   "answered",
	})
	return result, nil
}
