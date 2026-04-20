package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"rpbackend/internal/config"
	"rpbackend/internal/domain"
	"rpbackend/internal/llm"
	"rpbackend/internal/rag"
	"rpbackend/internal/simulation"
	"rpbackend/internal/store"
	"rpbackend/internal/swarm"
	"rpbackend/internal/util"
	"rpbackend/internal/webhook"
)

// ErrForbidden is returned when an operation is rejected due to insufficient ownership.
var ErrForbidden = errors.New("forbidden")

// Service contains the domain logic for room RP, RAG, and social simulation.
type Service struct {
	cfg      config.Config
	repo     store.Repository
	llm      llm.Provider
	hooks    *webhook.Dispatcher
	simEng   *simulation.Engine
	ragEng   *rag.Engine
	swarmCfg swarm.Config
}

func splitIntoChunks(content string, chunkSize, overlap int) []string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return []string{}
	}
	runes := []rune(trimmed)
	if chunkSize <= 0 || len(runes) <= chunkSize {
		return []string{trimmed}
	}
	if overlap < 0 {
		overlap = 0
	}
	if overlap >= chunkSize {
		overlap = chunkSize / 2
	}
	step := chunkSize - overlap
	if step <= 0 {
		step = chunkSize
	}
	chunks := make([]string, 0, (len(runes)/step)+1)
	for start := 0; start < len(runes); start += step {
		end := start + chunkSize
		if end > len(runes) {
			end = len(runes)
		}
		chunk := strings.TrimSpace(string(runes[start:end]))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		if end == len(runes) {
			break
		}
	}
	return chunks
}

func embedText(text string) map[string]float64 {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(text)))
	if len(tokens) == 0 {
		return map[string]float64{}
	}
	vec := make(map[string]float64, len(tokens))
	for _, t := range tokens {
		if t == "" {
			continue
		}
		vec[t] += 1
	}
	norm := 0.0
	for _, v := range vec {
		norm += v * v
	}
	if norm == 0 {
		return vec
	}
	norm = math.Sqrt(norm)
	for k, v := range vec {
		vec[k] = v / norm
	}
	return vec
}

func cosineSimilarity(a, b map[string]float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	dot := 0.0
	for k, av := range a {
		if bv, ok := b[k]; ok {
			dot += av * bv
		}
	}
	if dot < 0 {
		return 0
	}
	return dot
}

// New builds a new application service.
func New(cfg config.Config, repo store.Repository, provider llm.Provider) *Service {
	chunkCfg := rag.ChunkConfig{
		Strategy: rag.ChunkStrategy(cfg.RAGChunkStrategy),
		Size:     cfg.RAGChunkSize,
		Overlap:  cfg.RAGChunkOverlap,
	}
	var embedder rag.Embedder
	switch strings.ToLower(cfg.RAGEmbedder) {
	case "tfidf":
		embedder = rag.NewTFIDFEmbedder()
	default:
		embedder = rag.NewBagOfWordsEmbedder()
	}

	swarmCfg := swarm.Config{
		Strategy:       swarm.Strategy(cfg.SwarmStrategy),
		DefaultModel:   cfg.LLMModel,
		MemoryInterval: cfg.SwarmMemoryInterval,
	}

	return &Service{
		cfg:      cfg,
		repo:     repo,
		llm:      provider,
		hooks:    webhook.New(cfg.WebhookURLs),
		simEng:   simulation.NewEngine(nil),
		ragEng:   rag.NewEngine(embedder, chunkCfg),
		swarmCfg: swarmCfg,
	}
}

func (s *Service) Health(ctx context.Context) error {
	return s.repo.Health(ctx)
}

func (s *Service) Stats(ctx context.Context) (store.Stats, error) {
	return s.repo.Stats(ctx)
}

func (s *Service) ListRooms(ctx context.Context) ([]domain.Room, error) {
	return s.repo.ListRooms(ctx)
}

func (s *Service) CreateRoom(ctx context.Context, room domain.Room) (domain.Room, error) {
	room.ID = strings.TrimSpace(room.ID)
	room.Normalize()
	if room.MaxCharacters <= 0 {
		room.MaxCharacters = s.cfg.MaxRoomCharacters
	}
	if room.MaxCharacters > s.cfg.MaxRoomCharacters {
		room.MaxCharacters = s.cfg.MaxRoomCharacters
	}
	if strings.TrimSpace(room.ID) == "" {
		room.ID = util.NewID("room")
	}
	return s.repo.CreateRoom(ctx, room)
}

func (s *Service) UpdateRoom(ctx context.Context, room domain.Room) (domain.Room, error) {
	room.Normalize()
	return s.repo.UpdateRoom(ctx, room)
}

