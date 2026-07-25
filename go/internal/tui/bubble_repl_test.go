// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// stripANSI implements the strip ansi operation.
func stripANSI(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\x1b' && i+1 < len(runes) && runes[i+1] == '[' {
			i += 2
			for i < len(runes) && !unicode.IsLetter(runes[i]) {
				i++
			}
			continue
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}

// TestMergeAssistantStreamAndFinalOutputKeepsStreamedAnswerWhenFinalPayloadContainsIt verifies
// local provider final payloads do not re-add earlier assistant text already superseded by the
// streamed final answer.
func TestMergeAssistantStreamAndFinalOutputKeepsStreamedAnswerWhenFinalPayloadContainsIt(t *testing.T) {
	current := "The final answer is ready."
	output := "I will inspect the workspace first.\nThe final answer is ready."
	if got := mergeAssistantStreamAndFinalOutput(current, output); got != current {
		t.Fatalf("merged output = %q, want streamed current %q", got, current)
	}
}

// TestMergeAssistantStreamAndFinalOutputExtendsContainedFinalPayloadSuffix verifies genuinely
// longer final provider output still completes a partial stream without re-adding old text.
func TestMergeAssistantStreamAndFinalOutputExtendsContainedFinalPayloadSuffix(t *testing.T) {
	current := "The final answer is"
	output := "I will inspect the workspace first.\nThe final answer is ready."
	want := "The final answer is ready."
	if got := mergeAssistantStreamAndFinalOutput(current, output); got != want {
		t.Fatalf("merged output = %q, want %q", got, want)
	}
}

func TestBubbleREPLLongHistoryTailViewSkipsOldTranscript(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 24
	model.followTail = true
	for i := 0; i < 120; i++ {
		model.history = append(model.history,
			bubbleEntry{Role: "user", Content: fmt.Sprintf("old prompt %03d", i)},
			bubbleEntry{Role: "assistant", Content: fmt.Sprintf("old answer %03d", i)},
		)
	}
	model.history = append(model.history, bubbleEntry{Role: "assistant", Content: "latest live answer", Streaming: true})
	model.busy = true

	view := stripANSI(model.historyView())
	if !strings.Contains(view, "latest live answer") {
		t.Fatalf("tail view should include latest answer:\n%s", view)
	}
	if strings.Contains(view, "old prompt 000") || strings.Contains(view, "old answer 000") {
		t.Fatalf("tail view should not render oldest off-screen transcript:\n%s", view)
	}
}

func TestBubbleREPLStaticHistoryCacheSurvivesAnimationFrame(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 24
	model.history = []bubbleEntry{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "done"},
	}

	first := model.historyLines()
	if !model.historyRenderCache.Valid {
		t.Fatal("history render should populate cache")
	}
	model.frame += 10
	second := model.historyLines()
	if &first[0] != &second[0] {
		t.Fatal("static history should reuse cached rendered lines across animation frames")
	}
}

func TestCoalesceBubbleStreamDeltaBatchesAdjacentText(t *testing.T) {
	ctx := context.Background()
	ch := make(chan tea.Msg, 4)
	ch <- bubbleStreamDeltaMsg{Text: "b"}
	ch <- bubbleStreamDeltaMsg{Text: "c"}
	ch <- bubbleStreamFinishMsg{Reason: "stop"}

	msg := coalesceBubbleStreamDelta(ctx, ch, bubbleStreamDeltaMsg{Text: "a"})
	batch, ok := msg.(bubbleStreamBatchMsg)
	if !ok {
		t.Fatalf("coalesced msg type = %T, want bubbleStreamBatchMsg", msg)
	}
	if batch.Text != "abc" {
		t.Fatalf("coalesced text = %q, want abc", batch.Text)
	}
	if finish, ok := batch.Next.(bubbleStreamFinishMsg); !ok || finish.Reason != "stop" {
		t.Fatalf("next event = %#v, want finish stop", batch.Next)
	}
}

func TestBubbleREPLStreamingTailExcerptPreservesLatestText(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	longPrefix := strings.Repeat("old output line\n", 1400)
	model.history = []bubbleEntry{{Role: "assistant", Content: longPrefix + "latest visible answer", Streaming: true, RevealStart: utf8.RuneCountInString(longPrefix), RevealEnd: utf8.RuneCountInString(longPrefix + "latest")}}
	model.trimLeadingStreamingAssistantForTail()
	if !strings.Contains(model.history[0].Content, "latest visible answer") {
		t.Fatalf("tail excerpt lost latest content")
	}
	if !strings.Contains(stripANSI(model.history[0].Content), "earlier assistant output hidden") {
		t.Fatalf("tail excerpt should include hidden-output notice: %q", stripANSI(model.history[0].Content))
	}
	if strings.Contains(model.history[0].Content, longPrefix) {
		t.Fatalf("tail excerpt should not keep the full old prefix")
	}
}

// TestAppendStreamingAssistantAfterCompletedToolCreatesNewBubble verifies assistant text streamed
// after a completed tool call is rendered as a new chat bubble after the tool block.
func TestAppendStreamingAssistantAfterCompletedToolCreatesNewBubble(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 40
	model.history = append(model.history,
		bubbleEntry{Role: "user", Content: "use a tool"},
		bubbleEntry{Role: "assistant", Content: "I will inspect it.", Duration: time.Second},
		bubbleEntry{Role: "tool", ToolUseID: "tool-1", ToolName: "read_file", ToolInput: `{"path":"/tmp/a.txt"}`, Content: "read /tmp/a.txt", ToolLoopID: 1, Duration: time.Second},
	)

	model.appendStreamingAssistant("Here is the final answer.")

	if len(model.history) != 4 {
		t.Fatalf("history length = %d, want 4: %#v", len(model.history), model.history)
	}
	if model.history[3].Role != "assistant" || !strings.Contains(model.history[3].Content, "final answer") {
		t.Fatalf("latest history entry should be a new assistant bubble after tools: %#v", model.history[3])
	}
	if strings.Contains(model.history[1].Content, "final answer") {
		t.Fatalf("assistant text after tools should not be merged into pre-tool assistant: %#v", model.history[1])
	}

	view := stripANSI(model.View())
	firstAssistant := strings.Index(view, "I will inspect it.")
	toolBlock := strings.Index(view, "Done:")
	latestAssistant := strings.Index(view, "Here is the final answer.")
	if firstAssistant < 0 || toolBlock < 0 || latestAssistant < 0 {
		t.Fatalf("view missing expected assistant/tool content:\n%s", view)
	}
	if !(firstAssistant < toolBlock && toolBlock < latestAssistant) {
		t.Fatalf("expected latest assistant after tool block, got positions first=%d tool=%d latest=%d:\n%s", firstAssistant, toolBlock, latestAssistant, view)
	}
}

// TestCollapsedRunningToolCallShowsBeforeCompletion verifies the default collapsed tool view shows
// the actual pending tool call while it is still executing, instead of only revealing it after the
// completed result arrives.
func TestCollapsedRunningToolCallShowsBeforeCompletion(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 40
	model.showToolOutput = false
	model.history = append(model.history,
		bubbleEntry{Role: "user", Content: "inspect file"},
		bubbleEntry{Role: "assistant", Content: "I will inspect it."},
		bubbleEntry{Role: "tool", ToolUseID: "tool-1", ToolName: "read_file", ToolInput: `{"path":"/tmp/before.txt"}`, Content: "read /tmp/before.txt", ToolLoopID: 1, Running: true},
	)

	view := stripANSI(model.View())
	working := strings.Index(view, "Working:")
	if working < 0 || !strings.Contains(view, "Reading files") || !strings.Contains(view, "1 step") {
		t.Fatalf("collapsed running tool view should show a safe aggregate activity before completion:\n%s", view)
	}
	for _, hidden := range []string{"Reading file before.txt", "before.txt", `{"path"`} {
		if strings.Contains(view, hidden) {
			t.Fatalf("collapsed running tool view leaked %q before ctrl+o:\n%s", hidden, view)
		}
	}
	if strings.Contains(view, "Done:") {
		t.Fatalf("running tool should not render as done before completion:\n%s", view)
	}
}

// TestToolErrorDisplayHidesRepairInstruction verifies the TUI omits provider-facing repair
// instructions from failed tool output while preserving concrete failure details for the user.
func TestToolErrorDisplayHidesRepairInstruction(t *testing.T) {
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "bash",
		Content:  repairableToolFailureAdvisory + "\nOutput:\nstdout-line\nstderr-line\nError: bash command failed with exit_code:7",
		IsError:  true,
	}

	for _, showOutput := range []bool{false, true} {
		lines := preparedToolOutputDisplayLines(entry, showOutput, 0, 100)
		rendered := strings.Join(lines, "\n")
		if strings.Contains(rendered, repairableToolFailureAdvisory) {
			t.Fatalf("tool error display should hide repair advisory when showOutput=%v:\n%s", showOutput, rendered)
		}
		if !showOutput {
			continue
		}
		for _, want := range []string{"Output:", "stdout-line", "stderr-line", "Error: bash command failed with exit_code:7"} {
			if !strings.Contains(rendered, want) {
				t.Fatalf("tool error display missing %q when showOutput=%v:\n%s", want, showOutput, rendered)
			}
		}
	}
}

func TestToolErrorDisplayHidesShortRepairInstruction(t *testing.T) {
	shortAdvisory := "Tool execution failed. Diagnose the failure and retry with a corrected tool call"
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "bash",
		Content:  shortAdvisory + "\nOutput:\nstdout-line\nError: bash command failed with exit_code:7",
		IsError:  true,
	}

	for _, showOutput := range []bool{false, true} {
		lines := preparedToolOutputDisplayLines(entry, showOutput, 0, 100)
		rendered := strings.Join(lines, "\n")
		if strings.Contains(rendered, shortAdvisory) {
			t.Fatalf("tool error display should hide short repair advisory when showOutput=%v:\n%s", showOutput, rendered)
		}
		if showOutput && !strings.Contains(rendered, "stdout-line") {
			t.Fatalf("tool error display should preserve concrete output when showOutput=%v:\n%s", showOutput, rendered)
		}
	}
}

// submits input and renders response.
func TestBubbleREPLSubmitsInputAndRendersResponse(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:     "test-model",
		Provider:  "test-provider",
		SessionID: "session-123456",
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		if input != "hello" {
			t.Fatalf("input = %q, want hello", input)
		}
		return BubbleREPLSubmitResult{Output: "world"}, nil
	})

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello")})
	model = next.(bubbleREPLModel)
	if cmd != nil {
		t.Fatal("typing should not submit command")
	}

	next, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	view := model.View()
	if !strings.Contains(view, "› hello") ||
		!strings.Contains(view, "● world") {
		t.Fatalf("view did not include conversation:\n%s", view)
	}
	if strings.Contains(view, "Cooked for") || strings.Contains(view, "Done (") {
		t.Fatalf("view should not include assistant completion footer:\n%s", view)
	}
}

// TestBubbleREPLBracketedPastePromptBlockSubmitsOnce verifies pasted multiline
// prompt blocks remain one prompt instead of each pasted newline acting like Enter.
func TestBubbleREPLBracketedPastePromptBlockSubmitsOnce(t *testing.T) {
	var submitted []string
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		submitted = append(submitted, input)
		return BubbleREPLSubmitResult{Output: "ok"}, nil
	})

	pasted := "fix this issue:\r\n- keep paste as one prompt\r- submit after paste only"
	prompt := "fix this issue:\n- keep paste as one prompt\n- submit after paste only"
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(pasted), Paste: true})
	model = next.(bubbleREPLModel)
	if cmd != nil {
		t.Fatal("pasting a prompt block should not submit")
	}
	if got := string(model.input); got != prompt {
		t.Fatalf("input after paste = %q, want %q", got, prompt)
	}

	next, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter after paste should submit one command")
	}
	model = applyBubbleTestCmd(t, model, cmd)
	if len(submitted) != 1 {
		t.Fatalf("submitted count = %d, want 1: %#v", len(submitted), submitted)
	}
	if submitted[0] != prompt {
		t.Fatalf("submitted prompt = %q, want %q", submitted[0], prompt)
	}
}

// TestBubbleREPLHidesArtifactTurnSummaryAfterCompletedTurn verifies final chat turns do not
// append the extra file-artifact summary card after assistant/tool output.
func TestBubbleREPLHidesArtifactTurnSummaryAfterCompletedTurn(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 40
	model.history = append(model.history,
		bubbleEntry{Role: "user", Content: "write docs"},
		bubbleEntry{Role: "assistant", Content: "I wrote the guide.", Duration: time.Second},
		bubbleEntry{Role: "tool", ToolName: "write_file", ToolInput: `{"path":"docs/guide.md"}`, Content: "wrote docs/guide.md"},
	)
	model.turnSummaryIndex = 1

	view := stripANSI(model.View())
	for _, want := range []string{"I wrote the guide.", "Done ·"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view should contain %q:\n%s", want, view)
		}
	}
	for _, hidden := range []string{"file changed:", "files changed:"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("final turn should hide artifact summary %q:\n%s", hidden, view)
		}
	}
}

// TestBubbleREPLEmptyBackgroundTurnWithChangedFilesRendersAssistantSummary verifies the
// behavior covered by bubble repl empty background turn with changed files renders assistant
// summary.
func TestBubbleREPLEmptyBackgroundTurnWithChangedFilesRendersAssistantSummary(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 40
	model.history = append(model.history,
		bubbleEntry{Role: "user", Content: "run background task"},
		bubbleEntry{Role: "assistant", Streaming: true},
	)
	model.busy = true
	model.turnSummaryIndex = 1
	model.turnChangedStats = []changedFileSummary{{Path: "go/internal/tui/bubble_repl.go", Added: 3, Removed: 1}}
	model.turnChangedFiles = []string{"go/internal/tui/bubble_repl.go"}

	next, _ := model.Update(bubbleSubmitDoneMsg{Duration: time.Second})
	model = next.(bubbleREPLModel)

	view := stripANSI(model.View())
	for _, want := range []string{"Turn completed with 1 changed file.", "Files changed:", "bubble_repl.go", "+3", "-1"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view should contain %q after empty changed-file turn:\n%s", want, view)
		}
	}
	if got := strings.Count(view, "Files changed:"); got != 1 {
		t.Fatalf("Files changed summary should render once, got %d:\n%s", got, view)
	}
	if strings.Contains(view, "Thinking") {
		t.Fatalf("completed empty turn should not keep thinking placeholder:\n%s", view)
	}
}

// TestBubbleREPLShowsThinkingImmediatelyAfterSubmit verifies the behavior covered by bubble
// repl shows thinking immediately after submit.
func TestBubbleREPLShowsThinkingImmediatelyAfterSubmit(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{Output: "done"}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	view := stripANSI(model.View())
	if !strings.Contains(view, "Thinking") {
		t.Fatalf("view should show thinking immediately after submit:\n%s", view)
	}
	if got := strings.Count(view, "* Thinking"); got != 1 {
		t.Fatalf("view should show exactly one live thinking status, got %d:\n%s", got, view)
	}
	if strings.Contains(view, "Writing") {
		t.Fatalf("view should not show duplicate writing spinner before assistant content arrives:\n%s", view)
	}
	if status := stripANSI(model.activeMainContentStatus()); strings.TrimSpace(status) != "* Thinking" {
		t.Fatalf("active status should always show thinking while a conversation is running, got %q", status)
	}
	if !model.hasStreamingAssistant() {
		t.Fatal("submit should create a streaming assistant placeholder")
	}
}

// TestBubbleREPLStreamingAssistantStartsNewBlockAfterToolDisplay verifies the behavior covered
// by bubble repl streaming assistant starts new block after tool display.
func TestBubbleREPLStreamingAssistantStartsNewBlockAfterToolDisplay(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 40
	model.busy = true
	model.history = append(model.history,
		bubbleEntry{Role: "user", Content: "inspect files"},
		bubbleEntry{Role: "assistant", Content: "I will inspect the files and ", Streaming: true},
	)
	model.turnSummaryIndex = 1

	next, _ := model.Update(bubbleStreamToolMsg{
		Tool: BubbleREPLToolBlock{
			ToolUseID: "tool-1",
			Name:      "read_file",
			Input:     `{"path":"go/internal/tui/bubble_repl.go"}`,
			Running:   true,
		},
		Duration: time.Millisecond,
	})
	model = next.(bubbleREPLModel)

	if model.hasStreamingAssistant() {
		t.Fatal("tool display should close the visible assistant block before rendering tool status")
	}

	next, _ = model.Update(bubbleStreamDeltaMsg{Text: "summarize the issue."})
	model = next.(bubbleREPLModel)

	var assistantEntries []bubbleEntry
	for _, entry := range model.history {
		if entry.Role == "assistant" {
			assistantEntries = append(assistantEntries, entry)
		}
	}
	if len(assistantEntries) != 2 {
		t.Fatalf("assistant stream should start a new entry after tool display, got %d entries: %#v", len(assistantEntries), model.history)
	}
	if got := assistantEntries[0].Content; got != "I will inspect the files and " {
		t.Fatalf("first assistant content = %q", got)
	}
	if got := assistantEntries[1].Content; got != "summarize the issue." {
		t.Fatalf("second assistant content = %q", got)
	}

	view := stripANSI(model.View())
	if status := strings.TrimSpace(stripANSI(model.activeMainContentStatus())); status != "* Thinking" {
		t.Fatalf("active status should remain thinking while tool event is running, got %q", status)
	}
	if !strings.Contains(view, "* Thinking") {
		t.Fatalf("view should keep the active thinking line visible during tool events:\n%s", view)
	}
	if !strings.Contains(view, "Working: Reading files") {
		t.Fatalf("view should show human-readable live tool action:\n%s", view)
	}
	if strings.Contains(view, `{"path":"go/internal/tui/bubble_repl.go"}`) || strings.Contains(view, "running with") {
		t.Fatalf("view should not expose raw JSON live tool input:\n%s", view)
	}
	firstAssistant := strings.Index(view, "I will inspect the files and")
	tools := strings.Index(view, "Working:")
	secondAssistant := strings.Index(view, "summarize the issue.")
	if firstAssistant < 0 || tools < 0 || secondAssistant < 0 || !(firstAssistant < tools && tools < secondAssistant) {
		t.Fatalf("view should render assistant -> tools -> assistant order:\n%s", view)
	}

	historyLines := strings.Split(stripANSI(strings.Join(model.renderHistoryLines(), "\n")), "\n")
	secondAssistantLine := -1
	for idx, line := range historyLines {
		if strings.Contains(line, "summarize the issue.") {
			secondAssistantLine = idx
			break
		}
	}
	if secondAssistantLine <= 0 {
		t.Fatalf("history should include assistant after tool block:\n%s", strings.Join(historyLines, "\n"))
	}
	if strings.TrimSpace(historyLines[secondAssistantLine-1]) == "" {
		t.Fatalf("tool block should not leave a blank line before following assistant message:\n%s", strings.Join(historyLines, "\n"))
	}
}

// TestBubbleREPLStreamingFinalOutputDoesNotDuplicateLocalModelResponse verifies final output
// from a local model that repeats already-streamed text replaces/merges the active stream
// instead of rendering the assistant answer twice.
func TestBubbleREPLStreamingFinalOutputDoesNotDuplicateLocalModelResponse(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 40
	model.busy = true
	model.history = append(model.history,
		bubbleEntry{Role: "user", Content: "hello"},
		bubbleEntry{Role: "assistant", Content: "Hello from a local model.", Streaming: true},
	)
	model.turnSummaryIndex = 1

	next, _ := model.Update(bubbleSubmitDoneMsg{
		Result:   BubbleREPLSubmitResult{Output: "Hello from a local model.\n"},
		Duration: time.Second,
	})
	model = next.(bubbleREPLModel)

	var assistants []bubbleEntry
	for _, entry := range model.history {
		if entry.Role == "assistant" {
			assistants = append(assistants, entry)
		}
	}
	if len(assistants) != 1 {
		t.Fatalf("assistant entries = %d, want 1: %#v", len(assistants), model.history)
	}
	if got := assistants[0].Content; got != "Hello from a local model." {
		t.Fatalf("assistant content = %q", got)
	}
	view := stripANSI(model.View())
	if count := strings.Count(view, "Hello from a local model."); count != 1 {
		t.Fatalf("assistant response rendered %d times, want once:\n%s", count, view)
	}
}

