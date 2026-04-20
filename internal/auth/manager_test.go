package auth

import (
	"testing"

	"rpbackend/internal/domain"
)

func TestRegister_CreatesAccountAndReturnsToken(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, token, err := mgr.Register("alice", "password123", "Alice", domain.UserRoleUser)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if user.Username != "alice" {
		t.Fatalf("expected username 'alice', got %q", user.Username)
	}
	if user.DisplayName != "Alice" {
		t.Fatalf("expected display name 'Alice', got %q", user.DisplayName)
	}
	if user.Role != domain.UserRoleUser {
		t.Fatalf("expected role %q, got %q", domain.UserRoleUser, user.Role)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
}

func TestRegister_RejectsDuplicateUsername(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	if _, _, err := mgr.Register("bob", "pw", "Bob", domain.UserRoleUser); err != nil {
		t.Fatalf("first register: %v", err)
	}
	_, _, err := mgr.Register("bob", "pw2", "Bob2", domain.UserRoleUser)
	if err == nil {
		t.Fatal("expected error on duplicate username")
	}
}

func TestRegister_RejectsEmptyUsername(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	_, _, err := mgr.Register("", "pw", "Name", domain.UserRoleUser)
	if err == nil {
		t.Fatal("expected error on empty username")
	}
}

func TestRegister_RejectsEmptyPassword(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	_, _, err := mgr.Register("carol", "", "Carol", domain.UserRoleUser)
	if err == nil {
		t.Fatal("expected error on empty password")
	}
}

func TestLogin_SucceedsWithCorrectCredentials(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	if _, _, err := mgr.Register("dave", "correct", "Dave", domain.UserRoleUser); err != nil {
		t.Fatalf("register: %v", err)
	}
	user, token, err := mgr.Login("dave", "correct")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if user.Username != "dave" {
		t.Fatalf("expected username 'dave', got %q", user.Username)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
}

func TestLogin_RejectsWrongPassword(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	if _, _, err := mgr.Register("eve", "right", "Eve", domain.UserRoleUser); err != nil {
		t.Fatalf("register: %v", err)
	}
	_, _, err := mgr.Login("eve", "wrong")
	if err == nil {
		t.Fatal("expected error on wrong password")
	}
}

func TestLogin_RejectsUnknownUser(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	_, _, err := mgr.Login("nobody", "pw")
	if err == nil {
		t.Fatal("expected error on unknown user")
	}
}

func TestAuthenticate_ValidatesActiveToken(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	registered, token, _ := mgr.Register("frank", "pw", "Frank", domain.UserRoleUser)
	user, err := mgr.Authenticate(token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if user.ID != registered.ID {
		t.Fatalf("expected user id %q, got %q", registered.ID, user.ID)
	}
}

func TestAuthenticate_RejectsInvalidToken(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	_, err := mgr.Authenticate("not-a-real-token")
	if err == nil {
		t.Fatal("expected error on invalid token")
	}
}

func TestRevoke_InvalidatesToken(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	_, token, _ := mgr.Register("grace", "pw", "Grace", domain.UserRoleUser)
	if err := mgr.Revoke(token); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := mgr.Authenticate(token); err == nil {
		t.Fatal("expected token to be invalidated after revoke")
	}
}

func TestChangePassword_RevokesOldSessions(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, oldToken, _ := mgr.Register("henry", "old", "Henry", domain.UserRoleUser)
	if _, err := mgr.ChangePassword(user.ID, "old", "new"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	if _, err := mgr.Authenticate(oldToken); err == nil {
		t.Fatal("old token should be invalid after password change")
	}
	_, newToken, err := mgr.Login("henry", "new")
	if err != nil {
		t.Fatalf("login with new password: %v", err)
	}
	if _, err := mgr.Authenticate(newToken); err != nil {
		t.Fatalf("new token should be valid: %v", err)
	}
}

func TestChangePassword_RejectsWrongCurrentPassword(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, _, _ := mgr.Register("iris", "correct", "Iris", domain.UserRoleUser)
	_, err := mgr.ChangePassword(user.ID, "wrong", "new")
	if err == nil {
		t.Fatal("expected error with wrong current password")
	}
}

func TestDeleteAccount_RemovesAccountAndSessions(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, token, _ := mgr.Register("jack", "pw", "Jack", domain.UserRoleUser)
	if err := mgr.DeleteAccount(user.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := mgr.Authenticate(token); err == nil {
		t.Fatal("token should be invalid after account deletion")
	}
	if _, ok := mgr.FindByUsername("jack"); ok {
		t.Fatal("account should not exist after deletion")
	}
}

func TestDeleteAccountWithPassword_RequiresCorrectPassword(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, _, _ := mgr.Register("kate", "secret", "Kate", domain.UserRoleUser)
	if err := mgr.DeleteAccountWithPassword(user.ID, "wrong"); err == nil {
		t.Fatal("expected error with wrong password")
	}
	if err := mgr.DeleteAccountWithPassword(user.ID, "secret"); err != nil {
		t.Fatalf("expected success with correct password: %v", err)
	}
}

func TestUpdateDisplayName_UpdatesAndPersists(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, _, _ := mgr.Register("leo", "pw", "Leo", domain.UserRoleUser)
	updated, err := mgr.UpdateDisplayName(user.ID, "Leonardo")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.DisplayName != "Leonardo" {
		t.Fatalf("expected 'Leonardo', got %q", updated.DisplayName)
	}
	if updated.UpdatedAt.Before(user.UpdatedAt) {
		t.Fatal("expected UpdatedAt to be >= original")
	}
}

func TestUpdateDisplayName_RejectsEmpty(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, _, _ := mgr.Register("mia", "pw", "Mia", domain.UserRoleUser)
	if _, err := mgr.UpdateDisplayName(user.ID, ""); err == nil {
		t.Fatal("expected error on empty display name")
	}
}

func TestUpdateRole_ChangesRole(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, _, _ := mgr.Register("nina", "pw", "Nina", domain.UserRoleUser)
	updated, err := mgr.UpdateRole(user.ID, domain.UserRoleAdmin)
	if err != nil {
		t.Fatalf("update role: %v", err)
	}
	if updated.Role != domain.UserRoleAdmin {
		t.Fatalf("expected admin role, got %q", updated.Role)
	}
}

func TestUpdateRole_RejectsInvalidRole(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, _, _ := mgr.Register("otto", "pw", "Otto", domain.UserRoleUser)
	if _, err := mgr.UpdateRole(user.ID, "superuser"); err == nil {
		t.Fatal("expected error on invalid role")
	}
}

func TestListAccounts_ReturnsAllRegisteredAccounts(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	mgr.Register("p1", "pw", "P1", domain.UserRoleUser)
	mgr.Register("p2", "pw", "P2", domain.UserRoleUser)
	mgr.Register("p3", "pw", "P3", domain.UserRoleAdmin)

	accounts := mgr.ListAccounts()
	if len(accounts) != 3 {
		t.Fatalf("expected 3 accounts, got %d", len(accounts))
	}
}

func TestRegister_DefaultsDisplayNameToUsername(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	user, _, _ := mgr.Register("quinn", "pw", "", domain.UserRoleUser)
	if user.DisplayName != "quinn" {
		t.Fatalf("expected display name to default to username, got %q", user.DisplayName)
	}
}

func TestUsernameNormalization_CaseInsensitive(t *testing.T) {
	t.Parallel()

	mgr := NewManager("test-secret")
	if _, _, err := mgr.Register("Ray", "pw", "Ray", domain.UserRoleUser); err != nil {
		t.Fatalf("register: %v", err)
	}
	_, _, err := mgr.Register("ray", "pw2", "Ray2", domain.UserRoleUser)
	if err == nil {
		t.Fatal("expected error: usernames are case-insensitive, 'Ray' and 'ray' should collide")
	}
}
