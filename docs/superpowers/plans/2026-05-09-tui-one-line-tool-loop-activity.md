# TUI One-Line Tool Loop Activity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the Go terminal TUI render one aggregate activity row per assistant tool loop by default, while preserving detailed per-tool rows behind `ctrl+o`.

**Architecture:** Keep the existing `bubbleEntry` history model and `ToolLoopID` tracking unchanged. Add renderer-side aggregate summary helpers in `go/internal/tui/bubble_repl.go`, then update `renderToolSectionWithFrame` so collapsed mode renders one row per contiguous tool loop and expanded mode renders the aggregate row plus existing detail rows.

**Tech Stack:** Go, Bubble Tea/Lip Gloss TUI rendering, existing `go/internal/tui` test suite.

---

## File Structure

Modify:

- `go/internal/tui/bubble_repl.go`
  - Add a renderer-only `toolLoopAggregateSummary` type and helper functions near the existing tool-section rendering code.
  - Update `renderToolSectionWithFrame` to render one aggregate row in collapsed mode.
  - Keep `renderToolBlockRowWithFrame`, `renderExploringToolGroupWithFrame`, and existing tool output formatters intact for expanded details.

- `go/internal/tui/bubble_repl_test.go`
  - Add failing tests for one-row collapsed tool loops, expanded details, running summary updates, failure state, and assistant-separated loops.
  - Update existing tests that assert old exploration-only wording if needed.

Do not modify runtime tool execution, session persistence, provider streaming, Flutter UI, or API payloads.

---

### Task 1: Add failing tests for collapsed aggregate tool loop rows

**Files:**
- Modify: `go/internal/tui/bubble_repl_test.go`
- Modify later: `go/internal/tui/bubble_repl.go`

- [ ] **Step 1: Add tests after `TestBubbleREPLGroupsConsecutiveToolCallsIntoSection`**

Open `/Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go` and insert this block immediately after `TestBubbleREPLGroupsConsecutiveToolCallsIntoSection`:

```go
func TestBubbleREPLCollapsedToolLoopRendersSingleAggregateRow(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 80
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "I will inspect and test."},
		{Role: "tool", ToolLoopID: 1, ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello","numLines":1}`},
		{Role: "tool", ToolLoopID: 1, ToolName: "grep_search", ToolUseID: "grep-1", ToolInput: `{"pattern":"TODO"}`, Content: `{"numMatches":2,"numFiles":1}`},
		{Role: "tool", ToolLoopID: 1, ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./..."}`, Content: `{"exitCode":0,"stdout":"ok ./pkg\n","stderr":"","durationMs":1000}`},
		{Role: "assistant", Content: "Done."},
	}

	view := stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Tools done") || !strings.Contains(view, "3 tools") {
		t.Fatalf("collapsed view should show one aggregate tools row:\n%s", view)
	}
	if strings.Contains(view, "\n  ◆ read") || strings.Contains(view, "\n  ◆ grep") || strings.Contains(view, "\n  ◆ bash") {
		t.Fatalf("collapsed view should not show individual tool rows:\n%s", view)
	}
	if strings.Contains(view, "{") || strings.Contains(view, "\"exitCode\"") {
		t.Fatalf("collapsed aggregate row should not expose raw JSON:\n%s", view)
	}
	if count := strings.Count(view, "◆ Tools"); count != 1 {
		t.Fatalf("collapsed view should contain exactly one aggregate tool row, got %d:\n%s", count, view)
	}
}

func TestBubbleREPLExpandedToolLoopKeepsAggregateAndDetails(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 80
	model.showToolOutput = true
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "I will inspect and test."},
		{Role: "tool", ToolLoopID: 1, ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello","numLines":1}`},
		{Role: "tool", ToolLoopID: 1, ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./..."}`, Content: `{"exitCode":0,"stdout":"ok ./pkg\n","stderr":"","durationMs":1000}`},
		{Role: "assistant", Content: "Done."},
	}

	view := stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Tools done") || !strings.Contains(view, "2 tools") {
		t.Fatalf("expanded view should keep aggregate tools row:\n%s", view)
	}
	if !strings.Contains(view, "◆ read README.md") || !strings.Contains(view, "◆ bash") || !strings.Contains(view, "$ go test ./...") {
		t.Fatalf("expanded view should include individual tool details:\n%s", view)
	}
}

