package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "chat":
		runChat()
	case "session":
		handleSessionCommand()
	case "config":
		handleConfigCommand()
	case "init":
		handleInitCommand()
	case "version":
		fmt.Println("tastecode-go 0.1.0")
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`tastecode-go — AI-powered coding assistant CLI

Usage:
  tastecode-go <command> [arguments]

Commands:
  chat       Start an interactive conversation with the LLM
  session    Manage conversation sessions (list, load)
  config     Show or validate current configuration
  init       Initialize tastecode in the current directory
  version    Print version information`)
}

func runChat() {
	// Find config directory
	configDir := findConfigDir()
	cfg, err := config.LoadFromDir(configDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "api client error: %v\n", err)
		os.Exit(1)
	}

	sessDir := filepath.Join(configDir, ".tastecode")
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
			SystemPrompt: sysPrompt,
			Temperature:  temp,
			MaxTokens:    4096,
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

func handleSessionCommand() {
	configDir := findConfigDir()
	sessionPath := filepath.Join(configDir, ".tastecode", "session.jsonl")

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

func handleConfigCommand() {
	configDir := findConfigDir()
	cfg, err := config.LoadFromDir(configDir)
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

func handleInitCommand() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get current directory: %v\n", err)
		os.Exit(1)
	}

	// Detect project type and repo status
	repoRoot, isGitRepo := detectGitRepo(cwd)
	projectType := detectProjectType(cwd)

	fmt.Println("tastecode-go init")
	fmt.Printf("  Directory: %s\n", cwd)
	if isGitRepo {
		fmt.Printf("  Git root:  %s\n", repoRoot)
	} else {
		fmt.Println("  Git:       not a git repository (run 'git init' first)")
	}
	fmt.Printf("  Project:   %s\n", projectType)

	// Create .tastecode directory structure
	tasteCodeDir := filepath.Join(cwd, ".tastecode")
	if err := os.MkdirAll(tasteCodeDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create .tastecode: %v\n", err)
		os.Exit(1)
	}

	// Create default settings.json if it doesn't exist
	settingsPath := filepath.Join(tasteCodeDir, "settings.json")
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		defaultSettings := `{
  "defaultProvider": "anthropic",
  "model": "",
  "baseURL": "",
  "compaction": {
    "input_token_threshold": 100000,
    "output_token_threshold": 32768,
    "max_tokens": 4096
  },
  "permissionMode": "workspace-write"
}`
		if err := os.WriteFile(settingsPath, []byte(defaultSettings), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create settings.json: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .tastecode/settings.json\n")
	} else {
		fmt.Println("  Skipped:   .tastecode/settings.json (already exists)")
	}

	// Create CLAUDE.md if it doesn't exist
	claudeMDPath := filepath.Join(cwd, "CLAUDE.md")
	if _, err := os.Stat(claudeMDPath); os.IsNotExist(err) {
		template := "# CLAUDE.md — %s\n\nThis file provides guidance to Claude Code when working with this project.\n\n## Project Overview\nTODO: Add your project description here.\n\n## Repository Structure\nTODO: Document key paths and directories.\n\n## Verification Commands\nTODO: Add build/test/lint commands.\n\n## Non-Negotiable Rules\n1. Follow the existing code style.\n2. Write tests for new functionality.\n3. Update documentation as needed.\n"
		name := filepath.Base(cwd)
		content := fmt.Sprintf(template, name)
		if err := os.WriteFile(claudeMDPath, []byte(content), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create CLAUDE.md: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   CLAUDE.md\n")
	} else {
		fmt.Println("  Skipped:   CLAUDE.md (already exists)")
	}

	// Create .claude/skills directory if it doesn't exist
	skillsDir := filepath.Join(cwd, ".claude", "skills")
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		if err := os.MkdirAll(skillsDir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create .claude/skills: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .claude/skills/\n")
	} else {
		fmt.Println("  Skipped:   .claude/skills/ (already exists)")
	}

	fmt.Println("\nInitialization complete. Edit .tastecode/settings.json to configure your API provider.")
}

// detectGitRepo checks if cwd is inside a git repository and returns the repo root.
func detectGitRepo(cwd string) (string, bool) {
	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break // reached filesystem root
		}
		dir = parent
	}

	// Try git rev-parse as fallback (handles worktrees, etc.)
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = cwd
	output, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(output)), true
	}
	return "", false
}

// detectProjectType identifies the type of project in the given directory.
func detectProjectType(cwd string) string {
	switch {
	case fileExists(filepath.Join(cwd, "Cargo.toml")):
		return "Rust"
	case fileExists(filepath.Join(cwd, "go.mod")):
		return "Go"
	case fileExists(filepath.Join(cwd, "package.json")):
		return "Node.js/JavaScript"
	case fileExists(filepath.Join(cwd, "pyproject.toml")) || fileExists(filepath.Join(cwd, "setup.py")):
		return "Python"
	case fileExists(filepath.Join(cwd, "pom.xml")):
		return "Java (Maven)"
	case fileExists(filepath.Join(cwd, "build.gradle")):
		return "Java (Gradle)"
	case fileExists(filepath.Join(cwd, "Gemfile")):
		return "Ruby"
	default:
		return "Unknown"
	}
}

// fileExists checks if a file exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
