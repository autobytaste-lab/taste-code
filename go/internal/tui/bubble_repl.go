package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// BubbleREPLConfig contains static information shown by the Bubble Tea REPL.
type BubbleREPLConfig struct {
	Model           string
	Provider        string
	SessionID       string
	AutosavePath    string
	PermissionMode  string
	Theme           string
	CWD             string
	BaseCommit      string
	ReasoningEffort string
	BroadCWDAllowed bool
	ContextUsed     uint32
	ContextMax      uint32
}

// BubbleREPLStreamEvent streams assistant deltas and finish state into the active TUI response.
type BubbleREPLStreamEvent struct {
	Text         string
	FinishReason string
}

// BubbleREPLEmit streams assistant events into the active TUI response.
type BubbleREPLEmit func(event BubbleREPLStreamEvent)

// BubbleREPLContextWindow carries context-window usage for the footer.
type BubbleREPLContextWindow struct {
	Used uint32
	Max  uint32
}

// BubbleREPLToolBlock carries one tool execution result for the conversation view.
type BubbleREPLToolBlock struct {
	Name    string
	Output  string
	IsError bool
}

// BubbleREPLSubmitResult is the complete result of one submitted prompt.
type BubbleREPLSubmitResult struct {
	Output        string
	Tools         []BubbleREPLToolBlock
	ContextWindow BubbleREPLContextWindow
}

// BubbleREPLSubmit handles one submitted prompt or slash command.
type BubbleREPLSubmit func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error)

// RunBubbleREPL starts the Bubble Tea terminal interface.
func RunBubbleREPL(ctx context.Context, cfg BubbleREPLConfig, submit BubbleREPLSubmit) error {
	if submit == nil {
		return fmt.Errorf("bubble repl requires submit handler")
	}
	model := newBubbleREPLModel(ctx, cfg, submit)
	program := tea.NewProgram(model, tea.WithAltScreen())
	_, err := program.Run()
	return err
}

type bubbleREPLModel struct {
	ctx      context.Context
	cfg      BubbleREPLConfig
	submit   BubbleREPLSubmit
	width    int
	height   int
	input    []rune
	cursor   int
	history  []bubbleEntry
	status   string
	busy     bool
	finish   string
	streamCh chan tea.Msg
	ctxUsed  uint32
	ctxMax   uint32
	scroll   int
	errText  string
	quitting bool
}

type bubbleEntry struct {
	Role      string
	Content   string
	ToolName  string
	IsError   bool
	Duration  time.Duration
	Streaming bool
	Finish    string
}

type bubbleResponseMsg struct {
	Input    string
	Result   BubbleREPLSubmitResult
	Err      error
	Duration time.Duration
}

type bubbleStreamDeltaMsg struct {
	Text string
}

type bubbleStreamFinishMsg struct {
	Reason string
}

type bubbleSubmitDoneMsg struct {
	Result   BubbleREPLSubmitResult
	Err      error
	Duration time.Duration
}

func newBubbleREPLModel(ctx context.Context, cfg BubbleREPLConfig, submit BubbleREPLSubmit) bubbleREPLModel {
	return bubbleREPLModel{
		ctx:     ctx,
		cfg:     cfg,
		submit:  submit,
		width:   80,
		height:  24,
		status:  "ready",
		ctxUsed: cfg.ContextUsed,
		ctxMax:  cfg.ContextMax,
		history: nil,
	}
}

func (m bubbleREPLModel) Init() tea.Cmd {
	return nil
}

