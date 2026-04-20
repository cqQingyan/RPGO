package store

import (
	"context"

	"rpbackend/internal/domain"
)

// Stats summarizes the current data footprint.
type Stats struct {
	Rooms      int `json:"rooms"`
	Messages   int `json:"messages"`
	Documents  int `json:"documents"`
	Characters int `json:"characters"`
}

// Repository is the canonical persistence contract used by the backend services.
type Repository interface {
	Health(ctx context.Context) error
	Stats(ctx context.Context) (Stats, error)

	ListRooms(ctx context.Context) ([]domain.Room, error)
	ListRoomsByOwner(ctx context.Context, ownerID string) ([]domain.Room, error)
	CreateRoom(ctx context.Context, room domain.Room) (domain.Room, error)
	UpdateRoom(ctx context.Context, room domain.Room) (domain.Room, error)
	GetRoom(ctx context.Context, id string) (domain.Room, error)
	DeleteRoom(ctx context.Context, id string) error
	AddCharacter(ctx context.Context, roomID string, character domain.Character) (domain.Room, error)
	UpdateCharacter(ctx context.Context, roomID string, character domain.Character) (domain.Room, error)

	ListMessages(ctx context.Context, roomID string, offset, limit int) ([]domain.Message, error)
	ClearMessages(ctx context.Context, roomID string) error
	AppendMessage(ctx context.Context, message domain.Message) (domain.Message, error)
	GetMessage(ctx context.Context, roomID, messageID string) (domain.Message, error)
	UpdateMessage(ctx context.Context, message domain.Message) (domain.Message, error)
	DeleteMessage(ctx context.Context, roomID, messageID string) error

	UpsertDocument(ctx context.Context, document domain.KnowledgeDocument) (domain.KnowledgeDocument, error)
	DeleteDocument(ctx context.Context, roomID, docID string) error
	ListDocuments(ctx context.Context, roomID string) ([]domain.KnowledgeDocument, error)
	SearchDocuments(ctx context.Context, roomID, query string, limit int) ([]domain.KnowledgeDocument, error)
}
