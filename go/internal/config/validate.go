// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// DiagnosticKind enum (UnknownKey/WrongType/Deprecated) and Validate function: detects unknown keys, wrong types, and deprecated fields in settings.json with actionable suggestions.
package config

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// DiagnosticKind classifies the type of configuration diagnostic.
type DiagnosticKind int

const (
	DiagUnknownKey DiagnosticKind = iota
	DiagWrongType
	DiagDeprecated
)

// DiagnosticKind.String returns the string representation used for display and logging.
func (k DiagnosticKind) String() string {
	switch k {
	case DiagUnknownKey:
		return "unknown_key"
	case DiagWrongType:
		return "wrong_type"
	case DiagDeprecated:
		return "deprecated"
	default:
		return fmt.Sprintf("unknown(%d)", k)
	}
}

// ConfigDiagnostic emitted when a config file contains a suspect field.
type ConfigDiagnostic struct {
	Path     string // file path
	Field    string // dotted field path (e.g., "hooks.PreToolUse")
	Line     int    // 1-based line number in the file (0 if unknown)
	Kind     DiagnosticKind
	Suggest  *string // suggestion for unknown keys
	Expected string  // expected type for wrong-type errors
	Got      string  // actual type for wrong-type errors
	Repl     string  // replacement for deprecated fields
}

// ConfigDiagnostic.String returns the string representation used for display and logging.
func (d ConfigDiagnostic) String() string {
	loc := ""
	if d.Line > 0 {
		loc = fmt.Sprintf(" (line %d)", d.Line)
	}
	switch d.Kind {
	case DiagUnknownKey:
		if d.Suggest != nil && *d.Suggest != "" {
			return fmt.Sprintf("%s: unknown key %q%s. Did you mean %q?", d.Path, d.Field, loc, *d.Suggest)
		}
		return fmt.Sprintf("%s: unknown key %q%s", d.Path, d.Field, loc)
	case DiagWrongType:
		return fmt.Sprintf("%s: field %q must be %s, got %s%s", d.Path, d.Field, d.Expected, d.Got, loc)
	case DiagDeprecated:
		return fmt.Sprintf("%s: field %q is deprecated%s. Use %q instead", d.Path, d.Field, loc, d.Repl)
	default:
		return fmt.Sprintf("%s: %s", d.Path, d.Field)
	}
}

// ValidationResult holds the outcome of validating a config file.
type ValidationResult struct {
	Errors   []ConfigDiagnostic
	Warnings []ConfigDiagnostic
}

// ValidationResult.IsOK reports whether ok for the ValidationResult receiver.
func (r *ValidationResult) IsOK() bool {
	return len(r.Errors) == 0
}

// ValidationResult.merge implements the merge operation for the ValidationResult receiver.
func (r *ValidationResult) merge(other ValidationResult) {
	r.Errors = append(r.Errors, other.Errors...)
	r.Warnings = append(r.Warnings, other.Warnings...)
}

// ---- known-key schema ----

// FieldType describes the expected type for a config field.
type FieldType int

const (
	FieldTypeString FieldType = iota
	FieldTypeBool
	FieldTypeObject
	FieldTypeStringOrObject
	FieldTypeStringArray
	FieldTypeNumber
)

// FieldType.label implements the label operation for the FieldType receiver.
func (ft FieldType) label() string {
	switch ft {
	case FieldTypeString:
		return "a string"
	case FieldTypeBool:
		return "a boolean"
	case FieldTypeObject:
		return "an object"
	case FieldTypeStringOrObject:
		return "a string or an object"
	case FieldTypeStringArray:
		return "an array of strings"
	case FieldTypeNumber:
		return "a number"
	default:
		return "unknown"
	}
}

// matches checks whether a JsonValue matches the expected field type.
func (ft FieldType) matches(jv *JsonValue) bool {
	switch ft {
	case FieldTypeString:
		return jv.Type == JsonString
	case FieldTypeBool:
		return jv.Type == JsonBool
	case FieldTypeObject:
		return jv.Type == JsonObject
	case FieldTypeStringOrObject:
		return jv.Type == JsonString || jv.Type == JsonObject
	case FieldTypeStringArray:
		if jv.Type != JsonArray {
			return false
		}
		arr := jv.AsArray()
		for _, v := range arr {
			if v.Type != JsonString {
				return false
			}
		}
		return true
	case FieldTypeNumber:
		return jv.Type == JsonNumber
	default:
		return false
	}
}

