# Multi-Provider Agent Routing Plan

## Purpose

TasteCode should support multiple configured LLM providers and multiple models, then automatically assign the right model to each assistant lane, agent, worker, team task, GSD role, automation lane, and future multimodal task.

The main assistant remains the orchestrator. It should not hard-code "one model for every job" once a workspace has model routing configured. Instead, it should classify the responsibility of each lane, infer required capabilities, score available models, select a route, persist that route for observability, and use safe fallbacks when a provider fails before meaningful work starts.

This document is the build plan for the full feature.

## Product Goals

- Let users configure several providers, including local OpenAI-compatible servers, OpenAI, Anthropic, xAI, DashScope, and future provider adapters.
- Let users register several models with capabilities, quality/speed/cost scores, context limits, output limits, and responsibility preferences.
- Route planning, architecture, implementation, QA, review, debugging, summary, docs, and multimodal work to appropriate models.
- Preserve existing single-model settings and explicit per-agent overrides.
- Make model selection visible in TUI/team/GSD output so users know which model is doing what and why.
- Avoid assigning models to work they cannot perform, especially tool-using agents and image/audio/video generation tasks.
- Keep failures controlled: fallback only when it is safe, never after mutating tools have already executed.

## Non-Goals

- Do not replace the existing `api.Client` abstraction in the first implementation.
- Do not require cloud providers. Local OpenAI-compatible endpoints must remain first-class.
- Do not add model marketplace discovery in v1. Users can configure model entries manually.
- Do not auto-benchmark models during normal routing. Health and benchmark checks should be explicit or cached.
- Do not hide explicit user overrides. If a task supplies `provider`, `model`, or `base_url`, those values win.

## Current State

| Area | Current Implementation | Gap |
| --- | --- | --- |
| Provider selection | `internal/api/client.go` creates one active client from `defaultProvider`, `model`, and `baseURL`. | No shared multi-provider registry and no per-lane automatic choice. |
| Provider kinds | `internal/config/types.go` supports `anthropic`, `openai`, `xai`, and `dashscope`. `openai` also covers OpenAI-compatible local endpoints through `baseURL`. | No named provider entries such as `local-lmstudio` or `openai-main`. |
| Provider metadata | `internal/api/provider_routing.go` infers provider metadata from model names and env vars. | Prefix inference is not enough for multiple endpoints of the same provider type. |
| Model capabilities | `internal/api/model_capabilities.go` defines capabilities: text, tools, reasoning, vision, image, video, audio, and conversion capabilities. Config supports `modelCapabilities`. | Capabilities are not tied to responsibility routing or candidate scoring. |
| Agent tool | `internal/tools/agent.go` accepts optional `model`, `provider`, and `base_url` and stores them in the manifest. | No route metadata, responsibility field, or fallback chain. |
| Agent runner | `internal/runtime/agent_runner.go` applies manifest `model/provider/base_url` to config and creates an `api.Client`. | No required-capability validation and no safe fallback retry. |
| Team create | `internal/runtime/handler_builtins.go` accepts task model/provider/base URL and launches agent lanes. | Tasks without explicit model use the runtime default instead of route selection. |
| Autonomous/automation | `internal/runtime/autonomous.go` and `internal/runtime/automation.go` classify task kind/complexity and create lanes. | Lanes know responsibility informally but do not pass it to a model router. |
| GSD | GSD assets name roles such as researcher, business analyst, architect, executor, QA, reviewer, and debugger. | Role names are not backed by runtime model routing. |
| Observability | Team and agent output includes raw model fields when supplied. | No `selected_by`, `selection_reason`, `fallback_chain`, or model route status. |

## Target Architecture

```text
settings.json
  |
  |-- defaultProvider/model/baseURL          Existing compatibility settings
  |-- modelCapabilities                      Existing simple capability overrides
  |-- providers                              Named provider endpoints
  |-- models                                 Named model entries
  |-- agentModelRouting                      Responsibility policy
  |
  v
Config loader
  |
  v
Model registry
  |
  |-- implicit default model entry
  |-- built-in capability inference
  |-- config capability overrides
  |-- explicit model entries
  |-- provider endpoint map
  |
  v
Model router
  |
  |-- classify responsibility
  |-- infer required/preferred capabilities
  |-- filter candidates
  |-- score candidates
  |-- return route decision and fallback chain
  |
  v
Launch surfaces
  |
  |-- direct assistant defaults
  |-- agent manifests
  |-- team_create lanes
  |-- autonomous and automation lanes
  |-- GSD roles
  |-- worker/task packets
```

## Configuration Schema

Existing config stays valid:

```json
{
  "defaultProvider": "openai",
  "model": "qwopus3.6-27b-v1-preview",
  "baseURL": "http://127.0.0.1:1234/v1",
  "modelCapabilities": {
    "qwopus3.6-27b-v1-preview": {
      "provider": "openai",
      "capabilities": ["tool_call", "reasoning", "vision", "image_to_text"]
    }
  }
}
```

Add optional rich routing config:

