//! Bordered, collapsible tool output (Phase 3a).
//!
//! ## Per-block expand state
//!
//! Each tool block now tracks its own `expanded` flag independently of the global
//! session-level toggle. This enables non-blocking component rendering — each block
//! can be expanded/collapsed without affecting others or requiring a full redraw.
//!
//! ## Overflow prevention
//!
//! - Lines exceeding width show "… (+N chars)" overflow indicator
//! - Hidden line counts are always visible when content is truncated

use std::collections::HashMap;
use std::fmt::Write as FmtWrite;
use std::path::Path;
use std::sync::atomic::{AtomicBool, Ordering};

use crossterm::terminal;

const PREVIEW_LINE_COUNT: usize = 5;
const CLAW_TOOL_EXPAND_ENV: &str = "CLAW_TOOL_EXPAND";

static SESSION_EXPAND_TOOLS: AtomicBool = AtomicBool::new(false);

/// Per-block expand state registry. Each tool block has a unique ID that maps to
/// its expanded/collapsed state. This enables independent per-block rendering without
/// blocking other components.
#[derive(Debug, Default)]
pub struct BlockExpandRegistry {
    states: HashMap<u64, bool>, // id -> expanded
}

impl BlockExpandRegistry {
    pub fn new() -> Self {
        Self::default()
    }

    /// Get the expand state for a block. Returns true if globally forced or per-block set.
    pub fn is_expanded(&self, block_id: u64) -> bool {
        self.states.get(&block_id).copied().unwrap_or(false) || session_expand_tools()
    }

    /// Toggle the expand state for a specific block. Returns the new value.
    pub fn toggle_block(&mut self, block_id: u64) -> bool {
        let next = !self.is_expanded(block_id);
        self.states.insert(block_id, next);
        next
    }

    /// Set expand state for a specific block.
    pub fn set_block(&mut self, block_id: u64, expanded: bool) {
        self.states.insert(block_id, expanded);
    }

    /// Clear all per-block states (e.g., on /clear).
    pub fn clear_all(&mut self) {
        self.states.clear();
    }
}

#[must_use]
pub fn env_force_expand_tools() -> bool {
    std::env::var(CLAW_TOOL_EXPAND_ENV)
        .ok()
        .as_deref()
        .is_some_and(|v| {
            v == "1" || v.eq_ignore_ascii_case("true") || v.eq_ignore_ascii_case("yes")
        })
}

#[must_use]
pub fn session_expand_tools() -> bool {
    SESSION_EXPAND_TOOLS.load(Ordering::Relaxed)
}

pub fn set_session_expand_tools(on: bool) {
    SESSION_EXPAND_TOOLS.store(on, Ordering::Relaxed);
}

/// Toggle session-local full tool bodies. Returns the new value.
#[must_use]
pub fn toggle_session_expand_tools() -> bool {
    let next = !SESSION_EXPAND_TOOLS.load(Ordering::Relaxed);
    SESSION_EXPAND_TOOLS.store(next, Ordering::Relaxed);
    next
}

/// When true, render the entire tool body (no 5-line preview).
#[must_use]
pub fn tools_show_full_body(is_tool_error: bool, command_exit_ok: bool) -> bool {
    is_tool_error || !command_exit_ok || env_force_expand_tools() || session_expand_tools()
}

#[must_use]
pub fn terminal_frame_width() -> usize {
    terminal::size()
        .map(|(cols, _)| usize::from(cols).max(24))
        .unwrap_or(80)
        .saturating_sub(2)
}

// ── ANSI helpers ─────────────────────────────────────────────────────────────

const DIM: &str = "\x1b[2m";
const RESET: &str = "\x1b[0m";
const GREY: &str = "\x1b[38;5;245m";

/// Orange bullet used for tool call headers: ⏺
pub const TOOL_BULLET: &str = "\x1b[38;5;208m⏺\x1b[0m";
/// Corner glyph used for tool result summary lines: ⎿
const RESULT_CORNER: &str = "⎿";

