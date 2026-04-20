package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"rpbackend/internal/domain"
	"rpbackend/internal/llm"
	"rpbackend/internal/service"
)

func (s *Server) requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return false
	}
	methodNotAllowed(w)
	return true
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request, status int, err error) bool {
	if s.authorizeAdmin(r) {
		return false
	}
	if err == nil || errors.Is(err, http.ErrNoCookie) {
		err = errors.New("admin privileges required")
	}
	writeError(w, status, err)
	return true
}

func (s *Server) requireSession(r *http.Request) (domain.UserAccount, error) {
	token := extractSessionToken(r)
	if token == "" {
		return domain.UserAccount{}, errors.New("missing session token")
	}
	if s.auth == nil {
		return domain.UserAccount{}, errors.New("authentication unavailable")
	}
	return s.auth.Authenticate(token)
}

func (s *Server) authorizeAdmin(r *http.Request) bool {
	if s.isSessionAdmin(r) {
		return true
	}
	if strings.TrimSpace(s.cfg.AdminAPIKey) == "" {
		return !s.hasAdminAccounts()
	}
	provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if provided == "" {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			provided = strings.TrimSpace(authHeader[7:])
		}
	}
	return provided != "" && provided == s.cfg.AdminAPIKey
}

func (s *Server) isSessionAdmin(r *http.Request) bool {
	user, err := s.requireSession(r)
	if err != nil {
		return false
	}
	return user.Role == domain.UserRoleAdmin
}

func (s *Server) hasAdminAccounts() bool {
	if s.auth == nil {
		return false
	}
	for _, account := range s.auth.ListAccounts() {
		if account.Role == domain.UserRoleAdmin {
			return true
		}
	}
	return false
}

func extractSessionToken(r *http.Request) string {
	token := strings.TrimSpace(r.Header.Get("X-Session-Token"))
	if token != "" {
		return token
	}
	token = strings.TrimSpace(r.URL.Query().Get("token"))
	if token != "" {
		return token
	}
	token = strings.TrimSpace(r.Header.Get("X-API-Token"))
	if token != "" {
		return token
	}
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}
	return ""
}

func writeServiceError(w http.ResponseWriter, err error, defaultStatus int) {
	if err == nil {
		return
	}
	writeError(w, serviceErrorStatus(err, defaultStatus), err)
}

func serviceErrorStatus(err error, defaultStatus int) int {
	switch {
	case errors.Is(err, service.ErrForbidden):
		return http.StatusForbidden
	case isNotFoundError(err):
		return http.StatusNotFound
	default:
		return defaultStatus
	}
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "not found")
}

func (s *Server) handleOpenAIModels(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	models, err := s.service.AvailableModels(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": models})
}

func (s *Server) handleOpenAIChat(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	if s.requireAdmin(w, r, http.StatusUnauthorized, errors.New("admin key required")) {
		return
	}
	var req llm.ChatRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	resp, err := s.service.GenerateReply(r.Context(), req.RoomID, req.CharacterID, lastUserText(req.Messages))
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.publishRoomChanged(req.RoomID, "room.messages.created")
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAdminRoomImport(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	if s.requireAdmin(w, r, http.StatusUnauthorized, errors.New("admin key required")) {
		return
	}
	var payload struct {
		Room     domain.Room                `json:"room"`
		Messages []domain.Message           `json:"messages"`
		Docs     []domain.KnowledgeDocument `json:"docs"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	characters := append([]domain.Character(nil), payload.Room.Characters...)
	payload.Room.Characters = nil
	payload.Room.ID = ""
	created, err := s.service.CreateRoom(r.Context(), payload.Room)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rollback := true
	defer func() {
		if rollback {
			_ = s.service.DeleteRoom(r.Context(), created.ID)
		}
	}()
	for _, c := range characters {
		c.ID = ""
		c.CreatedAt, c.UpdatedAt = time.Time{}, time.Time{}
		if _, err := s.service.AddCharacter(r.Context(), created.ID, c); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	for _, msg := range payload.Messages {
		msg.ID = ""
		msg.RoomID = created.ID
		if _, err := s.service.SendMessage(r.Context(), msg); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	for _, doc := range payload.Docs {
		doc.ID = ""
		doc.RoomID = created.ID
		doc.CreatedAt, doc.UpdatedAt = time.Time{}, time.Time{}
		if _, err := s.service.UpsertKnowledge(r.Context(), doc); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	rollback = false
	final, _ := s.service.GetRoom(r.Context(), created.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"room": final, "imported_messages": len(payload.Messages), "imported_docs": len(payload.Docs)})
}

func (s *Server) handleRoomExport(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	data, err := s.service.ExportRoom(r.Context(), roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="room-%s.json"`, roomID))
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(data)
}

func lastUserText(messages []llm.ChatMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == llm.RoleUser && strings.TrimSpace(messages[i].Content) != "" {
			return strings.TrimSpace(messages[i].Content)
		}
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if strings.TrimSpace(messages[i].Content) != "" {
			return strings.TrimSpace(messages[i].Content)
		}
	}
	return ""
}
