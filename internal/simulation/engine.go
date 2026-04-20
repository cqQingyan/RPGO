package simulation

import (
	"fmt"
	"time"

	"rpbackend/internal/domain"
)

// Engine runs the social-simulation loop with pluggable rules.
type Engine struct {
	rules []Rule
	bus   *EventBus
}

// NewEngine creates a simulation engine with the given rules.
// If rules is nil the default rule set is used.
func NewEngine(rules []Rule) *Engine {
	if len(rules) == 0 {
		rules = DefaultRules()
	}
	return &Engine{rules: rules, bus: NewEventBus()}
}

// Subscribe registers a handler for simulation events.
func (e *Engine) Subscribe(fn func(Event)) {
	e.bus.Subscribe(fn)
}

// Tick advances the social state by one step, evaluating all rules.
// It returns the events produced during this tick.
func (e *Engine) Tick(room *domain.Room) []Event {
	e.bus.Clear()
	room.Social.Tick++

	for _, rule := range e.rules {
		rule.Evaluate(&room.Social, room, e.bus)
	}

	room.Social.LastEvent = fmt.Sprintf("tick_%d", room.Social.Tick)
	room.UpdatedAt = time.Now().UTC()

	e.bus.Emit(Event{
		Type:        EventTick,
		Description: fmt.Sprintf("simulation tick %d completed", room.Social.Tick),
		Data: map[string]any{
			"tick":    room.Social.Tick,
			"harmony": room.Social.Harmony,
			"tension": room.Social.Tension,
			"topic":   room.Social.DominantTopic,
		},
	})

	return e.bus.Events()
}

// Rules returns the current rule set.
func (e *Engine) Rules() []Rule {
	out := make([]Rule, len(e.rules))
	copy(out, e.rules)
	return out
}

// RuleNames returns the names of all active rules.
func (e *Engine) RuleNames() []string {
	names := make([]string, len(e.rules))
	for i, r := range e.rules {
		names[i] = r.Name()
	}
	return names
}

// SetRules replaces the rule set.
func (e *Engine) SetRules(rules []Rule) {
	e.rules = rules
}

// AddRule appends a rule.
func (e *Engine) AddRule(r Rule) {
	e.rules = append(e.rules, r)
}

// RemoveRule removes all rules with the given name.
func (e *Engine) RemoveRule(name string) {
	kept := e.rules[:0]
	for _, r := range e.rules {
		if r.Name() != name {
			kept = append(kept, r)
		}
	}
	e.rules = kept
}

// BuildRulesFromConfig constructs rules from JSON-friendly configs.
func BuildRulesFromConfig(configs []RuleConfig) []Rule {
	rules := make([]Rule, 0, len(configs))
	for _, cfg := range configs {
		if !cfg.Enabled {
			continue
		}
		r := buildRule(cfg)
		if r != nil {
			rules = append(rules, r)
		}
	}
	return rules
}

func buildRule(cfg RuleConfig) Rule {
	getInt := func(key string, def int) int {
		if v, ok := cfg.Params[key]; ok {
			switch n := v.(type) {
			case float64:
				return int(n)
			case int:
				return n
			}
		}
		return def
	}

	switch cfg.Name {
	case "tension_decay":
		return TensionDecayRule{
			Threshold: getInt("threshold", 70),
			Amount:    getInt("amount", 1),
		}
	case "harmony_decay":
		return HarmonyDecayRule{
			Threshold: getInt("threshold", 70),
			Amount:    getInt("amount", 2),
		}
	case "natural_drift":
		return NaturalDriftRule{
			TensionDelta: getInt("tension_delta", 1),
			HarmonyDelta: getInt("harmony_delta", -1),
		}
	case "topic_rotation":
		return TopicRotationRule{}
	case "assistant_harmony_boost":
		return AssistantHarmonyBoostRule{
			Amount: getInt("amount", 2),
		}
	case "conflict_detection":
		return ConflictDetectionRule{
			CriticalTension: getInt("critical_tension", 85),
		}
	case "reconciliation":
		return ReconciliationRule{
			HarmonyThreshold: getInt("harmony_threshold", 80),
			TensionThreshold: getInt("tension_threshold", 20),
		}
	default:
		return nil
	}
}