// ── Syntax token map ─────────────────────────────────────────────────────────

/// Map a file path extension to a `syntect` language token.
#[must_use]
pub fn syntax_token_for_path(path: &str) -> &'static str {
    let ext = Path::new(path)
        .extension()
        .and_then(|s| s.to_str())
        .unwrap_or("")
        .to_ascii_lowercase();
    match ext.as_str() {
        "rs" => "rust",
        "toml" => "toml",
        "md" | "mdx" => "markdown",
        "json" => "json",
        "jsonc" => "jsonc",
        "js" | "cjs" | "mjs" => "javascript",
        "ts" | "tsx" => "typescript",
        "jsx" => "jsx",
        "py" | "pyi" => "python",
        "go" => "go",
        "c" | "h" => "c",
        "cc" | "cpp" | "cxx" | "hpp" | "hh" => "cpp",
        "sh" | "bash" | "zsh" => "bash",
        "yaml" | "yml" => "yaml",
        "html" | "htm" => "html",
        "css" => "css",
        "scss" => "scss",
        "sql" => "sql",
        "xml" => "xml",
        "swift" => "swift",
        "kt" | "kts" => "kotlin",
        "java" => "java",
        "rb" => "ruby",
        "php" => "php",
        "cs" => "cs",
        "zig" => "zig",
        "lua" => "lua",
        "vim" => "vim",
        _ => "text",
    }
}

// ── Core renderer ─────────────────────────────────────────────────────────────

/// Render a tool result block in the Claude Code style.
///
/// Output format:
/// ```text
///   ⎿  {summary}
///      {body line}
///      ...
///      [... N lines hidden]
/// ```
///
/// `tool_name` is unused in the visual output (the call header `⏺ Name(args)`
/// is emitted separately by `format_tool_call_start`).  `status_right` and
/// `meta_line` are combined into the `⎿` summary line.
#[must_use]
pub fn render_tool_frame(
    _tool_name: &str,
    status_right: &str,
    meta_line: Option<&str>,
    body: &str,
    total_lines: usize,
    expand_body: bool,
) -> String {
    let mut out = String::new();

    // Build the ⎿ summary line from meta + status.
    let summary = build_summary(meta_line, status_right);
    let _ = writeln!(out, "  {DIM}{RESULT_CORNER}  {summary}{RESET}");

    let show_all = expand_body || total_lines <= PREVIEW_LINE_COUNT;
    let body_lines: Vec<&str> = body.lines().collect();
    let visible: &[&str] = if show_all {
        &body_lines
    } else {
        &body_lines[..PREVIEW_LINE_COUNT.min(body_lines.len())]
    };

    // Calculate max line width for overflow indicators
    let frame_width = terminal_frame_width().saturating_sub(6); // indent + borders

    for line in visible {
        out.push_str("     ");
        if line.chars().count() > frame_width {
            let truncated: String = line.chars().take(frame_width).collect();
            out.push_str(&truncated);
            let overflow_chars = line.chars().count() - frame_width;
            // Show visible overflow indicator with character count
            out.push_str(&format!("{DIM}… (+{overflow_chars}){RESET}"));
        } else {
            out.push_str(line);
        }
        out.push('\n');
    }

    if !show_all && total_lines > PREVIEW_LINE_COUNT {
        let hidden = total_lines.saturating_sub(PREVIEW_LINE_COUNT);
        // Show overflow indicator with character count estimate
        let est_chars: usize = body
            .lines()
            .skip(PREVIEW_LINE_COUNT)
            .map(|l| l.chars().count())
            .sum();
        let _ = writeln!(
            out,
            "{DIM}     … {hidden} lines hidden (~{est_chars} chars){RESET}"
        );
    }

    out
}

