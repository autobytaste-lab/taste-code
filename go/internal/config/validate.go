package config

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// ConfigValidationError represents a single configuration error with location info.
type ConfigValidationError struct {
	Path    string // file path
	Line    int    // line number in the file (0 if unknown)
	Field   string // dotted field path (e.g., "hooks.PreToolUse")
	Message string // human-readable error message
	Suggest *string // suggested correction for typos
}

func (e ConfigValidationError) Error() string {
	var b strings.Builder
	if e.Path != "" {
		b.WriteString(e.Path)
	}
	if e.Line > 0 {
		fmt.Fprintf(&b, ":%d", e.Line)
	}
	if e.Field != "" {
		fmt.Fprintf(&b, ": %s", e.Field)
	}
	b.WriteString(": ")
	b.WriteString(e.Message)
	if e.Suggest != nil && *e.Suggest != "" {
		fmt.Fprintf(&b, " (did you mean %q?)", *e.Suggest)
	}
	return b.String()
}

// ConfigValidationResult holds the outcome of validating a config file.
type ConfigValidationResult struct {
	Errors    []ConfigValidationError
	Warnings  []string
}

func (r ConfigValidationResult) IsOK() bool {
	return len(r.Errors) == 0
}

// KnownTopLevelKeys lists all recognized top-level configuration keys.
var KnownTopLevelKeys = map[string]bool{
	"model":              true,
	"systemPrompt":       true,
	"temperature":        true,
	"baseURL":            true,
	"defaultProvider":    true,
	"compaction":         true,
	"aliases":            true,
	"permissionMode":     true,
	"permissions":        true,
	"sandbox":            true,
	"hooks":              true,
	"plugins":            true,
	"enabledPlugins":     true,
	"mcpServers":         true,
	"providerFallbacks":  true,
	"trustedRoots":       true,
	"oauth":              true,
}

// KnownHookKeys lists recognized hook field names.
var KnownHookKeys = map[string]bool{
	"pre_tool_use":          true,
	"PreToolUse":            true,
	"post_tool_use":         true,
	"PostToolUse":           true,
	"post_tool_use_failure": true,
	"PostToolUseFailure":    true,
}

// KnownPermissionKeys lists recognized permission field names.
var KnownPermissionKeys = map[string]bool{
	"defaultMode":   true,
	"allow":         true,
	"deny":          true,
	"ask":           true,
}

// KnownSandboxKeys lists recognized sandbox field names.
var KnownSandboxKeys = map[string]bool{
	"enabled":               true,
	"namespace_restrictions": true,
	"network_isolation":     true,
	"filesystem_mode":       true,
	"allowed_mounts":        true,
}

// KnownPluginKeys lists recognized plugin field names.
var KnownPluginKeys = map[string]bool{
	"enabled":              true,
	"external_directories": true,
	"install_root":         true,
	"registry_path":        true,
	"bundled_root":         true,
	"max_output_tokens":    true,
}

// KnownProviderFallbackKeys lists recognized provider fallback field names.
var KnownProviderFallbackKeys = map[string]bool{
	"primary":   true,
	"fallbacks": true,
}

// KnownMcpServerTypeKeys lists recognized MCP server config keys.
var KnownMcpServerTypeKeys = map[string]bool{
	"type":            true,
	"url":             true,
	"command":         true,
	"args":            true,
	"env":             true,
	"headers":         true,
	"headers_helper":  true,
	"name":            true,
	"id":              true,
}

// KnownMcpOAuthKeys lists recognized MCP OAuth field names.
var KnownMcpOAuthKeys = map[string]bool{
	"client_id":               true,
	"callback_port":           true,
	"auth_server_metadata_url": true,
	"xaa":                     true,
}

// ValidateConfigFile validates a parsed config object against known schema keys.
// It returns errors for unknown top-level keys and type mismatches for known keys.
func ValidateConfigFile(parsed map[string]interface{}, source string, path string) ConfigValidationResult {
	var result ConfigValidationResult

	for key, value := range parsed {
		if !KnownTopLevelKeys[key] {
			suggestion := suggestKey(key, KnownTopLevelKeys)
			err := ConfigValidationError{
				Path:  path,
				Field: "",
				Message: fmt.Sprintf("unknown top-level key %q", key),
				Suggest: func() *string { s := suggestion; return &s }(),
			}
			result.Errors = append(result.Errors, err)
			continue
		}

		switch key {
		case "hooks":
			result.merge(validateHooksField(value, path))
		case "permissions":
			result.merge(validatePermissionsField(value, path))
		case "sandbox":
			result.merge(validateSandboxField(value, path))
		case "plugins", "enabledPlugins":
			result.merge(validatePluginField(value, key, path))
		case "mcpServers":
			result.merge(validateMcpServersField(value, path))
		case "providerFallbacks":
			result.merge(validateProviderFallbacksField(value, path))
		case "aliases":
			result.merge(validateAliasesField(value, path))
		case "compaction":
			result.merge(validateCompactionField(value, path))
		case "trustedRoots":
			result.merge(validateTrustedRootsField(value, path))
		case "oauth":
			result.merge(validateOAuthField(value, path))
		default:
			// model, systemPrompt, temperature, baseURL, defaultProvider — scalar types are fine
		}
	}

	return result
}

