//! Compact post-turn summary rendered after each completed assistant turn (Phase 6).

use std::collections::BTreeMap;
use std::io::{self, Write};

use crossterm::style::{Color, Print, ResetColor, SetForegroundColor};
use crossterm::{execute, queue};

use runtime::{ContentBlock, TurnSummary};

const WRITE_TOOLS: &[&str] = &[
    "str_replace_editor",
    "str_replace_based_edit_tool",
    "write_file",
    "create_file",
    "edit_file",
];

/// Returns `true` if the tool name is known to modify files.
fn is_write_tool(name: &str) -> bool {
    let lower = name.to_ascii_lowercase();
    WRITE_TOOLS.iter().any(|w| lower.contains(w))
        || lower.contains("write")
        || lower.contains("edit")
        || lower.contains("create")
        || lower.contains("patch")
}

/// Extract a file path from a JSON tool-use input string.
fn extract_file_path(input: &str) -> Option<String> {
    let v: serde_json::Value = serde_json::from_str(input).ok()?;
    let obj = v.as_object()?;
    for key in &["path", "file_path", "filename", "filepath"] {
        if let Some(p) = obj.get(*key).and_then(|v| v.as_str()) {
            if !p.is_empty() {
                return Some(p.to_string());
            }
        }
    }
    None
}

/// Render a compact summary line (or nothing if the turn had no tool use).
pub fn render_turn_summary(
    summary: &TurnSummary,
    cost_delta: Option<f64>,
    out: &mut impl Write,
) -> io::Result<()> {
    // Collect tool counts and modified file paths.
    let mut tool_counts: BTreeMap<String, usize> = BTreeMap::new();
    let mut changed_files: Vec<String> = Vec::new();

    for msg in &summary.assistant_messages {
        for block in &msg.blocks {
            if let ContentBlock::ToolUse { name, input, .. } = block {
                *tool_counts.entry(name.clone()).or_insert(0) += 1;
                if is_write_tool(name) {
                    if let Some(path) = extract_file_path(input) {
                        if !changed_files.contains(&path) {
                            changed_files.push(path);
                        }
                    }
                }
            }
        }
    }

    if tool_counts.is_empty() {
        return Ok(());
    }

    // Format tool list: "bash(3), str_replace_editor(2)" or "bash" if count=1.
    let tools_str: String = tool_counts
        .iter()
        .map(|(name, &count)| {
            let short = shorten_tool_name(name);
            if count > 1 {
                format!("{short}({count})")
            } else {
                short.to_string()
            }
        })
        .collect::<Vec<_>>()
        .join(", ");

    queue!(
        out,
        SetForegroundColor(Color::DarkGrey),
        Print("  ↳ "),
        ResetColor,
        SetForegroundColor(Color::DarkGrey),
        Print(&tools_str),
        ResetColor,
    )?;

    if !changed_files.is_empty() {
        let n = changed_files.len();
        queue!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("  ·  "),
            ResetColor,
            SetForegroundColor(Color::Green),
            Print(n.to_string()),
            ResetColor,
            SetForegroundColor(Color::DarkGrey),
            Print(if n == 1 {
                " file changed"
            } else {
                " files changed"
            }),
            ResetColor,
        )?;

        // Show file names inline (up to 3).
        let names: Vec<&str> = changed_files
            .iter()
            .take(3)
            .map(|p| {
                p.rfind('/')
                    .or_else(|| p.rfind('\\'))
                    .map_or(p.as_str(), |i| &p[i + 1..])
            })
            .collect();
        let extra = changed_files.len().saturating_sub(3);
        let mut list = names.join(", ");
        if extra > 0 {
            use std::fmt::Write as _;
            let _ = write!(list, ", +{extra} more");
        }
        queue!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print(format!(" ({list})")),
            ResetColor,
        )?;
    }

    if let Some(cost) = cost_delta.filter(|&c| c > 0.000_1) {
        let cost_str = if cost < 0.01 {
            format!("${cost:.4}")
        } else {
            format!("${cost:.3}")
        };
        queue!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("  ·  "),
            Print(cost_str),
            ResetColor,
        )?;
    }

    execute!(out, Print("\n"), ResetColor)?;
    out.flush()
}

/// Map verbose tool names to a short display label.
fn shorten_tool_name(name: &str) -> &str {
    match name {
        "str_replace_editor" | "str_replace_based_edit_tool" => "edit",
        "bash" | "shell" | "run_shell_command" => "bash",
        "read_file" | "view_file" => "read",
        "write_file" | "create_file" | "edit_file" => "write",
        "glob_search" => "glob",
        "grep_search" => "grep",
        "list_directory" => "ls",
        "web_search" => "search",
        "web_fetch" | "fetch_url" => "fetch",
        other => other,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn extract_path_from_str_replace_input() {
        let input = r#"{"path": "src/main.rs", "old_str": "x", "new_str": "y"}"#;
        assert_eq!(extract_file_path(input), Some("src/main.rs".to_string()));
    }

    #[test]
    fn extract_returns_none_for_no_path() {
        let input = r#"{"command": "ls -la"}"#;
        assert_eq!(extract_file_path(input), None);
    }

    #[test]
    fn is_write_tool_matches_known_names() {
        assert!(is_write_tool("str_replace_editor"));
        assert!(is_write_tool("write_file"));
        assert!(!is_write_tool("bash"));
        assert!(!is_write_tool("grep_search"));
    }
}
