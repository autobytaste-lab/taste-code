# MCP Marketplace Error Handling Improvement Plan

Date: 2026-05-16

## Goal

Improve error handling across the MCP marketplace catalog, deep-link preview, template rendering, install, activation, and Flutter UI flows so users can understand what failed, recover without losing progress, and avoid installing unsafe or broken MCP providers.

This plan targets the current MCP marketplace implementation in:

- `go/internal/mcpprovider/catalog.go`
- `go/internal/mcpprovider/marketplace.go`
- `go/internal/webui/server.go`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart`
- `clients/flutter/tastecode_ui/lib/src/components/mcp_provider_widgets.dart`

## Current Problems

### 1. Errors are mostly raw strings

Backend handlers often return:

```go
writeJSON(w, status, map[string]string{"error": err.Error()})
```

Flutter then displays:

```dart
_error = error.toString();
```

This leaks implementation detail and makes unrelated failures look the same.

Examples:

- catalog network failure
- invalid catalog JSON
- unsupported transport
- unsafe command
- missing template parameter
- settings write failure
- runtime activation failure

All can currently collapse into a plain string banner.

### 2. Catalog fetch failure has no structured fallback signal

`GET /api/mcp/providers/catalog` can use a cached file, but the response/error shape does not clearly tell the UI:

- remote fetch failed but cached catalog exists
- cache is stale
- cache is invalid
- no catalog source is reachable
- custom catalog URL is malformed

The UI cannot offer useful recovery actions such as retry, use cached catalog, or reset to default catalog.

### 3. Template validation errors are not field-specific

`RenderMarketplaceTemplate` validates command/url, URL scheme, command safety, placeholders, transport, etc., but UI receives only one top-level error. The install dialog cannot mark the problematic field or missing parameter.

### 4. Missing parameters are overloaded with bad-request errors

Backend returns `400` when required parameters are missing and install is not preview-only. Missing user input is not the same category as malformed request or backend failure.

The UI should receive structured `missing` details and keep the install dialog open.

### 5. Install is multi-step but not transactional

The install endpoint performs multiple writes and optional activation:

1. Upsert MCP server settings.
2. Persist installed-provider metadata.
3. Persist provider enabled state.
4. Update in-memory runtime config.
5. Optionally activate provider runtime.

If a later step fails, earlier writes may remain. Users can see partial state without knowing what happened.

### 6. Activation failure currently makes install look failed

If `enabled=true` and runtime activation fails, the provider may already be installed. The endpoint currently returns an error, which can make the UI report a failed install even though configuration was saved.

Users need a distinction between:

- install failed
- install succeeded but provider is disabled
- install succeeded but activation failed
- install succeeded but secrets are missing

### 7. Deep-link errors lack trust/safety context

Deep-link preview can fail due to invalid URL/base64/JSON/template validation. It should also warn when the link defines a local command, remote endpoint, headers, or env placeholders.

### 8. UI does not preserve enough context after errors

Marketplace errors are placed in a single `_error` field. This can close or bypass the context where recovery should happen, especially during install dialog or deep-link preview.

## Target User Experience

Users should see clear, actionable messages:

- “Could not reach marketplace catalog. Showing cached catalog from 18 minutes ago.”
- “This template needs 2 values before install: GitHub token env var, organization.”
- “Command templates run locally. Review the command before enabling.”
- “Installed GitHub MCP provider, but activation failed: missing `GITHUB_TOKEN`.”
- “The template URL must use http, https, ws, or wss.”
- “A provider named `github` already exists. Replace it or choose another name.”

Each error should include:

- category
- short user-facing message
- optional technical detail
- retryability
- field/path when applicable
- suggested action

## Backend Design

### 1. Add a shared API error DTO

Create a small structured error model for web UI responses, likely in `go/internal/webui` or a reusable internal package.

```go
type APIErrorResponse struct {
    Error APIError `json:"error"`
}

