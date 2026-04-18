//! Incremental assistant markdown streaming (Phase 2c).
use std::io::{self, Write};

use crossterm::cursor::{MoveDown, MoveUp, RestorePosition, SavePosition};
use crossterm::queue;
use crossterm::terminal::{Clear, ClearType};

/// Incremental assistant markdown: commit at stream-safe boundaries and redraw the tail in place.
#[derive(Debug, Default)]
pub struct IncrementalMarkdownStream {
    inner: crate::render::MarkdownStreamState,
    tail_saved: bool,
    tail_lines: u16,
}

impl IncrementalMarkdownStream {
    fn ansi_line_count(ansi: &str) -> u16 {
        u16::try_from(ansi.bytes().filter(|&b| b == b'\n').count())
            .unwrap_or(u16::MAX)
            .saturating_add(1)
    }

    fn clear_tail_visual<W: Write>(&mut self, out: &mut W) -> io::Result<()> {
        queue!(out, RestorePosition)?;
        for i in 0..self.tail_lines {
            queue!(out, Clear(ClearType::CurrentLine))?;
            if i + 1 < self.tail_lines {
                queue!(out, MoveDown(1))?;
            }
        }
        if self.tail_lines > 1 {
            queue!(out, MoveUp(self.tail_lines - 1))?;
        }
        Ok(())
    }

    pub fn push_text<W: Write>(
        &mut self,
        renderer: &crate::render::TerminalRenderer,
        delta: &str,
        out: &mut W,
        interactive: bool,
    ) -> io::Result<()> {
        let committed = self.inner.push(renderer, delta);
        if let Some(committed_ansi) = committed {
            if interactive && self.tail_saved {
                self.clear_tail_visual(out)?;
                out.flush()?;
                self.tail_saved = false;
                self.tail_lines = 0;
            }
            write!(out, "{committed_ansi}")?;
            out.flush()?;
        }

        let tail = self.inner.pending_source();
        if interactive && !tail.is_empty() {
            let tail_ansi = renderer.markdown_to_ansi(tail);
            let new_lines = Self::ansi_line_count(&tail_ansi);
            if self.tail_saved {
                self.clear_tail_visual(out)?;
            } else {
                queue!(out, SavePosition)?;
                self.tail_saved = true;
            }
            self.tail_lines = new_lines;
            write!(out, "{tail_ansi}")?;
            out.flush()?;
        } else if tail.is_empty() && self.tail_saved && interactive {
            self.clear_tail_visual(out)?;
            out.flush()?;
            self.tail_saved = false;
            self.tail_lines = 0;
        }
        Ok(())
    }

    pub fn flush<W: Write>(
        &mut self,
        renderer: &crate::render::TerminalRenderer,
        out: &mut W,
        interactive: bool,
    ) -> io::Result<()> {
        if interactive && self.tail_saved {
            self.clear_tail_visual(out)?;
            out.flush()?;
            self.tail_saved = false;
            self.tail_lines = 0;
        }
        if let Some(rendered) = self.inner.flush(renderer) {
            write!(out, "{rendered}")?;
            out.flush()?;
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::render::TerminalRenderer;

    #[test]
    fn incremental_flushes_then_keeps_tail() {
        let renderer = TerminalRenderer::new();
        let mut inc = IncrementalMarkdownStream::default();
        let mut out = Vec::new();
        inc.push_text(&renderer, "Hello", &mut out, false).unwrap();
        inc.push_text(&renderer, "\n\nWorld", &mut out, false)
            .unwrap();
        inc.flush(&renderer, &mut out, false).unwrap();
        let s = String::from_utf8_lossy(&out);
        assert!(s.contains("Hello"));
        assert!(s.contains("World"));
    }
}