func (m bubbleREPLModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width <= 0 {
			m.width = 80
		}
		if m.height <= 0 {
			m.height = 24
		}
		return m, nil
	case bubbleResponseMsg:
		m.busy = false
		m.status = "ready"
		m.finish = ""
		m.updateContextWindow(msg.Result.ContextWindow)
		if msg.Err != nil {
			m.errText = msg.Err.Error()
			m.history = append(m.history, bubbleEntry{Role: "error", Content: msg.Err.Error(), Duration: msg.Duration})
		} else if strings.TrimSpace(msg.Result.Output) != "" {
			m.errText = ""
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: strings.TrimRight(msg.Result.Output, "\n"), Duration: msg.Duration})
		} else {
			m.errText = ""
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
			if len(msg.Result.Tools) == 0 {
				m.history = append(m.history, bubbleEntry{Role: "assistant", Content: "(no output)", Duration: msg.Duration})
			}
		}
		m.scrollToBottom()
		return m, nil
	case bubbleStreamDeltaMsg:
		if msg.Text == "" {
			return m, waitBubbleStreamCmd(m.streamCh)
		}
		m.appendStreamingAssistant(msg.Text)
		m.scrollToBottom()
		return m, waitBubbleStreamCmd(m.streamCh)
	case bubbleSubmitDoneMsg:
		m.busy = false
		m.status = "ready"
		finish := m.finish
		m.streamCh = nil
		m.updateContextWindow(msg.Result.ContextWindow)
		if msg.Err != nil {
			m.errText = msg.Err.Error()
			m.history = append(m.history, bubbleEntry{Role: "error", Content: msg.Err.Error(), Duration: msg.Duration})
		} else if m.hasStreamingAssistant() {
			m.errText = ""
			streaming := m.history[len(m.history)-1]
			m.history = m.history[:len(m.history)-1]
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
			m.history = append(m.history, streaming)
			m.finishStreamingAssistant(msg.Duration, finish)
		} else if strings.TrimSpace(msg.Result.Output) != "" {
			m.errText = ""
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: strings.TrimRight(msg.Result.Output, "\n"), Duration: msg.Duration, Finish: finish})
		} else {
			m.errText = ""
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
			if len(msg.Result.Tools) == 0 {
				m.history = append(m.history, bubbleEntry{Role: "assistant", Content: "(no output)", Duration: msg.Duration, Finish: finish})
			}
		}
		m.finish = ""
		m.scrollToBottom()
		return m, nil
	case bubbleStreamFinishMsg:
		reason := strings.TrimSpace(msg.Reason)
		if reason == "" {
			reason = "done"
		}
		m.finish = reason
		m.status = "done"
		if m.hasStreamingAssistant() {
			m.history[len(m.history)-1].Finish = reason
		}
		m.scrollToBottom()
		return m, waitBubbleStreamCmd(m.streamCh)
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			m.quitting = true
			return m, tea.Quit
		case tea.KeyEnter:
			if m.busy {
				return m, nil
			}
			text := strings.TrimSpace(string(m.input))
			if text == "" {
				return m, nil
			}
			lower := strings.ToLower(text)
			if lower == "quit" || lower == "exit" || lower == "/quit" || lower == "/exit" {
				m.quitting = true
				return m, tea.Quit
			}
			m.history = append(m.history, bubbleEntry{Role: "user", Content: text})
			m.input = nil
			m.cursor = 0
			m.busy = true
			m.streamCh = make(chan tea.Msg, 128)
			m.status = "running"
			m.finish = ""
			m.errText = ""
			m.scrollToBottom()
			return m, tea.Batch(startBubbleSubmitCmd(m.ctx, m.submit, text, m.streamCh), waitBubbleStreamCmd(m.streamCh))
		case tea.KeyBackspace, tea.KeyDelete:
			if m.busy || m.cursor == 0 || len(m.input) == 0 {
				return m, nil
			}
			m.input = append(m.input[:m.cursor-1], m.input[m.cursor:]...)
			m.cursor--
			return m, nil
		case tea.KeyLeft:
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case tea.KeyRight:
			if m.cursor < len(m.input) {
				m.cursor++
			}
			return m, nil
		case tea.KeyHome:
			m.cursor = 0
			return m, nil
		case tea.KeyEnd:
			m.cursor = len(m.input)
			return m, nil
		case tea.KeyPgUp:
			m.scroll -= visibleHistoryLines(m.height)
			if m.scroll < 0 {
				m.scroll = 0
			}
			return m, nil
		case tea.KeyPgDown:
			m.scroll += visibleHistoryLines(m.height)
			m.clampScroll()
			return m, nil
		case tea.KeyRunes:
			if m.busy {
				return m, nil
			}
			m.insertRunes(msg.Runes)
			return m, nil
		case tea.KeySpace:
			if m.busy {
				return m, nil
			}
			m.insertRunes([]rune{' '})
			return m, nil
		}
	}
	return m, nil
}

func (m *bubbleREPLModel) insertRunes(runes []rune) {
	next := make([]rune, 0, len(m.input)+len(runes))
	next = append(next, m.input[:m.cursor]...)
	next = append(next, runes...)
	next = append(next, m.input[m.cursor:]...)
	m.input = next
	m.cursor += len(runes)
}

func submitBubbleCmd(ctx context.Context, submit BubbleREPLSubmit, input string) tea.Cmd {
	return func() tea.Msg {
		started := time.Now()
		result, err := submit(ctx, input, func(BubbleREPLStreamEvent) {})
		return bubbleResponseMsg{Input: input, Result: result, Err: err, Duration: time.Since(started)}
	}
}

