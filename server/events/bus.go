// Package events is an in-process pub/sub bus. The engine publishes task events;
// the HTTP layer streams them to clients over SSE.
package events

import (
	"sync"
	"time"
)

// Event is a single task-scoped happening.
type Event struct {
	TaskID  string         `json:"task_id"`
	Type    string         `json:"type"` // planner | worker | asset | finding | approval | status | log
	Message string         `json:"message"`
	Data    map[string]any `json:"data,omitempty"`
	Time    time.Time      `json:"time"`
}

// Bus fans out events to per-task subscribers.
type Bus struct {
	mu   sync.RWMutex
	subs map[string]map[chan Event]struct{} // taskID -> set of channels
	taps []func(Event)                      // global listeners (e.g. push)
}

func NewBus() *Bus {
	return &Bus{subs: make(map[string]map[chan Event]struct{})}
}

// Tap registers a global listener invoked (in its own goroutine) for every
// published event, regardless of task. Used by the push notifier.
func (b *Bus) Tap(fn func(Event)) {
	b.mu.Lock()
	b.taps = append(b.taps, fn)
	b.mu.Unlock()
}

// Subscribe returns a channel of events for a task and an unsubscribe func.
func (b *Bus) Subscribe(taskID string) (<-chan Event, func()) {
	ch := make(chan Event, 64)
	b.mu.Lock()
	if b.subs[taskID] == nil {
		b.subs[taskID] = make(map[chan Event]struct{})
	}
	b.subs[taskID][ch] = struct{}{}
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		if set := b.subs[taskID]; set != nil {
			if _, ok := set[ch]; ok {
				delete(set, ch)
				close(ch)
			}
			if len(set) == 0 {
				delete(b.subs, taskID)
			}
		}
		b.mu.Unlock()
	}
}

// Publish sends an event to all subscribers of its task. Non-blocking: a slow
// subscriber drops the event rather than stalling the engine.
func (b *Bus) Publish(e Event) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.subs[e.TaskID] {
		select {
		case ch <- e:
		default:
		}
	}
	for _, tap := range b.taps {
		go tap(e)
	}
}

// Emit is a convenience publisher.
func (b *Bus) Emit(taskID, typ, msg string, data map[string]any) {
	b.Publish(Event{TaskID: taskID, Type: typ, Message: msg, Data: data})
}
