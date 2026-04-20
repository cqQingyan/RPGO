package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"rpbackend/internal/auth"
	"rpbackend/internal/config"
	"rpbackend/internal/domain"
	"rpbackend/internal/llm"
	"rpbackend/internal/ratelimit"
	"rpbackend/internal/service"
	"rpbackend/internal/webui"
)

type contextKey string

const (
	roomScopeKey contextKey = "room_scope"
)

type roomScope string

const (
	roomScopeUser  roomScope = "user"
	roomScopeAdmin roomScope = "admin"
	roomScopeOpen  roomScope = "open"
)

// Server wires the HTTP routes.
type Server struct {
	cfg         config.Config
	auth        *auth.Manager
	service     *service.Service
	frontendDir string
	mux         *http.ServeMux
	llmLimiter  *ratelimit.Limiter
	roomEvents  *roomEventHub
}

// New creates a new API server.
func New(cfg config.Config, authManager *auth.Manager, svc *service.Service) *Server {
	server := &Server{
		cfg:         cfg,
		auth:        authManager,
		service:     svc,
		frontendDir: cfg.FrontendDistDir,
		mux:         http.NewServeMux(),
		llmLimiter:  ratelimit.New(30, time.Minute),
		roomEvents:  newRoomEventHub(),
	}
	server.routes()
	return server
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) Close() {
	if s == nil || s.llmLimiter == nil {
		return
	}
	s.llmLimiter.Close()
}

func (s *Server) routes() {
	s.mux.HandleFunc("/", s.handleFrontend)
	s.mux.HandleFunc("/user", s.handleFrontend)
	s.mux.HandleFunc("/admin", s.handleFrontend)
	s.mux.HandleFunc("/room", s.handleFrontend)
	s.mux.HandleFunc("/room/", s.handleFrontend)
	s.mux.HandleFunc("/api/health", s.handleHealth)
	s.mux.HandleFunc("/api/auth/register", s.handleAuthRegister)
	s.mux.HandleFunc("/api/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("/api/auth/whoami", s.handleAuthWhoAmI)
	s.mux.HandleFunc("/api/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("/api/auth/password", s.handleAuthPassword)
	s.mux.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("/api/stats", s.handleStats)
	s.mux.HandleFunc("/api/models", s.handleModels)
	s.mux.HandleFunc("/api/admin/stats", s.handleStats)
	s.mux.HandleFunc("/api/admin/demo/seed", s.handleAdminDemoSeed)
	s.mux.HandleFunc("/api/admin/users", s.handleAdminUsers)
	s.mux.HandleFunc("/api/admin/users/", s.handleAdminUserSubroutes)
	s.mux.HandleFunc("/api/rooms", s.handleAuthorizedRooms)
	s.mux.HandleFunc("/api/rooms/", s.handleAuthorizedRoomSubroutes)
	s.mux.HandleFunc("/api/user/rooms", s.handleUserRooms)
	s.mux.HandleFunc("/api/user/rooms/", s.handleUserRoomSubroutes)
	s.mux.HandleFunc("/api/admin/rooms", s.handleAdminRooms)
	s.mux.HandleFunc("/api/admin/rooms/import", s.handleAdminRoomImport)
	s.mux.HandleFunc("/api/admin/rooms/", s.handleAdminRoomSubroutes)
	s.mux.Handle("/v1/models", s.llmLimiter.Middleware(http.HandlerFunc(s.handleOpenAIModels)))
	s.mux.Handle("/v1/chat/completions", s.llmLimiter.Middleware(http.HandlerFunc(s.handleOpenAIChat)))
}

func (s *Server) handleFrontend(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/v1" || strings.HasPrefix(r.URL.Path, "/v1/") {
		handleNotFound(w)
		return
	}
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	if served, err := s.tryServeFrontendDist(w, r); served || err != nil {
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	if r.URL.Path == "/user" {
		writeHTML(w, http.StatusOK, webui.Page("user"))
		return
	}
	if r.URL.Path == "/admin" {
		writeHTML(w, http.StatusOK, webui.Page("admin"))
		return
	}
	if r.URL.Path == "/room" || strings.HasPrefix(r.URL.Path, "/room/") {
		writeHTML(w, http.StatusOK, webui.Page("user"))
		return
	}
	writeHTML(w, http.StatusOK, webui.Page(""))
}

func (s *Server) tryServeFrontendDist(w http.ResponseWriter, r *http.Request) (bool, error) {
	dist := strings.TrimSpace(s.frontendDir)
	if dist == "" {
		return false, nil
	}
	indexPath := filepath.Join(dist, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		return false, nil
	}
	reqPath := strings.TrimSpace(r.URL.Path)
	if reqPath == "" || reqPath == "/" || reqPath == "/user" || reqPath == "/admin" || reqPath == "/room" || strings.HasPrefix(reqPath, "/room/") {
		http.ServeFile(w, r, indexPath)
		return true, nil
	}
	clean := filepath.Clean(strings.TrimPrefix(reqPath, "/"))
	if clean == "." || clean == "" {
		http.ServeFile(w, r, indexPath)
		return true, nil
	}
	candidate := filepath.Join(dist, filepath.FromSlash(clean))
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		http.ServeFile(w, r, candidate)
		return true, nil
	}
	if strings.Contains(filepath.Base(clean), ".") {
		return false, nil
	}
	http.ServeFile(w, r, indexPath)
	return true, nil
}

func (s *Server) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role,omitempty"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	role := domain.UserRoleUser
	if strings.EqualFold(strings.TrimSpace(body.Role), string(domain.UserRoleAdmin)) {
		if s.requireAdmin(w, r, http.StatusForbidden, errors.New("admin privileges required to create admin users")) {
			return
		}
		role = domain.UserRoleAdmin
	}
	user, token, err := s.auth.Register(body.Username, body.Password, body.DisplayName, role)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": user, "token": token})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, token, err := s.auth.Login(body.Username, body.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "token": token})
}

