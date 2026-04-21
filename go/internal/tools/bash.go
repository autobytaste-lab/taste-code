package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gobwas/glob"
)

// BashCommandInput is the input schema for bash execution.
type BashCommandInput struct {
	Command                 string            `json:"command"`
	Timeout                 *uint64           `json:"timeout,omitempty"`
	IdleTimeoutMs           *uint64           `json:"idleTimeoutMs,omitempty"`
	RunInBackground         *bool             `json:"run_in_background,omitempty"`
	DangerouslyDisableSandbox *bool          `json:"dangerously_disable_sandbox,omitempty"`
	NamespaceRestrictions   *bool             `json:"namespaceRestrictions,omitempty"`
	IsolateNetwork          *bool             `json:"isolateNetwork,omitempty"`
	FilesystemMode          string            `json:"filesystemMode,omitempty"`
	AllowedMounts           []string          `json:"allowedMounts,omitempty"`
}

// BashCommandOutput is the output returned from a bash tool invocation.
type BashCommandOutput struct {
	Stdout                    string         `json:"stdout"`
	Stderr                    string         `json:"stderr"`
	RawOutputPath             *string        `json:"raw_output_path,omitempty"`
	Interrupted               bool           `json:"interrupted"`
	IsImage                   *bool          `json:"is_image,omitempty"`
	BackgroundTaskID          *string        `json:"background_task_id,omitempty"`
	BackgroundedByUser        *bool          `json:"backgrounded_by_user,omitempty"`
	AssistantAutoBackgrounded *bool          `json:"assistant_auto_backgrounded,omitempty"`
	DangerouslyDisableSandbox *bool          `json:"dangerously_disable_sandbox,omitempty"`
	ReturnCodeInterpretation  *string        `json:"return_code_interpretation,omitempty"`
	NoOutputExpected          *bool          `json:"no_output_expected,omitempty"`
	StructuredContent         []interface{}  `json:"structured_content,omitempty"`
	PersistedOutputPath       *string        `json:"persisted_output_path,omitempty"`
	PersistedOutputSize       *uint64        `json:"persisted_output_size,omitempty"`
}

// truncateOutput limits output to a reasonable size (10 MB).
const maxOutputSize = 10 * 1024 * 1024

func truncateOutput(s string) string {
	if len(s) > maxOutputSize {
		return s[:maxOutputSize] + "\n... [truncated]"
	}
	return s
}

// ExecuteBash runs a shell command with optional timeout and idle detection.
func ExecuteBash(ctx context.Context, input BashCommandInput) (BashCommandOutput, error) {
	if input.RunInBackground != nil && *input.RunInBackground {
		return executeBackground(input)
	}
	return executeForeground(ctx, input)
}

// executeBackground runs a command in the background and returns immediately.
func executeBackground(input BashCommandInput) (BashCommandOutput, error) {
	cmd := exec.CommandContext(context.Background(), "bash", "-c", input.Command)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = nil

	if err := cmd.Start(); err != nil {
		return BashCommandOutput{}, fmt.Errorf("failed to start background command: %w", err)
	}

	pid := fmt.Sprintf("%d", cmd.Process.Pid)
	autoBg := false

	return BashCommandOutput{
		Stdout:                    "",
		Stderr:                    "",
		RawOutputPath:             nil,
		Interrupted:               false,
		IsImage:                   nil,
		BackgroundTaskID:          &pid,
		BackgroundedByUser:        boolPtr(false),
		AssistantAutoBackgrounded: &autoBg,
		DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
		ReturnCodeInterpretation:  nil,
		NoOutputExpected:          boolPtr(true),
	}, nil
}

