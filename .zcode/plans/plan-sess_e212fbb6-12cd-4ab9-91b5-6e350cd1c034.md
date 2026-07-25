# Provider Token Usage — Monitor Real Data

## Goal
Wire real aggregated LLM token-usage data from `.tastecode/monitor.sqlite` into the Flutter "Provider token usage" dashboard, so the already-built UI (`_buildProviderUsageDashboard`) flips from *"Provider token usage ready"* to live numbers. Data source = **monitor.sqlite reader**; refresh = **poll every ~5s while the panel is open**.

## Why this design
- The Flutter dashboard, the parser (`_providerUsageFromJson`, accepts every camelCase/snake_case variant incl. nested `usage`), and the mutable `_ProviderDraft.usage` field are **already built** — no UI work needed.
- `monitor.Store.SumLLMTokenUsage()` (`go/internal/monitor/store.go:365`) already aggregates real usage per (runtime, project, provider, model) from `llm_usage` events. The DB is WAL-mode → safe for cross-process read-only access.
- `webui.Config` already takes function callbacks for runtime-supplied data (`ProviderChoices func() []ProviderChoice` at `repl_web.go:49`). I'll mirror that exact pattern with a `ProviderUsage func() []ProviderUsageSummary` callback, so **webui stays free of any `internal/monitor` import** (verified: webui has zero non-test monitor imports today) — `tastecodeapp` owns the read-only DB handle.
- Provider ID matching: monitor groups by `provider` string (e.g. `"anthropic"`, `"openai"`); Flutter provider templates use matching `id`s (`'anthropic'`, `'openai'`, …). I'll lowercase-normalize and also fall back to the `provider` field, so provider rows line up.

---

## Part 1 — Go backend

### 1.1 `go/internal/webui/api_types.go`
Add a public DTO + a JSON-tagged variant of `TokenUsageTotal` (the monitor struct has no json tags):
```go
// ProviderUsageSummary is the aggregated token usage for one provider.
type ProviderUsageSummary struct {
    Provider      string `json:"provider"`
    InputTokens   uint64 `json:"inputTokens"`
    OutputTokens  uint64 `json:"outputTokens"`
    TotalTokens   uint64 `json:"totalTokens"`
    Requests      uint64 `json:"requests"`
    CostMicros    int64  `json:"costMicros"`     // USD * 1e6, estimated via PricingForModel
    Models        uint64 `json:"models"`         // distinct models seen
    UpdatedAt     string `json:"updatedAt,omitempty"`
}
```
Add a field to `ProviderChoice`:
```go
Usage *ProviderUsageSummary `json:"usage,omitempty"`
```
This makes `/api/providers` (which Flutter already hits via `fetchProviders()`) carry usage inline. (`_providerUsageFromJson` already handles both nested `usage` and inline, so this shape just works.)

### 1.2 `go/internal/webui/server.go`
Add to `Config` (mirrors `ProviderChoices`):
```go
ProviderUsage func() []ProviderUsageSummary
```
No change to `Server` struct — used directly via `s.cfg.ProviderUsage`.

### 1.3 `go/internal/webui/provider_handlers.go`
In `providersResponse()` (line 708), after building `choices`, when `s.cfg.ProviderUsage != nil` call it, build a `map[normalizedProvider]*ProviderUsageSummary`, and attach `choices[i].Usage` where it matches (`choices[i].Provider` → fall back to `choices[i].ID`). Aggregate logic: sum input/output/total/requests across all `TokenUsageTotal` rows for the same provider; `CostMicros` via `runtime.PricingForModel(model)` + `EstimateCostUSDWithPricing`, summed and converted to micros; `Models` = count of distinct models with non-zero tokens; `UpdatedAt` = now (RFC3339).

### 1.4 `go/internal/webui/provider_usage.go` (new file)
A small pure helper `aggregateProviderUsage([]monitorRows) []ProviderUsageSummary` — extracted so it's unit-testable without a DB. Plus `normalizeProviderKey(string) string` (lowercase, trim).

