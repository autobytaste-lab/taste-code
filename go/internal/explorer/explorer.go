// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package explorer builds bounded, cached codebase snapshots by running
// independent discovery jobs in parallel.
package explorer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultTimeout     = 10 * time.Second
	defaultJobTimeout  = 5 * time.Second
	defaultCacheTTL    = 15 * time.Second
	defaultFileLimit   = 2000
	defaultRecentLimit = 20
)

// CodebaseSnapshot is the shared result model for codebase exploration.
type CodebaseSnapshot struct {
	Root        string
	Languages   map[string]int
	Files       []FileInfo
	RecentFiles []string
	Packages    []PackageInfo
	Tests       []TestInfo
	Configs     []ConfigInfo
	Git         GitSnapshot
	Features    []FeatureArea
	Warnings    []ExplorerWarning
	CollectedAt time.Time
}

type FileInfo struct {
	Path     string
	Size     int64
	ModTime  time.Time
	Language string
}

type PackageInfo struct {
	Path string
	Kind string
}

type TestInfo struct {
	Path string
	Kind string
}

type ConfigInfo struct {
	Path string
	Kind string
}

type GitSnapshot struct {
	Root          string
	Branch        string
	Status        string
	RecentCommits string
	DiffStat      string
	Head          string
}

type FeatureArea struct {
	Name  string
	Paths []string
}

type ExplorerWarning struct {
	Job     string
	Message string
}

// PartialSnapshot is returned by one explorer job and merged into the final snapshot.
type PartialSnapshot struct {
	Languages   map[string]int
	Files       []FileInfo
	RecentFiles []string
	Packages    []PackageInfo
	Tests       []TestInfo
	Configs     []ConfigInfo
	Git         *GitSnapshot
	Features    []FeatureArea
	Warnings    []ExplorerWarning
}

// Job is one independent codebase discovery unit.
type Job interface {
	Name() string
	Critical() bool
	Timeout() time.Duration
	Run(context.Context, string) (PartialSnapshot, error)
}

// JobFunc adapts a function into a Job for tests and lightweight custom jobs.
type JobFunc struct {
	JobName     string
	IsCritical  bool
	JobTimeout  time.Duration
	RunFunction func(context.Context, string) (PartialSnapshot, error)
}

// JobFunc.Name implements the name operation for the JobFunc receiver.
func (j JobFunc) Name() string { return j.JobName }

// JobFunc.Critical implements the critical operation for the JobFunc receiver.
func (j JobFunc) Critical() bool {
	return j.IsCritical
}

// JobFunc.Timeout implements the timeout operation for the JobFunc receiver.
func (j JobFunc) Timeout() time.Duration {
	return j.JobTimeout
}

// JobFunc.Run runs run for the JobFunc receiver.
func (j JobFunc) Run(ctx context.Context, root string) (PartialSnapshot, error) {
	if j.RunFunction == nil {
		return PartialSnapshot{}, nil
	}
	return j.RunFunction(ctx, root)
}

// Options controls explorer concurrency, cache, and job selection.
type Options struct {
	Concurrency int
	Timeout     time.Duration
	CacheTTL    time.Duration
	Jobs        []Job
}

// Runner executes explorer jobs with bounded parallelism.
type Runner struct {
	options Options
	mu      sync.Mutex
	cache   map[string]cacheEntry
}

type cacheEntry struct {
	snapshot *CodebaseSnapshot
	created  time.Time
}

// NewRunner constructs and returns runner.
func NewRunner(options Options) *Runner {
	if options.Concurrency <= 0 {
		options.Concurrency = runtime.NumCPU()
		if options.Concurrency > 16 {
			options.Concurrency = 16
		}
		if options.Concurrency < 1 {
			options.Concurrency = 1
		}
	}
	if options.Timeout <= 0 {
		options.Timeout = defaultTimeout
	}
	if options.CacheTTL <= 0 {
		options.CacheTTL = defaultCacheTTL
	}
	if len(options.Jobs) == 0 {
		options.Jobs = DefaultJobs()
	}
	return &Runner{options: options, cache: make(map[string]cacheEntry)}
}

