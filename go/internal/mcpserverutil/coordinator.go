package mcpserverutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

type State string

const (
	StateValidating           State = "validating"
	StateBlockedMissingSecret State = "blocked_missing_secret"
	StateStarting             State = "starting"
	StateDiscovering          State = "discovering"
	StateSmokeTesting         State = "smoke_testing"
	StateReady                State = "ready"
	StateFailed               State = "failed"
)

type MissingSecret struct {
	Key    string `json:"key"`
	Prompt string `json:"prompt,omitempty"`
	Scope  string `json:"scope"`
}

type SmokeStatus struct {
	Name  string `json:"name"`
	Tool  string `json:"tool"`
	State State  `json:"state"`
	Error string `json:"error,omitempty"`
}

type ServerStatus struct {
	DeclaredName   string          `json:"declaredName"`
	RuntimeName    string          `json:"runtimeName"`
	State          State           `json:"state"`
	Phase          string          `json:"phase,omitempty"`
	ToolCount      int             `json:"toolCount,omitempty"`
	ResourceCount  int             `json:"resourceCount,omitempty"`
	MissingSecrets []MissingSecret `json:"missingSecrets,omitempty"`
	SmokeTests     []SmokeStatus   `json:"smokeTests,omitempty"`
	Error          string          `json:"error,omitempty"`
}

type PluginStatus struct {
	PluginID string         `json:"pluginId"`
	Servers  []ServerStatus `json:"servers"`
}

type Summary struct {
	DeclaredCount int `json:"declaredCount"`
	ReadyCount    int `json:"readyCount"`
	BlockedCount  int `json:"blockedCount"`
	FailedCount   int `json:"failedCount"`
}

type SecretResolver interface {
	ResolveUserSecret(pluginID, serverName, key string) (string, bool)
}

type MCPRuntime interface {
	AddManagedServerConfig(cfg mcppkg.ServerConfig) error
	RemoveManagedServer(ctx context.Context, name string) bool
	DiscoverToolsBestEffort(ctx context.Context) *mcppkg.McpToolDiscoveryReport
	CallTool(ctx context.Context, qualifiedName string, args map[string]interface{}) (*mcppkg.McpToolCallResult, error)
}

type Coordinator struct {
	mu      sync.RWMutex
	runtime MCPRuntime
	secrets SecretResolver
	state   map[string]PluginStatus
}

// NewCoordinator constructs and returns coordinator.
func NewCoordinator(runtime MCPRuntime, secrets SecretResolver) *Coordinator {
	return &Coordinator{runtime: runtime, secrets: secrets, state: map[string]PluginStatus{}}
}

// Coordinator.EnablePlugin implements the enable plugin operation for the Coordinator receiver.
func (c *Coordinator) EnablePlugin(ctx context.Context, plugin *pluginpkg.RegisteredPlugin) PluginStatus {
	status := PluginStatus{}
	if plugin == nil {
		return status
	}
	status.PluginID = plugin.Metadata.ID
	if len(plugin.McpServers) == 0 || c.runtime == nil {
		c.store(status)
		return status
	}
	names := make([]string, 0, len(plugin.McpServers))
	for name := range plugin.McpServers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, declaredName := range names {
		server := plugin.McpServers[declaredName]
		status.Servers = append(status.Servers, c.startServer(ctx, plugin.Metadata.ID, plugin.Metadata.Root, declaredName, server))
	}
	c.store(status)
	return status
}

// Coordinator.DisablePlugin implements the disable plugin operation for the Coordinator receiver.
func (c *Coordinator) DisablePlugin(ctx context.Context, pluginID string) {
	c.mu.Lock()
	status := c.state[pluginID]
	delete(c.state, pluginID)
	c.mu.Unlock()
	for _, server := range status.Servers {
		if server.RuntimeName != "" && c.runtime != nil {
			c.runtime.RemoveManagedServer(ctx, server.RuntimeName)
		}
	}
}

// Coordinator.Status implements the status operation for the Coordinator receiver.
func (c *Coordinator) Status(pluginID string) (PluginStatus, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	status, ok := c.state[pluginID]
	return status, ok
}

// Coordinator.Summary implements the summary operation for the Coordinator receiver.
func (c *Coordinator) Summary(pluginID string) Summary {
	status, _ := c.Status(pluginID)
	summary := Summary{DeclaredCount: len(status.Servers)}
	for _, server := range status.Servers {
		switch server.State {
		case StateReady:
			summary.ReadyCount++
		case StateBlockedMissingSecret:
			summary.BlockedCount++
		case StateFailed:
			summary.FailedCount++
		}
	}
	return summary
}

// Coordinator.store implements the store operation for the Coordinator receiver.
func (c *Coordinator) store(status PluginStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state[status.PluginID] = status
}

