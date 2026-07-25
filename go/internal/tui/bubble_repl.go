// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BubbleREPLConfig / BubbleREPLStreamEvent: the main TUI model implementing Bubble Tea's Model interface with init/update/view loop, submit orchestration, and streaming event dispatch to Lip Gloss rendering.
package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	goruntime "runtime"
	"sort"
	"strings"
	"time"
	"unicode"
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
	ChatID        string
	Text          string
	Reasoning     string
	Status        string
	FinishReason  string
	Tool          *BubbleREPLToolBlock
	Ask           *BubbleREPLAskPrompt
	ContextWindow *BubbleREPLContextWindow
	TokenSpeed    *BubbleREPLTokenSpeed
	Compaction    *BubbleREPLCompactionEvent
	Workforce     *BubbleREPLWorkforceEvent
	Provider      *BubbleREPLProviderInfo
	AutoByTaste   *runtimepkg.AutoByTastePublicStatus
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
	TeamID        string
	Name          string
	Status        string
	TaskCount     int
	AgentCount    int
	Summary       BubbleREPLTeamSummary
	Orchestration BubbleREPLTeamOrchestration
	Agents        []BubbleREPLAgentStatus
}

// BubbleREPLTeamSummary aggregates agent status counts for one team.
type BubbleREPLTeamSummary struct {
	Running   int
	Completed int
	Failed    int
	Unknown   int
}

// BubbleREPLTeamOrchestration is the team-level coordinator status after lanes finish.
type BubbleREPLTeamOrchestration struct {
	Status          string
	CurrentActivity string
	ResultSummary   string
	ResultFile      string
	Error           string
	Verification    string
	MergedCount     int
	SkippedCount    int
}

// BubbleREPLAgentStatus is a compact TUI snapshot of an agent lane.
type BubbleREPLAgentStatus struct {
	AgentID          string
	TeamID           string
	Name             string
	Status           string
	Activity         string
	Responsibility   string
	Model            string
	Provider         string
	WorkspaceMode    string
	OutputFile       string
	ManifestFile     string
	Error            string
	Blocker          string
	DerivedState     string
	ResultSummary    string
	ResultDetail     string
	Conversation     []BubbleREPLAgentConversationLine
	FullConversation []BubbleREPLAgentConversationLine
	LaneEvents       []BubbleREPLLaneEvent
	InputTokens      uint32
	OutputTokens     uint32
}

// BubbleREPLLaneEvent is a compact live activity event for one child agent lane.
type BubbleREPLLaneEvent struct {
	Name   string                 `json:"name,omitempty"`
	At     string                 `json:"at,omitempty"`
	Detail string                 `json:"detail,omitempty"`
	Data   map[string]interface{} `json:"data,omitempty"`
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
	ChatID        string
	Output        string
	Tools         []BubbleREPLToolBlock
	ContextWindow BubbleREPLContextWindow
	Provider      *BubbleREPLProviderInfo
	AutoByTaste   *runtimepkg.AutoByTastePublicStatus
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
	historyVersion     int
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
	rightPanelTab      bubbleRightPanelTab
	AutoByTastetatus   *runtimepkg.AutoByTastePublicStatus
	scroll             int
	followTail         bool
	showToolOutput     bool
	historyRenderCache bubbleHistoryRenderCache
	askPrompt          *BubbleREPLAskPrompt
	askSelected        int
	askMultiSelected   map[int]bool
	slashSelected      int
	errText            string
	quitting           bool
}

type bubbleHistoryRenderCache struct {
	Valid          bool
	Width          int
	Frame          int
	ShowToolOutput bool
	Busy           bool
	HistoryVersion int
	Lines          []string
}

type bubbleFrameLayout struct {
	Header        string
	Footer        string
	Activity      string
	LiveWorkforce string
	HistoryHeight int
}

const (
	bubbleHistoryTailRenderEntrySeed = 16
	bubbleHistoryTailRenderMaxPasses = 8
	bubbleStreamingTailRenderRunes   = 12000
)

type bubbleRightPanelTab int

const (
	bubbleRightPanelTabTeamAgents bubbleRightPanelTab = iota
)

type bubbleQueuedInput struct {
	ID        int
	Submitted string
	Display   string
}

type bubbleEntry struct {
	Role          string
	Content       string
	Reasoning     string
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
	ToolCount     int
	ToolNames     []string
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

type bubbleStreamBatchMsg struct {
	Text string
	Next tea.Msg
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

type bubbleAutoByTasteMsg struct {
	AutoByTaste runtimepkg.AutoByTastePublicStatus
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

// bubbleREPLProgramOptions implements the bubble repl program options operation.
func bubbleREPLProgramOptions() []tea.ProgramOption {
	// Do not enable Bubble Tea mouse tracking here. Terminal mouse tracking
	// captures drag events, which prevents the terminal emulator from scanning
	// and selecting conversation text for copy/paste. Scrollback is handled by
	// terminal/native mouse scrolling; PageUp/PageDown recall input history.
	return []tea.ProgramOption{tea.WithAltScreen()}
}

// newBubbleREPLModel implements the new bubble repl model operation.
func newBubbleREPLModel(ctx context.Context, cfg BubbleREPLConfig, submit BubbleREPLSubmit) bubbleREPLModel {
	applyBubbleREPLTheme(cfg.Theme)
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

// bubbleREPLModel.Init implements the init operation for the bubbleREPLModel receiver.
func (m bubbleREPLModel) Init() tea.Cmd {
	return tea.Batch(tea.EnableBracketedPaste, bubbleAnimationTickCmd())
}

// bubbleREPLModel.Update updates update for the bubbleREPLModel receiver.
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
		m.updateAutoByTastetatus(msg.Result.AutoByTaste)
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
	case bubbleStreamBatchMsg:
		if msg.Text != "" {
			if m.lastHistoryRole() == "tool" {
				m.currentToolLoop = 0
			}
			m.appendStreamingAssistant(msg.Text)
			m.scrollAfterHistoryChange()
		}
		return m, func() tea.Msg { return msg.Next }
	case bubbleSubmitDoneMsg:
		m.busy = false
		m.status = "ready"
		finish := m.finish
		m.streamCh = nil
		m.updateProviderInfo(msg.Result.Provider)
		m.updateAutoByTastetatus(msg.Result.AutoByTaste)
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
	case bubbleAutoByTasteMsg:
		m.updateAutoByTastetatus(&msg.AutoByTaste)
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
			m.invalidateHistoryRenderCache()
			m.clampScroll()
			return m, nil
		case tea.KeyCtrlR:
			if m.shouldShowRightPanel() && m.cfg.WorkforceStatus != nil {
				m.copyNotice = "refreshing team agents"
				m.lastWorkforcePoll = time.Now()
				return m, bubbleWorkforcePollCmd(m.cfg.WorkforceStatus)
			}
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
			runes := msg.Runes
			if msg.Paste {
				runes = normalizeBubblePastedRunes(runes)
			}
			m.insertRunes(runes)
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

// isBubbleMouseEscapeKey implements the is bubble mouse escape key operation.
func isBubbleMouseEscapeKey(msg tea.KeyMsg) bool {
	if msg.Type == tea.KeyRunes {
		return isBubbleMouseEscapeSequence(string(msg.Runes))
	}
	return isBubbleMouseEscapeSequence(msg.String())
}

// isBubbleMouseEscapeSequence implements the is bubble mouse escape sequence operation.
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

// bubbleREPLModel.recallPromptHistory implements the recall prompt history operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.rememberPrompt implements the remember prompt operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.resetPromptHistoryNavigation implements the reset prompt history navigation
// operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) resetPromptHistoryNavigation() {
	m.promptHistoryPos = -1
	m.promptHistoryDraft = ""
}

// normalizeBubblePastedRunes normalizes terminal paste newlines before inserting
// them into the prompt buffer. Bracketed paste delivers the entire pasted block
// as one KeyRunes message, so these newlines are content, not submit keys.
func normalizeBubblePastedRunes(runes []rune) []rune {
	if len(runes) == 0 {
		return runes
	}
	next := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '\r':
			if i+1 < len(runes) && runes[i+1] == '\n' {
				continue
			}
			next = append(next, '\n')
		default:
			next = append(next, runes[i])
		}
	}
	return next
}

// bubbleREPLModel.insertRunes implements the insert runes operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) insertRunes(runes []rune) {
	next := make([]rune, 0, len(m.input)+len(runes))
	next = append(next, m.input[:m.cursor]...)
	next = append(next, runes...)
	next = append(next, m.input[m.cursor:]...)
	m.input = next
	m.cursor += len(runes)
}