// executeForeground runs a command with optional timeout and idle detection.
func executeForeground(ctx context.Context, input BashCommandInput) (BashCommandOutput, error) {
	cmd := exec.CommandContext(ctx, "bash", "-c", input.Command)

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	cmd.Stdin = nil

	startTime := time.Now()
	idleTimeoutMs := uint64(30000) // default 30 seconds
	if input.IdleTimeoutMs != nil {
		idleTimeoutMs = *input.IdleTimeoutMs
	}

	err := cmd.Start()
	if err != nil {
		return BashCommandOutput{}, fmt.Errorf("failed to start command: %w", err)
	}

	// Handle timeout/idle detection via goroutine
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var finalErr error
	idleStart := time.Now()
	hardTimeout := time.Duration(0)
	if input.Timeout != nil {
		hardTimeout = time.Duration(*input.Timeout) * time.Millisecond
	}

	for {
		select {
		case <-ctx.Done():
			cmd.Process.Kill()
			return BashCommandOutput{
				Stdout:                    truncateOutput(stdoutBuf.String()),
				Stderr:                    truncateOutput(stderrBuf.String()),
				Interrupted:               true,
				ReturnCodeInterpretation:  stringPtr("cancelled"),
				DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
			}, nil

		case err := <-done:
			finalErr = err
			goto doneWaiting

		default:
			if hardTimeout > 0 && time.Since(startTime) >= hardTimeout {
				cmd.Process.Kill()
				return BashCommandOutput{
					Stdout:                    truncateOutput(stdoutBuf.String()),
					Stderr:                    truncateOutput(stderrBuf.String()),
					Interrupted:               true,
					ReturnCodeInterpretation:  stringPtr("timeout"),
					DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
				}, nil
			}

			idleElapsed := time.Since(idleStart).Milliseconds()
			if idleElapsed >= int64(idleTimeoutMs) {
				cmd.Process.Kill()
				return BashCommandOutput{
					Stdout:                    truncateOutput(stdoutBuf.String()),
					Stderr:                    truncateOutput(stderrBuf.String()),
					Interrupted:               true,
					ReturnCodeInterpretation:  stringPtr("idle_timeout"),
					DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
				}, nil
			}

			time.Sleep(100 * time.Millisecond)
		}
	}

doneWaiting:

	stdout := truncateOutput(stdoutBuf.String())
	stderr := truncateOutput(stderrBuf.String())

	var returnCodeInterp *string
	if finalErr != nil {
		exitErr, isExit := finalErr.(*exec.ExitError)
		if isExit {
			code := exitErr.ExitCode()
			s := fmt.Sprintf("exit_code:%d", code)
			returnCodeInterp = &s
		} else {
			returnCodeInterp = stringPtr(fmt.Sprintf("error:%v", finalErr))
		}
	}

	noOutputExpected := stdout == "" && stderr == ""

	return BashCommandOutput{
		Stdout:                    stdout,
		Stderr:                    stderr,
		Interrupted:               false,
		ReturnCodeInterpretation:  returnCodeInterp,
		NoOutputExpected:          &noOutputExpected,
		DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
	}, nil
}

// Helper functions
func boolPtr(b bool) *bool { return &b }
func stringPtr(s string) *string { return &s }
func intPtr(i int) *int { return &i }

// parseJSON unmarshals JSON from a string.
func parseJSON(s string, v interface{}) error {
	return json.Unmarshal([]byte(s), v)
}

