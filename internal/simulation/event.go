package simulation

import "time"

// EventType identifies the kind of simulation event.
type EventType string

const (
	EventTick           EventType = "tick"
	EventTensionRise    EventType = "tension_rise"
	EventTensionDrop    EventType = "tension_drop"
	EventHarmonyRise    EventType = "harmony_rise"
	EventHarmonyDrop    EventType = "harmony_drop"
	EventTopicShift     EventType = "topic_shift"
	EventConflict       EventType = "conflict"
	EventReconciliation EventType = "reconciliation"
	EventCustom         EventType = "custom"
)

// Event represents a discrete occurrence during simulation.
type Event struct {
	Type        EventType      `json:"type"`
	Description string         `json:"description"`
	Source      string         `json:"source,omitempty"`
	Data        map[string]any `json:"data,omitempty"`
	Timestamp   time.Time      `json:"timestamp"`
}

// EventBus collects events produced during a simulation tick.
type EventBus struct {
	events   []Event
	handlers []func(Event)
}

// NewEventBus creates a new event bus.
func NewEventBus() *EventBus {
	return &EventBus{}
}

// Subscribe registers a handler that is called for every emitted event.
func (b *EventBus) Subscribe(fn func(Event)) {
	b.handlers = append(b.handlers, fn)
}

// Emit records an event and notifies all subscribers.
func (b *EventBus) Emit(e Event) {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	b.events = append(b.events, e)
	for _, fn := range b.handlers {
		fn(e)
	}
}

// Events returns all events emitted so far.
func (b *EventBus) Events() []Event {
	out := make([]Event, len(b.events))
	copy(out, b.events)
	return out
}

// Clear removes all stored events.
func (b *EventBus) Clear() {
	b.events = b.events[:0]
}
