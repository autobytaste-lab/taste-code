// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ConfigDiagnostic detects unknown/wrong-type/deprecated fields in settings.json with actionable suggestions for each diagnostic kind.
package runtime

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ConfigDiagnostic represents a diagnostic emitted when a config file contains a suspect field.
type ConfigDiagnostic struct {
	Path        string  `json:"path"`
	Field       string  `json:"field"`
	Line        *int    `json:"line,omitempty"`
	Kind        int     `json:"kind"`
	Suggestion  *string `json:"suggestion,omitempty"`  // for UnknownKey
	Expected    string  `json:"expected,omitempty"`    // for WrongType
	Got         string  `json:"got,omitempty"`         // for WrongType
	Replacement string  `json:"replacement,omitempty"` // for Deprecated
}

const (
	DiagnosticUnknownKey = iota
	DiagnosticWrongType
	DiagnosticDeprecated
)

// ConfigDiagnostic.String returns the string representation used for display and logging.
func (d ConfigDiagnostic) String() string {
	var location string
	if d.Line != nil {
		location = fmt.Sprintf(" (line %d)", *d.Line)
	}
	switch d.Kind {
	case DiagnosticUnknownKey:
		return fmt.Sprintf("%s: unknown key \"%s\"%s", d.Path, d.Field, location)
	case DiagnosticWrongType:
		return fmt.Sprintf("%s: field \"%s\" must be %s, got %s%s", d.Path, d.Field, d.Expected, d.Got, location)
	case DiagnosticDeprecated:
		return fmt.Sprintf("%s: field \"%s\" is deprecated%s. Use \"%s\" instead", d.Path, d.Field, location, d.Replacement)
	default:
		return fmt.Sprintf("%s: %s%s", d.Path, d.Field, location)
	}
}

// ValidationResult is the result of validating a single config file.
type ValidationResult struct {
	Errors   []ConfigDiagnostic `json:"errors"`
	Warnings []ConfigDiagnostic `json:"warnings"`
}

// ValidationResult.IsOk reports whether ok for the ValidationResult receiver.
func (r *ValidationResult) IsOk() bool {
	return len(r.Errors) == 0
}

// FieldSpec describes an expected config field.
type FieldSpec struct {
	Name     string
	Expected FieldType
}

type FieldType int

const (
	FieldString      FieldType = iota // a string
	FieldBool                         // a boolean
	FieldObject                       // an object
	FieldStringArray                  // an array of strings
	FieldNumber                       // a number
)

// FieldType.Label implements the label operation for the FieldType receiver.
func (t FieldType) Label() string {
	switch t {
	case FieldString:
		return "a string"
	case FieldBool:
		return "a boolean"
	case FieldObject:
		return "an object"
	case FieldStringArray:
		return "an array of strings"
	case FieldNumber:
		return "a number"
	default:
		return "unknown type"
	}
}

// FieldType.Matches implements the matches operation for the FieldType receiver.
func (t FieldType) Matches(value interface{}) bool {
	switch t {
	case FieldString:
		_, ok := value.(string)
		return ok
	case FieldBool:
		_, ok := value.(bool)
		return ok
	case FieldObject:
		_, ok := value.(map[string]interface{})
		return ok
	case FieldStringArray:
		arr, ok := value.([]interface{})
		if !ok {
			return false
		}
		for _, v := range arr {
			if _, ok := v.(string); !ok {
				return false
			}
		}
		return true
	case FieldNumber:
		_, ok := value.(float64) // JSON numbers are float64 in Go.
		return ok
	default:
		return false
	}
}

// jsonTypeLabel implements the json type label operation.
func jsonTypeLabel(value interface{}) string {
	switch value.(type) {
	case nil:
		return "null"
	case bool:
		return "a boolean"
	case float64, int:
		return "a number"
	case string:
		return "a string"
	case []interface{}:
		return "an array"
	case map[string]interface{}:
		return "an object"
	default:
		return "unknown"
	}
}

// DeprecatedField describes a deprecated config field.
type DeprecatedField struct {
	Name        string
	Replacement string
}

var topLevelFields = []FieldSpec{
	{"$schema", FieldString},
	{"model", FieldString},
	{"defaultProvider", FieldString},
	{"baseURL", FieldString},
	{"api", FieldString},
	{"openAIAPI", FieldString},
	{"openaiAPI", FieldString},
	{"openai_api", FieldString},
	{"conversationDisplay", FieldString},
	{"conversation_display", FieldString},
	{"chatDisplay", FieldString},
	{"chat_display", FieldString},
	{"auth", FieldString},
	{"authMode", FieldString},
	{"auth_mode", FieldString},
	{"oauthProvider", FieldString},
	{"oauth_provider", FieldString},
	{"oauthTokenEnv", FieldString},
	{"oauth_token_env", FieldString},
	{"oauthTokenPath", FieldString},
	{"oauth_token_path", FieldString},
	{"hooks", FieldObject},
	{"permissions", FieldObject},
	{"permissionMode", FieldString},
	{"planMode", FieldObject},
	{"mcpServers", FieldObject},
	{"lspServers", FieldObject},
	{"oauth", FieldObject},
	{"enabledPlugins", FieldObject},
	{"plugins", FieldObject},
	{"sandbox", FieldObject},
	{"env", FieldObject},
	{"aliases", FieldObject},
	{"providerFallbacks", FieldObject},
	{"modelCapabilities", FieldObject},
	{"providers", FieldObject},
	{"models", FieldObject},
	{"agentModelRouting", FieldObject},
	{"httpClient", FieldObject},
	{"trustedRoots", FieldStringArray},
}

