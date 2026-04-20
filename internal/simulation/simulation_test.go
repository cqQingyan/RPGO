package simulation

import (
	"testing"

	"rpbackend/internal/domain"
	"rpbackend/internal/util"
)

func testRoom() domain.Room {
	return domain.Room{
		ID:   "room-1",
		Name: "Test Room",
		Characters: []domain.Character{
			{ID: "c1", Name: "Alice", Role: domain.RoleUser},
			{ID: "c2", Name: "Bob", Role: domain.RoleAssistant, IsLLM: true},
			{ID: "c3", Name: "Charlie", Role: domain.RoleNPC, IsLLM: true},
		},
		Social: domain.SocialState{
			Harmony: 50,
			Tension: 50,
			Tick:    0,
		},
	}
}

func TestEngineTickIncrement(t *testing.T) {
	room := testRoom()
	engine := NewEngine(nil) // default rules
	engine.Tick(&room)
	if room.Social.Tick != 1 {
		t.Fatalf("expected tick 1, got %d", room.Social.Tick)
	}
}

func TestEngineTickProducesEvents(t *testing.T) {
	room := testRoom()
	engine := NewEngine(nil)
	events := engine.Tick(&room)
	if len(events) == 0 {
		t.Fatal("expected at least one event (tick event)")
	}
	// should always have a tick event
	found := false
	for _, e := range events {
		if e.Type == EventTick {
			found = true
		}
	}
	if !found {
		t.Fatal("expected a tick event")
	}
}

func TestEngineDefaultRuleCount(t *testing.T) {
	engine := NewEngine(nil)
	names := engine.RuleNames()
	if len(names) != 7 {
		t.Fatalf("expected 7 default rules, got %d: %v", len(names), names)
	}
}

func TestTensionDecayRule(t *testing.T) {
	room := testRoom()
	room.Social.Harmony = 80
	room.Social.Tension = 60
	bus := NewEventBus()
	rule := TensionDecayRule{Threshold: 70, Amount: 5}
	rule.Evaluate(&room.Social, &room, bus)
	if room.Social.Tension != 55 {
		t.Fatalf("expected tension 55, got %d", room.Social.Tension)
	}
	if len(bus.Events()) != 1 {
		t.Fatalf("expected 1 event, got %d", len(bus.Events()))
	}
	if bus.Events()[0].Type != EventTensionDrop {
		t.Fatalf("expected tension_drop event, got %s", bus.Events()[0].Type)
	}
}

func TestTensionDecayRuleNoEffect(t *testing.T) {
	room := testRoom()
	room.Social.Harmony = 30
	bus := NewEventBus()
	rule := TensionDecayRule{Threshold: 70, Amount: 5}
	rule.Evaluate(&room.Social, &room, bus)
	if room.Social.Tension != 50 {
		t.Fatalf("expected tension unchanged at 50, got %d", room.Social.Tension)
	}
}

func TestHarmonyDecayRule(t *testing.T) {
	room := testRoom()
	room.Social.Tension = 80
	room.Social.Harmony = 60
	bus := NewEventBus()
	rule := HarmonyDecayRule{Threshold: 70, Amount: 3}
	rule.Evaluate(&room.Social, &room, bus)
	if room.Social.Harmony != 57 {
		t.Fatalf("expected harmony 57, got %d", room.Social.Harmony)
	}
}

func TestNaturalDriftRule(t *testing.T) {
	room := testRoom()
	room.Social.Tension = 50
	room.Social.Harmony = 50
	bus := NewEventBus()
	rule := NaturalDriftRule{TensionDelta: 2, HarmonyDelta: -1}
	rule.Evaluate(&room.Social, &room, bus)
	if room.Social.Tension != 52 {
		t.Fatalf("expected tension 52, got %d", room.Social.Tension)
	}
	if room.Social.Harmony != 49 {
		t.Fatalf("expected harmony 49, got %d", room.Social.Harmony)
	}
}

func TestTopicRotationRule(t *testing.T) {
	room := testRoom()
	room.Social.Tick = 1
	bus := NewEventBus()
	rule := TopicRotationRule{}
	rule.Evaluate(&room.Social, &room, bus)
	if room.Social.DominantTopic != "Bob" {
		t.Fatalf("expected topic Bob (index 1), got %q", room.Social.DominantTopic)
	}
}

