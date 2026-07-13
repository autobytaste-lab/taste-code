// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package cli handles command-line argument parsing, help rendering, input
// classification, and event rendering for the TasteCode CLI.
//
// # File layout
//
//	args.go             — ParseArgs: converts os.Args into typed action structs (Help, Version, REPL, etc.)
//	help.go             — RenderHelp / RenderHelpTopic: generates user-facing help text matching Rust's output
//	input.go            — ParseInput: classifies raw user strings as slash-commands vs regular messages
//	render.go           — Renderer: formats assistant events (text deltas, tool blocks) with optional ANSI colors
//	slash_commands.go   — SlashHandler / CommandRegistry: legacy in-line slash-command handlers for the REPL
package cli
