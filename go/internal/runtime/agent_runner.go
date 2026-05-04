package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func init() {
	installRuntimeAgentRunner()
}

func installRuntimeAgentRunner() func() {
	return tools.InstallAgentJobRunner(runRuntimeBackedAgent)
}

func runRuntimeBackedAgent(_ *tools.AgentStore, job *tools.AgentJob) error {
	if job == nil {
		return fmt.Errorf("agent job is nil")
	}
	workspaceDir := strings.TrimSpace(job.WorkspaceDir)
	if workspaceDir == "" {
		workspaceDir = strings.TrimSpace(job.Manifest.WorkspaceDir)
	}
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get cwd: %w", err)
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	attempts := agentRunAttempts(cfg, job.Manifest)
	var lastErr error
	for idx, attempt := range attempts {
		attemptCfg := applyAgentRunAttempt(cfg, attempt)
		client, err := api.NewClient(attemptCfg)
		if err != nil {
			lastErr = fmt.Errorf("create api client: %w", err)
			if idx+1 < len(attempts) {
				recordAgentFallbackAttempt(&job.Manifest, attempt, lastErr)
				continue
			}
			return lastErr
		}
		if missing := missingAgentRequiredCapabilities(client, attempt); len(missing) > 0 {
			lastErr = fmt.Errorf("model %s is missing required capabilities: %s", client.Model(), strings.Join(missing, ", "))
			if idx+1 < len(attempts) {
				recordAgentFallbackAttempt(&job.Manifest, attempt, lastErr)
				continue
			}
			return lastErr
		}
		tracker := &agentRunTracker{}
		err = runRuntimeBackedAgentWithClient(workspaceDir, client, job, tracker)
		if err == nil {
			return nil
		}
		lastErr = err
		if idx+1 < len(attempts) && tracker.canFallback() {
			recordAgentFallbackAttempt(&job.Manifest, attempt, err)
			continue
		}
		return err
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("agent has no runnable model route")
}

func runRuntimeBackedAgentWithClient(workspaceDir string, client *api.Client, job *tools.AgentJob, tracker *agentRunTracker) error {
	agentSession := session.New()
	agentSession.WithWorkspaceRoot(workspaceDir)
	if job.Manifest.ManifestFile != "" {
		sessionPath := filepath.Join(filepath.Dir(job.Manifest.ManifestFile), job.Manifest.AgentID+".session.jsonl")
		agentSession.WithPersistencePath(sessionPath)
	}

	allowedTools := allowedToolNamesForAgentJob(job.AllowedTools)
	subagentExecutor := NewSubagentToolExecutorForWorkspace(workspaceDir, allowedTools)
	trackingExecutor := &mutationTrackingToolExecutor{inner: subagentExecutor, tracker: tracker}
	rt := New(agentSession, client,
		WithAllowedTools(allowedTools),
		WithToolExecutor(trackingExecutor),
		WithPermissionPolicy(NewPermissionPolicy(PermissionDangerFull, nil, nil, nil)),
		WithWorkspacePromptContext(workspaceDir),
		WithMaxIterations(8),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	var streamed strings.Builder
	summary, err := rt.RunTurn(ctx, job.Prompt,
		WithSystemPrompt(strings.Join(job.SystemPrompt, "\n\n")),
		WithStreamCallback(func(event types.AssistantEvent) {
			if tracker != nil {
				tracker.observeEvent(event)
			}
			if event.IsText() {
				streamed.WriteString(event.TextDelta)
			}
		}),
	)
	if err != nil {
		return err
	}

	result := strings.TrimSpace(streamed.String())
	if result == "" {
		result = strings.TrimSpace(turnSummaryText(summary))
	}
	if result == "" {
		result = "Agent completed without text output."
	}
	job.Result = result

	if job.Manifest.OutputFile != "" {
		if err := appendAgentResult(job.Manifest.OutputFile, result); err != nil {
			return err
		}
	}
	return nil
}

type agentRunAttempt struct {
	ModelEntryID   string
	Provider       string
	Model          string
	BaseURL        string
	OpenAIAPI      string
	APIKeyEnv      string
	Auth           string
	OAuthProvider  string
	OAuthTokenEnv  string
	OAuthTokenPath string
	Required       []string
	Preferred      []string
	Capabilities   []string
}

func agentRunAttempts(cfg *config.RuntimeConfig, manifest tools.AgentOutput) []agentRunAttempt {
	manifestModel := stringPtrTrim(manifest.Model)
	primary := agentRunAttempt{
		ModelEntryID:   stringPtrTrim(manifest.ModelEntryID),
		Provider:       stringPtrTrim(manifest.Provider),
		Model:          manifestModel,
		BaseURL:        stringPtrTrim(manifest.BaseURL),
		OpenAIAPI:      strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OpenAIAPI })),
		APIKeyEnv:      strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.APIKeyEnv })),
		Auth:           strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.Auth })),
		OAuthProvider:  strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthProvider })),
		OAuthTokenEnv:  strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthTokenEnv })),
		OAuthTokenPath: strings.TrimSpace(cfgValue(cfg, func(f config.RuntimeFeatureConfig) string { return f.OAuthTokenPath })),
		Required:       append([]string(nil), manifest.RequiredCapabilities...),
		Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
		Capabilities:   append([]string(nil), manifest.Capabilities...),
	}
	if primary.Model == "" && cfg != nil && cfg.FeatureConfig.Model != nil {
		primary.Model = strings.TrimSpace(*cfg.FeatureConfig.Model)
	}
	if primary.Provider == "" && manifestModel == "" && cfg != nil && cfg.FeatureConfig.DefaultProvider != nil {
		primary.Provider = strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
	}
	if primary.BaseURL == "" && cfg != nil && cfg.FeatureConfig.BaseURL != nil {
		primary.BaseURL = strings.TrimSpace(*cfg.FeatureConfig.BaseURL)
	}
	reg, _ := modelrouting.LoadRegistry(cfg)
	if strings.TrimSpace(primary.ModelEntryID) != "" {
		if entry, ok := reg.Models[strings.TrimSpace(primary.ModelEntryID)]; ok {
			if provider, ok := reg.Providers[entry.ProviderID]; ok {
				primary = applyProviderEndpointToAttempt(primary, provider)
			}
		}
	}
	attempts := []agentRunAttempt{primary}
	if len(manifest.FallbackChain) == 0 {
		return attempts
	}
	seen := map[string]bool{primary.ModelEntryID: true}
	for _, id := range manifest.FallbackChain {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		entry, ok := reg.Models[id]
		if !ok || !entry.Enabled {
			continue
		}
		provider, ok := reg.Providers[entry.ProviderID]
		if !ok || !provider.Enabled {
			continue
		}
		attempts = append(attempts, agentRunAttempt{
			ModelEntryID:   entry.ID,
			Provider:       provider.Provider.String(),
			Model:          entry.Model,
			BaseURL:        provider.BaseURL,
			OpenAIAPI:      provider.OpenAIAPI,
			APIKeyEnv:      provider.APIKeyEnv,
			Auth:           provider.Auth,
			OAuthProvider:  provider.OAuthProvider,
			OAuthTokenEnv:  provider.OAuthTokenEnv,
			OAuthTokenPath: provider.OAuthTokenPath,
			Required:       append([]string(nil), manifest.RequiredCapabilities...),
			Preferred:      append([]string(nil), manifest.PreferredCapabilities...),
			Capabilities:   capabilityStrings(entry.Capabilities),
		})
		seen[id] = true
	}
	return attempts
}

