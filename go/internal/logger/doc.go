// Package logger provides structured JSONL operational logging for TasteCode.
// It supports per-session log files, environment-driven configuration, and a
// hierarchical logger that can be scoped to individual sessions.
//
// # File layout
//
//   logger.go  — Config, Logger: initialization from env vars (TASTECODE_LOG_*), JSONL write, session-scoped sub-loggers
package logger
