// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package tastecodeapp contains the TasteCode CLI application implementation.
//
// The cmd/tastecode package is intentionally only a thin executable entrypoint.
// This package parses command-line arguments and dispatches to sub-commands
// including interactive REPL mode, single-prompt mode, session management,
// status checks, diagnostics (doctor), init, and export.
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
//	main.go        — CLI dispatch into command handlers
//	*_test.go      — integration tests for session handling and CLI paths
package tastecodeapp