func (s *Service) UpdateRoomEditable(ctx context.Context, roomID string, update domain.Room) (domain.Room, error) {
	existing, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
	}
	existing.Name = update.Name
	existing.Setting = update.Setting
	existing.Summary = update.Summary
	if update.MaxCharacters > 0 {
		if update.MaxCharacters < len(existing.Characters) {
			return domain.Room{}, fmt.Errorf("cannot set max_characters to %d: room already has %d characters", update.MaxCharacters, len(existing.Characters))
		}
		existing.MaxCharacters = update.MaxCharacters
	}
	if update.Tags != nil {
		existing.Tags = append([]string(nil), update.Tags...)
	}
	if hasSceneUpdate(update.Scene) {
		existing.Scene = update.Scene
	}
	return s.UpdateRoom(ctx, existing)
}

func (s *Service) GetRoom(ctx context.Context, id string) (domain.Room, error) {
	return s.repo.GetRoom(ctx, id)
}

func (s *Service) DeleteRoom(ctx context.Context, id string) error {
	return s.repo.DeleteRoom(ctx, id)
}

func (s *Service) ListRoomsByOwner(ctx context.Context, ownerID string) ([]domain.Room, error) {
	return s.repo.ListRoomsByOwner(ctx, ownerID)
}

func (s *Service) SearchRooms(ctx context.Context, query, tag string) ([]domain.Room, error) {
	rooms, err := s.repo.ListRooms(ctx)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	t := strings.ToLower(strings.TrimSpace(tag))
	if q == "" && t == "" {
		return rooms, nil
	}
	filtered := make([]domain.Room, 0, len(rooms))
	for _, r := range rooms {
		if q != "" {
			if !strings.Contains(strings.ToLower(r.Name), q) &&
				!strings.Contains(strings.ToLower(r.Setting), q) &&
				!strings.Contains(strings.ToLower(r.Summary), q) {
				continue
			}
		}
		if t != "" {
			found := false
			for _, rt := range r.Tags {
				if strings.ToLower(rt) == t {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		filtered = append(filtered, r)
	}
	return filtered, nil
}

func (s *Service) UpdateCharacter(ctx context.Context, roomID string, character domain.Character) (domain.Room, error) {
	character.Name = strings.TrimSpace(character.Name)
	if character.Name == "" {
		return domain.Room{}, errors.New("character name is required")
	}
	if character.Role == "" {
		character.Role = domain.RoleNPC
	}
	return s.repo.UpdateCharacter(ctx, roomID, character)
}

func (s *Service) AddCharacter(ctx context.Context, roomID string, character domain.Character) (domain.Room, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
	}
	if !room.CanAddCharacter() {
		return domain.Room{}, fmt.Errorf("room already has %d characters, cannot exceed limit %d", len(room.Characters), room.MaxCharacters)
	}
	character.ID = strings.TrimSpace(character.ID)
	character.Name = strings.TrimSpace(character.Name)
	if character.Name == "" {
		return domain.Room{}, errors.New("character name is required")
	}
	if character.Role == "" {
		character.Role = domain.RoleNPC
	}
	if character.Model == "" && character.IsLLM {
		character.Model = s.cfg.LLMModel
	}
	if character.CreatedAt.IsZero() {
		character.CreatedAt = time.Now().UTC()
		character.UpdatedAt = character.CreatedAt
	}
	return s.repo.AddCharacter(ctx, roomID, character)
}

func (s *Service) SendMessage(ctx context.Context, message domain.Message) (domain.Message, error) {
	message.Content = strings.TrimSpace(message.Content)
	if message.Content == "" {
		return domain.Message{}, errors.New("message content is required")
	}
	if message.RoomID == "" {
		return domain.Message{}, errors.New("room id is required")
	}
	// Guard: paused or archived rooms cannot receive new messages.
	room, err := s.repo.GetRoom(ctx, message.RoomID)
	if err == nil {
		if room.Status == string(domain.RoomStatusPaused) {
			return domain.Message{}, fmt.Errorf("room is paused, cannot send messages")
		}
		if room.Status == string(domain.RoomStatusArchived) {
			return domain.Message{}, fmt.Errorf("room is archived, cannot send messages")
		}
	}
	if message.Role == "" {
		message.Role = domain.RoleUser
	}
	msg, err := s.repo.AppendMessage(ctx, message)
	if err == nil {
		s.hooks.Fire(webhook.EventMessage, msg.RoomID, map[string]any{
			"message_id": msg.ID,
			"role":       string(msg.Role),
			"author":     msg.AuthorName,
			"content":    truncate(msg.Content, 200),
		})
	}
	return msg, err
}

// SendUserMessage creates a user message with enforced identity from the current session.
// This prevents clients from spoofing AuthorID, AuthorName, or Role.
func (s *Service) SendUserMessage(ctx context.Context, roomID, authorID, authorName, content string, role domain.CharacterRole) (domain.Message, error) {
	if role == "" {
		role = domain.RoleUser
	}
	if role != domain.RoleUser {
		return domain.Message{}, fmt.Errorf("user messages must have role 'user', got %q", role)
	}
	return s.SendMessage(ctx, domain.Message{
		RoomID:     roomID,
		AuthorID:   authorID,
		AuthorName: authorName,
		Role:       role,
		Content:    content,
	})
}

// RedactRoom returns a copy of the room with LLMAPIKey stripped from all characters.
func RedactRoom(r domain.Room) domain.Room {
	clone := r.Clone()
	for i := range clone.Characters {
		clone.Characters[i].LLMAPIKey = ""
	}
	return clone
}

func (s *Service) ListMessages(ctx context.Context, roomID string, offset, limit int) ([]domain.Message, error) {
	return s.repo.ListMessages(ctx, roomID, offset, limit)
}

func (s *Service) ClearMessages(ctx context.Context, roomID string) error {
	return s.repo.ClearMessages(ctx, roomID)
}

func (s *Service) EditMessage(ctx context.Context, roomID, messageID, newContent, editorID string) (domain.Message, error) {
	newContent = strings.TrimSpace(newContent)
	if newContent == "" {
		return domain.Message{}, errors.New("message content is required")
	}
	msg, err := s.repo.GetMessage(ctx, roomID, messageID)
	if err != nil {
		return domain.Message{}, err
	}
	if editorID != "" && msg.AuthorID != editorID {
		return domain.Message{}, fmt.Errorf("cannot edit another user's message: %w", ErrForbidden)
	}
	msg.Content = newContent
	updated, err := s.repo.UpdateMessage(ctx, msg)
	if err != nil {
		return domain.Message{}, err
	}
	s.hooks.Fire(webhook.EventMessage, roomID, map[string]any{
		"action":     "edited",
		"message_id": updated.ID,
		"content":    truncate(updated.Content, 200),
	})
	return updated, nil
}

func (s *Service) DeleteMessage(ctx context.Context, roomID, messageID, editorID string) error {
	msg, err := s.repo.GetMessage(ctx, roomID, messageID)
	if err != nil {
		return err
	}
	if editorID != "" && msg.AuthorID != editorID {
		return fmt.Errorf("cannot delete another user's message: %w", ErrForbidden)
	}
	if err := s.repo.DeleteMessage(ctx, roomID, messageID); err != nil {
		return err
	}
	s.hooks.Fire(webhook.EventMessage, roomID, map[string]any{
		"action":     "deleted",
		"message_id": messageID,
	})
	return nil
}

func (s *Service) ListKnowledge(ctx context.Context, roomID string) ([]domain.KnowledgeDocument, error) {
	return s.repo.ListDocuments(ctx, roomID)
}

func (s *Service) SearchKnowledge(ctx context.Context, roomID, query string, limit int) ([]domain.KnowledgeDocument, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return s.repo.SearchDocuments(ctx, roomID, query, limit)
	}
	if limit <= 0 {
		limit = 5
	}
	docs, err := s.repo.ListDocuments(ctx, roomID)
	if err != nil {
		return nil, err
	}

	// Build RAG engine from room-level config or fall back to defaults
	engine := s.ragEngineForRoom(domain.Room{})

	ragDocs := make([]rag.DocContent, 0, len(docs))
	for _, doc := range docs {
		ragDocs = append(ragDocs, rag.DocContent{ID: doc.ID, Title: doc.Title, Content: doc.Content})
	}
	ranked, err := engine.RankDocuments(ctx, q, ragDocs, limit)
	if err != nil {
		return nil, err
	}

	// Map ranked results back to domain documents
	docMap := make(map[string]domain.KnowledgeDocument, len(docs))
	for _, doc := range docs {
		docMap[doc.ID] = doc
	}
	results := make([]domain.KnowledgeDocument, 0, len(ranked))
	for _, hit := range ranked {
		if orig, ok := docMap[hit.DocID]; ok {
			enriched := orig.Clone()
			enriched.ChunkCount = hit.ChunkCount
			enriched.MatchSnippet = truncate(strings.TrimSpace(hit.BestChunk), 200)
			enriched.SearchScore = hit.Score
			results = append(results, enriched)
		}
	}
	return results, nil
}

// ragEngineForRoom returns a RAG engine configured from room-level settings,
// falling back to the service-wide defaults.
func (s *Service) ragEngineForRoom(room domain.Room) *rag.Engine {
	cfg := s.ragEng // use service default
	rc := room.RAGConfig
	if rc.ChunkStrategy != "" || rc.ChunkSize > 0 || rc.Embedder != "" {
		chunkCfg := rag.ChunkConfig{
			Strategy: rag.ChunkStrategy(rc.ChunkStrategy),
			Size:     rc.ChunkSize,
			Overlap:  rc.ChunkOverlap,
		}
		if chunkCfg.Strategy == "" {
			chunkCfg.Strategy = rag.ChunkFixed
		}
		if chunkCfg.Size <= 0 {
			chunkCfg.Size = s.cfg.RAGChunkSize
		}
		if chunkCfg.Overlap <= 0 {
			chunkCfg.Overlap = s.cfg.RAGChunkOverlap
		}
		var embedder rag.Embedder
		switch strings.ToLower(rc.Embedder) {
		case "tfidf":
			embedder = rag.NewTFIDFEmbedder()
		default:
			embedder = rag.NewBagOfWordsEmbedder()
		}
		return rag.NewEngine(embedder, chunkCfg)
	}
	_ = cfg
	return s.ragEng
}

func (s *Service) UpsertKnowledge(ctx context.Context, doc domain.KnowledgeDocument) (domain.KnowledgeDocument, error) {
	return s.repo.UpsertDocument(ctx, doc)
}

func (s *Service) DeleteKnowledge(ctx context.Context, roomID, docID string) error {
	return s.repo.DeleteDocument(ctx, roomID, docID)
}

func (s *Service) SetRoomStatus(ctx context.Context, roomID, status string) (domain.Room, error) {
	if !domain.IsValidStatus(status) {
		return domain.Room{}, fmt.Errorf("invalid status %q: must be active, paused, or archived", status)
	}
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
	}
	room.Status = status
	room.UpdatedAt = time.Now().UTC()
	return s.repo.UpdateRoom(ctx, room)
}

