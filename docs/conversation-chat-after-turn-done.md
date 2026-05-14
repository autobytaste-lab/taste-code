# Conversation Chat Display After a Turn Completes

This note documents what the conversation view shows when an assistant turn is marked done (`turnDone = true`). It covers the Flutter conversation UI and the compact terminal-style turn summary.

## Conversation chat flow

```mermaid
sequenceDiagram
    actor User
    participant Flutter as Flutter chat UI
    participant WebUI as Go webui /turn stream
    participant Runtime as ConversationRuntime.RunTurn
    participant Provider as LLM provider
    participant Tools as Tools and session store

    User->>Flutter: Send message
    Flutter->>Flutter: Compose mode prompt and attachments
    Flutter->>Flutter: Add user row and empty streaming assistant row
    Flutter->>WebUI: POST /turn with chatId, workspaceRoot, input
    WebUI-->>Flutter: start and heartbeat events
    WebUI->>Runtime: SubmitChat -> RunTurn
    Runtime->>Tools: Repair session, push user message

    alt Context is too large before provider request
        Runtime->>Tools: Automatically compact older conversation history
        Tools-->>Runtime: Compact summary plus recent messages
        Runtime-->>WebUI: Compaction event
        WebUI-->>Flutter: compaction
        Flutter->>Flutter: Show compacting context; continuing
    end

    loop Assistant/tool iterations
        Runtime->>Provider: Stream messages, system prompt, and tool definitions
        Provider-->>Runtime: text, reasoning, tool_use, usage, message_stop
        Runtime-->>WebUI: Stream callback events
        WebUI-->>Flutter: text, reasoning, tool, context, provider, compaction
        Flutter->>Flutter: Buffer text deltas, flush to assistant row, update status

        alt Runtime compacts during the active turn
            Runtime->>Tools: Automatically compact conversation
            Tools-->>Runtime: Continue with compact summary plus recent turns
            Runtime-->>WebUI: Compaction event
            WebUI-->>Flutter: compaction
            Flutter->>Flutter: Keep turn running and show continuing activity
        end

        alt Assistant requested tools
            Runtime->>Tools: Execute tool uses
            Tools-->>Runtime: tool_result messages
            Runtime-->>WebUI: tool result stream events
            WebUI-->>Flutter: tool updates
            Runtime->>Tools: Push compacted tool results to session
        else Weak progress text after compaction
            Runtime->>Runtime: Add transient internal continuation prompt
            Runtime->>Provider: Continue same RunTurn
        else Final assistant answer
            Runtime->>Tools: Post-turn compaction and save session
        end
    end

    alt Post-turn compaction needed for a future turn
        Runtime->>Tools: Automatically compact conversation before saving
        Tools-->>Runtime: Durable compact summary plus recent turns
        Runtime-->>WebUI: Compaction event
        WebUI-->>Flutter: compaction
        Flutter->>Flutter: Preserve current chat and continue normally
    end

    Runtime-->>WebUI: TurnSummary, usage, context, tool results
    WebUI-->>Flutter: done or error
    Flutter->>Flutter: Flush pending text and mark turnDone = true
    Flutter->>Flutter: Attach turn summary, refresh diff when needed
    Flutter->>Flutter: Run next queued input or return focus to composer
```

Key runtime boundaries:

- Flutter owns visible chat state, queued inputs, reconnection/resume attempts, text buffering, scrolling, and `turnDone` display state.
- The Go web UI owns the `/turn` stream, per-chat turn hubs, stream replay by sequence, heartbeats, terminal-style event conversion, and final `done` / `error` payloads.
- `ConversationRuntime.RunTurn` owns session repair, user/assistant/tool message persistence, provider streaming, tool loops, context compaction, usage tracking, and turn summary creation.
- Auto-compaction is a runtime continuation checkpoint. Flutter displays compaction activity, but `ConversationRuntime.RunTurn` decides whether to continue the same turn, save a compacted transcript for the next turn, or return an explicit error.

## Completed assistant message

When an assistant turn finishes, the chat row is rendered as a completed assistant message instead of an active streaming message.

The completed row shows:

- a status line with a muted check icon and a completed elapsed-time label;
- a copy-response button when there is assistant text to copy;
- the assistant text rendered as selectable Markdown;
- any tool activity summary produced by the turn;
- any workforce progress block attached to the message;
- a hover-only timestamp below the row.

The streaming cursor and thinking line are hidden after completion.

## Assistant text

Completed assistant text is displayed as normal assistant Markdown:

- Markdown is selectable after the turn is done.
- Bare `http://` and `https://` links are linkified for Markdown rendering.
- Code blocks use the normal Markdown/code styling path.
- Image/file artifact links can be rendered as inline artifact links or previews when detected by the conversation element renderer.

The copy button copies only text elements from the assistant response. Tool rows, ask prompts, and other non-text elements are not included in the copied response text.

## Tool activity summary in the chat UI