type APIError struct {
    Code       string            `json:"code"`
    Message    string            `json:"message"`
    Detail     string            `json:"detail,omitempty"`
    Retryable  bool              `json:"retryable,omitempty"`
    Field      string            `json:"field,omitempty"`
    Stage      string            `json:"stage,omitempty"`
    Suggestion string            `json:"suggestion,omitempty"`
    Metadata   map[string]string `json:"metadata,omitempty"`
}
```

Initial error codes:

- `catalog_unreachable`
- `catalog_invalid_url`
- `catalog_invalid_json`
- `catalog_invalid_shape`
- `catalog_cache_unavailable`
- `template_invalid`
- `template_missing_parameters`
- `template_unsafe_command`
- `template_invalid_url`
- `template_invalid_transport`
- `deeplink_invalid`
- `provider_conflict`
- `settings_write_failed`
- `provider_metadata_write_failed`
- `provider_state_write_failed`
- `provider_activation_failed`
- `provider_installed_activation_failed`
- `internal_error`

Add helper functions:

```go
func writeAPIError(w http.ResponseWriter, status int, apiErr APIError)
func apiErrorFrom(err error, fallbackCode string) APIError
```

Keep backwards compatibility if needed by also including a top-level string during transition:

```json
{
  "error": {
    "code": "template_invalid_url",
    "message": "Template URL must use http, https, ws, or wss.",
    "field": "url"
  },
  "message": "Template URL must use http, https, ws, or wss."
}
```

### 2. Introduce typed marketplace errors

In `go/internal/mcpprovider/marketplace.go`, replace plain `fmt.Errorf` for user-correctable validation with typed errors.

```go
type MarketplaceError struct {
    Code       string
    Message    string
    Detail     string
    Field      string
    Retryable  bool
    Suggestion string
}

