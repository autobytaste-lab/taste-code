// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// isBinaryFile / readWithLimit / writeWithLimit: safe file I/O wrappers with 10MB size caps and binary detection (null byte scan) to prevent corrupting non-text files.
package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maxReadSize = 10 * 1024 * 1024
const maxWriteSize = 10 * 1024 * 1024

const binaryProbeSize = 8192

const (
	defaultReadFileSoftLineLimit    = 400
	defaultReadFileSoftCharLimit    = 64 * 1024
	defaultPatchToolResultLineLimit = 240
)

// isBinaryFile implements the is binary file operation.
func isBinaryFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	buf := make([]byte, binaryProbeSize)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false, err
	}
	for _, b := range buf[:n] {
		if b == 0 {
			return true, nil
		}
	}
	return false, nil
}

type TextFilePayload struct {
	FilePath   string `json:"filePath"`
	Content    string `json:"content"`
	NumLines   int    `json:"numLines"`
	StartLine  int    `json:"startLine"`
	TotalLines int    `json:"totalLines"`
}

type ReadFileOutput struct {
	Kind string          `json:"type"`
	File TextFilePayload `json:"file"`
	Note *string         `json:"note,omitempty"`
}

type StructuredPatchHunk struct {
	OldStart int      `json:"oldStart"`
	OldLines int      `json:"oldLines"`
	NewStart int      `json:"newStart"`
	NewLines int      `json:"newLines"`
	Lines    []string `json:"lines"`
}

type WriteFileOutput struct {
	Kind            string                `json:"type"`
	FilePath        string                `json:"filePath"`
	StructuredPatch []StructuredPatchHunk `json:"structuredPatch"`
	ContentBytes    int                   `json:"contentBytes"`
	OriginalBytes   *int                  `json:"originalBytes,omitempty"`
	PatchTruncated  bool                  `json:"patchTruncated,omitempty"`
	PatchLines      int                   `json:"patchLines,omitempty"`
	GitDiff         json.RawMessage       `json:"gitDiff,omitempty"`
}

type EditFileOutput struct {
	FilePath        string                `json:"filePath"`
	StructuredPatch []StructuredPatchHunk `json:"structuredPatch"`
	OriginalBytes   int                   `json:"originalBytes"`
	UpdatedBytes    int                   `json:"updatedBytes"`
	PatchTruncated  bool                  `json:"patchTruncated,omitempty"`
	PatchLines      int                   `json:"patchLines,omitempty"`
	UserModified    bool                  `json:"userModified"`
	ReplaceAll      bool                  `json:"replaceAll"`
	GitDiff         json.RawMessage       `json:"gitDiff,omitempty"`
}

type GlobSearchOutput struct {
	DurationMs int64    `json:"durationMs"`
	NumFiles   int      `json:"numFiles"`
	Filenames  []string `json:"filenames"`
	Truncated  bool     `json:"truncated"`
	Note       *string  `json:"note,omitempty"`
}

type GrepSearchInput struct {
	Pattern         string  `json:"pattern"`
	Path            *string `json:"path,omitempty"`
	Glob            *string `json:"glob,omitempty"`
	OutputMode      *string `json:"output_mode,omitempty"`
	Before          *int    `json:"-B,omitempty"`
	After           *int    `json:"-A,omitempty"`
	ContextShort    *int    `json:"-C,omitempty"`
	Context         *int    `json:"context,omitempty"`
	LineNumbers     *bool   `json:"-n,omitempty"`
	CaseInsensitive *bool   `json:"-i,omitempty"`
	FileType        *string `json:"type,omitempty"`
	HeadLimit       *int    `json:"head_limit,omitempty"`
	Offset          *int    `json:"offset,omitempty"`
	Multiline       *bool   `json:"multiline,omitempty"`
}

type GrepSearchOutput struct {
	Mode          *string  `json:"mode,omitempty"`
	NumFiles      int      `json:"numFiles"`
	Filenames     []string `json:"filenames"`
	Content       *string  `json:"content,omitempty"`
	NumLines      *int     `json:"numLines,omitempty"`
	NumMatches    *int     `json:"numMatches,omitempty"`
	AppliedLimit  *int     `json:"appliedLimit,omitempty"`
	AppliedOffset *int     `json:"appliedOffset,omitempty"`
}

