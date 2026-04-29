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
}

// BubbleREPLStreamEvent streams assistant deltas and finish state into the active TUI response.
type BubbleREPLStreamEvent struct {
	Text         string
	FinishReason string
}

// BubbleREPLEmit streams assistant events into the active TUI response.
type BubbleREPLEmit func(event BubbleREPLStreamEvent)

// BubbleREPLSubmit handles one submitted prompt or slash command.
type BubbleREPLSubmit func(ctx context.Context, input string, emit BubbleREPLEmit) (string, error)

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
	phase    int
	frame    int
	finish   string
	streamCh chan tea.Msg
	scroll   int
	errText  string
	quitting bool
}

type bubbleEntry struct {
	Role      string
	Content   string
	Duration  time.Duration
	Streaming bool
	Finish    string
}

type bubbleResponseMsg struct {
	Input    string
	Output   string
	Err      error
	Duration time.Duration
}

type bubbleStatusTickMsg time.Time

type bubbleStreamDeltaMsg struct {
	Text string
}

type bubbleStreamFinishMsg struct {
	Reason string
}

type bubbleSubmitDoneMsg struct {
	Output   string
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
		m.phase = 0
		m.frame = 0
		m.finish = ""
		if msg.Err != nil {
			m.errText = msg.Err.Error()
			m.history = append(m.history, bubbleEntry{Role: "error", Content: msg.Err.Error(), Duration: msg.Duration})
		} else if strings.TrimSpace(msg.Output) != "" {
			m.errText = ""
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: strings.TrimRight(msg.Output, "\n"), Duration: msg.Duration})
		} else {
			m.errText = ""
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: "(no output)", Duration: msg.Duration})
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
		m.phase = 0
		m.frame = 0
		finish := m.finish
		m.streamCh = nil
		if msg.Err != nil {
			m.errText = msg.Err.Error()
			m.history = append(m.history, bubbleEntry{Role: "error", Content: msg.Err.Error(), Duration: msg.Duration})
		} else if strings.TrimSpace(msg.Output) != "" && !m.hasStreamingAssistant() {
			m.errText = ""
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: strings.TrimRight(msg.Output, "\n"), Duration: msg.Duration})
		} else if m.hasStreamingAssistant() {
			m.errText = ""
			m.finishStreamingAssistant(msg.Duration, finish)
		} else {
			m.errText = ""
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: "(no output)", Duration: msg.Duration, Finish: finish})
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
	case bubbleStatusTickMsg:
		if !m.busy {
			return m, nil
		}
		m.frame++
		if m.frame%4 == 0 {
			m.phase = (m.phase + 1) % len(llmStatusPhases)
		}
		return m, bubbleStatusTickCmd()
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
			m.phase = phaseForInput(text)
			m.frame = 0
			m.finish = ""
			m.errText = ""
			m.scrollToBottom()
			return m, tea.Batch(startBubbleSubmitCmd(m.ctx, m.submit, text, m.streamCh), waitBubbleStreamCmd(m.streamCh), bubbleStatusTickCmd())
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
		output, err := submit(ctx, input, func(BubbleREPLStreamEvent) {})
		return bubbleResponseMsg{Input: input, Output: output, Err: err, Duration: time.Since(started)}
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
			streamCh <- bubbleSubmitDoneMsg{Output: output, Err: err, Duration: time.Since(started)}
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

func bubbleStatusTickCmd() tea.Cmd {
	return tea.Tick(180*time.Millisecond, func(t time.Time) tea.Msg {
		return bubbleStatusTickMsg(t)
	})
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
	logo := logoStyle.Render("██\n██")
	title := titleStyle.Render("TasteCode") + mutedStyle.Render(" v0.1.0")
	modelLine := mutedStyle.Render(defaultString(m.cfg.Model, "unknown model") + " • " + defaultString(m.cfg.Provider, "provider"))
	cwdLine := mutedStyle.Render(defaultString(m.cfg.CWD, "."))
	body := title + "\n" + modelLine + "\n" + cwdLine
	return lipgloss.JoinHorizontal(lipgloss.Top, logo, "  ", body)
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
	status := m.status
	if m.busy {
		status = m.providerStatus()
	}
	if m.errText != "" {
		status = "error: " + m.errText
	}
	rule := ruleStyle.Render(strings.Repeat("─", max(1, m.width)))
	inputLine := inputStyle.Width(max(1, m.width)).Render(prompt)
	workspace := defaultString(m.cfg.CWD, "taste-code")
	model := defaultString(m.cfg.Model, "model")
	topStatus := statusArrowStyle.Render("↑") + " " +
		accentStyle.Render("/gsd:update") + mutedStyle.Render(" | ") +
		mutedStyle.Render(model) + mutedStyle.Render(" | ") +
		mutedStyle.Render(workspace)
	permission := permissionStyle.Render(">> " + permissionFooterText(m.cfg.PermissionMode))
	help := mutedStyle.Render(" (shift+tab to cycle)")
	if m.busy {
		permission = providerStatusStyle.Render(">> " + status)
		help = mutedStyle.Render(" (working)")
	}
	return rule + "\n" + inputLine + "\n" + rule + "\n" + fitLine("  "+topStatus, m.width) + "\n" + fitLine("  "+permission+help, m.width)
}

