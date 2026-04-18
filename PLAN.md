# TUI Update Plan

Based on: `reference/claurst` (ratatui full-screen TUI) → `rust/crates/rusty-claude-cli`

## Current State

The current CLI is an **inline REPL** (no alternate-screen, no panes). All logic lives in a single 11,889-line `main.rs`. The render layer (`render.rs`, 641 LOC) does markdown-to-ANSI via `pulldown-cmark` + `syntect`, with a braille spinner and hardcoded color theme. Input is handled via `rustyline`.

The reference (`claurst`) is a **full-screen ratatui TUI** with 50+ modules: virtual-scrolled message list, overlay/dialog stacking, configurable keybindings, real-time status bar, rich theme system, mouse support, collapsible tool output, and more.

## Goal

Incrementally adopt Claurst's TUI architecture onto the current runtime — keeping the clean crate structure and tool/plugin/session systems intact — moving from inline REPL toward a first-class full-screen TUI.

---

## Phase 0 — Monolith Extraction (prerequisite)

**Why first:** All subsequent phases require clean module boundaries. The 11,889-line `main.rs` makes safe parallel edits impossible.

**Files to create** inside `rust/crates/rusty-claude-cli/src/`:

| New file | Content extracted from `main.rs` |
|---|---|
| `app.rs` | `LiveCli` struct + all `impl LiveCli` methods |
| `format.rs` | `/status`, `/config`, `/stats` report formatters |
| `session_mgr.rs` | Session list, switch, rename, resume, export logic |
| `slash_cmd.rs` | `handle_slash_command()` dispatch table |
| `tui/mod.rs` | Stub module for new TUI components |

**`main.rs` after:** ~100 lines — arg parsing, `LiveCli::new()`, REPL loop entry.

**Reference pattern:** Claurst's `src-rust/crates/tui/src/app.rs` holds the monolithic `App` struct; feature logic is spread across 50 sub-modules.

**Verification:** `cargo test --workspace` passes; behavior unchanged.

---

## Phase 1 — Status Bar

**What:** Persistent one-line status bar rendered at the bottom of every prompt, showing live context info.

**Content:**
```
 model:sonnet-4-6  tokens:12,847/200k  cost:$0.042  session:abc123  branch:main 
```

**Implementation plan:**

1. Add `StatusBar` struct in `src/tui/status_bar.rs`:
   ```rust
   pub struct StatusBar {
       pub model: String,
       pub input_tokens: u32,
       pub output_tokens: u32,
       pub token_budget: Option<u32>,
       pub cost_usd: f64,
       pub session_id: String,
       pub git_branch: Option<String>,
   }
   ```

2. Render after every response using `crossterm` directly (no ratatui yet):
   - Save cursor → move to last line → write colored spans → restore cursor
   - Terminal-width aware: truncate fields right-to-left if narrow

3. Refresh points: after each streamed response, after `/model`, after `/clear`, after session switch.

**Reference:** `reference/claurst/src-rust/crates/tui/src/render.rs` — `render_status_bar()` shows field layout and color choices. `theme_colors.rs` for the palette.

**Dependencies added:** none (crossterm already present).

---

## Phase 2 — Streaming Enhancements

### 2a — Remove artificial delay

`stream_markdown()` in `main.rs` calls `thread::sleep(Duration::from_millis(8))` per chunk. Delete it. Streaming speed should be network-bound, not artificially throttled.

### 2b — Thinking indicator

Currently "Reasoning…" shows as a generic spinner label. Add a distinct `ThinkingIndicator` state:

- While `streaming_thinking` is non-empty: render `◆ Thinking…` in dim color with elapsed time
- When thinking ends and text begins: replace with `◆ Thought for Xs` line (collapsed, fixed height)
- Show full thinking text only on demand (via `/thinking` toggle or `T` key)

**Reference:** `reference/claurst/src-rust/crates/tui/src/app.rs` fields `streaming_thinking`, `streaming_thinking_visible`, `streaming_thinking_expanded`.

### 2c — Incremental markdown rendering

Current: markdown accumulated in a buffer, rendered only when the full response arrives.

Target: render incrementally — flush visible paragraphs as they arrive, hold the trailing incomplete block in a buffer. This eliminates the blank-screen period during long responses.

**Implementation:**
- Add `StreamingRenderer` in `src/tui/streaming.rs`
- Buffer incoming text, flush on `\n\n` (paragraph boundary)
- Track if last flushed block ended cleanly; re-render the last partial block in place using cursor movement

**Reference:** `reference/claurst/src-rust/crates/tui/src/messages/markdown.rs` — incremental markdown walker.

---

## Phase 3 — Tool Call Visualization

### 3a — Collapsible tool output