// providerFor returns a per-character LLM provider when the character has its
// own API key or model configured, otherwise falls back to the default provider.
func (s *Service) providerFor(c *domain.Character) llm.Provider {
	if c == nil {
		return s.llm
	}
	key := strings.TrimSpace(c.LLMAPIKey)
	model := strings.TrimSpace(c.Model)
	baseURL := strings.TrimSpace(s.cfg.LLMBaseURL)

	// If no overrides, return the default provider
	if key == "" && model == "" {
		return s.llm
	}

	// If it's a mock provider, we don't need a base URL
	if s.cfg.LLMProvider == "mock" {
		return llm.NewMockProvider(defaultString(model, s.cfg.LLMModel))
	}

	// For OpenAI compatible providers, we need a base URL
	if baseURL == "" {
		return s.llm
	}

	if key == "" {
		key = s.cfg.LLMAPIKey
	}
	if model == "" {
		model = s.cfg.LLMModel
	}
	return llm.NewOpenAICompatibleProvider(baseURL, key, model)
}

func (s *Service) StreamReply(ctx context.Context, roomID, characterID, userInput string, out chan<- llm.StreamChunk) error {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if room.Status == string(domain.RoomStatusPaused) || room.Status == string(domain.RoomStatusArchived) {
		return fmt.Errorf("room is %s, cannot generate reply", room.Status)
	}
	char := findCharacter(room, characterID)
	provider := s.providerFor(char)
	contextLimit := s.cfg.RAGChunkSize / 10
	if contextLimit < 10 {
		contextLimit = 20
	}
	messages, _ := s.repo.ListMessages(ctx, roomID, 0, contextLimit)
	contextDocs, _ := s.repo.SearchDocuments(ctx, roomID, userInput, 5)
	prompt := buildScenePrompt(room, characterID, userInput, messages, contextDocs)
	model := s.cfg.LLMModel
	if char != nil && char.Model != "" {
		model = char.Model
	}
	req := llm.ChatRequest{
		Model:       model,
		RoomID:      roomID,
		CharacterID: characterID,
		Messages:    prompt,
	}
	collected := make(chan llm.StreamChunk, 64)
	errCh := make(chan error, 1)
	go func() {
		errCh <- provider.StreamCompletion(ctx, req, collected)
		close(collected)
	}()
	var fullContent strings.Builder
	var lastChunk llm.StreamChunk
	for chunk := range collected {
		out <- chunk
		fullContent.WriteString(chunk.Content)
		lastChunk = chunk
	}
	if err := <-errCh; err != nil {
		return err
	}
	if fullContent.Len() > 0 {
		_, _ = s.repo.AppendMessage(ctx, domain.Message{
			RoomID:     roomID,
			AuthorID:   characterID,
			AuthorName: lastChunk.Model,
			Role:       domain.RoleAssistant,
			Content:    fullContent.String(),
			Metadata:   map[string]any{"source": "stream", "model": lastChunk.Model},
		})
	}
	return nil
}

