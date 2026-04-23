package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println(cli.RenderHelp())
		os.Exit(1)
	}

	action, err := cli.ParseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	switch a := action.(type) {
	case *cli.Help:
		fmt.Println(cli.RenderHelp())

	case *cli.Version:
		printVersion(a.OutputFormat)

	case *cli.Status:
		printStatus(a.Model, a.PermissionMode, a.OutputFormat)

	case *cli.Sandbox:
		printSandboxStatus(a.OutputFormat)

	case *cli.Doctor:
		runDoctor(a.OutputFormat)

	case *cli.Acp:
		printAcpStatus(a.OutputFormat)

	case *cli.State:
		runWorkerState(a.OutputFormat)

	case *cli.Init:
		handleInitCommand()

	case *cli.Repl:
		runRepl(a.Model, a.AllowedTools, a.PermissionMode, a.BaseCommit, a.ReasoningEffort, a.AllowBroadCwd, a.Theme)

	case *cli.Prompt:
		runPrompt(a)

	case *cli.ResumeSession:
		resumeSession(a.SessionPath, a.Commands, a.OutputFormat)

	case *cli.Export:
		exportSession(a.SessionReference, a.OutputPath, a.OutputFormat)

	case *cli.HelpTopic:
		fmt.Println(cli.RenderHelpTopic(a.Topic))

	case *cli.ChatAction:
		runChat()

	default:
		fmt.Fprintf(os.Stderr, "unknown action type: %T\n", action)
		os.Exit(1)
	}
}

func printVersion(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"version","message":"tastecode-go 0.1.0","version":"0.1.0"}`+"\n")
	} else {
		fmt.Println("tastecode-go 0.1.0")
	}
}

func printStatus(model string, mode config.PermissionMode, format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"status","model":%s,"permission_mode":"%s"}`+"\n",
			jsonString(model), mode.String())
	} else {
		fmt.Printf("Status\n  Model            %s\n  Permission mode  %s\n", model, mode.String())
	}
}

func printSandboxStatus(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Println(`{"kind":"sandbox","enabled":false,"active":false}`)
	} else {
		fmt.Println("Sandbox\n  Enabled          false\n  Active           false")
	}
}

func runDoctor(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Println(`{"kind":"doctor","checks":[],"summary":{"total":0,"ok":0,"warnings":0,"failures":0}}`)
	} else {
		fmt.Println("Doctor\n  Result           no checks yet (placeholder)")
	}
}

func printAcpStatus(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Println(`{"kind":"acp","status":"discoverability_only","supported":false}`)
	} else {
		fmt.Println("ACP / Zed\n  Status           discoverability only")
	}
}

func runWorkerState(format cli.OutputFormat) {
	cwd, _ := os.Getwd()
	statePath := filepath.Join(cwd, ".tastecode", "worker-state.json")
	if _, err := os.Stat(statePath); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "no worker state file found at %s\n", statePath)
		os.Exit(1)
	}

	data, err := os.ReadFile(statePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading worker state: %v\n", err)
		os.Exit(1)
	}

	if format == cli.OutputJSON {
		// Validate it parses as JSON before re-emitting
		var v interface{}
		if err := json.Unmarshal(data, &v); err != nil {
			fmt.Fprintf(os.Stderr, "worker state is not valid JSON\n")
			os.Exit(1)
		}
	}
	fmt.Print(string(data))
}

