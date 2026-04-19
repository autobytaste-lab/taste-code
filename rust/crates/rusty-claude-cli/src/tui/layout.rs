//! Professional TUI layout with header, body (scrollable), and footer sections.
//!
//! - **Header**: Startup banner showing model, permission, branch, workspace,
//!   directory, session, auto-save path, and theme.
//! - **Body**: Scrollable task output area rendered inside a bordered box.
//! - **Footer**: Context-window progress bar, cost, session timer, and warnings/errors.

use std::io::{self, Write};
use std::time::{Duration, Instant};

use crossterm::cursor::{MoveTo, RestorePosition, SavePosition};
use crossterm::execute;
use crossterm::style::{Color, Print, ResetColor, SetBackgroundColor, SetForegroundColor};
use crossterm::terminal::{size, Clear, ClearType};

// ── Theme helpers ────────────────────────────────────────────────────────────

fn fg(out: &mut impl Write, color: Color) -> io::Result<()> {
    execute!(out, SetForegroundColor(color))
}

fn reset(out: &mut impl Write) -> io::Result<()> {
    execute!(out, ResetColor)
}

// ── Accent colors by section ─────────────────────────────────────────────────

/// Color used for header value highlights.
const HEADER_VALUE_COLOR: Color = Color::Cyan;
/// Color used for footer accent values (tokens, cost).
const FOOTER_VALUE_COLOR: Color = Color::Yellow;

// ── Header ───────────────────────────────────────────────────────────────────

/// Information displayed in the header section.
#[derive(Debug, Clone)]
pub struct HeaderInfo {
    pub model: String,
    pub permission_mode: String,
    pub branch: Option<String>,
    pub workspace: String,
    pub directory: String,
    pub session_id: String,
    pub auto_save_path: String,
    pub theme: String,
}

impl Default for HeaderInfo {
    fn default() -> Self {
        Self {
            model: "unknown".to_string(),
            permission_mode: "danger-full-access".to_string(),
            branch: None,
            workspace: "unknown".to_string(),
            directory: ".".to_string(),
            session_id: String::new(),
            auto_save_path: ".tastecode/sessions/<session-id>.jsonl".to_string(),
            theme: "dark".to_string(),
        }
    }
}

impl HeaderInfo {
    /// Render the header as a multi-line banner with borders.
    #[allow(clippy::too_many_lines)]
    pub fn render(&self, out: &mut impl Write) -> io::Result<()> {
        let (cols, _) = size().unwrap_or((80, 24));
        let width = cols.saturating_sub(2) as usize; // leave 1 char margin on each side

        // Top border
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("╭"),
            Print("─".repeat(width)),
            Print("╮\n"),
            ResetColor
        )?;

        // Title line
        let title = " TasteCode 🦞";
        let padding = width.saturating_sub(title.chars().count());
        execute!(
            out,
            SetForegroundColor(Color::Red),
            Print("│ "),
            Print(title),
            Print(" ".repeat(padding)),
            ResetColor
        )?;
        writeln!(out)?;

