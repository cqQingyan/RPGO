package domain

import (
	"testing"
	"time"
)

func TestRoom_Normalize_SetsDefaults(t *testing.T) {
	t.Parallel()

	r := Room{}
	r.Normalize()

	if r.Status != "active" {
		t.Fatalf("expected status 'active', got %q", r.Status)
	}
	if r.Scene.Mood != "neutral" {
		t.Fatalf("expected mood 'neutral', got %q", r.Scene.Mood)
	}
	if r.Scene.TimeOfDay != "unknown" {
		t.Fatalf("expected time_of_day 'unknown', got %q", r.Scene.TimeOfDay)
	}
	if r.Scene.Location != "unknown" {
		t.Fatalf("expected location 'unknown', got %q", r.Scene.Location)
	}
	if r.MaxCharacters != DefaultRoomMaxCharacters {
		t.Fatalf("expected max_characters %d, got %d", DefaultRoomMaxCharacters, r.MaxCharacters)
	}
}

func TestRoom_Normalize_PreservesExistingValues(t *testing.T) {
	t.Parallel()

	r := Room{
		Status:        "paused",
		MaxCharacters: 4,
		Scene: SceneState{
			Mood:      "tense",
			TimeOfDay: "night",
			Location:  "forest",
		},
	}
	r.Normalize()

	if r.Status != "paused" {
		t.Fatalf("status should be preserved, got %q", r.Status)
	}
	if r.MaxCharacters != 4 {
		t.Fatalf("max_characters should be preserved, got %d", r.MaxCharacters)
	}
	if r.Scene.Mood != "tense" {
		t.Fatalf("mood should be preserved, got %q", r.Scene.Mood)
	}
}

func TestRoom_Normalize_TrimsStringsAndTags(t *testing.T) {
	t.Parallel()

	r := Room{
		ID:        " room-1 ",
		Name:      "  Test Room  ",
		Setting:   "  A setting  ",
		Summary:   "  A summary  ",
		CreatedBy: " user-1 ",
		Status:    " paused ",
		Tags:      []string{" fantasy ", "", " dark "},
	}
	r.Normalize()

	if r.ID != "room-1" {
		t.Fatalf("expected trimmed id, got %q", r.ID)
	}
	if r.Name != "Test Room" {
		t.Fatalf("expected trimmed name, got %q", r.Name)
	}
	if r.Setting != "A setting" {
		t.Fatalf("expected trimmed setting, got %q", r.Setting)
	}
	if r.Summary != "A summary" {
		t.Fatalf("expected trimmed summary, got %q", r.Summary)
	}
	if r.CreatedBy != "user-1" {
		t.Fatalf("expected trimmed created_by, got %q", r.CreatedBy)
	}
	if r.Status != "paused" {
		t.Fatalf("expected trimmed status, got %q", r.Status)
	}
	if len(r.Tags) != 2 || r.Tags[0] != "fantasy" || r.Tags[1] != "dark" {
		t.Fatalf("expected trimmed tags, got %#v", r.Tags)
	}
}

func TestRoom_Normalize_ClampsMaxCharacters(t *testing.T) {
	t.Parallel()

	r := Room{MaxCharacters: 999}
	r.Normalize()
	if r.MaxCharacters != DefaultRoomMaxCharacters {
		t.Fatalf("expected max clamped to %d, got %d", DefaultRoomMaxCharacters, r.MaxCharacters)
	}

	r2 := Room{MaxCharacters: -5}
	r2.Normalize()
	if r2.MaxCharacters != DefaultRoomMaxCharacters {
		t.Fatalf("expected negative clamped to %d, got %d", DefaultRoomMaxCharacters, r2.MaxCharacters)
	}
}

func TestRoom_Validate_RejectsEmptyID(t *testing.T) {
	t.Parallel()

	r := Room{Name: "Test", MaxCharacters: 4}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error on empty id")
	}
}

func TestRoom_Validate_RejectsEmptyName(t *testing.T) {
	t.Parallel()

	r := Room{ID: "room-1", MaxCharacters: 4}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error on empty name")
	}
}

func TestRoom_Validate_RejectsZeroMaxCharacters(t *testing.T) {
	t.Parallel()

	r := Room{ID: "room-1", Name: "Test"}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error on zero max_characters")
	}
}

func TestRoom_Validate_RejectsExceededCharacterLimit(t *testing.T) {
	t.Parallel()

	r := Room{
		ID:            "room-1",
		Name:          "Test",
		MaxCharacters: 1,
		Characters: []Character{
			{ID: "c1", Name: "A"},
			{ID: "c2", Name: "B"},
		},
	}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error when characters exceed max")
	}
}

func TestRoom_Validate_RejectsDuplicateCharacterID(t *testing.T) {
	t.Parallel()

	r := Room{
		ID:            "room-1",
		Name:          "Test",
		MaxCharacters: 4,
		Characters: []Character{
			{ID: "c1", Name: "A"},
			{ID: "c1", Name: "B"},
		},
	}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error on duplicate character id")
	}
}

