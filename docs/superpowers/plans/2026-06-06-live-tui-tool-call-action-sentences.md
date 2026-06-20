# Live TUI Tool Call Action Sentences Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make live Bubble Tea TUI tool-call rows show safe plain-English action sentences for known built-in tools instead of raw JSON-like input summaries.

**Architecture:** Extend the existing `go/internal/tui/tool_display.go` display helper into a focused live-tool formatter. The formatter parses `BubbleREPLToolBlock.Input` safely, returns `ToolDisplaySummary`, and is called only from the live/running tool-entry creation path in `bubble_repl.go`. Existing completed history, legacy CLI output, and tool execution remain unchanged.

**Tech Stack:** Go, Bubble Tea TUI, existing `go/internal/tui` render helpers, Go unit tests via `go test`.

---

## File structure

- Modify: `go/internal/tui/tool_display.go`
  - Keep existing `displayToolName`.
  - Add `ToolDisplaySummary`, `FormatLiveToolAction`, JSON parsing helpers, safe value helpers, and fixed formatter functions.
- Create: `go/internal/tui/tool_display_test.go`
  - Unit tests for known tools, missing/malformed input, truncation, redaction, multi-tool wrapper, and unknown-tool behavior.
- Modify: `go/internal/tui/bubble_repl.go`
  - In `upsertToolEntryInLoop`, use `FormatLiveToolAction` when creating content for running live tool entries with no output.
- Modify: `go/internal/tui/bubble_repl_test.go`
  - Update/add live rendering assertions for action sentence display and raw JSON suppression.

## Verification commands

Use these commands from the repository root:

```bash
go test ./go/internal/tui
```

If package path resolution requires running from the Go module directory, use:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && go test ./internal/tui
```

---

### Task 1: Add formatter tests first

**Files:**
- Create: `go/internal/tui/tool_display_test.go`
- Modify: none
- Test: `go/internal/tui/tool_display_test.go`

- [ ] **Step 1: Create the failing formatter unit tests**

Create `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display_test.go` with:

```go
package tui

import (
	"strings"
	"testing"
)

func TestFormatLiveToolActionKnownTools(t *testing.T) {
	tests := []struct {
		name string
		tool BubbleREPLToolBlock
		want string
	}{
		{"read file", BubbleREPLToolBlock{Name: "read_file", Input: `{"path":"go/internal/tui/bubble_repl.go"}`, Running: true}, "Reading go/internal/tui/bubble_repl.go"},
		{"write file", BubbleREPLToolBlock{Name: "write_file", Input: `{"path":"docs/spec.md"}`, Running: true}, "Writing docs/spec.md"},
		{"edit file", BubbleREPLToolBlock{Name: "edit_file", Input: `{"path":"go/internal/tui/tool_display.go"}`, Running: true}, "Editing go/internal/tui/tool_display.go"},
		{"rg search", BubbleREPLToolBlock{Name: "rg", Input: `{"pattern":"ToolUseID","path":"go/internal/tui"}`, Running: true}, "Searching for \"ToolUseID\" in go/internal/tui"},
		{"grep search", BubbleREPLToolBlock{Name: "grep_search", Input: `{"pattern":"tool call","path":"go/internal"}`, Running: true}, "Searching for \"tool call\" in go/internal"},
		{"glob search", BubbleREPLToolBlock{Name: "glob_search", Input: `{"pattern":"**/*tui*.go"}`, Running: true}, "Finding files matching **/*tui*.go"},
		{"bash", BubbleREPLToolBlock{Name: "bash", Input: `{"command":"go test ./go/internal/tui"}`, Running: true}, "Running go test ./go/internal/tui"},
		{"todo", BubbleREPLToolBlock{Name: "todo_write", Input: `{"todos":[]}`, Running: true}, "Updating task list"},
		{"AutoByTaste", BubbleREPLToolBlock{Name: "AutoByTaste", Input: `{"action":"run","name":"brainstorming"}`, Running: true}, "Running AutoByTaste brainstorming"},
		{"gsd", BubbleREPLToolBlock{Name: "gsd", Input: `{"action":"roadmap"}`, Running: true}, "Running GSD roadmap"},
		{"team create", BubbleREPLToolBlock{Name: "team_create", Input: `{"name":"demo"}`, Running: true}, "Starting agent team"},
		{"team get", BubbleREPLToolBlock{Name: "team_get", Input: `{"team_id":"abc"}`, Running: true}, "Checking agent team status"},
		{"team list", BubbleREPLToolBlock{Name: "team_list", Input: `{}`, Running: true}, "Checking agent team status"},
		{"team orchestrate", BubbleREPLToolBlock{Name: "team_orchestrate", Input: `{"team_id":"abc"}`, Running: true}, "Orchestrating agent team"},
		{"team cleanup", BubbleREPLToolBlock{Name: "team_cleanup", Input: `{"team_id":"abc"}`, Running: true}, "Cleaning up agent team"},
		{"team delete", BubbleREPLToolBlock{Name: "team_delete", Input: `{"team_id":"abc"}`, Running: true}, "Cleaning up agent team"},
		{"autonomous", BubbleREPLToolBlock{Name: "autonomous", Input: `{"action":"start"}`, Running: true}, "Running autonomous agents"},
		{"multi tool", BubbleREPLToolBlock{Name: "multi_tool_use.parallel", Input: `{"tool_uses":[]}`, Running: true}, "Running multiple tools"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatLiveToolAction(tt.tool)
			if !got.Known {
				t.Fatalf("Known = false, want true")
			}
			if got.Action != tt.want {
				t.Fatalf("Action = %q, want %q", got.Action, tt.want)
			}
		})
	}
}