func (e MarketplaceError) Error() string { return e.Message }
```

Use it for:

- command/url exclusivity
- empty command
- unsafe command
- invalid remote URL
- unsupported URL scheme
- unsupported transport
- placeholder parse/render issues
- missing required values

### 3. Return structured render results for missing parameters

Do not represent missing parameter input as generic failure.

For install-template:

- If required values are missing, return `422 Unprocessable Entity`.
- Response should include both structured error and `missing` list.

```json
{
  "error": {
    "code": "template_missing_parameters",
    "message": "This template needs 2 values before it can be installed.",
    "suggestion": "Fill in the required fields and try again."
  },
  "parameters": [...],
  "missing": [...]
}
```

Flutter can keep the dialog open and mark fields.

### 4. Distinguish install and activation status

Change `handleMCPProviderInstallTemplate` response semantics:

- If settings persistence fails before a provider is created, return error.
- If provider is installed but activation fails, return `201` with warning.

Extend response:

```go
type mcpProviderInstallTemplateResponse struct {
    ProviderID       string                    `json:"providerId,omitempty"`
    ServerKey        string                    `json:"serverKey,omitempty"`
    DisplayName      string                    `json:"displayName,omitempty"`
    ConfigPreview    string                    `json:"configPreview,omitempty"`
    Parameters       []MarketplaceParameter    `json:"parameters,omitempty"`
    Missing          []MarketplaceParameter    `json:"missing,omitempty"`
    Providers        mcpprovider.Response      `json:"providers,omitempty"`
    Installed        bool                      `json:"installed,omitempty"`
    ActivationStatus string                    `json:"activationStatus,omitempty"`
    Warning          *APIError                 `json:"warning,omitempty"`
}
```

Activation statuses:

- `not_requested`
- `enabled`
- `blocked_missing_secret`
- `failed`
- `unknown`

If activation fails after install:

```json
{
  "installed": true,
  "activationStatus": "failed",
  "warning": {
    "code": "provider_installed_activation_failed",
    "message": "Installed provider, but activation failed.",
    "detail": "missing GITHUB_TOKEN",
    "suggestion": "Set the missing secret and retry the provider."
  }
}
```

### 5. Detect provider/server-key conflicts before writing

Before `config.UpsertGlobalMCPServer`, check whether the generated server key/provider ID already exists.

Support a request flag later if needed:

```go
ReplaceExisting bool `json:"replaceExisting,omitempty"`
```

Phase 1 can simply return `409 Conflict`:

```json
{
  "error": {
    "code": "provider_conflict",
    "message": "A provider named GitHub already exists.",
    "suggestion": "Remove the existing provider or install with a different key."
  }
}
```

### 6. Improve catalog fetch result semantics

Extend catalog response with warnings/source status:

```go
type MarketplaceCatalog struct {
    Templates []MarketplaceTemplate `json:"templates"`
    SourceURL string                `json:"sourceUrl,omitempty"`
    FetchedAt time.Time             `json:"fetchedAt,omitempty"`
    Cached    bool                  `json:"cached,omitempty"`
    Warning   *APIError             `json:"warning,omitempty"`
}
```

If remote fetch fails but cache is usable, return `200` with `cached=true` and `warning`.

If neither remote nor cache is usable, return `502` with `catalog_unreachable`.

If custom catalog URL is malformed, return `400` with `catalog_invalid_url`.

### 7. Add structured logging

For backend diagnostics, log with stage and provider/template identifiers, but never raw secrets.

Stages:

- `catalog_fetch`
- `catalog_parse`
- `deeplink_decode`
- `template_render`
- `settings_write`
- `provider_metadata_write`
- `provider_state_write`
- `runtime_activation`

## Flutter Design

### 1. Parse structured API errors

Update `TasteCodeApiException` in `runtime_models.dart` to parse both legacy and structured error responses.

Add:

```dart
class TasteCodeApiErrorDetail {
  final String code;
  final String message;
  final String detail;
  final bool retryable;
  final String field;
  final String stage;
  final String suggestion;
}
```

`TasteCodeApiException` should expose:

- `statusCode`
- `body`
- `apiError`
- `userMessage`
- `suggestion`
- `retryable`

Fallback behavior must preserve existing raw-body behavior for old endpoints.

### 2. Replace generic `_error` strings with UI error state

Introduce a small page-level error state:

```dart
class MarketplaceUiError {
  final String title;
  final String message;
  final String suggestion;
  final bool retryable;
  final VoidCallback? onRetry;
}
```

Use it for top-level catalog and provider-list errors.

Keep raw technical detail behind an expandable “Details” disclosure.

### 3. Keep install dialog open for recoverable errors

For `_McpMarketplaceInstallDialog`:

- call preview/install and catch `template_missing_parameters`
- mark missing fields inline
- show suggestion text without closing the dialog
- preserve entered values

If install returns `warning`, close dialog and show success-with-warning toast/banner.

### 4. Add catalog-specific empty/error states

Catalog dialog should distinguish:

- loading
- empty catalog
- cached with warning
- failed to load
- invalid custom URL

Recommended UI actions:

- Retry
- Use default catalog
- Show technical details
- Copy error

### 5. Show safety warnings before install

Display non-blocking warning cards based on template content:

- local command template
- remote URL template
- custom headers
- env placeholders
- source URL missing

For command templates, show command and args in a monospace preview.

### 6. Improve toasts

Use specific toast messages:

- Installed and enabled
- Installed but not enabled
- Installed but activation failed
- Catalog loaded from cache
- Missing values required

Avoid showing `Exception: {"error":...}`.

## Implementation Phases

### Phase 1: Structured backend errors without UI redesign

1. Add `APIError` / `APIErrorResponse` helpers in `go/internal/webui`.
2. Add `MarketplaceError` in `go/internal/mcpprovider`.
3. Map marketplace validation errors to structured responses in:
   - `handleMCPProviderCatalog`
   - `handleMCPProviderInstallTemplate`
   - `handleMCPProviderInstallDeepLink`
4. Use `422` for missing parameters.
5. Use `409` for provider conflicts.
6. Keep legacy-compatible message fields where needed.

Acceptance tests:

- invalid catalog URL returns `400` + `catalog_invalid_url`
- unsafe command returns `400` + `template_unsafe_command`
- missing parameters returns `422` + `template_missing_parameters` + `missing`
- invalid deep link returns `400` + `deeplink_invalid`

### Phase 2: Install/activation partial-success semantics

1. Extend install response with `installed`, `activationStatus`, and `warning`.
2. Treat post-install activation failure as `201` with warning.
3. Add conflict detection before settings write.
4. Add tests for partial activation failure.

Acceptance tests:

- install succeeds with `enabled=false` and `activationStatus=not_requested`
- install succeeds with `enabled=true` and runtime start succeeds
- install succeeds but activation failure returns `201` with `warning.code=provider_installed_activation_failed`
- duplicate provider returns `409` and does not overwrite existing config

### Phase 3: Flutter API error parsing

1. Add structured API error models to `runtime_models.dart`.
2. Update `TasteCodeApiException` to parse structured error bodies.
3. Update marketplace fetch/install/deep-link paths to use `userMessage` instead of raw `toString()`.
4. Add Dart unit tests for structured and legacy errors.

Acceptance tests:

- structured error parses `code`, `message`, `detail`, `suggestion`
- legacy string/raw body still displays acceptably
- install warning parses from response

### Phase 4: Marketplace UI recovery improvements

1. Replace plain `_error` rendering with marketplace-aware error banner.
2. Add Retry / Details / Copy actions.
3. Keep install dialog open on `template_missing_parameters`.
4. Show catalog cached warning when backend returns warning.
5. Show success-with-warning banner/toast for activation failure.

Acceptance tests:

- catalog failure shows retry action
- missing parameter keeps dialog open and highlights field
- activation warning selects installed provider and shows warning
- raw JSON error is not displayed to users

### Phase 5: Safety and diagnostics polish

1. Add safety warning cards for command/remote/header/env templates.
2. Add structured backend logs by marketplace stage.
3. Add “Copy technical details” to error banners.
4. Document marketplace template error codes and expected UI behavior.

Acceptance tests:

- command templates show local execution warning
- remote templates show endpoint warning
- technical details exclude secret values
- docs list all error codes

## Test Plan

### Go tests

Add or extend:

- `go/internal/mcpprovider/marketplace_test.go`
- `go/internal/mcpprovider/catalog_test.go`
- `go/internal/webui/server_test.go`

Cases:

- invalid catalog URL
- unreachable catalog with valid cache
- unreachable catalog without cache
- invalid catalog JSON
- unsupported catalog shape
- unsafe command template
- command and URL both set
- neither command nor URL set
- invalid remote URL scheme
- unsupported transport
- missing placeholder values
- secret placeholder rendering redacts preview
- provider conflict
- settings write failure
- activation failure after install
- deep-link invalid base64/JSON/template

### Flutter tests

Add or extend:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- `clients/flutter/tastecode_ui/test/widget_test.dart`

Cases:

- `TasteCodeApiException` structured parsing
- legacy error fallback
- catalog warning parsing
- install warning parsing
- missing parameter UI state
- retry button calls catalog loader
- activation warning rendered as warning, not failure

## Compatibility Notes

- Preserve existing endpoints and request shapes.
- Existing clients that only expect non-2xx errors to throw can continue working.
- Add structured fields, but do not remove current response fields immediately.
- Avoid persisting raw secret values in settings or logs.

## Risks

### Risk: Error DTO migration touches many handlers

Mitigation: start with only MCP marketplace endpoints, then generalize later.

### Risk: Partial install semantics hide real failures

Mitigation: only return partial success after durable provider config is written. Include explicit `warning` and `activationStatus`.

### Risk: Conflict detection may block intentional replacement

Mitigation: phase 1 returns clear `409`; later add `replaceExisting` UI if needed.

### Risk: UI complexity grows

Mitigation: centralize error parsing and rendering components; keep marketplace-specific logic small.

## Done Criteria

The work is complete when:

1. Marketplace endpoints return structured error responses for catalog, deep-link, render, install, conflict, and activation failure cases.
2. Missing template values are recoverable in the install dialog without losing user input.
3. Catalog failures distinguish remote failure, cache fallback, invalid catalog, and invalid custom URL.
4. Install success with activation failure is displayed as “installed with warning,” not generic failure.
5. Flutter no longer displays raw JSON/exception strings for marketplace errors.
6. Tests cover backend error mapping and Flutter parsing/UI behavior.
7. Documentation lists marketplace error codes and recommended user actions.
