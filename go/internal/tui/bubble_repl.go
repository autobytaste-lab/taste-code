// BubbleREPLConfig / BubbleREPLStreamEvent: the main TUI model implementing Bubble Tea's Model interface with init/update/view loop, submit orchestration, and streaming event dispatch to Lip Gloss rendering.
package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	goruntime "runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	gitpkg "github.com/autobytaste-lab/tastecode-go/internal/git"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// BubbleREPLConfig contains static information shown by the Bubble Tea REPL.
type BubbleREPLConfig struct {
	Model           string
	Provider        string
	ProviderHealth  string
	ProviderError   string
	SessionID       string
	AutosavePath    string
	SessionBackend  string
	SessionURI      string
	PermissionMode  string
	Theme           string
	CWD             string
	BaseCommit      string
	ReasoningEffort string
	BroadCWDAllowed bool
	ContextUsed     uint32
	ContextMax      uint32
	WorkforceStatus func() *BubbleREPLWorkforceEvent
}

// BubbleREPLStreamEvent streams assistant deltas and finish state into the active TUI response.
type BubbleREPLStreamEvent struct {
	Text          string
	Reasoning     string
	FinishReason  string
	Tool          *BubbleREPLToolBlock
	Ask           *BubbleREPLAskPrompt
	ContextWindow *BubbleREPLContextWindow
	TokenSpeed    *BubbleREPLTokenSpeed
	Compaction    *BubbleREPLCompactionEvent
	Workforce     *BubbleREPLWorkforceEvent
	Provider      *BubbleREPLProviderInfo
	Superpower    *runtimepkg.SuperpowerPublicStatus
}

// BubbleREPLEmit streams assistant events into the active TUI response.
type BubbleREPLEmit func(event BubbleREPLStreamEvent)

// BubbleREPLAskPrompt lets the active TUI collect an answer for ask_user_question.
type BubbleREPLAskPrompt struct {
	Question string
	Options  []string
	Multiple bool
	Reply    chan<- string
}

// BubbleREPLContextWindow carries context-window usage for the footer.
type BubbleREPLContextWindow struct {
	Used uint32
	Max  uint32
}

// BubbleREPLTokenSpeed carries live latency and decode metrics for the active LLM request.
type BubbleREPLTokenSpeed struct {
	OutputTokens         uint32
	TokensPerSecond      float64
	PromptProcessingTime time.Duration
	TimeToFirstToken     time.Duration
	DecodeTime           time.Duration
}

// BubbleREPLCompactionEvent describes proactive or threshold compaction during a turn.
type BubbleREPLCompactionEvent struct {
	Reason              string
	TaskKind            string
	BackupID            string
	RemovedMessageCount int
	BeforeTokens        int
	AfterTokens         int
}

// BubbleREPLWorkforceEvent describes active agent and team work.
type BubbleREPLWorkforceEvent struct {
	Source string
	Teams  []BubbleREPLTeamStatus
	Agents []BubbleREPLAgentStatus
}

// BubbleREPLProviderInfo updates the active provider/model shown by the TUI.
type BubbleREPLProviderInfo struct {
	Model          string
	Provider       string
	ProviderHealth string
	ProviderError  string
	ContextMax     uint32
}

// BubbleREPLTeamStatus is a compact TUI snapshot of a team lane group.
type BubbleREPLTeamStatus struct {
	TeamID     string
	Name       string
	Status     string
	TaskCount  int
	AgentCount int
	Summary    BubbleREPLTeamSummary
	Agents     []BubbleREPLAgentStatus
}

// BubbleREPLTeamSummary aggregates agent status counts for one team.
type BubbleREPLTeamSummary struct {
	Running   int
	Completed int
	Failed    int
	Unknown   int
}

// BubbleREPLAgentStatus is a compact TUI snapshot of an agent lane.
type BubbleREPLAgentStatus struct {
	AgentID        string
	Name           string
	Status         string
	Activity       string
	Responsibility string
	Model          string
	Provider       string
	WorkspaceMode  string
	Error          string
	Blocker        string
	DerivedState   string
	Conversation   []BubbleREPLAgentConversationLine
}

// BubbleREPLAgentConversationLine is a compact transcript preview for one agent.
type BubbleREPLAgentConversationLine struct {
	Role string
	Text string
}

// BubbleREPLToolBlock carries one tool execution result for the conversation view.
type BubbleREPLToolBlock struct {
	ToolUseID  string
	Name       string
	Input      string
	Output     string
	ImagePaths []string
	IsError    bool
	Running    bool
}

// BubbleREPLSubmitResult is the complete result of one submitted prompt.
type BubbleREPLSubmitResult struct {
	Output        string
	Tools         []BubbleREPLToolBlock
	ContextWindow BubbleREPLContextWindow
	Provider      *BubbleREPLProviderInfo
	Superpower    *runtimepkg.SuperpowerPublicStatus
}

// BubbleREPLSubmit handles one submitted prompt or slash command.
type BubbleREPLSubmit func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error)

// RunBubbleREPL starts the Bubble Tea terminal interface.
func RunBubbleREPL(ctx context.Context, cfg BubbleREPLConfig, submit BubbleREPLSubmit) error {
	if submit == nil {
		return fmt.Errorf("bubble repl requires submit handler")
	}
	replCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	model := newBubbleREPLModel(replCtx, cfg, submit)
	model.cancel = cancel
	program := tea.NewProgram(model, bubbleREPLProgramOptions()...)
	_, err := program.Run()
	return err
}

type bubbleREPLModel struct {
	ctx                context.Context
	cancel             context.CancelFunc
	cfg                BubbleREPLConfig
	submit             BubbleREPLSubmit
	width              int
	height             int
	input              []rune
	cursor             int
	promptHistory      []string
	promptHistoryPos   int
	promptHistoryDraft string
	queuedInputs       []bubbleQueuedInput
	nextQueueID        int
	history            []bubbleEntry
	status             string
	busy               bool
	frame              int
	finish             string
	streamCh           chan tea.Msg
	ctxUsed            uint32
	ctxMax             uint32
	llmOutputTokens    uint32
	llmTokenSpeed      float64
	llmPromptTime      time.Duration
	llmTTFT            time.Duration
	llmDecodeTime      time.Duration
	turnChangedFiles   []string
	turnChangedStats   []changedFileSummary
	turnPreviewImages  []string
	turnSummaryIndex   int
	currentToolLoop    int
	compactionNotice   string
	copyNotice         string
	workforceTeams     map[string]BubbleREPLTeamStatus
	workforceAgents    map[string]BubbleREPLAgentStatus
	lastWorkforcePoll  time.Time
	superpowerStatus   *runtimepkg.SuperpowerPublicStatus
	scroll             int
	followTail         bool
	showToolOutput     bool
	askPrompt          *BubbleREPLAskPrompt
	askSelected        int
	askMultiSelected   map[int]bool
	slashSelected      int
	errText            string
	quitting           bool
}

type bubbleQueuedInput struct {
	ID        int
	Submitted string
	Display   string
}

type bubbleEntry struct {
	Role          string
	Content       string
	ToolUseID     string
	ToolName      string
	ToolInput     string
	ImagePaths    []string
	ToolLoopID    int
	IsError       bool
	Running       bool
	Parallel      bool
	ParallelIndex int
	ParallelTotal int
	Duration      time.Duration
	Streaming     bool
	Finish        string
	OutputTokens  uint32
	TokenSpeed    float64
	PromptTime    time.Duration
	TTFT          time.Duration
	DecodeTime    time.Duration
	ChangedFiles  []string
	ChangedStats  []changedFileSummary
	PreviewImages []string
	RevealStart   int
	RevealEnd     int
	RevealFrame   int
}

type changedFileSummary struct {
	Path    string
	Added   int
	Removed int
}

type bubbleResponseMsg struct {
	Input    string
	Result   BubbleREPLSubmitResult
	Err      error
	Duration time.Duration
	TurnDiff *gitpkg.DiffSummary
}

type bubbleStreamDeltaMsg struct {
	Text string
}

type bubbleStreamFinishMsg struct {
	Reason string
}

type bubbleStreamToolMsg struct {
	Tool     BubbleREPLToolBlock
	Duration time.Duration
}

type bubbleAskPromptMsg struct {
	Prompt BubbleREPLAskPrompt
}

type bubbleContextWindowMsg struct {
	ContextWindow BubbleREPLContextWindow
}

type bubbleTokenSpeedMsg struct {
	TokenSpeed BubbleREPLTokenSpeed
}

type bubbleCompactionMsg struct {
	Compaction BubbleREPLCompactionEvent
}

type bubbleWorkforceMsg struct {
	Workforce BubbleREPLWorkforceEvent
	Silent    bool
}

type bubbleProviderMsg struct {
	Provider BubbleREPLProviderInfo
}

type bubbleSuperpowerMsg struct {
	Superpower runtimepkg.SuperpowerPublicStatus
}

type bubbleClipboardMsg struct {
	Label string
	Bytes int
	Err   error
}

type bubbleSubmitDoneMsg struct {
	Result   BubbleREPLSubmitResult
	Err      error
	Duration time.Duration
	TurnDiff *gitpkg.DiffSummary
}

type bubbleAnimationTickMsg time.Time

const workforcePollInterval = 2 * time.Second

func bubbleREPLProgramOptions() []tea.ProgramOption {
	// Do not enable Bubble Tea mouse tracking here. Terminal mouse tracking
	// captures drag events, which prevents the terminal emulator from scanning
	// and selecting conversation text for copy/paste. Scrollback is handled by
	// terminal/native mouse scrolling; PageUp/PageDown recall input history.
	return []tea.ProgramOption{tea.WithAltScreen()}
}

func newBubbleREPLModel(ctx context.Context, cfg BubbleREPLConfig, submit BubbleREPLSubmit) bubbleREPLModel {
	return bubbleREPLModel{
		ctx:              ctx,
		cfg:              cfg,
		submit:           submit,
		width:            80,
		height:           24,
		status:           "ready",
		ctxUsed:          cfg.ContextUsed,
		ctxMax:           cfg.ContextMax,
		followTail:       true,
		history:          nil,
		promptHistoryPos: -1,
		nextQueueID:      1,
		turnSummaryIndex: -1,
		workforceTeams:   map[string]BubbleREPLTeamStatus{},
		workforceAgents:  map[string]BubbleREPLAgentStatus{},
	}
}

func (m bubbleREPLModel) Init() tea.Cmd {
	return bubbleAnimationTickCmd()
}

func (m bubbleREPLModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case bubbleAnimationTickMsg:
		if m.quitting {
			return m, nil
		}
		m.frame++
		cmd := bubbleAnimationTickCmd()
		if m.shouldPollWorkforce() && time.Since(m.lastWorkforcePoll) >= workforcePollInterval {
			m.lastWorkforcePoll = time.Now()
			return m, tea.Batch(cmd, bubbleWorkforcePollCmd(m.cfg.WorkforceStatus))
		}
		return m, cmd
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width <= 0 {
			m.width = 80
		}
		if m.height <= 0 {
			m.height = 24
		}
		m.scrollAfterHistoryChange()
		return m, nil
	case bubbleResponseMsg:
		m.busy = false
		m.status = "ready"
		m.finish = ""
		m.llmOutputTokens = 0
		m.llmTokenSpeed = 0
		m.llmPromptTime = 0
		m.llmTTFT = 0
		m.llmDecodeTime = 0
		m.turnChangedFiles = nil
		m.turnChangedStats = nil
		m.turnPreviewImages = nil
		m.turnSummaryIndex = -1
		m.updateProviderInfo(msg.Result.Provider)
		m.updateSuperpowerStatus(msg.Result.Superpower)
		m.updateContextWindow(msg.Result.ContextWindow)
		if msg.Err != nil {
			m.errText = msg.Err.Error()
			m.history = append(m.history, bubbleEntry{Role: "error", Content: msg.Err.Error(), Duration: msg.Duration})
		} else if strings.TrimSpace(msg.Result.Output) != "" {
			m.errText = ""
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: strings.TrimRight(msg.Result.Output, "\n"), Duration: msg.Duration})
			m.turnSummaryIndex = len(m.history) - 1
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
		} else {
			m.errText = ""
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
		}
		m.applyTurnDiffSummary(msg.TurnDiff)
		m.applyTurnChangedFilesToSummary()
		m.scrollAfterHistoryChange()
		return m, m.afterTurnCmd()
	case bubbleStreamDeltaMsg:
		if msg.Text == "" {
			return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
		}
		if m.lastHistoryRole() == "tool" {
			m.currentToolLoop = 0
		}
		m.appendStreamingAssistant(msg.Text)
		m.scrollAfterHistoryChange()
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleSubmitDoneMsg:
		m.busy = false
		m.status = "ready"
		finish := m.finish
		m.streamCh = nil
		m.updateProviderInfo(msg.Result.Provider)
		m.updateSuperpowerStatus(msg.Result.Superpower)
		m.updateContextWindow(msg.Result.ContextWindow)
		if msg.Err != nil {
			m.errText = msg.Err.Error()
			m.removeEmptyStreamingAssistant()
			m.history = append(m.history, bubbleEntry{Role: "error", Content: msg.Err.Error(), Duration: msg.Duration})
		} else if m.hasStreamingAssistant() {
			m.errText = ""
			m.mergeStreamingAssistantOutput(msg.Result.Output)
			if m.streamingAssistantContentEmpty() {
				m.appendToolEntries(msg.Result.Tools, msg.Duration)
				m.applyTurnDiffSummary(msg.TurnDiff)
				if m.completeEmptyStreamingAssistantWithChangedFiles(msg.Duration, finish) {
					m.finish = ""
					m.llmOutputTokens = 0
					m.llmTokenSpeed = 0
					m.llmPromptTime = 0
					m.llmTTFT = 0
					m.llmDecodeTime = 0
					m.scrollAfterHistoryChange()
					return m, m.afterTurnCmd()
				}
				m.removeEmptyStreamingAssistant()
				m.applyTurnChangedFilesToSummary()
				m.finish = ""
				m.scrollAfterHistoryChange()
				return m, m.afterTurnCmd()
			}
			m.finishStreamingAssistant(msg.Duration, finish)
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
		} else if strings.TrimSpace(msg.Result.Output) != "" {
			m.errText = ""
			m.history = append(m.history, bubbleEntry{Role: "assistant", Content: strings.TrimRight(msg.Result.Output, "\n"), Duration: msg.Duration, Finish: finish})
			m.turnSummaryIndex = len(m.history) - 1
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
		} else {
			m.errText = ""
			m.appendToolEntries(msg.Result.Tools, msg.Duration)
		}
		m.applyTurnDiffSummary(msg.TurnDiff)
		m.applyTurnChangedFilesToSummary()
		m.finish = ""
		m.llmOutputTokens = 0
		m.llmTokenSpeed = 0
		m.llmPromptTime = 0
		m.llmTTFT = 0
		m.llmDecodeTime = 0
		m.scrollAfterHistoryChange()
		return m, m.afterTurnCmd()
	case bubbleStreamFinishMsg:
		reason := strings.TrimSpace(msg.Reason)
		if reason == "" {
			reason = "done"
		}
		m.finish = reason
		m.status = "done"
		if idx := m.streamingAssistantIndex(); idx >= 0 {
			m.history[idx].Finish = reason
		}
		m.scrollAfterHistoryChange()
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleStreamToolMsg:
		m.upsertToolEntry(msg.Tool, msg.Duration)
		m.scrollAfterHistoryChange()
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleAskPromptMsg:
		m.askPrompt = &msg.Prompt
		m.askSelected = 0
		m.askMultiSelected = map[int]bool{}
		m.input = nil
		m.cursor = 0
		m.scrollAfterHistoryChange()
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleContextWindowMsg:
		m.updateContextWindow(msg.ContextWindow)
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleTokenSpeedMsg:
		m.updateTokenSpeed(msg.TokenSpeed)
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleCompactionMsg:
		m.compactionNotice = formatCompactionNotice(msg.Compaction)
		if m.compactionNotice != "" {
			m.appendSystemNotice(m.compactionNotice)
			m.scrollAfterHistoryChange()
		}
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleWorkforceMsg:
		m.mergeWorkforceEvent(msg.Workforce)
		m.lastWorkforcePoll = time.Now()
		if !msg.Silent {
			if notice := formatWorkforceEventNotice(msg.Workforce); notice != "" {
				m.history = append(m.history, bubbleEntry{Role: "workforce", Content: notice})
				m.scrollAfterHistoryChange()
			}
		}
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleProviderMsg:
		m.updateProviderInfo(&msg.Provider)
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleSuperpowerMsg:
		m.updateSuperpowerStatus(&msg.Superpower)
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case bubbleClipboardMsg:
		if msg.Err != nil {
			m.copyNotice = "copy failed: " + msg.Err.Error()
		} else {
			m.copyNotice = fmt.Sprintf("copied %s (%d chars)", defaultString(msg.Label, "output"), msg.Bytes)
		}
		return m, waitBubbleStreamCmd(m.ctx, m.streamCh)
	case tea.MouseMsg:
		switch msg.Type {
		case tea.MouseWheelUp:
			m.scrollBy(-3)
			return m, nil
		case tea.MouseWheelDown:
			m.scrollBy(3)
			return m, nil
		}
	case tea.KeyMsg:
		if isBubbleMouseEscapeKey(msg) {
			return m, nil
		}
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			if m.cancel != nil {
				m.cancel()
			}
			m.quitting = true
			return m, tea.Quit
		case tea.KeyCtrlO:
			m.showToolOutput = !m.showToolOutput
			m.clampScroll()
			return m, nil
		case tea.KeyCtrlD:
			if len(m.queuedInputs) > 0 {
				m.queuedInputs = m.queuedInputs[:len(m.queuedInputs)-1]
				m.copyNotice = "removed queue item"
				if len(m.queuedInputs) == 0 && !m.busy {
					m.status = "ready"
				}
				return m, nil
			}
			return m, nil
		case tea.KeyCtrlY:
			return m, m.prepareClipboardCopy(m.latestCopyableText(), "output")
		case tea.KeyEnter:
			if m.busy && m.askPrompt != nil {
				answer := strings.TrimSpace(string(m.input))
				if answer == "" && len(m.askPrompt.Options) > 0 {
					answer = m.selectedAskAnswer()
				}
				if answer == "" {
					return m, nil
				}
				select {
				case m.askPrompt.Reply <- answer:
				default:
				}
				m.askPrompt = nil
				m.askSelected = 0
				m.askMultiSelected = nil
				m.input = nil
				m.cursor = 0
				return m, nil
			}
			text := strings.TrimSpace(string(m.input))
			if text == "" {
				return m, nil
			}
			submittedText, displayText := prepareBubblePromptWithImageMarkers(text)
			lower := strings.ToLower(text)
			if lower == "quit" || lower == "exit" || lower == "/quit" || lower == "/exit" {
				if m.cancel != nil {
					m.cancel()
				}
				m.quitting = true
				return m, tea.Quit
			}
			if isBubbleCopyCommand(text) {
				m.input = nil
				m.cursor = 0
				m.slashSelected = 0
				return m, m.prepareClipboardCopy(m.copyCommandText(text), copyCommandLabel(text))
			}
			m.rememberPrompt(displayText)
			if m.busy {
				m.enqueueInput(submittedText, displayText)
				m.input = nil
				m.cursor = 0
				m.slashSelected = 0
				return m, nil
			}
			m.input = nil
			m.cursor = 0
			m.slashSelected = 0
			return m, m.startSubmittedTurn(submittedText, displayText)
		case tea.KeyBackspace, tea.KeyDelete:
			if m.cursor == 0 || len(m.input) == 0 {
				return m, nil
			}
			m.resetPromptHistoryNavigation()
			m.input = append(m.input[:m.cursor-1], m.input[m.cursor:]...)
			m.cursor--
			m.clampSlashSelection()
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
			m.recallPromptHistory(-1)
			return m, nil
		case tea.KeyPgDown:
			m.recallPromptHistory(1)
			return m, nil
		case tea.KeyUp:
			if m.askPrompt != nil && m.moveAskSelection(-1) {
				return m, nil
			}
			if m.moveSlashSelection(-1) {
				return m, nil
			}
			m.scrollBy(-1)
			return m, nil
		case tea.KeyDown:
			if m.askPrompt != nil && m.moveAskSelection(1) {
				return m, nil
			}
			if m.moveSlashSelection(1) {
				return m, nil
			}
			m.scrollBy(1)
			return m, nil
		case tea.KeyTab:
			if m.acceptSlashSuggestion() {
				return m, nil
			}
			return m, nil
		case tea.KeyRunes:
			m.resetPromptHistoryNavigation()
			m.insertRunes(msg.Runes)
			m.clampSlashSelection()
			return m, nil
		case tea.KeySpace:
			if m.askPrompt != nil && m.askPrompt.Multiple && len(m.input) == 0 && len(m.askPrompt.Options) > 0 {
				m.toggleAskSelection()
				return m, nil
			}
			m.resetPromptHistoryNavigation()
			m.insertRunes([]rune{' '})
			m.clampSlashSelection()
			return m, nil
		}
	}
	return m, nil
}

func isBubbleMouseEscapeKey(msg tea.KeyMsg) bool {
	if msg.Type == tea.KeyRunes {
		return isBubbleMouseEscapeSequence(string(msg.Runes))
	}
	return isBubbleMouseEscapeSequence(msg.String())
}

func isBubbleMouseEscapeSequence(seq string) bool {
	if seq == "" {
		return false
	}
	// Some terminals can leak mouse tracking bytes as KeyMsg input instead of
	// Bubble Tea MouseMsg values (for example SGR, rxvt, or X10 wheel packets).
	// Treat those packets as UI events and never insert them into chat input.
	if strings.HasPrefix(seq, "\x1b[<") || strings.HasPrefix(seq, "\x1b[M") {
		return true
	}
	if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "M") {
		body := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "M")
		parts := strings.Split(body, ";")
		if len(parts) == 3 {
			for _, part := range parts {
				if part == "" {
					return false
				}
				for _, r := range part {
					if r < '0' || r > '9' {
						return false
					}
				}
			}
			return true
		}
	}
	return false
}

func (m *bubbleREPLModel) recallPromptHistory(direction int) {
	if len(m.promptHistory) == 0 {
		return
	}
	if direction < 0 {
		if m.promptHistoryPos == -1 {
			m.promptHistoryDraft = string(m.input)
			m.promptHistoryPos = len(m.promptHistory) - 1
		} else if m.promptHistoryPos > 0 {
			m.promptHistoryPos--
		}
	} else if direction > 0 {
		if m.promptHistoryPos == -1 {
			return
		}
		if m.promptHistoryPos < len(m.promptHistory)-1 {
			m.promptHistoryPos++
		} else {
			m.input = []rune(m.promptHistoryDraft)
			m.cursor = len(m.input)
			m.promptHistoryPos = -1
			m.promptHistoryDraft = ""
			m.clampSlashSelection()
			return
		}
	}
	if m.promptHistoryPos >= 0 && m.promptHistoryPos < len(m.promptHistory) {
		m.input = []rune(m.promptHistory[m.promptHistoryPos])
		m.cursor = len(m.input)
		m.clampSlashSelection()
	}
}

func (m *bubbleREPLModel) rememberPrompt(prompt string) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return
	}
	if len(m.promptHistory) == 0 || m.promptHistory[len(m.promptHistory)-1] != prompt {
		m.promptHistory = append(m.promptHistory, prompt)
	}
	m.resetPromptHistoryNavigation()
}

func (m *bubbleREPLModel) resetPromptHistoryNavigation() {
	m.promptHistoryPos = -1
	m.promptHistoryDraft = ""
}

func (m *bubbleREPLModel) insertRunes(runes []rune) {
	next := make([]rune, 0, len(m.input)+len(runes))
	next = append(next, m.input[:m.cursor]...)
	next = append(next, runes...)
	next = append(next, m.input[m.cursor:]...)
	m.input = next
	m.cursor += len(runes)
}

func (m *bubbleREPLModel) enqueueInput(submitted string, display string) {
	submitted = strings.TrimSpace(submitted)
	display = strings.TrimSpace(display)
	if submitted == "" {
		return
	}
	if display == "" {
		display = submitted
	}
	m.queuedInputs = append(m.queuedInputs, bubbleQueuedInput{
		ID:        m.nextQueueID,
		Submitted: submitted,
		Display:   display,
	})
	m.nextQueueID++
	m.status = fmt.Sprintf("queued %d", len(m.queuedInputs))
	m.copyNotice = fmt.Sprintf("queued %d", len(m.queuedInputs))
}

