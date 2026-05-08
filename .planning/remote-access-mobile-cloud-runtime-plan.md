# Remote Access Mobile App with Cloud Runtime Plan

Last updated: 2026-05-07

## 1. Product Goal

Build a mobile-first TasteCode experience where users can open the TasteCode app from a phone or tablet, connect to a secure TasteCode-managed cloud runtime, and run AI coding sessions against their projects without needing a local laptop, terminal, tunnel, or cloud infrastructure account.

The mobile app should feel like a native remote development companion:

- Chat with the TasteCode runtime.
- Browse project files and diffs.
- Review tool calls, terminal output, tests, deployments, and agent progress.
- Approve sensitive actions from mobile.
- Keep long-running cloud sessions alive while the app is backgrounded.
- Publish apps through TasteCode-managed infrastructure, hiding provider details such as Railway from non-technical users.

## 2. Current Codebase Fit

The repository already has several pieces that should be reused instead of introducing a separate execution path:

| Existing Area | Reuse Strategy |
| --- | --- |
| `go/internal/runtime` | Keep as the canonical conversation, tool, permission, automation, agent, and session engine. |
| `go/internal/webui` | Treat as the local HTTP API shape to evolve into a cloud/mobile API contract. |
| `clients/flutter/tastecode_ui` | Extend the Flutter shell into a mobile client that can connect to local or cloud runtimes. |
| `go/internal/runtime/remote.go` | Reuse and expand remote session/proxy concepts for authenticated cloud runtime sessions. |
| `go/internal/remote` | Use as the bridge for external triggers into runtime/session state. |
| `go/internal/railway` and `go/docs/railway-option-b.md` | Use TasteCode-managed deployment as the default publish path from cloud sessions. |
| `.tastecode/sessions` and session store | Preserve transcript continuity across local, web, and mobile clients. |
| Runtime task/team/cron tools | Surface long-running background work in the mobile UI. |

Primary architectural principle: **mobile is a client, cloud runtime is a hosted execution environment, and the Go runtime remains the source of truth.**

## 3. Target User Experience

### 3.1 First Run

1. User installs the TasteCode mobile app.
2. User signs in with TasteCode account.
3. App shows available workspaces/projects:
   - recently opened cloud workspaces,
   - GitHub-imported repositories,
   - local desktop-linked workspaces if available later,
   - demo/sample projects.
4. User taps a project.
5. TasteCode creates or resumes a cloud runtime.
6. User lands in a chat/workspace screen with runtime status visible.

### 3.2 Daily Use

1. User asks TasteCode to implement, debug, explain, or deploy something.
2. Cloud runtime executes tools in a sandboxed workspace.
3. App streams assistant text, tool previews, command output, file diffs, todos, and background task updates.
4. If the runtime needs permission, mobile app shows a concise approval sheet.
5. User can review changed files and accept, revert, or request follow-up changes.
6. User can publish the app and receive a live URL.

### 3.3 Long-Running Work

1. User starts an autonomous or agent/team task.
2. App can be closed or backgrounded.
3. Cloud runtime continues work subject to budget, timeout, and policy.
4. Push notifications report milestones:
   - permission needed,
   - task complete,
   - deployment live,
   - error requires attention.
5. Opening the notification returns to the exact session/task state.

## 4. MVP Scope

### In Scope

- Mobile Flutter app connects to a TasteCode cloud runtime URL.
- Account authentication and runtime session token handling.
- Project list with create/import/resume basics.
- Chat streaming against cloud runtime.
- Runtime status display: connected, starting, busy, waiting for approval, failed, stopped.
- File tree read-only browsing.
- Diff review for changed files.
- Permission approval flow for tool calls.
- Terminal/tool output rendering.
- Session persistence and resume.
- TasteCode-managed deploy/publish flow returning a live URL.
- Push notification hooks for permission requests and completion.

### Out of Scope for MVP

- Full mobile code editor parity with desktop IDEs.
- Arbitrary BYO cloud runtime providers.
- User-managed Railway setup as the default flow.
- Offline execution.
- Complex multiplayer collaboration.
- Full local-device shell execution from mobile.

