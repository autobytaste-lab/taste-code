// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// FileOps provides read_file, write_file, edit_file, glob_search, grep_search with 10MB size caps, binary file detection, path safety (workspace root anchoring), and doublestar/glob pattern support.
package tools

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/gobwas/glob"
)

// Maximum file size that can be read (10 MB).
const MaxReadSize = 10 * 1024 * 1024

// Maximum file size that can be written (10 MB).
const MaxWriteSize = 10 * 1024 * 1024

const (
	defaultReadFileSoftLineLimit              = 400
	defaultReadFileSoftCharLimit              = 64 * 1024
	defaultBroadImplementationSearchHeadLimit = 120
	defaultSearchToolResultBudgetTokens       = 6_000
	defaultSearchToolResultBudgetChars        = defaultSearchToolResultBudgetTokens * 4
	defaultSearchFilenameBudgetChars          = 4_000
	defaultSearchContentBudgetChars           = defaultSearchToolResultBudgetChars
	defaultPatchToolResultLineLimit           = 240
)

// FileOps handles file read, write, edit, glob, and grep operations.
type FileOps struct {
	baseDir           string // workspace root for safety
	searchParallelism int
}

// NewFileOps creates a new FileOps with the given base directory.
func NewFileOps(baseDir string) *FileOps {
	clean := filepath.Clean(baseDir)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		clean = resolved
	}
	return &FileOps{baseDir: clean, searchParallelism: defaultSearchParallelism()}
}

// SetSearchParallelism sets the bounded worker count used by grep_search.
func (f *FileOps) SetSearchParallelism(n int) {
	if n <= 0 {
		n = defaultSearchParallelism()
	}
	f.searchParallelism = n
}

// defaultSearchParallelism implements the default search parallelism operation.
func defaultSearchParallelism() int {
	cpu := runtime.GOMAXPROCS(0)
	if cpu <= 0 {
		cpu = runtime.NumCPU()
	}
	if cpu <= 0 {
		return 1
	}
	workers := cpu * 2
	if workers > 32 {
		return 32
	}
	return workers
}

// TextFilePayload is the text payload returned by file-reading operations.
type TextFilePayload struct {
	FilePath   string `json:"filePath"`
	Content    string `json:"content"`
	NumLines   int    `json:"numLines"`
	StartLine  int    `json:"startLine"`
	TotalLines int    `json:"totalLines"`
}

// ReadFileOutput is the output envelope for the read_file tool.
type ReadFileOutput struct {
	Type string          `json:"type"`
	File TextFilePayload `json:"file"`
	Note *string         `json:"note,omitempty"`
}

// StructuredPatchHunk is a structured patch hunk emitted by write and edit operations.
type StructuredPatchHunk struct {
	OldStart int      `json:"oldStart"`
	OldLines int      `json:"oldLines"`
	NewStart int      `json:"newStart"`
	NewLines int      `json:"newLines"`
	Lines    []string `json:"lines"`
}

// WriteFileOutput is the output envelope for full-file write operations.
type WriteFileOutput struct {
	Type            string                `json:"type"`
	FilePath        string                `json:"filePath"`
	StructuredPatch []StructuredPatchHunk `json:"structuredPatch"`
	ContentBytes    int                   `json:"contentBytes"`
	OriginalBytes   *int                  `json:"originalBytes,omitempty"`
	PatchTruncated  bool                  `json:"patchTruncated,omitempty"`
	PatchLines      int                   `json:"patchLines,omitempty"`
	GitDiff         interface{}           `json:"gitDiff,omitempty"`
}

// EditFileOutput is the output envelope for targeted string-replacement edits.
type EditFileOutput struct {
	FilePath        string                `json:"filePath"`
	StructuredPatch []StructuredPatchHunk `json:"structuredPatch"`
	OriginalBytes   int                   `json:"originalBytes"`
	UpdatedBytes    int                   `json:"updatedBytes"`
	PatchTruncated  bool                  `json:"patchTruncated,omitempty"`
	PatchLines      int                   `json:"patchLines,omitempty"`
	UserModified    bool                  `json:"userModified"`
	ReplaceAll      bool                  `json:"replaceAll"`
	GitDiff         interface{}           `json:"gitDiff,omitempty"`
}

// GlobSearchOutput is the result of a glob-based filename search.
type GlobSearchOutput struct {
	DurationMs uint64   `json:"durationMs"`
	NumFiles   int      `json:"numFiles"`
	Filenames  []string `json:"filenames"`
	Truncated  bool     `json:"truncated"`
	Note       *string  `json:"note,omitempty"`
}

// GrepSearchInput is the parameters accepted by the grep-style search tool.
type GrepSearchInput struct {
	Pattern                   string   `json:"pattern"`
	Path                      *string  `json:"path,omitempty"`
	Glob                      *string  `json:"glob,omitempty"`
	OutputMode                *string  `json:"output_mode,omitempty"`
	Intent                    string   `json:"intent,omitempty"`
	Symbol                    *string  `json:"symbol,omitempty"`
	Before                    *uint    `json:"-B,omitempty"`
	After                     *uint    `json:"-A,omitempty"`
	ContextShort              *uint    `json:"-C,omitempty"`
	Context                   *uint    `json:"context,omitempty"`
	LineNumbers               *bool    `json:"-n,omitempty"`
	CaseInsensitive           *bool    `json:"-i,omitempty"`
	FileType                  *string  `json:"type,omitempty"`
	HeadLimit                 *uint    `json:"head_limit,omitempty"`
	Offset                    *uint    `json:"offset,omitempty"`
	Multiline                 *bool    `json:"multiline,omitempty"`
	ExcludeGlobs              []string `json:"-"`
	IncludeGlobs              []string `json:"-"`
	IncludeDefaultSkippedDirs bool     `json:"-"`
}

// GrepSearchOutput is the result payload returned by the grep-style search tool.
type GrepSearchOutput struct {
	Mode          *string  `json:"mode,omitempty"`
	NumFiles      int      `json:"numFiles"`
	Filenames     []string `json:"filenames"`
	Content       *string  `json:"content,omitempty"`
	NumLines      *int     `json:"numLines,omitempty"`
	NumMatches    *uint    `json:"numMatches,omitempty"`
	AppliedLimit  *uint    `json:"appliedLimit,omitempty"`
	AppliedOffset *uint    `json:"appliedOffset,omitempty"`
	Note          *string  `json:"note,omitempty"`
}

