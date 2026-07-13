// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugintool

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Handler func(Context) (any, error)

type Config struct {
	Plugin  string
	Actions map[string]Handler
}

type Context struct {
	PluginRoot string
	Input      Input
}

type Input map[string]any

type Runner struct {
	config Config
}

func NewRunner(config Config) Runner {
	return Runner{config: config}
}

func (r Runner) Run(stdin io.Reader, stdout io.Writer, stderr io.Writer) (exitCode int) {
	action := ""
	defer func() {
		if recovered := recover(); recovered != nil {
			writeError(stdout, r.config.Plugin, action, fmt.Sprintf("panic recovered: %v", recovered), r.supportedActions())
			exitCode = 1
		}
	}()

	input, err := decodeInput(stdin)
	if err != nil {
		writeError(stdout, r.config.Plugin, action, err.Error(), r.supportedActions())
		return 1
	}
	action = strings.TrimSpace(input.String("action"))
	if action == "" {
		writeError(stdout, r.config.Plugin, action, "action is required", r.supportedActions())
		return 1
	}
	handler, ok := r.config.Actions[action]
	if !ok {
		writeError(stdout, r.config.Plugin, action, "unknown action: "+action, r.supportedActions())
		return 1
	}
	result, err := handler(Context{PluginRoot: ResolvePluginRoot(r.config.Plugin), Input: input})
	if err != nil {
		writeError(stdout, r.config.Plugin, action, err.Error(), r.supportedActions())
		return 1
	}
	writeJSON(stdout, map[string]any{"ok": true, "action": action, "plugin": r.config.Plugin, "result": result})
	return 0
}

func decodeInput(stdin io.Reader) (Input, error) {
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(raw)) == "" {
		return Input{}, nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("invalid JSON input: %w", err)
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("input must be a JSON object")
	}
	return Input(obj), nil
}

func (r Runner) supportedActions() []string {
	actions := make([]string, 0, len(r.config.Actions))
	for action := range r.config.Actions {
		actions = append(actions, action)
	}
	sort.Strings(actions)
	return actions
}

func (in Input) String(key string) string {
	value, ok := in[key]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func (in Input) StringAlias(primary, alias string) string {
	if value := in.String(primary); value != "" {
		return value
	}
	return in.String(alias)
}

func (in Input) MaxResults(defaultValue int) int {
	value, ok := in["max_results"]
	if !ok || value == nil {
		return defaultValue
	}
	var number int
	switch v := value.(type) {
	case float64:
		number = int(math.Round(v))
	case int:
		number = v
	default:
		return defaultValue
	}
	if number < 1 {
		return 1
	}
	if number > 50 {
		return 50
	}
	return number
}

func ResolvePluginRoot(pluginName string) string {
	if env := strings.TrimSpace(os.Getenv("TASTECODE_PLUGIN_ROOT")); env != "" {
		abs, _ := filepath.Abs(env)
		return abs
	}
	if exe, err := os.Executable(); err == nil {
		return ResolvePluginRootFromExecutable(exe, pluginName)
	}
	return filepath.Join("plugins", pluginName)
}

func ResolvePluginRootFromExecutable(executablePath, pluginName string) string {
	dir := filepath.Dir(executablePath)
	if filepath.Base(dir) == "bin" {
		return filepath.Dir(dir)
	}
	for current := dir; ; current = filepath.Dir(current) {
		if filepath.Base(current) == pluginName {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return filepath.Join("plugins", pluginName)
}

func writeError(stdout io.Writer, plugin, action, message string, supported []string) {
	writeJSON(stdout, map[string]any{"ok": false, "action": action, "plugin": plugin, "error": RedactSecrets(message), "supported_actions": supported})
}

func writeJSON(stdout io.Writer, payload any) {
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(payload)
}
