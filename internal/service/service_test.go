package service

import (
	"context"
	"errors"
	"testing"

	"rpbackend/internal/config"
	"rpbackend/internal/domain"
	"rpbackend/internal/llm"
	"rpbackend/internal/store/memory"
)

func newTestService() *Service {
	cfg := config.Config{LLMModel: "mock-model", MaxRoomCharacters: 12}
	return New(cfg, memory.NewRepository(), llm.NewMockProvider(cfg.LLMModel))
}

func createRoom(t *testing.T, svc *Service, name string) domain.Room {
	t.Helper()
	room, err := svc.CreateRoom(context.Background(), domain.Room{Name: name})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	return room
}

// ─── Room CRUD ────────────────────────────────────────────────────────────────

func TestCreateRoom_SetsDefaultsAndID(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Test Room")

	if room.ID == "" {
		t.Fatal("expected non-empty room ID")
	}
	if room.Status != domain.RoomStatusActive {
		t.Fatalf("expected status 'active', got %q", room.Status)
	}
	if room.MaxCharacters != 12 {
		t.Fatalf("expected max_characters 12, got %d", room.MaxCharacters)
	}
}

func TestCreateRoom_RejectsEmptyName(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	_, err := svc.CreateRoom(context.Background(), domain.Room{})
	if err == nil {
		t.Fatal("expected error on empty name")
	}
}

func TestGetRoom_ReturnsNotFoundForMissing(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	_, err := svc.GetRoom(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for missing room")
	}
}

func TestDeleteRoom_RemovesRoom(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "ToDelete")
	if err := svc.DeleteRoom(context.Background(), room.ID); err != nil {
		t.Fatalf("DeleteRoom: %v", err)
	}
	if _, err := svc.GetRoom(context.Background(), room.ID); err == nil {
		t.Fatal("expected room to be gone after delete")
	}
}

func TestListRooms_IncludesCreatedRoom(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	createRoom(t, svc, "Alpha")
	createRoom(t, svc, "Beta")
	rooms, err := svc.ListRooms(context.Background())
	if err != nil {
		t.Fatalf("ListRooms: %v", err)
	}
	if len(rooms) != 2 {
		t.Fatalf("expected 2 rooms, got %d", len(rooms))
	}
}

func TestListRoomsByOwner_FiltersCorrectly(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	r1, _ := svc.CreateRoom(context.Background(), domain.Room{Name: "Mine", CreatedBy: "user-1"})
	_, _ = svc.CreateRoom(context.Background(), domain.Room{Name: "Theirs", CreatedBy: "user-2"})
	_ = r1

	rooms, err := svc.ListRoomsByOwner(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("ListRoomsByOwner: %v", err)
	}
	if len(rooms) != 1 || rooms[0].CreatedBy != "user-1" {
		t.Fatalf("expected 1 room for user-1, got %d", len(rooms))
	}
}

func TestSearchRooms_MatchesNameAndSetting(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	_, _ = svc.CreateRoom(context.Background(), domain.Room{Name: "Dragon's Lair", Setting: "fantasy cave"})
	_, _ = svc.CreateRoom(context.Background(), domain.Room{Name: "Space Station", Setting: "sci-fi orbit"})

	results, err := svc.SearchRooms(context.Background(), "dragon", "")
	if err != nil {
		t.Fatalf("SearchRooms: %v", err)
	}
	if len(results) != 1 || results[0].Name != "Dragon's Lair" {
		t.Fatalf("expected 1 result for 'dragon', got %d", len(results))
	}
}

func TestUpdateRoomEditable_UpdatesEditableFields(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Original")

	updated, err := svc.UpdateRoomEditable(context.Background(), room.ID, domain.Room{
		Name:    "Updated",
		Setting: "New Setting",
		Summary: "New Summary",
	})
	if err != nil {
		t.Fatalf("UpdateRoomEditable: %v", err)
	}
	if updated.Name != "Updated" {
		t.Fatalf("expected name 'Updated', got %q", updated.Name)
	}
	if updated.Setting != "New Setting" {
		t.Fatalf("expected setting updated, got %q", updated.Setting)
	}
}

func TestUpdateRoomEditable_RejectsMaxCharactersBelowCurrentCount(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Full Room")
	_, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "A"})
	_, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "B"})

	_, err := svc.UpdateRoomEditable(context.Background(), room.ID, domain.Room{
		Name:          "Full Room",
		MaxCharacters: 1,
	})
	if err == nil {
		t.Fatal("expected error when setting max_characters below current count")
	}
}

// ─── Characters ───────────────────────────────────────────────────────────────

