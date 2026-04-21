use std::io::{self, Write};
use std::time::{Duration, Instant};

use crossterm::cursor::{MoveTo, RestorePosition, SavePosition};
use crossterm::execute;
use crossterm::queue;
use crossterm::style::{Color, Print, ResetColor, SetBackgroundColor, SetForegroundColor};
use crossterm::terminal::{size, Clear, ClearType};

/// Reserve the bottom row for the status bar by setting the terminal scroll region
/// to all rows except the last. Call once at startup when stdout is a terminal.
///
/// DECSTBM (`\x1b[Pt;Pbr`) resets the cursor to (0,0) in most terminals, so we
/// save and restore the cursor position around the escape sequence to avoid jumping
/// to the top of the screen and overwriting existing terminal content.
pub fn setup_scroll_region(out: &mut impl Write) -> io::Result<()> {
    let (_, rows) = size().unwrap_or((80, 24));
    if rows < 3 {
        return Ok(());
    }
    // Reserve the last 2 rows: one blank separator + one status bar.
    // Save cursor, set scroll region (ANSI CSI Ps;Ps r), restore cursor.
    execute!(out, SavePosition)?;
    write!(out, "\x1b[1;{}r", rows - 2)?;
    execute!(out, RestorePosition)?;
    out.flush()
}

/// Restore the terminal scroll region to the full screen. Call on exit.
pub fn teardown_scroll_region(out: &mut impl Write) -> io::Result<()> {
    write!(out, "\x1b[r")?;
    out.flush()
}

/// What the LLM is currently doing — drives the animated footer display.
#[derive(Debug, Clone, PartialEq, Default)]
pub enum LlmStatus {
    #[default]
    Idle,
    /// Request sent, waiting for first byte from the provider.
    Waiting,
    /// LM Studio: prompt tokens are being processed by the server.
    PromptProcessing {
        /// Fractional progress in [0, 1], `None` if not yet reported.
        progress: Option<f32>,
    },
    /// Extended-thinking block is actively streaming.
    Thinking,
    /// Text / tool content is streaming.
    Streaming,
    /// Model is planning (pre-tool-call reasoning).
    Planning,
    /// Tool execution phase — tracks which step we're on and the total.
    ExecutingTool {
        /// Human-readable name of the current tool.
        name: String,
        /// Current step index (1-based).
        step: u32,
        /// Total expected steps (may be None if unknown).
        total: Option<u32>,
    },
}

impl LlmStatus {
    fn label(&self) -> &'static str {
        match self {
            Self::Idle => "idle",
            Self::Waiting => "waiting…",
            Self::PromptProcessing { .. } => "processing…",
            Self::Thinking => "thinking…",
            Self::Streaming => "streaming…",
            Self::Planning => "planning…",
            Self::ExecutingTool { .. } => "executing…",
        }
    }

    fn spinner_color(&self) -> Color {
        match self {
            Self::Idle => Color::DarkGrey,
            Self::Waiting => Color::Yellow,
            Self::PromptProcessing { .. } => Color::Magenta,
            Self::Thinking => Color::Cyan,
            Self::Streaming => Color::Green,
            Self::Planning => Color::Blue,
            Self::ExecutingTool { .. } => Color::Rgb {
                r: 255,
                g: 160,
                b: 0,
            }, // Orange
        }
    }

    /// Returns the step counter string for tool execution display (e.g. "step 3/7").
    pub fn step_label(&self) -> Option<String> {
        match self {
            Self::ExecutingTool { step, total, .. } => match total {
                Some(t) => Some(format!("step {step}/{t}")),
                None => Some(format!("step {step}")),
            },
            _ => None,
        }
    }

    /// Returns the tool name for display during execution.
    pub fn tool_name(&self) -> Option<&str> {
        match self {
            Self::ExecutingTool { name, .. } => Some(name),
            _ => None,
        }
    }
}

