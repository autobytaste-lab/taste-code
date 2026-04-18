//! ANSI-colored unified `git diff` output (Phase 3b).

const RESET: &str = "\x1b[0m";
const DIM: &str = "\x1b[2m";
const GREEN: &str = "\x1b[38;5;70m";
const RED: &str = "\x1b[38;5;203m";
const CYAN_BOLD: &str = "\x1b[1;36m";

#[must_use]
pub fn colorize_git_diff(text: &str) -> String {
    if text.is_empty() {
        return String::new();
    }
    let mut out = String::with_capacity(text.len() + text.lines().count() * 16);
    for line in text.lines() {
        let styled = diff_line_style(line);
        out.push_str(&styled);
        out.push('\n');
    }
    if !text.ends_with('\n') {
        out.pop(); // drop extra newline we added for the last line
    }
    out
}

fn diff_line_style(line: &str) -> String {
    if line.starts_with("@@") {
        return format!("{CYAN_BOLD}{line}{RESET}");
    }
    if line.starts_with("+++ ")
        || line.starts_with("--- ")
        || line.starts_with("diff --git ")
        || line.starts_with("index ")
        || line.starts_with("similarity index ")
        || line.starts_with("Binary files ")
        || line.starts_with("new file mode")
        || line.starts_with("deleted file mode")
        || line.starts_with("rename from")
        || line.starts_with("rename to")
        || line.starts_with("new mode")
        || line.starts_with("old mode")
    {
        return format!("{CYAN_BOLD}{line}{RESET}");
    }
    if let Some(rest) = line.strip_prefix('+') {
        return format!("{GREEN}+{rest}{RESET}");
    }
    if let Some(rest) = line.strip_prefix('-') {
        return format!("{RED}-{rest}{RESET}");
    }
    format!("{DIM}{line}{RESET}")
}

#[cfg(test)]
mod tests {
    use super::colorize_git_diff;

    #[test]
    fn colors_plus_minus_and_hunk() {
        let raw = "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -0,0 +1,2 @@\n+hi\n context\n-old\n";
        let c = colorize_git_diff(raw);
        assert!(c.contains("\x1b[38;5;70m"));
        assert!(c.contains("\x1b[38;5;203m"));
        assert!(c.contains("\x1b[1;36m"));
        assert!(c.contains("+++ b/x"));
    }

    #[test]
    fn triple_plus_is_meta_not_addition() {
        let line = colorize_git_diff("+++ b/foo.rs");
        assert!(line.contains("+++ b/foo.rs"));
        assert!(!line.contains("\x1b[38;5;70m+++"));
    }
}