// ReadFile reads and returns the contents of a file with binary detection and size limits.
func (f *FileOps) ReadFile(path string, offset *int, limit *int) (*ReadFileOutput, error) {
	absPath, err := f.resolvePath(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	// Check file size before reading
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}
	if info.Size() > MaxReadSize {
		return nil, fmt.Errorf("file is too large (%d bytes, max %d bytes)", info.Size(), MaxReadSize)
	}

	// Detect binary files by examining first 8192 bytes for NUL bytes
	if f.isBinaryFile(absPath) {
		return nil, fmt.Errorf("file appears to be binary")
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	// Remove trailing empty line from split if file ends with newline
	if len(lines) > 0 && lines[len(lines)-1] == "" && strings.HasSuffix(string(data), "\n") {
		lines = lines[:len(lines)-1]
	}

	startIndex := 0
	if offset != nil {
		startIndex = *offset
		if startIndex < 0 {
			startIndex = 0
		}
		if startIndex > len(lines) {
			startIndex = len(lines)
		}
	}

	explicitRange := offset != nil || limit != nil
	endIndex := len(lines)
	if limit != nil {
		if *limit <= 0 {
			endIndex = startIndex
		} else {
			endIndex = startIndex + *limit
			if endIndex > len(lines) {
				endIndex = len(lines)
			}
		}
	}
	if endIndex < startIndex {
		endIndex = startIndex
	}
	var note *string
	if !explicitRange {
		if len(lines)-startIndex > defaultReadFileSoftLineLimit {
			endIndex = startIndex + defaultReadFileSoftLineLimit
			note = ptrString(fmt.Sprintf("Large file read was limited to the first %d lines to keep tool output bounded. Re-run read_file with offset and limit to inspect a specific range. Total lines: %d.", defaultReadFileSoftLineLimit, len(lines)))
		}
		endIndex, note = limitReadRangeByChars(lines, startIndex, endIndex, len(lines), note)
	}

	var selected string
	if startIndex < endIndex {
		selected = strings.Join(lines[startIndex:endIndex], "\n")
	}

	return &ReadFileOutput{
		Type: "text",
		File: TextFilePayload{
			FilePath:   absPath,
			Content:    selected,
			NumLines:   endIndex - startIndex,
			StartLine:  startIndex + 1, // 1-indexed
			TotalLines: len(lines),
		},
		Note: note,
	}, nil
}

func limitReadRangeByChars(lines []string, startIndex int, endIndex int, totalLines int, existingNote *string) (int, *string) {
	if startIndex >= endIndex {
		return endIndex, existingNote
	}
	chars := 0
	limitedEnd := startIndex
	for i := startIndex; i < endIndex; i++ {
		next := len(lines[i])
		if i > startIndex {
			next++ // newline separator
		}
		if limitedEnd > startIndex && chars+next > defaultReadFileSoftCharLimit {
			break
		}
		chars += next
		limitedEnd = i + 1
		if chars >= defaultReadFileSoftCharLimit {
			break
		}
	}
	if limitedEnd == endIndex {
		return endIndex, existingNote
	}
	note := fmt.Sprintf("Large file read was limited to about %d characters to keep tool output bounded. Re-run read_file with offset and limit to inspect a specific range. Returned lines %d-%d of %d.", defaultReadFileSoftCharLimit, startIndex+1, limitedEnd, totalLines)
	if existingNote != nil && strings.TrimSpace(*existingNote) != "" {
		note = strings.TrimSpace(*existingNote) + "\n" + note
	}
	return limitedEnd, ptrString(note)
}

// WriteFile writes content to a file with size limits and returns patch metadata.
func (f *FileOps) WriteFile(path string, content string) (*WriteFileOutput, error) {
	if len(content) > MaxWriteSize {
		return nil, fmt.Errorf("content is too large (%d bytes, max %d bytes)", len(content), MaxWriteSize)
	}

	absPath, err := f.resolvePathAllowMissing(path)
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}

	// Read original file for patch computation (if it exists)
	var originalFile *string
	if existingData, err := os.ReadFile(absPath); err == nil {
		s := string(existingData)
		originalFile = &s
	}

	// Create parent directories if needed
	dir := filepath.Dir(absPath)
	if dir != "." && dir != "/" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create directory: %w", err)
		}
	}

	if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
		return nil, fmt.Errorf("write file: %w", err)
	}

	isCreate := originalFile == nil
	patch := makePatch(originalFile, content)
	patch, patchTruncated, patchLines := compactStructuredPatchForToolResult(patch, defaultPatchToolResultLineLimit)
	var originalBytes *int
	if originalFile != nil {
		n := len(*originalFile)
		originalBytes = &n
	}

	return &WriteFileOutput{
		Type:            map[bool]string{true: "create", false: "update"}[isCreate],
		FilePath:        absPath,
		StructuredPatch: patch,
		ContentBytes:    len(content),
		OriginalBytes:   originalBytes,
		PatchTruncated:  patchTruncated,
		PatchLines:      patchLines,
	}, nil
}

// EditFile replaces the first occurrence of oldStr with newStr in a file.
func (f *FileOps) EditFile(path string, oldStr string, newStr string, replaceAll bool) (*EditFileOutput, error) {
	if oldStr == newStr {
		return nil, fmt.Errorf("old_string and new_string must differ")
	}

	absPath, err := f.resolvePath(path)
	if err != nil {
		return nil, fmt.Errorf("edit %s: %w", path, err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read file for edit: %w", err)
	}

	content := string(data)
	if !strings.Contains(content, oldStr) {
		return nil, fmt.Errorf("old_string not found in file")
	}

	var newContent string
	if replaceAll {
		newContent = strings.ReplaceAll(content, oldStr, newStr)
	} else {
		newContent = strings.Replace(content, oldStr, newStr, 1)
	}

	patch := makePatch(&content, newContent)
	patch, patchTruncated, patchLines := compactStructuredPatchForToolResult(patch, defaultPatchToolResultLineLimit)
	if err := os.WriteFile(absPath, []byte(newContent), 0o644); err != nil {
		return nil, fmt.Errorf("write edited file: %w", err)
	}

	return &EditFileOutput{
		FilePath:        absPath,
		StructuredPatch: patch,
		OriginalBytes:   len(content),
		UpdatedBytes:    len(newContent),
		PatchTruncated:  patchTruncated,
		PatchLines:      patchLines,
		UserModified:    false,
		ReplaceAll:      replaceAll,
	}, nil
}

func compactStructuredPatchForToolResult(patch []StructuredPatchHunk, maxLines int) ([]StructuredPatchHunk, bool, int) {
	if maxLines <= 0 || len(patch) == 0 {
		return patch, false, 0
	}
	totalLines := 0
	for _, hunk := range patch {
		totalLines += len(hunk.Lines)
	}
	if totalLines <= maxLines {
		return patch, false, totalLines
	}

	perHunk := maxLines / len(patch)
	if perHunk < 20 {
		perHunk = 20
	}
	compacted := make([]StructuredPatchHunk, 0, len(patch))
	for _, hunk := range patch {
		if len(hunk.Lines) <= perHunk {
			compacted = append(compacted, hunk)
			continue
		}
		head := (perHunk * 2) / 3
		tail := perHunk - head
		if head < 1 {
			head = 1
		}
		if tail < 1 {
			tail = 1
		}
		omitted := len(hunk.Lines) - head - tail
		if omitted < 1 {
			compacted = append(compacted, hunk)
			continue
		}
		next := hunk
		next.Lines = make([]string, 0, head+tail+1)
		next.Lines = append(next.Lines, hunk.Lines[:head]...)
		next.Lines = append(next.Lines, fmt.Sprintf(" ...[%d patch lines omitted from tool result]... ", omitted))
		next.Lines = append(next.Lines, hunk.Lines[len(hunk.Lines)-tail:]...)
		compacted = append(compacted, next)
	}
	return compacted, true, totalLines
}

// GlobFiles returns a list of paths matching the given glob pattern with brace expansion.
func (f *FileOps) GlobFiles(pattern string, path *string) (*GlobSearchOutput, error) {
	started := time.Now()

	var baseDir string
	if path != nil {
		resolved, err := f.resolvePath(*path)
		if err != nil {
			return nil, fmt.Errorf("glob path: %w", err)
		}
		baseDir = resolved
	} else {
		baseDir = f.baseDir
	}

	// Expand brace groups in pattern (e.g., *.{rs,toml} → *.rs *.toml)
	expanded := expandBraces(pattern)

	var seen map[string]bool
	var matches []string
	var mu sync.Mutex

	seen = make(map[string]bool)

	// Process patterns in parallel for performance on large directories
	var wg sync.WaitGroup
	for _, pat := range expanded {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			m, err := f.globSinglePattern(baseDir, p)
			if err != nil {
				return // skip errors silently for individual patterns
			}
			mu.Lock()
			for _, m2 := range m {
				if !seen[m2] {
					seen[m2] = true
					matches = append(matches, m2)
				}
			}
			mu.Unlock()
		}(pat)
	}
	wg.Wait()

	// Sort by modification time (most recent first)
	sort.SliceStable(matches, func(i, j int) bool {
		infoI, errI := os.Stat(matches[i])
		infoJ, errJ := os.Stat(matches[j])
		if errI != nil || errJ != nil {
			return false
		}
		return infoI.ModTime().After(infoJ.ModTime())
	})

	truncated := len(matches) > 100
	filenames := matches[:minInt(100, len(matches))]

	var note *string
	if len(filenames) == 0 {
		n := "No files matched. Try a broader pattern, a different base path, or use grep_search to search file contents."
		note = &n
	}

	return &GlobSearchOutput{
		DurationMs: uint64(time.Since(started).Milliseconds()),
		NumFiles:   len(filenames),
		Filenames:  filenames,
		Truncated:  truncated,
		Note:       note,
	}, nil
}

