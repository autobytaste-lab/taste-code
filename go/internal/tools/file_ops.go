package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// FileOps handles file read, write, edit, glob, and grep operations.
type FileOps struct {
	baseDir string // workspace root for safety
}

// NewFileOps creates a new FileOps with the given base directory.
func NewFileOps(baseDir string) *FileOps {
	return &FileOps{baseDir: filepath.Clean(baseDir)}
}

// ReadFile reads and returns the contents of a file.
func (f *FileOps) ReadFile(path string) (string, error) {
	absPath, err := f.resolvePath(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}

	return string(data), nil
}

// WriteFile writes content to a file, creating parent directories if needed.
func (f *FileOps) WriteFile(path string, content string) error {
	absPath, err := f.resolvePath(path)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	dir := filepath.Dir(absPath)
	if dir != "." && dir != "/" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory: %w", err)
		}
	}

	if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}

// EditFile replaces the first occurrence of oldStr with newStr in a file.
func (f *FileOps) EditFile(path string, oldStr string, newStr string) error {
	absPath, err := f.resolvePath(path)
	if err != nil {
		return fmt.Errorf("edit %s: %w", path, err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("read file for edit: %w", err)
	}

	content := string(data)
	if !strings.Contains(content, oldStr) {
		return fmt.Errorf("string not found in file")
	}

	newContent := strings.Replace(content, oldStr, newStr, 1)
	if err := os.WriteFile(absPath, []byte(newContent), 0o644); err != nil {
		return fmt.Errorf("write edited file: %w", err)
	}

	return nil
}

// GlobFiles returns a list of paths matching the given glob pattern.
func (f *FileOps) GlobFiles(pattern string) ([]string, error) {
	relPattern := strings.TrimPrefix(filepath.Clean(pattern), "/")

	matches, err := doublestar.Glob(os.DirFS(f.baseDir), relPattern)
	if err != nil {
		return nil, fmt.Errorf("glob: %w", err)
	}

	var results []string
	for _, m := range matches {
		fullPath := filepath.Join(f.baseDir, m)
		info, err := os.Stat(fullPath)
		if err != nil || !info.IsDir() {
			continue
		}
		results = append(results, fullPath)
	}

	return results, nil
}

// GrepSearch searches for a regex pattern in files matching the given glob.
func (f *FileOps) GrepSearch(pattern string, globPattern string, beforeCtx int, afterCtx int) ([]string, error) {
	matches, err := f.GlobFiles(globPattern)
	if err != nil {
		return nil, fmt.Errorf("grep glob: %w", err)
	}

	var results []string
	for _, file := range matches {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}

		lines := strings.Split(string(data), "\n")
		matchedLines := grepLines(lines, pattern, beforeCtx, afterCtx)

		for _, line := range matchedLines {
			results = append(results, fmt.Sprintf("%s:%s", file, line))
		}
	}

	return results, nil
}

// resolvePath resolves a relative path against the base directory with safety checks.
func (f *FileOps) resolvePath(path string) (string, error) {
	if filepath.IsAbs(path) {
		abs := filepath.Clean(path)
		if !strings.HasPrefix(abs, f.baseDir+"/") && abs != f.baseDir {
			return "", fmt.Errorf("path outside workspace: %s", path)
		}
		return abs, nil
	}

	rel := filepath.Clean(filepath.Join(f.baseDir, path))
	if strings.Contains(path, "..") {
		return "", fmt.Errorf("path traversal not allowed: %s", path)
	}

	if !strings.HasPrefix(rel, f.baseDir+"/") && rel != f.baseDir {
		return "", fmt.Errorf("path outside workspace: %s", path)
	}

	return rel, nil
}

// grepLines returns lines matching the pattern with context.
func grepLines(lines []string, pattern string, beforeCtx int, afterCtx int) []string {
	var results []string
	matchedIndices := make(map[int]bool)

	for i, line := range lines {
		if strings.Contains(line, pattern) {
			matchedIndices[i] = true
		}
	}

	for idx := range matchedIndices {
		start := idx - beforeCtx
		if start < 0 {
			start = 0
		}
		end := idx + afterCtx + 1
		if end > len(lines) {
			end = len(lines)
		}

		for j := start; j < end; j++ {
			prefix := ""
			if j == idx {
				prefix = ">>>"
			} else if j >= idx-beforeCtx && j <= idx+afterCtx {
				prefix = "   "
			}
			results = append(results, fmt.Sprintf("%s %d: %s", prefix, j+1, lines[j]))
		}
	}

	return results
}
