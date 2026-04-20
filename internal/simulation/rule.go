package simulation

import "rpbackend/internal/domain"

// Rule is a single simulation rule evaluated each tick.
type Rule interface {
	// Name returns a human-readable identifier.
	Name() string
	// Evaluate inspects the current state, mutates it, and emits events.
	Evaluate(state *domain.SocialState, room *domain.Room, bus *EventBus)
}

// RuleConfig is a JSON-friendly description of a configurable rule.
type RuleConfig struct {
	Name    string         `json:"name"`
	Enabled bool           `json:"enabled"`
	Params  map[string]any `json:"params,omitempty"`
}

// --- Built-in rules ---

// TensionDecayRule reduces tension when harmony is high.
type TensionDecayRule struct {
	Threshold int // harmony above this triggers decay
	Amount    int // tension reduced per tick
}

func (r TensionDecayRule) Name() string { return "tension_decay" }

func (r TensionDecayRule) Evaluate(s *domain.SocialState, _ *domain.Room, bus *EventBus) {
	threshold := r.Threshold
	if threshold <= 0 {
		threshold = 70
	}
	amount := r.Amount
	if amount <= 0 {
		amount = 1
	}
	if s.Harmony > threshold {
		old := s.Tension
		s.Tension = clamp(s.Tension-amount, 0, 100)
		if s.Tension < old {
			bus.Emit(Event{
				Type:        EventTensionDrop,
				Description: "tension decayed due to high harmony",
				Source:      r.Name(),
				Data:        map[string]any{"old": old, "new": s.Tension},
			})
		}
	}
}

// HarmonyDecayRule reduces harmony when tension is high.
type HarmonyDecayRule struct {
	Threshold int
	Amount    int
}

func (r HarmonyDecayRule) Name() string { return "harmony_decay" }

func (r HarmonyDecayRule) Evaluate(s *domain.SocialState, _ *domain.Room, bus *EventBus) {
	threshold := r.Threshold
	if threshold <= 0 {
		threshold = 70
	}
	amount := r.Amount
	if amount <= 0 {
		amount = 2
	}
	if s.Tension > threshold {
		old := s.Harmony
		s.Harmony = clamp(s.Harmony-amount, 0, 100)
		if s.Harmony < old {
			bus.Emit(Event{
				Type:        EventHarmonyDrop,
				Description: "harmony decayed due to high tension",
				Source:      r.Name(),
				Data:        map[string]any{"old": old, "new": s.Harmony},
			})
		}
	}
}

// NaturalDriftRule applies a slow drift when neither extreme is active.
type NaturalDriftRule struct {
	TensionDelta int
	HarmonyDelta int
}

func (r NaturalDriftRule) Name() string { return "natural_drift" }

func (r NaturalDriftRule) Evaluate(s *domain.SocialState, _ *domain.Room, bus *EventBus) {
	tensionDelta := r.TensionDelta
	if tensionDelta == 0 {
		tensionDelta = 1
	}
	harmonyDelta := r.HarmonyDelta
	if harmonyDelta == 0 {
		harmonyDelta = -1
	}
	if s.Tension <= 70 && s.Harmony <= 70 {
		s.Tension = clamp(s.Tension+tensionDelta, 0, 100)
		s.Harmony = clamp(s.Harmony+harmonyDelta, 0, 100)
	}
}

// TopicRotationRule rotates the dominant topic based on active characters.
type TopicRotationRule struct{}

func (r TopicRotationRule) Name() string { return "topic_rotation" }

func (r TopicRotationRule) Evaluate(s *domain.SocialState, room *domain.Room, bus *EventBus) {
	if len(room.Characters) == 0 {
		return
	}
	idx := s.Tick % len(room.Characters)
	active := room.Characters[idx]
	if s.DominantTopic != active.Name {
		old := s.DominantTopic
		s.DominantTopic = active.Name
		bus.Emit(Event{
			Type:        EventTopicShift,
			Description: "topic shifted to " + active.Name,
			Source:      r.Name(),
			Data:        map[string]any{"from": old, "to": active.Name},
		})
	}
}

// AssistantHarmonyBoostRule gives a small harmony boost when the active
// character is an assistant.
type AssistantHarmonyBoostRule struct {
	Amount int
}

func (r AssistantHarmonyBoostRule) Name() string { return "assistant_harmony_boost" }

func (r AssistantHarmonyBoostRule) Evaluate(s *domain.SocialState, room *domain.Room, bus *EventBus) {
	if len(room.Characters) == 0 {
		return
	}
	amount := r.Amount
	if amount <= 0 {
		amount = 2
	}
	idx := s.Tick % len(room.Characters)
	if room.Characters[idx].Role == domain.RoleAssistant {
		old := s.Harmony
		s.Harmony = clamp(s.Harmony+amount, 0, 100)
		if s.Harmony > old {
			bus.Emit(Event{
				Type:        EventHarmonyRise,
				Description: "assistant character boosted harmony",
				Source:      r.Name(),
				Data:        map[string]any{"character": room.Characters[idx].Name},
			})
		}
	}
}

// ConflictDetectionRule fires a conflict event when tension exceeds a critical level.
type ConflictDetectionRule struct {
	CriticalTension int
}

func (r ConflictDetectionRule) Name() string { return "conflict_detection" }

func (r ConflictDetectionRule) Evaluate(s *domain.SocialState, _ *domain.Room, bus *EventBus) {
	threshold := r.CriticalTension
	if threshold <= 0 {
		threshold = 85
	}
	if s.Tension >= threshold {
		bus.Emit(Event{
			Type:        EventConflict,
			Description: "critical tension level reached",
			Source:      r.Name(),
			Data:        map[string]any{"tension": s.Tension},
		})
	}
}

// ReconciliationRule fires a reconciliation event when harmony is very high and tension low.
type ReconciliationRule struct {
	HarmonyThreshold int
	TensionThreshold int
}

func (r ReconciliationRule) Name() string { return "reconciliation" }

func (r ReconciliationRule) Evaluate(s *domain.SocialState, _ *domain.Room, bus *EventBus) {
	harmonyT := r.HarmonyThreshold
	if harmonyT <= 0 {
		harmonyT = 80
	}
	tensionT := r.TensionThreshold
	if tensionT <= 0 {
		tensionT = 20
	}
	if s.Harmony >= harmonyT && s.Tension <= tensionT {
		bus.Emit(Event{
			Type:        EventReconciliation,
			Description: "harmony prevails, tension is minimal",
			Source:      r.Name(),
			Data:        map[string]any{"harmony": s.Harmony, "tension": s.Tension},
		})
	}
}

// DefaultRules returns the standard rule set.
func DefaultRules() []Rule {
	return []Rule{
		TensionDecayRule{Threshold: 70, Amount: 1},
		HarmonyDecayRule{Threshold: 70, Amount: 2},
		NaturalDriftRule{TensionDelta: 1, HarmonyDelta: -1},
		TopicRotationRule{},
		AssistantHarmonyBoostRule{Amount: 2},
		ConflictDetectionRule{CriticalTension: 85},
		ReconciliationRule{HarmonyThreshold: 80, TensionThreshold: 20},
	}
}

func clamp(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