## 5. Reference Architecture

```text
┌──────────────────────────────┐
│ Flutter Mobile App            │
│ - Auth                        │
│ - Chat                        │
│ - Files/Diffs                 │
│ - Approvals                   │
│ - Push notifications          │
└───────────────┬──────────────┘
                │ HTTPS/WSS
┌───────────────▼──────────────┐
│ TasteCode Cloud API Gateway   │
│ - Account auth                │
│ - Runtime routing             │
│ - Session tokens              │
│ - Rate/budget controls        │
│ - Push event fanout           │
└───────────────┬──────────────┘
                │ internal authenticated RPC
┌───────────────▼──────────────┐
│ Cloud Runtime Orchestrator    │
│ - Start/resume runtime        │
│ - Workspace mount/clone       │
│ - Secrets injection           │
│ - Sandbox policy              │
│ - Idle shutdown               │
└───────────────┬──────────────┘
                │ local loopback / container network
┌───────────────▼──────────────┐
│ TasteCode Go Runtime          │
│ - ConversationRuntime         │
│ - Tools/permissions           │
│ - Sessions                    │
│ - Agents/tasks/automation     │
│ - WebUI-compatible API        │
└───────────────┬──────────────┘
                │
┌───────────────▼──────────────┐
│ Workspace + Deployment Layer  │
│ - Git checkout                │
│ - File system sandbox         │
│ - Package managers/tests      │
│ - TasteCode-managed Railway   │
└──────────────────────────────┘
```

## 6. Runtime Model

### 6.1 Runtime Types

Support two runtime connection modes behind one mobile API:

1. **Local runtime**
   - Existing developer mode.
   - Flutter app connects to `internal/webui` on localhost or LAN.
   - Useful for desktop companion workflows.

2. **Cloud runtime**
   - Default mobile production mode.
   - TasteCode starts an isolated runtime per user/project/session.
   - Runtime can be container, VM, or managed worker.
   - Workspace and sessions persist outside the ephemeral compute lifecycle.

### 6.2 Cloud Runtime Lifecycle

Runtime states:

| State | Meaning |
| --- | --- |
| `provisioning` | Runtime is being allocated and workspace is being prepared. |
| `starting` | TasteCode binary and runtime services are booting. |
| `ready` | Runtime can accept chat turns. |
| `busy` | A turn, task, deployment, or agent lane is running. |
| `waiting_for_approval` | Runtime is paused on a permission or trust gate. |
| `idle` | Runtime is connected but not active. |
| `suspending` | Runtime is saving state before shutdown. |
| `stopped` | Runtime compute is stopped but state is resumable. |
| `failed` | Runtime failed and needs recovery or user-visible error handling. |

Lifecycle rules:

- Persist sessions, workspace metadata, task registry, and deployment metadata before suspend.
- Stop idle runtimes after a configurable timeout.
- Keep background tasks alive only when policy allows.
- Resume by restoring workspace checkout, `.tastecode` state, session transcript, and runtime config.
- Expose deterministic recovery after crashes: last known turn, pending tools, failed command, and next recommended action.

## 7. API Plan

Evolve the existing Web UI API into a cloud-safe contract rather than creating a second mobile-only API.

### 7.1 Mobile Gateway Endpoints

Candidate cloud-facing endpoints:

| Endpoint | Purpose |
| --- | --- |
| `GET /api/mobile/projects` | List user projects and runtime summaries. |
| `POST /api/mobile/projects` | Create/import a project. |
| `POST /api/mobile/runtimes` | Start or resume a runtime for a project. |
| `GET /api/mobile/runtimes/{id}` | Runtime status and connection info. |
| `POST /api/mobile/runtimes/{id}/stop` | Stop/suspend runtime. |
| `GET /api/mobile/sessions` | List sessions for a project/runtime. |
| `POST /api/mobile/sessions/{id}/turns` | Submit a user turn. |
| `GET /api/mobile/sessions/{id}/events` | SSE stream for chat/runtime events. |
| `WS /api/mobile/sessions/{id}/stream` | Optional WebSocket event stream. |
| `GET /api/mobile/files/tree` | Browse workspace files. |
| `GET /api/mobile/files/content` | Read file content. |
| `GET /api/mobile/diffs` | List current diffs. |
| `POST /api/mobile/approvals/{id}` | Approve/deny a pending tool or trust request. |
| `GET /api/mobile/tasks` | List task/team/automation status. |
| `POST /api/mobile/deployments` | Publish through TasteCode-managed deployment. |