// toJSON marshals a value to JSON string.
func toJSON(v interface{}) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// splitLines splits content into lines, handling both \n and \r\n.
func splitLines(content string) []string {
	lines := strings.Split(content, "\n")
	// Remove trailing empty element from final newline
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// parseGlobPattern parses a glob pattern string into a glob.Glob.
func parseGlobPattern(pattern string) (glob.Glob, error) {
	return glob.Compile(pattern)
}

// compileRegex compiles a regex pattern with optional multiline flag.
func compileRegex(pattern string, multiline bool) (*regexp.Regexp, error) {
	if multiline {
		pattern = "(?ms)" + pattern
	} else {
		pattern = "(?m)" + pattern
	}
	return regexp.Compile(pattern)
}

// BashExecutor implements the ToolExecutor interface for bash commands.
type BashExecutor struct {
	Cwd string
}

// Execute handles "bash" tool invocations.
func (e *BashExecutor) Execute(ctx context.Context, input string) (string, error) {
	var cmdInput BashCommandInput
	if err := parseJSON(input, &cmdInput); err != nil {
		return "", fmt.Errorf("invalid bash input: %w", err)
	}

	if e.Cwd != "" {
		cmdInput.Command = "cd " + e.Cwd + " && " + cmdInput.Command
	}

	output, err := ExecuteBash(ctx, cmdInput)
	if err != nil {
		return "", fmt.Errorf("bash execution failed: %w", err)
	}

	result := formatBashOutput(output)
	return result, nil
}

// formatBashOutput formats the bash output as a human-readable string.
func formatBashOutput(output BashCommandOutput) string {
	var buf strings.Builder

	if output.Stdout != "" {
		buf.WriteString(output.Stdout)
		if !strings.HasSuffix(output.Stdout, "\n") {
			buf.WriteString("\n")
		}
	}

	if output.Stderr != "" {
		if buf.Len() > 0 && !strings.HasSuffix(buf.String(), "\n\n") {
			buf.WriteString("--- stderr ---\n")
		} else if buf.Len() == 0 {
			buf.WriteString("--- stderr ---\n")
		}
		buf.WriteString(output.Stderr)
		if !strings.HasSuffix(output.Stderr, "\n") {
			buf.WriteString("\n")
		}
	}

	if output.ReturnCodeInterpretation != nil {
		buf.WriteString(fmt.Sprintf("Return code interpretation: %s\n", *output.ReturnCodeInterpretation))
	}

	if output.BackgroundTaskID != nil {
		buf.WriteString(fmt.Sprintf("Background task ID: %s\n", *output.BackgroundTaskID))
	}

	return buf.String()
}

// ReadFileOutput is the output envelope for read_file tool.
type ReadFileOutput struct {
	Type string          `json:"type"`
	File TextFilePayload `json:"file"`
}

// TextFilePayload is the text payload returned by file-reading operations.
type TextFilePayload struct {
	FilePath   string `json:"filePath"`
	Content    string `json:"content"`
	NumLines   int    `json:"numLines"`
	StartLine  int    `json:"startLine"`
	TotalLines int    `json:"totalLines"`
}

// ReadFile reads a text file and returns a line-windowed payload.
func ReadFile(path string, offset *int, limit *int) (ReadFileOutput, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ReadFileOutput{}, fmt.Errorf("read file %s: %w", path, err)
	}

	content := string(data)
	lines := strings.Split(content, "\n")
	totalLines := len(lines)
	if content == "" || (len(lines) == 1 && lines[0] == "") {
		totalLines = 0
	}

	startLine := 0
	endLine := totalLines
	if offset != nil {
		startLine = *offset
		if startLine > totalLines {
			startLine = totalLines
		}
	}
	if limit != nil {
		endLine = startLine + *limit
		if endLine > totalLines {
			endLine = totalLines
		}
	}

	windowedContent := strings.Join(lines[startLine:endLine], "\n")

	return ReadFileOutput{
		Type: "text",
		File: TextFilePayload{
			FilePath:   path,
			Content:    windowedContent,
			NumLines:   endLine - startLine,
			StartLine:  startLine + 1, // 1-indexed for display
			TotalLines: totalLines,
		},
	}, nil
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
	Type             string               `json:"type"`
	FilePath         string               `json:"filePath"`
	Content          string               `json:"content"`
	StructuredPatch  []StructuredPatchHunk `json:"structuredPatch"`
	OriginalFile     *string              `json:"original_file,omitempty"`
	GitDiff          interface{}          `json:"git_diff,omitempty"`
}