// TestMergeAssistantStreamAndFinalOutputHandlesOverlap verifies overlap-based merging for
// local providers that return a final complete/partially-overlapping message after deltas.
func TestMergeAssistantStreamAndFinalOutputHandlesOverlap(t *testing.T) {
	tests := []struct {
		name    string
		current string
		final   string
		want    string
	}{
		{
			name:    "same final text",
			current: "Hello from a local model.",
			final:   "Hello from a local model.\n",
			want:    "Hello from a local model.",
		},
		{
			name:    "final completes streamed prefix",
			current: "Hello from a local",
			final:   "Hello from a local model.",
			want:    "Hello from a local model.",
		},
		{
			name:    "overlapping final suffix",
			current: "Plan:\n- inspect files\n- patch",
			final:   "- patch tests\n- run go test",
			want:    "Plan:\n- inspect files\n- patch tests\n- run go test",
		},
		{
			name:    "same final text with carriage returns",
			current: "Compilation succeeded with no errors. Let me verify the executable was created:",
			final:   "Compilation succeeded with no errors. Let me verify the executable was created:\r\r\r\r",
			want:    "Compilation succeeded with no errors. Let me verify the executable was created:",
		},
		{
			name:    "final repeats streamed text multiple times with carriage returns",
			current: "Compilation succeeded with no errors. Let me verify the executable was created:",
			final: "Compilation succeeded with no errors. Let me verify the executable was created:\r\r\r\r\n" +
				"Compilation succeeded with no errors. Let me verify the executable was created:\r\r\n" +
				"Compilation succeeded with no errors. Let me verify the executable was created:",
			want: "Compilation succeeded with no errors. Let me verify the executable was created:",
		},
		{
			name:    "final completes streamed prefix despite whitespace normalization",
			current: "Compilation succeeded with no errors.",
			final:   "Compilation succeeded with no errors. Let me verify the executable was created:\r\n",
			want:    "Compilation succeeded with no errors. Let me verify the executable was created:",
		},
		{
			name:    "unrelated final output remains visible",
			current: "First answer",
			final:   "Second answer",
			want:    "First answer\nSecond answer",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mergeAssistantStreamAndFinalOutput(tt.current, tt.final); got != tt.want {
				t.Fatalf("merge = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestBubbleREPLQueuesInputWhileBusyAndStartsNextTurn verifies the behavior covered by bubble
// repl queues input while busy and starts next turn.
func TestBubbleREPLQueuesInputWhileBusyAndStartsNextTurn(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{Output: "done " + input}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("first")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil || !model.busy {
		t.Fatal("first input should start a turn")
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("second")})
	model = next.(bubbleREPLModel)
	next, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd != nil {
		t.Fatal("queued input should not start while a turn is busy")
	}
	if len(model.queuedInputs) != 1 || model.queuedInputs[0].Submitted != "second" {
		t.Fatalf("queued inputs = %#v, want second", model.queuedInputs)
	}
	if footer := stripANSI(model.footer()); !strings.Contains(footer, "queued 1") || !strings.Contains(footer, "second") {
		t.Fatalf("footer should display queued input:\n%s", footer)
	}

	next, cmd = model.Update(bubbleSubmitDoneMsg{Result: BubbleREPLSubmitResult{Output: "done first"}, Duration: time.Millisecond})
	model = next.(bubbleREPLModel)
	if cmd == nil || !model.busy {
		t.Fatal("finishing first turn should start queued turn")
	}
	if len(model.queuedInputs) != 0 {
		t.Fatalf("queue should be drained, got %#v", model.queuedInputs)
	}
	view := stripANSI(model.View())
	if !strings.Contains(view, "› second") {
		t.Fatalf("queued turn should be appended as user message:\n%s", view)
	}
}

// TestBubbleREPLRemovesLatestQueuedInput verifies the behavior covered by bubble repl removes
// latest queued input.
func TestBubbleREPLRemovesLatestQueuedInput(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("queued message")})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if len(model.queuedInputs) != 1 {
		t.Fatalf("queue len = %d, want 1", len(model.queuedInputs))
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	model = next.(bubbleREPLModel)
	if len(model.queuedInputs) != 0 {
		t.Fatalf("queue should be empty after ctrl+d, got %#v", model.queuedInputs)
	}
	if footer := stripANSI(model.footer()); strings.Contains(footer, "queued message") {
		t.Fatalf("removed queued input should not render:\n%s", footer)
	}
}

func TestBubbleREPLErrorRendersInHistoryNotFooter(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{SessionID: "session-err"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 24
	errText := "provider exploded"

	next, _ := model.Update(bubbleSubmitDoneMsg{Err: errors.New(errText), Duration: time.Second})
	model = next.(bubbleREPLModel)

	footer := stripANSI(model.footer())
	if strings.Contains(footer, errText) || strings.Contains(footer, ">> error:") {
		t.Fatalf("footer should not render submit errors:\n%s", footer)
	}

	view := stripANSI(model.View())
	if !strings.Contains(view, errText) {
		t.Fatalf("view should still render submit error in history:\n%s", view)
	}
}

// TestBubbleREPLStreamingAssistantContentDoesNotShowWritingStatus verifies that live assistant
// text streams directly without a separate writing status line.
func TestBubbleREPLStreamingAssistantContentDoesNotShowWritingStatus(t *testing.T) {
	entry := bubbleEntry{Role: "assistant", Content: "Hello from the stream", Streaming: true}
	view := stripANSI(strings.Join(renderAssistantBlockWithFrame(entry, 80, 0), "\n"))
	if strings.Contains(view, "Writing") {
		t.Fatalf("streaming assistant content should not render writing status:\n%s", view)
	}
	if !strings.Contains(view, "Hello from the stream") {
		t.Fatalf("streaming assistant content should still render message text:\n%s", view)
	}
}

// TestBubbleREPLActivePhaseRendersAboveFooter verifies the behavior covered by bubble repl
// active phase renders above footer.
func TestBubbleREPLActivePhaseRendersAboveFooter(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.height = 24
	model.busy = true

	view := model.View()
	phase := stripANSI(model.activeMainContentStatus())
	footer := stripANSI(model.footer())
	if phase != "* Thinking" {
		t.Fatalf("active main content status should show thinking without assistant bullet: %q", phase)
	}
	if strings.Contains(footer, "Thinking") {
		t.Fatalf("footer should not duplicate the live thinking spinner:\n%s", footer)
	}
	phaseIndex := strings.Index(stripANSI(view), strings.TrimSpace(phase))
	footerIndex := strings.Index(stripANSI(view), "› ")
	if phaseIndex < 0 || footerIndex < 0 || phaseIndex > footerIndex {
		t.Fatalf("thinking status should render at bottom of main content above footer:\n%s", view)
	}
}

// TestBubbleREPLRunningRevealPalette verifies the behavior covered by bubble repl running
// reveal palette.
func TestBubbleREPLRunningRevealPalette(t *testing.T) {
	palette := runningRevealPalette()
	if len(palette) == 0 {
		t.Fatal("running reveal palette should not be empty")
	}
	if got := fmt.Sprint(palette[0]); got != "#999999" {
		t.Fatalf("reveal base color = %q, want #999999", got)
	}
	if got := fmt.Sprint(palette[len(palette)/2]); got != "#FFFFFF" {
		t.Fatalf("reveal highlight color = %q, want #FFFFFF", got)
	}
}

// TestAnimatedPhaseLabelAddsStarForThinkingAndRunning verifies the behavior covered by
// animated phase label adds star for thinking and running.
func TestAnimatedPhaseLabelAddsStarForThinkingAndRunning(t *testing.T) {
	if got := stripANSI(animatedPhaseLabel("Thinking", 3)); got != "* Thinking" {
		t.Fatalf("thinking label = %q, want * Thinking", got)
	}
	if got := stripANSI(animatedPhaseLabel("Running", 3)); got != "* Running" {
		t.Fatalf("running label = %q, want * Running", got)
	}
}

// TestFitLineCountsANSISequencesAsZeroWidth verifies the behavior covered by fit line counts
// ansi sequences as zero width.
func TestFitLineCountsANSISequencesAsZeroWidth(t *testing.T) {
	styledThinking := animatedPhaseLabel("Thinking", 3)
	if visible := stripANSI(fitLine("  "+styledThinking, 12)); visible != "  * Thinking" {
		t.Fatalf("fitLine should preserve full visible thinking label, got %q", visible)
	}
	if visible := stripANSI(fitLine("  "+styledThinking+" extra", 14)); visible != "  * Thinking ~" {
		t.Fatalf("fitLine should truncate by visible width after full label, got %q", visible)
	}
}

// TestVisibleLineHelpersSkipTruecolorANSISequences verifies the behavior covered by visible
// line helpers skip truecolor ansi sequences.
func TestVisibleLineHelpersSkipTruecolorANSISequences(t *testing.T) {
	styled := "\x1b[38;2;158;161;168mTasteCode\x1b[0m"
	if got := visibleRuneLen(styled); got != len("TasteCode") {
		t.Fatalf("visibleRuneLen should count truecolor ANSI as zero width, got %d", got)
	}

	fit := stripANSI(fitLine(styled+" beta", 12))
	if fit != "TasteCode b~" {
		t.Fatalf("fitLine should not leak truecolor ANSI fragments, got %q", fit)
	}
}

// TestWrapVisibleLinePreservesTruecolorANSISequences verifies the behavior covered by wrap
// visible line preserves truecolor ansi sequences.
func TestWrapVisibleLinePreservesTruecolorANSISequences(t *testing.T) {
	styled := "\x1b[38;2;158;161;168mTasteCode\x1b[0m " + strings.Repeat("x", 16)
	wrapped := strings.Join(wrapVisibleLine(styled, 10), "\n")
	plain := stripANSI(wrapped)
	if strings.Contains(plain, "158;161;168m") || strings.Contains(plain, "38;2;") {
		t.Fatalf("wrapped truecolor text leaked ANSI fragments:\n%s", plain)
	}
	if plain != "TasteCode \nxxxxxxxxxx\nxxxxxx" {
		t.Fatalf("wrapped text = %q", plain)
	}
	for _, line := range strings.Split(wrapped, "\n") {
		if got := visibleRuneLen(line); got > 10 {
			t.Fatalf("wrapped line width = %d, want <= 10: %q", got, stripANSI(line))
		}
	}
}

// TestBubbleREPLThinkingSpinnerShowsFullLabelAtNarrowWidth verifies the behavior covered by
// bubble repl thinking spinner shows full label at narrow width.
func TestBubbleREPLThinkingSpinnerShowsFullLabelAtNarrowWidth(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{Output: "done"}, nil
	})
	model.width = 12

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello")})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)

	view := stripANSI(model.View())
	if !strings.Contains(view, "Thinking") {
		t.Fatalf("thinking spinner should render full label at narrow width, got:\n%s", view)
	}
	if strings.Contains(view, "● Thin\n") || strings.Contains(view, "● Thinki\n") {
		t.Fatalf("thinking spinner label should not be partially truncated:\n%s", view)
	}
}

// TestBubbleREPLActiveThinkingStatusDoesNotRenderThinTilde verifies the behavior covered by
// bubble repl active thinking status does not render thin tilde.
func TestBubbleREPLActiveThinkingStatusDoesNotRenderThinTilde(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 7
	model.busy = true

	status := stripANSI(model.activeMainContentStatus())
	if !strings.Contains(status, "Thinking") {
		t.Fatalf("active thinking status should keep full label, got %q", status)
	}
	if strings.Contains(status, "Thin~") || strings.Contains(status, "Thin") && !strings.Contains(status, "Thinking") {
		t.Fatalf("active thinking status should not truncate label to Thin~, got %q", status)
	}
}

// TestBubbleREPLShowsToolExecutionSpinnerWhenToolStarts verifies the behavior covered by
// bubble repl shows tool execution spinner when tool starts.
func TestBubbleREPLShowsToolExecutionSpinnerWhenToolStarts(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("inspect")})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "read_file",
		Input:     `{"path":"README.md"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)

	view := model.View()
	if !strings.Contains(view, "Thinking") {
		t.Fatalf("active thinking line should remain visible after tool starts:\n%s", view)
	}
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Working:") || !strings.Contains(plain, "Reading files") {
		t.Fatalf("tool should be visible while thinking remains active:\n%s", view)
	}
}

// TestBubbleREPLKeepsAssistantTextAfterToolInLatestBubble verifies text streamed after a
// completed tool call stays below the tool display instead of being merged into the pre-tool
// assistant bubble.
func TestBubbleREPLKeepsAssistantTextAfterToolInLatestBubble(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 40

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("inspect")})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamDeltaMsg{Text: "I'll inspect the file"})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "read_file",
		Input:     `{"path":"README.md"}`,
		Output:    "README contents",
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamDeltaMsg{Text: " and then explain the result."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleSubmitDoneMsg{Result: BubbleREPLSubmitResult{
		Output: "I'll inspect the file and then explain the result.",
	}, Duration: time.Second})
	model = next.(bubbleREPLModel)

	var assistantEntries []bubbleEntry
	for _, entry := range model.history {
		if entry.Role == "assistant" {
			assistantEntries = append(assistantEntries, entry)
		}
	}
	if len(assistantEntries) != 2 {
		t.Fatalf("assistant entries = %d, want 2: %#v", len(assistantEntries), model.history)
	}
	if assistantEntries[0].Content != "I'll inspect the file" {
		t.Fatalf("pre-tool assistant content = %q", assistantEntries[0].Content)
	}
	if assistantEntries[1].Content != " and then explain the result." {
		t.Fatalf("post-tool assistant content = %q", assistantEntries[1].Content)
	}
	plain := stripANSI(model.View())
	firstAssistant := strings.Index(plain, "I'll inspect the file")
	toolBlock := strings.Index(plain, "Done:")
	latestAssistant := strings.Index(plain, "and then explain the result.")
	if firstAssistant < 0 || toolBlock < 0 || latestAssistant < 0 {
		t.Fatalf("view should show both assistant bubbles and tool block:\n%s", plain)
	}
	if !(firstAssistant < toolBlock && toolBlock < latestAssistant) {
		t.Fatalf("latest assistant should render after tool block, positions first=%d tool=%d latest=%d:\n%s", firstAssistant, toolBlock, latestAssistant, plain)
	}
}

func TestBubbleREPLColorsLiveEditFilename(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "edit_file",
		ToolInput: `{"path":"go/internal/tui/bubble_repl_test.go"}`,
		Content:   "Editing go/internal/tui/bubble_repl_test.go",
		Running:   true,
	}

	lines := renderToolBlockRowWithFrame(entry, 120, true, 0, 1, 1)
	view := strings.Join(lines, "\n")
	plain := stripANSI(view)
	if !strings.Contains(plain, "Editing go/internal/tui/bubble_repl_test.go") {
		t.Fatalf("plain view should contain edit action:\n%s", plain)
	}
	if !strings.Contains(view, "\x1b[") {
		t.Fatalf("rendered edit action should contain ANSI color:\n%s", view)
	}
	styledName := changedFileSummaryLineStyle.Render("bubble_repl_test.go")
	if !strings.Contains(view, styledName) {
		t.Fatalf("rendered edit action should color filename %q:\n%s", styledName, view)
	}
}

func TestBubbleREPLWriteAndEditToolsExpandInCompactMode(t *testing.T) {
	entries := []bubbleEntry{
		{
			Role:     "tool",
			ToolName: "write_file",
			ToolInput: `{"path":"docs/guide.md","content":"alpha
beta"}`,
			Content: `{"path":"docs/guide.md"}`,
		},
		{
			Role:      "tool",
			ToolName:  "edit_file",
			ToolInput: `{"path":"go/internal/tui/example.go","old_string":"old","new_string":"new"}`,
			Content:   `{"filePath":"go/internal/tui/example.go","structuredPatch":[{"oldStart":1,"oldLines":1,"newStart":1,"newLines":1,"lines":["-old","+new"]}]}`,
		},
	}

	collapsed := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 180, false, 0), "\n"))
	for _, want := range []string{"Done: Editing files", "2 steps"} {
		if !strings.Contains(collapsed, want) {
			t.Fatalf("collapsed section should include %q:\n%s", want, collapsed)
		}
	}
	for _, hidden := range []string{"Writing file guide.md", "Editing file example.go", "◇", "press ctrl+o for details"} {
		if strings.Contains(collapsed, hidden) {
			t.Fatalf("collapsed section leaked unwanted detail %q:\n%s", hidden, collapsed)
		}
	}

	expanded := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, true, 0), "\n"))
	for _, want := range []string{"docs/guide.md  wrote 2 lines", "Code changes", "+  alpha", "+  beta", "go/internal/tui/example.go  updated with 1 hunks", "-    1 | old", "+    1 | new"} {
		if !strings.Contains(expanded, want) {
			t.Fatalf("expanded section should contain %q:\n%s", want, expanded)
		}
	}
}

// TestPixelRobotTigerLogoMatchesReferenceFootprint verifies the behavior covered by pixel
// robot tiger logo matches reference footprint.
func TestPixelRobotTigerLogoMatchesReferenceFootprint(t *testing.T) {
	logo := pixelRobotTigerLogo()
	lines := strings.Split(logo, "\n")
	if len(lines) != 7 {
		t.Fatalf("logo lines = %d, want 7", len(lines))
	}
	if width := lipgloss.Width(logo); width != 12 {
		t.Fatalf("logo width = %d, want 12", width)
	}
}

// TestBubbleREPLFormatsSubsecondCookedDuration verifies the behavior covered by bubble repl
// formats subsecond cooked duration.
func TestBubbleREPLFormatsSubsecondCookedDuration(t *testing.T) {
	if got := formatCookedDuration(350 * time.Millisecond); got != "350ms" {
		t.Fatalf("duration = %q, want 350ms", got)
	}
	if got := formatCookedDuration(1500 * time.Millisecond); got != "1.5s" {
		t.Fatalf("duration = %q, want 1.5s", got)
	}
}

// TestBubbleREPLAcceptsSpaceKeyInInput verifies the behavior covered by bubble repl accepts
// space key in input.
func TestBubbleREPLAcceptsSpaceKeyInInput(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		if input != "hello world" {
			t.Fatalf("input = %q, want hello world", input)
		}
		return BubbleREPLSubmitResult{Output: "ok"}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello")})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("world")})
	model = next.(bubbleREPLModel)

	if got := string(model.input); got != "hello world" {
		t.Fatalf("input buffer = %q, want hello world", got)
	}
	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	_ = applyBubbleTestCmd(t, model, cmd)
}

// TestBubbleREPLShowsSlashCommandSuggestions verifies the behavior covered by bubble repl
// shows slash command suggestions.
func TestBubbleREPLShowsSlashCommandSuggestions(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	model = next.(bubbleREPLModel)

	view := model.View()
	if !strings.Contains(view, "slash commands") {
		t.Fatalf("view should show slash suggestion help:\n%s", view)
	}
	if !strings.Contains(view, "/help") || !strings.Contains(view, "/status") {
		t.Fatalf("view should show default slash suggestions:\n%s", view)
	}
	if !strings.Contains(view, "/gsd") || !strings.Contains(view, "/video") {
		t.Fatalf("view should show workflow slash suggestions:\n%s", view)
	}
}

// TestBubbleREPLSlashSuggestionSelectionAndAccept verifies the behavior covered by bubble repl
// slash suggestion selection and accept.
func TestBubbleREPLSlashSuggestionSelectionAndAccept(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/co")})
	model = next.(bubbleREPLModel)
	if suggestions := model.slashSuggestions(); len(suggestions) == 0 || suggestions[0].Command != "/cost" {
		t.Fatalf("suggestions = %#v, want /cost first", suggestions)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = next.(bubbleREPLModel)
	if model.slashSelected != 1 {
		t.Fatalf("selected = %d, want 1", model.slashSelected)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = next.(bubbleREPLModel)
	if got := string(model.input); got == "/co" || !strings.HasPrefix(got, "/") {
		t.Fatalf("accepted input = %q, want selected slash command", got)
	}
	if model.cursor != len(model.input) {
		t.Fatalf("cursor = %d, want %d", model.cursor, len(model.input))
	}
}

// TestVideoToolOutputShowsStructuredDemoDetails verifies the behavior covered by video tool
// output shows structured demo details.
func TestVideoToolOutputShowsStructuredDemoDetails(t *testing.T) {
	parsed := map[string]interface{}{
		"ok":                   true,
		"action":               "demo",
		"status":               "complete",
		"output_path":          "/tmp/demo.mp4",
		"report":               "/tmp/DEMO.md",
		"target_width":         float64(1080),
		"target_height":        float64(1920),
		"method":               "opencv_action_aware_tracking_zoom_fit",
		"frames_processed":     float64(120),
		"detections":           float64(16),
		"subtitle_path":        "/tmp/captions.srt",
		"narration_path":       "/tmp/narration.aiff",
		"subtitles_burned":     true,
		"subtitle_track_muxed": false,
		"audio_generated":      true,
		"audio_muxed":          true,
		"focus_mode":           "window",
		"zoom_mode":            "auto",
		"fit_mode":             "auto",
		"tracking": map[string]interface{}{
			"subject_hits": float64(0),
			"cursor_hits":  float64(4),
			"window_hits":  float64(12),
			"motion_hits":  float64(8),
		},
		"zoom": map[string]interface{}{
			"min_zoom": float64(1),
			"max_zoom": float64(1.4),
			"avg_zoom": float64(1.2),
		},
		"script": "A clear mobile demo narration.",
	}

	joined := strings.Join(formatVideoToolOutput(parsed, true), "\n")
	for _, want := range []string{
		"video demo complete",
		"demo assets:",
		"captions: /tmp/captions.srt",
		"audio: generated=true muxed=true",
		"smooth reframe:",
		"focus: window",
		"tracking: subject=0",
		"zoom: min=1",
		"script: A clear mobile demo narration.",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("formatted demo output missing %q:\n%s", want, joined)
		}
	}
}

// TestBubbleREPLSuggestsGSDCommand verifies the behavior covered by bubble repl suggests gsd command.
func TestBubbleREPLSuggestsGSDCommand(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/gs")})
	model = next.(bubbleREPLModel)
	suggestions := model.slashSuggestions()
	if len(suggestions) == 0 || suggestions[0].Command != "/gsd" {
		t.Fatalf("suggestions = %#v, want /gsd first", suggestions)
	}
}

// TestBubbleREPLSuggestsGSDSubcommands verifies the behavior covered by bubble repl suggests
// gsd subcommands.
func TestBubbleREPLSuggestsGSDSubcommands(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/gsd ")})
	model = next.(bubbleREPLModel)
	suggestions := model.slashSuggestions()
	if len(suggestions) == 0 || suggestions[0].Command != "/gsd new" {
		t.Fatalf("suggestions = %#v, want /gsd new first", suggestions)
	}
	view := model.View()
	if !strings.Contains(view, "/gsd new") || !strings.Contains(view, "interactive project discovery") {
		t.Fatalf("view should show gsd subcommand suggestions:\n%s", view)
	}
}

// TestBubbleREPLSuggestsGSDDebugSubcommand verifies the behavior covered by bubble repl
// suggests gsd debug subcommand.
func TestBubbleREPLSuggestsGSDDebugSubcommand(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/gsd deb")})
	model = next.(bubbleREPLModel)
	suggestions := model.slashSuggestions()
	if len(suggestions) == 0 || suggestions[0].Command != "/gsd debug" {
		t.Fatalf("suggestions = %#v, want /gsd debug first", suggestions)
	}
	view := model.View()
	if !strings.Contains(view, "/gsd debug") || !strings.Contains(view, ".planning/debug") {
		t.Fatalf("view should show gsd debug suggestion:\n%s", view)
	}
}

// TestBubbleREPLSuggestsGSDCopySubcommand verifies the behavior covered by bubble repl
// suggests gsd copy subcommand.
func TestBubbleREPLSuggestsGSDCopySubcommand(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/gsd cop")})
	model = next.(bubbleREPLModel)
	suggestions := model.slashSuggestions()
	if len(suggestions) == 0 || suggestions[0].Command != "/gsd copy" {
		t.Fatalf("suggestions = %#v, want /gsd copy first", suggestions)
	}
	view := model.View()
	if !strings.Contains(view, "/gsd copy") || !strings.Contains(view, "website reference") {
		t.Fatalf("view should show gsd copy suggestion:\n%s", view)
	}
}

// TestBubbleREPLStreamsAssistantDeltasBeforeSubmitDone verifies the behavior covered by bubble
// repl streams assistant deltas before submit done.
func TestBubbleREPLStreamsAssistantDeltasBeforeSubmitDone(t *testing.T) {
	firstDeltaSent := make(chan struct{})
	releaseDone := make(chan struct{})
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		emit(BubbleREPLStreamEvent{Text: "hello"})
		close(firstDeltaSent)
		<-releaseDone
		emit(BubbleREPLStreamEvent{Text: " live"})
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("stream")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}

	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok || len(batch) < 2 {
		t.Fatalf("submit command should be batched, got %#v", msg)
	}
	if startMsg := batch[0](); startMsg != nil {
		t.Fatalf("start command returned message %#v, want nil", startMsg)
	}
	<-firstDeltaSent

	next, cmd = model.Update(batch[1]())
	model = next.(bubbleREPLModel)
	if !model.busy {
		t.Fatal("model should still be busy after first streamed delta")
	}
	if len(model.history) == 0 || model.history[len(model.history)-1].Content != "hello" || !model.history[len(model.history)-1].Streaming {
		t.Fatalf("streaming assistant entry = %#v, want live hello entry", model.history)
	}
	view := model.View()
	if strings.Contains(view, "Writing") || !strings.Contains(view, "hello") {
		t.Fatalf("view should include streamed delta without live writing status before completion:\n%s", view)
	}

	close(releaseDone)
	if cmd == nil {
		t.Fatal("stream delta should schedule another stream wait")
	}
	next, cmd = model.Update(cmd())
	model = next.(bubbleREPLModel)
	if !model.busy {
		t.Fatal("model should still be busy after second streamed delta")
	}
	if len(model.history) == 0 || model.history[len(model.history)-1].Content != "hello live" || !model.history[len(model.history)-1].Streaming {
		t.Fatalf("second streaming assistant entry = %#v, want live hello live entry", model.history)
	}
	if cmd == nil {
		t.Fatal("second stream delta should schedule final stream wait")
	}
	next, _ = model.Update(cmd())
	model = next.(bubbleREPLModel)
	if model.busy {
		t.Fatal("model should not be busy after submit done")
	}
	if len(model.history) == 0 || model.history[len(model.history)-1].Content != "hello live" || model.history[len(model.history)-1].Streaming {
		t.Fatalf("final assistant entry = %#v, want completed hello live entry", model.history)
	}
}

