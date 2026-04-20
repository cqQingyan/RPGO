package swarm

import (
	"testing"

	"rpbackend/internal/domain"
)

func testRoom() domain.Room {
	return domain.Room{
		ID:   "room-1",
		Name: "Test Room",
		Characters: []domain.Character{
			{ID: "c1", Name: "Player", Role: domain.RoleUser, IsLLM: false},
			{ID: "c2", Name: "Alice", Role: domain.RoleAssistant, IsLLM: true, Persona: "detective", SystemPrompt: "investigate"},
			{ID: "c3", Name: "Bob", Role: domain.RoleAssistant, IsLLM: true, Persona: "librarian"},
			{ID: "c4", Name: "Eve", Role: domain.RoleNPC, IsLLM: true},
		},
		Social: domain.SocialState{
			Harmony: 50,
			Tension: 50,
			Tick:    0,
		},
	}
}

func TestRoundRobinScheduler(t *testing.T) {
	room := testRoom()
	s := RoundRobinScheduler{}
	if s.Name() != StrategyRoundRobin {
		t.Fatalf("unexpected name %q", s.Name())
	}
	chars := s.Schedule(room, 3)
	if len(chars) != 3 {
		t.Fatalf("expected 3 characters, got %d", len(chars))
	}
	// should only include LLM characters (Alice, Bob, Eve)
	for _, c := range chars {
		if !c.IsLLM && c.Role != domain.RoleAssistant {
			t.Fatalf("unexpected non-LLM character: %s", c.Name)
		}
	}
}

func TestRoundRobinSchedulerRotation(t *testing.T) {
	room := testRoom()
	room.Social.Tick = 1 // rotate offset
	s := RoundRobinScheduler{}
	chars := s.Schedule(room, 2)
	if len(chars) != 2 {
		t.Fatalf("expected 2 characters, got %d", len(chars))
	}
	// with tick=1, should start from index 1 of LLM chars
	if chars[0].Name != "Bob" {
		t.Fatalf("expected Bob first with tick offset 1, got %s", chars[0].Name)
	}
}

func TestRoundRobinSchedulerNoLLM(t *testing.T) {
	room := domain.Room{
		Characters: []domain.Character{
			{ID: "c1", Name: "Player", Role: domain.RoleUser, IsLLM: false},
		},
	}
	s := RoundRobinScheduler{}
	chars := s.Schedule(room, 5)
	if len(chars) != 0 {
		t.Fatalf("expected 0 characters, got %d", len(chars))
	}
}

func TestPriorityScheduler(t *testing.T) {
	room := testRoom()
	messages := []domain.Message{
		{AuthorID: "c3", Content: "hello"}, // Bob spoke
	}
	s := PriorityScheduler{RecentMessages: messages}
	if s.Name() != StrategyPriority {
		t.Fatalf("unexpected name %q", s.Name())
	}
	chars := s.Schedule(room, 3)
	if len(chars) != 3 {
		t.Fatalf("expected 3 characters, got %d", len(chars))
	}
	// Alice has SystemPrompt + Persona + never spoke → should rank high
	if chars[0].Name != "Alice" {
		t.Fatalf("expected Alice first (highest priority), got %s", chars[0].Name)
	}
}

func TestRandomScheduler(t *testing.T) {
	room := testRoom()
	s := RandomScheduler{}
	if s.Name() != StrategyRandom {
		t.Fatalf("unexpected name %q", s.Name())
	}
	chars := s.Schedule(room, 2)
	if len(chars) != 2 {
		t.Fatalf("expected 2 characters, got %d", len(chars))
	}
}

func TestReactiveScheduler(t *testing.T) {
	room := testRoom()
	room.Social.Tension = 70
	messages := []domain.Message{
		{AuthorID: "c1", Role: domain.RoleUser, Content: "Alice, 你看到了什么？"},
	}
	s := ReactiveScheduler{RecentMessages: messages}
	if s.Name() != StrategyReactive {
		t.Fatalf("unexpected name %q", s.Name())
	}
	chars := s.Schedule(room, 3)
	if len(chars) == 0 {
		t.Fatal("expected characters")
	}
	// Alice is mentioned by name in context → should rank first
	if chars[0].Name != "Alice" {
		t.Fatalf("expected Alice first (mentioned in context), got %s", chars[0].Name)
	}
}

func TestReactiveSchedulerTensionBoost(t *testing.T) {
	room := testRoom()
	room.Social.Tension = 80
	messages := []domain.Message{}
	s := ReactiveScheduler{RecentMessages: messages}
	chars := s.Schedule(room, 3)
	// with high tension and no context, NPC should get a boost
	foundEve := false
	for _, c := range chars {
		if c.Name == "Eve" {
			foundEve = true
		}
	}
	if !foundEve {
		t.Fatal("expected Eve (NPC) to appear in high-tension schedule")
	}
}

func TestNewScheduler(t *testing.T) {
	tests := []struct {
		strategy Strategy
		expected Strategy
	}{
		{StrategyRoundRobin, StrategyRoundRobin},
		{StrategyPriority, StrategyPriority},
		{StrategyRandom, StrategyRandom},
		{StrategyReactive, StrategyReactive},
		{"unknown", StrategyRoundRobin},
	}
	for _, tc := range tests {
		s := NewScheduler(tc.strategy, nil)
		if s.Name() != tc.expected {
			t.Fatalf("NewScheduler(%q): expected %q, got %q", tc.strategy, tc.expected, s.Name())
		}
	}
}

func TestLLMCharactersFilter(t *testing.T) {
	room := testRoom()
	chars := llmCharacters(room)
	if len(chars) != 3 {
		t.Fatalf("expected 3 LLM characters, got %d", len(chars))
	}
	for _, c := range chars {
		if c.Name == "Player" {
			t.Fatal("Player should not be in LLM characters")
		}
	}
}

func TestScheduleMaxTurnsClamp(t *testing.T) {
	room := testRoom()
	s := RoundRobinScheduler{}
	// request more turns than available LLM characters
	chars := s.Schedule(room, 100)
	if len(chars) != 3 { // only 3 LLM characters
		t.Fatalf("expected 3 (clamped), got %d", len(chars))
	}
}

func TestScheduleZeroTurns(t *testing.T) {
	room := testRoom()
	s := RoundRobinScheduler{}
	chars := s.Schedule(room, 0)
	// 0 turns should default to all LLM characters
	if len(chars) != 3 {
		t.Fatalf("expected 3, got %d", len(chars))
	}
}