func (s *Service) PagedMessages(ctx context.Context, roomID string, offset, limit int) ([]domain.Message, error) {
	return s.repo.ListMessages(ctx, roomID, offset, limit)
}

func (s *Service) FilterRooms(ctx context.Context, ownerID, query, tag string) ([]domain.Room, error) {
	rooms, err := s.repo.ListRoomsByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	t := strings.ToLower(strings.TrimSpace(tag))
	if q == "" && t == "" {
		return rooms, nil
	}
	filtered := make([]domain.Room, 0, len(rooms))
	for _, r := range rooms {
		if q != "" {
			if !strings.Contains(strings.ToLower(r.Name), q) &&
				!strings.Contains(strings.ToLower(r.Setting), q) &&
				!strings.Contains(strings.ToLower(r.Summary), q) {
				continue
			}
		}
		if t != "" {
			found := false
			for _, rt := range r.Tags {
				if strings.ToLower(rt) == t {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		filtered = append(filtered, r)
	}
	return filtered, nil
}

func (s *Service) AddRoomTags(ctx context.Context, roomID string, tags []string) (domain.Room, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
	}
	existing := make(map[string]struct{}, len(room.Tags))
	for _, t := range room.Tags {
		existing[strings.ToLower(t)] = struct{}{}
	}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if _, ok := existing[strings.ToLower(t)]; !ok {
			room.Tags = append(room.Tags, t)
			existing[strings.ToLower(t)] = struct{}{}
		}
	}
	room.UpdatedAt = time.Now().UTC()
	return s.repo.UpdateRoom(ctx, room)
}

func (s *Service) RemoveRoomTag(ctx context.Context, roomID, tag string) (domain.Room, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
	}
	target := strings.ToLower(strings.TrimSpace(tag))
	kept := room.Tags[:0]
	for _, t := range room.Tags {
		if strings.ToLower(t) != target {
			kept = append(kept, t)
		}
	}
	room.Tags = kept
	room.UpdatedAt = time.Now().UTC()
	return s.repo.UpdateRoom(ctx, room)
}