func (s *Server) handleAuthWhoAmI(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	user, err := s.requireSession(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	token := extractSessionToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, errors.New("missing session token"))
		return
	}
	if err := s.auth.Revoke(token); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user, err := s.requireSession(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, user)
	case http.MethodPatch:
		var body struct {
			DisplayName string `json:"display_name"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		updated, err := s.auth.UpdateDisplayName(user.ID, body.DisplayName)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		var body struct {
			Password string `json:"password"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := s.auth.DeleteAccountWithPassword(user.ID, body.Password); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleRoomMessageItem(w http.ResponseWriter, r *http.Request, roomID, messageID string) {
	scope, _ := r.Context().Value(roomScopeKey).(roomScope)
	editorID := ""
	if scope == roomScopeUser {
		user, err := s.requireSession(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err)
			return
		}
		editorID = user.ID
	}
	switch r.Method {
	case http.MethodPatch:
		var body struct {
			Content string `json:"content"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		updated, err := s.service.EditMessage(r.Context(), roomID, messageID, body.Content, editorID)
		if err != nil {
			writeServiceError(w, err, http.StatusBadRequest)
			return
		}
		s.publishRoomChanged(roomID, "room.messages.updated")
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteMessage(r.Context(), roomID, messageID, editorID); err != nil {
			writeServiceError(w, err, http.StatusBadRequest)
			return
		}
		s.publishRoomChanged(roomID, "room.messages.deleted")
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAuthPassword(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	user, err := s.requireSession(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.auth.ChangePassword(user.ID, body.CurrentPassword, body.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated, "reauth_required": true})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	stats, err := s.service.Stats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	models, err := s.service.AvailableModels(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, models)
}

func (s *Server) handleRooms(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		tag := strings.TrimSpace(r.URL.Query().Get("tag"))
		var rooms []domain.Room
		var err error
		if q != "" || tag != "" {
			rooms, err = s.service.SearchRooms(r.Context(), q, tag)
		} else {
			rooms, err = s.service.ListRooms(r.Context())
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, rooms)
	case http.MethodPost:
		var room domain.Room
		if err := decodeJSON(r, &room); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		created, err := s.service.CreateRoom(r.Context(), room)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAuthorizedRooms(w http.ResponseWriter, r *http.Request) {
	if s.requireAdmin(w, r, http.StatusUnauthorized, errors.New("admin privileges required")) {
		return
	}
	s.handleRooms(w, r)
}

func (s *Server) handleAuthorizedRoomSubroutes(w http.ResponseWriter, r *http.Request) {
	if s.requireAdmin(w, r, http.StatusUnauthorized, errors.New("admin privileges required")) {
		return
	}
	ctx := context.WithValue(r.Context(), roomScopeKey, roomScopeOpen)
	s.handleRoomSubroutes(w, r.WithContext(ctx))
}

func (s *Server) handleAdminRooms(w http.ResponseWriter, r *http.Request) {
	if s.requireAdmin(w, r, http.StatusUnauthorized, http.ErrNoCookie) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rooms, err := s.service.ListRooms(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, rooms)
	case http.MethodPost:
		var room domain.Room
		if err := decodeJSON(r, &room); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		created, err := s.service.CreateRoom(r.Context(), room)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAdminRoomSubroutes(w http.ResponseWriter, r *http.Request) {
	if s.requireAdmin(w, r, http.StatusUnauthorized, http.ErrNoCookie) {
		return
	}
	ctx := context.WithValue(r.Context(), roomScopeKey, roomScopeAdmin)
	s.handleRoomSubroutes(w, r.WithContext(ctx))
}

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	if s.requireAdmin(w, r, http.StatusUnauthorized, http.ErrNoCookie) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.auth.ListAccounts())
	case http.MethodPost:
		var body struct {
			Username    string `json:"username"`
			Password    string `json:"password"`
			DisplayName string `json:"display_name"`
			Role        string `json:"role,omitempty"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		role := domain.UserRoleUser
		if strings.EqualFold(strings.TrimSpace(body.Role), string(domain.UserRoleAdmin)) {
			role = domain.UserRoleAdmin
		}
		user, _, err := s.auth.Register(body.Username, body.Password, body.DisplayName, role)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, user)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAdminUserSubroutes(w http.ResponseWriter, r *http.Request) {
	if s.requireAdmin(w, r, http.StatusUnauthorized, http.ErrNoCookie) {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		handleNotFound(w)
		return
	}
	userID := parts[0]
	if len(parts) == 1 {
		s.handleAdminUserDetail(w, r, userID)
		return
	}
	switch parts[1] {
	case "password":
		s.handleAdminUserPassword(w, r, userID)
	default:
		handleNotFound(w)
	}
}

func (s *Server) handleAdminUserDetail(w http.ResponseWriter, r *http.Request, userID string) {
	switch r.Method {
	case http.MethodDelete:
		if err := s.auth.DeleteAccount(userID); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "user_id": userID})
	case http.MethodPatch:
		var body struct {
			Role string `json:"role"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		updated, err := s.auth.UpdateRole(userID, domain.UserRole(strings.ToLower(strings.TrimSpace(body.Role))))
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAdminUserPassword(w http.ResponseWriter, r *http.Request, userID string) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.auth.ResetPassword(userID, body.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated, "reauth_required": true})
}

func (s *Server) handleUserRooms(w http.ResponseWriter, r *http.Request) {
	user, err := s.requireSession(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		rooms, err := s.service.ListRoomsByOwner(r.Context(), user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, rooms)
	case http.MethodPost:
		var room domain.Room
		if err := decodeJSON(r, &room); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		room.CreatedBy = user.ID
		created, err := s.service.CreateRoom(r.Context(), room)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
		s.publishRoomChanged(created.ID, "room.created")
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleUserRoomSubroutes(w http.ResponseWriter, r *http.Request) {
	user, err := s.requireSession(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	roomID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/user/rooms/"))
	if roomID == "" {
		handleNotFound(w)
		return
	}
	if slash := strings.Index(roomID, "/"); slash >= 0 {
		roomID = roomID[:slash]
	}
	room, err := s.service.GetRoom(r.Context(), roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if strings.TrimSpace(room.CreatedBy) != user.ID {
		writeError(w, http.StatusForbidden, errors.New("forbidden"))
		return
	}
	ctx := context.WithValue(r.Context(), roomScopeKey, roomScopeUser)
	s.handleRoomSubroutes(w, r.WithContext(ctx))
}

func (s *Server) handleRoomSubroutes(w http.ResponseWriter, r *http.Request) {
	prefixes := []string{"/api/rooms/", "/api/user/rooms/", "/api/admin/rooms/"}
	path := r.URL.Path
	found := false
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			path = strings.TrimPrefix(path, p)
			found = true
			break
		}
	}
	if !found {
		handleNotFound(w)
		return
	}
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		handleNotFound(w)
		return
	}
	roomID := parts[0]
	if len(parts) == 1 {
		s.handleRoomDetail(w, r, roomID)
		return
	}

	switch parts[1] {
	case "characters":
		if len(parts) == 2 {
			s.handleRoomCharacters(w, r, roomID)
			return
		}
		s.handleRoomCharacterItem(w, r, roomID, parts[2])
	case "messages":
		if len(parts) >= 3 {
			s.handleRoomMessageItem(w, r, roomID, parts[2])
			return
		}
		if r.Method == http.MethodDelete {
			if err := s.service.ClearMessages(r.Context(), roomID); err != nil {
				writeServiceError(w, err, http.StatusNotFound)
				return
			}
			s.publishRoomChanged(roomID, "room.messages.cleared")
			writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
			return
		}
		s.handleRoomMessages(w, r, roomID)
	case "rag":
		if len(parts) >= 3 {
			s.handleRoomRAGItem(w, r, roomID, parts[2])
		} else {
			s.handleRoomRAG(w, r, roomID)
		}
	case "simulate":
		s.handleRoomSimulate(w, r, roomID)
	case "simulate-rules":
		s.handleRoomSimulationRules(w, r, roomID)
	case "swarm":
		s.handleRoomSwarm(w, r, roomID)
	case "clone":
		s.handleRoomClone(w, r, roomID)
	case "events":
		s.handleRoomEvents(w, r, roomID)
	case "stream":
		s.handleRoomStream(w, r, roomID)
	case "export":
		s.handleRoomExport(w, r, roomID)
	case "status":
		s.handleRoomStatus(w, r, roomID)
	case "metrics":
		s.handleRoomMetrics(w, r, roomID)
	case "tags":
		s.handleRoomTags(w, r, roomID)
	default:
		handleNotFound(w)
	}
}

func (s *Server) handleAdminDemoSeed(w http.ResponseWriter, r *http.Request) {
	if s.requireAdmin(w, r, http.StatusUnauthorized, http.ErrNoCookie) {
		return
	}
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	room, err := s.service.SeedDemoRoom(r.Context(), body.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeRoom(w, http.StatusCreated, room)
	s.publishRoomChanged(room.ID, "room.created")
}

func (s *Server) handleRoomClone(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cloneOwnerID := ""
	scope, _ := r.Context().Value(roomScopeKey).(roomScope)
	if scope == roomScopeUser {
		user, err := s.requireSession(r)
		if err == nil {
			cloneOwnerID = user.ID
		}
	}
	clone, err := s.service.CloneRoom(r.Context(), roomID, body.Name, cloneOwnerID)
	if err != nil {
		writeServiceError(w, err, http.StatusNotFound)
		return
	}
	writeRoom(w, http.StatusCreated, clone)
	s.publishRoomChanged(clone.ID, "room.created")
}

func (s *Server) handleRoomRAGItem(w http.ResponseWriter, r *http.Request, roomID, docID string) {
	if s.requireMethod(w, r, http.MethodDelete) {
		return
	}
	if err := s.service.DeleteKnowledge(r.Context(), roomID, docID); err != nil {
		writeServiceError(w, err, http.StatusNotFound)
		return
	}
	s.publishRoomChanged(roomID, "room.rag.updated")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleRoomCharacterItem(w http.ResponseWriter, r *http.Request, roomID, characterID string) {
	switch r.Method {
	case http.MethodPatch:
		var character domain.Character
		if err := decodeJSON(r, &character); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		character.ID = characterID
		updated, err := s.service.UpdateCharacter(r.Context(), roomID, character)
		if err != nil {
			writeServiceError(w, err, http.StatusBadRequest)
			return
		}
		s.publishRoomChanged(roomID, "room.characters.updated")
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		updated, err := s.service.RemoveCharacter(r.Context(), roomID, characterID)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		s.publishRoomChanged(roomID, "room.characters.updated")
		writeJSON(w, http.StatusOK, updated)
	case http.MethodGet:
		room, err := s.service.GetRoom(r.Context(), roomID)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		for _, character := range room.Characters {
			if character.ID == characterID {
				writeJSON(w, http.StatusOK, character)
				return
			}
		}
		writeError(w, http.StatusNotFound, errors.New("character not found"))
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleRoomSwarm(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	turns, err := parseQueryInt(r, "turns", 0, 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	messages, err := s.service.RunSwarmStep(r.Context(), roomID, turns)
	if err != nil {
		writeServiceError(w, err, http.StatusBadRequest)
		return
	}
	s.publishRoomChanged(roomID, "room.swarm.completed")
	resp := map[string]any{"generated": messages}
	if len(messages) > 0 && messages[0].Metadata != nil {
		if strategy, ok := messages[0].Metadata["strategy"]; ok {
			resp["strategy"] = strategy
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRoomDetail(w http.ResponseWriter, r *http.Request, roomID string) {
	switch r.Method {
	case http.MethodGet:
		room, err := s.service.GetRoom(r.Context(), roomID)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		writeRoom(w, http.StatusOK, room)
	case http.MethodPut:
		var room domain.Room
		if err := decodeJSON(r, &room); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		updated, err := s.service.UpdateRoomEditable(r.Context(), roomID, room)
		if err != nil {
			writeServiceError(w, err, http.StatusBadRequest)
			return
		}
		s.publishRoomChanged(roomID, "room.updated")
		writeRoom(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.service.DeleteRoom(r.Context(), roomID); err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		s.publishRoomDeleted(roomID)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleRoomCharacters(w http.ResponseWriter, r *http.Request, roomID string) {
	switch r.Method {
	case http.MethodGet:
		room, err := s.service.GetRoom(r.Context(), roomID)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		redacted := service.RedactRoom(room)
		writeJSON(w, http.StatusOK, redacted.Characters)
	case http.MethodPost:
		var character domain.Character
		if err := decodeJSON(r, &character); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		room, err := s.service.AddCharacter(r.Context(), roomID, character)
		if err != nil {
			writeServiceError(w, err, http.StatusBadRequest)
			return
		}
		s.publishRoomChanged(roomID, "room.characters.updated")
		writeRoom(w, http.StatusCreated, room)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleRoomMessages(w http.ResponseWriter, r *http.Request, roomID string) {
	switch r.Method {
	case http.MethodGet:
		limit, err := parseQueryInt(r, "limit", 50, 1)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		offset, err := parseQueryInt(r, "offset", 0, 0)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		messages, err := s.service.ListMessages(r.Context(), roomID, offset, limit)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, messages)
	case http.MethodPost:
		var body struct {
			Content string `json:"content"`
			Role    string `json:"role"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		var authorID, authorName string
		scope, _ := r.Context().Value(roomScopeKey).(roomScope)
		if scope == roomScopeUser {
			user, err := s.requireSession(r)
			if err != nil {
				writeError(w, http.StatusUnauthorized, err)
				return
			}
			authorID = user.ID
			authorName = user.DisplayName
		}
		created, err := s.service.SendUserMessage(r.Context(), roomID, authorID, authorName, body.Content, domain.CharacterRole(body.Role))
		if err != nil {
			writeServiceError(w, err, http.StatusBadRequest)
			return
		}
		s.publishRoomChanged(roomID, "room.messages.created")
		writeJSON(w, http.StatusCreated, created)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleRoomRAG(w http.ResponseWriter, r *http.Request, roomID string) {
	switch r.Method {
	case http.MethodGet:
		limit, err := parseQueryInt(r, "limit", 5, 1)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		query := r.URL.Query().Get("q")
		if strings.TrimSpace(query) == "" {
			docs, err := s.service.ListKnowledge(r.Context(), roomID)
			if err != nil {
				writeServiceError(w, err, http.StatusNotFound)
				return
			}
			writeJSON(w, http.StatusOK, docs)
			return
		}
		docs, err := s.service.SearchKnowledge(r.Context(), roomID, query, limit)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, docs)
	case http.MethodPost:
		var doc domain.KnowledgeDocument
		if err := decodeJSON(r, &doc); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		doc.RoomID = roomID
		created, err := s.service.UpsertKnowledge(r.Context(), doc)
		if err != nil {
			writeServiceError(w, err, http.StatusBadRequest)
			return
		}
		s.publishRoomChanged(roomID, "room.rag.updated")
		writeJSON(w, http.StatusCreated, created)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleRoomSimulate(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	detailed := r.URL.Query().Get("detailed") == "true"
	if detailed {
		room, events, err := s.service.SimulateTickDetailed(r.Context(), roomID)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		s.publishRoomChanged(roomID, "room.simulated")
		writeJSON(w, http.StatusOK, map[string]any{
			"room":   service.RedactRoom(room),
			"events": events,
		})
		return
	}
	room, err := s.service.SimulateTick(r.Context(), roomID)
	if err != nil {
		writeServiceError(w, err, http.StatusNotFound)
		return
	}
	s.publishRoomChanged(roomID, "room.simulated")
	writeRoom(w, http.StatusOK, room)
}

func (s *Server) handleRoomSimulationRules(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	rules, err := s.service.SimulationRules(r.Context(), roomID)
	if err != nil {
		writeServiceError(w, err, http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) handleRoomStream(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		CharacterID string `json:"character_id"`
		Message     string `json:"message"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming unsupported"))
		return
	}
	chunkCh := make(chan llm.StreamChunk, 64)
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.service.StreamReply(r.Context(), roomID, body.CharacterID, body.Message, chunkCh)
		close(chunkCh)
	}()
	for chunk := range chunkCh {
		payload := map[string]any{}
		if chunk.Content != "" {
			payload["content"] = chunk.Content
		}
		if chunk.Done {
			payload["done"] = true
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", encoded); err != nil {
			return
		}
		flusher.Flush()
	}
	if err := <-errCh; err != nil {
		encoded, _ := json.Marshal(map[string]any{"error": err.Error(), "done": true})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", encoded)
		flusher.Flush()
		return
	}
	s.publishRoomChanged(roomID, "room.messages.created")
}

func (s *Server) handleRoomTags(w http.ResponseWriter, r *http.Request, roomID string) {
	switch r.Method {
	case http.MethodGet:
		room, err := s.service.GetRoom(r.Context(), roomID)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		tags := room.Tags
		if tags == nil {
			tags = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
	case http.MethodPost:
		var body struct {
			Tags []string `json:"tags"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		room, err := s.service.AddRoomTags(r.Context(), roomID, body.Tags)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		s.publishRoomChanged(roomID, "room.tags.updated")
		writeRoom(w, http.StatusOK, room)
	case http.MethodDelete:
		tag := strings.TrimSpace(r.URL.Query().Get("tag"))
		if tag == "" {
			writeError(w, http.StatusBadRequest, errors.New("tag query param required"))
			return
		}
		room, err := s.service.RemoveRoomTag(r.Context(), roomID, tag)
		if err != nil {
			writeServiceError(w, err, http.StatusNotFound)
			return
		}
		s.publishRoomChanged(roomID, "room.tags.updated")
		writeRoom(w, http.StatusOK, room)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleRoomStatus(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodPatch) {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	room, err := s.service.SetRoomStatus(r.Context(), roomID, body.Status)
	if err != nil {
		writeServiceError(w, err, http.StatusBadRequest)
		return
	}
	writeRoom(w, http.StatusOK, room)
	s.publishRoomChanged(roomID, "room.status.updated")
}

func (s *Server) handleRoomMetrics(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	room, err := s.service.GetRoom(r.Context(), roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	llmCount := 0
	for _, c := range room.Characters {
		if c.IsLLM {
			llmCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"room_id":         roomID,
		"status":          room.Status,
		"character_count": len(room.Characters),
		"llm_count":       llmCount,
		"social":          room.Social,
		"scene":           room.Scene,
		"updated_at":      room.UpdatedAt,
	})
}

func parseQueryInt(r *http.Request, key string, defaultValue, minValue int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: must be an integer", key, raw)
	}
	if parsed < minValue {
		if minValue == 0 {
			return 0, fmt.Errorf("%s must be non-negative", key)
		}
		return 0, fmt.Errorf("%s must be at least %d", key, minValue)
	}
	return parsed, nil
}

func decodeJSON(r *http.Request, out any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(out)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeRoom(w http.ResponseWriter, status int, room domain.Room) {
	writeJSON(w, status, service.RedactRoom(room))
}

func writeHTML(w http.ResponseWriter, status int, value string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(value))
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
}

func handleNotFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
}