// bubbleREPLModel.enqueueInput implements the enqueue input operation for the bubbleREPLModel
// receiver.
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

// bubbleREPLModel.startSubmittedTurn implements the start submitted turn operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.afterTurnCmd implements the after turn cmd operation for the bubbleREPLModel
// receiver.
func (m *bubbleREPLModel) afterTurnCmd() tea.Cmd {
	return tea.Batch(m.startNextQueuedTurn(), m.workforcePollCmd())
}

// bubbleREPLModel.workforcePollCmd implements the workforce poll cmd operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) workforcePollCmd() tea.Cmd {
	if !m.shouldPollWorkforce() {
		return nil
	}
	return bubbleWorkforcePollCmd(m.cfg.WorkforceStatus)
}

// bubbleREPLModel.shouldPollWorkforce implements the should poll workforce operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) shouldPollWorkforce() bool {
	if m.cfg.WorkforceStatus == nil {
		return false
	}
	teams, agents := m.activeWorkforceCounts()
	return teams > 0 || agents > 0
}

// bubbleREPLModel.startNextQueuedTurn implements the start next queued turn operation for the
// bubbleREPLModel receiver.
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

// prepareBubblePromptWithImageMarkers implements the prepare bubble prompt with image markers
// operation.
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

// extractBubbleImageMarkers implements the extract bubble image markers operation.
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

// bubbleImageMarkerPath implements the bubble image marker path operation.
func bubbleImageMarkerPath(field string) (string, bool) {
	for _, prefix := range []string{"@image:", "@image="} {
		if strings.HasPrefix(field, prefix) {
			path := strings.Trim(strings.TrimSpace(strings.TrimPrefix(field, prefix)), "'\"")
			return path, path != ""
		}
	}
	return "", false
}

// bubbleREPLModel.prepareClipboardCopy implements the prepare clipboard copy operation for the
// bubbleREPLModel receiver.
func (m *bubbleREPLModel) prepareClipboardCopy(text string, label string) tea.Cmd {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		m.copyNotice = "nothing to copy"
		return nil
	}
	m.copyNotice = "copying " + defaultString(label, "output") + "..."
	return copyTextToClipboardCmd(text, label)
}

// bubbleREPLModel.latestCopyableText implements the latest copyable text operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.transcriptCopyText implements the transcript copy text operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.copyCommandText implements the copy command text operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) copyCommandText(command string) string {
	switch copyCommandScope(command) {
	case "all":
		return m.transcriptCopyText()
	default:
		return m.latestCopyableText()
	}
}

// isBubbleCopyCommand implements the is bubble copy command operation.
func isBubbleCopyCommand(command string) bool {
	fields := strings.Fields(strings.TrimSpace(command))
	return len(fields) > 0 && strings.EqualFold(fields[0], "/copy")
}

// copyCommandScope implements the copy command scope operation.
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

// copyCommandLabel implements the copy command label operation.
func copyCommandLabel(command string) string {
	if copyCommandScope(command) == "all" {
		return "conversation"
	}
	return "output"
}

// copyTextToClipboardCmd implements the copy text to clipboard cmd operation.
func copyTextToClipboardCmd(text string, label string) tea.Cmd {
	return func() tea.Msg {
		err := copyTextToSystemClipboard(text)
		return bubbleClipboardMsg{Label: label, Bytes: len([]rune(text)), Err: err}
	}
}

// copyTextToSystemClipboard implements the copy text to system clipboard operation.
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

// runFirstClipboardCommand implements the run first clipboard command operation.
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

// runClipboardCommand implements the run clipboard command operation.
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

// submitBubbleCmd implements the submit bubble cmd operation.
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

// startBubbleSubmitCmd implements the start bubble submit cmd operation.
func startBubbleSubmitCmd(ctx context.Context, submit BubbleREPLSubmit, input string, cwd string, streamCh chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		go func() {
			started := time.Now()
			startRef, _ := gitpkg.HeadRef(ctx, cwd)
			preTurnWorkingTree, _ := gitpkg.WorkingTreeSummary(ctx, cwd)
			emitter := newBubbleStreamEmitter(ctx, streamCh, started)
			output, err := submit(ctx, input, func(event BubbleREPLStreamEvent) {
				emitter.Emit(event)
			})
			emitter.FlushText()
			turnDiff := collectTurnDiff(ctx, cwd, startRef, preTurnWorkingTree)
			_ = sendBubbleStreamMsg(ctx, streamCh, bubbleSubmitDoneMsg{Result: output, Err: err, Duration: time.Since(started), TurnDiff: turnDiff})
			close(streamCh)
		}()
		return nil
	}
}

type bubbleStreamEmitter struct {
	ctx       context.Context
	streamCh  chan<- tea.Msg
	started   time.Time
	textBuf   strings.Builder
	lastFlush time.Time
	closed    bool
	textSent  bool
	// cumulative tracks the full text received so far (for detecting
	// cumulative-snapshot streams like vLLM, where each delta contains the
	// entire response up to that point rather than just the new token).
	cumulative string
}

func newBubbleStreamEmitter(ctx context.Context, streamCh chan<- tea.Msg, started time.Time) *bubbleStreamEmitter {
	return &bubbleStreamEmitter{ctx: ctx, streamCh: streamCh, started: started, lastFlush: time.Now()}
}

