# Example Issue: Test `/doctor --agent auto`

## Summary

Add a regression/integration test fixture that exercises `tastecode doctor --agent auto` when exactly one tool-error diagnostics session is available. The command should auto-select that session, load its `issues.json`, generate/update `BUG_REPORT.md`, and attempt to start the diagnostics planning agent without requiring an explicit session id.

## Motivation

`/doctor --agent auto` is intended to be the low-friction path after repeated tool failures: if there is one diagnostics session, TasteCode should use it automatically and launch an agent-written remediation plan. This behavior is easy to regress because it depends on CLI parsing, diagnostics session discovery, summary loading, and agent-start routing.

## Reproduction Fixture

Create a temporary workspace with a single diagnostics session:

```text
<tmp-workspace>/
  .tastecode/
    doctor/
      session-test-agent-auto/
        issues.json
        events.jsonl
```

Example `issues.json`:

```json
{
  "session_id": "session-test-agent-auto",
  "workspace_root": "/tmp/tastecode-doctor-agent-auto",
  "updated_at": "2026-05-09T12:00:00Z",
  "total_events": 3,
  "issue_count": 1,
  "issues": [
    {
      "fingerprint": "tool_error:bash:exit_status_127",
      "tool_name": "functions.bash",
      "canonical_tool_name": "bash",
      "normalized_error": "command not found: tastecode-example-helper",
      "first_seen": "2026-05-09T11:58:00Z",
      "last_seen": "2026-05-09T12:00:00Z",
      "count": 3,
      "latest_event_sequence": 3,
      "latest_error": "exit status 127",
      "latest_input": "tastecode-example-helper --version",
      "latest_output": "zsh: command not found: tastecode-example-helper",
      "examples": [1, 2, 3]
    }
  ]
}
```

Example `events.jsonl`:

```jsonl
{"session_id":"session-test-agent-auto","tool_use_id":"toolu_1","iteration":1,"sequence":1,"timestamp":"2026-05-09T11:58:00Z","source":"conversation_runtime.execute_tool","workspace_root":"/tmp/tastecode-doctor-agent-auto","tool_name":"functions.bash","canonical_tool_name":"bash","input":"tastecode-example-helper --version","raw_output":"zsh: command not found: tastecode-example-helper","failure_output":"zsh: command not found: tastecode-example-helper","error":"exit status 127","duration_ms":15,"normalized_error":"command not found: tastecode-example-helper","fingerprint":"tool_error:bash:exit_status_127"}
{"session_id":"session-test-agent-auto","tool_use_id":"toolu_2","iteration":2,"sequence":2,"timestamp":"2026-05-09T11:59:00Z","source":"conversation_runtime.execute_tool","workspace_root":"/tmp/tastecode-doctor-agent-auto","tool_name":"functions.bash","canonical_tool_name":"bash","input":"tastecode-example-helper --version","raw_output":"zsh: command not found: tastecode-example-helper","failure_output":"zsh: command not found: tastecode-example-helper","error":"exit status 127","duration_ms":11,"normalized_error":"command not found: tastecode-example-helper","fingerprint":"tool_error:bash:exit_status_127"}
{"session_id":"session-test-agent-auto","tool_use_id":"toolu_3","iteration":3,"sequence":3,"timestamp":"2026-05-09T12:00:00Z","source":"conversation_runtime.execute_tool","workspace_root":"/tmp/tastecode-doctor-agent-auto","tool_name":"functions.bash","canonical_tool_name":"bash","input":"tastecode-example-helper --version","raw_output":"zsh: command not found: tastecode-example-helper","failure_output":"zsh: command not found: tastecode-example-helper","error":"exit status 127","duration_ms":9,"normalized_error":"command not found: tastecode-example-helper","fingerprint":"tool_error:bash:exit_status_127"}
```

## Command Under Test

```bash
tastecode doctor --agent auto
```

Equivalent slash-command path to cover separately if a runtime command test exists:

```text
/doctor --agent auto
```

## Expected Behavior

- CLI parsing returns `*cli.Doctor{AgentMode: "auto"}` for both `--agent auto` and `--agent=auto`.
- With exactly one diagnostics session, `runDoctor("", "auto", "", ...)` auto-selects `session-test-agent-auto`.
- The command reads `.tastecode/doctor/session-test-agent-auto/issues.json`.
- The command writes `.tastecode/doctor/session-test-agent-auto/BUG_REPORT.md`.
- The command calls the diagnostics planning-agent path with a prompt that includes:
  - the selected session id,
  - the `issues.json` path,
  - the top issue fingerprint,
  - the latest failing tool input/output.
- Text output includes the diagnostics summary and either:
  - `Diagnostics planning agent started`, or
  - a deterministic planning-agent startup failure message if the test stubs agent creation to fail.

## Suggested Test Shape

1. Add a temp-workspace test in `go/cmd/tastecode/main_test.go` for the `runDoctor` auto-selection path.
2. Write the fixture files under the temp workspace’s `.tastecode/doctor/session-test-agent-auto/` directory.
3. Run `runDoctor("", "auto", "", cli.OutputJSON)` or capture text output.
4. Stub or isolate `startDiagnosticsPlanningAgent` if necessary so the test does not launch a real agent process.
5. Assert the selected session id appears in the JSON/text output and `BUG_REPORT.md` exists.

## Acceptance Criteria

- `go test ./cmd/tastecode ./internal/cli` passes.
- The test is hermetic: no real model provider, subprocess agent lane, network call, or user-level diagnostics directory is required.
- Multiple-session behavior remains unchanged: with more than one diagnostics session and no explicit session id, `doctor --agent auto` lists sessions and asks the user to choose one.
