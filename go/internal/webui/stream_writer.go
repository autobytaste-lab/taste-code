package webui

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

type streamWriter struct {
	mu            sync.Mutex
	encoder       *json.Encoder
	flusher       http.Flusher
	flushInterval time.Duration
	lastFlush     time.Time
	pendingFlush  bool
}

func (w *streamWriter) Write(event streamEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.encoder.Encode(event); err != nil {
		return
	}
	if w.shouldFlushLocked(event) {
		w.flushLocked()
	}
}

func (w *streamWriter) shouldFlushLocked(event streamEvent) bool {
	if w.flusher == nil {
		return false
	}
	if streamEventFlushesImmediately(event) {
		return true
	}
	interval := w.flushInterval
	if interval == 0 {
		interval = turnStreamFlushInterval
	}
	if interval <= 0 {
		return true
	}
	now := time.Now()
	if w.lastFlush.IsZero() || now.Sub(w.lastFlush) >= interval {
		return true
	}
	w.pendingFlush = true
	return false
}

func (w *streamWriter) flushLocked() {
	w.flusher.Flush()
	w.lastFlush = time.Now()
	w.pendingFlush = false
}

func (w *streamWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.flusher == nil || !w.pendingFlush {
		return
	}
	w.flushLocked()
}

func streamEventFlushesImmediately(event streamEvent) bool {
	switch event.Type {
	case "text", "thinking", "reasoning":
		return false
	default:
		return true
	}
}

func submitResultFromTUI(result tui.BubbleREPLSubmitResult, turnSummary *turnSummaryDTO) *submitResultDTO {
	tools := make([]toolDTO, 0, len(result.Tools))
	for _, tool := range result.Tools {
		tools = append(tools, *toolFromTUI(tool))
	}
	return &submitResultDTO{
		Output:      result.Output,
		Tools:       tools,
		Context:     contextFromTUI(result.ContextWindow),
		Provider:    providerFromTUI(result.Provider),
		TurnSummary: turnSummary,
	}
}

func contextFromTUI(contextWindow tui.BubbleREPLContextWindow) contextDTO {
	used := contextWindow.Used
	rawUsed := uint32(0)
	overLimit := contextWindow.Max > 0 && contextWindow.Used > contextWindow.Max
	if overLimit {
		rawUsed = contextWindow.Used
		used = contextWindow.Max
	}
	return contextDTO{
		Used:      used,
		Max:       contextWindow.Max,
		RawUsed:   rawUsed,
		OverLimit: overLimit,
	}
}

func toolFromTUI(tool tui.BubbleREPLToolBlock) *toolDTO {
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		name = "tool"
	}
	return &toolDTO{
		ID:         tool.ToolUseID,
		Name:       name,
		Input:      tool.Input,
		Output:     tool.Output,
		ImagePaths: append([]string(nil), tool.ImagePaths...),
		ImageURLs:  imageAssetURLs(tool.ImagePaths),
		IsError:    tool.IsError,
		Running:    tool.Running,
	}
}

func tokenSpeedFromTUI(speed tui.BubbleREPLTokenSpeed) *tokenSpeedDTO {
	return &tokenSpeedDTO{
		OutputTokens:       speed.OutputTokens,
		TokensPerSecond:    speed.TokensPerSecond,
		PromptProcessingMS: speed.PromptProcessingTime.Milliseconds(),
		TimeToFirstTokenMS: speed.TimeToFirstToken.Milliseconds(),
		DecodeMS:           speed.DecodeTime.Milliseconds(),
	}
}

func compactionFromTUI(event tui.BubbleREPLCompactionEvent) *compactionDTO {
	return &compactionDTO{
		Reason:              event.Reason,
		TaskKind:            event.TaskKind,
		BackupID:            event.BackupID,
		RemovedMessageCount: event.RemovedMessageCount,
		BeforeTokens:        event.BeforeTokens,
		AfterTokens:         event.AfterTokens,
	}
}

func workforceFromTUI(event tui.BubbleREPLWorkforceEvent) *workforceDTO {
	return &workforceDTO{
		Source: event.Source,
		Teams:  append([]tui.BubbleREPLTeamStatus(nil), event.Teams...),
		Agents: append([]tui.BubbleREPLAgentStatus(nil), event.Agents...),
	}
}

func providerFromTUI(provider *tui.BubbleREPLProviderInfo) *providerDTO {
	if provider == nil {
		return nil
	}
	return &providerDTO{
		Model:          provider.Model,
		Provider:       provider.Provider,
		ProviderHealth: provider.ProviderHealth,
		ProviderError:  provider.ProviderError,
		ContextMax:     provider.ContextMax,
	}
}