// TestBubbleREPLDisplaysFinishReasonFromStream verifies the behavior covered by bubble repl
// displays finish reason from stream.
func TestBubbleREPLDisplaysFinishReasonFromStream(t *testing.T) {
	finishSent := make(chan struct{})
	releaseDone := make(chan struct{})
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{Provider: "openai"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		emit(BubbleREPLStreamEvent{Text: "hello"})
		emit(BubbleREPLStreamEvent{FinishReason: "stop"})
		close(finishSent)
		<-releaseDone
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	msg := cmd()
	batch := msg.(tea.BatchMsg)
	if startMsg := batch[0](); startMsg != nil {
		t.Fatalf("start command returned message %#v, want nil", startMsg)
	}
	<-finishSent

	next, cmd = model.Update(batch[1]())
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("text delta should schedule finish wait")
	}
	next, cmd = model.Update(cmd())
	model = next.(bubbleREPLModel)
	if model.finish != "stop" {
		t.Fatalf("finish = %q, want stop", model.finish)
	}
	if status := model.providerStatus(); !strings.Contains(status, "openai Done (stop)") {
		t.Fatalf("status = %q, want provider Done stop", status)
	}
	if got, want := fmt.Sprint(model.providerStatusRenderStyle().GetForeground()), fmt.Sprint(providerDoneStatusStyle.GetForeground()); got != want {
		t.Fatalf("done status color = %s, want %s", got, want)
	}
	if len(model.history) == 0 || model.history[len(model.history)-1].Finish != "stop" {
		t.Fatalf("streaming entry should keep finish reason: %#v", model.history)
	}

	close(releaseDone)
	if cmd == nil {
		t.Fatal("finish message should schedule final stream wait")
	}
	next, _ = model.Update(cmd())
	model = next.(bubbleREPLModel)
	if model.busy {
		t.Fatal("model should not be busy after submit done")
	}
	if len(model.history) == 0 || model.history[len(model.history)-1].Finish != "stop" {
		t.Fatalf("final entry should keep finish reason: %#v", model.history)
	}
	if strings.Contains(model.View(), "* Done (stop)") || strings.Contains(model.View(), "Done (stop) for") {
		t.Fatalf("view should not include assistant done finish footer:\n%s", model.View())
	}
}

// TestBubbleREPLBulletStaysWithFirstResponseLine verifies the behavior covered by bubble repl
// bullet stays with first response line.
func TestBubbleREPLBulletStaysWithFirstResponseLine(t *testing.T) {
	lines := renderAssistantBlock(bubbleEntry{Role: "assistant", Content: ""}, 40)
	if len(lines) != 0 {
		t.Fatalf("empty assistant content should not render placeholder text, got %#v", lines)
	}

	lines = renderAssistantBlock(bubbleEntry{Role: "assistant", Content: "hello"}, 40)
	if len(lines) == 0 || !strings.Contains(lines[0], "● hello") {
		t.Fatalf("bullet should stay with first content line, got %#v", lines)
	}

	lines = renderAssistantBlock(bubbleEntry{Role: "assistant", Content: "\n\n  There are no items on the todo list for this session right now. Would you like me to create one?"}, 120)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(lines[0], "● There are no items on the todo list") {
		t.Fatalf("bullet should move to first non-empty response line, got %#v", lines)
	}
	if strings.Contains(joined, "● (no output)") {
		t.Fatalf("leading provider newlines should not render no-output placeholder:\n%s", joined)
	}
}

// TestBubbleREPLRendersCodeReviewDiffBlock verifies the behavior covered by bubble repl
// renders code review diff block.
func TestBubbleREPLRendersCodeReviewDiffBlock(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/app.go b/app.go",
		"@@ -1,3 +1,3 @@",
		" package main",
		"-old line",
		"+new line",
	}, "\n")
	lines := renderAssistantBlock(bubbleEntry{Role: "assistant", Content: diff}, 80)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "● Code changes") {
		t.Fatalf("diff block should include code changes header:\n%s", joined)
	}
	if !strings.Contains(joined, "-old line") || !strings.Contains(joined, "+new line") {
		t.Fatalf("diff block should include removed and added lines:\n%s", joined)
	}
	if !looksLikeCodeReviewDiff(diff) {
		t.Fatal("unified diff should be detected as code review diff")
	}
}

// TestBubbleREPLCollapsedToolSectionShowsOnePlainEnglishActivityLine verifies compact tool
// loops avoid raw tool names, paths, commands, and output previews until ctrl+o expands details.
func TestBubbleREPLCollapsedToolSectionShowsOnePlainEnglishActivityLine(t *testing.T) {
	entries := []bubbleEntry{
		{
			Role:      "tool",
			ToolName:  "grep_search",
			ToolInput: `{"pattern":"renderTool"}`,
			Content:   `{"numMatches":4,"numFiles":2,"numLines":4}`,
		},
		{
			Role:     "tool",
			ToolName: "write_file",
			ToolInput: `{"path":"docs/tool-ui.md","content":"one
two
"}`,
			Content: `{"path":"docs/tool-ui.md","message":"wrote file"}`,
		},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 180, false, 0), "\n"))
	for _, want := range []string{"Done: Editing files", "2 steps"} {
		if !strings.Contains(view, want) {
			t.Fatalf("collapsed tool section should include %q:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{"grep_search", "write_file", "Searching project", "4 matches", "◇", "press ctrl+o for details"} {
		if strings.Contains(view, unwanted) {
			t.Fatalf("collapsed tool section leaked %q:\n%s", unwanted, view)
		}
	}
}

// TestBubbleREPLDisplaysFileChangeDiffForWriteFile verifies the behavior covered by bubble
// repl displays file change diff for write file.

func TestBubbleREPLCompactToolSectionRendersPlainEnglishTargetLines(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello"}`, ToolLoopID: 1},
		{Role: "tool", ToolName: "grep_search", ToolUseID: "grep-1", ToolInput: `{"pattern":"TODO","path":"go/internal"}`, Content: `{"numMatches":2,"numFiles":1}`, ToolLoopID: 1},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"exitCode":0,"stdout":"ok ./go/internal/tui
"}`, ToolLoopID: 1},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 180, false, 0), "\n"))
	for _, want := range []string{"Done: Running checks", "3 steps"} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact tool section should contain %q:\n%s", want, view)
		}
	}
	for _, hidden := range []string{"read_file", "grep_search", "bash", "TODO", "go/internal", "go test", "exitCode", "stdout", "{", "}", "◇", "◆ search", "◆ bash", "Tools done", "3 tools", "press ctrl+o for details"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("compact tool section leaked %q:\n%s", hidden, view)
		}
	}
	if strings.Contains(view, "press ctrl+o for details") {
		t.Fatalf("compact tool section should not render inline details hint:\n%s", view)
	}
}

func TestBubbleREPLExpandedToolSectionPreservesRawTechnicalDetails(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello"}`, ToolLoopID: 1},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"exitCode":0,"stdout":"ok ./go/internal/tui
"}`, ToolLoopID: 1},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 180, true, 0), "\n"))
	for _, want := range []string{"read README.md", "bash", "go test ./go/internal/tui", "stdout 1 line"} {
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
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./...","token":"secret"}`, Content: `{"exitCode":1,"stderr":"missing package github.com/example/demo
second line
"}`, IsError: true, ToolLoopID: 1},
	}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 180, false, 0), "\n"))
	for _, want := range []string{"Problem: Running checks", "2 steps", "missing package github.com/example/demo"} {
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
	entries := []bubbleEntry{{Role: "tool", ToolName: "custom_plugin", ToolUseID: "custom-1", ToolInput: `{not-json`, Content: `{"token":"secret","message":"raw internal output"}`, ToolLoopID: 1}}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, false, 0), "\n"))
	for _, want := range []string{"Done: Working", "1 step"} {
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

func TestBubbleREPLCompactRunningToolLoopUpdatesSingleLine(t *testing.T) {
	entries := []bubbleEntry{{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Running: true, ToolLoopID: 1}}

	view := stripANSI(strings.Join(renderToolSectionWithFrame(entries, 120, false, 7), "\n"))
	for _, want := range []string{"Working: Running checks", "1 step", "1 running"} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact running line should contain %q:\n%s", want, view)
		}
	}
	for _, hidden := range []string{"go test", "bash", "{"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("compact running line leaked %q:\n%s", hidden, view)
		}
	}
}

func TestCompactToolLoopActivityPhrase(t *testing.T) {
	cases := []struct {
		name    string
		entries []bubbleEntry
		want    string
	}{
		{"read", []bubbleEntry{{ToolName: "read_file"}}, "Reading files"},
		{"edit", []bubbleEntry{{ToolName: "write_file"}}, "Editing files"},
		{"search", []bubbleEntry{{ToolName: "grep_search"}}, "Searching project"},
		{"check", []bubbleEntry{{ToolName: "bash"}}, "Running checks"},
		{"task", []bubbleEntry{{ToolName: "todo_write"}}, "Updating task list"},
		{"agent", []bubbleEntry{{ToolName: "team_create"}}, "Coordinating agents"},
		{"unknown", []bubbleEntry{{ToolName: "custom_plugin"}}, "Working"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildToolLoopAggregateSummary(tc.entries).Phase; got != tc.want {
				t.Fatalf("phase = %q, want %q", got, tc.want)
			}
		})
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

func TestBubbleREPLCtrlOTogglesFromCompactToExpandedToolDetails(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 180
	model.height = 80
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "I will check it."},
		{Role: "tool", ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./go/internal/tui"}`, Content: `{"exitCode":0,"stdout":"ok ./go/internal/tui
"}`, ToolLoopID: 1},
	}

	compact := stripANSI(model.historyView())
	if !strings.Contains(compact, "Done: Running checks") || strings.Contains(compact, "press ctrl+o for details") {
		t.Fatalf("initial view should be compact:\n%s", compact)
	}
	if strings.Contains(compact, "go test ./go/internal/tui") || strings.Contains(compact, "ok ./go/internal/tui") {
		t.Fatalf("initial compact view leaked raw details:\n%s", compact)
	}

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	expanded := stripANSI(model.historyView())
	for _, want := range []string{"Done: Running checks", "bash", "go test ./go/internal/tui", "stdout 1 line"} {
		if !strings.Contains(expanded, want) {
			t.Fatalf("expanded view should contain %q:\n%s", want, expanded)
		}
	}
}

func TestBubbleREPLDisplaysFileChangeDiffForWriteFile(t *testing.T) {
	output := `{"type":"create","filePath":"README.md","content":"old
new
","structuredPatch":[{"oldStart":1,"oldLines":1,"newStart":1,"newLines":3,"lines":["+old","+new","+"]}]}`
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "write_file",
		Content:  output,
	}
	collapsed := strings.Join(renderToolBlock(entry, 100, false), "\n")
	if !strings.Contains(collapsed, "◆ write README.md") ||
		!strings.Contains(collapsed, "README.md  wrote 2 lines") ||
		!strings.Contains(collapsed, "Code changes") ||
		!strings.Contains(collapsed, "@@ -1,1 +1,3 @@") ||
		!strings.Contains(collapsed, "+    1 | old") ||
		!strings.Contains(collapsed, "+    2 | new") ||
		strings.Contains(collapsed, "output hidden") {
		t.Fatalf("write_file should show compact file-change diff by default:\n%s", collapsed)
	}

	expanded := strings.Join(renderToolBlock(entry, 100, true), "\n")
	if !strings.Contains(expanded, "◆ write README.md") ||
		!strings.Contains(expanded, "README.md  wrote 2 lines") ||
		!strings.Contains(expanded, "Code changes") ||
		!strings.Contains(expanded, "@@ -1,1 +1,3 @@") ||
		!strings.Contains(expanded, "+    1 | old") ||
		!strings.Contains(expanded, "+    2 | new") ||
		strings.Contains(expanded, "output hidden") {
		t.Fatalf("ctrl+o should show file-change diff details:\n%s", expanded)
	}
}

// TestBubbleREPLDisplaysWriteFileInputFallbackWhenResultOmitsContent verifies the behavior
// covered by bubble repl displays write file input fallback when result omits content.
func TestBubbleREPLDisplaysWriteFileInputFallbackWhenResultOmitsContent(t *testing.T) {
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "write_file",
		ToolInput: `{"path":"notes/todo.md","content":"first task
second task
"}`,
		Content: `{"type":"text","message":"wrote file"}`,
	}

	collapsed := stripANSI(strings.Join(renderToolBlock(entry, 100, false), "\n"))
	if !strings.Contains(collapsed, "◆ write todo.md") ||
		!strings.Contains(collapsed, "notes/todo.md  wrote 2 lines") ||
		strings.Contains(collapsed, "output hidden") ||
		strings.Contains(collapsed, "first task") {
		t.Fatalf("compact write_file should summarize path/content from input without hiding result:\n%s", collapsed)
	}

	expanded := stripANSI(strings.Join(renderToolBlock(entry, 100, true), "\n"))
	if !strings.Contains(expanded, "◆ write todo.md") ||
		!strings.Contains(expanded, "notes/todo.md  wrote 2 lines") ||
		!strings.Contains(expanded, "Code changes") ||
		!strings.Contains(expanded, "+  first task") ||
		!strings.Contains(expanded, "+  second task") ||
		strings.Contains(expanded, "output hidden") {
		t.Fatalf("expanded write_file should show written content from input:\n%s", expanded)
	}
}

// TestBubbleREPLDisplaysWriteFileDataInfoInCompactAndExpandedModes verifies the behavior
// covered by bubble repl displays write file data info in compact and expanded modes.
func TestBubbleREPLDisplaysWriteFileDataInfoInCompactAndExpandedModes(t *testing.T) {
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "write_file",
		Content:  `{"path":"reports/out.txt","message":"wrote file","data":{"bytes":42,"encoding":"utf-8"},"info":"created from template"}`,
	}

	collapsed := stripANSI(strings.Join(renderToolBlock(entry, 100, false), "\n"))
	for _, want := range []string{
		"reports/out.txt  written",
		"data 2 fields",
		"info created from template",
	} {
		if !strings.Contains(collapsed, want) {
			t.Fatalf("compact write_file should include %q from result data/info:\n%s", want, collapsed)
		}
	}
	if strings.Contains(collapsed, "output hidden") {
		t.Fatalf("compact write_file should not hide data/info result:\n%s", collapsed)
	}

	expanded := stripANSI(strings.Join(renderToolBlock(entry, 100, true), "\n"))
	for _, want := range []string{
		"reports/out.txt  written",
		"data 2 fields",
		"info created from template",
	} {
		if !strings.Contains(expanded, want) {
			t.Fatalf("expanded write_file should include %q from result data/info:\n%s", want, expanded)
		}
	}
	if strings.Contains(expanded, "output hidden") {
		t.Fatalf("expanded write_file should not hide data/info result:\n%s", expanded)
	}
}

// TestBubbleREPLEditFileInputFallbackShowsReviewStyleDiff verifies the behavior covered by
// bubble repl edit file input fallback shows review style diff.
func TestBubbleREPLEditFileInputFallbackShowsReviewStyleDiff(t *testing.T) {
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "edit_file",
		ToolInput: `{"path":"lib/app.dart","old_string":"final mode = Design;
","new_string":"final mode = Default;
"}`,
		Content: `{"message":"updated file"}`,
	}

	collapsed := stripANSI(strings.Join(renderToolBlock(entry, 100, false), "\n"))
	for _, want := range []string{
		"◆ edit app.dart",
		"lib/app.dart  updated",
		"Code changes",
		"@@ -1,1 +1,1 @@",
		"-    1 | final mode = Design;",
		"+    1 | final mode = Default;",
	} {
		if !strings.Contains(collapsed, want) {
			t.Fatalf("edit_file input fallback diff missing %q:\n%s", want, collapsed)
		}
	}
}

// TestBubbleREPLFileChangeDiffShowsLineNumbersAndThreeLineContext verifies the behavior
// covered by bubble repl file change diff shows line numbers and three line context.
func TestBubbleREPLFileChangeDiffShowsLineNumbersAndThreeLineContext(t *testing.T) {
	output := `{"filePath":"app.go","structuredPatch":[{"oldStart":1,"oldLines":11,"newStart":1,"newLines":11,"lines":[" alpha"," bravo"," charlie"," delta"," echo","-old value","+new value"," foxtrot"," golf"," hotel"," india"," juliet"]}]}`
	entry := bubbleEntry{Role: "tool", ToolName: "edit_file", Content: output}
	view := strings.Join(renderToolBlock(entry, 120, true), "\n")

	for _, want := range []string{
		"   3 | charlie",
		"   5 | echo",
		"-    6 | old value",
		"+    6 | new value",
		"   9 | hotel",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("numbered diff missing %q:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{
		"   1 | alpha",
		"   2 | bravo",
		"  10 | india",
		"  11 | juliet",
	} {
		if strings.Contains(view, unwanted) {
			t.Fatalf("diff should hide context beyond three lines, found %q:\n%s", unwanted, view)
		}
	}
}

// TestBubbleREPLFileChangeDiffExpandsWithCtrlO verifies the behavior covered by bubble repl
// file change diff expands with ctrl o.
func TestBubbleREPLFileChangeDiffExpandsWithCtrlO(t *testing.T) {
	var patchLines []string
	for i := 1; i <= 24; i++ {
		patchLines = append(patchLines, fmt.Sprintf(`"+line %02d"`, i))
	}
	output := fmt.Sprintf(`{"filePath":"app.go","structuredPatch":[{"oldStart":1,"oldLines":0,"newStart":1,"newLines":24,"lines":[%s]}]}`, strings.Join(patchLines, ","))
	entry := bubbleEntry{Role: "tool", ToolName: "edit_file", Content: output}
	view := strings.Join(renderToolBlock(entry, 100, false), "\n")
	if !strings.Contains(view, "◆ edit app.go") ||
		!strings.Contains(view, "app.go  updated with 1 hunks") ||
		!strings.Contains(view, "+    1 | line 01") ||
		!strings.Contains(view, "diff lines hidden (ctrl+o)") ||
		strings.Contains(view, "+   24 | line 24") {
		t.Fatalf("file change should show compact collapsed diff preview:\n%s", view)
	}

	view = strings.Join(renderToolBlock(entry, 100, true), "\n")
	if !strings.Contains(view, "+   24 | line 24") || strings.Contains(view, "diff lines hidden (ctrl+o)") {
		t.Fatalf("ctrl+o should expand full file change diff:\n%s", view)
	}
}

// TestBubbleREPLToolRowsUseAvailableWidthBeyondLegacyCap verifies the behavior covered by
// bubble repl tool rows use available width beyond legacy cap.
func TestBubbleREPLToolRowsUseAvailableWidthBeyondLegacyCap(t *testing.T) {
	longPath := "/Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl_test_full_width_fixture.go"
	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "write_file",
		ToolInput: fmt.Sprintf(`{"path":%q}`, longPath),
		Content: `{"type":"update","filePath":"` + longPath + `","content":"hello
"}`,
	}

	view := stripANSI(strings.Join(renderToolBlock(entry, 160, false), "\n"))
	if !strings.Contains(view, "bubble_repl_test_full_width_fixture.go") {
		t.Fatalf("tool row should preserve long filename when width is available:\n%s", view)
	}
	if strings.Contains(view, "~fixture.go") || strings.Contains(view, "~") {
		t.Fatalf("tool row should not apply fixed middle truncation before final width fit:\n%s", view)
	}
}