func (m *bubbleREPLModel) startSubmittedTurn(submittedText string, displayText string) tea.Cmd {
	submittedText = strings.TrimSpace(submittedText)
	displayText = strings.TrimSpace(displayText)
	if submittedText == "" {
		return nil
	}
	if displayText == "" {
		displayText = submittedText
	}
	m.history = append(m.history, bubbleEntry{Role: "user", Content: displayText})
	m.history = append(m.history, bubbleEntry{Role: "assistant", Streaming: true})
	m.busy = true
	m.streamCh = make(chan tea.Msg, 128)
	m.status = "running"
	m.finish = ""
	m.errText = ""
	m.compactionNotice = ""
	m.llmOutputTokens = 0
	m.llmTokenSpeed = 0
	m.llmPromptTime = 0
	m.llmTTFT = 0
	m.llmDecodeTime = 0
	m.turnChangedFiles = nil
	m.turnChangedStats = nil
	m.turnPreviewImages = nil
	m.turnSummaryIndex = len(m.history) - 1
	m.scrollToBottom()
	return tea.Batch(startBubbleSubmitCmd(m.ctx, m.submit, submittedText, m.cfg.CWD, m.streamCh), waitBubbleStreamCmd(m.ctx, m.streamCh))
}

func (m *bubbleREPLModel) afterTurnCmd() tea.Cmd {
	return tea.Batch(m.startNextQueuedTurn(), m.workforcePollCmd())
}

func (m bubbleREPLModel) workforcePollCmd() tea.Cmd {
	if !m.shouldPollWorkforce() {
		return nil
	}
	return bubbleWorkforcePollCmd(m.cfg.WorkforceStatus)
}

func (m bubbleREPLModel) shouldPollWorkforce() bool {
	if m.cfg.WorkforceStatus == nil {
		return false
	}
	teams, agents := m.activeWorkforceCounts()
	return teams > 0 || agents > 0
}

func (m *bubbleREPLModel) startNextQueuedTurn() tea.Cmd {
	if m.busy || m.askPrompt != nil || len(m.queuedInputs) == 0 {
		return nil
	}
	next := m.queuedInputs[0]
	copy(m.queuedInputs, m.queuedInputs[1:])
	m.queuedInputs = m.queuedInputs[:len(m.queuedInputs)-1]
	m.copyNotice = ""
	return m.startSubmittedTurn(next.Submitted, next.Display)
}

type bubbleImageMarker struct {
	Path string
}

func prepareBubblePromptWithImageMarkers(input string) (submitted string, display string) {
	text, markers := extractBubbleImageMarkers(input)
	if len(markers) == 0 {
		trimmed := strings.TrimSpace(input)
		return trimmed, trimmed
	}
	var summary strings.Builder
	for _, marker := range markers {
		if marker.Path == "" {
			continue
		}
		fmt.Fprintf(&summary, "\nAttached image: %s", marker.Path)
	}
	base := strings.TrimSpace(text)
	attachmentSummary := strings.TrimSpace(summary.String())
	if base == "" {
		submitted = attachmentSummary
	} else if attachmentSummary == "" {
		submitted = base
	} else {
		submitted = base + "\n\n" + attachmentSummary
	}
	paths := make([]string, 0, len(markers))
	for _, marker := range markers {
		if marker.Path != "" {
			paths = append(paths, marker.Path)
		}
	}
	display = base
	if display == "" {
		display = "[image prompt]"
	}
	if len(paths) > 0 {
		display += "\n📎 image: " + strings.Join(paths, ", ")
	}
	return strings.TrimSpace(submitted), strings.TrimSpace(display)
}

func extractBubbleImageMarkers(input string) (string, []bubbleImageMarker) {
	fields := strings.Fields(input)
	if len(fields) == 0 {
		return strings.TrimSpace(input), nil
	}
	kept := make([]string, 0, len(fields))
	markers := make([]bubbleImageMarker, 0, 1)
	for _, field := range fields {
		path, ok := bubbleImageMarkerPath(field)
		if !ok {
			kept = append(kept, field)
			continue
		}
		markers = append(markers, bubbleImageMarker{Path: path})
	}
	if len(markers) == 0 {
		return strings.TrimSpace(input), nil
	}
	return strings.TrimSpace(strings.Join(kept, " ")), markers
}

func bubbleImageMarkerPath(field string) (string, bool) {
	for _, prefix := range []string{"@image:", "@image="} {
		if strings.HasPrefix(field, prefix) {
			path := strings.Trim(strings.TrimSpace(strings.TrimPrefix(field, prefix)), "'\"")
			return path, path != ""
		}
	}
	return "", false
}

func (m *bubbleREPLModel) prepareClipboardCopy(text string, label string) tea.Cmd {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		m.copyNotice = "nothing to copy"
		return nil
	}
	m.copyNotice = "copying " + defaultString(label, "output") + "..."
	return copyTextToClipboardCmd(text, label)
}

func (m bubbleREPLModel) latestCopyableText() string {
	for i := len(m.history) - 1; i >= 0; i-- {
		entry := m.history[i]
		switch entry.Role {
		case "assistant", "error", "system", "workforce":
			if text := strings.TrimRight(entry.Content, "\n"); strings.TrimSpace(text) != "" {
				return text
			}
		case "tool":
			if !m.showToolOutput {
				continue
			}
			if text := strings.TrimRight(entry.Content, "\n"); strings.TrimSpace(text) != "" {
				return text
			}
		}
	}
	return ""
}

func (m bubbleREPLModel) transcriptCopyText() string {
	var out strings.Builder
	for _, entry := range m.history {
		text := strings.TrimRight(entry.Content, "\n")
		if strings.TrimSpace(text) == "" {
			continue
		}
		switch entry.Role {
		case "user":
			fmt.Fprintf(&out, "User:\n%s\n\n", text)
		case "assistant":
			fmt.Fprintf(&out, "Assistant:\n%s\n\n", text)
		case "tool":
			fmt.Fprintf(&out, "Tool %s:\n%s\n\n", defaultString(entry.ToolName, "tool"), text)
		case "error":
			fmt.Fprintf(&out, "Error:\n%s\n\n", text)
		case "system":
			fmt.Fprintf(&out, "System:\n%s\n\n", text)
		case "workforce":
			fmt.Fprintf(&out, "Workforce:\n%s\n\n", text)
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func (m bubbleREPLModel) copyCommandText(command string) string {
	switch copyCommandScope(command) {
	case "all":
		return m.transcriptCopyText()
	default:
		return m.latestCopyableText()
	}
}

func isBubbleCopyCommand(command string) bool {
	fields := strings.Fields(strings.TrimSpace(command))
	return len(fields) > 0 && strings.EqualFold(fields[0], "/copy")
}

func copyCommandScope(command string) string {
	fields := strings.Fields(strings.TrimSpace(command))
	if len(fields) < 2 {
		return "last"
	}
	switch strings.ToLower(fields[1]) {
	case "all", "transcript", "conversation":
		return "all"
	default:
		return "last"
	}
}

func copyCommandLabel(command string) string {
	if copyCommandScope(command) == "all" {
		return "conversation"
	}
	return "output"
}

func copyTextToClipboardCmd(text string, label string) tea.Cmd {
	return func() tea.Msg {
		err := copyTextToSystemClipboard(text)
		return bubbleClipboardMsg{Label: label, Bytes: len([]rune(text)), Err: err}
	}
}

func copyTextToSystemClipboard(text string) error {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nothing to copy")
	}
	switch goruntime.GOOS {
	case "darwin":
		return runClipboardCommand(clipboardCommand{Name: "pbcopy"}, text)
	case "windows":
		return runClipboardCommand(clipboardCommand{Name: "cmd", Args: []string{"/c", "clip"}}, text)
	default:
		return runFirstClipboardCommand([]clipboardCommand{
			{Name: "wl-copy"},
			{Name: "xclip", Args: []string{"-selection", "clipboard"}},
			{Name: "xsel", Args: []string{"--clipboard", "--input"}},
		}, text)
	}
}

type clipboardCommand struct {
	Name string
	Args []string
}

func runFirstClipboardCommand(commands []clipboardCommand, text string) error {
	var failures []string
	for _, candidate := range commands {
		if _, err := exec.LookPath(candidate.Name); err != nil {
			failures = append(failures, candidate.Name+" not found")
			continue
		}
		if err := runClipboardCommand(candidate, text); err != nil {
			failures = append(failures, err.Error())
			continue
		}
		return nil
	}
	return errors.New(strings.Join(failures, "; "))
}

func runClipboardCommand(candidate clipboardCommand, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, candidate.Name, candidate.Args...)
	cmd.Stdin = strings.NewReader(text)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("%s timed out", candidate.Name)
		}
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return fmt.Errorf("%s: %s", candidate.Name, detail)
		}
		return fmt.Errorf("%s: %w", candidate.Name, err)
	}
	return nil
}

func submitBubbleCmd(ctx context.Context, submit BubbleREPLSubmit, input string, cwd string) tea.Cmd {
	return func() tea.Msg {
		started := time.Now()
		startRef, _ := gitpkg.HeadRef(ctx, cwd)
		preTurnWorkingTree, _ := gitpkg.WorkingTreeSummary(ctx, cwd)
		result, err := submit(ctx, input, func(BubbleREPLStreamEvent) {})
		turnDiff := collectTurnDiff(ctx, cwd, startRef, preTurnWorkingTree)
		return bubbleResponseMsg{Input: input, Result: result, Err: err, Duration: time.Since(started), TurnDiff: turnDiff}
	}
}

func startBubbleSubmitCmd(ctx context.Context, submit BubbleREPLSubmit, input string, cwd string, streamCh chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		go func() {
			started := time.Now()
			startRef, _ := gitpkg.HeadRef(ctx, cwd)
			preTurnWorkingTree, _ := gitpkg.WorkingTreeSummary(ctx, cwd)
			output, err := submit(ctx, input, func(event BubbleREPLStreamEvent) {
				if event.Text != "" {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleStreamDeltaMsg{Text: event.Text}) {
						return
					}
				}
				if event.FinishReason != "" {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleStreamFinishMsg{Reason: event.FinishReason}) {
						return
					}
				}
				if event.Tool != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleStreamToolMsg{Tool: *event.Tool, Duration: time.Since(started)}) {
						return
					}
				}
				if event.Ask != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleAskPromptMsg{Prompt: *event.Ask}) {
						return
					}
				}
				if event.ContextWindow != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleContextWindowMsg{ContextWindow: *event.ContextWindow}) {
						return
					}
				}
				if event.TokenSpeed != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleTokenSpeedMsg{TokenSpeed: *event.TokenSpeed}) {
						return
					}
				}
				if event.Compaction != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleCompactionMsg{Compaction: *event.Compaction}) {
						return
					}
				}
				if event.Workforce != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleWorkforceMsg{Workforce: *event.Workforce}) {
						return
					}
				}
				if event.Provider != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleProviderMsg{Provider: *event.Provider}) {
						return
					}
				}
				if event.Superpower != nil {
					if !sendBubbleStreamMsg(ctx, streamCh, bubbleSuperpowerMsg{Superpower: *event.Superpower}) {
						return
					}
				}
			})
			turnDiff := collectTurnDiff(ctx, cwd, startRef, preTurnWorkingTree)
			_ = sendBubbleStreamMsg(ctx, streamCh, bubbleSubmitDoneMsg{Result: output, Err: err, Duration: time.Since(started), TurnDiff: turnDiff})
			close(streamCh)
		}()
		return nil
	}
}

func sendBubbleStreamMsg(ctx context.Context, streamCh chan<- tea.Msg, msg tea.Msg) bool {
	select {
	case <-ctx.Done():
		return false
	case streamCh <- msg:
		return true
	}
}

func waitBubbleStreamCmd(ctx context.Context, streamCh <-chan tea.Msg) tea.Cmd {
	if streamCh == nil {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-streamCh:
			if !ok {
				return nil
			}
			return msg
		}
	}
}

func bubbleAnimationTickCmd() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg {
		return bubbleAnimationTickMsg(t)
	})
}

func bubbleWorkforcePollCmd(provider func() *BubbleREPLWorkforceEvent) tea.Cmd {
	return func() tea.Msg {
		if provider == nil {
			return nil
		}
		event := provider()
		if event == nil || workforceEventEmpty(*event) {
			return nil
		}
		return bubbleWorkforceMsg{Workforce: *event, Silent: true}
	}
}

func (m bubbleREPLModel) View() string {
	var b strings.Builder
	b.WriteString(appStyle.Render(m.header()))
	b.WriteString("\n")
	b.WriteString(appStyle.Render(m.historyView()))
	if status := m.activeMainContentStatus(); status != "" {
		b.WriteString("\n")
		b.WriteString(appStyle.Render(status))
	}
	if workforce := m.liveWorkforceView(); workforce != "" {
		b.WriteString("\n")
		b.WriteString(appStyle.Render(workforce))
	}
	b.WriteString("\n")
	b.WriteString(appStyle.Render(m.footer()))
	return fitViewport(appStyle.Render(b.String()), m.width, m.height)
}

func (m bubbleREPLModel) header() string {
	title := titleStyle.Render("TasteCode") + mutedStyle.Render(" v0.1.0")
	modelLine := mutedStyle.Render(defaultString(m.cfg.Model, "unknown model") + " • " + defaultString(m.cfg.Provider, "provider"))
	cwdLine := mutedStyle.Render(defaultString(m.cfg.CWD, "."))
	if m.width < 64 {
		return strings.Join([]string{
			fitLine(title+" "+modelLine, max(1, m.width)),
			fitLine(cwdLine, max(1, m.width)),
		}, "\n")
	}
	logo := pixelRobotTigerLogo()
	bodyWidth := max(20, m.width-lipgloss.Width(logo)-2)
	modelLine = mutedStyle.Render(fitLine(defaultString(m.cfg.Model, "unknown model")+" • "+defaultString(m.cfg.Provider, "provider"), bodyWidth))
	cwdLine = mutedStyle.Render(fitLine(defaultString(m.cfg.CWD, "."), bodyWidth))
	body := title + "\n" + modelLine + "\n" + cwdLine
	return fitMultiline(lipgloss.JoinHorizontal(lipgloss.Top, logo, "  ", body), max(1, m.width))
}

