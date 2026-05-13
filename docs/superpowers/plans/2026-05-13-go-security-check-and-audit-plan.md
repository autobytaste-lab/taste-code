# Go Security Check and Audit Plan

Date: 2026-05-13

## Goal

Audit the Go codebase for security issues around command execution, path handling, permission enforcement, auth/session handling, HTTP servers, audit logging, persistence, configuration validation, dependencies, and secret exposure.

## Scope

Primary Go areas to audit:

```text
go/cmd/tastecode/main.go
go/internal/runtime/
go/internal/session/
go/internal/webui/
go/internal/gateway/
go/internal/config/
go/internal/policy/
go/internal/acpx/
go/internal/mcp/
go/internal/plugin/
go/internal/pluginmcp/
go/internal/api/
```

Highest-risk files and packages:

```text
go/internal/runtime/permissions.go
go/internal/runtime/permission_enforcer.go
go/internal/runtime/plugin_tools.go
go/internal/gateway/audit.go
go/internal/gateway/auth.go
go/internal/gateway/server.go
go/internal/gateway/runtime_bridge.go
go/internal/webui/server.go
go/internal/session/session.go
go/internal/session/persist/
go/internal/config/types.go
go/internal/config/validate.go
go/internal/acpx/runner.go
go/cmd/tastecode/main.go
```

## Detailed Execution Plan

### Audit Workstream Summary

| Workstream | Priority | Primary Risk | Main Files | Output |
| --- | --- | --- | --- | --- |
| Runtime permissions and tool execution | P0 | Command execution, sandbox bypass, workspace escape | `go/internal/runtime/`, `go/internal/acpx/runner.go` | Findings, tests, permission hardening PRs |
| Gateway and web server security | P0 | Auth bypass, CORS exposure, unsafe request handling | `go/internal/gateway/`, `go/internal/webui/`, `go/cmd/tastecode/main.go` | Endpoint matrix, auth coverage report, fixes |
| Session and persistence safety | P0 | Path traversal, cross-workspace reads, secret persistence | `go/internal/session/`, `go/internal/session/persist/`, `go/internal/runtime/conversation.go` | Persistence threat model, regression tests |
| Config and policy validation | P1 | Unsafe defaults, dangerous feature enablement | `go/internal/config/`, `go/internal/policy/` | Validation checklist, tests |
| MCP/plugin/API integration boundaries | P1 | Secret forwarding, remote tool abuse, trust boundary confusion | `go/internal/mcp/`, `go/internal/plugin*`, `go/internal/api/` | Boundary notes, allow/deny tests |
| Dependencies and supply chain | P1 | Vulnerable module, unexpected replace, unsafe script | `go.mod`, `go.sum`, plugin scripts | Vulnerability report, upgrade plan |
| Audit logging and observability | P1 | Missing security events, sensitive audit payloads | `go/internal/gateway/audit.go`, monitor packages | Redaction checks, event coverage matrix |

### Evidence Directory

Use a dedicated artifact directory so every command and review output is reproducible:

```bash
mkdir -p /Users/dev/autobytaste/taste-code/.planning/security-audit/go-2026-05-13/{commands,reports,findings,notes}
```

Recommended artifact paths:

```text
.planning/security-audit/go-2026-05-13/commands/baseline.log
.planning/security-audit/go-2026-05-13/reports/gosec.json
.planning/security-audit/go-2026-05-13/reports/govulncheck.txt
.planning/security-audit/go-2026-05-13/reports/staticcheck.txt
.planning/security-audit/go-2026-05-13/reports/secret-scan.txt
.planning/security-audit/go-2026-05-13/findings/findings.md
.planning/security-audit/go-2026-05-13/notes/endpoint-matrix.md
.planning/security-audit/go-2026-05-13/notes/tool-permission-matrix.md
.planning/security-audit/go-2026-05-13/notes/path-boundary-review.md
```

### Step-by-Step Audit Sequence

#### Step 0 — Freeze Baseline Context

- [ ] Record current branch and commit.
- [ ] Record `git status --short`.
- [ ] Record Go version and module path.
- [ ] Record changed files in scope.
- [ ] Note whether audit is reviewing committed baseline, current worktree, or both.

Commands:

