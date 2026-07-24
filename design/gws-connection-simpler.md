# Design: Simpler Google Workspace Connection for End Users

## 1. Problem Statement

The current Google Workspace CLI (`gws`) integration requires end users to:

1. **Manually install `gws`** via npm/brew/cargo before TasteCode can detect it.
2. **Run CLI auth commands** (`gws auth setup` → `gws auth login`) in a terminal.
3. **Choose scopes via CLI flags** (`-s drive,gmail,...`) instead of a visual UI.
4. **Manage credentials externally** — `gws` stores tokens, not TasteCode.
5. **Handle token expiry manually** — no TasteCode mediation for refresh/re-auth.
6. **Discover the integration indirectly** — no prominent UI entry point or onboarding.

This creates high friction: most users don't know about `gws`, won't run terminal commands for auth, and will abandon before TasteCode can do anything useful with their Google Workspace data.

---

## 2. Design Goals

| Goal | Description |
|------|-------------|
| **Zero-install setup** | Auto-download or auto-install `gws` on first use, with progress feedback. |
| **One-click browser auth** | TasteCode opens an OAuth browser flow; user clicks "Allow"; TasteCode captures the callback. |
| **Credential management** | Store tokens in TasteCode's existing credential store (`.tastecode/`). |
| **Progressive scope selection** | Visual scope picker with checkboxes; user picks what they want (not all-or-nothing). |
| **Visual connection status** | Dashboard showing connected services (Drive ✓, Gmail ✗, Calendar ✓) with color indicators. |
| **Automatic token refresh** | Handle expiry silently; prompt user only when re-auth requires browser interaction. |
| **Integrated workflow** | Google Workspace feels like a first-class TasteCode feature, not an external tool. |

---

## 3. Proposed Architecture

### 3.1 Components

```
┌─────────────────────────────────────────────────────┐
│                    TasteCode UI                      │
│                                                      │
│  ┌─────────────────┐  ┌──────────────────────────┐  │
│  │  Google Workspace │  │  Scope Selector Dialog   │  │
│  │  Connection Card  │  │  (checkboxes per service) │  │
│  │                  │  │                          │  │
│  │  [Connect] Btn   │  │  ☐ Drive                 │  │
│  │  Status: ● Green │  │  ☑ Gmail                 │  │
│  │                  │  │  ☑ Calendar              │  │
│  └────────┬────────┘  │  ☐ Sheets                │  │
│           │           │  ☐ Docs                  │  │
│  Auth Flow │           └──────────────────────────┘  │
│           ▼                                           │
│  ┌──────────────────────────────────────────────────┐│
│  │  OAuth Browser Window (embedded WebView)          ││
│  │  googleworkspace/oauth/callback?code=...          ││
│  └──────────────────────────────────────────────────┘│
└────────────────────────┬──────────────────────────────┘
                         │
                         ▼
┌─────────────────────────────────────────────────────┐
│                 TasteCode Runtime (Go)               │
│                                                      │
│  ┌─────────────────────┐  ┌───────────────────────┐ │
│  │  Auth Handler API   │  │  Credential Store     │ │
│  │  POST /api/gws/auth │  │  .tastecode/creds/    │ │
│  │  POST /api/gws/token│  │  gws_tokens.json      │ │
│  └────────┬────────────┘  └───────────┬───────────┘ │
│           │                           │              │
│           ▼                           ▼              │
│  ┌────────────────────────────────────────────────┐  │
│  │  gws Binary Manager                            │  │
│  │  • Auto-download latest release from GitHub    │  │
│  │  • Verify checksum/signature                   │  │
│  │  • Cache in ~/.tastecode/gws/bin/gws           │  │
│  │  • Fallback to PATH if found                   │  │
│  └────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────┘
```

### 3.2 New Runtime APIs