// GrepSearch searches for a regex pattern in files matching the given glob.
func (f *FileOps) GrepSearch(input *GrepSearchInput) (*GrepSearchOutput, error) {
	basePath := f.baseDir
	if input.Path != nil && *input.Path != "" {
		resolved, err := f.resolvePath(*input.Path)
		if err != nil {
			return nil, fmt.Errorf("grep path: %w", err)
		}
		basePath = resolved
	}

	// Build regex with options
	pattern := input.Pattern
	if input.CaseInsensitive != nil && *input.CaseInsensitive {
		pattern = "(?i)" + pattern
	}
	if input.Multiline != nil && *input.Multiline {
		pattern = "(?s)" + pattern
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex pattern: %w", err)
	}

	// Build glob filter if specified
	var globFilter glob.Glob
	if input.Glob != nil && *input.Glob != "" {
		gf, err2 := glob.Compile(filepath.ToSlash(filepath.Clean(*input.Glob)))
		if err2 != nil {
			return nil, fmt.Errorf("invalid glob pattern: %w", err2)
		}
		globFilter = gf
	}

	fileType := input.FileType
	outputMode := "files_with_matches"
	if input.OutputMode != nil && *input.OutputMode != "" {
		outputMode = *input.OutputMode
	}

	context := uint(0)
	if input.Context != nil {
		context = *input.Context
	} else if input.ContextShort != nil {
		context = *input.ContextShort
	}

	beforeCtx := context
	if input.Before != nil && *input.Before > 0 {
		beforeCtx = *input.Before
	}
	afterCtx := context
	if input.After != nil && *input.After > 0 {
		afterCtx = *input.After
	}

	lineNumbers := true
	if input.LineNumbers != nil {
		lineNumbers = *input.LineNumbers
	}

	isContent := outputMode == "content"
	isImplementation := outputMode == "implementation"

	// Collect candidate files. Apply path-level filters during the walk so
	// large workspaces avoid building and re-filtering a full file list.
	filtered, err := f.collectSearchFiles(basePath, globFilter, fileType, input.ExcludeGlobs, input.IncludeGlobs, input.IncludeDefaultSkippedDirs)
	if err != nil {
		return nil, fmt.Errorf("collect search files: %w", err)
	}

	var mu sync.Mutex
	var results []grepFileResult
	multiline := input.Multiline != nil && *input.Multiline

	// Process files in parallel with bounded worker fanout so large
	// repositories do not create one goroutine per candidate file.
	var wg sync.WaitGroup
	workers := f.searchParallelism
	if workers <= 0 {
		workers = defaultSearchParallelism()
	}
	if workers > len(filtered) {
		workers = len(filtered)
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan string)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for fp := range jobs {
				result, ok := f.grepFile(fp, re, grepFileOptions{
					isContent:        isContent,
					isImplementation: isImplementation,
					lineNumbers:      lineNumbers,
					beforeCtx:        beforeCtx,
					afterCtx:         afterCtx,
					multiline:        multiline,
					symbol:           input.Symbol,
				})
				if !ok {
					continue
				}
				mu.Lock()
				results = append(results, result)
				mu.Unlock()
			}
		}()
	}
	for _, filePath := range filtered {
		jobs <- filePath
	}
	close(jobs)
	wg.Wait()
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].filename < results[j].filename
	})

	var filenames []string
	var totalMatches uint
	for _, r := range results {
		filenames = append(filenames, r.filename)
		totalMatches += uint(r.matchCount)
	}

	// Apply limit and offset
	headLimit := uint(250)
	broadImplementationLimit := false
	if isImplementation {
		headLimit = 0
		if input.HeadLimit == nil && isBroadImplementationSearch(input, basePath, f.baseDir) {
			headLimit = defaultBroadImplementationSearchHeadLimit
			broadImplementationLimit = true
		}
	}
	if input.HeadLimit != nil && *input.HeadLimit > 0 {
		headLimit = *input.HeadLimit
	}
	offsetVal := uint(0)
	if input.Offset != nil {
		offsetVal = *input.Offset
	}

	filenames, appliedLimit, appliedOffset := applyLimit(filenames, headLimit, offsetVal)
	filenames, filenamesCharLimited := limitSearchStringsByCharBudget(filenames, defaultSearchFilenameBudgetChars, "[filenames truncated to stay under search tool budget]")
	var noMatchNote *string
	if len(results) == 0 {
		noMatchNote = ptrString("No matches found. Try a broader pattern, a different path or glob, or a different search intent.")
	}
	if filenamesCharLimited {
		noMatchNote = appendSearchNote(noMatchNote, "Search filenames were truncated to keep the tool result under the 6000-token budget. Rerun with a narrower path, glob, type, symbol, offset, or head_limit to inspect more matches.")
	}

	// Handle content-like modes separately (applies limit to rendered lines too).
	if isImplementation {
		var implementationLines []string
		var fallbackLines []string
		for _, r := range results {
			implementationLines = append(implementationLines, r.contentLines...)
			fallbackLines = append(fallbackLines, r.fallbackContentLines...)
		}
		renderedLines := implementationLines
		var note *string
		if len(renderedLines) == 0 && len(fallbackLines) > 0 {
			renderedLines = fallbackLines
			note = ptrString("No implementation block was detected. Returned matching content lines instead.")
		}
		contentLines, climit, coffset := applyLimit(renderedLines, headLimit, offsetVal)
		if climit != nil && broadImplementationLimit && note == nil {
			note = ptrString("Broad implementation search was limited by the default head_limit to keep tool output bounded. Rerun with a narrower path, glob, symbol, or explicit head_limit to inspect more implementation bodies.")
		} else if climit != nil && note == nil {
			note = ptrString("Implementation output was truncated by head_limit. Increase head_limit or narrow symbol/path/glob to see omitted class or function body lines.")
		}
		// Targeted implementation searches are intentionally allowed to return full
		// bodies by default. Only apply the generic search content budget when an
		// explicit/default head limit is already bounding output or when the search is
		// broad enough to receive the default implementation head limit. This avoids a
		// misleading nil AppliedLimit with silently truncated implementation bodies.
		if headLimit > 0 || broadImplementationLimit {
			var contentCharLimited bool
			contentLines, contentCharLimited = limitSearchStringsByCharBudget(contentLines, defaultSearchContentBudgetChars, "[content truncated to stay under search tool budget]")
			if contentCharLimited {
				note = appendSearchNote(note, "Search content was truncated to keep the tool result under the 6000-token budget. Rerun with a narrower path, glob, symbol, context, offset, or head_limit to inspect more matches.")
			}
		}

		return &GrepSearchOutput{
			Mode:          &outputMode,
			NumFiles:      len(filenames),
			Filenames:     filenames,
			NumLines:      ptrInt(len(contentLines)),
			Content:       ptrString(strings.Join(contentLines, "\n")),
			AppliedLimit:  climit,
			AppliedOffset: coffset,
			Note:          firstStringPtr(note, noMatchNote),
		}, nil
	}

	// Handle content mode separately (applies limit to content lines too)
	if isContent {
		var allContentLines []string
		for _, r := range results {
			allContentLines = append(allContentLines, r.contentLines...)
		}
		contentLines, climit, coffset := applyLimit(allContentLines, headLimit, offsetVal)
		var contentCharLimited bool
		contentLines, contentCharLimited = limitSearchStringsByCharBudget(contentLines, defaultSearchContentBudgetChars, "[content truncated to stay under search tool budget]")
		note := noMatchNote
		if contentCharLimited {
			note = appendSearchNote(note, "Search content was truncated to keep the tool result under the 6000-token budget. Rerun with a narrower path, glob, context, offset, or head_limit to inspect more matches.")
		}

		return &GrepSearchOutput{
			Mode:          &outputMode,
			NumFiles:      len(filenames),
			Filenames:     filenames,
			NumLines:      ptrInt(len(contentLines)),
			Content:       ptrString(strings.Join(contentLines, "\n")),
			AppliedLimit:  climit,
			AppliedOffset: coffset,
			Note:          note,
		}, nil
	}

	return &GrepSearchOutput{
		Mode:          &outputMode,
		NumFiles:      len(filenames),
		Filenames:     filenames,
		Content:       nil,
		NumLines:      nil,
		NumMatches:    ptrUint(totalMatches),
		AppliedLimit:  appliedLimit,
		AppliedOffset: appliedOffset,
		Note:          noMatchNote,
	}, nil
}