If the turn used tools, the chat displays a compact activity row. The row summarizes the latest relevant tool, overall status, and file-change totals when available.

Collapsed labels are built from these parts when present:

- latest tool label;
- total tool count, for example `3 tools`;
- changed-file count, for example `2 files changed`;
- line totals, for example `+24 -8`;
- status: `running`, `failed`, or `success`.

Example collapsed labels:

```text
Edit file · 1 file changed · +12 -3 · success
Bash · 4 tools · success
2 files changed · +45 -10 · success
```

The activity row can be expanded when it has details. Expanded details may show:

- individual tool rows;
- friendly tool details;
- changed files, capped in the visible list;
- added and removed line counts per changed file;
- artifact links that can be opened or shown in review;
- local preview URLs detected from tool input/output;
- image references detected from tool input/output.

If the latest turn has revert/reapply controls, the activity row shows an undo/redo button. The button tooltip is `Undo latest turn changes` or `Reapply latest turn changes`; while busy it shows `Applying latest turn patch`.

## Where the summary appears

The chat UI chooses the summary placement based on the message contents:

1. **Tool elements are present and there is one tool loop**  
   The turn summary is attached to the tool activity group in the normal conversation element flow.

2. **No visible tool elements, but a turn diff summary exists**  
   A standalone activity summary is displayed below the assistant content.

3. **Tool elements exist across multiple tool loops**  
   The UI avoids attaching one diff summary to a single tool group and may render a standalone summary when the turn has changes.

4. **No tools and no file-change summary**  
   No tool activity summary is displayed.

## Changed files in the chat UI

The Flutter chat summary uses `TurnToolSummary` data when it is available. A summary can come from runtime payload fields such as:

- `turnSummary` / `turn_summary`;
- `turnDiff` / `turn_diff`;
- `diffSummary` / `diff_summary`;
- `gitDiffSummary` / `git_diff_summary`;
- `changedFiles` / `changed_files`;
- `gitDiff`, `git_diff`, `diff`, or `rawDiff`.

Changed files are merged by path. The UI keeps up to 12 changed file summaries in the model and shows the first visible subset in the expanded activity row. Each file row displays:

```text
path/to/file.ext    +added    -removed
```

## Terminal-style post-turn summary

The Go TUI can render a compact card after a completed turn. It has this shape:

```text
╭─ Turn summary
│  Assistant <short assistant text summary>
│  Tools     <tool chips>
│  Changed   <artifact/file summary>
│  Cost      <cost, when non-trivial>
╰─ Done
```

Rules for this terminal-style card:

- It is not rendered when there are no assistant messages.
- It is not rendered when there are no tool calls and no assistant text summary.
- Assistant text is whitespace-compacted and truncated to 140 runes.
- Tool calls are counted by tool name and displayed as short chips.
- Repeated tools show a multiplier, for example `bash ×2`.
- Cost is shown only when `CostDelta > 0.0001`.
- The final line always says `Done` when the card is rendered.

Tool chip labels are shortened for common tool names:

| Tool name | Display label |
| --- | --- |
| `str_replace_editor`, `str_replace_based_edit_tool` | `edit` |
| `bash`, `shell`, `run_shell_command` | `bash` |
| `read_file`, `view_file` | `read` |
| `write_file`, `create_file`, `edit_file` | `write` |
| `glob_search` | `glob` |
| `grep_search` | `grep` |
| `list_directory` | `ls` |
| `web_search` | `search` |
| `web_fetch`, `fetch_url` | `fetch` |

## Changed line in the terminal-style summary

The terminal-style summary filters changed paths before display. It shows artifact-oriented paths only:

- URLs beginning with `http://` or `https://`;
- paths under `docs/` or `documentation/`;
- Markdown files: `.md`, `.markdown`, `.mdown`, `.mdx`;
- image files: `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.svg`, `.bmp`, `.ico`, `.tif`, `.tiff`, `.avif`;
- document files: `.pdf`, `.txt`, `.rtf`, `.doc`, `.docx`, `.ppt`, `.pptx`, `.xls`, `.xlsx`, `.csv`.

If no artifact-oriented paths remain after filtering, the line displays:

```text
Changed   No file edits
```

If artifact paths are present, the line displays the count and up to three basenames:

```text
Changed   2 files (README.md, screenshot.png)
Changed   5 files (README.md, docs.md, image.png, +2 more)
```

## Done-state checklist

After a turn completes, a correct conversation display should satisfy these expectations:

- the assistant row no longer shows the streaming cursor;
- the assistant status line indicates completion;
- assistant text is selectable;
- the response copy button appears only when there is copyable text;
- tool activity is summarized when tools or turn diff data exist;
- changed files show added/removed counts when diff data is available;
- undo/reapply controls appear only for the latest turn when a patch can be applied;
- the hover timestamp remains available below the message;
- the terminal-style card, when used, ends with `Done`.