func applyProviderEndpointToAttempt(attempt agentRunAttempt, provider modelrouting.ProviderEndpoint) agentRunAttempt {
	if attempt.Provider == "" {
		attempt.Provider = provider.Provider.String()
	}
	if attempt.BaseURL == "" {
		attempt.BaseURL = provider.BaseURL
	}
	attempt.APIKeyEnv = provider.APIKeyEnv
	attempt.OpenAIAPI = provider.OpenAIAPI
	attempt.Auth = provider.Auth
	attempt.OAuthProvider = provider.OAuthProvider
	attempt.OAuthTokenEnv = provider.OAuthTokenEnv
	attempt.OAuthTokenPath = provider.OAuthTokenPath
	return attempt
}

func applyAgentRunAttempt(cfg *config.RuntimeConfig, attempt agentRunAttempt) *config.RuntimeConfig {
	if cfg == nil {
		cfg = &config.RuntimeConfig{}
	}
	copyCfg := *cfg
	copyFeature := cfg.FeatureConfig
	if strings.TrimSpace(attempt.Model) != "" {
		model := strings.TrimSpace(attempt.Model)
		copyFeature.Model = &model
	}
	if strings.TrimSpace(attempt.Provider) != "" {
		provider := strings.TrimSpace(attempt.Provider)
		copyFeature.DefaultProvider = &provider
	} else if strings.TrimSpace(attempt.Model) != "" {
		if meta := api.MetadataForModel(strings.TrimSpace(attempt.Model)); meta != nil {
			provider := meta.Provider.String()
			copyFeature.DefaultProvider = &provider
		}
	}
	if strings.TrimSpace(attempt.BaseURL) != "" {
		baseURL := strings.TrimSpace(attempt.BaseURL)
		copyFeature.BaseURL = &baseURL
	}
	copyFeature.APIKeyEnv = strings.TrimSpace(attempt.APIKeyEnv)
	copyFeature.OpenAIAPI = strings.TrimSpace(attempt.OpenAIAPI)
	copyFeature.Auth = strings.TrimSpace(attempt.Auth)
	copyFeature.OAuthProvider = strings.TrimSpace(attempt.OAuthProvider)
	copyFeature.OAuthTokenEnv = strings.TrimSpace(attempt.OAuthTokenEnv)
	copyFeature.OAuthTokenPath = strings.TrimSpace(attempt.OAuthTokenPath)
	copyCfg.FeatureConfig = copyFeature
	return &copyCfg
}

