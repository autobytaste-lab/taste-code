package main

import (
	"fmt"
	"os"
	"path/filepath"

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
  session    Manage conversation sessions (list, load, save)
  config     Show or validate current configuration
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

		events, err := client.SendMessage(nil, sess.Messages, api.SendOptions{
			SystemPrompt: cfg.SystemPrompt,
			Temperature:  cfg.Temperature,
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

	fmt.Printf("Provider:  %s\n", cfg.DefaultProvider)
	if cfg.Model != nil {
		fmt.Printf("Model:     %s\n", cfg.Model.Name)
	}
	if cfg.BaseURL != nil {
		fmt.Printf("Base URL:  %s\n", *cfg.BaseURL)
	}
	fmt.Printf("Threshold: %d tokens\n", cfg.Compaction.InputTokenThreshold)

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
