// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ExcludedPatterns defines directories/files to skip (target, .git, node_modules, __pycache__, etc.) and scanDirectoryTree walks the workspace for context injection into system prompts.
package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ExcludedPatterns defines directories and files that should be excluded from scanning.
var ExcludedPatterns = []string{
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
}

// ScanResult holds the outcome of a codebase scan.
type ScanResult struct {
	TotalBytes      uint64  `json:"total_bytes"`
	TotalLines      uint64  `json:"total_lines"`
	EstimatedTokens uint32  `json:"estimated_tokens"`
	FileCount       uint32  `json:"file_count"`
	ComplexityScore float64 `json:"complexity_score"`
}

// CodebaseScanner scans the project codebase to estimate total size and complexity.
type CodebaseScanner struct {
	rootPath         string
	excludedPatterns []string
	maxDepth         int // 0 = unlimited
}

// NewCodebaseScanner creates a new scanner rooted at the given path.
func NewCodebaseScanner(rootPath string) *CodebaseScanner {
	return &CodebaseScanner{
		rootPath:         rootPath,
		excludedPatterns: append([]string{}, ExcludedPatterns...),
		maxDepth:         0, // unlimited by default
	}
}

// WithMaxDepth sets the maximum directory depth for traversal.
func (s *CodebaseScanner) WithMaxDepth(maxDepth int) *CodebaseScanner {
	s.maxDepth = maxDepth
	return s
}

// WithExcludedPattern adds an additional exclusion pattern.
func (s *CodebaseScanner) WithExcludedPattern(pattern string) *CodebaseScanner {
	s.excludedPatterns = append(s.excludedPatterns, pattern)
	return s
}

// Scan runs the scan and returns the result.
func (s *CodebaseScanner) Scan() ScanResult {
	start := time.Now()

	var totalBytes uint64
	var fileCount uint32

	files, err := s.collectFiles()
	if err != nil {
		return ScanResult{ComplexityScore: 1.0}
	}

	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			totalBytes += uint64(info.Size())
			fileCount++
		}
	}

	// Count lines in collected files
	var totalLines uint64
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		lines, err := countFileLines(path)
		if err == nil {
			totalLines += lines
		}
	}

	// Token estimation: ~4 chars per token + file overhead for metadata
	estimatedTokens := uint32(totalBytes/4 + uint64(fileCount))

	complexityScore := s.calculateComplexity(totalLines, fileCount)

	elapsed := time.Since(start).Milliseconds()
	fmt.Printf("[tastecode] Codebase scan complete: %d files, ~%d tokens in %dms\n",
		fileCount, estimatedTokens, elapsed)

	return ScanResult{
		TotalBytes:      totalBytes,
		TotalLines:      totalLines,
		EstimatedTokens: estimatedTokens,
		FileCount:       fileCount,
		ComplexityScore: complexityScore,
	}
}

// collectFiles returns all file paths that pass the exclusion filter.
func (s *CodebaseScanner) collectFiles() ([]string, error) {
	var files []string

	rootPath := s.rootPath
	if !filepath.IsAbs(rootPath) {
		var err error
		rootPath, err = filepath.Abs(rootPath)
		if err != nil {
			return nil, fmt.Errorf("codebase_scanner: cannot resolve absolute path: %w", err)
		}
	}

	err := filepath.WalkDir(rootPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip errors gracefully
		}

		// Check max depth
		if s.maxDepth > 0 {
			rel, err := filepath.Rel(rootPath, path)
			if err == nil {
				depth := strings.Count(rel, string(filepath.Separator))
				if d.IsDir() && depth >= s.maxDepth {
					return filepath.SkipDir
				}
			}
		}

		name := d.Name()

		// Check exclusion patterns
		if s.shouldExclude(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if !d.IsDir() {
			files = append(files, path)
		}

		return nil
	})

	return files, err
}

// shouldExclude checks whether a directory entry name matches any exclusion pattern.
func (s *CodebaseScanner) shouldExclude(name string) bool {
	for _, pattern := range s.excludedPatterns {
		if strings.HasSuffix(pattern, "*") {
			prefix := pattern[:len(pattern)-1]
			if strings.HasPrefix(name, prefix) {
				return true
			}
		} else if name == pattern {
			return true
		}
	}
	return false
}

// calculateComplexity computes a score based on average lines per file.
// A score of 1.0 means ~100 lines/file (baseline).
func (s *CodebaseScanner) calculateComplexity(totalLines uint64, fileCount uint32) float64 {
	if fileCount == 0 {
		return 1.0
	}

	avgLines := float64(totalLines / uint64(fileCount))
	score := avgLines / 100.0

	// Clamp between 0.5 and 3.0
	if score < 0.5 {
		score = 0.5
	} else if score > 3.0 {
		score = 3.0
	}

	return score
}

// countFileLines counts the number of lines in a file.
func countFileLines(path string) (uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}

	var lines uint64
	for _, b := range data {
		if b == '\n' {
			lines++
		}
	}
	// If file doesn't end with newline but has content, count the last line
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}

	return lines, nil
}
