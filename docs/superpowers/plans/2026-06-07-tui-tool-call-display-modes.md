# TUI Tool Call Display Modes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the Go terminal TUI show one non-technical compact activity line per tool loop by default while preserving raw per-tool details in expanded mode.

**Architecture:** Keep runtime, session, and API behavior unchanged. Implement the feature inside `go/internal/tui/bubble_repl_render_tools.go` by replacing compact aggregate wording with a safe plain-English loop summary and by rendering only that one compact row when `showOutput` is false. Preserve the existing detailed `renderToolGroupWithFrame` / `renderToolBlockRowWithFrame` path for `ctrl+o` expanded mode.

**Tech Stack:** Go, Bubble Tea, Lip Gloss, existing `go/internal/tui` renderer tests.

---

## Pre-flight notes

The working tree already contains modified files unrelated to this tool-call display plan:

- `go/internal/tui/bubble_repl.go`
- `go/internal/tui/bubble_repl_render_assistant.go`
- `go/internal/tui/bubble_repl_test.go`

Before executing this plan, inspect `git status --short` and `git diff -- go/internal/tui/bubble_repl_test.go`. Do not revert or overwrite the existing theme-related changes. When committing, stage only the files named in each task.

Approved design spec: `docs/AutoByTaste/specs/2026-06-07-tui-tool-call-display-design.md`.

## File Structure

Modify:

- `go/internal/tui/bubble_repl_render_tools.go`
  - Add compact loop summary fields and helpers near the existing `toolLoopAggregateSummary` code.
  - Change collapsed `renderToolSectionWithFrame` behavior so compact mode renders exactly one plain-English group line and no per-tool preview rows.
  - Keep `renderToolBlockRowWithFrame`, `renderToolGroupWithFrame`, and output formatting helpers intact for expanded mode.

- `go/internal/tui/bubble_repl_test.go`
  - Add renderer tests for compact one-line behavior, expanded raw details, compact errors, grouping, and running updates.
  - Update existing section-level tests that currently expect compact preview rows or write/edit default-expanded section details.

- `go/internal/tui/tool_display_test.go`
  - Add focused tests for compact activity phrase and safe error reason helper behavior if those helpers are placed near the existing tool display helpers. If the helpers remain in `bubble_repl_render_tools.go`, these tests can still live here because the package is `tui`.

Do not modify runtime, provider, session, web, Flutter, or API files.

---

### Task 1: Add failing compact/expanded renderer tests

**Files:**
- Modify: `go/internal/tui/bubble_repl_test.go`
- Later modify: `go/internal/tui/bubble_repl_render_tools.go`

- [ ] **Step 1: Inspect current local changes before editing the test file**

Run:

```bash
git -C /home/anonymouse/autobytaste-lab/taste-code status --short
git -C /home/anonymouse/autobytaste-lab/taste-code diff -- /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go | sed -n '1,220p'
```

Expected: the diff shows the existing theme test near the end of `bubble_repl_test.go`. Keep it.

- [ ] **Step 2: Add compact loop display tests**

Open `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go`. Insert these tests after `TestBubbleREPLCollapsedToolSectionShowsSummaryPreviewAndDiffStats` so all section-rendering tests stay together:

