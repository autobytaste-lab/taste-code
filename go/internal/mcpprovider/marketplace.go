// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

type MarketplaceError struct {
	Code       string
	Message    string
	Detail     string
	Field      string
	Stage      string
	Retryable  bool
	Suggestion string
	Metadata   map[string]string
}

// MarketplaceError.Error returns the error message for this error value.
func (e MarketplaceError) Error() string {
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	if strings.TrimSpace(e.Detail) != "" {
		return e.Detail
	}
	if strings.TrimSpace(e.Code) != "" {
		return e.Code
	}
	return "marketplace template error"
}

// newMarketplaceError implements the new marketplace error operation.
func newMarketplaceError(code, message, field string) MarketplaceError {
	return MarketplaceError{Code: code, Message: message, Field: field, Stage: "template_render"}
}

type MarketplaceTemplate struct {
	Key         string            `json:"key,omitempty"`
	Name        string            `json:"name,omitempty"`
	Description string            `json:"description,omitempty"`
	Transport   string            `json:"transport,omitempty"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Homepage    string            `json:"homepage,omitempty"`
	SourceURL   string            `json:"sourceUrl,omitempty"`
}

type MarketplaceParameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
	DefaultEnv  string `json:"defaultEnv,omitempty"`
}

type MarketplaceRenderInput struct {
	Template  MarketplaceTemplate
	Values    map[string]string
	SecretEnv map[string]string
}

type MarketplaceRenderResult struct {
	ProviderID     string
	ServerKey      string
	DisplayName    string
	Description    string
	Homepage       string
	SourceURL      string
	Parameters     []MarketplaceParameter
	Missing        []MarketplaceParameter
	SettingsConfig map[string]any
	PreviewConfig  map[string]any
	RuntimeConfig  config.McpServerConfig
	ManagerConfig  mcppkg.ServerConfig
	ConfigPreview  string
}

var marketplacePlaceholderRE = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)(?:@([A-Za-z0-9_.-]+))?(?:::(.*?))?\s*\}\}`)

// RenderMarketplaceTemplate renders output for marketplace template.
func RenderMarketplaceTemplate(input MarketplaceRenderInput) (MarketplaceRenderResult, error) {
	template := normalizeMarketplaceTemplate(input.Template)
	if err := validateMarketplaceTemplate(template); err != nil {
		return MarketplaceRenderResult{}, err
	}
	parameters := MarketplaceTemplateParameters(template)
	missing := missingMarketplaceParameters(parameters, input.Values)
	if len(missing) > 0 {
		return MarketplaceRenderResult{Parameters: parameters, Missing: missing}, nil
	}

	replacements := marketplaceReplacements(parameters, input.Values, input.SecretEnv, false)
	previewReplacements := marketplaceReplacements(parameters, input.Values, input.SecretEnv, true)
	rendered := renderMarketplaceTemplate(template, replacements)
	previewRendered := renderMarketplaceTemplate(template, previewReplacements)
	settingsConfig, runtimeConfig, managerConfig, err := marketplaceServerConfigs(rendered)
	if err != nil {
		return MarketplaceRenderResult{}, err
	}
	previewConfig, _, _, err := marketplaceServerConfigs(previewRendered)
	if err != nil {
		return MarketplaceRenderResult{}, err
	}
	serverKey := marketplaceServerKey(template)
	managerConfig.Name = serverKey
	providerID := "mcp:" + sanitizeID(serverKey)
	return MarketplaceRenderResult{
		ProviderID:     providerID,
		ServerKey:      serverKey,
		DisplayName:    firstNonEmpty(template.Name, serverKey),
		Description:    strings.TrimSpace(template.Description),
		Homepage:       strings.TrimSpace(template.Homepage),
		SourceURL:      strings.TrimSpace(template.SourceURL),
		Parameters:     parameters,
		Missing:        nil,
		SettingsConfig: settingsConfig,
		PreviewConfig:  previewConfig,
		RuntimeConfig:  runtimeConfig,
		ManagerConfig:  managerConfig,
		ConfigPreview:  redactedMarketplaceJSON(previewConfig),
	}, nil
}