func pixelRobotTigerLogo() string {
	pattern := []string{
		"         ",
		"  ooooooo ",
		" ooboooboo",
		"ooooooooooo ",
		" oobbbbboo",
		"  ooooooo ",
		"   o   o  ",
	}
	var lines []string
	for _, row := range pattern {
		var line strings.Builder
		for _, cell := range row {
			switch cell {
			case 'o', 'h':
				line.WriteString(robotBodyPixelStyle.Render("█"))
			case 'b':
				line.WriteString(robotDarkPixelStyle.Render("█"))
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
	visible := m.visibleHistoryLines()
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
	for i := 0; i < len(m.history); i++ {
		entry := m.history[i]
		switch entry.Role {
		case "user":
			lines = append(lines, renderUserBlock(entry, max(20, m.width-4), m.width)...)
		case "assistant":
			lines = append(lines, renderAssistantBlockWithFrame(entry, max(20, m.width-4), m.frame)...)
		case "tool":
			j := i + 1
			for j < len(m.history) && m.history[j].Role == "tool" && sameToolLoop(m.history[i], m.history[j]) {
				j++
			}
			lines = append(lines, renderToolSectionWithFrame(m.history[i:j], max(20, m.width), m.showToolOutput, m.frame)...)
			i = j - 1
		case "error":
			lines = append(lines, renderErrorBlock(entry, max(20, m.width-4))...)
		case "system":
			for _, line := range wrapText(entry.Content, max(20, m.width-4)) {
				lines = append(lines, mutedStyle.Render(line))
			}
			lines = append(lines, "")
		case "workforce":
			lines = append(lines, renderWorkforceBlock(entry.Content, max(20, m.width-4))...)
		}
	}
	if len(lines) == 0 {
		return []string{mutedStyle.Render("Type a message below. Use /help for commands, /exit to quit.")}
	}
	return lines
}

func (m bubbleREPLModel) activeMainContentStatus() string {
	if !m.busy || m.askPrompt != nil {
		return ""
	}
	// The streaming assistant entry renders its own live status line. When it is
	// still empty, that line is the initial "Thinking" placeholder; once content
	// arrives, it becomes the assistant streaming status. Suppress the separate
	// active main-content status in both cases so submitting chat input does not
	// show duplicate spinners such as "Thinking" and "Writing" at the same time.
	if m.hasStreamingAssistant() {
		return ""
	}
	if phase := m.activePhaseLabel(); phase != "" {
		return renderActiveMainContentStatusLine(phase, m.frame, activeMainContentStatusSuffix(m), m.width)
	}
	return ""
}

func activeMainContentStatusSuffix(m bubbleREPLModel) string {
	if metrics := formatLLMDecodeMetrics(m.llmPromptTime, m.llmTTFT, m.llmDecodeTime, m.llmTokenSpeed, m.llmOutputTokens); metrics != "" {
		return mutedStyle.Render(" · ") + providerStatusStyle.Render(metrics)
	}
	if running := m.runningToolCount(); running > 1 {
		return mutedStyle.Render(" · ") + toolParallelStyle.Render(fmt.Sprintf("tools %d", running))
	}
	return ""
}

func renderActiveMainContentStatusLine(phase string, frame int, suffix string, width int) string {
	label := "  " + animatedPhaseLabel(phase, frame)
	labelWidth := visibleRuneLen(label)
	if suffix == "" {
		// Keep the phase label intact even when Bubble Tea reports a very narrow
		// content width. Truncating here produced confusing labels like "Thin~"
		// instead of the intended "Thinking" spinner state.
		return label
	}
	if width <= 0 {
		width = 80
	}
	if width <= labelWidth {
		return label
	}
	line := label + suffix
	if visibleRuneLen(line) <= width {
		return line
	}
	return label + fitLine(suffix, width-labelWidth)
}

func (m bubbleREPLModel) footer() string {
	input := string(m.input)
	if m.cursor >= 0 && m.cursor <= len([]rune(input)) {
		runes := []rune(input)
		runes = append(runes[:m.cursor], append([]rune{'|'}, runes[m.cursor:]...)...)
		input = string(runes)
	}
	prompt := "› " + input
	if m.askPrompt != nil {
		prompt = "? " + input
	}
	rule := ruleStyle.Render(strings.Repeat("─", max(1, m.width)))
	suggestionLines := m.slashSuggestionLines()
	askLines := m.askPromptLines()
	inputLine := inputStyle.Width(max(1, m.width)).Render(prompt)
	workspace := defaultString(m.cfg.CWD, "taste-code")
	model := defaultString(m.cfg.Model, "model")
	topStatus := statusArrowStyle.Render("↑") + " " +
		accentStyle.Render("AutoByTaste") + mutedStyle.Render(" | ") +
		mutedStyle.Render(model) + mutedStyle.Render(" | ") +
		mutedStyle.Render(workspace)
	if metrics := formatLLMDecodeMetrics(m.llmPromptTime, m.llmTTFT, m.llmDecodeTime, m.llmTokenSpeed, m.llmOutputTokens); metrics != "" {
		topStatus += mutedStyle.Render(" | ") + providerStatusStyle.Render(metrics)
	}
	if running := m.runningToolCount(); running > 1 {
		topStatus += mutedStyle.Render(" | ") + toolParallelStyle.Render(fmt.Sprintf("tools %d", running))
	}
	if len(m.queuedInputs) > 0 {
		topStatus += mutedStyle.Render(" | ") + queueHeaderStyle.Render(fmt.Sprintf("queued %d", len(m.queuedInputs)))
	}
	if teams, agents := m.activeWorkforceCounts(); teams > 0 || agents > 0 {
		var parts []string
		if teams > 0 {
			parts = append(parts, fmt.Sprintf("teams %d", teams))
		}
		if agents > 0 {
			parts = append(parts, fmt.Sprintf("agents %d working", agents))
		}
		topStatus += mutedStyle.Render(" | ") + workforceStatusStyle.Render(strings.Join(parts, " · "))
	}
	if m.compactionNotice != "" {
		topStatus += mutedStyle.Render(" | ") + contextWarnStyle.Render(m.compactionNotice)
	}
	if m.copyNotice != "" {
		style := providerStatusStyle
		if strings.HasPrefix(strings.ToLower(m.copyNotice), "copy failed") {
			style = errorStyle
		}
		topStatus += mutedStyle.Render(" | ") + style.Render(m.copyNotice)
	}
	session := sessionFooterStyle.Render("session " + defaultString(m.cfg.SessionID, "new"))
	help := ""
	if m.errText != "" {
		session = errorStyle.Render(">> error: " + m.errText)
		help = mutedStyle.Render(" (" + permissionFooterText(m.cfg.PermissionMode) + ")")
	}
	lines := []string{
		rule,
	}
	lines = append(lines, suggestionLines...)
	lines = append(lines, askLines...)
	lines = append(lines, m.queuedInputLines()...)
	lines = append(lines,
		inputLine,
		rule,
	)
	lines = append(lines, wrapFooterLine("  "+topStatus, m.width)...)
	for _, contextStatus := range m.contextWindowFooterLines() {
		lines = append(lines, wrapFooterLine("  "+contextStatus, m.width)...)
	}
	for _, workforceStatus := range m.workforceFooterLines() {
		lines = append(lines, wrapFooterLine("  "+workforceStatus, m.width)...)
	}
	if superpowerStatus := m.superpowerFooterLine(); superpowerStatus != "" {
		lines = append(lines, wrapFooterLine("  "+superpowerStatusStyle.Render("Superpower: "+superpowerStatus), m.width)...)
	}
	lines = append(lines, wrapFooterLine("  "+session+help+mutedStyle.Render("  ·  ctrl+o details · pgup/pgdn input history · mouse scroll"), m.width)...)
	return strings.Join(lines, "\n")
}

func (m bubbleREPLModel) queuedInputLines() []string {
	if len(m.queuedInputs) == 0 {
		return nil
	}
	width := max(20, m.width)
	lines := []string{
		fitLine("  "+queueHeaderStyle.Render(fmt.Sprintf("queued %d · ctrl+d remove latest", len(m.queuedInputs))), width),
	}
	start := max(0, len(m.queuedInputs)-3)
	for i := start; i < len(m.queuedInputs); i++ {
		item := m.queuedInputs[i]
		label := fmt.Sprintf("%d.", i+1)
		lines = append(lines, fitLine("  "+mutedStyle.Render(label)+" "+queueItemStyle.Render(shortenMiddle(item.Display, max(28, width-12))), width))
	}
	if hidden := len(m.queuedInputs) - (len(m.queuedInputs) - start); hidden > 0 {
		lines = append(lines, fitLine("  "+mutedStyle.Render(fmt.Sprintf("... %d earlier queued", hidden)), width))
	}
	return lines
}

func (m bubbleREPLModel) askPromptLines() []string {
	if m.askPrompt == nil {
		return nil
	}
	width := max(20, m.width)
	help := "answer  ↑/↓ select  enter accept  type custom"
	if m.askPrompt.Multiple {
		help = "answer  ↑/↓ select  space toggle  enter accept  type custom"
	}
	lines := []string{fitLine("  "+guideCommandStyle.Render(help), width)}
	question := strings.TrimSpace(m.askPrompt.Question)
	if question != "" {
		lines = append(lines, fitLine("  "+accentStyle.Render("? "+question), width))
	}
	selected := m.askSelected
	if selected < 0 || selected >= len(m.askPrompt.Options) {
		selected = 0
	}
	for i, option := range m.askPrompt.Options {
		option = strings.TrimSpace(option)
		if option == "" {
			continue
		}
		prefix := "  "
		style := slashSuggestionStyle
		if i == selected {
			prefix = "› "
			style = slashSuggestionSelectedStyle
		}
		marker := ""
		if m.askPrompt.Multiple {
			marker = "[ ] "
			if m.askMultiSelected[i] {
				marker = "[x] "
			}
		}
		lines = append(lines, fitLine("  "+style.Render(fmt.Sprintf("%s%s%d. %s", prefix, marker, i+1, option)), width))
	}
	return lines
}

type slashSuggestion struct {
	Command string
	Summary string
	Hint    string
}

func (m bubbleREPLModel) slashSuggestions() []slashSuggestion {
	if m.busy || m.askPrompt != nil {
		return nil
	}
	input := string(m.input)
	if !strings.HasPrefix(input, "/") {
		return nil
	}
	if strings.Contains(strings.TrimPrefix(input, "/"), " ") {
		argSuggestions := commandspkg.SuggestSlashCommandArguments(input, 6)
		suggestions := make([]slashSuggestion, 0, len(argSuggestions))
		for _, item := range argSuggestions {
			suggestions = append(suggestions, slashSuggestion{Command: item.Command, Summary: item.Summary, Hint: item.Hint})
		}
		return suggestions
	}
	var commands []string
	query := strings.TrimPrefix(strings.TrimSpace(input), "/")
	if query == "" {
		commands = commandspkg.DefaultSlashCommandSuggestions(6)
	} else {
		commands = commandspkg.SuggestSlashCommands(input, 6)
	}
	suggestions := make([]slashSuggestion, 0, len(commands))
	for _, command := range commands {
		name := strings.TrimPrefix(command, "/")
		spec := commandspkg.FindSlashCommandSpec(name)
		item := slashSuggestion{Command: command}
		if spec != nil {
			item.Summary = spec.Summary
			if spec.ArgumentHint != nil {
				item.Hint = *spec.ArgumentHint
			}
		}
		suggestions = append(suggestions, item)
	}
	return suggestions
}

func (m bubbleREPLModel) slashSuggestionLines() []string {
	suggestions := m.slashSuggestions()
	if len(suggestions) == 0 {
		return nil
	}
	selected := m.slashSelected
	if selected < 0 || selected >= len(suggestions) {
		selected = 0
	}
	width := max(20, m.width)
	lines := []string{fitLine("  "+slashSuggestionHelpStyle.Render("slash commands  ↑/↓ select  tab accept"), width)}
	for i, item := range suggestions {
		prefix := "  "
		style := slashSuggestionStyle
		if i == selected {
			prefix = "› "
			style = slashSuggestionSelectedStyle
		}
		label := item.Command
		if item.Hint != "" {
			label += " " + item.Hint
		}
		detail := label
		if item.Summary != "" {
			detail += "  " + mutedStyle.Render(item.Summary)
		}
		lines = append(lines, fitLine("  "+style.Render(prefix+detail), width))
	}
	return lines
}

func (m *bubbleREPLModel) moveSlashSelection(delta int) bool {
	suggestions := m.slashSuggestions()
	if len(suggestions) == 0 {
		return false
	}
	m.slashSelected += delta
	if m.slashSelected < 0 {
		m.slashSelected = len(suggestions) - 1
	}
	if m.slashSelected >= len(suggestions) {
		m.slashSelected = 0
	}
	return true
}

func (m *bubbleREPLModel) acceptSlashSuggestion() bool {
	suggestions := m.slashSuggestions()
	if len(suggestions) == 0 {
		return false
	}
	selected := m.slashSelected
	if selected < 0 || selected >= len(suggestions) {
		selected = 0
	}
	accepted := suggestions[selected]
	text := accepted.Command
	if accepted.Hint != "" {
		text += " "
	}
	m.input = []rune(text)
	m.cursor = len(m.input)
	m.slashSelected = 0
	return true
}

func (m *bubbleREPLModel) clampSlashSelection() {
	suggestions := m.slashSuggestions()
	if len(suggestions) == 0 {
		m.slashSelected = 0
		return
	}
	if m.slashSelected >= len(suggestions) {
		m.slashSelected = len(suggestions) - 1
	}
	if m.slashSelected < 0 {
		m.slashSelected = 0
	}
}

func (m *bubbleREPLModel) moveAskSelection(delta int) bool {
	if m.askPrompt == nil || len(m.askPrompt.Options) == 0 {
		return false
	}
	m.askSelected += delta
	if m.askSelected < 0 {
		m.askSelected = len(m.askPrompt.Options) - 1
	}
	if m.askSelected >= len(m.askPrompt.Options) {
		m.askSelected = 0
	}
	return true
}

func (m *bubbleREPLModel) toggleAskSelection() {
	if m.askPrompt == nil || len(m.askPrompt.Options) == 0 {
		return
	}
	selected := m.askSelected
	if selected < 0 || selected >= len(m.askPrompt.Options) {
		selected = 0
		m.askSelected = 0
	}
	if m.askMultiSelected == nil {
		m.askMultiSelected = map[int]bool{}
	}
	if m.askMultiSelected[selected] {
		delete(m.askMultiSelected, selected)
		return
	}
	m.askMultiSelected[selected] = true
}

func (m bubbleREPLModel) selectedAskAnswer() string {
	if m.askPrompt == nil || len(m.askPrompt.Options) == 0 {
		return ""
	}
	if m.askPrompt.Multiple && len(m.askMultiSelected) > 0 {
		answers := make([]string, 0, len(m.askMultiSelected))
		for i, option := range m.askPrompt.Options {
			if !m.askMultiSelected[i] {
				continue
			}
			if option = strings.TrimSpace(option); option != "" {
				answers = append(answers, option)
			}
		}
		if len(answers) > 0 {
			return strings.Join(answers, "; ")
		}
	}
	selected := m.askSelected
	if selected < 0 || selected >= len(m.askPrompt.Options) {
		selected = 0
	}
	return strings.TrimSpace(m.askPrompt.Options[selected])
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

func (m bubbleREPLModel) activePhaseLabel() string {
	if !m.busy {
		return ""
	}
	if phase := m.runningToolPhase(); phase != "" {
		return phase
	}
	if m.hasStreamingAssistant() {
		return "Writing"
	}
	return "Thinking"
}

func (m bubbleREPLModel) runningToolPhase() string {
	for i := len(m.history) - 1; i >= 0; i-- {
		entry := m.history[i]
		if entry.Role == "tool" && entry.Running {
			return toolPhaseLabel(entry.ToolName)
		}
	}
	return ""
}

func (m bubbleREPLModel) contextWindowFooterLines() []string {
	if m.ctxUsed == 0 && m.ctxMax == 0 {
		return nil
	}
	if m.ctxMax == 0 {
		return []string{contextOKStyle.Render("ctx " + formatCompactCount(uint64(m.ctxUsed)))}
	}
	percent := contextWindowPercent(m.ctxUsed, m.ctxMax)
	style := contextWindowStyle(percent)
	icon := "ctx"
	if percent >= 75 {
		icon = "⚠ ctx"
	}
	label := fmt.Sprintf("%s %s/%s %d%%",
		icon,
		formatContextWindowCompactUsage(m.ctxUsed, m.ctxMax),
		formatCompactCount(uint64(m.ctxMax)),
		percent,
	)
	progress := style.Render(fmt.Sprintf("ctx progress %s ", contextProgressBar(m.ctxUsed, m.ctxMax, 24)))
	lines := []string{style.Render(label), progress}
	if percent >= 75 {
		lines = append(lines, style.Render("tip: run /compact or /clear; autocompact can reduce context near the limit"))
	}
	return lines
}

func contextWindowStyle(percent uint32) lipgloss.Style {
	if percent >= 90 {
		return contextDangerStyle
	}
	if percent >= 75 {
		return contextWarnStyle
	}
	return contextOKStyle
}

func contextProgressBar(used, maxTokens uint32, width int) string {
	if width <= 0 {
		width = 10
	}
	if maxTokens == 0 {
		return strings.Repeat("░", width)
	}
	filled := int((uint64(used) * uint64(width)) / uint64(maxTokens))
	if used > 0 && filled == 0 {
		filled = 1
	}
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func (m *bubbleREPLModel) appendStreamingAssistant(delta string) {
	idx := m.streamingAssistantIndex()
	if idx < 0 {
		m.history = append(m.history, bubbleEntry{Role: "assistant", Streaming: true})
		idx = len(m.history) - 1
	}
	start := len([]rune(m.history[idx].Content))
	m.history[idx].Content += delta
	end := len([]rune(m.history[idx].Content))
	m.history[idx].RevealStart = start
	m.history[idx].RevealEnd = end
	m.history[idx].RevealFrame = m.frame
	m.history[idx].OutputTokens = m.llmOutputTokens
	m.history[idx].TokenSpeed = m.llmTokenSpeed
	m.history[idx].PromptTime = m.llmPromptTime
	m.history[idx].TTFT = m.llmTTFT
	m.history[idx].DecodeTime = m.llmDecodeTime
	m.history[idx].ChangedFiles = append([]string(nil), m.turnChangedFiles...)
	m.history[idx].ChangedStats = append([]changedFileSummary(nil), m.turnChangedStats...)
	m.history[idx].PreviewImages = append([]string(nil), m.turnPreviewImages...)
	m.turnSummaryIndex = idx
}

func (m *bubbleREPLModel) appendSystemNotice(content string) {
	entry := bubbleEntry{Role: "system", Content: content}
	idx := m.streamingAssistantIndex()
	if idx < 0 {
		m.history = append(m.history, entry)
		return
	}
	m.history = append(m.history, bubbleEntry{})
	copy(m.history[idx+1:], m.history[idx:])
	m.history[idx] = entry
	if m.turnSummaryIndex >= idx {
		m.turnSummaryIndex++
	}
}

func (m *bubbleREPLModel) appendToolEntries(tools []BubbleREPLToolBlock, duration time.Duration) {
	if len(tools) == 0 {
		return
	}
	loopID := m.ensureToolLoopID()
	for _, tool := range tools {
		m.upsertToolEntryInLoop(tool, duration, loopID)
	}
}

func (m *bubbleREPLModel) upsertToolEntry(tool BubbleREPLToolBlock, duration time.Duration) {
	loopID := m.currentToolLoop
	if existingLoopID := m.toolLoopIDForUse(tool.ToolUseID); existingLoopID != 0 {
		loopID = existingLoopID
	}
	if loopID == 0 {
		loopID = m.ensureToolLoopID()
	}
	m.upsertToolEntryInLoop(tool, duration, loopID)
}

func (m *bubbleREPLModel) upsertToolEntryInLoop(tool BubbleREPLToolBlock, duration time.Duration, loopID int) {
	if m.hasStreamingAssistant() {
		if m.streamingAssistantContentEmpty() {
			m.removeEmptyStreamingAssistant()
		} else {
			m.finishStreamingAssistant(duration, "")
		}
	}
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		name = "tool"
	}
	content := strings.TrimRight(tool.Output, "\n")
	running := tool.Running
	if strings.TrimSpace(content) == "" {
		if strings.TrimSpace(tool.Input) != "" {
			content = "running with " + summarizeToolInput(tool.Input)
		} else if running {
			content = "running"
		} else {
			content = ""
		}
	}
	entry := bubbleEntry{
		Role:       "tool",
		Content:    content,
		ToolUseID:  tool.ToolUseID,
		ToolName:   name,
		ToolInput:  tool.Input,
		ImagePaths: append([]string(nil), tool.ImagePaths...),
		ToolLoopID: loopID,
		IsError:    tool.IsError,
		Running:    running,
		Duration:   duration,
	}
	if tool.ToolUseID != "" {
		for i := len(m.history) - 1; i >= 0; i-- {
			if m.history[i].Role == "tool" && m.history[i].ToolUseID == tool.ToolUseID {
				if entry.ToolInput == "" {
					entry.ToolInput = m.history[i].ToolInput
				}
				if len(entry.ImagePaths) == 0 {
					entry.ImagePaths = append([]string(nil), m.history[i].ImagePaths...)
				}
				if m.history[i].ToolLoopID != 0 {
					entry.ToolLoopID = m.history[i].ToolLoopID
				}
				if !entry.Running && m.history[i].Running && duration > m.history[i].Duration {
					entry.Duration = duration - m.history[i].Duration
				}
				entry.Parallel = m.history[i].Parallel
				entry.ParallelIndex = m.history[i].ParallelIndex
				entry.ParallelTotal = m.history[i].ParallelTotal
				m.history[i] = entry
				m.recordPreviewImagesFromToolEntry(entry)
				m.recordChangedFilesFromToolEntry(entry)
				m.markParallelRunningTools()
				return
			}
		}
	}
	m.history = append(m.history, entry)
	m.recordPreviewImagesFromToolEntry(entry)
	m.recordChangedFilesFromToolEntry(entry)
	m.markParallelRunningTools()
}

func (m bubbleREPLModel) toolLoopIDForUse(toolUseID string) int {
	if strings.TrimSpace(toolUseID) == "" {
		return 0
	}
	for i := len(m.history) - 1; i >= 0; i-- {
		entry := m.history[i]
		if entry.Role == "tool" && entry.ToolUseID == toolUseID {
			return entry.ToolLoopID
		}
	}
	return 0
}

func (m *bubbleREPLModel) ensureToolLoopID() int {
	if m.currentToolLoop == 0 {
		m.currentToolLoop = m.nextToolLoopID()
	}
	return m.currentToolLoop
}

func (m bubbleREPLModel) nextToolLoopID() int {
	maxID := m.currentToolLoop
	for _, entry := range m.history {
		if entry.ToolLoopID > maxID {
			maxID = entry.ToolLoopID
		}
	}
	return maxID + 1
}

func (m bubbleREPLModel) lastHistoryRole() string {
	for i := len(m.history) - 1; i >= 0; i-- {
		if m.history[i].Role != "" {
			return m.history[i].Role
		}
	}
	return ""
}

func sameToolLoop(a, b bubbleEntry) bool {
	return toolLoopIDForGrouping(a) == toolLoopIDForGrouping(b)
}

func toolLoopIDForGrouping(entry bubbleEntry) int {
	if entry.ToolLoopID != 0 {
		return entry.ToolLoopID
	}
	return -1
}

func collectTurnDiff(ctx context.Context, cwd string, startRef string, preTurnWorkingTree []gitpkg.ChangedFile) *gitpkg.DiffSummary {
	if strings.TrimSpace(cwd) == "" || strings.TrimSpace(startRef) == "" {
		return nil
	}
	endRef, err := gitpkg.HeadRef(ctx, cwd)
	if err != nil {
		return nil
	}
	summary, err := gitpkg.TurnDiffSummarySince(ctx, cwd, startRef, endRef, preTurnWorkingTree)
	if err != nil {
		return nil
	}
	return &summary
}

func (m *bubbleREPLModel) applyTurnDiffSummary(summary *gitpkg.DiffSummary) {
	if summary == nil || len(summary.Files) == 0 {
		return
	}
	stats := make([]changedFileSummary, 0, len(summary.Files))
	for _, file := range summary.Files {
		stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: file.Path, Added: file.Added, Removed: file.Removed})
	}
	m.turnChangedStats = stats
	m.turnChangedFiles = changedFilePathsFromSummaries(stats)
	m.applyTurnChangedFilesToSummary()
}

func (m *bubbleREPLModel) completeEmptyStreamingAssistantWithChangedFiles(duration time.Duration, finish string) bool {
	if len(m.turnChangedFiles) == 0 && len(m.turnChangedStats) == 0 {
		return false
	}
	content := changedFilesAssistantSummary(m.turnChangedFiles, m.turnChangedStats)
	idx := m.streamingAssistantIndex()
	if idx < 0 {
		m.history = append(m.history, bubbleEntry{
			Role:          "assistant",
			Content:       content,
			Duration:      duration,
			Finish:        finish,
			OutputTokens:  m.llmOutputTokens,
			TokenSpeed:    m.llmTokenSpeed,
			PromptTime:    m.llmPromptTime,
			TTFT:          m.llmTTFT,
			DecodeTime:    m.llmDecodeTime,
			ChangedFiles:  append([]string(nil), m.turnChangedFiles...),
			ChangedStats:  append([]changedFileSummary(nil), m.turnChangedStats...),
			PreviewImages: append([]string(nil), m.turnPreviewImages...),
		})
		m.turnSummaryIndex = len(m.history) - 1
		return true
	}
	if strings.TrimSpace(m.history[idx].Content) != "" {
		return false
	}
	m.history[idx].Content = content
	m.finishStreamingAssistant(duration, finish)
	return true
}

func changedFilesAssistantSummary(files []string, stats []changedFileSummary) string {
	stats = normalizeChangedFileSummaries(stats, files)
	count := len(stats)
	if count == 0 {
		count = len(uniqueStrings(files))
	}
	if count <= 0 {
		return "Turn completed."
	}
	label := "files"
	if count == 1 {
		label = "file"
	}
	return fmt.Sprintf("Turn completed with %d changed %s.", count, label)
}

func (m *bubbleREPLModel) recordChangedFilesFromToolEntry(entry bubbleEntry) {
	if entry.Running || entry.IsError {
		return
	}
	m.rebuildTurnChangedFilesFromHistory()
	if len(m.turnChangedFiles) == 0 && len(m.turnChangedStats) == 0 {
		return
	}
	m.applyTurnChangedFilesToSummary()
}

func (m *bubbleREPLModel) applyTurnChangedFilesToSummary() {
	if len(m.turnChangedFiles) == 0 && len(m.turnChangedStats) == 0 && len(m.turnPreviewImages) == 0 {
		return
	}
	idx := m.turnSummaryIndex
	if idx < 0 || idx >= len(m.history) || m.history[idx].Role != "assistant" {
		idx = -1
		for i := len(m.history) - 1; i >= 0; i-- {
			if m.history[i].Role == "assistant" {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return
	}
	m.turnSummaryIndex = idx
	m.history[idx].ChangedFiles = append([]string(nil), m.turnChangedFiles...)
	m.history[idx].ChangedStats = append([]changedFileSummary(nil), m.turnChangedStats...)
	m.history[idx].PreviewImages = append([]string(nil), m.turnPreviewImages...)
}

func (m *bubbleREPLModel) rebuildTurnChangedFilesFromHistory() {
	start := 0
	for i := len(m.history) - 1; i >= 0; i-- {
		if m.history[i].Role == "user" {
			start = i + 1
			break
		}
	}
	if m.turnSummaryIndex >= 0 && m.turnSummaryIndex+1 > start {
		start = m.turnSummaryIndex + 1
	}
	var stats []changedFileSummary
	for i := start; i < len(m.history); i++ {
		entry := m.history[i]
		if entry.Role == "user" {
			break
		}
		if entry.Role != "tool" || entry.Running || entry.IsError {
			continue
		}
		stats = mergeChangedFileSummaries(stats, changedFileSummariesFromToolEntry(entry)...)
	}
	m.turnChangedStats = stats
	m.turnChangedFiles = changedFilePathsFromSummaries(stats)
}

func (m *bubbleREPLModel) markParallelRunningTools() {
	count := m.runningToolCount()
	if count < 2 {
		return
	}
	index := 0
	for i := range m.history {
		if m.history[i].Role == "tool" && m.history[i].Running {
			index++
			m.history[i].Parallel = true
			m.history[i].ParallelIndex = index
			m.history[i].ParallelTotal = count
		}
	}
}

func (m bubbleREPLModel) runningToolCount() int {
	count := 0
	for _, entry := range m.history {
		if entry.Role == "tool" && entry.Running {
			count++
		}
	}
	return count
}

func (m *bubbleREPLModel) mergeWorkforceEvent(event BubbleREPLWorkforceEvent) {
	if m.workforceTeams == nil {
		m.workforceTeams = map[string]BubbleREPLTeamStatus{}
	}
	if m.workforceAgents == nil {
		m.workforceAgents = map[string]BubbleREPLAgentStatus{}
	}
	if normalizeWorkforceToolName(event.Source) == "team_list" {
		m.workforceTeams = map[string]BubbleREPLTeamStatus{}
	}
	for _, team := range event.Teams {
		team = normalizeWorkforceTeam(team)
		if team.TeamID == "" {
			continue
		}
		m.workforceTeams[team.TeamID] = team
		for _, agent := range team.Agents {
			agent = normalizeWorkforceAgent(agent)
			if agent.AgentID != "" {
				m.workforceAgents[agent.AgentID] = agent
			}
		}
	}
	for _, agent := range event.Agents {
		agent = normalizeWorkforceAgent(agent)
		if agent.AgentID != "" {
			m.workforceAgents[agent.AgentID] = agent
		}
	}
}

func (m bubbleREPLModel) activeWorkforceCounts() (int, int) {
	activeTeams := 0
	activeAgents := 0
	teamAgentIDs := map[string]bool{}
	for _, team := range m.workforceTeams {
		if isActiveWorkforceStatus(team.Status) {
			activeTeams++
		}
		teamActiveAgents := 0
		for _, agent := range team.Agents {
			if agent.AgentID != "" {
				teamAgentIDs[agent.AgentID] = true
			}
			if isActiveWorkforceStatus(agent.Status) {
				teamActiveAgents++
			}
		}
		if teamActiveAgents > 0 {
			activeAgents += teamActiveAgents
		} else if isActiveWorkforceStatus(team.Status) && team.AgentCount > 0 {
			activeAgents += team.AgentCount
		}
	}
	for _, agent := range m.workforceAgents {
		if agent.AgentID != "" && teamAgentIDs[agent.AgentID] {
			continue
		}
		if isActiveWorkforceStatus(agent.Status) {
			activeAgents++
		}
	}
	return activeTeams, activeAgents
}

func (m bubbleREPLModel) workforceFooterLines() []string {
	teams := m.sortedWorkforceTeams()
	agents := m.sortedStandaloneWorkforceAgents()
	var activeTeams []BubbleREPLTeamStatus
	for _, team := range teams {
		if isActiveWorkforceStatus(team.Status) {
			activeTeams = append(activeTeams, team)
		}
	}
	var activeAgents []BubbleREPLAgentStatus
	for _, agent := range agents {
		if isActiveWorkforceStatus(agent.Status) {
			activeAgents = append(activeAgents, agent)
		}
	}
	if len(activeTeams) == 0 && len(activeAgents) == 0 {
		return nil
	}
	var lines []string
	for i, team := range activeTeams {
		if i >= 2 {
			lines = append(lines, workforceStatusStyle.Render(fmt.Sprintf("... %d more active teams", len(activeTeams)-i)))
			break
		}
		lines = append(lines, workforceStatusStyle.Render(formatWorkforceTeamFooter(team)))
		shownAgents := 0
		for _, agent := range team.Agents {
			if !isActiveWorkforceStatus(agent.Status) {
				continue
			}
			if shownAgents >= 3 {
				break
			}
			lines = append(lines, workforceStatusStyle.Render("agent "+workforceAgentFooterLabel(agent)))
			shownAgents++
		}
	}
	if len(activeAgents) > 0 {
		names := make([]string, 0, min(3, len(activeAgents)))
		for i, agent := range activeAgents {
			if i >= 3 {
				break
			}
			names = append(names, workforceAgentFooterLabel(agent))
		}
		suffix := ""
		if len(activeAgents) > len(names) {
			suffix = fmt.Sprintf(" +%d", len(activeAgents)-len(names))
		}
		lines = append(lines, workforceStatusStyle.Render(fmt.Sprintf("agents working %d · %s%s", len(activeAgents), strings.Join(names, ", "), suffix)))
		for i, agent := range activeAgents {
			if i >= 3 {
				break
			}
			lines = append(lines, workforceStatusStyle.Render("agent "+workforceAgentFooterLabel(agent)))
		}
	}
	return lines
}

func (m bubbleREPLModel) liveWorkforceView() string {
	teams := m.sortedWorkforceTeams()
	agents := m.sortedStandaloneWorkforceAgents()
	var visibleTeams []BubbleREPLTeamStatus
	for _, team := range teams {
		team = normalizeWorkforceTeam(team)
		if team.TeamID != "" {
			visibleTeams = append(visibleTeams, team)
		}
	}
	var visibleAgents []BubbleREPLAgentStatus
	for _, agent := range agents {
		agent = normalizeWorkforceAgent(agent)
		if agent.AgentID != "" {
			visibleAgents = append(visibleAgents, agent)
		}
	}
	if len(visibleTeams) == 0 && len(visibleAgents) == 0 {
		return ""
	}
	width := max(24, m.width-4)
	lineBudget := m.liveWorkforceLineBudget()
	var lines []string
	appendLine := func(line string) bool {
		if lineBudget > 0 && len(lines) >= lineBudget {
			return false
		}
		lines = append(lines, line)
		return true
	}
	if !appendLine(workforceHeaderStyle.Render("Team progress")) {
		return ""
	}
	hidden := 0
	for i, team := range visibleTeams {
		if i >= 3 {
			if !appendLine(workforceStatusStyle.Render(fmt.Sprintf("... %d more teams", len(visibleTeams)-i))) {
				hidden++
			}
			break
		}
		if !appendLine(fitLine("  "+formatLiveWorkforceTeamLine(team, width-2), width)) {
			hidden += 1 + len(team.Agents)
			break
		}
		for j, agent := range team.Agents {
			agent = normalizeWorkforceAgent(agent)
			if j >= 5 {
				if !appendLine(workforceAgentStyle.Render(fmt.Sprintf("    ... %d more lanes", len(team.Agents)-j))) {
					hidden++
				}
				break
			}
			for _, line := range renderLiveWorkforceAgentBlock(agent, m.frame, width) {
				if !appendLine(line) {
					hidden++
					break
				}
			}
			if lineBudget > 0 && len(lines) >= lineBudget {
				hidden += len(team.Agents) - j - 1
				break
			}
		}
	}
	if len(visibleAgents) > 0 && (lineBudget <= 0 || len(lines) < lineBudget) {
		if !appendLine(workforceStatusStyle.Render(fmt.Sprintf("  standalone agents %d", len(visibleAgents)))) {
			hidden++
		}
		for i, agent := range visibleAgents {
			if i >= 4 {
				if !appendLine(workforceAgentStyle.Render(fmt.Sprintf("    ... %d more agents", len(visibleAgents)-i))) {
					hidden++
				}
				break
			}
			for _, line := range renderLiveWorkforceAgentBlock(agent, m.frame, width) {
				if !appendLine(line) {
					hidden++
					break
				}
			}
			if lineBudget > 0 && len(lines) >= lineBudget {
				hidden += len(visibleAgents) - i - 1
				break
			}
		}
	}
	if hidden > 0 && len(lines) > 0 {
		lines[len(lines)-1] = workforceAgentStyle.Render(fitLine(fmt.Sprintf("  ... %d hidden by panel size", hidden), width))
	}
	return strings.Join(lines, "\n")
}

func (m bubbleREPLModel) liveWorkforceLineBudget() int {
	if m.height <= 0 {
		return 16
	}
	budget := m.height / 3
	if budget < 8 {
		budget = 8
	}
	if budget > 18 {
		budget = 18
	}
	return budget
}

func (m bubbleREPLModel) sortedWorkforceTeams() []BubbleREPLTeamStatus {
	if len(m.workforceTeams) == 0 {
		return nil
	}
	teams := make([]BubbleREPLTeamStatus, 0, len(m.workforceTeams))
	for _, team := range m.workforceTeams {
		teams = append(teams, normalizeWorkforceTeam(team))
	}
	sort.SliceStable(teams, func(i, j int) bool {
		iActive := isActiveWorkforceStatus(teams[i].Status)
		jActive := isActiveWorkforceStatus(teams[j].Status)
		if iActive != jActive {
			return iActive
		}
		return teams[i].TeamID < teams[j].TeamID
	})
	return teams
}

func (m bubbleREPLModel) sortedStandaloneWorkforceAgents() []BubbleREPLAgentStatus {
	if len(m.workforceAgents) == 0 {
		return nil
	}
	teamAgentIDs := map[string]bool{}
	for _, team := range m.workforceTeams {
		for _, agent := range team.Agents {
			if agent.AgentID != "" {
				teamAgentIDs[agent.AgentID] = true
			}
		}
	}
	agents := make([]BubbleREPLAgentStatus, 0, len(m.workforceAgents))
	for _, agent := range m.workforceAgents {
		agent = normalizeWorkforceAgent(agent)
		if agent.AgentID == "" || teamAgentIDs[agent.AgentID] {
			continue
		}
		agents = append(agents, agent)
	}
	sort.SliceStable(agents, func(i, j int) bool {
		iActive := isActiveWorkforceStatus(agents[i].Status)
		jActive := isActiveWorkforceStatus(agents[j].Status)
		if iActive != jActive {
			return iActive
		}
		return agents[i].AgentID < agents[j].AgentID
	})
	return agents
}

func (m bubbleREPLModel) hasStreamingAssistant() bool {
	return m.streamingAssistantIndex() >= 0
}

func (m bubbleREPLModel) streamingAssistantIndex() int {
	for i := len(m.history) - 1; i >= 0; i-- {
		entry := m.history[i]
		if entry.Role == "assistant" && entry.Streaming {
			return i
		}
		if entry.Role == "user" {
			break
		}
	}
	return -1
}

func (m bubbleREPLModel) streamingAssistantContentEmpty() bool {
	idx := m.streamingAssistantIndex()
	return idx >= 0 && strings.TrimSpace(m.history[idx].Content) == ""
}

func (m *bubbleREPLModel) mergeStreamingAssistantOutput(output string) {
	idx := m.streamingAssistantIndex()
	if idx < 0 {
		return
	}
	output = strings.TrimRight(output, "\n")
	if strings.TrimSpace(output) == "" {
		return
	}
	current := strings.TrimRight(m.history[idx].Content, "\n")
	if strings.TrimSpace(current) == "" {
		m.history[idx].Content = output
		return
	}
	if current == output || strings.Contains(current, output) {
		return
	}
	if strings.HasPrefix(output, current) || strings.Contains(output, current) {
		m.history[idx].Content = output
		return
	}
	m.history[idx].Content = current + "\n" + output
}

func (m *bubbleREPLModel) updateTokenSpeed(speed BubbleREPLTokenSpeed) {
	if speed.OutputTokens == 0 && speed.TokensPerSecond == 0 && speed.PromptProcessingTime == 0 && speed.TimeToFirstToken == 0 && speed.DecodeTime == 0 {
		m.llmOutputTokens = 0
		m.llmTokenSpeed = 0
		m.llmPromptTime = 0
		m.llmTTFT = 0
		m.llmDecodeTime = 0
		if idx := m.streamingAssistantIndex(); idx >= 0 {
			m.history[idx].OutputTokens = 0
			m.history[idx].TokenSpeed = 0
			m.history[idx].PromptTime = 0
			m.history[idx].TTFT = 0
			m.history[idx].DecodeTime = 0
		}
		return
	}
	if speed.OutputTokens > 0 {
		m.llmOutputTokens = speed.OutputTokens
	}
	if speed.TokensPerSecond > 0 {
		m.llmTokenSpeed = speed.TokensPerSecond
	}
	if speed.PromptProcessingTime > 0 {
		m.llmPromptTime = speed.PromptProcessingTime
	}
	if speed.TimeToFirstToken > 0 {
		m.llmTTFT = speed.TimeToFirstToken
	}
	if speed.DecodeTime > 0 {
		m.llmDecodeTime = speed.DecodeTime
	}
	if idx := m.streamingAssistantIndex(); idx >= 0 {
		m.history[idx].OutputTokens = m.llmOutputTokens
		m.history[idx].TokenSpeed = m.llmTokenSpeed
		m.history[idx].PromptTime = m.llmPromptTime
		m.history[idx].TTFT = m.llmTTFT
		m.history[idx].DecodeTime = m.llmDecodeTime
	}
}

func (m *bubbleREPLModel) removeEmptyStreamingAssistant() {
	idx := m.streamingAssistantIndex()
	if idx < 0 || strings.TrimSpace(m.history[idx].Content) != "" {
		return
	}
	m.history = append(m.history[:idx], m.history[idx+1:]...)
	if m.turnSummaryIndex == idx {
		m.turnSummaryIndex = -1
	} else if m.turnSummaryIndex > idx {
		m.turnSummaryIndex--
	}
}

func (m *bubbleREPLModel) updateContextWindow(contextWindow BubbleREPLContextWindow) {
	if contextWindow.Used > 0 || contextWindow.Max > 0 {
		m.ctxUsed = contextWindow.Used
	}
	if contextWindow.Max > 0 {
		m.ctxMax = contextWindow.Max
	}
}

func (m *bubbleREPLModel) updateSuperpowerStatus(status *runtimepkg.SuperpowerPublicStatus) {
	if status == nil {
		return
	}
	copy := *status
	m.superpowerStatus = &copy
}

func (m bubbleREPLModel) superpowerFooterLine() string {
	if m.superpowerStatus == nil || !m.superpowerStatus.Active {
		return ""
	}
	label := strings.TrimSpace(m.superpowerStatus.Skill)
	if label == "" {
		label = "active"
	}
	state := "gate active"
	switch m.superpowerStatus.Status {
	case runtimepkg.SuperpowerStatusAwaitingUserReview:
		state = "awaiting review"
	case runtimepkg.SuperpowerStatusCleared:
		state = "cleared"
	}
	return label + " · " + state
}

func (m *bubbleREPLModel) updateProviderInfo(info *BubbleREPLProviderInfo) {
	if info == nil {
		return
	}
	if strings.TrimSpace(info.Model) != "" {
		m.cfg.Model = strings.TrimSpace(info.Model)
	}
	if strings.TrimSpace(info.Provider) != "" {
		m.cfg.Provider = strings.TrimSpace(info.Provider)
	}
	m.cfg.ProviderHealth = strings.TrimSpace(info.ProviderHealth)
	m.cfg.ProviderError = strings.TrimSpace(info.ProviderError)
	if info.ContextMax > 0 {
		m.ctxMax = info.ContextMax
		m.cfg.ContextMax = info.ContextMax
	}
}

func (m *bubbleREPLModel) finishStreamingAssistant(duration time.Duration, finish string) {
	idx := m.streamingAssistantIndex()
	if idx < 0 {
		return
	}
	m.history[idx].Streaming = false
	m.history[idx].Duration = duration
	m.history[idx].OutputTokens = m.llmOutputTokens
	m.history[idx].TokenSpeed = m.llmTokenSpeed
	m.history[idx].PromptTime = m.llmPromptTime
	m.history[idx].TTFT = m.llmTTFT
	m.history[idx].DecodeTime = m.llmDecodeTime
	m.history[idx].ChangedFiles = append([]string(nil), m.turnChangedFiles...)
	m.history[idx].ChangedStats = append([]changedFileSummary(nil), m.turnChangedStats...)
	m.turnSummaryIndex = idx
	if finish != "" {
		m.history[idx].Finish = finish
	}
}

func (m *bubbleREPLModel) scrollBy(delta int) {
	m.scroll += delta
	m.clampScroll()
	m.followTail = m.isScrolledToBottom()
}

func (m *bubbleREPLModel) scrollAfterHistoryChange() {
	if m.followTail {
		m.scrollToBottom()
		return
	}
	m.clampScroll()
}

func (m *bubbleREPLModel) scrollToBottom() {
	lines := len(m.historyLines())
	visible := m.visibleHistoryLines()
	m.scroll = lines - visible
	if m.scroll < 0 {
		m.scroll = 0
	}
	m.followTail = true
}

func (m *bubbleREPLModel) clampScroll() {
	lines := len(m.historyLines())
	visible := m.visibleHistoryLines()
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

func (m bubbleREPLModel) isScrolledToBottom() bool {
	lines := len(m.historyLines())
	visible := m.visibleHistoryLines()
	maxScroll := lines - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	return m.scroll >= maxScroll
}

func (m bubbleREPLModel) visibleHistoryLines() int {
	visible := m.height - m.staticChromeHeight()
	if status := m.activeMainContentStatus(); status != "" {
		visible -= renderedLineHeight(status) + 1
	}
	if workforce := m.liveWorkforceView(); workforce != "" {
		visible -= renderedLineHeight(workforce) + 1
	}
	if visible < 1 {
		return 1
	}
	return visible
}

func (m bubbleREPLModel) staticChromeHeight() int {
	// View renders the startup/header banner, then a newline, then the history,
	// then a newline before the footer. Use the actual rendered heights instead
	// of a fixed constant so the conversation viewport cannot extend underneath
	// the header/banner or footer when either grows.
	return renderedLineHeight(m.header()) + 1 + renderedLineHeight(m.footer()) + 1
}

func renderedLineHeight(s string) int {
	if s == "" {
		return 0
	}
	return lipgloss.Height(s)
}

func visibleHistoryLines(height int) int {
	visible := height - 10
	if visible < 1 {
		return 1
	}
	return visible
}

var (
	appStyle                      = lipgloss.NewStyle().Foreground(lipgloss.Color("#F1F3F5"))
	titleStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#F1F3F5"))
	mutedStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8"))
	accentStyle                   = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	robotBodyPixelStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	robotDarkPixelStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#050505"))
	promptBandStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#F6F6F6"))
	responseStyle                 = lipgloss.NewStyle().Foreground(lipgloss.Color("#F3F4F8"))
	streamBulletStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	doneBulletStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8"))
	errorStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	ruleStyle                     = lipgloss.NewStyle().Foreground(lipgloss.Color("#9B9B9B"))
	inputStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#F4F5F8"))
	slashSuggestionHelpStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	slashSuggestionStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9CDD6"))
	slashSuggestionSelectedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	queueHeaderStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	queueItemStyle                = lipgloss.NewStyle().Foreground(lipgloss.Color("#D8DEE9"))
	statusArrowStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	sessionFooterStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	providerStatusStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	providerDoneStatusStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	superpowerStatusStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	contextOKStyle                = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	contextWarnStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	contextDangerStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	guideLabelStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	guideCommandStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	markdownHeadingStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	markdownBulletStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	markdownNumberedStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5E8B0"))
	markdownTaskPendingStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	markdownTaskDoneStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	markdownQuoteStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8")).Italic(true)
	markdownCodeStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#A7F3D0"))
	markdownCodeHeaderStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	markdownCodeKeywordStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	markdownCodeStringStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5E8B0"))
	markdownCodeCommentStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8")).Italic(true)
	markdownCodeNumberStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	toolStyle                     = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolHeaderStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneHeaderStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneDetailStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneBodyStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneMetaStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolErrorHeaderStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	toolHeaderDetailStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolSectionHeaderStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolParallelStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolParallelDoneStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	todoSummaryLineStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	todoPendingLineStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	todoActiveLineStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	todoDoneLineStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	todoMetaLineStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	todoTipLineStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	workforceStatusStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#BAE6FD"))
	workforceHeaderStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	workforceAgentStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9CDD6"))
	askToolHeaderStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	askToolHeaderAltStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	askToolStyle                  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	askToolAltStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	diffAddStyle                  = lipgloss.NewStyle().Foreground(lipgloss.Color("#B9FBC0")).Background(lipgloss.Color("#123D24"))
	diffRemoveStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD6D6")).Background(lipgloss.Color("#4A1518"))
	diffAddBgColor                = lipgloss.Color("#123D24")
	diffRemoveBgColor             = lipgloss.Color("#4A1518")
	diffMetaStyle                 = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	diffContextStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashPromptLineStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashMetaLineStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashSuccessLineStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashErrorLineStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	bashOutputLineStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashMutedLineStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	compactDiffMetaStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	compactDiffContextStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	changedFileSummaryHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#F0D166"))
	changedFileSummaryLineStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5E8B0"))
	changedFileSummaryAddStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#00A847"))
	changedFileSummaryRemoveStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#D01B1B"))
)

func renderUserBlock(entry bubbleEntry, contentWidth int, bandWidth int) []string {
	content := strings.TrimRight(entry.Content, "\n")
	if looksLikeMarkdownContent(content) {
		content = markdownDisplayContent(content)
	}
	wrapped := wrapText(content, max(1, contentWidth))
	if len(wrapped) == 0 {
		return nil
	}
	lines := make([]string, 0, len(wrapped)+1)
	for i, line := range wrapped {
		prefix := "  "
		if i == 0 {
			prefix = "› "
		}
		lines = append(lines, promptBandStyle.Width(max(1, bandWidth)).Render(prefix+line))
	}
	lines = append(lines, "")
	return lines
}

func renderAssistantBlock(entry bubbleEntry, width int) []string {
	return renderAssistantBlockWithFrame(entry, width, 0)
}

func renderAssistantBlockWithFrame(entry bubbleEntry, width int, frame int) []string {
	content := normalizeAssistantDisplayContent(entry.Content)
	if content == "" {
		if entry.Streaming && entry.Finish == "" {
			return []string{
				assistantBullet(entry, frame) + " " + animatedPhaseLabel("Thinking", frame),
				"",
			}
		}
		return nil
	}
	if looksLikeCodeReviewDiff(content) {
		entry.Content = content
		return renderCodeReviewDiffBlockWithFrame(entry, width, frame)
	}
	markdownFormatted := looksLikeMarkdownContent(content)
	if markdownFormatted {
		content = markdownDisplayContent(content)
	}
	entry.Content = content
	var lines []string
	statusRenderedFirst := entry.Streaming && entry.Finish == ""
	if statusRenderedFirst {
		lines = append(lines, renderAssistantStreamingStatusLine(entry, frame))
		lines = append(lines, "")
	}
	contentWidth := max(1, width-2)
	wrapped := wrapAssistantDisplaySegments(entry, content, contentWidth, frame, markdownFormatted)
	for i, line := range wrapped {
		if i == 0 && !statusRenderedFirst {
			lines = append(lines, assistantBullet(entry, frame)+" "+line)
			continue
		}
		lines = append(lines, renderAssistantDisplayLineWithPrefix("  ", line))
	}
	lines = append(lines, "")
	if entry.Streaming {
		if entry.Finish != "" {
			lines = append(lines, providerDoneStatusStyle.Render("* Done ("+entry.Finish+")"+assistantSpeedSuffix(entry)))
		}
	} else if entry.Finish != "" {
		lines = append(lines, mutedStyle.Render("* Done ("+entry.Finish+") for "+formatCookedDuration(entry.Duration)+assistantSpeedSuffix(entry)))
	} else {
		lines = append(lines, mutedStyle.Render("* Cooked for "+formatCookedDuration(entry.Duration)+assistantSpeedSuffix(entry)))
	}
	lines = append(lines, renderTurnPreviewImages(entry.PreviewImages, width)...)
	lines = append(lines, renderChangedFilesSummary(entry.ChangedFiles, entry.ChangedStats, width)...)
	lines = append(lines, "")
	return lines
}

func renderAssistantTextLine(line string) string {
	return renderAssistantTextLineWithMarkdown(line, true)
}

func renderAssistantTextLineWithMarkdown(line string, markdownFormatted bool) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return responseStyle.Render(line)
	}
	if markdownFormatted {
		if styled, ok := renderMarkdownDisplayStyledLine(line); ok {
			return styled
		}
	}
	if isGuideLabelLine(trimmed) {
		return guideLabelStyle.Render(line)
	}
	if containsSlashCommand(trimmed) {
		return guideCommandStyle.Render(line)
	}
	return responseStyle.Render(line)
}

func wrapAssistantDisplaySegments(entry bubbleEntry, content string, width int, frame int, markdownFormatted bool) []string {
	if width <= 0 {
		width = 80
	}
	trimmedRunes := []rune(content)
	trimDelta := len([]rune(entry.Content)) - len(trimmedRunes)
	freshStart := max(0, entry.RevealStart-trimDelta)
	freshEnd := max(freshStart, entry.RevealEnd-trimDelta)
	freshAge := frame - entry.RevealFrame
	animateFresh := entry.Streaming && entry.Finish == "" && freshEnd > freshStart && freshAge >= 0 && freshAge < assistantRevealAnimationFrames()

	var out []string
	position := 0
	for _, paragraph := range strings.Split(content, "\n") {
		paragraphRunes := []rune(paragraph)
		if len(paragraphRunes) == 0 {
			out = append(out, "")
			position++
			continue
		}
		for len(paragraphRunes) > width {
			cut := width
			for i := width; i > 0; i-- {
				if paragraphRunes[i-1] == ' ' || paragraphRunes[i-1] == '\t' {
					cut = i
					break
				}
			}
			out = append(out, renderAssistantDisplayRunes(paragraphRunes[:cut], position, freshStart, freshEnd, animateFresh, freshAge, markdownFormatted))
			position += cut
			paragraphRunes = []rune(strings.TrimLeft(string(paragraphRunes[cut:]), " \t"))
		}
		out = append(out, renderAssistantDisplayRunes(paragraphRunes, position, freshStart, freshEnd, animateFresh, freshAge, markdownFormatted))
		position += len(paragraphRunes) + 1
	}
	return out
}

func renderAssistantDisplayRunes(runes []rune, lineStart int, freshStart int, freshEnd int, animateFresh bool, freshAge int, markdownFormatted bool) string {
	if len(runes) == 0 {
		return ""
	}
	line := string(runes)
	if !animateFresh || freshEnd <= lineStart || freshStart >= lineStart+len(runes) {
		return renderAssistantTextLineWithMarkdown(line, markdownFormatted)
	}
	trimmed := strings.TrimSpace(line)
	baseStyle := responseStyle
	if markdownFormatted {
		if styled, ok := markdownDisplayBaseStyle(line); ok {
			baseStyle = styled
		}
	}
	if isGuideLabelLine(trimmed) {
		baseStyle = guideLabelStyle
	} else if containsSlashCommand(trimmed) {
		baseStyle = guideCommandStyle
	}
	var b strings.Builder
	segmentStart := 0
	segmentFresh := lineStart >= freshStart && lineStart < freshEnd
	for i, r := range runes {
		fresh := lineStart+i >= freshStart && lineStart+i < freshEnd
		if i == 0 {
			segmentFresh = fresh
		} else if fresh != segmentFresh {
			writeAssistantDisplaySegment(&b, string(runes[segmentStart:i]), segmentFresh, freshAge, baseStyle)
			segmentStart = i
			segmentFresh = fresh
		}
		_ = r
	}
	writeAssistantDisplaySegment(&b, string(runes[segmentStart:]), segmentFresh, freshAge, baseStyle)
	return b.String()
}

func writeAssistantDisplaySegment(b *strings.Builder, text string, fresh bool, freshAge int, baseStyle lipgloss.Style) {
	if text == "" {
		return
	}
	if !fresh {
		b.WriteString(baseStyle.Render(text))
		return
	}
	b.WriteString(assistantRevealStyle(freshAge).Render(text))
}

func renderAssistantDisplayLineWithPrefix(prefix string, renderedLine string) string {
	if renderedLine == "" {
		return responseStyle.Render(prefix)
	}
	return responseStyle.Render(prefix) + renderedLine
}

func assistantRevealAnimationFrames() int {
	return 6
}

func assistantRevealStyle(age int) lipgloss.Style {
	if age < 0 {
		age = 0
	}
	palette := []lipgloss.Color{"#7A8799", "#9BA8B8", "#BFD1E5", "#D7E8FF", "#EAF4FF", "#F7FBFF"}
	idx := age
	if idx >= len(palette) {
		idx = len(palette) - 1
	}
	style := lipgloss.NewStyle().Foreground(palette[idx])
	if age <= 1 {
		style = style.Faint(true).Italic(true)
	} else if age <= 3 {
		style = style.Italic(true)
	}
	return style
}

func renderAssistantStreamingStatusLine(entry bubbleEntry, frame int) string {
	return assistantBullet(entry, frame) + " " + animatedPhaseLabel("Writing", frame) + assistantSpeedSuffix(entry)
}

func isGuideLabelLine(line string) bool {
	switch strings.TrimSuffix(line, ":") {
	case "Guide", "Next", "Tips", "Recommended answers":
		return true
	default:
		return false
	}
}

func containsSlashCommand(line string) bool {
	for _, field := range strings.Fields(line) {
		token := strings.Trim(field, " \t\r\n.,;:()[]{}<>\"'")
		if len(token) > 1 && strings.HasPrefix(token, "/") {
			return true
		}
	}
	return false
}

func looksLikeMarkdownContent(content string) bool {
	content = strings.ReplaceAll(strings.TrimRight(content, "\r\n"), "\r\n", "\n")
	if strings.TrimSpace(content) == "" {
		return false
	}
	inFence := false
	for _, raw := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			return true
		}
		if inFence {
			continue
		}
		if markdownHeadingText(trimmed) != "" || isMarkdownRuleSource(trimmed) {
			return true
		}
		if strings.HasPrefix(trimmed, ">") {
			return true
		}
		if _, ok := markdownTaskItem(trimmed); ok {
			return true
		}
		if _, ok := markdownBulletItem(trimmed); ok {
			return true
		}
		if hasMarkdownInlineEmphasis(trimmed) {
			return true
		}
	}
	return false
}

func hasMarkdownInlineEmphasis(text string) bool {
	if strings.Contains(text, "`") || strings.Contains(text, "**") || strings.Contains(text, "__") {
		return true
	}
	if strings.Contains(text, "](") && strings.Contains(text, "[") {
		return true
	}
	return false
}

func markdownDisplayContent(content string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	out := make([]string, 0, len(lines))
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			// Fenced code blocks should render as colored code, not as a visible
			// "Code (lang)" banner. The fence language is useful for future
			// highlighters, but the compact TUI display keeps the code itself as
			// the only visible content.
			inFence = !inFence
			continue
		}
		if inFence {
			if line == "" {
				out = append(out, "│")
			} else {
				out = append(out, "│ "+line)
			}
			continue
		}
		out = append(out, markdownDisplayLine(line))
	}
	return strings.Join(out, "\n")
}

func markdownDisplayLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}
	if heading := markdownHeadingText(trimmed); heading != "" {
		return heading
	}
	if isMarkdownRuleSource(trimmed) {
		return "────────────────────────"
	}
	if strings.HasPrefix(trimmed, ">") {
		quote := strings.TrimSpace(strings.TrimLeft(trimmed, ">"))
		return "│ " + stripMarkdownInlineEmphasis(quote)
	}
	if item, ok := markdownTaskItem(trimmed); ok {
		return item
	}
	if item, ok := markdownBulletItem(trimmed); ok {
		return item
	}
	return stripMarkdownInlineEmphasis(line)
}

func markdownHeadingText(trimmed string) string {
	count := 0
	for count < len(trimmed) && trimmed[count] == '#' {
		count++
	}
	if count == 0 || count > 6 || count >= len(trimmed) || trimmed[count] != ' ' {
		return ""
	}
	return stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[count:]))
}

func markdownTaskItem(trimmed string) (string, bool) {
	if len(trimmed) < 6 {
		return "", false
	}
	marker := trimmed[:2]
	if marker != "- " && marker != "* " && marker != "+ " {
		return "", false
	}
	box := strings.ToLower(trimmed[2:5])
	if box != "[ ]" && box != "[x]" {
		return "", false
	}
	symbol := "☐"
	if box == "[x]" {
		symbol = "☑"
	}
	return symbol + " " + stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[5:])), true
}

