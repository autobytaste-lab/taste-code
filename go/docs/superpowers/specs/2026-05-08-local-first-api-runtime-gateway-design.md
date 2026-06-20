# Local-First API Runtime Gateway Design

## Summary

TasteCode should add a local-first API runtime gateway that turns a local PC into a secure LAN-accessible platform node. Version 1 is single-owner and local-first, but it should use clear boundaries for future multi-user, hybrid, and cloud scaling. The gateway should live alongside the existing Web API rather than replacing it immediately.

The gateway provides platform-shaped APIs for sessions, projects, files, tools, agents, teams, paired devices, audit logs, and status. It prioritizes secure LAN access, macOS-first project isolation, fast local file/tool operations, and a worker model that can later map to cloud workers or a hybrid broker.

## Goals

- Provide a secure LAN-default local PC server for TasteCode runtime access.
- Require device pairing before privileged API use.
- Persist one local owner user and paired device credentials.
- Give paired devices full local-owner access in v1, with clear visibility, revocation, and auditability.
- Add a new gateway package/server boundary alongside the existing Web API.
- Expose a platform-shaped REST API with SSE runtime streaming first.
- Support one warm runtime worker per active project/workspace.
- Optimize v1 performance for low-latency local file and tool operations.
- Use macOS-first OS-level sandboxing where available, with adapter interfaces for future operating systems.
- Use cloud-ready repository interfaces backed by SQLite locally.
- Record security events and all gateway-mediated file/tool operations with short retention.
- Prepare for a future hybrid model where cloud brokers access/sync/coordination while the local PC remains the primary runtime.

## Non-goals

- Full multi-user organizations in v1.
- Public internet exposure by default.
- Production cloud deployment in v1.
- Billing, quotas, or organization administration.
- Perfect hostile-tenant isolation on a local PC.
- Replacing the existing Web API immediately.
- Supporting every transport in v1; WebSocket and gRPC can come later.

## Existing context

TasteCode already has an interactive runtime, session persistence, built-in tools, permission enforcement, TUI, Web API, and Flutter client integration. The current Web API lives under `internal/webui`, while conversation and tool execution behavior lives primarily under `internal/runtime`, `internal/session`, and `internal/tools`.

The new gateway should reuse existing runtime/session/tool capabilities where practical, but it should not turn `internal/webui` into the long-term platform gateway. A separate gateway boundary keeps security, pairing, workers, audit, and future hybrid/cloud concerns focused and easier to evolve.

## Architecture

Add a new local-first gateway layer, likely under `internal/gateway`, with a server entry path that can be wired from `cmd/tastecode` later. The gateway is a platform boundary that coordinates HTTP APIs, auth, project workers, repositories, audit logging, and future cloud/hybrid interfaces.

Main units:

- **Gateway HTTP layer**: REST APIs for sessions, projects, files, tools, agents, teams, devices, audit logs, and health/status. Runtime streams use Server-Sent Events first.
- **Pairing/auth service**: bootstraps one local owner user, starts device pairing, exchanges pairing codes for credentials, validates paired-device credentials, and supports revocation.
- **Project worker manager**: maintains one isolated runtime worker per active project/workspace.
- **macOS sandbox adapter**: applies per-project sandbox controls where available. The adapter should have a cross-platform interface so Linux and Windows implementations can be added later.
- **Repository layer**: cloud-ready interfaces backed by SQLite locally, with future Postgres/cloud implementations possible.
- **Audit service**: records security events and all gateway-mediated file/tool operations with short retention and redaction.
- **Hybrid/cloud boundary**: separates gateway, worker manager, repositories, transport, and future broker/scheduler interfaces so the local node can later participate in a cloud-coordinated system.

V1 is single local owner, LAN by default, device-pairing required, and full owner access for paired devices.

## API surface

The gateway should expose a platform-shaped REST API from the start, but only the single-owner local paths need to be production-ready in v1.

Core API groups:

### Health and status

- Server status, version, runtime mode, and feature flags.
- Bind address and LAN accessibility status.
- Storage health.
- Worker manager status.
- Sandbox availability/degraded status.

