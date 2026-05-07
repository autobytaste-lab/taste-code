# TasteCode End-User macOS Desktop Gateway Plan

Last updated: 2026-05-07

## 0. Product Direction

TasteCode should feel like a normal consumer desktop app for a **non-technical macOS user**.

The user should not need to know about:

- Go binaries.
- Terminals.
- TUI commands.
- Local ports.
- Cloudflare Tunnel commands.
- Runtime processes.
- Config files.
- MCP server setup.
- Shell paths.

Instead, the user installs **TasteCode.app**, opens it, signs in or starts locally, and the app manages the complete local system:

```text
TasteCode.app
  ├─ Desktop UI
  ├─ Local server supervisor
  ├─ Go execution runtime
  ├─ TUI-compatible command interface
  ├─ Config/profile manager
  ├─ Cloudflare Tunnel gateway
  ├─ Mobile pairing service
  ├─ Logs/diagnostics
  └─ Auto-update/repair flow
```

The internal system can still use the existing Go runtime, web API, TUI, tools, MCP, and config architecture. The difference is that the desktop app becomes the **friendly installer, launcher, supervisor, and control surface**.

---

## 1. End-User Experience

### 1.1 Install

User downloads:

```text
TasteCode.dmg
```

They drag:

```text
TasteCode.app → Applications
```

Then open TasteCode from Launchpad or Finder.

Expected first-run experience:

1. macOS Gatekeeper prompt is handled with proper signing/notarization.
2. TasteCode opens a welcome screen.
3. App checks/install-bundled runtime components automatically.
4. User chooses:
   - **Use local projects on this Mac**.
   - **Pair iPhone/iPad**.
   - **Sign in for cloud features** later.
5. App starts the local TasteCode system in the background.
6. User lands in a simple chat/workspace UI.

No terminal should be required for the primary flow.

### 1.2 Daily Use

User opens TasteCode.app and sees:

- Project picker.
- Chat with TasteCode.
- Files and changes.
- Run/test/deploy progress.
- Permission approvals.
- Mobile pairing button.
- Settings.
- Health indicator.

Behind the scenes, the app ensures:

- Local server is running.
- Go runtime is healthy.
- Config is loaded.
- Workspace permissions are valid.
- Mobile gateway is off unless enabled.
- Tunnel auth is enforced when public access is enabled.

### 1.3 Mobile Access

User clicks:

```text
Connect iPhone / iPad
```

Then chooses:

- **Same Wi-Fi**: use LAN URL.
- **Anywhere**: enable secure Cloudflare Tunnel.

The app displays:

- QR code.
- Pairing code.
- Connection status.
- Security explanation in plain language.

Example copy:

```text
Your iPhone can connect to this Mac securely.
Only devices with this pairing code can access TasteCode.
The code expires in 5 minutes.
```

---

## 2. System Architecture