```json
{
  "providers": {
    "local-lmstudio": {
      "type": "openai-compatible",
      "baseURL": "http://127.0.0.1:1234/v1",
      "api": "responses",
      "apiKeyEnv": "",
      "enabled": true,
      "priority": 80,
      "local": true
    },
    "openai-main": {
      "type": "openai",
      "baseURL": "https://api.openai.com/v1",
      "api": "responses",
      "apiKeyEnv": "OPENAI_API_KEY",
      "enabled": true,
      "priority": 60
    },
    "openai-chatgpt": {
      "type": "chatgpt",
      "baseURL": "https://api.openai.com/v1",
      "api": "responses",
      "auth": "oauth",
      "oauthProvider": "codex",
      "oauthTokenPath": "~/.codex/auth.json",
      "enabled": true,
      "priority": 65
    },
    "anthropic-main": {
      "type": "anthropic",
      "baseURL": "https://api.anthropic.com",
      "apiKeyEnv": "ANTHROPIC_API_KEY",
      "enabled": true,
      "priority": 50
    }
  },
  "models": {
    "local-qwopus": {
      "provider": "local-lmstudio",
      "model": "qwopus3.6-27b-v1-preview",
      "capabilities": ["text_input", "text_output", "tool_call", "reasoning", "vision", "image_to_text"],
      "responsibilities": ["implement", "qa", "review", "debug", "architecture"],
      "quality": 8,
      "speed": 6,
      "cost": 1,
      "contextWindow": 256000,
      "maxOutputTokens": 16000,
      "enabled": true
    },
    "planner-opus": {
      "provider": "anthropic-main",
      "model": "claude-opus-4-6",
      "capabilities": ["text_input", "text_output", "tool_call", "reasoning", "vision", "image_to_text"],
      "responsibilities": ["research", "business_analysis", "plan", "architecture", "review"],
      "quality": 10,
      "speed": 4,
      "cost": 9,
      "contextWindow": 200000,
      "maxOutputTokens": 32000,
      "enabled": true
    },
    "summary-fast": {
      "provider": "openai-main",
      "model": "gpt-4.1-mini",
      "capabilities": ["text_input", "text_output", "tool_call"],
      "responsibilities": ["summary", "docs", "classification"],
      "quality": 6,
      "speed": 9,
      "cost": 3,
      "contextWindow": 128000,
      "maxOutputTokens": 16000,
      "enabled": true
    }
  },
  "agentModelRouting": {
    "enabled": true,
    "defaultProfile": "balanced",
    "localFirst": false,
    "fallbackPolicy": "same_responsibility_then_default",
    "maxFallbacks": 2,
    "healthCacheTTLSeconds": 300,
    "responsibilities": {
      "research": ["planner-opus", "local-qwopus", "summary-fast"],
      "business_analysis": ["planner-opus", "local-qwopus"],
      "plan": ["planner-opus", "local-qwopus"],
      "architecture": ["planner-opus", "local-qwopus"],
      "implement": ["local-qwopus", "planner-opus"],
      "qa": ["local-qwopus", "planner-opus"],
      "review": ["planner-opus", "local-qwopus"],
      "debug": ["local-qwopus", "planner-opus"],
      "summary": ["summary-fast", "local-qwopus"],
      "docs": ["summary-fast", "local-qwopus"],
      "classification": ["summary-fast", "local-qwopus"],
      "multimodal": ["local-qwopus"]
    }
  }
}
```

### Field Rules

| Field | Rule |
| --- | --- |
| `providers.<id>.type` | Maps to runtime provider behavior. Accept `anthropic`, `openai`, `openai-compatible`, `chatgpt`, `codex`, `xai`, `dashscope`. `openai-compatible`, `chatgpt`, and `codex` use the OpenAI request path. |
| `providers.<id>.baseURL` | Optional for known cloud providers, required for local OpenAI-compatible endpoints. Env overrides still apply when provider type has existing env behavior. |
| `providers.<id>.api` | Optional OpenAI request API. Use `responses` for OpenAI `/v1/responses` or `chat_completions` for `/v1/chat/completions`. ChatGPT/Codex OAuth providers and local OpenAI-compatible base URLs default to `responses`; remote custom OpenAI-compatible providers default to `chat_completions` unless configured. |
| `providers.<id>.apiKeyEnv` | Optional. Empty string is valid for local providers. |
| `providers.<id>.auth` | Optional. `oauth` uses a bearer token from OAuth login; `api_key` uses API key env only; `none` sends no auth header. |
| `providers.<id>.oauthProvider` | Optional OAuth source label. `codex` and `chatgpt` reuse a local Codex/ChatGPT login token. |
| `providers.<id>.oauthTokenEnv` | Optional env var containing an OAuth access token. |
| `providers.<id>.oauthTokenPath` | Optional token file path. Codex defaults are `CODEX_HOME/auth.json`, `~/.codex/auth.json`, and `~/.config/codex/auth.json`. Codex/ChatGPT providers refresh expired access tokens from the saved refresh token and persist the rotated token pair. |
| `models.<id>.provider` | Must reference a configured provider or the implicit default provider. |
| `models.<id>.model` | Actual provider model name sent to the API. |
| `models.<id>.capabilities` | Normalized through `api.ParseModelCapability`; unknown strings produce validation diagnostics. |
| `models.<id>.responsibilities` | Optional preference list. Router can still use the model for other responsibilities when capabilities match and policy allows it. |
| `quality`, `speed`, `cost` | Integer 1-10. Higher quality/speed is better. Higher cost is worse. Defaults are inferred conservatively. |
| `contextWindow` | Used for prompt size fit. Defaults to `api.GetModelTokenLimit` when known. |
| `maxOutputTokens` | Used to cap per-lane output. Defaults to `api.MaxTokensForModel`. |
| `agentModelRouting.enabled` | If false or missing, existing single-model behavior remains. |
| `agentModelRouting.localFirst` | Prefer `providers.*.local=true` for equal candidates and for privacy-sensitive work. |

OAuth safety rule: without explicit OAuth config, Codex/ChatGPT tokens are only auto-used for the official OpenAI base URL. TasteCode does not send a saved Codex token to local or arbitrary OpenAI-compatible endpoints unless the provider explicitly sets `auth: "oauth"`, `oauthProvider`, `oauthTokenEnv`, or `oauthTokenPath`.

