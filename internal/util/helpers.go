package util

import "strings"

// Clamp restricts v to the range [minVal, maxVal].
func Clamp(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

// Truncate shortens s to at most n runes, appending "..." if truncated.
func Truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

// DefaultString returns value if non-blank, otherwise fallback.
func DefaultString(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

// LastUserMessage scans messages in reverse and returns the content of the
// most recent message whose role is "user".
func LastUserMessage(messages []RoleContent) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].GetRole() == "user" && strings.TrimSpace(messages[i].GetContent()) != "" {
			return messages[i].GetContent()
		}
	}
	return ""
}

// RoleContent is a minimal interface for messages that have a role and content.
type RoleContent interface {
	GetRole() string
	GetContent() string
}