Large `bash` / `read` outputs currently flood the screen. Replace with:

```
┌─ bash ─────────────────────────────────────── ✓ 0.3s ─┐
│ $ cargo test --workspace                               │
│ (42 lines — press [e] to expand)                      │
└────────────────────────────────────────────────────────┘
```

- Default: show first 5 lines + "N lines hidden" footer
- `[e]` key or `/expand <n>` shows full output
- Error exits always show full output (no collapsing on failure)

**Implementation:**
- Add `ToolBlock` struct in `src/tui/tool_block.rs`
- Store full text + `expanded: bool` + exit code + duration
- `render_tool_block()` respects terminal width and `expanded`

**Reference:** `reference/claurst/src-rust/crates/tui/src/tasks_overlay.rs` — tool execution state; `messages/mod.rs` — `ToolUseBlock` rendering.

### 3b — Diff rendering

`/diff` currently prints raw text. Replace with side-by-side or unified colored diff:

- Added lines: green with `+` prefix
- Removed lines: red with `-` prefix  
- Context lines: dim
- Hunk headers: cyan bold

**Reference:** `reference/claurst/src-rust/crates/tui/src/diff_viewer.rs` — full diff render implementation to port directly.

### 3c — Syntax-highlighted tool results

`read` / `write` / `edit` file results: detect language from file extension, apply `syntect` highlighting. This matches what `/diff` and code blocks already do but extends it to inline file content blocks.

---

## Phase 4 — Slash Command Improvements

### 4a — Pager for long output

`/status`, `/config`, `/skills`, `/plugins`, `/memory` can exceed screen height. Add an inline pager:

- After rendering, if output > terminal height: pause with `-- (q to quit, ↑↓/j k to scroll) --`
- Uses `crossterm::terminal::disable_raw_mode` + raw mode toggle around the pager loop

**Reference:** `reference/claurst/src-rust/crates/tui/src/overlays.rs` — scroll state pattern.

### 4b — Session fuzzy picker

`/session list` currently prints a table. Replace with an interactive picker:

```
  ┌─ Sessions ─────────────────────────────────────┐
  │ > abc123  "Fix the auth bug"        2h ago      │
  │   def456  "Add streaming support"   yesterday   │
  │   ghi789  "Review PR #42"           3 days ago  │
  └────────────────────────────────────────────────┘
  Filter: _
```

- Arrow keys navigate, Enter selects, Esc cancels
- Type to filter by session name/ID

**Reference:** `reference/claurst/src-rust/crates/tui/src/session_browser.rs` — full picker state machine to adapt.

### 4c — `/search` command

Full-text search across current session messages:

```
/search <query>
```

- Highlights matches inline with surrounding context (3 lines each)
- Shows turn number and timestamp

**Reference:** `reference/claurst/src-rust/crates/tui/src/overlays.rs` — `GlobalSearchState`.

---

## Phase 5 — Color Theme System

Replace `ColorTheme` hardcoded struct with a named theme system.

**Themes to ship:**
- `dark` (current behavior — default)
- `light`
- `solarized`
- `catppuccin-mocha`

**Implementation:**
1. Move `ColorTheme` into `src/tui/theme.rs`
2. Add `ThemeRegistry` with named presets
3. Load active theme from config (`~/.claw.json` key `"theme": "dark"`)
4. `TerminalRenderer` takes `&ColorTheme` instead of constructing its own

**Config key:** `theme` (string, default `"dark"`)

**Reference:** `reference/claurst/src-rust/crates/tui/src/theme_colors.rs` — complete palette definitions to port.

---

## Phase 6 — Full-Screen ratatui TUI (optional `--tui` flag)

This is the largest phase. It adds a proper alternate-screen TUI, keeping the inline REPL as default.

**Activation:** `claude --tui` or config key `"tui_mode": true`.

### Layout

```
┌─ Status bar ───────────────────────────────────────────────────────────────┐
│ model:sonnet-4-6  tokens:12,847  cost:$0.042  session:abc123  branch:main  │
├─ Messages ─────────────────────────────────────────────────────────────────┤
│                                                                             │
│  You: how do I read a file in rust?                                        │
│                                                                             │
│  Claude:                                                                    │
│  Use `std::fs::read_to_string()` for the whole file, or `BufReader`        │
│  for line-by-line streaming:                                               │
│                                                                             │
│  ```rust                                                                    │
│  let content = fs::read_to_string("file.txt")?;                            │
│  ```                                                                        │
│                                                                             │
├─ Input ─────────────────────────────────────────────────────────────────── │
│ > _                                                                         │
├─ Hints ─────────────────────────────────────────────────────────────────── │
│ ^C quit  ^L clear  Tab complete  ↑↓ history  ? help                        │
└─────────────────────────────────────────────────────────────────────────── ┘
```