func (s *Service) ExportRoom(ctx context.Context, roomID string) (map[string]any, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	messages, _ := s.repo.ListMessages(ctx, roomID, 0, 0)
	docs, _ := s.repo.ListDocuments(ctx, roomID)
	return map[string]any{
		"room":        room,
		"messages":    messages,
		"docs":        docs,
		"exported_at": time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) GenerateReply(ctx context.Context, roomID, characterID, userInput string) (llm.ChatResponse, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return llm.ChatResponse{}, err
	}
	if room.Status == string(domain.RoomStatusPaused) || room.Status == string(domain.RoomStatusArchived) {
		return llm.ChatResponse{}, fmt.Errorf("room is %s, cannot generate reply", room.Status)
	}

	char := findCharacter(room, characterID)
	provider := s.providerFor(char)
	contextLimit := s.cfg.RAGChunkSize / 10
	if contextLimit < 10 {
		contextLimit = 20
	}
	messages, _ := s.repo.ListMessages(ctx, roomID, 0, contextLimit)
	contextDocs, _ := s.repo.SearchDocuments(ctx, roomID, userInput, 5)

	prompt := buildScenePrompt(room, characterID, userInput, messages, contextDocs)
	model := s.cfg.LLMModel
	if char != nil && char.Model != "" {
		model = char.Model
	}
	request := llm.ChatRequest{
		Model:       model,
		RoomID:      roomID,
		CharacterID: characterID,
		Messages:    prompt,
	}
	response, err := provider.ChatCompletion(ctx, request)
	if err != nil {
		return llm.ChatResponse{}, err
	}

	if len(response.Choices) > 0 {
		_, _ = s.repo.AppendMessage(ctx, domain.Message{
			RoomID:     roomID,
			AuthorID:   characterID,
			AuthorName: response.Model,
			Role:       domain.RoleAssistant,
			Content:    response.Choices[0].Message.Content,
			Metadata: map[string]any{
				"source": "llm",
				"model":  response.Model,
			},
		})
	}

	return response, nil
}

func (s *Service) SimulateTick(ctx context.Context, roomID string) (domain.Room, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
	}

	// Build a simulation engine from room-level config or fall back to defaults
	engine := s.simEngineForRoom(room)
	events := engine.Tick(&room)

	// Fire webhook for each significant event
	for _, evt := range events {
		if evt.Type != simulation.EventTick {
			s.hooks.Fire(webhook.EventStatus, roomID, map[string]any{
				"sim_event":   string(evt.Type),
				"description": evt.Description,
			})
		}
	}

	return s.repo.UpdateRoom(ctx, room)
}

