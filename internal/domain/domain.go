package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// DefaultRoomMaxCharacters is the system-wide hard limit for a room.
	DefaultRoomMaxCharacters = 12
)

// RoomStatus represents the lifecycle state of a room.
type RoomStatus string

const (
	RoomStatusActive   RoomStatus = "active"
	RoomStatusPaused   RoomStatus = "paused"
	RoomStatusArchived RoomStatus = "archived"
)

// UserRole describes the access level of an authenticated account.
type UserRole string

const (
	UserRoleUser  UserRole = "user"
	UserRoleAdmin UserRole = "admin"
)

// UserAccount is the canonical user identity used by the new auth manager.
type UserAccount struct {
	ID          string    `json:"id" bson:"id"`
	Username    string    `json:"username" bson:"username"`
	DisplayName string    `json:"display_name" bson:"display_name"`
	Role        UserRole  `json:"role" bson:"role"`
	CreatedAt   time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" bson:"updated_at"`
}

// CharacterRole describes how a character participates in a scene.
type CharacterRole string

const (
	RoleUser      CharacterRole = "user"
	RoleAssistant CharacterRole = "assistant"
	RoleNPC       CharacterRole = "npc"
	RoleSystem    CharacterRole = "system"
)

// SceneState represents the current environmental state of a room.
type SceneState struct {
	Location  string   `json:"location" bson:"location"`
	Mood      string   `json:"mood" bson:"mood"`
	TimeOfDay string   `json:"time_of_day" bson:"time_of_day"`
	Tags      []string `json:"tags,omitempty" bson:"tags,omitempty"`
	Tension   int      `json:"tension" bson:"tension"`
}

// SocialState stores coarse social-simulation values for a room.
type SocialState struct {
	Harmony       int    `json:"harmony" bson:"harmony"`
	Tension       int    `json:"tension" bson:"tension"`
	DominantTopic string `json:"dominant_topic,omitempty" bson:"dominant_topic,omitempty"`
	LastEvent     string `json:"last_event,omitempty" bson:"last_event,omitempty"`
	Tick          int    `json:"tick" bson:"tick"`
}

// SimulationRuleConfig is a JSON-friendly description of a single simulation rule.
type SimulationRuleConfig struct {
	Name    string         `json:"name" bson:"name"`
	Enabled bool           `json:"enabled" bson:"enabled"`
	Params  map[string]any `json:"params,omitempty" bson:"params,omitempty"`
}

// SimulationConfig holds per-room simulation settings.
type SimulationConfig struct {
	Rules []SimulationRuleConfig `json:"rules,omitempty" bson:"rules,omitempty"`
}

// SwarmConfig holds per-room swarm scheduling settings.
type SwarmConfig struct {
	Strategy       string `json:"strategy,omitempty" bson:"strategy,omitempty"`
	MemoryInterval int    `json:"memory_interval,omitempty" bson:"memory_interval,omitempty"`
}

// RAGConfig holds per-room RAG settings.
type RAGConfig struct {
	ChunkStrategy string `json:"chunk_strategy,omitempty" bson:"chunk_strategy,omitempty"`
	ChunkSize     int    `json:"chunk_size,omitempty" bson:"chunk_size,omitempty"`
	ChunkOverlap  int    `json:"chunk_overlap,omitempty" bson:"chunk_overlap,omitempty"`
	Embedder      string `json:"embedder,omitempty" bson:"embedder,omitempty"`
}

// Character describes a player or AI-controlled entity inside a room.
type Character struct {
	ID           string        `json:"id" bson:"id"`
	Name         string        `json:"name" bson:"name"`
	Role         CharacterRole `json:"role" bson:"role"`
	Persona      string        `json:"persona,omitempty" bson:"persona,omitempty"`
	Memory       string        `json:"memory,omitempty" bson:"memory,omitempty"`
	Model        string        `json:"model,omitempty" bson:"model,omitempty"`
	SystemPrompt string        `json:"system_prompt,omitempty" bson:"system_prompt,omitempty"`
	LLMAPIKey    string        `json:"llm_api_key,omitempty" bson:"llm_api_key,omitempty"`
	IsLLM        bool          `json:"is_llm" bson:"is_llm"`
	CreatedAt    time.Time     `json:"created_at" bson:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at" bson:"updated_at"`
}