// WriteFile writes content to a file, optionally computing a diff.
func WriteFile(path string, content string) (WriteFileOutput, error) {
	var originalContent *string

	// Read existing content for diff tracking
	if data, err := os.ReadFile(path); err == nil {
		s := string(data)
		originalContent = &s
	}

	// Write the new content
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return WriteFileOutput{}, fmt.Errorf("write file %s: %w", path, err)
	}

	patch := computePatch(originalContent, &content, path)

	return WriteFileOutput{
		Type:             "text",
		FilePath:         path,
		Content:          content,
		StructuredPatch:  patch,
		OriginalFile:     originalContent,
		GitDiff:          nil, // Would need git to compute actual diff
	}, nil
}

// EditFileOutput is the output envelope for targeted string-replacement edits.
type EditFileOutput struct {
	FilePath        string               `json:"filePath"`
	OldString       string               `json:"oldString"`
	NewString       string               `json:"newString"`
	OriginalFile    string               `json:"originalFile"`
	StructuredPatch []StructuredPatchHunk `json:"structuredPatch"`
	UserModified    bool                 `json:"userModified"`
	ReplaceAll      bool                 `json:"replaceAll"`
	GitDiff         interface{}          `json:"git_diff,omitempty"`
}

// EditFile performs a targeted string replacement in a file.
func EditFile(path, oldString, newString string, replaceAll bool) (EditFileOutput, error) {
	originalContent, err := os.ReadFile(path)
	if err != nil {
		return EditFileOutput{}, fmt.Errorf("read file %s: %w", path, err)
	}

	content := string(originalContent)

	var result string
	if replaceAll {
		result = strings.ReplaceAll(content, oldString, newString)
	} else {
		idx := strings.Index(content, oldString)
		if idx == -1 {
			return EditFileOutput{}, fmt.Errorf("string not found in file: %s", path)
		}
		result = content[:idx] + newString + content[idx+len(oldString):]
	}

	if err := os.WriteFile(path, []byte(result), 0644); err != nil {
		return EditFileOutput{}, fmt.Errorf("write file %s: %w", path, err)
	}

	patch := computePatch(&content, &result, path)

	return EditFileOutput{
		FilePath:        path,
		OldString:       oldString,
		NewString:       newString,
		OriginalFile:    string(originalContent),
		StructuredPatch: patch,
		UserModified:    false,
		ReplaceAll:      replaceAll,
	}, nil
}

// computePatch generates a simple unified diff between old and new content.
func computePatch(oldContent, newContent *string, path string) []StructuredPatchHunk {
	oldLines := splitLines(*oldContent)
	newLines := splitLines(*newContent)

	var hunks []StructuredPatchHunk
	if len(oldLines) == 0 && len(newLines) == 0 {
		return hunks
	}

	type change struct {
		oldStart, oldEnd int
		newStart, newEnd int
	}

	var changes []change
	i, j := 0, 0
	for i < len(oldLines) && j < len(newLines) {
		if oldLines[i] == newLines[j] {
			i++
			j++
		} else {
			startOld, startNew := i, j
			for i < len(oldLines) && j < len(newLines) && oldLines[i] != newLines[j] {
				if len(oldLines) > 0 {
					i++
				} else {
					break
				}
				j++
				if j >= len(newLines) {
					break
				}
			}
			changes = append(changes, change{startOld, i, startNew, j})
		}
	}

	for _, c := range changes {
		hunk := StructuredPatchHunk{
			OldStart: c.oldStart + 1, // 1-indexed
			OldLines: c.oldEnd - c.oldStart,
			NewStart: c.newStart + 1,
			NewLines: c.newEnd - c.newStart,
		}

		for k := c.oldStart; k < c.oldEnd; k++ {
			hunk.Lines = append(hunk.Lines, "-"+oldLines[k])
		}
		for k := c.newStart; k < c.newEnd; k++ {
			hunk.Lines = append(hunk.Lines, "+"+newLines[k])
		}

		hunks = append(hunks, hunk)
	}

	return hunks
}

// GlobSearchOutput is the result of a glob-based filename search.
type GlobSearchOutput struct {
	DurationMs  int64    `json:"durationMs"`
	NumFiles    int      `json:"numFiles"`
	Filenames   []string `json:"filenames"`
	Truncated   bool     `json:"truncated"`
	Note        *string  `json:"note,omitempty"`
}