### Owner and device auth

- Local owner bootstrap or verification.
- Start pairing flow.
- Confirm pairing code or QR exchange.
- List paired devices.
- Revoke paired devices.
- Inspect current device credential/session status.

### Projects and workspaces

- Register or open a project workspace.
- List active and recent projects.
- Inspect project trust, sandbox, path boundary, and worker state.
- Close or stop a project worker.

### Sessions and runtime

- Create, list, and get conversation sessions scoped to a project.
- Send a prompt to a session.
- Stream runtime response/events over SSE.
- Inspect runtime status, including active AutoByTaste gate state when present.

### Files and tools

- List and read files within the project boundary.
- Request tool execution through the project worker.
- Return normalized tool results.
- Emit audit events for all file/tool operations.

### Agents and teams

- Provide platform endpoints for future agents and teams.
- Reuse existing registry/runtime behavior where practical.
- Allow the implementation plan to keep advanced operations read-only or explicitly not implemented if needed for v1 scope.

### Audit

- Query recent security, runtime lifecycle, file, and tool operation events.
- Expose retention and rotation status.
- Support later owner-configurable retention settings.

## Data model

V1 should define these gateway-level models:

- `LocalUser`: one persisted local owner.
- `PairedDevice`: device id, label, credential hash, created time, last seen time, and revoked time.
- `Project`: workspace path, display name, trusted status, sandbox profile, and active worker id.
- `GatewaySession`: gateway metadata linking a project to existing TasteCode session ids.
- `WorkerRecord`: worker id, project id, state, process metadata when applicable, resource status, started time, and last-used time.
- `AuditEvent`: timestamp, actor/device, project/session, event type, target, result, request id, and redacted details.

Services should depend on repository interfaces rather than raw database access. SQLite is the first backing store, but model and repository boundaries should not assume SQLite-specific behavior in service code.

## Security and isolation

V1 is high-trust LAN, not unauthenticated LAN. The server may bind to LAN by default, but every privileged API requires a paired-device credential.

On first launch, the gateway creates or verifies one persisted local owner. Pairing should require an intentional local action or a visible pairing code/QR shown by the host. The client exchanges that code for a long-lived device credential. The server stores only credential hashes. Devices can be revoked.

Because paired devices receive full owner access, trust must be visible:

- Show server bind address and LAN exposure status.
- Show active paired devices and recent activity.
- Support immediate device revocation.
- Audit all sensitive actions.
- Avoid silent public internet exposure.
- Warn if configuration binds beyond local/LAN-oriented addresses.

Isolation is layered:

1. **Auth boundary**: every request maps to a paired device and local owner actor.
2. **Project boundary**: file, tool, and session operations require a project/workspace id.
3. **Path boundary**: file operations are constrained to the registered project root unless explicitly elevated by a future feature.
4. **Worker boundary**: one runtime worker runs per active project/workspace.
5. **macOS sandbox boundary**: where available, workers run with a per-project sandbox profile limiting filesystem and process access.
6. **Audit boundary**: every sensitive action produces an audit event.

The v1 target is strong local-owner safety and project separation, not complete hostile-tenant isolation.

## Performance and worker lifecycle

V1 performance should prioritize fast local file and tool operations. The gateway should avoid heavy startup for every request by maintaining one warm runtime worker per active project/workspace.

Worker lifecycle:

- Opening or first using a project starts or reuses that project's worker.
- Session, file, and tool requests route to the project's worker.
- Workers stay warm to keep repeated local operations low-latency.
- Shutdown is memory-pressure aware: idle workers remain alive when resources are healthy, but the manager may stop least-recently-used idle workers when system memory pressure rises.
- A configurable max idle age can act as a fallback safety valve.
- Worker status is observable through gateway status APIs.

Latency design:

- REST handles control operations.
- SSE handles runtime response/event streaming first.
- Gateway auth and routing remain lightweight.
- Project metadata and worker handles are cached safely.
- Long-running tool execution must not block unrelated gateway requests.
- Runtime output and tool progress should stream where possible.
- Metrics should capture auth latency, routing latency, worker startup time, tool execution time, file operation time, and time to first runtime event.

