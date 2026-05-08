# TasteCode GSD Tutorial

This tutorial shows how to use the bundled GSD plugin to bootstrap and run a project workflow from the TasteCode REPL.

GSD means "Get Shit Done". In TasteCode it is packaged as a local plugin that provides:

- GSD workflow assets from `gsd-build/get-shit-done`.
- A `.planning` state driver for new and existing projects.
- Live REPL commands for direct plugin interaction.
- Automation mode for running roadmap phases.

## Requirements

Run TasteCode from the project workspace you want to build:

```sh
cd /path/to/project
tastecode
```

The bundled project plugin is discovered automatically from the nearest `plugins/` directory. From this repository, running inside `go/` or `go/cmd/tastecode` still discovers `plugins/gsd`.

Check plugin status:

```text
/plugin list
/plugin tools
```

You should see the `gsd` plugin tool when the plugin is enabled.

## Start a New Project

For a fresh project with no `.planning/ROADMAP.md`, use:

```text
/automation
```

TasteCode will bootstrap:

```text
.planning/PROJECT.md
.planning/REQUIREMENTS.md
.planning/ROADMAP.md
.planning/STATE.md
```

Then it starts the first incomplete roadmap phase through autonomous cowork mode.

You can also bootstrap through the plugin directly:

```text
/gsd new "Build a CLI notes app"
```

`/gsd new` starts interactive project discovery. TasteCode does not use a fixed
questionnaire. It creates an assistant prompt from the objective, previous
answers, and the current discovery field, then asks the next useful question for
planning.

Answer each question from the REPL:

```text
/gsd answer 1
/gsd answer "A local CLI notes app for developers to capture and search project decisions"
/gsd answer "Solo developers and small engineering teams"
/gsd answer "create notes; tag notes; search notes; export markdown"
```

Each discovery step shows recommended answers in the TUI. Select one with
`/gsd answer 1`, `/gsd answer 2`, or type a custom answer.

If an answer is too short or unclear, TasteCode keeps the same question active
and asks for a more specific answer. Check progress at any time:

```text
/gsd discovery status
```

After the discovery conversation, the assistant calls the GSD plugin again with
the captured answers and generates:

```text
.planning/PROJECT.md
.planning/REQUIREMENTS.md
.planning/ROADMAP.md
.planning/STATE.md
```

For a quick scaffold without discovery, use:

```text
/gsd new auto=true "Build a CLI notes app"
/gsd autonomous_start
```

Use `/automation` when you want the normal end-to-end flow. Use `/gsd ...` when you want direct plugin control.

## Existing Project With a Roadmap

If `.planning/ROADMAP.md` already exists, run:

```text
/automation
```

TasteCode reads the roadmap, skips completed phases, and starts the next incomplete phase.

Useful commands:

```text
/automation status
/automation continue
```

`/automation status` shows the current run, phase, team, and persisted state path.

`/automation continue` advances to the next phase after the current team completes.

## Live GSD Plugin Commands

The `/gsd` shortcut calls the bundled GSD plugin directly.

In the TUI, type `/gsd ` and TasteCode will suggest common GSD subcommands. Use
arrow keys to select a suggestion and Tab to accept it.

Common commands:

```text
/gsd list
/gsd new "Build a CLI notes app"
/gsd new_project
/gsd roadmap_analyze
/gsd roadmap
/gsd state
/gsd autonomous_start
/gsd start
/gsd status
/gsd next
/gsd complete 1
/gsd complete_phase phase=1
/gsd begin 2
/gsd workflow autonomous
/gsd run autonomous
/gsd load workflow execute-phase
/gsd search roadmap
```

The generic plugin form also works:

```text
/plugin run gsd autonomous_status
/plugin run gsd {"action":"complete_phase","phase":"1"}
```

The REPL renders plugin output immediately with formatted JSON, so you can inspect state without waiting for a model response.

For GSD actions, TasteCode renders a compact workflow view by default. For
example, `/gsd status` shows the run id, current phase, phase directory, and
artifact readiness instead of dumping the full plugin JSON payload.

## Generated Planning Files

`PROJECT.md` captures project context, objective, workspace path, detected stack files, and operating rules.

`REQUIREMENTS.md` contains initial v1 requirements. For a fresh project, TasteCode creates conservative defaults that can be refined by the assistant during planning.

`ROADMAP.md` contains phases. Automation uses this file as the source of truth for phase discovery.

`STATE.md` tracks current phase, phase directory, status, and recent activity.

Phase directories are created under:

```text
.planning/phases/
```

Run metadata is persisted under:

```text
.tastecode/automation/
.tastecode/gsd/automation/
```

The first path is used by TasteCode automation mode. The second path is used by direct GSD plugin automation calls.

## Recommended Workflow

For a new project:

```text
/automation
```

Then inspect:

```text
/automation status
/gsd roadmap_analyze
```

When a phase finishes:

```text
/automation continue
```

For direct plugin-driven work:

```text
/gsd new_project
/gsd autonomous_start
/gsd status
/gsd complete_phase phase=1
/gsd next
```

## When to Use Each Command

Use `/automation` for normal project building. It owns the TasteCode autonomous team workflow and persists runs in `.tastecode/automation`.

Use `/gsd` for direct workflow state operations, loading upstream GSD assets, searching bundled instructions, or manually advancing GSD plugin state.

Use `/plugin run gsd ...` when you need the raw generic plugin interface or want to pass exact JSON.

## Examples

Create planning files only:

```text
/gsd new "Build a CLI notes app with local persistence"
```

Start autonomous execution from GSD plugin state:

```text
/gsd autonomous_start
```

Analyze roadmap:

```text
/gsd roadmap_analyze
```

Mark phase 1 complete:

```text
/gsd complete 1
```

Load detailed upstream autonomous workflow instructions:

```text
/gsd run autonomous
```

Search bundled GSD assets:

```text
/gsd search verification
```

## Troubleshooting

If `/gsd` says the tool is not found, check:

```text
/plugin list
/plugin tools
```

If the plugin is disabled:

```text
/plugin enable gsd
```

If `.planning` was created in the wrong directory, restart TasteCode from the intended workspace and run:

```text
/status
```

Check the displayed cwd before running `/automation` or `/gsd`.

If automation has no remaining work, inspect `ROADMAP.md` and make sure at least one phase has a non-complete status such as `Todo`, `Not started`, or `In progress`.

## Notes

The GSD plugin is local to TasteCode. It does not require the upstream GSD Node SDK at runtime for the core bootstrap and phase state operations described here.

The bundled markdown assets still reference upstream GSD commands and concepts. In TasteCode, those are adapted through the `gsd` plugin tool, `/automation`, and built-in TasteCode tools.