// GlobSearch performs a glob-based filename search.
func GlobSearch(pattern, rootPath string) (GlobSearchOutput, error) {
	start := time.Now()

	var results []string
	maxResults := 500

	err := walkDir(rootPath, pattern, func(path string) bool {
		results = append(results, path)
		return len(results) < maxResults
	})
	if err != nil {
		return GlobSearchOutput{}, fmt.Errorf("glob search: %w", err)
	}

	truncated := len(results) >= maxResults
	durationMs := time.Since(start).Milliseconds()

	var note *string
	if truncated {
		n := fmt.Sprintf("Results truncated at %d files. Use more specific patterns to narrow the search.", maxResults)
		note = &n
	}

	return GlobSearchOutput{
		DurationMs: durationMs,
		NumFiles:   len(results),
		Filenames:  results,
		Truncated:  truncated,
		Note:       note,
	}, nil
}

// walkDir walks the directory tree and matches files against the glob pattern.
func walkDir(rootPath, pattern string, visit func(path string) bool) error {
	p, err := parseGlobPattern(pattern)
	if err != nil {
		return fmt.Errorf("invalid glob pattern %q: %w", pattern, err)
	}

	return filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors to continue walking
		}
		if info.IsDir() {
			return nil
		}
		name := path
		if p.Match(name) {
			if !visit(path) {
				return filepath.SkipDir
			}
		}
		return nil
	})
}

// GrepSearchInput is the parameters accepted by the grep-style search tool.
type GrepSearchInput struct {
	Pattern         string  `json:"pattern"`
	Path            *string `json:"path,omitempty"`
	Glob            *string `json:"glob,omitempty"`
	OutputMode      *string `json:"output_mode,omitempty"`
	Before          *int    `json:"-B,omitempty"`
	After           *int    `json:"-A,omitempty"`
	Context         *int    `json:"-C,omitempty"`
	ContextShort    *int    `json:"context,omitempty"`
	LineNumbers     *bool   `json:"-n,omitempty"`
	CaseInsensitive *bool   `json:"-i,omitempty"`
	FileType        *string `json:"type,omitempty"`
	HeadLimit       *int    `json:"head_limit,omitempty"`
	Offset          *int    `json:"offset,omitempty"`
	Multiline       *bool   `json:"multiline,omitempty"`
}

// GrepSearchOutput is the result payload returned by the grep-style search tool.
type GrepSearchOutput struct {
	Mode          *string  `json:"mode,omitempty"`
	NumFiles      int      `json:"numFiles"`
	Filenames     []string `json:"filenames"`
	Content       *string  `json:"content,omitempty"`
	NumLines      *int     `json:"numLines,omitempty"`
	NumMatches    *int     `json:"numMatches,omitempty"`
	AppliedLimit  *int     `json:"applied_limit,omitempty"`
	AppliedOffset *int     `json:"applied_offset,omitempty"`
}

