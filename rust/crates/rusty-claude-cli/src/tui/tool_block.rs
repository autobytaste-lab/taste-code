//! Bordered, collapsible tool output (Phase 3a).

use std::path::Path;
use std::sync::atomic::{AtomicBool, Ordering};

use crossterm::terminal;

use crate::render::visible_width_cells;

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

const BORDER: &str = "\x1b[38;5;245m";
const RESET: &str = "\x1b[0m";
const TITLE: &str = "\x1b[1;36m";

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

/// Render a boxed tool section: title row, optional meta line, body (optionally collapsed).
#[must_use]
pub fn render_tool_frame(
    tool_name: &str,
    status_right: &str,
    meta_line: Option<&str>,
    body: &str,
    total_lines: usize,
    expand_body: bool,
) -> String {
    let width = terminal_frame_width();
    let mut out = String::new();

    let left = format!("{BORDER}╭─ {TITLE}{tool_name}{RESET}{BORDER} ─{RESET}");
    let right = format!("{BORDER}─ {status_right} ─╮{RESET}");
    let left_w = visible_width_cells(&left);
    let right_w = visible_width_cells(&right);
    let fill = width.saturating_sub(left_w + right_w);
    let fill_s: String = "─".repeat(fill.max(1));

    out.push_str(&left);
    out.push_str(&fill_s);
    out.push_str(&right);
    out.push('\n');

    if let Some(meta) = meta_line {
        if !meta.is_empty() {
            out.push_str(BORDER);
            out.push('│');
            out.push(' ');
            out.push_str(meta);
            out.push(' ');
            out.push('│');
            out.push_str(RESET);
            out.push('\n');
        }
    }

    let show_all = expand_body || total_lines <= PREVIEW_LINE_COUNT;
    let body_lines: Vec<&str> = body.lines().collect();
    let visible: &[&str] = if show_all {
        &body_lines[..]
    } else {
        &body_lines[..PREVIEW_LINE_COUNT.min(body_lines.len())]
    };

    for line in visible {
        out.push_str(BORDER);
        out.push('│');
        out.push(' ');
        out.push_str(line);
        out.push(' ');
        out.push('│');
        out.push_str(RESET);
        out.push('\n');
    }

    if !show_all && total_lines > PREVIEW_LINE_COUNT {
        let hidden = total_lines.saturating_sub(PREVIEW_LINE_COUNT);
        let footer = format!(
            "{BORDER}│{RESET}\x1b[2m ({hidden} lines hidden — /expand on or {CLAW_TOOL_EXPAND_ENV}=1; full text stays in the session.) \x1b[0m{BORDER}│{RESET}\n",
        );
        out.push_str(&footer);
    }

    let top_row = format!("{left}{fill_s}{right}");
    let top_cells = visible_width_cells(&top_row);
    let bottom_fill = "─".repeat(top_cells.saturating_sub(2).max(8));
    out.push_str(BORDER);
    out.push('╰');
    out.push_str(&bottom_fill);
    out.push('╯');
    out.push_str(RESET);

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
        let frame = render_tool_frame(
            "bash",
            "✓",
            Some("$ echo"),
            &body,
            12,
            false,
        );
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