func isBroadImplementationSearch(input *GrepSearchInput, basePath string, workspaceRoot string) bool {
	if input == nil {
		return false
	}
	if input.Symbol != nil && strings.TrimSpace(*input.Symbol) != "" {
		return false
	}
	if input.Glob != nil && strings.TrimSpace(*input.Glob) != "" {
		return false
	}
	if input.FileType != nil && strings.TrimSpace(*input.FileType) != "" {
		return false
	}
	if input.Path == nil || strings.TrimSpace(*input.Path) == "" {
		return true
	}
	root := cleanSearchPath(workspaceRoot)
	path := cleanSearchPath(basePath)
	return root != "" && path != "" && root == path
}

func cleanSearchPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

// isBinaryFile checks whether a file appears to contain binary content by examining
// the first chunk for NUL bytes.
func (f *FileOps) isBinaryFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false // If we can't open it, don't flag as binary
	}
	defer file.Close()

	buffer := make([]byte, 8192)
	bytesRead, err := io.ReadFull(file, buffer)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false
	}

	for i := 0; i < bytesRead; i++ {
		if buffer[i] == 0 {
			return true
		}
	}
	return false
}

// resolvePath resolves a relative path against the base directory with safety checks.
func (f *FileOps) resolvePath(path string) (string, error) {
	base := filepath.Clean(f.baseDir)
	if filepath.IsAbs(path) {
		abs := canonicalizePathForBoundary(filepath.Clean(path))
		if !pathWithinBase(abs, base) {
			return "", fmt.Errorf("path outside workspace: %s", path)
		}
		return abs, nil
	}

	rel := filepath.Clean(filepath.Join(base, path))
	if strings.Contains(path, "..") {
		return "", fmt.Errorf("path traversal not allowed: %s", path)
	}

	if !pathWithinBase(rel, base) {
		return "", fmt.Errorf("path outside workspace: %s", path)
	}

	// Canonicalize to resolve symlinks and verify the resolved path stays in workspace.
	canonical, err := filepath.EvalSymlinks(rel)
	if err != nil {
		// If canonicalization fails (e.g., file does not exist), use the clean relative path.
		return rel, nil
	}

	if !pathWithinBase(canonical, base) {
		return "", fmt.Errorf("path outside workspace: %s", path)
	}

	return canonical, nil
}

// resolvePathAllowMissing resolves a path that may not exist yet (for writes).
func (f *FileOps) resolvePathAllowMissing(path string) (string, error) {
	if filepath.IsAbs(path) {
		abs, err := resolveMissingPathWithinBase(filepath.Clean(path), f.baseDir)
		if err != nil {
			return "", err
		}
		if !pathWithinBase(abs, f.baseDir) {
			return "", fmt.Errorf("path outside workspace: %s", path)
		}
		return abs, nil
	}

	rel := filepath.Clean(filepath.Join(f.baseDir, path))
	if strings.Contains(path, "..") {
		return "", fmt.Errorf("path traversal not allowed: %s", path)
	}

	if !pathWithinBase(rel, f.baseDir) {
		return "", fmt.Errorf("path outside workspace: %s", path)
	}

	resolved, err := resolveMissingPathWithinBase(rel, f.baseDir)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

// canonicalizePathForBoundary implements the canonicalize path for boundary operation.
func canonicalizePathForBoundary(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	dir := filepath.Dir(path)
	if resolvedDir, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Join(resolvedDir, filepath.Base(path))
	}
	return path
}

// resolveMissingPathWithinBase implements the resolve missing path within base operation.
func resolveMissingPathWithinBase(path, base string) (string, error) {
	cleanPath := filepath.Clean(path)
	cleanBase := filepath.Clean(base)
	if resolved, err := filepath.EvalSymlinks(cleanPath); err == nil {
		if !pathWithinBase(resolved, cleanBase) {
			return "", fmt.Errorf("path outside workspace: %s", path)
		}
		return resolved, nil
	}

	parent := filepath.Dir(cleanPath)
	for {
		resolvedParent, err := filepath.EvalSymlinks(parent)
		if err == nil {
			if !pathWithinBase(resolvedParent, cleanBase) {
				return "", fmt.Errorf("path outside workspace: %s", path)
			}
			remainder, relErr := filepath.Rel(parent, cleanPath)
			if relErr != nil {
				return "", relErr
			}
			return filepath.Join(resolvedParent, remainder), nil
		}
		next := filepath.Dir(parent)
		if next == parent {
			return "", fmt.Errorf("resolve parent path: %w", err)
		}
		parent = next
	}
}