func TestBubbleREPLRunningAggregateToolLoopUpdatesDetail(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 80

	next, _ := model.Update(bubbleStreamDeltaMsg{Text: "I will run checks."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "read-1",
		Name:      "read_file",
		Input:     `{"path":"README.md"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)
	view := stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Tools running") || !strings.Contains(view, "1 tool") || !strings.Contains(view, "read README.md") {
		t.Fatalf("first running tool should render one aggregate row:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "bash-1",
		Name:      "bash",
		Input:     `{"command":"go test ./..."}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)
	view = stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Tools running") || !strings.Contains(view, "2 tools") || !strings.Contains(view, "Executing $ go test ./...") {
		t.Fatalf("second running tool should update aggregate detail:\n%s", view)
	}
	if strings.Contains(view, "\n  ◆ read") || strings.Contains(view, "\n  ◆ Executing") {
		t.Fatalf("running collapsed loop should not add individual rows:\n%s", view)
	}
}

func TestBubbleREPLAggregateToolLoopShowsFailureState(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 80
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "I will run tests."},
		{Role: "tool", ToolLoopID: 1, ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello","numLines":1}`},
		{Role: "tool", ToolLoopID: 1, ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./..."}`, Content: `{"exitCode":1,"stderr":"failed\n"}`, IsError: true},
	}

	view := stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Tools error") || !strings.Contains(view, "2 tools") || !strings.Contains(view, "1 failed") {
		t.Fatalf("failed loop should render aggregate error state:\n%s", view)
	}
	if strings.Contains(view, "\n  ◆ read") || strings.Contains(view, "\n  ◆ bash") {
		t.Fatalf("failed collapsed loop should not render individual rows:\n%s", view)
	}
}
```

- [ ] **Step 2: Run the new tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui -run 'TestBubbleREPL(CollapsedToolLoopRendersSingleAggregateRow|ExpandedToolLoopKeepsAggregateAndDetails|RunningAggregateToolLoopUpdatesDetail|AggregateToolLoopShowsFailureState)' -count=1
```

Expected: FAIL. The current renderer shows `◆ Exploring`, `◆ bash`, or multiple individual rows instead of `◆ Tools ...` aggregate rows.

- [ ] **Step 3: Do not commit yet**

Keep the failing tests in the working tree. They will be committed with the implementation in the next task.

---

### Task 2: Add aggregate summary helpers and collapsed renderer

**Files:**
- Modify: `go/internal/tui/bubble_repl.go`
- Test: `go/internal/tui/bubble_repl_test.go`

- [ ] **Step 1: Add the aggregate summary type and builder**

In `/Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go`, locate `type toolEntryGroup struct` near `renderToolSectionWithFrame`. Insert the following code immediately before `func renderToolSectionWithFrame`:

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
}

func buildToolLoopAggregateSummary(entries []bubbleEntry) toolLoopAggregateSummary {
	summary := toolLoopAggregateSummary{Total: len(entries), Status: "done", Phase: "Tools"}
	if len(entries) == 0 {
		return summary
	}
	var latestRunning *bubbleEntry
	var latestFailed *bubbleEntry
	var latestAny *bubbleEntry
	for i := range entries {
		entry := entries[i]
		latestAny = &entries[i]
		if entry.Running {
			summary.Running++
			latestRunning = &entries[i]
			continue
		}
		if entry.IsError {
			summary.Failed++
			latestFailed = &entries[i]
			continue
		}
		summary.Completed++
	}
	if summary.Running > 0 {
		summary.Status = "running"
		summary.DetailEntry = latestRunning
	} else if summary.Failed > 0 {
		summary.Status = "error"
		summary.DetailEntry = latestFailed
	} else {
		summary.Status = "done"
		summary.DetailEntry = latestAny
	}
	if summary.DetailEntry != nil {
		summary.Phase = aggregateToolPhase(*summary.DetailEntry, summary.Status)
	}
	if detail := aggregateToolDetail(entries, summary); detail != "" {
		summary.Detail = detail
	}
	return summary
}

