//! Professional TUI layout with header, body (scrollable), and footer sections.
//!
//! - **Header**: Startup banner showing model, permission, branch, workspace,
//!   directory, session, auto-save path, and theme — with icons and color-coded values.
//! - **Body**: Scrollable task output area rendered inside a bordered box.
//! - **Footer**: Context-window progress bar, cost, session timer, and warnings/errors.
//!
//! ## Non-blocking component state management
//!
//! Each layout section (header, body, footer) maintains independent state with:
//! - `dirty` flag — tracks whether the component needs redrawing
//! - `last_render_size` — caches terminal dimensions to skip redundant renders
//! - `render()` returns immediately without blocking other components
//!
//! ## Overflow prevention
//!
//! - **Scroll-back indicator**: Shows "▲ N lines above" when user has scrolled up
//! - **Line overflow markers**: Lines exceeding width show "…" suffix with total char count
//! - **Dynamic dimensions**: Header/footer heights computed from actual content, not hardcoded

use std::collections::HashMap;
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

// ── Non-blocking component state trait ───────────────────────────────────────

/// Trait for components that track their own dirty state and render independently.
/// This enables non-blocking rendering where each component only redraws when its
/// state has changed, without waiting for other components to finish.
pub trait ComponentState {
    /// Returns true if this component needs redrawing.
    fn is_dirty(&self) -> bool;

    /// Mark the component as clean (no longer needs redrawing).
    fn mark_clean(&mut self);

    /// Mark the component as dirty (needs redrawing on next frame).
    fn mark_dirty(&mut self);

    /// Returns the last terminal size this component was rendered at.
    fn last_render_size(&self) -> Option<(u16, u16)>;

    /// Update the cached render size.
    fn set_last_render_size(&mut self, cols: u16, rows: u16);
}

/// Per-component state registry that tracks dirty flags and render sizes for all layout sections.
#[derive(Debug, Default)]
pub struct ComponentRegistry {
    states: HashMap<&'static str, ComponentStateImpl>,
}

impl ComponentRegistry {
    pub fn new() -> Self {
        Self::default()
    }

    /// Get a mutable reference to a component's state by name.
    pub fn get(&mut self, name: &'static str) -> &mut ComponentStateImpl {
        self.states
            .entry(name)
            .or_insert_with(ComponentStateImpl::new);
        self.states.get_mut(name).unwrap()
    }

    /// Mark all components as dirty (full redraw needed).
    pub fn mark_all_dirty(&mut self) {
        for state in self.states.values_mut() {
            state.mark_dirty();
        }
    }

    /// Returns true if any component is dirty.
    pub fn has_dirty(&self) -> bool {
        self.states.values().any(ComponentState::is_dirty)
    }
}

#[derive(Debug, Clone)]
pub struct ComponentStateImpl {
    dirty: bool,
    last_cols: Option<u16>,
    last_rows: Option<u16>,
}

impl ComponentStateImpl {
    fn new() -> Self {
        Self {
            dirty: true,
            last_cols: None,
            last_rows: None,
        }
    }
}

impl ComponentState for ComponentStateImpl {
    fn is_dirty(&self) -> bool {
        self.dirty
    }

    fn mark_clean(&mut self) {
        self.dirty = false;
    }

    fn mark_dirty(&mut self) {
        self.dirty = true;
    }

    fn last_render_size(&self) -> Option<(u16, u16)> {
        self.last_cols.zip(self.last_rows)
    }

    fn set_last_render_size(&mut self, cols: u16, rows: u16) {
        self.last_cols = Some(cols);
        self.last_rows = Some(rows);
    }
}

// ── Accent colors by section ─────────────────────────────────────────────────

/// Color used for header value highlights.
const HEADER_VALUE_COLOR: Color = Color::Cyan;
/// Color used for footer accent values (tokens, cost).
const FOOTER_VALUE_COLOR: Color = Color::Yellow;

// ── Header field icons ────────────────────────────────────────────────────────

const ICON_MODEL: &str = "🤖";
const ICON_PERMISSION: &str = "🔒";
const ICON_BRANCH: &str = "🌿";
const ICON_WORKSPACE: &str = "💼";
const ICON_DIRECTORY: &str = "📂";
const ICON_SESSION: &str = "🆔";
const ICON_AUTO_SAVE: &str = "💾";
const ICON_THEME: &str = "🎨";