// SimulateTickDetailed is like SimulateTick but also returns the events
// produced during the tick.
func (s *Service) SimulateTickDetailed(ctx context.Context, roomID string) (domain.Room, []simulation.Event, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, nil, err
	}
	engine := s.simEngineForRoom(room)
	events := engine.Tick(&room)
	updated, err := s.repo.UpdateRoom(ctx, room)
	if err != nil {
		return domain.Room{}, events, err
	}
	return updated, events, nil
}

// SimulationRules returns the active rule names for a room.
func (s *Service) SimulationRules(ctx context.Context, roomID string) ([]string, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	engine := s.simEngineForRoom(room)
	return engine.RuleNames(), nil
}

// simEngineForRoom builds a simulation engine from per-room config or
// falls back to the service default.
func (s *Service) simEngineForRoom(room domain.Room) *simulation.Engine {
	if len(room.SimConfig.Rules) > 0 {
		ruleConfigs := make([]simulation.RuleConfig, 0, len(room.SimConfig.Rules))
		for _, rc := range room.SimConfig.Rules {
			ruleConfigs = append(ruleConfigs, simulation.RuleConfig{
				Name:    rc.Name,
				Enabled: rc.Enabled,
				Params:  rc.Params,
			})
		}
		rules := simulation.BuildRulesFromConfig(ruleConfigs)
		if len(rules) > 0 {
			return simulation.NewEngine(rules)
		}
	}
	return s.simEng
}

func (s *Service) AvailableModels(ctx context.Context) ([]llm.ModelInfo, error) {
	return s.llm.Models(ctx)
}

func (s *Service) SeedDemoRoom(ctx context.Context, name string) (domain.Room, error) {
	if strings.TrimSpace(name) == "" {
		name = "示例 RP 房间"
	}

	room, err := s.CreateRoom(ctx, domain.Room{
		Name:          name,
		Setting:       "这是一个用于课设展示的高自由度 RP 示例房间，包含剧情、角色、RAG 与社会模拟。",
		Summary:       "在这里，角色会围绕世界观、人物关系和用户输入进行连续互动。",
		MaxCharacters: s.cfg.MaxRoomCharacters,
		Scene: domain.SceneState{
			Location:  "示例城·旧城区",
			Mood:      "探索",
			TimeOfDay: "黄昏",
			Tags:      []string{"demo", "course-project", "rp"},
			Tension:   20,
		},
	})
	if err != nil {
		return domain.Room{}, err
	}

	seedCharacters := []domain.Character{
		{Name: "玩家", Role: domain.RoleUser, Persona: "主角玩家", Memory: "带着调查旧城区秘密的目的进入房间。", IsLLM: false},
		{Name: "林澈", Role: domain.RoleAssistant, Persona: "冷静、敏锐、擅长分析的调查员", Memory: "一直在追查城市失踪事件。", IsLLM: true, Model: s.cfg.LLMModel},
		{Name: "温岚", Role: domain.RoleAssistant, Persona: "温和但有秘密的图书馆管理员", Memory: "知道很多旧城区传闻。", IsLLM: true, Model: s.cfg.LLMModel},
	}
	for _, character := range seedCharacters {
		room, err = s.AddCharacter(ctx, room.ID, character)
		if err != nil {
			return domain.Room{}, err
		}
	}

	seedDocs := []domain.KnowledgeDocument{
		{RoomID: room.ID, Title: "旧城区简介", Content: "旧城区由狭窄街巷、废弃商铺和一座老图书馆组成，是故事的核心舞台。", Source: "seed", Tags: []string{"setting", "location"}},
		{RoomID: room.ID, Title: "主要矛盾", Content: "近期失踪事件增加，居民对夜晚活动保持警惕，组织与个人都在暗中行动。", Source: "seed", Tags: []string{"plot", "conflict"}},
		{RoomID: room.ID, Title: "角色关系", Content: "林澈与温岚互相知晓部分秘密，但都没有完全透露给玩家。", Source: "seed", Tags: []string{"character", "relationship"}},
	}
	for _, doc := range seedDocs {
		if _, err := s.UpsertKnowledge(ctx, doc); err != nil {
			return domain.Room{}, err
		}
	}

	return s.repo.GetRoom(ctx, room.ID)
}