// jsonTypeLabel implements the json type label operation.
func jsonTypeLabel(jv *JsonValue) string {
	switch jv.Type {
	case JsonNull:
		return "null"
	case JsonBool:
		return "a boolean"
	case JsonNumber:
		return "a number"
	case JsonString:
		return "a string"
	case JsonArray:
		return "an array"
	case JsonObject:
		return "an object"
	default:
		return "unknown"
	}
}

type fieldSpec struct {
	name     string
	expected FieldType
}

type deprecatedField struct {
	name        string
	replacement string
}

var topLevelFields = []fieldSpec{
	{"$schema", FieldTypeString},
	{"model", FieldTypeString},
	{"defaultProvider", FieldTypeString},
	{"baseURL", FieldTypeString},
	{"api", FieldTypeString},
	{"openAIAPI", FieldTypeString},
	{"openaiAPI", FieldTypeString},
	{"openai_api", FieldTypeString},
	{"conversationDisplay", FieldTypeString},
	{"conversation_display", FieldTypeString},
	{"chatDisplay", FieldTypeString},
	{"chat_display", FieldTypeString},
	{"auth", FieldTypeStringOrObject},
	{"authMode", FieldTypeString},
	{"auth_mode", FieldTypeString},
	{"oauthProvider", FieldTypeString},
	{"oauth_provider", FieldTypeString},
	{"oauthTokenEnv", FieldTypeString},
	{"oauth_token_env", FieldTypeString},
	{"oauthTokenPath", FieldTypeString},
	{"oauth_token_path", FieldTypeString},
	{"modelCapabilities", FieldTypeObject},
	{"providers", FieldTypeObject},
	{"models", FieldTypeObject},
	{"agentModelRouting", FieldTypeObject},
	{"systemPrompt", FieldTypeString},
	{"temperature", FieldTypeNumber},
	{"compaction", FieldTypeObject},
	{"httpClient", FieldTypeObject},
	{"performance", FieldTypeObject},
	{"sessionPersistence", FieldTypeObject},
	{"planMode", FieldTypeObject},
	{"maxIterations", FieldTypeNumber},
	{"hooks", FieldTypeObject},
	{"permissions", FieldTypeObject},
	{"permissionMode", FieldTypeString},
	{"mcpServers", FieldTypeObject},
	{"lspServers", FieldTypeObject},
	{"oauth", FieldTypeObject},
	{"enabledPlugins", FieldTypeObject},
	{"plugins", FieldTypeObject},
	{"sandbox", FieldTypeObject},
	{"env", FieldTypeObject},
	{"aliases", FieldTypeObject},
	{"providerFallbacks", FieldTypeObject},
	{"trustedRoots", FieldTypeStringArray},
	{"knowledgeGraph", FieldTypeObject},
	{"webUI", FieldTypeObject},
}

var hooksFields = []fieldSpec{
	{"PreToolUse", FieldTypeStringArray},
	{"PostToolUse", FieldTypeStringArray},
	{"PostToolUseFailure", FieldTypeStringArray},
}

var permissionsFields = []fieldSpec{
	{"defaultMode", FieldTypeString},
	{"allow", FieldTypeStringArray},
	{"deny", FieldTypeStringArray},
	{"ask", FieldTypeStringArray},
}

var planModeFields = []fieldSpec{
	{"enabled", FieldTypeBool},
	{"previousPermissionMode", FieldTypeString},
}

var pluginsFields = []fieldSpec{
	{"enabled", FieldTypeObject},
	{"externalDirectories", FieldTypeStringArray},
	{"installRoot", FieldTypeString},
	{"registryPath", FieldTypeString},
	{"bundledRoot", FieldTypeString},
	{"maxOutputTokens", FieldTypeNumber},
}

var httpClientFields = []fieldSpec{
	{"timeoutMs", FieldTypeNumber},
	{"timeout_ms", FieldTypeNumber},
}

