// Package session manages conversation persistence, compaction, and workspace-
// isolated session storage. Sessions are stored as JSONL files with per-worktree
// fingerprinting so parallel TasteCode instances never collide.
//
// On-disk layout:
//   <data_dir>/sessions/<workspace_hash>/<session_id>.jsonl
// where <workspace_hash> is a stable 16-char hex digest of the canonical workspace root.
//
// # File layout
//
//   compaction.go        — CompactionConfig, CompactSession: LLM-driven summarization with message pruning and continuation preamble
//   oversized.go         — TruncateTextBlock / AggressiveCompactionConfig: truncates single oversized text blocks to fit token budget
//   session.go           — Session struct: messages, metadata, persistence (LoadFromPath/SaveToPath), rotation after 256KB
//   session_control.go   — SessionStore / SessionHandle / ManagedSessionSummary: workspace-isolated session file management with listing and cleanup
//   store.go             — Store legacy: simpler workspace-scoped session directory helpers (path validation, traversal protection)
//   stringutil.go        — joinStrings / splitLines / trimSpace: internal string helpers for JSONL parsing
package session
