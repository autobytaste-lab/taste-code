// Package telemetry collects and persists structured event data about TasteCode's
// execution, including token usage, tool invocations, session lifecycle events,
// and error rates. Events are batched in memory and flushed to JSONL files on disk.
//
// # File layout
//
//   collector.go  — Event struct, TelemetryCollector: in-memory event buffer with configurable batching and flush intervals
package telemetry
