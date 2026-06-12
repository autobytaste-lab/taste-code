# Live TUI Tool Call Action Sentences Design

Date: 2026-06-06

## Purpose

The Bubble Tea TUI currently surfaces live tool calls with technical tool names, IDs, or raw JSON-like inputs. That makes it harder to understand what the assistant is doing while a turn is in progress. This design makes live tool-call display meaningful and human readable by rendering fixed, plain-English action sentences for known built-in tools.

The first version is intentionally scoped to live streaming TUI display. It does not change completed conversation history, legacy/non-TUI CLI output, tool execution, provider APIs, persistence, or web UI behavior.

## Goals

- Show a compact action sentence for live running tool calls.
- Prefer plain English over raw tool names, IDs, and JSON.
- Use fixed formatters for known built-in tool families.
- Display only safe, high-signal arguments by default.
- Keep the formatter pure, side-effect-free, and easy to test.
- Preserve existing tool output expansion/collapse behavior.

## Non-goals

- Formatting unknown/plugin tools with generic JSON fallback.
- Changing completed conversation-history rendering in this first version.
- Changing legacy CLI rendering.
- Adding runtime-level display metadata.
- Reading files, executing commands, or calling services during formatting.

## User-facing behavior

When the TUI receives a live tool event, it should render an action sentence such as:

- `Reading go/internal/tui/bubble_repl.go`
- `Searching for "ToolUseID" in go/internal/tui`
- `Finding files matching **/*tui*.go`
- `Running go test ./go/internal/tui`
- `Writing docs/AutoByTaste/specs/example-design.md`
- `Editing go/internal/tui/tool_display.go`
- `Updating task list`
- `Running AutoByTaste brainstorming`
- `Running GSD roadmap`
- `Starting agent team`
- `Checking agent team status`
- `Running multiple tools`

The visible sentence should avoid raw JSON, internal IDs, secret-like fields, large payloads, shell stdin, and shell environment values. Existing expandable tool output remains available for detailed output where the TUI already supports it.

## Architecture

Add a dedicated formatter module in `go/internal/tui/tool_display.go`. The module has one responsibility: derive a live display summary from an existing `BubbleREPLToolBlock`.

Proposed types and entry point:

```go
type ToolDisplaySummary struct {
    Action string
    Detail string
    Known  bool
}

func FormatLiveToolAction(block BubbleREPLToolBlock) ToolDisplaySummary
```

`FormatLiveToolAction` should:

1. Normalize the tool name.
2. Parse `block.Input` as a JSON object when possible.
3. Route known built-in tools to fixed formatter functions.
4. Return safe fallback text for known tools with missing or malformed input.
5. Leave unknown tools to current technical display behavior by returning `Known: false` or an empty action.

The Bubble Tea live tool path should call this formatter when rendering or storing live running tool entries from `bubbleStreamToolMsg`. The existing `BubbleREPLToolBlock` remains the transport shape. Display text is derived in the TUI layer only.

## Formatter coverage

The first version should cover common built-in TUI-visible tool families.

### File tools

Tools: `read_file`, `write_file`, `edit_file`

- `read_file` with `path`: `Reading <path>`
- `write_file` with `path`: `Writing <path>`
- `edit_file` with `path`: `Editing <path>`
- Missing path fallbacks: `Reading file`, `Writing file`, `Editing file`

### Search tools

Tools: `rg`, `grep_search`, `glob_search`

- `rg`/`grep_search` with `pattern`: `Searching for "<pattern>"`
- Include `in <path>` when a safe path is available.
- `glob_search` with `pattern`: `Finding files matching <pattern>`
- Missing field fallbacks: `Searching`, `Finding files`

### Shell tool

Tool: `bash`

- Show `Running <command>` only when the command is short and safe-looking.
- Do not display stdin, environment values, or secret-like payloads.
- Fallback: `Running shell command`

### Planning/status tools

Tool: `todo_write`

- Display: `Updating task list`

### AutoByTaste and GSD tools

Tools: `AutoByTaste`, `gsd`

- Use safe short `action`, `name`, or similarly high-signal fields.
- Examples: `Running AutoByTaste brainstorming`, `Running GSD roadmap`
- Fallbacks: `Running AutoByTaste`, `Running GSD`

### Team and agent tools

Tools: `team_create`, `team_get`, `team_list`, `team_orchestrate`, `team_cleanup`, `team_delete`, `autonomous`

Examples:

- `team_create`: `Starting agent team`
- `team_get`/`team_list`: `Checking agent team status`
- `team_orchestrate`: `Orchestrating agent team`
- `team_cleanup`/`team_delete`: `Cleaning up agent team`
- `autonomous`: `Running autonomous agents`

### Multi-tool wrapper

Tool: `multi_tool_use.parallel`

- Display: `Running multiple tools`

## Safe argument policy

Formatters should whitelist fields per known tool instead of dumping entire input objects.

Rules:

- Display only fields needed for the action sentence.
- Truncate displayed values to a short, consistent limit.
- Never display values from secret-like keys, including `token`, `password`, `secret`, `key`, `auth`, and `credential`.
- Never display shell `stdin`, shell environment maps, or unknown large JSON values.
- If JSON parsing fails, use the known-tool fallback.
- Formatting must be deterministic and side-effect-free.

## Data flow

1. Runtime emits live tool events as existing `BubbleREPLToolBlock` values.
2. Bubble Tea receives `bubbleStreamToolMsg`.
3. The live tool display path calls `FormatLiveToolAction`.
4. Running tool entries render the returned action sentence for known tools.
5. Existing output expansion/collapse behavior continues to handle detailed output.
6. Completed conversation history remains unchanged for this first version.

## Error handling

- Malformed JSON input must not break rendering.
- Missing expected fields must produce conservative known-tool fallback text.
- Unknown tools should keep current technical display behavior.
- The formatter should not return errors for normal malformed or partial model/tool input; it should degrade gracefully.

## Testing plan

Add focused unit tests for the formatter:

- Known tool with ideal JSON input.
- Known tool with missing fields.
- Known tool with malformed JSON.
- Secret-like field redaction.
- Truncation of long paths, patterns, commands, and objectives.
- Multi-tool wrapper label.
- Unknown tool returns `Known: false` or otherwise preserves current display behavior.

Add or update a TUI rendering test to verify a live `bubbleStreamToolMsg` with raw JSON input appears as an action sentence, such as `Reading go/internal/tui/bubble_repl.go`, and does not expose raw JSON in the live display line.

## Acceptance criteria

- Live running tool display in the Bubble Tea TUI uses action sentences for the covered known tools.
- Raw JSON is not shown in the live action sentence for covered known tools.
- Sensitive or verbose fields are not displayed by default.
- Completed conversation history and legacy CLI output are unchanged.
- Formatter unit tests cover normal, malformed, missing-field, truncation, and redaction cases.
- TUI rendering test confirms the live display uses the formatted action sentence.
