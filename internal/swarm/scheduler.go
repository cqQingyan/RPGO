package swarm

import (
	"math/rand"
	"sort"
	"strings"

	"rpbackend/internal/domain"
)

// Strategy names the available scheduling algorithms.
type Strategy string

const (
	StrategyRoundRobin Strategy = "round_robin"
	StrategyPriority   Strategy = "priority"
	StrategyRandom     Strategy = "random"
	StrategyReactive   Strategy = "reactive"
)

// Scheduler decides the order in which characters take turns.
type Scheduler interface {
	Name() Strategy
	// Schedule returns an ordered list of characters for the next swarm step.
	// It receives the full room state and the number of requested turns.
	Schedule(room domain.Room, maxTurns int) []domain.Character
}

// RoundRobinScheduler cycles through LLM characters in their natural order.
type RoundRobinScheduler struct{}

func (s RoundRobinScheduler) Name() Strategy { return StrategyRoundRobin }

func (s RoundRobinScheduler) Schedule(room domain.Room, maxTurns int) []domain.Character {
	chars := llmCharacters(room)
	if len(chars) == 0 {
		return nil
	}
	if maxTurns <= 0 || maxTurns > len(chars) {
		maxTurns = len(chars)
	}
	// rotate based on social tick so we don't always start from index 0
	offset := room.Social.Tick % len(chars)
	ordered := make([]domain.Character, 0, maxTurns)
	for i := 0; i < maxTurns; i++ {
		idx := (offset + i) % len(chars)
		ordered = append(ordered, chars[idx])
	}
	return ordered
}

// PriorityScheduler orders characters by a priority score derived from their
// role and recent activity. Assistants with system prompts are prioritised,
// and characters that haven't spoken recently get a boost.
type PriorityScheduler struct {
	// RecentMessages can be set to provide recent message history for scoring.
	RecentMessages []domain.Message
}

func (s PriorityScheduler) Name() Strategy { return StrategyPriority }

func (s PriorityScheduler) Schedule(room domain.Room, maxTurns int) []domain.Character {
	chars := llmCharacters(room)
	if len(chars) == 0 {
		return nil
	}
	if maxTurns <= 0 || maxTurns > len(chars) {
		maxTurns = len(chars)
	}

	lastSpoke := make(map[string]int, len(chars))
	for i, msg := range s.RecentMessages {
		lastSpoke[msg.AuthorID] = i
	}

	type scored struct {
		char  domain.Character
		score float64
	}
	items := make([]scored, 0, len(chars))
	for _, c := range chars {
		sc := 1.0
		if c.Role == domain.RoleAssistant {
			sc += 2.0
		}
		if strings.TrimSpace(c.SystemPrompt) != "" {
			sc += 1.0
		}
		if strings.TrimSpace(c.Persona) != "" {
			sc += 0.5
		}
		// boost characters that haven't spoken recently
		if pos, ok := lastSpoke[c.ID]; ok {
			recency := float64(len(s.RecentMessages)-pos) / float64(max(len(s.RecentMessages), 1))
			sc += recency * 2.0
		} else {
			sc += 3.0 // never spoke → highest boost
		}
		items = append(items, scored{char: c, score: sc})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].score > items[j].score
	})

	out := make([]domain.Character, 0, maxTurns)
	for i := 0; i < maxTurns && i < len(items); i++ {
		out = append(out, items[i].char)
	}
	return out
}

// RandomScheduler picks characters at random.
type RandomScheduler struct {
	Rng *rand.Rand
}

func (s RandomScheduler) Name() Strategy { return StrategyRandom }

func (s RandomScheduler) Schedule(room domain.Room, maxTurns int) []domain.Character {
	chars := llmCharacters(room)
	if len(chars) == 0 {
		return nil
	}
	if maxTurns <= 0 || maxTurns > len(chars) {
		maxTurns = len(chars)
	}
	rng := s.Rng
	if rng == nil {
		rng = rand.New(rand.NewSource(int64(room.Social.Tick)))
	}
	shuffled := make([]domain.Character, len(chars))
	copy(shuffled, chars)
	rng.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})
	return shuffled[:maxTurns]
}

// ReactiveScheduler selects characters most relevant to the last user message.
// Characters whose persona or name appears in the recent conversation are
// prioritised.
type ReactiveScheduler struct {
	RecentMessages []domain.Message
}

func (s ReactiveScheduler) Name() Strategy { return StrategyReactive }

func (s ReactiveScheduler) Schedule(room domain.Room, maxTurns int) []domain.Character {
	chars := llmCharacters(room)
	if len(chars) == 0 {
		return nil
	}
	if maxTurns <= 0 || maxTurns > len(chars) {
		maxTurns = len(chars)
	}

	context := buildContextString(s.RecentMessages)

	type scored struct {
		char  domain.Character
		score float64
	}
	items := make([]scored, 0, len(chars))
	for _, c := range chars {
		sc := 1.0
		nameLower := strings.ToLower(c.Name)
		if strings.Contains(context, nameLower) {
			sc += 5.0
		}
		if strings.TrimSpace(c.Persona) != "" {
			words := strings.Fields(strings.ToLower(c.Persona))
			for _, w := range words {
				if len(w) > 2 && strings.Contains(context, w) {
					sc += 0.5
				}
			}
		}
		// tension boost: high-tension scenes favour NPCs
		if room.Social.Tension > 60 && c.Role == domain.RoleNPC {
			sc += 2.0
		}
		items = append(items, scored{char: c, score: sc})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].score > items[j].score
	})

	out := make([]domain.Character, 0, maxTurns)
	for i := 0; i < maxTurns && i < len(items); i++ {
		out = append(out, items[i].char)
	}
	return out
}

// NewScheduler creates a scheduler by strategy name.
func NewScheduler(strategy Strategy, recentMessages []domain.Message) Scheduler {
	switch strategy {
	case StrategyPriority:
		return PriorityScheduler{RecentMessages: recentMessages}
	case StrategyRandom:
		return RandomScheduler{}
	case StrategyReactive:
		return ReactiveScheduler{RecentMessages: recentMessages}
	default:
		return RoundRobinScheduler{}
	}
}

func llmCharacters(room domain.Room) []domain.Character {
	chars := make([]domain.Character, 0, len(room.Characters))
	for _, c := range room.Characters {
		if c.IsLLM || c.Role == domain.RoleAssistant {
			chars = append(chars, c)
		}
	}
	return chars
}

func buildContextString(messages []domain.Message) string {
	var sb strings.Builder
	for _, msg := range messages {
		sb.WriteString(strings.ToLower(msg.Content))
		sb.WriteRune(' ')
	}
	return sb.String()
}