// Coordinator.startServer implements the start server operation for the Coordinator receiver.
func (c *Coordinator) startServer(ctx context.Context, pluginID, pluginRoot, declaredName string, spec pluginpkg.PluginMcpServerSpec) ServerStatus {
	runtimeName := pluginpkg.PluginMcpRuntimeServerName(pluginID, declaredName)
	serverStatus := ServerStatus{DeclaredName: declaredName, RuntimeName: runtimeName, State: StateValidating}
	missing, env, headers := c.resolveSecrets(pluginID, declaredName, spec)
	if len(missing) > 0 {
		serverStatus.State = StateBlockedMissingSecret
		serverStatus.MissingSecrets = missing
		return serverStatus
	}
	cfg := mcppkg.ServerConfig{Name: runtimeName, Transport: spec.Transport, Command: spec.Command, Args: spec.Args, Env: env, URL: spec.URL, Headers: headers, HeadersHelper: spec.HeadersHelper, OAuth: spec.OAuth}
	cfg.Command = resolvePluginMcpCommand(pluginRoot, expandPluginMcpValue(cfg.Command))
	cfg.Args = expandPluginMcpValues(cfg.Args)
	cfg.Env = expandPluginMcpMap(cfg.Env)
	cfg.Headers = expandPluginMcpMap(cfg.Headers)
	cfg.URL = expandPluginMcpValue(cfg.URL)
	if cfg.Transport == "" {
		cfg.Transport = "stdio"
	}
	serverStatus.State = StateStarting
	if err := c.runtime.AddManagedServerConfig(cfg); err != nil {
		serverStatus.State = StateFailed
		serverStatus.Error = sanitize(err.Error())
		return serverStatus
	}
	serverStatus.State = StateDiscovering
	report := c.runtime.DiscoverToolsBestEffort(ctx)
	serverStatus.ToolCount = countTools(report, runtimeName)
	serverStatus.State = StateSmokeTesting
	serverStatus.SmokeTests = c.runSmokeTests(ctx, runtimeName, spec.SmokeTests)
	for _, smoke := range serverStatus.SmokeTests {
		if smoke.State != StateReady {
			serverStatus.State = StateFailed
			serverStatus.Error = smoke.Error
			return serverStatus
		}
	}
	serverStatus.State = StateReady
	return serverStatus
}

// Coordinator.resolveSecrets implements the resolve secrets operation for the Coordinator receiver.
func (c *Coordinator) resolveSecrets(pluginID, declaredName string, spec pluginpkg.PluginMcpServerSpec) ([]MissingSecret, map[string]string, map[string]string) {
	missing := []MissingSecret{}
	env := map[string]string{}
	headers := map[string]string{}
	for key, secret := range spec.Env {
		if secret.Secret {
			value, ok := c.resolveSecret(pluginID, declaredName, key)
			if !ok && secret.Required {
				missing = append(missing, MissingSecret{Key: key, Prompt: secret.Prompt, Scope: "user"})
				continue
			}
			if ok {
				env[key] = value
			}
			continue
		}
		if value := strings.TrimSpace(secret.Value); value != "" {
			env[key] = value
		}
	}
	for key, secret := range spec.Headers {
		if secret.Secret {
			value, ok := c.resolveSecret(pluginID, declaredName, key)
			if !ok && secret.Required {
				missing = append(missing, MissingSecret{Key: key, Prompt: secret.Prompt, Scope: "user"})
				continue
			}
			if ok {
				headers[key] = value
			}
			continue
		}
		if value := strings.TrimSpace(secret.Value); value != "" {
			headers[key] = value
		}
	}
	return missing, env, headers
}

// Coordinator.resolveSecret implements the resolve secret operation for the Coordinator receiver.
func (c *Coordinator) resolveSecret(pluginID, declaredName, key string) (string, bool) {
	if c.secrets == nil {
		return "", false
	}
	return c.secrets.ResolveUserSecret(pluginID, declaredName, key)
}

// Coordinator.runSmokeTests implements the run smoke tests operation for the Coordinator receiver.
func (c *Coordinator) runSmokeTests(ctx context.Context, runtimeName string, tests []pluginpkg.PluginMcpSmokeTestSpec) []SmokeStatus {
	statuses := make([]SmokeStatus, 0, len(tests))
	for _, test := range tests {
		item := SmokeStatus{Name: test.Name, Tool: test.Tool, State: StateReady}
		tool := strings.TrimSpace(test.Tool)
		if tool == "__list_tools" || tool == "list_tools" {
			report := c.runtime.DiscoverToolsBestEffort(ctx)
			if test.Expect.NonEmpty && countTools(report, runtimeName) == 0 {
				item.State = StateFailed
				item.Error = "smoke test discovered no tools"
			}
			statuses = append(statuses, item)
			continue
		}
		qualified := runtimepkg.McpToolName(runtimeName, tool)
		result, err := c.runtime.CallTool(ctx, qualified, test.Input)
		if err != nil {
			item.State = StateFailed
			item.Error = sanitize(err.Error())
		} else if test.Expect.NonEmpty && (result == nil || len(result.Content) == 0) {
			item.State = StateFailed
			item.Error = "smoke test returned empty result"
		} else if result != nil && result.IsError != nil && *result.IsError {
			item.State = StateFailed
			item.Error = "smoke test returned error"
		}
		statuses = append(statuses, item)
	}
	return statuses
}

