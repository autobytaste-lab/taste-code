// Package config loads, merges, validates, and types the TasteCode configuration
// hierarchy (global → project-local → local overrides). It reads settings.json,
// .tastecode.json, and environment variables to produce a single RuntimeConfig.
//
// # File layout
//
//   manager.go     — Config struct: loads settings from disk, merges layers, applies env overrides
//   types.go       — Provider, PermissionMode, RuntimeFeatureConfig, MCP/Git/Plugin config structs + DefaultSettingsJSON
//   validate.go    — DiagnosticKind, Validate: detects unknown keys, wrong types, deprecated fields
//   jsonutil.go    — JsonType helpers for introspecting JSON values during validation
package config