```go
func TestBubbleREPLCompactToolSectionRendersOnePlainEnglishLine(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello"}`, ToolLoopID: 1},
		{Role: "tool", ToolName: "grep_search", ToolUseID: "grep-1", ToolInput: `{"pattern":"TODO","path":"go/internal"}`, Content: `{"numMatches":2,"numFiles":1}`, ToolLoopID: 1},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"exitCode":0,"stdout":"ok ./go/internal/tui\n"}`, ToolLoopID: 1},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, false, 0), "\n"))
	for _, want := range []string{
		"Done: Running checks",
		"3 steps",
		"press ctrl+o for details",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact tool section should contain %q:\n%s", want, view)
		}
	}
	for _, hidden := range []string{
		"read_file", "grep_search", "bash", "README.md", "TODO", "go test", "exitCode", "stdout", "{", "}", "◇", "◆ read", "◆ search", "◆ bash", "Tools done", "3 tools",
	} {
		if strings.Contains(view, hidden) {
			t.Fatalf("compact tool section leaked %q:\n%s", hidden, view)
		}
	}
	if count := strings.Count(view, "press ctrl+o for details"); count != 1 {
		t.Fatalf("compact tool section should render one details hint, got %d:\n%s", count, view)
	}
}

func TestBubbleREPLExpandedToolSectionPreservesRawTechnicalDetails(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello"}`, ToolLoopID: 1},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"exitCode":0,"stdout":"ok ./go/internal/tui\n"}`, ToolLoopID: 1},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 140, true, 0), "\n"))
	for _, want := range []string{
		"read README.md",
		"bash",
		"go test ./go/internal/tui",
		"ok ./go/internal/tui",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("expanded tool section should preserve technical detail %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "press ctrl+o for details") {
		t.Fatalf("expanded tool section should not ask for ctrl+o details:\n%s", view)
	}
}

func TestBubbleREPLCompactToolSectionShowsSafeErrorReason(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "grep_search", ToolUseID: "grep-1", ToolInput: `{"pattern":"renderTool"}`, Content: `{"numMatches":1}`, ToolLoopID: 1},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./...","token":"secret"}`, Content: `{"exitCode":1,"stderr":"missing package github.com/example/demo\nsecond line\n"}`, IsError: true, ToolLoopID: 1},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, false, 0), "\n"))
	for _, want := range []string{
		"Problem: Running checks failed",
		"2 steps",
		"missing package github.com/example/demo",
		"press ctrl+o for details",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact error line should contain %q:\n%s", want, view)
		}
	}
	for _, hidden := range []string{"go test", "token", "secret", "exitCode", "stderr", "second line", "{", "}", "bash"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("compact error line leaked %q:\n%s", hidden, view)
		}
	}
}

func TestBubbleREPLCompactToolSectionUsesGenericFallbackForUnknownMalformedTool(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "custom_plugin", ToolUseID: "custom-1", ToolInput: `{not-json`, Content: `{"token":"secret","message":"raw internal output"}`, ToolLoopID: 1},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, false, 0), "\n"))
	for _, want := range []string{
		"Done: Working",
		"1 step",
		"press ctrl+o for details",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact unknown tool line should contain %q:\n%s", want, view)
		}
	}
	for _, hidden := range []string{"custom_plugin", "not-json", "token", "secret", "raw internal output", "{"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("compact unknown tool line leaked %q:\n%s", hidden, view)
		}
	}
}
```

- [ ] **Step 3: Add history grouping and running update tests**

In the same file, immediately after the tests from Step 2, add:

```go
func TestBubbleREPLCompactHistorySeparatesToolGroupsByAssistantText(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 80
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "I will inspect first."},
		{Role: "tool", ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"content":"hello"}`, ToolLoopID: 1},
		{Role: "assistant", Content: "Now I will check it."},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"exitCode":0}`, ToolLoopID: 2},
	}

	view := stripANSI(model.historyView())
	for _, want := range []string{"Done: Reading files", "Done: Running checks"} {
		if !strings.Contains(view, want) {
			t.Fatalf("history should contain separate compact group %q:\n%s", want, view)
		}
	}
	if count := strings.Count(view, "press ctrl+o for details"); count != 2 {
		t.Fatalf("history should show two compact group hints, got %d:\n%s", count, view)
	}
}

