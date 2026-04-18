//! Bordered, collapsible tool output (Phase 3a).

use std::fmt::Write as FmtWrite;
use std::path::Path;
use std::sync::atomic::{AtomicBool, Ordering};

use crossterm::terminal;

const PREVIEW_LINE_COUNT: usize = 5;
const CLAW_TOOL_EXPAND_ENV: &str = "CLAW_TOOL_EXPAND";

static SESSION_EXPAND_TOOLS: AtomicBool = AtomicBool::new(false);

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

const DIM: &str = "\x1b[2m";
const RESET: &str = "\x1b[0m";
const GREY: &str = "\x1b[38;5;245m";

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

/// Render a compact tool section: header line, optional meta line, body (optionally collapsed).
#[must_use]
pub fn render_tool_frame(
    tool_name: &str,
    status_right: &str,
    meta_line: Option<&str>,
    body: &str,
    total_lines: usize,
    expand_body: bool,
) -> String {
    let mut out = String::new();

    // Header: "  toolname  status"
    out.push_str(GREY);
    out.push_str("  ");
    out.push_str(tool_name);
    out.push_str(RESET);
    if !status_right.is_empty() {
        let _ = write!(out, "  {DIM}{status_right}{RESET}");
    }
    out.push('\n');

    if let Some(meta) = meta_line.filter(|m| !m.is_empty()) {
        let _ = writeln!(out, "  {DIM}{meta}{RESET}");
    }

    let show_all = expand_body || total_lines <= PREVIEW_LINE_COUNT;
    let body_lines: Vec<&str> = body.lines().collect();
    let visible: &[&str] = if show_all {
        &body_lines[..]
    } else {
        &body_lines[..PREVIEW_LINE_COUNT.min(body_lines.len())]
    };

    for line in visible {
        out.push_str("  ");
        out.push_str(line);
        out.push('\n');
    }

    if !show_all && total_lines > PREVIEW_LINE_COUNT {
        let hidden = total_lines.saturating_sub(PREVIEW_LINE_COUNT);
        let _ = writeln!(out, "{DIM}  ... {hidden} lines hidden{RESET}");
    }

    out
}

#[cfg(test)]
mod tests {
    use super::render_tool_frame;
    use crate::render::visible_width_cells;

    #[test]
    fn collapsed_frame_shows_footer() {
        let body = (0..12)
            .map(|i| format!("line{i}"))
            .collect::<Vec<_>>()
            .join("\n");
        let frame = render_tool_frame("bash", "✓", Some("$ echo"), &body, 12, false);
        assert!(frame.contains("line0"));
        assert!(frame.contains("line4"));
        assert!(!frame.contains("line11"));
        assert!(frame.contains("lines hidden"));
    }

    #[test]
    fn visible_width_ignores_ansi() {
        let s = "\x1b[1mhi\x1b[0m".to_string();
        assert_eq!(visible_width_cells(&s), 2);
    }
}