### 7.2 Event Stream

Normalize all mobile UI updates into typed events:

- `assistant_text_delta`
- `assistant_message_complete`
- `tool_call_started`
- `tool_call_output`
- `tool_call_completed`
- `tool_call_failed`
- `permission_requested`
- `permission_resolved`
- `file_changed`
- `diff_updated`
- `todo_updated`
- `task_status_updated`
- `runtime_status_updated`
- `deployment_status_updated`
- `session_compacted`
- `error`

The Flutter app should consume the same event types for local and cloud runtimes where possible.

## 8. Mobile App Plan

### 8.1 Screens

MVP screens:

1. **Sign In**
   - TasteCode auth.
   - Token refresh.
   - Device registration for push notifications.

2. **Projects**
   - Project cards with runtime status.
   - Create/import project.
   - Resume recent session.

3. **Runtime Lobby / Status**
   - Starting/provisioning progress.
   - Logs for startup failures.
   - Retry/stop controls.

4. **Chat Workspace**
   - Streaming chat.
   - Tool call cards.
   - Permission banners.
   - Active task/deploy status.
   - Attachment support where safe.

5. **Files**
   - File tree.
   - Read-only file viewer.
   - Changed files filter.

6. **Diff Review**
   - Unified or split diff.
   - Accept/revert/request changes actions.

7. **Approvals**
   - Permission request details.
   - Risk summary.
   - Allow once / deny / adjust settings.

8. **Deployments**
   - Publish status.
   - Live URL.
   - Logs.
   - Custom domain entry later.

### 8.2 Mobile-Specific UX Requirements

- Tool cards must be compact and expandable.
- Permission requests must clearly explain impact in mobile-friendly language.
- Long outputs should be summarized with expand/copy options.
- File browsing should be optimized for quick review, not full editing.
- Push notifications should deep-link to project/session/request.
- App must handle reconnects without duplicating user turns.
- Background/foreground transitions must resubscribe to session events and reconcile state.

## 9. Security and Isolation

### 9.1 Authentication

- Use TasteCode account tokens for app/API access.
- Issue short-lived runtime session tokens scoped to:
  - user,
  - project,
  - runtime,
  - session,
  - allowed API operations.
- Store mobile tokens in platform secure storage.
- Rotate/refresh tokens automatically.

### 9.2 Runtime Isolation

- One isolated workspace per project/runtime.
- Filesystem sandbox defaults to workspace-only writes.
- Explicit allowed mounts only for managed secrets or caches.
- Network policy should be configurable by plan/project.
- Secrets injected as environment variables or mounted files, never returned to mobile clients.
- Tool approvals required for destructive or sensitive actions.

### 9.3 Permission Model

Mobile should expose simplified policy labels backed by the existing runtime permission engine:

| Mobile Label | Runtime Meaning |
| --- | --- |
| Review every action | Strict approvals/read-only leaning. |
| Allow safe workspace edits | Workspace-write with approvals for commands/network/secrets. |
| Autonomous mode | Broader permissions for a bounded task with budget/time limits. |

Every approval event should include:

- action summary,
- exact command/tool name,
- affected paths/domains when known,
- risk level,
- whether credentials/secrets may be involved,
- timeout/default behavior.

## 10. Cloud Runtime Infrastructure

### 10.1 Runtime Packaging

Package TasteCode cloud runtime as a deployable worker image containing:

- `tastecode` Go binary,
- required shells and package managers,
- Git,
- language toolchains as configured by runtime image,
- sandbox support,
- health endpoint,
- WebUI/mobile-compatible API server mode,
- log/telemetry exporter.

### 10.2 Orchestration Responsibilities

The cloud orchestrator must:

- allocate runtime compute,
- clone or restore workspace,
- mount persistent storage,
- inject config and secrets,
- start the TasteCode runtime API,
- health check startup,
- route app traffic to the correct runtime,
- collect logs/metrics,
- suspend idle sessions,
- recover failed sessions.

### 10.3 Persistence

Persist outside runtime compute:

- project metadata,
- Git remote and branch state,
- workspace snapshots or durable volume,
- `.tastecode/sessions`,
- task/team/cron registry state,
- deployment records,
- mobile notification subscriptions,
- audit logs for approvals and dangerous tools.

## 11. Deployment / Publish Flow

Default publish flow should follow `go/docs/railway-option-b.md`:

1. User taps **Publish** from mobile.
2. Runtime prepares build/deploy artifact.
3. TasteCode uses managed infrastructure credentials, not user Railway credentials.
4. Deployment tool creates or updates the hosting service.
5. Mobile app shows deployment progress.
6. User receives a live URL.
7. Later phases add custom domains and optional BYO Railway OAuth for advanced users.

MVP mobile copy should say:

- "Publishing your app..."
- "Your app is live"
- "View logs"
- "Connect a custom domain" only after core publish is stable.

It should not expose Railway as a required setup step for default users.

## 12. Implementation Phases

### Phase 1 — API Contract and Runtime Mode

Deliverables:

- Define mobile/cloud API schemas and event types.
- Add or document runtime server mode suitable for cloud connection.
- Map existing `internal/webui` endpoints to mobile requirements.
- Add runtime status endpoint with lifecycle states.
- Add session-token model extending remote session concepts.

Acceptance criteria:

- A mobile client can discover runtime status and submit a basic chat turn to a local/cloud-like runtime.
- Event stream includes text, tool, error, and status events.
- Runtime connection is authenticated in cloud mode.

### Phase 2 — Cloud Runtime Prototype

Deliverables:

- Containerized TasteCode runtime image.
- Simple orchestrator path to start/stop/resume one runtime per project.
- Persistent session/workspace storage strategy.
- Health checks and startup logs.
- Gateway route from authenticated mobile API to runtime.

Acceptance criteria:

- A test user can start a runtime for a sample repo, run a turn, stop it, and resume the session.
- Workspace changes and session transcript survive runtime restart.
- Failed startup returns actionable mobile-visible errors.

### Phase 3 — Flutter Mobile MVP

Deliverables:

- Sign-in and token storage.
- Project list.
- Runtime start/resume screen.
- Chat screen with streaming responses.
- Tool cards and terminal output cards.
- Read-only file tree and file viewer.
- Reconnect handling.

Acceptance criteria:

- App can connect to cloud runtime and complete an AI coding turn.
- App survives background/foreground transitions without losing stream state.
- User can inspect generated file changes from mobile.

### Phase 4 — Approvals, Diffs, and Background Tasks

Deliverables:

- Permission request API and mobile approval sheet.
- Diff listing and review screen.
- Task/team/automation status UI.
- Push notification registration and event triggers.

Acceptance criteria:

- Dangerous tools pause until mobile approval.
- User can approve or deny from push/deep link.
- Long-running tasks continue after app backgrounding and report completion.

### Phase 5 — Managed Publish

Deliverables:

- Mobile publish button.
- Deployment status events.
- TasteCode-managed Railway deployment integration.
- Live URL display.
- Basic deployment logs.

Acceptance criteria:

- User can publish a supported app from mobile without creating a Railway account.
- Mobile receives deployment progress and final URL.
- Deployment errors include clear next steps.

### Phase 6 — Hardening and Scale

Deliverables:

- Runtime quotas, budgets, and idle shutdown.
- Audit logs for approvals and sensitive actions.
- Better crash recovery.
- Observability dashboards.
- Workspace snapshotting/backups.
- Load testing.
- App Store/TestFlight readiness.

Acceptance criteria:

- Runtime cost is bounded by quota and idle policy.
- Security review passes for auth, secrets, sandboxing, and API routing.
- Cloud runtime handles expected concurrent sessions with stable reconnect behavior.

