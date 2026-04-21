//! Scans the project codebase to estimate total size and complexity for dynamic
//! compaction threshold calculation.
//!
//! Uses `walkdir` with parallel traversal via `rayon` to efficiently scan files,
//! excluding common build artifacts and dependency directories.

use rayon::prelude::*;
use std::path::PathBuf;
use walkdir::WalkDir;

/// Patterns for directories/files that should be excluded from scanning.
const EXCLUDED_PATTERNS: &[&str] = &[
    "target",
    ".git",
    "node_modules",
    "__pycache__",
    ".cargo",
    ".venv",
    "venv",
    ".tox",
    ".eggs",
    "*.egg-info",
    ".idea",
    ".vscode",
    ".DS_Store",
    "dist",
    "build",
    "out",
];

/// Result of scanning the codebase.
#[derive(Debug, Clone)]
pub struct ScanResult {
    /// Total bytes across all scanned files.
    pub total_bytes: u64,
    /// Total lines across all scanned files.
    pub total_lines: u64,
    /// Estimated token count using `bytes / 4 + file_count` heuristic.
    pub estimated_tokens: u32,
    /// Number of source files scanned.
    pub file_count: u32,
    /// Complexity score normalized around 1.0 (100 lines/file baseline).
    pub complexity_score: f32,
}

impl Default for ScanResult {
    fn default() -> Self {
        Self {
            total_bytes: 0,
            total_lines: 0,
            estimated_tokens: 0,
            file_count: 0,
            complexity_score: 1.0,
        }
    }
}

/// Scans the project codebase and returns a summary of its size and complexity.
pub struct CodebaseScanner {
    root_path: PathBuf,
    excluded_patterns: Vec<String>,
    /// Maximum directory depth to traverse (0 = unlimited).
    max_depth: usize,
}

impl CodebaseScanner {
    /// Create a new scanner rooted at the given path.
    #[must_use]
    pub fn new(root_path: impl Into<PathBuf>) -> Self {
        Self {
            root_path: root_path.into(),
            excluded_patterns: EXCLUDED_PATTERNS.iter().map(|s| (*s).to_string()).collect(),
            max_depth: 0, // unlimited by default
        }
    }

    /// Set the maximum directory depth for traversal.
    #[must_use]
    pub fn with_max_depth(mut self, max_depth: usize) -> Self {
        self.max_depth = max_depth;
        self
    }

    /// Add an additional exclusion pattern (e.g., a custom directory name).
    #[must_use]
    pub fn with_excluded_pattern(mut self, pattern: impl Into<String>) -> Self {
        self.excluded_patterns.push(pattern.into());
        self
    }

    /// Run the scan and return the result.
    #[must_use]
    pub fn scan(&self) -> ScanResult {
        let start = std::time::Instant::now();
        let mut total_bytes: u64 = 0;
        let mut file_count: u32 = 0;

        // Collect all matching files first (single-threaded walkdir is fine for traversal)
        let walker = WalkDir::new(&self.root_path)
            .max_depth(self.max_depth)
            .follow_links(false)
            .into_iter()
            .filter_entry(|entry| self.should_include(entry));

        for entry in walker.flatten() {
            if entry.file_type().is_file() {
                if let Ok(metadata) = entry.metadata() {
                    total_bytes += metadata.len();
                    file_count += 1;
                }
            }
        }

        // Count lines in parallel using rayon
        let line_counts: Vec<u64> = self.collect_files().par_iter().filter_map(|path| {
            std::fs::read_to_string(path)
                .ok()
                .map(|content| content.lines().count() as u64)
        }).collect();

        let total_lines: u64 = line_counts.iter().sum();

        // Token estimation: ~4 chars per token + file overhead for metadata
        #[allow(clippy::cast_possible_truncation, clippy::cast_lossless)]
        let estimated_tokens = (total_bytes / 4 + u64::from(file_count)) as u32;

        let complexity_score = self.calculate_complexity(total_lines, file_count);

        let elapsed = start.elapsed();
        eprintln!(
            "[tastecode] Codebase scan complete: {} files, ~{} tokens in {:.1}ms",
            file_count, estimated_tokens, elapsed.as_secs_f64() * 1000.0
        );

        ScanResult {
            total_bytes,
            total_lines,
            estimated_tokens,
            file_count,
            complexity_score,
        }
    }

    /// Collect all file paths that pass the exclusion filter.
    fn collect_files(&self) -> Vec<PathBuf> {
        let mut files = Vec::new();
        let walker = WalkDir::new(&self.root_path)
            .max_depth(self.max_depth)
            .follow_links(false)
            .into_iter()
            .filter_entry(|entry| self.should_include(entry));

        for entry in walker.flatten() {
            if entry.file_type().is_file() {
                files.push(entry.path().to_path_buf());
            }
        }
        files
    }

    /// Check whether a directory entry should be included in the scan.
    fn should_include(&self, entry: &walkdir::DirEntry) -> bool {
        let name = entry.file_name().to_string_lossy();
        !self.excluded_patterns.iter().any(|pattern| {
            // Match against file/directory name or full path components
            if pattern.ends_with('*') {
                // Glob-like pattern: match extension prefix
                let prefix = &pattern[..pattern.len() - 1];
                name.starts_with(prefix)
            } else {
                name == *pattern || entry.path().components().any(|c| c.as_os_str().to_string_lossy() == **pattern)
            }
        })
    }