/// Render a numbered-diff block for file edits.
///
/// Output format:
/// ```text
///   ⎿  Removed 3 lines  (or "Added N lines", "Changed N lines", …)
///       1  context line
///       4 -removed line
///       4 +added line
/// ```
#[must_use]
pub fn render_diff_frame(summary: &str, hunks: &[DiffHunk], expand_body: bool) -> String {
    let mut out = String::new();
    let _ = writeln!(out, "  {DIM}{RESULT_CORNER}  {summary}{RESET}");

    let mut all_lines: Vec<DiffLine> = Vec::new();
    for hunk in hunks {
        let mut old_n = hunk.old_start;
        let mut new_n = hunk.new_start;
        for raw in &hunk.lines {
            match raw.chars().next() {
                Some('-') => {
                    all_lines.push(DiffLine {
                        kind: '-',
                        num: old_n,
                        content: raw[1..].to_owned(),
                    });
                    old_n += 1;
                }
                Some('+') => {
                    all_lines.push(DiffLine {
                        kind: '+',
                        num: new_n,
                        content: raw[1..].to_owned(),
                    });
                    new_n += 1;
                }
                _ => {
                    let text = raw.strip_prefix(' ').unwrap_or(raw.as_str());
                    all_lines.push(DiffLine {
                        kind: ' ',
                        num: old_n,
                        content: text.to_owned(),
                    });
                    old_n += 1;
                    new_n += 1;
                }
            }
        }
    }

    let total = all_lines.len();
    let show_all = expand_body || total <= PREVIEW_LINE_COUNT * 3;
    let visible = if show_all {
        &all_lines[..]
    } else {
        &all_lines[..PREVIEW_LINE_COUNT * 2]
    };

    for dl in visible {
        render_diff_line(&mut out, dl);
    }

    if !show_all && total > PREVIEW_LINE_COUNT * 2 {
        let hidden = total.saturating_sub(PREVIEW_LINE_COUNT * 2);
        // Show overflow indicator with character count estimate
        let est_chars: usize = all_lines
            .iter()
            .skip(PREVIEW_LINE_COUNT * 2)
            .map(|dl| dl.content.chars().count())
            .sum();
        let _ = writeln!(
            out,
            "{DIM}     … {hidden} lines hidden (~{est_chars} chars){RESET}"
        );
    }

    out
}

pub struct DiffHunk {
    pub old_start: usize,
    pub new_start: usize,
    pub lines: Vec<String>,
}

struct DiffLine {
    kind: char, // ' ', '-', '+'
    num: usize,
    content: String,
}

fn render_diff_line(out: &mut String, dl: &DiffLine) {
    const RED_BG: &str = "\x1b[48;2;60;0;0m";
    const GREEN_BG: &str = "\x1b[48;2;0;50;0m";
    const RED_FG: &str = "\x1b[38;2;255;130;130m";
    const GREEN_FG: &str = "\x1b[38;2;130;255;130m";
    const ERASE_EOL: &str = "\x1b[K";

    let num_str = format!("{:>6}", dl.num);
    match dl.kind {
        '-' => {
            let _ = writeln!(
                out,
                "{RED_BG}\x1b[2m{num_str}\x1b[0m{RED_BG}{RED_FG} -{}{ERASE_EOL}{RESET}",
                dl.content
            );
        }
        '+' => {
            let _ = writeln!(
                out,
                "{GREEN_BG}\x1b[2m{num_str}\x1b[0m{GREEN_BG}{GREEN_FG} +{}{ERASE_EOL}{RESET}",
                dl.content
            );
        }
        _ => {
            let _ = writeln!(out, "{DIM}{num_str}{RESET}  {GREY}{}{RESET}", dl.content);
        }
    }
}

// ── Helpers ───────────────────────────────────────────────────────────────────

fn build_summary(meta_line: Option<&str>, status_right: &str) -> String {
    match (meta_line.filter(|m| !m.is_empty()), status_right.trim()) {
        (Some(meta), "") => meta.to_string(),
        (None, status) if !status.is_empty() => status.to_string(),
        (Some(meta), status) => format!("{meta}  {status}"),
        _ => String::new(),
    }
}