```bash
cd /Users/dev/autobytaste/taste-code
{
  echo '# Git context'
  git rev-parse --abbrev-ref HEAD
  git rev-parse HEAD
  git status --short
  echo '# Go version'
  cd go && go version && go env GOPATH GOMOD
} | tee .planning/security-audit/go-2026-05-13/commands/context.log
```

#### Step 1 — Build Asset Inventories

Create inventories before manual review. These inventories become the source of truth for what must be inspected.

- [ ] Command execution inventory.
- [ ] Filesystem read/write inventory.
- [ ] HTTP endpoint/server inventory.
- [ ] Auth/token/session inventory.
- [ ] Permission enforcement inventory.
- [ ] External network/API inventory.
- [ ] Config fields and unsafe-default inventory.

Commands:

```bash
cd /Users/dev/autobytaste/taste-code

rg -n 'exec\.Command|CommandContext|os/exec|syscall|StartProcess|bash -c|sh -c|zsh -c' go \
  | tee .planning/security-audit/go-2026-05-13/notes/command-execution-inventory.txt

rg -n 'os\.ReadFile|os\.WriteFile|os\.Open|os\.OpenFile|MkdirAll|RemoveAll|Rename|CreateTemp|MkdirTemp|filepath\.Join|filepath\.Clean|Abs\(|Rel\(' go \
  | tee .planning/security-audit/go-2026-05-13/notes/filesystem-inventory.txt

rg -n 'ListenAndServe|http\.Server|HandleFunc|ServeHTTP|mux\.|chi\.|CORS|Access-Control|ReadHeaderTimeout|MaxBytesReader|ParseMultipartForm|pprof' go \
  | tee .planning/security-audit/go-2026-05-13/notes/http-inventory.txt

rg -n -i 'token|secret|password|api[_-]?key|authorization|bearer|session|cookie|oauth|auth' go \
  | tee .planning/security-audit/go-2026-05-13/notes/auth-secret-inventory.txt

rg -n 'Permission|Enforce|AllowedTools|Dangerous|workspace-only|allow-list|filesystemMode|dangerouslyDisableSandbox|Sandbox' go/internal \
  | tee .planning/security-audit/go-2026-05-13/notes/permission-inventory.txt
```

#### Step 2 — Automated Checks with Captured Output

- [ ] Run `go test ./...`.
- [ ] Run `go vet ./...`.
- [ ] Run `go test -race ./...` or document packages that cannot race-test.
- [ ] Run `go mod verify`.
- [ ] Run `gosec ./...`.
- [ ] Run `govulncheck ./...`.
- [ ] Run `staticcheck ./...` if installed.
- [ ] Save all output to artifact directory.

Commands:

```bash
cd /Users/dev/autobytaste/taste-code/go

{
  echo '# go test ./...'
  go test ./...
  echo '# go vet ./...'
  go vet ./...
  echo '# go mod verify'
  go mod verify
} 2>&1 | tee /Users/dev/autobytaste/taste-code/.planning/security-audit/go-2026-05-13/commands/baseline.log

# Run separately because race can be slower and may need triage.
go test -race ./... 2>&1 | tee /Users/dev/autobytaste/taste-code/.planning/security-audit/go-2026-05-13/commands/race.log

# Optional tools.
gosec -fmt=json -out=/Users/dev/autobytaste/taste-code/.planning/security-audit/go-2026-05-13/reports/gosec.json ./...
govulncheck ./... 2>&1 | tee /Users/dev/autobytaste/taste-code/.planning/security-audit/go-2026-05-13/reports/govulncheck.txt
staticcheck ./... 2>&1 | tee /Users/dev/autobytaste/taste-code/.planning/security-audit/go-2026-05-13/reports/staticcheck.txt
```

#### Step 3 — Manual Review Passes

Perform these passes in order. For each reviewed file, add a short note with one of: `clean`, `finding`, `needs-test`, `needs-follow-up`.

1. Runtime command/tool execution pass.
2. Permission enforcement and policy pass.
3. Filesystem/path boundary pass.
4. Gateway/web auth and endpoint pass.
5. Session persistence pass.
6. Secret redaction and logging pass.
7. Config validation pass.
8. Dependencies/supply-chain pass.

For each pass, answer:

- What is the trust boundary?
- What input is attacker-controlled?
- What security check is expected?
- Where is the security check implemented?
- Is there a direct test proving the check?
- What happens on malformed input?
- What is logged or persisted?

#### Step 4 — Build Security Matrices

Create three small matrices to avoid missing coverage.

