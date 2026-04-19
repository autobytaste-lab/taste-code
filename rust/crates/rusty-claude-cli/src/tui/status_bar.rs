use std::io::{self, Write};

use crossterm::cursor::{MoveTo, RestorePosition, SavePosition};
use crossterm::execute;
use crossterm::queue;
use crossterm::style::{Color, Print, ResetColor, SetForegroundColor};
use crossterm::terminal::{size, Clear, ClearType};

/// Reserve the bottom row for the status bar by setting the terminal scroll region
/// to all rows except the last. Call once at startup when stdout is a terminal.
///
/// DECSTBM (`\x1b[Pt;Pbr`) resets the cursor to (0,0) in most terminals, so we
/// save and restore the cursor position around the escape sequence to avoid jumping
/// to the top of the screen and overwriting existing terminal content.
pub fn setup_scroll_region(out: &mut impl Write) -> io::Result<()> {
    let (_, rows) = size().unwrap_or((80, 24));
    if rows < 2 {
        return Ok(());
    }
    // Save cursor, set scroll region (ANSI CSI Ps;Ps r), restore cursor.
    execute!(out, SavePosition)?;
    write!(out, "\x1b[1;{}r", rows - 1)?;
    execute!(out, RestorePosition)?;
    out.flush()
}

/// Restore the terminal scroll region to the full screen. Call on exit.
pub fn teardown_scroll_region(out: &mut impl Write) -> io::Result<()> {
    write!(out, "\x1b[r")?;
    out.flush()
}

/// Persistent one-line status bar rendered on the terminal's bottom row (repl).
///
/// Layout: `model:…  tokens:…[/budget]  cost:…  session:…  branch:…` — truncated
/// right-to-left when the terminal is narrow.
#[derive(Debug, Clone)]
pub struct StatusBar {
    pub model: String,
    pub input_tokens: u32,
    pub output_tokens: u32,
    pub token_budget: Option<u32>,
    pub cost_usd: f64,
    pub session_id: String,
    pub git_branch: Option<String>,
}

impl Default for StatusBar {
    fn default() -> Self {
        Self {
            model: "unknown".to_string(),
            input_tokens: 0,
            output_tokens: 0,
            token_budget: None,
            cost_usd: 0.0,
            session_id: String::new(),
            git_branch: None,
        }
    }
}

impl StatusBar {
    #[must_use]
    pub fn total_tokens(&self) -> u32 {
        self.input_tokens.saturating_add(self.output_tokens)
    }

    /// Plain-text line for tests and width fitting (no ANSI).
    #[must_use]
    pub fn format_plain(&self, max_width: usize) -> String {
        let mut show_branch = self.git_branch.is_some();
        let mut short_session = false;
        let mut show_budget = self.token_budget.is_some();
        loop {
            let session = self.session_display(short_session);
            let line = self.compose_plain(show_branch, &session, show_budget);
            if line.chars().count() <= max_width {
                return line;
            }
            if show_branch {
                show_branch = false;
                continue;
            }
            if !short_session && self.session_id.chars().count() > 8 {
                short_session = true;
                continue;
            }
            if show_budget {
                show_budget = false;
                continue;
            }
            return truncate_chars(&line, max_width);
        }
    }

    fn session_display(&self, aggressive: bool) -> String {
        if self.session_id.is_empty() {
            return "—".to_string();
        }
        let count = self.session_id.chars().count();
        if aggressive {
            if count <= 6 {
                self.session_id.clone()
            } else {
                let prefix: String = self.session_id.chars().take(4).collect();
                format!("{prefix}…")
            }
        } else if count <= 12 {
            self.session_id.clone()
        } else {
            let prefix: String = self.session_id.chars().take(8).collect();
            format!("{prefix}…")
        }
    }

    fn compose_plain(&self, include_branch: bool, session: &str, include_budget: bool) -> String {
        let total = self.total_tokens();
        let tokens_body = if include_budget {
            match self.token_budget {
                Some(b) if b > 0 => format!("{}/{}", format_number(total), format_budget(b)),
                _ => format_number(total),
            }
        } else {
            format_number(total)
        };

        let mut parts = vec![
            format!("model:{}", self.model),
            format!("tokens:{tokens_body}"),
            format!("cost:{}", format_usd_short(self.cost_usd)),
            format!("session:{session}"),
        ];
        if include_branch {
            if let Some(ref b) = self.git_branch {
                parts.push(format!("branch:{b}"));
            }
        }
        parts.join("  ")
    }

