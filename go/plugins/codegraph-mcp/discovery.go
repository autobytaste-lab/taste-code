// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type DiscoverOptions struct {
	MaxFileBytes int64
	Include      []string
	Exclude      []string
}

type FileCandidate struct {
	Root     string
	RelPath  string
	AbsPath  string
	Language string
	Size     int64
	IsTest   bool
}

func DiscoverFiles(root string, opts DiscoverOptions) ([]FileCandidate, []Diagnostic, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, nil, os.ErrNotExist
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, err
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, errNotDirectory(absRoot)
	}

	maxFileBytes := opts.MaxFileBytes
	var candidates []FileCandidate
	var diagnostics []Diagnostic
	err = filepath.WalkDir(absRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			diagnostics = append(diagnostics, Diagnostic{Path: path, Code: "walk_error", Message: walkErr.Error()})
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != absRoot && shouldSkipDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if shouldSkipFile(name) {
			return nil
		}
		language := languageForPath(path)
		if language == "" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			diagnostics = append(diagnostics, Diagnostic{Path: path, Code: "stat_error", Message: err.Error()})
			return nil
		}
		if maxFileBytes > 0 && info.Size() > maxFileBytes && language != "markdown" {
			rel, _ := filepath.Rel(absRoot, path)
			diagnostics = append(diagnostics, Diagnostic{Path: filepath.ToSlash(rel), Code: "file_too_large", Message: "file exceeds maximum size"})
			return nil
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		candidates = append(candidates, FileCandidate{
			Root:     absRoot,
			RelPath:  rel,
			AbsPath:  path,
			Language: language,
			Size:     info.Size(),
			IsTest:   isTestPath(rel),
		})
		return nil
	})
	if err != nil {
		return nil, diagnostics, err
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].RelPath < candidates[j].RelPath })
	return candidates, diagnostics, nil
}

func shouldSkipDir(name string) bool {
	switch name {
	case ".git", "node_modules", "vendor", "dist", "build", "target", ".next", ".cache", "coverage", "__pycache__":
		return true
	default:
		return false
	}
}

func shouldSkipFile(name string) bool {
	lower := strings.ToLower(name)
	switch lower {
	case ".env", ".env.local", ".env.production", "id_rsa", "id_ed25519":
		return true
	}
	return strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") || strings.HasSuffix(lower, ".p12")
}

func languageForPath(path string) string {
	lower := strings.ToLower(path)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	case ".py":
		return "python"
	case ".c":
		return "c"
	case ".cc", ".cpp", ".cxx", ".c++", ".h", ".hh", ".hpp", ".hxx", ".h++":
		return "cpp"
	case ".sh", ".bash", ".zsh", ".ksh", ".fish":
		return "shell"
	case ".ps1", ".psm1", ".psd1":
		return "powershell"
	case ".bat", ".cmd":
		return "cmd"
	case ".term", ".terminal", ".command", ".run":
		return "terminal-script"
	case ".md", ".mdx":
		return "markdown"
	case ".html", ".htm", ".shtml":
		return "html"
	case ".css", ".scss", ".sass", ".less", ".styl":
		return "css"
	case ".dart":
		return "dart"
	case ".vue":
		return "vue"
	case ".svelte":
		return "svelte"
	case ".svg":
		return "svg"
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	default:
		switch filepath.Base(lower) {
		case "bashrc", ".bashrc", "zshrc", ".zshrc", "profile", ".profile", "bash_profile", ".bash_profile", "zprofile", ".zprofile", "makefile":
			return "shell"
		default:
			return ""
		}
	}
}

func isTestPath(rel string) bool {
	base := strings.ToLower(filepath.Base(rel))
	return strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.tsx") || strings.HasSuffix(base, ".test.js") || strings.HasSuffix(base, ".test.jsx") || strings.HasPrefix(base, "test_")
}

func errNotDirectory(path string) error {
	return &os.PathError{Op: "discover", Path: path, Err: os.ErrInvalid}
}