func TestAddCharacter_AddsToRoom(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	updated, err := svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Hero"})
	if err != nil {
		t.Fatalf("AddCharacter: %v", err)
	}
	if len(updated.Characters) != 1 {
		t.Fatalf("expected 1 character, got %d", len(updated.Characters))
	}
	if updated.Characters[0].Name != "Hero" {
		t.Fatalf("expected 'Hero', got %q", updated.Characters[0].Name)
	}
}

func TestAddCharacter_RejectsEmptyName(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	_, err := svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: ""})
	if err == nil {
		t.Fatal("expected error on empty character name")
	}
}

func TestAddCharacter_EnforcesLimit(t *testing.T) {
	t.Parallel()
	cfg := config.Config{LLMModel: "mock", MaxRoomCharacters: 2}
	svc := New(cfg, memory.NewRepository(), llm.NewMockProvider(cfg.LLMModel))
	room, _ := svc.CreateRoom(context.Background(), domain.Room{Name: "Room", MaxCharacters: 2})
	svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "A"})
	svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "B"})

	_, err := svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "C"})
	if err == nil {
		t.Fatal("expected error when exceeding character limit")
	}
}

func TestRemoveCharacter_RemovesFromRoom(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	updated, _ := svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Hero"})
	charID := updated.Characters[0].ID

	result, err := svc.RemoveCharacter(context.Background(), room.ID, charID)
	if err != nil {
		t.Fatalf("RemoveCharacter: %v", err)
	}
	if len(result.Characters) != 0 {
		t.Fatalf("expected 0 characters after removal, got %d", len(result.Characters))
	}
}

func TestRemoveCharacter_ReturnsErrorForMissing(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	_, err := svc.RemoveCharacter(context.Background(), room.ID, "nonexistent")
	if err == nil {
		t.Fatal("expected error when removing nonexistent character")
	}
}

// ─── Messages ─────────────────────────────────────────────────────────────────

func TestSendMessage_AppendsToRoom(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	msg, err := svc.SendMessage(context.Background(), domain.Message{
		RoomID:  room.ID,
		Content: "Hello",
		Role:    domain.RoleUser,
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if msg.ID == "" {
		t.Fatal("expected non-empty message ID")
	}
	msgs, _ := svc.ListMessages(context.Background(), room.ID, 0, 100)
	if len(msgs) != 1 || msgs[0].Content != "Hello" {
		t.Fatalf("expected 1 message 'Hello', got %v", msgs)
	}
}

func TestSendMessage_RejectsEmptyContent(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	_, err := svc.SendMessage(context.Background(), domain.Message{
		RoomID:  room.ID,
		Content: "",
		Role:    domain.RoleUser,
	})
	if err == nil {
		t.Fatal("expected error on empty content")
	}
}

func TestSendMessage_BlocksPausedRoom(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	svc.SetRoomStatus(context.Background(), room.ID, "paused")

	_, err := svc.SendMessage(context.Background(), domain.Message{
		RoomID:  room.ID,
		Content: "test",
		Role:    domain.RoleUser,
	})
	if err == nil {
		t.Fatal("expected error sending to paused room")
	}
}

func TestEditMessage_UpdatesContent(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	msg, _ := svc.SendMessage(context.Background(), domain.Message{
		RoomID:   room.ID,
		Content:  "original",
		Role:     domain.RoleUser,
		AuthorID: "user-1",
	})
	updated, err := svc.EditMessage(context.Background(), room.ID, msg.ID, "edited", "user-1")
	if err != nil {
		t.Fatalf("EditMessage: %v", err)
	}
	if updated.Content != "edited" {
		t.Fatalf("expected 'edited', got %q", updated.Content)
	}
	if updated.EditedAt == nil {
		t.Fatal("expected EditedAt to be set")
	}
}

func TestEditMessage_ReturnsForbiddenForNonAuthor(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	msg, _ := svc.SendMessage(context.Background(), domain.Message{
		RoomID:   room.ID,
		Content:  "original",
		Role:     domain.RoleUser,
		AuthorID: "user-1",
	})
	_, err := svc.EditMessage(context.Background(), room.ID, msg.ID, "hijacked", "user-2")
	if err == nil {
		t.Fatal("expected error when non-author edits message")
	}
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got: %v", err)
	}
}

func TestDeleteMessage_RemovesMessage(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	msg, _ := svc.SendMessage(context.Background(), domain.Message{
		RoomID:   room.ID,
		Content:  "bye",
		Role:     domain.RoleUser,
		AuthorID: "user-1",
	})
	if err := svc.DeleteMessage(context.Background(), room.ID, msg.ID, "user-1"); err != nil {
		t.Fatalf("DeleteMessage: %v", err)
	}
	msgs, _ := svc.ListMessages(context.Background(), room.ID, 0, 100)
	if len(msgs) != 0 {
		t.Fatalf("expected 0 messages after delete, got %d", len(msgs))
	}
}

func TestDeleteMessage_ReturnsForbiddenForNonAuthor(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	msg, _ := svc.SendMessage(context.Background(), domain.Message{
		RoomID:   room.ID,
		Content:  "mine",
		Role:     domain.RoleUser,
		AuthorID: "user-1",
	})
	err := svc.DeleteMessage(context.Background(), room.ID, msg.ID, "user-2")
	if err == nil {
		t.Fatal("expected error when non-author deletes message")
	}
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got: %v", err)
	}
}