func (m bubbleREPLModel) providerStatus() string {
	provider := defaultString(m.cfg.Provider, "provider")
	if m.finish != "" {
		return fmt.Sprintf("✓ %s Done (%s)", provider, m.finish)
	}
	phase := llmStatusPhases[m.phase%len(llmStatusPhases)]
	spinner := llmStatusFrames[m.frame%len(llmStatusFrames)]
	dots := strings.Repeat(".", (m.frame/2)%4)
	return fmt.Sprintf("%s %s %s%s", spinner, provider, phase, dots)
}

func (m *bubbleREPLModel) appendStreamingAssistant(delta string) {
	if len(m.history) == 0 || m.history[len(m.history)-1].Role != "assistant" || !m.history[len(m.history)-1].Streaming {
		m.history = append(m.history, bubbleEntry{Role: "assistant", Streaming: true})
	}
	m.history[len(m.history)-1].Content += delta
}

func (m bubbleREPLModel) hasStreamingAssistant() bool {
	return len(m.history) > 0 && m.history[len(m.history)-1].Role == "assistant" && m.history[len(m.history)-1].Streaming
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
	appBackground       = lipgloss.NewStyle().Background(lipgloss.Color("#242936")).Foreground(lipgloss.Color("#F1F3F5"))
	titleStyle          = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F1F3F5"))
	mutedStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8"))
	accentStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F")).Bold(true)
	logoStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#D57655")).Bold(true)
	promptBandStyle     = lipgloss.NewStyle().Background(lipgloss.Color("#383836")).Foreground(lipgloss.Color("#F6F6F6")).Bold(true)
	responseStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#F3F4F8")).Bold(true)
	errorStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83")).Bold(true)
	ruleStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#9B9B9B"))
	inputStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#F4F5F8")).Bold(true)
	statusArrowStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F")).Bold(true)
	permissionStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6680")).Bold(true)
	providerStatusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	diffAddStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B")).Bold(true)
	diffRemoveStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83")).Bold(true)
	diffMetaStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	diffContextStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9CDD6"))
)

var (
	llmStatusPhases = []string{"Thinking", "Exploring", "Searching", "Reading", "Writing"}
	llmStatusFrames = []string{"◐", "◓", "◑", "◒"}
)

func renderAssistantBlock(entry bubbleEntry, width int) []string {
	if looksLikeCodeReviewDiff(entry.Content) {
		return renderCodeReviewDiffBlock(entry, width)
	}
	var lines []string
	contentWidth := max(1, width-2)
	for i, line := range wrapText(entry.Content, contentWidth) {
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
			lines = append(lines, providerStatusStyle.Render("* Done ("+entry.Finish+")"))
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
			lines = append(lines, providerStatusStyle.Render("* Done ("+entry.Finish+")"))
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

func formatCookedDuration(d time.Duration) string {
	if d < time.Second {
		return "0s"
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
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

func phaseForInput(input string) int {
	lower := strings.ToLower(input)
	switch {
	case strings.Contains(lower, "search") || strings.Contains(lower, "find") || strings.Contains(lower, "grep"):
		return phaseIndex("Searching")
	case strings.Contains(lower, "read") || strings.Contains(lower, "open") || strings.Contains(lower, "show"):
		return phaseIndex("Reading")
	case strings.Contains(lower, "write") || strings.Contains(lower, "edit") || strings.Contains(lower, "create") || strings.Contains(lower, "fix"):
		return phaseIndex("Writing")
	case strings.Contains(lower, "explore") || strings.Contains(lower, "inspect") || strings.Contains(lower, "analyze"):
		return phaseIndex("Exploring")
	default:
		return phaseIndex("Thinking")
	}
}

func phaseIndex(name string) int {
	for i, phase := range llmStatusPhases {
		if phase == name {
			return i
		}
	}
	return 0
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
