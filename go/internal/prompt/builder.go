// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// PromptBuilder assembles system prompts from a base template plus contextual information via ContextProvider interface (git branch, status, file tree, workspace info). Configurable max token budget for prompt length control.
package prompt

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultGitContextCacheTTL = 5 * time.Second
	defaultGitCommandTimeout  = 2 * time.Second
	maxGitContextBytes        = 16 * 1024
	maxFileTreeEntries        = 200
)

// PromptBuilder constructs system prompts for AI conversations.
type PromptBuilder struct {
	systemPrompt string
	context      ContextProvider
	maxTokens    int
}

// ContextProvider supplies contextual information for prompt construction.
type ContextProvider interface {
	GetGitBranch() (string, error)
	GetGitStatus() (string, error)
	GetFileTree(root string) (string, error)
	GetRecentFiles(limit int) ([]string, error)
	GetWorkspaceInfo() (string, error)
}

// NewPromptBuilder creates a prompt builder with the given system prompt.
func NewPromptBuilder(systemPrompt string, ctx ContextProvider) *PromptBuilder {
	return &PromptBuilder{
		systemPrompt: systemPrompt,
		context:      ctx,
		maxTokens:    4096,
	}
}

// Build constructs a complete prompt with system instructions and context.
func (b *PromptBuilder) Build(messages []Message, tools []ToolDefinition) (*PromptRequest, error) {
	system := b.systemPrompt

	// Append contextual information if available
	if b.context != nil {
		contextParts := make([]string, 0)

		if branch, err := b.context.GetGitBranch(); err == nil && branch != "" {
			contextParts = append(contextParts, fmt.Sprintf("Current git branch: %s", branch))
		}

		if status, err := b.context.GetGitStatus(); err == nil && status != "" {
			contextParts = append(contextParts, "Working directory status:\n"+status)
		}

		if info, err := b.context.GetWorkspaceInfo(); err == nil && info != "" {
			contextParts = append(contextParts, "Workspace context:\n"+info)
		}

		if len(contextParts) > 0 {
			system += "\n\n## Context\n" + strings.Join(contextParts, "\n")
		}
	}

	return &PromptRequest{
		System:    system,
		Messages:  messages,
		Tools:     tools,
		MaxTokens: b.maxTokens,
	}, nil
}

// BuildWithHistory constructs a prompt that includes conversation history with truncation.
func (b *PromptBuilder) BuildWithHistory(messages []Message, maxHistory int) (*PromptRequest, error) {
	// Truncate messages to fit within token budget
	truncated := b.truncateMessages(messages, maxHistory)

	return b.Build(truncated, nil)
}

// truncateMessages keeps the most recent messages that fit within limits.
func (b *PromptBuilder) truncateMessages(messages []Message, maxCount int) []Message {
	if len(messages) <= maxCount {
		return messages
	}

	// Keep system message + last N-1 messages
	result := make([]Message, 0, maxCount)
	systemIdx := -1
	for i, msg := range messages {
		if msg.Role == "system" {
			systemIdx = i
			break
		}
	}

	if systemIdx >= 0 {
		result = append(result, messages[systemIdx])
	}

	start := len(messages) - maxCount + len(result)
	if start < 0 {
		start = 0
	}

	for i := start; i < len(messages); i++ {
		result = append(result, messages[i])
	}

	return result
}

// PromptRequest is the complete request payload for an AI conversation.
type PromptRequest struct {
	System    string           `json:"system"`
	Messages  []Message        `json:"messages"`
	Tools     []ToolDefinition `json:"tools,omitempty"`
	MaxTokens int              `json:"max_tokens"`
}

// Message represents a single message in the conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// --- Context Providers ---

// FileContextProvider provides file-based context for prompts.
type FileContextProvider struct {
	rootDir        string
	cacheTTL       time.Duration
	commandTimeout time.Duration
	mu             sync.Mutex
	cache          map[string]contextCacheEntry
}

type contextCacheEntry struct {
	value     string
	err       error
	createdAt time.Time
}

// NewFileContextProvider creates a provider that reads workspace context from disk.
func NewFileContextProvider(rootDir string) *FileContextProvider {
	if rootDir == "" {
		rootDir = "."
	}
	if abs, err := filepath.Abs(rootDir); err == nil {
		rootDir = abs
	}
	return &FileContextProvider{
		rootDir:        rootDir,
		cacheTTL:       defaultGitContextCacheTTL,
		commandTimeout: defaultGitCommandTimeout,
		cache:          make(map[string]contextCacheEntry),
	}
}