Codex OAuth compatibility follows the OpenClaw/pi-ai flow: TasteCode uses the same Codex OAuth client id, authorization parameters, `http://localhost:1455/auth/callback`, and `https://auth.openai.com/oauth/token` refresh-token rotation. TasteCode accepts both Codex-style `tokens.access_token`/`tokens.refresh_token` files and OpenClaw/pi-ai style `access`/`refresh` fields. TasteCode does not print saved OAuth tokens in diagnostics.

Built-in login and maintenance commands:

```bash
tastecode auth status
tastecode auth login
tastecode auth refresh
tastecode auth login --manual --token-path ~/.codex/auth.json
```

OpenAI OAuth and API-key auth use the same bearer header. For a provider with `api: "responses"`, TasteCode sends requests to `/v1/responses` with `input`, `max_output_tokens`, `stream`, and `store`, for example:

```bash
curl https://api.openai.com/v1/responses \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $OPENAI_AUTH_TOKEN" \
  -d '{
    "model": "gpt-5.5",
    "input": "write a haiku about ai",
    "store": true
  }'
```

## Compatibility Rules

- Existing `defaultProvider`, `model`, and `baseURL` create an implicit model entry named `default`.
- Existing `modelCapabilities` remains valid and is merged into inferred capabilities.
- Explicit task/agent `provider`, `model`, or `base_url` bypasses automatic routing.
- If rich routing config is absent, no behavior changes.
- If rich config exists but `agentModelRouting.enabled` is false, registry can still be shown by config/debug tools, but routing is disabled.
- If a model entry omits capabilities, use built-in inference plus `modelCapabilities`.
- If an entry references an unknown provider, validation reports it and routing skips that model.

## Responsibility Taxonomy

Keep the first taxonomy small and stable. Workflows can use aliases, but router decisions should normalize to these values.

| Responsibility | Typical Sources | Required Capabilities | Preferred Capabilities | Primary Bias |
| --- | --- | --- | --- | --- |
| `research` | explorer, project researcher, domain researcher, codebase mapper | text, tools | reasoning, large context | quality/context |
| `business_analysis` | business analyst, user profiler, assumptions analyzer | text | reasoning | quality |
| `plan` | planner, roadmapper, plan checker | text, tools | reasoning, large context | quality |
| `architecture` | software architect, system engineer, framework selector | text, tools | reasoning, large context | quality/context |
| `implement` | executor, implementer, fixer, worker | text, tools | reasoning | tool reliability/coding |
| `qa` | QA engineer, verifier, integration checker | text, tools | reasoning | skeptical validation |
| `review` | code reviewer, security auditor, eval auditor | text, tools | reasoning, large context | quality/skepticism |
| `debug` | debugger, debug session manager | text, tools | reasoning, large context | root-cause quality |
| `summary` | summarizer, synthesizer, session compactor | text | large context | speed/cost |
| `docs` | doc writer, docs update | text, tools | reasoning | speed/accuracy |
| `classification` | doc classifier, intent classifier, routing pre-step | text | none | speed/cost |
| `multimodal` | image/video/audio analysis or generation | exact modality | reasoning | capability match |

Aliases:

| Alias | Normalized |
| --- | --- |
| `planner`, `roadmap`, `spec`, `design_plan` | `plan` |
| `architect`, `system_engineer`, `framework_selector` | `architecture` |
| `executor`, `code_fixer`, `developer`, `builder` | `implement` |
| `verifier`, `tester`, `integration_checker` | `qa` |
| `auditor`, `security`, `reviewer` | `review` |
| `synthesizer`, `compact`, `handoff` | `summary` |

## Capability Model

Use `internal/api/model_capabilities.go` as the source of capability names.

Hard-required capabilities:

- All routes require `text_input` and `text_output`.
- Tool-using agents require `tool_call`.
- Image understanding requires one of `vision`, `image_input`, or `image_to_text`.
- Image generation requires `text_to_image`.
- Video generation requires `text_to_video`.
- Speech/transcription requires `audio_to_text`.
- Speech generation requires `text_to_audio`.

Preferred capabilities:

- `reasoning` is preferred for plan, architecture, QA, review, and debug.
- Large context is preferred for research, architecture, review, and summary.
- Vision is preferred for UI review/debug when screenshots are attached.

The router must distinguish hard requirements from preferences. A missing preferred capability lowers score but does not necessarily block selection.

## Routing Algorithm

### 1. Build Registry

1. Load runtime config.
2. Create provider entries:
   - explicit `providers`;
   - implicit `default` from `defaultProvider` and `baseURL`;
   - inferred provider metadata from `api.MetadataForModel` when needed.
3. Create model entries:
   - explicit `models`;
   - implicit `default` from top-level `model`;
   - optional synthetic entries from `modelCapabilities` when no rich model exists.
4. Resolve capabilities:
   - built-in inference from `api.CapabilitiesForModel`;
   - merge `modelCapabilities`;
   - merge explicit `models.<id>.capabilities`;
   - always add `text_input` and `text_output` unless explicitly disabled in a later strict mode.
5. Resolve token limits:
   - explicit `contextWindow` and `maxOutputTokens`;
   - else `api.GetModelTokenLimit` and `api.MaxTokensForModel`.
6. Drop disabled providers and models from candidate sets, but keep them in config diagnostics.

### 2. Classify Responsibility

Priority:

1. Explicit `responsibility` field on lane/task/agent.
2. Explicit `model_profile` or older GSD role override mapped to responsibility.
3. Lane name and subagent type.
4. Task prompt keywords.
5. Default to `implement` for tool-using work, `summary` for no-tool summarization.

Classifier examples:

| Input Signal | Responsibility |
| --- | --- |
| `lane=Explore`, `subagent_type=explorer` | `research` |
| `name contains plan/roadmap/spec` | `plan` |
| `name contains architect/system/framework` | `architecture` |
| `name contains review/audit/security` | `review` |
| `name contains verify/qa/test` | `qa` |
| `name contains debug/root cause` | `debug` |
| `prompt asks summarize/compact/handoff` | `summary` |
| `prompt asks write docs/changelog/readme` | `docs` |

### 3. Infer Required and Preferred Capabilities

Inputs:

- responsibility;
- task prompt;
- allowed tools;
- whether images are attached;
- whether requested output is image/video/audio;
- whether lane is read-only or can mutate files.

Rules:

```text
required = [text_input, text_output]
if lane can call tools: required += [tool_call]
if image input attached: required += [vision or image_input or image_to_text]
if output asks image generation: required += [text_to_image]
if output asks video generation: required += [text_to_video]
if output asks audio generation: required += [text_to_audio]

preferred = []
if responsibility in plan/architecture/qa/review/debug: preferred += [reasoning]
if responsibility in research/architecture/review/summary: prefer larger context
if task asks screenshot/UI/image inspection: preferred += [vision]
```

### 4. Candidate Filtering

Reject a model if:

- provider disabled;
- model disabled;
- required provider information is missing;
- required capability is absent;
- configured token limits are below task minimum;
- provider health is known bad and no policy permits retry;
- model is generation-only for a coding/tool lane.

Do not reject for missing preferred capabilities.

### 5. Candidate Scoring

Use deterministic scoring so tests are stable.

Base score:

```text
score = 0
score += quality * qualityWeight
score += speed * speedWeight
score -= cost * costWeight
score += providerPriority / 10
score += responsibilityPreferenceBonus
score += capabilityPreferenceBonus
score += contextFitBonus
score += localFirstBonus
score += healthBonus
score -= fallbackPenalty
```

Weights by responsibility:

| Responsibility | Quality | Speed | Cost | Context |
| --- | --- | --- | --- | --- |
| `research` | 4 | 1 | 1 | 3 |
| `business_analysis` | 5 | 1 | 1 | 2 |
| `plan` | 5 | 1 | 1 | 3 |
| `architecture` | 5 | 1 | 1 | 3 |
| `implement` | 4 | 2 | 1 | 2 |
| `qa` | 4 | 1 | 1 | 2 |
| `review` | 5 | 1 | 1 | 3 |
| `debug` | 5 | 1 | 1 | 3 |
| `summary` | 2 | 4 | 4 | 2 |
| `docs` | 3 | 3 | 3 | 1 |
| `classification` | 1 | 5 | 5 | 1 |
| `multimodal` | 5 | 1 | 1 | 1 |

Complexity adjustments:

- `very_high`: increase quality/context, decrease speed/cost.
- `high`: modest quality/context increase.
- `low`: increase speed/cost.
- `tiny`: prefer fastest cheapest matching model.

Tie-breakers:

1. Explicit routing list order for the responsibility.
2. Higher provider priority.
3. Higher context window.
4. Lexicographic model entry ID.

### 6. Route Decision

Return:

```go
type RouteDecision struct {
    ModelEntryID         string
    ProviderID           string
    Provider             string
    Model                string
    BaseURL              string
    Responsibility       AgentResponsibility
    RequiredCapabilities []api.ModelCapability
    PreferredCapabilities []api.ModelCapability
    Capabilities         []api.ModelCapability
    ContextWindow        uint32
    MaxOutputTokens      uint32
    FallbackChain        []string
    SelectionReason      string
    Warnings             []string
}
```

Selection reason format:

```text
Selected local-qwopus for implement: supports tool_call+reasoning, preferred for implement, local provider, context 256k. Fallbacks: planner-opus.
```

## Runtime Package Design

Add package:

```text
internal/runtime/modelrouting/
  types.go
  config.go
  registry.go
  responsibility.go
  capabilities.go
  scorer.go
  router.go
  health.go
  diagnostics.go
  *_test.go
```

### Core Types

```go
type AgentResponsibility string

type ProviderEndpoint struct {
    ID        string
    Type      string
    Provider  config.Provider
    BaseURL   string
    APIKeyEnv string
    Enabled   bool
    Priority  int
    Local     bool
}

type ModelEntry struct {
    ID               string
    ProviderID       string
    Model            string
    Capabilities     []api.ModelCapability
    Responsibilities []AgentResponsibility
    Quality          int
    Speed            int
    Cost             int
    ContextWindow    uint32
    MaxOutputTokens  uint32
    Enabled          bool
    Source           string
}

type RoutingPolicy struct {
    Enabled               bool
    DefaultProfile        string
    LocalFirst            bool
    FallbackPolicy        string
    MaxFallbacks          int
    HealthCacheTTLSeconds int
    Responsibilities      map[AgentResponsibility][]string
}

type RouteRequest struct {
    Responsibility AgentResponsibility
    SubagentType   string
    LaneName       string
    Description    string
    Prompt         string
    Complexity     string
    ToolUsing      bool
    HasImageInput  bool
    OutputKind     string
    Required       []api.ModelCapability
    Preferred      []api.ModelCapability
    Explicit       ExplicitModelOverride
}

type ExplicitModelOverride struct {
    Provider string
    Model    string
    BaseURL  string
}
```

### Public Functions

```go
func LoadRegistry(cfg *config.RuntimeConfig) (Registry, Diagnostics)
func ClassifyResponsibility(input ResponsibilityInput) AgentResponsibility
func InferCapabilities(req RouteRequest) CapabilityPlan
func Resolve(cfg *config.RuntimeConfig, req RouteRequest) (RouteDecision, error)
func ResolveWithRegistry(reg Registry, policy RoutingPolicy, req RouteRequest) (RouteDecision, error)
```