// GrepSearch performs a grep-style search over files.
func GrepSearch(input GrepSearchInput) (GrepSearchOutput, error) {
	searchDir := "."
	if input.Path != nil && *input.Path != "" {
		searchDir = *input.Path
	}

	var globPattern string
	if input.Glob != nil {
		globPattern = *input.Glob
	}

	caseInsensitive := input.CaseInsensitive != nil && *input.CaseInsensitive
	lineNumbers := input.LineNumbers != nil && *input.LineNumbers
	before := 0
	after := 0
	contextLines := 0

	if input.Before != nil {
		before = *input.Before
	} else if input.Context != nil {
		contextLines = *input.Context
	} else if input.ContextShort != nil {
		contextLines = *input.ContextShort
	}
	if input.After != nil {
		after = *input.After
	}

	var regexStr string
	if caseInsensitive {
		regexStr = "(?i)" + input.Pattern
	} else {
		regexStr = input.Pattern
	}

	re, err := compileRegex(regexStr, input.Multiline != nil && *input.Multiline)
	if err != nil {
		return GrepSearchOutput{}, fmt.Errorf("invalid regex pattern %q: %w", input.Pattern, err)
	}

	var matches []string
	var filenames []string
	totalMatches := 0
	offset := 0
	if input.Offset != nil {
		offset = *input.Offset
	}
	limit := -1
	if input.HeadLimit != nil {
		limit = *input.HeadLimit
	}

	err = grepWalkDir(searchDir, globPattern, func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil // Skip unreadable files
		}

		fileMatches := findRegexMatches(string(data), re, before, after, contextLines, lineNumbers)
		if len(fileMatches) == 0 {
			return nil
		}

		filenames = append(filenames, path)
		for _, m := range fileMatches {
			totalMatches++
			if offset > 0 {
				offset--
				continue
			}
			if limit >= 0 && totalMatches-limit <= 0 {
				matches = append(matches, m)
			} else if limit < 0 || totalMatches <= limit {
				matches = append(matches, m)
			}
		}

		return nil
	})
	if err != nil {
		return GrepSearchOutput{}, fmt.Errorf("grep search: %w", err)
	}

	content := ""
	if len(matches) > 0 {
		content = strings.Join(matches, "\n") + "\n"
	}

	appliedLimit := limit
	if appliedLimit == -1 {
		appliedLimit = 0 // No limit applied
	}

	return GrepSearchOutput{
		Mode:          stringPtr("text"),
		NumFiles:      len(filenames),
		Filenames:     filenames,
		Content:       &content,
		NumLines:      intPtr(len(matches)),
		NumMatches:    intPtr(totalMatches),
		AppliedLimit:  intPtr(appliedLimit),
		AppliedOffset: intPtr(offset),
	}, nil
}

// findRegexMatches finds all regex matches in content with context lines.
func findRegexMatches(content string, re *regexp.Regexp, before, after, contextLines int, lineNumbers bool) []string {
	var results []string
	lines := strings.Split(content, "\n")

	for i, line := range lines {
		if re.MatchString(line) {
			var matchStr strings.Builder

			start := i - before
			if start < 0 {
				start = 0
			}
			end := i + after
			if end >= len(lines) {
				end = len(lines) - 1
			}

			for j := start; j <= end; j++ {
				lineNum := j + 1
				prefix := ""
				if lineNumbers {
					prefix = fmt.Sprintf("%d: ", lineNum)
				}

				if j == i && contextLines > 0 || (before > 0 || after > 0) {
					matchStr.WriteString(prefix + highlightMatch(line, re))
				} else if before > 0 || after > 0 {
					matchStr.WriteString(prefix + line)
				}

				if j < end {
					matchStr.WriteString("\n")
				}
			}

			results = append(results, matchStr.String())
		}
	}

	return results
}

// highlightMatch wraps matched text with markers.
func highlightMatch(line string, re *regexp.Regexp) string {
	locs := re.FindStringIndex(line)
	if len(locs) < 2 {
		return line
	}
	return line[:locs[0]] + "[" + line[locs[0]:locs[1]] + "]" + line[locs[1]:]
}

// grepWalkDir walks the directory tree and searches files matching the pattern.
func grepWalkDir(rootPath, globPattern string, visit func(path string) error) error {
	var p glob.Glob
	if globPattern != "" {
		pp, err := parseGlobPattern(globPattern)
		if err != nil {
			return fmt.Errorf("invalid glob pattern %q: %w", globPattern, err)
		}
		p = pp
	}

	return filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if p != nil && !p.Match(info.Name()) {
			return nil
		}
		return visit(path)
	})
}

// FileExecutor implements the ToolExecutor interface for file operations.
type FileExecutor struct {
	Cwd string
}