Add these endpoints to the TasteCode Web API:

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/api/gws/status` | GET | Check gws binary, auth status, connected services |
| `/api/gws/auth/start` | POST | Start OAuth flow; returns authorize URL |
| `/api/gws/auth/callback` | GET | Handle OAuth callback; exchanges code for token |
| `/api/gws/auth/verify` | GET | Verify tokens are valid; returns scope list |
| `/api/gws/auth/revoke` | POST | Revoke all tokens; clears credential store |
| `/api/gws/scope/list` | GET | Get available Google Workspace scopes with labels |
| `/api/gws/scope/set` | POST | Set preferred scopes for future auth |
| `/api/gws/install/status` | GET | Check if gws is installed and which version |
| `/api/gws/install` | POST | Trigger download/install of gws binary |

### 3.3 New Plugin Capabilities

Extend `google-workspace-cli` plugin:

```json
{
  "tools": [
    {
      "name": "google_workspace_cli",
      "actions": {
        "status": {
          "description": "Check connection status and connected services"
        },
        "auth": {
          "description": "Start browser-based OAuth authentication"
        },
        "scopes": {
          "description": "List available and selected scopes"
        },
        "revoke": {
          "description": "Revoke access and clear credentials"
        }
      }
    }
  ],
  "ui": {
    "settingsPage": {
      "id": "gws-connection",
      "title": "Google Workspace",
      "sections": [
        {
          "type": "connection-card",
          "title": "Connection Status",
          "fields": ["connected", "service-count", "last-sync"]
        },
        {
          "type": "scope-selector",
          "title": "Connected Services",
          "fields": ["drive", "gmail", "calendar", "sheets", "docs", "chat", "tasks", "people"]
        },
        {
          "type": "auth-button",
          "title": "Authentication",
          "actions": ["connect", "revoke", "refresh"]
        }
      ]
    }
  }
}
```

---

## 4. User Experience Flows

### 4.1 First-Time Connection (Happy Path)

```
┌─────────────────────────────────────────────────────┐
│ Step 1: User opens Plugins → Google Workspace       │
│                                                     │
│  ┌─────────────────────────────────────────────┐    │
│  │  Google Workspace                           │    │
│  │  Dynamic access to Drive, Gmail, Calendar,  │    │
│  │  Sheets, Docs, Chat, and more.              │    │
│  │                                             │    │
│  │  [ Connect Google Account ]                 │    │
│  └─────────────────────────────────────────────┘    │
│                                                     │
└─────────────────────────────────────────────────────┘
           ↓ User clicks [Connect Google Account]
┌─────────────────────────────────────────────────────┐
│ Step 2: TasteCode checks for gws binary             │
│                                                     │
│  ┌─────────────────────────────────────────────┐    │
│  │  Setting up Google Workspace...              │    │
│  │                                             │    │
│  │  • Checking for gws CLI... ✗               │    │
│  │  • Downloading gws v0.8.0... ▓▓▓▓░░ 65%    │    │
│  │  • Verifying download... ✓                  │    │
│  │  • Ready!                                   │    │
│  │                                             │    │
│  │  [ Continue ]                               │    │
│  └─────────────────────────────────────────────┘    │
│                                                     │
└─────────────────────────────────────────────────────┘
           ↓ Binary installed or skipped (already exists)
┌─────────────────────────────────────────────────────┐
│ Step 3: Scope Selection Dialog                       │
│                                                     │
│  ┌─────────────────────────────────────────────┐    │
│  │  Which Google services do you want to       │    │
│  │  connect? You can change this later.        │    │
│  │                                             │    │
│  │  ☑ Google Drive      • Files & folders      │    │
│  │  ☑ Gmail             • Read & send email    │    │
│  │  ☑ Calendar          • Events & availability│    │
│  │  ☐ Google Sheets     • Spreadsheet data     │    │
│  │  ☐ Google Docs       • Document access      │    │
│  │  ☐ Google Chat       • Chat messages        │    │
│  │  ☐ Google Tasks      • Task management      │    │
│  │  ☐ Google People     • Contacts             │    │
│  │                                             │    │
│  │  [ Cancel ]  [ Continue with 3 services ]  │    │
│  └─────────────────────────────────────────────┘    │
│                                                     │
└─────────────────────────────────────────────────────┘
           ↓ User selects scopes and clicks Continue