// pathWithinBase implements the path within base operation.
func pathWithinBase(path, base string) bool {
	cleanPath := filepath.Clean(path)
	cleanBase := filepath.Clean(base)
	if runtime.GOOS == "windows" {
		cleanPath = strings.ToLower(cleanPath)
		cleanBase = strings.ToLower(cleanBase)
	}
	if cleanPath == cleanBase {
		return true
	}
	rel, err := filepath.Rel(cleanBase, cleanPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

// collectSearchFiles walks the base directory and returns all file paths.
func (f *FileOps) collectSearchFiles(basePath string, globFilter glob.Glob, fileType *string, excludeGlobs []string, includeGlobs []string, includeDefaultSkippedDirs bool) ([]string, error) {
	info, err := os.Stat(basePath)
	if err != nil {
		return nil, fmt.Errorf("stat search path: %w", err)
	}

	if info.IsDir() {
		var files []string
		err := filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil // skip errors during walk
			}
			if info.IsDir() {
				if path != basePath && shouldAlwaysSkipSearchDir(info.Name()) {
					return filepath.SkipDir
				}
				if path != basePath && !includeDefaultSkippedDirs && shouldSkipSearchDir(info.Name()) {
					return filepath.SkipDir
				}
				if path != basePath && f.matchesSearchPolicyGlobs(basePath, path, excludeGlobs) {
					return filepath.SkipDir
				}
				return nil
			}
			if f.matchesSearchPolicyGlobs(basePath, path, excludeGlobs) {
				return nil
			}
			if len(includeGlobs) > 0 && !f.matchesSearchPolicyGlobs(basePath, path, includeGlobs) {
				return nil
			}
			if f.matchesFilters(basePath, path, globFilter, fileType) {
				files = append(files, path)
			}
			return nil
		})
		return files, err
	}

	if f.matchesSearchPolicyGlobs(filepath.Dir(basePath), basePath, excludeGlobs) {
		return nil, nil
	}
	if len(includeGlobs) > 0 && !f.matchesSearchPolicyGlobs(filepath.Dir(basePath), basePath, includeGlobs) {
		return nil, nil
	}
	if !f.matchesFilters(filepath.Dir(basePath), basePath, globFilter, fileType) {
		return nil, nil
	}
	return []string{basePath}, nil
}

// matchesFilters checks if a path matches optional glob and file type filters.
func (f *FileOps) matchesFilters(basePath, path string, globFilter glob.Glob, fileType *string) bool {
	if globFilter != nil {
		rel, err := filepath.Rel(basePath, path)
		if err != nil {
			rel = path
		}
		slashPath := filepath.ToSlash(path)
		slashRel := filepath.ToSlash(rel)
		if !globFilter.Match(path) && !globFilter.Match(slashPath) && !globFilter.Match(rel) && !globFilter.Match(slashRel) {
			return false
		}
	}

	if fileType != nil && *fileType != "" {
		ext := strings.TrimPrefix(filepath.Ext(path), ".")
		if ext != *fileType {
			return false
		}
	}

	return true
}

func (f *FileOps) matchesSearchPolicyGlobs(basePath, path string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	candidates := []string{
		filepath.ToSlash(path),
		filepath.ToSlash(filepath.Clean(path)),
		filepath.ToSlash(filepath.Base(path)),
	}
	if rel, err := filepath.Rel(basePath, path); err == nil {
		candidates = append(candidates, filepath.ToSlash(rel))
	}
	if rel, err := filepath.Rel(f.baseDir, path); err == nil {
		candidates = append(candidates, filepath.ToSlash(rel))
	}

	for _, pattern := range patterns {
		pattern = filepath.ToSlash(strings.TrimSpace(pattern))
		if pattern == "" {
			continue
		}
		for _, candidate := range candidates {
			if matchesSearchPolicyPattern(pattern, candidate) {
				return true
			}
		}
	}
	return false
}

func matchesSearchPolicyPattern(pattern, candidate string) bool {
	if matched, err := doublestar.PathMatch(pattern, candidate); err == nil && matched {
		return true
	}
	if strings.HasPrefix(pattern, "**/") {
		trimmed := strings.TrimPrefix(pattern, "**/")
		if matched, err := doublestar.PathMatch(trimmed, candidate); err == nil && matched {
			return true
		}
	}
	if strings.HasSuffix(pattern, "/**") {
		dirPattern := strings.TrimSuffix(pattern, "/**")
		if matched, err := doublestar.PathMatch(dirPattern, candidate); err == nil && matched {
			return true
		}
		if strings.HasPrefix(candidate, strings.TrimSuffix(dirPattern, "/")+"/") {
			return true
		}
	}
	return false
}

// shouldSkipSearchDir implements the should skip search dir operation.
func shouldSkipSearchDir(name string) bool {
	switch name {
	case ".hg", ".svn", "node_modules", ".next", ".cache", "dist", "build", "target":
		return true
	default:
		return false
	}
}

func shouldAlwaysSkipSearchDir(name string) bool {
	return name == ".git"
}

type grepFileOptions struct {
	isContent        bool
	isImplementation bool
	lineNumbers      bool
	beforeCtx        uint
	afterCtx         uint
	multiline        bool
	symbol           *string
}

type grepFileResult struct {
	filename             string
	matchCount           int
	contentLines         []string
	fallbackContentLines []string
}

// FileOps.grepFile implements the grep file operation for the FileOps receiver.
func (f *FileOps) grepFile(path string, re *regexp.Regexp, opts grepFileOptions) (grepFileResult, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > MaxReadSize || f.isBinaryFile(path) {
		return grepFileResult{}, false
	}
	if opts.isContent || opts.isImplementation || opts.multiline {
		return f.grepFileWithContent(path, re, opts)
	}
	return f.grepFileLineCount(path, re)
}

// FileOps.grepFileLineCount implements the grep file line count operation for the FileOps receiver.
func (f *FileOps) grepFileLineCount(path string, re *regexp.Regexp) (grepFileResult, bool) {
	file, err := os.Open(path)
	if err != nil {
		return grepFileResult{}, false
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), MaxReadSize+1)
	matchCount := 0
	for scanner.Scan() {
		if re.MatchString(scanner.Text()) {
			matchCount++
		}
	}
	if scanner.Err() != nil || matchCount == 0 {
		return grepFileResult{}, false
	}
	return grepFileResult{filename: path, matchCount: matchCount}, true
}

// FileOps.grepFileWithContent implements the grep file with content operation for the FileOps
// receiver.
func (f *FileOps) grepFileWithContent(path string, re *regexp.Regexp, opts grepFileOptions) (grepFileResult, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return grepFileResult{}, false
	}
	fileContent := string(data)
	lines := strings.Split(fileContent, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" && strings.HasSuffix(fileContent, "\n") {
		lines = lines[:len(lines)-1]
	}

	var matchedIndices []int
	if opts.multiline && !opts.isContent && !opts.isImplementation {
		count := len(re.FindAllString(fileContent, -1))
		if count == 0 {
			return grepFileResult{}, false
		}
		return grepFileResult{filename: path, matchCount: count}, true
	}
	for i, line := range lines {
		if re.MatchString(line) {
			matchedIndices = append(matchedIndices, i)
		}
	}
	if len(matchedIndices) == 0 {
		return grepFileResult{}, false
	}

	var contentLines []string
	var fallbackContentLines []string
	if opts.isImplementation {
		ranges := implementationRanges(path, fileContent, lines, matchedIndices, opts.symbol)
		contentLines = renderLineRanges(path, lines, ranges, opts.lineNumbers)
		fallbackContentLines = renderMatchContentLines(path, lines, matchedIndices, opts)
	} else if opts.isContent {
		contentLines = renderMatchContentLines(path, lines, matchedIndices, opts)
	}

	return grepFileResult{
		filename:             path,
		matchCount:           len(matchedIndices),
		contentLines:         contentLines,
		fallbackContentLines: fallbackContentLines,
	}, true
}

