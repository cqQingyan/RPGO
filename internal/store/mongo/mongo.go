package mongo

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rpbackend/internal/domain"
	"rpbackend/internal/store"
	"rpbackend/internal/util"
)

// Repository is a MongoDB-backed implementation of the persistence layer.
type Repository struct {
	client    *mongo.Client
	db        *mongo.Database
	rooms     *mongo.Collection
	messages  *mongo.Collection
	documents *mongo.Collection
}

// NewRepository connects to MongoDB and prepares the repository handles.
func NewRepository(ctx context.Context, uri, database string) (*Repository, error) {
	if strings.TrimSpace(uri) == "" {
		return nil, errors.New("mongo uri is required")
	}
	if strings.TrimSpace(database) == "" {
		database = "rpbackend"
	}

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetAppName("rpbackend"))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping mongo: %w", err)
	}

	db := client.Database(database)
	repo := &Repository{
		client:    client,
		db:        db,
		rooms:     db.Collection("rooms"),
		messages:  db.Collection("messages"),
		documents: db.Collection("documents"),
	}
	if err := repo.ensureIndexes(ctx); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}
	return repo, nil
}

func (r *Repository) Health(ctx context.Context) error {
	return r.client.Ping(ctx, nil)
}

func (r *Repository) ensureIndexes(ctx context.Context) error {
	indexCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	roomIndexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetName("room_id_unique").SetUnique(true)},
		{Keys: bson.D{{Key: "updated_at", Value: -1}}, Options: options.Index().SetName("room_updated_at")},
		{Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetName("room_name")},
		{Keys: bson.D{{Key: "created_by", Value: 1}}, Options: options.Index().SetName("room_created_by")},
	}
	if _, err := r.rooms.Indexes().CreateMany(indexCtx, roomIndexes); err != nil {
		return fmt.Errorf("create room indexes: %w", err)
	}

	messageIndexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "room_id", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("message_room_created_at")},
		{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetName("message_id_unique").SetUnique(true)},
	}
	if _, err := r.messages.Indexes().CreateMany(indexCtx, messageIndexes); err != nil {
		return fmt.Errorf("create message indexes: %w", err)
	}

	documentIndexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "room_id", Value: 1}, {Key: "updated_at", Value: -1}}, Options: options.Index().SetName("document_room_updated_at")},
		{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetName("document_id_unique").SetUnique(true)},
	}
	if _, err := r.documents.Indexes().CreateMany(indexCtx, documentIndexes); err != nil {
		return fmt.Errorf("create document indexes: %w", err)
	}

	return nil
}

// Close disconnects the Mongo client.
func (r *Repository) Close(ctx context.Context) error {
	if r == nil || r.client == nil {
		return nil
	}
	return r.client.Disconnect(ctx)
}

func (r *Repository) Stats(ctx context.Context) (store.Stats, error) {
	rooms, err := r.listRooms(ctx)
	if err != nil {
		return store.Stats{}, err
	}
	messageCount, err := r.messages.CountDocuments(ctx, bson.M{})
	if err != nil {
		return store.Stats{}, err
	}
	documentCount, err := r.documents.CountDocuments(ctx, bson.M{})
	if err != nil {
		return store.Stats{}, err
	}
	stats := store.Stats{
		Rooms:      len(rooms),
		Messages:   int(messageCount),
		Documents:  int(documentCount),
		Characters: 0,
	}
	for _, room := range rooms {
		stats.Characters += len(room.Characters)
	}
	return stats, nil
}