// normalizeFilepath implements the normalize filepath operation.
func normalizeFilepath(path string) (string, error) {
	p := path
	if !filepath.IsAbs(p) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("cannot get current directory: %w", err)
		}
		p = filepath.Join(cwd, p)
	}
	cleaned := filepath.Clean(p)
	canonical, err := filepath.EvalSymlinks(cleaned)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path: %w", err)
	}
	return canonical, nil
}

// normalizeFilepathAllowMissing implements the normalize filepath allow missing operation.
func normalizeFilepathAllowMissing(path string) (string, error) {
	p := path
	if !filepath.IsAbs(p) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("cannot get current directory: %w", err)
		}
		p = filepath.Join(cwd, p)
	}

	cleaned := filepath.Clean(p)
	canonical, err := filepath.EvalSymlinks(cleaned)
	if err == nil {
		return canonical, nil
	}

	// File doesn't exist — resolve the parent.
	parentDir := filepath.Dir(cleaned)
	fileBase := filepath.Base(cleaned)
	canonicalParent, err2 := filepath.EvalSymlinks(parentDir)
	if err2 != nil {
		return cleaned, nil
	}
	return filepath.Join(canonicalParent, fileBase), nil
}

// ReadFile reads data for file.
func ReadFile(path string, offset *int, limit *int) (ReadFileOutput, error) {
	absolutePath, err := normalizeFilepath(path)
	if err != nil {
		return ReadFileOutput{}, fmt.Errorf("read_file: %w", err)
	}

	info, err := os.Stat(absolutePath)
	if err != nil {
		return ReadFileOutput{}, fmt.Errorf("read_file stat: %w", err)
	}
	if info.Size() > maxReadSize {
		return ReadFileOutput{}, fmt.Errorf("file is too large (%d bytes, max %d bytes)", info.Size(), maxReadSize)
	}

	binary, err := isBinaryFile(absolutePath)
	if err != nil {
		return ReadFileOutput{}, fmt.Errorf("read_file binary check: %w", err)
	}
	if binary {
		return ReadFileOutput{}, fmt.Errorf("file appears to be binary")
	}

	content, err := os.ReadFile(absolutePath)
	if err != nil {
		return ReadFileOutput{}, fmt.Errorf("read_file: %w", err)
	}

	lines := strings.Split(string(content), "\n")
	// Remove trailing empty element from final newline.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	startIdx := 0
	if offset != nil {
		startIdx = *offset
		if startIdx < 0 {
			startIdx = 0
		}
		if startIdx > len(lines) {
			startIdx = len(lines)
		}
	}
	explicitRange := offset != nil || limit != nil
	endIdx := len(lines)
	if limit != nil {
		if *limit <= 0 {
			endIdx = startIdx
		} else {
			endIdx = startIdx + *limit
			if endIdx > len(lines) {
				endIdx = len(lines)
			}
		}
	}
	if endIdx < startIdx {
		endIdx = startIdx
	}
	var note *string
	if !explicitRange {
		if len(lines)-startIdx > defaultReadFileSoftLineLimit {
			endIdx = startIdx + defaultReadFileSoftLineLimit
			note = stringPtr(fmt.Sprintf("Large file read was limited to the first %d lines to keep tool output bounded. Re-run read_file with offset and limit to inspect a specific range. Total lines: %d.", defaultReadFileSoftLineLimit, len(lines)))
		}
		endIdx, note = limitReadRangeByChars(lines, startIdx, endIdx, len(lines), note)
	}

	selected := strings.Join(lines[startIdx:endIdx], "\n")

	return ReadFileOutput{
		Kind: "text",
		File: TextFilePayload{
			FilePath:   absolutePath,
			Content:    selected,
			NumLines:   endIdx - startIdx,
			StartLine:  startIdx + 1,
			TotalLines: len(lines),
		},
		Note: note,
	}, nil
}

func limitReadRangeByChars(lines []string, startIdx int, endIdx int, totalLines int, existingNote *string) (int, *string) {
	if startIdx >= endIdx {
		return endIdx, existingNote
	}
	chars := 0
	limitedEnd := startIdx
	for i := startIdx; i < endIdx; i++ {
		next := len(lines[i])
		if i > startIdx {
			next++
		}
		if limitedEnd > startIdx && chars+next > defaultReadFileSoftCharLimit {
			break
		}
		chars += next
		limitedEnd = i + 1
		if chars >= defaultReadFileSoftCharLimit {
			break
		}
	}
	if limitedEnd == endIdx {
		return endIdx, existingNote
	}
	note := fmt.Sprintf("Large file read was limited to about %d characters to keep tool output bounded. Re-run read_file with offset and limit to inspect a specific range. Returned lines %d-%d of %d.", defaultReadFileSoftCharLimit, startIdx+1, limitedEnd, totalLines)
	if existingNote != nil && strings.TrimSpace(*existingNote) != "" {
		note = strings.TrimSpace(*existingNote) + "\n" + note
	}
	return limitedEnd, stringPtr(note)
}

