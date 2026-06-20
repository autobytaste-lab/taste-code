# Windows Terminal Computer-Use Provider Design

## Summary

TasteCode should support Windows terminal/computer-use control by integrating with a local Windows computer-use MCP backend. The first backend should be [CursorTouch/Windows-MCP](https://github.com/CursorTouch/Windows-MCP), wrapped by TasteCode with a smaller, safer, terminal-oriented tool surface.

The recommended v1 architecture is hybrid:

1. TasteCode detects and configures a Windows-local MCP provider.
2. Windows-MCP provides proven Windows desktop automation primitives: screenshots, UI Automation tree snapshots, coordinate/label-based input, process/shell access, clipboard, app/window interaction, and wait conditions.
3. TasteCode exposes higher-level terminal tools such as `windows_terminal.open`, `windows_terminal.focus`, `windows_terminal.send_command`, and `windows_terminal.snapshot`.
4. TasteCode permission-gates terminal control separately from full desktop control.

This gives TasteCode immediate Windows computer-use capability without reimplementing Windows UI Automation, while preserving a TasteCode-owned API that can later target a native Windows implementation.

## Goals

- Allow TasteCode agents to operate a real Windows terminal session end-to-end.
- Use Windows-MCP as the initial Windows computer-use backend/provider.
- Expose a TasteCode-native terminal abstraction instead of requiring agents to reason directly about raw Windows-MCP tools.
- Support text-first operation through UI Automation snapshots and labels, with screenshot/vision as optional enrichment.
- Provide setup/status flows in the TasteCode UI for Windows provider availability.
- Provide runtime host-environment detection so Windows-only tools appear only on Windows or when connected to a Windows provider.
- Add clear permissions for terminal control and broader desktop control.
- Keep the public TasteCode tool names stable enough to later swap Windows-MCP for a native backend.

## Non-goals

- Reimplement Windows UI Automation, screenshot capture, virtual desktop handling, keyboard/mouse simulation, or browser DOM extraction in v1.
- Make Windows-MCP the permanent internal implementation.
- Require computer vision for terminal control.
- Provide unrestricted desktop automation by default.
- Support remote Windows hosts in the first implementation unless they are explicitly configured as a trusted provider endpoint.
- Guarantee perfect terminal prompt detection across every shell/theme/font in v1.
- Replace existing TasteCode shell or workspace tools on non-Windows platforms.

## Windows-MCP reference architecture

The reference implementation was cloned into `.tmp/windows-mcp-reference` during design exploration. Key files inspected:

- `README.md`
- `src/windows_mcp/__main__.py`
- `src/windows_mcp/tools/__init__.py`
- `src/windows_mcp/tools/snapshot.py`
- `src/windows_mcp/tools/input.py`
- `src/windows_mcp/desktop/service.py`

Important Windows-MCP patterns to use:

- It runs as a Windows-local MCP server via commands such as:

  ```shell
  uvx windows-mcp serve
  uvx windows-mcp serve --transport sse --host localhost --port 8000
  uvx windows-mcp serve --transport streamable-http --host localhost --port 8000
  ```

- It supports installation as a per-user scheduled task named `windows-mcp-server`, with wrapper/logs under `~/.windows-mcp`.
- It registers tools through modular FastMCP modules:

  ```text
  app
  shell
  filesystem
  snapshot
  input
  scrape
  multi
  clipboard
  process
  notification
  registry
  ```

- Its core `Desktop` service captures:
  - active window
  - open windows
  - current/all virtual desktops
  - cursor position
  - screenshot data
  - screenshot backend metadata
  - UI Automation tree state
  - browser DOM-mode state when requested

- Its key observation tools are:
  - `Snapshot`: full desktop state, active/open windows, UI tree labels/coordinates, optional screenshot, optional annotations, optional DOM mode, optional display filter.
  - `Screenshot`: faster screenshot-first capture that skips full UI tree extraction.

- Its key action tools are:
  - `Click`: click coordinates or a label from the previous snapshot.
  - `Type`: type into coordinates or a label, with clear/caret/enter options.
  - `Scroll`
  - `Move`
  - `Shortcut`
  - `Wait`
  - `WaitFor`

- Its label-based interaction loop is well suited for LLMs:

  ```text
  Snapshot -> inspect labeled UI elements -> Click(label=...) / Type(label=...) / WaitFor(...)
  ```

- It does not require vision by default. UIA tree snapshots enable text-first operation.
- For HTTP transports it includes security middleware concepts such as auth keys, OAuth-only mode, IP allowlists, and allowed origins.

TasteCode should treat Windows-MCP as an implementation backend, not as the product-level API exposed to agents.

## Proposed TasteCode architecture

### Components

```text
TasteCode Flutter UI
  -> setup/status panels and permission prompts

TasteCode Go runtime
  -> host environment detection
  -> provider registry
  -> MCP client/bridge
  -> TasteCode terminal tool wrappers
  -> permission checks and audit events

Windows-MCP local server on Windows
  -> desktop snapshots
  -> UIA tree
  -> screenshots
  -> keyboard/mouse input
  -> process/shell/window/app primitives
```

### Provider model

Add a Windows computer-use provider concept to the runtime. The provider describes how TasteCode reaches Windows-MCP:

```json
{
  "id": "windows-mcp-local",
  "kind": "windows_computer_use",
  "backend": "windows-mcp",
  "transport": "stdio|sse|streamable-http",
  "command": "uvx",
  "args": ["windows-mcp", "serve"],
  "host": "127.0.0.1",
  "port": 8000,
  "auth": {
    "mode": "none|auth-key|oauth"
  },
  "capabilities": [
    "desktop.snapshot",
    "desktop.input",
    "desktop.window",
    "terminal.control"
  ]
}
```

The exact persisted schema can follow existing TasteCode settings conventions, but the runtime should normalize provider state into this shape internally.

### Runtime flow

1. TasteCode starts on Windows or detects a configured Windows computer-use provider.
2. Runtime checks provider status:
   - command exists
   - Python/uv dependency exists when using `uvx`
   - Windows-MCP responds to MCP initialize/list-tools
   - provider exposes expected tools such as `Snapshot`, `Click`, `Type`, `Shortcut`, and `WaitFor`
3. TasteCode registers its terminal wrapper tools only when provider status is healthy and permissions allow them.
4. Agent calls a TasteCode terminal tool.
5. Wrapper translates the request into one or more Windows-MCP calls.
6. Wrapper returns terminal-focused, low-noise output to the agent.

## TasteCode tool/API surface

TasteCode should expose high-level terminal tools first. Raw desktop tools should be optional and separately permissioned.

### `windows_terminal.open`

Open a Windows terminal application and optionally run an initial command.

Inputs:

```json
{
  "shell": "powershell|cmd|pwsh|wsl|default",
  "cwd": "C:\\path\\to\\workspace",
  "command": "optional command",
  "title": "optional window title"
}
```

Behavior:

- Prefer Windows Terminal when available.
- Fall back to PowerShell/cmd if Windows Terminal is unavailable.
- Use Windows-MCP app/shell/process primitives to launch.
- Call `Snapshot`/`WaitFor` to confirm the terminal is active or visible.
- Return a terminal session id owned by TasteCode.

### `windows_terminal.focus`

Focus a known terminal session/window.

Inputs:

```json
{
  "session_id": "..."
}
```

Behavior:

- Use cached window metadata when available.
- Fall back to Windows-MCP snapshot/window matching by title/process/name.
- Bring the terminal to the foreground.

### `windows_terminal.snapshot`

Return terminal-oriented observation data.

Inputs:

```json
{
  "session_id": "...",
  "include_screenshot": false,
  "include_raw_ui_tree": false
}
```

Response should include:

- active/focused window name
- likely terminal text from UIA nodes
- cursor/prompt hints when detectable
- recent command status hints when available
- optional screenshot content when requested
- optional raw Windows-MCP UI tree details for debugging

### `windows_terminal.send_text`

Type text into the focused terminal without automatically pressing Enter.

Inputs:

```json
{
  "session_id": "...",
  "text": "..."
}
```

Behavior:

- Focus terminal first.
- Use Windows-MCP `Type` when a label/coordinate target is available, or `Shortcut`/keyboard input when needed.
- Do not press Enter unless explicitly requested by caller.

### `windows_terminal.send_command`

Send a command to the terminal and press Enter.

Inputs:

```json
{
  "session_id": "...",
  "command": "go test ./...",
  "wait": {
    "mode": "none|prompt|text|timeout",
    "text": "optional expected text",
    "timeout_seconds": 30
  }
}
```

Behavior:

- Focus terminal.
- Type command.
- Press Enter.
- Optionally wait for prompt/text/timeout using `WaitFor`, repeated `Snapshot`, or terminal heuristics.
- Return a concise observation summary.

### `windows_terminal.shortcut`

Send terminal-scoped shortcuts such as Ctrl+C or Ctrl+L.

Inputs:

```json
{
  "session_id": "...",
  "keys": ["ctrl", "c"]
}
```

Behavior:

- Focus terminal first.
- Use Windows-MCP `Shortcut`.
- Restrict allowed shortcuts in default permission mode; broader shortcuts require desktop-control permission.

### `windows_terminal.close` / `windows_terminal.kill`

Close or kill the terminal session.

Inputs:

```json
{
  "session_id": "...",
  "force": false
}
```

Behavior:

- Graceful close when possible.
- Force kill only when explicitly requested and permissioned.

## Raw desktop tools

TasteCode may expose a second capability tier that proxies Windows-MCP raw tools. This should not be enabled by default for normal coding agents.

Candidate raw tools:

- `windows_desktop.snapshot`
- `windows_desktop.screenshot`
- `windows_desktop.click`
- `windows_desktop.type`
- `windows_desktop.scroll`
- `windows_desktop.move`
- `windows_desktop.shortcut`
- `windows_desktop.wait_for`

Raw desktop control should require a stronger permission than terminal control because it can interact with any visible application.

## Permissions and safety model

Computer-use control is high risk. TasteCode should distinguish these capability levels:

```text
windows_terminal.observe
windows_terminal.input
windows_terminal.process_control
windows_desktop.observe
windows_desktop.input
windows_desktop.process_control
```

Default recommendation:

- Terminal observation can be allowed after explicit provider setup.
- Terminal input should require explicit per-session or per-agent approval.
- Terminal process kill/control should require stronger approval.
- Full desktop observation/input should be opt-in and disabled by default.

Safety requirements:

- Show provider status and active capability tier in the UI.
- Log/audit tool calls that send input, shortcuts, or process control actions.
- Require localhost binding by default for HTTP transports.
- Require auth key or equivalent protection for HTTP/SSE transports unless stdio is used.
- Do not expose raw desktop tools to agents unless user enables desktop control.
- Prevent accidental broad shortcut use by terminal wrappers where possible.
- Prefer scoped terminal tools over raw `Click`/`Type` in agent prompts.

## Windows setup/install flow

TasteCode UI should provide a Windows provider card with states:

```text
Unavailable: not Windows and no remote provider configured
Missing dependency: uv/uvx not found
Not installed: Windows-MCP not available
Stopped: provider configured but not running
Healthy: provider responds and expected tools are present
Error: provider responds but capability validation failed
```

Suggested setup actions:

1. Detect Windows host.
2. Check `uvx` or `windows-mcp` executable availability.
3. Offer install instructions or automated setup:

   ```shell
   uv tool install windows-mcp
   ```

   or run on demand:

   ```shell
   uvx windows-mcp serve
   ```

4. For persistent operation, reference Windows-MCP's scheduled task install path:

   ```shell
   windows-mcp install
   windows-mcp uninstall
   ```

5. Validate by calling MCP initialize/list-tools.
6. Show expected tools and capability status.

TasteCode should not silently install or start a full desktop automation provider without clear user confirmation.

## Runtime integration points in TasteCode

Current repository exploration found relevant runtime files:

- `go/internal/runtime/host_environment.go`
- `go/internal/runtime/mvp_tool_specs.go`
- `go/internal/runtime/tool_executor.go`
- `go/internal/runtime/tool_registry_test.go`
- `go/internal/runtime/conversation_test.go`

Likely implementation areas:

### Host environment detection

Extend host environment metadata to include:

- OS is Windows
- Windows computer-use provider configured
- provider executable availability
- provider transport availability
- provider health/capability summary

### Tool registry/specs

Add conditional tool specs for `windows_terminal.*` and optional `windows_desktop.*` tools. Tool specs should advertise tools only when capability and permissions are present.

### Tool executor

Add execution handlers that route TasteCode wrapper calls to the configured MCP provider. The executor should enforce permissions before proxying any action.

### Flutter UI

Current modified UI files suggest there is active work around home/workspace/settings surfaces:

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_workspace.dart`

The provider card/status UI likely belongs in settings or workspace configuration, depending on existing product organization.

## Testing strategy

### Unit tests

- Provider config parsing and normalization.
- Host environment detection on Windows/non-Windows.
- Tool registration gating by OS/provider/permission.
- Permission checks for terminal observation/input/process control.
- Translation of terminal wrapper calls to Windows-MCP calls.
- Error mapping from provider failures to TasteCode-friendly messages.

### Integration tests with fake MCP server

Use a fake MCP server that exposes Windows-MCP-like tools:

- `Snapshot`
- `Screenshot`
- `Click`
- `Type`
- `Shortcut`
- `WaitFor`

Verify:

- status check succeeds when expected tools exist
- status check fails clearly when tools are missing
- `windows_terminal.open` sequences provider calls correctly
- `windows_terminal.send_command` focuses, types, enters, and waits
- raw desktop tools are hidden unless permissioned

### Windows-only smoke tests

On a Windows runner or manual test machine:

- install/start Windows-MCP
- validate provider health
- open Windows Terminal or PowerShell
- send a simple command such as `echo TASTECODE_WINDOWS_TERMINAL_TEST`
- snapshot and detect output text
- send Ctrl+C/Ctrl+L shortcut where appropriate
- close or kill test terminal session

### Safety tests

- HTTP provider without auth is rejected or warned when not bound to localhost.
- Desktop input tools are denied when only terminal permission is granted.
- Force-kill is denied without process-control permission.
- Shortcut allowlist is enforced for terminal-only permission.

## Phased rollout

### Phase 1: Provider bridge and status

- Add Windows-MCP provider configuration shape.
- Add host/provider health detection.
- Validate expected Windows-MCP tools.
- Show setup/status in UI.
- No agent-facing input tools yet.

### Phase 2: Terminal observe/open/focus

- Add `windows_terminal.open`.
- Add `windows_terminal.focus`.
- Add `windows_terminal.snapshot`.
- Add terminal observe permission.

### Phase 3: Terminal input

- Add `windows_terminal.send_text`.
- Add `windows_terminal.send_command`.
- Add `windows_terminal.shortcut` with conservative allowlist.
- Add wait modes and prompt/text detection heuristics.

### Phase 4: Process control and optional desktop proxy

- Add `windows_terminal.close`/`kill`.
- Add optional raw `windows_desktop.*` proxy tools.
- Add stronger permissions and UI controls for full desktop automation.

### Phase 5: Native backend exploration

- Evaluate whether TasteCode should implement native Windows automation.
- Keep `windows_terminal.*` API stable while swapping or adding backends.

## Risks and mitigations

### Windows-MCP API drift

Risk: Windows-MCP tool names or parameters change.

Mitigation: validate provider capabilities at startup, isolate translations in a provider adapter, and version/status-report backend metadata.

### Full desktop control is too broad

Risk: Agents may interact with unrelated applications.

Mitigation: expose terminal wrappers by default, keep raw desktop tools opt-in, require stronger permissions, and show active capability state in UI.

### Prompt detection is unreliable

Risk: Terminal output parsing varies across shells/themes.

Mitigation: support multiple wait modes (`none`, `timeout`, `text`, `prompt`), default to explicit text/timeout where possible, and expose snapshot summaries rather than claiming exact command completion in all cases.

### Setup friction

Risk: Python/uv/Windows-MCP dependencies may be confusing.

Mitigation: provider status UI, explicit commands, automated checks, and clear logs/errors. Prefer `uvx windows-mcp serve` for quick start and `windows-mcp install` for persistent operation.

### Transport security

Risk: HTTP/SSE provider exposed beyond localhost.

Mitigation: default to stdio or localhost, require auth key/OAuth for HTTP transports, warn or block unsafe host bindings.

## Open implementation questions

- Should TasteCode prefer stdio launch-on-demand or HTTP connection to a persistent Windows-MCP task for v1?
- Should provider configuration live in global settings, workspace settings, or both?
- What is the exact permission UX for one-time vs persistent terminal input access?
- How should TasteCode represent terminal sessions across app restarts?
- Which shortcuts are safe enough for terminal-only permission by default?

## Decision

Use the hybrid architecture:

- Windows-MCP is the initial backend for Windows computer-use primitives.
- TasteCode exposes `windows_terminal.*` tools as the stable agent-facing API.
- Raw `windows_desktop.*` proxy tools are optional and separately permissioned.
- v1 emphasizes setup/status, terminal observation, terminal input, and safety controls rather than reimplementing Windows automation natively.