func TestRoom_Validate_RejectsCharacterWithEmptyName(t *testing.T) {
	t.Parallel()

	r := Room{
		ID:            "room-1",
		Name:          "Test",
		MaxCharacters: 4,
		Characters:    []Character{{ID: "c1", Name: ""}},
	}
	if err := r.Validate(); err == nil {
		t.Fatal("expected error on character with empty name")
	}
}

func TestRoom_Validate_AcceptsValidRoom(t *testing.T) {
	t.Parallel()

	r := Room{
		ID:            "room-1",
		Name:          "Test Room",
		MaxCharacters: 4,
		Characters:    []Character{{ID: "c1", Name: "Hero"}},
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestRoom_CanAddCharacter(t *testing.T) {
	t.Parallel()

	r := Room{MaxCharacters: 2, Characters: []Character{{ID: "c1", Name: "A"}}}
	if !r.CanAddCharacter() {
		t.Fatal("should be able to add character")
	}
	r.Characters = append(r.Characters, Character{ID: "c2", Name: "B"})
	if r.CanAddCharacter() {
		t.Fatal("should not be able to add character when at limit")
	}
}

func TestRoom_HasCharacter(t *testing.T) {
	t.Parallel()

	r := Room{Characters: []Character{{ID: "c1", Name: "A"}}}
	if !r.HasCharacter("c1") {
		t.Fatal("expected c1 to be found")
	}
	if r.HasCharacter("c2") {
		t.Fatal("expected c2 to not be found")
	}
}

func TestRoom_Clone_IsolatesSlices(t *testing.T) {
	t.Parallel()

	r := Room{
		Characters: []Character{{ID: "c1", Name: "A"}},
		Tags:       []string{"tag1"},
		Scene:      SceneState{Tags: []string{"s1"}},
	}
	clone := r.Clone()
	clone.Characters[0].Name = "Modified"
	clone.Tags[0] = "modified-tag"
	clone.Scene.Tags[0] = "modified-scene-tag"

	if r.Characters[0].Name != "A" {
		t.Fatal("original Characters should not be modified by clone")
	}
	if r.Tags[0] != "tag1" {
		t.Fatal("original Tags should not be modified by clone")
	}
	if r.Scene.Tags[0] != "s1" {
		t.Fatal("original Scene.Tags should not be modified by clone")
	}
}

func TestIsValidStatus(t *testing.T) {
	t.Parallel()

	if !IsValidStatus("active") {
		t.Error("active should be valid")
	}
	if !IsValidStatus("paused") {
		t.Error("paused should be valid")
	}
	if !IsValidStatus("archived") {
		t.Error("archived should be valid")
	}
	if IsValidStatus("deleted") {
		t.Error("deleted should not be valid")
	}
	if IsValidStatus("") {
		t.Error("empty string should not be valid")
	}
}

func TestMessage_Clone_IsolatesMetadata(t *testing.T) {
	t.Parallel()

	m := Message{
		ID:       "msg-1",
		Content:  "hello",
		Metadata: map[string]any{"key": "value"},
	}
	clone := m.Clone()
	clone.Metadata["key"] = "changed"

	if m.Metadata["key"] != "value" {
		t.Fatal("original Metadata should not be modified by clone")
	}
}

func TestMessage_Clone_CopiesEditedAt(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	m := Message{ID: "msg-1", Content: "x", EditedAt: &now}
	clone := m.Clone()
	if clone.EditedAt == nil {
		t.Fatal("EditedAt should be copied")
	}
	if !clone.EditedAt.Equal(now) {
		t.Fatalf("EditedAt mismatch: %v vs %v", clone.EditedAt, now)
	}
}

func TestKnowledgeDocument_Clone_IsolatesTags(t *testing.T) {
	t.Parallel()

	d := KnowledgeDocument{ID: "doc-1", Tags: []string{"a", "b"}}
	clone := d.Clone()
	clone.Tags[0] = "modified"

	if d.Tags[0] != "a" {
		t.Fatal("original Tags should not be modified by clone")
	}
}

func TestRoom_Clone_IsolatesSimConfigRules(t *testing.T) {
	t.Parallel()

	r := Room{
		SimConfig: SimulationConfig{
			Rules: []SimulationRuleConfig{
				{Name: "tension_decay", Enabled: true, Params: map[string]any{"threshold": 70}},
			},
		},
	}
	clone := r.Clone()
	clone.SimConfig.Rules[0].Params["threshold"] = 99
	clone.SimConfig.Rules[0].Name = "modified"

	if r.SimConfig.Rules[0].Params["threshold"] != 70 {
		t.Fatal("original SimConfig.Rules Params should not be modified by clone")
	}
	if r.SimConfig.Rules[0].Name != "tension_decay" {
		t.Fatal("original SimConfig.Rules Name should not be modified by clone")
	}
}

func TestMessage_GetRoleAndContent(t *testing.T) {
	t.Parallel()

	m := Message{Role: RoleUser, Content: "hello"}
	if m.GetRole() != string(RoleUser) {
		t.Fatalf("expected %q, got %q", string(RoleUser), m.GetRole())
	}
	if m.GetContent() != "hello" {
		t.Fatalf("expected 'hello', got %q", m.GetContent())
	}
}