var hooksFields = []FieldSpec{
	{"PreToolUse", FieldStringArray},
	{"PostToolUse", FieldStringArray},
	{"PostToolUseFailure", FieldStringArray},
}

var permissionsFields = []FieldSpec{
	{"defaultMode", FieldString},
	{"allow", FieldStringArray},
	{"deny", FieldStringArray},
	{"ask", FieldStringArray},
}

var planModeFields = []FieldSpec{
	{"enabled", FieldBool},
	{"previousPermissionMode", FieldString},
}

var pluginsFields = []FieldSpec{
	{"enabled", FieldObject},
	{"externalDirectories", FieldStringArray},
	{"installRoot", FieldString},
	{"registryPath", FieldString},
	{"bundledRoot", FieldString},
	{"maxOutputTokens", FieldNumber},
}

var httpClientFields = []FieldSpec{
	{"timeoutMs", FieldNumber},
	{"timeout_ms", FieldNumber},
}

var sandboxFields = []FieldSpec{
	{"enabled", FieldBool},
	{"namespace_restrictions", FieldBool},
	{"namespaceRestrictions", FieldBool},
	{"network_isolation", FieldBool},
	{"networkIsolation", FieldBool},
	{"filesystem_mode", FieldString},
	{"filesystemMode", FieldString},
	{"allowed_mounts", FieldStringArray},
	{"allowedMounts", FieldStringArray},
}

var oauthFields = []FieldSpec{
	{"clientId", FieldString},
	{"authorizeUrl", FieldString},
	{"tokenUrl", FieldString},
	{"callbackPort", FieldNumber},
	{"manualRedirectUrl", FieldString},
	{"scopes", FieldStringArray},
}

var agentModelRoutingFields = []FieldSpec{
	{"enabled", FieldBool},
	{"defaultProfile", FieldString},
	{"default_profile", FieldString},
	{"localFirst", FieldBool},
	{"local_first", FieldBool},
	{"fallbackPolicy", FieldString},
	{"fallback_policy", FieldString},
	{"maxFallbacks", FieldNumber},
	{"max_fallbacks", FieldNumber},
	{"healthCacheTTLSeconds", FieldNumber},
	{"health_cache_ttl_seconds", FieldNumber},
	{"responsibilities", FieldObject},
}

var deprecatedFields = []DeprecatedField{
	{"permissionMode", "permissions.defaultMode"},
	{"enabledPlugins", "plugins.enabled"},
}

// findKeyLine implements the find key line operation.
func findKeyLine(source, key string) *int {
	needle := fmt.Sprintf("\"%s\"", key)
	searchStart := 0
	for searchStart < len(source) {
		idx := strings.Index(source[searchStart:], needle)
		if idx == -1 {
			break
		}
		absolute := searchStart + idx
		after := absolute + len(needle)
		// Verify next non-whitespace is ':'.
		rest := source[after:]
		for i := 0; i < len(rest); i++ {
			c := rest[i]
			if c > ' ' { // not whitespace.
				if c == ':' {
					// Count newlines before absolute to get line number (1-based).
					line := 0
					for i2 := range source[:absolute] {
						if source[i2] == '\n' {
							line++
						}
					}
					result := line + 1
					return &result
				}
				break
			}
		}
		searchStart = after
	}
	return nil
}

// validateObjectKeys implements the validate object keys operation.
func validateObjectKeys(
	object map[string]interface{},
	knownFields []FieldSpec,
	prefix, source, pathDisplay string,
) *ValidationResult {
	result := &ValidationResult{}

	knownNames := make([]string, len(knownFields))
	for i, f := range knownFields {
		knownNames[i] = f.Name
	}

	for key, value := range object {
		fieldPath := key
		if prefix != "" {
			fieldPath = fmt.Sprintf("%s.%s", prefix, key)
		}

		specFound := false
		for _, spec := range knownFields {
			if spec.Name == key {
				specFound = true
				// Type check.
				if !spec.Expected.Matches(value) {
					line := findKeyLine(source, key)
					result.Errors = append(result.Errors, ConfigDiagnostic{
						Path:     pathDisplay,
						Field:    fieldPath,
						Line:     line,
						Kind:     DiagnosticWrongType,
						Expected: spec.Expected.Label(),
						Got:      jsonTypeLabel(value),
					})
				}
				break
			}
		}

		if !specFound {
			// Check deprecated.
			isDeprecated := false
			for _, d := range deprecatedFields {
				if d.Name == key {
					isDeprecated = true
					break
				}
			}
			if !isDeprecated {
				// Unknown key.
				suggestion := suggestField(key, knownNames)
				line := findKeyLine(source, key)
				result.Errors = append(result.Errors, ConfigDiagnostic{
					Path:       pathDisplay,
					Field:      fieldPath,
					Line:       line,
					Kind:       DiagnosticUnknownKey,
					Suggestion: suggestion,
				})
			}
		}
	}

	return result
}