```text
┌──────────────────────────────────────────────────────────┐
│ TasteCode.app                                            │
│                                                          │
│  ┌────────────────────────────────────────────────────┐  │
│  │ Flutter macOS Desktop UI                           │  │
│  │ - Welcome/onboarding                               │  │
│  │ - Chat/workspace                                   │  │
│  │ - Project picker                                   │  │
│  │ - Server health                                    │  │
│  │ - Mobile pairing                                   │  │
│  │ - Settings/config                                  │  │
│  │ - Logs/repair                                      │  │
│  └───────────────────────┬────────────────────────────┘  │
│                          │ Local HTTP/SSE/WS             │
│                          ▼                               │
│  ┌────────────────────────────────────────────────────┐  │
│  │ TasteCode Local Server / Gateway                   │  │
│  │ go/internal/webui + gateway layer                  │  │
│  │ - /api/session                                     │  │
│  │ - /api/turn                                        │  │
│  │ - /api/files                                       │  │
│  │ - /api/diff                                        │  │
│  │ - /api/settings                                    │  │
│  │ - /api/pairing                                     │  │
│  │ - /api/terminals/{id}/ws                           │  │
│  │ - auth middleware                                  │  │
│  │ - tunnel public URL                                │  │
│  │ - health/diagnostics                               │  │
│  └───────────────────────┬────────────────────────────┘  │
│                          │ Internal runtime calls         │
│                          ▼                               │
│  ┌────────────────────────────────────────────────────┐  │
│  │ Go Execution Runtime                               │  │
│  │ go/internal/runtime                                │  │
│  │ - conversation engine                              │  │
│  │ - tools                                            │  │
│  │ - shell execution                                  │  │
│  │ - agents/team/cron                                 │  │
│  │ - permissions                                      │  │
│  │ - MCP                                              │  │
│  │ - sessions                                         │  │
│  └───────────────────────┬────────────────────────────┘  │
│                          │ Workspace/files/processes      │
│                          ▼                               │
│  ┌────────────────────────────────────────────────────┐  │
│  │ User Workspace + Local System                       │  │
│  │ - selected project folders                          │  │
│  │ - git/files/diffs                                   │  │
│  │ - package managers/tests                            │  │
│  │ - logs/artifacts                                    │  │
│  └────────────────────────────────────────────────────┘  │
│                                                          │
│  Optional:                                               │
│  ┌────────────────────────────────────────────────────┐  │
│  │ cloudflared managed process                         │  │
│  │ - secure public HTTPS/WSS tunnel                    │  │
│  │ - mobile access outside LAN                         │  │
│  └───────────────────────┬────────────────────────────┘  │
└──────────────────────────┼───────────────────────────────┘
                           │ HTTPS/WSS
                           ▼
┌──────────────────────────────────────────────────────────┐
│ Cloudflare Edge                                          │
└──────────────────────────┬───────────────────────────────┘
                           │ HTTPS/WSS + bearer token
                           ▼
┌──────────────────────────────────────────────────────────┐
│ TasteCode iOS App                                        │
│ - Pair by QR/code                                        │
│ - Chat                                                   │
│ - Approve actions                                        │
│ - View files/diffs                                       │
│ - Receive runtime stream                                 │
└──────────────────────────────────────────────────────────┘
```

---

## 3. Main Components

### 3.1 TasteCode.app

The macOS app is the primary product surface for non-technical users.

Responsibilities:

- First-run onboarding.
- Runtime installation/verification.
- Local server supervision.
- Project folder selection.
- Chat/workspace UI.
- Settings UI.
- Mobile pairing UI.
- Gateway/tunnel toggle.
- Logs and repair actions.
- User-friendly error messages.

The app should not require users to run `tastecode` manually.

### 3.2 App Supervisor

A small supervisor layer should manage background services.

Responsibilities:

- Start/stop the local Go server.
- Restart server after crash.
- Detect runtime health.
- Rotate logs.
- Expose status to Flutter UI.
- Ensure only one runtime instance per user profile unless advanced mode is enabled.

Implementation options:

1. **MVP:** Flutter macOS app invokes a bundled helper binary with user approval.
2. **Production:** Signed privileged or non-privileged helper using macOS LaunchAgent.
3. **Developer fallback:** `server.sh` remains available for technical users.

Suggested process model:

```text
TasteCode.app
  └─ tastecode-helper
       ├─ tastecode web --managed-desktop
       └─ cloudflared tunnel --url http://127.0.0.1:8765 optional
```

### 3.3 Go Local Server / Gateway

The existing `go/internal/webui` server becomes the local gateway.

Responsibilities:

- Expose desktop/mobile runtime API.
- Serve health/session data.
- Handle chat turns.
- Stream assistant/tool events.
- Expose file/diff data.
- Handle terminal WebSocket.
- Handle settings changes.
- Enforce pairing-token auth for remote access.
- Advertise LAN/public URLs.
- Report tunnel status.

### 3.4 Go Execution Runtime

The runtime remains the single execution engine.

Responsibilities:

- Conversation state.
- Provider/model routing.
- Tool execution.
- Bash/shell sandboxing.
- File edits.
- Permission requests.
- MCP tools/resources.
- Agents, workers, teams, cron, automation.
- Session persistence.

The mobile and desktop apps should never bypass this runtime.

### 3.5 TUI / CLI

The TUI remains important, but becomes an **advanced and recovery interface**, not the default end-user path.

TUI roles:

- Developer/power-user interface.
- Debugging runtime issues.
- Running TasteCode in terminal-only environments.
- Parity with desktop runtime features.
- Recovery when desktop UI cannot start.