func (e *bubbleStreamEmitter) Emit(event BubbleREPLStreamEvent) {
	if e == nil || e.closed {
		return
	}
	if event.Text != "" {
		// Detect cumulative-snapshot streams (vLLM, some local providers):
		// if the incoming text starts with everything we've seen so far,
		// this delta is a cumulative snapshot, not a true delta. In that
		// case only the new suffix is emitted.
		if e.cumulative != "" && strings.HasPrefix(event.Text, e.cumulative) {
			// Cumulative snapshot — only keep the delta portion.
			delta := event.Text[len(e.cumulative):]
			e.textBuf.WriteString(delta)
			e.cumulative = event.Text
		} else {
			// True delta — append it.
			e.textBuf.WriteString(event.Text)
			e.cumulative += event.Text
		}
		if !e.textSent || e.textBuf.Len() >= 256 || time.Since(e.lastFlush) >= 30*time.Millisecond {
			e.FlushText()
		}
	}
	if event.FinishReason != "" {
		e.FlushText()
		e.send(bubbleStreamFinishMsg{Reason: event.FinishReason})
	}
	if event.Tool != nil {
		e.FlushText()
		e.send(bubbleStreamToolMsg{Tool: *event.Tool, Duration: time.Since(e.started)})
	}
	if event.Ask != nil {
		e.FlushText()
		e.send(bubbleAskPromptMsg{Prompt: *event.Ask})
	}
	if event.ContextWindow != nil {
		e.FlushText()
		e.send(bubbleContextWindowMsg{ContextWindow: *event.ContextWindow})
	}
	if event.TokenSpeed != nil {
		e.send(bubbleTokenSpeedMsg{TokenSpeed: *event.TokenSpeed})
	}
	if event.Compaction != nil {
		e.FlushText()
		e.send(bubbleCompactionMsg{Compaction: *event.Compaction})
	}
	if event.Workforce != nil {
		e.FlushText()
		e.send(bubbleWorkforceMsg{Workforce: *event.Workforce})
	}
	if event.Provider != nil {
		e.send(bubbleProviderMsg{Provider: *event.Provider})
	}
	if event.AutoByTaste != nil {
		e.send(bubbleAutoByTasteMsg{AutoByTaste: *event.AutoByTaste})
	}
}

func (e *bubbleStreamEmitter) FlushText() {
	if e == nil || e.closed || e.textBuf.Len() == 0 {
		return
	}
	text := e.textBuf.String()
	e.textBuf.Reset()
	e.lastFlush = time.Now()
	if e.send(bubbleStreamDeltaMsg{Text: text}) {
		e.textSent = true
	}
}

func (e *bubbleStreamEmitter) send(msg tea.Msg) bool {
	if e == nil || e.closed {
		return false
	}
	if !sendBubbleStreamMsg(e.ctx, e.streamCh, msg) {
		e.closed = true
		return false
	}
	return true
}

// sendBubbleStreamMsg implements the send bubble stream msg operation.
func sendBubbleStreamMsg(ctx context.Context, streamCh chan<- tea.Msg, msg tea.Msg) bool {
	select {
	case <-ctx.Done():
		return false
	case streamCh <- msg:
		return true
	}
}

// waitBubbleStreamCmd implements the wait bubble stream cmd operation.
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
			if delta, ok := msg.(bubbleStreamDeltaMsg); ok {
				return coalesceBubbleStreamDelta(ctx, streamCh, delta)
			}
			return msg
		}
	}
}

// coalesceBubbleStreamDelta drains immediately available adjacent text deltas into one UI
// update. Providers often emit tiny token fragments faster than a terminal can repaint; batching
// them here keeps the assistant display smooth without adding latency when a non-text event is
// next in the stream.
func coalesceBubbleStreamDelta(ctx context.Context, streamCh <-chan tea.Msg, first bubbleStreamDeltaMsg) tea.Msg {
	var b strings.Builder
	b.WriteString(first.Text)
	for b.Len() < 4096 {
		select {
		case <-ctx.Done():
			return bubbleStreamDeltaMsg{Text: b.String()}
		case msg, ok := <-streamCh:
			if !ok {
				return bubbleStreamDeltaMsg{Text: b.String()}
			}
			delta, ok := msg.(bubbleStreamDeltaMsg)
			if !ok {
				return bubbleStreamBatchMsg{Text: b.String(), Next: msg}
			}
			if delta.Text == "" {
				continue
			}
			b.WriteString(delta.Text)
		default:
			return bubbleStreamDeltaMsg{Text: b.String()}
		}
	}
	return bubbleStreamDeltaMsg{Text: b.String()}
}

// bubbleAnimationTickCmd implements the bubble animation tick cmd operation.
func bubbleAnimationTickCmd() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg {
		return bubbleAnimationTickMsg(t)
	})
}

// bubbleWorkforcePollCmd implements the bubble workforce poll cmd operation.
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

// bubbleREPLModel.View implements the view operation for the bubbleREPLModel receiver.
func (m bubbleREPLModel) View() string {
	if m.shouldShowRightPanel() {
		return m.rightPanelLayoutView()
	}
	return fitViewport(appStyle.Render(m.mainColumnView(false)), m.width, m.height)
}

// bubbleREPLModel.mainColumnView implements the main column view operation for the
// bubbleREPLModel receiver.
func (m *bubbleREPLModel) mainColumnView(panelActive bool) string {
	layout := m.frameLayout(panelActive)
	var b strings.Builder
	b.WriteString(appStyle.Render(layout.Header))
	b.WriteString("\n")
	b.WriteString(appStyle.Render(m.historyViewForLines(layout.HistoryHeight)))
	if layout.Activity != "" {
		b.WriteString("\n")
		b.WriteString(appStyle.Render(layout.Activity))
	}
	if layout.LiveWorkforce != "" {
		b.WriteString("\n")
		b.WriteString(appStyle.Render(layout.LiveWorkforce))
	}
	b.WriteString("\n")
	b.WriteString(appStyle.Render(layout.Footer))
	return b.String()
}

// bubbleREPLModel.frameLayout computes fixed terminal chrome before sizing the scrollable
// transcript, mirroring opencode's root row layout: header, growable messages, then fixed prompts.
func (m bubbleREPLModel) frameLayout(panelActive bool) bubbleFrameLayout {
	header := m.header()
	footer := m.footer()
	activity := m.activeMainContentStatus()
	liveWorkforce := ""
	if !panelActive {
		liveWorkforce = m.liveWorkforceView()
	}
	fixed := renderedLineHeight(header) + 1 + renderedLineHeight(footer) + 1
	if activity != "" {
		fixed += renderedLineHeight(activity) + 1
	}
	if liveWorkforce != "" {
		fixed += renderedLineHeight(liveWorkforce) + 1
	}
	historyHeight := m.height - fixed
	if historyHeight < 1 {
		historyHeight = 1
	}
	return bubbleFrameLayout{
		Header:        header,
		Footer:        footer,
		Activity:      activity,
		LiveWorkforce: liveWorkforce,
		HistoryHeight: historyHeight,
	}
}

// bubbleREPLModel.rightPanelLayoutView implements the right panel layout view operation for
// the bubbleREPLModel receiver.
func (m bubbleREPLModel) rightPanelLayoutView() string {
	panelWidth := m.rightPanelWidth()
	gutterWidth := 1
	mainWidth := m.width - panelWidth - gutterWidth
	if mainWidth < 60 {
		return fitViewport(appStyle.Render(m.mainColumnView(false)), m.width, m.height)
	}
	main := m
	main.width = mainWidth
	panel := m.rightPanelView(panelWidth, m.height)
	joined := lipgloss.JoinHorizontal(
		lipgloss.Top,
		fitViewport(appStyle.Render(main.mainColumnView(true)), mainWidth, m.height),
		strings.Repeat(" ", gutterWidth),
		fitViewport(panel, panelWidth, m.height),
	)
	return fitViewport(joined, m.width, m.height)
}

