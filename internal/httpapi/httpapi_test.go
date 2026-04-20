package httpapi

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rpbackend/internal/auth"
	"rpbackend/internal/config"
	"rpbackend/internal/domain"
	"rpbackend/internal/llm"
	"rpbackend/internal/service"
	"rpbackend/internal/store/memory"
)

func TestHandleUserRoomSubroutes_AllowsOwnerAndRejectsOthers(t *testing.T) {
	t.Parallel()

	server, ownerToken, otherToken, roomID := newTestServerWithRoom(t)

	t.Run("owner can access own room", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/api/user/rooms/"+roomID, nil)
		req.Header.Set("X-Session-Token", ownerToken)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
	})

	t.Run("other user is forbidden", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/api/user/rooms/"+roomID, nil)
		req.Header.Set("X-Session-Token", otherToken)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected status %d, got %d: %s", http.StatusForbidden, rec.Code, rec.Body.String())
		}
	})
}

func TestHandleRoomStream_RejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	server, _, _, roomID := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+roomID+"/stream", strings.NewReader("{"))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "error") {
		t.Fatalf("expected error response, got %s", rec.Body.String())
	}
}

func TestHandleAdminRoomImport_RollsBackOnSubresourceError(t *testing.T) {
	t.Parallel()

	server, _, _, _ := newTestServerWithRoom(t)
	before := countRooms(t, server)

	payload := `{"room":{"name":"Imported Room","characters":[{"name":""}]}}`
	req := httptest.NewRequest(http.MethodPost, "/api/admin/rooms/import", strings.NewReader(payload))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	after := countRooms(t, server)
	if after != before {
		t.Fatalf("expected room count to remain %d, got %d", before, after)
	}
}

func TestHandleRoomClone_RejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	server, _, _, roomID := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+roomID+"/clone", strings.NewReader("{bad"))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
}

func TestHandleRoomSwarm_RejectsNegativeTurns(t *testing.T) {
	t.Parallel()

	server, _, _, roomID := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+roomID+"/swarm?turns=-1", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "non-negative") {
		t.Fatalf("expected non-negative error, got: %s", rec.Body.String())
	}
}

func TestHandleRoomSwarm_NoLLMCharactersReturnsBadRequest(t *testing.T) {
	t.Parallel()

	cfg := config.Config{LLMModel: "mock-rp-model", MaxRoomCharacters: 12}
	repo := memory.NewRepository()
	provider := llm.NewMockProvider(cfg.LLMModel)
	svc := service.New(cfg, repo, provider)
	server := New(cfg, auth.NewManager("test-secret"), svc)
	t.Cleanup(server.Close)

	room, err := svc.CreateRoom(context.Background(), domain.Room{Name: "NPC Room"})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	if _, err := svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Bob", Role: domain.RoleNPC, IsLLM: false}); err != nil {
		t.Fatalf("add character: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+room.ID+"/swarm", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "no llm characters found in room") {
		t.Fatalf("expected no-llm validation error, got: %s", rec.Body.String())
	}
}

func TestHandleRoomMessages_RejectsInvalidQueryIntegers(t *testing.T) {
	t.Parallel()

	server, _, _, roomID := newTestServerWithRoom(t)

	t.Run("limit", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/api/rooms/"+roomID+"/messages?limit=zero", nil)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "limit") {
			t.Fatalf("expected limit error, got: %s", rec.Body.String())
		}
	})

	t.Run("offset", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/api/rooms/"+roomID+"/messages?offset=-1", nil)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "offset") {
			t.Fatalf("expected offset error, got: %s", rec.Body.String())
		}
	})
}

func TestHandleRoomRAG_RejectsInvalidLimit(t *testing.T) {
	t.Parallel()

	server, _, _, roomID := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodGet, "/api/rooms/"+roomID+"/rag?limit=0", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "limit") {
		t.Fatalf("expected limit error, got: %s", rec.Body.String())
	}
}

func TestHandleRoomCharacterItem_NotFoundHasMeaningfulError(t *testing.T) {
	t.Parallel()

	server, _, _, roomID := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodGet, "/api/rooms/"+roomID+"/characters/nonexistent-char", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "character not found") {
		t.Fatalf("expected 'character not found' in body, got: %s", rec.Body.String())
	}
}