The same runtime and config should power both:

```text
TasteCode.app → local server → runtime
Terminal TUI   → runtime
```

Avoid divergent behavior between desktop UI and TUI.

### 3.6 Config System

Non-technical users need settings screens, not JSON editing.

Config layers:

```text
Built-in defaults
  ↓
App-managed user profile config
  ↓
Project config
  ↓
Advanced manual config
  ↓
Environment variables for developers/CI
```

Suggested config locations:

```text
~/Library/Application Support/TasteCode/config.json
~/Library/Application Support/TasteCode/profiles/default.json
~/Library/Logs/TasteCode/
~/.tastecode/                       advanced compatibility path
```

Settings UI should manage:

- Provider/model choice.
- Permission mode.
- Default projects folder.
- Mobile access enabled/disabled.
- Cloudflare Tunnel mode.
- MCP integrations.
- Runtime logs.
- Reset/repair options.

### 3.7 Cloudflare Tunnel Gateway

Cloudflare Tunnel should be presented as a friendly feature:

```text
Use TasteCode from your iPhone anywhere
```

Behind the scenes:

```sh
cloudflared tunnel --url http://127.0.0.1:8765
```

Gateway responsibilities:

- Start/stop `cloudflared`.
- Parse generated `https://*.trycloudflare.com` URL.
- Expose public URL through `/api/pairing`.
- Require bearer auth on all non-pairing endpoints.
- Show status in desktop UI.
- Disable tunnel when user turns off mobile-anywhere mode.

---

## 4. Installation and Packaging Design

### 4.1 macOS App Bundle

Package:

```text
TasteCode.app
  Contents/MacOS/TasteCode                  Flutter app executable
  Contents/Resources/bin/tastecode          Go runtime/server binary
  Contents/Resources/bin/tastecode-helper   supervisor helper optional
  Contents/Resources/bin/cloudflared        optional bundled tunnel binary or downloader
  Contents/Resources/default-config/        default settings/templates
  Contents/Resources/docs/                  offline help/getting-started
```

### 4.2 Signing and Notarization

Required for non-technical users:

- Sign Flutter app.
- Sign Go binaries.
- Sign helper tools.
- Notarize DMG/app.
- Hardened runtime enabled.
- Clear first-run permission messaging.

### 4.3 Runtime Dependencies

The app should avoid requiring Homebrew or manual installs for MVP.

Bundle or self-install:

- `tastecode` Go binary.
- `cloudflared` or managed download flow.
- Default config templates.

Detect optional tools:

- Git.
- Node/npm.
- Python.
- Xcode command line tools.
- Docker.
- Flutter.

When missing, explain in plain language:

```text
TasteCode can chat and edit files now.
To run this project’s tests, macOS needs Apple Command Line Tools.
Install now?
```

---

## 5. First-Run Onboarding

### Step 1: Welcome

```text
Welcome to TasteCode
Build and edit projects with an AI coding assistant on your Mac.
```

Actions:

- Continue.
- Open sample project.
- Choose existing folder.

### Step 2: Local Runtime Check

App checks:

- Bundled `tastecode` exists.
- Server can start.
- Config folder can be created.
- Logs folder can be written.

User sees:

```text
Setting up TasteCode on this Mac…
```

Not:

```text
go run ./cmd/tastecode web --host 127.0.0.1 --port 8765
```

### Step 3: Project Access

macOS requires user folder permission. Ask via native folder picker:

```text
Choose a project folder TasteCode can work on.
```

Store security-scoped bookmark if sandboxed.

### Step 4: Provider Setup

Offer simple choices:

- Use TasteCode recommended AI.
- Connect my own API key.
- Local/offline models later.

Do not expose raw provider routing in first-run unless advanced mode.

### Step 5: Mobile Pairing Optional

Ask:

```text
Do you want to connect your iPhone or iPad?
```

Options:

- Not now.
- Same Wi-Fi.
- Anywhere using secure tunnel.

---

## 6. Runtime API Contract

The desktop app and mobile app use the same local gateway API.

### Public/Local Endpoints

```http
GET /api/health
GET /api/session
GET /api/pairing
POST /api/pairing/verify
```

### Runtime Endpoints