func TestFormatLiveToolActionFallbacks(t *testing.T) {
	tests := []struct {
		name string
		tool BubbleREPLToolBlock
		want string
	}{
		{"read missing", BubbleREPLToolBlock{Name: "read_file", Input: `{}`, Running: true}, "Reading file"},
		{"write malformed", BubbleREPLToolBlock{Name: "write_file", Input: `{`, Running: true}, "Writing file"},
		{"search missing", BubbleREPLToolBlock{Name: "rg", Input: `{}`, Running: true}, "Searching"},
		{"glob missing", BubbleREPLToolBlock{Name: "glob_search", Input: `{}`, Running: true}, "Finding files"},
		{"bash missing", BubbleREPLToolBlock{Name: "bash", Input: `{}`, Running: true}, "Running shell command"},
		{"AutoByTaste missing", BubbleREPLToolBlock{Name: "AutoByTaste", Input: `{}`, Running: true}, "Running AutoByTaste"},
		{"gsd malformed", BubbleREPLToolBlock{Name: "gsd", Input: `{`, Running: true}, "Running GSD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatLiveToolAction(tt.tool)
			if !got.Known || got.Action != tt.want {
				t.Fatalf("summary = %#v, want known action %q", got, tt.want)
			}
		})
	}
}

func TestFormatLiveToolActionRedactsAndTruncates(t *testing.T) {
	secret := FormatLiveToolAction(BubbleREPLToolBlock{Name: "bash", Input: `{"command":"echo ok","token":"secret-token","stdin":"password=secret"}`, Running: true})
	if secret.Action != "Running echo ok" {
		t.Fatalf("Action = %q, want safe command only", secret.Action)
	}
	for _, forbidden := range []string{"secret-token", "password=secret", "stdin", "token"} {
		if strings.Contains(secret.Action, forbidden) {
			t.Fatalf("Action leaked %q: %q", forbidden, secret.Action)
		}
	}

	longPath := "go/internal/tui/" + strings.Repeat("very-long-directory/", 8) + "bubble_repl.go"
	pathSummary := FormatLiveToolAction(BubbleREPLToolBlock{Name: "read_file", Input: `{"path":"` + longPath + `"}`, Running: true})
	if !pathSummary.Known {
		t.Fatal("long path summary should be known")
	}
	if len(pathSummary.Action) > 96 {
		t.Fatalf("Action should be truncated to a compact length, got len=%d action=%q", len(pathSummary.Action), pathSummary.Action)
	}
	if !strings.Contains(pathSummary.Action, "…") {
		t.Fatalf("truncated action should contain ellipsis: %q", pathSummary.Action)
	}
}

