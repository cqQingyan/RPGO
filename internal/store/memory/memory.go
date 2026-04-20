package memory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"rpbackend/internal/domain"
	"rpbackend/internal/store"
	"rpbackend/internal/util"
)

// Repository provides a fully in-memory implementation of the persistence layer.
type Repository struct {
	mu       sync.RWMutex
	rooms    map[string]domain.Room
	messages map[string][]domain.Message
	docs     map[string]domain.KnowledgeDocument
}

// NewRepository creates an empty in-memory repository.
func NewRepository() *Repository {
	return &Repository{
		rooms:    make(map[string]domain.Room),
		messages: make(map[string][]domain.Message),
		docs:     make(map[string]domain.KnowledgeDocument),
	}
}

func (r *Repository) Health(context.Context) error { return nil }

func (r *Repository) Stats(context.Context) (store.Stats, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	stats := store.Stats{Rooms: len(r.rooms), Documents: len(r.docs)}
	for _, room := range r.rooms {
		stats.Characters += len(room.Characters)
	}
	for _, msgs := range r.messages {
		stats.Messages += len(msgs)
	}
	return stats, nil
}

func (r *Repository) ListRoomsByOwner(_ context.Context, ownerID string) ([]domain.Room, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	rooms := make([]domain.Room, 0)
	for _, room := range r.rooms {
		if room.CreatedBy == ownerID {
			rooms = append(rooms, room.Clone())
		}
	}
	sort.Slice(rooms, func(i, j int) bool {
		if rooms[i].UpdatedAt.Equal(rooms[j].UpdatedAt) {
			return rooms[i].Name < rooms[j].Name
		}
		return rooms[i].UpdatedAt.After(rooms[j].UpdatedAt)
	})
	return rooms, nil
}

func (r *Repository) ListRooms(context.Context) ([]domain.Room, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	rooms := make([]domain.Room, 0, len(r.rooms))
	for _, room := range r.rooms {
		rooms = append(rooms, room.Clone())
	}
	sort.Slice(rooms, func(i, j int) bool {
		if rooms[i].UpdatedAt.Equal(rooms[j].UpdatedAt) {
			return rooms[i].Name < rooms[j].Name
		}
		return rooms[i].UpdatedAt.After(rooms[j].UpdatedAt)
	})
	return rooms, nil
}

func (r *Repository) CreateRoom(_ context.Context, room domain.Room) (domain.Room, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if strings.TrimSpace(room.ID) == "" {
		room.ID = util.NewID("room")
	}
	if _, exists := r.rooms[room.ID]; exists {
		return domain.Room{}, fmt.Errorf("room %q already exists", room.ID)
	}

	now := time.Now().UTC()
	room.Normalize()
	room.CreatedAt = now
	room.UpdatedAt = now
	if err := room.Validate(); err != nil {
		return domain.Room{}, err
	}

	r.rooms[room.ID] = room.Clone()
	return room.Clone(), nil
}

func (r *Repository) UpdateRoom(_ context.Context, room domain.Room) (domain.Room, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, exists := r.rooms[room.ID]
	if !exists {
		return domain.Room{}, errors.New("room not found")
	}
	room.CreatedAt = existing.CreatedAt
	room.UpdatedAt = time.Now().UTC()
	room.Normalize()
	if err := room.Validate(); err != nil {
		return domain.Room{}, err
	}

	r.rooms[room.ID] = room.Clone()
	return room.Clone(), nil
}

func (r *Repository) GetRoom(_ context.Context, id string) (domain.Room, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	room, exists := r.rooms[id]
	if !exists {
		return domain.Room{}, errors.New("room not found")
	}
	return room.Clone(), nil
}

func (r *Repository) DeleteRoom(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.rooms[id]; !exists {
		return errors.New("room not found")
	}
	delete(r.rooms, id)
	delete(r.messages, id)
	for docID, doc := range r.docs {
		if doc.RoomID == id {
			delete(r.docs, docID)
		}
	}
	return nil
}