### New files under `src/tui/`:

| File | Responsibility |
|---|---|
| `tui_app.rs` | `TuiApp` state struct (ratatui analog of `App` in claurst) |
| `tui_render.rs` | `terminal.draw()` frame — layout, pane rendering |
| `tui_input.rs` | Raw key + mouse event → action dispatch |
| `prompt_input.rs` | Multi-line input widget (port from claurst `prompt_input.rs`) |
| `virtual_list.rs` | Virtual-scrolled message list (port from claurst `virtual_list.rs`) |
| `overlay.rs` | Overlay stacking enum + render dispatch |
| `help_overlay.rs` | Keybinding reference panel |
| `stats_dialog.rs` | Token/cost summary (port from claurst `stats_dialog.rs`) |

### Dependencies to add (`Cargo.toml`):
```toml
ratatui = "0.28"
# crossterm already present
```

### State machine:
- `TuiApp` holds `messages`, `input`, `scroll_offset`, `is_streaming`, `overlay: Option<Overlay>`, `theme`, `status_bar`
- Event loop: `crossterm::event::read()` → `handle_event()` → `TuiApp` mutation → `terminal.draw()`
- Async bridge: existing `ConversationRuntime` streams via `tokio::sync::mpsc` into TUI event queue

### Keybindings (default):

| Key | Action |
|---|---|
| `Enter` | Send message |
| `Ctrl-C` / `q` | Quit |
| `Ctrl-L` | Clear screen |
| `↑` / `↓` | Scroll messages |
| `Page Up/Down` | Fast scroll |
| `?` | Toggle help overlay |
| `Ctrl-S` | Show stats dialog |
| `Tab` | Complete slash command |
| `Esc` | Close overlay |

**Reference:** `reference/claurst/src-rust/crates/tui/src/` — entire `tui` crate is the reference implementation. Port incrementally: `virtual_list.rs` first (pure widget), then `prompt_input.rs`, then `render.rs` layout skeleton, then overlays one by one.

---

## Dependency Summary

| Phase | New crates | Changed crates |
|---|---|---|
| 0 | none | `rusty-claude-cli` (restructure) |
| 1 | none | `rusty-claude-cli` |
| 2 | none | `rusty-claude-cli` |
| 3 | none | `rusty-claude-cli` |
| 4 | none | `rusty-claude-cli` |
| 5 | none | `rusty-claude-cli` |
| 6 | `ratatui = "0.28"` | `rusty-claude-cli` |

---

## Verification Checkpoints

Each phase must pass before the next begins:

```bash
# From rust/
cargo fmt
cargo clippy --workspace --all-targets -- -D warnings
cargo test --workspace
```

Plus manual smoke test:
- Start a session, send a message, verify streaming renders correctly
- Run `/status`, `/diff`, `/session list` — check new formatting
- `--tui` flag (Phase 6): enter and exit cleanly, no terminal corruption

---

## Out of Scope

- Mascot animation (`rustle.rs` equivalent) — skip, adds no function
- Kitty image protocol (`kitty_image.rs`) — skip unless image attachment use case confirmed
- Voice capture — skip
- Feedback survey / upsell dialogs — skip
- Session branching UI — skip (backend already supports branching; CLI flag is sufficient)

---

## File Reference Map

| This project | Claurst reference |
|---|---|
| `src/tui/status_bar.rs` | `src-rust/crates/tui/src/render.rs` → `render_status_bar()` |
| `src/tui/tool_block.rs` | `src-rust/crates/tui/src/tasks_overlay.rs` |
| `src/tui/diff_viewer.rs` | `src-rust/crates/tui/src/diff_viewer.rs` |
| `src/tui/theme.rs` | `src-rust/crates/tui/src/theme_colors.rs` |
| `src/tui/virtual_list.rs` | `src-rust/crates/tui/src/virtual_list.rs` |
| `src/tui/prompt_input.rs` | `src-rust/crates/tui/src/prompt_input.rs` |
| `src/tui/overlay.rs` | `src-rust/crates/tui/src/overlays.rs` |
| `src/tui/help_overlay.rs` | `src-rust/crates/tui/src/overlays.rs` → `HelpOverlay` |
| `src/tui/stats_dialog.rs` | `src-rust/crates/tui/src/stats_dialog.rs` |
| `src/tui/session_picker.rs` | `src-rust/crates/tui/src/session_browser.rs` |
| `src/tui/tui_app.rs` | `src-rust/crates/tui/src/app.rs` |
| `src/tui/tui_render.rs` | `src-rust/crates/tui/src/render.rs` |
| `src/tui/tui_input.rs` | `src-rust/crates/tui/src/input.rs` |