func TestFormatLiveToolActionUnknownTool(t *testing.T) {
	got := FormatLiveToolAction(BubbleREPLToolBlock{Name: "custom_plugin", Input: `{"path":"x"}`, Running: true})
	if got.Known {
		t.Fatalf("Known = true, want false for unknown tool: %#v", got)
	}
	if got.Action != "" {
		t.Fatalf("Action = %q, want empty for unknown tool", got.Action)
	}
}
```

- [ ] **Step 2: Run formatter tests to verify they fail**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && go test ./internal/tui -run 'TestFormatLiveToolAction' -count=1
```

Expected: FAIL with an error like `undefined: FormatLiveToolAction` or `undefined: ToolDisplaySummary`.

- [ ] **Step 3: Commit failing tests**

```bash
git -C /home/anonymouse/autobytaste-lab/taste-code add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display_test.go
git -C /home/anonymouse/autobytaste-lab/taste-code commit -m "test: cover live tool action formatter"
```

---

### Task 2: Implement the pure live tool action formatter

**Files:**
- Modify: `go/internal/tui/tool_display.go`
- Test: `go/internal/tui/tool_display_test.go`

- [ ] **Step 1: Replace `tool_display.go` with formatter implementation that preserves `displayToolName`**

Edit `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display.go` so it contains:

```go
package tui

import (
	"encoding/json"
	"fmt"
	"strings"
)

const liveToolActionMaxRunes = 88

// ToolDisplaySummary is the safe live display summary for one TUI tool call.
type ToolDisplaySummary struct {
	Action string
	Detail string
	Known  bool
}

// FormatLiveToolAction returns a plain-English live action sentence for known tools.
func FormatLiveToolAction(block BubbleREPLToolBlock) ToolDisplaySummary {
	name := normalizeLiveToolName(block.Name)
	input, _ := parseJSONMap(block.Input)
	switch name {
	case "read_file", "read":
		return knownToolAction("Reading", safeField(input, "path"), "Reading file")
	case "write_file", "create_file", "write":
		return knownToolAction("Writing", safeField(input, "path"), "Writing file")
	case "edit_file", "notebook_edit", "edit":
		return knownToolAction("Editing", safeField(input, "path"), "Editing file")
	case "rg", "grep_search", "grep":
		pattern := safeField(input, "pattern")
		if pattern == "" {
			return ToolDisplaySummary{Action: "Searching", Known: true}
		}
		action := "Searching for \"" + pattern + "\""
		if path := safeField(input, "path"); path != "" {
			action += " in " + path
		}
		return ToolDisplaySummary{Action: compactLiveToolAction(action), Known: true}
	case "glob_search", "glob":
		pattern := safeField(input, "pattern")
		if pattern == "" {
			return ToolDisplaySummary{Action: "Finding files", Known: true}
		}
		return ToolDisplaySummary{Action: compactLiveToolAction("Finding files matching " + pattern), Known: true}
	case "bash", "run_shell_command", "shell", "powershell":
		command := safeShellCommand(input)
		if command == "" {
			return ToolDisplaySummary{Action: "Running shell command", Known: true}
		}
		return ToolDisplaySummary{Action: compactLiveToolAction("Running " + command), Known: true}
	case "todo_write", "todowrite", "todo":
		return ToolDisplaySummary{Action: "Updating task list", Known: true}
	case "AutoByTaste":
		return formatNamedActionTool("Running AutoByTaste", input)
	case "gsd":
		return formatNamedActionTool("Running GSD", input)
	case "team_create":
		return ToolDisplaySummary{Action: "Starting agent team", Known: true}
	case "team_get", "team_list", "team_status":
		return ToolDisplaySummary{Action: "Checking agent team status", Known: true}
	case "team_orchestrate":
		return ToolDisplaySummary{Action: "Orchestrating agent team", Known: true}
	case "team_cleanup", "team_delete":
		return ToolDisplaySummary{Action: "Cleaning up agent team", Known: true}
	case "autonomous":
		return ToolDisplaySummary{Action: "Running autonomous agents", Known: true}
	case "multi_tool_use.parallel", "parallel":
		return ToolDisplaySummary{Action: "Running multiple tools", Known: true}
	default:
		return ToolDisplaySummary{}
	}
}

func knownToolAction(verb, value, fallback string) ToolDisplaySummary {
	if strings.TrimSpace(value) == "" {
		return ToolDisplaySummary{Action: fallback, Known: true}
	}
	return ToolDisplaySummary{Action: compactLiveToolAction(verb + " " + value), Known: true}
}

func normalizeLiveToolName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func formatNamedActionTool(prefix string, input map[string]interface{}) ToolDisplaySummary {
	for _, key := range []string{"name", "action", "mode"} {
		if value := safeField(input, key); value != "" {
			return ToolDisplaySummary{Action: compactLiveToolAction(prefix + " " + strings.ReplaceAll(value, "_", " ")), Known: true}
		}
	}
	return ToolDisplaySummary{Action: prefix, Known: true}
}

func safeField(input map[string]interface{}, key string) string {
	if input == nil || isSecretLikeKey(key) {
		return ""
	}
	value, ok := input[key]
	if !ok {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return compactLiveToolValue(text)
}

func safeShellCommand(input map[string]interface{}) string {
	if input == nil {
		return ""
	}
	command := safeField(input, "command")
	if command == "" {
		command = safeField(input, "cmd")
	}
	if command == "" {
		return ""
	}
	return command
}

func compactLiveToolValue(value string) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	return shortenMiddle(value, 64)
}

func compactLiveToolAction(value string) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	return shortenMiddle(value, liveToolActionMaxRunes)
}

func isSecretLikeKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, token := range []string{"token", "password", "secret", "key", "auth", "credential"} {
		if strings.Contains(key, token) {
			return true
		}
	}
	return false
}

// displayToolName implements the display tool name operation.
func displayToolName(name string) string {
	token := strings.ToLower(strings.TrimSpace(name))
	switch token {
	case "bash", "run_shell_command", "shell":
		return "bash"
	case "powershell":
		return "powershell"
	case "read_file", "read":
		return "read"
	case "write_file", "create_file", "write":
		return "write"
	case "edit_file", "notebook_edit", "edit":
		return "edit"
	case "grep_search", "grep":
		return "grep"
	case "glob_search", "glob":
		return "glob"
	case "web_search", "tool_search", "search":
		return "search"
	case "web_fetch", "fetch_url", "fetch":
		return "fetch"
	case "todo_write", "todowrite", "todo":
		return "todo"
	case "ask_user_question", "askuserquestion":
		return "ask"
	case "team_create":
		return "team create"
	case "team_status":
		return "team status"
	case "team_list":
		return "team list"
	case "agent", "task_create":
		return "agent"
	case "automation", "autonomous", "mcp", "lsp", "skill", "repl", "video":
		return token
	default:
		if token == "" {
			return "tool"
		}
		return strings.ReplaceAll(token, "_", " ")
	}
}

// keep fmt/json imports used when this file is compiled with future formatter extensions
var _ = fmt.Sprintf
var _ = json.Valid
```