┌─────────────────────────────────────────────────────┐
│ Step 4: Browser OAuth Flow (embedded WebView)       │
│                                                     │
│  ┌─────────────────────────────────────────────┐    │
│  │  Google Workspace                           │    │
│  │                                             │    │
│  │  ┌─────────────────────────────────────┐    │    │
│  │  │                                     │    │    │
│  │  │     Sign in with Google             │    │    │
│  │  │                                     │    │    │
│  │  │     [User's Google Account]         │    │    │
│  │  │                                     │    │    │
│  │  │     TasteCode wants to access:      │    │    │
│  │  │     • View your email               │    │    │
│  │  │     • Manage your Drive files       │    │    │
│  │  │     • View calendar events          │    │    │
│  │  │                                     │    │    │
│  │  │     [Allow] [Deny]                  │    │    │
│  │  │                                     │    │    │
│  │  └─────────────────────────────────────┘    │    │
│  │                                             │    │
│  │  Connecting...                              │    │
│  └─────────────────────────────────────────────┘    │
│                                                     │
└─────────────────────────────────────────────────────┘
           ↓ User clicks Allow
┌─────────────────────────────────────────────────────┐
│ Step 5: Confirmation                                │
│                                                     │
│  ┌─────────────────────────────────────────────┐    │
│  │  ✓ Connected!                               │    │
│  │                                             │    │
│  │  Google Workspace is now connected.         │    │
│  │                                             │    │
│  │  Connected services: 3                      │    │
│  │  • Drive                                    │    │
│  │  • Gmail                                    │    │
│  │  • Calendar                                 │    │
│  │                                             │    │
│  │  [ Done ]  [ Explore Tools ]                │    │
│  └─────────────────────────────────────────────┘    │
│                                                     │
└─────────────────────────────────────────────────────┘
```

### 4.2 Token Expiry Handling

```
User runs a gws tool
         ↓
TasteCode checks token validity
         ↓
    ┌────┴────┐
    │         │
   Valid   Expired/Invalid
    │         │
    ↓         ↓
  Run tool  Start silent refresh
             ↓
        ┌────┴────┐
        │         │
      Success  Requires browser
        │         │
        ↓         ↓
      Tool runs  Show re-auth prompt
                  ↓
               [ Re-connect Google Account ]
```

### 4.3 Connection Management

User can view/manage connection at any time:

```
┌─────────────────────────────────────────────────────┐
│  Google Workspace                                   │
│                                                     │
│  Status: ● Connected (3 services)                   │
│  Last sync: 2 minutes ago                           │
│                                                     │
│  ┌─────────────────────────────────────────────┐    │
│  │  Connected Services                         │    │
│  │  ☑ Google Drive    [Configure]              │    │
│  │  ☑ Gmail           [Configure]              │    │
│  │  ☑ Calendar        [Configure]              │    │
│  │  ☐ Google Sheets   [Connect]                │    │
│  │  ☐ Google Docs     [Connect]                │    │
│  └─────────────────────────────────────────────┘    │
│                                                     │
│  [ Revoke All Access ]  [ Help ]                    │
│                                                     │
└─────────────────────────────────────────────────────┘
```

---

## 5. Implementation Plan

### Phase 1: Foundation (Week 1-2)

**5.1.1 Google Workspace Plugin Extension**
- [ ] Add new tool actions: `scopes`, `revoke`
- [ ] Update `plugin.json` with `settingsPage` definition
- [ ] Add scope metadata: label, description, gws scope string

**5.1.2 Python Tool Updates (`google-workspace-cli-tool`)**
- [ ] Add `scopes` action: list available scopes with labels
- [ ] Add `revoke` action: call `gws auth revoke`
- [ ] Add credential export/import helpers
- [ ] Pass selected scopes to `gws auth login`

**5.1.3 Go Runtime API Endpoints**
- [ ] `GET /api/gws/status`: check binary, auth, scopes
- [ ] `POST /api/gws/auth/start`: initiate OAuth flow
- [ ] `GET /api/gws/auth/callback`: handle OAuth callback
- [ ] `GET /api/gws/auth/verify`: verify token validity
- [ ] `POST /api/gws/auth/revoke`: revoke credentials
- [ ] `GET /api/gws/scope/list`: list available scopes
- [ ] `POST /api/gws/scope/set`: update selected scopes
- [ ] `GET /api/gws/install/status`: check binary status
- [ ] `POST /api/gws/install`: trigger binary download

### Phase 2: OAuth Integration (Week 3-4)

**5.2.1 OAuth Flow Implementation**
- [ ] Register Google OAuth client ID/secret in TasteCode backend
- [ ] Implement OAuth authorize URL generation
- [ ] Handle OAuth callback with code exchange
- [ ] Store tokens in TasteCode credential store (`.tastecode/creds/gws_tokens.json`)
- [ ] Implement token refresh logic (handle access/refresh tokens)
- [ ] Graceful error handling for auth failures

**5.2.2 Binary Management**
- [ ] Auto-detect `gws` from PATH
- [ ] Auto-download latest release from GitHub
- [ ] Verify checksum/signature (SLSA provenance if available)
- [ ] Cache binary in `.tastecode/gws/bin/gws`
- [ ] Fallback: use existing binary if already on PATH

### Phase 3: UI Components (Week 5-6)

**5.3.1 Flutter Connection Card**
- [ ] `GoogleWorkspaceConnectionCard` widget
- [ ] Status indicator (connected/disconnected/error)
- [ ] Service count badge
- [ ] Connect/Re-auth buttons with loading states

**5.3.2 Scope Selector Dialog**
- [ ] `GoogleWorkspaceScopeSelector` dialog
- [ ] Checkbox per service with label and description
- [ ] "Select All / Deselect All" helpers
- [ ] Visual preview of connected services

**5.3.3 OAuth WebView**
- [ ] Embedded WebView for Google sign-in
- [ ] Progress indicator during auth
- [ ] Auto-close on successful auth callback
- [ ] Error display for auth failures

**5.3.4 Connection Management Screen**
- [ ] Connection status dashboard
- [ ] Per-service configure buttons
- [ ] Revoke all access confirmation
- [ ] Help/integration documentation

### Phase 4: Integration & Polish (Week 7-8)

**5.4.1 Assistant Workflow Integration**
- [ ] Update "Set up Google access" assistant prompt
- [ ] Add contextual help for common auth errors
- [ ] Auto-suggest services based on user context

**5.4.2 Error Handling**
- [ ] Network errors (offline, timeout)
- [ ] OAuth errors (denied, invalid client)
- [ ] Token errors (expired, revoked)
- [ ] Binary errors (download failed, checksum mismatch)

**5.4.3 Testing**
- [ ] Unit tests for Go API handlers
- [ ] Widget tests for Flutter UI components
- [ ] Integration tests with mock OAuth server
- [ ] Manual testing on macOS/Windows/Linux

---

## 6. Technical Details

### 6.1 OAuth Flow

```
┌──────────┐     ┌──────────────┐     ┌──────────────┐     ┌──────────┐
│  Flutter  │     │  TasteCode   │     │  Google      │     │   gws    │
│  Client   │     │  Backend     │     │  OAuth       │     │  CLI     │
└────┬─────┘     └──────┬───────┘     └──────┬───────┘     └────┬─────┘
     │                  │                     │                  │
     │  POST /auth/start│                     │                  │
     │─────────────────→│                     │                  │
     │                  │                     │                  │
     │  ←─ authorize URL│                     │                  │
     │                  │                     │                  │
     │  Open WebView    │                     │                  │
     │  with URL        │                     │                  │
     │─────────────────────────────────────────→                 │
     │                  │                     │                  │
     │                  │                     │  User authenticates
     │                  │                     │  and approves    │
     │                  │                     │                  │
     │  Callback with   │                     │  redirect URI:   │
     │  auth code       │                     │  ?code=...       │
     │─────────────────────────────────────────────────────────→│
     │                  │                     │                  │
     │                  │                     │  Exchange code   │
     │                  │                     │  for tokens      │
     │                  │                     │                  │
     │                  │                     │  tokens.json     │
     │                  │                     │  ←───────────────│
     │                  │                     │                  │
     │                  │  Save tokens to     │                  │
     │                  │  credential store   │                  │
     │                  │───────────────────→│                  │
     │                  │                     │                  │
     │  Auth complete   │                     │                  │
     │  ←───────────────│                     │                  │
     │                  │                     │                  │
```

### 6.2 Token Storage

```json
{
  "version": 1,
  "clientId": "YOUR_CLIENT_ID",
  "clientSecret": "YOUR_CLIENT_SECRET",
  "scopes": [
    "https://www.googleapis.com/auth/drive",
    "https://www.googleapis.com/auth/gmail.readonly",
    "https://www.googleapis.com/auth/calendar.readonly"
  ],
  "accessToken": "...",
  "refreshToken": "...",
  "expiresAt": "2024-01-01T12:00:00Z",
  "lastUsedAt": "2024-01-01T10:00:00Z"
}
```

### 6.3 Scope Mappings

| Service | Scope String | gws Scope |
|---------|-------------|-----------|
| Drive | `drive.readonly` / `drive` | `drive` |
| Gmail | `gmail.readonly` / `gmail` | `gmail` |
| Calendar | `calendar.readonly` / `calendar` | `calendar` |
| Sheets | `sheets.readonly` / `sheets` | `sheets` |
| Docs | `docs.readonly` / `docs` | `docs` |
| Chat | `chat.bot` | `chat` |
| Tasks | `tasks.readonly` / `tasks` | `tasks` |
| People | `people.readonly` | `people` |

### 6.4 Binary Download

```go
func downloadGWS(ctx context.Context, version string) (string, error) {
    // 1. Detect platform (darwin/amd64, darwin/arm64, linux/amd64, etc.)
    // 2. Construct GitHub release URL:
    //    https://github.com/googleworkspace/cli/releases/download/v{version}/gws-{os}-{arch}.tar.gz
    // 3. Download with progress reporting
    // 4. Verify SHA256 checksum
    // 5. Extract binary
    // 6. Set executable permissions
    // 7. Move to cache directory: ~/.tastecode/gws/bin/gws
    
    cacheDir := filepath.Join(os.Getenv("TASTECODE_CONFIG_HOME"), "gws", "bin")
    target := filepath.Join(cacheDir, "gws")
    
    if runtime.GOOS == "windows" {
        target += ".exe"
    }
    
    // Verify existing binary
    if info, err := os.Stat(target); err == nil {
        if info.ModTime().After(time.Now().Add(-24 * time.Hour)) {
            return target, nil // Already downloaded recently
        }
    }
    
    // Download and verify...
    return target, nil
}
```

---

## 7. Migration Path

### Backward Compatibility

- Existing users with `gws` installed via npm/brew/cargo continue to work
- New UI layer sits on top of existing `google_workspace_cli` tool
- Plugin manifest stays compatible with existing plugin system
- No breaking changes to existing tool calls

### Gradual Rollout

1. **Rollout 1**: Add UI components only (no new auth flow yet)
   - Show connection status in UI
   - Show scope list (read-only)
   - Keep CLI auth as primary auth method

2. **Rollout 2**: Add OAuth flow
   - Enable browser-based auth
   - Auto-download gws binary
   - Mark CLI auth as deprecated

3. **Rollout 3**: Full integration
   - Hide CLI auth option
   - Auto-manage tokens
   - Add re-auth prompts

---

## 8. Risk Assessment

| Risk | Severity | Mitigation |
|------|----------|------------|
| Google OAuth client registration | High | Use TasteCode-managed Google Cloud project; document setup |
| Binary download security | Medium | Verify SHA256 checksums; use GitHub's SLSA provenance |
| Token storage security | Medium | Encrypt tokens at rest; use existing credential store |
| Scope confusion for users | Low | Clear labels and descriptions per scope; "recommended" defaults |
| gws upstream changes | Low | Version pinning; graceful fallback to upstream gws |
| WebView on iOS limitations | Medium | Use `webview_flutter` with WKWebView; handle callback redirects |

---

## 9. Success Metrics

| Metric | Target |
|--------|--------|
| Auth completion rate | >80% (vs. current ~5% via CLI) |
| Time to first connection | <3 minutes (vs. ~15 minutes current) |
| Token refresh success | >95% (silent refresh) |
| Scope selection completion | >90% of auth completions |
| User satisfaction (NPS) | >50 for Google Workspace feature |
| Support tickets for auth | -70% vs. current |

---

## 10. Appendix: Comparison

### Current Flow vs. Proposed Flow

| Aspect | Current | Proposed |
|--------|---------|----------|
| Installation | Manual (npm/brew/cargo) | Auto-download from GitHub |
| Auth command | Terminal: `gws auth login` | Browser: one-click in UI |
| Scope selection | CLI flag: `-s drive,gmail,...` | Visual checkboxes in dialog |
| Credential storage | `gws` CLI internal | TasteCode credential store |
| Token refresh | Manual re-auth | Automatic with browser prompt |
| Connection status | Unknown (CLI only) | Visual dashboard with indicators |
| Error handling | Terminal output | UI error messages with guidance |
| Discoverability | Plugin marketplace only | Prominent card + onboarding |

---

*Design version: 1.0*
*Created: 2024-01-01*
*Author: TasteCode AI Architect*