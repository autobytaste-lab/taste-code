//! Animated left-to-right gradient sweep on tool-call header lines.
//!
//! While the model streams a tool's input JSON we show a gradient-masked
//! version of the tool name.  When the block finalises we freeze the gradient
//! and add the full args string.

use std::fmt::Write as FmtWrite;
use std::io::{self, Write};

use crossterm::cursor::{MoveToColumn, RestorePosition, SavePosition};
use crossterm::queue;
use crossterm::style::Print;
use crossterm::terminal::{Clear, ClearType};

const BULLET: &str = "\x1b[38;5;208m⏺\x1b[0m";
const DIM: &str = "\x1b[2m";
const RESET: &str = "\x1b[0m";

/// Half-width of the gradient highlight beam in characters.
const BEAM_HALF: usize = 5;

// ── Gradient renderer ─────────────────────────────────────────────────────────

/// Build a gradient-masked header string: `⏺ Name(args)`.
///
/// `frame` controls the beam center position. The beam sweeps left-to-right
/// across the name characters and loops back.  For a static (non-animated)
/// render use [`gradient_tool_header_static`].
pub fn gradient_tool_header(display_name: &str, args: &str, frame: usize) -> String {
    let chars: Vec<char> = display_name.chars().collect();
    let len = chars.len().max(1);
    let cycle = len + 2 * BEAM_HALF;
    let beam_center: isize = (frame % cycle).cast_signed() - BEAM_HALF.cast_signed();

    let mut colored = String::with_capacity(display_name.len() * 20);
    for (i, ch) in chars.iter().enumerate() {
        let dist: usize = (i.cast_signed() - beam_center).unsigned_abs();
        let t: f32 = if dist < BEAM_HALF {
            // dist < BEAM_HALF = 5 and BEAM_HALF = 5; both fit in u8 exactly.
            let dist_u8 = u8::try_from(dist).unwrap_or(0);
            1.0_f32 - (f32::from(dist_u8) / 5.0_f32)
        } else {
            0.0_f32
        };
        let r = lerp_u8(180, 255, t);
        let g = lerp_u8(80, 195, t);
        let b = lerp_u8(0, 80, t);
        let _ = write!(colored, "\x1b[38;2;{r};{g};{b}m\x1b[1m{ch}\x1b[22m");
    }
    colored.push_str(RESET);

    if args.is_empty() {
        format!("{BULLET} {colored}")
    } else {
        format!("{BULLET} {colored}{DIM}({args}){RESET}")
    }
}

/// Like [`gradient_tool_header`] but uses a fixed frame that positions the beam
/// at the first character — a subtle left-glow for non-animated renders.
pub fn gradient_tool_header_static(display_name: &str, args: &str) -> String {
    gradient_tool_header(display_name, args, BEAM_HALF)
}

// ── Streaming animator ────────────────────────────────────────────────────────

/// Animates a tool-name header line in-place while the tool input is streaming.
///
/// Call [`StreamingToolHeader::begin`] when the tool name becomes known,
/// [`StreamingToolHeader::tick`] on each timer tick, and
/// [`StreamingToolHeader::finalize`] once the full input is available.
#[derive(Debug, Default)]
pub struct StreamingToolHeader {
    active: bool,
    display_name: String,
    frame: usize,
    line_saved: bool,
}

impl StreamingToolHeader {
    pub fn new() -> Self {
        Self::default()
    }

    #[must_use]
    pub fn is_active(&self) -> bool {
        self.active
    }

    /// Start the animation with the tool's display name.
    pub fn begin<W: Write>(&mut self, out: &mut W, display_name: &str) -> io::Result<()> {
        self.active = true;
        self.display_name = String::from(display_name);
        self.frame = 0;
        self.line_saved = false;
        self.redraw(out)
    }

    /// Advance one animation frame (~1 s interval from the streaming tick loop).
    pub fn tick<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        if !self.active {
            return Ok(());
        }
        self.frame += 1;
        self.redraw(out)
    }

    /// Replace the animated line with the fully-formed static gradient header.
    pub fn finalize<W: Write>(
        &mut self,
        out: &mut W,
        display_name: &str,
        args: &str,
    ) -> io::Result<()> {
        if self.line_saved {
            queue!(
                out,
                RestorePosition,
                MoveToColumn(0),
                Clear(ClearType::CurrentLine)
            )?;
        }
        self.active = false;
        self.line_saved = false;

        let header = gradient_tool_header(display_name, args, self.frame);
        queue!(out, Print(header))?;
        writeln!(out)?;
        out.flush()
    }

    fn redraw<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        if self.line_saved {
            // RestorePosition gets us back to the correct row (the status bar may have
            // overwritten the column, so force column 0 explicitly).
            queue!(
                out,
                RestorePosition,
                MoveToColumn(0),
                Clear(ClearType::CurrentLine)
            )?;
        } else {
            // First draw: blank separator line, then save position for future redraws.
            writeln!(out)?;
            queue!(out, SavePosition)?;
            self.line_saved = true;
        }
        let header = gradient_tool_header(&self.display_name, "", self.frame);
        queue!(out, Print(header))?;
        out.flush()
    }
}

// ── Helpers ───────────────────────────────────────────────────────────────────

/// Linearly interpolate between `a` and `b` by `t ∈ [0, 1]`.
fn lerp_u8(a: u8, b: u8, t: f32) -> u8 {
    let result = f32::from(a) + (f32::from(b) - f32::from(a)) * t.clamp(0.0, 1.0);
    // Safety: clamped to [0, 255] before cast; result is always representable as u8.
    #[allow(clippy::cast_possible_truncation, clippy::cast_sign_loss)]
    {
        result.clamp(0.0, 255.0) as u8
    }
}