// countTools implements the count tools operation.
func countTools(report *mcppkg.McpToolDiscoveryReport, runtimeName string) int {
	if report == nil {
		return 0
	}
	count := 0
	for _, tool := range report.Tools {
		if tool.ServerName == runtimeName {
			count++
		}
	}
	return count
}

// sanitize implements the sanitize operation.
func sanitize(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	value = redactCredentialLikeText(value)
	if len(value) > 500 {
		return value[:500] + "…"
	}
	return value
}

// redactCredentialLikeText implements the redact credential like text operation.
func redactCredentialLikeText(value string) string {
	redacted := value
	patterns := []string{
		`gh[pousr]_[A-Za-z0-9_]+`,
		`github_pat_[A-Za-z0-9_]+`,
		`sk-[A-Za-z0-9_-]{12,}`,
		`xox[baprs]-[A-Za-z0-9-]+`,
		`(?i)Bearer\s+[A-Za-z0-9._\-+/=]+`,
		`(?i)(api[_-]?key|token|secret|password)\s*[:=]\s*[^\s,}\]"]+`,
	}
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		redacted = re.ReplaceAllStringFunc(redacted, func(match string) string {
			lower := strings.ToLower(match)
			for _, sep := range []string{":", "="} {
				if idx := strings.Index(match, sep); idx > 0 && (strings.Contains(lower[:idx], "key") || strings.Contains(lower[:idx], "token") || strings.Contains(lower[:idx], "secret") || strings.Contains(lower[:idx], "password")) {
					return strings.TrimSpace(match[:idx+1]) + " <redacted>"
				}
			}
			if strings.HasPrefix(lower, "bearer ") {
				return "Bearer <redacted>"
			}
			return "<redacted>"
		})
	}
	return redacted
}

// resolvePluginMcpCommand implements the resolve plugin mcp command operation.
func resolvePluginMcpCommand(pluginRoot, command string) string {
	command = strings.TrimSpace(command)
	if command == "" || filepath.IsAbs(command) || !strings.HasPrefix(command, "./") {
		return command
	}
	pluginRoot = strings.TrimSpace(pluginRoot)
	if pluginRoot == "" {
		return command
	}
	return filepath.Join(pluginRoot, strings.TrimPrefix(command, "./"))
}

var pluginMcpDefaultVarPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-|-)([^}]*)\}`)

// expandPluginMcpValues expands supported shell-style placeholders in plugin MCP runtime values.
func expandPluginMcpValues(values []string) []string {
	if len(values) == 0 {
		return values
	}
	expanded := make([]string, len(values))
	for i, value := range values {
		expanded[i] = expandPluginMcpValue(value)
	}
	return expanded
}

// expandPluginMcpMap expands supported shell-style placeholders in plugin MCP runtime maps.
func expandPluginMcpMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return values
	}
	expanded := make(map[string]string, len(values))
	for key, value := range values {
		expanded[key] = expandPluginMcpValue(value)
	}
	return expanded
}

// expandPluginMcpValue expands a conservative subset of shell-style placeholders used by
// plugin manifests. MCP stdio processes are launched directly, not through a shell, so
// values such as ${TIKTOK_MCP_DIST:-$HOME/...} must be resolved before exec.Command sees them.
func expandPluginMcpValue(value string) string {
	if value == "" {
		return value
	}
	expanded := pluginMcpDefaultVarPattern.ReplaceAllStringFunc(value, func(match string) string {
		parts := pluginMcpDefaultVarPattern.FindStringSubmatch(match)
		if len(parts) != 3 {
			return match
		}
		if envValue := os.Getenv(parts[1]); envValue != "" {
			return envValue
		}
		return parts[2]
	})
	expanded = os.ExpandEnv(expanded)
	if strings.HasPrefix(expanded, "~/") || expanded == "~" {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			if expanded == "~" {
				return home
			}
			return filepath.Join(home, strings.TrimPrefix(expanded, "~/"))
		}
	}
	return expanded
}

// MissingSecretStorageKey implements the missing secret storage key operation.
func MissingSecretStorageKey(pluginID, serverName, key string) string {
	return fmt.Sprintf("plugin-mcp/%s/%s/%s", pluginID, serverName, key)
}
