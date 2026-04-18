//! Interactive session picker for /session list and /resume (Phase 4b).
//!
//! Provides a mini full-screen selector: arrow keys navigate, Enter selects,
//! Esc cancels, typing filters by session title/ID.

use std::io::{self, Write};

use crossterm::{
    cursor,
    event::{self, Event, KeyCode, KeyEvent, KeyModifiers},
    execute, queue,
    style::{self, Attribute, Color, Print, SetAttribute, SetForegroundColor},
    terminal::{self, ClearType},
};

/// A session entry shown in the picker.
#[derive(Debug, Clone)]
pub struct SessionEntry {
    pub id: String,
    pub title: String,
    /// Human-readable relative time, e.g. "2h ago".
    pub last_updated: String,
    pub message_count: usize,
}

/// Result of the picker interaction.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum PickerResult {
    /// User selected a session.
    Selected(String),
    /// User cancelled (Esc / Ctrl-C).
    Cancelled,
}

/// Run the interactive session picker, returning the selected session ID or Cancelled.
///
/// The caller provides the list of sessions. This function takes over the terminal
/// with a mini raw-mode loop until the user picks one or cancels.
pub fn run_session_picker(sessions: &[SessionEntry]) -> io::Result<PickerResult> {
    if sessions.is_empty() {
        println!("\x1b[2mNo sessions found.\x1b[0m");
        return Ok(PickerResult::Cancelled);
    }

    let mut selected: usize = 0;
    let mut filter: String = String::new();
    let mut stdout = io::stdout();

    loop {
        let filtered = filter_sessions(sessions, &filter);
        let (cols, rows) = terminal::size()?;

        draw_picker(&mut stdout, &filtered, selected, &filter, cols, rows)?;

        let ev = event::read()?;
        match ev {
            Event::Key(KeyEvent { code, modifiers, .. }) => {
                let ctrl = modifiers.contains(KeyModifiers::CONTROL);
                match code {
                    KeyCode::Up => {
                        if !filtered.is_empty() {
                            selected = if selected == 0 {
                                filtered.len() - 1
                            } else {
                                selected - 1
                            };
                        }
                    }
                    KeyCode::Down => {
                        if !filtered.is_empty() {
                            selected = (selected + 1) % filtered.len();
                        }
                    }
                    KeyCode::Enter => {
                        if !filtered.is_empty() && selected < filtered.len() {
                            clear_picker(&mut stdout, rows)?;
                            return Ok(PickerResult::Selected(filtered[selected].id.clone()));
                        }
                    }
                    KeyCode::Esc | KeyCode::Char('c') if ctrl => {
                        clear_picker(&mut stdout, rows)?;
                        return Ok(PickerResult::Cancelled);
                    }
                    KeyCode::Char('q') if filter.is_empty() => {
                        clear_picker(&mut stdout, rows)?;
                        return Ok(PickerResult::Cancelled);
                    }
                    KeyCode::Backspace => {
                        filter.pop();
                        selected = 0;
                    }
                    KeyCode::Char(ch) if !ctrl => {
                        filter.push(ch);
                        selected = 0;
                    }
                    _ => {}
                }
            }
            Event::Resize(_, new_rows) => {
                // Just redraw at the new size
                let _ = new_rows;
            }
            _ => {}
        }
    }
}

fn filter_sessions<'a>(sessions: &'a [SessionEntry], filter: &str) -> Vec<&'a SessionEntry> {
    if filter.is_empty() {
        return sessions.iter().collect();
    }
    let lower = filter.to_ascii_lowercase();
    sessions
        .iter()
        .filter(|s| {
            s.title.to_ascii_lowercase().contains(&lower)
                || s.id.to_ascii_lowercase().contains(&lower)
        })
        .collect()
}

