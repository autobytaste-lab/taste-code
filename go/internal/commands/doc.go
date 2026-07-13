// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package commands implements slash-command parsing, registration, and execution
// for the TasteCode REPL. Commands are sourced from built-ins (builtin), feature-
// gated definitions, or internal-only hidden commands.
//
// # File layout
//
//	slash_commands.go  — SlashCommand / CommandContext: handler invocation, context wiring to runtime services
//	spec.go            — CommandSource, SlashCommandSpec: declarative command metadata and help text
package commands