/// Persistent one-line status bar rendered on the terminal's bottom row (repl).
///
/// Layout: `model:…  tokens:…[/budget]  ctx:…/…  cost:…  session:…  branch:…` — truncated
/// right-to-left when the terminal is narrow.
///
/// When `llm_status != Idle` the bar switches to an animated waiting display
/// showing a braille spinner, status label, elapsed timer, and live token counts.
#[derive(Debug, Clone)]
pub struct StatusBar {
    pub model: String,
    pub input_tokens: u32,
    pub output_tokens: u32,
    pub token_budget: Option<u32>,
    pub cost_usd: f64,
    pub session_id: String,
    pub git_branch: Option<String>,
    /// Tokens consumed in the current context window.
    pub context_window_used: u32,
    /// Maximum context window tokens for the active model.
    pub context_window_max: Option<u32>,
    /// Current LLM activity status.
    pub llm_status: LlmStatus,
    /// When the current LLM request started (for elapsed timer).
    pub request_started_at: Option<Instant>,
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
            context_window_used: 0,
            context_window_max: None,
            llm_status: LlmStatus::Idle,
            request_started_at: None,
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
        let mut show_in = true;
        let mut short_session = false;
        let mut show_budget = self.token_budget.is_some();
        loop {
            let session = self.session_display(short_session);
            let line = self.compose_plain(show_branch, show_in, &session, show_budget);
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
            if show_in {
                show_in = false;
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

    fn compose_plain(
        &self,
        include_branch: bool,
        include_in: bool,
        session: &str,
        include_budget: bool,
    ) -> String {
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
        ];

        if include_in {
            let in_body = match self.context_window_max {
                Some(max) if max > 0 => format!(
                    "{}/{}",
                    format_number(self.context_window_used),
                    format_budget(max)
                ),
                _ => format_number(self.context_window_used),
            };
            parts.push(format!("in:{in_body}"));
        }

        parts.push(format!("cost:{}", format_usd_short(self.cost_usd)));
        parts.push(format!("session:{session}"));

        if include_branch {
            if let Some(ref b) = self.git_branch {
                parts.push(format!("branch:{b}"));
            }
        }

        let mut line = parts.join("  ");

        // Append high-utilization warning when context exceeds 80%.
        if let Some(max) = self.context_window_max {
            if max > 0 && self.context_window_used > (max / 5) * 4 {
                line.push_str("  ⚠ /compact or /clear");
            }
        }

        line
    }

    /// Save cursor → move to last two rows → draw separator + status → restore cursor.
    ///
    /// Uses DEC save/restore (`\x1b7`/`\x1b8`) instead of the ANSI
    /// `SavePosition`/`RestorePosition` (`\x1b[s`/`\x1b[u`) so that this does
    /// not overwrite the cursor slot used by `StreamingToolHeader`.
    pub fn render(&self, out: &mut impl Write) -> io::Result<()> {
        let (cols, rows) = size().unwrap_or((80, 24));
        if rows < 3 || cols == 0 {
            return Ok(());
        }
        let last_row = rows.saturating_sub(1);
        let separator_row = rows.saturating_sub(2);

        queue!(out, Print("\x1b7"))?;

        if matches!(self.llm_status, LlmStatus::Idle) {
            queue!(
                out,
                MoveTo(0, separator_row),
                Clear(ClearType::CurrentLine),
                MoveTo(0, last_row),
                Clear(ClearType::CurrentLine)
            )?;
            let plain = self.format_plain(cols as usize);
            self.queue_colored_spans(out, &plain)?;
        } else {
            // Streaming: animated status on separator_row, static info line below it.
            queue!(out, MoveTo(0, separator_row), Clear(ClearType::CurrentLine))?;
            self.queue_llm_status_line(out, cols as usize)?;
            queue!(out, MoveTo(0, last_row), Clear(ClearType::CurrentLine))?;
            let plain = self.format_plain(cols as usize);
            self.queue_colored_spans(out, &plain)?;
        }

        queue!(out, Print("\x1b8"))?;
        out.flush()
    }

    /// Animated footer line shown while waiting for / receiving LLM response.
    ///
    /// Layout: `  ⠙  thinking…   12.3s   ↑ 45,231   ↓ 1,234  [model]`
    #[allow(clippy::too_many_lines)]
    fn queue_llm_status_line(&self, out: &mut impl Write, cols: usize) -> io::Result<()> {
        const FRAMES: &[&str] = &["⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"];
        let elapsed = self
            .request_started_at
            .map(|t| t.elapsed())
            .unwrap_or_default();
        let frame = (elapsed.as_millis() / 120) as usize % FRAMES.len();
        let spinner = FRAMES[frame];
        let timer = format_elapsed(elapsed);
        let status = self.llm_status.label();
        let spin_color = self.llm_status.spinner_color();

        // Build the content string so we can measure and pad it.
        let in_tok = format_number(self.input_tokens);
        let out_tok = format_number(self.output_tokens);
        let model_abbrev: String = self.model.chars().take(24).collect();
        let ctx_segment = self.context_window_max.map(|max| {
            if max > 0 {
                let pct = self.context_window_used.saturating_mul(100) / max;
                format!("  ctx:{pct}%")
            } else {
                String::new()
            }
        });
        let ctx_str = ctx_segment.as_deref().unwrap_or("");
        let progress_segment =
            if let LlmStatus::PromptProcessing { progress: Some(p) } = &self.llm_status {
                format!("  {:.0}%", p * 100.0)
            } else {
                String::new()
            };

        // Tool execution step label (e.g. "step 3/7" or tool name).
        let step_label = self.llm_status.step_label();
        let tool_name = self.llm_status.tool_name();
        let extra_segment: String = match (&step_label, tool_name) {
            (Some(step), Some(name)) => format!("  {} · {}", step, truncate_str(name, 20)),
            (None, Some(name)) => format!("  {}", truncate_str(name, 30)),
            _ => String::new(),
        };

        let content = format!(
            "  {spinner}  {status}{progress_segment}{extra_segment}   {timer}   ↑ {in_tok}   ↓ {out_tok}{ctx_str}   {model_abbrev}"
        );
        let content_len = content.chars().count();
        let pad = cols.saturating_sub(content_len);

        let ctx_color = self.context_window_max.map(|max| {
            if max == 0 {
                return Color::DarkGrey;
            }
            let pct = self.context_window_used.saturating_mul(100) / max;
            if pct > 80 {
                Color::Red
            } else if pct >= 50 {
                Color::Yellow
            } else {
                Color::Green
            }
        });

        queue!(
            out,
            SetBackgroundColor(Color::Rgb {
                r: 15,
                g: 20,
                b: 40
            }),
            SetForegroundColor(spin_color),
            Print(format!("  {spinner}  ")),
            SetForegroundColor(Color::White),
            Print(status),
        )?;
        if !progress_segment.is_empty() {
            queue!(
                out,
                SetForegroundColor(Color::Magenta),
                Print(&progress_segment),
            )?;
        }
        if !extra_segment.is_empty() {
            // Tool name in orange during execution.
            let tool_color = match self.llm_status {
                LlmStatus::ExecutingTool { .. } => Color::Rgb {
                    r: 255,
                    g: 160,
                    b: 0,
                },
                _ => Color::DarkGrey,
            };
            queue!(out, SetForegroundColor(tool_color), Print(&extra_segment),)?;
        }
        queue!(
            out,
            SetForegroundColor(Color::DarkGrey),
            Print("   "),
            SetForegroundColor(Color::Yellow),
            Print(&timer),
            SetForegroundColor(Color::DarkGrey),
            Print("   ↑ "),
            SetForegroundColor(Color::Rgb {
                r: 150,
                g: 200,
                b: 255
            }),
            Print(&in_tok),
            SetForegroundColor(Color::DarkGrey),
            Print("   ↓ "),
            SetForegroundColor(Color::Green),
            Print(&out_tok),
        )?;

        if let (Some(ctx_str), Some(color)) =
            (ctx_segment.as_deref().filter(|s| !s.is_empty()), ctx_color)
        {
            queue!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("  ctx:"),
                SetForegroundColor(color),
                Print(ctx_str.trim_start_matches("  ctx:")),
            )?;
        }

        queue!(
            out,
            SetForegroundColor(Color::Rgb {
                r: 80,
                g: 80,
                b: 100
            }),
            Print(format!("   {model_abbrev}")),
            SetForegroundColor(Color::DarkGrey),
            Print(" ".repeat(pad)),
            ResetColor,
        )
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
            } else if let Some(rest) = seg.strip_prefix("in:") {
                let in_color = self.context_window_max.map_or(Color::Cyan, |max| {
                    if max == 0 {
                        return Color::Cyan;
                    }
                    let pct = self.context_window_used.saturating_mul(100) / max;
                    if pct > 80 {
                        Color::Red
                    } else if pct >= 50 {
                        Color::Yellow
                    } else {
                        Color::Cyan
                    }
                });
                queue!(
                    out,
                    SetForegroundColor(Color::DarkGrey),
                    Print("in:"),
                    ResetColor,
                    SetForegroundColor(in_color),
                    Print(rest),
                    ResetColor,
                )?;
            } else if seg.starts_with('⚠') {
                queue!(out, SetForegroundColor(Color::Red), Print(seg), ResetColor)?;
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

/// Truncate a string to at most `max_chars` characters, appending '…' if truncated.
fn truncate_str(s: &str, max_chars: usize) -> String {
    let char_count = s.chars().count();
    if char_count <= max_chars {
        return s.to_string();
    }
    s.chars().take(max_chars - 1).collect::<String>() + "…"
}

/// Format a [`Duration`] as `MmSs` or `S.s`s depending on length.
pub fn format_elapsed(elapsed: Duration) -> String {
    let total_secs = elapsed.as_secs();
    if total_secs >= 60 {
        let m = total_secs / 60;
        let s = total_secs % 60;
        format!("{m}m{s:02}s")
    } else {
        let tenths = elapsed.subsec_millis() / 100;
        format!("{total_secs}.{tenths}s")
    }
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
            context_window_used: 0,
            context_window_max: None,
            llm_status: LlmStatus::Idle,
            request_started_at: None,
        };
        let line = bar.format_plain(200);
        assert!(line.contains("model:claude-sonnet-4"));
        assert!(line.contains("tokens:12,847/200k"));
        assert!(line.contains("cost:$0.042"));
        assert!(line.contains("session:"));
        assert!(line.contains("branch:main"));
    }