func missingAgentRequiredCapabilities(client *api.Client, attempt agentRunAttempt) []string {
	required := parseRouteCapabilities(attempt.Required)
	if len(required) == 0 {
		return nil
	}
	available := parseRouteCapabilities(attempt.Capabilities)
	if len(available) == 0 && client != nil {
		available = client.Capabilities().Capabilities
	}
	missing := []string{}
	for _, requiredCap := range required {
		found := false
		for _, cap := range available {
			if cap == requiredCap {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, string(requiredCap))
		}
	}
	sort.Strings(missing)
	return missing
}

func recordAgentFallbackAttempt(manifest *tools.AgentOutput, attempt agentRunAttempt, cause error) {
	if manifest == nil {
		return
	}
	reason := "unknown error"
	if cause != nil {
		reason = cause.Error()
	}
	manifest.FallbackAttempts = append(manifest.FallbackAttempts, tools.AgentFallbackAttempt{
		ModelEntryID: attempt.ModelEntryID,
		Provider:     attempt.Provider,
		Model:        attempt.Model,
		BaseURL:      attempt.BaseURL,
		Reason:       reason,
		At:           time.Now().UTC().Format(time.RFC3339),
	})
	_ = tools.SaveAgentManifest(manifest)
}

func stringPtrTrim(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func cfgValue(cfg *config.RuntimeConfig, pick func(config.RuntimeFeatureConfig) string) string {
	if cfg == nil {
		return ""
	}
	return pick(cfg.FeatureConfig)
}

type agentRunTracker struct {
	mu              sync.Mutex
	assistantEvent  bool
	mutatingToolRun bool
}

func (t *agentRunTracker) observeEvent(event types.AssistantEvent) {
	if t == nil {
		return
	}
	switch event.Type {
	case "", types.EventMessageStart, types.EventUsage, types.EventPromptCache, types.EventPromptProcessing, types.EventPromptProcessingDone:
		return
	}
	t.mu.Lock()
	t.assistantEvent = true
	t.mu.Unlock()
}

func (t *agentRunTracker) markTool(toolName string) {
	if t == nil {
		return
	}
	if isParallelReadOnlyTool(toolName) {
		return
	}
	t.mu.Lock()
	t.mutatingToolRun = true
	t.assistantEvent = true
	t.mu.Unlock()
}

func (t *agentRunTracker) canFallback() bool {
	if t == nil {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.assistantEvent && !t.mutatingToolRun
}

type mutationTrackingToolExecutor struct {
	inner   ToolExecutor
	tracker *agentRunTracker
}

func (e *mutationTrackingToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	if e != nil && e.tracker != nil {
		e.tracker.markTool(toolName)
	}
	if e == nil || e.inner == nil {
		return "", fmt.Errorf("tool executor is not configured")
	}
	return e.inner.Execute(ctx, toolName, input)
}

func allowedToolNamesForAgentJob(allowed map[string]struct{}) []string {
	if len(allowed) == 0 {
		return nil
	}
	names := make([]string, 0, len(allowed))
	seen := make(map[string]struct{}, len(allowed))
	for name := range allowed {
		canonical := canonicalExecutorToolName(name)
		if _, ok := seen[canonical]; ok {
			continue
		}
		seen[canonical] = struct{}{}
		names = append(names, canonical)
	}
	sort.Strings(names)
	return names
}

func turnSummaryText(summary *types.TurnSummary) string {
	if summary == nil {
		return ""
	}
	var b strings.Builder
	for _, msg := range summary.AssistantMessages {
		text := strings.TrimSpace(msg.TextContent())
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text)
	}
	return b.String()
}

func appendAgentResult(outputFile, result string) error {
	if strings.TrimSpace(outputFile) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(outputFile), 0755); err != nil {
		return fmt.Errorf("create agent output dir: %w", err)
	}
	f, err := os.OpenFile(outputFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open agent output file: %w", err)
	}
	defer f.Close()

	if _, err := fmt.Fprintf(f, "\n\n## Result\n\n%s\n", result); err != nil {
		return fmt.Errorf("write agent result: %w", err)
	}
	return nil
}