func renderMatchContentLines(path string, lines []string, matchedIndices []int, opts grepFileOptions) []string {
	var contentLines []string
	for _, idx := range matchedIndices {
		start := idx - int(opts.beforeCtx)
		if start < 0 {
			start = 0
		}
		end := idx + int(opts.afterCtx) + 1
		if end > len(lines) {
			end = len(lines)
		}

		for j := start; j < end; j++ {
			prefix := ""
			if opts.lineNumbers {
				prefix = fmt.Sprintf("%s:%d:", path, j+1) // 1-indexed
			} else {
				prefix = fmt.Sprintf("%s:", path)
			}

			var marker string
			if j == idx {
				marker = ">>>"
			} else if j >= idx-int(opts.beforeCtx) && j <= idx+int(opts.afterCtx) {
				marker = "   "
			}

			contentLines = append(contentLines, fmt.Sprintf("%s%s %d: %s", prefix, marker, j+1, lines[j]))
		}
	}
	return contentLines
}

type lineRange struct {
	start int
	end   int
}

func implementationRanges(path string, content string, lines []string, matchedIndices []int, symbol *string) []lineRange {
	if len(lines) == 0 || len(matchedIndices) == 0 {
		return nil
	}
	sym := strings.TrimSpace(ptrStringValue(symbol))
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".go" {
		if ranges := goImplementationRanges(content, matchedIndices, sym); len(ranges) > 0 {
			return ranges
		}
	}

	var ranges []lineRange
	for _, idx := range matchedIndices {
		if idx < 0 || idx >= len(lines) {
			continue
		}
		if !looksLikeDefinitionLine(lines[idx], sym, ext) {
			continue
		}
		if sym != "" && isBraceLanguage(ext) {
			if classRange, ok := enclosingNamedTypeRange(lines, idx, sym); ok {
				ranges = append(ranges, classRange)
				continue
			}
		}
		if isIndentBlockLanguage(ext) {
			ranges = append(ranges, indentationImplementationRange(lines, idx))
			continue
		}
		ranges = append(ranges, braceImplementationRange(lines, idx))
	}
	return dedupeLineRanges(ranges)
}

func goImplementationRanges(content string, matchedIndices []int, symbol string) []lineRange {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", content, parser.ParseComments)
	if err != nil {
		return nil
	}
	matched := make(map[int]bool, len(matchedIndices))
	for _, idx := range matchedIndices {
		matched[idx] = true
	}

	var ranges []lineRange
	addNode := func(name string, node ast.Node) {
		if node == nil {
			return
		}
		start := fset.Position(node.Pos()).Line - 1
		end := fset.Position(node.End()).Line
		if start < 0 || end <= start {
			return
		}
		if symbol != "" && name != symbol {
			return
		}
		if symbol == "" && !rangeTouchesMatchedLine(start, end, matched) {
			return
		}
		ranges = append(ranges, lineRange{start: start, end: end})
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			addNode(d.Name.Name, d)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					addNode(s.Name.Name, d)
				case *ast.ValueSpec:
					for _, name := range s.Names {
						addNode(name.Name, d)
					}
				}
			}
		}
	}
	return dedupeLineRanges(ranges)
}

func rangeTouchesMatchedLine(start int, end int, matched map[int]bool) bool {
	for line := start; line < end; line++ {
		if matched[line] {
			return true
		}
	}
	return false
}

func looksLikeDefinitionLine(line string, symbol string, ext string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") {
		return false
	}
	if symbol != "" && !definitionLineDeclaresSymbol(trimmed, symbol) {
		return false
	}
	if strings.HasSuffix(trimmed, ";") && !strings.Contains(trimmed, "=>") {
		return false
	}
	lowered := strings.ToLower(trimmed)
	if strings.HasPrefix(lowered, "def ") || strings.HasPrefix(lowered, "async def ") || strings.HasPrefix(lowered, "class ") {
		return strings.HasSuffix(trimmed, ":") || strings.Contains(trimmed, "(")
	}
	if strings.HasPrefix(lowered, "func ") || strings.HasPrefix(lowered, "function ") || strings.HasPrefix(lowered, "class ") ||
		strings.HasPrefix(lowered, "interface ") || strings.HasPrefix(lowered, "enum ") || strings.HasPrefix(lowered, "type ") {
		return true
	}
	if strings.Contains(trimmed, "=>") {
		return true
	}
	if strings.Contains(trimmed, "{") && strings.Contains(trimmed, "(") {
		return true
	}
	return isBraceLanguage(ext) && strings.Contains(trimmed, "(") && strings.Contains(trimmed, ")") && !strings.Contains(trimmed, "=")
}

func definitionLineDeclaresSymbol(line string, symbol string) bool {
	symbol = strings.TrimSpace(symbol)
	if symbol == "" {
		return true
	}
	for _, name := range definitionLineNames(line) {
		if name == symbol {
			return true
		}
	}
	return false
}

func definitionLineNames(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	line = strings.TrimPrefix(line, "export ")
	line = strings.TrimPrefix(line, "default ")

	patterns := []*regexp.Regexp{
		regexp.MustCompile(`^(?:abstract\s+|base\s+|final\s+|interface\s+|sealed\s+|mixin\s+)*class\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
		regexp.MustCompile(`^(?:abstract\s+)?(?:interface|enum|mixin|extension)\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
		regexp.MustCompile(`^type\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
		regexp.MustCompile(`^(?:async\s+)?def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`),
		regexp.MustCompile(`^(?:func|function)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`),
		regexp.MustCompile(`^(?:get|set)\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
	}
	for _, pattern := range patterns {
		if match := pattern.FindStringSubmatch(line); len(match) > 1 {
			return []string{match[1]}
		}
	}

	if idx := strings.Index(line, "("); idx > 0 {
		before := strings.TrimSpace(line[:idx])
		if before != "" && !strings.Contains(before, "=") {
			fields := strings.Fields(before)
			if len(fields) > 0 {
				name := trimIdentifierDecorations(fields[len(fields)-1])
				if isIdentifierName(name) {
					return []string{name}
				}
			}
		}
	}

	if idx := strings.Index(line, "=>"); idx > 0 {
		before := strings.TrimSpace(line[:idx])
		fields := strings.Fields(before)
		if len(fields) > 0 {
			name := trimIdentifierDecorations(fields[len(fields)-1])
			if isIdentifierName(name) {
				return []string{name}
			}
		}
	}

	return nil
}

func enclosingNamedTypeRange(lines []string, idx int, symbol string) (lineRange, bool) {
	for i := idx; i >= 0; i-- {
		trimmed := strings.TrimSpace(lines[i])
		if !typeDefinitionDeclaresSymbol(trimmed, symbol) {
			continue
		}
		return braceImplementationRange(lines, i), true
	}
	return lineRange{}, false
}

func typeDefinitionDeclaresSymbol(line string, symbol string) bool {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`^(?:abstract\s+|base\s+|final\s+|interface\s+|sealed\s+|mixin\s+)*class\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
		regexp.MustCompile(`^(?:abstract\s+)?(?:interface|enum|mixin|extension)\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
		regexp.MustCompile(`^type\s+([A-Za-z_][A-Za-z0-9_]*)\b`),
	}
	for _, pattern := range patterns {
		if match := pattern.FindStringSubmatch(line); len(match) > 1 && match[1] == symbol {
			return true
		}
	}
	return false
}

func trimIdentifierDecorations(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "*&?")
	if dot := strings.LastIndex(value, "."); dot >= 0 && dot+1 < len(value) {
		value = value[dot+1:]
	}
	return value
}