    #[test]
    fn in_segment_shown_with_max() {
        let bar = StatusBar {
            context_window_used: 50_000,
            context_window_max: Some(200_000),
            ..StatusBar::default()
        };
        let line = bar.format_plain(200);
        assert!(line.contains("in:"));
        assert!(line.contains("50,000"));
        assert!(line.contains("200k"));
    }

    #[test]
    fn in_segment_shown_without_max() {
        let bar = StatusBar {
            context_window_used: 12_345,
            context_window_max: None,
            ..StatusBar::default()
        };
        let line = bar.format_plain(200);
        assert!(line.contains("in:12,345"));
    }

    #[test]
    fn warning_appended_above_80_percent() {
        let bar = StatusBar {
            context_window_used: 170_000,
            context_window_max: Some(200_000),
            ..StatusBar::default()
        };
        let line = bar.format_plain(300);
        assert!(line.contains("⚠ /compact or /clear"));
    }

    #[test]
    fn no_warning_below_80_percent() {
        let bar = StatusBar {
            context_window_used: 100_000,
            context_window_max: Some(200_000),
            ..StatusBar::default()
        };
        let line = bar.format_plain(200);
        assert!(!line.contains('⚠'));
    }

    #[test]
    fn format_plain_without_ctx_max() {
        let bar = StatusBar {
            model: "gpt-4".to_string(),
            input_tokens: 1_000,
            output_tokens: 200,
            context_window_used: 5_000,
            context_window_max: None,
            ..StatusBar::default()
        };
        let line = bar.format_plain(200);
        assert!(line.contains("in:5,000"));
        assert!(line.contains("tokens:1,200"));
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
            context_window_used: 0,
            context_window_max: None,
            llm_status: LlmStatus::Idle,
            request_started_at: None,
        };
        let wide = bar.format_plain(120);
        assert!(wide.contains("branch:"));
        let narrow = bar.format_plain(40);
        assert!(!narrow.contains("branch:"));
    }
}
