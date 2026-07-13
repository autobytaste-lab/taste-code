// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	promptpkg "github.com/autobytaste-lab/tastecode-go/internal/prompt"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const promptSessionID = "prompt"

// runPrompt sends a single prompt and exits (non-interactive).
func runPrompt(a *cli.Prompt) {
	configDir := findConfigDir()
	cwd, err := os.Getwd()
	if err != nil {
		logger.Default().Error("prompt.cwd_failed", err)
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		logger.Default().Error("prompt.config_failed", err, "cwd", cwd)
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		logger.Default().Error("prompt.api_client_failed", err, "cwd", cwd)
		fmt.Fprintf(os.Stderr, "api client error: %v\n", err)
		os.Exit(1)
	}
	logger.Default().Info("prompt.started",
		"model", client.Model(),
		"provider", client.Provider().String(),
		"prompt_chars", len(a.Prompt),
		"cwd", cwd,
	)

	ctx := context.Background()
	sessionResolver, sessionRepo, loadedSession, sessionSource, err := loadPromptRepositorySession(ctx, cwd, configDir, cfg, client.Model())
	if err != nil {
		logger.Default().Error("prompt.session_load_failed", err, "cwd", cwd)
		fmt.Fprintf(os.Stderr, "error loading prompt session: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if closeErr := sessionResolver.Close(); closeErr != nil {
			logger.Default().Error("prompt.session_close_failed", closeErr, "cwd", cwd)
		}
	}()
	sess := loadedSession.Session
	if sess == nil {
		logger.Default().Error("prompt.session_load_failed", fmt.Errorf("repository returned nil session"), "cwd", cwd)
		fmt.Fprintln(os.Stderr, "error loading prompt session: repository returned nil session")
		os.Exit(1)
	}
	sess.Model = client.Model()

	if err := sess.PushUserText(a.Prompt); err != nil {
		logger.Default().Error("prompt.session_push_failed", err, "session_id", sess.SessionID, "session_backend", loadedSession.Handle.Backend)
		fmt.Fprintf(os.Stderr, "error saving message: %v\n", err)
		os.Exit(1)
	}

	var sysPrompt string
	if cfg.FeatureConfig.SystemPrompt != nil {
		sysPrompt = *cfg.FeatureConfig.SystemPrompt
	}
	sysPrompt = buildWorkspaceSystemPrompt(sysPrompt, cwd, logger.Default())
	var temp *float64
	if cfg.FeatureConfig.Temperature != nil {
		temp = cfg.FeatureConfig.Temperature
	}
	events, err := client.SendMessage(nil, sess.Messages, api.SendOptions{
		Model:            a.Model,
		SystemPrompt:     sysPrompt,
		Temperature:      temp,
		TopP:             cfg.FeatureConfig.TopP,
		FrequencyPenalty: cfg.FeatureConfig.FrequencyPenalty,
		PresencePenalty:  cfg.FeatureConfig.PresencePenalty,
		StopSequences:    cfg.FeatureConfig.StopSequences,
		MaxTokens:        4096,
	})
	if err != nil {
		logger.Default().Error("prompt.send_failed", err, "model", client.Model(), "provider", client.Provider().String())
		fmt.Fprintf(os.Stderr, "error sending message: %v\n", err)
		os.Exit(1)
	}

	var fullText string
	for event := range events {
		if event.IsText() {
			fullText += event.TextDelta
		}
	}
	if strings.TrimSpace(fullText) != "" {
		if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fullText)})); err != nil {
			logger.Default().Error("prompt.session_push_failed", err, "session_id", sess.SessionID, "session_backend", loadedSession.Handle.Backend)
			fmt.Fprintf(os.Stderr, "error saving response: %v\n", err)
			os.Exit(1)
		}
	}

	if a.OutputFormat == cli.OutputJSON {
		fmt.Printf(`{"message":%s,"model":"%s"}`+"\n", jsonString(fullText), client.Model())
	} else if !a.Compact {
		fmt.Println(fullText)
	} else {
		// Compact mode: print only the final assistant text (already in fullText)
		fmt.Println(fullText)
	}

	if err := sessionRepo.SaveSnapshot(ctx, loadedSession.Handle, sess); err != nil {
		logger.Default().Error("prompt.session_save_failed", err, "session_id", sess.SessionID, "session_backend", loadedSession.Handle.Backend, "session_uri", sessionSource)
		fmt.Fprintf(os.Stderr, "error saving session: %v\n", err)
	} else {
		logger.Default().Info("prompt.completed", "model", client.Model(), "response_chars", len(fullText), "session_id", sess.SessionID, "session_backend", loadedSession.Handle.Backend, "session_uri", sessionSource)
	}
}