## 13. Data Models

### Project

```json
{
  "id": "proj_123",
  "name": "My App",
  "gitRemote": "https://github.com/acme/my-app.git",
  "defaultBranch": "main",
  "lastRuntimeId": "rt_123",
  "updatedAt": "2026-05-07T00:00:00Z"
}
```

### Runtime

```json
{
  "id": "rt_123",
  "projectId": "proj_123",
  "state": "ready",
  "mode": "cloud",
  "workspaceRoot": "/workspace",
  "sessionId": "sess_123",
  "startedAt": "2026-05-07T00:00:00Z",
  "lastActiveAt": "2026-05-07T00:10:00Z"
}
```

### Approval Request

```json
{
  "id": "approval_123",
  "runtimeId": "rt_123",
  "sessionId": "sess_123",
  "toolName": "bash",
  "summary": "Run npm test in the workspace",
  "riskLevel": "medium",
  "affectedPaths": ["/workspace"],
  "commandPreview": "npm test",
  "expiresAt": "2026-05-07T00:05:00Z"
}
```

### Deployment

```json
{
  "id": "dep_123",
  "projectId": "proj_123",
  "status": "live",
  "providerMode": "tastecode_managed",
  "url": "https://example.up.railway.app",
  "createdAt": "2026-05-07T00:00:00Z"
}
```

## 14. Key Engineering Decisions to Make

1. **Runtime hosting substrate**
   - Container service, VM pool, Kubernetes, or provider-managed jobs.

2. **Workspace persistence model**
   - Durable volumes vs. snapshot/restore vs. Git-first with cached build artifacts.

3. **Streaming transport**
   - SSE for simplicity, WebSocket for bidirectional low-latency control, or both.

4. **Mobile authentication provider**
   - Existing TasteCode auth, OAuth provider, or custom account service.

5. **Approval policy defaults**
   - How autonomous can the cloud runtime be for new users?

6. **Cloud cost controls**
   - Idle timeout, max concurrent runtimes, token budgets, command timeouts, deployment quotas.

7. **Secrets strategy**
   - Project-level secrets store, per-runtime injection, redaction in logs/events.

8. **Git writeback model**
   - Commit/push from runtime, branch/PR creation, or patch export first.

## 15. Risks and Mitigations

| Risk | Mitigation |
| --- | --- |
| Cloud runtime can run expensive or dangerous commands. | Strong sandbox defaults, quotas, approvals, command timeouts, audit logs. |
| Mobile app loses connection during a turn. | Durable event log, resumable stream cursor, idempotent turn IDs. |
| Secrets leak through tool output. | Redaction filters, no secret echoing, restricted mobile event payloads. |
| Runtime startup is slow. | Warm pools, prebuilt images, cached workspaces, clear progress UI. |
| Cost grows unexpectedly. | Idle shutdown, per-user quotas, budget alerts, task caps. |
| Existing Web UI API is too local-centric. | Add a gateway adapter and cloud-safe API layer while preserving runtime contracts. |
| File editing on mobile becomes too complex. | MVP focuses on review, chat, and approval; defer full editor features. |
| Provider details confuse users. | Hide Railway/provider internals behind TasteCode-managed publish UX. |

## 16. Success Metrics

MVP success should be measured by:

- Time from app open to ready runtime.
- Chat turn completion rate from mobile.
- Runtime resume success rate.
- Permission request response time.
- Deployment success rate.
- Average cloud cost per active user/session.
- Crash-free mobile sessions.
- Number of coding tasks completed without desktop intervention.

## 17. Immediate Next Steps

1. Inventory current `internal/webui` endpoints and Flutter API models.
2. Draft formal OpenAPI/JSON schema for mobile runtime events.
3. Add a `cloud` runtime mode flag/config section to `RuntimeConfig` if missing.
4. Prototype authenticated runtime status + chat turn against local Web UI server.
5. Design runtime session token structure based on `RemoteSessionContext`.
6. Containerize the Go runtime with a sample workspace.
7. Add a Flutter project/runtime picker behind a feature flag.
8. Validate managed publish flow using the existing Railway plan and tool.
