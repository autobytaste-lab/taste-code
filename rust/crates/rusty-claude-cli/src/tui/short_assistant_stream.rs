//! Compact/short assistant streaming display (Phase 8).
//!
//! Instead of rendering full markdown blocks inline, this mode shows:
//!   - Assistant text as bullet-point summaries with `⏺` marker
//!   - Tool call summaries on indented lines below each assistant message
//!   - A "(ctrl+o to expand)" hint on tool summary lines
//!
//! Example output:
//! ```text
//! ⏺ Let me check the test around line 1712 and the structure of the loop more carefully.
//!         Read 1 file (ctrl+o to expand)
//! ⏺ Now I have a complete picture. Let me look at the run_turn loop section around line 342-370 to plan the fix:
//!         Searched for 1 pattern, read 1 file (ctrl+o to expand)
//! ```

use std::io::{self, Write};

use crossterm::cursor::{MoveToColumn, MoveUp};
use crossterm::queue;
use crossterm::terminal::{self, Clear, ClearType};
use unicode_width::UnicodeWidthChar;

/// Strip ANSI escape sequences and return the visual display width of a string.
fn ansi_stripped_width(s: &str) -> usize {
    let mut width = 0usize;
    let mut chars = s.chars();
    while let Some(ch) = chars.next() {
        if ch == '\x1b' {
            // Skip CSI sequence: ESC [ ... final-byte (0x40–0x7E)
            match chars.next() {
                Some('[') => {
                    for c in chars.by_ref() {
                        if ('\x40'..='\x7e').contains(&c) {
                            break;
                        }
                    }
                }
                // ESC 7, ESC 8, ESC M, etc. — single-char after ESC
                Some(_) => {}
                None => {}
            }
        } else {
            width += UnicodeWidthChar::width(ch).unwrap_or(0);
        }
    }
    width
}

/// Count the visual rows a block string will occupy given terminal column width.
/// Accounts for ANSI escape sequences (which have zero display width) and
/// Unicode character widths. Each logical line wraps every `cols` visible columns.
fn visual_line_count(block: &str, cols: u16) -> u16 {
    let cols = cols.max(1) as usize;
    let mut total: u16 = 0;
    for line in block.lines() {
        let w = ansi_stripped_width(line);
        // A blank line still occupies one row.
        let rows = ((w.max(1) - 1) / cols + 1) as u16;
        total = total.saturating_add(rows);
    }
    total.max(1)
}

/// ANSI color for the bullet marker (orange ⏺).
const BULLET_COLOR: &str = "\x1b[38;5;208m";
/// ANSI reset.
const RESET: &str = "\x1b[0m";
/// Dim style for tool summary text.
const DIM: &str = "\x1b[2m";

/// A single assistant message with its associated tool calls.
#[derive(Debug, Clone)]
pub struct ShortAssistantMessage {
    /// The assistant's text (first N characters as a summary).
    pub text: String,
    /// Tool call summaries that occurred during this message.
    pub tools: Vec<ShortToolSummary>,
}

/// A compact summary of a tool call.
#[derive(Debug, Clone)]
pub struct ShortToolSummary {
    /// Display name (e.g., "Read", "Write", "Bash").
    pub display_name: String,
    /// Human-readable summary like "src/main.rs" or "grep `pattern` in .".
    pub summary: String,
}

/// Renders a short assistant message line.
pub fn render_short_message(msg: &ShortAssistantMessage) -> String {
    let text = msg.text.trim();
    if text.is_empty() {
        return String::new();
    }
    // Truncate long messages to keep the display compact.
    let max_text_len: usize = 120;
    let display_text = if text.chars().count() > max_text_len {
        let truncated: String = text.chars().take(max_text_len).collect();
        format!("{truncated}…")
    } else {
        text.to_string()
    };
    format!("{BULLET_COLOR}⏺{RESET} {display_text}")
}