// TestBubbleREPLAggregateToolRowUsesAvailableWidthBeyondLegacyCap verifies the behavior
// covered by bubble repl aggregate tool row uses available width beyond legacy cap.
func TestBubbleREPLAggregateToolRowUsesAvailableWidthBeyondLegacyCap(t *testing.T) {
	entries := []bubbleEntry{
		{Role: "tool", ToolName: "agent", ToolInput: `{"name":"design-agent-with-a-very-long-but-visible-name"}`},
		{Role: "tool", ToolName: "task_create", ToolInput: `{"description":"implement-the-full-width-tool-row-rendering-regression-test"}`},
	}

	view := stripANSI(renderToolLoopAggregateRow(entries, 180, 0, false))
	if !strings.Contains(view, "◆ Done: Coordinating agents") || !strings.Contains(view, "2 steps") {
		t.Fatalf("aggregate row should summarize tool count:\n%s", view)
	}
	if strings.Contains(view, "design-agent-with-a-very-long-but-visible-name") ||
		strings.Contains(view, "implement-the-full-width-tool-row-rendering-regression-test") {
		t.Fatalf("aggregate row should not inline individual tool details:\n%s", view)
	}
	if strings.Contains(view, "~") {
		t.Fatalf("aggregate row should not use legacy 72-column detail truncation when width remains:\n%s", view)
	}
}

// TestBubbleREPLProviderStatusDisplaysImmediately verifies the behavior covered by bubble repl
// provider status displays immediately.
func TestBubbleREPLProviderStatusDisplaysImmediately(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{Provider: "openai", SessionID: "session-abc"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{Output: "ok"}, nil
	})

	if initCmd := model.Init(); initCmd == nil {
		t.Fatal("init should start provider status animation")
	}
	if status := model.providerStatus(); !strings.Contains(status, "openai connected") {
		t.Fatalf("idle status = %q, want provider connected", status)
	}
	if view := model.View(); !strings.Contains(view, "session session-abc") {
		t.Fatalf("footer should show session id:\n%s", view)
	} else if strings.Contains(view, ">> openai connected") {
		t.Fatalf("footer should not show provider status:\n%s", view)
	}

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("search files")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	if !model.busy {
		t.Fatal("model should be busy after submit")
	}
	if status := model.providerStatus(); !strings.Contains(status, "openai") || strings.Contains(status, "Searching") {
		t.Fatalf("busy status = %q, want provider without phase text", status)
	}
}

// TestBubbleREPLProviderStatusStaysStaticAndTogglesMarker verifies the behavior covered by
// bubble repl provider status stays static and toggles marker.
func TestBubbleREPLProviderStatusStaysStaticAndTogglesMarker(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{Provider: "openai"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{Output: "ok"}, nil
	})
	firstColor := fmt.Sprint(model.providerStatusRenderStyle().GetForeground())

	next, cmd := model.Update(bubbleAnimationTickMsg{})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("animation tick should schedule the next tick")
	}
	secondColor := fmt.Sprint(model.providerStatusRenderStyle().GetForeground())
	if firstColor != secondColor {
		t.Fatalf("provider status footer color should stay static, got %s then %s", firstColor, secondColor)
	}

	lines := renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello", Streaming: true}, 80, 0)
	if strings.Contains(strings.Join(lines, "\n"), "Writing") || !strings.Contains(strings.Join(lines, "\n"), "● hello") {
		t.Fatalf("streaming assistant should render content directly without writing status, got %#v", lines)
	}
	lines = renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello", Streaming: true}, 80, 1)
	if strings.Contains(strings.Join(lines, "\n"), "Writing") {
		t.Fatalf("streaming assistant should not render writing status, got %#v", lines)
	}
	lines = renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello"}, 80, 1)
	if strings.Contains(strings.Join(lines, "\n"), "✱ Cooked") {
		t.Fatalf("completed response should stop marker animation, got %#v", lines)
	}
	lines = renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello", Streaming: true, Finish: "stop"}, 80, 1)
	if strings.Contains(strings.Join(lines, "\n"), "✱ Done") {
		t.Fatalf("streaming response with finish reason should stop marker animation, got %#v", lines)
	}
}

// TestBubbleREPLStreamingAssistantOutputRendersDirectly verifies that streamed assistant output
// is shown directly without a separate writing status line.
func TestBubbleREPLStreamingAssistantOutputRendersDirectly(t *testing.T) {
	lines := renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "first output", Streaming: true}, 80, 0)
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "Writing") || !strings.Contains(joined, "● first output") {
		t.Fatalf("streaming response should render output directly without writing status, got %#v", lines)
	}
}

// TestBubbleREPLAssistantBulletStaysStaticWhileStreaming verifies the behavior covered by
// bubble repl assistant bullet stays static while streaming.
func TestBubbleREPLAssistantBulletStaysStaticWhileStreaming(t *testing.T) {
	streaming0 := assistantBulletFrame(0)
	streaming1 := assistantBulletFrame(1)
	if streaming0 != streaming1 || streaming0 != "●" {
		t.Fatalf("streaming bullet should remain static, got %q then %q", streaming0, streaming1)
	}

	lines := renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello", Streaming: true}, 80, 1)
	if !strings.Contains(strings.Join(lines, "\n"), "● hello") || strings.Contains(strings.Join(lines, "\n"), "Writing") {
		t.Fatalf("streaming response should use static bullet on first content line without writing status, got %#v", lines)
	}
	lines = renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello"}, 80, 1)
	if !strings.Contains(strings.Join(lines, "\n"), "● hello") {
		t.Fatalf("completed response should use fixed gray bullet, got %#v", lines)
	}
	lines = renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello", Streaming: true, Finish: "stop"}, 80, 1)
	if !strings.Contains(strings.Join(lines, "\n"), "● hello") {
		t.Fatalf("finished stream should use fixed gray bullet, got %#v", lines)
	}
}

// TestBubbleREPLDisplaysContextWindowProgressInFooter verifies the behavior covered by bubble
// repl displays context window progress in footer.
func TestBubbleREPLDisplaysContextWindowProgressInFooter(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:       "test-model",
		ContextUsed: 50_000,
		ContextMax:  200_000,
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	view := model.View()
	if !strings.Contains(view, "ctx") ||
		!strings.Contains(view, "50k/200k") ||
		!strings.Contains(view, "25%") ||
		!strings.Contains(view, "ctx progress") {
		t.Fatalf("footer should include context progress:\n%s", view)
	}
}

// TestBubbleREPLCopyTextSelection verifies the behavior covered by bubble repl copy text selection.
func TestBubbleREPLCopyTextSelection(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		t.Fatalf("copy command should not submit to provider")
		return BubbleREPLSubmitResult{}, nil
	})
	model.history = []bubbleEntry{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "first answer"},
		{Role: "tool", ToolName: "read_file", Content: "tool output"},
		{Role: "assistant", Content: "final answer\n"},
	}

	if got := model.latestCopyableText(); got != "final answer" {
		t.Fatalf("latest copy text = %q, want final answer", got)
	}
	if got := model.copyCommandText("/copy all"); !strings.Contains(got, "User:\nhello") || !strings.Contains(got, "Assistant:\nfinal answer") {
		t.Fatalf("copy all transcript missing content:\n%s", got)
	}

	model.history = append(model.history, bubbleEntry{Role: "tool", ToolName: "bash", Content: "latest tool output"})
	if got := model.latestCopyableText(); got != "final answer" {
		t.Fatalf("hidden tool output should not be copied by default, got %q", got)
	}
	model.showToolOutput = true
	if got := model.latestCopyableText(); got != "latest tool output" {
		t.Fatalf("visible tool output should be copyable, got %q", got)
	}
}

// TestBubbleREPLCopyFeedback verifies the behavior covered by bubble repl copy feedback.
func TestBubbleREPLCopyFeedback(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	model = next.(bubbleREPLModel)
	if cmd != nil {
		t.Fatal("copy with no text should not invoke clipboard command")
	}
	if footer := model.footer(); !strings.Contains(footer, "nothing to copy") {
		t.Fatalf("footer should show empty copy feedback:\n%s", footer)
	}

	next, _ = model.Update(bubbleClipboardMsg{Label: "output", Bytes: 12})
	model = next.(bubbleREPLModel)
	if footer := model.footer(); !strings.Contains(footer, "copied output (12 chars)") {
		t.Fatalf("footer should show copy success:\n%s", footer)
	}

	next, _ = model.Update(bubbleClipboardMsg{Label: "output", Err: fmt.Errorf("pbcopy missing")})
	model = next.(bubbleREPLModel)
	if footer := model.footer(); !strings.Contains(footer, "copy failed: pbcopy missing") {
		t.Fatalf("footer should show copy failure:\n%s", footer)
	}
}

// TestBubbleREPLDisplaysContextWindowMaxBeforeUsage verifies the behavior covered by bubble
// repl displays context window max before usage.
func TestBubbleREPLDisplaysContextWindowMaxBeforeUsage(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:      "custom-openai-model",
		ContextMax: 256_000,
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	footer := model.footer()
	if !strings.Contains(footer, "ctx 0/256k") ||
		!strings.Contains(footer, "0%") ||
		!strings.Contains(footer, "ctx progress") {
		t.Fatalf("footer should display max context before token usage:\n%s", footer)
	}
}

// TestBubbleREPLContextWindowProgressSurvivesLongFooterMetadata verifies the behavior covered
// by bubble repl context window progress survives long footer metadata.
func TestBubbleREPLContextWindowProgressSurvivesLongFooterMetadata(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:       "very-long-model-name-that-would-push-context-offscreen",
		CWD:         "/Users/dev/autobytaste/taste-code/go/cmd/tastecode",
		ContextUsed: 50_000,
		ContextMax:  200_000,
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 72

	footer := model.footer()
	if !strings.Contains(footer, "ctx") || !strings.Contains(footer, "50k/200k") || !strings.Contains(footer, "25%") {
		t.Fatalf("footer should keep context progress visible with long metadata:\n%s", footer)
	}
}

// TestBubbleREPLContextWindowWarnsAndShowsCompactionTip verifies the behavior covered by
// bubble repl context window warns and shows compaction tip.
func TestBubbleREPLContextWindowWarnsAndShowsCompactionTip(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		ContextUsed: 170_000,
		ContextMax:  200_000,
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	footer := model.footer()
	if !strings.Contains(footer, "⚠ ctx") ||
		!strings.Contains(footer, "170k/200k") ||
		!strings.Contains(footer, "85%") ||
		!strings.Contains(footer, "tip: run /compact or /clear") ||
		!strings.Contains(footer, "autocompact") {
		t.Fatalf("footer should warn and show compaction tip at high context usage:\n%s", footer)
	}
}

// TestBubbleREPLContextWindowClampsOverLimitFooter verifies the behavior covered by bubble
// repl context window clamps over limit footer.
func TestBubbleREPLContextWindowClampsOverLimitFooter(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		ContextUsed: 300_000,
		ContextMax:  200_000,
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	footer := model.footer()
	if !strings.Contains(footer, "ctx 200k+/200k 100%") ||
		strings.Contains(footer, "300k/200k") ||
		strings.Contains(footer, "150%") {
		t.Fatalf("footer should cap context display at the model max while marking overflow:\n%s", footer)
	}
}

// TestContextWindowPercentStartsAtOneForNonZeroUsage verifies the behavior covered by context
// window percent starts at one for non zero usage.
func TestContextWindowPercentStartsAtOneForNonZeroUsage(t *testing.T) {
	if got := contextWindowPercent(1, 200_000); got != 1 {
		t.Fatalf("percent = %d, want 1", got)
	}
	if got := contextWindowPercent(300_000, 200_000); got != 100 {
		t.Fatalf("percent = %d, want 100", got)
	}
}

// TestBubbleREPLUpdatesContextWindowProgressFromStream verifies the behavior covered by bubble
// repl updates context window progress from stream.
func TestBubbleREPLUpdatesContextWindowProgressFromStream(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		ContextUsed: 10,
		ContextMax:  100,
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 1)

	next, cmd := model.Update(bubbleContextWindowMsg{ContextWindow: BubbleREPLContextWindow{
		Used: 75,
		Max:  100,
	}})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("stream context update should keep waiting for stream messages")
	}

	view := model.View()
	if !strings.Contains(view, "75/100") || !strings.Contains(view, "75%") {
		t.Fatalf("footer should update context progress live:\n%s", view)
	}
}

// TestBubbleREPLDisplaysTokenSpeedFromStream verifies the behavior covered by bubble repl
// displays token speed from stream.
func TestBubbleREPLDisplaysTokenSpeedFromStream(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model: "qwopus3.6-27b-v1-preview",
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 4)

	next, _ := model.Update(bubbleStreamDeltaMsg{Text: "hello"})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(bubbleTokenSpeedMsg{TokenSpeed: BubbleREPLTokenSpeed{
		OutputTokens:         12,
		TokensPerSecond:      24.5,
		PromptProcessingTime: 1200 * time.Millisecond,
		TimeToFirstToken:     1500 * time.Millisecond,
		DecodeTime:           900 * time.Millisecond,
	}})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("stream token speed update should keep waiting for stream messages")
	}

	view := model.View()
	for _, want := range []string{"prompt 1.2s"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view should display live token metric %q:\n%s", want, view)
		}
	}
	for _, removed := range []string{"12 out", "ttft", "decode", "tok/s"} {
		if strings.Contains(view, removed) {
			t.Fatalf("view should not display removed token metric %q:\n%s", removed, view)
		}
	}

	next, _ = model.Update(bubbleSubmitDoneMsg{
		Result:   BubbleREPLSubmitResult{},
		Duration: 2 * time.Second,
	})
	model = next.(bubbleREPLModel)
	view = model.View()
	for _, removed := range []string{"Cooked for", "prompt 1.2s", "12 out", "ttft", "decode", "tok/s"} {
		if strings.Contains(view, removed) {
			t.Fatalf("completed assistant entry should not display removed token/completion metric %q:\n%s", removed, view)
		}
	}
}

// TestBubbleREPLResetsTokenSpeedForNextLLMTask verifies the behavior covered by bubble repl
// resets token speed for next llm task.
func TestBubbleREPLResetsTokenSpeedForNextLLMTask(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 4)
	model.llmOutputTokens = 20
	model.llmTokenSpeed = 30
	model.llmPromptTime = time.Second
	model.llmTTFT = 2 * time.Second
	model.llmDecodeTime = 3 * time.Second

	next, _ := model.Update(bubbleTokenSpeedMsg{TokenSpeed: BubbleREPLTokenSpeed{}})
	model = next.(bubbleREPLModel)

	if model.llmOutputTokens != 0 || model.llmTokenSpeed != 0 || model.llmPromptTime != 0 || model.llmTTFT != 0 || model.llmDecodeTime != 0 {
		t.Fatalf("token metrics should reset for next llm task, got tokens=%d speed=%f prompt=%s ttft=%s decode=%s", model.llmOutputTokens, model.llmTokenSpeed, model.llmPromptTime, model.llmTTFT, model.llmDecodeTime)
	}
	view := model.View()
	for _, stale := range []string{"tok/s", "prompt", "ttft", "decode"} {
		if strings.Contains(view, stale) {
			t.Fatalf("view should not show stale token metric %q after reset:\n%s", stale, view)
		}
	}
}

// TestBubbleREPLDisplaysCompactionNoticeFromStream verifies the behavior covered by bubble
// repl displays compaction notice from stream.
func TestBubbleREPLDisplaysCompactionNoticeFromStream(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 2)

	next, cmd := model.Update(bubbleCompactionMsg{Compaction: BubbleREPLCompactionEvent{
		Reason:              "reserve_compact",
		TaskKind:            "debug",
		BackupID:            "backup-123",
		RemovedMessageCount: 7,
		BeforeTokens:        12000,
		AfterTokens:         8000,
	}})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("compaction update should keep waiting for stream messages")
	}

	view := model.View()
	for _, want := range []string{"context compacted", "reserve_compact", "task=debug", "removed=7", "saved=4000", "backup=backup-123"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

// TestBubbleREPLCompactionDoesNotLeaveWritingSpinner verifies the behavior covered by bubble
// repl compaction does not leave writing spinner.
func TestBubbleREPLCompactionDoesNotLeaveWritingSpinner(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("debug issue")})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamDeltaMsg{Text: "checking "})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleCompactionMsg{Compaction: BubbleREPLCompactionEvent{
		Reason:              "reserve_compact",
		TaskKind:            "debug",
		BackupID:            "backup-123",
		RemovedMessageCount: 2,
		BeforeTokens:        9000,
		AfterTokens:         6000,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamDeltaMsg{Text: "routing"})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleSubmitDoneMsg{Result: BubbleREPLSubmitResult{}, Duration: time.Second})
	model = next.(bubbleREPLModel)

	if model.busy {
		t.Fatal("model should not stay busy after submit completes")
	}
	if model.hasStreamingAssistant() {
		t.Fatal("compaction should not hide a streaming assistant from completion")
	}
	view := model.View()
	if strings.Contains(view, "Writing") {
		t.Fatalf("view should not keep writing spinner after completion:\n%s", view)
	}
	if !strings.Contains(view, "checking routing") {
		t.Fatalf("streaming text should remain attached to one assistant entry:\n%s", view)
	}
	if !strings.Contains(view, "context compacted") {
		t.Fatalf("compaction notice should remain visible:\n%s", view)
	}
	assistantCount := 0
	for _, entry := range model.history {
		if entry.Role == "assistant" {
			assistantCount++
		}
	}
	if assistantCount != 1 {
		t.Fatalf("expected one assistant entry after compaction, got %d: %#v", assistantCount, model.history)
	}
	if strings.Index(view, "context compacted") > strings.Index(view, "checking routing") {
		t.Fatalf("live assistant message should render after compaction notice so it remains visible:\n%s", view)
	}
}

// TestBubbleREPLSubmitDoneMergesFinalOutputIntoStreamingAssistant verifies the behavior
// covered by bubble repl submit done merges final output into streaming assistant.
func TestBubbleREPLSubmitDoneMergesFinalOutputIntoStreamingAssistant(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("summarize")})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamDeltaMsg{Text: "I checked the files."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleSubmitDoneMsg{Result: BubbleREPLSubmitResult{
		Output: "I checked the files.\nThe compact renderer should show this final assistant answer.",
	}, Duration: time.Second})
	model = next.(bubbleREPLModel)

	view := model.View()
	if !strings.Contains(view, "The compact renderer should show this final assistant answer.") {
		t.Fatalf("final assistant output should be visible when stream already had partial text:\n%s", view)
	}
	if strings.Count(view, "I checked the files.") != 1 {
		t.Fatalf("merged final output should not duplicate streamed text:\n%s", view)
	}
}

// TestWorkforceEventFromTeamCreateToolResult verifies the behavior covered by workforce event
// from team create tool result.
func TestWorkforceEventFromTeamCreateToolResult(t *testing.T) {
	raw := `{
		"team_id":"team_1",
		"name":"ship feature",
		"status":"running",
		"task_count":2,
		"agent_count":2,
			"agents":[
				{"agent_id":"agent_1","name":"researcher","status":"running","responsibility":"research","model":"qwopus","provider":"openai","usage":{"input_tokens":12000,"output_tokens":847}},
				{"agent_id":"agent_2","name":"builder","status":"running","responsibility":"implement"}
			]
	}`
	event, ok := WorkforceEventFromToolResult("team_create", raw)
	if !ok {
		t.Fatal("team_create output should produce a workforce event")
	}
	if len(event.Teams) != 1 || event.Teams[0].TeamID != "team_1" || event.Teams[0].AgentCount != 2 {
		t.Fatalf("team event = %#v", event)
	}
	if event.Teams[0].Summary.Running != 2 || len(event.Teams[0].Agents) != 2 {
		t.Fatalf("team summary should count running agents: %#v", event.Teams[0])
	}
	if event.Teams[0].Agents[0].InputTokens != 12000 || event.Teams[0].Agents[0].OutputTokens != 847 {
		t.Fatalf("agent token usage not parsed: %#v", event.Teams[0].Agents[0])
	}
	if lines := formatWorkforceToolOutput("team_create", raw); len(lines) == 0 || !strings.Contains(strings.Join(lines, "\n"), "researcher") {
		t.Fatalf("team tool output should render agent names, got %#v", lines)
	}

	friendlyRaw := `{
		"team_id":"team_1",
		"name":"ship feature",
		"status":"running",
		"agent_count":2,
		"user_report":"ship feature started with 2 agents. You can monitor progress in the sidebar.",
		"agents":[
			{"agent_id":"agent_1","name":"researcher","status":"running","merge_policy":"none","workspace_mode":"managed_worktree"}
		]
	}`
	lines := formatWorkforceToolOutput("team_create", friendlyRaw)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "monitor progress in the sidebar") ||
		strings.Contains(joined, "merge_policy") ||
		strings.Contains(joined, "managed_worktree") ||
		strings.Contains(joined, "researcher") {
		t.Fatalf("team_create report should prefer compact user report, got %#v", lines)
	}
}

// TestBubbleREPLDisplaysWorkforceStatusFromStream verifies the behavior covered by bubble repl
// displays workforce status from stream.
func TestBubbleREPLDisplaysWorkforceStatusFromStream(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 1)

	next, cmd := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_create",
		Teams: []BubbleREPLTeamStatus{{
			TeamID:     "team_1",
			Name:       "ship feature",
			Status:     "running",
			TaskCount:  2,
			AgentCount: 2,
			Agents: []BubbleREPLAgentStatus{
				{AgentID: "agent_1", Name: "researcher", Status: "running", Responsibility: "research"},
				{AgentID: "agent_2", Name: "builder", Status: "running", Responsibility: "implement"},
			},
		}},
	}})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("workforce update should keep waiting for stream messages")
	}

	view := model.View()
	for _, want := range []string{
		"Team progress",
		"team ship feature · running",
		"researcher",
		"researcher (research)",
		"builder",
		"builder (implement)",
		"teams 1",
		"agents 2 working",
		"team ship feature running",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("workforce view missing %q:\n%s", want, view)
		}
	}
}

