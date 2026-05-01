package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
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
	if job.Manifest.Model != nil && strings.TrimSpace(*job.Manifest.Model) != "" {
		model := strings.TrimSpace(*job.Manifest.Model)
		cfg.FeatureConfig.Model = &model
	}
	if job.Manifest.Provider != nil && strings.TrimSpace(*job.Manifest.Provider) != "" {
		provider := strings.TrimSpace(*job.Manifest.Provider)
		cfg.FeatureConfig.DefaultProvider = &provider
	} else if job.Manifest.Model != nil && strings.TrimSpace(*job.Manifest.Model) != "" {
		if meta := api.MetadataForModel(strings.TrimSpace(*job.Manifest.Model)); meta != nil {
			provider := meta.Provider.String()
			cfg.FeatureConfig.DefaultProvider = &provider
		}
	}
	if job.Manifest.BaseURL != nil && strings.TrimSpace(*job.Manifest.BaseURL) != "" {
		baseURL := strings.TrimSpace(*job.Manifest.BaseURL)
		cfg.FeatureConfig.BaseURL = &baseURL
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		return fmt.Errorf("create api client: %w", err)
	}

	agentSession := session.New()
	agentSession.WithWorkspaceRoot(workspaceDir)
	if job.Manifest.ManifestFile != "" {
		sessionPath := filepath.Join(filepath.Dir(job.Manifest.ManifestFile), job.Manifest.AgentID+".session.jsonl")
		agentSession.WithPersistencePath(sessionPath)
	}

	allowedTools := allowedToolNamesForAgentJob(job.AllowedTools)
	subagentExecutor := NewSubagentToolExecutorForWorkspace(workspaceDir, allowedTools)
	rt := New(agentSession, client,
		WithAllowedTools(allowedTools),
		WithToolExecutor(subagentExecutor),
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