var performanceFields = []fieldSpec{
	{"auto", FieldTypeBool},
	{"toolReadParallelism", FieldTypeNumber},
	{"toolWriteParallelism", FieldTypeNumber},
	{"searchParallelism", FieldTypeNumber},
	{"explorerParallelism", FieldTypeNumber},
	{"agentLaneParallelism", FieldTypeNumber},
	{"mcpParallelismPerServer", FieldTypeNumber},
	{"turnEconomy", FieldTypeObject},
}

var turnEconomyFields = []fieldSpec{
	{"mode", FieldTypeString},
}

var webUIFields = []fieldSpec{
	{"host", FieldTypeString},
	{"port", FieldTypeNumber},
	{"readHeaderTimeoutMs", FieldTypeNumber},
	{"read_header_timeout_ms", FieldTypeNumber},
	{"fileTreeDefaultDepth", FieldTypeNumber},
	{"fileTreeMaxDepth", FieldTypeNumber},
	{"chatHistoryLimit", FieldTypeNumber},
	{"autoStartFirecrawlLocal", FieldTypeBool},
}

var sessionPersistenceFields = []fieldSpec{
	{"backend", FieldTypeString},
	{"sqlitePath", FieldTypeString},
	{"sqlite_path", FieldTypeString},
	{"badgerPath", FieldTypeString},
	{"badger_path", FieldTypeString},
	{"postgresDsnEnv", FieldTypeString},
	{"postgresDSNEnv", FieldTypeString},
	{"postgres_dsn_env", FieldTypeString},
}

var knowledgeGraphFields = []fieldSpec{
	{"enabled", FieldTypeBool},
	{"autoBuild", FieldTypeBool},
	{"autoUpdate", FieldTypeBool},
	{"storageDir", FieldTypeString},
	{"maxImpactDepth", FieldTypeNumber},
	{"maxContextFiles", FieldTypeNumber},
	{"maxContextTokens", FieldTypeNumber},
	{"languages", FieldTypeStringArray},
	{"embeddings", FieldTypeObject},
}

var knowledgeGraphEmbeddingFields = []fieldSpec{
	{"enabled", FieldTypeBool},
	{"provider", FieldTypeString},
	{"model", FieldTypeString},
	{"base_url", FieldTypeString},
	{"baseUrl", FieldTypeString},
	{"baseURL", FieldTypeString},
	{"dimensions", FieldTypeNumber},
}

var managedAuthFields = []fieldSpec{
	{"required", FieldTypeBool},
	{"providers", FieldTypeObject},
}

var managedAuthProviderFields = []fieldSpec{
	{"enabled", FieldTypeBool},
	{"issuer", FieldTypeString},
	{"jwksURL", FieldTypeString},
	{"jwksUrl", FieldTypeString},
	{"jwks_url", FieldTypeString},
	{"audience", FieldTypeString},
	{"clientIDs", FieldTypeStringArray},
	{"client_ids", FieldTypeStringArray},
	{"keyCacheTTLSeconds", FieldTypeNumber},
	{"key_cache_ttl_seconds", FieldTypeNumber},
	{"allowedClockSkewSeconds", FieldTypeNumber},
	{"allowed_clock_skew_seconds", FieldTypeNumber},
}

var agentModelRoutingFields = []fieldSpec{
	{"enabled", FieldTypeBool},
	{"defaultProfile", FieldTypeString},
	{"default_profile", FieldTypeString},
	{"localFirst", FieldTypeBool},
	{"local_first", FieldTypeBool},
	{"fallbackPolicy", FieldTypeString},
	{"fallback_policy", FieldTypeString},
	{"maxFallbacks", FieldTypeNumber},
	{"max_fallbacks", FieldTypeNumber},
	{"healthCacheTTLSeconds", FieldTypeNumber},
	{"health_cache_ttl_seconds", FieldTypeNumber},
	{"responsibilities", FieldTypeObject},
}

var sandboxFields = []fieldSpec{
	{"enabled", FieldTypeBool},
	{"namespaceRestrictions", FieldTypeBool},
	{"networkIsolation", FieldTypeBool},
	{"filesystemMode", FieldTypeString},
	{"allowedMounts", FieldTypeStringArray},
}

var oauthFields = []fieldSpec{
	{"clientId", FieldTypeString},
	{"authorizeUrl", FieldTypeString},
	{"tokenUrl", FieldTypeString},
	{"callbackPort", FieldTypeNumber},
	{"manualRedirectUrl", FieldTypeString},
	{"scopes", FieldTypeStringArray},
}