`tool-permission-matrix.md`:

```text
| Tool/Handler | Dangerous Capability | Permission Check | Filesystem Scope | Network Scope | Tests | Finding |
| --- | --- | --- | --- | --- | --- | --- |
```

`endpoint-matrix.md`:

```text
| Route/Handler | Method | Auth Required | Role Required | Body Limit | CORS | Tests | Finding |
| --- | --- | --- | --- | --- | --- | --- |
```

`path-boundary-review.md`:

```text
| Function | User Path Input | Resolver Used | Workspace Bound | Symlink Safe | Tests | Finding |
| --- | --- | --- | --- | --- | --- | --- |
```

#### Step 5 — Triage Findings

Every issue must be categorized before fixing.

| Severity | Fix SLA | Examples | Required Action |
| --- | --- | --- | --- |
| Critical | Immediate | unauthenticated RCE, arbitrary file read/write outside workspace, secret exfiltration | Fix before merge/release; add regression test |
| High | Same milestone | auth bypass, permission bypass for command execution, persistent token leak | Fix before release; add regression test |
| Medium | Planned hardening | weak CORS, missing body limit, incomplete audit coverage, path issue with limited impact | Fix or document accepted risk |
| Low | Backlog | noisy errors, defensive hardening, doc gaps | Track in backlog |

#### Step 6 — Fix and Regression Loop

For every Critical/High/Medium finding:

- [ ] Add or identify a failing regression test.
- [ ] Implement the smallest safe fix.
- [ ] Re-run targeted package tests.
- [ ] Re-run relevant security tool or grep inventory.
- [ ] Update finding status.
- [ ] Add any follow-up hardening to backlog.

Preferred test-first command pattern:

```bash
cd /Users/dev/autobytaste/taste-code/go

go test ./internal/session -run 'Traversal|Persist|Session'
go test ./internal/runtime -run 'Permission|Tool|Filesystem|Sandbox'
go test ./internal/gateway -run 'Auth|Audit|Server|Files|Runtime'
go test ./internal/webui -run 'Server|Session|Auth'
go test ./internal/config -run 'Validate|Config'
```

#### Step 7 — Final Report

Write final report to:

```text
docs/security/go-security-audit-2026-05-13.md
```

Report must include:

- scope and commit reviewed
- command outputs and artifact paths
- summary of findings by severity
- fixed findings
- accepted risks with rationale
- remaining gaps
- tests added
- dependency/vulnerability status
- recommended future hardening

### Concrete Regression Test Backlog

Add or verify tests for these scenarios:

#### Runtime / Permission Tests

- [ ] Dangerous shell command is denied in restricted permission mode.
- [ ] Allowed command still receives bounded cwd and sanitized args.
- [ ] Tool with `dangerouslyDisableSandbox` requires explicit opt-in.
- [ ] Plugin tool cannot bypass permission enforcer.
- [ ] Denied tool execution emits an audit/security event where applicable.
- [ ] Output from failed command redacts known secret patterns.

#### Filesystem / Path Tests

- [ ] `../` path is rejected for session store, file APIs, and todo store.
- [ ] Absolute path outside workspace is rejected.
- [ ] Symlink escaping workspace is rejected or documented as unsupported and mitigated.
- [ ] File writes use expected mode and parent directory mode.
- [ ] Corrupt JSON/session files produce safe recovery behavior.
- [ ] Concurrent persistence writes do not corrupt state.

#### Gateway / Web Tests

- [ ] Protected endpoint without auth returns unauthorized.
- [ ] Protected endpoint with invalid token returns unauthorized.
- [ ] Non-admin token cannot access admin/audit endpoints.
- [ ] Request body over limit is rejected.
- [ ] CORS response is absent or restricted for unexpected origin.
- [ ] pprof is unavailable unless explicitly enabled and protected.
- [ ] Error response does not include secrets or local absolute paths.

#### Session / Secret Tests

- [ ] Session IDs with slash, backslash, dot-dot, null-like characters, or unicode separators are rejected.
- [ ] Persisted messages redact API-key-like values if they can contain secrets.
- [ ] Exported session data excludes private tokens.
- [ ] Cross-workspace session lookup fails.

#### Config / Policy Tests

- [ ] Invalid permission mode is rejected or safely defaulted.
- [ ] Dangerous feature flags require explicit user config.
- [ ] Invalid URLs and non-localhost unsafe defaults are rejected where appropriate.
- [ ] Unknown config fields are handled intentionally.
- [ ] Secrets are omitted from frontend/runtime model serialization.