// suggestField implements the suggest field operation.
func suggestField(input string, candidates []string) *string {
	inputLower := strings.ToLower(input)
	var bestDist int = -1
	var bestName string
	for _, candidate := range candidates {
		dist := simpleEditDistance(inputLower, strings.ToLower(candidate))
		if dist <= 3 && (bestDist == -1 || dist < bestDist) {
			bestDist = dist
			bestName = candidate
		}
	}
	if bestDist >= 0 {
		return &bestName
	}
	return nil
}

// simpleEditDistance implements the simple edit distance operation.
func simpleEditDistance(left, right string) int {
	leftRunes := []rune(left)
	rightRunes := []rune(right)
	if len(leftRunes) == 0 {
		return len(rightRunes)
	}
	if len(rightRunes) == 0 {
		return len(leftRunes)
	}

	previous := make([]int, len(rightRunes)+1)
	current := make([]int, len(rightRunes)+1)
	for i := range previous {
		previous[i] = i
	}

	for leftIndex, leftChar := range leftRunes {
		current[0] = leftIndex + 1
		for rightIndex, rightChar := range rightRunes {
			cost := 0
			if leftChar != rightChar {
				cost = 1
			}
			val := previous[rightIndex+1] + 1
			if v := current[rightIndex] + 1; v < val {
				val = v
			}
			if v := previous[rightIndex] + cost; v < val {
				val = v
			}
			current[rightIndex+1] = val
		}
		copy(previous, current)
	}

	return previous[len(rightRunes)]
}

// ValidateConfigFile validates config file.
func ValidateConfigFile(
	object map[string]interface{},
	source string,
	filePath string,
) *ValidationResult {
	pathDisplay := filePath
	result := validateObjectKeys(object, topLevelFields, "", source, pathDisplay)

	// Check deprecated fields.
	for _, dep := range deprecatedFields {
		if _, ok := object[dep.Name]; ok {
			line := findKeyLine(source, dep.Name)
			result.Warnings = append(result.Warnings, ConfigDiagnostic{
				Path:        pathDisplay,
				Field:       dep.Name,
				Line:        line,
				Kind:        DiagnosticDeprecated,
				Replacement: dep.Replacement,
			})
		}
	}

	// Validate known nested objects.
	if hooks, ok := object["hooks"].(map[string]interface{}); ok {
		sub := validateObjectKeys(hooks, hooksFields, "hooks", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}
	if perms, ok := object["permissions"].(map[string]interface{}); ok {
		sub := validateObjectKeys(perms, permissionsFields, "permissions", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}
	if planMode, ok := object["planMode"].(map[string]interface{}); ok {
		sub := validateObjectKeys(planMode, planModeFields, "planMode", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}
	if plugins, ok := object["plugins"].(map[string]interface{}); ok {
		sub := validateObjectKeys(plugins, pluginsFields, "plugins", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}
	if httpClient, ok := object["httpClient"].(map[string]interface{}); ok {
		sub := validateObjectKeys(httpClient, httpClientFields, "httpClient", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}
	if routing, ok := object["agentModelRouting"].(map[string]interface{}); ok {
		sub := validateObjectKeys(routing, agentModelRoutingFields, "agentModelRouting", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}
	if sandbox, ok := object["sandbox"].(map[string]interface{}); ok {
		sub := validateObjectKeys(sandbox, sandboxFields, "sandbox", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}
	if oauthObj, ok := object["oauth"].(map[string]interface{}); ok {
		sub := validateObjectKeys(oauthObj, oauthFields, "oauth", source, pathDisplay)
		result.Errors = append(result.Errors, sub.Errors...)
		result.Warnings = append(result.Warnings, sub.Warnings...)
	}

	return result
}

// CheckUnsupportedFormat implements the check unsupported format operation.
func CheckUnsupportedFormat(filePath string) error {
	ext := filepath.Ext(filePath)
	if strings.EqualFold(ext, ".toml") {
		return fmt.Errorf("%s: TOML config files are not supported. Use JSON (settings.json or go/config.json) instead", filePath)
	}
	return nil
}

// FormatDiagnostics formats all diagnostics into a human-readable report.
func FormatDiagnostics(result *ValidationResult) string {
	var lines []string
	for _, w := range result.Warnings {
		lines = append(lines, fmt.Sprintf("warning: %s", w))
	}
	for _, e := range result.Errors {
		lines = append(lines, fmt.Sprintf("error: %s", e))
	}
	return strings.Join(lines, "\n")
}