func aggregateToolPhase(entry bubbleEntry, status string) string {
	if status == "running" && isBashToolName(entry.ToolName) {
		return "Executing"
	}
	return "Tools"
}

func aggregateToolDetail(entries []bubbleEntry, summary toolLoopAggregateSummary) string {
	if summary.DetailEntry != nil {
		if detail := aggregateToolEntryLabel(*summary.DetailEntry); detail != "" {
			if summary.Status == "running" && isBashToolName(summary.DetailEntry.ToolName) {
				return detail
			}
			if summary.Status == "error" {
				return detail
			}
		}
	}
	labels := make([]string, 0, min(3, len(entries)))
	for _, entry := range entries {
		label := aggregateToolEntryLabel(entry)
		if label == "" {
			continue
		}
		labels = append(labels, label)
		if len(labels) == 3 {
			break
		}
	}
	if len(labels) == 0 {
		return ""
	}
	detail := strings.Join(labels, ", ")
	if extra := len(entries) - len(labels); extra > 0 {
		detail += fmt.Sprintf(", +%d", extra)
	}
	return shortenMiddle(detail, 72)
}

func aggregateToolEntryLabel(entry bubbleEntry) string {
	name := displayToolName(entry.ToolName)
	if entry.Running && isBashToolName(entry.ToolName) {
		if detail := toolHeaderDetail(entry.ToolName, entry); detail != "" {
			return "Executing " + detail
		}
		return "Executing"
	}
	if detail := toolHeaderDetail(entry.ToolName, entry); detail != "" {
		return strings.TrimSpace(name + " " + detail)
	}
	return name
}

func renderToolLoopAggregateRow(entries []bubbleEntry, width int, frame int) string {
	summary := buildToolLoopAggregateSummary(entries)
	glyph := "◆"
	glyphStyle := toolDoneHeaderStyle
	nameStyle := toolDoneHeaderStyle
	metaStyle := toolDoneMetaStyle
	detailStyle := toolDoneDetailStyle
	label := defaultString(summary.Phase, "Tools")
	status := " " + summary.Status
	if summary.Status == "running" {
		glyphStyle = toolHeaderStyle
		nameStyle = toolHeaderStyle
		metaStyle = mutedStyle
		detailStyle = toolHeaderDetailStyle
		label = animatedToolName(label, frame, true)
	} else if summary.Status == "error" {
		glyphStyle = toolErrorHeaderStyle
		nameStyle = toolErrorHeaderStyle
		metaStyle = toolErrorHeaderStyle
		detailStyle = toolErrorHeaderStyle
	}
	parts := []string{toolCountLabel(summary.Total)}
	if summary.Running > 0 {
		parts = append(parts, fmt.Sprintf("%d running", summary.Running))
	}
	if summary.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", summary.Failed))
	}
	line := glyphStyle.Render(glyph) + " " + nameStyle.Render(label) + metaStyle.Render(status)
	if len(parts) > 0 {
		line += metaStyle.Render("  ·  " + strings.Join(parts, "  ·  "))
	}
	if summary.Detail != "" {
		line += detailStyle.Render("  ·  " + summary.Detail)
	}
	return fitLine(line, max(1, width))
}