/// Renders a tool summary line (indented below the assistant message).
pub fn render_short_tool(tool: &ShortToolSummary) -> String {
    let indent = "        "; // 8 spaces to align under the bullet text
    let body = if tool.summary.is_empty() {
        tool.display_name.clone()
    } else {
        format!("{} {}", tool.display_name, tool.summary)
    };
    format!("{indent}{DIM}{body} (ctrl+o to expand){RESET}")
}

/// Renders a full short assistant block (message + tools).
pub fn render_short_block(msg: &ShortAssistantMessage) -> String {
    let mut lines = Vec::new();
    if !msg.text.trim().is_empty() {
        lines.push(render_short_message(msg));
    }
    for tool in &msg.tools {
        lines.push(render_short_tool(tool));
    }
    lines.join("\n")
}

/// Stateful renderer that manages cursor position and incremental output
/// for the short assistant display mode.
#[derive(Debug, Default)]
pub struct ShortAssistantStream {
    /// Whether we have saved a cursor position for in-place updates.
    saved: bool,
    /// Lines already rendered (for clearing/redrawing).
    rendered_lines: u16,
}

impl ShortAssistantStream {
    pub fn new() -> Self {
        Self::default()
    }

    /// Render a complete short assistant block and flush.
    pub fn render_block<W: Write>(
        &mut self,
        msg: &ShortAssistantMessage,
        out: &mut W,
    ) -> io::Result<()> {
        let block = render_short_block(msg);
        if block.is_empty() {
            return Ok(());
        }

        // Move up by the number of previously rendered lines, then clear downward
        // to erase the old block before rewriting. Using MoveUp instead of
        // RestorePosition keeps us scroll-safe: the cursor moves relative to its
        // current row rather than jumping to a fixed screen coordinate.
        if self.saved && self.rendered_lines > 0 {
            queue!(
                out,
                MoveUp(self.rendered_lines),
                MoveToColumn(0),
                Clear(ClearType::FromCursorDown)
            )?;
        }

        let term_cols = terminal::size().map(|(w, _)| w).unwrap_or(80);
        let line_count = visual_line_count(&block, term_cols);
        if !self.saved {
            self.saved = true;
        }

        writeln!(out, "{block}")?;
        out.flush()?;

        self.rendered_lines = line_count;
        Ok(())
    }

    /// Finalize: commit the rendered block and leave cursor on the next line.
    pub fn finalize<W: Write>(
        &mut self,
        msg: &ShortAssistantMessage,
        out: &mut W,
    ) -> io::Result<()> {
        self.render_block(msg, out)?;
        // render_block already ends with writeln, so cursor is already on the next line.
        self.saved = false;
        self.rendered_lines = 0;
        out.flush()
    }

    /// Clear any pending short stream output (e.g., on error or abort).
    pub fn clear<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        if self.saved && self.rendered_lines > 0 {
            queue!(
                out,
                MoveUp(self.rendered_lines),
                MoveToColumn(0),
                Clear(ClearType::FromCursorDown)
            )?;
        }
        self.saved = false;
        self.rendered_lines = 0;
        out.flush()
    }

    /// Tick for animation (no-op for short stream mode — it's static).
    pub fn tick<W: Write>(&mut self, _out: &mut W) -> io::Result<()> {
        Ok(())
    }

    #[must_use]
    pub fn is_active(&self) -> bool {
        self.saved
    }
}

/// Build a ShortAssistantMessage from assistant text and tool call info.
pub fn build_short_message(
    text: &str,
    tool_name: Option<&str>,
    tool_input: Option<&str>,
) -> ShortAssistantMessage {
    let tools = match (tool_name, tool_input) {
        (Some(name), Some(input)) => vec![build_short_tool_summary(name, input)],
        _ => Vec::new(),
    };

    // Use the first visible line of text as the summary.
    let display_text = if text.is_empty() {
        String::new()
    } else {
        text.lines()
            .find(|l| !l.trim().is_empty())
            .unwrap_or(text)
            .trim()
            .to_string()
    };

    ShortAssistantMessage {
        text: display_text,
        tools,
    }
}

