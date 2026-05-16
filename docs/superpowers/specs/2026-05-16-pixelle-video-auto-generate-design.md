# Pixelle Video Auto-Generate Design

## Goal

Make `/video pixelle topic="..."` behave like a user-facing video generation command. It should submit a local Pixelle-Video job when the local Pixelle checkout and config are ready. If the local backend is not ready, it should bootstrap the missing local pieces as far as is safe, then return clear setup/config instructions instead of silently producing only a planning status.

## Background

The current Pixelle integration in the video plugin is intentionally conservative. A command such as:

```text
/video pixelle topic="hello"
```

creates planning artifacts under `.planning/video/pixelle/...` and returns a status similar to:

```text
Status          planned
Dry run         true
Live requested  false
```

That is safe, but it does not match the expected command meaning. Users reasonably interpret `/video pixelle topic="hello"` as "generate a Pixelle video about hello." The command should now generate when the local Pixelle backend is configured, while preserving explicit plan/check/setup commands for safe non-generation workflows.

## User-facing behavior

`/video pixelle topic="hello"` becomes a generate-if-ready command.

The command should:

1. Create a TasteCode Pixelle session under `.planning/video/pixelle/<topic-timestamp>/`.
2. Check the local Pixelle checkout at `$HOME/.tastecode/services/pixelle-video` unless `service_dir` overrides it.
3. If the checkout is missing, automatically clone Pixelle into the service directory, write session/status files, and stop with `status=setup_required` or `status=config_required` depending on whether config is also prepared.
4. If the checkout exists but config is missing, create `$HOME/.tastecode/services/pixelle-video/config.yaml` from a safe example/template and stop with `status=config_required`.
5. If checkout and config are ready, submit a local Pixelle job and return immediately with `status=submitted`.
6. If local submission fails, return `status=submit_failed` with redacted logs and next steps.

Command meanings:

- `/video pixelle topic="hello"` generates if local Pixelle is ready, otherwise bootstraps setup/config and explains what remains.
- `/video pixelle_run topic="hello"` is an explicit alias for the same generation behavior.
- `/video pixelle_plan topic="hello"` is planning only and must not clone, write service config, or submit jobs.
- `/video pixelle_check` performs readiness checks only.
- `/video pixelle_setup` writes/updates helper/config scaffolding only.
- `dry_run=true` forces planning/preview behavior and must not submit a live job.

## Architecture

### `video.py` orchestration

`go/plugins/video/tools/video.py` remains the Pixelle workflow orchestrator. It should continue to parse plugin input, normalize job metadata, write session artifacts, run readiness checks, and return structured JSON for the TUI.

For `pixelle` and `pixelle_run`, its flow changes from plan-only defaults to:

```text
create session -> ensure local checkout -> ensure config -> submit local job if ready
```

For `pixelle_plan`, the flow remains:

```text
create session -> write job/status/readme -> return planned
```

### Helper boundary

The generated helper at `.planning/video/pixelle/bin/pixelle-helper` becomes the reusable boundary for local Pixelle lifecycle operations. It should support at least:

- `status`
- `ensure-checkout`
- `ensure-config`
- `submit <job.json>`
- `watch <session-or-job-id>`
- `dry-run-job <job.json>`

`video.py` may call this helper internally, and users can run the same helper commands manually. This keeps local Pixelle process details out of the slash command layer and makes failures reproducible outside the TUI.

### Slash command layer

`go/internal/commands/slash_commands.go` should stay thin. It should continue translating commands like:

```text
/video pixelle topic="hello"
```

into plugin input equivalent to:

```json
{"action":"pixelle","topic":"hello"}
```

The slash layer must not know Pixelle internals. If output formatting changes are needed for new statuses, keep them generic or plugin-result-focused.

### Plugin metadata and docs

Update `go/plugins/video/plugin.json`, `go/plugins/video/README.md`, and `/video help` text to make the new behavior explicit:

```text
/video pixelle topic="hello"       # generate if local Pixelle is ready; bootstrap if not
/video pixelle_plan topic="hello"  # planning only, no clone/run
/video pixelle_check               # readiness only
/video pixelle_setup               # helper/config setup
```

Docs must state that `/video pixelle` may clone Pixelle and may start local generation when configured.

## Session artifacts and state

Every Pixelle invocation should create or update:

```text
.planning/video/pixelle/{session}/
  job.json
  status.json
  README.md
  pixelle.config.example.yaml
```

`job.json` records normalized request and runtime metadata:

- session id
- requested action
- topic
- style/template
- aspect ratio
- duration
- service directory
- config path
- expected output path
- local command or submission method, redacted where needed
- external Pixelle job id if one is returned
- created/updated timestamps