func isIdentifierName(value string) bool {
	if value == "" {
		return false
	}
	return regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(value)
}

func lineContainsSymbol(line string, symbol string) bool {
	if symbol == "" {
		return true
	}
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(symbol) + `\b`).MatchString(line)
}

func isBraceLanguage(ext string) bool {
	switch ext {
	case ".dart", ".ts", ".tsx", ".js", ".jsx", ".java", ".c", ".cc", ".cpp", ".h", ".hpp", ".cs", ".kt", ".swift", ".rs", ".php":
		return true
	default:
		return false
	}
}

func isIndentBlockLanguage(ext string) bool {
	return ext == ".py"
}

func braceImplementationRange(lines []string, start int) lineRange {
	if start < 0 {
		start = 0
	}
	depth := 0
	sawOpen := false
	for i := start; i < len(lines); i++ {
		for _, r := range lines[i] {
			switch r {
			case '{':
				depth++
				sawOpen = true
			case '}':
				if depth > 0 {
					depth--
				}
			}
		}
		if sawOpen && depth == 0 {
			return lineRange{start: start, end: i + 1}
		}
		if !sawOpen && strings.Contains(lines[i], "=>") {
			return lineRange{start: start, end: i + 1}
		}
	}
	return lineRange{start: start, end: start + 1}
}

func indentationImplementationRange(lines []string, start int) lineRange {
	baseIndent := leadingWhitespaceCount(lines[start])
	end := start + 1
	for end < len(lines) {
		trimmed := strings.TrimSpace(lines[end])
		if trimmed == "" {
			end++
			continue
		}
		if leadingWhitespaceCount(lines[end]) <= baseIndent {
			break
		}
		end++
	}
	return lineRange{start: start, end: end}
}

func leadingWhitespaceCount(line string) int {
	count := 0
	for _, r := range line {
		if r != ' ' && r != '\t' {
			break
		}
		count++
	}
	return count
}

func dedupeLineRanges(ranges []lineRange) []lineRange {
	if len(ranges) == 0 {
		return nil
	}
	sort.SliceStable(ranges, func(i, j int) bool {
		if ranges[i].start == ranges[j].start {
			return ranges[i].end < ranges[j].end
		}
		return ranges[i].start < ranges[j].start
	})
	deduped := make([]lineRange, 0, len(ranges))
	for _, r := range ranges {
		if r.end <= r.start {
			continue
		}
		if len(deduped) == 0 {
			deduped = append(deduped, r)
			continue
		}
		last := &deduped[len(deduped)-1]
		if r.start <= last.end {
			if r.end > last.end {
				last.end = r.end
			}
			continue
		}
		deduped = append(deduped, r)
	}
	return deduped
}

func renderLineRanges(path string, lines []string, ranges []lineRange, lineNumbers bool) []string {
	var rendered []string
	for rangeIndex, r := range ranges {
		if r.start < 0 {
			r.start = 0
		}
		if r.end > len(lines) {
			r.end = len(lines)
		}
		if r.end <= r.start {
			continue
		}
		if rangeIndex > 0 && len(rendered) > 0 {
			rendered = append(rendered, "--")
		}
		for i := r.start; i < r.end; i++ {
			prefix := fmt.Sprintf("%s:", path)
			if lineNumbers {
				prefix = fmt.Sprintf("%s:%d:", path, i+1)
			}
			rendered = append(rendered, fmt.Sprintf("%s    %d: %s", prefix, i+1, lines[i]))
		}
	}
	return rendered
}

// globSinglePattern matches a single glob pattern against the base directory.
func (f *FileOps) globSinglePattern(baseDir, pattern string) ([]string, error) {
	relPattern := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(pattern)), "/")

	matches, err := doublestar.Glob(os.DirFS(baseDir), relPattern)
	if err != nil {
		return nil, fmt.Errorf("glob: %w", err)
	}

	var results []string
	for _, m := range matches {
		fullPath := filepath.Join(baseDir, m)
		info, err2 := os.Stat(fullPath)
		if err2 != nil || info.IsDir() {
			continue
		}
		results = append(results, fullPath)
	}

	return results, nil
}

// applyLimit applies head_limit and offset to a slice of strings.
func applyLimit(items []string, limit uint, offset uint) ([]string, *uint, *uint) {
	var appliedLimit *uint
	var appliedOffset *uint

	if offset > 0 {
		appliedOffset = &offset
	}

	if offset >= uint(len(items)) {
		return []string{}, nil, appliedOffset
	}
	items = items[offset:]

	if limit == 0 {
		return items, nil, appliedOffset
	}

	truncated := len(items) > int(limit)
	if truncated {
		appliedLimit = &limit
	}

	if len(items) > int(limit) {
		items = items[:limit]
	}

	return items, appliedLimit, appliedOffset
}

func limitSearchStringsByCharBudget(items []string, maxChars int, marker string) ([]string, bool) {
	if len(items) == 0 || maxChars <= 0 {
		return items, false
	}
	var limited []string
	used := 0
	for _, item := range items {
		separatorChars := 0
		if len(limited) > 0 {
			separatorChars = 1
		}
		itemChars := len([]rune(item))
		if used+separatorChars+itemChars <= maxChars {
			limited = append(limited, item)
			used += separatorChars + itemChars
			continue
		}

		remaining := maxChars - used - separatorChars
		if remaining > 0 {
			limited = append(limited, truncateSearchStringWithMarker(item, remaining, marker))
		} else if len(limited) == 0 {
			limited = append(limited, truncateSearchStringWithMarker(marker, maxChars, ""))
		}
		return limited, true
	}
	return items, false
}

func truncateSearchStringWithMarker(value string, maxChars int, marker string) string {
	if maxChars <= 0 {
		return ""
	}
	valueRunes := []rune(value)
	marker = strings.TrimSpace(marker)
	if marker == "" {
		if len(valueRunes) <= maxChars {
			return value
		}
		return string(valueRunes[:maxChars])
	}
	markerRunes := []rune(" " + marker)
	if len(markerRunes) >= maxChars {
		return string(markerRunes[:maxChars])
	}
	keep := maxChars - len(markerRunes)
	if keep > len(valueRunes) {
		keep = len(valueRunes)
	}
	return string(valueRunes[:keep]) + string(markerRunes)
}

