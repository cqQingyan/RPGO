package llm

import "time"

// Role represents an OpenAI-compatible message role.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ChatMessage is the shared message model used by the OpenAI-compatible API.
type ChatMessage struct {
	Role     Role           `json:"role"`
	Content  string         `json:"content"`
	Name     string         `json:"name,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// ChatRequest is accepted by the provider and the HTTP API.
type ChatRequest struct {
	Model        string         `json:"model,omitempty"`
	Messages     []ChatMessage  `json:"messages"`
	Temperature  *float64       `json:"temperature,omitempty"`
	TopP         *float64       `json:"top_p,omitempty"`
	MaxTokens    *int           `json:"max_tokens,omitempty"`
	Stream       bool           `json:"stream,omitempty"`
	RoomID       string         `json:"room_id,omitempty"`
	CharacterID  string         `json:"character_id,omitempty"`
	SystemPrompt string         `json:"system_prompt,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

// Usage mirrors the OpenAI usage payload.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatChoice represents one completion choice.
type ChatChoice struct {
	Index        int         `json:"index"`
	Message      ChatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

// ChatResponse is an OpenAI-compatible chat completion payload.
type ChatResponse struct {
	ID      string       `json:"id"`
	Object  string       `json:"object"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Choices []ChatChoice `json:"choices"`
	Usage   Usage        `json:"usage"`
}

// ModelInfo represents a model entry from the compatible endpoint.
type ModelInfo struct {
	ID        string `json:"id"`
	Object    string `json:"object"`
	OwnedBy   string `json:"owned_by,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

// StreamChunk is a single SSE delta emitted during streaming.
type StreamChunk struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Content string `json:"content"`
	Done    bool   `json:"done"`
}

// NowUnix returns the current Unix timestamp in seconds.
func NowUnix() int64 {
	return time.Now().UTC().Unix()
}