// bubbleREPLModel.shouldShowRightPanel implements the should show right panel operation for
// the bubbleREPLModel receiver.
func (m bubbleREPLModel) shouldShowRightPanel() bool {
	if m.width <= 120 || m.height < 16 {
		return false
	}
	return m.hasWorkforceState()
}

// bubbleREPLModel.hasWorkforceState implements the has workforce state operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) hasWorkforceState() bool {
	return len(m.workforceTeams) > 0 || len(m.workforceAgents) > 0
}

// bubbleREPLModel.rightPanelWidth implements the right panel width operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) rightPanelWidth() int {
	width := m.width / 3
	if width < 32 {
		width = 32
	}
	if width > 48 {
		width = 48
	}
	return width
}

// bubbleREPLModel.rightPanelView implements the right panel view operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) rightPanelView(width, height int) string {
	switch m.rightPanelTab {
	case bubbleRightPanelTabTeamAgents:
		fallthrough
	default:
		return m.teamAgentsTabView(width, height)
	}
}

// bubbleREPLModel.teamAgentsTabView implements the team agents tab view operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) teamAgentsTabView(width, height int) string {
	if width < 20 {
		width = 20
	}
	innerWidth := max(1, width-2)
	lineBudget := max(1, height-2)
	teams := m.sortedWorkforceTeams()
	agents := m.sortedStandaloneWorkforceAgents()
	activeTeams, activeAgents := m.activeWorkforceCounts()
	var lines []string
	appendLine := func(line string) bool {
		if len(lines) >= lineBudget {
			return false
		}
		lines = append(lines, fitLine(line, innerWidth))
		return true
	}
	appendLine(workforceHeaderStyle.Render("Team progress"))
	appendLine(workforceHeaderStyle.Render("Monitor · Team Agents"))
	summary := fmt.Sprintf("teams %d", len(teams))
	if activeTeams > 0 || activeAgents > 0 {
		summary = fmt.Sprintf("teams %d active %d/%d", len(teams), activeTeams, activeAgents)
	}
	appendLine(workforceStatusStyle.Render(summary))
	if len(teams) == 0 && len(agents) == 0 {
		appendLine(mutedStyle.Render("No active team agents."))
		return panelBoxStyle(width).Render(strings.Join(lines, "\n"))
	}
	hidden := 0
	for _, team := range teams {
		team = normalizeWorkforceTeam(team)
		if !appendLine("  " + formatLiveWorkforceTeamLine(team, innerWidth-2)) {
			hidden++
			break
		}
		for _, agent := range team.Agents {
			agent = normalizeWorkforceAgent(agent)
			if !appendLine("    " + formatLiveWorkforceAgentLineWithFrame(agent, m.frame)) {
				hidden++
				break
			}
			if agent.Activity != "" && !appendLine(workforceAgentStyle.Render("      now: "+agent.Activity)) {
				hidden++
				break
			}
		}
	}
	if len(agents) > 0 && len(lines) < lineBudget {
		appendLine(workforceStatusStyle.Render("  standalone"))
		for _, agent := range agents {
			agent = normalizeWorkforceAgent(agent)
			if !appendLine("    " + formatLiveWorkforceAgentLineWithFrame(agent, m.frame)) {
				hidden++
				break
			}
		}
	}
	if hidden > 0 && len(lines) > 0 {
		lines[len(lines)-1] = workforceAgentStyle.Render(fitLine(fmt.Sprintf("... %d hidden by panel size", hidden), innerWidth))
	}
	return panelBoxStyle(width).Render(strings.Join(lines, "\n"))
}

// panelBoxStyle implements the panel box style operation.
func panelBoxStyle(width int) lipgloss.Style {
	return lipgloss.NewStyle().Width(max(1, width-2)).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#9EA1A8")).Padding(0, 1)
}

// bubbleREPLModel.header implements the header operation for the bubbleREPLModel receiver.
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

// pixelRobotTigerLogo implements the pixel robot tiger logo operation.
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

// bubbleREPLModel.historyView implements the history view operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) historyView() string {
	return m.historyViewForLines(m.visibleHistoryLines())
}

