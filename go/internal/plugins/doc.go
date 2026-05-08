// Package plugins defines the HookType enumeration and shared types used by the
// plugin system. It is a thin abstraction layer that other packages (runtime,
// plugin) depend on to avoid circular imports.
//
// # File layout
//
//   plugin.go  — HookType enum: the set of lifecycle hook points plugins may subscribe to
package plugins