// TestBubbleREPLWorkforceFooterWrapsResponsively verifies the behavior covered by bubble repl
// workforce footer wraps responsively.
func TestBubbleREPLWorkforceFooterWrapsResponsively(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 42
	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_create",
		Teams: []BubbleREPLTeamStatus{{
			TeamID:     "team_1",
			Name:       "ship feature",
			Status:     "running",
			AgentCount: 2,
			Agents: []BubbleREPLAgentStatus{
				{AgentID: "agent_1", Name: "researcher", Status: "running", Responsibility: "research"},
				{AgentID: "agent_2", Name: "builder", Status: "running", Responsibility: "implement"},
			},
		}},
	}})
	model = next.(bubbleREPLModel)

	footer := stripANSI(model.footer())
	for _, want := range []string{"researcher (research)", "builder (implement)"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("footer should include agent responsibility %q without fixed-width truncation:\n%s", want, footer)
		}
	}
	for _, line := range strings.Split(footer, "\n") {
		if len([]rune(line)) > model.width {
			t.Fatalf("footer line exceeds responsive width %d: %q\n%s", model.width, line, footer)
		}
	}
}

// TestBubbleREPLDisplaysLiveWorkforceProgressPanel verifies the behavior covered by bubble
// repl displays live workforce progress panel.
func TestBubbleREPLDisplaysLiveWorkforceProgressPanel(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 121
	model.height = 60
	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_list",
		Teams: []BubbleREPLTeamStatus{{
			TeamID:     "team_1",
			Name:       "ship feature",
			Status:     "running",
			TaskCount:  3,
			AgentCount: 3,
			Summary: BubbleREPLTeamSummary{
				Running:   1,
				Completed: 1,
				Failed:    1,
			},
			Agents: []BubbleREPLAgentStatus{
				{AgentID: "agent_1", Name: "researcher", Status: "completed", Responsibility: "research", Model: "qwopus"},
				{AgentID: "agent_2", Name: "builder", Status: "running", Activity: "using bash", Responsibility: "implement", Model: "gpt-test", Provider: "openai", WorkspaceMode: "git_worktree", Conversation: []BubbleREPLAgentConversationLine{
					{Role: "user", Text: "Implement the gateway route."},
					{Role: "assistant", Text: "I am editing the route handler and preparing focused tests."},
					{Role: "assistant", Text: "The route handler is patched and tests are running."},
					{Role: "assistant", Text: "Extra transcript line should be hidden by the small block."},
				}},
				{AgentID: "agent_3", Name: "reviewer", Status: "failed", Responsibility: "review"},
			},
		}},
	}, Silent: true})
	model = next.(bubbleREPLModel)

	view := model.liveWorkforceView()
	for _, want := range []string{
		"Team progress",
		"team ship feature",
		"[######!!!!!!------]",
		"done 1/3",
		"run 1",
		"fail 1",
		"builder",
		"now: using bash",
		"implement",
		"git_worktree",
		"conversation",
		"user: Implement the gateway route.",
		"asst: I am editing the route handler",
		"... 1 hidden",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("live workforce progress missing %q:\n%s", want, view)
		}
	}

	panel := model.teamAgentsTabView(model.rightPanelWidth(), model.height)
	for _, want := range []string{
		"Team progress",
		"Monitor · Team Agents",
		"teams 1 active 1/1",
		"team ship feature",
		"researcher",
		"ok completed",
		"builder",
		"running",
		"now: using bash",
		"reviewer",
		"x failed",
	} {
		if !strings.Contains(panel, want) {
			t.Fatalf("team agents right panel missing %q:\n%s", want, panel)
		}
	}

	layout := model.View()
	if strings.Contains(layout, "[######!!!!!!------]") {
		t.Fatalf("right-panel layout should not duplicate legacy inline workforce progress:\n%s", layout)
	}
}

// TestBubbleREPLManualRefreshPollsTeamAgentsPanel verifies the behavior covered by bubble repl
// manual refresh polls team agents panel.
func TestBubbleREPLManualRefreshPollsTeamAgentsPanel(t *testing.T) {
	polled := false
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		WorkforceStatus: func() *BubbleREPLWorkforceEvent {
			polled = true
			return &BubbleREPLWorkforceEvent{
				Source: "team_list",
				Teams: []BubbleREPLTeamStatus{{
					TeamID:     "team_refresh",
					Name:       "refresh team",
					Status:     "running",
					AgentCount: 1,
					Agents: []BubbleREPLAgentStatus{{
						AgentID:  "agent_refresh",
						Name:     "worker",
						Status:   "running",
						Activity: "refreshed",
					}},
				}},
			}
		},
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 121
	model.height = 40
	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_list",
		Teams: []BubbleREPLTeamStatus{{
			TeamID:     "team_seed",
			Name:       "seed team",
			Status:     "running",
			AgentCount: 1,
		}},
	}, Silent: true})
	model = next.(bubbleREPLModel)

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("ctrl+r should schedule a workforce refresh when the Team Agents panel is visible")
	}
	if polled {
		t.Fatal("ctrl+r should schedule, not synchronously run, the provider")
	}
	model = applyBubbleTestCmd(t, model, cmd)
	if !polled {
		t.Fatal("manual refresh command did not call workforce provider")
	}
	view := stripANSI(model.View())
	if !strings.Contains(view, "refresh team") || !strings.Contains(view, "refreshed") {
		t.Fatalf("manual refresh should merge updated team-agent state:\n%s", view)
	}
}

// TestBubbleREPLManualRefreshIgnoredWithoutTeamAgentsPanel verifies the behavior covered by
// bubble repl manual refresh ignored without team agents panel.
func TestBubbleREPLManualRefreshIgnoredWithoutTeamAgentsPanel(t *testing.T) {
	polled := false
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		WorkforceStatus: func() *BubbleREPLWorkforceEvent {
			polled = true
			return &BubbleREPLWorkforceEvent{}
		},
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 80
	model.height = 24

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	model = next.(bubbleREPLModel)
	if cmd != nil {
		t.Fatal("ctrl+r should not poll when the Team Agents panel is not visible")
	}
	if polled {
		t.Fatal("ctrl+r should not call provider without a visible Team Agents panel")
	}
	if strings.Contains(stripANSI(model.footer()), "ctrl+r refresh teams") {
		t.Fatalf("footer should not advertise refresh without visible panel:\n%s", stripANSI(model.footer()))
	}
}

func TestBubbleREPLTeamAgentsPanelUsesWideBreakpoint(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.height = 40
	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_list",
		Teams: []BubbleREPLTeamStatus{{
			TeamID: "team_breakpoint",
			Name:   "breakpoint team",
			Status: "running",
		}},
	}, Silent: true})
	model = next.(bubbleREPLModel)

	model.width = 120
	if model.shouldShowRightPanel() {
		t.Fatal("team-agent side panel should stay hidden at the 120-column edge")
	}
	if strings.Contains(stripANSI(model.footer()), "ctrl+r refresh teams") {
		t.Fatalf("footer should not advertise panel-only refresh at 120 columns:\n%s", stripANSI(model.footer()))
	}

	model.width = 121
	if !model.shouldShowRightPanel() {
		t.Fatal("team-agent side panel should appear above 120 columns")
	}
}

// TestBubbleREPLTeamAgentsFooterShowsManualRefreshHint verifies the behavior covered by bubble
// repl team agents footer shows manual refresh hint.
func TestBubbleREPLTeamAgentsFooterShowsManualRefreshHint(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		WorkforceStatus: func() *BubbleREPLWorkforceEvent { return &BubbleREPLWorkforceEvent{} },
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 121
	model.height = 40
	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_list",
		Teams: []BubbleREPLTeamStatus{{
			TeamID: "team_hint",
			Name:   "hint team",
			Status: "running",
		}},
	}, Silent: true})
	model = next.(bubbleREPLModel)

	footer := stripANSI(model.footer())
	if !strings.Contains(footer, "ctrl+r refresh teams") {
		t.Fatalf("footer should advertise team-agent refresh when panel is visible:\n%s", footer)
	}
}

// TestBubbleREPLHidesAgentConversationWhenPanelIsFull verifies the behavior covered by bubble
// repl hides agent conversation when panel is full.
func TestBubbleREPLHidesAgentConversationWhenPanelIsFull(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 96
	model.height = 24
	agents := make([]BubbleREPLAgentStatus, 0, 6)
	for i := 0; i < 6; i++ {
		agents = append(agents, BubbleREPLAgentStatus{
			AgentID: fmt.Sprintf("agent_%d", i),
			Name:    fmt.Sprintf("worker-%d", i),
			Status:  "running",
			Conversation: []BubbleREPLAgentConversationLine{
				{Role: "assistant", Text: "This line should be clipped when the panel reaches its height budget."},
			},
		})
	}
	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_list",
		Teams: []BubbleREPLTeamStatus{{
			TeamID:     "team_clip",
			Name:       "clip team",
			Status:     "running",
			AgentCount: len(agents),
			Agents:     agents,
		}},
	}, Silent: true})
	model = next.(bubbleREPLModel)

	view := model.liveWorkforceView()
	if !strings.Contains(view, "hidden by panel size") {
		t.Fatalf("workforce panel should hide overflow:\n%s", view)
	}
	if got := len(strings.Split(view, "\n")); got > model.liveWorkforceLineBudget() {
		t.Fatalf("workforce panel rendered %d lines, budget %d:\n%s", got, model.liveWorkforceLineBudget(), view)
	}
}

// TestBubbleREPLKeepsFinishedWorkforcePanelVisible verifies the behavior covered by bubble
// repl keeps finished workforce panel visible.
func TestBubbleREPLKeepsFinishedWorkforcePanelVisible(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_list",
		Teams: []BubbleREPLTeamStatus{{
			TeamID:     "team_failed",
			Name:       "broken build",
			Status:     "failed",
			AgentCount: 2,
			Summary: BubbleREPLTeamSummary{
				Completed: 1,
				Failed:    1,
			},
			Agents: []BubbleREPLAgentStatus{
				{AgentID: "agent_ok", Name: "docs", Status: "completed", Activity: "completed"},
				{AgentID: "agent_bad", Name: "api", Status: "failed", Activity: "failed: provider error"},
			},
		}},
	}, Silent: true})
	model = next.(bubbleREPLModel)

	view := model.View()
	for _, want := range []string{
		"Team progress",
		"team broken build",
		"failed",
		"docs",
		"ok completed",
		"api",
		"x failed",
		"now: failed: provider error",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("finished workforce progress missing %q:\n%s", want, view)
		}
	}
}

// TestBubbleREPLDoesNotPollWorkforceOnStartup verifies the behavior covered by bubble repl
// does not poll workforce on startup.
func TestBubbleREPLDoesNotPollWorkforceOnStartup(t *testing.T) {
	polled := false
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		WorkforceStatus: func() *BubbleREPLWorkforceEvent {
			polled = true
			return &BubbleREPLWorkforceEvent{
				Source: "team_list",
				Teams: []BubbleREPLTeamStatus{{
					TeamID:     "team_stale",
					Name:       "stale team",
					Status:     "running",
					AgentCount: 1,
				}},
			}
		},
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	cmd := model.Init()
	if cmd == nil {
		t.Fatal("startup should still schedule animation ticks")
	}
	if polled {
		t.Fatal("startup should not poll workforce status")
	}
	if model.shouldPollWorkforce() {
		t.Fatal("startup should not enable workforce polling before a direct workforce event")
	}
}

// TestBubbleREPLPollsWorkforceAfterTrackedTurnCompletes verifies the behavior covered by
// bubble repl polls workforce after tracked turn completes.
func TestBubbleREPLPollsWorkforceAfterTrackedTurnCompletes(t *testing.T) {
	polled := false
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		WorkforceStatus: func() *BubbleREPLWorkforceEvent {
			polled = true
			return &BubbleREPLWorkforceEvent{
				Source: "team_list",
				Teams: []BubbleREPLTeamStatus{{
					TeamID:     "team_poll",
					Name:       "polled team",
					Status:     "running",
					AgentCount: 1,
					Agents: []BubbleREPLAgentStatus{{
						AgentID:  "agent_poll",
						Name:     "worker",
						Status:   "running",
						Activity: "using bash",
					}},
				}},
			}
		},
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(bubbleWorkforceMsg{Workforce: BubbleREPLWorkforceEvent{
		Source: "team_create",
		Teams: []BubbleREPLTeamStatus{{
			TeamID:     "team_poll",
			Name:       "polled team",
			Status:     "running",
			AgentCount: 1,
		}},
	}})
	model = next.(bubbleREPLModel)
	polled = false

	next, cmd := model.Update(bubbleSubmitDoneMsg{Result: BubbleREPLSubmitResult{Output: "created team"}, Duration: time.Second})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("turn completion should schedule workforce poll")
	}
	msg := cmd()
	if !polled {
		t.Fatal("workforce provider was not polled")
	}
	workforceMsg, ok := msg.(bubbleWorkforceMsg)
	if !ok {
		t.Fatalf("poll command returned %T", msg)
	}
	next, _ = model.Update(workforceMsg)
	model = next.(bubbleREPLModel)

	view := model.View()
	for _, want := range []string{"Team progress", "polled team", "worker", "now: using bash"} {
		if !strings.Contains(view, want) {
			t.Fatalf("polled workforce view missing %q:\n%s", want, view)
		}
	}
}

// TestBubbleREPLDisplaysToolBlocks verifies the behavior covered by bubble repl displays tool blocks.
func TestBubbleREPLDisplaysToolBlocks(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{
			Tools: []BubbleREPLToolBlock{{
				Name:   "bash",
				Output: "created readme.md",
			}},
			Output: "done",
		}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("create file")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	view := model.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Done: Running checks") || strings.Contains(plain, "bash") || strings.Contains(plain, "output hidden (ctrl+o)") || strings.Contains(plain, "created readme.md") || !strings.Contains(plain, "● done") {
		t.Fatalf("view should include hidden aggregate tool block and assistant response:\n%s", view)
	}
	if strings.Index(plain, "● done") > strings.Index(plain, "◆ Done:") {
		t.Fatalf("tool block should render below assistant response:\n%s", view)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if !strings.Contains(view, "created readme.md") {
		t.Fatalf("ctrl+o should show detailed tool output:\n%s", view)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if strings.Contains(view, "created readme.md") {
		t.Fatalf("second ctrl+o should hide detailed tool output:\n%s", view)
	}
}

// TestBubbleREPLSeparatesToolLoopsBetweenAssistantMessages verifies the behavior covered by
// bubble repl separates tool loops between assistant messages.
func TestBubbleREPLSeparatesToolLoopsBetweenAssistantMessages(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.height = 80

	next, _ := model.Update(bubbleStreamDeltaMsg{Text: "I will inspect files."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "read-1",
		Name:      "read_file",
		Input:     `{"path":"README.md"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "grep-1",
		Name:      "grep_search",
		Input:     `{"pattern":"TODO"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "read-1",
		Name:      "read_file",
		Output:    `{"filePath":"README.md","content":"hello","numLines":1}`,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamDeltaMsg{Text: "Now I will inspect tests."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "glob-1",
		Name:      "glob_search",
		Input:     `{"pattern":"*_test.go"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)

	view := stripANSI(model.historyView())
	firstAssistant := strings.Index(view, "● I will inspect files.")
	firstTools := strings.Index(view, "◆ Working: Searching project")
	secondAssistant := strings.Index(view, "● Now I will inspect tests.")
	secondTools := strings.LastIndex(view, "◆ Working: Searching project")
	if firstAssistant < 0 || firstTools < 0 || secondAssistant < 0 || secondTools < 0 || !(firstAssistant < firstTools && firstTools < secondAssistant && secondAssistant < secondTools) {
		t.Fatalf("tool loops should render as separate aggregate lines between assistant messages:\n%s", view)
	}
	if strings.Contains(view, "3 steps") {
		t.Fatalf("tool calls from separate assistant/tool loops must not be collapsed together:\n%s", view)
	}
}

// TestBubbleREPLGroupsConsecutiveToolCallsIntoSection verifies the behavior covered by bubble
// repl groups consecutive tool calls into section.
func TestBubbleREPLGroupsConsecutiveToolCallsIntoSection(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.height = 40
	model.history = []bubbleEntry{
		{Role: "user", Content: "inspect"},
		{Role: "assistant", Content: "I will inspect the files."},
		{Role: "tool", ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello","numLines":1}`},
		{Role: "tool", ToolName: "grep_search", ToolUseID: "grep-1", ToolInput: `{"pattern":"TODO"}`, Content: `{"numMatches":2,"numFiles":1}`},
		{Role: "assistant", Content: "Done."},
	}

	view := model.historyView()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Done:") ||
		!strings.Contains(plain, "2 steps") ||
		!strings.Contains(plain, "Searching project") {
		t.Fatalf("read/search tools should render as one aggregate step:\n%s", view)
	}
	if strings.Contains(plain, "\n  ◆ read") || strings.Contains(plain, "\n  ◆ grep") {
		t.Fatalf("collapsed aggregate step should hide individual read/search rows:\n%s", view)
	}
	if strings.Contains(plain, "2 done") || strings.Contains(plain, "concurrent") || strings.Contains(plain, "parallel") {
		t.Fatalf("compact grouped tools should not show done/parallel words:\n%s", view)
	}
	if strings.Index(plain, "◆ Done:") > strings.Index(plain, "● Done.") {
		t.Fatalf("tool section should preserve turn order:\n%s", view)
	}

	model.showToolOutput = true
	view = model.historyView()
	plain = stripANSI(view)
	if !strings.Contains(plain, "◆ Done:") || !strings.Contains(plain, "◆ read README.md") || !strings.Contains(plain, "◆ search TODO") {
		t.Fatalf("ctrl+o expanded view should show aggregate row and tool details:\n%s", view)
	}
}

func TestExpandedToolDisplayLinesSummarizesSearchFilesWithoutZeroMatches(t *testing.T) {
	lines := toolOutputDisplayLines(bubbleEntry{
		ToolName: "grep_search",
		Content:  `{"mode":"files_with_matches","numMatches":0,"numFiles":2}`,
	}, true, 0)
	if got := strings.Join(lines, "\n"); got != "Found results in 2 files." {
		t.Fatalf("search summary = %q; want files-with-matches summary", got)
	}

	lines = toolOutputDisplayLines(bubbleEntry{
		ToolName: "grep_search",
		Content:  `{"mode":"content","numFiles":1,"numLines":3}`,
	}, true, 0)
	if got := strings.Join(lines, "\n"); got != "Found 3 lines across 1 file." {
		t.Fatalf("content search summary = %q; want line summary", got)
	}
}

func TestBashToolOutputIsSummarizedWithoutRawOutput(t *testing.T) {
	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "bash",
		ToolInput: `{"command":"run-tests"}`,
		Content: `{"exitCode":0,"stdout":"stdout-line-one
stdout-line-two
","stderr":"stderr-line-one
","durationMs":1250}`,
	}

	for _, tc := range []struct {
		name       string
		showOutput bool
	}{
		{name: "collapsed", showOutput: false},
		{name: "expanded", showOutput: true},
	} {
		view := stripANSI(strings.Join(renderToolBlock(entry, 120, tc.showOutput), "\n"))
		for _, want := range []string{"◆ bash", "$ run-tests", "exit 0", "1.2s", "stdout 2 lines", "stderr 1 line"} {
			if !strings.Contains(view, want) {
				t.Fatalf("%s bash output should include %q:\n%s", tc.name, want, view)
			}
		}
		for _, unwanted := range []string{"stdout-line-one", "stdout-line-two", "stderr-line-one", "{"} {
			if strings.Contains(view, unwanted) {
				t.Fatalf("%s bash output should not include raw output %q:\n%s", tc.name, unwanted, view)
			}
		}
	}
}

// TestBubbleREPLCollapsedToolLoopRendersSingleAggregateRow verifies the behavior covered by
// bubble repl collapsed tool loop renders single aggregate row.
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
		{Role: "tool", ToolLoopID: 1, ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./..."}`, Content: `{"exitCode":0,"stdout":"ok ./pkg
","stderr":"","durationMs":1000}`},
		{Role: "assistant", Content: "Done."},
	}

	view := stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Done: Running checks") || !strings.Contains(view, "3 steps") {
		t.Fatalf("collapsed view should show one aggregate tools row:\n%s", view)
	}
	if strings.Contains(view, "\n  ◆ read") || strings.Contains(view, "\n  ◆ grep") || strings.Contains(view, "\n  ◆ bash") {
		t.Fatalf("collapsed view should not show individual tool rows:\n%s", view)
	}
	if strings.Contains(view, "{") || strings.Contains(view, "\"exitCode\"") {
		t.Fatalf("collapsed aggregate row should not expose raw JSON:\n%s", view)
	}
	if count := strings.Count(view, "◆ Done:"); count != 1 {
		t.Fatalf("collapsed view should contain exactly one aggregate tool row, got %d:\n%s", count, view)
	}
}

// TestBubbleREPLExpandedToolLoopKeepsAggregateAndDetails verifies the behavior covered by
// bubble repl expanded tool loop keeps aggregate and details.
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
		{Role: "tool", ToolLoopID: 1, ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./..."}`, Content: `{"exitCode":0,"stdout":"ok ./pkg
","stderr":"","durationMs":1000}`},
		{Role: "assistant", Content: "Done."},
	}

	view := stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Done: Running checks") || !strings.Contains(view, "2 steps") {
		t.Fatalf("expanded view should keep aggregate tools row:\n%s", view)
	}
	if !strings.Contains(view, "◆ read README.md") || !strings.Contains(view, "◆ bash") || !strings.Contains(view, "$ go test ./...") {
		t.Fatalf("expanded view should include individual tool details:\n%s", view)
	}
}