Scalability readiness comes from an explicit worker manager interface and persisted worker records. Future implementations should be able to replace local workers with separate processes, containers, or remote workers without rewriting gateway handlers.

## Persistence

Use cloud-ready repository interfaces backed by SQLite locally. Suggested repositories:

- `UserRepository`
- `DeviceRepository`
- `ProjectRepository`
- `SessionRepository`
- `WorkerRepository`
- `AuditRepository`

The first implementation may use the existing local runtime database or a gateway-specific SQLite database. The implementation plan should choose the least disruptive path. In either case, service code should use repositories, not direct SQL.

## Audit and retention

Audit logging is part of the security model. V1 should record:

- Pairing started, completed, failed, and expired.
- Device credential use.
- Auth failures.
- Device revocation.
- Project opened and closed.
- Worker started, stopped, restarted, or degraded.
- Session created and used.
- File list/read/write operations through the gateway.
- Tool execution requests and results, with sensitive details redacted.

Default retention should be short: 7 to 14 days with size-based rotation. The gateway should avoid indefinite accumulation of sensitive local activity. Later versions can expose owner-configurable retention and export controls.

## Hybrid and cloud migration path

V1 should not implement cloud deployment, but it should keep boundaries clean for a future hybrid model. In that model, the local PC can remain the primary runtime while cloud services broker access, sync identity/device metadata, coordinate worker scheduling, or provide remote connectivity.

Keep these boundaries explicit:

- Gateway service boundary.
- Project worker manager boundary.
- Repository boundary.
- Transport boundary.
- Future broker/scheduler boundary.

The local PC should behave like a small platform node today and be able to become a cloud-coordinated hybrid node later.

## Error handling

Gateway errors should use structured responses with a stable code, message, request id, and safe details. Sensitive internals must not appear in client errors or raw audit details.

Important v1 error cases:

- **Unauthenticated request**: reject with pairing/auth requirement.
- **Expired or invalid pairing code**: reject and audit the failed attempt.
- **Revoked device**: reject and audit.
- **Unknown project/workspace**: require project registration/opening first.
- **Path escape attempt**: block, audit, and report the project boundary.
- **Worker unavailable**: restart if safe; otherwise return a retryable error.
- **Sandbox unavailable/degraded**: expose degraded status and continue only according to policy.
- **Tool execution denied or failed**: return a normalized tool result and audit the event.
- **Audit storage failure**: fail closed for sensitive operations if the audit event cannot be written.
- **Database unavailable/corrupt**: expose health failure and avoid starting privileged operations.

## Testing plan

Automated tests should cover:

- SQLite-backed repository behavior.
- Local owner bootstrap.
- Pairing success, failure, expiration, and revocation.
- Credential hashing and validation.
- LAN bind configuration and warnings.
- Project registration and path scoping.
- Path escape prevention.
- macOS sandbox adapter behavior where feasible, with mock adapter tests otherwise.
- Worker manager lifecycle, reuse, memory-pressure shutdown, and restart.
- REST handler auth and structured errors.
- SSE runtime event streaming.
- Audit creation, retention, and redaction.
- Existing runtime/session integration.
- Future-boundary interfaces through mocks.

Manual smoke tests should cover:

1. Start the local LAN gateway.
2. Pair a second device or browser.
3. Open/register a project.
4. Run a file operation through the gateway.
5. Run a tool operation through the project worker.
6. Confirm audit events are visible and redacted.
7. Revoke the paired device.
8. Confirm revoked access is denied.
9. Observe worker status and shutdown behavior under idle or memory-pressure conditions.

## Open implementation decisions

These decisions should be finalized during implementation planning:

- Whether the first SQLite implementation reuses the existing runtime database or creates a gateway-specific database.
- Exact command/server entry point for starting the gateway.
- Exact macOS sandbox mechanism and fallback behavior.
- Initial endpoint names and response schemas.
- Initial memory-pressure signal source and thresholds.