func startBubbleSubmitCmd(ctx context.Context, submit BubbleREPLSubmit, input string, streamCh chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		go func() {
			started := time.Now()
			output, err := submit(ctx, input, func(event BubbleREPLStreamEvent) {
				if event.Text != "" {
					streamCh <- bubbleStreamDeltaMsg{Text: event.Text}
				}
				if event.FinishReason != "" {
					streamCh <- bubbleStreamFinishMsg{Reason: event.FinishReason}
				}
			})
			streamCh <- bubbleSubmitDoneMsg{Result: output, Err: err, Duration: time.Since(started)}
			close(streamCh)
		}()
		return nil
	}
}

func waitBubbleStreamCmd(streamCh <-chan tea.Msg) tea.Cmd {
	if streamCh == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-streamCh
		if !ok {
			return nil
		}
		return msg
	}
}

func (m bubbleREPLModel) View() string {
	var b strings.Builder
	b.WriteString(appBackground.Render(m.header()))
	b.WriteString("\n")
	b.WriteString(appBackground.Render(m.historyView()))
	b.WriteString("\n")
	b.WriteString(appBackground.Render(m.footer()))
	return appBackground.Render(b.String())
}

func (m bubbleREPLModel) header() string {
	logo := pixelRobotTigerLogo()
	title := titleStyle.Render("TasteCode") + mutedStyle.Render(" v0.1.0")
	modelLine := mutedStyle.Render(defaultString(m.cfg.Model, "unknown model") + " • " + defaultString(m.cfg.Provider, "provider"))
	cwdLine := mutedStyle.Render(defaultString(m.cfg.CWD, "."))
	body := title + "\n" + modelLine + "\n" + cwdLine
	return lipgloss.JoinHorizontal(lipgloss.Top, logo, "  ", body)
}