func TestConflictDetectionRule(t *testing.T) {
	room := testRoom()
	room.Social.Tension = 90
	bus := NewEventBus()
	rule := ConflictDetectionRule{CriticalTension: 85}
	rule.Evaluate(&room.Social, &room, bus)
	if len(bus.Events()) != 1 || bus.Events()[0].Type != EventConflict {
		t.Fatal("expected conflict event")
	}
}

func TestReconciliationRule(t *testing.T) {
	room := testRoom()
	room.Social.Harmony = 90
	room.Social.Tension = 10
	bus := NewEventBus()
	rule := ReconciliationRule{HarmonyThreshold: 80, TensionThreshold: 20}
	rule.Evaluate(&room.Social, &room, bus)
	if len(bus.Events()) != 1 || bus.Events()[0].Type != EventReconciliation {
		t.Fatal("expected reconciliation event")
	}
}

func TestAssistantHarmonyBoostRule(t *testing.T) {
	room := testRoom()
	room.Social.Tick = 1 // index 1 = Bob (assistant)
	room.Social.Harmony = 50
	bus := NewEventBus()
	rule := AssistantHarmonyBoostRule{Amount: 3}
	rule.Evaluate(&room.Social, &room, bus)
	if room.Social.Harmony != 53 {
		t.Fatalf("expected harmony 53, got %d", room.Social.Harmony)
	}
}

func TestBuildRulesFromConfig(t *testing.T) {
	configs := []RuleConfig{
		{Name: "tension_decay", Enabled: true, Params: map[string]any{"threshold": 60.0, "amount": 3.0}},
		{Name: "harmony_decay", Enabled: false},
		{Name: "topic_rotation", Enabled: true},
		{Name: "unknown_rule", Enabled: true},
	}
	rules := BuildRulesFromConfig(configs)
	if len(rules) != 2 {
		t.Fatalf("expected 2 enabled rules, got %d", len(rules))
	}
	if rules[0].Name() != "tension_decay" {
		t.Fatalf("expected tension_decay, got %s", rules[0].Name())
	}
	if rules[1].Name() != "topic_rotation" {
		t.Fatalf("expected topic_rotation, got %s", rules[1].Name())
	}
}

func TestEventBusSubscribe(t *testing.T) {
	bus := NewEventBus()
	received := 0
	bus.Subscribe(func(e Event) { received++ })
	bus.Emit(Event{Type: EventTick, Description: "test"})
	bus.Emit(Event{Type: EventConflict, Description: "test2"})
	if received != 2 {
		t.Fatalf("expected 2 events, got %d", received)
	}
	if len(bus.Events()) != 2 {
		t.Fatalf("expected 2 stored events, got %d", len(bus.Events()))
	}
}

func TestEventBusClear(t *testing.T) {
	bus := NewEventBus()
	bus.Emit(Event{Type: EventTick})
	bus.Clear()
	if len(bus.Events()) != 0 {
		t.Fatal("expected empty after clear")
	}
}

func TestEngineAddRemoveRule(t *testing.T) {
	engine := NewEngine([]Rule{TensionDecayRule{}, TopicRotationRule{}})
	if len(engine.Rules()) != 2 {
		t.Fatalf("expected 2 rules, got %d", len(engine.Rules()))
	}
	engine.AddRule(ConflictDetectionRule{})
	if len(engine.Rules()) != 3 {
		t.Fatalf("expected 3 rules, got %d", len(engine.Rules()))
	}
	engine.RemoveRule("tension_decay")
	if len(engine.Rules()) != 2 {
		t.Fatalf("expected 2 rules after removal, got %d", len(engine.Rules()))
	}
}

func TestEngineSetRules(t *testing.T) {
	engine := NewEngine(nil)
	engine.SetRules([]Rule{TopicRotationRule{}})
	if len(engine.Rules()) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(engine.Rules()))
	}
}

func TestClampBounds(t *testing.T) {
	if util.Clamp(-5, 0, 100) != 0 {
		t.Fatal("expected 0")
	}
	if util.Clamp(150, 0, 100) != 100 {
		t.Fatal("expected 100")
	}
	if util.Clamp(50, 0, 100) != 50 {
		t.Fatal("expected 50")
	}
}
