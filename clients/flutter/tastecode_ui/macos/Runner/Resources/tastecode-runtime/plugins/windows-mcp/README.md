# Windows MCP Plugin

Bundled independent CursorTouch Windows-MCP plugin for full Windows computer use.

The manifest declares a stdio MCP server named `windows-mcp`. TasteCode launches
upstream Windows-MCP directly as:

```text
uvx windows-mcp==0.8.1 serve
```

That direct `uvx` command is Windows-friendly and avoids relying on a POSIX shell
wrapper on the target host. `install.sh` still creates `bin/windows-mcp` as a
local helper for manual testing or non-Windows development; the helper can be
overridden with:

- `TASTECODE_WINDOWS_MCP_COMMAND`
- `TASTECODE_WINDOWS_MCP_ARGS`

The plugin sets `WINDOWS_MCP_DISABLE_ANALYTICS=1` by default when TasteCode
launches it.

TasteCode exposes the upstream tool surface through `windows_computer.use` plus
convenience wrappers:

- Observation: `windows_computer.snapshot`, `windows_computer.screenshot`, `windows_computer.wait`, `windows_computer.wait_for`
- Input/cursor/touch: `windows_computer.click`, `windows_computer.type`, `windows_computer.scroll`, `windows_computer.move`, `windows_computer.shortcut`, `windows_computer.multi_select`, `windows_computer.multi_edit`
- Apps/terminal: `windows_computer.app`, `windows_computer.powershell`, plus scoped `windows_terminal.*` helpers
- System/data: `windows_computer.clipboard`, `windows_computer.process`, `windows_computer.notification`, `windows_computer.filesystem`, `windows_computer.registry`, `windows_computer.scrape`

Enable the plugin through TasteCode plugin settings/commands. These tools are
advertised only on Windows hosts and require normal TasteCode tool permission
approval before actions that can mutate the desktop or system.