func markdownBulletItem(trimmed string) (string, bool) {
	if len(trimmed) >= 3 {
		marker := trimmed[:2]
		if marker == "- " || marker == "* " || marker == "+ " {
			return "• " + stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[2:])), true
		}
	}
	for i, r := range trimmed {
		if r < '0' || r > '9' {
			if i > 0 && i+1 < len(trimmed) && trimmed[i] == '.' && trimmed[i+1] == ' ' {
				return trimmed[:i+2] + stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[i+2:])), true
			}
			break
		}
	}
	return "", false
}

func stripMarkdownInlineEmphasis(text string) string {
	replacer := strings.NewReplacer("**", "", "__", "", "`", "")
	return replacer.Replace(text)
}

func isMarkdownRuleSource(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	first := trimmed[0]
	if first != '-' && first != '*' && first != '_' {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != first && trimmed[i] != ' ' {
			return false
		}
	}
	return true
}

func isMarkdownRuleLine(trimmed string) bool {
	if trimmed == "" {
		return false
	}
	for _, r := range trimmed {
		if r != '─' {
			return false
		}
	}
	return true
}

func isMarkdownCodeDisplayLine(trimmed string) bool {
	return trimmed == "Code" || strings.HasPrefix(trimmed, "Code (") || strings.HasPrefix(trimmed, "│")
}

func isMarkdownCodeAddedLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "│ +") && !strings.HasPrefix(trimmed, "│ +++")
}

func isMarkdownCodeRemovedLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "│ -") && !strings.HasPrefix(trimmed, "│ ---")
}

func markdownDisplayBaseStyle(line string) (lipgloss.Style, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return responseStyle, false
	}
	switch {
	case isMarkdownRuleLine(trimmed):
		return ruleStyle, true
	case isMarkdownCodeAddedLine(trimmed):
		return diffAddStyle, true
	case isMarkdownCodeRemovedLine(trimmed):
		return diffRemoveStyle, true
	case trimmed == "Code" || strings.HasPrefix(trimmed, "Code (") || trimmed == "┄" || strings.HasPrefix(trimmed, "┄ "):
		return markdownCodeHeaderStyle, true
	case strings.HasPrefix(trimmed, "│"):
		return markdownQuoteStyle, true
	case strings.HasPrefix(trimmed, "  "):
		return markdownCodeStyle, true
	case strings.HasPrefix(trimmed, "● ") || looksLikeMarkdownDisplayHeading(trimmed):
		return markdownHeadingStyle, true
	case strings.HasPrefix(trimmed, "• "):
		return markdownBulletStyle, true
	case strings.HasPrefix(trimmed, "☐ "):
		return markdownTaskPendingStyle, true
	case strings.HasPrefix(trimmed, "☑ "):
		return markdownTaskDoneStyle, true
	case isMarkdownNumberedDisplayLine(trimmed):
		return markdownNumberedStyle, true
	default:
		return responseStyle, false
	}
}

func renderMarkdownDisplayStyledLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "│") && !isMarkdownCodeAddedLine(trimmed) && !isMarkdownCodeRemovedLine(trimmed) {
		return renderMarkdownCodeLine(line), true
	}
	style, ok := markdownDisplayBaseStyle(line)
	if !ok {
		return "", false
	}
	return style.Render(line), true
}

func renderMarkdownCodeLine(line string) string {
	idx := strings.Index(line, "│")
	if idx < 0 {
		return markdownCodeStyle.Render(line)
	}
	prefix := line[:idx] + "│"
	rest := line[idx+len("│"):]
	leading := ""
	for len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
		leading += rest[:1]
		rest = rest[1:]
	}
	return markdownCodeHeaderStyle.Render(prefix) + markdownCodeStyle.Render(leading) + syntaxColorMarkdownCode(rest)
}

func syntaxColorMarkdownCode(code string) string {
	if code == "" {
		return markdownCodeStyle.Render(code)
	}
	goKeywords := map[string]bool{
		"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
		"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true,
		"goto": true, "if": true, "import": true, "interface": true, "map": true, "package": true,
		"range": true, "return": true, "select": true, "struct": true, "switch": true, "type": true, "var": true,
		"nil": true, "true": true, "false": true,
	}
	var b strings.Builder
	for i := 0; i < len(code); {
		if strings.HasPrefix(code[i:], "//") {
			b.WriteString(markdownCodeCommentStyle.Render(code[i:]))
			break
		}
		ch := code[i]
		if ch == '"' || ch == '\'' || ch == '`' {
			end := i + 1
			escaped := false
			for end < len(code) {
				c := code[end]
				end++
				if escaped {
					escaped = false
					continue
				}
				if c == '\\' && ch != '`' {
					escaped = true
					continue
				}
				if c == ch {
					break
				}
			}
			b.WriteString(markdownCodeStringStyle.Render(code[i:end]))
			i = end
			continue
		}
		if isASCIIIdentStart(ch) {
			end := i + 1
			for end < len(code) && isASCIIIdentPart(code[end]) {
				end++
			}
			word := code[i:end]
			if goKeywords[word] {
				b.WriteString(markdownCodeKeywordStyle.Render(word))
			} else {
				b.WriteString(markdownCodeStyle.Render(word))
			}
			i = end
			continue
		}
		if ch >= '0' && ch <= '9' {
			end := i + 1
			for end < len(code) && ((code[end] >= '0' && code[end] <= '9') || code[end] == '.') {
				end++
			}
			b.WriteString(markdownCodeNumberStyle.Render(code[i:end]))
			i = end
			continue
		}
		b.WriteString(markdownCodeStyle.Render(code[i : i+1]))
		i++
	}
	return b.String()
}

func isASCIIIdentStart(ch byte) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '_'
}

func isASCIIIdentPart(ch byte) bool {
	return isASCIIIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func renderMarkdownToolDisplayLine(line string) string {
	if styled, ok := renderMarkdownDisplayStyledLine(line); ok {
		return styled
	}
	return toolDoneBodyStyle.Render(line)
}

func isMarkdownNumberedDisplayLine(trimmed string) bool {
	idx := 0
	for idx < len(trimmed) && trimmed[idx] >= '0' && trimmed[idx] <= '9' {
		idx++
	}
	return idx > 0 && idx+1 < len(trimmed) && trimmed[idx] == '.' && trimmed[idx+1] == ' '
}

func looksLikeMarkdownDisplayHeading(trimmed string) bool {
	if trimmed == "" || strings.ContainsAny(trimmed, "\t") {
		return false
	}
	if strings.HasPrefix(trimmed, "• ") || strings.HasPrefix(trimmed, "☐ ") || strings.HasPrefix(trimmed, "☑ ") || strings.HasPrefix(trimmed, "│") {
		return false
	}
	if isMarkdownRuleLine(trimmed) || isMarkdownNumberedDisplayLine(trimmed) || strings.HasPrefix(trimmed, "Code") {
		return false
	}
	words := strings.Fields(trimmed)
	return len(words) <= 6 && len([]rune(trimmed)) <= 72
}

func normalizeAssistantDisplayContent(content string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	return strings.TrimLeft(content, " \t\r\n")
}

func assistantBullet(entry bubbleEntry, frame int) string {
	return doneBulletStyle.Render("●")
}

func assistantBulletFrame(frame int) string {
	return "●"
}

func renderCodeReviewDiffBlock(entry bubbleEntry, width int) []string {
	return renderCodeReviewDiffBlockWithFrame(entry, width, 0)
}

func renderCodeReviewDiffBlockWithFrame(entry bubbleEntry, width int, frame int) []string {
	var lines []string
	statusRenderedFirst := entry.Streaming && entry.Finish == ""
	if statusRenderedFirst {
		lines = append(lines, renderAssistantStreamingStatusLine(entry, frame))
		lines = append(lines, "")
		lines = append(lines, renderAssistantTextLine("  Code changes"))
	} else {
		lines = append(lines, assistantBullet(entry, frame)+responseStyle.Render(" Code changes"))
	}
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
			lines = append(lines, providerDoneStatusStyle.Render("* Done ("+entry.Finish+")"+assistantSpeedSuffix(entry)))
		}
	} else if entry.Finish != "" {
		lines = append(lines, mutedStyle.Render("* Done ("+entry.Finish+") for "+formatCookedDuration(entry.Duration)+assistantSpeedSuffix(entry)))
	} else {
		lines = append(lines, mutedStyle.Render("* Cooked for "+formatCookedDuration(entry.Duration)+assistantSpeedSuffix(entry)))
	}
	lines = append(lines, renderChangedFilesSummary(entry.ChangedFiles, entry.ChangedStats, width)...)
	lines = append(lines, "")
	return lines
}

func renderTurnPreviewImages(paths []string, width int) []string {
	paths = uniqueStrings(paths)
	if len(paths) == 0 {
		return nil
	}
	path := strings.TrimSpace(paths[0])
	if path == "" {
		return nil
	}
	var lines []string
	lineWidth := max(20, width-2)
	lines = append(lines, changedFileSummaryHeaderStyle.Width(lineWidth).Render("  browser preview:"))
	if preview := renderSmallImagePreview(path, 32, 10); len(preview) > 0 {
		for _, line := range preview {
			lines = append(lines, responseStyle.Render("  ")+line)
		}
	}
	lines = append(lines, changedFileSummaryLineStyle.Render("  image asset: "+shortenMiddle(path, max(8, lineWidth-15))))
	return lines
}

func renderChangedFilesSummary(files []string, stats []changedFileSummary, width int) []string {
	stats = normalizeChangedFileSummaries(stats, files)
	if len(stats) == 0 {
		return nil
	}
	label := "files changed"
	if len(stats) == 1 {
		label = "file changed"
	}
	lineWidth := max(20, width-2)
	lines := []string{changedFileSummaryHeaderStyle.Width(lineWidth).Render(fmt.Sprintf("  %s:", label))}
	for _, stat := range stats {
		lines = append(lines, renderChangedFileSummaryLine(stat, lineWidth))
	}
	return lines
}

func renderChangedFileSummaryLine(stat changedFileSummary, width int) string {
	width = max(20, width)
	addText := fmt.Sprintf("  +%d", stat.Added)
	removeText := fmt.Sprintf(" -%d", stat.Removed)
	pathWidth := max(8, width-2-utf8Runes(addText)-utf8Runes(removeText))
	pathText := "  " + shortenMiddle(stat.Path, pathWidth)
	visibleWidth := utf8Runes(pathText) + utf8Runes(addText) + utf8Runes(removeText)
	padding := strings.Repeat(" ", max(0, width-visibleWidth))
	return changedFileSummaryLineStyle.Render(pathText) +
		changedFileSummaryAddStyle.Render(addText) +
		changedFileSummaryRemoveStyle.Render(removeText) +
		changedFileSummaryLineStyle.Render(padding)
}

func renderCodeReviewDiffLine(line string, width int) string {
	line = fitLine(line, width)
	display := "  " + line
	lineWidth := max(1, width+2)
	switch {
	case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "@@") || isDiffMetaPrefix(line):
		return diffMetaStyle.Render(display)
	case strings.HasPrefix(line, "+"):
		return diffAddStyle.Width(lineWidth).Render(display)
	case strings.HasPrefix(line, "-"):
		return diffRemoveStyle.Width(lineWidth).Render(display)
	default:
		return diffContextStyle.Render(display)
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

func renderToolBlock(entry bubbleEntry, width int, showOutput bool) []string {
	return renderToolBlockWithFrame(entry, width, showOutput, 0)
}

func renderToolSectionWithFrame(entries []bubbleEntry, width int, showOutput bool, frame int) []string {
	if len(entries) == 0 {
		return nil
	}
	innerWidth := max(20, width-2)
	lines := []string{renderToolLoopAggregateRow(entries, innerWidth, frame)}
	if !showOutput {
		lines = append(lines, renderCollapsedTodoToolRows(entries, innerWidth, frame)...)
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

func renderCollapsedTodoToolRows(entries []bubbleEntry, width int, frame int) []string {
	var lines []string
	todoIndex := 0
	todoTotal := 0
	for _, entry := range entries {
		if isTodoToolName(entry.ToolName) {
			todoTotal++
		}
	}
	for _, entry := range entries {
		if !isTodoToolName(entry.ToolName) {
			continue
		}
		todoIndex++
		block := trimTrailingBlankLines(renderToolBlockRowWithFrame(entry, max(20, width-2), false, frame, todoIndex, todoTotal))
		for _, line := range block {
			lines = append(lines, "  "+line)
		}
	}
	return lines
}

type toolEntryGroup struct {
	Entries   []bubbleEntry
	Exploring bool
}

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
	return detail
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
	line := ""
	if summary.Status == "running" {
		line = glyph + " " + defaultString(summary.Phase, "Tools") + status
		if len(parts) > 0 {
			line += "  ·  " + strings.Join(parts, "  ·  ")
		}
		if summary.Detail != "" {
			line += "  ·  " + summary.Detail
		}
		return fitLine(runningToolCallRevealText(line, frame), max(1, width))
	}
	line = glyphStyle.Render(glyph) + " " + nameStyle.Render(label) + metaStyle.Render(status)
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

func groupToolEntries(entries []bubbleEntry) []toolEntryGroup {
	groups := make([]toolEntryGroup, 0, len(entries))
	exploring := make([]bubbleEntry, 0)
	flushExploring := func() {
		if len(exploring) == 0 {
			return
		}
		group := make([]bubbleEntry, len(exploring))
		copy(group, exploring)
		groups = append(groups, toolEntryGroup{Entries: group, Exploring: true})
		exploring = exploring[:0]
	}
	for _, entry := range entries {
		if isExplorationToolName(entry.ToolName) {
			exploring = append(exploring, entry)
			continue
		}
		flushExploring()
		groups = append(groups, toolEntryGroup{Entries: []bubbleEntry{entry}})
	}
	flushExploring()
	return groups
}

func renderToolGroupWithFrame(group toolEntryGroup, width int, showOutput bool, frame int, index int, total int) []string {
	if len(group.Entries) == 0 {
		return nil
	}
	if group.Exploring {
		return renderExploringToolGroupWithFrame(group.Entries, width, showOutput, frame, index, total)
	}
	return renderToolBlockRowWithFrame(group.Entries[0], width, showOutput, frame, index, total)
}

func renderToolSectionHeader(entries []bubbleEntry, groups []toolEntryGroup, frame int) string {
	label := toolSectionHeader(entries, groups)
	if label == "" {
		return ""
	}
	header := toolSectionHeaderStyle.Render(label)
	stats := make([]string, 0, 3)
	if phase := toolSectionRunningPhase(entries); phase != "" {
		stats = append(stats, animatedPhaseLabel(phase, frame))
	}
	stats = append(stats, toolSectionStatusParts(entries, frame)...)
	if len(stats) == 0 {
		return header
	}
	return header + mutedStyle.Render("  ·  ") + strings.Join(stats, mutedStyle.Render("  ·  "))
}

func toolSectionHeader(entries []bubbleEntry, groups []toolEntryGroup) string {
	if len(groups) <= 1 {
		return ""
	}
	if len(groups) != len(entries) {
		label := "Steps"
		if len(groups) == 1 {
			label = "Step"
		}
		return fmt.Sprintf("%s  %d", label, len(groups))
	}
	label := "Tools"
	if len(entries) == 1 {
		label = "Tool"
	}
	return fmt.Sprintf("%s  %d", label, len(entries))
}

func toolSectionStatusParts(entries []bubbleEntry, frame int) []string {
	running := 0
	failed := 0
	for _, entry := range entries {
		if entry.Running {
			running++
		}
		if entry.IsError {
			failed++
		}
	}
	parts := make([]string, 0, 2)
	if running > 0 {
		parts = append(parts, toolRunningStatusStyle(frame).Render(fmt.Sprintf("%d running", running)))
	}
	if failed > 0 {
		parts = append(parts, toolErrorHeaderStyle.Render(fmt.Sprintf("%d failed", failed)))
	}
	return parts
}

func toolSectionRunningPhase(entries []bubbleEntry) string {
	phase := ""
	for _, entry := range entries {
		if entry.Role != "tool" || !entry.Running {
			continue
		}
		next := toolPhaseLabel(entry.ToolName)
		if phase == "" {
			phase = next
			continue
		}
		if phase != next {
			return "Working"
		}
	}
	return phase
}

func trimTrailingBlankLines(lines []string) []string {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return lines[:end]
}

func renderToolBlockWithFrame(entry bubbleEntry, width int, showOutput bool, frame int) []string {
	return renderToolBlockRowWithFrame(entry, width, showOutput, frame, 0, 0)
}

func renderExploringToolGroupWithFrame(entries []bubbleEntry, width int, showOutput bool, frame int, index int, total int) []string {
	running := 0
	failed := 0
	for _, entry := range entries {
		if entry.Running {
			running++
		}
		if entry.IsError {
			failed++
		}
	}
	glyph := "◆"
	glyphStyle := toolDoneHeaderStyle
	nameText := toolDoneHeaderStyle.Render("Exploring")
	statusStyle := toolDoneMetaStyle
	detailStyle := toolDoneDetailStyle
	status := ""
	if failed > 0 {
		glyphStyle = toolErrorHeaderStyle
		nameText = toolErrorHeaderStyle.Render("Exploring")
		statusStyle = toolErrorHeaderStyle
		detailStyle = toolErrorHeaderStyle
		status = " error"
	} else if running > 0 {
		glyphStyle = toolHeaderStyle
		nameText = animatedToolName("Exploring", frame, true)
		statusStyle = toolHeaderStyle
		detailStyle = toolHeaderDetailStyle
		status = " running"
	}
	header := ""
	if running > 0 && failed == 0 {
		header = glyph + " Exploring" + status
		if meta := exploringGroupMeta(entries, index, total); meta != "" {
			header += "  ·  " + meta
		}
		if detail := exploringGroupDetail(entries); detail != "" {
			header += " " + detail
		}
		header = runningToolCallRevealText(header, frame)
	} else {
		header = glyphStyle.Render(glyph) + " " + nameText + statusStyle.Render(status)
		if meta := exploringGroupMeta(entries, index, total); meta != "" {
			header += mutedStyle.Render("  ·  " + meta)
		}
		if detail := exploringGroupDetail(entries); detail != "" {
			header += detailStyle.Render(" " + detail)
		}
	}
	lines := []string{header}
	if showOutput {
		innerWidth := max(20, width-2)
		for idx, entry := range entries {
			block := trimTrailingBlankLines(renderToolBlockRowWithFrame(entry, innerWidth, showOutput, frame, idx+1, len(entries)))
			for _, line := range block {
				lines = append(lines, "  "+line)
			}
		}
	}
	lines = append(lines, "")
	return lines
}

func exploringGroupMeta(entries []bubbleEntry, index int, total int) string {
	parts := make([]string, 0, 2)
	if index > 0 && total > 1 {
		parts = append(parts, fmt.Sprintf("%d/%d", index, total))
	}
	parts = append(parts, fmt.Sprintf("%d tools", len(entries)))
	return strings.Join(parts, "  ·  ")
}

func exploringGroupDetail(entries []bubbleEntry) string {
	labels := make([]string, 0, min(3, len(entries)))
	for _, entry := range entries {
		label := explorationToolDetail(entry)
		if label != "" {
			labels = append(labels, label)
		}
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
	return detail
}

func explorationToolDetail(entry bubbleEntry) string {
	name := displayToolName(entry.ToolName)
	if detail := toolHeaderDetail(entry.ToolName, entry); detail != "" {
		return strings.TrimSpace(name + " " + detail)
	}
	return name
}

func isExplorationToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "read_mcp_resource", "list_mcp_resources",
		"grep_search", "glob_search", "web_search", "tool_search", "grep", "glob", "search":
		return true
	default:
		return false
	}
}

func renderToolBlockRowWithFrame(entry bubbleEntry, width int, showOutput bool, frame int, index int, total int) []string {
	rawName := defaultString(entry.ToolName, "tool")
	name := displayToolName(rawName)
	askWaiting := entry.Running && isAskUserQuestionTool(rawName)
	glyph := "◆"
	nameText := toolDoneHeaderStyle.Render(name)
	statusStyle := toolDoneMetaStyle
	glyphStyle := toolDoneHeaderStyle
	detailStyle := toolDoneDetailStyle
	metaStyle := toolDoneMetaStyle
	status := ""
	if entry.IsError {
		nameText = toolErrorHeaderStyle.Render(name)
		statusStyle = toolErrorHeaderStyle
		glyphStyle = toolErrorHeaderStyle
		detailStyle = toolErrorHeaderStyle
		metaStyle = toolErrorHeaderStyle
		status = " error"
	} else if entry.Running {
		nameText = animatedToolName(name, frame, true)
		statusStyle = toolHeaderStyle
		glyphStyle = toolHeaderStyle
		detailStyle = toolHeaderDetailStyle
		metaStyle = mutedStyle
		status = " running"
		if isBashToolName(rawName) {
			nameText = animatedToolName("Executing", frame, true)
		}
		if askWaiting {
			nameText = askUserQuestionHeaderStyle(frame).Render(name)
			glyphStyle = askUserQuestionHeaderStyle(frame)
			detailStyle = askUserQuestionHeaderStyle(frame)
			status += "  " + askUserQuestionWaitLabel(frame)
		}
	}
	header := ""
	if entry.Running && !entry.IsError && !askWaiting {
		label := name
		if isBashToolName(rawName) {
			label = "Executing"
		}
		header = glyph + " " + label + status
		if detail := toolHeaderDetail(rawName, entry); detail != "" {
			header += " " + detail
		}
		if meta := toolHeaderMeta(entry, index, total); meta != "" {
			header += "  ·  " + meta
		}
		if !showOutput && toolDetailsHiddenInCollapsedRow(entry) {
			header += "  ·  ctrl+o details"
		}
		header = runningToolCallRevealText(header, frame)
	} else {
		header = glyphStyle.Render(glyph) + " " + nameText + statusStyle.Render(status)
		if detail := toolHeaderDetail(rawName, entry); detail != "" && !askWaiting {
			header += detailStyle.Render(" " + detail)
		}
		if meta := toolHeaderMeta(entry, index, total); meta != "" {
			header += metaStyle.Render("  ·  " + meta)
		}
		if !showOutput && toolDetailsHiddenInCollapsedRow(entry) {
			header += mutedStyle.Render("  ·  ctrl+o details")
		}
	}
	header = fitLine(header, max(1, width))
	lines := []string{header}
	if entry.Running && isBashToolName(rawName) {
		lines = append(lines, "")
		return lines
	}
	contentWidth := max(1, width-2)
	for _, line := range preparedToolOutputDisplayLines(entry, showOutput, frame, contentWidth) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		rendered := "  " + line
		if entry.IsError {
			lines = append(lines, errorStyle.Render(rendered))
		} else if askWaiting {
			lines = append(lines, askUserQuestionLineStyle(frame).Render(rendered))
		} else if isFileChangeTool(name) {
			lines = append(lines, renderToolDiffLine(rendered, !showOutput, width))
		} else if isBashToolName(rawName) {
			lines = append(lines, renderBashToolLine(rendered, width))
		} else if isTodoToolName(rawName) {
			lines = append(lines, renderTodoToolLine(rendered))
		} else if isMarkdownToolOutputEntry(entry) {
			lines = append(lines, responseStyle.Render("  ")+renderMarkdownToolDisplayLine(line))
		} else if !entry.Running {
			lines = append(lines, toolDoneBodyStyle.Render(rendered))
		} else {
			lines = append(lines, toolStyle.Render(rendered))
		}
	}
	lines = append(lines, "")
	return lines
}

func isBashToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bash", "run_shell_command", "shell", "powershell":
		return true
	default:
		return false
	}
}