// Runner.Explore implements the explore operation for the Runner receiver.
func (r *Runner) Explore(ctx context.Context, root string) (*CodebaseSnapshot, error) {
	if r == nil {
		r = NewRunner(Options{})
	}
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	key := filepath.Clean(absRoot)

	r.mu.Lock()
	if entry, ok := r.cache[key]; ok && now.Sub(entry.created) <= r.options.CacheTTL {
		snapshot := entry.snapshot.Clone()
		r.mu.Unlock()
		return snapshot, nil
	}
	r.mu.Unlock()

	runCtx, cancel := context.WithTimeout(ctx, r.options.Timeout)
	defer cancel()

	type jobResult struct {
		index   int
		name    string
		partial PartialSnapshot
		err     error
	}
	jobs := append([]Job(nil), r.options.Jobs...)
	results := make([]jobResult, len(jobs))
	sem := make(chan struct{}, r.options.Concurrency)
	var wg sync.WaitGroup

	for i, job := range jobs {
		i, job := i, job
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-runCtx.Done():
				results[i] = jobResult{index: i, name: job.Name(), err: runCtx.Err()}
				return
			}
			timeout := job.Timeout()
			if timeout <= 0 {
				timeout = defaultJobTimeout
			}
			jobCtx, jobCancel := context.WithTimeout(runCtx, timeout)
			defer jobCancel()
			partial, err := job.Run(jobCtx, absRoot)
			results[i] = jobResult{index: i, name: job.Name(), partial: partial, err: err}
		}()
	}
	wg.Wait()

	snapshot := &CodebaseSnapshot{
		Root:        absRoot,
		Languages:   make(map[string]int),
		CollectedAt: now,
	}
	var criticalErr error
	for i, result := range results {
		job := jobs[i]
		if result.err != nil {
			snapshot.Warnings = append(snapshot.Warnings, ExplorerWarning{Job: result.name, Message: result.err.Error()})
			if job.Critical() && criticalErr == nil {
				criticalErr = fmt.Errorf("explorer job %s failed: %w", result.name, result.err)
			}
			continue
		}
		snapshot.merge(result.name, result.partial)
	}
	snapshot.normalize()

	if criticalErr != nil {
		return snapshot, criticalErr
	}
	r.mu.Lock()
	r.cache[key] = cacheEntry{snapshot: snapshot.Clone(), created: now}
	r.mu.Unlock()
	return snapshot, nil
}

// Runner.Invalidate implements the invalidate operation for the Runner receiver.
func (r *Runner) Invalidate(root string) {
	if r == nil {
		return
	}
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = root
	}
	r.mu.Lock()
	delete(r.cache, filepath.Clean(absRoot))
	r.mu.Unlock()
}

// CodebaseSnapshot.Clone clones clone for the CodebaseSnapshot receiver.
func (s *CodebaseSnapshot) Clone() *CodebaseSnapshot {
	if s == nil {
		return nil
	}
	clone := *s
	clone.Languages = make(map[string]int, len(s.Languages))
	for k, v := range s.Languages {
		clone.Languages[k] = v
	}
	clone.Files = append([]FileInfo(nil), s.Files...)
	clone.RecentFiles = append([]string(nil), s.RecentFiles...)
	clone.Packages = append([]PackageInfo(nil), s.Packages...)
	clone.Tests = append([]TestInfo(nil), s.Tests...)
	clone.Configs = append([]ConfigInfo(nil), s.Configs...)
	clone.Features = append([]FeatureArea(nil), s.Features...)
	clone.Warnings = append([]ExplorerWarning(nil), s.Warnings...)
	return &clone
}

// CodebaseSnapshot.merge implements the merge operation for the CodebaseSnapshot receiver.
func (s *CodebaseSnapshot) merge(jobName string, partial PartialSnapshot) {
	for lang, count := range partial.Languages {
		if s.Languages == nil {
			s.Languages = make(map[string]int)
		}
		s.Languages[lang] += count
	}
	s.Files = append(s.Files, partial.Files...)
	s.RecentFiles = append(s.RecentFiles, partial.RecentFiles...)
	s.Packages = append(s.Packages, partial.Packages...)
	s.Tests = append(s.Tests, partial.Tests...)
	s.Configs = append(s.Configs, partial.Configs...)
	if partial.Git != nil {
		s.Git = *partial.Git
	}
	s.Features = append(s.Features, partial.Features...)
	for _, warning := range partial.Warnings {
		if warning.Job == "" {
			warning.Job = jobName
		}
		s.Warnings = append(s.Warnings, warning)
	}
}

