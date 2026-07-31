# Backend-Only Hidden Prompt Context Design

## Summary

TasteCode must prevent system prompt, AutoByTaste skill, workflow, and other hidden prompt material from leaking into Flutter, WebUI streams, persisted visible history, hydration responses, diagnostics, or normal logs.

The selected design keeps Flutter as a plain visible-chat client and moves hidden prompt handling entirely behind the Go runtime boundary. Hidden context is resolved and injected only inside the runtime submit path, immediately before provider/model invocation. The backend may persist safe audit metadata that hidden context was applied, but must not persist or expose the hidden prompt body text through normal WebUI APIs.

## Goals

- Flutter must know nothing about active workflow, skill, or system-prompt state.
- Hidden prompt text must flow only toward provider invocation.
- Hidden prompt text must never be represented as user input, normal attachments, stream events, visible chat messages, hydration records, Flutter models, or diagnostics.
- Backend persistence may include safe audit metadata such as source type, source name/id, version/hash, timestamp, and application status.
- Normal visible chat streaming and hydration behavior must remain unchanged.

## Non-goals

- No Flutter UI badge, label, or model field for active workflow/skill state.
- No encrypted/restricted storage of hidden prompt bodies in this design.
- No broad refactor of CLI, TUI, or provider infrastructure beyond what is required to enforce the WebUI runtime boundary.
- No user-facing debug panel for hidden context metadata.

## Architecture Boundary

The fix enforces a hard separation between user-visible turn data and backend-only prompt context.

Flutter remains a plain chat client. It sends and receives only user-visible data: typed user input, normal user-selected attachments, model route, visible assistant stream events, and persisted visible chat history. Flutter does not receive workflow IDs, workflow names, prompt contents, active skill state, hidden context IDs, or hidden context state.

Go owns all hidden prompt handling. For WebUI chat turns, hidden AutoByTaste/system/workflow prompt material is resolved inside the runtime submit path after the WebUI request boundary and immediately before the provider/model call. That hidden context is passed only to provider-facing prompt assembly. It is not copied into `req.Input`, normal attachments, chat messages, NDJSON stream events, or Flutter DTOs.

Serialization boundaries must be explicit:

- WebUI request DTOs contain only visible client-provided fields.
- Runtime-internal structures may include hidden context.
- WebUI stream and history DTOs are sanitized and cannot carry hidden prompt text.
- Persistence may include safe audit metadata but not hidden prompt body text.

## Components

### Hidden Context Resolver

The hidden context resolver runs inside Go runtime submit handling after the WebUI request has been accepted. It determines whether AutoByTaste, system, or workflow context applies to the current turn.

It returns two distinct products:

1. Provider-only hidden prompt content.
2. Safe audit metadata.

The hidden prompt content is consumed only by provider prompt assembly. Safe audit metadata may be persisted backend-side, but normal Flutter/WebUI hydration should not expose it.

### Prompt Assembly and Provider Invocation

Prompt assembly combines visible user input, visible user attachments, ordinary conversation history, and hidden context immediately before provider invocation.

Hidden context exists only in this provider-facing assembly step. It is never converted into a user message, assistant message, chat attachment, Flutter attachment, or NDJSON stream event.

### Sanitized Persistence and Hydration

Chat history stores visible messages and safe audit metadata only. Hydration endpoints reconstruct only visible conversation state for Flutter. Backend-only audit metadata is either omitted from normal WebUI hydration or stored in records not reachable through regular Flutter chat APIs.

The intended data flow is:

```text
Flutter visible request
  -> Go WebUI DTO
  -> runtime submit
  -> hidden context resolver
  -> provider prompt assembly
  -> provider call
  -> sanitized stream events
  -> sanitized visible history
```

No hidden prompt content travels backward toward Flutter.

## Error Handling and Leak Prevention

The backend fails closed whenever hidden context might cross into a visible channel.

Rules:

- If hidden context resolution fails and the workflow is optional, the turn may continue without hidden context and record safe audit metadata that context was skipped.
- If hidden context resolution fails and the workflow is required, the backend returns a sanitized error.
- Error messages never include hidden prompt contents, prompt snippets, raw assembled prompts, or internal system instruction text.
- NDJSON stream events carry only visible assistant/tool/user-facing payloads.
- Chat history records reject or strip fields that look like backend-only prompt context.
- Flutter diagnostics and performance traces avoid logging request or response bodies that may contain hidden content.
- Go debug logging records only safe identifiers, hashes, counts, source names, source types, and statuses. It does not log prompt bodies.

The main invariant is:

> Hidden prompt text may flow only toward provider invocation, never toward stream events, persisted visible history, Flutter DTOs, diagnostics, hydration responses, error responses, or normal logs.

## Testing Strategy

Acceptance tests should use a sentinel hidden prompt string such as:

```text
HIDDEN_WORKFLOW_SENTINEL_DO_NOT_LEAK
```

Backend tests must prove:

- `/api/turn` accepts only visible input and visible attachments from Flutter.
- Hidden workflow/system prompt context is injected only after the WebUI request boundary.
- The provider-facing assembled prompt can include the sentinel.
- NDJSON stream events do not include the sentinel.
- Persisted chat/history data does not include the sentinel.
- Hydration responses do not include the sentinel.
- Safe audit metadata can record a workflow/context source without storing the sentinel or prompt text.
- Sanitized errors do not include the sentinel.

Flutter tests must prove:

- Runtime chat history models cannot display hidden prompt text.
- Conversation components do not render hidden prompt text from normal visible history.
- Performance diagnostics or request/response logging do not capture hidden prompt content.
- No Flutter API/model field is added for active workflow, skill, or system-prompt state.

## Acceptance Criteria

- Hidden workflow prompt text is backend-only and provider-directed.
- Flutter has no knowledge of workflow, skill, or system-prompt state.
- Backend-side safe audit metadata exists for hidden context application.
- User-visible stream, history, hydration, error, and diagnostic paths are covered by leak-prevention tests.
- Existing chat streaming and hydration behavior remains unchanged for visible content.

## Spec Self-Review

- Placeholder scan: no placeholders, TODOs, or incomplete sections remain.
- Internal consistency: architecture, components, data flow, error handling, and tests all enforce backend-only hidden context.
- Scope check: this is focused enough for one implementation plan; it covers WebUI/runtime prompt leakage and does not expand into unrelated UI or provider refactors.
- Ambiguity check: hidden prompt text persistence is explicitly disallowed; only safe audit metadata may persist backend-side.
