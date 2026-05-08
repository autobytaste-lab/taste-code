package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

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
	if strings.Contains(view, "Writing") {
		t.Fatalf("view should not show duplicate writing spinner before assistant content arrives:\n%s", view)
	}
	if status := stripANSI(model.activeMainContentStatus()); strings.TrimSpace(status) != "" {
		t.Fatalf("active status should be suppressed while the assistant placeholder renders thinking, got %q", status)
	}
	if !model.hasStreamingAssistant() {
		t.Fatal("submit should create a streaming assistant placeholder")
	}
}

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
	if !strings.Contains(phase, "Thinking") {
		t.Fatalf("active main content status should show thinking: %q", phase)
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

func TestFitLineCountsANSISequencesAsZeroWidth(t *testing.T) {
	styledThinking := animatedPhaseLabel("Thinking", 3)
	if visible := stripANSI(fitLine("  "+styledThinking, 10)); visible != "  Thinking" {
		t.Fatalf("fitLine should preserve full visible thinking label, got %q", visible)
	}
	if visible := stripANSI(fitLine("  "+styledThinking+" extra", 12)); visible != "  Thinking ~" {
		t.Fatalf("fitLine should truncate by visible width after full label, got %q", visible)
	}
}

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
	if strings.Contains(view, "Thinking") {
		t.Fatalf("empty thinking placeholder should be removed after tool starts:\n%s", view)
	}
	if !strings.Contains(view, "Exploring") {
		t.Fatalf("running tool section should show an animated phase spinner:\n%s", view)
	}
	if !strings.Contains(view, "Exploring running") {
		t.Fatalf("tool should be visible after replacing placeholder:\n%s", view)
	}
}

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