func pixelRobotTigerLogo() string {
	pattern := []string{
		"         ",
		" ooooooo ",
		" ooooooo ",
		"ooboooboo",
		"ooooooooo",
		"oobbbbboo",
		" ooooooo ",
		"  o   o  ",
		"         ",
	}
	var lines []string
	for _, row := range pattern {
		var line strings.Builder
		for _, cell := range row {
			switch cell {
			case 'o', 'h':
				line.WriteString(robotBodyPixelStyle.Render(" "))
			case 'b':
				line.WriteString(robotDarkPixelStyle.Render(" "))
			default:
				line.WriteString(" ")
			}
		}
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

func (m bubbleREPLModel) historyView() string {
	lines := m.historyLines()
	visible := visibleHistoryLines(m.height)
	if visible < 1 {
		visible = 1
	}
	if len(lines) <= visible {
		return strings.Join(lines, "\n")
	}
	maxScroll := len(lines) - visible
	scroll := m.scroll
	if scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}
	return strings.Join(lines[scroll:scroll+visible], "\n")
}

func (m bubbleREPLModel) historyLines() []string {
	var lines []string
	for _, entry := range m.history {
		switch entry.Role {
		case "user":
			line := promptBandStyle.Width(max(1, m.width)).Render("› " + entry.Content)
			lines = append(lines, line, "")
		case "assistant":
			lines = append(lines, renderAssistantBlock(entry, max(20, m.width-4))...)
		case "tool":
			lines = append(lines, renderToolBlock(entry, max(20, m.width-4))...)
		case "error":
			lines = append(lines, renderErrorBlock(entry, max(20, m.width-4))...)
		case "system":
			for _, line := range wrapText(entry.Content, max(20, m.width-4)) {
				lines = append(lines, mutedStyle.Render(line))
			}
			lines = append(lines, "")
		}
	}
	if len(lines) == 0 {
		return []string{mutedStyle.Render("Type a message below. Use /help for commands, /exit to quit.")}
	}
	return lines
}

func (m bubbleREPLModel) footer() string {
	input := string(m.input)
	if m.cursor >= 0 && m.cursor <= len([]rune(input)) && !m.busy {
		runes := []rune(input)
		runes = append(runes[:m.cursor], append([]rune{'|'}, runes[m.cursor:]...)...)
		input = string(runes)
	}
	if m.busy {
		input = string(m.input)
	}
	prompt := "› " + input
	rule := ruleStyle.Render(strings.Repeat("─", max(1, m.width)))
	inputLine := inputStyle.Width(max(1, m.width)).Render(prompt)
	workspace := defaultString(m.cfg.CWD, "taste-code")
	model := defaultString(m.cfg.Model, "model")
	topStatus := statusArrowStyle.Render("↑") + " " +
		accentStyle.Render("AutoByTaste") + mutedStyle.Render(" | ") +
		mutedStyle.Render(model) + mutedStyle.Render(" | ") +
		mutedStyle.Render(workspace)
	if contextStatus := m.contextWindowFooter(); contextStatus != "" {
		topStatus += mutedStyle.Render(" | ") + contextStatus
	}
	provider := m.providerStatusRenderStyle().Render(">> " + m.providerStatus())
	help := mutedStyle.Render(" (connected)")
	if m.errText != "" {
		provider = errorStyle.Render(">> error: " + m.errText)
		help = mutedStyle.Render(" (" + permissionFooterText(m.cfg.PermissionMode) + ")")
	} else if m.busy {
		help = mutedStyle.Render(" (working)")
	}
	return rule + "\n" + inputLine + "\n" + rule + "\n" + fitLine("  "+topStatus, m.width) + "\n" + fitLine("  "+provider+help, m.width)
}

func (m bubbleREPLModel) providerStatus() string {
	provider := defaultString(m.cfg.Provider, "provider")
	if m.finish != "" {
		return fmt.Sprintf("✓ %s Done (%s)", provider, m.finish)
	}
	if m.busy {
		return provider
	}
	return fmt.Sprintf("%s connected", provider)
}

func (m bubbleREPLModel) providerStatusRenderStyle() lipgloss.Style {
	if m.finish != "" {
		return providerDoneStatusStyle
	}
	return providerStatusStyle
}

func (m bubbleREPLModel) contextWindowFooter() string {
	if m.ctxUsed == 0 && m.ctxMax == 0 {
		return ""
	}
	if m.ctxMax == 0 {
		return contextOKStyle.Render("ctx " + formatCompactCount(uint64(m.ctxUsed)))
	}
	percent := uint32(0)
	if m.ctxMax > 0 {
		calculated := (uint64(m.ctxUsed) * 100) / uint64(m.ctxMax)
		if calculated > 100 {
			calculated = 100
		}
		percent = uint32(calculated)
	}
	style := contextOKStyle
	if percent >= 90 {
		style = contextDangerStyle
	} else if percent >= 75 {
		style = contextWarnStyle
	}
	label := fmt.Sprintf("ctx %s %s/%s %d%%",
		contextProgressBar(m.ctxUsed, m.ctxMax, 10),
		formatCompactCount(uint64(m.ctxUsed)),
		formatCompactCount(uint64(m.ctxMax)),
		percent,
	)
	return style.Render(label)
}

func contextProgressBar(used, maxTokens uint32, width int) string {
	if width <= 0 {
		width = 10
	}
	if maxTokens == 0 {
		return strings.Repeat("░", width)
	}
	filled := int((uint64(used) * uint64(width)) / uint64(maxTokens))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func (m *bubbleREPLModel) appendStreamingAssistant(delta string) {
	if len(m.history) == 0 || m.history[len(m.history)-1].Role != "assistant" || !m.history[len(m.history)-1].Streaming {
		m.history = append(m.history, bubbleEntry{Role: "assistant", Streaming: true})
	}
	m.history[len(m.history)-1].Content += delta
}

func (m *bubbleREPLModel) appendToolEntries(tools []BubbleREPLToolBlock, duration time.Duration) {
	for _, tool := range tools {
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			name = "tool"
		}
		content := strings.TrimRight(tool.Output, "\n")
		if strings.TrimSpace(content) == "" {
			content = "(no output)"
		}
		m.history = append(m.history, bubbleEntry{
			Role:     "tool",
			Content:  content,
			ToolName: name,
			IsError:  tool.IsError,
			Duration: duration,
		})
	}
}

func (m bubbleREPLModel) hasStreamingAssistant() bool {
	return len(m.history) > 0 && m.history[len(m.history)-1].Role == "assistant" && m.history[len(m.history)-1].Streaming
}

func (m *bubbleREPLModel) updateContextWindow(contextWindow BubbleREPLContextWindow) {
	if contextWindow.Used > 0 || contextWindow.Max > 0 {
		m.ctxUsed = contextWindow.Used
	}
	if contextWindow.Max > 0 {
		m.ctxMax = contextWindow.Max
	}
}

func (m *bubbleREPLModel) finishStreamingAssistant(duration time.Duration, finish string) {
	if !m.hasStreamingAssistant() {
		return
	}
	idx := len(m.history) - 1
	m.history[idx].Streaming = false
	m.history[idx].Duration = duration
	if finish != "" {
		m.history[idx].Finish = finish
	}
	if strings.TrimSpace(m.history[idx].Content) == "" {
		m.history[idx].Content = "(no output)"
	}
}

func (m *bubbleREPLModel) scrollToBottom() {
	lines := len(m.historyLines())
	visible := visibleHistoryLines(m.height)
	m.scroll = lines - visible
	if m.scroll < 0 {
		m.scroll = 0
	}
}

func (m *bubbleREPLModel) clampScroll() {
	lines := len(m.historyLines())
	visible := visibleHistoryLines(m.height)
	maxScroll := lines - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
}

func visibleHistoryLines(height int) int {
	return height - 9
}

var (
	appBackground           = lipgloss.NewStyle().Background(lipgloss.Color("#242936")).Foreground(lipgloss.Color("#F1F3F5"))
	titleStyle              = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F1F3F5"))
	mutedStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8"))
	accentStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F")).Bold(true)
	robotBodyPixelStyle     = lipgloss.NewStyle().Background(lipgloss.Color("#E3C75F"))
	robotDarkPixelStyle     = lipgloss.NewStyle().Background(lipgloss.Color("#050505"))
	promptBandStyle         = lipgloss.NewStyle().Background(lipgloss.Color("#383836")).Foreground(lipgloss.Color("#F6F6F6")).Bold(true)
	responseStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#F3F4F8")).Bold(true)
	errorStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83")).Bold(true)
	ruleStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#9B9B9B"))
	inputStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#F4F5F8")).Bold(true)
	statusArrowStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F")).Bold(true)
	providerStatusStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	providerDoneStatusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B")).Bold(true)
	contextOKStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B")).Bold(true)
	contextWarnStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F")).Bold(true)
	contextDangerStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83")).Bold(true)
	toolStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9CDD6"))
	toolHeaderStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F")).Bold(true)
	toolErrorHeaderStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83")).Bold(true)
	diffAddStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B")).Bold(true)
	diffRemoveStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83")).Bold(true)
	diffMetaStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	diffContextStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9CDD6"))
)

func renderAssistantBlock(entry bubbleEntry, width int) []string {
	content := normalizeAssistantDisplayContent(entry.Content)
	entry.Content = content
	if looksLikeCodeReviewDiff(content) {
		return renderCodeReviewDiffBlock(entry, width)
	}
	var lines []string
	contentWidth := max(1, width-2)
	wrapped := wrapText(content, contentWidth)
	if len(wrapped) == 0 {
		wrapped = []string{"(no output)"}
	}
	for i, line := range wrapped {
		if strings.TrimSpace(line) == "" && i == 0 {
			line = "(no output)"
		}
		if i == 0 {
			lines = append(lines, responseStyle.Render("● "+line))
			continue
		}
		lines = append(lines, responseStyle.Render("  "+line))
	}
	lines = append(lines, "")
	if entry.Streaming {
		if entry.Finish != "" {
			lines = append(lines, providerDoneStatusStyle.Render("* Done ("+entry.Finish+")"))
		} else {
			lines = append(lines, providerStatusStyle.Render("* Streaming"))
		}
	} else if entry.Finish != "" {
		lines = append(lines, mutedStyle.Render("* Done ("+entry.Finish+") for "+formatCookedDuration(entry.Duration)))
	} else {
		lines = append(lines, mutedStyle.Render("* Cooked for "+formatCookedDuration(entry.Duration)))
	}
	lines = append(lines, "")
	return lines
}

func normalizeAssistantDisplayContent(content string) string {
	if strings.TrimSpace(content) == "" {
		return "(no output)"
	}
	return strings.TrimLeft(content, " \t\r\n")
}

func renderCodeReviewDiffBlock(entry bubbleEntry, width int) []string {
	var lines []string
	lines = append(lines, responseStyle.Render("● Code changes"))
	for _, raw := range strings.Split(entry.Content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(raw), "```") {
			continue
		}
		if raw == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, renderCodeReviewDiffLine(raw, max(1, width-2)))
	}
	lines = append(lines, "")
	if entry.Streaming {
		if entry.Finish != "" {
			lines = append(lines, providerDoneStatusStyle.Render("* Done ("+entry.Finish+")"))
		} else {
			lines = append(lines, providerStatusStyle.Render("* Streaming"))
		}
	} else if entry.Finish != "" {
		lines = append(lines, mutedStyle.Render("* Done ("+entry.Finish+") for "+formatCookedDuration(entry.Duration)))
	} else {
		lines = append(lines, mutedStyle.Render("* Cooked for "+formatCookedDuration(entry.Duration)))
	}
	lines = append(lines, "")
	return lines
}