        // Separator
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("│"),
            Print("─".repeat(width)),
            Print("│\n"),
            ResetColor
        )?;

        // Info rows — two columns when space permits
        let branch_display = self
            .branch
            .as_ref()
            .map_or_else(|| "unknown".to_string(), Clone::clone);
        let left_items: &[(&str, &str)] = &[
            ("Model", &self.model),
            ("Permission", &self.permission_mode),
            ("Branch", &branch_display),
            ("Workspace", &self.workspace),
        ];
        let right_items: &[(&str, &str)] = &[
            ("Directory", &self.directory),
            ("Session", &self.session_id),
            ("Auto-save", &self.auto_save_path),
            ("Theme", &self.theme),
        ];

        // Calculate column widths — label + pad + value for each row
        let max_left_label = left_items
            .iter()
            .map(|(l, _)| l.chars().count())
            .max()
            .unwrap_or(0);
        let max_right_label = right_items
            .iter()
            .map(|(l, _)| l.chars().count())
            .max()
            .unwrap_or(0);

        // Each column: label + 2-space pad + value
        let left_col_widths: Vec<usize> = left_items
            .iter()
            .map(|(_, v)| max_left_label + 2 + v.chars().count())
            .collect();
        let right_col_widths: Vec<usize> = right_items
            .iter()
            .map(|(_, v)| max_right_label + 2 + v.chars().count())
            .collect();

        // Average left column width for layout decision
        let avg_left_width = if left_col_widths.is_empty() {
            0
        } else {
            left_col_widths.iter().sum::<usize>() / left_col_widths.len()
        };
        let gutter = 4;
        let half_cols = width.saturating_sub(4) / 2; // minus margins and gutter

        if avg_left_width > half_cols && !right_items.is_empty() {
            // Single column layout — show all items stacked
            for (i, ((label, value), w)) in
                left_items.iter().zip(left_col_widths.iter()).enumerate()
            {
                self.render_header_row(out, label, value, *w, width)?;
                if i < left_items.len() - 1 {
                    writeln!(out)?;
                }
            }
            for (i, ((label, value), w)) in
                right_items.iter().zip(right_col_widths.iter()).enumerate()
            {
                writeln!(out)?;
                self.render_header_row(out, label, value, *w, width)?;
            }
        } else {
            // Two-column layout — interleave rows with proper alignment
            let max_rows = left_items.len().max(right_items.len());
            for i in 0..max_rows {
                execute!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("│ "),
                    ResetColor
                )?;

                if i < left_items.len() {
                    let (label, value) = left_items[i];
                    self.render_header_col(out, label, value, left_col_widths[i], true)?;
                } else {
                    // Pad to match the full left column width for this row
                    execute!(out, Print(" ".repeat(left_col_widths[0])), ResetColor)?;
                }

                // Gutter between columns
                execute!(out, Print("  "), ResetColor)?;

                if i < right_items.len() {
                    let (label, value) = right_items[i];
                    self.render_header_col(out, label, value, right_col_widths[i], false)?;
                } else {
                    // Pad to match the full right column width for this row
                    execute!(out, Print(" ".repeat(right_col_widths[0])), ResetColor)?;
                }

                execute!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print(" │"),
                    ResetColor
                )?;
                writeln!(out)?;
            }
        }

        // Bottom border
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("╰"),
            Print("─".repeat(width)),
            Print("╯\n"),
            ResetColor
        )?;

        Ok(())
    }

    fn render_header_row(
        &self,
        out: &mut impl Write,
        label: &str,
        value: &str,
        _width: usize,
        max_width: usize,
    ) -> io::Result<()> {
        let line = format!("  {label}  {value}");
        let display = if line.chars().count() > max_width.saturating_sub(4) {
            let take = max_width.saturating_sub(7);
            let truncated: String = line.chars().take(take).collect();
            format!("{truncated}…")
        } else {
            line
        };
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("│ "),
            ResetColor,
            SetForegroundColor(Color::Grey),
            Print(display),
            ResetColor,
            SetForegroundColor(Color::DarkGrey),
            Print(" │"),
            ResetColor
        )?;
        writeln!(out)
    }

    fn render_header_col(
        &self,
        out: &mut impl Write,
        label: &str,
        value: &str,
        col_width: usize,
        is_left: bool,
    ) -> io::Result<()> {
        let padded_label = format!(
            "{:<width$}",
            label,
            width = col_width.saturating_sub(value.chars().count())
        );
        if is_left {
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print(padded_label),
                ResetColor,
                SetForegroundColor(Color::Cyan),
                Print(value),
                ResetColor
            )?;
        } else {
            // Right column — slightly different colors for visual distinction
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print(padded_label),
                ResetColor,
                SetForegroundColor(Color::Yellow),
                Print(value),
                ResetColor
            )?;
        }
        Ok(())
    }
}

// ── Body (scrollable task area) ──────────────────────────────────────────────

/// State for the scrollable body area.
#[derive(Debug, Clone)]
pub struct BodyState {
    /// All lines rendered so far in the session output.
    pub lines: Vec<String>,
    /// Number of lines currently visible (viewport height).
    pub viewport_height: usize,
    /// Offset from bottom (0 = show latest, 1 = one line up, etc.).
    pub scroll_offset: usize,
}

impl Default for BodyState {
    fn default() -> Self {
        Self {
            lines: Vec::new(),
            viewport_height: 20,
            scroll_offset: 0,
        }
    }
}

impl BodyState {
    /// Add a line to the body content.
    pub fn push_line(&mut self, line: String) {
        self.lines.push(line);
    }

    /// Clear all body content (e.g., on /clear).
    pub fn clear(&mut self) {
        self.lines.clear();
        self.scroll_offset = 0;
    }

    /// Render the visible portion of the body inside a bordered box.
    pub fn render(&mut self, out: &mut impl Write) -> io::Result<()> {
        let (cols, rows) = size().unwrap_or((80, 24));
        let width = cols.saturating_sub(2) as usize;

        // Calculate body area dimensions
        // Header takes ~12 lines, footer takes ~3 lines
        let header_lines: u16 = 12;
        let footer_lines: u16 = 3;
        let available_height = rows.saturating_sub(header_lines + footer_lines);

        if available_height == 0 {
            return Ok(());
        }

        let body_height = available_height as usize;
        self.viewport_height = body_height;

        // Top border
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("╭"),
            Print("─".repeat(width)),
            Print("╮\n"),
            ResetColor
        )?;

