// Package plugin defines the lifecycle hooks and manager for TasteCode plugins.
// Plugins can inject behavior at session start/end, before/after messages,
// tool calls, and compaction events. The manager discovers, loads, and invokes
// registered plugins with structured telemetry.
//
// # File layout
//
//   plugin.go            — Plugin struct: metadata (name, version, hooks), hook registration
//   manager.go           — LifecycleHook enum, Manager: discovers plugins from disk, fires hooks at lifecycle points
//   test_isolation.go    — EnvLock / testCounter: ensures parallel plugin tests don't clobber shared state
package plugin