## Config Implementation Plan

Files:

- `internal/config/types.go`
- `internal/config/validate.go`
- `internal/runtime/config_validate.go`
- `internal/config/config_test.go`

Tasks:

1. Add structs:
   - `ProviderEndpointConfig`
   - `ModelRegistryEntryConfig`
   - `AgentModelRoutingConfig`
2. Add fields to `RuntimeFeatureConfig`:
   - `Providers map[string]ProviderEndpointConfig`
   - `Models map[string]ModelRegistryEntryConfig`
   - `AgentModelRouting AgentModelRoutingConfig`
3. Parse `providers`, `models`, and `agentModelRouting` from merged JSON.
4. Validate:
   - provider IDs non-empty;
   - supported provider types;
   - model provider references;
   - scores in 1-10;
   - positive token limits;
   - valid capability strings;
   - valid responsibility strings.
5. Keep unknown rich routing fields as warnings, not fatal errors, unless existing validator policy requires strict failure.

Acceptance:

- Existing settings load unchanged.
- Rich settings load into typed config.
- Invalid provider/model entries are diagnosed clearly.
- `modelCapabilities` still works.

## API Client Integration

The router should not duplicate provider HTTP behavior. It should output fields that the existing API client can already consume:

- `DefaultProvider` string;
- `Model` string;
- `BaseURL` string.

For named providers, map type:

| Routing Provider Type | Runtime Provider |
| --- | --- |
| `anthropic` | `config.ProviderAnthropic` |
| `openai` | `config.ProviderOpenAI` |
| `openai-compatible` | `config.ProviderOpenAI` with custom `baseURL` |
| `xai` | `config.ProviderXAI` |
| `dashscope` | `config.ProviderDashScope` |

Add helper:

```go
func ApplyRouteToConfig(cfg *config.RuntimeConfig, decision RouteDecision)
```

This helper should copy the config or mutate only a short-lived derived config, never globally rewrite user settings.

## Team Integration

Files:

- `internal/runtime/handler_builtins.go`
- `internal/runtime/team_status.go`
- `internal/runtime/team_status_test.go`
- `internal/runtime/tool_registry.go`
- `internal/runtime/mvp_tool_specs.go`

Extend team task input:

```json
{
  "name": "implementation lane",
  "prompt": "Implement parser support",
  "responsibility": "implement",
  "complexity": "high",
  "model": "",
  "provider": "",
  "base_url": "",
  "required_capabilities": ["tool_call"]
}
```

Behavior:

1. If explicit model/provider/base URL present, use explicit route metadata.
2. Else call model router.
3. Store route metadata in agent manifest.
4. Return route metadata in `team_create`.
5. Show route metadata in `team_get` and `team_list`.

Response addition:

```json
{
  "agents": [
    {
      "agent_id": "agent_x",
      "responsibility": "implement",
      "model_entry_id": "local-qwopus",
      "provider": "openai",
      "model": "qwopus3.6-27b-v1-preview",
      "base_url": "http://127.0.0.1:1234/v1",
      "selected_by": "model_router",
      "selection_reason": "Selected local-qwopus for implement...",
      "fallback_chain": ["planner-opus"]
    }
  ]
}
```

Acceptance:

- `team_create` without model fields selects routes.
- Explicit task model fields are not overwritten.
- Team status shows selected models.
- Invalid routing config produces warnings and falls back to default model when possible.

## Agent Manifest Integration

Files:

- `internal/tools/agent.go`
- `internal/runtime/agent_runner.go`
- `internal/runtime/agent_runner_test.go`

Add manifest/output fields:

```go
Responsibility        *string
ModelEntryID          *string
SelectedBy            *string
SelectionReason       *string
RequiredCapabilities  []string
PreferredCapabilities []string
FallbackChain         []string
FallbackAttempts      []AgentFallbackAttempt
```

Agent runner behavior:

1. Load config as today.
2. Apply manifest provider/model/base URL.
3. Validate manifest required capabilities against `client.Capabilities()`.
4. If provider creation or first provider request fails before any assistant/tool event, try next fallback route.
5. If a tool mutation already occurred, do not retry another model automatically.
6. Persist fallback attempts.

Safe fallback boundaries:

| Failure Moment | Auto Fallback? |
| --- | --- |
| API client cannot be created | Yes |
| Provider health/preflight fails | Yes |
| Empty provider response before any tool use | Yes |
| Tool call parsed but not executed | Yes, if no state mutation happened |
| After write/edit/bash mutation | No |
| After external side effect | No |

## Autonomous and Automation Integration

Files:

- `internal/runtime/autonomous.go`
- `internal/runtime/automation.go`
- `internal/runtime/autonomous_test.go`
- `internal/runtime/automation_test.go`

Tasks:

1. Add `Responsibility` to lane structs.
2. Assign responsibility in default lane templates.
3. Add route decisions to automation profiles.
4. Pass route metadata into `team_create`.
5. Include route summary in automation output.

Lane defaults:

| Lane | Responsibility |
| --- | --- |
| explore/research | `research` |
| plan/design | `plan` or `architecture` |
| implement | `implement` |
| verify/test | `qa` |
| review/audit | `review` |
| debug | `debug` |
| docs | `docs` |
| summary/handoff | `summary` |

Complexity impact:

- `simple`: use fewer lanes; route summary/docs to cheap fast models.
- `medium`: route implement/QA normally.
- `high`: prefer reasoning-capable models for plan/QA/review.
- `very_high`: split research, architecture, implement, QA, review; prefer highest quality for plan/review/debug.

Acceptance:

- Autonomous starts with route metadata per lane.
- Automation can create different model assignments from one config.
- Existing automation works when routing disabled.