`status.json` records the outcome:

- status
- readiness checks
- warnings
- clone/config/submit result summaries
- log path
- watch command
- next steps

## Status model

For `/video pixelle` and `/video pixelle_run`:

- `setup_required`: local checkout is missing or invalid. If the service directory was absent, TasteCode attempted to clone it. Generation did not start.
- `config_required`: checkout exists, but config was missing or incomplete. TasteCode created a starter config when missing. Generation did not start.
- `submitted`: checkout and config are ready, and TasteCode submitted the job successfully. The command returns immediately; rendering continues under Pixelle.
- `submit_failed`: checkout and config looked ready, but the local submission failed. Include redacted command, exit code, log path, and next steps.

For non-generation actions:

- `planned`: only for `/video pixelle_plan` or explicit `dry_run=true`.
- `checked`: only for `/video pixelle_check`.
- `helper_ready`: only for `/video pixelle_setup`.

The TUI should show the status first and avoid implying that a planned dry run is a generated video.

## Safety and side effects

`/video pixelle topic="..."` may perform these side effects:

1. create/update `.planning/video/pixelle/...` artifacts,
2. create/update `.planning/video/pixelle/bin/pixelle-helper`,
3. clone Pixelle into `$HOME/.tastecode/services/pixelle-video` if missing,
4. create `$HOME/.tastecode/services/pixelle-video/config.yaml` from a template if missing,
5. submit a local Pixelle job if checkout and config are ready.

It must not:

- print secret values,
- write real secrets into repository files,
- overwrite an existing user config without explicit intent,
- delete or overwrite user media outputs silently,
- silently install large dependencies outside Pixelle's own documented submission path,
- block indefinitely waiting for full render completion,
- report `submitted` without checking the initial submission command or API response.

Config files should contain placeholders and environment-variable references, not secret values. If an existing config is present, TasteCode should leave it intact and only perform lightweight validation where possible.

If the configured service directory exists but does not look like Pixelle, TasteCode should stop with setup guidance instead of overwriting or cloning into it.

## Submission behavior

Local submission should return quickly. The command should submit the job, write logs/status, and return:

- TasteCode session ID,
- Pixelle job ID if available,
- expected output path,
- log path,
- watch/status command,
- next steps.

The initial submit command should have a bounded timeout. Output captured from the submit process must be written to a session log file and redacted in returned summaries.

The exact Pixelle local submission interface should be discovered during implementation from the local/upstream Pixelle checkout. The integration should prefer documented Pixelle commands or APIs over brittle assumptions.

## Error handling

Failures should be explicit and actionable:

- Clone failure: return setup status with clone command, error summary, and service path.
- Invalid existing service directory: return setup status explaining that the path exists but is not a Pixelle checkout.
- Missing config: create starter config if absent, then return config status with config path and required edits.
- Submit failure: return submit failure with exit code, log path, redacted command, and retry guidance.
- Dry run: never submit; return planned status and command/request preview.

## Testing

Tests should avoid real video generation and avoid uncontrolled network/GPU dependencies.

Core scenarios:

1. `pixelle_plan` remains safe: no clone, no config write in service dir, no submit.
2. `pixelle` with missing checkout attempts the configured clone path in a test-controlled way and returns setup/config guidance.
3. Existing fake Pixelle checkout with missing config creates `config.yaml` and returns `config_required`.
4. Existing fake checkout and config with a stub submission command returns `submitted` quickly with job/log/output paths.
5. Stub submission failure returns `submit_failed` and records logs.
6. `dry_run=true` on `pixelle` returns `planned` and never submits.
7. `/video pixelle topic="hello"` still maps to plugin action `pixelle` and topic `hello`.
8. TUI/plugin output formatting handles `setup_required`, `config_required`, `submitted`, and `submit_failed` clearly.

## Acceptance criteria

- Running `/video pixelle topic="hello"` no longer defaults to `Dry run true` / `Live requested false` when no `dry_run=true` flag is supplied.
- If local Pixelle and config are ready, the command submits a job and returns `status=submitted` without waiting for full render completion.
- If Pixelle is missing, the command attempts to clone into `$HOME/.tastecode/services/pixelle-video` and returns clear setup/config guidance.
- If config is missing, the command writes a starter config at `$HOME/.tastecode/services/pixelle-video/config.yaml` and returns `status=config_required`.
- `/video pixelle_plan` remains safe and planning-only.
- Secret values are never printed in command output, status files, or logs returned to the TUI.
- Tests cover setup, config creation, submit success, submit failure, dry run, and slash payload parsing without requiring real Pixelle generation.