func TestHandleRoomCharacterItem_UpdateValidationErrorReturnsBadRequest(t *testing.T) {
	t.Parallel()

	server, _, _, roomID := newTestServerWithRoom(t)

	createReq := httptest.NewRequest(http.MethodPost, "/api/rooms/"+roomID+"/characters", strings.NewReader(`{"name":"Alice","role":"npc"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create: expected %d, got %d: %s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}

	var room domain.Room
	if err := json.Unmarshal(createRec.Body.Bytes(), &room); err != nil {
		t.Fatalf("unmarshal room: %v", err)
	}
	if len(room.Characters) != 1 {
		t.Fatalf("expected 1 character, got %d", len(room.Characters))
	}

	updateReq := httptest.NewRequest(http.MethodPatch, "/api/rooms/"+roomID+"/characters/"+room.Characters[0].ID, strings.NewReader(`{"name":"   "}`))
	updateReq.Header.Set("Content-Type", "application/json")
	updateRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(updateRec, updateReq)

	if updateRec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, updateRec.Code, updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), "character name is required") {
		t.Fatalf("expected validation error response, got: %s", updateRec.Body.String())
	}
}

func TestHandleFrontend_ServesDistIndexForSPARoutes(t *testing.T) {
	t.Parallel()

	distDir := t.TempDir()
	indexPath := filepath.Join(distDir, "index.html")
	if err := os.WriteFile(indexPath, []byte("<html><body>dist shell</body></html>"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}

	server := New(config.Config{FrontendDistDir: distDir}, auth.NewManager("test-secret"), service.New(config.Config{LLMModel: "mock-rp-model", MaxRoomCharacters: 12}, memory.NewRepository(), llm.NewMockProvider("mock-rp-model")))

	for _, path := range []string{"/", "/user", "/admin", "/room", "/room/room-123"} {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()

			server.Handler().ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "dist shell") {
				t.Fatalf("expected dist index response for %s, got: %s", path, rec.Body.String())
			}
		})
	}
}

func TestHandleFrontend_ServesStaticAssetFromDist(t *testing.T) {
	t.Parallel()

	distDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<html><body>dist shell</body></html>"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "app.js"), []byte("console.log('ok')"), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	server := New(config.Config{FrontendDistDir: distDir}, auth.NewManager("test-secret"), service.New(config.Config{LLMModel: "mock-rp-model", MaxRoomCharacters: 12}, memory.NewRepository(), llm.NewMockProvider("mock-rp-model")))

	req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "console.log('ok')") {
		t.Fatalf("expected static asset body, got: %s", rec.Body.String())
	}
}

func TestHandleFrontend_UnknownApiRoutesReturnJSON404(t *testing.T) {
	t.Parallel()

	server, _, _, _ := newTestServerWithRoom(t)

	for _, path := range []string{"/api/unknown", "/v1/unknown"} {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()

			server.Handler().ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"error":"not found"`) {
				t.Fatalf("expected JSON not found response, got: %s", rec.Body.String())
			}
		})
	}
}

func TestHandleRoomMessages_DeleteMissingRoomReturnsNotFound(t *testing.T) {
	t.Parallel()

	server, _, _, _ := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/rooms/missing-room/messages", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not found") {
		t.Fatalf("expected not found response, got: %s", rec.Body.String())
	}
}

func TestHandleRoomMessageItem_OtherUserEditReturns403HTTP(t *testing.T) {
	t.Parallel()

	server, ownerToken, otherToken, roomID := newTestServerWithRoom(t)

	createReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/messages", strings.NewReader(`{"content":"owner msg","role":"user"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-Session-Token", ownerToken)
	createRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create: expected %d, got %d: %s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}
	var created domain.Message
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	editReq := httptest.NewRequest(http.MethodPatch, "/api/user/rooms/"+roomID+"/messages/"+created.ID, strings.NewReader(`{"content":"hijacked"}`))
	editReq.Header.Set("Content-Type", "application/json")
	editReq.Header.Set("X-Session-Token", otherToken)
	editRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(editRec, editReq)

	if editRec.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d: %s", http.StatusForbidden, editRec.Code, editRec.Body.String())
	}
	if !strings.Contains(strings.ToLower(editRec.Body.String()), "forbidden") {
		t.Fatalf("expected forbidden response, got: %s", editRec.Body.String())
	}
}