// WriteFile writes data for file.
func WriteFile(path string, content string) (WriteFileOutput, error) {
	if len(content) > maxWriteSize {
		return WriteFileOutput{}, fmt.Errorf("content is too large (%d bytes, max %d bytes)", len(content), maxWriteSize)
	}

	absolutePath, err := normalizeFilepathAllowMissing(path)
	if err != nil {
		return WriteFileOutput{}, fmt.Errorf("write_file: %w", err)
	}

	originalFile, _ := os.ReadFile(absolutePath)

	parentDir := filepath.Dir(absolutePath)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return WriteFileOutput{}, fmt.Errorf("write_file mkdir: %w", err)
	}

	if err := os.WriteFile(absolutePath, []byte(content), 0o644); err != nil {
		return WriteFileOutput{}, fmt.Errorf("write_file: %w", err)
	}

	kind := "create"
	offsetStr := ""
	if len(originalFile) > 0 {
		kind = "update"
		offsetStr = string(originalFile)
	}

	patchHunks := makePatch(offsetStr, content)
	patchHunks, patchTruncated, patchLines := compactStructuredPatchForToolResult(patchHunks, defaultPatchToolResultLineLimit)
	var originalBytes *int
	if len(originalFile) > 0 {
		n := len(originalFile)
		originalBytes = &n
	}

	return WriteFileOutput{
		Kind:            kind,
		FilePath:        absolutePath,
		StructuredPatch: patchHunks,
		ContentBytes:    len(content),
		OriginalBytes:   originalBytes,
		PatchTruncated:  patchTruncated,
		PatchLines:      patchLines,
	}, nil
}