func (r *Repository) AddCharacter(_ context.Context, roomID string, character domain.Character) (domain.Room, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	room, exists := r.rooms[roomID]
	if !exists {
		return domain.Room{}, errors.New("room not found")
	}
	if !room.CanAddCharacter() {
		return domain.Room{}, fmt.Errorf("room character limit reached: %d", room.MaxCharacters)
	}
	if strings.TrimSpace(character.ID) == "" {
		character.ID = util.NewID("char")
	}
	if strings.TrimSpace(character.Name) == "" {
		return domain.Room{}, errors.New("character name is required")
	}
	if room.HasCharacter(character.ID) {
		return domain.Room{}, fmt.Errorf("character %q already exists in room", character.ID)
	}

	now := time.Now().UTC()
	character.CreatedAt = now
	character.UpdatedAt = now
	room.Characters = append(room.Characters, character)
	room.UpdatedAt = now

	r.rooms[roomID] = room.Clone()
	return room.Clone(), nil
}

func (r *Repository) UpdateCharacter(_ context.Context, roomID string, character domain.Character) (domain.Room, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	room, exists := r.rooms[roomID]
	if !exists {
		return domain.Room{}, errors.New("room not found")
	}
	found := false
	for i, c := range room.Characters {
		if c.ID == character.ID {
			character.CreatedAt = c.CreatedAt
			character.UpdatedAt = time.Now().UTC()
			room.Characters[i] = character
			found = true
			break
		}
	}
	if !found {
		return domain.Room{}, errors.New("character not found")
	}
	room.UpdatedAt = time.Now().UTC()
	r.rooms[roomID] = room.Clone()
	return room.Clone(), nil
}

func (r *Repository) ClearMessages(_ context.Context, roomID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.rooms[roomID]; !exists {
		return errors.New("room not found")
	}
	r.messages[roomID] = nil
	return nil
}

func (r *Repository) ListMessages(_ context.Context, roomID string, offset, limit int) ([]domain.Message, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	msgs := r.messages[roomID]
	total := len(msgs)
	if total == 0 {
		return []domain.Message{}, nil
	}

	// Calculate the window: we want the most recent `limit` messages, shifted by `offset`.
	// offset=0, limit=50 → last 50 messages
	// offset=50, limit=50 → messages [total-100, total-50)
	end := total - offset
	if end <= 0 {
		return []domain.Message{}, nil
	}
	if limit <= 0 || limit > end {
		limit = end
	}
	start := end - limit
	if start < 0 {
		start = 0
	}

	result := make([]domain.Message, 0, end-start)
	for _, msg := range msgs[start:end] {
		result = append(result, msg.Clone())
	}
	return result, nil
}

func (r *Repository) AppendMessage(_ context.Context, message domain.Message) (domain.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if strings.TrimSpace(message.RoomID) == "" {
		return domain.Message{}, errors.New("room id is required")
	}
	if _, exists := r.rooms[message.RoomID]; !exists {
		return domain.Message{}, errors.New("room not found")
	}
	if strings.TrimSpace(message.ID) == "" {
		message.ID = util.NewID("msg")
	}
	if strings.TrimSpace(message.Content) == "" {
		return domain.Message{}, errors.New("message content is required")
	}
	message.CreatedAt = time.Now().UTC()
	if message.Metadata == nil {
		message.Metadata = map[string]any{}
	}

	r.messages[message.RoomID] = append(r.messages[message.RoomID], message.Clone())
	return message.Clone(), nil
}

func (r *Repository) GetMessage(_ context.Context, roomID, messageID string) (domain.Message, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, msg := range r.messages[roomID] {
		if msg.ID == messageID {
			return msg.Clone(), nil
		}
	}
	return domain.Message{}, errors.New("message not found")
}