func TestHandleRoomStatus_MissingRoomReturnsNotFound(t *testing.T) {
	t.Parallel()

	server, _, _, _ := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodPatch, "/api/rooms/missing-room/status", strings.NewReader(`{"status":"paused"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not found") {
		t.Fatalf("expected not found response, got: %s", rec.Body.String())
	}
}

func newTestServerWithRoom(t *testing.T) (*Server, string, string, string) {
	t.Helper()

	cfg := config.Config{
		LLMModel:          "mock-rp-model",
		MaxRoomCharacters: 12,
	}
	repo := memory.NewRepository()
	provider := llm.NewMockProvider(cfg.LLMModel)
	svc := service.New(cfg, repo, provider)
	authManager := auth.NewManager("test-secret")
	server := New(cfg, authManager, svc)
	t.Cleanup(server.Close)

	owner, ownerToken, err := authManager.Register("owner", "password123", "Owner", domain.UserRoleUser)
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	_, otherToken, err := authManager.Register("other", "password123", "Other", domain.UserRoleUser)
	if err != nil {
		t.Fatalf("register other: %v", err)
	}

	created, err := svc.CreateRoom(context.Background(), domain.Room{
		Name:      "Owner Room",
		CreatedBy: owner.ID,
	})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	if created.CreatedBy != owner.ID {
		t.Fatalf("expected room owner %q, got %q", owner.ID, created.CreatedBy)
	}
	return server, ownerToken, otherToken, created.ID
}

func countRooms(t *testing.T, server *Server) int {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var rooms []domain.Room
	if err := json.Unmarshal(rec.Body.Bytes(), &rooms); err != nil {
		t.Fatalf("unmarshal rooms: %v", err)
	}
	return len(rooms)
}

func whoAmIUserID(t *testing.T, server *Server, token string) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/auth/whoami", nil)
	req.Header.Set("X-Session-Token", token)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	var user domain.UserAccount
	if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil {
		t.Fatalf("unmarshal user: %v", err)
	}
	return user.ID
}

func TestHandleRoomClone_UserCloneCopiesMessagesDocsAndKeepsOwner(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)
	ownerID := whoAmIUserID(t, server, ownerToken)

	msgReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/messages", strings.NewReader(`{"content":"hello world","role":"user"}`))
	msgReq.Header.Set("Content-Type", "application/json")
	msgReq.Header.Set("X-Session-Token", ownerToken)
	msgRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(msgRec, msgReq)
	if msgRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, msgRec.Code, msgRec.Body.String())
	}

	docReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/rag", strings.NewReader(`{"title":"Lore","content":"Deep secret"}`))
	docReq.Header.Set("Content-Type", "application/json")
	docReq.Header.Set("X-Session-Token", ownerToken)
	docRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(docRec, docReq)
	if docRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, docRec.Code, docRec.Body.String())
	}

	cloneReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/clone", strings.NewReader(`{"name":"Owner Room Copy"}`))
	cloneReq.Header.Set("Content-Type", "application/json")
	cloneReq.Header.Set("X-Session-Token", ownerToken)
	cloneRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(cloneRec, cloneReq)
	if cloneRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, cloneRec.Code, cloneRec.Body.String())
	}

	var cloned domain.Room
	if err := json.Unmarshal(cloneRec.Body.Bytes(), &cloned); err != nil {
		t.Fatalf("unmarshal cloned room: %v", err)
	}
	if cloned.CreatedBy != ownerID {
		t.Fatalf("expected cloned owner %q, got %q", ownerID, cloned.CreatedBy)
	}

	msgsReq := httptest.NewRequest(http.MethodGet, "/api/user/rooms/"+cloned.ID+"/messages", nil)
	msgsReq.Header.Set("X-Session-Token", ownerToken)
	msgsRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(msgsRec, msgsReq)
	if msgsRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, msgsRec.Code, msgsRec.Body.String())
	}
	var messages []domain.Message
	if err := json.Unmarshal(msgsRec.Body.Bytes(), &messages); err != nil {
		t.Fatalf("unmarshal cloned messages: %v", err)
	}
	if len(messages) != 1 || messages[0].Content != "hello world" {
		t.Fatalf("expected one cloned message, got %#v", messages)
	}

	docsReq := httptest.NewRequest(http.MethodGet, "/api/user/rooms/"+cloned.ID+"/rag", nil)
	docsReq.Header.Set("X-Session-Token", ownerToken)
	docsRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(docsRec, docsReq)
	if docsRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, docsRec.Code, docsRec.Body.String())
	}
	var docs []domain.KnowledgeDocument
	if err := json.Unmarshal(docsRec.Body.Bytes(), &docs); err != nil {
		t.Fatalf("unmarshal cloned docs: %v", err)
	}
	if len(docs) != 1 || docs[0].Title != "Lore" {
		t.Fatalf("expected one cloned doc, got %#v", docs)
	}
}

func TestHandleRoomDetail_PutPreservesProtectedFields(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)
	ownerID := whoAmIUserID(t, server, ownerToken)

	charReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/characters", strings.NewReader(`{"name":"Guide","role":"npc"}`))
	charReq.Header.Set("Content-Type", "application/json")
	charReq.Header.Set("X-Session-Token", ownerToken)
	charRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(charRec, charReq)
	if charRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, charRec.Code, charRec.Body.String())
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/user/rooms/"+roomID, strings.NewReader(`{"name":"Changed","setting":"New Setting","summary":"New Summary","created_by":"attacker","status":"archived","characters":[]}`))
	updateReq.Header.Set("Content-Type", "application/json")
	updateReq.Header.Set("X-Session-Token", ownerToken)
	updateRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, updateRec.Code, updateRec.Body.String())
	}

	var updated domain.Room
	if err := json.Unmarshal(updateRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal updated room: %v", err)
	}
	if updated.CreatedBy != ownerID {
		t.Fatalf("expected owner %q, got %q", ownerID, updated.CreatedBy)
	}
	if updated.Status != string(domain.RoomStatusActive) {
		t.Fatalf("expected status %q, got %q", domain.RoomStatusActive, updated.Status)
	}
	if len(updated.Characters) != 1 {
		t.Fatalf("expected characters to be preserved, got %#v", updated.Characters)
	}
	if updated.Name != "Changed" {
		t.Fatalf("expected name to update, got %q", updated.Name)
	}
}

func TestAuthorizeAdmin_AllowsAdminSessionAndRejectsNonAdminWhenAdminExists(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		LLMModel:          "mock-rp-model",
		MaxRoomCharacters: 12,
	}
	repo := memory.NewRepository()
	provider := llm.NewMockProvider(cfg.LLMModel)
	svc := service.New(cfg, repo, provider)
	authManager := auth.NewManager("test-secret")
	server := New(cfg, authManager, svc)
	t.Cleanup(server.Close)

	_, userToken, err := authManager.Register("user", "password123", "User", domain.UserRoleUser)
	if err != nil {
		t.Fatalf("register user: %v", err)
	}
	_, adminToken, err := authManager.Register("admin", "password123", "Admin", domain.UserRoleAdmin)
	if err != nil {
		t.Fatalf("register admin: %v", err)
	}

	userReq := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	userReq.Header.Set("X-Session-Token", userToken)
	userRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(userRec, userReq)
	if userRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d: %s", http.StatusUnauthorized, userRec.Code, userRec.Body.String())
	}
	if strings.Contains(strings.ToLower(userRec.Body.String()), "cookie") {
		t.Fatalf("expected sanitized admin error, got: %s", userRec.Body.String())
	}
	if !strings.Contains(userRec.Body.String(), "admin privileges required") {
		t.Fatalf("expected generic admin error, got: %s", userRec.Body.String())
	}

	adminReq := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	adminReq.Header.Set("X-Session-Token", adminToken)
	adminRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, adminRec.Code, adminRec.Body.String())
	}
}

func TestHandleRoomStream_ServiceErrorCompletesWithSSEError(t *testing.T) {
	t.Parallel()

	server, _, _, _ := newTestServerWithRoom(t)
	req := httptest.NewRequest(http.MethodPost, "/api/rooms/missing-room/stream", strings.NewReader(`{"message":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"error":"room not found"`) {
		t.Fatalf("expected SSE error payload, got: %s", rec.Body.String())
	}
}

func TestHandleRoomEvents_StreamReceivesPublishedRoomChange(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := httptest.NewRequest(http.MethodGet, "/api/user/rooms/"+roomID+"/events", nil).WithContext(ctx)
	req.Header.Set("X-Session-Token", ownerToken)
	rec := httptest.NewRecorder()
	done := make(chan struct{})

	go func() {
		server.Handler().ServeHTTP(rec, req)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	server.roomEvents.publish(roomID, "room.changed", map[string]any{"action": "test"})
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("room events stream did not finish after cancellation")
	}

	body := rec.Body.String()
	if !strings.Contains(body, `"type":"room.changed"`) {
		t.Fatalf("expected room.changed event, got: %s", body)
	}
	if !strings.Contains(body, `"action":"test"`) {
		t.Fatalf("expected published action payload, got: %s", body)
	}
}

func TestHandleRoomEvents_WebSocketReceivesPublishedRoomChange(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	conn, reader, err := openRoomEventsWebSocket(ts.URL, roomID, ownerToken)
	if err != nil {
		t.Fatalf("open websocket: %v", err)
	}
	defer conn.Close()

	opcode, payload, err := readWebSocketFrame(reader)
	if err != nil {
		t.Fatalf("read connected frame: %v", err)
	}
	if opcode != 0x1 {
		t.Fatalf("expected text opcode 0x1, got 0x%x", opcode)
	}
	if !strings.Contains(string(payload), `"type":"connected"`) {
		t.Fatalf("expected connected payload, got: %s", string(payload))
	}

	server.roomEvents.publish(roomID, "room.changed", map[string]any{"action": "websocket-test"})

	opcode, payload, err = readWebSocketFrame(reader)
	if err != nil {
		t.Fatalf("read published event frame: %v", err)
	}
	if opcode != 0x1 {
		t.Fatalf("expected text opcode 0x1, got 0x%x", opcode)
	}
	if !strings.Contains(string(payload), `"type":"room.changed"`) {
		t.Fatalf("expected room.changed payload, got: %s", string(payload))
	}
	if !strings.Contains(string(payload), `"action":"websocket-test"`) {
		t.Fatalf("expected action payload, got: %s", string(payload))
	}
}

func TestHandleRoomEvents_WebSocketCloseHandshake(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	conn, reader, err := openRoomEventsWebSocket(ts.URL, roomID, ownerToken)
	if err != nil {
		t.Fatalf("open websocket: %v", err)
	}
	defer conn.Close()

	_, _, err = readWebSocketFrame(reader) // initial connected frame
	if err != nil {
		t.Fatalf("read connected frame: %v", err)
	}

	if err := writeMaskedClientWebSocketFrame(conn, 0x8, []byte{}); err != nil {
		t.Fatalf("write close frame: %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	opcode, _, err := readWebSocketFrame(reader)
	if err == nil {
		if opcode != 0x8 {
			t.Fatalf("expected close opcode 0x8, got 0x%x", opcode)
		}
		return
	}
	if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
		t.Fatalf("timed out waiting for close response")
	}
}

func openRoomEventsWebSocket(baseURL, roomID, token string) (net.Conn, *bufio.Reader, error) {
	host := strings.TrimPrefix(strings.TrimPrefix(baseURL, "http://"), "https://")
	conn, err := net.Dial("tcp", host)
	if err != nil {
		return nil, nil, err
	}
	path := fmt.Sprintf("/api/user/rooms/%s/events?token=%s", roomID, token)
	key := base64.StdEncoding.EncodeToString([]byte("rp-go-test-websocket-key"))
	request := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n\r\n"
	if _, err := conn.Write([]byte(request)); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	reader := bufio.NewReader(conn)
	status, err := reader.ReadString('\n')
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	if !strings.Contains(status, "101") {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("unexpected websocket status: %s", strings.TrimSpace(status))
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
		if line == "\r\n" {
			break
		}
	}
	return conn, reader, nil
}

func writeMaskedClientWebSocketFrame(conn net.Conn, opcode byte, payload []byte) error {
	if len(payload) > 125 {
		payload = payload[:125]
	}
	mask := []byte{0x11, 0x22, 0x33, 0x44}
	header := []byte{0x80 | (opcode & 0x0f), 0x80 | byte(len(payload))}
	maskedPayload := make([]byte, len(payload))
	for i := range payload {
		maskedPayload[i] = payload[i] ^ mask[i%4]
	}
	frame := append(header, mask...)
	frame = append(frame, maskedPayload...)
	_, err := conn.Write(frame)
	return err
}

func TestHandleRoomMessages_UserMessageEnforcesSessionIdentity(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)
	ownerID := whoAmIUserID(t, server, ownerToken)

	req := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/messages", strings.NewReader(`{"content":"test message","role":"user"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Session-Token", ownerToken)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
	}

	var msg domain.Message
	if err := json.Unmarshal(rec.Body.Bytes(), &msg); err != nil {
		t.Fatalf("unmarshal message: %v", err)
	}
	if msg.AuthorID != ownerID {
		t.Fatalf("expected author_id %q, got %q", ownerID, msg.AuthorID)
	}
	if msg.Role != domain.RoleUser {
		t.Fatalf("expected role %q, got %q", domain.RoleUser, msg.Role)
	}
}

func TestHandleRoomMessages_RejectsNonUserRole(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)

	req := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/messages", strings.NewReader(`{"content":"spoofed","role":"assistant"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Session-Token", ownerToken)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "role") {
		t.Fatalf("expected role error, got: %s", rec.Body.String())
	}
}

