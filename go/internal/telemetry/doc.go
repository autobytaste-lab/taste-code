// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package telemetry collects and persists structured event data about TasteCode's
// execution, including token usage, tool invocations, session lifecycle events,
// and error rates. Events are batched in memory and flushed to JSONL files on disk.
//
// # File layout
//
//	collector.go       — legacy batched collector
//	identity.go        — client identity and provider request profile
//	event_contract.go  — runtime telemetry event union and sink port
//	memory_sink.go     — concurrent in-memory sink
//	jsonl_sink.go      — buffered JSONL sink
package telemetry