func renderCodeReviewDiffLine(line string, width int) string {
	line = fitLine(line, width)
	switch {
	case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "@@") || isDiffMetaPrefix(line):
		return diffMetaStyle.Render("  " + line)
	case strings.HasPrefix(line, "+"):
		return diffAddStyle.Render("  " + line)
	case strings.HasPrefix(line, "-"):
		return diffRemoveStyle.Render("  " + line)
	default:
		return diffContextStyle.Render("  " + line)
	}
}

func looksLikeCodeReviewDiff(content string) bool {
	if strings.TrimSpace(content) == "" {
		return false
	}
	hasAdd := false
	hasRemove := false
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "@@") {
			return true
		}
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			hasAdd = true
			continue
		}
		if strings.HasPrefix(line, "-") {
			hasRemove = true
		}
	}
	return hasAdd && hasRemove
}

func renderErrorBlock(entry bubbleEntry, width int) []string {
	var lines []string
	contentWidth := max(1, width-2)
	for i, line := range wrapText(entry.Content, contentWidth) {
		if strings.TrimSpace(line) == "" && i == 0 {
			line = "(error)"
		}
		if i == 0 {
			lines = append(lines, errorStyle.Render("● "+line))
			continue
		}
		lines = append(lines, errorStyle.Render("  "+line))
	}
	lines = append(lines, "")
	lines = append(lines, mutedStyle.Render("* Cooked for "+formatCookedDuration(entry.Duration)))
	lines = append(lines, "")
	return lines
}

