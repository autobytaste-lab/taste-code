//! Live "reasoning" / extended-thinking line during SSE streaming (Phase 2b).
use std::io::{self, Write};
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Instant;

use crossterm::cursor::{RestorePosition, SavePosition};
use crossterm::queue;
use crossterm::style::{Color, Print, ResetColor, SetForegroundColor};
use crossterm::terminal::{Clear, ClearType};

static THINKING_TRACE_EXPANDED: AtomicBool = AtomicBool::new(false);

/// Braille-style spinner frames for smooth thinking animation.
const THINKING_SPINNER: &[&str] = &["⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"];

#[must_use]
pub fn thinking_trace_expanded() -> bool {
    THINKING_TRACE_EXPANDED.load(Ordering::Relaxed)
}

/// Toggle full thinking dump after the collapsed summary. Returns new state.
pub fn toggle_thinking_trace_expanded() -> bool {
    let next = !THINKING_TRACE_EXPANDED.load(Ordering::Relaxed);
    THINKING_TRACE_EXPANDED.store(next, Ordering::Relaxed);
    next
}

/// Tracks one extended-thinking block while streaming to stdout.
#[derive(Debug)]
pub struct StreamingThinking {
    active: bool,
    buffer: String,
    started: Option<Instant>,
    line_saved: bool,
    emit: bool,
    output_tokens: u32,
    spin_idx: usize,
}

impl StreamingThinking {
    #[must_use]
    pub fn new(emit: bool) -> Self {
        Self {
            active: false,
            buffer: String::new(),
            started: None,
            line_saved: false,
            emit,
            output_tokens: 0,
            spin_idx: 0,
        }
    }

    #[must_use]
    pub fn is_active(&self) -> bool {
        self.active
    }

    /// Start streaming a thinking block (`ContentBlockStart` thinking).
    pub fn begin<W: Write>(&mut self, out: &mut W, initial: &str) -> io::Result<()> {
        self.active = true;
        self.buffer.clear();
        self.buffer.push_str(initial);
        self.started = Some(Instant::now());
        self.line_saved = false;
        if self.emit && !initial.is_empty() {
            self.redraw_line(out)?;
        }
        Ok(())
    }

    pub fn append_delta<W: Write>(&mut self, out: &mut W, chunk: &str) -> io::Result<()> {
        if !self.active {
            return Ok(());
        }
        self.buffer.push_str(chunk);
        if self.emit {
            self.redraw_line(out)?;
        }
        Ok(())
    }

    /// Advance the spinner animation (called every ~120ms by the streaming ticker).
    pub fn tick<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        if !self.active || !self.emit {
            return Ok(());
        }
        self.spin_idx = (self.spin_idx + 1) % THINKING_SPINNER.len();
        self.redraw_line(out)
    }

    /// Update the output-token counter (from `MessageDelta` usage events).
    pub fn set_tokens(&mut self, n: u32) {
        self.output_tokens = n;
    }

    /// Provider returned a redacted thinking block (no stream of deltas).
    pub fn redacted_one_shot<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        self.reset();
        if self.emit {
            writeln!(out)?;
            queue!(
                out,
                SetForegroundColor(Color::DarkGrey),
                Print("  thinking  redacted"),
                ResetColor,
            )?;
            writeln!(out)?;
            out.flush()?;
        }
        Ok(())
    }

    /// Collapse live thinking into a compact summary line.
    pub fn finalize_if_active<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        if !self.active {
            return Ok(());
        }
        let secs = self
            .started
            .map_or(0, |started| started.elapsed().as_secs());
        let tokens_part = if self.output_tokens > 0 {
            format!(" ({} tokens)", format_number(self.output_tokens))
        } else {
            String::new()
        };
        if self.emit {
            if self.line_saved {
                queue!(out, RestorePosition, Clear(ClearType::CurrentLine))?;
            } else {
                writeln!(out)?;
            }
            // Green checkmark for completed thinking.
            queue!(
                out,
                SetForegroundColor(Color::Green),
                Print("  ✓"),
                ResetColor,
                SetForegroundColor(Color::DarkGrey),
                Print(format!("  thinking  {secs}s{tokens_part}")),
                ResetColor,
            )?;
            writeln!(out)?;
            if thinking_trace_expanded() && !self.buffer.is_empty() {
                writeln!(out, "{}", self.buffer.trim_end())?;
            }
            out.flush()?;
        }
        self.reset();
        Ok(())
    }

    fn redraw_line<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        let Some(started) = self.started else {
            return Ok(());
        };
        let secs = started.elapsed().as_secs();
        let spinner = THINKING_SPINNER[self.spin_idx % THINKING_SPINNER.len()];
        let tokens_part = if self.output_tokens > 0 {
            format!("  {} tokens", format_number(self.output_tokens))
        } else {
            String::new()
        };

        // Cyan for thinking label, yellow for elapsed time.
        let display = if self.line_saved {
            format!(
                "  {spinner}  \x1b[36mthinking\x1b[0m  \x1b[33m{secs}s\x1b[0m{tokens_part}"
            )
        } else {
            format!(
                "\n  {spinner}  \x1b[36mthinking\x1b[0m  \x1b[33m{secs}s\x1b[0m{tokens_part}"
            )
        };

        if self.line_saved {
            queue!(out, RestorePosition, Clear(ClearType::CurrentLine))?;
        } else {
            writeln!(out)?;
            queue!(out, SavePosition)?;
            self.line_saved = true;
        }
        queue!(out, SetForegroundColor(Color::DarkGrey), Print(display), ResetColor)?;
        out.flush()?;
        Ok(())
    }

    fn reset(&mut self) {
        self.active = false;
        self.buffer.clear();
        self.started = None;
        self.line_saved = false;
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