// makePatch computes a unified diff between original and updated content.
func makePatch(original *string, updated string) []StructuredPatchHunk {
	var origContent string
	if original != nil {
		origContent = *original
	} else {
		origContent = ""
	}

	return computeDiff(origContent, updated)
}

// computeDiff computes unified diff hunks using LCS-based algorithm.
func computeDiff(original, updated string) []StructuredPatchHunk {
	origLines := strings.Split(original, "\n")
	newLines := strings.Split(updated, "\n")

	if len(origLines) > 0 && origLines[len(origLines)-1] == "" && strings.HasSuffix(original, "\n") {
		origLines = origLines[:len(origLines)-1]
	}
	if len(newLines) > 0 && newLines[len(newLines)-1] == "" && strings.HasSuffix(updated, "\n") {
		newLines = newLines[:len(newLines)-1]
	}

	if len(origLines) == 0 && len(newLines) == 0 {
		return nil
	}

	lcs := computeLCS(origLines, newLines)
	hunks := buildDiffHunks(origLines, newLines, lcs)

	return hunks
}

// computeLCS computes the Longest Common Subsequence table.
func computeLCS(a, b []string) [][]int {
	m := len(a)
	n := len(b)
	if m == 0 || n == 0 {
		return make([][]int, m+1)
	}

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}

	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else {
				if dp[i-1][j] > dp[i][j-1] {
					dp[i][j] = dp[i-1][j]
				} else {
					dp[i][j] = dp[i][j-1]
				}
			}
		}
	}

	return dp
}

// buildDiffHunks builds unified diff hunks from the LCS table.
func buildDiffHunks(orig, new []string, lcs [][]int) []StructuredPatchHunk {
	m := len(orig)
	n := len(new)

	type alignType int
	const (
		alignMatch alignType = iota
		alignOrigDel
		alignNewAdd
	)

	var alignment []struct {
		typ alignType
		idx int // index in orig for Match/OrigDel, in new for NewAdd
	}

	i, j := m, n
	for i > 0 || j > 0 {
		if i > 0 && j > 0 && orig[i-1] == new[j-1] {
			alignment = append(alignment, struct {
				typ alignType
				idx int
			}{alignMatch, i - 1})
			i--
			j--
		} else if j > 0 && (i == 0 || lcs[i][j-1] >= lcs[i-1][j]) {
			alignment = append(alignment, struct {
				typ alignType
				idx int
			}{alignNewAdd, j - 1})
			j--
		} else {
			alignment = append(alignment, struct {
				typ alignType
				idx int
			}{alignOrigDel, i - 1})
			i--
		}
	}

	// Reverse alignment
	for left, right := 0, len(alignment)-1; left < right; left, right = left+1, right-1 {
		alignment[left], alignment[right] = alignment[right], alignment[left]
	}

	if len(alignment) == 0 {
		return nil
	}

	ctx := 3 // context lines around changes
	var hunks []StructuredPatchHunk

	type changeRegion struct {
		origStart, newStart int
		origEnd, newEnd     int
	}

	var curChange *changeRegion

	for idx, a := range alignment {
		switch a.typ {
		case alignMatch:
			if curChange != nil {
				curChange.origEnd++
				curChange.newEnd++
			}
		case alignOrigDel, alignNewAdd:
			if curChange == nil {
				ctxStart := 0
				if a.idx >= ctx {
					ctxStart = a.idx - ctx
				}

				endOffset := a.idx + 1 + minInt(ctx, len(orig)-a.idx-1)
				if endOffset > len(orig) {
					endOffset = len(orig)
				}

				curChange = &changeRegion{
					origStart: ctxStart,
					newStart:  ctxStart, // simplified — should track new separately
					origEnd:   endOffset,
					newEnd:    endOffset,
				}
			} else {
				_ = idx + 1 // end position in alignment array
				if a.typ == alignOrigDel && a.idx+1 > curChange.origEnd {
					curChange.origEnd = a.idx + 1
				}
				if a.typ == alignNewAdd && a.idx+1 > curChange.newEnd {
					curChange.newEnd = a.idx + 1
				}
			}
		}
	}

	if curChange == nil {
		return nil
	}

	// Build hunk lines from alignment within the change region
	var lines []string
	for _, a := range alignment {
		switch a.typ {
		case alignMatch:
			if a.idx >= curChange.origStart && a.idx < curChange.origEnd {
				lines = append(lines, " "+orig[a.idx])
			}
		case alignOrigDel:
			if a.idx >= curChange.origStart && a.idx < curChange.origEnd {
				lines = append(lines, "-"+orig[a.idx])
			}
		case alignNewAdd:
			if a.idx >= curChange.newStart && a.idx < curChange.newEnd {
				lines = append(lines, "+"+new[a.idx])
			}
		}
	}

	hunks = append(hunks, StructuredPatchHunk{
		OldStart: curChange.origStart + 1, // 1-indexed
		OldLines: maxInt(1, curChange.origEnd-curChange.origStart),
		NewStart: curChange.newStart + 1, // 1-indexed
		NewLines: maxInt(1, curChange.newEnd-curChange.newStart),
		Lines:    lines,
	})

	return hunks
}

// expandBraces expands shell-style brace groups in a glob pattern.
func expandBraces(pattern string) []string {
	open := strings.Index(pattern, "{")
	if open == -1 {
		return []string{pattern}
	}

	patternSlice := pattern[open:]
	close := strings.Index(patternSlice, "}")
	if close == -1 {
		// Unmatched brace — treat as literal
		return []string{pattern}
	}
	close = open + close

	prefix := pattern[:open]
	suffix := pattern[close+1:]
	alternatives := pattern[open+1 : close]

	var results []string
	for _, alt := range splitAlternatives(alternatives) {
		results = append(results, expandBraces(prefix+alt+suffix)...)
	}

	return results
}

// splitAlternatives splits comma-separated alternatives respecting nested braces.
func splitAlternatives(s string) []string {
	var parts []string
	var current strings.Builder
	depth := 0

	for _, ch := range s {
		switch ch {
		case '{':
			depth++
			current.WriteRune(ch)
		case '}':
			depth--
			current.WriteRune(ch)
		case ',':
			if depth == 0 {
				parts = append(parts, current.String())
				current.Reset()
			} else {
				current.WriteRune(ch)
			}
		default:
			current.WriteRune(ch)
		}
	}

	if current.Len() > 0 {
		parts = append(parts, current.String())
	}

	return parts
}

// --- Helper functions ---

func ptrInt(v int) *int { return &v }

// ptrUint implements the ptr uint operation.
func ptrUint(v uint) *uint { return &v }

// ptrString implements the ptr string operation.
func ptrString(v string) *string { return &v }

func ptrStringValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func firstStringPtr(values ...*string) *string {
	for _, value := range values {
		if value != nil && strings.TrimSpace(*value) != "" {
			return value
		}
	}
	return nil
}

func appendSearchNote(existing *string, addition string) *string {
	addition = strings.TrimSpace(addition)
	if addition == "" {
		return existing
	}
	if existing == nil || strings.TrimSpace(*existing) == "" {
		return ptrString(addition)
	}
	return ptrString(strings.TrimSpace(*existing) + "\n" + addition)
}

// minInt implements the min int operation.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// maxInt implements the max int operation.
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
