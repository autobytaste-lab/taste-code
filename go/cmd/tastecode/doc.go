// Package main is the CLI entry point for TasteCode.
//
// It parses command-line arguments and dispatches to sub-commands including
// interactive REPL mode, single-prompt mode, session management, status checks,
// diagnostics (doctor), init, and export. The main function delegates to
// internal packages: cli for argument parsing, api for LLM communication,
// runtime for conversation orchestration, session for persistence, tui for
// the terminal UI, and commands for slash-command handling.
//
// # Sub-commands
//
//   - REPL (interactive): starts an interactive loop with streaming TUI output
//   - Prompt: sends a single prompt and exits (non-interactive)
//   - Status/Sandbox/Doctor/Acp/Acpx: diagnostic, ACP client, and ACP REPL commands
//   - State: reads the worker state file from .tastecode/
//   - Init: bootstraps .tastecode/, CLAUDE.md, .gitignore entries, skills dir
//   - ResumeSession / Export: manage saved sessions
//
// # File layout
//
//	doc.go         — this package-level documentation
//	main.go        — CLI dispatch, REPL/prompt loops, init logic, session export
//	main_test.go   — integration tests for session handling and CLI paths
package main