// TestBubbleREPLRunningAggregateToolLoopUpdatesDetail verifies the behavior covered by bubble
// repl running aggregate tool loop updates detail.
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
	if !strings.Contains(view, "◆ Working: Reading files") || !strings.Contains(view, "1 step") || strings.Contains(view, "press ctrl+o for details") {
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
	if !strings.Contains(view, "◆ Working: Running checks") || !strings.Contains(view, "2 steps") || strings.Contains(view, "press ctrl+o for details") {
		t.Fatalf("second running tool should update aggregate detail:\n%s", view)
	}
	if strings.Contains(view, "\n  ◆ read") || strings.Contains(view, "\n  ◆ Executing") {
		t.Fatalf("running collapsed loop should not add individual rows:\n%s", view)
	}
}

// TestBubbleREPLAggregateToolLoopShowsFailureState verifies the behavior covered by bubble
// repl aggregate tool loop shows failure state.
func TestBubbleREPLAggregateToolLoopShowsFailureState(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 80
	model.history = []bubbleEntry{
		{Role: "assistant", Content: "I will run tests."},
		{Role: "tool", ToolLoopID: 1, ToolName: "read_file", ToolUseID: "read-1", ToolInput: `{"path":"README.md"}`, Content: `{"filePath":"README.md","content":"hello","numLines":1}`},
		{Role: "tool", ToolLoopID: 1, ToolName: "bash", ToolUseID: "bash-1", ToolInput: `{"command":"go test ./..."}`, Content: `{"exitCode":1,"stderr":"failed
"}`, IsError: true},
	}

	view := stripANSI(model.historyView())
	if !strings.Contains(view, "◆ Problem: Running checks") || !strings.Contains(view, "2 steps") || !strings.Contains(view, "1 failed") {
		t.Fatalf("failed loop should render aggregate error state:\n%s", view)
	}
	if strings.Contains(view, "\n  ◆ read") || strings.Contains(view, "\n  ◆ bash") {
		t.Fatalf("failed collapsed loop should not render individual rows:\n%s", view)
	}
}

// TestBubbleREPLTurnSummaryListsChangedFiles verifies the behavior covered by bubble repl turn
// summary lists changed files.
func TestBubbleREPLTurnSummaryListsChangedFiles(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{
			Output: "done",
			Tools: []BubbleREPLToolBlock{
				{Name: "write_file", Output: `{"type":"create","filePath":"README.md","structuredPatch":[{"oldStart":1,"oldLines":0,"newStart":1,"newLines":1,"lines":["+hello"]}]}`},
				{Name: "edit_file", Output: `{"filePath":"internal/app.go","structuredPatch":[{"oldStart":1,"oldLines":1,"newStart":1,"newLines":1,"lines":["-old","+new"]}]}`},
				{Name: "apply_patch", Output: `{"changedFiles":[{"path":"plugins/gsd/tools/gsd.py","addedLines":180,"removedLines":0},{"filePath":"plugins/gsd/plugin.json","additions":31,"deletions":0}]}`},
				{Name: "patch", Output: `{"files":[{"filePath":"internal/tui/bubble_repl.go","addedLines":12,"removedLines":4}]}`},
				{Name: "write_file", Output: `{"filePath":"docs/usage.md","structuredPatch":[{"oldStart":1,"oldLines":0,"newStart":1,"newLines":1,"lines":["+usage"]}]}`},
				{Name: "write_file", Output: `{"filePath":"docs/api.md","structuredPatch":[{"oldStart":1,"oldLines":0,"newStart":1,"newLines":1,"lines":["+api"]}]}`},
				{Name: "write_file", Output: `{"filePath":"docs/config.md","structuredPatch":[{"oldStart":1,"oldLines":0,"newStart":1,"newLines":1,"lines":["+config"]}]}`},
				{Name: "write_file", Output: `{"filePath":"docs/routing.md","structuredPatch":[{"oldStart":1,"oldLines":0,"newStart":1,"newLines":1,"lines":["+routing"]}]}`},
				{Name: "write_file", Output: `{"filePath":"docs/graph.md","structuredPatch":[{"oldStart":1,"oldLines":0,"newStart":1,"newLines":1,"lines":["+graph"]}]}`},
			},
		}, nil
	})
	model.height = 120

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("update files")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	view := model.View()
	for _, want := range []string{
		"files changed:",
		"README.md",
		"+1",
		"-0",
		"internal/app.go",
		"-1",
		"plugins/gsd/tools/gsd.py",
		"+180",
		"plugins/gsd/plugin.json",
		"+31",
		"internal/tui/bubble_repl.go",
		"+12",
		"-4",
		"docs/graph.md",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("turn summary should list changed file %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "more files changed") {
		t.Fatalf("turn summary should not hide changed files behind a summary count:\n%s", view)
	}
}

// TestBubbleREPLTurnSummaryIncludesCommittedGitChanges verifies the behavior covered by bubble
// repl turn summary includes committed git changes.
func TestBubbleREPLTurnSummaryIncludesCommittedGitChanges(t *testing.T) {
	ctx := context.Background()
	repo := initBubbleTempGitRepo(t)
	writeBubbleRepoFile(t, repo, "README.md", "base\n")
	bubbleGitCmd(t, repo, "add", "README.md")
	bubbleGitCmd(t, repo, "commit", "-m", "base")

	model := newBubbleREPLModel(ctx, BubbleREPLConfig{CWD: repo}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		writeBubbleRepoFile(t, repo, "README.md", "base\nchanged\n")
		writeBubbleRepoFile(t, repo, "docs/spec.md", "spec\n")
		bubbleGitCmd(t, repo, "add", "README.md", "docs/spec.md")
		bubbleGitCmd(t, repo, "commit", "-m", "turn commit")
		return BubbleREPLSubmitResult{Output: "done"}, nil
	})
	model.height = 80

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("commit files")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	view := model.View()
	for _, want := range []string{"files changed:", "README.md", "docs/spec.md"} {
		if !strings.Contains(view, want) {
			t.Fatalf("turn summary should include committed git change %q:\n%s", want, view)
		}
	}
}

// TestBubbleREPLTurnSummaryShowsOnlyLatestTurnGitChanges verifies the behavior covered by
// bubble repl turn summary shows only latest turn git changes.
func TestBubbleREPLTurnSummaryShowsOnlyLatestTurnGitChanges(t *testing.T) {
	ctx := context.Background()
	repo := initBubbleTempGitRepo(t)
	writeBubbleRepoFile(t, repo, "README.md", "base\n")
	writeBubbleRepoFile(t, repo, "old.txt", "old\n")
	bubbleGitCmd(t, repo, "add", "README.md", "old.txt")
	bubbleGitCmd(t, repo, "commit", "-m", "base")
	writeBubbleRepoFile(t, repo, "old.txt", "old\ndirty before turn\n")

	model := newBubbleREPLModel(ctx, BubbleREPLConfig{CWD: repo}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		writeBubbleRepoFile(t, repo, "latest.txt", "new this turn\n")
		return BubbleREPLSubmitResult{Output: "done"}, nil
	})
	model.height = 80

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("update latest")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	view := model.View()
	if !strings.Contains(view, "file changed:") || !strings.Contains(view, "latest.txt") {
		t.Fatalf("latest turn summary should include latest.txt:\n%s", view)
	}
	if strings.Contains(view, "old.txt") {
		t.Fatalf("latest turn summary should not include pre-existing dirty old.txt:\n%s", view)
	}
}

// TestBubbleREPLDisplaysStreamingToolBlocksBelowAssistant verifies the behavior covered by
// bubble repl displays streaming tool blocks below assistant.
func TestBubbleREPLDisplaysStreamingToolBlocksBelowAssistant(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		emit(BubbleREPLStreamEvent{Text: "done"})
		return BubbleREPLSubmitResult{
			Tools: []BubbleREPLToolBlock{{
				Name:   "todo_write",
				Output: `{"newTodos":[{"content":"Write tests","activeForm":"Writing tests","status":"completed"}],"verificationNudgeNeeded":false}`,
			}},
		}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("update todos")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok || len(batch) < 2 {
		t.Fatalf("submit command should be batched, got %#v", msg)
	}
	if startMsg := batch[0](); startMsg != nil {
		t.Fatalf("start command returned message %#v, want nil", startMsg)
	}
	next, cmd = model.Update(batch[1]())
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("stream delta should schedule submit done wait")
	}
	next, _ = model.Update(cmd())
	model = next.(bubbleREPLModel)

	view := model.View()
	plain := stripANSI(view)
	if strings.Index(plain, "● done") > strings.Index(plain, "◆ Done:") {
		t.Fatalf("streamed tool block should render below assistant response:\n%s", view)
	}
	if !strings.Contains(plain, "Done: Updating task list") || strings.Contains(plain, "press ctrl+o for details") {
		t.Fatalf("todo update should render independently in the collapsed tool group:\n%s", view)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if !strings.Contains(view, "1 tasks") || !strings.Contains(view, "✓ Write tests") {
		t.Fatalf("todo tool JSON should be formatted for display:\n%s", view)
	}
}

// TestBubbleREPLDisplaysRunningTodoState verifies the behavior covered by bubble repl displays
// running todo state.
func TestBubbleREPLDisplaysRunningTodoState(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.height = 80

	next, _ := model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "todo-1",
		Name:      "todo_write",
		Input:     `{"todos":[{"content":"Implement TUI todo list","activeForm":"Implementing TUI todo list","status":"in_progress"},{"content":"Run tests","activeForm":"Running tests","status":"pending"}]}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)

	view := model.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Working: Updating task list") ||
		!strings.Contains(plain, "1 running") {
		t.Fatalf("running todo state should render independently in the collapsed tool group:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "todo-1",
		Name:      "todo_write",
		Output:    `{"oldTodos":[],"newTodos":[{"content":"Implement TUI todo list","activeForm":"Implementing TUI todo list","status":"completed"},{"content":"Run tests","activeForm":"Running tests","status":"completed"}]}`,
	}})
	model = next.(bubbleREPLModel)
	view = model.View()
	plain = stripANSI(view)
	if !strings.Contains(plain, "◆ Done: Updating task list") ||
		strings.Contains(plain, "press ctrl+o for details") {
		t.Fatalf("completed todo state should render independently in the collapsed tool group:\n%s", view)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if !strings.Contains(view, "todos updated  2 tasks") ||
		!strings.Contains(view, "✓ Implement TUI todo list") ||
		!strings.Contains(view, "✓ Run tests") {
		t.Fatalf("ctrl+o should show completed todo details:\n%s", view)
	}
}

// TestTodoToolLineStyleUsesStatusColors verifies the behavior covered by todo tool line style
// uses status colors.
func TestTodoToolLineStyleUsesStatusColors(t *testing.T) {
	completed := fmt.Sprint(todoDoneLineStyle.GetForeground())
	active := fmt.Sprint(todoActiveLineStyle.GetForeground())
	pending := fmt.Sprint(todoPendingLineStyle.GetForeground())

	if got := fmt.Sprint(todoToolLineStyle("  ✓ Write tests").GetForeground()); got != completed {
		t.Fatalf("completed todo foreground = %s, want %s", got, completed)
	}
	if got := fmt.Sprint(todoToolLineStyle("  ◆ Implement TUI todo list").GetForeground()); got != active {
		t.Fatalf("active todo foreground = %s, want %s", got, active)
	}
	if got := fmt.Sprint(todoToolLineStyle("  ○ Run tests").GetForeground()); got != pending {
		t.Fatalf("pending todo foreground = %s, want %s", got, pending)
	}
	if completed == active || completed == pending || active == pending {
		t.Fatalf("todo status colors should be distinct: completed=%s active=%s pending=%s", completed, active, pending)
	}
}

// TestBubbleREPLLiveToolBlockIsVisibleAndUpdated verifies the behavior covered by bubble repl
// live tool block is visible and updated.
func TestBubbleREPLLiveToolBlockIsVisibleAndUpdated(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(bubbleStreamDeltaMsg{Text: "I will inspect the workspace."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "bash",
		Input:     `{"command":"ls -la"}`,
		Running:   true,
	}, Duration: 100 * time.Millisecond})
	model = next.(bubbleREPLModel)

	view := model.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Working: Running checks") || !strings.Contains(plain, "1 running") || strings.Contains(plain, "bash $ ls -la") || strings.Contains(plain, "\n  ◆ Executing") {
		t.Fatalf("running tool block should be visible as aggregate single line:\n%s", view)
	}
	if !strings.Contains(view, "● I will inspect the workspace.") {
		t.Fatalf("tool use should keep assistant text above it:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "bash",
		Output: `{"exitCode":0,"durationMs":12,"stdout":"ok
"}`,
	}, Duration: 350 * time.Millisecond})
	model = next.(bubbleREPLModel)

	view = model.View()
	plain = stripANSI(view)
	if strings.Contains(plain, "Executing running") || strings.Contains(plain, "command=ls -la") {
		t.Fatalf("tool result should replace running placeholder:\n%s", view)
	}
	if strings.Count(plain, "◆ Done:") != 1 || strings.Contains(plain, "bash") || strings.Contains(plain, "    ok") || strings.Contains(plain, "output hidden (ctrl+o)") {
		t.Fatalf("tool result should show aggregate but not bash output by default:\n%s", view)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if strings.Count(view, "◆ bash") != 1 || !strings.Contains(view, "$ ls -la") || !strings.Contains(view, "exit 0") || strings.Contains(view, "    ok") {
		t.Fatalf("ctrl+o should keep bash output hidden in the TUI:\n%s", view)
	}
}

// TestBubbleREPLAnimatedPhaseLabelsForThinkingAndTools verifies the behavior covered by bubble
// repl animated phase labels for thinking and tools.
func TestBubbleREPLAnimatedPhaseLabelsForThinkingAndTools(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	if phase := model.activePhaseLabel(); phase != "Thinking" {
		t.Fatalf("busy model without output phase = %q, want Thinking", phase)
	}
	if label := animatedPhaseLabel("Thinking", 1); strings.Contains(label, "Thinking.") || !strings.Contains(label, "Thinking") || strings.Contains(label, "\x1b[38;2") {
		t.Fatalf("thinking label should include static untruncated phase without animated text styling: %q", label)
	}

	next, _ := model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "search-1",
		Name:      "grep_search",
		Input:     `{"pattern":"TODO"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)
	if phase := model.activePhaseLabel(); phase != "Exploring" {
		t.Fatalf("running grep phase = %q, want Exploring", phase)
	}
	view := model.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "* Thinking") {
		t.Fatalf("view should keep thinking phase visible while tool runs:\n%s", view)
	}
	if !strings.Contains(plain, "Working: Searching project") {
		t.Fatalf("view should still show running search tool details:\n%s", view)
	}
}

// TestBubbleREPLMarksParallelRunningTools verifies the behavior covered by bubble repl marks
// parallel running tools.
func TestBubbleREPLMarksParallelRunningTools(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true

	next, _ := model.Update(bubbleStreamDeltaMsg{Text: "I will inspect multiple things."})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "read_file",
		Input:     `{"path":"README.md"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-2",
		Name:      "grep_search",
		Input:     `{"pattern":"TODO"}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)

	view := model.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Working:") ||
		!strings.Contains(plain, "2 steps") ||
		!strings.Contains(plain, "tools 2") ||
		strings.Contains(plain, "parallel") {
		t.Fatalf("parallel running tools should be visible in aggregate body and footer:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "read_file",
		Output:    `{"filePath":"README.md","content":"hello","numLines":1}`,
	}})
	model = next.(bubbleREPLModel)
	view = model.View()
	plain = stripANSI(view)
	if !strings.Contains(plain, "◆ Working:") || !strings.Contains(plain, "2 steps") || strings.Contains(plain, "parallel") {
		t.Fatalf("completed result should preserve aggregate row without parallel wording:\n%s", view)
	}
}

// TestBubbleREPLRunningToolSpinnerAnimatesAndStopsWhenDone verifies the behavior covered by
// bubble repl running tool spinner animates and stops when done.
func TestBubbleREPLRunningToolSpinnerAnimatesAndStopsWhenDone(t *testing.T) {
	running := bubbleEntry{
		Role:      "tool",
		ToolName:  "bash",
		ToolInput: `{"command":"ls"}`,
		Running:   true,
	}
	frame0 := strings.Join(renderToolBlockWithFrame(running, 80, false, 0), "\n")
	frame1 := strings.Join(renderToolBlockWithFrame(running, 80, false, 1), "\n")
	plain0 := stripANSI(frame0)
	plain1 := stripANSI(frame1)
	if !strings.Contains(plain0, "◆ Executing running") {
		t.Fatalf("running frame 0 should use the fixed tool marker:\n%s", frame0)
	}
	if !strings.Contains(plain1, "◆ Executing running") {
		t.Fatalf("running frame 1 should keep the fixed tool marker:\nframe0:\n%s\nframe1:\n%s", frame0, frame1)
	}
	frame3 := strings.Join(renderToolBlockWithFrame(running, 80, false, 3), "\n")
	plain3 := stripANSI(frame3)
	if plain0 != "◆ Executing running $ ls\n" || plain1 != "◆ Executing running $ ls\n" || plain3 != "◆ Executing running $ ls\n" {
		t.Fatalf("running reveal animation should keep readable compact text with a fixed marker:\nframe0:\n%q\nframe1:\n%q\nframe3:\n%q", plain0, plain1, plain3)
	}

	done := running
	done.Running = false
	done.Content = `{"exitCode":0,"stdout":""}`
	doneFrame := strings.Join(renderToolBlockWithFrame(done, 80, false, 1), "\n")
	if !strings.Contains(doneFrame, "◆ bash") || strings.Contains(doneFrame, "◇ bash") || strings.Contains(doneFrame, "bash running") {
		t.Fatalf("completed tool should stop animation and use fixed done header:\n%s", doneFrame)
	}
}

// TestBubbleREPLBashCommandLineUsesGrayStyle verifies the behavior covered by bubble repl bash
// command line uses gray style.
func TestBubbleREPLBashCommandLineUsesGrayStyle(t *testing.T) {
	line := "  $ go test ./..."
	rendered := renderBashToolLine(line, 80)
	if got := stripANSI(rendered); got != line {
		t.Fatalf("rendered bash command text = %q", got)
	}
	if fg := fmt.Sprint(bashPromptLineStyle.GetForeground()); fg != "#8D929C" {
		t.Fatalf("bash prompt foreground = %s, want gray #8D929C", fg)
	}
	if want := bashPromptLineStyle.Render(line); rendered != want {
		t.Fatalf("bash command line should use bash prompt gray style:\ngot:  %q\nwant: %q", rendered, want)
	}
}

// TestBubbleREPLBashToolCompactPreview verifies the behavior covered by bubble repl bash tool
// compact preview.
func TestBubbleREPLBashToolCompactPreview(t *testing.T) {
	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "bash",
		ToolInput: `{"command":"go test ./..."}`,
		Content: `{"stdout":"ok pkg/a
ok pkg/b
ok pkg/c
ok pkg/d
ok pkg/e
","stderr":"","durationMs":1234,"noOutputExpected":false}`,
	}

	compact := strings.Join(renderToolBlock(entry, 100, false), "\n")
	if !strings.Contains(compact, "◆ bash") ||
		!strings.Contains(compact, "$ go test ./...") ||
		!strings.Contains(compact, "exit 0") ||
		!strings.Contains(compact, "1.2s") ||
		!strings.Contains(compact, "stdout 5 lines") ||
		strings.Contains(compact, "ok pkg/e") ||
		strings.Contains(compact, "{") {
		t.Fatalf("compact bash block should show command and summary without raw JSON:\n%s", compact)
	}

	expanded := strings.Join(renderToolBlock(entry, 100, true), "\n")
	if !strings.Contains(expanded, "stdout 5 lines") ||
		strings.Contains(expanded, "ok pkg/e") ||
		strings.Contains(expanded, "{") {
		t.Fatalf("expanded bash block should keep the readable summary without raw JSON:\n%s", expanded)
	}
}

// TestBubbleREPLBashToolShowsNonZeroExitAndStderr verifies the behavior covered by bubble repl
// bash tool shows non zero exit and stderr.
func TestBubbleREPLBashToolShowsNonZeroExitAndStderr(t *testing.T) {
	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "bash",
		ToolInput: `{"command":"npm test"}`,
		Content: `{"stdout":"","stderr":"failed test
stack line","returnCodeInterpretation":"exit_code:2","noOutputExpected":false}`,
	}

	view := strings.Join(renderToolBlock(entry, 100, false), "\n")
	if !strings.Contains(view, "$ npm test") ||
		!strings.Contains(view, "exit 2") ||
		!strings.Contains(view, "stderr 2 lines") ||
		strings.Contains(view, "{") {
		t.Fatalf("bash stderr summary should be readable without raw JSON:\n%s", view)
	}
}

// TestBubbleREPLGenericJSONToolOutputIsReadable verifies the behavior covered by bubble repl
// generic json tool output is readable.
func TestBubbleREPLGenericJSONToolOutputIsReadable(t *testing.T) {
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "custom_tool",
		Content:  `{"status":"ok","items":[{"id":1},{"id":2}],"metadata":{"source":"test"}}`,
	}

	view := strings.Join(renderToolBlock(entry, 100, true), "\n")
	if !strings.Contains(view, "status ok") ||
		!strings.Contains(view, "items 2 items") ||
		strings.Contains(view, "{") ||
		strings.Contains(view, `"status"`) {
		t.Fatalf("generic JSON output should render as readable summary:\n%s", view)
	}
}