// Room is the core container for RP play sessions.
type Room struct {
	ID            string           `json:"id" bson:"id"`
	Name          string           `json:"name" bson:"name"`
	Setting       string           `json:"setting,omitempty" bson:"setting,omitempty"`
	Summary       string           `json:"summary,omitempty" bson:"summary,omitempty"`
	CreatedBy     string           `json:"created_by,omitempty" bson:"created_by,omitempty"`
	Status        RoomStatus       `json:"status,omitempty" bson:"status,omitempty"`
	Tags          []string         `json:"tags,omitempty" bson:"tags,omitempty"`
	MaxCharacters int              `json:"max_characters" bson:"max_characters"`
	Characters    []Character      `json:"characters,omitempty" bson:"characters,omitempty"`
	Scene         SceneState       `json:"scene" bson:"scene"`
	Social        SocialState      `json:"social" bson:"social"`
	SimConfig     SimulationConfig `json:"sim_config,omitempty" bson:"sim_config,omitempty"`
	SwarmConfig   SwarmConfig      `json:"swarm_config,omitempty" bson:"swarm_config,omitempty"`
	RAGConfig     RAGConfig        `json:"rag_config,omitempty" bson:"rag_config,omitempty"`
	CreatedAt     time.Time        `json:"created_at" bson:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at" bson:"updated_at"`
}

// Message is a single turn or event in a room timeline.
type Message struct {
	ID         string         `json:"id" bson:"id"`
	RoomID     string         `json:"room_id" bson:"room_id"`
	AuthorID   string         `json:"author_id,omitempty" bson:"author_id,omitempty"`
	AuthorName string         `json:"author_name,omitempty" bson:"author_name,omitempty"`
	Role       CharacterRole  `json:"role" bson:"role"`
	Content    string         `json:"content" bson:"content"`
	Metadata   map[string]any `json:"metadata,omitempty" bson:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at" bson:"created_at"`
	EditedAt   *time.Time     `json:"edited_at,omitempty" bson:"edited_at,omitempty"`
}

// GetRole implements util.RoleContent.
func (m Message) GetRole() string { return string(m.Role) }

// GetContent implements util.RoleContent.
func (m Message) GetContent() string { return m.Content }

// KnowledgeDocument is the canonical RAG document stored per room.
type KnowledgeDocument struct {
	ID           string    `json:"id" bson:"id"`
	RoomID       string    `json:"room_id" bson:"room_id"`
	Title        string    `json:"title" bson:"title"`
	Content      string    `json:"content" bson:"content"`
	Source       string    `json:"source,omitempty" bson:"source,omitempty"`
	Tags         []string  `json:"tags,omitempty" bson:"tags,omitempty"`
	ChunkCount   int       `json:"chunk_count,omitempty" bson:"chunk_count,omitempty"`
	MatchSnippet string    `json:"match_snippet,omitempty" bson:"match_snippet,omitempty"`
	SearchScore  float64   `json:"search_score,omitempty" bson:"search_score,omitempty"`
	CreatedAt    time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt    time.Time `json:"updated_at" bson:"updated_at"`
}

// Normalize applies default values and hard constraints.
func (r *Room) Normalize() {
	r.ID = strings.TrimSpace(r.ID)
	r.Name = strings.TrimSpace(r.Name)
	r.Setting = strings.TrimSpace(r.Setting)
	r.Summary = strings.TrimSpace(r.Summary)
	r.CreatedBy = strings.TrimSpace(r.CreatedBy)
	r.Status = RoomStatus(strings.TrimSpace(string(r.Status)))
	if len(r.Tags) > 0 {
		tags := make([]string, 0, len(r.Tags))
		for _, tag := range r.Tags {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				tags = append(tags, tag)
			}
		}
		r.Tags = tags
	}
	if r.MaxCharacters <= 0 || r.MaxCharacters > DefaultRoomMaxCharacters {
		r.MaxCharacters = DefaultRoomMaxCharacters
	}
	if r.Status == "" {
		r.Status = RoomStatusActive
	}
	r.Scene.Mood = strings.TrimSpace(r.Scene.Mood)
	if r.Scene.Mood == "" {
		r.Scene.Mood = "neutral"
	}
	r.Scene.TimeOfDay = strings.TrimSpace(r.Scene.TimeOfDay)
	if r.Scene.TimeOfDay == "" {
		r.Scene.TimeOfDay = "unknown"
	}
	r.Scene.Location = strings.TrimSpace(r.Scene.Location)
	if r.Scene.Location == "" {
		r.Scene.Location = "unknown"
	}
}

