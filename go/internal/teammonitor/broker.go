// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package teammonitor

import (
	"fmt"
	"sync"
	"time"
)

// Broker publishes live events and retains a bounded replay buffer.
type Broker struct {
	mu         sync.Mutex
	bufferSize int
	nextID     int64
	sequence   int64
	buffer     []Event
	subs       map[int64]subscription
	listeners  map[int64]chan Event
	nextSubID  int64
}

type subscription struct {
	filter Filter
	ch     chan Event
}

// NewBroker constructs a broker that retains at most bufferSize events.
func NewBroker(bufferSize int) *Broker {
	if bufferSize < 0 {
		bufferSize = 0
	}
	return &Broker{
		bufferSize: bufferSize,
		buffer:     make([]Event, 0, bufferSize),
		subs:       make(map[int64]subscription),
		listeners:  make(map[int64]chan Event),
	}
}

// Publish assigns event metadata, buffers the event, and notifies subscribers.
func (b *Broker) Publish(event Event) Event {
	b.mu.Lock()
	b.sequence++
	if event.Sequence <= 0 {
		event.Sequence = b.sequence
	} else if event.Sequence > b.sequence {
		b.sequence = event.Sequence
	}
	if event.ID == "" {
		b.nextID++
		event.ID = fmt.Sprintf("evt_%06d", b.nextID)
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	if b.bufferSize > 0 {
		b.buffer = append(b.buffer, event)
		if len(b.buffer) > b.bufferSize {
			b.buffer = b.buffer[len(b.buffer)-b.bufferSize:]
		}
	}
	subs := make([]subscription, 0, len(b.subs))
	for _, sub := range b.subs {
		if sub.filter.Matches(event) {
			subs = append(subs, sub)
		}
	}
	listeners := make([]chan Event, 0, len(b.listeners))
	for _, ch := range b.listeners {
		listeners = append(listeners, ch)
	}
	b.mu.Unlock()

	for _, sub := range subs {
		select {
		case sub.ch <- event:
		default:
		}
	}
	for _, ch := range listeners {
		select {
		case ch <- event:
		default:
		}
	}
	return event
}

// SubscribeAll subscribes to all future events.
func (b *Broker) SubscribeAll() (<-chan Event, func()) {
	b.mu.Lock()
	b.nextSubID++
	id := b.nextSubID
	ch := make(chan Event, 32)
	if b.listeners == nil {
		b.listeners = make(map[int64]chan Event)
	}
	b.listeners[id] = ch
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			if ch, ok := b.listeners[id]; ok {
				delete(b.listeners, id)
				close(ch)
			}
			b.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

// Subscribe subscribes to future events matching filter.
func (b *Broker) Subscribe(filter Filter) (<-chan Event, func()) {
	b.mu.Lock()
	b.nextSubID++
	id := b.nextSubID
	ch := make(chan Event, 32)
	b.subs[id] = subscription{filter: filter, ch: ch}
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			if sub, ok := b.subs[id]; ok {
				delete(b.subs, id)
				close(sub.ch)
			}
			b.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

// ReplaySince returns buffered matching events newer than sequence. The bool
// is false when the cursor is older than the retained buffer.
func (b *Broker) ReplaySince(sequence int64, filter Filter) ([]Event, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.buffer) == 0 {
		if sequence < b.sequence {
			return nil, false
		}
		return nil, true
	}
	oldest := b.buffer[0].Sequence
	if sequence < oldest-1 {
		return nil, false
	}
	var out []Event
	for _, event := range b.buffer {
		if event.Sequence > sequence && filter.Matches(event) {
			out = append(out, event)
		}
	}
	return out, true
}