## GSD Integration

Files:

- `plugins/gsd/tools/gsd.py`
- `plugins/gsd/assets/agents/*.md`
- `plugins/gsd/assets/workflows/*.md`
- `cmd/tastecode/main.go`

GSD should use responsibility names as the stable contract. Model IDs and providers remain runtime details.

Role mapping:

| GSD Role | Responsibility |
| --- | --- |
| `gsd-project-researcher` | `research` |
| `gsd-domain-researcher` | `research` |
| `gsd-business-analyst` | `business_analysis` |
| `gsd-system-engineer` | `architecture` |
| `gsd-software-architect` | `architecture` |
| `gsd-framework-selector` | `architecture` |
| `gsd-roadmapper` | `plan` |
| `gsd-planner` | `plan` |
| `gsd-plan-checker` | `review` |
| `gsd-executor` | `implement` |
| `gsd-code-fixer` | `implement` |
| `gsd-qa-engineer` | `qa` |
| `gsd-verifier` | `qa` |
| `gsd-code-reviewer` | `review` |
| `gsd-security-auditor` | `review` |
| `gsd-debug-session-manager` | `debug` |
| `gsd-debugger` | `debug` |
| `gsd-research-synthesizer` | `summary` |
| `gsd-doc-synthesizer` | `summary` |
| `gsd-doc-writer` | `docs` |

Tasks:

1. Keep legacy GSD model profile fields as overrides.
2. Add responsibility metadata to returned GSD workflow guidance.
3. In live GSD prompts, instruct assistant/team creation to pass responsibility per lane.
4. Add `/gsd config models` or `/gsd models` workflow guidance after runtime router exists.
5. Show selected models in GSD execution state when team/autonomous returns them.

Acceptance:

- `/gsd new`, `/gsd next`, `/gsd debug`, and `/gsd improve` can drive lanes with responsibility metadata.
- Users configure one route policy instead of editing every GSD agent file.
- GSD still works when model routing is disabled.

## Worker and Task Packet Integration

Files:

- `internal/runtime/handler_worker.go`
- `internal/runtime/worker_boot.go`
- `internal/runtime/task_packet.go`

Tasks:

1. Add optional routing fields to task packets:
   - `responsibility`;
   - `privacy`;
   - `model_entry_id`;
   - `provider`;
   - `model`;
   - `base_url`;
   - `required_capabilities`;
   - `preferred_capabilities`;
   - `capabilities`;
   - `fallback_chain`.
2. Worker creation should accept route metadata and expose it in worker status.
3. Worker prompt delivery should include model route receipt so misdelivery/debug output is understandable.

Current implementation:

- `worker_create` accepts responsibility/privacy/capability hints plus explicit provider/model/base URL overrides, resolves the route from workspace settings, and stores it on the worker.
- `worker_send_prompt` carries the worker route into task receipts when the receipt does not already include a route.
- `.tastecode/worker-state.json`, worker events, and `worker_get` expose concise route metadata without full prompts.
- `run_task_packet` resolves and persists route metadata on the task registry entry so task/team handoff can inspect the selected model.

Acceptance:

- Background workers can be assigned models by responsibility.
- Worker state files include selected model route metadata.

## TUI and CLI Observability

Files:

- `cmd/tastecode/main.go`
- `internal/tui/*`
- `internal/commands/*`

UI requirements:

- Team and autonomous output should show model per lane.
- A route decision should display:
  - responsibility;
  - selected model entry ID;
  - provider/model;
  - reason;
  - fallback chain.
- Avoid printing every config entry in normal TUI output. Show only relevant current lane selections.
- Add a concise config/status command:

```text
/models
/models route implement "fix provider streaming response"
/models status
```

Tool additions:

- `model_registry_status`: read-only summary of configured providers/models.
- `model_route_preview`: read-only route decision for a proposed responsibility/task.

Acceptance:

- Users can inspect routing before launching a long automation run.
- Long-running GSD/team output shows which models are active.
- Route decisions are visible but not noisy.

## Provider Health and Fallback

Health checks:

- Use provider `/models` endpoint when supported.
- For Anthropic, health may need a lightweight provider-specific endpoint or skip active check if not available.
- Cache results by provider ID.
- Health check should not run on every route decision.

Fallback policy values:

| Policy | Behavior |
| --- | --- |
| `none` | No automatic fallback. |
| `same_responsibility_then_default` | Try configured responsibility chain, then implicit default. |
| `configured_only` | Try only explicit chain in `agentModelRouting.responsibilities`. |
| `local_then_cloud` | Prefer local, fallback to cloud if local fails. |
| `cloud_then_local` | Prefer cloud, fallback to local if cloud fails. |

Current implementation:

- `none` disables fallback chains.
- `same_responsibility_then_default` uses the responsibility chain and can append the implicit default when capability-compatible.
- `configured_only` only emits fallback IDs configured for the selected responsibility.
- `local_then_cloud` and `cloud_then_local` bias selection order while retaining capability filtering.
- Local-only privacy requests fail closed when no local model satisfies required capabilities.

Fallback attempt record:

```json
{
  "from_model_entry": "local-qwopus",
  "to_model_entry": "planner-opus",
  "reason": "provider_empty_response_before_tool_use",
  "at": "2026-05-03T12:00:00Z"
}
```

## Security and Privacy Rules

- `localFirst=true` should prefer local providers for codebase-heavy tasks when quality is close.
- Support the `privacy` task hint:
  - `local_only`;
  - `allow_cloud`;
  - `cloud_preferred`.
- If a lane includes secrets, credentials, private data export, or large proprietary snippets, route only to allowed providers based on policy.
- Never send files to a provider solely for health checks.
- Model route logs should not include full prompts.