    /// Save cursor → move to last row → draw → restore cursor.
    pub fn render(&self, out: &mut impl Write) -> io::Result<()> {
        let (cols, rows) = size().unwrap_or((80, 24));
        if rows == 0 || cols == 0 {
            return Ok(());
        }
        let max_width = cols as usize;
        let last_row = rows.saturating_sub(1);
        let plain = self.format_plain(max_width);

        queue!(
            out,
            SavePosition,
            MoveTo(0, last_row),
            Clear(ClearType::CurrentLine),
        )?;

        // Colored spans following the same plain layout (single pass: dim base + value highlights).
        self.queue_colored_spans(out, &plain)?;

        queue!(out, RestorePosition)?;
        out.flush()
    }

    fn queue_colored_spans(&self, out: &mut impl Write, plain: &str) -> io::Result<()> {
        // Walk `plain` segments by splitting on "  " and matching known prefixes.
        let segments: Vec<&str> = plain.split("  ").collect();
        for (i, seg) in segments.iter().enumerate() {
            if i > 0 {
                queue!(out, Print("  "))?;
            }
            if let Some(rest) = seg.strip_prefix("model:") {
                queue!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("model:"),
                    ResetColor,
                    SetForegroundColor(Color::Cyan),
                    Print(rest),
                    ResetColor,
                )?;
            } else if let Some(rest) = seg.strip_prefix("tokens:") {
                queue!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("tokens:"),
                    ResetColor,
                    SetForegroundColor(Color::Yellow),
                    Print(rest),
                    ResetColor,
                )?;
            } else if let Some(rest) = seg.strip_prefix("cost:") {
                queue!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("cost:"),
                    ResetColor,
                    SetForegroundColor(Color::Green),
                    Print(rest),
                    ResetColor,
                )?;
            } else if let Some(rest) = seg.strip_prefix("session:") {
                queue!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("session:"),
                    ResetColor,
                    SetForegroundColor(Color::Magenta),
                    Print(rest),
                    ResetColor,
                )?;
            } else if let Some(rest) = seg.strip_prefix("branch:") {
                queue!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("branch:"),
                    ResetColor,
                    SetForegroundColor(Color::Blue),
                    Print(rest),
                    ResetColor,
                )?;
            } else {
                queue!(out, SetForegroundColor(Color::Grey), Print(seg), ResetColor)?;
            }
        }
        Ok(())
    }
}

fn format_number(n: u32) -> String {
    let s = n.to_string();
    let mut out = String::new();
    for (i, c) in s.chars().rev().enumerate() {
        if i > 0 && i % 3 == 0 {
            out.push(',');
        }
        out.push(c);
    }
    out.chars().rev().collect()
}

fn format_budget(n: u32) -> String {
    if n >= 1_000_000 {
        format!("{}M", n / 1_000_000)
    } else if n >= 1_000 {
        format!("{}k", n / 1_000)
    } else {
        n.to_string()
    }
}

fn format_usd_short(cost: f64) -> String {
    if cost < 0.000_5 {
        "$0.00".to_string()
    } else {
        format!("${cost:.3}")
    }
}

fn truncate_chars(s: &str, max_width: usize) -> String {
    if s.chars().count() <= max_width {
        return s.to_string();
    }
    let take = max_width.saturating_sub(1);
    let mut out = String::new();
    for ch in s.chars().take(take) {
        out.push(ch);
    }
    out.push('…');
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn default_plain_contains_model_and_tokens() {
        let bar = StatusBar::default();
        let line = bar.format_plain(200);
        assert!(line.contains("model:unknown"));
        assert!(line.contains("tokens:0"));
    }

    #[test]
    fn full_line_with_branch_and_budget() {
        let bar = StatusBar {
            model: "claude-sonnet-4".to_string(),
            input_tokens: 12_000,
            output_tokens: 847,
            token_budget: Some(200_000),
            cost_usd: 0.042,
            session_id: "abc123def456".to_string(),
            git_branch: Some("main".to_string()),
        };
        let line = bar.format_plain(200);
        assert!(line.contains("model:claude-sonnet-4"));
        assert!(line.contains("tokens:12,847/200k"));
        assert!(line.contains("cost:$0.042"));
        assert!(line.contains("session:"));
        assert!(line.contains("branch:main"));
    }

    #[test]
    fn drops_branch_when_narrow() {
        let bar = StatusBar {
            model: "m".to_string(),
            input_tokens: 1,
            output_tokens: 0,
            token_budget: Some(200_000),
            cost_usd: 0.0,
            session_id: "sid".to_string(),
            git_branch: Some("very-long-branch-name".to_string()),
        };
        let wide = bar.format_plain(120);
        assert!(wide.contains("branch:"));
        let narrow = bar.format_plain(40);
        assert!(!narrow.contains("branch:"));
    }
}