// bubbleREPLModel.historyViewForLines renders the transcript into a fixed-height viewport so
// the prompt/footer stays anchored even when the conversation has only a few lines.
func (m *bubbleREPLModel) historyViewForLines(visible int) string {
	if visible < 1 {
		visible = 1
	}
	var lines []string
	if m.canRenderHistoryTailFast() {
		lines = m.renderHistoryTailLines(visible)
		if len(lines) <= visible {
			return strings.Join(padLinesToHeight(lines, visible), "\n")
		}
		return strings.Join(lines[len(lines)-visible:], "\n")
	}
	lines = m.historyLines()
	if len(lines) <= visible {
		return strings.Join(padLinesToHeight(lines, visible), "\n")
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

func padLinesToHeight(lines []string, height int) []string {
	if height <= 0 || len(lines) >= height {
		return lines
	}
	padded := make([]string, 0, height)
	padded = append(padded, lines...)
	for len(padded) < height {
		padded = append(padded, "")
	}
	return padded
}

// bubbleREPLModel.historyLineCount returns the rendered conversation height, reusing the same
// cache as historyView so scroll math does not render the transcript a second time.
func (m *bubbleREPLModel) historyLineCount() int {
	return len(m.historyLines())
}

// bubbleREPLModel.invalidateHistoryRenderCache marks cached rendered history stale.
func (m *bubbleREPLModel) invalidateHistoryRenderCache() {
	m.historyVersion++
	m.historyRenderCache.Valid = false
}

// bubbleREPLModel.historyLines implements the history lines operation for the bubbleREPLModel
// receiver.
func (m *bubbleREPLModel) historyLines() []string {
	frameKey := m.historyRenderFrameKey()
	if m.historyRenderCache.Valid &&
		m.historyRenderCache.Width == m.width &&
		m.historyRenderCache.Frame == frameKey &&
		m.historyRenderCache.ShowToolOutput == m.showToolOutput &&
		m.historyRenderCache.Busy == m.busy &&
		m.historyRenderCache.HistoryVersion == m.historyVersion {
		return m.historyRenderCache.Lines
	}
	lines := m.renderHistoryLines()
	m.historyRenderCache = bubbleHistoryRenderCache{
		Valid:          true,
		Width:          m.width,
		Frame:          frameKey,
		ShowToolOutput: m.showToolOutput,
		Busy:           m.busy,
		HistoryVersion: m.historyVersion,
		Lines:          lines,
	}
	return lines
}

// bubbleREPLModel.historyRenderFrameKey returns the animation frame value that affects the
// rendered history. Completed/static transcript entries do not depend on animation frames;
// keeping a stable key prevents every spinner tick from rerendering long conversations.
func (m bubbleREPLModel) historyRenderFrameKey() int {
	if m.busy || m.historyHasActiveAnimations() {
		return m.frame
	}
	return 0
}

// bubbleREPLModel.historyHasActiveAnimations reports whether any history entry depends on the
// current animation frame.
func (m bubbleREPLModel) historyHasActiveAnimations() bool {
	for _, entry := range m.history {
		if entry.Running || (entry.Streaming && entry.Finish == "") {
			return true
		}
	}
	return false
}

// bubbleREPLModel.canRenderHistoryTailFast reports whether the current viewport can skip
// rendering old off-screen transcript entries. This is the hot path for long conversations while
// streaming at the bottom of the TUI.
func (m bubbleREPLModel) canRenderHistoryTailFast() bool {
	return m.followTail && len(m.history) > bubbleHistoryTailRenderEntrySeed
}

// bubbleREPLModel.renderHistoryTailLines renders enough trailing history entries to fill the
// visible viewport without walking the entire transcript. If the initial tail is still too short,
// it widens geometrically and falls back to the full renderer only for unusually tall entries.
func (m bubbleREPLModel) renderHistoryTailLines(visible int) []string {
	if visible < 1 {
		visible = 1
	}
	if len(m.history) == 0 {
		return m.renderHistoryLines()
	}
	take := min(len(m.history), max(bubbleHistoryTailRenderEntrySeed, visible/2))
	for pass := 0; pass < bubbleHistoryTailRenderMaxPasses; pass++ {
		lines := m.renderHistoryLinesFrom(max(0, len(m.history)-take))
		if len(lines) >= visible || take >= len(m.history) {
			return lines
		}
		take *= 2
		if take > len(m.history) {
			take = len(m.history)
		}
	}
	return m.renderHistoryLines()
}

// bubbleREPLModel.renderHistoryLinesFrom renders the transcript starting at a history index.
func (m bubbleREPLModel) renderHistoryLinesFrom(start int) []string {
	if start <= 0 {
		return m.renderHistoryLines()
	}
	if start > len(m.history) {
		start = len(m.history)
	}
	tail := m
	tail.history = m.history[start:]
	tail.trimLeadingStreamingAssistantForTail()
	if m.turnSummaryIndex >= start {
		tail.turnSummaryIndex = m.turnSummaryIndex - start
	} else {
		tail.turnSummaryIndex = -1
	}
	return tail.renderHistoryLines()
}

// trimLeadingStreamingAssistantForTail limits live tail rendering to the recent portion of a very
// large streaming answer. The full transcript is still kept in history and used when the user
// scrolls away from the bottom; this only avoids repeatedly markdown-formatting megabytes of
// already off-screen assistant text while following the live tail.
func (m *bubbleREPLModel) trimLeadingStreamingAssistantForTail() {
	if len(m.history) == 0 {
		return
	}
	entry := m.history[0]
	if entry.Role != "assistant" || !entry.Streaming || entry.Finish != "" {
		return
	}
	if utf8.RuneCountInString(entry.Content) <= bubbleStreamingTailRenderRunes {
		return
	}
	excerpt := tailRuneExcerpt(entry.Content, bubbleStreamingTailRenderRunes)
	if excerpt == entry.Content {
		return
	}
	trimmedRunes := utf8.RuneCountInString(entry.Content) - utf8.RuneCountInString(excerpt)
	entry.Content = mutedStyle.Render("… earlier assistant output hidden while streaming …") + "\n" + excerpt
	entry.RevealStart = max(0, entry.RevealStart-trimmedRunes)
	entry.RevealEnd = max(entry.RevealStart, entry.RevealEnd-trimmedRunes)
	m.history[0] = entry
}

// tailRuneExcerpt returns a line-friendly suffix of s containing at most maxRunes runes.
func tailRuneExcerpt(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	start := len(runes) - maxRunes
	for start < len(runes) && runes[start] != '\n' {
		start++
	}
	if start >= len(runes) {
		start = len(runes) - maxRunes
	} else if start < len(runes)-1 {
		start++
	}
	return string(runes[start:])
}

// bubbleREPLModel.renderHistoryLines renders the full conversation transcript
// using a Flutter-like structure: user bubbles (right-aligned), assistant blocks
// with status lines, reasoning blocks, tool activity, and turn summaries.
func (m bubbleREPLModel) renderHistoryLines() []string {
	contentWidth := max(20, m.width-4)
	var lines []string
	i := 0
	for i < len(m.history) {
		entry := m.history[i]
		switch entry.Role {
		case "user":
			lines = append(lines, renderUserBlock(entry, contentWidth, m.width)...)
			i++
		case "assistant":
			// Group assistant + its trailing tools + summary into one block
			block := renderAssistantBlockAsFlutter(entry, i, m, contentWidth, m.frame)
			lines = append(lines, block...)
			// Skip past assistant and its tool loop
			i++
			for i < len(m.history) && m.history[i].Role == "tool" {
				i++
			}
		case "tool":
			// Standalone tools (before any assistant) — render inline
			j := i + 1
			for j < len(m.history) && m.history[j].Role == "tool" && sameToolLoop(m.history[i], m.history[j]) {
				j++
			}
			block := renderToolSectionWithFrame(m.history[i:j], m.width, m.showToolOutput, m.frame)
			lines = append(lines, block...)
			i = j
		case "error":
			lines = append(lines, renderErrorBlock(entry, contentWidth)...)
			i++
		case "system":
			for _, line := range wrapText(entry.Content, contentWidth) {
				lines = append(lines, mutedStyle.Render(line))
			}
			lines = append(lines, "")
			i++
		case "workforce":
			lines = append(lines, renderWorkforceBlock(entry.Content, contentWidth)...)
			i++
		default:
			i++
		}
	}
	if len(lines) == 0 {
		return []string{mutedStyle.Render("Type a message below. Use /help for commands, /exit to quit.")}
	}
	return lines
}

// bubbleREPLModel.turnSummaryAfterHistoryEntry renders optional completed-turn summary
// content after the final history entry that belongs to the summarized turn.
func (m bubbleREPLModel) turnSummaryAfterHistoryEntry(start, end int) string {
	if m.busy || start < 0 || end < start || end >= len(m.history) {
		return ""
	}
	if m.turnEndIndex(start) != end {
		return ""
	}
	summaryStart := m.turnStartIndex(start)
	if summaryStart < 0 || summaryStart > end {
		return ""
	}
	hasTurnArtifact := false
	for i := summaryStart; i <= end; i++ {
		entry := m.history[i]
		if len(entry.ChangedFiles) > 0 || len(entry.ChangedStats) > 0 || len(entry.PreviewImages) > 0 {
			hasTurnArtifact = true
			break
		}
		if entry.Role == "tool" && IsWriteTool(entry.ToolName) {
			if path := ExtractFilePath(entry.ToolInput); path != nil {
				hasTurnArtifact = true
				break
			}
		}
	}
	if !hasTurnArtifact {
		return ""
	}
	var stats []changedFileSummary
	for i := summaryStart; i <= end; i++ {
		stats = mergeChangedFileSummaries(stats, m.history[i].ChangedStats...)
	}
	if len(stats) == 0 {
		return ""
	}
	return strings.Join(renderChangedFilesSummary(changedFilePathsFromSummaries(stats), stats, max(20, m.width-4)), "\n") + "\n"
}

// bubbleREPLModel.turnStartIndex returns the first assistant/tool entry after the user prompt
// that started the turn containing index.
func (m bubbleREPLModel) turnStartIndex(index int) int {
	start := 0
	for i := index; i >= 0; i-- {
		if m.history[i].Role == "user" {
			start = i + 1
			break
		}
	}
	return start
}

// bubbleREPLModel.turnEndIndex returns the last assistant/tool entry before the next user turn.
func (m bubbleREPLModel) turnEndIndex(index int) int {
	end := len(m.history) - 1
	for i := index + 1; i < len(m.history); i++ {
		if m.history[i].Role == "user" {
			end = i - 1
			break
		}
	}
	for end >= index {
		switch m.history[end].Role {
		case "assistant", "tool":
			return end
		}
		end--
	}
	return index
}

// bubbleREPLModel.activeMainContentStatus implements the active main content status operation
// for the bubbleREPLModel receiver.
func (m bubbleREPLModel) activeMainContentStatus() string {
	if !m.busy || m.askPrompt != nil {
		return ""
	}
	return renderActiveMainContentStatusLine("Thinking", m.frame, activeMainContentStatusSuffix(m), m.width)
}

// activeMainContentStatusSuffix implements the active main content status suffix operation.
func activeMainContentStatusSuffix(m bubbleREPLModel) string {
	if metrics := formatLLMDecodeMetrics(m.llmPromptTime, m.llmTTFT, m.llmDecodeTime, m.llmTokenSpeed, m.llmOutputTokens); metrics != "" {
		return mutedStyle.Render(" · ") + providerStatusStyle.Render(metrics)
	}
	if running := m.runningToolCount(); running > 1 {
		return mutedStyle.Render(" · ") + toolParallelStyle.Render(fmt.Sprintf("tools %d", running))
	}
	return ""
}

// renderActiveMainContentStatusLine implements the render active main content status line operation.
func renderActiveMainContentStatusLine(phase string, frame int, suffix string, width int) string {
	label := animatedPhaseLabel(phase, frame)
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

// bubbleREPLModel.footer implements the footer operation for the bubbleREPLModel receiver.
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
	if AutoByTastetatus := m.AutoByTasteFooterLine(); AutoByTastetatus != "" {
		lines = append(lines, wrapFooterLine("  "+AutoByTastetatusStyle.Render("AutoByTaste: "+AutoByTastetatus), m.width)...)
	}
	footerHelp := "  ·  ctrl+o details · pgup/pgdn input history · mouse scroll"
	if m.shouldShowRightPanel() && m.cfg.WorkforceStatus != nil {
		footerHelp = "  ·  ctrl+r refresh teams · ctrl+o details · pgup/pgdn input history · mouse scroll"
	}
	lines = append(lines, wrapFooterLine("  "+session+help+mutedStyle.Render(footerHelp), m.width)...)
	return strings.Join(lines, "\n")
}

// bubbleREPLModel.queuedInputLines implements the queued input lines operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.askPromptLines implements the ask prompt lines operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.slashSuggestions implements the slash suggestions operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) slashSuggestions() []slashSuggestion {
	if m.busy || m.askPrompt != nil {
		return nil
	}
	input := string(m.input)
	if !strings.HasPrefix(input, "/") {
		return nil
	}
	if strings.Contains(strings.TrimPrefix(input, "/"), " ") {
		argSuggestions := commandspkg.SuggestSlashCommandArguments(input, 9)
		suggestions := make([]slashSuggestion, 0, len(argSuggestions))
		for _, item := range argSuggestions {
			suggestions = append(suggestions, slashSuggestion{Command: item.Command, Summary: item.Summary, Hint: item.Hint})
		}
		return suggestions
	}
	var commands []string
	query := strings.TrimPrefix(strings.TrimSpace(input), "/")
	if query == "" {
		commands = commandspkg.DefaultSlashCommandSuggestions(9)
	} else {
		commands = commandspkg.SuggestSlashCommands(input, 9)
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

// bubbleREPLModel.slashSuggestionLines implements the slash suggestion lines operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.moveSlashSelection implements the move slash selection operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.acceptSlashSuggestion implements the accept slash suggestion operation for
// the bubbleREPLModel receiver.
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

// bubbleREPLModel.clampSlashSelection implements the clamp slash selection operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.moveAskSelection implements the move ask selection operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.toggleAskSelection implements the toggle ask selection operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.selectedAskAnswer implements the selected ask answer operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.providerStatus implements the provider status operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.providerStatusRenderStyle implements the provider status render style
// operation for the bubbleREPLModel receiver.
func (m bubbleREPLModel) providerStatusRenderStyle() lipgloss.Style {
	if m.finish != "" {
		return providerDoneStatusStyle
	}
	return providerStatusStyle
}

// bubbleREPLModel.activePhaseLabel implements the active phase label operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.runningToolPhase implements the running tool phase operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) runningToolPhase() string {
	for i := len(m.history) - 1; i >= 0; i-- {
		entry := m.history[i]
		if entry.Role == "tool" && entry.Running {
			return toolPhaseLabel(entry.ToolName)
		}
	}
	return ""
}

// bubbleREPLModel.contextWindowFooterLines implements the context window footer lines
// operation for the bubbleREPLModel receiver.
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

// contextWindowStyle implements the context window style operation.
func contextWindowStyle(percent uint32) lipgloss.Style {
	if percent >= 90 {
		return contextDangerStyle
	}
	if percent >= 75 {
		return contextWarnStyle
	}
	return contextOKStyle
}

// contextProgressBar implements the context progress bar operation.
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

// bubbleREPLModel.appendStreamingAssistant implements the append streaming assistant operation
// for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) appendStreamingAssistant(delta string) {
	if m.lastHistoryRole() == "tool" {
		m.currentToolLoop = 0
	}
	idx := m.streamingAssistantIndex()
	if idx < 0 {
		m.history = append(m.history, bubbleEntry{Role: "assistant", Streaming: true})
		idx = len(m.history) - 1
	}
	start := m.history[idx].RevealEnd
	if start == 0 && m.history[idx].Content != "" {
		start = utf8.RuneCountInString(m.history[idx].Content)
	}
	m.history[idx].Content += delta
	end := start + utf8.RuneCountInString(delta)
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

// bubbleREPLModel.appendSystemNotice implements the append system notice operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.appendToolEntries implements the append tool entries operation for the
// bubbleREPLModel receiver.
func (m *bubbleREPLModel) appendToolEntries(tools []BubbleREPLToolBlock, duration time.Duration) {
	if len(tools) == 0 {
		return
	}
	loopID := m.ensureToolLoopID()
	for _, tool := range tools {
		m.upsertToolEntryInLoop(tool, duration, loopID)
	}
}

// bubbleREPLModel.upsertToolEntry implements the upsert tool entry operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.upsertToolEntryInLoop implements the upsert tool entry in loop operation for
// the bubbleREPLModel receiver.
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

// bubbleREPLModel.toolLoopIDForUse implements the tool loop id for use operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.ensureToolLoopID implements the ensure tool loop id operation for the
// bubbleREPLModel receiver.
func (m *bubbleREPLModel) ensureToolLoopID() int {
	if m.currentToolLoop == 0 {
		m.currentToolLoop = m.nextToolLoopID()
	}
	return m.currentToolLoop
}

// bubbleREPLModel.nextToolLoopID implements the next tool loop id operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) nextToolLoopID() int {
	maxID := m.currentToolLoop
	for _, entry := range m.history {
		if entry.ToolLoopID > maxID {
			maxID = entry.ToolLoopID
		}
	}
	return maxID + 1
}

// bubbleREPLModel.lastHistoryRole implements the last history role operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) lastHistoryRole() string {
	for i := len(m.history) - 1; i >= 0; i-- {
		if m.history[i].Role != "" {
			return m.history[i].Role
		}
	}
	return ""
}