func toolCountLabel(count int) string {
	if count == 1 {
		return "1 tool"
	}
	return fmt.Sprintf("%d tools", count)
}
```

- [ ] **Step 2: Update `renderToolSectionWithFrame` to use the aggregate row**

Replace the existing `renderToolSectionWithFrame` function with this version:

```go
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
		block := trimTrailingBlankLines(renderToolGroupWithFrame(group, innerWidth, showOutput, frame, idx+1, len(groups)))
		for _, line := range block {
			lines = append(lines, "  "+line)
		}
	}
	lines = append(lines, "")
	return lines
}
```

This intentionally stops calling `renderToolSectionHeader` in collapsed and expanded modes. The aggregate row becomes the single section header.

- [ ] **Step 3: Run gofmt**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go
```

Expected: no output.

- [ ] **Step 4: Run the new tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui -run 'TestBubbleREPL(CollapsedToolLoopRendersSingleAggregateRow|ExpandedToolLoopKeepsAggregateAndDetails|RunningAggregateToolLoopUpdatesDetail|AggregateToolLoopShowsFailureState)' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit the tests and implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go
git commit -m "feat: collapse tui tool loops to aggregate rows"
```

Expected: commit succeeds.

---

### Task 3: Update existing TUI tests for the new aggregate wording

**Files:**
- Modify: `go/internal/tui/bubble_repl_test.go`
- Test: `go/internal/tui/bubble_repl.go`

- [ ] **Step 1: Run the focused existing tests that mention old tool-loop wording**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui -run 'TestBubbleREPL(SeparatesToolLoopsBetweenAssistantMessages|GroupsConsecutiveToolCallsIntoSection|MarksParallelRunningTools|ShowsExploringPhaseWhenSearchToolRuns)' -count=1
```

Expected: some tests may fail because they expect `◆ Exploring running`, separate `◆ read` rows in collapsed mode, or old section header wording.

- [ ] **Step 2: Update `TestBubbleREPLSeparatesToolLoopsBetweenAssistantMessages` expectations**

In `/Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go`, edit the assertion block in `TestBubbleREPLSeparatesToolLoopsBetweenAssistantMessages` to this form:

```go
	view := stripANSI(model.historyView())
	firstAssistant := strings.Index(view, "● I will inspect files.")
	firstTools := strings.Index(view, "◆ Tools running  ·  2 tools")
	secondAssistant := strings.Index(view, "● Now I will inspect tests.")
	secondTools := strings.LastIndex(view, "◆ Tools running  ·  1 tool")
	if firstAssistant < 0 || firstTools < 0 || secondAssistant < 0 || secondTools < 0 || !(firstAssistant < firstTools && firstTools < secondAssistant && secondAssistant < secondTools) {
		t.Fatalf("tool loops should render as separate aggregate lines between assistant messages:\n%s", view)
	}
	if strings.Contains(view, "3 tools") {
		t.Fatalf("tool calls from separate assistant/tool loops must not be collapsed together:\n%s", view)
	}
```

- [ ] **Step 3: Update `TestBubbleREPLGroupsConsecutiveToolCallsIntoSection` expectations**

Replace the collapsed-mode expectation body in `TestBubbleREPLGroupsConsecutiveToolCallsIntoSection` with:

```go
	view := model.historyView()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Tools done") ||
		!strings.Contains(plain, "2 tools") ||
		!strings.Contains(plain, "read README.md") ||
		!strings.Contains(plain, "grep TODO") {
		t.Fatalf("read/search tools should render as one aggregate step:\n%s", view)
	}
	if strings.Contains(plain, "\n  ◆ read") || strings.Contains(plain, "\n  ◆ grep") {
		t.Fatalf("collapsed aggregate step should hide individual read/search rows:\n%s", view)
	}
	if strings.Contains(plain, "2 done") || strings.Contains(plain, "concurrent") || strings.Contains(plain, "parallel") {
		t.Fatalf("compact grouped tools should not show done/parallel words:\n%s", view)
	}
	if strings.Index(plain, "◆ Tools done") > strings.Index(plain, "● Done.") {
		t.Fatalf("tool section should preserve turn order:\n%s", view)
	}

	model.showToolOutput = true
	view = model.historyView()
	plain = stripANSI(view)
	if !strings.Contains(plain, "◆ Tools done") || !strings.Contains(plain, "◆ read README.md") || !strings.Contains(plain, "◆ grep TODO") {
		t.Fatalf("ctrl+o expanded view should show aggregate row and tool details:\n%s", view)
	}
```

