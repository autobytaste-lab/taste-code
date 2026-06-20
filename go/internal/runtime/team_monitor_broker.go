package runtime

import (
	"fmt"
	"sync"
	"time"
)

type TeamMonitorBroker struct {
	mu         sync.Mutex
	bufferSize int
	nextID     int64
	sequence   int64
	buffer     []TeamMonitorEvent
	subs       map[int64]teamMonitorSubscription
	listeners  map[int64]chan TeamMonitorEvent
	nextSubID  int64
}

type teamMonitorSubscription struct {
	filter TeamMonitorFilter
	ch     chan TeamMonitorEvent
}

func NewTeamMonitorBroker(bufferSize int) *TeamMonitorBroker {
	if bufferSize < 0 {
		bufferSize = 0
	}
	return &TeamMonitorBroker{
		bufferSize: bufferSize,
		buffer:     make([]TeamMonitorEvent, 0, bufferSize),
		subs:       make(map[int64]teamMonitorSubscription),
		listeners:  make(map[int64]chan TeamMonitorEvent),
	}
}

func (b *TeamMonitorBroker) Publish(event TeamMonitorEvent) TeamMonitorEvent {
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
	subs := make([]teamMonitorSubscription, 0, len(b.subs))
	for _, sub := range b.subs {
		if sub.filter.Matches(event) {
			subs = append(subs, sub)
		}
	}
	listeners := make([]chan TeamMonitorEvent, 0, len(b.listeners))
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

func (b *TeamMonitorBroker) SubscribeAll() (<-chan TeamMonitorEvent, func()) {
	b.mu.Lock()
	b.nextSubID++
	id := b.nextSubID
	ch := make(chan TeamMonitorEvent, 32)
	if b.listeners == nil {
		b.listeners = make(map[int64]chan TeamMonitorEvent)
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

func (b *TeamMonitorBroker) Subscribe(filter TeamMonitorFilter) (<-chan TeamMonitorEvent, func()) {
	b.mu.Lock()
	b.nextSubID++
	id := b.nextSubID
	ch := make(chan TeamMonitorEvent, 32)
	b.subs[id] = teamMonitorSubscription{filter: filter, ch: ch}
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

func (b *TeamMonitorBroker) ReplaySince(sequence int64, filter TeamMonitorFilter) ([]TeamMonitorEvent, bool) {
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
	var out []TeamMonitorEvent
	for _, event := range b.buffer {
		if event.Sequence > sequence && filter.Matches(event) {
			out = append(out, event)
		}
	}
	return out, true
}
