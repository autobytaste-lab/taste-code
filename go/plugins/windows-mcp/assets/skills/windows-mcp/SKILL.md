# Windows MCP

Use the bundled `windows-mcp` plugin for full CursorTouch Windows computer-use workflows.

Prefer `windows_computer.snapshot`/`windows_computer.screenshot` before acting. Use labels from Snapshot when available; use coordinates only when labels are absent or stale.

Available wrappers:

- Observe: `windows_computer.snapshot`, `windows_computer.screenshot`, `windows_computer.wait`, `windows_computer.wait_for`
- Cursor/touch/input: `windows_computer.click`, `windows_computer.type`, `windows_computer.scroll`, `windows_computer.move`, `windows_computer.shortcut`, `windows_computer.multi_select`, `windows_computer.multi_edit`
- Apps/terminal: `windows_computer.app`, `windows_computer.powershell`, and terminal-scoped `windows_terminal.*` helpers
- System/data: `windows_computer.clipboard`, `windows_computer.process`, `windows_computer.notification`, `windows_computer.filesystem`, `windows_computer.registry`, `windows_computer.scrape`
- Escape hatch: `windows_computer.use` with `{"tool": "CursorTouchToolName", "arguments": {...}}`

Only use these on Windows hosts with explicit user intent/approval. Avoid destructive filesystem/registry/process operations unless the user requested them.