// loadPromptRepositorySession implements the load prompt repository session operation.
func loadPromptRepositorySession(ctx context.Context, cwd string, configDir string, cfg *config.RuntimeConfig, model string) (*configured.Resolver, persist.Repository, persist.LoadedSession, string, error) {
	if cfg == nil {
		return nil, nil, persist.LoadedSession{}, "", fmt.Errorf("runtime config is nil")
	}
	resolver := configured.NewResolver(cfg.FeatureConfig.SessionPersistence, cwd)
	repo, err := resolver.Repository(ctx, cwd)
	if err != nil {
		_ = resolver.Close()
		return nil, nil, persist.LoadedSession{}, "", err
	}
	loaded, err := repo.Load(ctx, persist.SessionRef{ID: promptSessionID})
	if err == nil {
		return resolver, repo, loaded, promptSessionSource(loaded.Handle), nil
	}

	legacyPath := filepath.Join(configDir, "session.jsonl")
	if info, statErr := os.Stat(legacyPath); statErr == nil && !info.IsDir() {
		legacy, loadErr := session.LoadFromPath(legacyPath)
		if loadErr == nil {
			legacy.SessionID = promptSessionID
			legacy.WithWorkspaceRoot(cwd)
			if strings.TrimSpace(legacy.Model) == "" {
				legacy.Model = strings.TrimSpace(model)
			}
			handle := persist.SessionHandle{
				ID:            promptSessionID,
				WorkspaceRoot: cwd,
				Backend:       resolver.Backend(),
			}
			if saveErr := repo.SaveSnapshot(ctx, handle, legacy); saveErr != nil {
				_ = resolver.Close()
				return nil, nil, persist.LoadedSession{}, "", saveErr
			}
			loaded = persist.LoadedSession{Handle: handle, Session: legacy}
			if reloaded, reloadErr := repo.Load(ctx, persist.SessionRef{ID: promptSessionID}); reloadErr == nil {
				loaded = reloaded
			}
			return resolver, repo, loaded, legacyPath, nil
		}
	}

	created, err := repo.Create(ctx, persist.CreateSessionRequest{
		WorkspaceRoot: cwd,
		SessionID:     promptSessionID,
		Title:         "Prompt",
		Model:         model,
	})
	if err != nil {
		_ = resolver.Close()
		return nil, nil, persist.LoadedSession{}, "", err
	}
	return resolver, repo, created, promptSessionSource(created.Handle), nil
}

// promptSessionSource implements the prompt session source operation.
func promptSessionSource(handle persist.SessionHandle) string {
	if source := strings.TrimSpace(handle.URI); source != "" {
		return source
	}
	return strings.TrimSpace(handle.ID)
}

// buildWorkspaceSystemPrompt implements the build workspace system prompt operation.
func buildWorkspaceSystemPrompt(systemPrompt string, cwd string, monitor *logger.Logger) string {
	req, err := promptpkg.NewPromptBuilder(systemPrompt, promptpkg.NewExplorerContextProvider(cwd)).Build(nil, nil)
	if err != nil {
		if monitor != nil {
			monitor.Error("prompt.context_build_failed", err, "cwd", cwd)
		}
		return systemPrompt
	}
	return req.System
}