func (r *ConfigValidationResult) merge(other ConfigValidationResult) {
	r.Errors = append(r.Errors, other.Errors...)
	r.Warnings = append(r.Warnings, other.Warnings...)
}

// validateHooksField checks that hooks values are arrays of strings.
func validateHooksField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "hooks",
			Message: "expected hooks to be an object",
		})
		return result
	}

	for key := range obj {
		if !KnownHookKeys[key] {
			suggestion := suggestKey(key, KnownHookKeys)
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("hooks.%s", key),
				Message: "unknown hook field",
				Suggest: func() *string { s := suggestion; return &s }(),
			})
			continue
		}

		if arr, ok := obj[key].([]interface{}); !ok {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("hooks.%s", key),
				Message: "must be an array of strings",
			})
		} else {
			for i, item := range arr {
				if _, ok := item.(string); !ok {
					result.Errors = append(result.Errors, ConfigValidationError{
						Path:    path,
						Field:   fmt.Sprintf("hooks.%s[%d]", key, i),
						Message: "array elements must be strings",
					})
				}
			}
		}
	}

	return result
}

// validatePermissionsField checks permission rules.
func validatePermissionsField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "permissions",
			Message: "expected permissions to be an object",
		})
		return result
	}

	for key := range obj {
		if !KnownPermissionKeys[key] {
			suggestion := suggestKey(key, KnownPermissionKeys)
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("permissions.%s", key),
				Message: "unknown permission field",
				Suggest: func() *string { s := suggestion; return &s }(),
			})
			continue
		}

		if arr, ok := obj[key].([]interface{}); !ok {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("permissions.%s", key),
				Message: "must be an array of strings",
			})
		} else {
			for i, item := range arr {
				if _, ok := item.(string); !ok {
					result.Errors = append(result.Errors, ConfigValidationError{
						Path:    path,
						Field:   fmt.Sprintf("permissions.%s[%d]", key, i),
						Message: "array elements must be strings",
					})
				}
			}
		}
	}

	return result
}

// validateSandboxField checks sandbox config.
func validateSandboxField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "sandbox",
			Message: "expected sandbox to be an object",
		})
		return result
	}

	for key := range obj {
		if !KnownSandboxKeys[key] {
			suggestion := suggestKey(key, KnownSandboxKeys)
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("sandbox.%s", key),
				Message: "unknown sandbox field",
				Suggest: func() *string { s := suggestion; return &s }(),
			})
			continue
		}

		switch key {
		case "enabled", "namespace_restrictions", "network_isolation":
			if _, ok := obj[key].(bool); !ok && obj[key] != nil {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("sandbox.%s", key),
					Message: "must be a boolean",
				})
			}
		case "filesystem_mode":
			if s, ok := obj[key].(string); !ok || (s != "off" && s != "workspace-only" && s != "allow-list") {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("sandbox.%s", key),
					Message: "must be one of: off, workspace-only, allow-list",
				})
			}
		case "allowed_mounts":
			if arr, ok := obj[key].([]interface{}); !ok {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("sandbox.%s", key),
					Message: "must be an array of strings",
				})
			} else {
				for i, item := range arr {
					if _, ok := item.(string); !ok {
						result.Errors = append(result.Errors, ConfigValidationError{
							Path:    path,
							Field:   fmt.Sprintf("sandbox.%s[%d]", key, i),
							Message: "array elements must be strings",
						})
					}
				}
			}
		}
	}

	return result
}