Current implementation:

- Explicit `privacy` is accepted by `agent`, `team_create`, `autonomous`, `automation`, `worker_create`, `run_task_packet`, and `model_route_preview`.
- Sensitive prompt markers such as `.env`, API keys, OAuth tokens, passwords, credentials, secrets, and customer/private/proprietary data infer `local_only`.
- Route observability records model IDs, provider/model/base URL, capabilities, privacy, and fallback IDs, but not full prompt bodies.

## Phased Build Plan

### Phase 0: Baseline and Tests

Purpose: freeze current behavior before routing changes.

Files:

- `internal/api/*_test.go`
- `internal/config/*_test.go`
- `internal/runtime/*_test.go`
- `docs/multi-provider-agent-routing-plan.md`

Tasks:

1. Add tests proving single-model config still creates the current client.
2. Add tests for `modelCapabilities` override behavior.
3. Add tests for agent manifest provider/model/base URL override behavior.
4. Add fixture settings for local OpenAI-compatible routing.

Acceptance:

- Full suite passes before router wiring starts.
- Baseline tests fail if single-model compatibility breaks.

### Phase 1: Config Schema

Purpose: parse and validate rich provider/model/routing config without changing behavior.

Files:

- `internal/config/types.go`
- `internal/config/validate.go`
- `internal/runtime/config_validate.go`
- `internal/config/config_test.go`

Tasks:

1. Add provider/model/routing structs.
2. Parse `providers`, `models`, `agentModelRouting`.
3. Normalize capability names and responsibility names.
4. Add validation diagnostics.
5. Update default settings with empty `providers`, `models`, and disabled or absent `agentModelRouting`.

Acceptance:

- Rich config loads.
- Existing config loads unchanged.
- Invalid references are reported.

### Phase 2: Model Routing Package

Purpose: implement registry and route decisions with no runtime side effects.

Files:

- `internal/runtime/modelrouting/*.go`
- `internal/runtime/modelrouting/*_test.go`

Tasks:

1. Build registry from config.
2. Add implicit default model entry.
3. Implement responsibility classifier.
4. Implement capability inference.
5. Implement filtering/scoring.
6. Implement fallback chain generation.
7. Add diagnostics.

Acceptance:

- Unit tests cover plan, architecture, implement, QA, review, debug, summary, docs, and multimodal routing.
- Tests cover explicit override, disabled provider, missing capability, and tie-breakers.

### Phase 3: Route Preview Tools

Purpose: make router inspectable before using it to launch agents.

Files:

- `internal/runtime/mvp_tool_specs.go`
- `internal/runtime/tool_registry.go`
- `internal/runtime/tool_executor.go`
- `internal/runtime/modelrouting`

Tasks:

1. Add `model_registry_status`.
2. Add `model_route_preview`.
3. Add tests for tool aliases and JSON output.
4. Add compact output rendering in TUI if needed.

Acceptance:

- Assistant can preview model choices.
- Users can debug config without launching agents.

### Phase 4: Team Create Routing

Purpose: first production routing integration.

Files:

- `internal/runtime/handler_builtins.go`
- `internal/tools/agent.go`
- `internal/runtime/team_status.go`

Tasks:

1. Add responsibility fields to team task input.
2. Route tasks that omit explicit model fields.
3. Persist route metadata to agent manifests.
4. Return selected route metadata in team output.
5. Keep old explicit model path unchanged.

Acceptance:

- `team_create` auto-selects models.
- `team_create` explicit model is preserved.
- Team status displays route metadata.

### Phase 5: Agent Runner Fallback

Purpose: make selected routes robust.

Files:

- `internal/runtime/agent_runner.go`
- `internal/tools/agent.go`
- `internal/runtime/recovery_recipes.go`

Tasks:

1. Validate required capabilities before agent turn.
2. Apply fallback route before first response when provider fails.
3. Stop fallback after mutation.
4. Persist fallback attempts.
5. Add telemetry/log fields.

Acceptance:

- Provider failure before work retries fallback.
- Provider failure after mutation reports blocker.
- Fallback attempts are visible in manifest/status.

### Phase 6: Autonomous and Automation

Purpose: propagate routing through higher-level orchestration.

Files:

- `internal/runtime/autonomous.go`
- `internal/runtime/automation.go`
- `internal/runtime/autonomous_test.go`
- `internal/runtime/automation_test.go`

Tasks:

1. Add responsibility to lane templates.
2. Add complexity-aware route requests.
3. Include route decisions in automation profile/output.
4. Ensure team creation receives route metadata.

Acceptance:

- Different automation lanes can use different configured models.
- Routing disabled keeps old behavior.

### Phase 7: GSD Routing

Purpose: connect GSD role system to model routing.

Files:

- `plugins/gsd/tools/gsd.py`
- `plugins/gsd/assets/workflows/*.md`
- `plugins/gsd/assets/agents/*.md`
- `cmd/tastecode/main.go`

Tasks:

1. Add responsibility hints to GSD action outputs.
2. Update live GSD prompts to pass responsibility to team/agent creation.
3. Add GSD model config/help docs.
4. Keep legacy profile overrides.

Acceptance:

- GSD discovery/design/execute/QA/review/debug roles map to route responsibilities.
- GSD output can show route decisions returned by team/autonomous tools.

### Phase 8: TUI/CLI Polish

Purpose: make routing understandable to users.

Files:

- `cmd/tastecode/main.go`
- `internal/tui/*`
- `internal/commands/*`

Tasks:

1. Add `/models` suggestions and handlers.
2. Render provider/model per active lane.
3. Render fallback warnings compactly.
4. Add docs links/help text.

Acceptance:

- Route selection is visible but not noisy.
- User can preview route for a task.