// EditFile implements the edit file operation.
func EditFile(path string, oldString string, newString string, replaceAll bool) (EditFileOutput, error) {
	absolutePath, err := normalizeFilepath(path)
	if err != nil {
		return EditFileOutput{}, fmt.Errorf("edit_file: %w", err)
	}

	originalFile, err := os.ReadFile(absolutePath)
	if err != nil {
		return EditFileOutput{}, fmt.Errorf("edit_file read: %w", err)
	}

	origStr := string(originalFile)
	if oldString == newString {
		return EditFileOutput{}, fmt.Errorf("old_string and new_string must differ")
	}
	if !strings.Contains(origStr, oldString) {
		return EditFileOutput{}, fmt.Errorf("old_string not found in file")
	}

	var updated string
	if replaceAll {
		updated = strings.ReplaceAll(origStr, oldString, newString)
	} else {
		updated = strings.Replace(origStr, oldString, newString, 1)
	}
	patch := makePatch(origStr, updated)
	compactedPatch, patchTruncated, patchLines := compactStructuredPatchForToolResult(patch, defaultPatchToolResultLineLimit)

	if err := os.WriteFile(absolutePath, []byte(updated), 0o644); err != nil {
		return EditFileOutput{}, fmt.Errorf("edit_file write: %w", err)
	}

	return EditFileOutput{
		FilePath:        absolutePath,
		StructuredPatch: compactedPatch,
		OriginalBytes:   len(origStr),
		UpdatedBytes:    len(updated),
		PatchTruncated:  patchTruncated,
		PatchLines:      patchLines,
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

// GlobSearch implements the glob search operation.
func GlobSearch(pattern string, path *string) (GlobSearchOutput, error) {
	start := time.Now()

	baseDir := ""
	if path != nil {
		var err error
		baseDir, err = normalizeFilepath(*path)
		if err != nil {
			return GlobSearchOutput{}, fmt.Errorf("glob_search: %w", err)
		}
	} else {
		var err error
		baseDir, err = os.Getwd()
		if err != nil {
			return GlobSearchOutput{}, fmt.Errorf("glob_search cwd: %w", err)
		}
	}

	searchPattern := pattern
	if !filepath.IsAbs(pattern) {
		searchPattern = filepath.Join(baseDir, pattern)
	}

	expanded := expandBraces(searchPattern)

	seen := make(map[string]bool)
	var matches []string

	for _, pat := range expanded {
		paths, err := filepath.Glob(pat)
		if err != nil {
			return GlobSearchOutput{}, fmt.Errorf("glob_search: %w", err)
		}
		for _, p := range paths {
			info, statErr := os.Stat(p)
			if statErr != nil || !info.Mode().IsRegular() {
				continue
			}
			if seen[p] {
				continue
			}
			seen[p] = true
			matches = append(matches, p)
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		infoI, errI := os.Stat(matches[i])
		infoJ, errJ := os.Stat(matches[j])
		if errI != nil || errJ != nil {
			return matches[i] < matches[j]
		}
		// Most recently modified first.
		return infoI.ModTime().After(infoJ.ModTime())
	})

	truncated := len(matches) > 100
	if truncated {
		matches = matches[:100]
	}

	noteStr := ""
	if len(matches) == 0 {
		note := "No files matched. Try a broader pattern, a different base path, or use grep_search to search file contents."
		noteStr = note
	}

	return GlobSearchOutput{
		DurationMs: time.Since(start).Milliseconds(),
		NumFiles:   len(matches),
		Filenames:  matches,
		Truncated:  truncated,
		Note:       stringPtrIfNotEmpty(noteStr),
	}, nil
}

// GrepSearch implements the grep search operation.
func GrepSearch(input *GrepSearchInput) (GrepSearchOutput, error) {
	basePath := ""
	if input.Path != nil {
		var err error
		basePath, err = normalizeFilepath(*input.Path)
		if err != nil {
			return GrepSearchOutput{}, fmt.Errorf("grep_search: %w", err)
		}
	} else {
		var err error
		basePath, err = os.Getwd()
		if err != nil {
			return GrepSearchOutput{}, fmt.Errorf("grep_search cwd: %w", err)
		}
	}

	flags := ""
	if input.CaseInsensitive != nil && *input.CaseInsensitive {
		flags = "(?i)"
	}
	patternStr := flags + input.Pattern
	re, err := regexp.Compile(patternStr)
	if err != nil {
		return GrepSearchOutput{}, fmt.Errorf("grep_search regex: %w", err)
	}

	outputMode := "files_with_matches"
	if input.OutputMode != nil {
		outputMode = *input.OutputMode
	}
	isCount := outputMode == "count"
	isContent := outputMode == "content"

	context := 0
	if input.Context != nil {
		context = *input.Context
	} else if input.ContextShort != nil {
		context = *input.ContextShort
	}
	before := context
	after := context
	if input.Before != nil {
		before = *input.Before
	}
	if input.After != nil {
		after = *input.After
	}
	lineNumbers := true
	if input.LineNumbers != nil {
		lineNumbers = *input.LineNumbers
	}

	var candidates []string
	if fi, err := os.Stat(basePath); err == nil && fi.IsDir() {
		_ = filepath.WalkDir(basePath, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			// Apply glob filter.
			if input.Glob != nil && *input.Glob != "" {
				matched, _ := filepath.Match(*input.Glob, filepath.Base(p))
				if !matched {
					return nil
				}
			}
			// Apply file type filter.
			if input.FileType != nil && *input.FileType != "" {
				ext := filepath.Ext(p)
				if ext[1:] != *input.FileType {
					return nil
				}
			}
			candidates = append(candidates, p)
			return nil
		})
	} else if err == nil {
		// Single file.
		candidates = []string{basePath}
	}

	type fileResult struct {
		filename     string
		matchCount   int
		contentLines []string
	}

	var results []fileResult
	for _, fp := range candidates {
		data, err := os.ReadFile(fp)
		if err != nil {
			continue
		}
		content := string(data)

		if isCount {
			count := len(re.FindAllString(content, -1))
			if count > 0 {
				results = append(results, fileResult{
					filename:   fp,
					matchCount: count,
				})
			}
			continue
		}

		lines := strings.Split(content, "\n")
		var matchedIndices []int
		for i, line := range lines {
			if re.MatchString(line) {
				matchedIndices = append(matchedIndices, i)
			}
		}

		if len(matchedIndices) == 0 {
			continue
		}

		var contentLines []string
		if isContent {
			for _, idx := range matchedIndices {
				start := idx - before
				if start < 0 {
					start = 0
				}
				end := idx + after + 1
				if end > len(lines) {
					end = len(lines)
				}
				for offset, line := range lines[start:end] {
					currentLine := start + offset
					prefix := fp + ":"
					if lineNumbers {
						prefix = fmt.Sprintf("%s:%d:", fp, currentLine+1)
					}
					contentLines = append(contentLines, prefix+line)
				}
			}
		}

		results = append(results, fileResult{
			filename:     fp,
			matchCount:   len(matchedIndices),
			contentLines: contentLines,
		})
	}

	var filenames []string
	var allContentLines []string
	totalMatches := 0
	for _, r := range results {
		filenames = append(filenames, r.filename)
		totalMatches += r.matchCount
		allContentLines = append(allContentLines, r.contentLines...)
	}

	if isContent && outputMode == "content" {
		var limitVal *int
		var offsetVal *int
		if len(allContentLines) > 0 {
			result := applyLimitInts(allContentLines, input.HeadLimit, input.Offset)
			allContentLines = result.items
			limitVal = result.appliedLimit
			offsetVal = result.aappliedOffset
		}
		contentStr := strings.Join(allContentLines, "\n")
		return GrepSearchOutput{
			Mode:          stringPtr(outputMode),
			NumFiles:      len(filenames),
			Filenames:     filenames,
			NumLines:      intPtr(len(allContentLines)),
			Content:       stringPtr(contentStr),
			AppliedLimit:  limitVal,
			AppliedOffset: offsetVal,
		}, nil
	}

	var appliedLimit *int
	var appliedOffset *int
	if len(filenames) > 0 {
		result := applyLimitInts(filenames, input.HeadLimit, input.Offset)
		filenames = result.items
		appliedLimit = result.appliedLimit
		appliedOffset = result.aappliedOffset
	}

	return GrepSearchOutput{
		Mode:          stringPtr(outputMode),
		NumFiles:      len(filenames),
		Filenames:     filenames,
		NumMatches:    intPtr(totalMatches),
		AppliedLimit:  appliedLimit,
		AppliedOffset: appliedOffset,
	}, nil
}

// applyLimitResult holds the result of applying limit/offset.
type applyLimitResult struct {
	items          []string
	appliedLimit   *int
	aappliedOffset *int
}

// applyLimitInts implements the apply limit ints operation.
func applyLimitInts(items []string, limit *int, offset *int) applyLimitResult {
	offsetValue := 0
	if offset != nil {
		offsetValue = *offset
	}
	if offsetValue < 0 {
		offsetValue = 0
	}
	if offsetValue > len(items) {
		offsetValue = len(items)
	}
	var filtered []string
	for _, item := range items[offsetValue:] {
		filtered = append(filtered, item)
	}

	explicitLimit := 250
	if limit != nil && *limit > 0 {
		explicitLimit = *limit
	}
	if explicitLimit == 0 {
		var offsetPtr *int
		if offsetValue > 0 {
			offsetPtr = intPtr(offsetValue)
		}
		return applyLimitResult{items: filtered, aappliedOffset: offsetPtr}
	}

	truncated := len(filtered) > explicitLimit
	if truncated {
		filtered = filtered[:explicitLimit]
	}

	var appliedLimit *int
	var appliedOffset *int
	if truncated {
		appliedLimit = intPtr(explicitLimit)
	}
	if offsetValue > 0 {
		appliedOffset = intPtr(offsetValue)
	}

	return applyLimitResult{items: filtered, appliedLimit: appliedLimit, aappliedOffset: appliedOffset}
}

// makePatch implements the make patch operation.
func makePatch(original string, updated string) []StructuredPatchHunk {
	origLines := strings.Split(original, "\n")
	newLines := strings.Split(updated, "\n")

	if len(origLines) == 0 && len(newLines) == 0 {
		return nil
	}

	lcs := computeLCS(origLines, newLines)
	hunks := buildDiffHunks(origLines, newLines, lcs)
	if hunks == nil {
		return []StructuredPatchHunk{}
	}
	return hunks
}

// computeLCS implements the compute lcs operation.
func computeLCS(a []string, b []string) [][]int {
	m, n := len(a), len(b)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else {
				a := dp[i-1][j]
				b := dp[i][j-1]
				if a > b {
					dp[i][j] = a
				} else {
					dp[i][j] = b
				}
			}
		}
	}
	return dp
}