var deprecatedFields = []deprecatedField{
	{"permissionMode", "permissions.defaultMode"},
	{"enabledPlugins", "plugins.enabled"},
}

// ---- line-number resolution ----

// FindKeyLine finds the 1-based line number where a JSON key first appears in raw source.
func FindKeyLine(source, key string) int {
	needle := `"` + key + `"`
	searchStart := 0
	for {
		offset := strings.Index(source[searchStart:], needle)
		if offset < 0 {
			return 0
		}
		absolute := searchStart + offset
		after := absolute + len(needle)
		// Verify the next non-whitespace char is `:` to confirm this is a key, not a value.
		rest := source[after:]
		foundColon := false
		for _, ch := range rest {
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
				continue
			}
			foundColon = ch == ':'
			break
		}
		if foundColon {
			return strings.Count(source[:absolute], "\n") + 1
		}
		searchStart = after
	}
}

// ---- core validation ----

func validateObjectKeys(obj map[string]JsonValue, knownFields []fieldSpec, prefix, source, pathDisplay string) ValidationResult {
	var result ValidationResult

	knownNames := make([]string, len(knownFields))
	for i, f := range knownFields {
		knownNames[i] = f.name
	}

	for key, value := range obj {
		fieldPath := key
		if prefix != "" {
			fieldPath = prefix + "." + key
		}

		// Check if it's a known field
		found := false
		for _, spec := range knownFields {
			if spec.name == key {
				found = true
				// Type check.
				if !spec.expected.matches(&value) {
					result.Errors = append(result.Errors, ConfigDiagnostic{
						Path:     pathDisplay,
						Field:    fieldPath,
						Line:     FindKeyLine(source, key),
						Kind:     DiagWrongType,
						Expected: spec.expected.label(),
						Got:      jsonTypeLabel(&value),
					})
				}
				break
			}
		}

		if found {
			continue
		}

		// Check if it's deprecated
		isDeprecated := false
		for _, dep := range deprecatedFields {
			if dep.name == key {
				isDeprecated = true
				break
			}
		}
		if isDeprecated {
			continue
		}

		// Unknown key — suggest correction
		suggestion := suggestField(key, knownNames)
		diag := ConfigDiagnostic{
			Path:  pathDisplay,
			Field: fieldPath,
			Line:  FindKeyLine(source, key),
			Kind:  DiagUnknownKey,
		}
		if suggestion != "" {
			diag.Suggest = &suggestion
		}
		result.Errors = append(result.Errors, diag)
	}

	return result
}

// suggestField implements the suggest field operation.
func suggestField(input string, candidates []string) string {
	inputLower := strings.ToLower(input)
	best := ""
	bestDist := 999

	for _, candidate := range candidates {
		distance := simpleEditDistance(inputLower, strings.ToLower(candidate))
		if distance <= 3 && distance < bestDist {
			bestDist = distance
			best = candidate
		}
	}

	if bestDist <= 3 {
		return best
	}
	return ""
}

// simpleEditDistance implements the simple edit distance operation.
func simpleEditDistance(left, right string) int {
	if left == "" {
		return len(right)
	}
	if right == "" {
		return len(left)
	}

	rightRunes := []rune(right)
	leftRunes := []rune(left)

	previous := make([]int, len(rightRunes)+1)
	current := make([]int, len(rightRunes)+1)

	for j := 0; j <= len(rightRunes); j++ {
		previous[j] = j
	}

	for i := 1; i <= len(leftRunes); i++ {
		current[0] = i
		for j := 1; j <= len(rightRunes); j++ {
			cost := 1
			if leftRunes[i-1] == rightRunes[j-1] {
				cost = 0
			}
			current[j] = min(
				previous[j]+1,      // deletion
				current[j-1]+1,     // insertion
				previous[j-1]+cost, // substitution
			)
		}
		copy(previous, current)
	}

	return previous[len(rightRunes)]
}