```http
POST /api/turn
POST /api/turn/stop
POST /api/ask/{id}
GET /api/files
GET /api/diff
GET /api/settings
POST /api/settings
GET /api/providers
POST /api/providers/switch
GET /api/terminals
POST /api/terminals
WS /api/terminals/{id}/ws
```

### Desktop Management Endpoints

Add app/supervisor-only endpoints guarded by local token:

```http
GET /api/desktop/status
POST /api/desktop/restart-runtime
POST /api/desktop/open-logs
POST /api/desktop/repair-config
POST /api/desktop/tunnel/start
POST /api/desktop/tunnel/stop
GET /api/desktop/tunnel/status
```

These should not be available through public mobile tunnel unless explicitly allowed for admin devices.

---

## 7. Security Model

### 7.1 Local Desktop

Default:

- Server binds to `127.0.0.1`.
- Desktop app uses local API token generated at launch.
- No public access.
- Workspace access controlled by selected folder permissions.

### 7.2 LAN Mobile

If same-Wi-Fi pairing is enabled:

- Server can bind to `0.0.0.0` or selected LAN interface.
- Pairing code required.
- Bearer token required after pairing.
- User can turn off LAN access.

### 7.3 Cloudflare Tunnel Mobile

If anywhere access is enabled:

- `cloudflared` publishes local gateway.
- `/api/pairing` and `/api/pairing/verify` remain open but rate-limited.
- All other `/api/*` endpoints require bearer token.
- Terminal WebSocket requires token.
- Pairing code expires quickly.
- User can revoke paired devices.

### 7.4 Permissions for Dangerous Actions

Mobile or desktop chat can request actions, but runtime permission policies still apply.

Require explicit approval for:

- Shell commands.
- File writes outside workspace.
- Installing packages.
- Deleting files.
- Git push.
- Deployment.
- Secret access.
- MCP OAuth/auth.
- Long-running autonomous tasks.

---

## 8. Mobile Pairing Design

### Desktop UI

Mobile pairing panel:

```text
Connect iPhone or iPad

Same Wi-Fi:
  http://192.168.1.20:8765

Anywhere:
  Secure tunnel is off [Turn On]

Pairing code:
  482913
  Expires in 04:59

[Show QR Code] [Revoke Devices]
```

### QR Code Payload

```json
{
  "type": "tastecode-runtime-pairing",
  "url": "https://abc-def.trycloudflare.com",
  "code": "482913",
  "expiresAt": "2026-05-07T12:00:00Z"
}
```

### Mobile Flow

1. Scan QR or enter URL.
2. App calls `GET /api/pairing`.
3. User confirms code.
4. App calls `POST /api/pairing/verify`.
5. App stores token securely.
6. App calls `GET /api/session`.
7. App opens chat/workspace.

---

## 9. Config and Profiles

### 9.1 User-Friendly Config Model

Users think in terms of profiles:

```text
Default Profile
  - AI provider
  - permission mode
  - mobile access
  - projects
  - integrations
```

Internally map to existing config structures.

### 9.2 Config Storage

Recommended:

```text
~/Library/Application Support/TasteCode/
  config.json
  profiles/
    default.json
  pairing/
    devices.json
  sessions/
  mcp_oauth/
  logs/
```

Compatibility:

```text
~/.tastecode/
```

The app can import/migrate existing CLI config into the Application Support location.

### 9.3 Advanced Mode

Advanced users can enable:

```text
Settings → Advanced → Show developer options
```

Then expose:

- Raw config path.
- TUI command.
- Runtime port/host.
- MCP JSON.
- Provider routing.
- Environment variables.
- Logs.

---

## 10. TUI Integration

The TUI should remain first-class but not mandatory.

### Desktop UI entry points

Add actions:

```text
Open TasteCode Terminal UI
Copy CLI command
Open logs
Run doctor
```

### Shared Behavior

TUI, desktop, and mobile should use the same:

- Runtime engine.
- Tool registry.
- Permission policy.
- Config manager.
- Session store.
- MCP configuration.
- Provider routing.

### Recovery Flow

If desktop UI cannot connect:

```text
TasteCode is having trouble starting.

[Restart] [Repair Config] [Open Logs] [Open Terminal UI]
```