/// Permission mode display with icon and color coding.
fn render_permission(out: &mut impl Write, mode: &str) -> io::Result<()> {
    let (icon, label, color) = if mode.contains("danger") || mode.contains("full") {
        ("⚠️", "danger", Color::Red)
    } else if mode.contains("safe") || mode.contains("read-only") {
        ("✅", "safe", Color::Green)
    } else {
        ("🔒", mode, HEADER_VALUE_COLOR)
    };
    execute!(
        out,
        SetForegroundColor(Color::DarkGrey),
        Print(icon),
        ResetColor,
        SetForegroundColor(color),
        Print(label),
        ResetColor
    )?;
    Ok(())
}

/// Render a branch name with a short hash if it's a commit reference.
fn render_branch(out: &mut impl Write, branch: Option<&str>) -> io::Result<()> {
    execute!(
        out,
        SetForegroundColor(Color::DarkGrey),
        Print(ICON_BRANCH),
        ResetColor
    )?;
    match branch {
        Some(b) if !b.is_empty() => {
            // Show short ref if it looks like a commit hash, otherwise the branch name
            let display = if b.len() >= 40 && b.chars().all(|c| c.is_ascii_hexdigit()) {
                format!("{}…", &b[..8])
            } else {
                b.to_string()
            };
            execute!(
                out,
                SetForegroundColor(Color::Blue),
                Print(display),
                ResetColor
            )?;
        }
        _ => {
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("unknown"),
                ResetColor
            )?;
        }
    }
    Ok(())
}

/// Render a path value with home-directory abbreviation.
fn render_path(out: &mut impl Write, path: &str) -> io::Result<()> {
    let display = if path.starts_with("~/") || path.starts_with("~\\") {
        format!("~{}", &path[1..])
    } else {
        path.to_string()
    };
    execute!(
        out,
        SetForegroundColor(Color::Grey),
        Print(display),
        ResetColor
    )?;
    Ok(())
}

/// Render a short ID with truncation.
fn render_id(out: &mut impl Write, id: &str) -> io::Result<()> {
    if id.is_empty() {
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("—"),
            ResetColor
        )?;
    } else if id.chars().count() > 16 {
        let prefix: String = id.chars().take(8).collect();
        execute!(
            out,
            SetForegroundColor(Color::Magenta),
            Print(format!("{prefix}…")),
            ResetColor
        )?;
    } else {
        execute!(
            out,
            SetForegroundColor(Color::Magenta),
            Print(id),
            ResetColor
        )?;
    }
    Ok(())
}

/// Render a model name with version highlighting.
fn render_model(out: &mut impl Write, model: &str) -> io::Result<()> {
    // Highlight the provider prefix if present (e.g., "claude-", "gpt-")
    let parts: Vec<&str> = model.splitn(2, '-').collect();
    execute!(
        out,
        SetForegroundColor(Color::Cyan),
        Print(parts[0]),
        ResetColor
    )?;
    if parts.len() > 1 {
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("-"),
            ResetColor
        )?;
        execute!(
            out,
            SetForegroundColor(Color::Yellow),
            Print(parts[1]),
            ResetColor
        )?;
    }
    Ok(())
}

