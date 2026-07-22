// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import "sync"

const (
	// turnEventHubMaxRetainedEvents caps per-turn replay/display memory. Live
	// subscribers still receive every event as it is published; only late replay
	// and backend display snapshots are bounded.
	turnEventHubMaxRetainedEvents = 4096
	turnEventHubMaxRetainedBytes  = 4 * 1024 * 1024
)

type turnEventHub struct {
	mu            sync.Mutex
	nextSeq       int64
	history       []streamEvent
	historyBytes  int
	subscribers   map[chan streamEvent]struct{}
	closed        bool
	persistent    *persistentTurnEventSink
	retainedStart int64
}

// newTurnEventHub implements the new turn event hub operation.
func newTurnEventHub() *turnEventHub {
	return &turnEventHub{
		subscribers: make(map[chan streamEvent]struct{}),
	}
}

func newPersistentTurnEventHub(sink *persistentTurnEventSink) *turnEventHub {
	hub := newTurnEventHub()
	hub.persistent = sink
	return hub
}

// turnEventHub.Publish implements the publish operation for the turnEventHub receiver.
func (h *turnEventHub) Publish(event streamEvent) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.nextSeq++
	event.Seq = h.nextSeq
	h.appendRetainedLocked(event)
	subscribers := make([]chan streamEvent, 0, len(h.subscribers))
	for subscriber := range h.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	var invalidations []streamEvent
	if h.persistent != nil {
		invalidations = h.persistent.Publish(event)
	}
	h.mu.Unlock()
	for _, subscriber := range subscribers {
		sendTurnEventToSubscriber(subscriber, event)
	}
	for _, invalidation := range invalidations {
		h.publishDerived(invalidation)
	}
}

func (h *turnEventHub) publishDerived(event streamEvent) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.nextSeq++
	event.Seq = h.nextSeq
	h.appendRetainedLocked(event)
	subscribers := make([]chan streamEvent, 0, len(h.subscribers))
	for subscriber := range h.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	h.mu.Unlock()
	for _, subscriber := range subscribers {
		sendTurnEventToSubscriber(subscriber, event)
	}
}

func (h *turnEventHub) appendRetainedLocked(event streamEvent) {
	h.history = append(h.history, event)
	h.historyBytes += retainedStreamEventBytes(event)
	h.pruneRetainedLocked()
}

func (h *turnEventHub) pruneRetainedLocked() {
	trim := 0
	for trim < len(h.history) && (len(h.history)-trim > turnEventHubMaxRetainedEvents || h.historyBytes > turnEventHubMaxRetainedBytes) {
		h.historyBytes -= retainedStreamEventBytes(h.history[trim])
		trim++
	}
	if trim == 0 {
		return
	}
	h.retainedStart = h.history[trim-1].Seq
	remaining := len(h.history) - trim
	if remaining == 0 {
		h.history = h.history[:0]
		if cap(h.history) > turnEventHubMaxRetainedEvents {
			h.history = nil
		}
		return
	}
	if trim > cap(h.history)/2 {
		compacted := make([]streamEvent, remaining)
		copy(compacted, h.history[trim:])
		h.history = compacted
		return
	}
	copy(h.history, h.history[trim:])
	for i := remaining; i < len(h.history); i++ {
		h.history[i] = streamEvent{}
	}
	h.history = h.history[:remaining]
}

func retainedStreamEventBytes(event streamEvent) int {
	size := len(event.Type) + len(event.ChatID) + len(event.Text) + len(event.Reasoning) + len(event.Status) + len(event.FinishReason) + len(event.Error) + len(event.TurnID) + len(event.EventID) + len(event.View) + len(event.AssistantMessageID) + len(event.DerivedThroughEventID)
	if event.Tool != nil {
		size += len(event.Tool.ID) + len(event.Tool.Name) + len(event.Tool.Input) + len(event.Tool.Output)
	}
	if event.Ask != nil {
		size += len(event.Ask.ID) + len(event.Ask.Question)
		for _, option := range event.Ask.Options {
			size += len(option)
		}
	}
	if event.Result != nil {
		size += len(event.Result.ChatID) + len(event.Result.Output)
		for _, tool := range event.Result.Tools {
			size += len(tool.ID) + len(tool.Name) + len(tool.Input) + len(tool.Output)
		}
		if event.Result.TurnSummary != nil {
			size += len(event.Result.TurnSummary.GitDiff) + len(event.Result.TurnSummary.Error)
			for _, file := range event.Result.TurnSummary.ChangedFiles {
				size += len(file.Path) + len(file.Status)
			}
		}
	}
	if event.UIErrors != nil {
		size += len(event.UIErrors.Summary) + len(event.UIErrors.SuggestedPrompt)
		for _, uiErr := range event.UIErrors.Errors {
			size += len(uiErr.Message) + len(uiErr.Stack) + len(uiErr.Context)
		}
	}
	// Add a small fixed overhead estimate for struct fields/pointers so many
	// tiny token events are also bounded by memory, not just string payloads.
	return size + 256
}

// sendTurnEventToSubscriber implements the send turn event to subscriber operation.
func sendTurnEventToSubscriber(subscriber chan streamEvent, event streamEvent) {
	defer func() {
		_ = recover()
	}()
	subscriber <- event
}

// turnEventHub.Subscribe implements the subscribe operation for the turnEventHub receiver.
func (h *turnEventHub) Subscribe(afterSeq int64) (<-chan streamEvent, func()) {
	if h == nil {
		ch := make(chan streamEvent)
		close(ch)
		return ch, func() {}
	}
	h.mu.Lock()
	replay := make([]streamEvent, 0, len(h.history))
	for _, event := range h.history {
		if event.Seq > afterSeq {
			replay = append(replay, event)
		}
	}
	ch := make(chan streamEvent, len(replay)+256)
	for _, event := range replay {
		ch <- event
	}
	if h.closed {
		close(ch)
		h.mu.Unlock()
		return ch, func() {}
	}
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subscribers, ch)
			h.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

// turnEventHub.Close closes resources used by close for the turnEventHub receiver.
func (h *turnEventHub) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	subscribers := make([]chan streamEvent, 0, len(h.subscribers))
	for subscriber := range h.subscribers {
		subscribers = append(subscribers, subscriber)
		delete(h.subscribers, subscriber)
	}
	h.mu.Unlock()
	for _, subscriber := range subscribers {
		close(subscriber)
	}
}

// turnEventHub.Closed closes resources used by d for the turnEventHub receiver.
func (h *turnEventHub) Closed() bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

// turnEventHub.LastSeq implements the last seq operation for the turnEventHub receiver.
func (h *turnEventHub) LastSeq() int64 {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.nextSeq
}

// turnEventHub.Snapshot returns a copy of retained stream events for backend-owned display
// projection. Callers must treat the returned events as immutable values.
func (h *turnEventHub) Snapshot() []streamEvent {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]streamEvent, len(h.history))
	copy(out, h.history)
	return out
}

// turnEventHub.EventCount returns the number of retained events.
func (h *turnEventHub) EventCount() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.history)
}

func (h *turnEventHub) RetainedStartSeq() int64 {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.retainedStart
}
