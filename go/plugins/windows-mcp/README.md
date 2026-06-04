# Windows MCP Plugin

Bundled independent CursorTouch Windows-MCP plugin for full Windows computer use.

The manifest declares a stdio MCP server named `windows-mcp`. The local wrapper
runs `uvx windows-mcp serve` by default and can be overridden with:

- `TASTECODE_WINDOWS_MCP_COMMAND`
- `TASTECODE_WINDOWS_MCP_ARGS`

TasteCode exposes the upstream tool surface through `windows_computer.use` plus
convenience wrappers:

- Observation: `windows_computer.snapshot`, `windows_computer.screenshot`, `windows_computer.wait`, `windows_computer.wait_for`
- Input/cursor/touch: `windows_computer.click`, `windows_computer.type`, `windows_computer.scroll`, `windows_computer.move`, `windows_computer.shortcut`, `windows_computer.multi_select`, `windows_computer.multi_edit`
- Apps/terminal: `windows_computer.app`, `windows_computer.powershell`, plus scoped `windows_terminal.*` helpers
- System/data: `windows_computer.clipboard`, `windows_computer.process`, `windows_computer.notification`, `windows_computer.filesystem`, `windows_computer.registry`, `windows_computer.scrape`

Enable the plugin through TasteCode plugin settings/commands. These tools are
advertised only on Windows hosts and require normal TasteCode tool permission
approval before actions that can mutate the desktop or system.