Terminal command for advanced users:

```sh
/Applications/TasteCode.app/Contents/Resources/bin/tastecode doctor
```

---

## 11. Server and Runtime Lifecycle

### 11.1 States

```text
not_installed
installing
stopped
starting
ready
busy
waiting_for_approval
updating
restarting
failed
repairing
```

### 11.2 Startup Flow

```text
TasteCode.app opens
  ↓
Load app config
  ↓
Check bundled runtime version
  ↓
Start supervisor/helper
  ↓
Start local gateway on loopback
  ↓
Wait for /api/health
  ↓
Load session/project list
  ↓
Show workspace UI
```

### 11.3 Shutdown Flow

When user quits app:

Options:

- Default: keep runtime running for active tasks with menu bar indicator.
- Simple mode: stop runtime when app quits.
- Advanced setting: always keep background runtime alive.

For non-technical users, show clear copy:

```text
TasteCode is still finishing a task. Keep running in the background?
```

---

## 12. Cloudflare Tunnel Modes

### Mode A: Off

Default.

```text
Mobile access outside this Mac is disabled.
```

### Mode B: Same Wi-Fi

Uses LAN URLs, no Cloudflare.

```text
Connect your iPhone while it is on the same Wi-Fi network.
```

### Mode C: Anywhere Secure Tunnel

Uses Cloudflare quick tunnel.

```text
Connect from anywhere using a secure temporary link.
```

### Mode D: Stable Personal Link Later

Uses named Cloudflare tunnel or TasteCode cloud account.

```text
Use a stable private TasteCode link for this Mac.
```

---

## 13. Implementation Phases

### Phase 1: Desktop Managed Runtime MVP

Goal: User can install app and run local TasteCode without terminal.

Deliverables:

- Bundle Go `tastecode` binary in macOS app.
- Add local server supervisor.
- Start `tastecode web` automatically.
- Add `/api/health` if missing.
- Desktop UI connects to local runtime.
- Show friendly runtime status.
- Store config in Application Support.
- Keep `server.sh` as developer fallback.

Acceptance:

- Fresh macOS user opens app and reaches chat UI.
- No terminal required.
- If runtime fails, app shows repair/log options.

### Phase 2: Config and Onboarding

Goal: Non-tech setup flow.

Deliverables:

- Welcome screen.
- Project folder picker.
- Provider setup screen.
- Settings UI for permission mode and mobile access.
- Config migration/import from `~/.tastecode`.
- Basic diagnostics.

Acceptance:

- User can choose a project and start a chat.
- User can change common settings without editing JSON.

### Phase 3: Local Gateway Hardening

Goal: Safe API for desktop and mobile.

Deliverables:

- Auth middleware.
- Pairing token model.
- Local desktop token.
- Public request detection.
- Rate limits for pairing endpoints.
- WebSocket auth.
- Tests for local/public auth behavior.

Acceptance:

- Local desktop works seamlessly.
- Public `/api/session` without token returns `401`.
- Paired mobile token works.

### Phase 4: Mobile Pairing on Same Wi-Fi

Goal: iOS app can connect to desktop runtime on LAN.

Deliverables:

- `/api/pairing` returns LAN URLs.
- Desktop pairing UI with QR code.
- Mobile pairing flow.
- Secure token storage on iOS.
- Mobile `/api/session`, `/api/turn`, files/diffs.

Acceptance:

- iOS app pairs using QR/code.
- iOS app can chat with local Go runtime.

### Phase 5: Cloudflare Tunnel for Anywhere Access

Goal: Non-tech user can enable remote access with one button.

Deliverables:

- Bundle or install `cloudflared`.
- Start/stop tunnel from desktop UI.
- Parse `trycloudflare.com` URL.
- Expose `publicUrl` in `/api/pairing`.
- Require auth on public API.
- Show tunnel status and warning.

Acceptance:

- User clicks **Connect from Anywhere**.
- App shows public URL and QR.
- iOS app connects over HTTPS/WSS.

### Phase 6: TUI, Doctor, and Repair Integration

Goal: Support advanced users and reliable troubleshooting.

Deliverables:

- `tastecode doctor` reports desktop app, server, runtime, config, tunnel.
- Desktop UI can run/show doctor results.
- Open TUI from app or copy command.
- Log collection package.
- Repair config button.