// CodebaseSnapshot.normalize implements the normalize operation for the CodebaseSnapshot receiver.
func (s *CodebaseSnapshot) normalize() {
	sort.Slice(s.Files, func(i, j int) bool { return s.Files[i].Path < s.Files[j].Path })
	sort.Strings(s.RecentFiles)
	sort.Slice(s.Packages, func(i, j int) bool { return s.Packages[i].Path < s.Packages[j].Path })
	sort.Slice(s.Tests, func(i, j int) bool { return s.Tests[i].Path < s.Tests[j].Path })
	sort.Slice(s.Configs, func(i, j int) bool { return s.Configs[i].Path < s.Configs[j].Path })
	sort.Slice(s.Features, func(i, j int) bool { return s.Features[i].Name < s.Features[j].Name })
	sort.Slice(s.Warnings, func(i, j int) bool {
		if s.Warnings[i].Job == s.Warnings[j].Job {
			return s.Warnings[i].Message < s.Warnings[j].Message
		}
		return s.Warnings[i].Job < s.Warnings[j].Job
	})
}

// DefaultJobs implements the default jobs operation.
func DefaultJobs() []Job {
	return []Job{
		GitJob{},
		FileInventoryJob{Limit: defaultFileLimit, RecentLimit: defaultRecentLimit},
		ConfigJob{},
		FeatureJob{},
	}
}

type GitJob struct{}

// GitJob.Name implements the name operation for the GitJob receiver.
func (GitJob) Name() string { return "git" }

// GitJob.Critical implements the critical operation for the GitJob receiver.
func (GitJob) Critical() bool { return false }

// GitJob.Timeout implements the timeout operation for the GitJob receiver.
func (GitJob) Timeout() time.Duration { return 3 * time.Second }

// GitJob.Run runs run for the GitJob receiver.
func (GitJob) Run(ctx context.Context, root string) (PartialSnapshot, error) {
	gitRoot, _ := runGit(ctx, root, 16*1024, "rev-parse", "--show-toplevel")
	branch, _ := runGit(ctx, root, 16*1024, "rev-parse", "--abbrev-ref", "HEAD")
	head, _ := runGit(ctx, root, 16*1024, "rev-parse", "--short", "HEAD")
	status, _ := runGit(ctx, root, 16*1024, "status", "--short", "--branch", "--untracked-files=normal")
	commits, _ := runGit(ctx, root, 16*1024, "log", "-5", "--oneline", "--decorate", "--no-color")
	diffStat, _ := runGit(ctx, root, 16*1024, "diff", "--stat", "--no-color", "HEAD")
	if strings.TrimSpace(branch) == "HEAD" && strings.TrimSpace(head) != "" {
		branch = "HEAD (" + strings.TrimSpace(head) + ")"
	}
	git := &GitSnapshot{
		Root:          strings.TrimSpace(gitRoot),
		Branch:        strings.TrimSpace(branch),
		Status:        strings.TrimSpace(status),
		RecentCommits: strings.TrimSpace(commits),
		DiffStat:      strings.TrimSpace(diffStat),
		Head:          strings.TrimSpace(head),
	}
	return PartialSnapshot{Git: git}, nil
}

type FileInventoryJob struct {
	Limit       int
	RecentLimit int
}

// FileInventoryJob.Name implements the name operation for the FileInventoryJob receiver.
func (FileInventoryJob) Name() string { return "files" }

// FileInventoryJob.Critical implements the critical operation for the FileInventoryJob receiver.
func (FileInventoryJob) Critical() bool { return false }

// FileInventoryJob.Timeout implements the timeout operation for the FileInventoryJob receiver.
func (FileInventoryJob) Timeout() time.Duration { return 5 * time.Second }

// FileInventoryJob.Run runs run for the FileInventoryJob receiver.
func (j FileInventoryJob) Run(ctx context.Context, root string) (PartialSnapshot, error) {
	limit := j.Limit
	if limit <= 0 {
		limit = defaultFileLimit
	}
	recentLimit := j.RecentLimit
	if recentLimit <= 0 {
		recentLimit = defaultRecentLimit
	}
	partial := PartialSnapshot{Languages: make(map[string]int)}
	files := make([]FileInfo, 0, limit)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if path == root {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() && ShouldSkipDir(name) {
			return filepath.SkipDir
		}
		if entry.IsDir() || ShouldSkipFile(name) {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		lang := LanguageForPath(rel)
		if lang != "" {
			partial.Languages[lang]++
		}
		files = append(files, FileInfo{Path: rel, Size: info.Size(), ModTime: info.ModTime(), Language: lang})
		if strings.HasSuffix(rel, "_test.go") {
			partial.Tests = append(partial.Tests, TestInfo{Path: rel, Kind: "go"})
		}
		if len(files) >= limit {
			return filepath.SkipAll
		}
		return nil
	})
	partial.Files = files
	recent := append([]FileInfo(nil), files...)
	sort.Slice(recent, func(i, k int) bool { return recent[i].ModTime.After(recent[k].ModTime) })
	if len(recent) > recentLimit {
		recent = recent[:recentLimit]
	}
	for _, file := range recent {
		partial.RecentFiles = append(partial.RecentFiles, file.Path)
	}
	return partial, err
}