func (r *Repository) UpdateMessage(_ context.Context, message domain.Message) (domain.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	msgs := r.messages[message.RoomID]
	for i, msg := range msgs {
		if msg.ID == message.ID {
			message.CreatedAt = msg.CreatedAt
			now := time.Now().UTC()
			message.EditedAt = &now
			r.messages[message.RoomID][i] = message.Clone()
			return message.Clone(), nil
		}
	}
	return domain.Message{}, errors.New("message not found")
}

func (r *Repository) DeleteMessage(_ context.Context, roomID, messageID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	msgs := r.messages[roomID]
	for i, msg := range msgs {
		if msg.ID == messageID {
			r.messages[roomID] = append(msgs[:i], msgs[i+1:]...)
			return nil
		}
	}
	return errors.New("message not found")
}

func (r *Repository) UpsertDocument(_ context.Context, document domain.KnowledgeDocument) (domain.KnowledgeDocument, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if strings.TrimSpace(document.RoomID) == "" {
		return domain.KnowledgeDocument{}, errors.New("room id is required")
	}
	if _, exists := r.rooms[document.RoomID]; !exists {
		return domain.KnowledgeDocument{}, errors.New("room not found")
	}
	if strings.TrimSpace(document.ID) == "" {
		document.ID = util.NewID("doc")
	}
	if strings.TrimSpace(document.Title) == "" {
		return domain.KnowledgeDocument{}, errors.New("document title is required")
	}
	if strings.TrimSpace(document.Content) == "" {
		return domain.KnowledgeDocument{}, errors.New("document content is required")
	}
	now := time.Now().UTC()
	if existing, exists := r.docs[document.ID]; exists {
		document.CreatedAt = existing.CreatedAt
	} else {
		document.CreatedAt = now
	}
	document.UpdatedAt = now
	r.docs[document.ID] = document.Clone()
	return document.Clone(), nil
}

func (r *Repository) DeleteDocument(_ context.Context, roomID, docID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	doc, exists := r.docs[docID]
	if !exists || doc.RoomID != roomID {
		return errors.New("document not found")
	}
	delete(r.docs, docID)
	return nil
}

func (r *Repository) ListDocuments(_ context.Context, roomID string) ([]domain.KnowledgeDocument, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	docs := make([]domain.KnowledgeDocument, 0)
	for _, doc := range r.docs {
		if roomID == "" || doc.RoomID == roomID {
			docs = append(docs, doc.Clone())
		}
	}
	sort.Slice(docs, func(i, j int) bool {
		return docs[i].UpdatedAt.After(docs[j].UpdatedAt)
	})
	return docs, nil
}

func (r *Repository) SearchDocuments(_ context.Context, roomID, query string, limit int) ([]domain.KnowledgeDocument, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if limit <= 0 {
		limit = 5
	}
	query = strings.TrimSpace(strings.ToLower(query))
	type scored struct {
		doc   domain.KnowledgeDocument
		score int
	}
	candidates := make([]scored, 0)
	for _, doc := range r.docs {
		if roomID != "" && doc.RoomID != roomID {
			continue
		}
		score := scoreDocument(doc, query)
		if score > 0 || query == "" {
			candidates = append(candidates, scored{doc: doc.Clone(), score: score})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score == candidates[j].score {
			return candidates[i].doc.UpdatedAt.After(candidates[j].doc.UpdatedAt)
		}
		return candidates[i].score > candidates[j].score
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	results := make([]domain.KnowledgeDocument, 0, len(candidates))
	for _, item := range candidates {
		results = append(results, item.doc.Clone())
	}
	return results, nil
}

func scoreDocument(doc domain.KnowledgeDocument, query string) int {
	if query == "" {
		return 1
	}
	text := strings.ToLower(doc.Title + " " + doc.Content + " " + strings.Join(doc.Tags, " "))
	score := 0
	for _, token := range strings.Fields(query) {
		if strings.Contains(text, token) {
			score++
		}
	}
	return score
}