// ─── Knowledge / RAG ──────────────────────────────────────────────────────────

func TestUpsertKnowledge_CreatesAndUpdates(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")

	doc, err := svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{
		RoomID:  room.ID,
		Title:   "Lore",
		Content: "Ancient history",
	})
	if err != nil {
		t.Fatalf("UpsertKnowledge create: %v", err)
	}
	if doc.ID == "" {
		t.Fatal("expected non-empty doc ID")
	}

	doc.Content = "Updated history"
	updated, err := svc.UpsertKnowledge(context.Background(), doc)
	if err != nil {
		t.Fatalf("UpsertKnowledge update: %v", err)
	}
	if updated.Content != "Updated history" {
		t.Fatalf("expected updated content, got %q", updated.Content)
	}
	if !updated.CreatedAt.Equal(doc.CreatedAt) {
		t.Fatal("CreatedAt should be preserved on update")
	}
}

func TestDeleteKnowledge_RemovesDocument(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	doc, _ := svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{
		RoomID:  room.ID,
		Title:   "Lore",
		Content: "stuff",
	})
	if err := svc.DeleteKnowledge(context.Background(), room.ID, doc.ID); err != nil {
		t.Fatalf("DeleteKnowledge: %v", err)
	}
	docs, _ := svc.ListKnowledge(context.Background(), room.ID)
	if len(docs) != 0 {
		t.Fatalf("expected 0 docs after delete, got %d", len(docs))
	}
}

func TestSearchKnowledge_ReturnsRelevantDocs(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Dragons", Content: "dragons breathe fire"})
	svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Ships", Content: "wooden sailing ships"})

	results, err := svc.SearchKnowledge(context.Background(), room.ID, "dragon fire", 5)
	if err != nil {
		t.Fatalf("SearchKnowledge: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least 1 search result")
	}
	if results[0].Title != "Dragons" {
		t.Fatalf("expected 'Dragons' as top result, got %q", results[0].Title)
	}
}

// ─── Tags ─────────────────────────────────────────────────────────────────────

func TestAddRoomTags_AddsDeduplicated(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")

	updated, err := svc.AddRoomTags(context.Background(), room.ID, []string{"fantasy", "dark", "fantasy"})
	if err != nil {
		t.Fatalf("AddRoomTags: %v", err)
	}
	if len(updated.Tags) != 2 {
		t.Fatalf("expected 2 tags (deduplicated), got %d: %v", len(updated.Tags), updated.Tags)
	}
}

func TestRemoveRoomTag_RemovesTag(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	svc.AddRoomTags(context.Background(), room.ID, []string{"a", "b", "c"})

	updated, err := svc.RemoveRoomTag(context.Background(), room.ID, "b")
	if err != nil {
		t.Fatalf("RemoveRoomTag: %v", err)
	}
	for _, tag := range updated.Tags {
		if tag == "b" {
			t.Fatal("tag 'b' should have been removed")
		}
	}
	if len(updated.Tags) != 2 {
		t.Fatalf("expected 2 remaining tags, got %d", len(updated.Tags))
	}
}

// ─── Clone ────────────────────────────────────────────────────────────────────

func TestCloneRoom_CopiesCharactersMessagesAndDocs(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	source := createRoom(t, svc, "Source")

	svc.AddCharacter(context.Background(), source.ID, domain.Character{Name: "Warrior"})
	svc.SendMessage(context.Background(), domain.Message{RoomID: source.ID, Content: "hi", Role: domain.RoleUser})
	svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: source.ID, Title: "Lore", Content: "stuff"})

	clone, err := svc.CloneRoom(context.Background(), source.ID, "Clone", "user-99")
	if err != nil {
		t.Fatalf("CloneRoom: %v", err)
	}
	if clone.ID == source.ID {
		t.Fatal("clone should have a different ID")
	}
	if clone.CreatedBy != "user-99" {
		t.Fatalf("expected clone owner 'user-99', got %q", clone.CreatedBy)
	}
	if len(clone.Characters) != 1 || clone.Characters[0].Name != "Warrior" {
		t.Fatalf("expected 1 cloned character 'Warrior', got %v", clone.Characters)
	}

	msgs, _ := svc.ListMessages(context.Background(), clone.ID, 0, 100)
	if len(msgs) != 1 || msgs[0].Content != "hi" {
		t.Fatalf("expected 1 cloned message, got %v", msgs)
	}

	docs, _ := svc.ListKnowledge(context.Background(), clone.ID)
	if len(docs) != 1 || docs[0].Title != "Lore" {
		t.Fatalf("expected 1 cloned doc, got %v", docs)
	}
}