- [ ] **Step 2: Remove unused imports if Go reports them unnecessary**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && gofmt -w internal/tui/tool_display.go internal/tui/tool_display_test.go && go test ./internal/tui -run 'TestFormatLiveToolAction' -count=1
```

Expected: PASS. If Go reports `fmt` or `encoding/json` unused, remove that import and the corresponding `var _ = ...` line. Keep `strings`.

- [ ] **Step 3: Commit formatter implementation**

```bash
git -C /home/anonymouse/autobytaste-lab/taste-code add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display.go /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/tool_display_test.go
git -C /home/anonymouse/autobytaste-lab/taste-code commit -m "feat: format live TUI tool actions"
```

---

### Task 3: Wire formatter into live running tool entries

**Files:**
- Modify: `go/internal/tui/bubble_repl.go:2395-2404`
- Test: `go/internal/tui/bubble_repl_test.go`

- [ ] **Step 1: Add failing TUI rendering assertion**

In `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go`, update `TestBubbleREPLStreamingAssistantStartsNewBlockAfterToolDisplay` after `view := stripANSI(model.View())` by adding:

```go
	if !strings.Contains(view, "Reading go/internal/tui/bubble_repl.go") {
		t.Fatalf("view should show human-readable live tool action:\n%s", view)
	}
	if strings.Contains(view, `{"path":"go/internal/tui/bubble_repl.go"}`) || strings.Contains(view, "running with") {
		t.Fatalf("view should not expose raw JSON live tool input:\n%s", view)
	}
```

- [ ] **Step 2: Run TUI test to verify it fails before wiring**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && go test ./internal/tui -run TestBubbleREPLStreamingAssistantStartsNewBlockAfterToolDisplay -count=1
```

