// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Built-in core IO, search, web, plan-mode, and structured-output handlers.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

var defaultTaskRegistry = taskregistry.NewTaskRegistry()

// handleBashBuiltin handles bash tool calls.
func handleBashBuiltin(input string) (string, error) {
	bashInput := parseBashToolInput(input)
	if strings.TrimSpace(bashInput.Command) == "" {
		return "", fmt.Errorf("bash requires a command")
	}
	bashInput = disableModelBashTimeouts(bashInput)
	// Check for workspace test branch preflight
	if output := workspaceTestBranchPreflight(bashInput.Command); output != nil {
		result, _ := toJSON(output)
		return result, nil
	}
	out, err := tools.ExecuteBash(context.Background(), bashInput)
	if err != nil {
		return out.Stderr, err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleWebSearchBuiltin handles web search tool calls with domain filtering.
func handleWebSearchBuiltin(input string) (string, error) {
	var params struct {
		Query          string   `json:"query"`
		AllowedDomains []string `json:"allowed_domains,omitempty"`
		BlockedDomains []string `json:"blocked_domains,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Query = input
	}
	if params.Query == "" {
		return "", fmt.Errorf("web_search requires a query")
	}
	searchInput := tools.WebSearchInput{
		Query:          params.Query,
		AllowedDomains: normalizeDomains(params.AllowedDomains),
		BlockedDomains: normalizeDomains(params.BlockedDomains),
	}
	output, err := tools.SearchWebOutput(searchInput)
	if err != nil {
		return "", err
	}
	return toJSON(output)
}

// normalizeDomains lowercases and trims domain names for consistent matching.
func optionalStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// normalizeDomains implements the normalize domains operation.
func normalizeDomains(domains []string) []string {
	if len(domains) == 0 {
		return nil
	}
	normed := make([]string, 0, len(domains))
	seen := make(map[string]bool)
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" || seen[d] {
			continue
		}
		normed = append(normed, d)
		seen[d] = true
	}
	return normed
}

// filterSearchResults filters search results based on allowed/blocked domain lists.
func filterSearchResults(results []tools.SearchResult, allowedDomains, blockedDomains []string) []tools.SearchResult {
	if len(allowedDomains) == 0 && len(blockedDomains) == 0 {
		return results
	}

	var filtered []tools.SearchResult
	for _, r := range results {
		domain := extractDomain(r.URL)
		if domain == "" {
			continue // skip results with unparseable URLs
		}

		// Check blocked domains first (deny takes precedence).
		blocked := false
		for _, bd := range blockedDomains {
			if domainMatches(domain, bd) {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}

		// If allowed domains are specified, only keep matching ones.
		if len(allowedDomains) > 0 {
			matched := false
			for _, ad := range allowedDomains {
				if domainMatches(domain, ad) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}

		filtered = append(filtered, r)
	}
	return filtered
}

// extractDomain extracts the host portion from a URL.
func extractDomain(url string) string {
	schemeEnd := strings.Index(url, "://")
	if schemeEnd < 0 {
		schemeEnd = -1 // treat as no scheme (e.g., example.com/path)
	} else {
		schemeEnd += 3
	}
	hostStart := schemeEnd
	pathIdx := strings.IndexByte(url[hostStart:], '/')
	if pathIdx >= 0 {
		return url[hostStart : hostStart+pathIdx]
	}
	return url[hostStart:]
}

// domainMatches checks if a domain matches an allowed/blocked pattern.
func domainMatches(domain, pattern string) bool {
	if domain == pattern {
		return true
	}
	// Subdomain matching: "*.example.com" matches "sub.example.com"
	if strings.HasPrefix(pattern, "*.") {
		parent := pattern[2:]
		if strings.HasSuffix(domain, "."+parent) || domain == parent {
			return true
		}
	}
	// Wildcard suffix: if pattern starts with ".", match as subdomain.
	if strings.HasPrefix(pattern, ".") {
		parent := pattern[1:]
		if strings.HasSuffix(domain, "."+parent) || domain == parent {
			return true
		}
	}
	return false
}

// handleReadFileBuiltin handles read_file tool calls.
func handleReadFileBuiltin(input string) (string, error) {
	var params struct {
		Path   string `json:"path"`
		Offset *int   `json:"offset,omitempty"`
		Limit  *int   `json:"limit,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Path = input
	}
	if params.Path == "" {
		return "", fmt.Errorf("read_file requires a path")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.ReadFile(params.Path, params.Offset, params.Limit)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleWriteFileBuiltin handles write_file tool calls.
func handleWriteFileBuiltin(input string) (string, error) {
	var params struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid write_file input: %w", err)
	}
	if params.Path == "" {
		return "", fmt.Errorf("write_file requires a path")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.WriteFile(params.Path, params.Content)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleEditFileBuiltin handles edit_file tool calls.
func handleEditFileBuiltin(input string) (string, error) {
	var params struct {
		Path       string `json:"path"`
		OldString  string `json:"old_string"`
		NewString  string `json:"new_string"`
		ReplaceAll bool   `json:"replace_all,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid edit_file input: %w", err)
	}
	if params.Path == "" {
		return "", fmt.Errorf("edit_file requires a path")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.EditFile(params.Path, params.OldString, params.NewString, params.ReplaceAll)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleGlobSearchBuiltin handles glob_search tool calls.
func handleGlobSearchBuiltin(input string) (string, error) {
	var params struct {
		Pattern string  `json:"pattern"`
		Path    *string `json:"path,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Pattern = input
	}
	if params.Pattern == "" {
		return "", fmt.Errorf("glob_search requires a pattern")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.GlobFiles(params.Pattern, params.Path)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleGrepSearchBuiltin handles grep_search tool calls.
func handleGrepSearchBuiltin(input string) (string, error) {
	var grepInput tools.GrepSearchInput
	if err := json.Unmarshal([]byte(input), &grepInput); err != nil {
		grepInput.Pattern = input
	}
	if grepInput.Pattern == "" {
		return "", fmt.Errorf("grep_search requires a pattern")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	policy := applySearchPolicyToGrepInput(cwd, &grepInput)
	out, err := ops.GrepSearch(&grepInput)
	if err != nil {
		return "", err
	}
	applySearchPolicyToGrepOutput(policy, out)
	result, _ := toJSON(out)
	return result, nil
}

// handleRgBuiltin handles rg tool calls using the same workspace-safe search
// implementation as grep_search.
func handleRgBuiltin(input string) (string, error) {
	return handleGrepSearchBuiltin(input)
}

// handleWebFetchBuiltin handles web_fetch tool calls.
func handleWebFetchBuiltin(input string) (string, error) {
	var params struct {
		URL    string `json:"url"`
		Prompt string `json:"prompt,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.URL = input
	}
	if params.URL == "" {
		return "", fmt.Errorf("web_fetch requires a url")
	}
	fetched, err := tools.FetchURL(params.URL, 30*time.Second)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(fetched)
	return result, nil
}

// handleTodoWriteBuiltin handles todo write tool calls.
func handleTodoWriteBuiltin(input string) (string, error) {
	return executeTodoWrite("", input)
}

// handleSleepBuiltin handles sleep tool calls.
func handleSleepBuiltin(input string) (string, error) {
	var params struct {
		DurationMs int `json:"duration_ms"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.DurationMs = 0
		// try to parse as integer from raw input
		fmt.Sscanf(input, "%d", &params.DurationMs)
	}
	if params.DurationMs <= 0 || params.DurationMs > 300000 {
		return "", fmt.Errorf("invalid duration_ms: %d (must be between 1 and 300000)", params.DurationMs)
	}
	duration := time.Duration(params.DurationMs) * time.Millisecond
	time.Sleep(duration)
	result, _ := toJSON(map[string]interface{}{
		"status":      "slept",
		"duration_ms": params.DurationMs,
	})
	return result, nil
}

// handleEnterPlanModeBuiltin enables planning mode.
func handleEnterPlanModeBuiltin(_ string) (string, error) {
	cwd, _ := os.Getwd()
	state, err := config.SetPlanModeInSettings(cwd, true, config.PermissionWorkspaceWrite)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(map[string]interface{}{
		"status":                   "plan_mode_enabled",
		"active":                   state.Enabled,
		"permission_mode":          PermissionReadOnly,
		"previous_permission_mode": runtimePermissionModeFromConfigState(state.PreviousPermissionMode),
		"settings_path":            state.SettingsPath,
	})
	return result, nil
}

// handleExitPlanModeBuiltin disables planning mode.
func handleExitPlanModeBuiltin(_ string) (string, error) {
	cwd, _ := os.Getwd()
	state, err := config.SetPlanModeInSettings(cwd, false, config.PermissionWorkspaceWrite)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(map[string]interface{}{
		"status":          "plan_mode_disabled",
		"active":          state.Enabled,
		"permission_mode": runtimePermissionModeFromConfig(state.ActivePermissionMode),
		"settings_path":   state.SettingsPath,
	})
	return result, nil
}

// handleStructuredOutputBuiltin returns structured output.
func handleStructuredOutputBuiltin(input string) (string, error) {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(input), &data); err != nil {
		data = map[string]interface{}{"raw": input}
	}
	result, _ := toJSON(data)
	return result, nil
}
