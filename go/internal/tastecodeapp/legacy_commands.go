// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

// runChat implements the run chat operation.
func runChat() {
	// Find config directory
	configDir := findConfigDir()
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "api client error: %v\n", err)
		os.Exit(1)
	}

	sessDir := configDir
	sessionPath := filepath.Join(sessDir, "session.jsonl")

	sess := session.New()
	if _, err := os.Stat(sessionPath); err == nil {
		if loaded, loadErr := session.LoadFromPath(sessionPath); loadErr == nil {
			sess = loaded
		}
	}
	sess.WithPersistencePath(sessionPath)

	fmt.Printf("Connected to %s (%s)\n", client.Model(), client.Provider())
	fmt.Println("Type your message (or 'quit' to exit):")

	for {
		var input string
		fmt.Print("> ")
		if _, err := fmt.Scanln(&input); err != nil {
			break
		}

		if input == "quit" || input == "exit" {
			break
		}

		if err := sess.PushUserText(input); err != nil {
			fmt.Fprintf(os.Stderr, "error saving message: %v\n", err)
			continue
		}

		var sysPrompt string
		if cfg.FeatureConfig.SystemPrompt != nil {
			sysPrompt = *cfg.FeatureConfig.SystemPrompt
		}
		var temp *float64
		if cfg.FeatureConfig.Temperature != nil {
			temp = cfg.FeatureConfig.Temperature
		}
		events, err := client.SendMessage(nil, sess.Messages, api.SendOptions{
			Model:            client.Model(),
			SystemPrompt:     sysPrompt,
			Temperature:      temp,
			TopP:             cfg.FeatureConfig.TopP,
			FrequencyPenalty: cfg.FeatureConfig.FrequencyPenalty,
			PresencePenalty:  cfg.FeatureConfig.PresencePenalty,
			StopSequences:    cfg.FeatureConfig.StopSequences,
			MaxTokens:        4096,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error sending message: %v\n", err)
			continue
		}

		var fullText string
		for event := range events {
			if event.IsText() {
				fmt.Print(event.TextDelta)
				fullText += event.TextDelta
			}
		}
		fmt.Println()

		// Save session after turn completes
		if err := sess.SaveToPath(sessionPath); err != nil {
			fmt.Fprintf(os.Stderr, "error saving session: %v\n", err)
		}
	}
}

// handleSessionCommand implements the handle session command operation.
func handleSessionCommand() {
	configDir := findConfigDir()
	sessionPath := filepath.Join(configDir, "session.jsonl")

	if len(os.Args) < 3 {
		fmt.Println("Usage: tastecode-go session <list|load> [path]")
		return
	}

	switch os.Args[2] {
	case "list":
		listSessions(configDir)
	case "load":
		path := sessionPath
		if len(os.Args) > 3 {
			path = os.Args[3]
		}
		sess, err := session.LoadFromPath(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Session: %s (%d messages)\n", sess.SessionID, sess.MessageCount())
	default:
		fmt.Println("Unknown session command. Use 'list' or 'load'.")
	}
}

// handleConfigCommand implements the handle config command operation.
func handleConfigCommand() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	if cfg.FeatureConfig.DefaultProvider != nil {
		fmt.Printf("Provider:  %s\n", *cfg.FeatureConfig.DefaultProvider)
	} else {
		fmt.Println("Provider:  (not set)")
	}
	if cfg.FeatureConfig.Model != nil {
		fmt.Printf("Model:     %s\n", *cfg.FeatureConfig.Model)
	}
	if cfg.FeatureConfig.BaseURL != nil {
		fmt.Printf("Base URL:  %s\n", *cfg.FeatureConfig.BaseURL)
	}
	fmt.Printf("Threshold: %d tokens\n", cfg.FeatureConfig.Compaction.InputTokenThreshold)

	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "\nValidation error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("\nConfiguration is valid.")
}

// findConfigDir implements the find config dir operation.
func findConfigDir() string {
	// Check for .tastecode directory in current working directory
	cwd, _ := os.Getwd()
	tasteCodeDir := filepath.Join(cwd, ".tastecode")
	if _, err := os.Stat(tasteCodeDir); err == nil {
		return tasteCodeDir
	}

	// Fall back to home directory
	home, _ := os.UserHomeDir()
	if home != "" {
		return home
	}

	return cwd
}

// findUserConfigDir returns the per-user TasteCode config directory.
func findUserConfigDir() string {
	if configHome := os.Getenv("TASTECODE_CONFIG_HOME"); configHome != "" {
		return configHome
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		return filepath.Join(home, ".tastecode")
	}
	return findConfigDir()
}

// listSessions implements the list sessions operation.
func listSessions(configDir string) {
	sessionDir := filepath.Join(configDir, ".tastecode")
	entries, err := os.ReadDir(sessionDir)
	if err != nil {
		fmt.Println("No sessions found.")
		return
	}

	count := 0
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".jsonl" {
			path := filepath.Join(sessionDir, e.Name())
			sess, err := session.LoadFromPath(path)
			if err != nil {
				fmt.Printf("  %s (parse error)\n", e.Name())
				continue
			}
			fmt.Printf("  %-40s (%d messages)\n", sess.SessionID, sess.MessageCount())
			count++
		}
	}

	if count == 0 {
		fmt.Println("No sessions found.")
	} else {
		fmt.Printf("\n%d session(s) total.\n", count)
	}
}