Expected: FAIL because the view still contains the current `running with ...` input summary instead of `Reading go/internal/tui/bubble_repl.go`.

- [ ] **Step 3: Wire `FormatLiveToolAction` into `upsertToolEntryInLoop`**

In `/home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl.go`, replace the existing empty-content branch:

```go
	if strings.TrimSpace(content) == "" {
		if strings.TrimSpace(tool.Input) != "" {
			content = "running with " + summarizeToolInput(tool.Input)
		} else if running {
			content = "running"
		} else {
			content = ""
		}
	}
```

with:

```go
	if strings.TrimSpace(content) == "" {
		if running {
			if summary := FormatLiveToolAction(tool); summary.Known && strings.TrimSpace(summary.Action) != "" {
				content = summary.Action
			} else if strings.TrimSpace(tool.Input) != "" {
				content = "running with " + summarizeToolInput(tool.Input)
			} else {
				content = "running"
			}
		} else {
			content = ""
		}
	}
```

This keeps unknown tools on the current fallback path and limits the new action sentence behavior to live running entries.

- [ ] **Step 4: Run focused TUI test**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && go test ./internal/tui -run TestBubbleREPLStreamingAssistantStartsNewBlockAfterToolDisplay -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit live TUI wiring**

```bash
git -C /home/anonymouse/autobytaste-lab/taste-code add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl.go /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui/bubble_repl_test.go
git -C /home/anonymouse/autobytaste-lab/taste-code commit -m "feat: show live TUI tool action sentences"
```

---

### Task 4: Run full TUI package verification and polish

**Files:**
- Modify only if tests expose formatting or compilation issues:
  - `go/internal/tui/tool_display.go`
  - `go/internal/tui/bubble_repl.go`
  - `go/internal/tui/tool_display_test.go`
  - `go/internal/tui/bubble_repl_test.go`
- Test: all `go/internal/tui` tests

- [ ] **Step 1: Run full TUI package tests**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 2: If tests fail because action length is slightly over the expected cap, tighten truncation**

In `go/internal/tui/tool_display.go`, reduce:

```go
const liveToolActionMaxRunes = 88
```

to:

```go
const liveToolActionMaxRunes = 80
```

Then run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && gofmt -w internal/tui/tool_display.go && go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 3: If tests fail because existing render output expects `running with`, update only the new live-running assertion**

Do not change completed-history assertions. The intended invariant is:

```go
strings.Contains(view, "Reading go/internal/tui/bubble_repl.go")
```

and:

```go
!strings.Contains(view, `{"path":"go/internal/tui/bubble_repl.go"}`)
```

Expected: completed history and legacy CLI behavior remain unchanged.

- [ ] **Step 4: Commit verification fixes if any were needed**

If Step 2 or Step 3 changed files, run:

```bash
git -C /home/anonymouse/autobytaste-lab/taste-code add /home/anonymouse/autobytaste-lab/taste-code/go/internal/tui
git -C /home/anonymouse/autobytaste-lab/taste-code commit -m "test: verify live TUI tool action display"
```

If no files changed, do not create an empty commit.

---

### Task 5: Final branch check

**Files:**
- No intended file modifications.

- [ ] **Step 1: Run final focused verification**

Run:

```bash
cd /home/anonymouse/autobytaste-lab/taste-code/go && go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 2: Check git status**

Run:

```bash
git -C /home/anonymouse/autobytaste-lab/taste-code status --short
```

Expected: no uncommitted implementation files. If only unrelated pre-existing files appear, leave them untouched and mention them in the handoff.

- [ ] **Step 3: Summarize implementation**

Report:

```text
Implemented live TUI tool action sentences for known built-in tools. Added pure formatter coverage, wired it into running live tool entries, and verified go/internal/tui tests pass. Completed history and legacy CLI output were not intentionally changed.
```

---

## Self-review

- Spec coverage: Tasks cover the pure formatter, known built-in tool families, safe whitelisted fields, malformed/missing input fallbacks, unknown-tool preservation, live TUI wiring only, and tests.
- Placeholder scan: No `TBD`, `TODO`, or unspecified implementation steps remain.
- Type consistency: `ToolDisplaySummary`, `FormatLiveToolAction`, `BubbleREPLToolBlock`, and test names are consistent across tasks.