func TestBubbleREPLCompactRunningToolLoopUpdatesSingleLine(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 80

	next, _ := model.Update(bubbleStreamDeltaMsg{Text: "I will inspect."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{ToolUseID: "read-1", Name: "read_file", Input: `{"path":"README.md"}`, Running: true}})
	model = next.(bubbleREPLModel)
	view := stripANSI(model.historyView())
	if !strings.Contains(view, "Working: Reading files") || !strings.Contains(view, "1 step") {
		t.Fatalf("first running tool should render one compact line:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{ToolUseID: "bash-1", Name: "bash", Input: `{"command":"go test ./go/internal/tui"}`, Running: true}})
	model = next.(bubbleREPLModel)
	view = stripANSI(model.historyView())
	for _, want := range []string{"Working: Running checks", "2 steps", "press ctrl+o for details"} {
		if !strings.Contains(view, want) {
			t.Fatalf("updated running loop should contain %q:\n%s", want, view)
		}
	}
	if count := strings.Count(view, "press ctrl+o for details"); count != 1 {
		t.Fatalf("running loop should still render one compact line, got %d:\n%s", count, view)
	}
	for _, hidden := range []string{"README.md", "go test", "◆ read", "◆ bash", "◇"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("running compact line leaked %q:\n%s", hidden, view)
		}
	}
}
```

- [ ] **Step 4: Run the new tests and verify they fail for the current behavior**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -run 'TestBubbleREPL(CompactToolSectionRendersOnePlainEnglishLine|ExpandedToolSectionPreservesRawTechnicalDetails|CompactToolSectionShowsSafeErrorReason|CompactToolSectionUsesGenericFallbackForUnknownMalformedTool|CompactHistorySeparatesToolGroupsByAssistantText|CompactRunningToolLoopUpdatesSingleLine)' -count=1
```

Expected: the compact tests fail because the current renderer uses `Tools done`, `tools`, and compact preview rows with tool/path/command details. The expanded test may already pass; keep it as regression coverage.

- [ ] **Step 5: Do not commit yet**

Keep the failing tests in the working tree for Task 2.

---

### Task 2: Add compact loop summarizer helpers

**Files:**
- Modify: `go/internal/tui/bubble_repl_render_tools.go`
- Modify: `go/internal/tui/tool_display_test.go`
- Test: `go/internal/tui/tool_display_test.go`

- [ ] **Step 1: Add focused helper tests**

Open `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display_test.go` and append these tests after `TestFormatLiveToolActionUnknownTool`:

```go
func TestCompactToolLoopActivityPhrase(t *testing.T) {
	tests := []struct {
		name    string
		entries []bubbleEntry
		want    string
	}{
		{"running read", []bubbleEntry{{ToolName: "read_file", Running: true}}, "Reading files"},
		{"done search", []bubbleEntry{{ToolName: "read_file"}, {ToolName: "grep_search"}}, "Searching project"},
		{"done edit", []bubbleEntry{{ToolName: "write_file"}}, "Editing files"},
		{"running bash", []bubbleEntry{{ToolName: "read_file"}, {ToolName: "bash", Running: true}}, "Running checks"},
		{"failed bash", []bubbleEntry{{ToolName: "grep_search"}, {ToolName: "bash", IsError: true}}, "Running checks"},
		{"task list", []bubbleEntry{{ToolName: "todo_write"}}, "Updating task list"},
		{"agent", []bubbleEntry{{ToolName: "team_create"}}, "Coordinating agents"},
		{"workflow", []bubbleEntry{{ToolName: "AutoByTaste"}}, "Running workflow"},
		{"unknown", []bubbleEntry{{ToolName: "custom_plugin"}}, "Working"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildToolLoopAggregateSummary(tt.entries)
			if got.Phase != tt.want {
				t.Fatalf("Phase = %q, want %q", got.Phase, tt.want)
			}
		})
	}
}

func TestCompactToolLoopErrorReasonIsShortAndSafe(t *testing.T) {
	entry := bubbleEntry{
		ToolName: "bash",
		Content:  `{"exitCode":1,"stderr":"missing package github.com/example/demo\nsecond line includes token secret\n"}`,
		IsError: true,
	}
	got := compactToolErrorReason(entry)
	if got != "missing package github.com/example/demo" {
		t.Fatalf("reason = %q, want first safe stderr line", got)
	}
	for _, hidden := range []string{"exitCode", "stderr", "token", "secret", "second line", "{", "}"} {
		if strings.Contains(got, hidden) {
			t.Fatalf("reason leaked %q: %q", hidden, got)
		}
	}
}

func TestCompactToolLoopErrorReasonRejectsUnsafeContent(t *testing.T) {
	for _, entry := range []bubbleEntry{
		{ToolName: "bash", Content: `{"stderr":"token=secret-value"}`, IsError: true},
		{ToolName: "custom_plugin", Content: `{not-json`, IsError: true},
		{ToolName: "bash", Content: strings.Repeat("x", 300), IsError: true},
	} {
		if got := compactToolErrorReason(entry); got != "" {
			t.Fatalf("unsafe reason should be empty for %#v, got %q", entry, got)
		}
	}
}
```

- [ ] **Step 2: Run helper tests and verify they fail before implementation**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -run 'TestCompactToolLoop(ActivityPhrase|ErrorReason)' -count=1
```

Expected: FAIL because `compactToolErrorReason` does not exist and `buildToolLoopAggregateSummary` still uses `Tools`.

- [ ] **Step 3: Extend the aggregate summary type**

In `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_render_tools.go`, replace the current `toolLoopAggregateSummary` struct with:

```go
type toolLoopAggregateSummary struct {
	Total       int
	Running     int
	Failed      int
	Completed   int
	Status      string
	Phase       string
	Detail      string
	DetailEntry *bubbleEntry
	ErrorReason string
}
```

- [ ] **Step 4: Replace aggregate phase/detail helpers with compact-safe helpers**

In the same file, replace `aggregateToolPhase`, `aggregateToolDetail`, and `aggregateToolEntryLabel` with this code:

```go
// aggregateToolPhase returns the compact, non-technical activity phrase for a tool loop.
func aggregateToolPhase(entry bubbleEntry, status string) string {
	switch compactToolCategory(entry.ToolName) {
	case "read":
		return "Reading files"
	case "edit":
		return "Editing files"
	case "search":
		return "Searching project"
	case "check":
		return "Running checks"
	case "task":
		return "Updating task list"
	case "agent":
		return "Coordinating agents"
	case "workflow":
		return "Running workflow"
	default:
		return "Working"
	}
}

func compactToolCategory(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "read_mcp_resource", "list_mcp_resources":
		return "read"
	case "write_file", "create_file", "write", "edit_file", "notebook_edit", "edit":
		return "edit"
	case "rg", "grep_search", "grep", "glob_search", "glob", "web_search", "tool_search", "search":
		return "search"
	case "bash", "run_shell_command", "shell", "powershell":
		return "check"
	case "todo_write", "todowrite", "todo":
		return "task"
	case "team_create", "team_get", "team_list", "team_status", "team_orchestrate", "team_cleanup", "team_delete", "agent", "task_create", "autonomous":
		return "agent"
	case "AutoByTaste", "gsd":
		return "workflow"
	default:
		return ""
	}
}

// aggregateToolDetail returns only compact-safe error detail. Normal compact rows intentionally
// avoid paths, commands, tool names, and result previews.
func aggregateToolDetail(entries []bubbleEntry, summary toolLoopAggregateSummary) string {
	if summary.Status != "error" || summary.DetailEntry == nil {
		return ""
	}
	return compactToolErrorReason(*summary.DetailEntry)
}

func compactToolErrorReason(entry bubbleEntry) string {
	if !entry.IsError {
		return ""
	}
	candidates := compactToolErrorReasonCandidates(entry.Content)
	for _, candidate := range candidates {
		candidate = sanitizeCompactToolReason(candidate)
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

func compactToolErrorReasonCandidates(content string) []string {
	content = strings.TrimSpace(content)
	if content == "" || len(content) > 4096 {
		return nil
	}
	if parsed, ok := parseJSONMap(content); ok {
		var candidates []string
		for _, key := range []string{"error", "message", "stderr", "stdout", "output"} {
			if isSecretLikeKey(key) {
				continue
			}
			if value, ok := parsed[key].(string); ok {
				candidates = append(candidates, value)
			}
		}
		return candidates
	}
	return []string{content}
}

func sanitizeCompactToolReason(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	line := strings.TrimSpace(strings.Split(value, "\n")[0])
	line = compactWhitespace(stripANSIForToolPreview(line))
	if line == "" || len(line) > 160 {
		return ""
	}
	lower := strings.ToLower(line)
	for _, forbidden := range []string{"token", "password", "secret", "credential", "api_key", "apikey", "auth"} {
		if strings.Contains(lower, forbidden) {
			return ""
		}
	}
	if strings.Contains(line, "{") || strings.Contains(line, "}") {
		return ""
	}
	return shortenLiveToolMiddle(line, 96)
}
```

- [ ] **Step 5: Store the safe error reason on the summary**

In `buildToolLoopAggregateSummary`, replace:

```go
	if detail := aggregateToolDetail(entries, summary); detail != "" {
		summary.Detail = detail
	}
```

with:

```go
	if detail := aggregateToolDetail(entries, summary); detail != "" {
		summary.Detail = detail
		summary.ErrorReason = detail
	}
```

- [ ] **Step 6: Run helper tests**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -run 'TestCompactToolLoop(ActivityPhrase|ErrorReason)' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit helper tests and summarizer helpers**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code
git add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_render_tools.go /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display_test.go
git commit -m "feat: add compact tool loop summarizer"
```

Expected: commit succeeds without staging unrelated theme changes.

---

### Task 3: Render compact mode as one plain-English line

**Files:**
- Modify: `go/internal/tui/bubble_repl_render_tools.go`
- Modify: `go/internal/tui/bubble_repl_test.go`
- Test: `go/internal/tui/bubble_repl_test.go`

- [ ] **Step 1: Change collapsed section rendering to one row**

In `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_render_tools.go`, replace `renderToolSectionWithFrame` with:

```go
// renderToolSectionWithFrame implements the render tool section with frame operation.
func renderToolSectionWithFrame(entries []bubbleEntry, width int, showOutput bool, frame int) []string {
	if len(entries) == 0 {
		return nil
	}
	innerWidth := max(20, width-2)
	lines := []string{renderToolLoopAggregateRow(entries, innerWidth, frame)}
	if !showOutput {
		lines = append(lines, "")
		return lines
	}
	groups := groupToolEntries(entries)
	for idx, group := range groups {
		block := trimTrailingBlankLines(renderToolGroupWithFrame(group, innerWidth, true, frame, idx+1, len(groups)))
		for _, line := range block {
			lines = append(lines, "  "+line)
		}
	}
	lines = append(lines, "")
	return lines
}
```

- [ ] **Step 2: Replace aggregate row renderer with compact line format**

In the same file, replace `renderToolLoopAggregateRow` and `toolCountLabel` with:

```go
// renderToolLoopAggregateRow implements the render tool loop aggregate row operation.
func renderToolLoopAggregateRow(entries []bubbleEntry, width int, frame int) string {
	summary := buildToolLoopAggregateSummary(entries)
	statusLabel := compactToolStatusLabel(summary.Status)
	activity := defaultString(summary.Phase, "Working")
	line := fmt.Sprintf("%s: %s", statusLabel, activity)
	if summary.Status == "error" {
		line = fmt.Sprintf("%s: %s failed", statusLabel, activity)
	}
	line += " · " + stepCountLabel(summary.Total)
	if summary.Status == "error" && strings.TrimSpace(summary.ErrorReason) != "" {
		line += " · " + strings.TrimSpace(summary.ErrorReason)
	}
	line += " · press ctrl+o for details"
	if summary.Status == "running" {
		return fitLine(runningToolCallRevealText(line, frame), max(1, width))
	}
	if summary.Status == "error" {
		return fitLine(toolErrorHeaderStyle.Render(line), max(1, width))
	}
	return fitLine(toolDoneHeaderStyle.Render(line), max(1, width))
}

func compactToolStatusLabel(status string) string {
	switch status {
	case "running":
		return "Working"
	case "error":
		return "Problem"
	default:
		return "Done"
	}
}

func stepCountLabel(count int) string {
	if count == 1 {
		return "1 step"
	}
	return fmt.Sprintf("%d steps", count)
}

// toolCountLabel implements the tool count label operation.
func toolCountLabel(count int) string {
	if count == 1 {
		return "1 tool"
	}
	return fmt.Sprintf("%d tools", count)
}
```

Keep `toolCountLabel` because other helpers may still reference it.

- [ ] **Step 3: Update the old collapsed preview test to the new compact contract**

In `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go`, replace the entire `TestBubbleREPLCollapsedToolSectionShowsSummaryPreviewAndDiffStats` function with:

```go
// TestBubbleREPLCollapsedToolSectionShowsOnePlainEnglishActivityLine verifies compact mode is
// suitable for non-technical users and leaves technical details behind ctrl+o.
func TestBubbleREPLCollapsedToolSectionShowsOnePlainEnglishActivityLine(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "grep_search", ToolInput: `{"pattern":"renderTool"}`, Content: `{"numMatches":4,"numFiles":2,"numLines":4}`},
		{Role: "tool", ToolName: "write_file", ToolInput: `{"path":"docs/tool-ui.md","content":"one\ntwo\n"}`, Content: `{"path":"docs/tool-ui.md","message":"wrote file"}`},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, false, 0), "\n"))
	for _, want := range []string{"Done: Editing files", "2 steps", "press ctrl+o for details"} {
		if !strings.Contains(view, want) {
			t.Fatalf("collapsed tool section should include %q:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{"Tools done", "2 tools", "search", "renderTool", "4 matches", "write", "tool-ui.md", "docs/tool-ui.md", "Code changes", "+  one", "+  two", "◇", "◆ write"} {
		if strings.Contains(view, unwanted) {
			t.Fatalf("collapsed tool section leaked technical detail %q:\n%s", unwanted, view)
		}
	}
}
```

- [ ] **Step 4: Update write/edit section test expectations**

In the same file, replace `TestBubbleREPLWriteAndEditToolsDefaultToExpandedDisplay` with:

```go
func TestBubbleREPLWriteAndEditToolsStayCompactUntilExpanded(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "write_file", ToolInput: `{"path":"docs/guide.md","content":"alpha\nbeta"}`, Content: `{"path":"docs/guide.md"}`},
		{Role: "tool", ToolName: "edit_file", ToolInput: `{"path":"go/internal/tui/example.go","old_string":"old","new_string":"new"}`, Content: `{"filePath":"go/internal/tui/example.go","structuredPatch":[{"oldStart":1,"oldLines":1,"newStart":1,"newLines":1,"lines":["-old","+new"]}]}`},
	}

	collapsed := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, false, 0), "\n"))
	for _, want := range []string{"Done: Editing files", "2 steps", "press ctrl+o for details"} {
		if !strings.Contains(collapsed, want) {
			t.Fatalf("collapsed section should include %q:\n%s", want, collapsed)
		}
	}
	for _, hidden := range []string{"docs/guide.md", "example.go", "Code changes", "+  alpha", "-    1 | old", "+    1 | new"} {
		if strings.Contains(collapsed, hidden) {
			t.Fatalf("collapsed section leaked expanded detail %q:\n%s", hidden, collapsed)
		}
	}

	expanded := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, true, 0), "\n"))
	for _, want := range []string{"docs/guide.md  wrote 2 lines", "Code changes", "+  alpha", "+  beta", "go/internal/tui/example.go  updated with 1 hunks", "-    1 | old", "+    1 | new"} {
		if !strings.Contains(expanded, want) {
			t.Fatalf("expanded section should contain %q:\n%s", want, expanded)
		}
	}
}
```

- [ ] **Step 5: Run the renderer tests from Tasks 1 and 3**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -run 'TestBubbleREPL(CompactToolSectionRendersOnePlainEnglishLine|ExpandedToolSectionPreservesRawTechnicalDetails|CompactToolSectionShowsSafeErrorReason|CompactToolSectionUsesGenericFallbackForUnknownMalformedTool|CompactHistorySeparatesToolGroupsByAssistantText|CompactRunningToolLoopUpdatesSingleLine|CollapsedToolSectionShowsOnePlainEnglishActivityLine|WriteAndEditToolsStayCompactUntilExpanded)' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit compact renderer behavior**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code
git add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_render_tools.go /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go
git commit -m "feat: render compact tool loops as plain activity"
```

Expected: commit succeeds. If unrelated existing changes in `bubble_repl_test.go` are present, use `git diff --staged` before committing to confirm only intentional hunks are staged.

---

### Task 4: Preserve expanded mode and copy behavior with regression tests

**Files:**
- Modify: `go/internal/tui/bubble_repl_test.go`
- Test: `go/internal/tui/bubble_repl_test.go`

- [ ] **Step 1: Add a ctrl+o integration-style regression test**

Open `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go` and add this test near other key handling or tool rendering tests:

```go
func TestBubbleREPLCtrlOTogglesFromCompactToExpandedToolDetails(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 140
	model.height = 80
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "I will check it."},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"exitCode":0,"stdout":"ok ./go/internal/tui\n"}`, ToolLoopID: 1},
	}

	compact := stripANSI(model.historyView())
	if !strings.Contains(compact, "Done: Running checks") || !strings.Contains(compact, "press ctrl+o for details") {
		t.Fatalf("initial view should be compact:\n%s", compact)
	}
	if strings.Contains(compact, "go test ./go/internal/tui") || strings.Contains(compact, "ok ./go/internal/tui") {
		t.Fatalf("initial compact view leaked raw details:\n%s", compact)
	}

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	expanded := stripANSI(model.historyView())
	for _, want := range []string{"Done: Running checks", "bash", "go test ./go/internal/tui", "ok ./go/internal/tui"} {
		if !strings.Contains(expanded, want) {
			t.Fatalf("expanded view should contain %q:\n%s", want, expanded)
		}
	}
}
```

- [ ] **Step 2: Add latest-copyable-text regression coverage**

In the same file, near existing `latestCopyableText` tests, add:

```go
func TestBubbleREPLLatestCopyableTextStillHidesCompactToolOutputByDefault(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "final answer"},
		{Role: "tool", ToolName: "bash", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"stdout":"raw tool output"}`},
	}

	if got := model.latestCopyableText(); got != "final answer" {
		t.Fatalf("compact copyable text should ignore hidden tool output, got %q", got)
	}
	model.showToolOutput = true
	if got := model.latestCopyableText(); !strings.Contains(got, "raw tool output") {
		t.Fatalf("expanded copyable text should include raw tool output, got %q", got)
	}
}
```

- [ ] **Step 3: Run the regression tests**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -run 'TestBubbleREPL(CtrlOTogglesFromCompactToExpandedToolDetails|LatestCopyableTextStillHidesCompactToolOutputByDefault)' -count=1
```