func TestHandleRoomMessageItem_UserCanEditAndDeleteOwnMessage(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)

	createReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/messages", strings.NewReader(`{"content":"first","role":"user"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-Session-Token", ownerToken)
	createRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}
	var created domain.Message
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created message: %v", err)
	}

	editReq := httptest.NewRequest(http.MethodPatch, "/api/user/rooms/"+roomID+"/messages/"+created.ID, strings.NewReader(`{"content":"edited"}`))
	editReq.Header.Set("Content-Type", "application/json")
	editReq.Header.Set("X-Session-Token", ownerToken)
	editRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(editRec, editReq)
	if editRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, editRec.Code, editRec.Body.String())
	}
	var edited domain.Message
	if err := json.Unmarshal(editRec.Body.Bytes(), &edited); err != nil {
		t.Fatalf("unmarshal edited message: %v", err)
	}
	if edited.Content != "edited" {
		t.Fatalf("expected edited content, got %q", edited.Content)
	}
	if edited.EditedAt == nil {
		t.Fatal("expected edited_at to be set")
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/user/rooms/"+roomID+"/messages/"+created.ID, nil)
	deleteReq.Header.Set("X-Session-Token", ownerToken)
	deleteRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, deleteRec.Code, deleteRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/user/rooms/"+roomID+"/messages?limit=20", nil)
	listReq.Header.Set("X-Session-Token", ownerToken)
	listRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, listRec.Code, listRec.Body.String())
	}
	var messages []domain.Message
	if err := json.Unmarshal(listRec.Body.Bytes(), &messages); err != nil {
		t.Fatalf("unmarshal messages: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("expected no messages after delete, got %d", len(messages))
	}
}