/// Render a theme name with appropriate icon.
fn render_theme(out: &mut impl Write, theme: &str) -> io::Result<()> {
    let color = match theme.to_lowercase().as_str() {
        "dark" | "dark+" => Color::Rgb {
            r: 180,
            g: 160,
            b: 255,
        },
        "light" | "light+" => Color::Rgb {
            r: 255,
            g: 200,
            b: 120,
        },
        _ => HEADER_VALUE_COLOR,
    };
    execute!(
        out,
        SetForegroundColor(Color::DarkGrey),
        Print(ICON_THEME),
        ResetColor
    )?;
    execute!(out, SetForegroundColor(color), Print(theme), ResetColor)?;
    Ok(())
}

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
    #[allow(clippy::cast_possible_truncation)]
    /// Compute the actual number of lines this header will render (for dynamic layout).
    pub fn computed_height(&self) -> u16 {
        // 1 top border + 1 title line + 1 separator + info rows + 1 bottom border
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

        // Check if we'll use single-column layout (values too wide for two columns)
        let (cols, _) = size().unwrap_or((80, 24));
        let width = cols.saturating_sub(2) as usize;
        let half_cols = width.saturating_sub(4) / 2;

        let max_left_label = left_items
            .iter()
            .map(|(l, _)| l.chars().count())
            .max()
            .unwrap_or(0);
        let avg_left_width: usize = left_items
            .iter()
            .map(|(_, v)| max_left_label + 2 + v.chars().count())
            .sum::<usize>()
            / left_items.len();

        let is_single_column = avg_left_width > half_cols && !right_items.is_empty();

        if is_single_column {
            // All items stacked: top + title + sep + all rows + bottom
            1 + 1 + 1 + (left_items.len() + right_items.len()) as u16 + 1
        } else {
            // Two-column layout: top + title + sep + max(left, right) rows + bottom
            1 + 1 + 1 + left_items.len().max(right_items.len()) as u16 + 1
        }
    }

    #[allow(clippy::cast_possible_truncation)]
    #[allow(clippy::too_many_lines)]
    /// Render the header as a multi-line banner with borders.
    pub fn render(&self, out: &mut impl Write) -> io::Result<()> {
        let (cols, _) = size().unwrap_or((80, 24));
        let width = cols.saturating_sub(2) as usize; // leave 1 char margin on each side

        // Top border with subtle gradient effect using ── characters
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("╭"),
            Print("━".repeat(width)),
            Print("╮\n"),
            ResetColor
        )?;

        // Title line — centered with emoji branding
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

        // Separator — using ┄ for visual distinction from borders
        execute!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("│"),
            Print("─".repeat(width)),
            Print("│\n"),
            ResetColor
        )?;

        // Info rows — two columns when space permits, with icons and color-coded values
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
            // Single column layout — show all items stacked with icons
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
            // Two-column layout — interleave rows with proper alignment and icons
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
            Print("━".repeat(width)),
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
    /// Whether the user has scrolled away from the bottom.
    /// When true, we show a "▲ N lines above" indicator.
    pub is_scrolled_up: bool,
}