func (s *Service) CloneRoom(ctx context.Context, sourceRoomID, name, createdBy string) (domain.Room, error) {
	source, err := s.repo.GetRoom(ctx, sourceRoomID)
	if err != nil {
		return domain.Room{}, err
	}
	if strings.TrimSpace(name) == "" {
		name = source.Name + " 副本"
	}

	clone, err := s.CreateRoom(ctx, domain.Room{
		Name:          name,
		Setting:       source.Setting,
		Summary:       source.Summary,
		CreatedBy:     defaultString(createdBy, source.CreatedBy),
		Tags:          append([]string(nil), source.Tags...),
		MaxCharacters: source.MaxCharacters,
		Scene:         source.Scene,
		Social:        source.Social,
		Status:        source.Status,
	})
	if err != nil {
		return domain.Room{}, err
	}
	rollback := true
	defer func() {
		if rollback {
			_ = s.repo.DeleteRoom(ctx, clone.ID)
		}
	}()

	for _, character := range source.Characters {
		character.ID = ""
		character.CreatedAt = time.Time{}
		character.UpdatedAt = time.Time{}
		if _, err := s.AddCharacter(ctx, clone.ID, character); err != nil {
			return domain.Room{}, err
		}
	}

	messages, err := s.repo.ListMessages(ctx, sourceRoomID, 0, 0)
	if err != nil {
		return domain.Room{}, err
	}
	for _, msg := range messages {
		msg.ID = ""
		msg.RoomID = clone.ID
		msg.CreatedAt = time.Time{}
		if _, err := s.repo.AppendMessage(ctx, msg); err != nil {
			return domain.Room{}, err
		}
	}

	docs, err := s.repo.ListDocuments(ctx, sourceRoomID)
	if err != nil {
		return domain.Room{}, err
	}
	for _, doc := range docs {
		doc.ID = ""
		doc.RoomID = clone.ID
		doc.CreatedAt = time.Time{}
		doc.UpdatedAt = time.Time{}
		if _, err := s.UpsertKnowledge(ctx, doc); err != nil {
			return domain.Room{}, err
		}
	}

	rollback = false
	return s.repo.GetRoom(ctx, clone.ID)
}

func (s *Service) RemoveCharacter(ctx context.Context, roomID, characterID string) (domain.Room, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return domain.Room{}, err
	}

	filtered := make([]domain.Character, 0, len(room.Characters))
	removed := false
	for _, character := range room.Characters {
		if character.ID == characterID {
			removed = true
			continue
		}
		filtered = append(filtered, character)
	}
	if !removed {
		return domain.Room{}, errors.New("character not found")
	}
	room.Characters = filtered
	room.UpdatedAt = time.Now().UTC()
	return s.repo.UpdateRoom(ctx, room)
}

func (s *Service) RunSwarmStep(ctx context.Context, roomID string, maxTurns int) ([]domain.Message, error) {
	room, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}

	recentMessages, _ := s.repo.ListMessages(ctx, roomID, 0, 20)
	contextDocs, _ := s.repo.SearchDocuments(ctx, roomID, "", 5)

	// Determine scheduling strategy from room config or global default
	strategy := swarm.Strategy(s.cfg.SwarmStrategy)
	if room.SwarmConfig.Strategy != "" {
		strategy = swarm.Strategy(room.SwarmConfig.Strategy)
	}
	memInterval := s.swarmCfg.MemoryInterval
	if room.SwarmConfig.MemoryInterval > 0 {
		memInterval = room.SwarmConfig.MemoryInterval
	}

	coordinator := swarm.NewCoordinator(swarm.Config{
		Strategy:       strategy,
		DefaultModel:   s.cfg.LLMModel,
		MemoryInterval: memInterval,
	}, func(c *domain.Character) llm.Provider {
		return s.providerFor(c)
	})
	coordinator.SetScheduler(swarm.NewScheduler(strategy, recentMessages))

	result, err := coordinator.RunStep(
		ctx, &room, maxTurns, recentMessages, contextDocs,
		func(ctx context.Context, msg domain.Message) (domain.Message, error) {
			return s.repo.AppendMessage(ctx, msg)
		},
		func(ctx context.Context, roomID string, ch domain.Character) (domain.Room, error) {
			return s.repo.UpdateCharacter(ctx, roomID, ch)
		},
	)
	if err != nil && result == nil {
		return nil, err
	}

	outputs := result.Messages
	if len(outputs) > 0 {
		_, _ = s.repo.UpdateRoom(ctx, room)
		s.hooks.Fire(webhook.EventSwarm, roomID, map[string]any{
			"turns":       len(outputs),
			"tick":        room.Social.Tick,
			"last_author": room.Social.DominantTopic,
			"strategy":    string(result.StrategyUsed),
			"order":       result.ScheduleOrder,
		})
	}

	return outputs, err
}

