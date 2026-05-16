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

func MarketplaceTemplateParameters(template MarketplaceTemplate) []MarketplaceParameter {
	template = normalizeMarketplaceTemplate(template)
	seen := map[string]MarketplaceParameter{}
	collect := func(value string) {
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
			param := MarketplaceParameter{Name: name, Type: typ, Description: description, Secret: marketplaceParamSecret(typ)}
			if param.Secret {
				param.DefaultEnv = defaultMarketplaceSecretEnv(name)
			}
			if existing, ok := seen[name]; ok {
				if existing.Description == "" {
					existing.Description = param.Description
				}
				if existing.Type == "string" && param.Type != "string" {
					existing.Type = param.Type
					existing.Secret = param.Secret
					existing.DefaultEnv = param.DefaultEnv
				}
				seen[name] = existing
				continue
			}
			seen[name] = param
		}
	}
	collect(template.Key)
	collect(template.Name)
	collect(template.Description)
	collect(template.Transport)
	collect(template.Command)
	collect(template.URL)
	collect(template.Homepage)
	collect(template.SourceURL)
	for _, arg := range template.Args {
		collect(arg)
	}
	for key, value := range template.Env {
		collect(key)
		collect(value)
	}
	for key, value := range template.Headers {
		collect(key)
		collect(value)
	}
	out := make([]MarketplaceParameter, 0, len(seen))
	for _, param := range seen {
		out = append(out, param)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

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
	return template
}

func validateMarketplaceTemplate(template MarketplaceTemplate) error {
	hasCommand := strings.TrimSpace(template.Command) != ""
	hasURL := strings.TrimSpace(template.URL) != ""
	if hasCommand == hasURL {
		return fmt.Errorf("marketplace template must include exactly one of command or url")
	}
	if hasCommand {
		if _, _, err := marketplaceCommandAndArgs(template.Command, template.Args); err != nil {
			return err
		}
		return nil
	}
	parsed, err := url.Parse(strings.TrimSpace(template.URL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("marketplace template url must be absolute")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "ws", "wss":
	default:
		return fmt.Errorf("marketplace template url scheme %q is not supported", parsed.Scheme)
	}
	return nil
}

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
		runtime := config.McpStdioServerConfig{Command: command, Args: args, Env: cloneMarketplaceStringMap(template.Env)}
		manager := mcppkg.ServerConfig{Name: serverKey, Transport: "stdio", Command: command, Args: args, Env: cloneMarketplaceStringMap(template.Env)}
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

func marketplaceCommandAndArgs(command string, args []string) (string, []string, error) {
	if strings.ContainsAny(command, "\n\r") || strings.Contains(command, "&&") || strings.Contains(command, "||") || strings.ContainsAny(command, ";|<>") {
		return "", nil, fmt.Errorf("marketplace command contains unsupported shell operators")
	}
	fields, err := splitMarketplaceFields(command)
	if err != nil {
		return "", nil, err
	}
	if len(fields) == 0 {
		return "", nil, fmt.Errorf("marketplace command is required")
	}
	if len(args) > 0 {
		return fields[0], append(append([]string(nil), fields[1:]...), args...), nil
	}
	return fields[0], fields[1:], nil
}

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
		return nil, fmt.Errorf("marketplace command has an unterminated quote")
	}
	if escaped {
		current.WriteRune('\\')
	}
	if current.Len() > 0 {
		fields = append(fields, current.String())
	}
	return fields, nil
}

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

func marketplaceParamSecret(typ string) bool {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "secret", "token", "password", "api_key", "apikey", "bearer":
		return true
	default:
		return false
	}
}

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
		regexp.MustCompile(`(?i)(api[_-]?key|token|secret)\s*[:=]\s*[^\n,}\"]+`),
	}
	for _, pattern := range patterns {
		out = pattern.ReplaceAllString(out, "<redacted>")
	}
	return out
}
