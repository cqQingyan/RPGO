package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"rpbackend/internal/config"
)

// Provider defines the LLM boundary used by the service layer.
type Provider interface {
	Name() string
	ChatCompletion(ctx context.Context, req ChatRequest) (ChatResponse, error)
	StreamCompletion(ctx context.Context, req ChatRequest, out chan<- StreamChunk) error
	Models(ctx context.Context) ([]ModelInfo, error)
}

// NewProvider selects the appropriate provider from configuration.
func NewProvider(cfg config.Config) Provider {
	switch strings.ToLower(cfg.LLMProvider) {
	case "openai-compatible", "openai", "vlakun":
		if cfg.LLMBaseURL != "" {
			return NewOpenAICompatibleProvider(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
		}
		return NewMockProvider(cfg.LLMModel)
	default:
		if cfg.LLMBaseURL != "" {
			return NewOpenAICompatibleProvider(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
		}
		return NewMockProvider(cfg.LLMModel)
	}
}

// MockProvider keeps the backend fully runnable without an external LLM.
type MockProvider struct {
	defaultModel string
}

// NewMockProvider creates a deterministic local provider.
func NewMockProvider(defaultModel string) *MockProvider {
	if strings.TrimSpace(defaultModel) == "" {
		defaultModel = "mock-rp-model"
	}
	return &MockProvider{defaultModel: defaultModel}
}

func (m *MockProvider) Name() string { return "mock" }

func (m *MockProvider) Models(context.Context) ([]ModelInfo, error) {
	return []ModelInfo{{ID: m.defaultModel, Object: "model", OwnedBy: "local"}}, nil
}

func (m *MockProvider) StreamCompletion(_ context.Context, req ChatRequest, out chan<- StreamChunk) error {
	resp, err := m.ChatCompletion(context.Background(), req)
	if err != nil {
		return err
	}
	if len(resp.Choices) == 0 {
		out <- StreamChunk{ID: resp.ID, Model: resp.Model, Done: true}
		return nil
	}
	words := strings.Fields(resp.Choices[0].Message.Content)
	for i, word := range words {
		delim := " "
		if i == 0 {
			delim = ""
		}
		out <- StreamChunk{ID: resp.ID, Model: resp.Model, Content: delim + word}
		time.Sleep(30 * time.Millisecond)
	}
	out <- StreamChunk{ID: resp.ID, Model: resp.Model, Done: true}
	return nil
}

func (m *MockProvider) ChatCompletion(_ context.Context, req ChatRequest) (ChatResponse, error) {
	if len(req.Messages) == 0 {
		return ChatResponse{}, errors.New("messages are required")
	}

	lastUser := ""
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == RoleUser {
			lastUser = strings.TrimSpace(req.Messages[i].Content)
			break
		}
	}
	if lastUser == "" {
		lastUser = strings.TrimSpace(req.Messages[len(req.Messages)-1].Content)
	}

	reply := fmt.Sprintf("[mock:%s] 我已经收到你的输入：%s", m.defaultModel, shorten(lastUser, 220))
	if sys := collectSystemHint(req.Messages); sys != "" {
		reply += "\n\n系统提示：" + shorten(sys, 180)
	}

	created := NowUnix()
	return ChatResponse{
		ID:      fmt.Sprintf("chatcmpl-mock-%d", created),
		Object:  "chat.completion",
		Created: created,
		Model:   defaultModelOr(req.Model, m.defaultModel),
		Choices: []ChatChoice{{Index: 0, Message: ChatMessage{Role: RoleAssistant, Content: reply}, FinishReason: "stop"}},
		Usage: Usage{
			PromptTokens:     estimateTokens(req.Messages),
			CompletionTokens: estimateTokens([]ChatMessage{{Content: reply}}),
			TotalTokens:      estimateTokens(req.Messages) + estimateTokens([]ChatMessage{{Content: reply}}),
		},
	}, nil
}

func defaultModelOr(model, fallback string) string {
	if strings.TrimSpace(model) != "" {
		return model
	}
	return fallback
}

func collectSystemHint(messages []ChatMessage) string {
	parts := make([]string, 0, 2)
	for _, msg := range messages {
		if msg.Role == RoleSystem && strings.TrimSpace(msg.Content) != "" {
			parts = append(parts, strings.TrimSpace(msg.Content))
		}
	}
	return strings.Join(parts, "\n")
}

func shorten(text string, limit int) string {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) <= limit {
		return trimmed
	}
	return trimmed[:limit] + "..."
}

func estimateTokens(messages []ChatMessage) int {
	total := 0
	for _, msg := range messages {
		total += len([]rune(msg.Content))/4 + 1
	}
	if total == 0 {
		return 1
	}
	return total
}
