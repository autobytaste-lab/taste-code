// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import "sync"

type turnEventHub struct {
	mu          sync.Mutex
	nextSeq     int64
	history     []streamEvent
	subscribers map[chan streamEvent]struct{}
	closed      bool
	persistent  *persistentTurnEventSink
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
	h.history = append(h.history, event)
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
	h.history = append(h.history, event)
	subscribers := make([]chan streamEvent, 0, len(h.subscribers))
	for subscriber := range h.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	h.mu.Unlock()
	for _, subscriber := range subscribers {
		sendTurnEventToSubscriber(subscriber, event)
	}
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