func renderBashToolLine(line string, width int) string {
	line = fitLine(line, max(1, width))
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "$ "):
		return bashPromptLineStyle.Render(line)
	case strings.HasPrefix(trimmed, "exit "), strings.Contains(trimmed, " · "), strings.HasPrefix(trimmed, "background pid "), strings.HasPrefix(trimmed, "output saved "):
		return bashMetaLineStyle.Render(line)
	case strings.HasPrefix(trimmed, "no output"), strings.HasPrefix(trimmed, "running"):
		return bashMutedLineStyle.Render(line)
	default:
		return bashOutputLineStyle.Render(line)
	}
}

func isTodoToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "todowrite", "todo_write", "todos", "todo":
		return true
	default:
		return false
	}
}

func renderTodoToolLine(line string) string {
	return todoToolLineStyle(line).Render(line)
}

func todoToolLineStyle(line string) lipgloss.Style {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "todos updated"):
		return todoSummaryLineStyle
	case strings.HasPrefix(trimmed, "✓ "):
		return todoDoneLineStyle
	case strings.HasPrefix(trimmed, "◆ "):
		return todoActiveLineStyle
	case strings.HasPrefix(trimmed, "○ "):
		return todoPendingLineStyle
	case strings.HasPrefix(trimmed, "previous saved state:"):
		return todoMetaLineStyle
	case strings.HasPrefix(trimmed, "tip:"):
		return todoTipLineStyle
	default:
		return toolStyle
	}
}

func toolHeaderMeta(entry bubbleEntry, index int, total int) string {
	var parts []string
	if index > 0 && total > 1 {
		parts = append(parts, fmt.Sprintf("%d/%d", index, total))
	}
	if entry.IsError {
		parts = append(parts, "failed")
	}
	if !entry.Running && isBashToolName(entry.ToolName) {
		if parsed, ok := parseJSONMap(entry.Content); ok {
			if status := bashStatusMeta(parsed); status != "" {
				parts = append(parts, status)
			}
		}
	}
	if entry.Duration > 0 && !entry.Running {
		parts = append(parts, formatCookedDuration(entry.Duration))
	}
	return strings.Join(parts, "  ·  ")
}

func animatedToolName(name string, frame int, running bool) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "tool"
	}
	if running {
		return runningToolCallRevealText(name, frame)
	}
	return gradientText(name, 1, []lipgloss.Color{"#E3C75F"})
}

func runningToolCallRevealText(text string, frame int) string {
	return revealText(text, frame, runningRevealPalette())
}

func revealText(text string, frame int, palette []lipgloss.Color) string {
	if len(palette) == 0 || text == "" {
		return text
	}
	runes := []rune(text)
	stripeWidth := len(palette)
	cycle := max(1, len(runes)+stripeWidth)
	center := positiveMod(frame, cycle) - stripeWidth/2
	var b strings.Builder
	for i, r := range runes {
		idx := i - center
		if idx < 0 || idx >= stripeWidth {
			idx = 0
		}
		b.WriteString(lipgloss.NewStyle().Foreground(palette[idx]).Render(string(r)))
	}
	return b.String()
}

func runningRevealPalette() []lipgloss.Color {
	// Terminal adaptation of the referenced CSS reveal:
	// light gray text, bright white center, light gray text, swept left-to-right by frame.
	return []lipgloss.Color{
		"#999999",
		"#B3B3B3",
		"#D9D9D9",
		"#FFFFFF",
		"#D9D9D9",
		"#B3B3B3",
		"#999999",
	}
}

func gradientText(text string, offset int, palette []lipgloss.Color) string {
	if len(palette) == 0 {
		return text
	}
	var b strings.Builder
	for i, r := range []rune(text) {
		color := palette[positiveMod(i+offset, len(palette))]
		b.WriteString(lipgloss.NewStyle().Foreground(color).Render(string(r)))
	}
	return b.String()
}

func toolHeaderDetail(rawName string, entry bubbleEntry) string {
	token := strings.ToLower(strings.TrimSpace(rawName))
	input, _ := parseJSONMap(entry.ToolInput)
	output, _ := parseJSONMap(entry.Content)
	switch token {
	case "read_file", "read":
		return compactToolHeaderPath(firstToolHeaderString(input, output, "path", "filePath", "file_path"))
	case "write_file", "write", "create_file", "edit_file", "edit", "notebook_edit":
		return compactToolHeaderPath(firstToolHeaderString(input, output, "path", "filePath", "file_path"))
	case "grep_search", "grep":
		return firstToolHeaderString(input, output, "pattern", "query")
	case "glob_search", "glob":
		return firstToolHeaderString(input, output, "pattern", "path")
	case "web_fetch", "fetch_url", "fetch":
		return firstToolHeaderString(input, output, "url")
	case "web_search", "tool_search", "search":
		return firstToolHeaderString(input, output, "query", "pattern")
	case "bash", "run_shell_command", "shell", "powershell":
		if command := bashCommandForDisplay(output, entry.ToolInput); command != "" {
			return "$ " + command
		}
	case "todo_write", "todowrite", "todo":
		if count := toolHeaderTodoCount(input, output); count > 0 {
			return fmt.Sprintf("%d tasks", count)
		}
	case "ask_user_question", "askuserquestion":
		return firstToolHeaderString(input, output, "question")
	case "team_create", "team_get", "team_status", "team_list", "teamstatus", "teamcreate", "teamget", "teamlist":
		return firstToolHeaderString(input, output, "teamName", "team_name", "name", "teamID", "team_id")
	case "video":
		return videoToolHeaderDetail(input, output, entry.Running)
	case "agent", "task_create":
		return firstToolHeaderString(input, output, "name", "task", "objective", "description")
	}
	return ""
}

func toolRunningStatusStyle(frame int) lipgloss.Style {
	palette := runningRevealPalette()
	return lipgloss.NewStyle().Foreground(palette[positiveMod(frame+3, len(palette))])
}

func firstToolHeaderString(input, output map[string]interface{}, keys ...string) string {
	for _, source := range []map[string]interface{}{input, output} {
		if source == nil {
			continue
		}
		if value := firstStringField(source, keys...); strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func compactToolHeaderPath(value string) string {
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	if value == "" {
		return ""
	}
	if idx := strings.LastIndexAny(value, `/\`); idx >= 0 && idx+1 < len(value) {
		value = value[idx+1:]
	}
	return value
}

func toolHeaderTodoCount(input, output map[string]interface{}) int {
	for _, source := range []map[string]interface{}{input, output} {
		if source == nil {
			continue
		}
		if todos := arrayField(source, "todos", "newTodos", "new_todos"); len(todos) > 0 {
			return len(todos)
		}
	}
	return 0
}

func isBrowserPreviewToolName(name string) bool {
	token := strings.ToLower(strings.TrimSpace(name))
	return token == "browser_screenshot"
}

func (m *bubbleREPLModel) recordPreviewImagesFromToolEntry(entry bubbleEntry) {
	if entry.Running || entry.IsError || !isBrowserPreviewToolName(entry.ToolName) {
		return
	}
	for _, path := range entry.ImagePaths {
		path = strings.TrimSpace(path)
		if path == "" || containsString(m.turnPreviewImages, path) {
			continue
		}
		m.turnPreviewImages = append(m.turnPreviewImages, path)
	}
	m.applyTurnChangedFilesToSummary()
}

func changedFilesFromToolEntry(entry bubbleEntry) []string {
	return changedFilePathsFromSummaries(changedFileSummariesFromToolEntry(entry))
}

func changedFileSummariesFromToolEntry(entry bubbleEntry) []changedFileSummary {
	token := strings.ToLower(strings.TrimSpace(entry.ToolName))
	input, _ := parseJSONMap(entry.ToolInput)
	output, _ := parseJSONMap(entry.Content)
	var stats []changedFileSummary
	stats = appendChangedFileSummaryFields(stats, output, "changedFiles", "changed_files", "filesChanged", "files_changed", "fileChanges", "file_changes")
	stats = appendChangedFileSummaryFields(stats, input, "changedFiles", "changed_files", "filesChanged", "files_changed", "fileChanges", "file_changes")
	if isFileMutationToolName(token) {
		stats = appendChangedFileSummaryFields(stats, output, "files", "file", "modifiedFiles", "modified_files", "createdFiles", "created_files", "updatedFiles", "updated_files", "writtenFiles", "written_files")
		stats = appendChangedFileSummaryFields(stats, input, "files", "file", "modifiedFiles", "modified_files", "createdFiles", "created_files", "updatedFiles", "updated_files", "writtenFiles", "written_files")
		if path := firstToolHeaderString(input, output, "path", "filePath", "file_path", "filename", "filepath"); path != "" {
			added, removed := changedLineTotals(output)
			if added == 0 && removed == 0 {
				added, removed = changedLineTotals(input)
			}
			if !changedFileSummaryHasLineStats(stats, path) {
				stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: path, Added: added, Removed: removed})
			}
		}
	}
	return normalizeChangedFileSummaries(stats, nil)
}

func appendChangedFileSummaryFields(stats []changedFileSummary, source map[string]interface{}, names ...string) []changedFileSummary {
	if source == nil {
		return stats
	}
	for _, name := range names {
		raw, ok := source[name]
		if !ok {
			continue
		}
		stats = appendChangedFileSummaryValue(stats, raw)
	}
	if gitDiff, ok := source["gitDiff"].(map[string]interface{}); ok {
		stats = appendChangedFileSummaryFields(stats, gitDiff, "changedFiles", "changed_files", "filesChanged", "files_changed", "files")
	}
	return stats
}

func appendChangedFileSummaryValue(stats []changedFileSummary, raw interface{}) []changedFileSummary {
	switch typed := raw.(type) {
	case []interface{}:
		for _, item := range typed {
			stats = appendChangedFileSummaryValue(stats, item)
		}
	case []string:
		for _, item := range typed {
			stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: item})
		}
	case string:
		stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: typed})
	case map[string]interface{}:
		if path := changedFilePathFromMap(typed); path != "" {
			added, removed := changedLineTotals(typed)
			stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: path, Added: added, Removed: removed})
		}
		stats = appendChangedFileSummaryFields(stats, typed, "changedFiles", "changed_files", "filesChanged", "files_changed", "fileChanges", "file_changes")
	}
	return stats
}

func changedFilePathFromMap(source map[string]interface{}) string {
	if source == nil {
		return ""
	}
	if path := firstStringField(source, "path", "filePath", "file_path", "filename", "filepath", "name"); path != "" {
		return path
	}
	if nested, ok := source["file"].(map[string]interface{}); ok {
		return firstStringField(nested, "path", "filePath", "file_path", "filename", "filepath", "name")
	}
	return ""
}

func changedFileSummaryHasLineStats(stats []changedFileSummary, path string) bool {
	path = normalizeChangedFilePath(path)
	if path == "" {
		return false
	}
	for _, stat := range stats {
		if normalizeChangedFilePath(stat.Path) == path && (stat.Added > 0 || stat.Removed > 0) {
			return true
		}
	}
	return false
}

func isFileMutationToolName(name string) bool {
	token := strings.ToLower(strings.TrimSpace(name))
	switch token {
	case "write_file", "write", "create_file", "edit_file", "edit", "notebook_edit", "apply_patch", "patch", "str_replace_editor", "str_replace_based_edit_tool":
		return true
	default:
		return strings.Contains(token, "write") ||
			strings.Contains(token, "edit") ||
			strings.Contains(token, "patch")
	}
}

func appendUniqueStrings(items []string, values ...string) []string {
	for _, value := range normalizeChangedFileList(values) {
		if !containsString(items, value) {
			items = append(items, value)
		}
	}
	return items
}

func mergeChangedFileSummaries(items []changedFileSummary, values ...changedFileSummary) []changedFileSummary {
	merged := make(map[string]changedFileSummary, len(items)+len(values))
	for _, item := range append(append([]changedFileSummary(nil), items...), values...) {
		path := normalizeChangedFilePath(item.Path)
		if path == "" {
			continue
		}
		current := merged[path]
		current.Path = path
		current.Added += max(0, item.Added)
		current.Removed += max(0, item.Removed)
		merged[path] = current
	}
	out := make([]changedFileSummary, 0, len(merged))
	for _, item := range merged {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

func normalizeChangedFileSummaries(stats []changedFileSummary, fallbackFiles []string) []changedFileSummary {
	var merged []changedFileSummary
	merged = mergeChangedFileSummaries(merged, stats...)
	for _, file := range normalizeChangedFileList(fallbackFiles) {
		merged = mergeChangedFileSummaries(merged, changedFileSummary{Path: file})
	}
	return merged
}

func changedFilePathsFromSummaries(stats []changedFileSummary) []string {
	paths := make([]string, 0, len(stats))
	for _, stat := range normalizeChangedFileSummaries(stats, nil) {
		paths = append(paths, stat.Path)
	}
	return paths
}

func changedLineTotals(source map[string]interface{}) (int, int) {
	if source == nil {
		return 0, 0
	}
	added := intField(source, "addedLines", "added_lines", "additions", "insertions")
	removed := intField(source, "removedLines", "removed_lines", "deletions", "deletes")
	if added == 0 && removed == 0 {
		added, removed = structuredPatchLineTotals(source)
	}
	if added == 0 && removed == 0 {
		if content := stringField(source, "content"); content != "" {
			added = countContentLines(content)
		}
	}
	return added, removed
}

func structuredPatchLineTotals(source map[string]interface{}) (int, int) {
	patch := arrayField(source, "structuredPatch", "structured_patch")
	if len(patch) == 0 {
		return 0, 0
	}
	added := 0
	removed := 0
	for _, rawHunk := range patch {
		hunk, _ := rawHunk.(map[string]interface{})
		if hunk == nil {
			continue
		}
		for _, line := range stringArrayField(hunk, "lines") {
			switch {
			case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
				continue
			case strings.HasPrefix(line, "+"):
				added++
			case strings.HasPrefix(line, "-"):
				removed++
			}
		}
	}
	return added, removed
}

func countContentLines(content string) int {
	content = strings.TrimRight(content, "\n")
	if content == "" {
		return 0
	}
	return len(strings.Split(content, "\n"))
}

func normalizeChangedFileList(files []string) []string {
	out := make([]string, 0, len(files))
	for _, file := range files {
		file = normalizeChangedFilePath(file)
		if file == "" || containsString(out, file) {
			continue
		}
		out = append(out, file)
	}
	sort.Strings(out)
	return out
}

func normalizeChangedFilePath(file string) string {
	file = strings.Trim(strings.TrimSpace(file), `"'`)
	if file == "" || file == "." || file == "/" {
		return ""
	}
	file = strings.ReplaceAll(file, "\\", "/")
	return file
}

func toolParallelLabel(entry bubbleEntry) string {
	if entry.ParallelIndex > 0 && entry.ParallelTotal > 1 {
		return fmt.Sprintf("parallel %d/%d", entry.ParallelIndex, entry.ParallelTotal)
	}
	return "parallel"
}

func animatedPhaseLabel(phase string, frame int) string {
	phase = strings.TrimSpace(phase)
	if phase == "" {
		phase = "Thinking"
	}
	return revealText(phase, frame, runningRevealPalette())
}

func toolPhaseLabel(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "read_mcp_resource", "list_mcp_resources":
		return "Exploring"
	case "grep_search", "glob_search", "web_search", "tool_search", "grep", "glob":
		return "Exploring"
	case "write_file", "edit_file", "notebook_edit", "todo_write", "write", "edit":
		return "Writing"
	case "agent", "task_create", "team_create", "autonomous", "automation", "mcp", "lsp", "skill":
		return "Exploring"
	case "video":
		return "Composing video"
	case "web_fetch":
		return "Fetching"
	case "bash", "powershell", "repl":
		return "Running"
	case "ask_user_question":
		return "Waiting"
	default:
		return "Working"
	}
}

func isAskUserQuestionTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "ask_user_question", "askuserquestion":
		return true
	default:
		return false
	}
}

func isFileChangeTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "write_file", "write", "edit_file", "edit":
		return true
	default:
		return false
	}
}

func renderToolDiffLine(line string, compact bool, width int) string {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "+++") || strings.HasPrefix(trimmed, "---") || strings.HasPrefix(trimmed, "@@"):
		if compact {
			return compactDiffMetaStyle.Width(max(1, width)).Render(line)
		}
		return diffMetaStyle.Render(line)
	case strings.HasPrefix(trimmed, "+"):
		if compact {
			return renderCompactDiffChangedLine(line, '+', max(1, width))
		}
		return diffAddStyle.Render(line)
	case strings.HasPrefix(trimmed, "-"):
		if compact {
			return renderCompactDiffChangedLine(line, '-', max(1, width))
		}
		return diffRemoveStyle.Render(line)
	default:
		if compact {
			return compactDiffContextStyle.Render(line)
		}
		return toolStyle.Render(line)
	}
}

func renderCompactDiffChangedLine(line string, kind byte, width int) string {
	gutterFg := lipgloss.Color("#18B35E")
	bg := diffAddBgColor
	if kind == '-' {
		gutterFg = lipgloss.Color("#E04C4C")
		bg = diffRemoveBgColor
	}
	prefix, code, ok := splitNumberedDiffCode(line)
	if !ok {
		return compactDiffRowStyle(gutterFg, bg, true).Width(max(1, width)).Render(line)
	}
	padding := strings.Repeat(" ", max(0, width-lipgloss.Width(line)))
	var out strings.Builder
	out.WriteString(compactDiffRowStyle(gutterFg, bg, true).Render(prefix))
	out.WriteString(renderCompactCodeSyntaxWithBackground(code, bg))
	if padding != "" {
		out.WriteString(compactDiffRowStyle(lipgloss.Color("#F3F4F8"), bg, false).Render(padding))
	}
	return out.String()
}

func splitNumberedDiffCode(line string) (string, string, bool) {
	pipe := strings.Index(line, "|")
	if pipe < 0 {
		return "", "", false
	}
	codeStart := pipe + 1
	if codeStart < len(line) && line[codeStart] == ' ' {
		codeStart++
	}
	return line[:codeStart], line[codeStart:], true
}

func compactDiffRowStyle(fg lipgloss.Color, bg lipgloss.Color, bold bool) lipgloss.Style {
	style := lipgloss.NewStyle().Foreground(fg).Background(bg)
	if bold {
		style = style.Bold(true)
	}
	return style
}

func renderCompactCodeSyntax(code string) string {
	return renderCompactCodeSyntaxWithBackground(code, "")
}

func renderCompactCodeSyntaxWithBackground(code string, bg lipgloss.Color) string {
	var out strings.Builder
	runes := []rune(code)
	for i := 0; i < len(runes); {
		ch := runes[i]
		if isCodeWhitespace(ch) {
			start := i
			for i < len(runes) && isCodeWhitespace(runes[i]) {
				i++
			}
			out.WriteString(compactSyntaxStyleWithBackground("#F3F4F8", bg, false, false).Render(string(runes[start:i])))
			continue
		}
		if ch == '/' && i+1 < len(runes) && runes[i+1] == '/' {
			out.WriteString(compactSyntaxStyleWithBackground("#9EA1A8", bg, false, true).Render(string(runes[i:])))
			break
		}
		if ch == '#' {
			out.WriteString(compactSyntaxStyleWithBackground("#9EA1A8", bg, false, true).Render(string(runes[i:])))
			break
		}
		if ch == '"' || ch == '\'' || ch == '`' {
			start := i
			quote := ch
			i++
			escaped := false
			for i < len(runes) {
				current := runes[i]
				i++
				if escaped {
					escaped = false
					continue
				}
				if current == '\\' && quote != '`' {
					escaped = true
					continue
				}
				if current == quote {
					break
				}
			}
			out.WriteString(compactSyntaxStyleWithBackground("#65D98A", bg, false, false).Render(string(runes[start:i])))
			continue
		}
		if isCodeDigit(ch) {
			start := i
			for i < len(runes) && (isCodeDigit(runes[i]) || runes[i] == '.' || runes[i] == '_' || isCodeAlpha(runes[i])) {
				i++
			}
			out.WriteString(compactSyntaxStyleWithBackground("#7DD3FC", bg, false, false).Render(string(runes[start:i])))
			continue
		}
		if isCodeIdentStart(ch) {
			start := i
			for i < len(runes) && isCodeIdentPart(runes[i]) {
				i++
			}
			token := string(runes[start:i])
			fg := "#E2A45C"
			bold := false
			if isCompactCodeKeyword(token) {
				fg = "#FF6B6B"
			} else if nextNonSpaceRune(runes, i) == '(' {
				fg = "#B778FF"
				bold = true
			}
			out.WriteString(compactSyntaxStyleWithBackground(fg, bg, bold, false).Render(token))
			continue
		}
		fg := "#C9CDD6"
		if strings.ContainsRune("=:+-*/%!<>|&.", ch) {
			fg = "#F59E0B"
		}
		out.WriteString(compactSyntaxStyleWithBackground(fg, bg, false, false).Render(string(ch)))
		i++
	}
	return out.String()
}

func compactSyntaxStyle(fg string, bold bool, italic bool) lipgloss.Style {
	return compactSyntaxStyleWithBackground(fg, "", bold, italic)
}

func compactSyntaxStyleWithBackground(fg string, bg lipgloss.Color, bold bool, italic bool) lipgloss.Style {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(fg))
	if bg != "" {
		style = style.Background(bg)
	}
	if bold {
		style = style.Bold(true)
	}
	if italic {
		style = style.Italic(true)
	}
	return style
}

func isCompactCodeKeyword(token string) bool {
	switch token {
	case "break", "case", "catch", "class", "const", "continue", "default", "defer", "do", "else", "enum", "export", "extends", "fallthrough", "finally", "for", "func", "function", "go", "if", "import", "interface", "let", "map", "package", "range", "return", "select", "struct", "switch", "type", "var", "while":
		return true
	default:
		return false
	}
}

func nextNonSpaceRune(runes []rune, start int) rune {
	for i := start; i < len(runes); i++ {
		if !isCodeWhitespace(runes[i]) {
			return runes[i]
		}
	}
	return 0
}

func isCodeWhitespace(ch rune) bool {
	return ch == ' ' || ch == '\t'
}

func isCodeDigit(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

func isCodeAlpha(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isCodeIdentStart(ch rune) bool {
	return isCodeAlpha(ch) || ch == '_'
}

func isCodeIdentPart(ch rune) bool {
	return isCodeIdentStart(ch) || isCodeDigit(ch)
}

func askUserQuestionWaitLabel(frame int) string {
	return "answer needed"
}

func askUserQuestionPromptCue(frame int) string {
	return "answer needed - type a choice below"
}

func askUserQuestionHeaderStyle(frame int) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(askUserQuestionGradientColor(frame))
}

func askUserQuestionLineStyle(frame int) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(askUserQuestionGradientColor(frame))
}

func askUserQuestionGradientColor(frame int) lipgloss.Color {
	palette := []lipgloss.Color{
		"#FDE68A",
		"#F3D96B",
		"#E3C75F",
		"#F8EFA6",
	}
	return palette[positiveMod(frame, len(palette))]
}

const toolOutputPreviewLineLimit = 8

func toolDetailsHiddenInCollapsedRow(entry bubbleEntry) bool {
	if entry.Role != "tool" || entry.Running || entry.IsError {
		return false
	}
	if len(entry.ImagePaths) > 0 && !isBrowserPreviewToolName(entry.ToolName) {
		return false
	}
	if strings.TrimSpace(entry.Content) == "" {
		return false
	}
	if isFileChangeTool(displayToolName(entry.ToolName)) || isBashToolName(entry.ToolName) || isTodoToolName(entry.ToolName) || isAskUserQuestionTool(entry.ToolName) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(entry.ToolName)) {
	case "video":
		return false
	}
	return true
}