### Review Notes Template

Use this template while manually reviewing files:

```text
## File: path/to/file.go

Trust boundary:
User-controlled inputs:
Sensitive outputs or side effects:
Security checks present:
Security checks missing:
Tests present:
Tests missing:
Findings:
Decision: clean / finding / needs-test / needs-follow-up
```

### Finding ID Convention

Use stable finding IDs:

```text
GOSEC-AUDIT-2026-05-13-001
GOSEC-AUDIT-2026-05-13-002
GOSEC-AUDIT-2026-05-13-003
```

Each finding should appear in both:

```text
.planning/security-audit/go-2026-05-13/findings/findings.md
docs/security/go-security-audit-2026-05-13.md
```

### Stop-the-Line Conditions

Pause normal feature work and prioritize fixes if any of these are found:

- unauthenticated remote command execution
- arbitrary file read/write outside workspace from API or tool input
- token/session secret printed to logs or returned through public API
- gateway auth bypass
- plugin/MCP path that bypasses permission enforcement for shell or filesystem operations
- default config that exposes admin service on non-localhost without auth

## Phase 1 — Automated Baseline

Run formatting, tests, race checks, static analysis, vulnerability checks, and dependency verification.

```bash
cd /Users/dev/autobytaste/taste-code/go

go test ./...
go vet ./...
go test -race ./...
go mod verify
```

If available, also run:

```bash
gosec ./...
govulncheck ./...
staticcheck ./...
```

If missing, install tools:

```bash
go install github.com/securego/gosec/v2/cmd/gosec@latest
go install golang.org/x/vuln/cmd/govulncheck@latest
go install honnef.co/go/tools/cmd/staticcheck@latest
```

Generate security artifacts:

```bash
gosec -fmt=json -out=gosec-report.json ./...
govulncheck ./... | tee govulncheck-report.txt
go list -m all > go-modules.txt
```

## Phase 2 — Command Execution Audit

Search for subprocess execution:

```bash
rg -n 'exec\.Command|CommandContext|os/exec|syscall|StartProcess|bash -c|sh -c|zsh -c' /Users/dev/autobytaste/taste-code/go
```

Review every command execution path for:

- user-controlled executable names
- user-controlled shell strings
- use of `sh -c`, `bash -c`, or `zsh -c`
- missing `context.Context` timeout/cancellation
- broad or attacker-controlled working directory
- environment variable injection
- unbounded stdout/stderr capture
- missing permission checks
- leaked secrets in command output or errors

Priority files:

```text
go/internal/acpx/runner.go
go/internal/runtime/repl.go
go/internal/runtime/plugin_tools.go
go/internal/runtime/*tool*.go
go/cmd/tastecode/main.go
```

Expected secure pattern:

- use `exec.CommandContext`
- avoid shell concatenation
- validate executable names or use an allowlist where practical
- enforce cwd inside trusted workspace unless explicitly allowed
- scrub or explicitly build environment
- cap captured output
- enforce runtime permission mode before execution

## Phase 3 — Filesystem and Path Traversal Audit

Search for filesystem access:

```bash
rg -n 'os\.ReadFile|os\.WriteFile|os\.Open|os\.OpenFile|MkdirAll|RemoveAll|Rename|filepath\.Join|filepath\.Clean|Abs\(|Rel\(' /Users/dev/autobytaste/taste-code/go
```

Review for:

- user-supplied paths
- `../` traversal
- absolute path escape
- symlink traversal
- writes outside workspace
- unsafe temp file creation
- broad file permissions such as `0777` or `0666`
- sensitive data persisted in world-readable files
- missing atomic writes for config/session files

Priority files:

```text
go/internal/session/session.go
go/internal/session/persist/
go/internal/webui/server.go
go/internal/gateway/server_files*.go
go/internal/runtime/file_ops*.go
go/internal/config/workspace_settings.go
```

Security requirements:

- all user-provided paths should pass through a safe resolver
- resolver should enforce workspace boundaries
- absolute paths should be rejected unless explicitly allowed
- use `filepath.Clean`, `filepath.Abs`, and `filepath.Rel`
- protect against symlink escape where relevant
- config/session files should use restrictive permissions when sensitive
- directories should generally be `0700` or `0755` depending sensitivity

