## Root cause

The runtime gateway (`go/`) cannot send `chat_template_kwargs` to vLLM in production. vLLM renders a Jinja2 chat template server-side and models like Qwen3 / Nemotron / GLM need `chat_template_kwargs` (e.g. `{"enable_thinking": true}`, `force_nonempty_content`) to render correctly.

For the user's config (`type: "vllm"`) the production path is:
`SendMessage` → (goai branch skipped, `goaiVLLMAPI=false`) → `default:` OpenAI-compat → `Client.buildRequest` (`default:` case, client.go:1686–1756) → `doOpenAICompatibleRequest`.

`buildRequest` never emits `chat_template_kwargs`. A `ChatTemplateKwargs` field exists on `OpenAiCompatConfig` (openai_compat.go:77) and is consumed by `buildChatCompletionRequest` (500–529), but that adapter is **only constructed in tests, never by `NewClient`** — so it's dead code for real traffic. And `ProviderEndpointConfig` has no `ChatTemplateKwargs` field, so it's unconfigurable.

## Fix: wire `chat_template_kwargs` through the production path

Mirror the existing `toolCallParser` plumbing (parse → persist → `mergeProvider` → `Client` → `buildRequest`).

### 1. `go/internal/config/types.go`
- **Struct (line ~1479):** add `ChatTemplateKwargs map[string]interface{}` to `ProviderEndpointConfig`, next to `ToolCallParser`.
- **Parse (line ~2588):** after the `ToolCallParser` parse, read the map using the existing `firstMapValue` helper with aliases `chatTemplateKwargs`, `chat_template_kwargs`; coerce to `map[string]interface{}` (handle nested `map[string]interface{}` from JSON; for nested `map[string]any`/non-string keys, normalize). Assign to `cfg.ChatTemplateKwargs`.
- **Persist (line ~893):** in `providerEndpointSettingsMap`, add `if len(endpoint.ChatTemplateKwargs) > 0 { out["chatTemplateKwargs"] = endpoint.ChatTemplateKwargs }`.

### 2. `go/internal/api/client.go`
- **`clientAuthSettings` struct (line ~319):** add `chatTemplateKwargs map[string]interface{}`.
- **`mergeProvider` (line ~499, `valueLooksVLLM` branch):** seed the auto-default `s.chatTemplateKwargs["enable_thinking"] = true` (init map if nil) when the key isn't already set — this realizes the confirmed "Auto enable_thinking" default and mirrors how `toolCallParser` gets its Qwen3XML default in this same branch (lines 506–508).
- **`mergeProvider` (after line ~512):** merge explicit user config — `if len(endpoint.ChatTemplateKwargs) > 0 { merge into s.chatTemplateKwargs, explicit keys win }`. (Explicit overrides auto-default.)
- **`Client` struct (line ~87):** add `chatTemplateKwargs map[string]interface{}`.
- **`NewClient` (line ~162):** assign `chatTemplateKwargs: authSettings.chatTemplateKwargs,`.
- **`buildRequest` `default:` case (after line ~1755, before `json.Marshal`):** emit only for local/vLLM-style endpoints to avoid sending it to hosted OpenAI:
  ```go
  if (c.localOpenAICompatible || c.goaiVLLMAPI || isLocalOpenAICompatibleBaseURL(c.baseURL)) && len(c.chatTemplateKwargs) > 0 {
      kwargs := cloneStringKeyedMap(c.chatTemplateKwargs) // defensive copy, string keys
      if isNemotronModel(wireModel) { // existing helper, openai_compat.go:992
          if _, ok := kwargs["enable_thinking"]; !ok { kwargs["enable_thinking"] = true }
          if _, ok := kwargs["force_nonempty_content"]; !ok { kwargs["force_nonempty_content"] = true }
      }
      reqBody["chat_template_kwargs"] = kwargs
  }
  ```
  This carries the already-reviewed Nemotron behavior from `openai_compat.go:507–518` into the real path.
- Add a small `cloneStringKeyedMap` helper (or inline) so we never mutate the shared client field.

### 3. Tests
- **`go/internal/config/config_test.go`** (model after the existing `toolCallParser` tests at 2739 & 2778):
  - `TestConfigLoaderLoadsProviderScopedChatTemplateKwargs` — write settings.json with `chatTemplateKwargs: {"enable_thinking": true}` under a `vllm` provider; assert it parses.
  - `TestProviderEndpointSettingsMapPersistsChatTemplateKwargs` — assert round-trip via `providerEndpointSettingsMap`.
- **`go/internal/api/client_test.go`** (model after `TestNewClientUsesProviderToolCallParserConfig` at 4436 and `TestBuildRequestOpenAI` at 2702):
  - `TestNewClientAppliesVLLMDefaultChatTemplateKwargs` — a `vllm` endpoint with no explicit kwargs yields `client.chatTemplateKwargs == {"enable_thinking": true}`.
  - `TestNewClientRespectsExplicitChatTemplateKwargs` — explicit `{"enable_thinking": false}` overrides the auto-default.
  - `TestBuildRequestVLLMEMitsChatTemplateKwargs` — `buildRequest` output contains `chat_template_kwargs` for a vLLM client.
  - `TestBuildRequestOmitsChatTemplateKwargsForHostedOpenAI` — a hosted (non-local) OpenAI client does not emit the field.

### Out of scope (per confirmed decision)
- No change to `.tastecode/settings.json` example.
- No Dart UI changes (`provider_settings_mapper.dart`).

### Verification
`cd go && go build ./... && go test ./internal/config/... ./internal/api/...`