/// Build a short tool summary from tool name and input JSON.
pub fn build_short_tool_summary(name: &str, input: &str) -> ShortToolSummary {
    let display_name = match name {
        "bash" | "Bash" | "run_shell_command" => "Bash",
        "read_file" | "Read" => "Read",
        "write_file" | "Write" => "Write",
        "edit_file" | "Edit" => "Update",
        "glob_search" | "Glob" => "Glob",
        "grep_search" | "Grep" => "Grep",
        "web_search" | "WebSearch" => "WebSearch",
        "web_fetch" | "fetch_url" | "WebFetch" => "WebFetch",
        "TodoWrite" => "Todos",
        other => other,
    };

    let summary = parse_tool_summary(name, input);

    ShortToolSummary {
        display_name: display_name.to_string(),
        summary,
    }
}

/// Parse tool input JSON to produce a human-readable summary string.
fn parse_tool_summary(name: &str, input: &str) -> String {
    let parsed: serde_json::Value = match serde_json::from_str(input) {
        Ok(v) => v,
        Err(_) => return String::new(),
    };

    match name {
        "bash" | "Bash" | "run_shell_command" => {
            let command = parsed
                .get("command")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            if command.is_empty() {
                String::new()
            } else {
                truncate_for_summary(command.trim(), 100)
            }
        }
        "read_file" | "Read" | "write_file" | "Write" | "edit_file" | "Edit" => {
            extract_tool_path(&parsed)
        }
        "glob_search" | "Glob" => {
            let pattern = parsed
                .get("pattern")
                .and_then(|v| v.as_str())
                .unwrap_or("?");
            let scope = parsed.get("path").and_then(|v| v.as_str()).unwrap_or(".");
            format!("`{pattern}` in {scope}")
        }
        "grep_search" | "Grep" => {
            let pattern = parsed
                .get("pattern")
                .and_then(|v| v.as_str())
                .unwrap_or("?");
            let scope = parsed.get("path").and_then(|v| v.as_str()).unwrap_or(".");
            format!("`{pattern}` in {scope}")
        }
        "web_search" | "WebSearch" => parsed
            .get("query")
            .and_then(|v| v.as_str())
            .map_or_else(String::new, |q| truncate_for_summary(q, 100)),
        _ => String::new(),
    }
}

/// Extract file path from tool input JSON.
fn extract_tool_path(parsed: &serde_json::Value) -> String {
    parsed
        .get("file")
        .or_else(|| parsed.get("filePath"))
        .or_else(|| parsed.get("path"))
        .and_then(|v| v.as_str())
        .unwrap_or("?")
        .to_string()
}

