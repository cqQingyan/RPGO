package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"rpbackend/internal/domain"
	"rpbackend/internal/util"
)

// Manager keeps lightweight in-memory accounts and sessions for the course project.
type Manager struct {
	mu        sync.RWMutex
	secret    string
	store     persistenceStore
	usersByID map[string]accountRecord
	byName    map[string]string
	sessions  map[string]string
}

type accountRecord struct {
	Account      domain.UserAccount
	PasswordHash string
}

type persistenceStore interface {
	Load(ctx context.Context) ([]accountRecord, map[string]string, error)
	SaveAccount(ctx context.Context, record accountRecord) error
	DeleteAccount(ctx context.Context, userID string) error
	SaveSession(ctx context.Context, token, userID string) error
	DeleteSession(ctx context.Context, token string) error
	Close(ctx context.Context) error
}

// NewManager creates a new auth manager.
func NewManager(secret string) *Manager {
	mgr, _ := NewManagerWithStore(secret, nil)
	return mgr
}

// NewManagerWithStore creates an auth manager and loads persisted state when available.
func NewManagerWithStore(secret string, store persistenceStore) (*Manager, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		secret = "rpbackend-dev-secret"
	}
	mgr := &Manager{
		secret:    secret,
		store:     store,
		usersByID: make(map[string]accountRecord),
		byName:    make(map[string]string),
		sessions:  make(map[string]string),
	}
	if store == nil {
		return mgr, nil
	}
	accounts, sessions, err := store.Load(context.Background())
	if err != nil {
		return nil, err
	}
	for _, record := range accounts {
		mgr.usersByID[record.Account.ID] = record
		mgr.byName[normalizeUsername(record.Account.Username)] = record.Account.ID
	}
	for token, userID := range sessions {
		mgr.sessions[strings.TrimSpace(token)] = strings.TrimSpace(userID)
	}
	return mgr, nil
}

// Register creates a new user account and returns a session token.
func (m *Manager) Register(username, password, displayName string, role domain.UserRole) (domain.UserAccount, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	username = normalizeUsername(username)
	if username == "" {
		return domain.UserAccount{}, "", errors.New("username is required")
	}
	if strings.TrimSpace(password) == "" {
		return domain.UserAccount{}, "", errors.New("password is required")
	}
	if role == "" {
		role = domain.UserRoleUser
	}
	if _, exists := m.byName[username]; exists {
		return domain.UserAccount{}, "", fmt.Errorf("username %q already exists", username)
	}

	now := time.Now().UTC()
	account := domain.UserAccount{
		ID:          util.NewID("user"),
		Username:    username,
		DisplayName: strings.TrimSpace(displayName),
		Role:        role,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if account.DisplayName == "" {
		account.DisplayName = username
	}

	record := accountRecord{
		Account:      account,
		PasswordHash: m.hashPassword(password),
	}
	m.usersByID[account.ID] = record
	m.byName[username] = account.ID
	if m.store != nil {
		if err := m.store.SaveAccount(context.Background(), record); err != nil {
			delete(m.usersByID, account.ID)
			delete(m.byName, username)
			return domain.UserAccount{}, "", err
		}
	}

	token, err := m.createSession(account.ID)
	if err != nil {
		delete(m.usersByID, account.ID)
		delete(m.byName, username)
		if m.store != nil {
			_ = m.store.DeleteAccount(context.Background(), account.ID)
		}
		return domain.UserAccount{}, "", err
	}
	return account, token, nil
}

// Login validates the credentials and returns a fresh session token.
func (m *Manager) Login(username, password string) (domain.UserAccount, string, error) {
	m.mu.RLock()
	userID, exists := m.byName[normalizeUsername(username)]
	if !exists {
		m.mu.RUnlock()
		return domain.UserAccount{}, "", errors.New("invalid username or password")
	}
	record := m.usersByID[userID]
	m.mu.RUnlock()

	if record.PasswordHash != m.hashPassword(password) {
		return domain.UserAccount{}, "", errors.New("invalid username or password")
	}

	token, err := m.newSession(record.Account.ID)
	if err != nil {
		return domain.UserAccount{}, "", err
	}
	return record.Account, token, nil
}

// Authenticate resolves a session token to an account.
func (m *Manager) Authenticate(token string) (domain.UserAccount, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	userID, exists := m.sessions[strings.TrimSpace(token)]
	if !exists {
		return domain.UserAccount{}, errors.New("invalid or expired token")
	}
	record, exists := m.usersByID[userID]
	if !exists {
		return domain.UserAccount{}, errors.New("invalid or expired token")
	}
	return record.Account, nil
}

// FindByUsername returns an account by username if it exists.
func (m *Manager) FindByUsername(username string) (domain.UserAccount, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	userID, exists := m.byName[normalizeUsername(username)]
	if !exists {
		return domain.UserAccount{}, false
	}
	record, exists := m.usersByID[userID]
	if !exists {
		return domain.UserAccount{}, false
	}
	return record.Account, true
}

// ListAccounts returns all known accounts. Intended for admin/debug views.
func (m *Manager) ListAccounts() []domain.UserAccount {
	m.mu.RLock()
	defer m.mu.RUnlock()

	accounts := make([]domain.UserAccount, 0, len(m.usersByID))
	for _, record := range m.usersByID {
		accounts = append(accounts, record.Account)
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		if accounts[i].Role == accounts[j].Role {
			return accounts[i].Username < accounts[j].Username
		}
		return accounts[i].Role < accounts[j].Role
	})
	return accounts
}