func (r *Repository) ListRoomsByOwner(ctx context.Context, ownerID string) ([]domain.Room, error) {
	cursor, err := r.rooms.Find(ctx, bson.M{"created_by": ownerID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	rooms := make([]domain.Room, 0)
	for cursor.Next(ctx) {
		var room domain.Room
		if err := cursor.Decode(&room); err != nil {
			return nil, err
		}
		rooms = append(rooms, room.Clone())
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	sort.Slice(rooms, func(i, j int) bool {
		if rooms[i].UpdatedAt.Equal(rooms[j].UpdatedAt) {
			return rooms[i].Name < rooms[j].Name
		}
		return rooms[i].UpdatedAt.After(rooms[j].UpdatedAt)
	})
	return rooms, nil
}

func (r *Repository) ListRooms(ctx context.Context) ([]domain.Room, error) {
	rooms, err := r.listRooms(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(rooms, func(i, j int) bool {
		if rooms[i].UpdatedAt.Equal(rooms[j].UpdatedAt) {
			return rooms[i].Name < rooms[j].Name
		}
		return rooms[i].UpdatedAt.After(rooms[j].UpdatedAt)
	})
	return rooms, nil
}

func (r *Repository) CreateRoom(ctx context.Context, room domain.Room) (domain.Room, error) {
	if strings.TrimSpace(room.ID) == "" {
		room.ID = util.NewID("room")
	}
	room.Normalize()
	now := time.Now().UTC()
	room.CreatedAt = now
	room.UpdatedAt = now
	if err := room.Validate(); err != nil {
		return domain.Room{}, err
	}
	if _, err := r.rooms.InsertOne(ctx, room); err != nil {
		return domain.Room{}, err
	}
	return room.Clone(), nil
}

func (r *Repository) UpdateRoom(ctx context.Context, room domain.Room) (domain.Room, error) {
	existing, err := r.GetRoom(ctx, room.ID)
	if err != nil {
		return domain.Room{}, err
	}
	room.CreatedAt = existing.CreatedAt
	room.UpdatedAt = time.Now().UTC()
	room.Normalize()
	if err := room.Validate(); err != nil {
		return domain.Room{}, err
	}
	result, err := r.rooms.ReplaceOne(ctx, bson.M{"id": room.ID}, room)
	if err != nil {
		return domain.Room{}, err
	}
	if result.MatchedCount == 0 {
		return domain.Room{}, errors.New("room not found")
	}
	return room.Clone(), nil
}

func (r *Repository) GetRoom(ctx context.Context, id string) (domain.Room, error) {
	var room domain.Room
	if err := r.rooms.FindOne(ctx, bson.M{"id": id}).Decode(&room); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.Room{}, errors.New("room not found")
		}
		return domain.Room{}, err
	}
	return room.Clone(), nil
}

func (r *Repository) DeleteRoom(ctx context.Context, id string) error {
	result, err := r.rooms.DeleteOne(ctx, bson.M{"id": id})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return errors.New("room not found")
	}
	if _, err := r.messages.DeleteMany(ctx, bson.M{"room_id": id}); err != nil {
		return err
	}
	if _, err := r.documents.DeleteMany(ctx, bson.M{"room_id": id}); err != nil {
		return err
	}
	return nil
}

func (r *Repository) AddCharacter(ctx context.Context, roomID string, character domain.Character) (domain.Room, error) {
	room, err := r.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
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
	character.CreatedAt = time.Now().UTC()
	character.UpdatedAt = character.CreatedAt
	room.Characters = append(room.Characters, character)
	room.UpdatedAt = time.Now().UTC()
	return r.UpdateRoom(ctx, room)
}

func (r *Repository) UpdateCharacter(ctx context.Context, roomID string, character domain.Character) (domain.Room, error) {
	room, err := r.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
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
	return r.UpdateRoom(ctx, room)
}

func (r *Repository) ClearMessages(ctx context.Context, roomID string) error {
	if _, err := r.GetRoom(ctx, roomID); err != nil {
		return err
	}
	_, err := r.messages.DeleteMany(ctx, bson.M{"room_id": roomID})
	return err
}

func (r *Repository) ListMessages(ctx context.Context, roomID string, offset, limit int) ([]domain.Message, error) {
	filter := bson.M{"room_id": roomID}
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	if offset > 0 {
		opts.SetSkip(int64(offset))
	}
	if limit > 0 {
		opts.SetLimit(int64(limit))
	}
	cursor, err := r.messages.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	msgs := make([]domain.Message, 0)
	for cursor.Next(ctx) {
		var msg domain.Message
		if err := cursor.Decode(&msg); err != nil {
			return nil, err
		}
		msgs = append(msgs, msg.Clone())
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	// Reverse to chronological order (oldest first).
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, nil
}

func (r *Repository) AppendMessage(ctx context.Context, message domain.Message) (domain.Message, error) {
	if strings.TrimSpace(message.RoomID) == "" {
		return domain.Message{}, errors.New("room id is required")
	}
	if _, err := r.GetRoom(ctx, message.RoomID); err != nil {
		return domain.Message{}, err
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
	if _, err := r.messages.InsertOne(ctx, message); err != nil {
		return domain.Message{}, err
	}
	return message.Clone(), nil
}

func (r *Repository) GetMessage(ctx context.Context, roomID, messageID string) (domain.Message, error) {
	var msg domain.Message
	err := r.messages.FindOne(ctx, bson.M{"id": messageID, "room_id": roomID}).Decode(&msg)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.Message{}, errors.New("message not found")
		}
		return domain.Message{}, err
	}
	return msg.Clone(), nil
}

func (r *Repository) UpdateMessage(ctx context.Context, message domain.Message) (domain.Message, error) {
	existing, err := r.GetMessage(ctx, message.RoomID, message.ID)
	if err != nil {
		return domain.Message{}, err
	}
	message.CreatedAt = existing.CreatedAt
	now := time.Now().UTC()
	message.EditedAt = &now
	result, err := r.messages.ReplaceOne(ctx, bson.M{"id": message.ID, "room_id": message.RoomID}, message)
	if err != nil {
		return domain.Message{}, err
	}
	if result.MatchedCount == 0 {
		return domain.Message{}, errors.New("message not found")
	}
	return message.Clone(), nil
}

func (r *Repository) DeleteMessage(ctx context.Context, roomID, messageID string) error {
	result, err := r.messages.DeleteOne(ctx, bson.M{"id": messageID, "room_id": roomID})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return errors.New("message not found")
	}
	return nil
}

