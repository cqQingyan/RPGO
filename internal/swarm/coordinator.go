package swarm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"rpbackend/internal/domain"
	"rpbackend/internal/llm"
	"rpbackend/internal/prompt"
	"rpbackend/internal/util"
)

// Coordinator orchestrates multi-character swarm collaboration.
type Coordinator struct {
	scheduler       Scheduler
	defaultModel    string
	memoryInterval  int
	providerFactory func(*domain.Character) llm.Provider
}

// Config holds coordinator options.
type Config struct {
	Strategy        Strategy
	DefaultModel    string
	MemoryInterval  int
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		Strategy:       StrategyRoundRobin,
		DefaultModel:   "gpt-4o-mini",
		MemoryInterval: 3,
	}
}

// NewCoordinator creates a swarm coordinator.
func NewCoordinator(cfg Config, providerFactory func(*domain.Character) llm.Provider) *Coordinator {
	if cfg.MemoryInterval <= 0 {
		cfg.MemoryInterval = 3
	}
	return &Coordinator{
		defaultModel:    cfg.DefaultModel,
		memoryInterval:  cfg.MemoryInterval,
		providerFactory: providerFactory,
	}
}

// SetScheduler replaces the scheduler (useful for changing strategy at runtime).
func (c *Coordinator) SetScheduler(s Scheduler) {
	c.scheduler = s
}

// StepResult holds the output of a swarm step.
type StepResult struct {
	Messages       []domain.Message
	ScheduleOrder  []string
	StrategyUsed   Strategy
}

// RunStep executes one swarm step: schedules characters, generates replies,
// updates memories, and returns all produced messages.
func (c *Coordinator) RunStep(
	ctx context.Context,
	room *domain.Room,
	maxTurns int,
	recentMessages []domain.Message,
	contextDocs []domain.KnowledgeDocument,
	appendMsg func(context.Context, domain.Message) (domain.Message, error),
	updateChar func(context.Context, string, domain.Character) (domain.Room, error),
) (*StepResult, error) {
	// create scheduler with current messages
	scheduler := c.scheduler
	if scheduler == nil {
		scheduler = NewScheduler(StrategyRoundRobin, recentMessages)
	}

	ordered := scheduler.Schedule(*room, maxTurns)
	if len(ordered) == 0 {
		return nil, errors.New("no llm characters found in room")
	}

	result := &StepResult{
		StrategyUsed: scheduler.Name(),
	}
	for _, ch := range ordered {
		result.ScheduleOrder = append(result.ScheduleOrder, ch.Name)
	}

	userInput := lastUserMessage(recentMessages)
	outputs := make([]domain.Message, 0, len(ordered))

	for _, character := range ordered {
		provider := c.providerFactory(&character)
		p := prompt.BuildCharacterPrompt(*room, &character, userInput, recentMessages, contextDocs)
		model := c.defaultModel
		if character.Model != "" {
			model = character.Model
		}

		response, err := provider.ChatCompletion(ctx, llm.ChatRequest{
			Model:        model,
			RoomID:       room.ID,
			CharacterID:  character.ID,
			SystemPrompt: character.SystemPrompt,
			Messages:     p,
		})
		if err != nil {
			result.Messages = outputs
			return result, err
		}
		if len(response.Choices) == 0 {
			continue
		}

		msg := domain.Message{
			RoomID:     room.ID,
			AuthorID:   character.ID,
			AuthorName: character.Name,
			Role:       domain.RoleAssistant,
			Content:    response.Choices[0].Message.Content,
			Metadata: map[string]any{
				"source":    "swarm",
				"model":     response.Model,
				"character": character.ID,
				"strategy":  string(scheduler.Name()),
			},
		}
		created, err := appendMsg(ctx, msg)
		if err != nil {
			result.Messages = outputs
			return result, err
		}
		outputs = append(outputs, created)
		recentMessages = append(recentMessages, created)
	}

	// update social state
	room.Social.Tick += len(outputs)
	if len(outputs) > 0 {
		room.Social.LastEvent = "swarm_step"
		room.Social.DominantTopic = outputs[len(outputs)-1].AuthorName
		room.Social.Tension = util.Clamp(room.Social.Tension+len(outputs), 0, 100)
		room.Social.Harmony = util.Clamp(room.Social.Harmony-len(outputs)/2, 0, 100)
		room.UpdatedAt = time.Now().UTC()

		c.maybeUpdateMemories(ctx, *room, outputs, updateChar)
	}

	result.Messages = outputs
	return result, nil
}

func (c *Coordinator) maybeUpdateMemories(
	ctx context.Context,
	room domain.Room,
	newOutputs []domain.Message,
	updateChar func(context.Context, string, domain.Character) (domain.Room, error),
) {
	if room.Social.Tick%c.memoryInterval != 0 {
		return
	}
	for i := range room.Characters {
		ch := room.Characters[i]
		if !ch.IsLLM {
			continue
		}
		var lines []string
		for _, msg := range newOutputs {
			if msg.AuthorID == ch.ID && strings.TrimSpace(msg.Content) != "" {
				lines = append(lines, msg.Content)
			}
		}
		if len(lines) == 0 {
			continue
		}
		summary := fmt.Sprintf("[tick %d] %s", room.Social.Tick, util.Truncate(strings.Join(lines, " / "), 300))
		if ch.Memory == "" {
			ch.Memory = summary
		} else {
			ch.Memory = util.Truncate(ch.Memory, 400) + "\n" + summary
		}
		if updateChar != nil {
			_, _ = updateChar(ctx, room.ID, ch)
		}
	}
}

func lastUserMessage(messages []domain.Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == domain.RoleUser && strings.TrimSpace(messages[i].Content) != "" {
			return messages[i].Content
		}
	}
	return ""
}