// validatePluginField checks plugin config.
func validatePluginField(value interface{}, key string, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   key,
			Message: "expected plugins to be an object",
		})
		return result
	}

	for k := range obj {
		if !KnownPluginKeys[k] && !strings.HasSuffix(k, "@builtin") && !strings.HasSuffix(k, "@external") {
			suggestion := suggestKey(k, KnownPluginKeys)
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("%s.%s", key, k),
				Message: "unknown plugin field (or unexpected plugin ID format)",
				Suggest: func() *string { s := suggestion; return &s }(),
			})
			continue
		}

		// Plugin IDs like "tool-guard@builtin" are valid keys in enabledPlugins
		if k == "enabled" || strings.HasSuffix(k, "@builtin") || strings.HasSuffix(k, "@external") {
			// These are plugin ID keys — values should be booleans
			continue
		}

		switch k {
		case "max_output_tokens":
			if _, ok := obj[k].(float64); !ok && obj[k] != nil {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("%s.%s", key, k),
					Message: "must be a non-negative integer",
				})
			}
		default:
			if _, ok := obj[k].(string); !ok && obj[k] != nil {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("%s.%s", key, k),
					Message: "must be a string",
				})
			}
		}
	}

	return result
}

// validateMcpServersField checks MCP server configurations.
func validateMcpServersField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "mcpServers",
			Message: "expected mcpServers to be an object",
		})
		return result
	}

	for serverName, serverVal := range obj {
		serverObj, ok := serverVal.(map[string]interface{})
		if !ok {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("mcpServers.%s", serverName),
				Message: "expected MCP server config to be an object",
			})
			continue
		}

		for key := range serverObj {
			if !KnownMcpServerTypeKeys[key] && key != "oauth" {
				suggestion := suggestKey(key, KnownMcpServerTypeKeys)
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("mcpServers.%s.%s", serverName, key),
					Message: "unknown MCP server field",
					Suggest: func() *string { s := suggestion; return &s }(),
				})
			}
		}

		// Validate oauth sub-config if present
		if oauthVal, ok := serverObj["oauth"]; ok {
			result.merge(validateMcpOAuthField(oauthVal, fmt.Sprintf("mcpServers.%s.oauth", serverName), path))
		}

		// Validate required fields based on type
		serverType, _ := serverObj["type"].(string)
		if serverType == "" {
			// Infer: if url present → http, else stdio
			if _, hasURL := serverObj["url"]; hasURL {
				serverType = "http"
			} else {
				serverType = "stdio"
			}
		}

		switch serverType {
		case "stdio":
			if _, hasCmd := serverObj["command"]; !hasCmd {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("mcpServers.%s", serverName),
					Message: "missing required field 'command' for stdio server",
				})
			}
		case "http", "sse":
			if _, hasURL := serverObj["url"]; !hasURL {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("mcpServers.%s", serverName),
					Message: "missing required field 'url' for remote MCP server",
				})
			}
		case "ws":
			if _, hasURL := serverObj["url"]; !hasURL {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("mcpServers.%s", serverName),
					Message: "missing required field 'url' for WebSocket MCP server",
				})
			}
		case "sdk":
			if _, hasName := serverObj["name"]; !hasName {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("mcpServers.%s", serverName),
					Message: "missing required field 'name' for SDK MCP server",
				})
			}
		case "claudeai-proxy":
			if _, hasURL := serverObj["url"]; !hasURL {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("mcpServers.%s", serverName),
					Message: "missing required field 'url' for managed-proxy MCP server",
				})
			}
			if _, hasID := serverObj["id"]; !hasID {
				result.Errors = append(result.Errors, ConfigValidationError{
					Path:    path,
					Field:   fmt.Sprintf("mcpServers.%s", serverName),
					Message: "missing required field 'id' for managed-proxy MCP server",
				})
			}
		default:
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("mcpServers.%s.type", serverName),
				Message: fmt.Sprintf("unsupported MCP server type %q", serverType),
			})
		}
	}

	return result
}

// validateMcpOAuthField checks MCP OAuth configuration.
func validateMcpOAuthField(value interface{}, fieldPath string, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   fieldPath,
			Message: "expected oauth to be an object",
		})
		return result
	}

	for key := range obj {
		if !KnownMcpOAuthKeys[key] {
			suggestion := suggestKey(key, KnownMcpOAuthKeys)
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("%s.%s", fieldPath, key),
				Message: "unknown MCP OAuth field",
				Suggest: func() *string { s := suggestion; return &s }(),
			})
		}
	}

	return result
}

// validateProviderFallbacksField checks provider fallback config.
func validateProviderFallbacksField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "providerFallbacks",
			Message: "expected providerFallbacks to be an object",
		})
		return result
	}

	for key := range obj {
		if !KnownProviderFallbackKeys[key] {
			suggestion := suggestKey(key, KnownProviderFallbackKeys)
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("providerFallbacks.%s", key),
				Message: "unknown provider fallback field",
				Suggest: func() *string { s := suggestion; return &s }(),
			})
		}
	}

	return result
}