// GetGitBranch returns the current git branch name.
func (p *FileContextProvider) GetGitBranch() (string, error) {
	branch, err := p.runGitCached("branch", maxGitContextBytes, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || strings.TrimSpace(branch) == "" {
		return "", err
	}
	branch = strings.TrimSpace(branch)
	if branch != "HEAD" {
		return branch, nil
	}
	commit, commitErr := p.runGitCached("detached-head", maxGitContextBytes, "rev-parse", "--short", "HEAD")
	if commitErr != nil {
		return "HEAD", nil
	}
	return "HEAD (" + strings.TrimSpace(commit) + ")", nil
}

// GetGitStatus returns the git status output.
func (p *FileContextProvider) GetGitStatus() (string, error) {
	status, err := p.runGitCached("status-short", maxGitContextBytes, "status", "--short", "--branch", "--untracked-files=normal")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(status), nil
}

// GetFileTree returns a simplified file tree for the workspace.
func (p *FileContextProvider) GetFileTree(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		root = p.rootDir
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	var entries []string
	err = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == absRoot {
			return nil
		}
		name := d.Name()
		if d.IsDir() && shouldSkipContextDir(name) {
			return filepath.SkipDir
		}
		if shouldSkipContextFile(name) {
			return nil
		}
		rel, relErr := filepath.Rel(absRoot, path)
		if relErr != nil {
			return nil
		}
		if d.IsDir() {
			rel += string(filepath.Separator)
		}
		entries = append(entries, filepath.ToSlash(rel))
		if len(entries) >= maxFileTreeEntries {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return strings.Join(entries, "\n"), nil
}

// GetRecentFiles returns recently modified files.
func (p *FileContextProvider) GetRecentFiles(limit int) ([]string, error) {
	if limit <= 0 {
		limit = 20
	}
	type recentFile struct {
		path    string
		modTime time.Time
	}
	files := make([]recentFile, 0, limit)
	err := filepath.WalkDir(p.rootDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == p.rootDir {
			return nil
		}
		name := d.Name()
		if d.IsDir() && shouldSkipContextDir(name) {
			return filepath.SkipDir
		}
		if d.IsDir() || shouldSkipContextFile(name) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(p.rootDir, path)
		if err != nil {
			return nil
		}
		files = append(files, recentFile{path: filepath.ToSlash(rel), modTime: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.After(files[j].modTime)
	})
	if len(files) > limit {
		files = files[:limit]
	}
	result := make([]string, 0, len(files))
	for _, file := range files {
		result = append(result, file.path)
	}
	return result, nil
}

// GetWorkspaceInfo returns workspace metadata for context injection.
func (p *FileContextProvider) GetWorkspaceInfo() (string, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Root directory: %s\n", p.rootDir))
	gitRoot := ""
	if root, err := p.runGitCached("git-root", maxGitContextBytes, "rev-parse", "--show-toplevel"); err == nil && strings.TrimSpace(root) != "" {
		gitRoot = strings.TrimSpace(root)
	}
	sb.WriteString(workspacePathGuidanceForRoots(p.rootDir, gitRoot))
	if gitRoot != "" {
		sb.WriteString(fmt.Sprintf("Git root: %s\n", gitRoot))
	}
	if commits, err := p.runGitCached("recent-commits", maxGitContextBytes, "log", "-5", "--oneline", "--decorate", "--no-color"); err == nil && strings.TrimSpace(commits) != "" {
		sb.WriteString("Recent commits:\n")
		sb.WriteString(strings.TrimSpace(commits) + "\n")
	}
	if diffStat, err := p.runGitCached("diff-stat", maxGitContextBytes, "diff", "--stat", "--no-color", "HEAD"); err == nil && strings.TrimSpace(diffStat) != "" {
		sb.WriteString("Diff stat:\n")
		sb.WriteString(strings.TrimSpace(diffStat) + "\n")
	}
	if recent, err := p.GetRecentFiles(10); err == nil && len(recent) > 0 {
		sb.WriteString("Recently modified files:\n")
		for _, file := range recent {
			sb.WriteString("- " + file + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// workspacePathGuidance implements the workspace path guidance operation.
func workspacePathGuidance(root string) string {
	return workspacePathGuidanceForRoots(root, "")
}

// workspacePathGuidanceForRoots implements the workspace path guidance for roots operation.
func workspacePathGuidanceForRoots(root string, gitRoot string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	gitRoot = strings.TrimSpace(gitRoot)
	pathRoot := root
	if gitRoot != "" {
		pathRoot = gitRoot
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Absolute workspace root: %s\n", root))
	if gitRoot != "" && gitRoot != root {
		sb.WriteString(fmt.Sprintf("Absolute git root: %s\n", gitRoot))
	}
	sb.WriteString("Path guidance: before calling tools with file paths, convert workspace-relative or repo-relative paths to absolute paths. ")
	sb.WriteString("Every tool-call argument that names a workspace file or directory must use an absolute path, including read_file.path, write_file.path, edit_file.path, glob_search.path, grep_search.path, and shell commands such as find, rg, cat, sed, dart, flutter, go, or python. ")
	sb.WriteString("Do not rely on the process current directory and do not pass repo-relative paths in tool-call JSON. ")
	if gitRoot != "" && gitRoot != root {
		sb.WriteString("When a user gives a repo-relative path, join it with the absolute git root. ")
	} else {
		sb.WriteString("When a user gives a repo-relative path, join it with the absolute workspace root. ")
	}
	sb.WriteString(fmt.Sprintf("For example, use %s/clients/flutter/tastecode_ui/lib/main.dart instead of clients/flutter/tastecode_ui/lib/main.dart, and use %s/clients/flutter/tastecode_ui/lib instead of clients/flutter/tastecode_ui/lib.\n", pathRoot, pathRoot))
	return sb.String()
}

// FileContextProvider.runGitCached implements the run git cached operation for the
// FileContextProvider receiver.
func (p *FileContextProvider) runGitCached(key string, maxBytes int, args ...string) (string, error) {
	now := time.Now()
	p.mu.Lock()
	if entry, ok := p.cache[key]; ok && now.Sub(entry.createdAt) <= p.cacheTTL {
		p.mu.Unlock()
		return entry.value, entry.err
	}
	p.mu.Unlock()

	value, err := p.runGit(maxBytes, args...)

	p.mu.Lock()
	p.cache[key] = contextCacheEntry{value: value, err: err, createdAt: now}
	p.mu.Unlock()
	return value, err
}

// FileContextProvider.runGit implements the run git operation for the FileContextProvider receiver.
func (p *FileContextProvider) runGit(maxBytes int, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), p.commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p.rootDir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	output, err := cmd.CombinedOutput()
	if maxBytes > 0 && len(output) > maxBytes {
		output = append(output[:maxBytes], []byte("\n... truncated ...")...)
	}
	text := string(output)
	if err != nil {
		if isNotGitRepositoryOutput(text) {
			return "", nil
		}
		return strings.TrimSpace(text), err
	}
	return strings.TrimSpace(text), nil
}

// isNotGitRepositoryOutput implements the is not git repository output operation.
func isNotGitRepositoryOutput(output string) bool {
	lower := strings.ToLower(output)
	return strings.Contains(lower, "not a git repository") ||
		strings.Contains(lower, "not a git repo") ||
		strings.Contains(lower, "no such path")
}

// shouldSkipContextDir implements the should skip context dir operation.
func shouldSkipContextDir(name string) bool {
	switch name {
	case ".git", ".tastecode", ".cache", "node_modules", "vendor", "dist", "build", "target", ".next":
		return true
	default:
		return strings.HasPrefix(name, ".") && strings.HasSuffix(name, "_cache")
	}
}

// shouldSkipContextFile implements the should skip context file operation.
func shouldSkipContextFile(name string) bool {
	switch name {
	case ".DS_Store":
		return true
	default:
		return strings.HasSuffix(name, ".log") || strings.HasSuffix(name, ".tmp")
	}
}

// TemplateContextProvider provides templated context for prompts.
type TemplateContextProvider struct {
	templates map[string]string
	variables map[string]string
}

// NewTemplateContextProvider creates a provider with custom templates and variables.
func NewTemplateContextProvider() *TemplateContextProvider {
	return &TemplateContextProvider{
		templates: make(map[string]string),
		variables: make(map[string]string),
	}
}

// AddTemplate registers a named template string.
func (p *TemplateContextProvider) AddTemplate(name, tmpl string) {
	p.templates[name] = tmpl
}

// SetVariable sets a variable for template substitution.
func (p *TemplateContextProvider) SetVariable(key, value string) {
	p.variables[key] = value
}

// GetGitBranch returns the current git branch name.
func (p *TemplateContextProvider) GetGitBranch() (string, error) {
	if v, ok := p.variables["git_branch"]; ok {
		return v, nil
	}
	return "", nil
}

// GetGitStatus returns the git status output.
func (p *TemplateContextProvider) GetGitStatus() (string, error) {
	if v, ok := p.variables["git_status"]; ok {
		return v, nil
	}
	return "", nil
}

// GetFileTree returns a simplified file tree for the workspace.
func (p *TemplateContextProvider) GetFileTree(root string) (string, error) {
	if v, ok := p.templates["file_tree"]; ok {
		return v, nil
	}
	return "", nil
}

// GetRecentFiles returns recently modified files.
func (p *TemplateContextProvider) GetRecentFiles(limit int) ([]string, error) {
	if v, ok := p.variables["recent_files"]; ok {
		return strings.Split(v, "\n"), nil
	}
	return []string{}, nil
}

// GetWorkspaceInfo returns workspace metadata for context injection.
func (p *TemplateContextProvider) GetWorkspaceInfo() (string, error) {
	if v, ok := p.templates["workspace_info"]; ok {
		return v, nil
	}
	return "", nil
}