const memoryUpdateInterval = 3

func (s *Service) maybeUpdateCharacterMemories(ctx context.Context, room domain.Room, newOutputs []domain.Message) {
	if room.Social.Tick%memoryUpdateInterval != 0 {
		return
	}
	for i := range room.Characters {
		c := &room.Characters[i]
		if !c.IsLLM {
			continue
		}
		var lines []string
		for _, msg := range newOutputs {
			if msg.AuthorID == c.ID && strings.TrimSpace(msg.Content) != "" {
				lines = append(lines, msg.Content)
			}
		}
		if len(lines) == 0 {
			continue
		}
		summary := fmt.Sprintf("[tick %d] %s", room.Social.Tick, truncate(strings.Join(lines, " / "), 300))
		if c.Memory == "" {
			c.Memory = summary
		} else {
			c.Memory = truncate(c.Memory, 400) + "\n" + summary
		}
		_, _ = s.repo.UpdateCharacter(ctx, room.ID, *c)
	}
}

func buildScenePrompt(room domain.Room, characterID, userInput string, messages []domain.Message, docs []domain.KnowledgeDocument) []llm.ChatMessage {
	character := findCharacter(room, characterID)
	return buildCharacterPrompt(room, character, userInput, messages, docs)
}

func buildCharacterPrompt(room domain.Room, character *domain.Character, userInput string, messages []domain.Message, docs []domain.KnowledgeDocument) []llm.ChatMessage {
	systemLines := []string{sceneSystemPrompt(room)}
	if character != nil {
		if strings.TrimSpace(character.Name) != "" {
			systemLines = append(systemLines, "当前角色: "+character.Name)
		}
		if strings.TrimSpace(character.Persona) != "" {
			systemLines = append(systemLines, "角色人格: "+character.Persona)
		}
		if strings.TrimSpace(character.Memory) != "" {
			systemLines = append(systemLines, "角色记忆: "+character.Memory)
		}
		if strings.TrimSpace(character.SystemPrompt) != "" {
			systemLines = append(systemLines, "角色系统提示: "+character.SystemPrompt)
		}
	}

	prompt := []llm.ChatMessage{{Role: llm.RoleSystem, Content: strings.Join(systemLines, "\n")}}

	if len(docs) > 0 {
		parts := make([]string, 0, len(docs))
		for _, doc := range docs {
			parts = append(parts, fmt.Sprintf("[%s] %s: %s", doc.ID, doc.Title, truncate(doc.Content, 280)))
		}
		prompt = append(prompt, llm.ChatMessage{Role: llm.RoleSystem, Content: "RAG上下文:\n" + strings.Join(parts, "\n")})
	}

	sorted := append([]domain.Message(nil), messages...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CreatedAt.Before(sorted[j].CreatedAt) })
	for _, msg := range sorted {
		role := llm.RoleUser
		switch msg.Role {
		case domain.RoleAssistant:
			role = llm.RoleAssistant
		case domain.RoleSystem:
			role = llm.RoleSystem
		}
		prompt = append(prompt, llm.ChatMessage{Role: role, Content: msg.Content, Name: msg.AuthorName})
	}

	if strings.TrimSpace(userInput) != "" {
		prompt = append(prompt, llm.ChatMessage{Role: llm.RoleUser, Content: userInput})
	}
	return prompt
}

func findCharacter(room domain.Room, characterID string) *domain.Character {
	if strings.TrimSpace(characterID) == "" {
		return nil
	}
	for i := range room.Characters {
		if room.Characters[i].ID == characterID {
			return &room.Characters[i]
		}
	}
	return nil
}

func lastUserMessage(messages []domain.Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == domain.RoleUser && strings.TrimSpace(messages[i].Content) != "" {
			return messages[i].Content
		}
	}
	return ""
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func hasSceneUpdate(scene domain.SceneState) bool {
	return strings.TrimSpace(scene.Location) != "" ||
		strings.TrimSpace(scene.Mood) != "" ||
		strings.TrimSpace(scene.TimeOfDay) != "" ||
		len(scene.Tags) > 0 ||
		scene.Tension != 0
}

func sceneSystemPrompt(room domain.Room) string {
	return strings.TrimSpace(strings.Join([]string{
		"你是房间制RP引擎中的角色生成器，必须保持高自由度、连续性和人物一致性。",
		"房间名称: " + room.Name,
		"场景: " + room.Scene.Location + " / " + room.Scene.Mood + " / " + room.Scene.TimeOfDay,
		"请优先遵循世界观、角色设定、社交状态与RAG上下文。",
		"如果信息不足，合理补全但不要跳出角色。",
	}, "\n"))
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

func clamp(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