// ValidateConfigFile validates a parsed config object against known schema keys.
// Returns diagnostics (errors and deprecation warnings) without blocking the load.
func ValidateConfigFile(object map[string]JsonValue, source, filePath string) ValidationResult {
	pathDisplay := filePath
	result := validateObjectKeys(object, topLevelFields, "", source, pathDisplay)

	// Check deprecated fields.
	for _, dep := range deprecatedFields {
		if val, ok := object[dep.name]; ok {
			result.Warnings = append(result.Warnings, ConfigDiagnostic{
				Path:  pathDisplay,
				Field: dep.name,
				Line:  FindKeyLine(source, dep.name),
				Kind:  DiagDeprecated,
				Repl:  dep.replacement,
			})
			_ = val // suppress unused
		}
	}

	// Validate known nested objects.
	if hooksVal, ok := object["hooks"]; ok && hooksVal.Type == JsonObject {
		result.merge(validateObjectKeys(hooksVal.AsObject(), hooksFields, "hooks", source, pathDisplay))
	}
	if permsVal, ok := object["permissions"]; ok && permsVal.Type == JsonObject {
		result.merge(validateObjectKeys(permsVal.AsObject(), permissionsFields, "permissions", source, pathDisplay))
	}
	if planModeVal, ok := object["planMode"]; ok && planModeVal.Type == JsonObject {
		result.merge(validateObjectKeys(planModeVal.AsObject(), planModeFields, "planMode", source, pathDisplay))
	}
	if pluginsVal, ok := object["plugins"]; ok && pluginsVal.Type == JsonObject {
		result.merge(validateObjectKeys(pluginsVal.AsObject(), pluginsFields, "plugins", source, pathDisplay))
	}
	if httpClientVal, ok := object["httpClient"]; ok && httpClientVal.Type == JsonObject {
		result.merge(validateObjectKeys(httpClientVal.AsObject(), httpClientFields, "httpClient", source, pathDisplay))
	}
	if performanceVal, ok := object["performance"]; ok && performanceVal.Type == JsonObject {
		performanceObject := performanceVal.AsObject()
		result.merge(validateObjectKeys(performanceObject, performanceFields, "performance", source, pathDisplay))
		if turnEconomyVal, ok := performanceObject["turnEconomy"]; ok && turnEconomyVal.Type == JsonObject {
			result.merge(validateObjectKeys(turnEconomyVal.AsObject(), turnEconomyFields, "performance.turnEconomy", source, pathDisplay))
		}
	}
	if webUIVal, ok := object["webUI"]; ok && webUIVal.Type == JsonObject {
		result.merge(validateObjectKeys(webUIVal.AsObject(), webUIFields, "webUI", source, pathDisplay))
	}
	if persistenceVal, ok := object["sessionPersistence"]; ok && persistenceVal.Type == JsonObject {
		result.merge(validateObjectKeys(persistenceVal.AsObject(), sessionPersistenceFields, "sessionPersistence", source, pathDisplay))
	}
	if routingVal, ok := object["agentModelRouting"]; ok && routingVal.Type == JsonObject {
		result.merge(validateObjectKeys(routingVal.AsObject(), agentModelRoutingFields, "agentModelRouting", source, pathDisplay))
	}
	if authVal, ok := object["auth"]; ok && authVal.Type == JsonObject {
		authObject := authVal.AsObject()
		result.merge(validateObjectKeys(authObject, managedAuthFields, "auth", source, pathDisplay))
		if providersVal, ok := authObject["providers"]; ok && providersVal.Type == JsonObject {
			for providerName, providerVal := range providersVal.AsObject() {
				if providerVal.Type == JsonObject {
					result.merge(validateObjectKeys(providerVal.AsObject(), managedAuthProviderFields, "auth.providers."+providerName, source, pathDisplay))
				}
			}
		}
	}
	if kgVal, ok := object["knowledgeGraph"]; ok && kgVal.Type == JsonObject {
		kgObject := kgVal.AsObject()
		result.merge(validateObjectKeys(kgObject, knowledgeGraphFields, "knowledgeGraph", source, pathDisplay))
		if embeddingsVal, ok := kgObject["embeddings"]; ok && embeddingsVal.Type == JsonObject {
			result.merge(validateObjectKeys(embeddingsVal.AsObject(), knowledgeGraphEmbeddingFields, "knowledgeGraph.embeddings", source, pathDisplay))
		}
	}
	if sandboxVal, ok := object["sandbox"]; ok && sandboxVal.Type == JsonObject {
		result.merge(validateObjectKeys(sandboxVal.AsObject(), sandboxFields, "sandbox", source, pathDisplay))
	}
	if oauthVal, ok := object["oauth"]; ok && oauthVal.Type == JsonObject {
		result.merge(validateObjectKeys(oauthVal.AsObject(), oauthFields, "oauth", source, pathDisplay))
	}

	return result
}

