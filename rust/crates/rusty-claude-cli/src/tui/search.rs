//! Full-text search across session messages (Phase 4c).
//!
//! `/search <query>` highlights matches with surrounding context from the
//! current session's message history.

/// A single search match within a session message.
#[derive(Debug, Clone)]
pub struct SearchMatch {
    /// 1-based turn number in the session.
    pub turn: usize,
    /// Role of the message author.
    pub role: String,
    /// Surrounding context lines (3 before + match + 3 after).
    pub context_lines: Vec<ContextLine>,
}

/// One line of context around a search match.
#[derive(Debug, Clone)]
pub struct ContextLine {
    pub text: String,
    pub is_match: bool,
}

const CONTEXT_RADIUS: usize = 3;

/// Search `messages` for `query`, returning up to `max_results` matches.
///
/// Each message is a tuple of `(turn, role, text)`. The function searches
/// case-insensitively and returns surrounding context lines.
pub fn search_messages(
    messages: &[(usize, &str, &str)],
    query: &str,
    max_results: usize,
) -> Vec<SearchMatch> {
    if query.is_empty() {
        return Vec::new();
    }

    let query_lower = query.to_ascii_lowercase();
    let mut results = Vec::new();

    for &(turn, role, text) in messages {
        if results.len() >= max_results {
            break;
        }

        let lines: Vec<&str> = text.lines().collect();
        for (line_idx, line) in lines.iter().enumerate() {
            if results.len() >= max_results {
                break;
            }

            if line.to_ascii_lowercase().contains(&query_lower) {
                let start = line_idx.saturating_sub(CONTEXT_RADIUS);
                let end = (line_idx + CONTEXT_RADIUS + 1).min(lines.len());

                let context: Vec<ContextLine> = (start..end)
                    .map(|i| ContextLine {
                        text: lines[i].to_string(),
                        is_match: i == line_idx,
                    })
                    .collect();

                results.push(SearchMatch {
                    turn,
                    role: role.to_string(),
                    context_lines: context,
                });
            }
        }
    }

    results
}

/// Render search results as ANSI-colored output.
#[must_use]
pub fn render_search_results(matches: &[SearchMatch], query: &str) -> String {
    use std::fmt::Write as _;
    if matches.is_empty() {
        return format!("\x1b[2mNo matches found for \"{query}\".\x1b[0m");
    }

    let mut out = String::new();
    let cyan = "\x1b[1;36m";
    let yellow = "\x1b[1;33m";
    let green = "\x1b[38;5;70m";
    let dim = "\x1b[2m";
    let bold = "\x1b[1m";
    let reset = "\x1b[0m";

    let _ = write!(
        out,
        "{cyan}Found {} match(es) for \"{bold}{query}{reset}{cyan}\":{reset}\n\n",
        matches.len()
    );

    for m in matches {
        let _ = writeln!(
            out,
            "{yellow}  Turn {turn}{reset} {dim}({role}){reset}",
            turn = m.turn,
            role = m.role,
        );

        for cl in &m.context_lines {
            if cl.is_match {
                let highlighted = highlight_query_in_line(&cl.text, query);
                let _ = writeln!(out, "{green}  → {highlighted}{reset}");
            } else {
                let _ = writeln!(out, "{dim}    {}{reset}", cl.text);
            }
        }
        out.push('\n');
    }

    out
}

/// Highlight occurrences of `query` in `line` using ANSI reverse/bold.
fn highlight_query_in_line(line: &str, query: &str) -> String {
    let query_lower = query.to_ascii_lowercase();
    let line_lower = line.to_ascii_lowercase();
    let mut result = String::with_capacity(line.len() + 32);
    let mut last_end = 0;

    while let Some(pos) = line_lower[last_end..].find(&query_lower) {
        let abs_pos = last_end + pos;
        result.push_str(&line[last_end..abs_pos]);
        result.push_str("\x1b[7m"); // reverse video
        result.push_str(&line[abs_pos..abs_pos + query.len()]);
        result.push_str("\x1b[27m"); // reset reverse
        last_end = abs_pos + query.len();
    }

    result.push_str(&line[last_end..]);
    result
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn search_finds_match_in_text() {
        let messages = vec![
            (1, "user", "How do I read a file in Rust?"),
            (2, "assistant", "You can use std::fs::read_to_string()."),
            (3, "user", "What about reading a file line by line?"),
        ];
        let results = search_messages(&messages, "read", 10);
        assert!(!results.is_empty());
        assert!(results.iter().any(|m| m.turn == 1));
        assert!(results.iter().any(|m| m.turn == 2));
    }

    #[test]
    fn search_case_insensitive() {
        let messages = vec![(1, "user", "Hello World")];
        let results = search_messages(&messages, "hello", 10);
        assert_eq!(results.len(), 1);
    }

    #[test]
    fn search_empty_query_returns_nothing() {
        let messages = vec![(1, "user", "Hello")];
        let results = search_messages(&messages, "", 10);
        assert!(results.is_empty());
    }

    #[test]
    fn search_max_results() {
        let messages: Vec<(usize, &str, &str)> =
            (1..=10).map(|i| (i, "user", "rust is great")).collect();
        let results = search_messages(&messages, "rust", 3);
        assert_eq!(results.len(), 3);
    }

    #[test]
    fn search_multiline_context() {
        let text = "line1\nmatch here\nline3\nline4\nline5\nline6\nline7";
        let messages = vec![(1, "assistant", text)];
        let results = search_messages(&messages, "match", 10);
        assert_eq!(results.len(), 1);
        assert!(results[0].context_lines.len() > 1);
    }

    #[test]
    fn render_empty_results() {
        let output = render_search_results(&[], "test");
        assert!(output.contains("No matches"));
    }

    #[test]
    fn render_with_matches() {
        let matches = vec![SearchMatch {
            turn: 1,
            role: "user".into(),
            context_lines: vec![
                ContextLine {
                    text: "some context".into(),
                    is_match: false,
                },
                ContextLine {
                    text: "find me here".into(),
                    is_match: true,
                },
            ],
        }];
        let output = render_search_results(&matches, "find");
        assert!(output.contains("Turn 1"));
        assert!(output.contains("user"));
        assert!(output.contains("find"));
    }

    #[test]
    fn test_highlight_query_in_line() {
        let result = super::highlight_query_in_line("Hello world hello", "hello");
        assert!(result.contains("\x1b[7m"));
        assert!(result.contains("\x1b[27m"));
    }

    #[test]
    fn test_highlight_no_match_unchanged() {
        let result = super::highlight_query_in_line("Hello world", "xyz");
        assert_eq!(result, "Hello world");
    }
}