fn draw_picker(
    stdout: &mut io::Stdout,
    sessions: &[&SessionEntry],
    selected: usize,
    filter: &str,
    cols: u16,
    rows: u16,
) -> io::Result<()> {
    let usable = (usize::from(rows).saturating_sub(5)).max(3); // header + footer + borders
    let max_visible = sessions.len().min(usable);
    let scroll_offset = if selected >= max_visible {
        selected - max_visible + 1
    } else {
        0
    };

    // Title bar
    queue!(
        stdout,
        cursor::MoveTo(0, 0),
        terminal::Clear(ClearType::CurrentLine),
        SetForegroundColor(Color::Cyan),
        SetAttribute(Attribute::Bold),
        Print(format!(
            "  ┌─ Sessions {:>width$}┐",
            "",
            width = usize::from(cols).saturating_sub(15)
        )),
        style::ResetColor,
    )?;

    // Session rows
    for i in 0..max_visible {
        let idx = i + scroll_offset;
        if idx >= sessions.len() {
            break;
        }
        let s = &sessions[idx];
        let is_selected = idx == selected;

        queue!(stdout, cursor::MoveTo(0, (i + 1) as u16))?;

        if is_selected {
            queue!(
                stdout,
                SetForegroundColor(Color::Yellow),
                SetAttribute(Attribute::Bold),
                Print("  > "),
            )?;
        } else {
            queue!(
                stdout,
                SetForegroundColor(Color::DarkGrey),
                Print("    "),
            )?;
        }

        let id_short = if s.id.len() > 8 {
            &s.id[..8]
        } else {
            &s.id
        };
        let title_trunc = truncate_str(&s.title, usize::from(cols).saturating_sub(35));

        let row = format!(
            "{id_short}  \"{title_trunc}\"  {count} msgs  {ago}",
            id_short = id_short,
            title_trunc = title_trunc,
            count = s.message_count,
            ago = s.last_updated,
        );

        queue!(stdout, Print(row), style::ResetColor)?;
    }

    // Filter line
    let filter_row = max_visible as u16 + 1;
    queue!(
        stdout,
        cursor::MoveTo(0, filter_row),
        terminal::Clear(ClearType::CurrentLine),
        SetForegroundColor(Color::DarkGrey),
        Print(format!("  Filter: {filter}_")),
        style::ResetColor,
    )?;

    // Footer hint
    queue!(
        stdout,
        cursor::MoveTo(0, filter_row + 1),
        terminal::Clear(ClearType::CurrentLine),
        SetForegroundColor(Color::DarkGrey),
        Print("  ↑↓ navigate · Enter select · Esc cancel · type to filter"),
        style::ResetColor,
    )?;

    stdout.flush()?;
    Ok(())
}

fn clear_picker(stdout: &mut io::Stdout, rows: u16) -> io::Result<()> {
    for i in 0..=rows.min(30) {
        queue!(
            stdout,
            cursor::MoveTo(0, i),
            terminal::Clear(ClearType::CurrentLine),
        )?;
    }
    stdout.flush()?;
    Ok(())
}

fn truncate_str(s: &str, max: usize) -> String {
    if s.chars().count() <= max {
        return s.to_string();
    }
    let mut result: String = s.chars().take(max.saturating_sub(1)).collect();
    result.push('…');
    result
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn filter_by_title() {
        let sessions = vec![
            SessionEntry {
                id: "abc123".into(),
                title: "Fix auth bug".into(),
                last_updated: "2h ago".into(),
                message_count: 10,
            },
            SessionEntry {
                id: "def456".into(),
                title: "Add streaming".into(),
                last_updated: "1d ago".into(),
                message_count: 5,
            },
        ];
        let filtered = filter_sessions(&sessions, "auth");
        assert_eq!(filtered.len(), 1);
        assert_eq!(filtered[0].id, "abc123");
    }

    #[test]
    fn filter_by_id() {
        let sessions = vec![
            SessionEntry {
                id: "abc123".into(),
                title: "Fix auth bug".into(),
                last_updated: "2h ago".into(),
                message_count: 10,
            },
        ];
        let filtered = filter_sessions(&sessions, "ABC");
        assert_eq!(filtered.len(), 1);
    }

    #[test]
    fn filter_empty_returns_all() {
        let sessions = vec![
            SessionEntry {
                id: "abc".into(),
                title: "test".into(),
                last_updated: "now".into(),
                message_count: 1,
            },
        ];
        let filtered = filter_sessions(&sessions, "");
        assert_eq!(filtered.len(), 1);
    }

    #[test]
    fn filter_no_match_returns_empty() {
        let sessions = vec![SessionEntry {
            id: "abc".into(),
            title: "test".into(),
            last_updated: "now".into(),
            message_count: 1,
        }];
        let filtered = filter_sessions(&sessions, "xyz");
        assert!(filtered.is_empty());
    }

    #[test]
    fn truncate_long_string() {
        let s = "a".repeat(100);
        let t = truncate_str(&s, 10);
        assert_eq!(t.chars().count(), 10);
        assert!(t.ends_with('…'));
    }
}