func preparedToolOutputDisplayLines(entry bubbleEntry, showOutput bool, frame int, width int) []string {
	if !showOutput && toolDetailsHiddenInCollapsedRow(entry) {
		return nil
	}
	raw := toolOutputDisplayLines(entry, showOutput, frame)
	if len(raw) == 0 {
		return nil
	}
	if width <= 0 {
		width = 80
	}
	wrapped := make([]string, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) == "" {
			wrapped = append(wrapped, "")
			continue
		}
		wrapped = append(wrapped, wrapText(line, width)...)
	}
	if showOutput || len(wrapped) <= toolOutputPreviewLineLimit || entry.Running || entry.IsError || isFileChangeTool(displayToolName(entry.ToolName)) {
		return wrapped
	}
	hidden := len(wrapped) - toolOutputPreviewLineLimit
	result := append([]string{}, wrapped[:toolOutputPreviewLineLimit]...)
	result = append(result, fmt.Sprintf("... %d lines hidden (ctrl+o for details)", hidden))
	return result
}

func isMarkdownToolOutputEntry(entry bubbleEntry) bool {
	content := strings.TrimSpace(entry.Content)
	if content == "" {
		return false
	}
	if parsed, ok := parseJSONMap(content); ok {
		return strings.TrimSpace(markdownToolText(parsed)) != ""
	}
	return false
}

func toolOutputDisplayLines(entry bubbleEntry, showOutput bool, frame int) []string {
	if len(entry.ImagePaths) > 0 && !isBrowserPreviewToolName(entry.ToolName) {
		lines := make([]string, 0, len(entry.ImagePaths)*10+1)
		if strings.TrimSpace(entry.Content) != "" {
			lines = append(lines, "screenshot captured")
		}
		for _, path := range entry.ImagePaths {
			path = strings.TrimSpace(path)
			if path == "" {
				continue
			}
			preview := renderSmallImagePreview(path, 32, 10)
			if len(preview) > 0 {
				lines = append(lines, preview...)
			}
			lines = append(lines, "image asset: "+path)
		}
		if len(lines) > 0 {
			return lines
		}
	}
	content := strings.TrimSpace(entry.Content)
	if !showOutput {
		return hiddenToolDisplayLines(entry, content, frame)
	}
	if content == "" {
		if entry.Running && entry.ToolInput != "" {
			if isBashToolName(entry.ToolName) {
				return formatBashRunningToolLines(entry.ToolInput)
			}
			return []string{"running with " + summarizeToolInput(entry.ToolInput)}
		}
		if entry.Running {
			return []string{"running"}
		}
		return nil
	}
	if isBashToolName(entry.ToolName) && entry.Running {
		return formatBashRunningToolLines(entry.ToolInput)
	}
	if entry.IsError {
		if parsed, ok := parseJSONMap(content); ok {
			if lines := formatMarkdownToolOutput(parsed); len(lines) > 0 {
				return lines
			}
			if lines := formatGenericToolOutput(parsed); len(lines) > 0 {
				return lines
			}
		}
		return strings.Split(content, "\n")
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return strings.Split(content, "\n")
	}

	switch strings.ToLower(entry.ToolName) {
	case "team_create", "team_get", "team_list", "teamstatus", "teamcreate", "teamget", "teamlist", "autonomous", "automation", "agent":
		if lines := formatWorkforceToolOutput(entry.ToolName, content); len(lines) > 0 {
			return lines
		}
	case "todowrite", "todo_write", "todos":
		if lines := formatTodoToolOutput(parsed); len(lines) > 0 {
			return lines
		}
	case "ask_user_question", "askuserquestion":
		if lines := formatAskUserQuestionResult(parsed, entry.ToolInput); len(lines) > 0 {
			return lines
		}
	case "bash", "run_shell_command", "shell", "powershell":
		if lines := formatBashToolOutput(parsed, entry.ToolInput, true); len(lines) > 0 {
			return lines
		}
	case "video":
		if lines := formatVideoToolOutput(parsed, true); len(lines) > 0 {
			return lines
		}
	case "write_file", "write":
		input, _ := parseJSONMap(entry.ToolInput)
		if lines := formatWriteToolOutputWithInput(parsed, input, showOutput); len(lines) > 0 {
			return lines
		}
	case "edit_file", "edit":
		input, _ := parseJSONMap(entry.ToolInput)
		if lines := formatEditToolOutputWithInput(parsed, input, showOutput); len(lines) > 0 {
			return lines
		}
	case "read_file", "read":
		if lines := formatReadToolOutput(parsed); len(lines) > 0 {
			return lines
		}
	case "glob_search", "glob":
		if lines := formatCountToolOutput(parsed, "numFiles", "files"); len(lines) > 0 {
			return lines
		}
	case "grep_search", "grep":
		matches := intField(parsed, "numMatches", "num_matches")
		files := intField(parsed, "numFiles", "num_files")
		if matches > 0 || files > 0 {
			return []string{fmt.Sprintf("%d matches in %d files", matches, files)}
		}
	}

	if lines := formatMarkdownToolOutput(parsed); len(lines) > 0 {
		return lines
	}
	if lines := formatGenericToolOutput(parsed); len(lines) > 0 {
		return lines
	}
	return nil
}

func hiddenToolDisplayLines(entry bubbleEntry, content string, frame int) []string {
	switch strings.ToLower(strings.TrimSpace(entry.ToolName)) {
	case "bash", "run_shell_command", "shell", "powershell":
		if entry.Running {
			return formatBashRunningToolLines(entry.ToolInput)
		}
		if parsed, ok := parseJSONMap(content); ok {
			return formatBashToolOutput(parsed, entry.ToolInput, false)
		}
		return nil
	case "write_file", "write":
		if parsed, ok := parseJSONMap(content); ok {
			input, _ := parseJSONMap(entry.ToolInput)
			return formatWriteToolOutputWithInput(parsed, input, false)
		}
		return nil
	case "edit_file", "edit":
		if parsed, ok := parseJSONMap(content); ok {
			input, _ := parseJSONMap(entry.ToolInput)
			return formatEditToolOutputWithInput(parsed, input, false)
		}
		return nil
	case "todowrite", "todo_write", "todos", "todo":
		if entry.Running {
			if parsed, ok := parseJSONMap(entry.ToolInput); ok {
				return formatTodoToolOutput(parsed)
			}
			return nil
		}
		if parsed, ok := parseJSONMap(content); ok {
			return formatTodoToolOutput(parsed)
		}
		return nil
	case "video":
		if entry.Running {
			return formatVideoToolRunning(entry.ToolInput, frame)
		}
		if parsed, ok := parseJSONMap(content); ok {
			return formatVideoToolOutput(parsed, false)
		}
		return nil
	}
	if isAskUserQuestionTool(entry.ToolName) && entry.Running {
		lines := []string{askUserQuestionPromptCue(frame)}
		lines = append(lines, formatAskUserQuestionPrompt(entry.ToolInput)...)
		return lines
	}
	if parsed, ok := parseJSONMap(content); ok {
		if lines := formatMarkdownToolOutput(parsed); len(lines) > 0 {
			return lines
		}
		return formatGenericToolOutput(parsed)
	}
	if content != "" {
		return strings.Split(content, "\n")
	}
	return nil
}

func renderSmallImagePreview(path string, maxWidth, maxHeight int) []string {
	if maxWidth <= 0 {
		maxWidth = 32
	}
	if maxHeight <= 0 {
		maxHeight = 10
	}
	file, err := os.Open(strings.TrimSpace(path))
	if err != nil {
		return nil
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	outW := maxWidth
	if w < outW {
		outW = w
	}
	outH := max(1, (outW*h)/(w*2))
	if outH > maxHeight {
		outH = maxHeight
		outW = max(1, (outH*w*2)/h)
		if outW > maxWidth {
			outW = maxWidth
		}
	}
	if outW <= 0 || outH <= 0 {
		return nil
	}
	const ramp = " .:-=+*#%@"
	lines := make([]string, 0, outH+1)
	lines = append(lines, fmt.Sprintf("image preview (%dx%d):", w, h))
	for y := 0; y < outH; y++ {
		var line strings.Builder
		for x := 0; x < outW; x++ {
			sx := b.Min.X + (x*w)/outW
			sy := b.Min.Y + (y*h)/outH
			r, g, bl, _ := img.At(sx, sy).RGBA()
			luma := (299*int(r>>8) + 587*int(g>>8) + 114*int(bl>>8)) / 1000
			idx := (luma * (len(ramp) - 1)) / 255
			line.WriteByte(ramp[idx])
		}
		lines = append(lines, line.String())
	}
	return lines
}

func parseJSONMap(content string) (map[string]interface{}, bool) {
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &parsed); err != nil {
		return nil, false
	}
	return parsed, true
}

func askUserQuestionAnswer(content string) string {
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(stringField(parsed, "answer"))
}

func videoToolHeaderDetail(input, output map[string]interface{}, running bool) string {
	action := firstToolHeaderString(output, input, "action")
	if action == "" && running {
		action = "processing"
	}
	if status := firstToolHeaderString(output, input, "status"); status != "" && status != "complete" && status != "ready" {
		action = strings.TrimSpace(action + " " + status)
	}
	if outputPath := firstToolHeaderString(output, input, "output_path", "output"); outputPath != "" {
		return strings.TrimSpace(defaultString(action, "output") + " " + compactToolHeaderPath(outputPath))
	}
	if session := firstToolHeaderString(output, input, "session"); session != "" {
		return strings.TrimSpace(defaultString(action, "session") + " " + shortenMiddle(session, 36))
	}
	if objective := firstToolHeaderString(output, input, "objective", "prompt", "topic", "args"); objective != "" {
		return strings.TrimSpace(defaultString(action, "plan") + " " + shortenMiddle(objective, 48))
	}
	return action
}

func formatVideoToolRunning(input string, frame int) []string {
	parsed, _ := parseJSONMap(input)
	action := firstStringField(parsed, "action", "mode")
	if action == "" {
		action = "video"
	}
	lines := []string{"preparing without interrupting the current turn"}
	if target := firstStringField(parsed, "input_path", "url", "source_url", "video_url", "product_url", "objective", "prompt", "topic"); target != "" {
		lines = append(lines, "target: "+shortenMiddle(target, 96))
	}
	lines = append(lines, "stage: "+strings.ReplaceAll(action, "_", " "))
	return lines
}

func formatVideoToolOutput(parsed map[string]interface{}, showFull bool) []string {
	if !boolField(parsed, "ok") && firstStringField(parsed, "error") != "" {
		return []string{"error: " + firstStringField(parsed, "error")}
	}
	action := firstStringField(parsed, "action")
	status := firstStringField(parsed, "status")
	if action == "" && status == "" {
		return nil
	}
	lines := []string{strings.TrimSpace("video " + defaultString(action, "result") + " " + status)}
	if output := firstStringField(parsed, "output_path"); output != "" {
		lines = append(lines, "output: "+output)
	}
	if report := firstStringField(parsed, "report"); report != "" {
		lines = append(lines, "report: "+report)
	}
	if session := firstStringField(parsed, "session"); session != "" {
		lines = append(lines, "session: "+session)
	}
	if objective := firstStringField(parsed, "objective"); objective != "" && (action == "plan" || action == "status") {
		lines = append(lines, "objective: "+objective)
	}
	if width, height := intField(parsed, "target_width"), intField(parsed, "target_height"); width > 0 && height > 0 {
		lines = append(lines, fmt.Sprintf("target: %dx%d", width, height))
	}
	if action == "demo" && showFull {
		lines = append(lines, "demo assets:")
		if subtitle := firstStringField(parsed, "subtitle_path"); subtitle != "" {
			lines = append(lines, "  captions: "+subtitle)
		}
		if narration := firstStringField(parsed, "narration_path"); narration != "" {
			lines = append(lines, "  narration: "+narration)
		}
		lines = append(lines, fmt.Sprintf("  subtitles: burned=%t muxed=%t", boolField(parsed, "subtitles_burned"), boolField(parsed, "subtitle_track_muxed")))
		lines = append(lines, fmt.Sprintf("  audio: generated=%t muxed=%t", boolField(parsed, "audio_generated"), boolField(parsed, "audio_muxed")))
	}
	if method := firstStringField(parsed, "method"); method != "" {
		lines = append(lines, "method: "+strings.ReplaceAll(method, "_", " "))
	}
	if frames := intField(parsed, "frames_processed"); frames > 0 {
		detections := intField(parsed, "detections")
		lines = append(lines, fmt.Sprintf("tracking: %d frames  ·  %d detections", frames, detections))
	}
	if action == "demo" && showFull {
		focus := firstStringField(parsed, "focus_mode")
		zoomMode := firstStringField(parsed, "zoom_mode")
		fitMode := firstStringField(parsed, "fit_mode")
		if focus != "" || zoomMode != "" || fitMode != "" {
			lines = append(lines, "smooth reframe:")
			if focus != "" {
				lines = append(lines, "  focus: "+focus)
			}
			if zoomMode != "" || fitMode != "" {
				lines = append(lines, "  framing: zoom="+defaultString(zoomMode, "auto")+" fit="+defaultString(fitMode, "auto"))
			}
		}
		if tracking := mapField(parsed, "tracking"); len(tracking) > 0 {
			parts := []string{}
			for _, key := range []string{"subject_hits", "cursor_hits", "window_hits", "motion_hits"} {
				if value, ok := tracking[key]; ok {
					parts = append(parts, fmt.Sprintf("%s=%v", strings.TrimSuffix(key, "_hits"), value))
				}
			}
			if len(parts) > 0 {
				lines = append(lines, "  tracking: "+strings.Join(parts, "  ·  "))
			}
		}
		if zoom := mapField(parsed, "zoom"); len(zoom) > 0 {
			parts := []string{}
			for _, key := range []string{"min_zoom", "max_zoom", "avg_zoom"} {
				if value, ok := zoom[key]; ok {
					parts = append(parts, fmt.Sprintf("%s=%v", strings.TrimSuffix(key, "_zoom"), value))
				}
			}
			if len(parts) > 0 {
				lines = append(lines, "  zoom: "+strings.Join(parts, "  ·  "))
			}
		}
	}
	if script := strings.TrimSpace(firstStringField(parsed, "script")); script != "" {
		lines = append(lines, "script: "+shortenMiddle(script, 120))
	}
	warnings := stringArrayField(parsed, "warnings")
	if len(warnings) > 0 {
		lines = append(lines, fmt.Sprintf("warnings: %d", len(warnings)))
		if showFull {
			for _, warning := range warnings {
				lines = append(lines, "- "+warning)
			}
		}
	}
	if !showFull {
		if len(arrayField(parsed, "pipeline")) > 0 {
			lines = append(lines, fmt.Sprintf("pipeline: %d steps", len(arrayField(parsed, "pipeline"))))
		}
		return lines
	}
	for _, key := range []string{"subtitle_path", "narration_path", "video_dir", "planning_dir"} {
		if action == "demo" && (key == "subtitle_path" || key == "narration_path") {
			continue
		}
		if value := firstStringField(parsed, key); value != "" {
			lines = append(lines, strings.ReplaceAll(key, "_", " ")+": "+value)
		}
	}
	return lines
}

func formatTodoToolOutput(parsed map[string]interface{}) []string {
	todos := arrayField(parsed, "newTodos", "new_todos", "todos")
	oldTodos := arrayField(parsed, "oldTodos", "old_todos")
	if todos == nil {
		return nil
	}
	done, inProgress, pending := 0, 0, 0
	for _, todo := range todos {
		item, _ := todo.(map[string]interface{})
		switch stringField(item, "status") {
		case "completed":
			done++
		case "in_progress":
			inProgress++
		default:
			pending++
		}
	}
	lines := []string{fmt.Sprintf("todos updated  %d tasks  ○ %d  ◆ %d  ✓ %d", len(todos), pending, inProgress, done)}
	if len(oldTodos) > 0 {
		lines = append(lines, fmt.Sprintf("previous saved state: %d tasks", len(oldTodos)))
	}
	for _, todo := range todos {
		item, _ := todo.(map[string]interface{})
		content := defaultString(stringField(item, "content"), "?")
		icon := "○"
		switch stringField(item, "status") {
		case "completed":
			icon = "✓"
		case "in_progress":
			icon = "◆"
		}
		if active := strings.TrimSpace(stringField(item, "activeForm")); active != "" && icon == "◆" {
			lines = append(lines, icon+" "+content+"  ("+active+")")
			continue
		}
		lines = append(lines, icon+" "+content)
	}
	if boolField(parsed, "verificationNudgeNeeded", "verification_nudge_needed") {
		lines = append(lines, "tip: verification needed before final handoff")
	}
	return lines
}

func formatAskUserQuestionPrompt(input string) []string {
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(input)), &parsed); err != nil {
		if strings.TrimSpace(input) == "" {
			return nil
		}
		return []string{"? " + fitLine(strings.TrimSpace(input), 120)}
	}
	question := strings.TrimSpace(stringField(parsed, "question"))
	if question == "" {
		return nil
	}
	lines := []string{"? " + question}
	for i, option := range arrayField(parsed, "options") {
		label := strings.TrimSpace(fmt.Sprint(option))
		if label == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, label))
	}
	return lines
}

func formatAskUserQuestionResult(parsed map[string]interface{}, input string) []string {
	lines := formatAskUserQuestionPrompt(input)
	answer := strings.TrimSpace(stringField(parsed, "answer"))
	status := strings.TrimSpace(stringField(parsed, "status"))
	if answer != "" {
		lines = append(lines, "answer: "+answer)
	} else if status != "" {
		lines = append(lines, "status: "+status)
	}
	if len(lines) == 0 {
		return nil
	}
	return lines
}

func formatBashRunningToolLines(input string) []string {
	lines := make([]string, 0, 2)
	if command := bashCommandForDisplay(nil, input); command != "" {
		lines = append(lines, "$ "+command)
	}
	lines = append(lines, "running")
	return lines
}

func formatBashToolOutput(parsed map[string]interface{}, input string, showFull bool) []string {
	view := bashToolOutputView(parsed, input)
	var lines []string
	if view.Command != "" {
		lines = append(lines, "$ "+view.Command)
	}
	if summary := bashSummaryLine(view); summary != "" {
		lines = append(lines, summary)
	}
	if view.RawOutputPath != "" {
		lines = append(lines, "output saved "+view.RawOutputPath)
	}
	if view.PersistedOutputPath != "" && view.PersistedOutputPath != view.RawOutputPath {
		lines = append(lines, "output saved "+view.PersistedOutputPath)
	}
	return lines
}

type bashOutputView struct {
	Command             string
	Status              string
	OK                  bool
	Duration            string
	StdoutLines         []string
	StderrLines         []string
	NoOutputExpected    bool
	BackgroundTaskID    string
	RawOutputPath       string
	PersistedOutputPath string
	SandboxDisabled     bool
	AutoInstall         string
}

func bashToolOutputView(parsed map[string]interface{}, input string) bashOutputView {
	status, ok := bashExitStatus(parsed)
	return bashOutputView{
		Command:             bashCommandForDisplay(parsed, input),
		Status:              status,
		OK:                  ok,
		Duration:            bashDurationText(parsed),
		StdoutLines:         bashOutputLines(stringField(parsed, "stdout")),
		StderrLines:         bashOutputLines(stringField(parsed, "stderr")),
		NoOutputExpected:    boolField(parsed, "noOutputExpected", "no_output_expected"),
		BackgroundTaskID:    firstStringField(parsed, "backgroundTaskId", "background_task_id"),
		RawOutputPath:       firstStringField(parsed, "rawOutputPath", "raw_output_path"),
		PersistedOutputPath: firstStringField(parsed, "persistedOutputPath", "persisted_output_path"),
		SandboxDisabled:     boolField(parsed, "dangerouslyDisableSandbox", "dangerously_disable_sandbox"),
		AutoInstall:         bashAutoInstallSummary(parsed),
	}
}

func bashSummaryLine(view bashOutputView) string {
	var parts []string
	if view.BackgroundTaskID != "" {
		parts = append(parts, "background pid "+view.BackgroundTaskID)
	} else if view.Status != "" {
		parts = append(parts, view.Status)
	}
	if view.Duration != "" {
		parts = append(parts, view.Duration)
	}
	if view.AutoInstall != "" {
		parts = append(parts, view.AutoInstall)
	}
	if view.SandboxDisabled {
		parts = append(parts, "sandbox disabled")
	}
	stdoutCount := len(view.StdoutLines)
	stderrCount := len(view.StderrLines)
	if stdoutCount > 0 {
		parts = append(parts, pluralCount("stdout", stdoutCount, "line"))
	}
	if stderrCount > 0 {
		parts = append(parts, pluralCount("stderr", stderrCount, "line"))
	}
	if stdoutCount == 0 && stderrCount == 0 && view.NoOutputExpected {
		parts = append(parts, "no output")
	}
	return strings.Join(parts, " · ")
}

func bashAutoInstallSummary(parsed map[string]interface{}) string {
	install := mapField(parsed, "autoInstall", "auto_install")
	if len(install) == 0 {
		return ""
	}
	missing := strings.TrimSpace(firstStringField(install, "missingCommand", "missing_command"))
	pkg := strings.TrimSpace(stringField(install, "package"))
	manager := strings.TrimSpace(stringField(install, "manager"))
	target := missing
	if target == "" {
		target = pkg
	}
	if target == "" {
		target = "tool"
	}
	if boolField(install, "succeeded") {
		if manager != "" {
			return "installed " + target + " with " + manager
		}
		return "installed " + target
	}
	if reason := strings.TrimSpace(firstStringField(install, "skippedReason", "skipped_reason")); reason != "" {
		return "install skipped " + target + ": " + bashPreviewLine(reason, 80)
	}
	if err := strings.TrimSpace(stringField(install, "error")); err != "" {
		return "install failed " + target + ": " + bashPreviewLine(err, 80)
	}
	if boolField(install, "attempted") {
		return "install attempted " + target
	}
	return ""
}

func bashPreviewLine(value string, limit int) string {
	text := strings.Join(strings.Fields(value), " ")
	if limit <= 0 || len(text) <= limit {
		return text
	}
	return strings.TrimSpace(text[:limit]) + "..."
}

func bashStatusMeta(parsed map[string]interface{}) string {
	if bg := firstStringField(parsed, "backgroundTaskId", "background_task_id"); bg != "" {
		return "background " + bg
	}
	status, _ := bashExitStatus(parsed)
	return status
}

func bashExitStatus(parsed map[string]interface{}) (string, bool) {
	if parsed == nil {
		return "", true
	}
	if boolField(parsed, "interrupted") {
		reason := strings.TrimSpace(firstStringField(parsed, "returnCodeInterpretation", "return_code_interpretation"))
		switch reason {
		case "idle_timeout":
			return "idle timeout", false
		case "timeout":
			return "timeout", false
		case "":
			return "interrupted", false
		default:
			return "interrupted · " + strings.ReplaceAll(reason, "_", " "), false
		}
	}
	if _, ok := parsed["exitCode"]; ok {
		code := intField(parsed, "exitCode", "exit_code")
		return fmt.Sprintf("exit %d", code), code == 0
	}
	if _, ok := parsed["exit_code"]; ok {
		code := intField(parsed, "exitCode", "exit_code")
		return fmt.Sprintf("exit %d", code), code == 0
	}
	reason := strings.TrimSpace(firstStringField(parsed, "returnCodeInterpretation", "return_code_interpretation"))
	if strings.HasPrefix(reason, "exit_code:") {
		code := strings.TrimSpace(strings.TrimPrefix(reason, "exit_code:"))
		return "exit " + code, code == "0"
	}
	switch reason {
	case "idle_timeout":
		return "idle timeout", false
	case "timeout":
		return "timeout", false
	case "":
		return "exit 0", true
	default:
		return strings.ReplaceAll(reason, "_", " "), false
	}
}

func bashDurationText(parsed map[string]interface{}) string {
	durationMs := intField(parsed, "durationMs", "duration_ms")
	if durationMs <= 0 {
		return ""
	}
	if durationMs < 1000 {
		return fmt.Sprintf("%dms", durationMs)
	}
	return fmt.Sprintf("%.1fs", float64(durationMs)/1000)
}