Acceptance:

- Support/debug flow does not require guessing file paths.

### Phase 7: Production Packaging and Updates

Goal: Consumer-ready distribution.

Deliverables:

- Signed/notarized `.dmg`.
- Auto-update mechanism.
- Version compatibility checks between app and runtime.
- Safe rollback.
- Release CI.
- Crash/log reporting with consent.

Acceptance:

- User can install/update like a normal Mac app.

---

## 14. Suggested Code Structure

### Go

```text
go/internal/webui/
  server.go
  health.go
  pairing.go
  auth_middleware.go
  desktop_routes.go
  tunnel_status.go
  terminal_ws.go
  turn_stream.go

go/internal/gateway/
  config.go
  tunnel_cloudflare.go
  public_url.go
  lan_urls.go
  tokens.go
  rate_limit.go

go/internal/desktop/
  supervisor.go
  app_paths.go
  diagnostics.go
  migration.go
```

### Flutter macOS/iOS

```text
clients/flutter/tastecode_ui/lib/src/
  app/
    onboarding.dart
    app_state.dart
  runtime/
    runtime_connector.dart
    runtime_health.dart
    runtime_pairing.dart
  components/
    server_control.dart
    mobile_pairing_panel.dart
    settings_panel.dart
    diagnostics_panel.dart
  data/
    runtime_models.dart
```

### Packaging

```text
packaging/macos/
  TasteCode.entitlements
  dmg_config.json
  postinstall_check.sh
  notarize.sh
```

---

## 15. End-User Copy Guidelines

Use plain language.

Instead of:

```text
cloudflared tunnel failed to bind ingress localhost:8765
```

Say:

```text
TasteCode could not create a secure mobile link.
Your local desktop app still works. Try again or open diagnostics.
```

Instead of:

```text
runtime exited status 1
```

Say:

```text
TasteCode’s local assistant stopped unexpectedly.
Restarting usually fixes this.
```

Instead of:

```text
permission denied: /Users/name/project
```

Say:

```text
TasteCode needs permission to access this project folder.
Choose the folder again to continue.
```

---

## 16. MVP Acceptance Criteria

A non-technical macOS user can:

- Download and install TasteCode.app.
- Open the app without terminal.
- Choose a project folder.
- Start chatting with TasteCode.
- See files and changes.
- Approve actions safely.
- Open settings without editing JSON.
- Connect iPhone/iPad on same Wi-Fi.
- Enable secure anywhere access with one button.
- Revoke mobile access.
- Restart/repair the local runtime from the UI.

Technical acceptance:

- Desktop app supervises Go server.
- Go runtime remains the only execution engine.
- TUI and desktop share config/session/runtime behavior.
- Cloudflare tunnel requires pairing-token auth.
- Public unauthenticated runtime APIs are blocked.
- Logs and doctor output are accessible from UI.

---

## 17. Final Target UX

User opens TasteCode.app and sees:

```text
TasteCode is ready

Project: My App
Assistant: Ready
Mobile: Not connected

[Ask TasteCode]
[Open Project]
[Connect iPhone]
[Settings]
```

When connecting mobile:

```text
Connect your iPhone

Scan this QR code with the TasteCode iOS app.
Only your paired device can access this Mac.

Code: 482913
Expires in 5 minutes

[Same Wi-Fi] [Use Secure Link Anywhere]
```

Advanced users can still run:

```sh
tastecode
tastecode tui
tastecode web
tastecode gateway --tunnel
tastecode doctor
```

But the default user path is:

```text
Install app → Open app → Choose project → Ask TasteCode → Pair mobile if wanted
```

---

## Summary

The updated design treats TasteCode as a complete macOS desktop product for non-technical users.

Internally, it includes all existing systems:

- TUI.
- Server/web gateway.
- Go runtime.
- Config manager.
- Tool execution.
- MCP integrations.
- Cloudflare Tunnel.
- Mobile pairing.
- Logs/diagnostics.

Externally, the user experiences one simple app:

```text
TasteCode.app manages everything.
```

The architecture should preserve CLI/TUI power for developers while making the main flow app-first, safe, guided, and understandable for non-technical macOS users.