// ─── Status ───────────────────────────────────────────────────────────────────

func TestSetRoomStatus_ValidStatus(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")

	for _, status := range []string{"paused", "archived", "active"} {
		updated, err := svc.SetRoomStatus(context.Background(), room.ID, status)
		if err != nil {
			t.Fatalf("SetRoomStatus(%q): %v", status, err)
		}
		if updated.Status != domain.RoomStatus(status) {
			t.Fatalf("expected status %q, got %q", status, updated.Status)
		}
	}
}

func TestSetRoomStatus_RejectsInvalidStatus(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	_, err := svc.SetRoomStatus(context.Background(), room.ID, "deleted")
	if err == nil {
		t.Fatal("expected error on invalid status")
	}
}

// ─── SendUserMessage ──────────────────────────────────────────────────────────

func TestSendUserMessage_EnforcesUserRole(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")

	_, err := svc.SendUserMessage(context.Background(), room.ID, "u1", "Alice", "hi", domain.RoleAssistant)
	if err == nil {
		t.Fatal("expected error when sending non-user role via SendUserMessage")
	}
}

func TestSendUserMessage_SetsAuthorIdentity(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")

	msg, err := svc.SendUserMessage(context.Background(), room.ID, "u1", "Alice", "hello", domain.RoleUser)
	if err != nil {
		t.Fatalf("SendUserMessage: %v", err)
	}
	if msg.AuthorID != "u1" {
		t.Fatalf("expected author_id 'u1', got %q", msg.AuthorID)
	}
	if msg.AuthorName != "Alice" {
		t.Fatalf("expected author_name 'Alice', got %q", msg.AuthorName)
	}
}

// ─── SearchRooms ──────────────────────────────────────────────────────────────

func TestSearchRooms_MatchesSummaryField(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	_, _ = svc.CreateRoom(context.Background(), domain.Room{Name: "Room A", Summary: "hidden dragon lore"})
	_, _ = svc.CreateRoom(context.Background(), domain.Room{Name: "Room B", Summary: "space adventure"})

	results, err := svc.SearchRooms(context.Background(), "dragon", "")
	if err != nil {
		t.Fatalf("SearchRooms: %v", err)
	}
	if len(results) != 1 || results[0].Name != "Room A" {
		t.Fatalf("expected 1 result matching summary, got %d: %v", len(results), results)
	}
}

// ─── RunSwarmStep ─────────────────────────────────────────────────────────────

func TestRunSwarmStep_UsesPerCharacterProvider(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Swarm Room")
	_, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{
		Name:  "Bot1",
		Role:  domain.RoleAssistant,
		IsLLM: true,
	})
	_, _ = svc.SendMessage(context.Background(), domain.Message{RoomID: room.ID, Content: "start", Role: domain.RoleUser})

	outputs, err := svc.RunSwarmStep(context.Background(), room.ID, 1)
	if err != nil {
		t.Fatalf("RunSwarmStep: %v", err)
	}
	if len(outputs) != 1 {
		t.Fatalf("expected 1 output, got %d", len(outputs))
	}
	if outputs[0].Role != domain.RoleAssistant {
		t.Fatalf("expected assistant role, got %q", outputs[0].Role)
	}
}

// ─── ExportRoom ───────────────────────────────────────────────────────────────

func TestExportRoom_IncludesAllData(t *testing.T) {
	t.Parallel()
	svc := newTestService()
	room := createRoom(t, svc, "Room")
	svc.SendMessage(context.Background(), domain.Message{RoomID: room.ID, Content: "msg", Role: domain.RoleUser})
	svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Doc", Content: "content"})

	data, err := svc.ExportRoom(context.Background(), room.ID)
	if err != nil {
		t.Fatalf("ExportRoom: %v", err)
	}
	if data["room"] == nil {
		t.Fatal("expected room in export")
	}
	msgs, _ := data["messages"].([]domain.Message)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message in export, got %d", len(msgs))
	}
	docs, _ := data["docs"].([]domain.KnowledgeDocument)
	if len(docs) != 1 {
		t.Fatalf("expected 1 doc in export, got %d", len(docs))
	}
	if data["exported_at"] == nil {
		t.Fatal("expected exported_at in export")
	}
}