func jsonString(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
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
			Model:        client.Model(),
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

// runRepl starts the interactive REPL with the given parameters.
func runRepl(model string, allowedTools []string, mode config.PermissionMode, baseCommit, reasoningEffort string, allowBroadCwd bool, theme string) {
	configDir := findConfigDir()
	cfg, err := config.LoadFromDir(configDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	// Override model from CLI flag if provided
	if model != "" {
		cfg.FeatureConfig.Model = &model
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
	fmt.Println("Type your message (or 'quit'/'exit' to exit):")

	for {
		var input string
		fmt.Print("> ")
		if _, err := fmt.Scanln(&input); err != nil {
			break
		}

		lowerInput := strings.ToLower(input)
		if lowerInput == "quit" || lowerInput == "exit" {
			break
		}

		if input == "" {
			continue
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
			Model:        model,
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

		if err := sess.SaveToPath(sessionPath); err != nil {
			fmt.Fprintf(os.Stderr, "error saving session: %v\n", err)
		}
	}
}

// runPrompt sends a single prompt and exits (non-interactive).
func runPrompt(a *cli.Prompt) {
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

	if err := sess.PushUserText(a.Prompt); err != nil {
		fmt.Fprintf(os.Stderr, "error saving message: %v\n", err)
		os.Exit(1)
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
		Model:        a.Model,
		SystemPrompt: sysPrompt,
		Temperature:  temp,
		MaxTokens:    4096,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error sending message: %v\n", err)
		os.Exit(1)
	}

	var fullText string
	for event := range events {
		if event.IsText() {
			fullText += event.TextDelta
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

	if err := sess.SaveToPath(sessionPath); err != nil {
		fmt.Fprintf(os.Stderr, "error saving session: %v\n", err)
	}
}

// resumeSession resumes a saved session with optional slash commands.
func resumeSession(sessionPath string, commands []string, format cli.OutputFormat) {
	configDir := findConfigDir()
	sessDir := filepath.Join(configDir, ".tastecode")

	// Resolve session path: "latest" means the most recent .jsonl file
	resolvedPath := sessionPath
	if sessionPath == "latest" || sessionPath == "last" {
		files, err := os.ReadDir(sessDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "no sessions found: %v\n", err)
			os.Exit(1)
		}
		var latest string
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".jsonl") {
				latest = filepath.Join(sessDir, f.Name())
			}
		}
		if latest == "" {
			fmt.Fprintf(os.Stderr, "no sessions found\n")
			os.Exit(1)
		}
		resolvedPath = latest
	}

	sess, err := session.LoadFromPath(resolvedPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
		os.Exit(1)
	}

	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"restored","session_id":"%s","path":"%s","message_count":%d}`+"\n",
			sess.SessionID, resolvedPath, sess.MessageCount())
	} else {
		fmt.Printf("Restored session from %s (%d messages).\n", resolvedPath, sess.MessageCount())
	}

	if len(commands) == 0 {
		return
	}

	// For now, just report the commands that would be executed
	for _, cmd := range commands {
		fmt.Printf("  Would execute: %s\n", cmd)
	}
}

// exportSession exports a session to markdown or text.
func exportSession(sessionReference string, outputPath string, format cli.OutputFormat) {
	configDir := findConfigDir()
	sessDir := filepath.Join(configDir, ".tastecode")

	// Resolve session path
	resolvedPath := sessDir + "/" + sessionReference + ".jsonl"
	if sessionReference == "latest" || sessionReference == "last" {
		files, err := os.ReadDir(sessDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "no sessions found: %v\n", err)
			os.Exit(1)
		}
		var latest string
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".jsonl") {
				latest = filepath.Join(sessDir, f.Name())
			}
		}
		if latest == "" {
			fmt.Fprintf(os.Stderr, "no sessions found\n")
			os.Exit(1)
		}
		resolvedPath = latest
	}

	sess, err := session.LoadFromPath(resolvedPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
		os.Exit(1)
	}

	// Generate markdown export
	var b strings.Builder
	b.WriteString("# Conversation Export\n\n")
	for i, msg := range sess.Messages {
		role := "unknown"
		switch msg.Role {
		case types.MessageRoleSystem:
			role = "System"
		case types.MessageRoleUser:
			role = "User"
		case types.MessageRoleAssistant:
			role = "Assistant"
		case types.MessageRoleTool:
			role = "Tool"
		}
		b.WriteString(fmt.Sprintf("## %d. %s\n\n", i+1, role))

		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				b.WriteString(block.Text + "\n")
			case "tool_use":
				b.WriteString(fmt.Sprintf("**Tool call** `%s` _(id `%s`)_\n", block.ToolName, block.ToolUseID))
			case "tool_result":
				status := "ok"
				if block.IsError {
					status = "error"
				}
				b.WriteString(fmt.Sprintf("**Tool result** `%s` _(id `%s`, %s)_\n", block.ToolName, block.ToolUseID, status))
			}
		}
		b.WriteString("---\n\n")
	}

	if outputPath != "" {
		if err := os.WriteFile(outputPath, []byte(b.String()), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "error writing export: %v\n", err)
			os.Exit(1)
		}
		if format == cli.OutputJSON {
			fmt.Printf(`{"kind":"export","session_id":"%s","file":"%s","messages":%d}`+"\n",
				sess.SessionID, outputPath, len(sess.Messages))
		} else {
			fmt.Printf("Export\n  Result           wrote markdown transcript\n  File             %s\n  Session          %s\n  Messages         %d\n",
				outputPath, sess.SessionID, len(sess.Messages))
		}
	} else if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"export","session_id":"%s","file":"%s","messages":%d,"markdown":%s}`+"\n",
			sess.SessionID, resolvedPath, len(sess.Messages), jsonString(b.String()))
	} else {
		fmt.Print(b.String())
	}
}