## Phase 4 — Auth, Token, and Session Audit

Search for sensitive auth/session logic:

```bash
rg -n -i 'token|secret|password|api[_-]?key|authorization|bearer|session|cookie|oauth|auth' /Users/dev/autobytaste/taste-code/go
```

Focus files:

```text
go/internal/gateway/auth.go
go/internal/gateway/server.go
go/internal/api/oauth_bearer.go
go/internal/api/codex_oauth.go
go/internal/oauth/
go/internal/session/
go/internal/webui/server.go
```

Check:

- tokens are never logged
- tokens are redacted from errors, audit logs, debug output, and persisted state
- session IDs are unguessable and validated
- auth middleware protects all non-public gateway endpoints
- bootstrap owner flow cannot be abused remotely
- default host binding is safe, preferably localhost unless explicitly configured
- CORS is restrictive
- cookies, if used, set `HttpOnly`, `Secure`, and `SameSite`
- OAuth state and PKCE validation exist
- tokens are stored with restrictive file permissions

## Phase 5 — HTTP Server and Web UI Audit

Search:

```bash
rg -n 'ListenAndServe|http\.Server|HandleFunc|ServeHTTP|CORS|Access-Control|ReadHeaderTimeout|MaxBytesReader|ParseMultipartForm|pprof' /Users/dev/autobytaste/taste-code/go
```

Focus files:

```text
go/internal/gateway/server.go
go/internal/webui/server.go
go/internal/monitor/
go/cmd/tastecode/main.go
```

Check:

- `ReadHeaderTimeout` exists on all servers
- request body limits exist
- upload limits exist
- JSON decoders have max body sizes
- no open redirect
- no arbitrary file serving
- CORS only allows expected origins
- localhost-only defaults are used where appropriate
- admin/monitor endpoints require a token
- pprof is disabled by default or protected
- error responses do not leak absolute paths, tokens, env values, or stack traces

## Phase 6 — Permission Model Audit

Focus files:

```text
go/internal/runtime/permissions.go
go/internal/runtime/permission_enforcer.go
go/internal/policy/engine.go
go/internal/runtime/tool*.go
go/internal/runtime/handler_*.go
```

Search for permission enforcement and possible bypasses:

```bash
rg -n 'Permission|Enforce|AllowedTools|Dangerous|workspace-only|allow-list|filesystemMode|dangerouslyDisableSandbox' /Users/dev/autobytaste/taste-code/go/internal
```

Check:

- all dangerous tools go through the permission enforcer
- no bypass paths call file, network, or shell operations directly
- permission mode defaults are safe
- broad cwd and broad filesystem modes require explicit opt-in
- tool-call arguments are validated before execution
- denied operations are audited
- tests cover allow and deny behavior

## Phase 7 — Audit Logging Audit

Focus files:

```text
go/internal/gateway/audit.go
go/internal/gateway/audit_test.go
```

Check:

- audit records include actor, action, target, timestamp, result, and request/session ID
- sensitive fields are redacted
- audit payload sizes are capped
- multiline or JSON-like malicious input cannot corrupt logs
- retention is configurable and enforced
- auth failures, permission denials, dangerous actions, config changes, and token changes are logged
- audit list/read endpoints require appropriate auth/admin role
- audit failures do not silently hide important security events

## Phase 8 — Config Validation Audit

Focus current modified files:

```text
go/internal/config/types.go
go/internal/config/validate.go
go/internal/config/config_test.go
```

Run targeted tests:

```bash
go test ./internal/config -run 'Validate|Config'
```

Check:

- unsafe defaults are rejected
- URLs are validated
- host/port settings are sane
- permission modes have safe fallback
- plugin/tool configs cannot silently enable unsafe behavior
- tokens/secrets are not accidentally serialized to frontend models
- unknown fields are either rejected or handled intentionally

## Phase 9 — Session Persistence Refactor Audit

Focus current persistence changes:

```text
go/internal/session/session.go
go/internal/session/persist/
go/internal/runtime/conversation.go
go/internal/webui/server.go
go/cmd/tastecode/main.go
```

Check:

- persisted conversation/session data cannot escape workspace
- no secrets are saved unintentionally
- file permissions are safe
- corrupted session files fail closed and recover gracefully
- user-provided session IDs are validated
- concurrent writes are atomic or locked
- old session format migration is safe
- session lookup cannot read another workspace's session