        // Determine visible range
        let total_lines = self.lines.len();
        let start_line = if total_lines == 0 {
            0
        } else {
            let end_line = total_lines.saturating_sub(self.scroll_offset);
            let start = end_line.saturating_sub(body_height);
            start.max(0)
        };
        let end_line = total_lines.min(total_lines.saturating_sub(self.scroll_offset));

        // Render visible lines with line numbers on the left
        for i in start_line..end_line {
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("│ "),
                ResetColor
            )?;

            // Line number (right-aligned, 4 chars wide)
            let line_num = format!("{:>4}", i + 1);
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print(line_num),
                Print(" │"),
                ResetColor
            )?;

            // Content (truncated to fit width)
            let content = &self.lines[i];
            let max_content_width = width.saturating_sub(10); // line number + borders
            if content.chars().count() > max_content_width {
                let truncated: String = content.chars().take(max_content_width).collect();
                execute!(out, Print(truncated), ResetColor)?;
            } else {
                execute!(
                    out,
                    SetForegroundColor(Color::White),
                    Print(content),
                    ResetColor
                )?;
            }

            // Pad to border
            let used = 10
                + if content.chars().count() > max_content_width {
                    max_content_width
                } else {
                    content.chars().count()
                };
            let padding = width.saturating_sub(used);
            execute!(out, Print(" ".repeat(padding)), ResetColor)?;

            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print(" │"),
                ResetColor
            )?;
            writeln!(out)?;
        }

        // Fill remaining body lines with empty rows
        let rendered_count = end_line.saturating_sub(start_line);
        for _ in 0..(body_height.saturating_sub(rendered_count)) {
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("│"),
                ResetColor
            )?;
            execute!(out, Print(" ".repeat(width)), ResetColor)?;
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print(" │"),
                ResetColor
            )?;
            writeln!(out)?;
        }

        // Bottom border
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("╰"),
            Print("─".repeat(width)),
            Print("╯\n"),
            ResetColor
        )?;

        Ok(())
    }
}

// ── Footer ───────────────────────────────────────────────────────────────────

/// Status information displayed in the footer section.
#[derive(Debug, Clone)]
pub struct FooterInfo {
    pub input_tokens: u32,
    pub output_tokens: u32,
    pub token_budget: Option<u32>,
    pub cost_usd: f64,
    pub session_id: String,
    pub git_branch: Option<String>,
    /// Warning or error message (empty if none).
    pub warning: Option<String>,
}

impl Default for FooterInfo {
    fn default() -> Self {
        Self {
            input_tokens: 0,
            output_tokens: 0,
            token_budget: None,
            cost_usd: 0.0,
            session_id: String::new(),
            git_branch: None,
            warning: None,
        }
    }
}

impl FooterInfo {
    pub fn total_tokens(&self) -> u32 {
        self.input_tokens.saturating_add(self.output_tokens)
    }

    /// Render the footer with context window progress bar, cost, session info.
    pub fn render(&self, out: &mut impl Write) -> io::Result<()> {
        let (cols, _) = size().unwrap_or((80, 24));
        let width = cols.saturating_sub(2) as usize;

        // Top border
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("╭"),
            Print("─".repeat(width)),
            Print("╮\n"),
            ResetColor
        )?;

        // Context window progress bar (no inner borders — part of the same box)
        self.render_progress_bar_inline(out, width)?;