func TestBubbleREPLFormatsSubsecondCookedDuration(t *testing.T) {
	if got := formatCookedDuration(350 * time.Millisecond); got != "350ms" {
		t.Fatalf("duration = %q, want 350ms", got)
	}
	if got := formatCookedDuration(1500 * time.Millisecond); got != "1.5s" {
		t.Fatalf("duration = %q, want 1.5s", got)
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
	if !strings.Contains(view, "Writing") || !strings.Contains(view, "hello") {
		t.Fatalf("view should include live writing status and streamed delta before completion:\n%s", view)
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

func TestBubbleREPLDisplaysFileChangeDiffForWriteFile(t *testing.T) {
	output := `{"type":"create","filePath":"README.md","content":"old\nnew\n","structuredPatch":[{"oldStart":1,"oldLines":1,"newStart":1,"newLines":3,"lines":["+old","+new","+"]}]}`
	entry := bubbleEntry{
		Role:     "tool",
		ToolName: "write_file",
		Content:  output,
	}
	collapsed := strings.Join(renderToolBlock(entry, 100, false), "\n")
	if !strings.Contains(collapsed, "◆ write README.md") ||
		!strings.Contains(collapsed, "README.md  wrote 2 lines") ||
		!strings.Contains(collapsed, "@@ -1,1 +1,3 @@") ||
		!strings.Contains(collapsed, "+    1 | old") ||
		!strings.Contains(collapsed, "+    2 | new") ||
		strings.Contains(collapsed, "output hidden") {
		t.Fatalf("write_file should show compact file-change diff by default:\n%s", collapsed)
	}

	expanded := strings.Join(renderToolBlock(entry, 100, true), "\n")
	if !strings.Contains(expanded, "◆ write README.md") ||
		!strings.Contains(expanded, "README.md  wrote 2 lines") ||
		!strings.Contains(expanded, "@@ -1,1 +1,3 @@") ||
		!strings.Contains(expanded, "+    1 | old") ||
		!strings.Contains(expanded, "+    2 | new") ||
		strings.Contains(expanded, "output hidden") {
		t.Fatalf("ctrl+o should show file-change diff details:\n%s", expanded)
	}
}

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
	if !strings.Contains(strings.Join(lines, "\n"), "Writing") {
		t.Fatalf("streaming assistant should show animated writing status, got %#v", lines)
	}
	lines = renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello", Streaming: true}, 80, 1)
	if strings.Contains(strings.Join(lines, "\n"), "Writing.") || strings.Contains(strings.Join(lines, "\n"), "Writing…") {
		t.Fatalf("streaming assistant should not animate writing dots, got %#v", lines)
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

func TestBubbleREPLStreamingStatusStaysAboveFirstAssistantOutput(t *testing.T) {
	lines := renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "first output", Streaming: true}, 80, 0)
	writingLine := -1
	outputLine := -1
	for i, line := range lines {
		if writingLine < 0 && strings.Contains(line, "Writing") {
			writingLine = i
		}
		if outputLine < 0 && strings.Contains(line, "first output") {
			outputLine = i
		}
	}
	if writingLine < 0 || outputLine < 0 {
		t.Fatalf("streaming response should render writing status and output, got %#v", lines)
	}
	if writingLine >= outputLine {
		t.Fatalf("writing status should stay above first output, got %#v", lines)
	}
}

func TestBubbleREPLAssistantBulletStaysStaticWhileStreaming(t *testing.T) {
	streaming0 := assistantBulletFrame(0)
	streaming1 := assistantBulletFrame(1)
	if streaming0 != streaming1 || streaming0 != "●" {
		t.Fatalf("streaming bullet should remain static, got %q then %q", streaming0, streaming1)
	}

	lines := renderAssistantBlockWithFrame(bubbleEntry{Role: "assistant", Content: "hello", Streaming: true}, 80, 1)
	if !strings.Contains(strings.Join(lines, "\n"), streaming1+" ") || strings.Contains(strings.Join(lines, "\n"), streaming1+" hello") {
		t.Fatalf("streaming response should use static bullet on status line only, got %#v", lines)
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

func TestContextWindowPercentStartsAtOneForNonZeroUsage(t *testing.T) {
	if got := contextWindowPercent(1, 200_000); got != 1 {
		t.Fatalf("percent = %d, want 1", got)
	}
	if got := contextWindowPercent(300_000, 200_000); got != 100 {
		t.Fatalf("percent = %d, want 100", got)
	}
}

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
	for _, want := range []string{"prompt 1.2s", "ttft 1.5s", "decode 900ms", "24.5 tok/s", "12 out"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view should display live token metric %q:\n%s", want, view)
		}
	}

	next, _ = model.Update(bubbleSubmitDoneMsg{
		Result:   BubbleREPLSubmitResult{},
		Duration: 2 * time.Second,
	})
	model = next.(bubbleREPLModel)
	view = model.View()
	for _, want := range []string{"Cooked for 2.0s", "prompt 1.2s", "ttft 1.5s", "decode 900ms", "24.5 tok/s"} {
		if !strings.Contains(view, want) {
			t.Fatalf("completed assistant entry should preserve token metric %q:\n%s", want, view)
		}
	}
}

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

func TestWorkforceEventFromTeamCreateToolResult(t *testing.T) {
	raw := `{
		"team_id":"team_1",
		"name":"ship feature",
		"status":"running",
		"task_count":2,
		"agent_count":2,
		"agents":[
			{"agent_id":"agent_1","name":"researcher","status":"running","responsibility":"research","model":"qwopus","provider":"openai"},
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
	if lines := formatWorkforceToolOutput("team_create", raw); len(lines) == 0 || !strings.Contains(strings.Join(lines, "\n"), "researcher") {
		t.Fatalf("team tool output should render agent names, got %#v", lines)
	}
}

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
		"Team and agent work",
		"team ship feature  running  agents:2",
		"researcher",
		"builder",
		"teams 1",
		"agents 2 working",
		"team ship feature running",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("workforce view missing %q:\n%s", want, view)
		}
	}
}

func TestBubbleREPLDisplaysLiveWorkforceProgressPanel(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 120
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

	view := model.View()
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
}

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
	if !strings.Contains(view, "◆ bash") || strings.Contains(view, "output hidden (ctrl+o)") || strings.Contains(view, "created readme.md") || !strings.Contains(view, "● done") {
		t.Fatalf("view should include hidden tool block and assistant response:\n%s", view)
	}
	if strings.Index(view, "● done") > strings.Index(view, "◆ bash") {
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
	if strings.Contains(view, "Step  1") ||
		!strings.Contains(view, "◆ Exploring") ||
		!strings.Contains(view, "2 tools") ||
		!strings.Contains(view, "read README.md") ||
		!strings.Contains(view, "grep TODO") {
		t.Fatalf("read/search tools should render as one exploring step:\n%s", view)
	}
	if strings.Contains(view, "\n  ◆ read") || strings.Contains(view, "\n  ◆ grep") {
		t.Fatalf("compact exploring step should hide individual read/search rows:\n%s", view)
	}
	if strings.Contains(view, "2 done") || strings.Contains(view, "concurrent") || strings.Contains(view, "parallel") {
		t.Fatalf("compact grouped tools should not show done/parallel words:\n%s", view)
	}
	if strings.Index(view, "◆ Exploring") > strings.Index(view, "● Done.") {
		t.Fatalf("tool section should preserve turn order:\n%s", view)
	}

	model.showToolOutput = true
	view = model.historyView()
	if !strings.Contains(view, "◆ read README.md") || !strings.Contains(view, "◆ grep TODO") {
		t.Fatalf("ctrl+o expanded view should show tool details:\n%s", view)
	}
}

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
	if strings.Index(view, "● done") > strings.Index(view, "◆ todo") {
		t.Fatalf("streamed tool block should render below assistant response:\n%s", view)
	}
	if !strings.Contains(view, "todos updated") || !strings.Contains(view, "✓ Write tests") {
		t.Fatalf("todo state should be visible by default:\n%s", view)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if !strings.Contains(view, "1 tasks") || !strings.Contains(view, "✓ Write tests") {
		t.Fatalf("todo tool JSON should be formatted for display:\n%s", view)
	}
}

func TestBubbleREPLDisplaysRunningTodoState(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	next, _ := model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "todo-1",
		Name:      "todo_write",
		Input:     `{"todos":[{"content":"Implement TUI todo list","activeForm":"Implementing TUI todo list","status":"in_progress"},{"content":"Run tests","activeForm":"Running tests","status":"pending"}]}`,
		Running:   true,
	}})
	model = next.(bubbleREPLModel)

	view := model.View()
	if !strings.Contains(view, "todo running") ||
		!strings.Contains(view, "todos updated  2 tasks") ||
		!strings.Contains(view, "◆ Implement TUI todo list  (Implementing TUI todo list)") ||
		!strings.Contains(view, "○ Run tests") {
		t.Fatalf("running todo state should show todo contents by default:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "todo-1",
		Name:      "todo_write",
		Output:    `{"oldTodos":[],"newTodos":[{"content":"Implement TUI todo list","activeForm":"Implementing TUI todo list","status":"completed"},{"content":"Run tests","activeForm":"Running tests","status":"completed"}]}`,
	}})
	model = next.(bubbleREPLModel)
	view = model.View()
	if !strings.Contains(view, "◆ todo") ||
		!strings.Contains(view, "todos updated  2 tasks") ||
		!strings.Contains(view, "✓ Implement TUI todo list") ||
		!strings.Contains(view, "✓ Run tests") {
		t.Fatalf("completed todo state should show todo contents by default:\n%s", view)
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
	if !strings.Contains(view, "Executing running") || !strings.Contains(view, "$ ls -la") || strings.Contains(view, "  $ ls -la") {
		t.Fatalf("running tool block should be visible as compact single line:\n%s", view)
	}
	if !strings.Contains(view, "● I will inspect the workspace.") {
		t.Fatalf("tool use should keep assistant text above it:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "bash",
		Output:    `{"exitCode":0,"durationMs":12,"stdout":"ok\n"}`,
	}, Duration: 350 * time.Millisecond})
	model = next.(bubbleREPLModel)

	view = model.View()
	if strings.Contains(view, "Executing running") || strings.Contains(view, "command=ls -la") {
		t.Fatalf("tool result should replace running placeholder:\n%s", view)
	}
	if strings.Count(view, "◆ bash") != 1 || !strings.Contains(view, "$ ls -la") || !strings.Contains(view, "250ms") || !strings.Contains(view, "stdout 1 line") || strings.Contains(view, "    ok") || strings.Contains(view, " done") || strings.Contains(view, "output hidden (ctrl+o)") {
		t.Fatalf("tool result should show command and metadata but not bash output by default:\n%s", view)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	model = next.(bubbleREPLModel)
	view = model.View()
	if strings.Count(view, "◆ bash") != 1 || !strings.Contains(view, "$ ls -la") || !strings.Contains(view, "exit 0") || strings.Contains(view, "    ok") {
		t.Fatalf("ctrl+o should keep bash output hidden in the TUI:\n%s", view)
	}
}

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
	if !strings.Contains(view, "Exploring") {
		t.Fatalf("view should show exploring phase:\n%s", view)
	}
}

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
	if !strings.Contains(view, "Exploring running") ||
		!strings.Contains(view, "2 tools") ||
		!strings.Contains(view, "tools 2") ||
		strings.Contains(view, "parallel") {
		t.Fatalf("parallel running tools should be visible in body and footer:\n%s", view)
	}

	next, _ = model.Update(bubbleStreamToolMsg{Tool: BubbleREPLToolBlock{
		ToolUseID: "tool-1",
		Name:      "read_file",
		Output:    `{"filePath":"README.md","content":"hello","numLines":1}`,
	}})
	model = next.(bubbleREPLModel)
	view = model.View()
	if !strings.Contains(view, "Exploring running") || !strings.Contains(view, "2 tools") || strings.Contains(view, "parallel") {
		t.Fatalf("completed result should preserve compact index without parallel wording:\n%s", view)
	}
}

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

func TestBubbleREPLBashToolCompactPreview(t *testing.T) {
	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "bash",
		ToolInput: `{"command":"go test ./..."}`,
		Content:   `{"stdout":"ok pkg/a\nok pkg/b\nok pkg/c\nok pkg/d\nok pkg/e\n","stderr":"","durationMs":1234,"noOutputExpected":false}`,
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

func TestBubbleREPLBashToolShowsNonZeroExitAndStderr(t *testing.T) {
	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "bash",
		ToolInput: `{"command":"npm test"}`,
		Content:   `{"stdout":"","stderr":"failed test\nstack line","returnCodeInterpretation":"exit_code:2","noOutputExpected":false}`,
	}

	view := strings.Join(renderToolBlock(entry, 100, false), "\n")
	if !strings.Contains(view, "$ npm test") ||
		!strings.Contains(view, "exit 2") ||
		!strings.Contains(view, "stderr 2 lines") ||
		strings.Contains(view, "{") {
		t.Fatalf("bash stderr summary should be readable without raw JSON:\n%s", view)
	}
}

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
	if !strings.Contains(collapsed, "ctrl+o details") || strings.Contains(collapsed, "line 01") || strings.Contains(collapsed, "lines hidden") {
		t.Fatalf("completed generic tool output should collapse details into the tool row:\n%s", collapsed)
	}

	expanded := stripANSI(strings.Join(renderToolBlock(entry, 80, true), "\n"))
	if strings.Contains(expanded, "lines hidden") || !strings.Contains(expanded, "line 11") {
		t.Fatalf("ctrl+o expanded tool output should reveal details:\n%s", expanded)
	}
}

func TestBubbleREPLFooterShowsCtrlOShortcut(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{SessionID: "shortcut"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})

	view := stripANSI(model.View())
	if !strings.Contains(view, "ctrl+o details") {
		t.Fatalf("footer should explain the ctrl+o display shortcut:\n%s", view)
	}
}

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
	if !strings.Contains(view, "ask running") ||
		!strings.Contains(view, "answer needed") ||
		!strings.Contains(view, "type a choice below") ||
		!strings.Contains(view, "? Which install target should I use?") ||
		!strings.Contains(view, "1. local") ||
		!strings.Contains(view, "2. global") {
		t.Fatalf("ask_user_question running block should show question and options:\n%s", view)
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
	if !strings.Contains(view, "◆ ask") ||
		strings.Contains(view, "? Which install target should I use?") ||
		strings.Contains(view, "answer: local") ||
		strings.Contains(view, "type a choice below") ||
		strings.Contains(view, "waiting for answer") {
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
	if !strings.Contains(view, "◆ bash") {
		t.Fatalf("tool header should still render:\n%s", view)
	}
}

func TestBubbleREPLScrollsHistoryAndStopsFollowingTail(t *testing.T) {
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

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	model = next.(bubbleREPLModel)
	if model.scroll >= bottom {
		t.Fatalf("PageUp should scroll away from bottom: got %d, bottom %d", model.scroll, bottom)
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
		next, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
		model = next.(bubbleREPLModel)
	}
	if !model.followTail {
		t.Fatal("scrolling back to bottom should resume following the tail")
	}
}

func TestBubbleREPLProgramOptionsDoNotEnableMouseTracking(t *testing.T) {
	opts := bubbleREPLProgramOptions()
	if len(opts) != 1 {
		t.Fatalf("program options = %d, want only alt-screen so terminal selection remains available", len(opts))
	}
}

func TestBubbleREPLFooterDocumentsTerminalTextSelection(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{SessionID: "session-test"}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 140
	view := stripANSI(model.View())
	if !strings.Contains(view, "drag to select/copy") {
		t.Fatalf("footer should advertise terminal text selection after mouse tracking is disabled:\n%s", view)
	}
}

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

func initBubbleTempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bubbleGitCmd(t, dir, "init")
	bubbleGitCmd(t, dir, "config", "user.email", "test@example.com")
	bubbleGitCmd(t, dir, "config", "user.name", "Test User")
	return dir
}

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

func TestPrepareBubblePromptWithImageMarkers(t *testing.T) {
	submitted, display := prepareBubblePromptWithImageMarkers("describe this @image:/tmp/screen.png please")
	if submitted != "describe this please\n\nAttached image: /tmp/screen.png" {
		t.Fatalf("submitted = %q", submitted)
	}
	if display != "describe this please\n📎 image: /tmp/screen.png" {
		t.Fatalf("display = %q", display)
	}
}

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

func TestBubbleREPLDisplaysMarkdownToolOutput(t *testing.T) {
	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		return BubbleREPLSubmitResult{}, nil
	})
	model.width = 100
	model.showToolOutput = true
	model.history = []bubbleEntry{
		{Role: "tool", ToolName: "display_markdown", Content: `{"markdown":"# Sprint Plan\n\n- Build TUI markdown display\n- Ship tests"}`},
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

func TestBubbleREPLRendersAssistantMarkdownAsFormattedDisplay(t *testing.T) {
	entry := bubbleEntry{Role: "assistant", Content: "# Plan\n\n- **Build** the thing\n- [x] Save `artifact`\n\n```go\nfmt.Println(\"hi\")\n```", Duration: time.Second}
	view := stripANSI(strings.Join(renderAssistantBlock(entry, 80), "\n"))
	for _, want := range []string{"● Plan", "• Build the thing", "☑ Save artifact", "Code (go)", "│ fmt.Println(\"hi\")"} {
		if !strings.Contains(view, want) {
			t.Fatalf("formatted markdown missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "```") || strings.Contains(view, "**Build**") {
		t.Fatalf("raw markdown markers should be normalized:\n%s", view)
	}
}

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