type alignType int

const (
	alignMatch alignType = iota
	alignOrigDel
	alignNewAdd
)

type alignEntry struct {
	typ alignType
	idx int // line index in orig or new depending on typ
}

// buildDiffHunks implements the build diff hunks operation.
func buildDiffHunks(orig, new []string, lcs [][]int) []StructuredPatchHunk {
	m, n := len(orig), len(new)

	var alignment []alignEntry
	i, j := m, n
	for i > 0 || j > 0 {
		if i > 0 && j > 0 && orig[i-1] == new[j-1] {
			alignment = append(alignment, alignEntry{typ: alignMatch, idx: i - 1})
			i--
			j--
		} else if j > 0 && (i == 0 || lcs[i][j-1] >= lcs[i-1][j]) {
			alignment = append(alignment, alignEntry{typ: alignNewAdd, idx: j - 1})
			j--
		} else if i > 0 {
			alignment = append(alignment, alignEntry{typ: alignOrigDel, idx: i - 1})
			i--
		}
	}

	// Reverse.
	for l, r := 0, len(alignment)-1; l < r; l, r = l+1, r-1 {
		alignment[l], alignment[r] = alignment[r], alignment[l]
	}

	if len(alignment) == 0 {
		return nil
	}

	ctx := 3

	hasChange := false
	for _, a := range alignment {
		if a.typ != alignMatch {
			hasChange = true
			break
		}
	}
	if !hasChange {
		return nil
	}

	// Build a single hunk with context.
	var lines []string
	origStart, newStart := m+1, n+1 // will be set on first change context line
	origEnd, newEnd := 0, 0
	_ = origEnd
	_ = newEnd
	inHunk := false

	for _, a := range alignment {
		switch a.typ {
		case alignMatch:
			if inHunk {
				lines = append(lines, " "+orig[a.idx])
				newEnd = a.idx + 1
			}
		case alignOrigDel:
			if !inHunk {
				// Add preceding context.
				for k := len(alignment) - 1; k >= 0; k-- {
					if alignment[k].typ != alignMatch {
						break
					}
					// We'd need to look at the real context — simplified: start here.
					break
				}
				origStart = a.idx + 1 - ctx
				newStart = origStart
				if origStart < 0 {
					origStart = 0
				}
				inHunk = true
			}
			lines = append(lines, "-"+orig[a.idx])
		case alignNewAdd:
			if !inHunk {
				origStart = 0 - ctx
				newStart = a.idx + 1 - ctx
				if newStart < 0 {
					newStart = 0
				}
				inHunk = true
			}
			lines = append(lines, "+"+new[a.idx])
		}
	}

	if len(lines) == 0 {
		return nil
	}

	// Compute old_lines and new_lines from the alignment.
	oldCount := 0
	newCount := 0
	for _, a := range alignment {
		switch a.typ {
		case alignMatch:
			oldCount++
			newCount++
		case alignOrigDel:
			oldCount++
		case alignNewAdd:
			newCount++
		}
	}

	return []StructuredPatchHunk{
		{
			OldStart: origStart + 1,
			OldLines: oldCount,
			NewStart: newStart + 1,
			NewLines: newCount,
			Lines:    lines,
		},
	}
}

// expandBraces implements the expand braces operation.
func expandBraces(pattern string) []string {
	op := strings.Index(pattern, "{")
	if op < 0 {
		return []string{pattern}
	}
	closeIdx := strings.IndexRune(pattern[op:], '}')
	if closeIdx < 0 {
		return []string{pattern}
	}
	closeIdx += op

	prefix := pattern[:op]
	suffix := pattern[closeIdx+1:]
	alternatives := strings.Split(pattern[op+1:closeIdx], ",")

	var result []string
	for _, alt := range alternatives {
		result = append(result, expandBraces(prefix+alt+suffix)...)
	}
	return result
}

// Helper pointer utilities.
func stringPtr(s string) *string { return &s }

// derefString implements the deref string operation.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// stringPtrIfNotEmpty implements the string ptr if not empty operation.
func stringPtrIfNotEmpty(s string) *string {
	if s != "" {
		return &s
	}
	return nil
}

// intPtr implements the int ptr operation.
func intPtr(i int) *int { return &i }

// offsetStrPtr implements the offset str ptr operation.
func offsetStrPtr(b []byte) *string {
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	return &s
}