func (r *Repository) UpsertDocument(ctx context.Context, document domain.KnowledgeDocument) (domain.KnowledgeDocument, error) {
	if strings.TrimSpace(document.RoomID) == "" {
		return domain.KnowledgeDocument{}, errors.New("room id is required")
	}
	if _, err := r.GetRoom(ctx, document.RoomID); err != nil {
		return domain.KnowledgeDocument{}, err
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
	var existing domain.KnowledgeDocument
	err := r.documents.FindOne(ctx, bson.M{"id": document.ID}).Decode(&existing)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return domain.KnowledgeDocument{}, err
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		document.CreatedAt = now
	} else {
		document.CreatedAt = existing.CreatedAt
	}
	document.UpdatedAt = now
	_, err = r.documents.ReplaceOne(ctx, bson.M{"id": document.ID}, document, options.Replace().SetUpsert(true))
	if err != nil {
		return domain.KnowledgeDocument{}, err
	}
	return document.Clone(), nil
}

func (r *Repository) DeleteDocument(ctx context.Context, roomID, docID string) error {
	result, err := r.documents.DeleteOne(ctx, bson.M{"id": docID, "room_id": roomID})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return errors.New("document not found")
	}
	return nil
}

func (r *Repository) ListDocuments(ctx context.Context, roomID string) ([]domain.KnowledgeDocument, error) {
	filter := bson.M{}
	if strings.TrimSpace(roomID) != "" {
		filter["room_id"] = roomID
	}
	cursor, err := r.documents.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	docs := make([]domain.KnowledgeDocument, 0)
	for cursor.Next(ctx) {
		var doc domain.KnowledgeDocument
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		docs = append(docs, doc.Clone())
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return docs, nil
}

func (r *Repository) SearchDocuments(ctx context.Context, roomID, query string, limit int) ([]domain.KnowledgeDocument, error) {
	if limit <= 0 {
		limit = 5
	}
	filter := bson.M{}
	if strings.TrimSpace(roomID) != "" {
		filter["room_id"] = roomID
	}
	cursor, err := r.documents.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	query = strings.TrimSpace(strings.ToLower(query))
	type scored struct {
		doc   domain.KnowledgeDocument
		score int
	}
	candidates := make([]scored, 0)
	for cursor.Next(ctx) {
		var doc domain.KnowledgeDocument
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		score := scoreDocument(doc, query)
		if score > 0 || query == "" {
			candidates = append(candidates, scored{doc: doc.Clone(), score: score})
		}
	}
	if err := cursor.Err(); err != nil {
		return nil, err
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

func (r *Repository) listRooms(ctx context.Context) ([]domain.Room, error) {
	cursor, err := r.rooms.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	rooms := make([]domain.Room, 0)
	for cursor.Next(ctx) {
		var room domain.Room
		if err := cursor.Decode(&room); err != nil {
			return nil, err
		}
		rooms = append(rooms, room.Clone())
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return rooms, nil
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