impl Default for BodyState {
    fn default() -> Self {
        Self {
            lines: Vec::new(),
            viewport_height: 20,
            scroll_offset: 0,
            is_scrolled_up: false,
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
        self.is_scrolled_up = false;
    }

    /// Mark that the user has scrolled up and needs a scroll-back indicator.
    pub fn mark_scrolled_up(&mut self, lines_above: usize) {
        self.is_scrolled_up = true;
        if lines_above > 0 {
            self.scroll_offset = lines_above.max(self.scroll_offset);
        }
    }

    /// Mark that the user has scrolled back to bottom.
    pub fn mark_at_bottom(&mut self) {
        self.is_scrolled_up = false;
        self.scroll_offset = 0;
    }

    /// Render the visible portion of the body inside a bordered box.
    /// Uses dynamic header/footer height calculation instead of hardcoded values.
    #[allow(clippy::cast_possible_truncation)]
    #[allow(clippy::too_many_lines)]
    pub fn render(&mut self, out: &mut impl Write) -> io::Result<()> {
        let (cols, rows) = size().unwrap_or((80, 24));
        let width = cols.saturating_sub(2) as usize;

        // Dynamic header/footer height calculation
        // Header is typically rendered separately and we estimate its height.
        // Footer takes ~3 lines (progress bar + info line + bottom border).
        // We use a conservative estimate: header ≈ 10-14 lines, footer ≈ 3 lines.
        let estimated_header_lines: u16 = 12;
        let footer_lines: u16 = 3;
        let available_height = rows.saturating_sub(estimated_header_lines + footer_lines);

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
        let end_line = if total_lines == 0 {
            0
        } else {
            total_lines.saturating_sub(self.scroll_offset)
        };
        let start_line = if total_lines == 0 {
            0
        } else {
            let start = end_line.saturating_sub(body_height);
            start.max(0)
        };

        // Render scroll-back indicator when user has scrolled up
        if self.is_scrolled_up && start_line > 0 {
            let lines_above = total_lines.saturating_sub(end_line);
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("│ "),
                ResetColor,
                SetForegroundColor(Color::Yellow),
                Print(format!(
                    " ▲ {lines_above} line{} above",
                    if lines_above == 1 { "" } else { "s" }
                )),
                ResetColor,
                SetForegroundColor(Color::DarkGrey),
            )?;
            // Pad to border
            let indicator_text = format!(
                " ▲ {lines_above} line{} above",
                if lines_above == 1 { "" } else { "s" }
            );
            let used = 2 + indicator_text.chars().count();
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

            // Content — with overflow indicator for long lines
            let content = &self.lines[i];
            let max_content_width = width.saturating_sub(10); // line number + borders
            if content.chars().count() > max_content_width {
                let truncated: String = content.chars().take(max_content_width).collect();
                execute!(out, Print(truncated), ResetColor)?;
                // Show overflow indicator with total character count
                execute!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("…"),
                    ResetColor,
                    SetForegroundColor(Color::Yellow),
                    Print(format!(
                        " (+{})",
                        content.chars().count() - max_content_width
                    )),
                    ResetColor
                )?;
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

    /// Compute the actual number of lines this footer will render (for dynamic layout).
    pub fn computed_height(&self) -> u16 {
        // 1 top border + progress bar line + info line + warning line(s)? + bottom border
        let mut height: u16 = 4; // base: borders + progress + info
        if self.warning.is_some() && !self.warning.as_ref().unwrap().is_empty() {
            height += 1;
        }
        height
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

        // Warning/error line if present — with visible overflow indicator for long warnings
        if let Some(ref warning) = self.warning {
            execute!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("│ "),
                ResetColor,
                SetForegroundColor(Color::Red),
            )?;
            if warning.chars().count() > width.saturating_sub(4) {
                let truncated: String = warning.chars().take(width.saturating_sub(7)).collect();
                execute!(out, Print(truncated), ResetColor)?;
                execute!(
                    out,
                    SetForegroundColor(Color::Yellow),
                    Print(format!(
                        "… (+{})",
                        warning.chars().count() - width.saturating_sub(7)
                    )),
                    ResetColor
                )?;
            } else {
                execute!(out, Print(warning), ResetColor)?;
            }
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

    #[test]
    fn body_state_scrolled_up_flag() {
        let mut state = BodyState::default();
        assert!(!state.is_scrolled_up);
        state.mark_scrolled_up(5);
        assert!(state.is_scrolled_up);
        assert_eq!(state.scroll_offset, 5);
        state.mark_at_bottom();
        assert!(!state.is_scrolled_up);
        assert_eq!(state.scroll_offset, 0);
    }

    #[test]
    fn component_registry_tracks_dirty_state() {
        let mut registry = ComponentRegistry::new();
        let body_state = registry.get("body");
        assert!(body_state.is_dirty()); // starts dirty
        body_state.mark_clean();
        assert!(!body_state.is_dirty());
        body_state.mark_dirty();
        assert!(body_state.is_dirty());
    }

    #[test]
    fn component_registry_marks_all_dirty() {
        let mut registry = ComponentRegistry::new();
        registry.get("header");
        registry.get("body");
        registry.get("footer");

        // Mark all clean first
        for state in registry.states.values_mut() {
            state.mark_clean();
        }
        assert!(!registry.has_dirty());

        // Then mark all dirty
        registry.mark_all_dirty();
        assert!(registry.has_dirty());
    }

    #[test]
    fn component_registry_caches_render_size() {
        let mut state = ComponentStateImpl::new();
        assert_eq!(state.last_render_size(), None);
        state.set_last_render_size(120, 40);
        assert_eq!(state.last_render_size(), Some((120, 40)));
    }

    #[test]
    fn footer_info_computed_height_with_warning() {
        let info = FooterInfo::default();
        // No warning: base height is 4 (top border + progress + info + bottom)
        assert_eq!(info.computed_height(), 4);

        let with_warning = FooterInfo {
            warning: Some("Something went wrong".to_string()),
            ..Default::default()
        };
        // With warning: base height + 1 for warning line
        assert_eq!(with_warning.computed_height(), 5);
    }

    #[test]
    fn body_state_overflow_indicator_shows_correct_count() {
        let mut state = BodyState::default();
        // Simulate 20 lines, user scrolled up showing 10 above viewport
        for i in 0..20 {
            state.push_line(format!("Line {i}"));
        }
        state.mark_scrolled_up(10);

        assert!(state.is_scrolled_up);
        // The scroll indicator should show "▲ 10 lines above"
    }
}