// IsValidStatus reports whether s is a recognised room status.
func IsValidStatus(s string) bool {
	switch RoomStatus(s) {
	case RoomStatusActive, RoomStatusPaused, RoomStatusArchived:
		return true
	}
	return false
}

// Validate ensures the room is internally consistent.
func (r Room) Validate() error {
	if strings.TrimSpace(r.ID) == "" {
		return errors.New("room id is required")
	}
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("room name is required")
	}
	if r.MaxCharacters <= 0 {
		return errors.New("room max characters must be positive")
	}
	if r.MaxCharacters > DefaultRoomMaxCharacters {
		return fmt.Errorf("room max characters cannot exceed %d", DefaultRoomMaxCharacters)
	}
	if len(r.Characters) > r.MaxCharacters {
		return fmt.Errorf("room already has %d characters, exceeds limit %d", len(r.Characters), r.MaxCharacters)
	}

	seen := make(map[string]struct{}, len(r.Characters))
	for _, c := range r.Characters {
		if strings.TrimSpace(c.ID) == "" {
			return errors.New("character id is required")
		}
		if strings.TrimSpace(c.Name) == "" {
			return errors.New("character name is required")
		}
		if _, ok := seen[c.ID]; ok {
			return fmt.Errorf("duplicate character id %q", c.ID)
		}
		seen[c.ID] = struct{}{}
	}

	return nil
}

// CanAddCharacter reports whether the room can accept another character.
func (r Room) CanAddCharacter() bool {
	return len(r.Characters) < r.MaxCharacters
}

// HasCharacter reports whether a character exists in the room.
func (r Room) HasCharacter(id string) bool {
	for _, c := range r.Characters {
		if c.ID == id {
			return true
		}
	}
	return false
}

// Clone returns a deep copy with copied slices and maps for safe use across goroutines.
func (r Room) Clone() Room {
	clone := r
	if len(r.Characters) > 0 {
		clone.Characters = append([]Character(nil), r.Characters...)
	}
	if len(r.Scene.Tags) > 0 {
		clone.Scene.Tags = append([]string(nil), r.Scene.Tags...)
	}
	if len(r.Tags) > 0 {
		clone.Tags = append([]string(nil), r.Tags...)
	}
	if len(r.SimConfig.Rules) > 0 {
		clone.SimConfig.Rules = make([]SimulationRuleConfig, len(r.SimConfig.Rules))
		for i, rc := range r.SimConfig.Rules {
			clone.SimConfig.Rules[i] = rc
			if len(rc.Params) > 0 {
				clone.SimConfig.Rules[i].Params = make(map[string]any, len(rc.Params))
				for k, v := range rc.Params {
					clone.SimConfig.Rules[i].Params[k] = v
				}
			}
		}
	}
	return clone
}

// Clone returns a deep copy of the message.
func (m Message) Clone() Message {
	clone := m
	if m.EditedAt != nil {
		t := *m.EditedAt
		clone.EditedAt = &t
	}
	if len(m.Metadata) > 0 {
		clone.Metadata = make(map[string]any, len(m.Metadata))
		for k, v := range m.Metadata {
			clone.Metadata[k] = v
		}
	}
	return clone
}

// Clone returns a shallow copy of the document.
func (d KnowledgeDocument) Clone() KnowledgeDocument {
	clone := d
	if len(d.Tags) > 0 {
		clone.Tags = append([]string(nil), d.Tags...)
	}
	return clone
}