// sameToolLoop implements the same tool loop operation.
func sameToolLoop(a, b bubbleEntry) bool {
	return toolLoopIDForGrouping(a) == toolLoopIDForGrouping(b)
}

// toolLoopIDForGrouping implements the tool loop id for grouping operation.
func toolLoopIDForGrouping(entry bubbleEntry) int {
	if entry.ToolLoopID != 0 {
		return entry.ToolLoopID
	}
	return -1
}

// collectTurnDiff implements the collect turn diff operation.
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

// bubbleREPLModel.applyTurnDiffSummary implements the apply turn diff summary operation for
// the bubbleREPLModel receiver.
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

// bubbleREPLModel.completeEmptyStreamingAssistantWithChangedFiles implements the complete
// empty streaming assistant with changed files operation for the bubbleREPLModel receiver.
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

// changedFilesAssistantSummary implements the changed files assistant summary operation.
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

// bubbleREPLModel.recordChangedFilesFromToolEntry implements the record changed files from
// tool entry operation for the bubbleREPLModel receiver.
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

// bubbleREPLModel.applyTurnChangedFilesToSummary implements the apply turn changed files to
// summary operation for the bubbleREPLModel receiver.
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

// bubbleREPLModel.rebuildTurnChangedFilesFromHistory implements the rebuild turn changed files
// from history operation for the bubbleREPLModel receiver.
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

