// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package tui implements the terminal user interface for TasteCode's interactive
// REPL mode. It uses Bubble Tea (TUI framework) and Lip Gloss styling to render
// a rich, streaming, themed interface with session metadata, context-window tracking,
// tool blocks, turn summaries, and a pager.
//
// # File layout
//
//	bubble_repl.go           — BubbleREPLConfig / BubbleREPLStreamEvent: the main TUI model, init, update loop, and submit orchestration
//	components.go            — Reusable Lip Gloss styled component builders (badges, labels, dividers)
//	diff_viewer.go           — Diff viewer for file edit previews within the TUI
//	gradient_header.go       — Gradient-colored header bar rendering
//	layout.go                — Layout constants and responsive width calculations for the REPL frame
//	pager.go                 — Paged output renderer for long tool results or agent outputs
//	render.go                — RenderTurn / RenderStream: assembles the full TUI frame from state, theme, and events
//	search.go                — Full-text search within conversation history in the TUI
//	session_picker.go        — SessionPicker: interactive list view for selecting/creating sessions from the TUI
//	short_stream.go          — ShortStream renderer for single-turn non-interactive prompts with streaming output
//	status_bar.go            — StatusBar: bottom bar showing model, provider, permission mode, and context usage
//	streaming_renderer.go    — StreamingRenderer: incremental text rendering as SSE deltas arrive
//	theme.go                 — Theme / ThemeVariant: color palette definitions (dark/light/auto) for Lip Gloss styling
//	thinking_line.go         — ThinkingLine: animated indicator while the LLM is reasoning/processing
//	tool_block.go            — ToolBlockView: renders tool-use and tool-result blocks with syntax-highlighted input/output
//	turn_summary.go          — TurnSummaryRenderer: summarizes a completed conversation turn (token usage, time elapsed)
package tui
