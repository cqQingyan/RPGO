package prompt

import (
	"fmt"
	"sort"
	"strings"

	"rpbackend/internal/domain"
	"rpbackend/internal/llm"
	"rpbackend/internal/util"
)

// SceneSystemPrompt returns the base system prompt derived from room metadata.
func SceneSystemPrompt(room domain.Room) string {
	return strings.TrimSpace(strings.Join([]string{
		"你是房间制RP引擎中的角色生成器，必须保持高自由度、连续性和人物一致性。",
		"房间名称: " + room.Name,
		"场景: " + room.Scene.Location + " / " + room.Scene.Mood + " / " + room.Scene.TimeOfDay,
		"请优先遵循世界观、角色设定、社交状态与RAG上下文。",
		"如果信息不足，合理补全但不要跳出角色。",
	}, "\n"))
}

// BuildCharacterPrompt assembles the full LLM prompt for a character turn.
// Messages are sorted by CreatedAt to ensure chronological order.
func BuildCharacterPrompt(room domain.Room, character *domain.Character, userInput string, messages []domain.Message, docs []domain.KnowledgeDocument) []llm.ChatMessage {
	systemLines := []string{SceneSystemPrompt(room)}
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

	result := []llm.ChatMessage{{Role: llm.RoleSystem, Content: strings.Join(systemLines, "\n")}}

	if len(docs) > 0 {
		parts := make([]string, 0, len(docs))
		for _, doc := range docs {
			parts = append(parts, fmt.Sprintf("[%s] %s: %s", doc.ID, doc.Title, util.Truncate(doc.Content, 280)))
		}
		result = append(result, llm.ChatMessage{Role: llm.RoleSystem, Content: "RAG上下文:\n" + strings.Join(parts, "\n")})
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
		result = append(result, llm.ChatMessage{Role: role, Content: msg.Content, Name: msg.AuthorName})
	}

	if strings.TrimSpace(userInput) != "" {
		result = append(result, llm.ChatMessage{Role: llm.RoleUser, Content: userInput})
	}
	return result
}

// FindCharacter returns a pointer to the character with the given ID, or nil.
func FindCharacter(room domain.Room, characterID string) *domain.Character {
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
