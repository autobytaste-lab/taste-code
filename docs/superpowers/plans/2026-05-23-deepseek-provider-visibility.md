# DeepSeek Provider Visibility Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make DeepSeek always appear as a built-in provider option in `tastecode_ui` Provider Manager, disabled/unconfigured until the user configures it.

**Architecture:** Add DeepSeek to the centralized Go workspace settings/provider defaults path so Flutter receives it through normal settings data. Avoid Flutter-only special casing. Preserve user overrides by merging built-in defaults only for missing provider/model entries.

**Tech Stack:** Go backend settings/config/routing, Flutter `tastecode_ui`, Go tests, Flutter widget/model tests.

---

## Evidence Summary

Current branch already has partial backend DeepSeek support in `go/internal/config/types.go`, `go/internal/api/provider_routing.go`, and `go/internal/api/model_suggestions.go`. The likely missing piece is the settings/default provider data consumed by Flutter. `WorkspaceSettingsBody.defaults()` has empty `providers` and `models`, and `_ProviderSettingsPanel` loads providers from settings via `_providerDraftsFromSettings`.

## File Structure

Expected files to modify:

- `go/internal/config/workspace_settings.go` — add/extend built-in provider/model defaults and non-destructive merge behavior.
- `go/internal/config/workspace_settings_test.go` — add tests proving DeepSeek defaults appear and custom DeepSeek settings are preserved.
- `go/internal/api/provider_routing_test.go` — add/verify routing tests for `deepseek`, `deepseek-chat`, and `deepseek-reasoner`.
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart` or a focused provider settings test — add parsing/display coverage for settings containing DeepSeek.

Possibly modify:

- `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart` — only if provider draft parsing filters or mishandles DeepSeek fields.

## Task 1: Add failing Go settings default tests

**Files:**
- Modify: `go/internal/config/workspace_settings_test.go`
- Later modify: `go/internal/config/workspace_settings.go`

- [ ] **Step 1: Inspect existing settings test helpers**

Run:

```bash
sed -n '1,260p' /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings_test.go
sed -n '1,260p' /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings.go
```

Expected: identify the function that loads/normalizes workspace settings and the existing provider/model map shape.

- [ ] **Step 2: Write failing tests for DeepSeek defaults**

Add tests that verify normalized empty workspace settings include:

```go
provider := settings.Providers["deepseek"]
if provider.Label != "DeepSeek" { t.Fatalf(...) }
if provider.Type != "openai-compatible" { t.Fatalf(...) }
if provider.BaseURL != "https://api.deepseek.com" { t.Fatalf(...) }
if provider.APIKeyEnv != "DEEPSEEK_API_KEY" { t.Fatalf(...) }
if provider.Auth != "api_key" { t.Fatalf(...) }
if provider.Enabled { t.Fatalf(...) }
if provider.Local { t.Fatalf(...) }
```

Also verify model entries include `deepseek-chat` and `deepseek-reasoner`.

- [ ] **Step 3: Write failing test for preserving custom DeepSeek settings**

Create a settings value or temp settings file with custom values:

```go
label: "My DeepSeek Proxy"
baseURL: "https://deepseek-proxy.local/v1"
enabled: true
priority: 42
```

Assert those custom values survive normalization/default merge.

- [ ] **Step 4: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config
```

Expected: FAIL because DeepSeek defaults are not yet included in workspace settings defaults.

## Task 2: Implement centralized DeepSeek provider/model defaults

**Files:**
- Modify: `go/internal/config/workspace_settings.go`
- Test: `go/internal/config/workspace_settings_test.go`

- [ ] **Step 1: Add DeepSeek provider default**

In the existing built-in provider defaults helper, add an entry equivalent to:

```go
"deepseek": {
    Label: "DeepSeek",
    Type: "openai-compatible",
    BaseURL: "https://api.deepseek.com",
    APIKeyEnv: "DEEPSEEK_API_KEY",
    Auth: "api_key",
    Enabled: false,
    Local: false,
}
```

Use exact existing struct field names.

- [ ] **Step 2: Add DeepSeek model defaults**

In the existing built-in model defaults helper, add entries for:

```text
deepseek-chat
deepseek-reasoner
```

Use exact existing model map shape and set provider/model fields consistently with other built-ins.

- [ ] **Step 3: Ensure merge is non-destructive**

Confirm defaults are merged first and user settings are applied second, or only fill missing entries. Existing `deepseek` settings must not be overwritten.

- [ ] **Step 4: Run config tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config
```

Expected: PASS.

- [ ] **Step 5: Commit config change**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings.go /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat(config): add deepseek provider defaults" -- /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings.go /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings_test.go
```

## Task 3: Verify backend DeepSeek routing tests

**Files:**
- Modify: `go/internal/api/provider_routing_test.go`
- Possibly modify: `go/internal/api/provider_routing.go`

- [ ] **Step 1: Add routing tests**

Add or verify tests for:

```go
MetadataForModel("deepseek-chat")
MetadataForModel("deepseek-reasoner")
StripRoutingPrefix("deepseek/deepseek-chat")
GetModelTokenLimit("deepseek-chat")
GetModelTokenLimit("deepseek-reasoner")
```

Expected metadata:

```go
Provider: ProviderDeepSeek
AuthEnv: "DEEPSEEK_API_KEY"
BaseURLEnv: "DEEPSEEK_BASE_URL"
DefaultBaseURL: "https://api.deepseek.com"
```

- [ ] **Step 2: Run API tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/api
```

Expected: PASS.

- [ ] **Step 3: Commit routing coverage**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/api/provider_routing.go /Users/dev/autobytaste/taste-code/go/internal/api/provider_routing_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test(api): cover deepseek provider routing" -- /Users/dev/autobytaste/taste-code/go/internal/api/provider_routing.go /Users/dev/autobytaste/taste-code/go/internal/api/provider_routing_test.go
```

## Task 4: Add Flutter parsing/display coverage

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart` or a focused provider settings test
- Possibly modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`

- [ ] **Step 1: Inspect provider draft testability**

Run:

```bash
sed -n '3200,3766p' /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart
sed -n '1,220p' /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected: identify whether provider draft parsing can be tested directly or via widget/model boundary.

- [ ] **Step 2: Add Flutter test for DeepSeek settings data**

Use settings JSON containing:

```json
{
  "providers": {
    "deepseek": {
      "label": "DeepSeek",
      "type": "openai-compatible",
      "baseURL": "https://api.deepseek.com",
      "apiKeyEnv": "DEEPSEEK_API_KEY",
      "auth": "api_key",
      "enabled": false,
      "local": false
    }
  },
  "models": {
    "deepseek-chat": {"provider": "deepseek", "model": "deepseek-chat"},
    "deepseek-reasoner": {"provider": "deepseek", "model": "deepseek-reasoner"}
  }
}
```

Assert parsed settings retain the `deepseek` provider and model fields. If widget coverage is practical, assert Provider Manager shows `DeepSeek`.

- [ ] **Step 3: Run Flutter focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit Flutter coverage**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover deepseek provider settings" -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart
```

## Task 5: End-to-end verification

**Files:**
- No new files expected.

- [ ] **Step 1: Run focused backend tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config ./internal/api
```

Expected: PASS.

- [ ] **Step 2: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 3: Inspect final diff and status**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code diff --stat
```

Expected: only intended files changed beyond pre-existing user changes, and relevant changes are committed task-by-task.