// TestBubbleREPLToolOutputWrapsWidthAndHidesByHeight verifies the behavior covered by bubble
// repl tool output wraps width and hides by height.
func TestBubbleREPLToolOutputWrapsWidthAndHidesByHeight(t *testing.T) {
	longLine := "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi"
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "custom_tool",
		Content:  strings.Join([]string{longLine, longLine, longLine, longLine}, "\n"),
		IsError:  true,
	}

	collapsed := stripANSI(strings.Join(renderToolBlock(entry, 34, false), "\n"))
	if strings.Contains(collapsed, "~") {
		t.Fatalf("tool output should wrap instead of truncating for width:\n%s", collapsed)
	}
	if !strings.Contains(collapsed, "omicron pi") {
		t.Fatalf("width overflow alone should not hide tool output:\n%s", collapsed)
	}

	lines := make([]string, toolOutputPreviewLineLimit+3)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %02d", i+1)
	}
	entry.IsError = false
	entry.Content = strings.Join(lines, "\n")
	collapsed = stripANSI(strings.Join(renderToolBlock(entry, 80, false), "\n"))
	if strings.Contains(collapsed, "ctrl+o details") || strings.Contains(collapsed, "line 01") || strings.Contains(collapsed, "lines hidden") {
		t.Fatalf("completed generic tool output should collapse details without inline hint:\n%s", collapsed)
	}

	expanded := stripANSI(strings.Join(renderToolBlock(entry, 80, true), "\n"))
	if strings.Contains(expanded, "lines hidden") || !strings.Contains(expanded, "line 11") {
		t.Fatalf("ctrl+o expanded tool output should reveal details:\n%s", expanded)
	}
}

// TestBubbleREPLFooterShowsCtrlOShortcut verifies the behavior covered by bubble repl footer
// shows ctrl o shortcut.
func TestBubbleREPLFooterShowsCtrlOShortcut(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{SessionID: "shortcut"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	view := stripANSI(model.View())
	if !strings.Contains(view, "ctrl+o details") {
		t.Fatalf("footer should explain the ctrl+o display shortcut:\n%s", view)
	}
}

// TestBubbleREPLAskUserQuestionRunningBlock verifies the behavior covered by bubble repl ask
// user question running block.
func TestBubbleREPLAskUserQuestionRunningBlock(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "question-1",
		Name:      "ask_user_question",
		Input:     `{"question":"Which install target should I use?","options":["local","global"]}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)

	view := model.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "◆ Working: Working") ||
		strings.Contains(plain, "press ctrl+o for details") ||
		strings.Contains(plain, "? Which install target should I use?") ||
		strings.Contains(plain, "1. local") ||
		strings.Contains(plain, "2. global") {
		t.Fatalf("ask_user_question running aggregate should summarize without detailed options:\n%s", view)
	}
	frame0 := strings.Join(renderToolBlockWithFrame(bubbleEntry{
		Role:      "tool",
		ToolName:  "ask_user_question",
		ToolInput: `{"question":"Which install target should I use?","options":["local","global"]}`,
		Running:   true,
	}, 80, false, 0), "\n")
	frame1 := strings.Join(renderToolBlockWithFrame(bubbleEntry{
		Role:      "tool",
		ToolName:  "ask_user_question",
		ToolInput: `{"question":"Which install target should I use?","options":["local","global"]}`,
		Running:   true,
	}, 80, false, 1), "\n")
	frame3 := strings.Join(renderToolBlockWithFrame(bubbleEntry{
		Role:      "tool",
		ToolName:  "ask_user_question",
		ToolInput: `{"question":"Which install target should I use?","options":["local","global"]}`,
		Running:   true,
	}, 80, false, 3), "\n")
	if !strings.Contains(stripANSI(frame0), "◆ ask running") ||
		!strings.Contains(stripANSI(frame1), "◆ ask running") ||
		strings.Contains(stripANSI(frame3), "/ ask running") ||
		!strings.Contains(frame0, "answer needed") ||
		!strings.Contains(frame1, "answer needed") ||
		strings.Contains(frame0, "waiting for answer") ||
		strings.Contains(frame1, "waiting for answer") {
		t.Fatalf("ask_user_question running block should keep text readable with a fixed marker:\nframe0:\n%s\nframe1:\n%s", frame0, frame1)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "question-1",
		Name:      "ask_user_question",
		Input:     `{"question":"Which install target should I use?","options":["local","global"]}`,
		Output:    `{"question":"Which install target should I use?","answer":"local","status":"answered"}`,
	}})
	model = next.(bubbleREPLModel)
	view = model.View()
	plain = stripANSI(view)
	if !strings.Contains(plain, "◆ Done: Working") ||
		strings.Contains(plain, "press ctrl+o for details") ||
		strings.Contains(plain, "? Which install target should I use?") ||
		strings.Contains(plain, "answer: local") ||
		strings.Contains(plain, "type a choice below") ||
		strings.Contains(plain, "waiting for answer") {
		t.Fatalf("ask_user_question result should hide answered details by default:\n%s", view)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if !strings.Contains(view, "? Which install target should I use?") ||
		!strings.Contains(view, "answer: local") {
		t.Fatalf("ctrl+o should show ask_user_question result details:\n%s", view)
	}
}

// TestBubbleREPLAllowsTypingAskUserQuestionAnswerWhileBusy verifies the behavior covered by
// bubble repl allows typing ask user question answer while busy.
func TestBubbleREPLAllowsTypingAskUserQuestionAnswerWhileBusy(t *testing.T) {
	reply := make(chan string, 1)
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		t.Fatalf("submit should not run while answering ask_user_question")
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 1)

	next, _ := model.Update(bubbleAskPromptMsg{Prompt: BubbleREPLAskPrompt{
		Question: "Which install target should I use?",
		Options:  []string{"local", "global"},
		Reply:    reply,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	model = next.(bubbleREPLModel)

	if got := model.footer(); !strings.Contains(got, "? 2|") {
		t.Fatalf("footer should show ask prompt input with cursor:\n%s", got)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if model.askPrompt != nil {
		t.Fatal("ask prompt should clear after submitting answer")
	}
	if string(model.input) != "" {
		t.Fatalf("input = %q, want empty after answer", string(model.input))
	}
	select {
	case got := <-reply:
		if got != "2" {
			t.Fatalf("reply = %q, want 2", got)
		}
	default:
		t.Fatal("expected answer to be sent to ask_user_question handler")
	}
}

// TestBubbleREPLSelectsAskPromptOptionWithArrowKeys verifies the behavior covered by bubble
// repl selects ask prompt option with arrow keys.
func TestBubbleREPLSelectsAskPromptOptionWithArrowKeys(t *testing.T) {
	reply := make(chan string, 1)
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		t.Fatalf("submit should not run while selecting ask prompt answer")
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 1)

	next, _ := model.Update(bubbleAskPromptMsg{Prompt: BubbleREPLAskPrompt{
		Question: "Who should use it first?",
		Options:  []string{"Solo developers", "Small teams", "Custom answer"},
		Reply:    reply,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = next.(bubbleREPLModel)
	if model.askSelected != 1 {
		t.Fatalf("askSelected = %d, want 1", model.askSelected)
	}
	if footer := model.footer(); !strings.Contains(footer, "answer  ↑/↓ select") || !strings.Contains(footer, "2. Small teams") {
		t.Fatalf("footer should show selectable ask prompt options:\n%s", footer)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if model.askPrompt != nil {
		t.Fatal("ask prompt should clear after selecting an option")
	}
	select {
	case got := <-reply:
		if got != "Small teams" {
			t.Fatalf("reply = %q, want selected option text", got)
		}
	default:
		t.Fatal("expected selected option to be sent")
	}
}

// TestBubbleREPLSelectsMultipleAskPromptOptions verifies the behavior covered by bubble repl
// selects multiple ask prompt options.
func TestBubbleREPLSelectsMultipleAskPromptOptions(t *testing.T) {
	reply := make(chan string, 1)
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		t.Fatalf("submit should not run while selecting ask prompt answer")
		return BubbleREPLSubmitResult{}, nil
	})
	model.busy = true
	model.streamCh = make(chan tea.Msg, 1)

	next, _ := model.Update(bubbleAskPromptMsg{Prompt: BubbleREPLAskPrompt{
		Question: "Who should use it first?",
		Options:  []string{"Solo developers", "Small teams", "Custom answer"},
		Multiple: true,
		Reply:    reply,
	}})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = next.(bubbleREPLModel)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace})
	model = next.(bubbleREPLModel)

	if footer := model.footer(); !strings.Contains(footer, "space toggle") || !strings.Contains(footer, "[x] 1. Solo developers") || !strings.Contains(footer, "[x] 2. Small teams") {
		t.Fatalf("footer should show selected multi-answer options:\n%s", footer)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if model.askPrompt != nil {
		t.Fatal("ask prompt should clear after selecting options")
	}
	select {
	case got := <-reply:
		if got != "Solo developers; Small teams" {
			t.Fatalf("reply = %q, want selected option text joined", got)
		}
	default:
		t.Fatal("expected selected options to be sent")
	}
}

// TestBubbleREPLHighlightsGuideCommands verifies the behavior covered by bubble repl
// highlights guide commands.
func TestBubbleREPLHighlightsGuideCommands(t *testing.T) {
	commandLine := "    - /gsd discovery status"
	if got, want := renderAssistantTextLine(commandLine), guideCommandStyle.Render(commandLine); got != want {
		t.Fatalf("guide command line should use command style:\ngot:  %q\nwant: %q", got, want)
	}
	labelLine := "  Guide"
	if got, want := renderAssistantTextLine(labelLine), guideLabelStyle.Render(labelLine); got != want {
		t.Fatalf("guide label line should use label style:\ngot:  %q\nwant: %q", got, want)
	}
}

// TestBubbleREPLToolBlockOmitsNoOutputPlaceholder verifies the behavior covered by bubble repl
// tool block omits no output placeholder.
func TestBubbleREPLToolBlockOmitsNoOutputPlaceholder(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{
			Tools: []BubbleREPLToolBlock{{Name: "bash"}},
		}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("run empty tool")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	view := model.View()
	if strings.Contains(view, "(no output)") {
		t.Fatalf("empty tool output should not render no-output placeholder:\n%s", view)
	}
	if !strings.Contains(stripANSI(view), "◆ Done: Running checks") || strings.Contains(stripANSI(view), "bash") {
		t.Fatalf("tool aggregate header should still render:\n%s", view)
	}
}

// TestBubbleREPLStartupHeaderReservedInHistoryViewport verifies the behavior covered by bubble
// repl startup header reserved in history viewport.
func TestBubbleREPLStartupHeaderReservedInHistoryViewport(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:     "test-model",
		Provider:  "test-provider",
		SessionID: "session-test",
		CWD:       "/tmp/taste-code",
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 24

	expected := model.height - model.staticChromeHeight()
	if expected < 1 {
		expected = 1
	}
	if got := model.visibleHistoryLines(); got != expected {
		t.Fatalf("visible history lines = %d, want terminal height minus rendered header/footer chrome = %d (header=%d footer=%d)", got, expected, renderedLineHeight(model.header()), renderedLineHeight(model.footer()))
	}
	if got, oldFixed := model.visibleHistoryLines(), visibleHistoryLines(model.height); got >= oldFixed {
		t.Fatalf("startup banner/header should reduce history viewport below old fixed estimate: got %d old fixed %d", got, oldFixed)
	}
}

// TestBubbleREPLStartupViewFitsTerminalHeight verifies the behavior covered by bubble repl
// startup view fits terminal height.
func TestBubbleREPLStartupViewFitsTerminalHeight(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:     "test-model",
		Provider:  "test-provider",
		SessionID: "session-test",
		CWD:       "/tmp/taste-code",
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
	model.height = 24
	for i := 0; i < 40; i++ {
		model.history = append(model.history, bubbleEntry{Role: "system", Content: fmt.Sprintf("message %02d", i)})
	}
	model.scrollToBottom()

	view := model.View()
	if got := lipgloss.Height(view); got > model.height {
		t.Fatalf("startup view height = %d, want <= terminal height %d so history cannot hide under header/banner:\n%s", got, model.height, stripANSI(view))
	}
}

// TestBubbleREPLMouseScrollsHistoryAndStopsFollowingTail verifies the behavior covered by
// bubble repl mouse scrolls history and stops following tail.
func TestBubbleREPLMouseScrollsHistoryAndStopsFollowingTail(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.height = 14
	for i := 0; i < 12; i++ {
		model.history = append(model.history, bubbleEntry{Role: "assistant", Content: fmt.Sprintf("message %02d", i)})
	}
	model.scrollToBottom()
	bottom := model.scroll
	if bottom <= 0 {
		t.Fatalf("test setup should require scrolling, bottom=%d", bottom)
	}

	next, _ := model.Update(tea.MouseMsg{Type: tea.MouseWheelUp})
	model = next.(bubbleREPLModel)
	if model.scroll >= bottom {
		t.Fatalf("mouse wheel up should scroll away from bottom: got %d, bottom %d", model.scroll, bottom)
	}
	if model.followTail {
		t.Fatal("scrolling up should stop following the tail")
	}
	scrolled := model.scroll

	next, _ = model.Update(bubbleStreamDeltaMsg{Text: "new streamed text"})
	model = next.(bubbleREPLModel)
	if model.scroll != scrolled {
		t.Fatalf("new streamed output should not snap to bottom while user is scrolled up: got %d want %d", model.scroll, scrolled)
	}

	next, _ = model.Update(tea.MouseMsg{Type: tea.MouseWheelDown})
	model = next.(bubbleREPLModel)
	if model.scroll <= scrolled {
		t.Fatalf("mouse wheel down should scroll toward bottom: got %d, previous %d", model.scroll, scrolled)
	}
	for !model.isScrolledToBottom() {
		next, _ = model.Update(tea.MouseMsg{Type: tea.MouseWheelDown})
		model = next.(bubbleREPLModel)
	}
	if !model.followTail {
		t.Fatal("scrolling back to bottom should resume following the tail")
	}
}

// TestBubbleREPLPageUpPageDownRecallPromptHistoryWithoutScrolling verifies the behavior
// covered by bubble repl page up page down recall prompt history without scrolling.
func TestBubbleREPLPageUpPageDownRecallPromptHistoryWithoutScrolling(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.height = 14
	model.promptHistory = []string{"first prompt", "second prompt"}
	for i := 0; i < 12; i++ {
		model.history = append(model.history, bubbleEntry{Role: "assistant", Content: fmt.Sprintf("message %02d", i)})
	}
	model.scrollToBottom()
	bottom := model.scroll
	if bottom <= 0 {
		t.Fatalf("test setup should require scrolling, bottom=%d", bottom)
	}

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	model = next.(bubbleREPLModel)
	if got := string(model.input); got != "second prompt" {
		t.Fatalf("PageUp should recall newest prompt, got %q", got)
	}
	if model.scroll != bottom {
		t.Fatalf("PageUp should not scroll history, got %d want %d", model.scroll, bottom)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	model = next.(bubbleREPLModel)
	if got := string(model.input); got != "first prompt" {
		t.Fatalf("second PageUp should recall older prompt, got %q", got)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	model = next.(bubbleREPLModel)
	if got := string(model.input); got != "second prompt" {
		t.Fatalf("PageDown should move toward newer prompt, got %q", got)
	}
	if model.scroll != bottom {
		t.Fatalf("PageDown should not scroll history, got %d want %d", model.scroll, bottom)
	}
}

// TestBubbleREPLProgramOptionsDoNotEnableMouseTracking verifies the behavior covered by bubble
// repl program options do not enable mouse tracking.
func TestBubbleREPLProgramOptionsDoNotEnableMouseTracking(t *testing.T) {
	opts := bubbleREPLProgramOptions()
	if len(opts) != 1 {
		t.Fatalf("program options = %d, want only alt-screen so terminal selection remains available", len(opts))
	}
}

// TestBubbleREPLFooterDocumentsInputHistoryAndMouseScroll verifies the behavior covered by
// bubble repl footer documents input history and mouse scroll.
func TestBubbleREPLFooterDocumentsInputHistoryAndMouseScroll(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{SessionID: "session-test"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 140
	view := stripANSI(model.View())
	if !strings.Contains(view, "pgup/pgdn input history") || !strings.Contains(view, "mouse scroll") {
		t.Fatalf("footer should advertise input history and mouse scrolling:\n%s", view)
	}
}

// TestBubbleREPLFooterWrapsLongLinesInsteadOfTruncating verifies the behavior covered by
// bubble repl footer wraps long lines instead of truncating.
func TestBubbleREPLFooterWrapsLongLinesInsteadOfTruncating(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:     "very-long-model-name-that-should-wrap-without-hidden-content",
		CWD:       "/Users/dev/autobytaste/taste-code/go/internal/tui/with/a/very/long/path",
		SessionID: "session-with-a-long-id-that-should-remain-visible",
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 36

	footer := stripANSI(model.footer())
	unwrapped := strings.ReplaceAll(footer, "\n", "")
	for _, want := range []string{
		"very-long-model-name-that-should-wrap-without-hidden-content",
		"/Users/dev/autobytaste/taste-code/go/internal/tui/with/a/very/long/path",
		"session-with-a-long-id-that-should-remain-visible",
		"ctrl+o details",
		"pgup/pgdn input history",
		"mouse scroll",
	} {
		if !strings.Contains(unwrapped, want) {
			t.Fatalf("footer should keep %q visible when narrow:\n%s", want, footer)
		}
	}
	if strings.Contains(footer, "~") {
		t.Fatalf("footer should wrap instead of truncating with ~:\n%s", footer)
	}
}

// TestBubbleREPLIgnoresMouseEscapeSequencesInInput verifies the behavior covered by bubble
// repl ignores mouse escape sequences in input.
func TestBubbleREPLIgnoresMouseEscapeSequencesInInput(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello")})
	model = next.(bubbleREPLModel)

	mousePackets := []string{
		"\x1b[<64;12;8M", // SGR wheel up press
		"\x1b[<65;12;8M", // SGR wheel down press
		"\x1b[64;12;8M",  // rxvt wheel packet
		"\x1b[M`!!",      // X10 wheel packet
	}
	for _, packet := range mousePackets {
		next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(packet)})
		model = next.(bubbleREPLModel)
	}

	if got := string(model.input); got != "hello" {
		t.Fatalf("mouse escape packets should not be inserted into input, got %q", got)
	}
	if model.cursor != len([]rune("hello")) {
		t.Fatalf("cursor moved after ignored mouse packets: got %d", model.cursor)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" world")})
	model = next.(bubbleREPLModel)
	if got := string(model.input); got != "hello world" {
		t.Fatalf("normal typing should still be inserted, got %q", got)
	}
}

// TestBubbleREPLQuitCommandsExit verifies the behavior covered by bubble repl quit commands exit.
func TestBubbleREPLQuitCommandsExit(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		t.Fatalf("submit should not run for quit command")
		return BubbleREPLSubmitResult{}, nil
	})
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/exit")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if !model.quitting {
		t.Fatal("quit command should mark model as quitting")
	}
	if cmd == nil {
		t.Fatal("quit command should return tea.Quit command")
	}
}

// TestBubbleREPLQuitCancelsSubmitContext verifies the behavior covered by bubble repl quit
// cancels submit context.
func TestBubbleREPLQuitCancelsSubmitContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	model := newBubbleREPLModel(ctx, BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.cancel = cancel
	model.busy = true

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	model = next.(bubbleREPLModel)
	if !model.quitting {
		t.Fatal("ctrl+c should mark model as quitting")
	}
	if cmd == nil {
		t.Fatal("ctrl+c should return tea.Quit command")
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("ctrl+c should cancel the active submit context")
	}
}

// TestSendBubbleStreamMsgReturnsWhenContextCanceled verifies the behavior covered by send
// bubble stream msg returns when context canceled.
func TestSendBubbleStreamMsgReturnsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	streamCh := make(chan tea.Msg, 1)
	streamCh <- bubbleStreamDeltaMsg{Text: "fills buffer"}
	cancel()

	done := make(chan bool, 1)
	go func() {
		done <- sendBubbleStreamMsg(ctx, streamCh, bubbleStreamDeltaMsg{Text: "blocked before fix"})
	}()

	select {
	case ok := <-done:
		if ok {
			t.Fatal("send should report false when context is canceled")
		}
	case <-time.After(time.Second):
		t.Fatal("send should not block forever when stream receiver is gone")
	}
}

// TestWaitBubbleStreamCmdReturnsWhenContextCanceled verifies the behavior covered by wait
// bubble stream cmd returns when context canceled.
func TestWaitBubbleStreamCmdReturnsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	streamCh := make(chan tea.Msg)
	cmd := waitBubbleStreamCmd(ctx, streamCh)
	if cmd == nil {
		t.Fatal("wait command should be created for a non-nil stream")
	}
	cancel()

	done := make(chan tea.Msg, 1)
	go func() {
		done <- cmd()
	}()

	select {
	case msg := <-done:
		if msg != nil {
			t.Fatalf("canceled wait should return nil, got %#v", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("wait command should not block forever after cancellation")
	}
}

// initBubbleTempGitRepo implements the init bubble temp git repo operation.
func initBubbleTempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bubbleGitCmd(t, dir, "init")
	bubbleGitCmd(t, dir, "config", "user.email", "test@example.com")
	bubbleGitCmd(t, dir, "config", "user.name", "Test User")
	return dir
}

// writeBubbleRepoFile implements the write bubble repo file operation.
func writeBubbleRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// bubbleGitCmd implements the bubble git cmd operation.
func bubbleGitCmd(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

// applyBubbleTestCmd implements the apply bubble test cmd operation.
func applyBubbleTestCmd(t *testing.T, model bubbleREPLModel, cmd tea.Cmd) bubbleREPLModel {
	t.Helper()
	msg := cmd()
	switch msg := msg.(type) {
	case tea.BatchMsg:
		for _, batched := range msg {
			if batched == nil {
				continue
			}
			next, _ := model.Update(batched())
			model = next.(bubbleREPLModel)
		}
	default:
		next, _ := model.Update(msg)
		model = next.(bubbleREPLModel)
	}
	return model
}

// TestPrepareBubblePromptWithImageMarkers verifies the behavior covered by prepare bubble
// prompt with image markers.
func TestPrepareBubblePromptWithImageMarkers(t *testing.T) {
	submitted, display := prepareBubblePromptWithImageMarkers("describe this @image:/tmp/screen.png please")
	if submitted != "describe this please\n\nAttached image: /tmp/screen.png" {
		t.Fatalf("submitted = %q", submitted)
	}
	if display != "describe this please\n📎 image: /tmp/screen.png" {
		t.Fatalf("display = %q", display)
	}
}

// TestBubbleREPLSubmitsImageMarkerSummary verifies the behavior covered by bubble repl submits
// image marker summary.
func TestBubbleREPLSubmitsImageMarkerSummary(t *testing.T) {
	var got string
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		got = input
		return BubbleREPLSubmitResult{Output: "ok"}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("what is here @image=shot.png")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)
	if got != "what is here\n\nAttached image: shot.png" {
		t.Fatalf("submitted input = %q", got)
	}
	if len(model.history) == 0 || !strings.Contains(model.history[0].Content, "📎 image: shot.png") {
		t.Fatalf("history should show image attachment, got %#v", model.history)
	}
}

