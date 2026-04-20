package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rpbackend/internal/domain"
)

// MongoStore persists auth accounts and sessions in MongoDB.
type MongoStore struct {
	client   *mongo.Client
	db       *mongo.Database
	accounts *mongo.Collection
	sessions *mongo.Collection
}

type accountDocument struct {
	ID           string        `bson:"id"`
	Username     string        `bson:"username"`
	DisplayName  string        `bson:"display_name"`
	Role         domain.UserRole `bson:"role"`
	CreatedAt    time.Time     `bson:"created_at"`
	UpdatedAt    time.Time     `bson:"updated_at"`
	PasswordHash string        `bson:"password_hash"`
}

type sessionDocument struct {
	Token     string    `bson:"token"`
	UserID    string    `bson:"user_id"`
	CreatedAt time.Time `bson:"created_at"`
}

// NewMongoStore connects to MongoDB and prepares the auth collections.
func NewMongoStore(ctx context.Context, uri, database string) (*MongoStore, error) {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return nil, errors.New("mongo uri is required")
	}
	if strings.TrimSpace(database) == "" {
		database = "rpbackend"
	}

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetAppName("rpbackend-auth"))
	if err != nil {
		return nil, fmt.Errorf("connect mongo auth store: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping mongo auth store: %w", err)
	}

	store := &MongoStore{
		client:   client,
		db:       client.Database(database),
		accounts: client.Database(database).Collection("auth_accounts"),
		sessions: client.Database(database).Collection("auth_sessions"),
	}
	if err := store.ensureIndexes(ctx); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}
	return store, nil
}

func (s *MongoStore) ensureIndexes(ctx context.Context) error {
	indexCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	accountIndexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetName("auth_account_id_unique").SetUnique(true)},
		{Keys: bson.D{{Key: "username", Value: 1}}, Options: options.Index().SetName("auth_account_username_unique").SetUnique(true)},
	}
	if _, err := s.accounts.Indexes().CreateMany(indexCtx, accountIndexes); err != nil {
		return fmt.Errorf("create auth account indexes: %w", err)
	}

	sessionIndexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "token", Value: 1}}, Options: options.Index().SetName("auth_session_token_unique").SetUnique(true)},
		{Keys: bson.D{{Key: "user_id", Value: 1}}, Options: options.Index().SetName("auth_session_user_id")},
	}
	if _, err := s.sessions.Indexes().CreateMany(indexCtx, sessionIndexes); err != nil {
		return fmt.Errorf("create auth session indexes: %w", err)
	}

	return nil
}

// Load loads all accounts and sessions from MongoDB.
func (s *MongoStore) Load(ctx context.Context) ([]accountRecord, map[string]string, error) {
	accountCursor, err := s.accounts.Find(ctx, bson.M{})
	if err != nil {
		return nil, nil, err
	}
	defer accountCursor.Close(ctx)

	accounts := make([]accountRecord, 0)
	for accountCursor.Next(ctx) {
		var doc accountDocument
		if err := accountCursor.Decode(&doc); err != nil {
			return nil, nil, err
		}
		accounts = append(accounts, doc.toRecord())
	}
	if err := accountCursor.Err(); err != nil {
		return nil, nil, err
	}

	sessionCursor, err := s.sessions.Find(ctx, bson.M{})
	if err != nil {
		return nil, nil, err
	}
	defer sessionCursor.Close(ctx)

	sessions := make(map[string]string)
	for sessionCursor.Next(ctx) {
		var doc sessionDocument
		if err := sessionCursor.Decode(&doc); err != nil {
			return nil, nil, err
		}
		sessions[doc.Token] = doc.UserID
	}
	if err := sessionCursor.Err(); err != nil {
		return nil, nil, err
	}

	return accounts, sessions, nil
}

// SaveAccount upserts an auth account document.
func (s *MongoStore) SaveAccount(ctx context.Context, record accountRecord) error {
	doc := accountDocumentFromRecord(record)
	_, err := s.accounts.ReplaceOne(ctx, bson.M{"id": doc.ID}, doc, options.Replace().SetUpsert(true))
	return err
}

// DeleteAccount removes an auth account and its sessions.
func (s *MongoStore) DeleteAccount(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return nil
	}
	if _, err := s.accounts.DeleteOne(ctx, bson.M{"id": userID}); err != nil {
		return err
	}
	if _, err := s.sessions.DeleteMany(ctx, bson.M{"user_id": userID}); err != nil {
		return err
	}
	return nil
}

// SaveSession upserts a session token.
func (s *MongoStore) SaveSession(ctx context.Context, token, userID string) error {
	doc := sessionDocument{Token: strings.TrimSpace(token), UserID: strings.TrimSpace(userID), CreatedAt: time.Now().UTC()}
	if doc.Token == "" || doc.UserID == "" {
		return errors.New("session token and user id are required")
	}
	_, err := s.sessions.ReplaceOne(ctx, bson.M{"token": doc.Token}, doc, options.Replace().SetUpsert(true))
	return err
}

// DeleteSession deletes a session token.
func (s *MongoStore) DeleteSession(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	_, err := s.sessions.DeleteOne(ctx, bson.M{"token": strings.TrimSpace(token)})
	return err
}

// Close disconnects the Mongo client.
func (s *MongoStore) Close(ctx context.Context) error {
	if s == nil || s.client == nil {
		return nil
	}
	return s.client.Disconnect(ctx)
}

func accountDocumentFromRecord(record accountRecord) accountDocument {
	return accountDocument{
		ID:           record.Account.ID,
		Username:     record.Account.Username,
		DisplayName:  record.Account.DisplayName,
		Role:         record.Account.Role,
		CreatedAt:    record.Account.CreatedAt,
		UpdatedAt:    record.Account.UpdatedAt,
		PasswordHash: record.PasswordHash,
	}
}

func (d accountDocument) toRecord() accountRecord {
	return accountRecord{
		Account: domain.UserAccount{
			ID:          d.ID,
			Username:    d.Username,
			DisplayName: d.DisplayName,
			Role:        d.Role,
			CreatedAt:   d.CreatedAt,
			UpdatedAt:   d.UpdatedAt,
		},
		PasswordHash: d.PasswordHash,
	}
}