/// Truncate a string to the given character limit with ellipsis.
fn truncate_for_summary(value: &str, limit: usize) -> String {
    let mut chars = value.chars();
    let truncated = chars.by_ref().take(limit).collect::<String>();
    if chars.next().is_some() {
        format!("{truncated}…")
    } else {
        truncated
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn renders_short_message_with_bullet() {
        let msg = ShortAssistantMessage {
            text: "Let me check the test around line 1712".to_string(),
            tools: vec![],
        };
        let rendered = render_short_message(&msg);
        assert!(rendered.contains("⏺"));
        assert!(rendered.contains("Let me check the test around line 1712"));
    }

    #[test]
    fn renders_short_tool_summary() {
        let tool = ShortToolSummary {
            display_name: "Read".to_string(),
            summary: "src/main.rs".to_string(),
        };
        let rendered = render_short_tool(&tool);
        assert!(rendered.contains("Read src/main.rs"));
        assert!(rendered.contains("(ctrl+o to expand)"));
    }

    #[test]
    fn renders_full_block_with_message_and_tools() {
        let msg = ShortAssistantMessage {
            text: "Let me check the test".to_string(),
            tools: vec![ShortToolSummary {
                display_name: "Read".to_string(),
                summary: "src/main.rs".to_string(),
            }],
        };
        let rendered = render_short_block(&msg);
        assert!(rendered.contains("⏺"));
        assert!(rendered.contains("Let me check the test"));
        assert!(rendered.contains("Read src/main.rs"));
    }

    #[test]
    fn truncates_long_messages() {
        let long_text = "a".repeat(200);
        let msg = ShortAssistantMessage {
            text: long_text.clone(),
            tools: vec![],
        };
        let rendered = render_short_message(&msg);
        assert!(rendered.ends_with("…"));
    }

    #[test]
    fn builds_short_tool_summary_from_read_file() {
        let summary = build_short_tool_summary("read_file", r#"{"path": "src/main.rs"}"#);
        assert_eq!(summary.display_name, "Read");
        assert_eq!(summary.summary, "src/main.rs");
    }

    #[test]
    fn builds_short_tool_summary_from_bash() {
        let summary = build_short_tool_summary("bash", r#"{"command": "cargo test"}"#);
        assert_eq!(summary.display_name, "Bash");
        assert_eq!(summary.summary, "cargo test");
    }

    #[test]
    fn builds_short_tool_summary_from_grep() {
        let summary = build_short_tool_summary("grep_search", r#"{"pattern": "foo", "path": "."}"#);
        assert_eq!(summary.display_name, "Grep");
        assert!(summary.summary.contains("foo"));
    }

    #[test]
    fn builds_short_message_with_single_tool() {
        let msg = build_short_message(
            "Let me check the test around line 1712",
            Some("read_file"),
            Some(r#"{"path": "src/test.rs"}"#),
        );
        assert_eq!(msg.text, "Let me check the test around line 1712");
        assert_eq!(msg.tools.len(), 1);
        assert_eq!(msg.tools[0].display_name, "Read");
    }

    #[test]
    fn short_stream_render_block_works() {
        let mut stream = ShortAssistantStream::new();
        let mut out = Vec::new();
        let msg = ShortAssistantMessage {
            text: "Hello".to_string(),
            tools: vec![],
        };
        stream.render_block(&msg, &mut out).unwrap();
        let output = String::from_utf8_lossy(&out);
        assert!(output.contains("⏺"));
        assert!(output.contains("Hello"));
    }

    #[test]
    fn empty_message_returns_empty_string() {
        let msg = ShortAssistantMessage {
            text: String::new(),
            tools: vec![],
        };
        assert_eq!(render_short_message(&msg), "");
    }

    #[test]
    fn tool_summary_without_path_shows_question_mark() {
        let summary = build_short_tool_summary("read_file", "{}");
        assert_eq!(summary.summary, "?");
    }

    #[test]
    fn visual_line_count_single_short_line() {
        assert_eq!(visual_line_count("hello", 80), 1);
    }

    #[test]
    fn visual_line_count_wraps_long_line() {
        let long = "a".repeat(121);
        assert_eq!(visual_line_count(&long, 80), 2);
    }

    #[test]
    fn visual_line_count_ignores_ansi_codes() {
        // ANSI color codes should not count toward display width
        let colored = format!("\x1b[38;5;208m⏺\x1b[0m {}", "a".repeat(80));
        // "⏺ " (2 wide) + 80 'a' = 82 display cols → 2 rows at width 80
        assert_eq!(visual_line_count(&colored, 80), 2);
    }

    #[test]
    fn visual_line_count_multi_logical_line() {
        let block = format!("{}\n{}", "a".repeat(80), "b".repeat(40));
        assert_eq!(visual_line_count(&block, 80), 2);
    }

    #[test]
    fn ansi_stripped_width_plain() {
        assert_eq!(ansi_stripped_width("hello"), 5);
    }

    #[test]
    fn ansi_stripped_width_strips_csi() {
        assert_eq!(ansi_stripped_width("\x1b[38;5;208mhi\x1b[0m"), 2);
    }
}