// Execute handles "read_file", "write_file", and "edit_file" tool invocations.
func (e *FileExecutor) Execute(ctx context.Context, input string) (string, error) {
	var params map[string]interface{}
	if err := parseJSON(input, &params); err != nil {
		return "", fmt.Errorf("invalid file input: %w", err)
	}

	path, _ := params["path"].(string)
	if path == "" {
		return "", fmt.Errorf("missing required field: path")
	}

	// Resolve relative paths against cwd
	if !filepath.IsAbs(path) && e.Cwd != "" {
		path = filepath.Join(e.Cwd, path)
	}

	switch params["type"] {
	case "read_file", "":
		offset := 0
		limit := 0
		if o, ok := params["offset"].(float64); ok {
			offset = int(o)
		}
		if l, ok := params["limit"].(float64); ok {
			limit = int(l)
		}

		output, err := ReadFile(path, &offset, &limit)
		if err != nil {
			return "", fmt.Errorf("read_file: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	case "write_file":
		content, _ := params["content"].(string)
		output, err := WriteFile(path, content)
		if err != nil {
			return "", fmt.Errorf("write_file: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	case "edit_file":
		oldString, _ := params["old_string"].(string)
		newString, _ := params["new_string"].(string)
		replaceAll := false
		if r, ok := params["replace_all"].(bool); ok {
			replaceAll = r
		}
		output, err := EditFile(path, oldString, newString, replaceAll)
		if err != nil {
			return "", fmt.Errorf("edit_file: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	default:
		return "", fmt.Errorf("unknown file operation type")
	}
}

// SearchExecutor implements the ToolExecutor interface for search operations.
type SearchExecutor struct {
	Cwd string
}

// Execute handles "glob_search" and "grep_search" tool invocations.
func (e *SearchExecutor) Execute(ctx context.Context, input string) (string, error) {
	var params map[string]interface{}
	if err := parseJSON(input, &params); err != nil {
		return "", fmt.Errorf("invalid search input: %w", err)
	}

	rootPath := "."
	if r, ok := params["path"].(string); ok && r != "" {
		rootPath = r
	} else if e.Cwd != "" {
		rootPath = e.Cwd
	}

	switch params["type"] {
	case "glob_search", "":
		pattern, _ := params["pattern"].(string)
		if pattern == "" {
			return "", fmt.Errorf("missing required field: pattern")
		}
		output, err := GlobSearch(pattern, rootPath)
		if err != nil {
			return "", fmt.Errorf("glob_search: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	case "grep_search":
		pattern, _ := params["pattern"].(string)
		if pattern == "" {
			return "", fmt.Errorf("missing required field: pattern")
		}

		var grepInput GrepSearchInput
		grepInput.Pattern = pattern
		if p, ok := params["path"].(string); ok && p != "" {
			grepInput.Path = &p
		}
		if g, ok := params["glob"].(string); ok && g != "" {
			grepInput.Glob = &g
		}
		if o, ok := params["output_mode"].(string); ok {
			grepInput.OutputMode = &o
		}
		if b, ok := params["before"].(float64); ok {
			v := int(b)
			grepInput.Before = &v
		}
		if a, ok := params["after"].(float64); ok {
			v := int(a)
			grepInput.After = &v
		}
		if c, ok := params["context"].(float64); ok {
			v := int(c)
			grepInput.ContextShort = &v
		}
		if n, ok := params["line_numbers"].(bool); ok {
			grepInput.LineNumbers = &n
		}
		if ci, ok := params["case_insensitive"].(bool); ok {
			grepInput.CaseInsensitive = &ci
		}
		if t, ok := params["type"].(string); ok && t != "" {
			grepInput.FileType = &t
		}
		if h, ok := params["head_limit"].(float64); ok {
			v := int(h)
			grepInput.HeadLimit = &v
		}
		if off, ok := params["offset"].(float64); ok {
			v := int(off)
			grepInput.Offset = &v
		}

		output, err := GrepSearch(grepInput)
		if err != nil {
			return "", fmt.Errorf("grep_search: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	default:
		return "", fmt.Errorf("unknown search operation type")
	}
}