Expected: PASS.

- [ ] **Step 4: Run the full TUI package tests**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit expanded-mode regression coverage**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code
git add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go
git commit -m "test: cover expanded tool detail toggle"
```

Expected: commit succeeds without staging unrelated non-test files.

---

### Task 5: Final verification and documentation check

**Files:**
- Read: `docs/AutoByTaste/specs/2026-06-07-tui-tool-call-display-design.md`
- Verify: `go/internal/tui/bubble_repl_render_tools.go`
- Verify: `go/internal/tui/bubble_repl_test.go`
- Verify: `go/internal/tui/tool_display_test.go`

- [ ] **Step 1: Run all targeted tests**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -run 'TestCompactToolLoop|TestBubbleREPL(Compact|Expanded|CtrlO|CollapsedToolSectionShowsOnePlainEnglishActivityLine|WriteAndEditToolsStayCompactUntilExpanded|LatestCopyableTextStillHidesCompactToolOutputByDefault)' -count=1
```

Expected: PASS.

- [ ] **Step 2: Run full TUI tests**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go
go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 3: Run a placeholder and raw-leak scan on compact tests**

Run:

```bash
rg -n 'TBD|TODO|FIXME|placeholder|implement later|fill in details' /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui /home/anonymouse/autobytaste-lab/taste-code/docs/AutoByTaste/plans/2026-06-07-tui-tool-call-display-modes.md
```

Expected: no matches in the new implementation or plan, except existing unrelated repository text if present. If the scan reports an existing unrelated match, inspect it and do not change it as part of this plan.

- [ ] **Step 4: Review staged and unstaged changes**

Run:

```bash
git -C /home/anonymouse/autobytaste-lab/taste-code status --short
git -C /home/anonymouse/autobytaste-lab/taste-code diff --stat
```

Expected: only intentional committed changes remain, plus any pre-existing unrelated theme changes if they were not committed by this plan.

- [ ] **Step 5: Commit final verification note only if files changed**

If Step 3 or Step 4 required a small correction, commit it:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code
git add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_render_tools.go /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display_test.go
git commit -m "chore: verify compact tool display"
```

Expected: commit only if there are actual final corrections. If there are no changes, skip the commit.
