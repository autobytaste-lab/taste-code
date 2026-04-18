//! Inline pager for long slash-command output (Phase 4a).
//!
//! When output exceeds terminal height the caller can route the text through
//! `paginate()` which enters a mini raw-mode loop: ↑↓/j/k scroll, q/Esc quit.

use std::io::{self, Write};

use crossterm::{
    cursor,
    event::{self, Event, KeyCode, KeyEvent},
    execute, queue,
    style::{self, Color, Print, SetForegroundColor},
    terminal::{self, ClearType},
};

/// Run an inline pager over `text`, returning once the user dismisses it.
///
/// The caller is expected to already be in raw-mode (the REPL holds it).
/// On return the pager restores the cursor to its entry position.
pub fn paginate(text: &str) -> io::Result<()> {
    let lines: Vec<&str> = text.lines().collect();
    if lines.is_empty() {
        return Ok(());
    }

    let (cols, rows) = terminal::size()?;
    let usable_rows = usize::from(rows).saturating_sub(2); // reserve prompt + hint
    let usable_rows = usable_rows.max(3);

    if lines.len() <= usable_rows {
        // Output fits on one screen — no pager needed.
        println!("{text}");
        return Ok(());
    }

    let max_scroll = lines.len().saturating_sub(usable_rows);
    let mut scroll: usize = 0;

    let mut stdout = io::stdout();

    // Initial draw
    draw_page(&mut stdout, &lines, scroll, usable_rows, cols)?;

    loop {
        let ev = event::read()?;
        match ev {
            Event::Key(KeyEvent {
                code, modifiers, ..
            }) => {
                let ctrl = modifiers.contains(event::KeyModifiers::CONTROL);
                match code {
                    KeyCode::Up | KeyCode::Char('k') => {
                        scroll = scroll.saturating_sub(1);
                    }
                    KeyCode::Down | KeyCode::Char('j') => {
                        scroll = (scroll + 1).min(max_scroll);
                    }
                    KeyCode::Char('b') | KeyCode::PageUp => {
                        scroll = scroll.saturating_sub(usable_rows);
                    }
                    KeyCode::Char(' ' | 'f') | KeyCode::PageDown => {
                        scroll = (scroll + usable_rows).min(max_scroll);
                    }
                    KeyCode::Char('g') | KeyCode::Home => {
                        scroll = 0;
                    }
                    KeyCode::Char('G') | KeyCode::End => {
                        scroll = max_scroll;
                    }
                    KeyCode::Char('q') | KeyCode::Esc => {
                        // Clear pager lines, restore cursor
                        clear_page(&mut stdout, usable_rows)?;
                        return Ok(());
                    }
                    KeyCode::Char('c') if ctrl => {
                        clear_page(&mut stdout, usable_rows)?;
                        return Ok(());
                    }
                    _ => {}
                }
                draw_page(&mut stdout, &lines, scroll, usable_rows, cols)?;
            }
            Event::Resize(new_cols, new_rows) => {
                // Recalculate usable space on resize
                let new_usable = usize::from(new_rows).saturating_sub(2).max(3);
                let new_max = lines.len().saturating_sub(new_usable);
                scroll = scroll.min(new_max);
                draw_page(&mut stdout, &lines, scroll, new_usable, new_cols)?;
            }
            _ => {}
        }
    }
}

#[allow(clippy::cast_possible_truncation)]
fn draw_page(
    stdout: &mut io::Stdout,
    lines: &[&str],
    scroll: usize,
    visible_rows: usize,
    cols: u16,
) -> io::Result<()> {
    // Move cursor to start of pager region and draw visible lines
    queue!(stdout, cursor::MoveTo(0, 0))?;

    let end = (scroll + visible_rows).min(lines.len());
    for (i, line) in lines[scroll..end].iter().enumerate() {
        // Truncate line to terminal width to avoid wrapping
        let display_line = truncate_to_visible(line, usize::from(cols).saturating_sub(1));
        queue!(
            stdout,
            terminal::Clear(ClearType::CurrentLine),
            cursor::MoveTo(0, i as u16),
            Print(display_line),
        )?;
    }

    // Clear any remaining lines in the pager area
    for i in end - scroll..visible_rows {
        queue!(
            stdout,
            cursor::MoveTo(0, i as u16),
            terminal::Clear(ClearType::CurrentLine),
        )?;
    }

    // Footer hint line
    let total = lines.len();
    let pct = ((scroll + visible_rows) * 100) / total.max(1);
    let hint = format!(
        "── line {}-{}/{} ({}%) ↑↓ jk q quit ──",
        scroll + 1,
        end,
        total,
        pct
    );
    queue!(
        stdout,
        cursor::MoveTo(0, visible_rows as u16),
        terminal::Clear(ClearType::CurrentLine),
        SetForegroundColor(Color::DarkGrey),
        Print(hint),
        style::ResetColor,
    )?;

    stdout.flush()?;
    Ok(())
}

#[allow(clippy::cast_possible_truncation)]
fn clear_page(stdout: &mut io::Stdout, rows: usize) -> io::Result<()> {
    for i in 0..=rows as u16 {
        queue!(
            stdout,
            cursor::MoveTo(0, i),
            terminal::Clear(ClearType::CurrentLine),
        )?;
    }
    stdout.flush()?;
    Ok(())
}

/// Truncate a string to `max_cells` visible width cells, respecting ANSI escapes naively.
fn truncate_to_visible(s: &str, max_cells: usize) -> String {
    let mut cells = 0usize;
    let mut chars = s.chars().peekable();
    let mut in_escape = false;
    let mut result = String::with_capacity(s.len().min(max_cells * 4));

    for ch in chars.by_ref() {
        if ch == '\x1b' {
            in_escape = true;
            result.push(ch);
            continue;
        }
        if in_escape {
            result.push(ch);
            if ch.is_ascii_alphabetic() {
                in_escape = false;
            }
            continue;
        }
        let w = unicode_width_char(ch).unwrap_or(0);
        if cells + w > max_cells {
            break;
        }
        cells += w;
        result.push(ch);
    }
    result
}

/// `unicode_width` for a single char.
fn unicode_width_char(ch: char) -> Option<usize> {
    unicode_width::UnicodeWidthChar::width(ch)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn truncate_plain_ascii() {
        assert_eq!(truncate_to_visible("hello world", 5), "hello");
    }

    #[test]
    fn truncate_preserves_ansi() {
        let s = "\x1b[1mhi\x1b[0m there";
        let t = truncate_to_visible(s, 4);
        // Should keep the ANSI escapes and visible chars
        assert!(t.contains("\x1b[1m"));
        assert!(t.contains("\x1b[0m"));
    }

    #[test]
    fn truncate_empty() {
        assert_eq!(truncate_to_visible("", 10), "");
    }

    #[test]
    fn truncate_longer_than_input() {
        assert_eq!(truncate_to_visible("ab", 10), "ab");
    }
}