> Note: webui cannot import `monitor` (and shouldn't). The `Config.ProviderUsage` callback returns already-typed `[]ProviderUsageSummary`, so webui never sees `monitor.TokenUsageTotal`. The conversion `monitor.TokenUsageTotal → webui.ProviderUsageSummary` happens in `tastecodeapp` (1.5), which already imports both.

### 1.5 `go/internal/tastecodeapp/repl_web.go`
- Add `MonitorStore *monitor.Store` to `replWebUIOptions` (optional; may be nil).
- In `runWebUI`, set `webui.Config.ProviderUsage` to a closure that:
  - returns `[]webui.ProviderUsageSummary{}` if `options.MonitorStore == nil` (so the feature degrades gracefully when monitor isn't running — UI stays in "ready" state);
  - otherwise calls `options.MonitorStore.SumLLMTokenUsage()` and converts rows → `webui.ProviderUsageSummary` (this is the one place that touches both types).

### 1.6 `go/internal/tastecodeapp/repl.go` / `repl_startup.go` (wherever `runWebUI` is called)
Open `.tastecode/monitor.sqlite` **read-only** via a new helper `openReadOnlyMonitorStore(cwd)` (in `tastecodeapp`, e.g. `monitor_store.go`) using a read-only DSN: `file:<path>?mode=ro&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)`. If the file doesn't exist or open fails → pass `nil` (graceful). Wire the resulting store (or nil) into `replWebUIOptions.MonitorStore`, and `defer store.Close()`.

> Read-only + `busy_timeout` means the webui never contends with the coordinator's writes beyond brief reads, and can't corrupt the DB.

### 1.7 Tests
- `webui/provider_usage_test.go`: table-test `aggregateProviderUsage` + `normalizeProviderKey`, and a `providersResponse`-level test asserting usage attaches to the right provider and is omitted when callback is nil.
- Extend an existing `tastecodeapp` test (if one covers `runWebUI` plumbing) or add a focused test for the nil-store → empty-slice path.

---

## Part 2 — Flutter client

### 2.1 `lib/src/data/runtime_provider_models.dart`
Add usage fields to `RuntimeProviderChoice` + parse in `fromJson`:
```dart
final int usageInputTokens;
final int usageOutputTokens;
final int usageTotalTokens;
final int usageRequests;
final int usageCostMicros;
final String usageWindow;
final String usageUpdatedAt;
```
Parsed from `json['usage']` (a Map) with the same key-tolerance `_providerUsageFromJson` uses, so the shapes stay consistent.

### 2.2 `lib/src/data/runtime_api_client.dart`
Add to the `RuntimeApiClient` abstract interface (line ~202) and the stub (line ~436):
```dart
Future<List<ProviderUsageSnapshot>> fetchProviderUsage();
```
Wait — simpler: **don't add a new endpoint**. Since usage now rides on `/api/providers` (Part 1.3), `fetchProviders()` already returns it. So skip a new method; just consume the new fields in step 2.3. *(No new HTTP endpoint, no new API method — least surface area.)*

### 2.3 New: `lib/src/data/provider_usage_probe.dart`
A `ProviderUsageProbe extends ChangeNotifier` (mirrors `DiagnosticsProbe`):
- Holds `Map<String, _ProviderUsageSnapshot> byProviderId` + `loading`/`error`/`updatedAt`.
- `Future<void> refresh(RuntimeApiClient api)` → calls `api.fetchProviders()`, builds the map keyed by normalized provider id, `notifyListeners()`.
- `void startPolling(RuntimeApiClient api, {Duration = const Duration(seconds: 5)})` / `void stopPolling()` using a `Timer.periodic`; also fires once immediately. Guarded against overlap (skip if `loading`).
- Getter `usageFor(String providerId) → _ProviderUsageSnapshot?`.

Marked as a `part of` the barrel (consistent with `diagnostics_probe.dart`) and `export`ed from `tastecode_ui.dart` like `diagnostics_probe` is.

### 2.4 Wire into the settings panel
In `provider_settings_state.dart`, `_reloadDrafts` (line 7): after building `_providers` from settings, if a `ProviderUsageProbe` is available (passed in via the panel widget, sourced from the app shell), overlay:
```dart
for (final p in _providers) {
  final snap = probe.usageFor(p.id) ?? probe.usageFor(p.type);
  if (snap != null) p.usage = snap.toDraft();
}
```
(`usage` is already a mutable field on `_ProviderDraft`, `provider_drafts.dart:109`.)

The panel widget gets the probe from the app shell (where `DiagnosticsProbe` is already constructed and passed down). Polling starts in `initState`, stops in `dispose`. A `ListenableBuilder(animation: probe, ...)` wraps the dashboard section so it rebuilds on each poll without rebuilding the whole panel.

### 2.5 App shell wiring
In whichever `_app/` file constructs the provider settings panel (alongside where `DiagnosticsProbe` is created), construct the `ProviderUsageProbe`, pass the `RuntimeApiClient`, and hand it to the panel. Follow the exact pattern already used for `DiagnosticsProbe`.

---

## What's intentionally NOT changed
- `_buildProviderUsageDashboard`, `_ProviderUsageMetricCard`, `_formatProviderTokenCount`, `_providerUsageFromJson`, `_ProviderUsageDraft` — all reused as-is. The UI already handles the empty → populated transition via `hasReportedUsage`.
- No new SSE event types, no changes to the telemetry sink chain, no changes to `monitor.Store` schema or `SumLLMTokenUsage`.
- `fetchProviders()` signature unchanged (new fields are additive with defaults).
- No new HTTP route — usage rides on the existing `/api/providers`.

## Behavior when monitor isn't running
If `.tastecode/monitor.sqlite` doesn't exist or is empty, `ProviderUsage` returns `[]`, no provider gets a `Usage` block, and the dashboard stays in its current *"Provider token usage ready"* state. No errors surfaced to the user. This matches the chosen "Read monitor.sqlite" tradeoff the user selected.

## Files touched
**Go (new):** `webui/provider_usage.go`, `webui/provider_usage_test.go`, `tastecodeapp/monitor_store.go`
**Go (edited):** `webui/api_types.go`, `webui/server.go` (Config), `webui/provider_handlers.go` (`providersResponse`), `tastecodeapp/repl_web.go` (`replWebUIOptions` + `runWebUI`), `tastecodeapp/repl.go` or wherever `runWebUI` is invoked (open RO store + plumbing)
**Flutter (new):** `lib/src/data/provider_usage_probe.dart`
**Flutter (edited):** `lib/src/data/runtime_provider_models.dart` (usage fields + parse), `lib/src/components/provider/provider_settings_state.dart` (`_reloadDrafts` overlay), the panel widget file (accept + lifecycle the probe), the app shell file (construct + pass probe), `lib/src/tastecode_ui.dart` (part + export)

## Verification
1. `cd go && go build ./... && go test ./internal/webui/... ./internal/tastecodeapp/...`
2. Start `tastecode monitor` + a runtime with `feature.Monitor` configured, run a turn, then `curl /api/providers` → confirm `usage` block on the active provider.
3. `cd clients/flutter/tastecode_ui && flutter analyze && flutter test` (target the provider-usage paths).
4. Manual: open Provider settings → dashboard shows live numbers, polls every 5s, title flips to "Provider token usage", stops polling on close.