// bubbleREPLModel.markParallelRunningTools implements the mark parallel running tools
// operation for the bubbleREPLModel receiver.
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

// bubbleREPLModel.runningToolCount implements the running tool count operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) runningToolCount() int {
	count := 0
	for _, entry := range m.history {
		if entry.Role == "tool" && entry.Running {
			count++
		}
	}
	return count
}

// bubbleREPLModel.mergeWorkforceEvent implements the merge workforce event operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.activeWorkforceCounts implements the active workforce counts operation for
// the bubbleREPLModel receiver.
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

// bubbleREPLModel.workforceFooterLines implements the workforce footer lines operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.liveWorkforceView implements the live workforce view operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.liveWorkforceLineBudget implements the live workforce line budget operation
// for the bubbleREPLModel receiver.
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

// bubbleREPLModel.sortedWorkforceTeams implements the sorted workforce teams operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.sortedStandaloneWorkforceAgents implements the sorted standalone workforce
// agents operation for the bubbleREPLModel receiver.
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

// bubbleREPLModel.hasStreamingAssistant implements the has streaming assistant operation for
// the bubbleREPLModel receiver.
func (m bubbleREPLModel) hasStreamingAssistant() bool {
	return m.streamingAssistantIndex() >= 0
}

// bubbleREPLModel.streamingAssistantIndex implements the streaming assistant index operation
// for the bubbleREPLModel receiver.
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

// bubbleREPLModel.streamingAssistantContentEmpty implements the streaming assistant content
// empty operation for the bubbleREPLModel receiver.
func (m bubbleREPLModel) streamingAssistantContentEmpty() bool {
	idx := m.streamingAssistantIndex()
	return idx >= 0 && strings.TrimSpace(m.history[idx].Content) == ""
}

// isAssistantContinuationDelta implements the is assistant continuation delta operation.
func isAssistantContinuationDelta(delta string) bool {
	if delta == "" {
		return false
	}
	trimmed := strings.TrimLeft(delta, " \t\r\n")
	if trimmed == "" {
		return true
	}
	first, _ := utf8.DecodeRuneInString(trimmed)
	return first == 0 || !unicode.IsUpper(first)
}

// bubbleREPLModel.trailingToolEntriesCompleted reports whether the current trailing tool block
// has no live tool entries, allowing a later lowercase delta to be reconciled as a continuation
// of the assistant text that preceded those completed tool results.
func (m bubbleREPLModel) trailingToolEntriesCompleted() bool {
	seenTool := false
	for i := len(m.history) - 1; i >= 0; i-- {
		switch m.history[i].Role {
		case "tool":
			seenTool = true
			if m.history[i].Running {
				return false
			}
			continue
		case "assistant":
			return seenTool
		case "user":
			return false
		default:
			if strings.TrimSpace(m.history[i].Role) != "" {
				return false
			}
		}
	}
	return false
}

// bubbleREPLModel.latestAssistantBeforeTrailingToolsIndex implements the latest assistant
// before trailing tools index operation for the bubbleREPLModel receiver.
func (m bubbleREPLModel) latestAssistantBeforeTrailingToolsIndex() int {
	for i := len(m.history) - 1; i >= 0; i-- {
		switch m.history[i].Role {
		case "tool":
			continue
		case "assistant":
			return i
		case "user":
			return -1
		default:
			if strings.TrimSpace(m.history[i].Role) != "" {
				return -1
			}
		}
	}
	return -1
}

// bubbleREPLModel.mergeStreamingAssistantOutput implements the merge streaming assistant
// output operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) mergeStreamingAssistantOutput(output string) {
	idx := m.streamingAssistantIndex()
	if idx < 0 {
		return
	}
	output = strings.TrimRight(output, "\r\n")
	if strings.TrimSpace(output) == "" {
		return
	}
	current := strings.TrimRight(m.history[idx].Content, "\n")
	merged := mergeAssistantStreamAndFinalOutput(current, output)
	if merged != current {
		m.history[idx].Content = merged
	}
}

// mergeAssistantStreamAndFinalOutput reconciles a live stream buffer with the
// final turn output returned by the submit handler. Some local providers return
// the complete assistant text at turn completion after already streaming deltas;
// appending that final text makes the TUI show the same assistant answer twice.
func mergeAssistantStreamAndFinalOutput(current, output string) string {
	current = strings.TrimRight(current, "\n")
	output = strings.TrimRight(output, "\r\n")
	if strings.TrimSpace(current) == "" {
		return output
	}
	if strings.TrimSpace(output) == "" {
		return current
	}
	if current == output || strings.Contains(current, output) {
		return current
	}
	if assistantTextEquivalentForMerge(current, output) || assistantFinalOutputOnlyRepeatsCurrent(current, output) {
		return current
	}
	if strings.HasPrefix(output, current) {
		return output
	}
	if strings.Contains(output, current) {
		suffix := output[strings.Index(output, current)+len(current):]
		if strings.TrimSpace(suffix) == "" {
			return current
		}
		return current + suffix
	}
	if assistantTextContainsForMerge(output, current) {
		return current
	}
	if strings.TrimSpace(current) == strings.TrimSpace(output) {
		return current
	}
	if overlap := assistantTextOverlapSuffixPrefix(current, output); overlap > 0 {
		return current + output[overlap:]
	}
	if overlap := assistantTextOverlapSuffixPrefix(output, current); overlap > 0 {
		return output + current[overlap:]
	}
	return current + "\n" + output
}