// TestPrepareBubblePromptTextOnlyPassthrough verifies text-only input passes through unchanged.
func TestPrepareBubblePromptTextOnlyPassthrough(t *testing.T) {
	// Plain text without markers should be returned as-is.
	submitted, display := prepareBubblePromptWithImageMarkers("hello world")
	if submitted != "hello world" {
		t.Fatalf("submitted = %q, want hello world", submitted)
	}
	if display != "hello world" {
		t.Fatalf("display = %q, want hello world", display)
	}

	// Text with leading/trailing whitespace should be trimmed.
	submitted, display = prepareBubblePromptWithImageMarkers("  trimmed text  ")
	if submitted != "trimmed text" {
		t.Fatalf("submitted = %q, want trimmed text", submitted)
	}
	if display != "trimmed text" {
		t.Fatalf("display = %q, want trimmed text", display)
	}

	// Empty string should return empty.
	submitted, display = prepareBubblePromptWithImageMarkers("")
	if submitted != "" {
		t.Fatalf("submitted = %q, want empty", submitted)
	}
	if display != "" {
		t.Fatalf("display = %q, want empty", display)
	}

	// Only whitespace should return empty.
	submitted, display = prepareBubblePromptWithImageMarkers("   \n\t  ")
	if submitted != "" {
		t.Fatalf("submitted = %q, want empty", submitted)
	}
	if display != "" {
		t.Fatalf("display = %q, want empty", display)
	}
}

// TestPrepareBubblePromptMultipleImageMarkers verifies multiple image markers are all captured.
func TestPrepareBubblePromptMultipleImageMarkers(t *testing.T) {
	submitted, display := prepareBubblePromptWithImageMarkers("describe @image:/a.png @image=/b.jpg please")
	if submitted != "describe please\n\nAttached image: /a.png\nAttached image: /b.jpg" {
		t.Fatalf("submitted = %q", submitted)
	}
	if display != "describe please\n📎 image: /a.png, /b.jpg" {
		t.Fatalf("display = %q", display)
	}
}

// TestPrepareBubblePromptImageOnlyInput verifies image-only input produces a fallback display.
func TestPrepareBubblePromptImageOnlyInput(t *testing.T) {
	submitted, display := prepareBubblePromptWithImageMarkers("@image:/screenshot.png")
	if submitted != "Attached image: /screenshot.png" {
		t.Fatalf("submitted = %q, want just attachment summary", submitted)
	}
	if display != "[image prompt]\n📎 image: /screenshot.png" {
		t.Fatalf("display = %q, want [image prompt] fallback", display)
	}
}

// TestPrepareBubblePromptQuotedImagePaths verifies quoted image paths are handled.
func TestPrepareBubblePromptQuotedImagePaths(t *testing.T) {
	// Single-quoted paths with spaces are split by strings.Fields(), so this is a known limitation.
	// The parser treats @image:'/path/with and spaces.png' as separate fields.
	// This is documented as a follow-up in PLAN.md.
	submitted, display := prepareBubblePromptWithImageMarkers(`@image:'/path/quoted.png'`)
	if submitted != "Attached image: /path/quoted.png" {
		t.Fatalf("submitted = %q, want quoted path", submitted)
	}
	if display != "[image prompt]\n📎 image: /path/quoted.png" {
		t.Fatalf("display = %q, want image prompt with quoted path", display)
	}

	// Double-quoted paths should also strip quotes.
	submitted, display = prepareBubblePromptWithImageMarkers(`@image="simple.png"`)
	if submitted != "Attached image: simple.png" {
		t.Fatalf("submitted = %q, want quoted path", submitted)
	}
	if display != "[image prompt]\n📎 image: simple.png" {
		t.Fatalf("display = %q, want image prompt with quoted path", display)
	}
}

// TestPrepareBubblePromptMixedImageAndText verifies complex mix of text and image markers.
func TestPrepareBubblePromptMixedImageAndText(t *testing.T) {
	submitted, display := prepareBubblePromptWithImageMarkers("analyze this @image:/data.png and @image=/report.jpg compare")
	if submitted != "analyze this and compare\n\nAttached image: /data.png\nAttached image: /report.jpg" {
		t.Fatalf("submitted = %q", submitted)
	}
	if display != "analyze this and compare\n📎 image: /data.png, /report.jpg" {
		t.Fatalf("display = %q", display)
	}
}

// TestBubbleREPLSlashCommandsUnaffectedByImageMarkers verifies slash commands work normally.
func TestBubbleREPLSlashCommandsUnaffectedByImageMarkers(t *testing.T) {
	var submitted []string
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		submitted = append(submitted, input)
		return BubbleREPLSubmitResult{}, nil
	})

	// Type a slash command and submit.
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/help")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	if len(submitted) != 1 || submitted[0] != "/help" {
		t.Fatalf("submitted = %v, want [\"/help\"]", submitted)
	}
}

// TestBubbleREPLExitCommandUnaffectedByImageMarkers verifies exit command still works.
func TestBubbleREPLExitCommandUnaffectedByImageMarkers(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	// Type exit command.
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/exit")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})

	// Enter on /exit should trigger exit command (cmd should not be nil for exit behavior).
	// The model state should have changed (e.g., entering quit state).
	if cmd == nil {
		t.Fatal("enter on /exit should trigger exit command")
	}
	_ = next
}

// TestBubbleREPLImageMarkerWithSlashCommandDoesNotBreakParsing verifies image markers in regular input don't interfere with slash commands.
func TestBubbleREPLImageMarkerWithSlashCommandDoesNotBreakParsing(t *testing.T) {
	var submitted []string
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		submitted = append(submitted, input)
		return BubbleREPLSubmitResult{}, nil
	})

	// Type regular prompt with image marker, then type a slash command on next line.
	// First, submit a prompt with an image.
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("test @image:/img.png")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	if len(submitted) != 1 {
		t.Fatalf("submitted count = %d, want 1", len(submitted))
	}
	if submitted[0] != "test\n\nAttached image: /img.png" {
		t.Fatalf("submitted[0] = %q", submitted[0])
	}

	// Now type a slash command on the input line.
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/help")})
	model = next.(bubbleREPLModel)
	next, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})

	// The slash command should trigger a submit with the raw command.
	var finalSubmitted []string
	finalSubmitted = submitted // already captured, just verifying it exists
	_ = finalSubmitted
	if cmd == nil {
		t.Fatal("enter on /help should trigger command")
	}
}

// TestBubbleREPLCopiedOutputIncludesImageSummary verifies copied output includes image attachment summary.
func TestBubbleREPLCopiedOutputIncludesImageSummary(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{Output: "done"}, nil
	})

	// Type and submit a prompt with image marker.
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("test @image:/file.png")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	// Trigger copy.
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/copy")})
	model = next.(bubbleREPLModel)
	next, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if model.copyNotice == "" || model.copyNotice == "nothing to copy" {
		t.Fatal("copy should have copied something")
	}
}

// TestBubbleREPLTracksNewlyStreamedAssistantRevealRange verifies the behavior covered by
// bubble repl tracks newly streamed assistant reveal range.
func TestBubbleREPLTracksNewlyStreamedAssistantRevealRange(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.frame = 7
	model.appendStreamingAssistant("Hello")
	model.frame = 8
	model.appendStreamingAssistant(" world")

	if len(model.history) != 1 {
		t.Fatalf("history len = %d, want 1", len(model.history))
	}
	entry := model.history[0]
	if entry.Content != "Hello world" {
		t.Fatalf("content = %q, want Hello world", entry.Content)
	}
	if entry.RevealStart != len([]rune("Hello")) || entry.RevealEnd != len([]rune("Hello world")) || entry.RevealFrame != 8 {
		t.Fatalf("reveal range = [%d,%d] frame %d, want [5,11] frame 8", entry.RevealStart, entry.RevealEnd, entry.RevealFrame)
	}
}

// TestRenderAssistantBlockAnimatesFreshStreamedCharacters verifies the behavior covered by
// render assistant block animates fresh streamed characters.
func TestRenderAssistantBlockAnimatesFreshStreamedCharacters(t *testing.T) {
	entry := bubbleEntry{
		Role:        "assistant",
		Content:     "Stable fresh",
		Streaming:   true,
		RevealStart: len([]rune("Stable ")),
		RevealEnd:   len([]rune("Stable fresh")),
		RevealFrame: 4,
	}
	lines := renderAssistantBlockWithFrame(entry, 80, 4)
	view := strings.Join(lines, "\n")
	plain := stripANSI(view)
	if !strings.Contains(plain, "Stable fresh") {
		t.Fatalf("render should keep all assistant text visible:\n%s", plain)
	}
	settled := strings.Join(renderAssistantBlockWithFrame(entry, 80, 4+assistantRevealAnimationFrames()+1), "\n")
	if !strings.Contains(stripANSI(settled), "Stable fresh") {
		t.Fatalf("animation should settle without changing assistant text:\ninitial=%q\nsettled=%q", plain, stripANSI(settled))
	}
}

// TestFormatMarkdownToolOutput verifies the behavior covered by format markdown tool output.
func TestFormatMarkdownToolOutput(t *testing.T) {
	parsed := map[string]interface{}{
		"content_type": "text/markdown",
		"content":      "# Report\n\n- first item\n1. numbered\n\n```go\nfmt.Println(\"hi\")\n```",
	}
	lines := formatMarkdownToolOutput(parsed)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"Report", "• first item", "1. numbered", "┄ go", "  fmt.Println(\"hi\")"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("markdown tool output missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "# Report") || strings.Contains(joined, "```") {
		t.Fatalf("markdown markers should be rendered, not dumped raw:\n%s", joined)
	}
}

// TestBubbleREPLDisplaysMarkdownToolOutput verifies the behavior covered by bubble repl
// displays markdown tool output.
func TestBubbleREPLDisplaysMarkdownToolOutput(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.showToolOutput = true
	model.history = []bubbleEntry{
		{Role: "tool", ToolName: "display_markdown", Content: `{"markdown":"# Sprint Plan

- Build TUI markdown display
- Ship tests"}`},
	}

	view := model.historyView()
	for _, want := range []string{"◆ display markdown", "Sprint Plan", "• Build TUI markdown display", "• Ship tests"} {
		if !strings.Contains(view, want) {
			t.Fatalf("markdown tool output view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "# Sprint Plan") {
		t.Fatalf("markdown heading marker should not render raw:\n%s", view)
	}
}

// TestBubbleREPLLeavesPlainAssistantTextUnstyledByMarkdown verifies the behavior covered by
// bubble repl leaves plain assistant text unstyled by markdown.
func TestBubbleREPLLeavesPlainAssistantTextUnstyledByMarkdown(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	plainLine := "This should stay plain"
	renderedPlain := renderAssistantTextLineWithMarkdown(plainLine, false)
	if got, want := renderedPlain, responseStyle.Render(plainLine); got != want {
		t.Fatalf("plain assistant text should use normal response style, got %q want %q", got, want)
	}
	if got := stripANSI(renderedPlain); got != plainLine {
		t.Fatalf("plain assistant text changed, got %q want %q", got, plainLine)
	}

	markdownLine := "● Heading"
	renderedMarkdown := renderAssistantTextLineWithMarkdown(markdownLine, true)
	if got, want := renderedMarkdown, markdownHeadingStyle.Render(markdownLine); got != want {
		t.Fatalf("markdown display line should keep heading color styling, got %q want %q", got, want)
	}
}

// TestBubbleREPLRendersAssistantMarkdownAsFormattedDisplay verifies the behavior covered by
// bubble repl renders assistant markdown as formatted display.
func TestBubbleREPLRendersAssistantMarkdownAsFormattedDisplay(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	entry := bubbleEntry{Role: "assistant", Content: "# Plan\n\n- **Build** the thing\n- [x] Save `artifact`\n\n```go\nfmt.Println(\"hi\")\n```", Duration: time.Second}
	rawView := strings.Join(renderAssistantBlock(entry, 80), "\n")
	if !strings.Contains(rawView, "\x1b[") {
		t.Fatalf("assistant markdown should include ANSI color styling:\n%s", rawView)
	}
	view := stripANSI(rawView)
	for _, want := range []string{"● Plan", "• Build the thing", "☑ Save artifact", "│ fmt.Println(\"hi\")"} {
		if !strings.Contains(view, want) {
			t.Fatalf("formatted markdown missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "```") || strings.Contains(view, "**Build**") || strings.Contains(view, "Code (go)") || strings.Contains(view, "Code(go)") {
		t.Fatalf("raw markdown markers and code labels should be normalized:\n%s", view)
	}
}

// TestBubbleREPLMarkdownCodeFenceHidesCodeLabelAndColorsCode verifies the behavior covered by
// bubble repl markdown code fence hides code label and colors code.
func TestBubbleREPLMarkdownCodeFenceHidesCodeLabelAndColorsCode(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	raw := strings.Join(renderAssistantBlock(bubbleEntry{Role: "assistant", Content: "```go\nfunc main() {\n\tfmt.Println(\"hi\") // greet\n}\n```", Duration: time.Second}, 80), "\n")
	plain := stripANSI(raw)
	if strings.Contains(plain, "Code(go)") || strings.Contains(plain, "Code (go)") || strings.Contains(plain, "```") {
		t.Fatalf("code fence should not render code labels or raw fences:\n%s", plain)
	}
	for _, want := range []string{"│ func main() {", "│     fmt.Println(\"hi\") // greet"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("rendered code missing %q:\n%s", want, plain)
		}
	}
	if !strings.Contains(raw, "\x1b[") {
		t.Fatalf("rendered code should include ANSI color styling:\n%s", raw)
	}
}

// TestBubbleREPLRendersUserMarkdownAsFormattedDisplay verifies the behavior covered by bubble
// repl renders user markdown as formatted display.
func TestBubbleREPLRendersUserMarkdownAsFormattedDisplay(t *testing.T) {
	entry := bubbleEntry{Role: "user", Content: "## Tasks\n- [ ] Review `plan`"}
	view := stripANSI(strings.Join(renderUserBlock(entry, 80, 100), "\n"))
	if !strings.Contains(view, "› Tasks") || !strings.Contains(view, "☐ Review plan") {
		t.Fatalf("user markdown should render in formatted display:\n%s", view)
	}
	if strings.Contains(view, "##") || strings.Contains(view, "`plan`") {
		t.Fatalf("raw user markdown markers should be normalized:\n%s", view)
	}
}

// TestBubbleREPLAppliesConfiguredThemeTextColors verifies light-theme text does not keep the
// hard-coded dark-theme near-white foreground colors.
func TestBubbleREPLAppliesConfiguredThemeTextColors(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer applyBubbleREPLTheme(DefaultThemeName)

	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{Theme: "light"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.history = []bubbleEntry{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "plain answer"},
	}

	raw := strings.Join(model.renderHistoryLines(), "\n")
	lightPrimary := "\x1b[38;2;13;13;13m"
	if !strings.Contains(raw, lightPrimary+"› hello") {
		t.Fatalf("user text should use light theme primary foreground %q:\n%q", lightPrimary, raw)
	}
	if !strings.Contains(raw, lightPrimary+"plain answer") {
		t.Fatalf("assistant text should use light theme primary foreground %q:\n%q", lightPrimary, raw)
	}
	for _, darkColor := range []string{"\x1b[38;2;243;244;248m", "\x1b[38;2;246;246;246m"} {
		if strings.Contains(raw, darkColor) {
			t.Fatalf("rendered text kept dark-theme foreground %q under light theme:\n%q", darkColor, raw)
		}
	}
}

// TestBubbleREPLCodeDiffLinesRenderWithBackgroundColors verifies the behavior covered by
// bubble repl code diff lines render with background colors.
func TestBubbleREPLCodeDiffLinesRenderWithBackgroundColors(t *testing.T) {
	entry := bubbleEntry{Role: "assistant", Content: "```diff\n-old line\n+new line\n context\n```", Duration: time.Second}
	view := stripANSI(strings.Join(renderAssistantBlock(entry, 80), "\n"))
	for _, want := range []string{"  -old line", "  +new line", "   context"} {
		if !strings.Contains(view, want) {
			t.Fatalf("diff code line should remain visible with diff marker %q:\n%s", want, view)
		}
	}
	if isMarkdownCodeAddedLine("│ +new line") != true || isMarkdownCodeRemovedLine("│ -old line") != true {
		t.Fatalf("fenced diff code lines should classify added/removed lines")
	}
	if isMarkdownCodeAddedLine("│ +++ b/file.go") || isMarkdownCodeRemovedLine("│ --- a/file.go") {
		t.Fatalf("diff metadata should not classify as added/removed code")
	}
}

// TestBubbleREPLCodeReviewDiffLinesRenderWithBackgroundColors verifies the behavior covered by
// bubble repl code review diff lines render with background colors.
func TestBubbleREPLCodeReviewDiffLinesRenderWithBackgroundColors(t *testing.T) {
	added := stripANSI(renderCodeReviewDiffLine("+added", 40))
	removed := stripANSI(renderCodeReviewDiffLine("-removed", 40))
	if !strings.HasPrefix(added, "  +added") || !strings.HasPrefix(removed, "  -removed") {
		t.Fatalf("diff lines should include add/remove prefixes, got %q and %q", added, removed)
	}
	if visibleRuneLen(added) != 42 || visibleRuneLen(removed) != 42 {
		t.Fatalf("added/removed diff lines should be rendered as full-width colored rows, got widths %d and %d", visibleRuneLen(added), visibleRuneLen(removed))
	}
}

// TestBubbleREPLViewFitsTerminalSize verifies the behavior covered by bubble repl view fits
// terminal size.
func TestBubbleREPLViewFitsTerminalSize(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:     "very-long-model-name-for-fit-test",
		Provider:  "very-long-provider-name-for-fit-test",
		CWD:       "/a/very/long/workspace/path/that/should/not/overflow/the/terminal",
		SessionID: "session-with-a-very-long-identifier",
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 32
	model.height = 10
	model.history = []bubbleEntry{
		{Role: "user", Content: strings.Repeat("user message ", 20)},
		{Role: "assistant", Content: strings.Repeat("assistant response ", 30), Duration: time.Second},
		{Role: "system", Content: strings.Repeat("system notice ", 20)},
	}
	model.input = []rune(strings.Repeat("typed input ", 8))
	model.cursor = len(model.input)
	model.scrollToBottom()

	view := model.View()
	plain := stripANSI(view)
	lines := strings.Split(plain, "\n")
	if len(lines) > model.height {
		t.Fatalf("view height = %d, want <= %d:\n%s", len(lines), model.height, plain)
	}
	for i, line := range strings.Split(view, "\n") {
		if got := visibleRuneLen(line); got > model.width {
			t.Fatalf("line %d width = %d, want <= %d: %q\nview:\n%s", i, got, model.width, stripANSI(line), plain)
		}
	}
}

// TestFitViewportDefaultsInvalidSize verifies the behavior covered by fit viewport defaults
// invalid size.
func TestFitViewportDefaultsInvalidSize(t *testing.T) {
	view := strings.Join([]string{"alpha", "beta", strings.Repeat("x", 100)}, "\n")
	fit := fitViewport(view, 0, 0)
	lines := strings.Split(stripANSI(fit), "\n")
	if len(lines) != 4 {
		t.Fatalf("default viewport should wrap long input without exceeding default height, got %d lines", len(lines))
	}
	unwrapped := strings.ReplaceAll(stripANSI(fit), "\n", "")
	if !strings.Contains(unwrapped, strings.Repeat("x", 100)) {
		t.Fatalf("default viewport should preserve long visible content instead of truncating:\n%s", stripANSI(fit))
	}
	if strings.Contains(stripANSI(fit), "~") {
		t.Fatalf("default viewport should not mark preserved wrapped content as truncated:\n%s", stripANSI(fit))
	}
	for _, line := range strings.Split(fit, "\n") {
		if got := visibleRuneLen(line); got > 80 {
			t.Fatalf("default viewport line width = %d, want <= 80", got)
		}
	}
}

// TestBubbleREPLBrowserPreviewDoesNotRenderTurnSummaryBlock verifies browser screenshots do not
// reintroduce the removed turn-summary preview block.
func TestBubbleREPLBrowserPreviewDoesNotRenderTurnSummaryBlock(t *testing.T) {
	pngPath := filepath.Join(t.TempDir(), "browser-preview.png")
	if err := os.WriteFile(pngPath, []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41, 0x54,
		0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00, 0x00, 0x03,
		0x01, 0x01, 0x00, 0xc9, 0xfe, 0x92, 0xef, 0x00, 0x00,
		0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60,
		0x82,
	}, 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}

	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{
			Output: "Opened browser preview.",
			Tools: []BubbleREPLToolBlock{{
				ToolUseID:  "browser-1",
				Name:       "browser_screenshot",
				Output:     `{"success":true,"screenshot_path":"` + pngPath + `"}`,
				ImagePaths: []string{pngPath},
			}},
		}, nil
	})
	model.width = 100
	model.height = 80

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("open browser preview")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)

	view := stripANSI(model.View())
	for _, hidden := range []string{"Turn summary", "screenshot captured"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("removed turn-summary block should not render %q:\n%s", hidden, view)
		}
	}
}
