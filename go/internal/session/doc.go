// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package session manages conversation persistence, compaction, and workspace-
// isolated session storage. Sessions are stored as JSONL files with per-worktree
// fingerprinting so parallel TasteCode instances never collide.
//
// The package owns the lifecycle of a conversation transcript: creating session
// IDs, appending messages, repairing malformed tool blocks, rotating oversized
// JSONL files, compacting long histories, exporting transcripts, resolving
// workspace-scoped session references for CLI commands, and preserving recovery
// backups before destructive context-reduction steps.
//
// Context backups are stored inside the workspace rather than the global session
// directory so a project carries its own recovery points when context compaction
// removes messages from the active transcript.
//
// Session todos are also session-scoped by default, preventing one conversation
// in a workspace from overwriting another conversation's task list.
//
// On-disk layout:
//
//	<data_dir>/sessions/<workspace_hash>/<session_id>.jsonl
//
// where <workspace_hash> is a stable 16-char hex digest of the canonical workspace root.
//
// # File layout
//
//	compaction.go        — CompactionConfig, CompactSession: LLM-driven summarization with message pruning and continuation preamble
//	oversized.go         — TruncateTextBlock / AggressiveCompactionConfig: truncates single oversized text blocks to fit token budget
//	session.go           — Session struct: messages, metadata, persistence (LoadFromPath/SaveToPath), rotation after 256KB
//	session_control.go   — SessionStore / SessionHandle / ManagedSessionSummary: workspace-isolated session file management with listing and cleanup
//	store.go             — Store legacy: simpler workspace-scoped session directory helpers (path validation, traversal protection)
//	stringutil.go        — joinStrings / splitLines / trimSpace: internal string helpers for JSONL parsing
package session