Current implementation:

- `/models`, `/models health`, `/models route ...`, and `/models help` are registered with command suggestions.
- Model route previews render responsibility, privacy, model entry, provider/model/base URL, selected-by, reason, required capabilities, warnings, and fallbacks.
- Team/autonomous status rendering shows compact per-lane route labels (`role`, `privacy`, `entry`, `model`, `provider`, `url`, `selected`) plus fallback summaries.
- Help output points users to this plan and the migration checklist.

### Phase 9: Hardening

Purpose: productionize edge cases.

Tasks:

1. Add provider health cache.
2. Add privacy/local-first policy.
3. Add route decision telemetry.
4. Add migration docs.
5. Add stress tests for large configs.
6. Add race tests around concurrent team route decisions.

Acceptance:

- Routing is deterministic under concurrency.
- Config mistakes are actionable.
- Health checks do not slow every turn.

Current implementation:

- Provider health checks use a TTL cache and are only run when explicitly requested by status/health tooling.
- Privacy policy supports explicit hints, sensitive-prompt inference, local-only candidate filtering, and local-only fallback filtering.
- Fallback policies are implemented for `none`, `same_responsibility_then_default`, `configured_only`, `local_then_cloud`, and `cloud_then_local`.
- Route decisions are persisted in agent manifests, lane events, team status, worker state, worker prompt receipts, and task packet registry entries without full prompt logging.
- Large-config stress tests cover registry loading and repeated route decisions.
- Concurrent route tests cover pure router determinism and concurrent `team_create` route decisions; these are safe to run under `go test -race`.
- Migration guidance lives in `docs/multi-provider-agent-routing-migration.md`.

## Test Matrix

| Area | Test | Expected |
| --- | --- | --- |
| Config | Existing single-model settings | No behavior change. |
| Config | Multiple providers and models | Registry loads enabled entries. |
| Config | Unknown capability | Diagnostic emitted; model still loads with valid capabilities. |
| Config | Disabled provider | Models using it are skipped. |
| Registry | Implicit default | Top-level model becomes `default` entry. |
| Routing | `plan` responsibility | Selects reasoning high-quality model. |
| Routing | `implement` responsibility | Selects tool-capable coding model. |
| Routing | `summary` responsibility | Selects faster cheaper model. |
| Routing | Tool lane with non-tool model first | Skips non-tool model. |
| Routing | Image input task | Requires vision/image input capability. |
| Routing | Text-to-image task | Selects only `text_to_image` model. |
| Routing | Explicit override | Router returns explicit route and does not score candidates. |
| Team | `team_create` without model | Routes each lane. |
| Team | `team_create` with explicit model | Preserves explicit model. |
| Agent | Manifest required capability missing | Agent fails before provider call with clear error. |
| Agent | Provider failure before first response | Fallback route attempted. |
| Agent | Provider failure after write/edit | No automatic fallback. |
| Automation | High complexity phase | Uses high-quality plan/review route. |
| GSD | GSD role mapping | Each role emits expected responsibility. |
| TUI | Team status | Shows selected model per lane. |

## Data Flow Examples

### Team Create

```text
assistant calls team_create
  |
  |-- task: "Implement config parser", responsibility=implement
  |-- task: "Review implementation", responsibility=review
  |
  v
team_create handler
  |
  |-- Resolve route for implement -> local-qwopus
  |-- Resolve route for review -> planner-opus
  |
  v
agent manifests
  |
  |-- provider/model/base_url
  |-- responsibility
  |-- model_entry_id
  |-- selection_reason
  |-- fallback_chain
```

### GSD Autonomous

```text
/gsd next
  |
  v
GSD returns phase + role guidance
  |
  v
assistant starts live execution
  |
  |-- researcher lane -> research
  |-- architect lane -> architecture
  |-- executor lane -> implement
  |-- QA lane -> qa
  |-- reviewer lane -> review
  |
  v
team/autonomous routing selects models per responsibility
```

## Rollout Strategy

1. Ship config parsing and route preview first with no execution behavior change.
2. Enable team routing behind `agentModelRouting.enabled`.
3. Enable autonomous/automation routing after team routing is stable.
4. Enable GSD role routing last, because it touches many workflows.
5. Keep old single-model and explicit override behavior indefinitely.

## Definition of Done

The feature is complete when:

- Users can configure named providers and named models.
- Users can preview routing decisions.
- `team_create` routes lanes automatically.
- Autonomous and automation lanes route by responsibility and complexity.
- GSD roles emit/use responsibility metadata.
- Agent manifests store route decisions and fallback attempts.
- Fallback works before mutations and is blocked after mutations.
- TUI/status output shows selected models per lane.
- Existing single-model workflows pass unchanged.
- Full Go test suite passes.

Completion evidence:

- Focused tests: `go test ./internal/runtime/modelrouting ./internal/runtime ./internal/commands ./internal/tools ./internal/registry -count=1`.
- Full suite: `go test ./... -timeout=4m`.
- Optional race hardening check: `go test -race ./internal/runtime/modelrouting ./internal/runtime -run 'TestResolveConcurrentDeterministic|TestResolveLargeConfigConcurrentStress|TestConcurrentTeamCreateRoutesDeterministically'`.

## Recommended Build Order

1. Phase 1: config schema and validation.
2. Phase 2: modelrouting package.
3. Phase 3: route preview tools.
4. Phase 4: team_create integration.
5. Phase 5: agent fallback.
6. Phase 6: autonomous/automation integration.
7. Phase 7: GSD integration.
8. Phase 8-9: UI polish and hardening.

This order keeps risk low: build the router as a pure decision engine first, expose it as read-only tools second, and only then allow it to affect execution.