    /// Calculate a complexity score based on average lines per file.
    /// A score of 1.0 means ~100 lines/file (baseline).
    #[allow(clippy::unused_self, clippy::cast_precision_loss)]
    fn calculate_complexity(&self, total_lines: u64, file_count: u32) -> f32 {
        if file_count == 0 {
            return 1.0;
        }
        let avg_lines = (total_lines / u64::from(file_count)) as f32;
        // Normalize around 100 lines/file = score of 1.0
        (avg_lines / 100.0).clamp(0.5, 3.0)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;
    use std::io::Write;
    use std::path::Path;

    fn create_test_project(dir: &Path, files: &[(&str, &str)]) {
        fs::create_dir_all(dir).expect("create test dir");
        for (path, content) in files {
            let full_path = dir.join(path);
            if let Some(parent) = full_path.parent() {
                fs::create_dir_all(parent).ok();
            }
            let mut f = fs::File::create(&full_path).expect("create test file");
            f.write_all(content.as_bytes()).expect("write test content");
        }
    }

    #[test]
    fn scanner_excludes_target_directory() {
        let temp_dir = std::env::temp_dir().join(format!(
            "tastecode-scanner-test-{}",
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos()
        ));

        create_test_project(
            &temp_dir,
            &[
                ("src/main.rs", &"fn main() {}\n".repeat(10)),
                ("target/build.o", "binary data"),
                (".git/HEAD", "[ref: refs/heads/main]"),
            ],
        );

        let scanner = CodebaseScanner::new(&temp_dir);
        let result = scanner.scan();

        // Should have scanned main.rs but not target/.git files
        assert!(result.file_count > 0, "should find at least one file");
        assert!(
            result.total_bytes < 100,
            "target and .git should be excluded (got {} bytes)",
            result.total_bytes
        );

        fs::remove_dir_all(&temp_dir).ok();
    }

    #[test]
    fn scanner_excludes_node_modules() {
        let temp_dir = std::env::temp_dir().join(format!(
            "tastecode-scanner-test-{}",
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos()
        ));

        create_test_project(
            &temp_dir,
            &[
                ("src/app.rs", &"fn app() {}\n".repeat(5)),
                ("node_modules/pkg/index.js", "module.exports = {}"),
            ],
        );

        let scanner = CodebaseScanner::new(&temp_dir);
        let result = scanner.scan();

        assert_eq!(result.file_count, 1, "should only find src/app.rs");

        fs::remove_dir_all(&temp_dir).ok();
    }

    #[test]
    fn scanner_estimates_tokens_proportionally() {
        let temp_dir = std::env::temp_dir().join(format!(
            "tastecode-scanner-test-{}",
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos()
        ));

        let small_content = "x".repeat(100);
        let large_content = "y".repeat(10_000);

        create_test_project(&temp_dir, &[("small.rs", &small_content)]);

        let scanner_small = CodebaseScanner::new(&temp_dir);
        let result_small = scanner_small.scan();

        // Add a larger file
        fs::write(temp_dir.join("large.rs"), &large_content).ok();

        let scanner_large = CodebaseScanner::new(&temp_dir);
        let result_large = scanner_large.scan();

        assert!(
            result_large.estimated_tokens > result_small.estimated_tokens,
            "larger codebase should have higher token estimate"
        );

        fs::remove_dir_all(&temp_dir).ok();
    }

    #[test]
    fn complexity_score_normalizes_around_100_lines_per_file() {
        let temp_dir = std::env::temp_dir().join(format!(
            "tastecode-scanner-test-{}",
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos()
        ));

        // Create 1 file with ~100 lines → avg = 100, score ≈ 1.0
        create_test_project(
            &temp_dir,
            &[("medium.rs", &"line\n".repeat(100))],
        );

        let scanner = CodebaseScanner::new(&temp_dir);
        let result = scanner.scan();

        assert!(
            (result.complexity_score - 1.0).abs() < 0.2,
            "complexity should be near 1.0 for ~100 lines/file, got {}",
            result.complexity_score
        );

        fs::remove_dir_all(&temp_dir).ok();
    }

    #[test]
    fn scanner_with_max_depth_limits_traversal() {
        let temp_dir = std::env::temp_dir().join(format!(
            "tastecode-scanner-test-{}",
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos()
        ));

        create_test_project(
            &temp_dir,
            &[
                ("root.rs", "fn root() {}\n"),
                ("a/b/deep.rs", &"fn deep() {}\n".repeat(10)),
            ],
        );

        let scanner = CodebaseScanner::new(&temp_dir).with_max_depth(0); // only root level
        let result = scanner.scan();

        assert_eq!(result.file_count, 1, "should only find root.rs at depth 0");

        fs::remove_dir_all(&temp_dir).ok();
    }

    #[test]
    fn empty_project_returns_defaults() {
        let temp_dir = std::env::temp_dir().join(format!(
            "tastecode-scanner-test-{}",
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos()
        ));

        fs::create_dir_all(&temp_dir).ok();

        let scanner = CodebaseScanner::new(&temp_dir);
        let result = scanner.scan();

        assert_eq!(result.file_count, 0);
        assert_eq!(result.estimated_tokens, 0);
        assert!((result.complexity_score - 1.0).abs() < f32::EPSILON);

        fs::remove_dir_all(&temp_dir).ok();
    }

    #[test]
    fn scanner_handles_missing_root_gracefully() {
        let scanner = CodebaseScanner::new("/nonexistent/path/that/does/not/exist");
        let result = scanner.scan();

        assert_eq!(result.file_count, 0);
        assert_eq!(result.estimated_tokens, 0);
    }
}