- [ ] **Step 4: Update `TestBubbleREPLMarksParallelRunningTools` expectations**

Replace the first view assertion in `TestBubbleREPLMarksParallelRunningTools` with:

```go
	view := model.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Tools running") ||
		!strings.Contains(plain, "2 tools") ||
		!strings.Contains(plain, "tools 2") ||
		strings.Contains(plain, "parallel") {
		t.Fatalf("parallel running tools should be visible in aggregate body and footer:\n%s", view)
	}
```

Replace the second view assertion with:

```go
	view = model.View()
	plain = stripANSI(view)
	if !strings.Contains(plain, "◆ Tools running") || !strings.Contains(plain, "2 tools") || strings.Contains(plain, "parallel") {
		t.Fatalf("completed result should preserve aggregate row without parallel wording:\n%s", view)
	}
```

- [ ] **Step 5: Run gofmt**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go
```

Expected: no output.

- [ ] **Step 6: Re-run the focused existing tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui -run 'TestBubbleREPL(SeparatesToolLoopsBetweenAssistantMessages|GroupsConsecutiveToolCallsIntoSection|MarksParallelRunningTools|ShowsExploringPhaseWhenSearchToolRuns)' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit the test expectation updates**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go
git commit -m "test: update tui tool loop aggregate expectations"
```

Expected: commit succeeds. If no test changes were needed because Task 2 already satisfied the existing assertions, skip this commit.

---

### Task 4: Verify full TUI package and guard against regressions

**Files:**
- Test only: `go/internal/tui/...`

- [ ] **Step 1: Run the full TUI package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 2: Fix any failures using the aggregate-row model**

If a test fails because it expects old default-visible individual tool rows, update that test to assert the new default behavior and, where detail visibility matters, set `model.showToolOutput = true` before checking individual rows.

For example, replace collapsed individual-row assertions like:

```go
if !strings.Contains(view, "◆ bash") {
	t.Fatalf("missing bash row: %s", view)
}
```

with:

```go
plain := stripANSI(view)
if !strings.Contains(plain, "◆ Tools") || !strings.Contains(plain, "bash") {
	t.Fatalf("missing aggregate tools row: %s", view)
}
```

For tests that specifically verify detailed rendering, add:

```go
model.showToolOutput = true
```

before calling `model.historyView()` or `model.View()`.

- [ ] **Step 3: Run gofmt after any fixes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go
```

Expected: no output.

- [ ] **Step 4: Re-run full TUI package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit any regression-test fixes**

If Step 2 required changes, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go
git commit -m "test: cover tui aggregate tool loop regressions"
```

If no files changed, skip this commit.

---

### Task 5: Final repository verification

**Files:**
- Test only: Go packages affected by TUI changes

- [ ] **Step 1: Run the affected Go tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/tui ./cmd/tastecode -count=1
```

Expected: PASS.

- [ ] **Step 2: Inspect the final diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat HEAD~3..HEAD -- /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test.go
```

Expected: the diff only touches Go TUI rendering and Go TUI tests.

- [ ] **Step 3: Check working tree status**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
```

Expected: no uncommitted changes from this plan. Pre-existing unrelated changes may still appear; do not modify or commit them.

- [ ] **Step 4: Report completion**

Summarize:

```text
Implemented one-line aggregate tool loop activity in the Go TUI.
Verified with:
- go test ./internal/tui -count=1
- go test ./internal/tui ./cmd/tastecode -count=1
```
