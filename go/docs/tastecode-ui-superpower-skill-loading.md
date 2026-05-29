# TasteCode UI Superpower Skill Loading

This document explains how `tastecode_ui` loads and runs bundled Superpowers skills while keeping slash-command details hidden from non-technical users.

For the end-user workflow guide, see `go/docs/tastecode-ui-superpower-tutorial.md`.

## Purpose

Superpower mode turns the upstream `obra/superpowers` skill library into guided software-development workflows in the Flutter UI. Users should be able to type a normal request such as `Fix checkout login` or press a workflow card such as `Debug`, without seeing or understanding `/superpower ...` slash commands.

The slash command still exists internally because the TasteCode runtime uses it to route work through the bundled `superpower` plugin.

## Asset Layout

The Superpowers plugin is bundled under:

- `go/plugins/superpower/plugin.json`
- `go/plugins/superpower/bin/superpower-tool`
- `go/plugins/superpower/bin/tastecode-superpower-skills-mcp`
- `go/plugins/superpower/superpowertool`
- `go/plugins/mcpservers/superpower`
- `go/plugins/superpower/assets/skills/*/SKILL.md`
- `go/plugins/superpower/assets/docs/...`

`plugin.json` registers the direct plugin tool named `superpower` and the plugin-owned `superpower-skills-mcp` stdio server. Both entrypoints are native Go; the MCP server is built with `github.com/mark3labs/mcp-go`. The Go implementation loads skill files from `assets/skills`, parses each skill's frontmatter, and can list, search, load, bootstrap, or compose a run prompt for a skill.

The important skill entrypoint is:

- `go/plugins/superpower/assets/skills/using-superpowers/SKILL.md`

That bootstrap skill teaches the assistant how to select and apply the rest of the Superpowers workflow skills.

## UI Mode Flow

`tastecode_ui` exposes three modes:

- `Default`
- `GSD`
- `Superpower`

The mode is represented by `TasteCodeUIMode` in `clients/flutter/tastecode_ui/lib/main.dart`.

When the user switches to Superpower mode, the new-chat landing changes to `_SuperpowerWorkflowLanding` in `clients/flutter/tastecode_ui/lib/src/components/composer.dart`. That landing gives friendly workflow cards:

- Brainstorm
- Plan
- TDD
- Debug
- Review
- Finish

Each card has a `Start` action. The UI does not insert a slash command into the composer.

## Hidden Prompt Injection

Superpower mode uses two prompt layers:

- **Visible prompt**: what the user typed or the friendly workflow label shown in chat.
- **Executable prompt**: the internal slash command sent to the runtime.

For a normal typed prompt, `_sendCurrentInput()` checks `shouldInjectSuperpowerBootstrap(...)`. If Superpower mode is active and the chat has not already bootstrapped, the executable prompt becomes:

```text
/superpower bootstrap "<user task>"
```

The visible chat message remains the original user task. This keeps the UI understandable while still loading the `using-superpowers` skill.

For workflow cards, `_SuperpowerWorkflowLanding` calls `superpowerRunPrompt(skill, context)` internally. For example, the Debug card sends:

```text
/superpower run systematic-debugging "<task context>"
```

The visible chat message is friendly text such as:

```text
Debug: Fix checkout login
```

The separation is carried by `QueuedChatInput`:

- `input` is the executable backend prompt.
- `displayText` is the user-facing message.
- `visibleQueuedInputText()` chooses `displayText` when rendering chat history.

## Runtime Routing

The Flutter UI sends the executable prompt to the TasteCode backend through the normal streaming turn path.

The Go runtime recognizes Superpower slash commands with `isSuperpowerSlashCommand(...)` in `go/cmd/tastecode/main.go`. Commands beginning with `/superpower` or `/superpowers` are routed through the plugin system.

For live skill execution, `shouldRunSuperpowerLive(...)` allows these forms to become active assistant guidance:

- `/superpower bootstrap`
- `/superpower run <skill>`
- `/superpower use <skill>`
- `/superpower skill <skill>`
- `/superpowers <skill>`

The plugin returns JSON containing a composed `skill.prompt`. The runtime extracts that prompt and wraps it with TasteCode-specific adaptation rules in `buildSuperpowerLivePrompt(...)`.

Those adaptation rules tell the assistant to:

- Treat the result as a real skill invocation, not a static summary.
- Apply the skill to the current task.
- Map upstream Claude/Codex/Gemini tool names to available TasteCode tools.
- Load prerequisite skills when required.
- Respect hard gates and ask only the next required question when a workflow requires it.

## Plugin Skill Loading

The Go Superpower implementation is intentionally read-mostly. It does not install user-level skills. It reads the vendored skill library from:

```text
go/plugins/superpower/assets/skills
```

Key actions:

- `guide`: returns the suggested Superpower flow and the `using-superpowers` bootstrap skill.
- `bootstrap`: composes a prompt from `using-superpowers`.
- `list`: lists bundled skills.
- `search`: searches skill names, descriptions, and content.
- `load`: returns one raw `SKILL.md`.
- `run`: composes a ready-to-send prompt from one skill plus task context.

For `run`, the plugin reads the selected skill and returns a prompt shaped like:

```text
Use the Superpowers skill `<skill-name>` for this work.

Skill source: `assets/skills/<skill-name>/SKILL.md`

<full skill content>

Task/context:
<user task>
```

The runtime then injects that prompt into the assistant turn.

## End-to-End Sequence

```mermaid
sequenceDiagram
    participant User
    participant UI as tastecode_ui
    participant Runtime as Go runtime
    participant Plugin as Go superpower plugin
    participant Skill as bundled SKILL.md
    participant Assistant

    User->>UI: Type task or press workflow Start
    UI->>UI: Build hidden /superpower command
    UI->>Runtime: Stream executable prompt
    Runtime->>Plugin: Run superpower plugin action
    Plugin->>Skill: Read assets/skills/<name>/SKILL.md
    Skill-->>Plugin: Skill content
    Plugin-->>Runtime: JSON with composed skill.prompt
    Runtime->>Assistant: Inject live Superpower guidance
    UI->>User: Show friendly task text, not slash command
```

## UX Rules

Superpower mode should stay non-technical:

- Do not show `/superpower bootstrap` or `/superpower run ...` in composer quick actions.
- Do not require users to manually load the bootstrap skill.
- Do not offer "insert command" controls for Superpower workflows.
- Show workflow verbs such as `Brainstorm`, `Plan`, `Debug`, and `Review`.
- Keep the user-facing chat message as the task or workflow label.
- Keep slash commands as internal transport only.

## Developer Checklist

When changing Superpower UI behavior, verify:

- Superpower mode still cycles from `Default -> GSD -> Superpower -> Default`.
- First normal prompt in Superpower mode auto-injects bootstrap.
- The visible user message does not contain `/superpower`.
- Workflow cards send `/superpower run <skill>` internally.
- `ChatConversation.superpowerBootstrapped` prevents repeated bootstrap injection in the same chat.
- `flutter analyze` passes.
- `flutter test test/runtime_models_test.dart` passes.