// ── Tool call header ──────────────────────────────────────────────────────────

/// Format a tool call header line: `⏺ ToolName(args)`.
#[must_use]
pub fn format_tool_header(display_name: &str, args: &str) -> String {
    if args.is_empty() {
        format!("{TOOL_BULLET} \x1b[1m{display_name}\x1b[0m")
    } else {
        format!("{TOOL_BULLET} \x1b[1m{display_name}\x1b[0m{DIM}({args}){RESET}")
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::render::visible_width_cells;

    #[test]
    fn collapsed_frame_shows_ellipsis() {
        let body = (0..12)
            .map(|i| format!("line{i}"))
            .collect::<Vec<_>>()
            .join("\n");
        let frame = render_tool_frame("bash", "✓", Some("$ echo"), &body, 12, false);
        assert!(frame.contains("⎿"));
        assert!(frame.contains("$ echo"));
        assert!(frame.contains("line0"));
        assert!(frame.contains("hidden"));
    }

    #[test]
    fn diff_frame_colors_removed_lines() {
        let hunks = vec![DiffHunk {
            old_start: 1,
            new_start: 1,
            lines: vec![
                " context".to_string(),
                "-removed".to_string(),
                "+added".to_string(),
            ],
        }];
        let frame = render_diff_frame("Removed 1 line", &hunks, true);
        assert!(frame.contains("⎿"));
        assert!(frame.contains("Removed 1 line"));
        assert!(frame.contains("-removed"));
        assert!(frame.contains("+added"));
    }

    #[test]
    fn visible_width_ignores_ansi() {
        let s = "\x1b[1mhi\x1b[0m".to_string();
        assert_eq!(visible_width_cells(&s), 2);
    }

    #[test]
    fn tool_header_format() {
        let h = format_tool_header("Update", "src/main.rs");
        assert!(h.contains("⏺"));
        assert!(h.contains("Update"));
        assert!(h.contains("src/main.rs"));
    }

    #[test]
    fn block_expand_registry_tracks_per_block_state() {
        let mut registry = BlockExpandRegistry::new();

        // Initially not expanded (session-level is false)
        assert!(!registry.is_expanded(1));

        // Toggle specific block
        registry.toggle_block(1);
        assert!(registry.is_expanded(1));
        assert!(!registry.is_expanded(2)); // different block unaffected

        // Set another block
        registry.set_block(3, true);
        assert!(registry.is_expanded(3));

        // Clear all
        registry.clear_all();
        assert!(!registry.is_expanded(1));
        assert!(!registry.is_expanded(2));
        assert!(!registry.is_expanded(3));
    }

    #[test]
    fn block_expand_registry_respects_session_level() {
        let mut registry = BlockExpandRegistry::new();

        // Session level is false by default
        assert!(!registry.is_expanded(1));

        // Set session level to true
        set_session_expand_tools(true);
        assert!(registry.is_expanded(1));
        assert!(registry.is_expanded(2)); // all blocks expanded

        // Reset
        set_session_expand_tools(false);
    }

    #[test]
    fn tool_frame_overflow_indicator_shows_char_count() {
        let body = "a".repeat(200).to_string();
        let frame = render_tool_frame("bash", "✓", Some("$ echo"), &body, 1, true);
        // With expand_body=true, the long line should be shown with overflow indicator
        assert!(frame.contains("…"));
    }

    #[test]
    fn tool_frame_hidden_lines_show_char_estimate() {
        let body = (0..20)
            .map(|i| format!("line {}", i))
            .collect::<Vec<_>>()
            .join("\n");
        let frame = render_tool_frame("bash", "✓", Some("$ echo"), &body, 20, false);
        assert!(frame.contains("hidden"));
        assert!(frame.contains("chars"));
    }
}