        // Info line: tokens | cost | session | branch
        let info_line = self.compose_info_line(width);
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("│ "),
            ResetColor,
            SetForegroundColor(Color::Grey),
            Print(&info_line),
            ResetColor,
            SetForegroundColor(Color::DarkGrey),
            Print(" │"),
            ResetColor
        )?;
        writeln!(out)?;

        // Warning/error line if present
        if let Some(ref warning) = self.warning {
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("│ "),
                ResetColor,
                SetForegroundColor(Color::Red),
                Print(warning),
                ResetColor,
                SetForegroundColor(Color::DarkGrey),
                Print(" │"),
                ResetColor
            )?;
            writeln!(out)?;
        }

        // Bottom border
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("╰"),
            Print("─".repeat(width)),
            Print("╯\n"),
            ResetColor
        )?;

        Ok(())
    }

    #[allow(
        clippy::cast_possible_truncation,
        clippy::cast_sign_loss,
        clippy::cast_precision_loss
    )]
    fn render_progress_bar_inline(&self, out: &mut impl Write, width: usize) -> io::Result<()> {
        let bar_width = (width.saturating_sub(20)).min(40); // reserve space for label + percentage
        if bar_width == 0 || self.token_budget.is_none() {
            return Ok(());
        }

        let budget = self.token_budget.unwrap();
        let total = self.total_tokens();
        let ratio = (f64::from(total) / f64::from(budget)).min(1.0);
        #[allow(clippy::cast_precision_loss)]
        let filled = (ratio * bar_width as f64) as usize;
        let empty = bar_width.saturating_sub(filled);

        // Color based on usage percentage
        let bar_color = if ratio < 0.5 {
            Color::Green
        } else if ratio < 0.8 {
            Color::Yellow
        } else {
            Color::Red
        };

        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("│ "),
            ResetColor,
            SetForegroundColor(Color::DarkGrey),
            Print("Context: "),
            ResetColor,
            SetForegroundColor(bar_color),
            Print("█".repeat(filled)),
            ResetColor,
            SetForegroundColor(Color::DarkGrey),
            Print("░".repeat(empty)),
            ResetColor,
            SetForegroundColor(Color::Grey),
            Print(format!(
                " {}/{}",
                format_number(total),
                format_budget(budget)
            )),
            ResetColor,
            SetForegroundColor(Color::DarkGrey),
            Print(" │"),
            ResetColor
        )?;
        writeln!(out)
    }

    fn compose_info_line(&self, max_width: usize) -> String {
        let total = self.total_tokens();
        let cost_str = format_usd_short(self.cost_usd);
        // Fix: properly handle empty session_id — show "—" when truly empty or whitespace-only
        let session_display = if self.session_id.trim().is_empty() {
            "—".to_string()
        } else if self.session_id.chars().count() > 12 {
            let prefix: String = self.session_id.chars().take(8).collect();
            format!("{prefix}…")
        } else {
            self.session_id.clone()
        };

        let mut parts = vec![
            format!("tokens:{total}"),
            format!("cost:{cost_str}"),
            format!("session:{session_display}"),
        ];
        if let Some(ref branch) = self.git_branch {
            parts.push(format!("branch:{branch}"));
        }

        // Truncate from the right if needed, but always keep at least tokens and cost
        let mut line = parts.join("  ");
        while line.chars().count() > max_width.saturating_sub(4) && parts.len() > 2 {
            parts.pop();
            line = parts.join("  ");
        }
        line
    }
}

// ── Helpers ──────────────────────────────────────────────────────────────────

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
    if cost < 0.0005 {
        "$0.00".to_string()
    } else {
        format!("${cost:.3}")
    }
}

// ── Tests ────────────────────────────────────────────────────────────────────

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn header_info_default_has_expected_fields() {
        let info = HeaderInfo::default();
        assert_eq!(info.model, "unknown");
        assert_eq!(info.permission_mode, "danger-full-access");
        assert_eq!(info.branch, None);
        assert_eq!(info.theme, "dark");
    }

    #[test]
    fn footer_info_computes_total_tokens() {
        let info = FooterInfo {
            input_tokens: 12_000,
            output_tokens: 847,
            ..Default::default()
        };
        assert_eq!(info.total_tokens(), 12_847);
    }

    #[test]
    fn format_number_adds_commas() {
        assert_eq!(format_number(1234), "1,234");
        assert_eq!(format_number(1_000_000), "1,000,000");
        assert_eq!(format_number(0), "0");
    }

    #[test]
    fn format_budget_shorthand() {
        assert_eq!(format_budget(200_000), "200k");
        assert_eq!(format_budget(1_500_000), "1M");
        assert_eq!(format_budget(999), "999");
    }

    #[test]
    fn format_usd_short_rounds() {
        assert_eq!(format_usd_short(0.0001), "$0.00");
        assert_eq!(format_usd_short(0.042), "$0.042");
        assert_eq!(format_usd_short(1.5), "$1.500");
    }

    #[test]
    fn footer_info_truncates_branch_on_narrow_width() {
        let info = FooterInfo {
            input_tokens: 1,
            output_tokens: 0,
            token_budget: Some(200_000),
            cost_usd: 0.0,
            session_id: "abc123def456".to_string(),
            git_branch: Some("very-long-branch-name-for-testing".to_string()),
            warning: None,
        };
        let line = info.compose_info_line(40);
        assert!(line.chars().count() <= 40usize.saturating_sub(4));
    }

    #[test]
    fn body_state_push_and_clear() {
        let mut state = BodyState::default();
        state.push_line("Hello".to_string());
        state.push_line("World".to_string());
        assert_eq!(state.lines.len(), 2);
        state.clear();
        assert_eq!(state.lines.len(), 0);
    }
}
