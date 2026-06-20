# TasteCode GSD Plugin

This plugin bundles Get Shit Done workflow assets as a TasteCode plugin tool and
adds a workspace state driver for autonomous project builds.

The exposed `gsd` tool can list, load, search, and compose GSD command/workflow
instructions for the assistant to execute through TasteCode's normal built-in
tools. It can also drive a `.planning` roadmap loop:

- `roadmap_analyze` reads `.planning/ROADMAP.md` and detects remaining phases.
- `new_project` / `bootstrap_project` creates PROJECT.md, REQUIREMENTS.md,
  ROADMAP.md, and STATE.md for a fresh project.
- `explore_codebase` scans a cloned repository, creates `.planning/codebase/`
  maps, infers use cases, writes `.planning/USE_CASES.md`, and initializes
  missing planning metadata without overwriting existing docs by default.
- `copy_website` creates a `.planning/copy/` session for a public website URL
  and drives live high-fidelity implementation of an original version of its
  relevant UX, style, responsive layout, and feature behavior in the current
  project.
- `state` creates or reads `.planning/STATE.md`.
- `begin_phase` opens `.planning/phases/<phase>` and updates current state.
- `complete_phase` marks the phase complete in roadmap/state.
- `autonomous_start`, `autonomous_status`, and `autonomous_next` persist and
  advance run state under `.tastecode/gsd/automation`.

Example tool payloads:

```json
{"action":"list"}
```

```json
{"action":"run","name":"autonomous"}
```

```json
{"action":"load","type":"workflow","name":"execute-phase"}
```

```json
{"action":"new_project"}
```

```json
{"action":"explore_codebase"}
```

```json
{"action":"copy_website","url":"https://example.com","feature":"pricing page","fidelity":"as similar as possible"}
```

```json
{"action":"autonomous_start"}
```

```json
{"action":"complete_phase","phase":"1"}
```

In the TasteCode REPL, call the plugin live with slash commands:

```text
/gsd new_project
/gsd new "Build a CLI notes app"
/gsd explore
/gsd map
/gsd copy https://example.com pricing page
/gsd copy https://example.com fidelity="as similar as possible"
/gsd autonomous_start
/gsd start
/gsd complete 1
/gsd run autonomous
```

The generic form works for any enabled plugin tool:

```text
/plugin run gsd {"action":"autonomous_status"}
```

The bundled assets are from `gsd-build/get-shit-done` and retain the upstream
MIT license in `LICENSE`.

For a full REPL walkthrough, see
[`docs/gsd-tutorial.md`](../../docs/gsd-tutorial.md).