// assistantTextOverlapSuffixPrefix returns the largest byte length where a suffix of a
// equals a prefix of b. It only reports non-trivial overlaps so unrelated repeated short
// words do not hide real final output.
func assistantTextOverlapSuffixPrefix(a, b string) int {
	maxOverlap := min(len(a), len(b))
	for n := maxOverlap; n > 0; n-- {
		if a[len(a)-n:] == b[:n] && assistantTextOverlapMeaningful(n, a, b) {
			return n
		}
	}
	return 0
}

// assistantTextOverlapMeaningful implements the assistant text overlap meaningful operation.
func assistantTextOverlapMeaningful(n int, a, b string) bool {
	if n >= min(len(a), len(b)) {
		return true
	}
	if n >= 32 {
		return true
	}
	overlap := a[len(a)-n:]
	if strings.HasPrefix(overlap, "- ") || strings.HasPrefix(overlap, "* ") {
		return true
	}
	return strings.ContainsAny(overlap, "\n.!?;:")
}

// assistantTextEquivalentForMerge compares assistant text after normalizing carriage returns
// and whitespace. Local providers can return final text with terminal CR artifacts even when the
// streamed content already contains the same answer.
func assistantTextEquivalentForMerge(a, b string) bool {
	return assistantTextMergeKey(a) == assistantTextMergeKey(b)
}

// assistantTextContainsForMerge is a whitespace/CR-tolerant containment check used only to
// reconcile streamed assistant text with a provider's final output payload.
func assistantTextContainsForMerge(haystack, needle string) bool {
	haystackKey := assistantTextMergeKey(haystack)
	needleKey := assistantTextMergeKey(needle)
	return needleKey != "" && strings.Contains(haystackKey, needleKey)
}

// assistantFinalOutputOnlyRepeatsCurrent returns true when the final provider output is only one
// or more copies of the already streamed assistant text. This avoids rendering local-provider
// final payload echoes as duplicate assistant paragraphs.
func assistantFinalOutputOnlyRepeatsCurrent(current, output string) bool {
	currentKey := assistantTextMergeKey(current)
	outputKey := assistantTextMergeKey(output)
	if currentKey == "" || outputKey == "" || outputKey == currentKey {
		return outputKey == currentKey
	}
	if !strings.HasPrefix(outputKey, currentKey) {
		return false
	}
	rest := strings.TrimSpace(outputKey)
	for rest != "" {
		if !strings.HasPrefix(rest, currentKey) {
			return false
		}
		rest = strings.TrimSpace(rest[len(currentKey):])
	}
	return true
}

func assistantTextMergeKey(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return strings.Join(strings.Fields(value), " ")
}

// bubbleREPLModel.updateTokenSpeed implements the update token speed operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.removeEmptyStreamingAssistant implements the remove empty streaming
// assistant operation for the bubbleREPLModel receiver.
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

// bubbleREPLModel.updateContextWindow implements the update context window operation for the
// bubbleREPLModel receiver.
func (m *bubbleREPLModel) updateContextWindow(contextWindow BubbleREPLContextWindow) {
	if contextWindow.Used > 0 || contextWindow.Max > 0 {
		m.ctxUsed = contextWindow.Used
	}
	if contextWindow.Max > 0 {
		m.ctxMax = contextWindow.Max
	}
}

// bubbleREPLModel.updateAutoByTastetatus implements the update AutoByTaste status operation for
// the bubbleREPLModel receiver.
func (m *bubbleREPLModel) updateAutoByTastetatus(status *runtimepkg.AutoByTastePublicStatus) {
	if status == nil {
		return
	}
	copy := *status
	m.AutoByTastetatus = &copy
}

// bubbleREPLModel.AutoByTasteFooterLine implements the AutoByTaste footer line operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) AutoByTasteFooterLine() string {
	if m.AutoByTastetatus == nil || !m.AutoByTastetatus.Active {
		return ""
	}
	label := strings.TrimSpace(m.AutoByTastetatus.Skill)
	if label == "" {
		label = "active"
	}
	state := "gate active"
	switch m.AutoByTastetatus.Status {
	case runtimepkg.AutoByTastetatusAwaitingUserReview:
		state = "awaiting review"
	case runtimepkg.AutoByTastetatusCleared:
		state = "cleared"
	}
	return label + " · " + state
}

// bubbleREPLModel.updateProviderInfo implements the update provider info operation for the
// bubbleREPLModel receiver.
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

// bubbleREPLModel.finishStreamingAssistant implements the finish streaming assistant operation
// for the bubbleREPLModel receiver.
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

// bubbleREPLModel.scrollBy implements the scroll by operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) scrollBy(delta int) {
	if m.followTail && delta < 0 {
		m.scrollToBottom()
	}
	m.scroll += delta
	m.clampScroll()
	m.followTail = m.isScrolledToBottom()
}

// bubbleREPLModel.scrollAfterHistoryChange implements the scroll after history change
// operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) scrollAfterHistoryChange() {
	m.invalidateHistoryRenderCache()
	if m.followTail {
		// Keep the live bottom view cheap for long conversations. Computing the exact
		// bottom scroll offset renders the whole transcript; defer that work until the
		// user explicitly scrolls away from the tail.
		return
	}
	m.clampScroll()
}

// bubbleREPLModel.scrollToBottom implements the scroll to bottom operation for the
// bubbleREPLModel receiver.
func (m *bubbleREPLModel) scrollToBottom() {
	lines := m.historyLineCount()
	visible := m.visibleHistoryLines()
	m.scroll = lines - visible
	if m.scroll < 0 {
		m.scroll = 0
	}
	m.followTail = true
}

// bubbleREPLModel.clampScroll implements the clamp scroll operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) clampScroll() {
	lines := m.historyLineCount()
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

// bubbleREPLModel.isScrolledToBottom implements the is scrolled to bottom operation for the
// bubbleREPLModel receiver.
func (m *bubbleREPLModel) isScrolledToBottom() bool {
	lines := m.historyLineCount()
	visible := m.visibleHistoryLines()
	maxScroll := lines - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	return m.scroll >= maxScroll
}

// bubbleREPLModel.visibleHistoryLines implements the visible history lines operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) visibleHistoryLines() int {
	return m.frameLayout(false).HistoryHeight
}

// bubbleREPLModel.staticChromeHeight implements the static chrome height operation for the
// bubbleREPLModel receiver.
func (m bubbleREPLModel) staticChromeHeight() int {
	// View renders the startup/header banner, then a newline, then the history,
	// then a newline before the footer. Use the actual rendered heights instead
	// of a fixed constant so the conversation viewport cannot extend underneath
	// the header/banner or footer when either grows.
	return renderedLineHeight(m.header()) + 1 + renderedLineHeight(m.footer()) + 1
}

// renderedLineHeight implements the rendered line height operation.
func renderedLineHeight(s string) int {
	if s == "" {
		return 0
	}
	return lipgloss.Height(s)
}

// visibleHistoryLines implements the visible history lines operation.
func visibleHistoryLines(height int) int {
	visible := height - 10
	if visible < 1 {
		return 1
	}
	return visible
}