type ConfigJob struct{}

// ConfigJob.Name implements the name operation for the ConfigJob receiver.
func (ConfigJob) Name() string { return "configs" }

// ConfigJob.Critical implements the critical operation for the ConfigJob receiver.
func (ConfigJob) Critical() bool { return false }

// ConfigJob.Timeout implements the timeout operation for the ConfigJob receiver.
func (ConfigJob) Timeout() time.Duration { return 2 * time.Second }

// ConfigJob.Run runs run for the ConfigJob receiver.
func (ConfigJob) Run(ctx context.Context, root string) (PartialSnapshot, error) {
	known := map[string]string{
		"go.mod":                   "go-module",
		"go.work":                  "go-workspace",
		"Cargo.toml":               "rust-crate",
		"settings.json":            "tastecode-settings",
		".tastecode/settings.json": "tastecode-settings",
		"package.json":             "node-package",
	}
	var partial PartialSnapshot
	for rel, kind := range known {
		select {
		case <-ctx.Done():
			return partial, ctx.Err()
		default:
		}
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			partial.Configs = append(partial.Configs, ConfigInfo{Path: filepath.ToSlash(rel), Kind: kind})
			switch kind {
			case "go-module":
				partial.Packages = append(partial.Packages, PackageInfo{Path: filepath.ToSlash(rel), Kind: "go"})
			case "rust-crate":
				partial.Packages = append(partial.Packages, PackageInfo{Path: filepath.ToSlash(rel), Kind: "rust"})
			}
		}
	}
	return partial, nil
}

type FeatureJob struct{}

// FeatureJob.Name implements the name operation for the FeatureJob receiver.
func (FeatureJob) Name() string { return "features" }

// FeatureJob.Critical implements the critical operation for the FeatureJob receiver.
func (FeatureJob) Critical() bool { return false }

// FeatureJob.Timeout implements the timeout operation for the FeatureJob receiver.
func (FeatureJob) Timeout() time.Duration { return 2 * time.Second }

// FeatureJob.Run runs run for the FeatureJob receiver.
func (FeatureJob) Run(ctx context.Context, root string) (PartialSnapshot, error) {
	areas := map[string][]string{
		"api":     {"internal/api"},
		"runtime": {"internal/runtime"},
		"tools":   {"internal/tools"},
		"tui":     {"internal/tui"},
		"mcp":     {"internal/mcp"},
		"plugin":  {"internal/plugin"},
		"lsp":     {"internal/lsp"},
		"session": {"internal/session"},
	}
	var partial PartialSnapshot
	for name, paths := range areas {
		select {
		case <-ctx.Done():
			return partial, ctx.Err()
		default:
		}
		var existing []string
		for _, rel := range paths {
			if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
				existing = append(existing, filepath.ToSlash(rel))
			}
		}
		if len(existing) > 0 {
			partial.Features = append(partial.Features, FeatureArea{Name: name, Paths: existing})
		}
	}
	return partial, nil
}

// runGit implements the run git operation.
func runGit(ctx context.Context, root string, maxBytes int, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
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

// ShouldSkipDir reports whether skip dir.
func ShouldSkipDir(name string) bool {
	switch name {
	case ".git", ".tastecode", ".cache", "node_modules", "vendor", "dist", "build", "target", ".next":
		return true
	default:
		return strings.HasPrefix(name, ".") && strings.HasSuffix(name, "_cache")
	}
}

// ShouldSkipFile reports whether skip file.
func ShouldSkipFile(name string) bool {
	switch name {
	case ".DS_Store":
		return true
	default:
		return strings.HasSuffix(name, ".log") || strings.HasSuffix(name, ".tmp")
	}
}

// LanguageForPath implements the language for path operation.
func LanguageForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".rs":
		return "rust"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	case ".py":
		return "python"
	case ".md":
		return "markdown"
	case ".json":
		return "json"
	case ".toml":
		return "toml"
	case ".yaml", ".yml":
		return "yaml"
	default:
		return ""
	}
}