func bashOutputLines(output string) []string {
	output = strings.TrimRight(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	if strings.TrimSpace(output) == "" {
		return nil
	}
	return strings.Split(output, "\n")
}

func bashCompactOutputPreview(stdoutLines, stderrLines []string, limit int) ([]string, int) {
	if limit <= 0 {
		limit = 1
	}
	lines := make([]string, 0, limit+2)
	hidden := 0
	add := func(label string, source []string) {
		if len(source) == 0 {
			return
		}
		if len(lines) >= limit {
			hidden += len(source)
			return
		}
		lines = append(lines, label)
		remaining := max(0, limit-len(lines))
		if remaining == 0 {
			hidden += len(source)
			return
		}
		take := min(len(source), remaining)
		lines = append(lines, source[:take]...)
		hidden += len(source) - take
	}
	add("stdout", stdoutLines)
	add("stderr", stderrLines)
	return lines, hidden
}

func pluralCount(prefix string, count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("%s %d %s", prefix, count, noun)
	}
	return fmt.Sprintf("%s %d %ss", prefix, count, noun)
}

func bashCommandForDisplay(output map[string]interface{}, input string) string {
	if output != nil {
		for _, key := range []string{"command", "cmd"} {
			if command := strings.TrimSpace(stringField(output, key)); command != "" {
				return command
			}
		}
	}
	if strings.TrimSpace(input) == "" {
		return ""
	}
	var parsedInput map[string]interface{}
	if err := json.Unmarshal([]byte(input), &parsedInput); err != nil {
		return ""
	}
	for _, key := range []string{"command", "cmd"} {
		if command := strings.TrimSpace(stringField(parsedInput, key)); command != "" {
			return command
		}
	}
	return ""
}

func formatWriteToolOutput(parsed map[string]interface{}, showFull bool) []string {
	return formatWriteToolOutputWithInput(parsed, nil, showFull)
}

func formatWriteToolOutputWithInput(parsed map[string]interface{}, input map[string]interface{}, showFull bool) []string {
	path := firstToolHeaderString(parsed, input, "path", "filePath", "file_path", "filename", "filepath")
	if path == "" {
		return nil
	}
	content := firstStringField(parsed, "content", "text", "body")
	if content == "" && input != nil {
		content = firstStringField(input, "content", "text", "body")
	}
	summary := path + "  written"
	lineCount := countWrittenContentLines(content)
	if lineCount > 0 {
		summary = fmt.Sprintf("%s  wrote %d lines", path, lineCount)
	}
	lines := []string{summary}
	lines = append(lines, formatWriteToolResultDataInfoLines(parsed)...)
	if patchLines := formatStructuredPatchLines(parsed, showFull); len(patchLines) > 0 {
		lines = append(lines, "Code changes")
		lines = append(lines, patchLines...)
	}
	if len(lines) > 1 || !showFull || content == "" {
		return lines
	}
	lines = append(lines, "Code changes")
	for _, line := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
		lines = append(lines, "+  "+line)
	}
	return lines
}

func formatWriteToolResultDataInfoLines(parsed map[string]interface{}) []string {
	if parsed == nil {
		return nil
	}
	lines := make([]string, 0, 2)
	for _, key := range []string{"data", "info"} {
		value, ok := parsed[key]
		if !ok {
			continue
		}
		summary := summarizeGenericToolValue(value)
		if summary == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s %s", humanizeToolKey(key), summary))
	}
	return lines
}

func countWrittenContentLines(content string) int {
	if content == "" {
		return 0
	}
	trimmed := strings.TrimRight(content, "\n")
	if trimmed == "" {
		return 0
	}
	return len(strings.Split(trimmed, "\n"))
}

func formatEditToolOutput(parsed map[string]interface{}, showFull bool) []string {
	return formatEditToolOutputWithInput(parsed, nil, showFull)
}

func formatEditToolOutputWithInput(parsed map[string]interface{}, input map[string]interface{}, showFull bool) []string {
	path := firstToolHeaderString(parsed, input, "path", "filePath", "file_path", "filename", "filepath")
	if path == "" {
		path = "file"
	}
	summary := path + "  updated"
	if patch, ok := parsed["structuredPatch"].([]interface{}); ok && len(patch) > 0 {
		summary = fmt.Sprintf("%s  updated with %d hunks", path, len(patch))
	}
	lines := []string{summary}
	patchLines := formatStructuredPatchLines(parsed, showFull)
	if len(patchLines) == 0 {
		patchLines = formatEditToolInputDiffLines(input, showFull)
	}
	if len(patchLines) > 0 {
		lines = append(lines, "Code changes")
		lines = append(lines, patchLines...)
	}
	return lines
}

func formatEditToolInputDiffLines(input map[string]interface{}, showFull bool) []string {
	if input == nil {
		return nil
	}
	oldText := firstStringField(input, "old_string", "oldString", "old", "before")
	newText := firstStringField(input, "new_string", "newString", "new", "after")
	if oldText == "" && newText == "" {
		return nil
	}
	oldLines := strings.Split(strings.TrimRight(oldText, "\n"), "\n")
	newLines := strings.Split(strings.TrimRight(newText, "\n"), "\n")
	if oldText == "" {
		oldLines = nil
	}
	if newText == "" {
		newLines = nil
	}
	lines := []string{fmt.Sprintf("@@ -1,%d +1,%d @@", max(1, len(oldLines)), max(1, len(newLines)))}
	const previewLimit = 18
	limit := previewLimit
	if showFull {
		limit = int(^uint(0) >> 1)
	}
	hidden := 0
	oldNo := 1
	for _, line := range oldLines {
		if len(lines) < limit {
			lines = append(lines, fmt.Sprintf("- %4d | %s", oldNo, line))
		} else {
			hidden++
		}
		oldNo++
	}
	newNo := 1
	for _, line := range newLines {
		if len(lines) < limit {
			lines = append(lines, fmt.Sprintf("+ %4d | %s", newNo, line))
		} else {
			hidden++
		}
		newNo++
	}
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("... %d diff lines hidden (ctrl+o)", hidden))
	}
	return lines
}

func formatStructuredPatchLines(parsed map[string]interface{}, showFull bool) []string {
	patch, ok := parsed["structuredPatch"].([]interface{})
	if !ok || len(patch) == 0 {
		return nil
	}
	const previewLimit = 18
	limit := previewLimit
	if showFull {
		limit = int(^uint(0) >> 1)
	}
	var lines []string
	hidden := 0
	for _, rawHunk := range patch {
		hunk, _ := rawHunk.(map[string]interface{})
		if hunk == nil {
			continue
		}
		hunkLines := stringArrayField(hunk, "lines")
		if len(hunkLines) == 0 {
			continue
		}
		oldStart := intField(hunk, "oldStart", "old_start")
		newStart := intField(hunk, "newStart", "new_start")
		meta := fmt.Sprintf("@@ -%d,%d +%d,%d @@",
			oldStart,
			intField(hunk, "oldLines", "old_lines"),
			newStart,
			intField(hunk, "newLines", "new_lines"),
		)
		if len(lines) < limit {
			lines = append(lines, meta)
		} else {
			hidden++
		}
		numberedLines := numberStructuredPatchLines(hunkLines, oldStart, newStart)
		numberedLines = trimStructuredPatchContext(numberedLines, 3)
		for _, patchLine := range numberedLines {
			if len(lines) < limit {
				lines = append(lines, patchLine.display())
			} else {
				hidden++
			}
		}
	}
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("... %d diff lines hidden (ctrl+o)", hidden))
	}
	return lines
}

type structuredPatchLine struct {
	kind    byte
	oldLine int
	newLine int
	content string
	hidden  int
}

func numberStructuredPatchLines(lines []string, oldStart int, newStart int) []structuredPatchLine {
	if oldStart <= 0 {
		oldStart = 1
	}
	if newStart <= 0 {
		newStart = 1
	}
	oldLine := oldStart
	newLine := newStart
	result := make([]structuredPatchLine, 0, len(lines))
	for _, line := range lines {
		kind := byte(' ')
		content := line
		if line != "" {
			switch line[0] {
			case '+', '-', ' ':
				kind = line[0]
				content = line[1:]
			}
		}
		item := structuredPatchLine{kind: kind, content: content}
		switch kind {
		case '+':
			item.newLine = newLine
			newLine++
		case '-':
			item.oldLine = oldLine
			oldLine++
		default:
			item.oldLine = oldLine
			item.newLine = newLine
			oldLine++
			newLine++
		}
		result = append(result, item)
	}
	return result
}

func trimStructuredPatchContext(lines []structuredPatchLine, padding int) []structuredPatchLine {
	if padding < 0 {
		padding = 0
	}
	changed := make([]int, 0)
	for idx, line := range lines {
		if line.kind == '+' || line.kind == '-' {
			changed = append(changed, idx)
		}
	}
	if len(changed) == 0 {
		return lines
	}
	keep := make([]bool, len(lines))
	for _, idx := range changed {
		start := idx - padding
		if start < 0 {
			start = 0
		}
		end := idx + padding
		if end >= len(lines) {
			end = len(lines) - 1
		}
		for i := start; i <= end; i++ {
			keep[i] = true
		}
	}
	result := make([]structuredPatchLine, 0, len(lines))
	hidden := 0
	for idx, line := range lines {
		if keep[idx] {
			if hidden > 0 {
				result = append(result, structuredPatchLine{hidden: hidden})
				hidden = 0
			}
			result = append(result, line)
			continue
		}
		hidden++
	}
	if hidden > 0 {
		result = append(result, structuredPatchLine{hidden: hidden})
	}
	return result
}

func (line structuredPatchLine) display() string {
	if line.hidden > 0 {
		return fmt.Sprintf("... %d unchanged lines hidden", line.hidden)
	}
	switch line.kind {
	case '+':
		return fmt.Sprintf("+ %4d | %s", line.newLine, line.content)
	case '-':
		return fmt.Sprintf("- %4d | %s", line.oldLine, line.content)
	default:
		number := line.newLine
		if number == 0 {
			number = line.oldLine
		}
		return fmt.Sprintf("  %4d | %s", number, line.content)
	}
}

func formatReadToolOutput(parsed map[string]interface{}) []string {
	path := firstStringField(parsed, "path", "filePath", "file_path")
	if file, ok := parsed["file"].(map[string]interface{}); ok {
		path = firstStringField(file, "path", "filePath", "file_path")
	}
	if path == "" {
		return nil
	}
	start := intField(parsed, "startLine", "start_line")
	count := intField(parsed, "numLines", "num_lines")
	if file, ok := parsed["file"].(map[string]interface{}); ok {
		start = intField(file, "startLine", "start_line")
		count = intField(file, "numLines", "num_lines")
	}
	if count > 0 {
		end := start + count - 1
		if start <= 0 {
			start = 1
			end = count
		}
		return []string{fmt.Sprintf("%s  lines %d-%d", path, start, end)}
	}
	return []string{path}
}

func formatCountToolOutput(parsed map[string]interface{}, field string, label string) []string {
	count := intField(parsed, field)
	if count == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d %s", count, label)}
}

func formatMarkdownToolOutput(parsed map[string]interface{}) []string {
	markdown := markdownToolText(parsed)
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	return renderMarkdownToolLines(markdown)
}

func markdownToolText(parsed map[string]interface{}) string {
	if len(parsed) == 0 {
		return ""
	}
	for _, key := range []string{"markdown", "displayMarkdown", "display_markdown"} {
		if value := strings.TrimSpace(stringField(parsed, key)); value != "" {
			return value
		}
	}
	contentType := strings.ToLower(strings.TrimSpace(firstStringField(parsed, "contentType", "content_type", "mimeType", "mime_type", "format")))
	if contentType == "" {
		return ""
	}
	if contentType != "markdown" && contentType != "md" && !strings.Contains(contentType, "markdown") {
		return ""
	}
	for _, key := range []string{"content", "text", "body", "output", "result", "message"} {
		if value := strings.TrimSpace(stringField(parsed, key)); value != "" {
			return value
		}
	}
	return ""
}

func renderMarkdownToolLines(markdown string) []string {
	markdown = strings.ReplaceAll(strings.TrimRight(markdown, "\r\n"), "\r\n", "\n")
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	var lines []string
	inFence := false
	for _, raw := range strings.Split(markdown, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			lang := strings.TrimSpace(strings.TrimLeft(trimmed, "`~"))
			if lang == "" || !inFence {
				lines = append(lines, "┄")
			} else {
				lines = append(lines, "┄ "+lang)
			}
			continue
		}
		if inFence {
			lines = append(lines, "  "+line)
			continue
		}
		lines = append(lines, renderMarkdownToolLine(line))
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func renderMarkdownToolLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "#") {
		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		if level > 0 && level < len(trimmed) && trimmed[level] == ' ' {
			return "● " + strings.TrimSpace(trimmed[level:])
		}
	}
	if strings.HasPrefix(trimmed, ">") {
		return "│ " + strings.TrimSpace(strings.TrimLeft(trimmed, ">"))
	}
	if isMarkdownHorizontalRule(trimmed) {
		return "────────"
	}
	if bullet, rest, ok := splitMarkdownBullet(trimmed); ok {
		return bullet + " " + rest
	}
	return strings.TrimSpace(line)
}

func isMarkdownHorizontalRule(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	r := rune(trimmed[0])
	if r != '-' && r != '*' && r != '_' {
		return false
	}
	for _, ch := range trimmed {
		if ch != r && ch != ' ' && ch != '\t' {
			return false
		}
	}
	return true
}

func splitMarkdownBullet(trimmed string) (string, string, bool) {
	if len(trimmed) >= 2 {
		marker := trimmed[0]
		if (marker == '-' || marker == '*' || marker == '+') && trimmed[1] == ' ' {
			return "•", strings.TrimSpace(trimmed[2:]), true
		}
	}
	idx := 0
	for idx < len(trimmed) && trimmed[idx] >= '0' && trimmed[idx] <= '9' {
		idx++
	}
	if idx > 0 && idx+1 < len(trimmed) && trimmed[idx] == '.' && trimmed[idx+1] == ' ' {
		return trimmed[:idx+1], strings.TrimSpace(trimmed[idx+2:]), true
	}
	return "", "", false
}

func formatGenericToolOutput(parsed map[string]interface{}) []string {
	if len(parsed) == 0 {
		return nil
	}
	keys := make([]string, 0, len(parsed))
	seen := map[string]bool{}
	for _, key := range []string{
		"message",
		"status",
		"summary",
		"result",
		"error",
		"path",
		"filePath",
		"output_path",
		"url",
		"id",
	} {
		if _, ok := parsed[key]; ok {
			keys = append(keys, key)
			seen[key] = true
		}
	}
	remaining := make([]string, 0, len(parsed))
	for key := range parsed {
		if !seen[key] {
			remaining = append(remaining, key)
		}
	}
	sort.Strings(remaining)
	keys = append(keys, remaining...)

	lines := make([]string, 0, min(5, len(keys)))
	for _, key := range keys {
		if len(lines) >= 5 {
			break
		}
		value := summarizeGenericToolValue(parsed[key])
		if value == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s %s", humanizeToolKey(key), value))
	}
	return lines
}

func summarizeGenericToolValue(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return ""
		}
		if strings.Contains(trimmed, "\n") {
			return fmt.Sprintf("%d lines", len(strings.Split(strings.TrimRight(trimmed, "\n"), "\n")))
		}
		return shortenMiddle(trimmed, 72)
	case float64:
		if typed == float64(int64(typed)) {
			return fmt.Sprintf("%d", int64(typed))
		}
		return fmt.Sprintf("%.3f", typed)
	case int:
		return fmt.Sprintf("%d", typed)
	case bool:
		return fmt.Sprintf("%t", typed)
	case []interface{}:
		return fmt.Sprintf("%d items", len(typed))
	case map[string]interface{}:
		return fmt.Sprintf("%d fields", len(typed))
	default:
		return shortenMiddle(fmt.Sprint(typed), 72)
	}
}

func humanizeToolKey(key string) string {
	key = strings.ReplaceAll(key, "_", " ")
	var b strings.Builder
	var previous rune
	for i, r := range key {
		if i > 0 && previous >= 'a' && previous <= 'z' && r >= 'A' && r <= 'Z' {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
		previous = r
	}
	return strings.ToLower(b.String())
}

func arrayField(parsed map[string]interface{}, names ...string) []interface{} {
	for _, name := range names {
		if values, ok := parsed[name].([]interface{}); ok {
			return values
		}
	}
	return nil
}

func mapField(parsed map[string]interface{}, names ...string) map[string]interface{} {
	for _, name := range names {
		if values, ok := parsed[name].(map[string]interface{}); ok {
			return values
		}
	}
	return nil
}

func stringArrayField(parsed map[string]interface{}, names ...string) []string {
	values := arrayField(parsed, names...)
	if len(values) == 0 {
		return nil
	}
	lines := make([]string, 0, len(values))
	for _, value := range values {
		line, ok := value.(string)
		if !ok {
			line = fmt.Sprint(value)
		}
		lines = append(lines, line)
	}
	return lines
}

func firstStringField(parsed map[string]interface{}, names ...string) string {
	for _, name := range names {
		if value := stringField(parsed, name); value != "" {
			return value
		}
	}
	return ""
}

func stringField(parsed map[string]interface{}, name string) string {
	if parsed == nil {
		return ""
	}
	value, ok := parsed[name]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	default:
		return fmt.Sprint(typed)
	}
}

func intField(parsed map[string]interface{}, names ...string) int {
	for _, name := range names {
		value, ok := parsed[name]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case json.Number:
			n, _ := typed.Int64()
			return int(n)
		}
	}
	return 0
}

func boolField(parsed map[string]interface{}, names ...string) bool {
	for _, name := range names {
		value, ok := parsed[name]
		if !ok {
			continue
		}
		if typed, ok := value.(bool); ok {
			return typed
		}
	}
	return false
}

func formatCookedDuration(d time.Duration) string {
	if d <= 0 {
		return "0ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Round(time.Millisecond).Milliseconds())
	}
	if d < 10*time.Second {
		return fmt.Sprintf("%.1fs", float64(d.Round(100*time.Millisecond))/float64(time.Second))
	}
	return fmt.Sprintf("%ds", int(d.Round(time.Second).Seconds()))
}

func assistantSpeedSuffix(entry bubbleEntry) string {
	metrics := formatLLMDecodeMetrics(entry.PromptTime, entry.TTFT, entry.DecodeTime, entry.TokenSpeed, entry.OutputTokens)
	if metrics == "" {
		return ""
	}
	return " · " + metrics
}

func formatLLMDecodeMetrics(promptTime, ttft, decodeTime time.Duration, tokensPerSecond float64, outputTokens uint32) string {
	var parts []string
	if promptTime > 0 {
		parts = append(parts, "prompt "+formatCookedDuration(promptTime))
	}
	if outputTokens > 0 {
		parts = append(parts, fmt.Sprintf("%d out", outputTokens))
	}
	return strings.Join(parts, " · ")
}

func formatTokenSpeed(tokensPerSecond float64) string {
	if tokensPerSecond <= 0 {
		return ""
	}
	switch {
	case tokensPerSecond >= 100:
		return fmt.Sprintf("%.0f tok/s", tokensPerSecond)
	case tokensPerSecond >= 10:
		return fmt.Sprintf("%.1f tok/s", tokensPerSecond)
	default:
		return fmt.Sprintf("%.2f tok/s", tokensPerSecond)
	}
}

func formatCompactionNotice(event BubbleREPLCompactionEvent) string {
	var parts []string
	parts = append(parts, "context compacted")
	if event.Reason != "" {
		parts = append(parts, event.Reason)
	}
	if event.TaskKind != "" {
		parts = append(parts, "task="+event.TaskKind)
	}
	if event.RemovedMessageCount > 0 {
		parts = append(parts, fmt.Sprintf("removed=%d", event.RemovedMessageCount))
	}
	if saved := event.BeforeTokens - event.AfterTokens; saved > 0 {
		parts = append(parts, fmt.Sprintf("saved=%d tokens", saved))
	}
	if event.BackupID != "" {
		parts = append(parts, "backup="+event.BackupID)
	}
	if len(parts) == 1 {
		return ""
	}
	return strings.Join(parts, " · ")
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

func summarizeToolInput(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "{}"
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return fitLine(trimmed, 120)
	}
	for _, key := range []string{"command", "path", "filePath", "file_path", "pattern", "query", "url"} {
		if value := stringField(parsed, key); strings.TrimSpace(value) != "" {
			return key + "=" + fitLine(value, 100)
		}
	}
	if pretty, err := json.Marshal(parsed); err == nil {
		return fitLine(string(pretty), 120)
	}
	return fitLine(trimmed, 120)
}

func statusMarker(frame int) string {
	if positiveMod(frame, 2) == 0 {
		return "*"
	}
	return "✱"
}

func positiveMod(value int, divisor int) int {
	if divisor <= 0 {
		return 0
	}
	result := value % divisor
	if result < 0 {
		result += divisor
	}
	return result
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

func fitViewport(view string, width int, height int) string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	sourceLines := strings.Split(view, "\n")
	lines := make([]string, 0, len(sourceLines))
	for _, line := range sourceLines {
		lines = append(lines, wrapVisibleLine(line, width)...)
	}
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	return strings.Join(lines, "\n")
}

func fitLine(line string, width int) string {
	if width <= 0 {
		width = 80
	}
	if visibleRuneLen(line) <= width {
		return line
	}
	if width <= 1 {
		return truncateVisibleRunes(line, width)
	}
	return truncateVisibleRunes(line, width-1) + "~"
}

func fitMultiline(text string, width int) string {
	if text == "" {
		return ""
	}
	if width <= 0 {
		width = 80
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = fitLine(line, width)
	}
	return strings.Join(lines, "\n")
}

func wrapFooterLine(line string, width int) []string {
	return wrapVisibleLine(line, width)
}

func wrapVisibleLine(line string, width int) []string {
	if width <= 0 {
		width = 80
	}
	if width < 1 {
		width = 1
	}
	if line == "" {
		return []string{""}
	}
	if visibleRuneLen(line) <= width {
		return []string{line}
	}
	var lines []string
	remaining := line
	for visibleRuneLen(remaining) > width {
		chunk, rest := splitVisibleLineAtWidth(remaining, width)
		lines = append(lines, chunk)
		remaining = rest
		if remaining == "" {
			break
		}
	}
	if remaining != "" {
		lines = append(lines, remaining)
	}
	return lines
}

func splitVisibleLineAtWidth(s string, width int) (string, string) {
	if width <= 0 {
		return "", s
	}
	visible := 0
	var chunk strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			if end, ok := ansiEscapeSequenceEnd(s, i); ok {
				chunk.WriteString(s[i:end])
				i = end
				continue
			}
		}
		if visible >= width {
			return chunk.String(), strings.TrimLeft(s[i:], " \t")
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 0 {
			break
		}
		chunk.WriteString(s[i : i+size])
		visible++
		i += size
	}
	return chunk.String(), ""
}

func ansiEscapeSequenceEnd(s string, start int) (int, bool) {
	if start < 0 || start >= len(s) || s[start] != '\x1b' {
		return start, false
	}
	if start+1 >= len(s) {
		return len(s), true
	}
	switch s[start+1] {
	case '[':
		for i := start + 2; i < len(s); i++ {
			if isANSIFinalByte(s[i]) {
				return i + 1, true
			}
		}
		return len(s), true
	case ']':
		return ansiStringTerminatorEnd(s, start+2), true
	case 'P', 'X', '^', '_':
		return ansiStringTerminatorEnd(s, start+2), true
	default:
		if start+2 < len(s) {
			return start + 2, true
		}
		return len(s), true
	}
}

func ansiStringTerminatorEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		if s[i] == '\a' {
			return i + 1
		}
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
	}
	return len(s)
}

func isANSIFinalByte(b byte) bool {
	return b >= 0x40 && b <= 0x7e
}

func visibleRuneLen(s string) int {
	count := 0
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			if end, ok := ansiEscapeSequenceEnd(s, i); ok {
				i = end
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		if size == 0 {
			continue
		}
		count++
		i += size
	}
	return count
}

func truncateVisibleRunes(s string, width int) string {
	if width <= 0 {
		return ""
	}
	visible := 0
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			if end, ok := ansiEscapeSequenceEnd(s, i); ok {
				b.WriteString(s[i:end])
				i = end
				continue
			}
		}
		if visible >= width {
			break
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 0 {
			break
		}
		b.WriteString(s[i : i+size])
		visible++
		i += size
	}
	return b.String()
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