// CheckUnsupportedFormat checks whether a file path uses an unsupported config format (e.g. TOML).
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

// ParseConfigFileWithValidation parses JSON from raw bytes and validates it.
// Returns the parsed JsonValue, validation result, and any error.
func ParseConfigFileWithValidation(data []byte) (JsonValue, ValidationResult, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return JsonValue{}, ValidationResult{}, fmt.Errorf("parse JSON: %w", err)
	}

	// Convert map[string]interface{} to map[string]JsonValue
	source := string(data)
	obj := make(map[string]JsonValue)
	for k, v := range raw {
		obj[k] = NewJsonValue(v)
	}

	result := ValidateConfigFile(obj, source, "")
	return JsonValue{Type: JsonObject, Value: obj}, result, nil
}

// CountErrors returns the total number of errors across all validation results.
func CountErrors(results []ValidationResult) int {
	total := 0
	for _, r := range results {
		total += len(r.Errors)
	}
	return total
}

// FormatErrors formats validation errors for display to the user.
func FormatErrors(results []ValidationResult) string {
	var lines []string
	for _, r := range results {
		for _, w := range r.Warnings {
			lines = append(lines, fmt.Sprintf("warning: %s", w))
		}
		for _, e := range r.Errors {
			lines = append(lines, fmt.Sprintf("error: %s", e))
		}
	}
	return strings.Join(lines, "\n")
}

// IsLegacyConfig checks if a path looks like a legacy config file.
func IsLegacyConfig(path string) bool {
	base := filepath.Base(path)
	return base == ".tastecode.json" || base == ".claude.json"
}

// SettingsValidationError describes a user-facing semantic settings validation error.
type SettingsValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidateSettingsJSON validates a complete settings JSON document for values
// that are syntactically valid JSON but unsafe or unsupported at runtime.
func ValidateSettingsJSON(raw string) []SettingsValidationError {
	var settings map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return []SettingsValidationError{{Field: "$", Message: fmt.Sprintf("settings must be valid JSON: %v", err)}}
	}
	return ValidateSettingsMap(settings)
}