// FindByID returns an account by id if it exists.
func (m *Manager) FindByID(userID string) (domain.UserAccount, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	record, exists := m.usersByID[strings.TrimSpace(userID)]
	if !exists {
		return domain.UserAccount{}, false
	}
	return record.Account, true
}

// UpdateDisplayName updates the user's display name.
func (m *Manager) UpdateDisplayName(userID, displayName string) (domain.UserAccount, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return domain.UserAccount{}, errors.New("display name is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	userID = strings.TrimSpace(userID)
	record, exists := m.usersByID[userID]
	if !exists {
		return domain.UserAccount{}, errors.New("account not found")
	}
	updated := record
	updated.Account.DisplayName = displayName
	updated.Account.UpdatedAt = time.Now().UTC()
	m.usersByID[userID] = updated
	if m.store != nil {
		if err := m.store.SaveAccount(context.Background(), updated); err != nil {
			m.usersByID[userID] = record
			return domain.UserAccount{}, err
		}
	}
	return updated.Account, nil
}

// ChangePassword updates the user's password after verifying the current password.
func (m *Manager) ChangePassword(userID, currentPassword, newPassword string) (domain.UserAccount, error) {
	if strings.TrimSpace(newPassword) == "" {
		return domain.UserAccount{}, errors.New("new password is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	userID = strings.TrimSpace(userID)
	record, exists := m.usersByID[userID]
	if !exists {
		return domain.UserAccount{}, errors.New("account not found")
	}
	if record.PasswordHash != m.hashPassword(currentPassword) {
		return domain.UserAccount{}, errors.New("current password is incorrect")
	}
	updated := record
	updated.PasswordHash = m.hashPassword(newPassword)
	updated.Account.UpdatedAt = time.Now().UTC()
	m.usersByID[userID] = updated
	if m.store != nil {
		if err := m.store.SaveAccount(context.Background(), updated); err != nil {
			m.usersByID[userID] = record
			return domain.UserAccount{}, err
		}
	}
	for token, ownerID := range m.sessions {
		if ownerID == userID {
			delete(m.sessions, token)
			if m.store != nil {
				_ = m.store.DeleteSession(context.Background(), token)
			}
		}
	}
	return updated.Account, nil
}

// ResetPassword updates the user's password without requiring the current password.
func (m *Manager) ResetPassword(userID, newPassword string) (domain.UserAccount, error) {
	if strings.TrimSpace(newPassword) == "" {
		return domain.UserAccount{}, errors.New("new password is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	userID = strings.TrimSpace(userID)
	record, exists := m.usersByID[userID]
	if !exists {
		return domain.UserAccount{}, errors.New("account not found")
	}
	updated := record
	updated.PasswordHash = m.hashPassword(newPassword)
	updated.Account.UpdatedAt = time.Now().UTC()
	m.usersByID[userID] = updated
	if m.store != nil {
		if err := m.store.SaveAccount(context.Background(), updated); err != nil {
			m.usersByID[userID] = record
			return domain.UserAccount{}, err
		}
	}
	for token, ownerID := range m.sessions {
		if ownerID == userID {
			delete(m.sessions, token)
			if m.store != nil {
				_ = m.store.DeleteSession(context.Background(), token)
			}
		}
	}
	return updated.Account, nil
}

// UpdateRole changes the role of an account.
func (m *Manager) UpdateRole(userID string, role domain.UserRole) (domain.UserAccount, error) {
	if role != domain.UserRoleUser && role != domain.UserRoleAdmin {
		return domain.UserAccount{}, fmt.Errorf("invalid role %q: must be user or admin", role)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	userID = strings.TrimSpace(userID)
	record, exists := m.usersByID[userID]
	if !exists {
		return domain.UserAccount{}, errors.New("account not found")
	}
	updated := record
	updated.Account.Role = role
	updated.Account.UpdatedAt = time.Now().UTC()
	m.usersByID[userID] = updated
	if m.store != nil {
		if err := m.store.SaveAccount(context.Background(), updated); err != nil {
			m.usersByID[userID] = record
			return domain.UserAccount{}, err
		}
	}
	return updated.Account, nil
}

// DeleteAccountWithPassword removes the account after verifying the password.
func (m *Manager) DeleteAccountWithPassword(userID, password string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return errors.New("account id is required")
	}

	m.mu.RLock()
	record, exists := m.usersByID[userID]
	m.mu.RUnlock()
	if !exists {
		return errors.New("account not found")
	}
	if record.PasswordHash != m.hashPassword(password) {
		return errors.New("password is incorrect")
	}
	return m.DeleteAccount(userID)
}

// DeleteAccount removes the account and all of its sessions.
func (m *Manager) DeleteAccount(userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return errors.New("account id is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	record, exists := m.usersByID[userID]
	if !exists {
		return errors.New("account not found")
	}
	if m.store != nil {
		if err := m.store.DeleteAccount(context.Background(), userID); err != nil {
			return err
		}
	}
	delete(m.usersByID, userID)
	delete(m.byName, normalizeUsername(record.Account.Username))
	for token, ownerID := range m.sessions {
		if ownerID == userID {
			delete(m.sessions, token)
		}
	}
	return nil
}

// Revoke invalidates a session token.
func (m *Manager) Revoke(token string) error {
	token = strings.TrimSpace(token)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.store != nil {
		if err := m.store.DeleteSession(context.Background(), token); err != nil {
			return err
		}
	}
	delete(m.sessions, token)
	return nil
}

// Close closes any attached persistence store.
func (m *Manager) Close(ctx context.Context) error {
	if m == nil || m.store == nil {
		return nil
	}
	return m.store.Close(ctx)
}

func (m *Manager) hashPassword(password string) string {
	sum := sha256.Sum256([]byte(m.secret + ":" + password))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) newSession(userID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.createSession(userID)
}

func (m *Manager) createSession(userID string) (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	m.sessions[token] = userID
	if m.store != nil {
		if err := m.store.SaveSession(context.Background(), token, userID); err != nil {
			delete(m.sessions, token)
			return "", err
		}
	}
	return token, nil
}

func randomToken(length int) (string, error) {
	if length <= 0 {
		length = 32
	}
	buffer := make([]byte, length)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}
