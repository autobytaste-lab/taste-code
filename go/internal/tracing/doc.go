// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package tracing provides session-level trace collection for debugging and
// observability. It records structured events (session lifecycle, message flow,
// tool use, compaction) as JSONL files scoped to individual sessions.
//
// # File layout
//
//	tracing.go  — EventType enum, TelemetryEvent struct, TraceStore: per-session trace file management with rotation and flush
package tracing