// ValidateSettingsMap validates semantic constraints for runtime settings.
func ValidateSettingsMap(settings map[string]interface{}) []SettingsValidationError {
	var errors []SettingsValidationError
	add := func(field, message string) {
		errors = append(errors, SettingsValidationError{Field: field, Message: message})
	}
	if settings == nil {
		return errors
	}

	if raw, ok := settings["permissionMode"]; ok {
		mode, ok := raw.(string)
		if !ok {
			add("permissionMode", "must be a string")
		} else if _, err := ParsePermissionMode(mode); err != nil {
			add("permissionMode", err.Error())
		}
	}
	if raw, ok := settings["maxIterations"]; ok {
		if n, ok := numberValue(raw); !ok {
			add("maxIterations", "must be a number")
		} else if n <= 0 {
			add("maxIterations", "must be greater than 0")
		}
	}
	if raw, ok := settings["webUI"]; ok {
		web, ok := raw.(map[string]interface{})
		if !ok {
			add("webUI", "must be an object")
		} else {
			if host, ok := web["host"]; ok {
				s, ok := host.(string)
				if !ok {
					add("webUI.host", "must be a string")
				} else if strings.TrimSpace(s) == "" {
					add("webUI.host", "must not be empty")
				}
			}
			if n, ok := optionalNumber(web, "port", "webUI.port", add); ok && (n < 1 || n > 65535) {
				add("webUI.port", "must be between 1 and 65535")
			}
			if n, ok := optionalNumber(web, "readHeaderTimeoutMs", "webUI.readHeaderTimeoutMs", add); ok && n < 1000 {
				add("webUI.readHeaderTimeoutMs", "must be at least 1000")
			}
			defaultDepth := 0.0
			if n, ok := optionalNumber(web, "fileTreeDefaultDepth", "webUI.fileTreeDefaultDepth", add); ok {
				defaultDepth = n
				if n < 0 {
					add("webUI.fileTreeDefaultDepth", "must be greater than or equal to 0")
				}
			}
			if n, ok := optionalNumber(web, "fileTreeMaxDepth", "webUI.fileTreeMaxDepth", add); ok {
				if n < 0 {
					add("webUI.fileTreeMaxDepth", "must be greater than or equal to 0")
				}
				if defaultDepth > 0 && n < defaultDepth {
					add("webUI.fileTreeMaxDepth", "must be greater than or equal to webUI.fileTreeDefaultDepth")
				}
			}
			if n, ok := optionalNumber(web, "chatHistoryLimit", "webUI.chatHistoryLimit", add); ok && (n < 1 || n > 1000) {
				add("webUI.chatHistoryLimit", "must be between 1 and 1000")
			}
		}
	}
	if raw, ok := settings["httpClient"]; ok {
		httpClient, ok := raw.(map[string]interface{})
		if !ok {
			add("httpClient", "must be an object")
		} else if n, ok := optionalNumber(httpClient, "timeoutMs", "httpClient.timeoutMs", add); ok && n < 0 {
			add("httpClient.timeoutMs", "must be greater than or equal to 0")
		}
	}
	if raw, ok := settings["tailscale"]; ok {
		tailscale, ok := raw.(map[string]interface{})
		if !ok {
			add("tailscale", "must be an object")
		} else {
			if hostname, ok := tailscale["hostname"]; ok {
				s, ok := hostname.(string)
				if !ok {
					add("tailscale.hostname", "must be a string")
				} else if strings.ContainsAny(strings.TrimSpace(s), " \t\r\n/") {
					add("tailscale.hostname", "must be a hostname without whitespace or slashes")
				}
			}
			if n, ok := optionalNumber(tailscale, "listenPort", "tailscale.listenPort", add); ok && (n < 1 || n > 65535) {
				add("tailscale.listenPort", "must be between 1 and 65535")
			}
			if allowFunnel, ok := tailscale["allowFunnel"]; ok {
				if _, ok := allowFunnel.(bool); !ok {
					add("tailscale.allowFunnel", "must be a boolean")
				}
			}
			if rawTags, ok := tailscale["tags"]; ok {
				tags, ok := rawTags.([]interface{})
				if !ok {
					add("tailscale.tags", "must be an array of tag strings")
				} else {
					for i, tag := range tags {
						s, ok := tag.(string)
						if !ok || !validTailscaleTag(s) {
							add(fmt.Sprintf("tailscale.tags.%d", i), "must be a Tailscale tag such as tag:tastecode-runtime")
						}
					}
				}
			}
			if rawAdmin, ok := tailscale["adminAPI"]; ok {
				admin, ok := rawAdmin.(map[string]interface{})
				if !ok {
					add("tailscale.adminAPI", "must be an object")
				} else if rawScopes, ok := admin["scopes"]; ok {
					scopes, ok := rawScopes.([]interface{})
					if !ok {
						add("tailscale.adminAPI.scopes", "must be an array of strings")
					} else {
						for i, scope := range scopes {
							s, ok := scope.(string)
							if !ok || strings.TrimSpace(s) == "" {
								add(fmt.Sprintf("tailscale.adminAPI.scopes.%d", i), "must be a non-empty string")
							}
						}
					}
				}
			}
		}
	}
	if raw, ok := settings["performance"]; ok {
		perf, ok := raw.(map[string]interface{})
		if !ok {
			add("performance", "must be an object")
		} else {
			for _, key := range []string{"toolReadParallelism", "toolWriteParallelism", "searchParallelism", "explorerParallelism", "agentLaneParallelism", "mcpParallelismPerServer"} {
				if n, ok := optionalNumber(perf, key, "performance."+key, add); ok && n < 0 {
					add("performance."+key, "must be greater than or equal to 0")
				}
			}
		}
	}
	if raw, ok := settings["sessionPersistence"]; ok {
		persistence, ok := raw.(map[string]interface{})
		if !ok {
			add("sessionPersistence", "must be an object")
		} else {
			if backendRaw, ok := persistence["backend"]; ok {
				backend, ok := backendRaw.(string)
				if !ok {
					add("sessionPersistence.backend", "must be a string")
				} else {
					switch strings.ToLower(strings.TrimSpace(backend)) {
					case "", "jsonl", "sqlite", "postgres", "badger":
					default:
						add("sessionPersistence.backend", "must be one of jsonl, sqlite, postgres, or badger")
					}
				}
			}
			if sqlitePathRaw, ok := firstSettingsValue(persistence, "sqlitePath", "sqlite_path"); ok {
				sqlitePath, ok := sqlitePathRaw.(string)
				if !ok {
					add("sessionPersistence.sqlitePath", "must be a string")
				} else if strings.TrimSpace(sqlitePath) == "" {
					add("sessionPersistence.sqlitePath", "must not be empty")
				}
			}
			if badgerPathRaw, ok := firstSettingsValue(persistence, "badgerPath", "badger_path"); ok {
				if _, ok := badgerPathRaw.(string); !ok {
					add("sessionPersistence.badgerPath", "must be a string")
				}
			}
			if dsnEnvRaw, ok := firstSettingsValue(persistence, "postgresDsnEnv", "postgresDSNEnv", "postgres_dsn_env"); ok {
				dsnEnv, ok := dsnEnvRaw.(string)
				if !ok {
					add("sessionPersistence.postgresDsnEnv", "must be a string")
				} else if strings.TrimSpace(dsnEnv) == "" || strings.ContainsAny(strings.TrimSpace(dsnEnv), " \t\r\n") {
					add("sessionPersistence.postgresDsnEnv", "must be a non-empty environment variable name")
				}
			}
		}
	}
	if raw, ok := settings["knowledgeGraph"]; ok {
		kg, ok := raw.(map[string]interface{})
		if !ok {
			add("knowledgeGraph", "must be an object")
		} else {
			if n, ok := optionalNumber(kg, "maxImpactDepth", "knowledgeGraph.maxImpactDepth", add); ok && (n < 1 || n > 5) {
				add("knowledgeGraph.maxImpactDepth", "must be between 1 and 5")
			}
			if n, ok := optionalNumber(kg, "maxContextFiles", "knowledgeGraph.maxContextFiles", add); ok && n < 1 {
				add("knowledgeGraph.maxContextFiles", "must be greater than 0")
			}
			if n, ok := optionalNumber(kg, "maxContextTokens", "knowledgeGraph.maxContextTokens", add); ok && n < 1 {
				add("knowledgeGraph.maxContextTokens", "must be greater than 0")
			}
			if rawEmb, ok := kg["embeddings"]; ok {
				emb, ok := rawEmb.(map[string]interface{})
				if !ok {
					add("knowledgeGraph.embeddings", "must be an object")
				} else if n, ok := optionalNumber(emb, "dimensions", "knowledgeGraph.embeddings.dimensions", add); ok && (n < 16 || n > 1024) {
					add("knowledgeGraph.embeddings.dimensions", "must be between 16 and 1024")
				}
			}
		}
	}
	return errors
}

// validTailscaleTag implements the valid tailscale tag operation.
func validTailscaleTag(tag string) bool {
	tag = strings.TrimSpace(tag)
	if !strings.HasPrefix(tag, "tag:") || len(tag) <= len("tag:") || len(tag) > 80 {
		return false
	}
	for _, r := range strings.TrimPrefix(tag, "tag:") {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '_':
		default:
			return false
		}
	}
	return true
}

// firstSettingsValue implements the first settings value operation.
func firstSettingsValue(values map[string]interface{}, keys ...string) (interface{}, bool) {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			return value, true
		}
	}
	return nil, false
}

// optionalNumber implements the optional number operation.
func optionalNumber(values map[string]interface{}, key, field string, add func(string, string)) (float64, bool) {
	raw, ok := values[key]
	if !ok {
		return 0, false
	}
	n, ok := numberValue(raw)
	if !ok {
		add(field, "must be a number")
		return 0, false
	}
	return n, true
}

// numberValue implements the number value operation.
func numberValue(raw interface{}) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case json.Number:
		n, err := v.Float64()
		return n, err == nil
	default:
		return 0, false
	}
}
