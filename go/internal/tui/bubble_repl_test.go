package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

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
		!strings.Contains(view, "● world") ||
		!strings.Contains(view, "Cooked for") {
		t.Fatalf("view did not include conversation:\n%s", view)
	}
}

func TestPixelRobotTigerLogoMatchesReferenceFootprint(t *testing.T) {
	logo := pixelRobotTigerLogo()
	lines := strings.Split(logo, "\n")
	if len(lines) != 9 {
		t.Fatalf("logo lines = %d, want 9", len(lines))
	}
	if width := lipgloss.Width(logo); width != 9 {
		t.Fatalf("logo width = %d, want 9", width)
	}
}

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
	if !strings.Contains(model.View(), "● hello") {
		t.Fatalf("view should include streamed delta before completion:\n%s", model.View())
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
	if !strings.Contains(model.View(), "Done (stop)") {
		t.Fatalf("view should include done finish reason:\n%s", model.View())
	}
}

func TestBubbleREPLBulletStaysWithFirstResponseLine(t *testing.T) {
	lines := renderAssistantBlock(bubbleEntry{Role: "assistant", Content: ""}, 40)
	if len(lines) == 0 || !strings.Contains(lines[0], "● (no output)") {
		t.Fatalf("bullet should stay with fallback content, got %#v", lines)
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

func TestBubbleREPLProviderStatusDisplaysImmediately(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{Provider: "openai"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{Output: "ok"}, nil
	})

	if initCmd := model.Init(); initCmd != nil {
		t.Fatal("init should not start logo animation")
	}
	if status := model.providerStatus(); !strings.Contains(status, "openai connected") {
		t.Fatalf("idle status = %q, want provider connected", status)
	}
	if view := model.View(); !strings.Contains(view, "openai connected") {
		t.Fatalf("footer should show provider immediately:\n%s", view)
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

func TestBubbleREPLDisplaysContextWindowProgressInFooter(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{
		Model:       "test-model",
		ContextUsed: 50_000,
		ContextMax:  200_000,
	}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	view := model.View()
	if !strings.Contains(view, "ctx") || !strings.Contains(view, "50k/200k") || !strings.Contains(view, "25%") {
		t.Fatalf("footer should include context progress:\n%s", view)
	}
}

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
	if !strings.Contains(view, "tool: bash") || !strings.Contains(view, "created readme.md") || !strings.Contains(view, "● done") {
		t.Fatalf("view should include tool block and assistant response:\n%s", view)
	}
}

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