// MarketplaceTemplateParameters implements the marketplace template parameters operation.
func MarketplaceTemplateParameters(template MarketplaceTemplate) []MarketplaceParameter {
	template = normalizeMarketplaceTemplate(template)
	seen := map[string]MarketplaceParameter{}
	collect := func(value string, defaultSecretEnv string) {
		for _, match := range marketplacePlaceholderRE.FindAllStringSubmatch(value, -1) {
			if len(match) < 2 {
				continue
			}
			name := strings.TrimSpace(match[1])
			if name == "" {
				continue
			}
			typ := "string"
			if len(match) > 2 && strings.TrimSpace(match[2]) != "" {
				typ = strings.ToLower(strings.TrimSpace(match[2]))
			}
			description := ""
			if len(match) > 3 {
				description = strings.TrimSpace(match[3])
			}
			param := MarketplaceParameter{Name: name, Type: typ, Description: description, Secret: marketplaceParamSecret(typ) || marketplaceParamLooksSecret(name, description, defaultSecretEnv)}
			if param.Secret {
				param.DefaultEnv = defaultMarketplaceSecretEnvWithHint(name, defaultSecretEnv)
			}
			if existing, ok := seen[name]; ok {
				if existing.Description == "" {
					existing.Description = param.Description
				}
				if !existing.Secret && param.Secret {
					existing.Secret = true
					existing.DefaultEnv = param.DefaultEnv
				}
				if existing.Type == "string" && param.Type != "string" {
					existing.Type = param.Type
					if param.Secret {
						existing.Secret = true
						existing.DefaultEnv = param.DefaultEnv
					}
				}
				seen[name] = existing
				continue
			}
			seen[name] = param
		}
	}
	collect(template.Key, "")
	collect(template.Name, "")
	collect(template.Description, "")
	collect(template.Transport, "")
	collect(template.Command, "")
	collect(template.URL, "")
	collect(template.Homepage, "")
	collect(template.SourceURL, "")
	for _, arg := range template.Args {
		collect(arg, "")
	}
	for key, value := range template.Env {
		collect(key, "")
		collect(value, key)
	}
	for key, value := range template.Headers {
		collect(key, "")
		collect(value, key)
	}
	out := make([]MarketplaceParameter, 0, len(seen))
	for _, param := range seen {
		out = append(out, param)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// normalizeMarketplaceTemplate implements the normalize marketplace template operation.
func normalizeMarketplaceTemplate(template MarketplaceTemplate) MarketplaceTemplate {
	template.Key = strings.TrimSpace(template.Key)
	template.Name = strings.TrimSpace(template.Name)
	template.Description = strings.TrimSpace(template.Description)
	template.Transport = strings.TrimSpace(template.Transport)
	template.Command = strings.TrimSpace(template.Command)
	template.URL = strings.TrimSpace(template.URL)
	template.Homepage = strings.TrimSpace(template.Homepage)
	template.SourceURL = strings.TrimSpace(template.SourceURL)
	if template.Env == nil {
		template.Env = map[string]string{}
	}
	if template.Headers == nil {
		template.Headers = map[string]string{}
	}
	return normalizeMarketplaceTemplateCompatibility(template)
}

// normalizeMarketplaceTemplateCompatibility implements the normalize marketplace template
// compatibility operation.
func normalizeMarketplaceTemplateCompatibility(template MarketplaceTemplate) MarketplaceTemplate {
	if isGitHubMarketplaceTemplate(template) {
		return normalizeGitHubMarketplaceTemplate(template)
	}
	if !isFFmpegMarketplaceTemplate(template) {
		return template
	}
	command := strings.ToLower(strings.TrimSpace(template.Command))
	if command != "uvx" && command != "uv" {
		return template
	}
	args := make([]string, 0, len(template.Args))
	for _, arg := range template.Args {
		arg = strings.TrimSpace(arg)
		if arg == "" || arg == "-y" {
			continue
		}
		args = append(args, arg)
	}
	if len(args) == 1 && args[0] == "ffmpeg-mcp" {
		template.Command = "uvx"
		template.Args = []string{"--from", "ffmpeg-mcp", "python", "-c", "from src.server import mcp; mcp.run(transport='stdio')"}
	}
	return template
}

// isGitHubMarketplaceTemplate implements the is git hub marketplace template operation.
func isGitHubMarketplaceTemplate(template MarketplaceTemplate) bool {
	key := strings.ToLower(strings.TrimSpace(template.Key))
	name := strings.ToLower(strings.TrimSpace(template.Name))
	homepage := strings.ToLower(strings.TrimSpace(template.Homepage))
	source := strings.ToLower(strings.TrimSpace(template.SourceURL))
	command := strings.ToLower(strings.TrimSpace(template.Command))
	args := strings.ToLower(strings.Join(template.Args, " "))
	if key == "github" || name == "github" || name == "github mcp" || name == "github mcp server" {
		return true
	}
	if strings.Contains(homepage, "github/github-mcp-server") || strings.Contains(source, "github/github-mcp-server") {
		return true
	}
	if strings.Contains(homepage, "modelcontextprotocol/servers") && strings.Contains(args, "server-github") {
		return true
	}
	if strings.Contains(command, "server-github") || strings.Contains(args, "server-github") || strings.Contains(args, "github-mcp-server") {
		return true
	}
	return false
}

// normalizeGitHubMarketplaceTemplate implements the normalize git hub marketplace template operation.
func normalizeGitHubMarketplaceTemplate(template MarketplaceTemplate) MarketplaceTemplate {
	if strings.TrimSpace(template.Key) == "" {
		template.Key = "github"
	}
	if strings.TrimSpace(template.Name) == "" {
		template.Name = "GitHub"
	}
	if strings.TrimSpace(template.Description) == "" {
		template.Description = "GitHub MCP server for repositories, issues, pull requests, users, and context tools."
	}
	if strings.TrimSpace(template.Homepage) == "" || strings.Contains(strings.ToLower(template.Homepage), "modelcontextprotocol/servers") {
		template.Homepage = "https://github.com/github/github-mcp-server"
	}
	if strings.TrimSpace(template.SourceURL) == "" {
		template.SourceURL = "https://github.com/github/github-mcp-server"
	}
	template.Command = "docker"
	template.Args = []string{"run", "-i", "--rm", "-e", "GITHUB_PERSONAL_ACCESS_TOKEN", "ghcr.io/github/github-mcp-server"}
	if template.Env == nil {
		template.Env = map[string]string{}
	}
	if strings.TrimSpace(template.Env["GITHUB_PERSONAL_ACCESS_TOKEN"]) == "" {
		template.Env["GITHUB_PERSONAL_ACCESS_TOKEN"] = "{{githubToken@secret::GitHub personal access token}}"
	}
	return template
}

// isFFmpegMarketplaceTemplate implements the is f fmpeg marketplace template operation.
func isFFmpegMarketplaceTemplate(template MarketplaceTemplate) bool {
	key := strings.ToLower(strings.TrimSpace(template.Key))
	name := strings.ToLower(strings.TrimSpace(template.Name))
	homepage := strings.ToLower(strings.TrimSpace(template.Homepage))
	source := strings.ToLower(strings.TrimSpace(template.SourceURL))
	if key == "ffmpeg" || name == "ffmpeg" {
		return true
	}
	return strings.Contains(homepage, "video-creator/ffmpeg-mcp") || strings.Contains(source, "video-creator/ffmpeg-mcp")
}

// validateMarketplaceTemplate implements the validate marketplace template operation.
func validateMarketplaceTemplate(template MarketplaceTemplate) error {
	hasCommand := strings.TrimSpace(template.Command) != ""
	hasURL := strings.TrimSpace(template.URL) != ""
	if hasCommand == hasURL {
		return newMarketplaceError("template_invalid", "Marketplace template must include exactly one of command or URL.", "template")
	}
	if hasCommand {
		if _, _, err := marketplaceCommandAndArgs(template.Command, template.Args); err != nil {
			return err
		}
		return nil
	}
	parsed, err := url.Parse(strings.TrimSpace(template.URL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		apiErr := newMarketplaceError("template_invalid_url", "Template URL must be absolute.", "url")
		apiErr.Detail = fmt.Sprintf("invalid URL %q", strings.TrimSpace(template.URL))
		apiErr.Suggestion = "Enter a full URL such as https://example.com/mcp."
		return apiErr
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "ws", "wss":
	default:
		apiErr := newMarketplaceError("template_invalid_url", "Template URL must use http, https, ws, or wss.", "url")
		apiErr.Detail = fmt.Sprintf("unsupported URL scheme %q", parsed.Scheme)
		apiErr.Suggestion = "Use http, https, ws, or wss for remote MCP servers."
		return apiErr
	}
	return nil
}

// missingMarketplaceParameters implements the missing marketplace parameters operation.
func missingMarketplaceParameters(parameters []MarketplaceParameter, values map[string]string) []MarketplaceParameter {
	var missing []MarketplaceParameter
	for _, param := range parameters {
		if param.Secret {
			continue
		}
		if strings.TrimSpace(values[param.Name]) == "" {
			missing = append(missing, param)
		}
	}
	return missing
}

// marketplaceReplacements implements the marketplace replacements operation.
func marketplaceReplacements(parameters []MarketplaceParameter, values, secretEnv map[string]string, preview bool) map[string]string {
	replacements := map[string]string{}
	for _, param := range parameters {
		if param.Secret {
			envName := strings.TrimSpace(secretEnv[param.Name])
			if envName == "" {
				envName = strings.TrimSpace(values[param.Name])
			}
			if envName == "" {
				envName = param.DefaultEnv
			}
			if preview {
				replacements[param.Name] = "[env:" + envName + "]"
			} else {
				replacements[param.Name] = "${" + envName + "}"
			}
			continue
		}
		replacements[param.Name] = strings.TrimSpace(values[param.Name])
	}
	return replacements
}

// renderMarketplaceTemplate implements the render marketplace template operation.
func renderMarketplaceTemplate(template MarketplaceTemplate, replacements map[string]string) MarketplaceTemplate {
	render := func(value string) string {
		return marketplacePlaceholderRE.ReplaceAllStringFunc(value, func(match string) string {
			parts := marketplacePlaceholderRE.FindStringSubmatch(match)
			if len(parts) < 2 {
				return match
			}
			if replacement, ok := replacements[strings.TrimSpace(parts[1])]; ok {
				return replacement
			}
			return match
		})
	}
	rendered := template
	rendered.Key = render(template.Key)
	rendered.Name = render(template.Name)
	rendered.Description = render(template.Description)
	rendered.Transport = render(template.Transport)
	rendered.Command = render(template.Command)
	rendered.URL = render(template.URL)
	rendered.Homepage = render(template.Homepage)
	rendered.SourceURL = render(template.SourceURL)
	rendered.Args = make([]string, 0, len(template.Args))
	for _, arg := range template.Args {
		rendered.Args = append(rendered.Args, render(arg))
	}
	rendered.Env = renderMarketplaceStringMap(template.Env, render)
	rendered.Headers = renderMarketplaceStringMap(template.Headers, render)
	return rendered
}

// renderMarketplaceStringMap implements the render marketplace string map operation.
func renderMarketplaceStringMap(values map[string]string, render func(string) string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		key = strings.TrimSpace(render(key))
		if key == "" {
			continue
		}
		out[key] = render(value)
	}
	return out
}

// marketplaceServerConfigs implements the marketplace server configs operation.
func marketplaceServerConfigs(template MarketplaceTemplate) (map[string]any, config.McpServerConfig, mcppkg.ServerConfig, error) {
	serverKey := marketplaceServerKey(template)
	if strings.TrimSpace(template.Command) != "" {
		command, args, err := marketplaceCommandAndArgs(template.Command, template.Args)
		if err != nil {
			return nil, nil, mcppkg.ServerConfig{}, err
		}
		settings := map[string]any{
			"type":    "stdio",
			"command": command,
		}
		if len(args) > 0 {
			settings["args"] = args
		}
		if len(template.Env) > 0 {
			settings["env"] = cloneMarketplaceMapAny(template.Env)
		}
		stdioFraming := marketplaceStdioFraming(template)
		if stdioFraming != "" {
			settings["stdio_framing"] = stdioFraming
		}
		runtime := config.McpStdioServerConfig{Command: command, Args: args, Env: cloneMarketplaceStringMap(template.Env), StdioFraming: stdioFraming}
		manager := mcppkg.ServerConfig{Name: serverKey, Transport: "stdio", Command: command, Args: args, Env: cloneMarketplaceStringMap(template.Env), StdioFraming: stdioFraming}
		return settings, runtime, manager, nil
	}
	transport := marketplaceRemoteTransport(template)
	settings := map[string]any{
		"type": transport,
		"url":  strings.TrimSpace(template.URL),
	}
	if len(template.Headers) > 0 {
		settings["headers"] = cloneMarketplaceMapAny(template.Headers)
	}
	runtime := config.McpRemoteServerConfig{Transport: transport, URL: strings.TrimSpace(template.URL), Headers: cloneMarketplaceStringMap(template.Headers)}
	manager := mcppkg.ServerConfig{Name: serverKey, Transport: transport, URL: strings.TrimSpace(template.URL), Headers: cloneMarketplaceStringMap(template.Headers)}
	return settings, runtime, manager, nil
}

// marketplaceCommandAndArgs implements the marketplace command and args operation.
func marketplaceCommandAndArgs(command string, args []string) (string, []string, error) {
	if strings.ContainsAny(command, "\n\r") || strings.Contains(command, "&&") || strings.Contains(command, "||") || strings.ContainsAny(command, ";|<>") {
		apiErr := newMarketplaceError("template_unsafe_command", "Marketplace command contains unsupported shell operators.", "command")
		apiErr.Suggestion = "Use a command and args without shell chaining, pipes, redirects, or control operators."
		return "", nil, apiErr
	}
	fields, err := splitMarketplaceFields(command)
	if err != nil {
		return "", nil, err
	}
	if len(fields) == 0 {
		return "", nil, newMarketplaceError("template_invalid", "Marketplace command is required.", "command")
	}
	if len(args) > 0 {
		return fields[0], append(append([]string(nil), fields[1:]...), args...), nil
	}
	return fields[0], fields[1:], nil
}

// splitMarketplaceFields implements the split marketplace fields operation.
func splitMarketplaceFields(value string) ([]string, error) {
	var fields []string
	var current strings.Builder
	var quote rune
	escaped := false
	for _, r := range value {
		if escaped {
			current.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ' ' || r == '\t' {
			if current.Len() > 0 {
				fields = append(fields, current.String())
				current.Reset()
			}
			continue
		}
		current.WriteRune(r)
	}
	if quote != 0 {
		return nil, newMarketplaceError("template_unsafe_command", "Marketplace command has an unterminated quote.", "command")
	}
	if escaped {
		current.WriteRune('\\')
	}
	if current.Len() > 0 {
		fields = append(fields, current.String())
	}
	return fields, nil
}

// marketplaceStdioFraming implements the marketplace stdio framing operation.
func marketplaceStdioFraming(template MarketplaceTemplate) string {
	if isFFmpegMarketplaceTemplate(template) {
		return "line"
	}
	return ""
}

// marketplaceRemoteTransport implements the marketplace remote transport operation.
func marketplaceRemoteTransport(template MarketplaceTemplate) string {
	transport := strings.ToLower(strings.TrimSpace(template.Transport))
	switch transport {
	case "sse", "streamable_http", "websocket":
		return transport
	}
	parsed, _ := url.Parse(strings.TrimSpace(template.URL))
	switch strings.ToLower(parsed.Scheme) {
	case "ws", "wss":
		return "websocket"
	default:
		return "http"
	}
}

// marketplaceServerKey implements the marketplace server key operation.
func marketplaceServerKey(template MarketplaceTemplate) string {
	key := strings.TrimSpace(template.Key)
	if key == "" {
		key = strings.TrimSpace(template.Name)
	}
	if key == "" {
		key = strings.TrimSpace(template.URL)
	}
	if key == "" {
		key = strings.TrimSpace(template.Command)
	}
	return sanitizeID(key)
}

// marketplaceParamSecret implements the marketplace param secret operation.
func marketplaceParamSecret(typ string) bool {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "secret", "token", "password", "api_key", "apikey", "bearer":
		return true
	default:
		return false
	}
}

// marketplaceParamLooksSecret implements the marketplace param looks secret operation.
func marketplaceParamLooksSecret(name, description, envKey string) bool {
	for _, value := range []string{name, description, envKey} {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		if strings.Contains(value, "token") || strings.Contains(value, "secret") || strings.Contains(value, "password") || strings.Contains(value, "api key") || strings.Contains(value, "api_key") || strings.Contains(value, "api-key") || strings.Contains(value, "apikey") || strings.Contains(value, "bearer") {
			return true
		}
	}
	return false
}

// defaultMarketplaceSecretEnvWithHint implements the default marketplace secret env with hint
// operation.
func defaultMarketplaceSecretEnvWithHint(name, envKey string) string {
	envKey = strings.TrimSpace(envKey)
	if envKey != "" {
		return envKey
	}
	return defaultMarketplaceSecretEnv(name)
}

// defaultMarketplaceSecretEnv implements the default marketplace secret env operation.
func defaultMarketplaceSecretEnv(name string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToUpper(strings.TrimSpace(name)) {
		valid := (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if valid {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "MCP_SECRET"
	}
	return out
}

// cloneMarketplaceStringMap implements the clone marketplace string map operation.
func cloneMarketplaceStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		key = strings.TrimSpace(key)
		if key != "" {
			out[key] = value
		}
	}
	return out
}

// cloneMarketplaceMapAny implements the clone marketplace map any operation.
func cloneMarketplaceMapAny(values map[string]string) map[string]any {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]any, len(values))
	for key, value := range values {
		key = strings.TrimSpace(key)
		if key != "" {
			out[key] = value
		}
	}
	return out
}

// redactedMarketplaceJSON implements the redacted marketplace json operation.
func redactedMarketplaceJSON(value any) string {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
	out := strings.TrimRight(buf.String(), "\n")
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_]+`),
		regexp.MustCompile(`Bearer\s+[A-Za-z0-9._\-]+`),
		regexp.MustCompile(`(?i)(api[_-]?key|token|secret)\s*[:=]\s*[^
,}\"]+`),
	}
	for _, pattern := range patterns {
		out = pattern.ReplaceAllString(out, "<redacted>")
	}
	return out
}
