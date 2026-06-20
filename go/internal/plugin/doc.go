// Package plugin owns TasteCode's plugin manifest and lifecycle model.
//
// It discovers plugin.json files, validates bundled/external plugin descriptors,
// tracks enabled registered plugins, exposes manifest-declared direct tools, and
// fires coarse lifecycle hooks. It intentionally does not implement MCP protocol
// servers and does not provide the helper framework used inside plugin tool
// binaries; those live in MCP packages and internal/plugintool.
package plugin