Regression tests to add if missing:

- invalid session ID with `../`
- absolute path session ID
- symlinked session store path
- corrupt JSON
- concurrent writes
- permission denied path
- API keys redacted from persisted messages/logs

## Phase 10 — Dependency and Supply Chain Audit

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go

go mod verify
govulncheck ./...
go list -m -u all
```

Review:

```text
go.mod
go.sum
```

Check:

- unexpected `replace` directives
- local path replacements
- stale vulnerable modules
- direct dependency on abandoned libraries
- generated code or vendored binaries
- plugin scripts that download or execute remote content

## Phase 11 — Secret Scanning

If available:

```bash
gitleaks detect --source /Users/dev/autobytaste/taste-code --no-git
```

Quick grep fallback:

```bash
rg -n -i 'api[_-]?key|secret|token|password|private[_-]?key|BEGIN RSA|BEGIN OPENSSH|bearer ' /Users/dev/autobytaste/taste-code/go
```

Review both committed secrets and code paths that may log, persist, return, or expose secrets.

## Phase 12 — Fuzz and Adversarial Tests

Good candidates:

```text
path resolvers
session ID parsing
config validation
HTTP JSON handlers
audit payload handling
permission policy parser
tool argument validation
```

Candidate fuzz tests:

```go
func FuzzSessionIDValidation(f *testing.F) {}
func FuzzWorkspacePathResolution(f *testing.F) {}
func FuzzConfigValidation(f *testing.F) {}
func FuzzAuditPayload(f *testing.F) {}
```

Run examples:

```bash
go test ./internal/session -fuzz=Fuzz -fuzztime=30s
go test ./internal/config -fuzz=Fuzz -fuzztime=30s
go test ./internal/gateway -fuzz=Fuzz -fuzztime=30s
```

## Manual Finding Template

Use this format for every finding:

```text
Finding:
Severity: Critical / High / Medium / Low
File:
Function:
Impact:
Exploit scenario:
Recommended fix:
Test required:
Status:
```

Severity guide:

- Critical: remote unauthenticated code execution, secret exfiltration, arbitrary file write/read outside workspace
- High: authenticated arbitrary command execution bypassing permissions, auth bypass, token leakage
- Medium: path traversal within limited scope, weak defaults, missing request limits, audit gaps
- Low: hardening, incomplete redaction, noisy error details

## Suggested Review Order

Review high-risk files in this order:

```text
1. go/internal/runtime/permission_enforcer.go
2. go/internal/runtime/permissions.go
3. go/internal/runtime/plugin_tools.go
4. go/internal/acpx/runner.go
5. go/internal/webui/server.go
6. go/internal/gateway/server.go
7. go/internal/gateway/auth.go
8. go/internal/gateway/audit.go
9. go/internal/session/session.go
10. go/internal/session/persist/
11. go/internal/config/validate.go
12. go/cmd/tastecode/main.go
```

## Expected Deliverables

1. Security audit report:

```text
docs/security/go-security-audit-2026-05-13.md
```

Suggested sections:

```text
# Go Security Audit

## Scope
## Commands Run
## Summary
## Findings
## Fixed Issues
## Remaining Risks
## Recommended Tests
## Recommended Hardening
```

2. Repeatable local security check script:

```text
go/scripts/security-check.sh
```

Suggested script content:

```bash
#!/usr/bin/env bash
set -euo pipefail

go test ./...
go vet ./...
go test -race ./...
gosec ./...
govulncheck ./...
go mod verify
```

3. Regression tests for all fixed findings.

## Key Risk Areas

Prioritize these risks first:

1. Runtime tool execution and permission enforcement
2. Filesystem path handling in sessions, web UI, and gateway file APIs
3. Gateway auth and bootstrap owner behavior
4. Audit log redaction and integrity
5. Session persistence refactor safety
6. Config validation for unsafe runtime features
7. Plugin/MCP bridge boundaries
8. HTTP request limits and localhost/network exposure defaults

## Done Criteria

This audit is complete when:

- baseline commands have been run and results recorded
- all high-risk files have been manually reviewed
- every finding has severity, impact, fix recommendation, and test plan
- critical/high findings are fixed or explicitly accepted with rationale
- regression tests exist for fixed security bugs
- dependency vulnerabilities are resolved or documented
- secret scan is clean or findings are triaged
- final audit report is written under `docs/security/`