func renderToolBlock(entry bubbleEntry, width int) []string {
	name := defaultString(entry.ToolName, "tool")
	header := "◆ tool: " + name
	headerStyle := toolHeaderStyle
	if entry.IsError {
		header = "◆ tool error: " + name
		headerStyle = toolErrorHeaderStyle
	}
	lines := []string{headerStyle.Render(header)}
	contentWidth := max(1, width-2)
	for _, line := range wrapText(entry.Content, contentWidth) {
		if strings.TrimSpace(line) == "" {
			line = "(no output)"
		}
		rendered := "  " + fitLine(line, contentWidth)
		if entry.IsError {
			lines = append(lines, errorStyle.Render(rendered))
		} else {
			lines = append(lines, toolStyle.Render(rendered))
		}
	}
	lines = append(lines, "")
	return lines
}

func formatCookedDuration(d time.Duration) string {
	if d < time.Second {
		return "0s"
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}

func formatCompactCount(value uint64) string {
	switch {
	case value >= 1_000_000:
		return fmt.Sprintf("%dm", value/1_000_000)
	case value >= 1_000:
		return fmt.Sprintf("%dk", value/1_000)
	default:
		return fmt.Sprintf("%d", value)
	}
}

func permissionFooterText(mode string) string {
	switch mode {
	case "danger_full_access":
		return "bypass permissions on"
	case "workspace_write":
		return "workspace write on"
	case "readonly":
		return "read only"
	case "":
		return "permissions active"
	default:
		return strings.ReplaceAll(mode, "_", " ")
	}
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func wrapText(text string, width int) []string {
	if width <= 0 {
		width = 80
	}
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		runes := []rune(paragraph)
		if len(runes) == 0 {
			out = append(out, "")
			continue
		}
		for len(runes) > width {
			cut := width
			for i := width; i > 0; i-- {
				if runes[i-1] == ' ' || runes[i-1] == '\t' {
					cut = i
					break
				}
			}
			out = append(out, strings.TrimSpace(string(runes[:cut])))
			runes = []rune(strings.TrimLeft(string(runes[cut:]), " \t"))
		}
		out = append(out, string(runes))
	}
	return out
}

func fitLine(line string, width int) string {
	if width <= 0 {
		width = 80
	}
	runes := []rune(line)
	if len(runes) <= width {
		return line
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "~"
}

func shortenMiddle(s string, width int) string {
	runes := []rune(s)
	if width <= 0 || len(runes) <= width {
		return s
	}
	if width <= 3 {
		return string(runes[:width])
	}
	left := (width - 1) / 2
	right := width - 1 - left
	return string(runes[:left]) + "~" + string(runes[len(runes)-right:])
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
