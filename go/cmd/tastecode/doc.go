// Package main is the CLI entry point for TasteCode.
//
// It parses command-line arguments and dispatches to sub-commands including
// interactive REPL mode, single-prompt mode, session management, status checks,
// diagnostics (doctor), init, and export. The main function delegates to
// internal packages: cli for argument parsing, api for LLM communication,
// runtime for conversation orchestration, session for persistence, tui for
// the terminal UI, and commands for slash-command handling.
package main