func TestHandleRoomMessageItem_RejectsEmptyContent(t *testing.T) {
	t.Parallel()

	server, ownerToken, _, roomID := newTestServerWithRoom(t)

	createReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+roomID+"/messages", strings.NewReader(`{"content":"first","role":"user"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-Session-Token", ownerToken)
	createRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}
	var created domain.Message
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created message: %v", err)
	}

	editReq := httptest.NewRequest(http.MethodPatch, "/api/user/rooms/"+roomID+"/messages/"+created.ID, strings.NewReader(`{"content":"   "}`))
	editReq.Header.Set("Content-Type", "application/json")
	editReq.Header.Set("X-Session-Token", ownerToken)
	editRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(editRec, editReq)
	if editRec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, editRec.Code, editRec.Body.String())
	}
	if !strings.Contains(editRec.Body.String(), "content") {
		t.Fatalf("expected content validation error, got: %s", editRec.Body.String())
	}
}

func TestAddCharacter_EnforcesMaxCharactersLimit(t *testing.T) {
	t.Parallel()

	cfg := config.Config{MaxRoomCharacters: 2, LLMModel: "test-model"}
	repo := memory.NewRepository()
	authMgr := auth.NewManager("test-secret")
	svc := service.New(cfg, repo, llm.NewMockProvider(cfg.LLMModel))
	server := New(cfg, authMgr, svc)

	room, err := svc.CreateRoom(context.Background(), domain.Room{Name: "Test Room", MaxCharacters: 2})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	room, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Char1"})
	room, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Char2"})

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+room.ID+"/characters", strings.NewReader(`{"name":"Char3"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "cannot exceed limit") {
		t.Fatalf("expected limit error, got: %s", rec.Body.String())
	}
}

func TestUpdateRoomEditable_RejectsMaxCharactersBelowCurrent(t *testing.T) {
	t.Parallel()

	cfg := config.Config{MaxRoomCharacters: 12, LLMModel: "test-model"}
	repo := memory.NewRepository()
	authMgr := auth.NewManager("test-secret")
	svc := service.New(cfg, repo, llm.NewMockProvider(cfg.LLMModel))
	server := New(cfg, authMgr, svc)

	room, err := svc.CreateRoom(context.Background(), domain.Room{Name: "Test Room", MaxCharacters: 5})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	room, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Char1"})
	room, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Char2"})
	room, _ = svc.AddCharacter(context.Background(), room.ID, domain.Character{Name: "Char3"})

	req := httptest.NewRequest(http.MethodPut, "/api/rooms/"+room.ID, strings.NewReader(`{"name":"Updated","max_characters":2}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "already has 3 characters") {
		t.Fatalf("expected character count error, got: %s", rec.Body.String())
	}
}

func TestDeleteRoom_CascadeDeletesMessagesAndDocuments(t *testing.T) {
	t.Parallel()

	cfg := config.Config{MaxRoomCharacters: 12, LLMModel: "test-model"}
	repo := memory.NewRepository()
	authMgr := auth.NewManager("test-secret")
	svc := service.New(cfg, repo, llm.NewMockProvider(cfg.LLMModel))
	server := New(cfg, authMgr, svc)

	room, err := svc.CreateRoom(context.Background(), domain.Room{Name: "Test Room"})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	_, _ = svc.SendMessage(context.Background(), domain.Message{RoomID: room.ID, Content: "Test message", Role: domain.RoleUser})
	_, _ = svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Doc", Content: "Content"})

	req := httptest.NewRequest(http.MethodDelete, "/api/rooms/"+room.ID, nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	msgs, _ := svc.ListMessages(context.Background(), room.ID, 0, 100)
	if len(msgs) != 0 {
		t.Fatalf("expected 0 messages after room delete, got %d", len(msgs))
	}

	docs, _ := svc.ListKnowledge(context.Background(), room.ID)
	if len(docs) != 0 {
		t.Fatalf("expected 0 documents after room delete, got %d", len(docs))
	}
}

func TestListDocuments_ReturnsAllDocumentsWhenNoQuery(t *testing.T) {
	t.Parallel()

	cfg := config.Config{MaxRoomCharacters: 12, LLMModel: "test-model"}
	repo := memory.NewRepository()
	authMgr := auth.NewManager("test-secret")
	svc := service.New(cfg, repo, llm.NewMockProvider(cfg.LLMModel))
	server := New(cfg, authMgr, svc)

	room, err := svc.CreateRoom(context.Background(), domain.Room{Name: "Test Room"})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	_, _ = svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Doc1", Content: "Content1"})
	_, _ = svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Doc2", Content: "Content2"})
	_, _ = svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Doc3", Content: "Content3"})

	req := httptest.NewRequest(http.MethodGet, "/api/rooms/"+room.ID+"/rag", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var docs []domain.KnowledgeDocument
	if err := json.Unmarshal(rec.Body.Bytes(), &docs); err != nil {
		t.Fatalf("unmarshal docs: %v", err)
	}
	if len(docs) != 3 {
		t.Fatalf("expected 3 documents, got %d", len(docs))
	}
}

func TestUpsertDocument_PreservesCreatedAtOnUpdate(t *testing.T) {
	t.Parallel()

	cfg := config.Config{MaxRoomCharacters: 12, LLMModel: "test-model"}
	repo := memory.NewRepository()
	svc := service.New(cfg, repo, llm.NewMockProvider(cfg.LLMModel))

	room, err := svc.CreateRoom(context.Background(), domain.Room{Name: "Test Room"})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	doc1, err := svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{RoomID: room.ID, Title: "Doc", Content: "Original"})
	if err != nil {
		t.Fatalf("create doc: %v", err)
	}

	time.Sleep(10 * time.Millisecond)

	doc2, err := svc.UpsertKnowledge(context.Background(), domain.KnowledgeDocument{ID: doc1.ID, RoomID: room.ID, Title: "Doc", Content: "Updated"})
	if err != nil {
		t.Fatalf("update doc: %v", err)
	}

	if !doc1.CreatedAt.Equal(doc2.CreatedAt) {
		t.Fatalf("expected CreatedAt to be preserved: %v != %v", doc1.CreatedAt, doc2.CreatedAt)
	}
	if !doc2.UpdatedAt.After(doc1.UpdatedAt) {
		t.Fatalf("expected UpdatedAt to be newer: %v not after %v", doc2.UpdatedAt, doc1.UpdatedAt)
	}
}

func TestHandleRoomMessageItem_OtherUserEditReturns403(t *testing.T) {
	t.Parallel()

	cfg := config.Config{LLMModel: "mock-rp-model", MaxRoomCharacters: 12}
	repo := memory.NewRepository()
	provider := llm.NewMockProvider(cfg.LLMModel)
	svc := service.New(cfg, repo, provider)
	authMgr := auth.NewManager("test-secret")
	server := New(cfg, authMgr, svc)
	t.Cleanup(server.Close)

	owner, ownerToken, _ := authMgr.Register("msgowner", "pw123", "Owner", domain.UserRoleUser)
	other, otherToken, _ := authMgr.Register("msgother", "pw123", "Other", domain.UserRoleUser)
	_ = otherToken

	ownerRoom, _ := svc.CreateRoom(context.Background(), domain.Room{Name: "Owner Room", CreatedBy: owner.ID})
	otherRoom, _ := svc.CreateRoom(context.Background(), domain.Room{Name: "Other Room", CreatedBy: other.ID})
	_ = otherRoom

	createReq := httptest.NewRequest(http.MethodPost, "/api/user/rooms/"+ownerRoom.ID+"/messages", strings.NewReader(`{"content":"owner msg","role":"user"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-Session-Token", ownerToken)
	createRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create: expected %d, got %d: %s", http.StatusCreated, createRec.Code, createRec.Body.String())
	}
	var created domain.Message
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	otherRoom2, _ := svc.CreateRoom(context.Background(), domain.Room{Name: "Other's copy", CreatedBy: other.ID})
	_ = otherRoom2

	t.Run("service returns 403 on edit by non-author", func(t *testing.T) {
		t.Parallel()

		otherUserID := whoAmIUserID(t, server, otherToken)
		_, err := svc.EditMessage(context.Background(), ownerRoom.ID, created.ID, "hijacked", otherUserID)
		if err == nil {
			t.Fatal("expected error editing another user's message")
		}
		if !errors.Is(err, service.ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got: %v", err)
		}
	})

	t.Run("service returns 403 on delete by non-author", func(t *testing.T) {
		t.Parallel()

		otherUserID := whoAmIUserID(t, server, otherToken)
		err := svc.DeleteMessage(context.Background(), ownerRoom.ID, created.ID, otherUserID)
		if err == nil {
			t.Fatal("expected error deleting another user's message")
		}
		if !errors.Is(err, service.ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got: %v", err)
		}
	})
}