// validateAliasesField checks that aliases is a string-to-string map.
func validateAliasesField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "aliases",
			Message: "expected aliases to be an object",
		})
		return result
	}

	for key, val := range obj {
		if _, ok := val.(string); !ok && val != nil {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("aliases.%s", key),
				Message: "alias values must be strings",
			})
		}
	}

	return result
}

// validateCompactionField checks compaction config.
func validateCompactionField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "compaction",
			Message: "expected compaction to be an object",
		})
		return result
	}

	for key := range obj {
		if _, ok := obj[key].(float64); !ok && obj[key] != nil {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("compaction.%s", key),
				Message: "must be a number",
			})
		}
	}

	return result
}

// validateTrustedRootsField checks that trustedRoots is an array of strings.
func validateTrustedRootsField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	arr, ok := value.([]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "trustedRoots",
			Message: "must be an array of strings",
		})
		return result
	}

	for i, item := range arr {
		if _, ok := item.(string); !ok {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("trustedRoots[%d]", i),
				Message: "array elements must be strings",
			})
		}
	}

	return result
}

// validateOAuthField checks OAuth client configuration.
func validateOAuthField(value interface{}, path string) ConfigValidationResult {
	var result ConfigValidationResult

	obj, ok := value.(map[string]interface{})
	if !ok {
		result.Errors = append(result.Errors, ConfigValidationError{
			Path:    path,
			Field:   "oauth",
			Message: "expected oauth to be an object",
		})
		return result
	}

	requiredFields := []string{"client_id", "authorize_url", "token_url"}
	for _, field := range requiredFields {
		if val, ok := obj[field]; !ok || (val != nil && val.(string) == "") {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("oauth.%s", field),
				Message: "required field",
			})
		} else if _, ok := obj[field].(string); !ok && obj[field] != nil {
			result.Errors = append(result.Errors, ConfigValidationError{
				Path:    path,
				Field:   fmt.Sprintf("oauth.%s", field),
				Message: "must be a string",
			})
		}
	}

	return result
}

// suggestKey returns the closest matching key from knownKeys using Levenshtein distance.
func suggestKey(input string, knownKeys map[string]bool) string {
	best := ""
	bestDist := int(^uint(0) >> 1) // max int

	for known := range knownKeys {
		dist := levenshteinDistance(input, known)
		if dist < bestDist {
			bestDist = dist
			best = known
		}
	}

	// Only suggest if the distance is small enough (at most 2 edits for short strings, 3 for longer)
	maxDist := len(input) / 2 + 1
	if maxDist < 2 {
		maxDist = 2
	}
	if bestDist <= maxDist && best != "" {
		return best
	}

	return ""
}

// levenshteinDistance computes the edit distance between two strings.
func levenshteinDistance(a, b string) int {
	la := len(a)
	lb := len(b)

	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	// Use a single slice for space optimization
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)

	for j := 0; j <= lb; j++ {
		prev[j] = j
	}

	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min3(
				prev[j]+1,      // deletion
				curr[j-1]+1,    // insertion
				prev[j-1]+cost, // substitution
			)
		}
		prev, curr = curr, prev
	}

	return prev[lb]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

// ParseConfigFileWithValidation parses JSON from a file and validates it.
// Returns the parsed object, validation result, and any error.
func ParseConfigFileWithValidation(data []byte) (map[string]interface{}, ConfigValidationResult, error) {
	var parsed map[string]interface{}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, ConfigValidationResult{}, fmt.Errorf("parse JSON: %w", err)
	}

	result := ValidateConfigFile(parsed, "", "")
	return parsed, result, nil
}

// CountErrors returns the total number of errors across all config entries.
func CountErrors(results []ConfigValidationResult) int {
	total := 0
	for _, r := range results {
		total += len(r.Errors)
	}
	return total
}

// FormatErrors formats validation errors for display to the user.
func FormatErrors(results []ConfigValidationResult) string {
	var b strings.Builder
	for i, r := range results {
		if len(r.Errors) == 0 && len(r.Warnings) == 0 {
			continue
		}
		if i > 0 {
			b.WriteString("\n")
		}
		for _, err := range r.Errors {
			fmt.Fprintf(&b, "error: %s\n", err.Error())
		}
		for _, warn := range r.Warnings {
			fmt.Fprintf(&b, "warning: %s\n", warn)
		}
	}
	return b.String()
}

// IsLegacyConfig checks if a path looks like a legacy config file.
func IsLegacyConfig(path string) bool {
	base := filepath.Base(path)
	return base == ".tastecode.json" || base == ".claude.json"
}
