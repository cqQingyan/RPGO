package util

import "testing"

func TestClamp(t *testing.T) {
	t.Parallel()
	tests := []struct {
		v, min, max, want int
	}{
		{50, 0, 100, 50},
		{-5, 0, 100, 0},
		{150, 0, 100, 100},
		{0, 0, 100, 0},
		{100, 0, 100, 100},
	}
	for _, tc := range tests {
		if got := Clamp(tc.v, tc.min, tc.max); got != tc.want {
			t.Errorf("Clamp(%d, %d, %d) = %d, want %d", tc.v, tc.min, tc.max, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()
	if Truncate("hello", 10) != "hello" {
		t.Fatal("short string should be unchanged")
	}
	if Truncate("hello world", 5) != "hello..." {
		t.Fatalf("expected 'hello...', got %q", Truncate("hello world", 5))
	}
	if Truncate("", 5) != "" {
		t.Fatal("empty string should stay empty")
	}
	// Unicode rune-safe
	if got := Truncate("你好世界测试", 4); got != "你好世界..." {
		t.Fatalf("expected unicode truncation, got %q", got)
	}
}

func TestDefaultString(t *testing.T) {
	t.Parallel()
	if DefaultString("value", "fallback") != "value" {
		t.Fatal("should return value when non-blank")
	}
	if DefaultString("", "fallback") != "fallback" {
		t.Fatal("should return fallback when blank")
	}
	if DefaultString("  ", "fallback") != "fallback" {
		t.Fatal("should return fallback when whitespace-only")
	}
}

type testMsg struct {
	role    string
	content string
}

func (m testMsg) GetRole() string    { return m.role }
func (m testMsg) GetContent() string { return m.content }

func TestLastUserMessage(t *testing.T) {
	t.Parallel()
	msgs := []RoleContent{
		testMsg{role: "user", content: "first"},
		testMsg{role: "assistant", content: "reply"},
		testMsg{role: "user", content: "second"},
		testMsg{role: "assistant", content: "reply2"},
	}
	if got := LastUserMessage(msgs); got != "second" {
		t.Fatalf("expected 'second', got %q", got)
	}
}

func TestLastUserMessage_Empty(t *testing.T) {
	t.Parallel()
	if got := LastUserMessage(nil); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestLastUserMessage_NoUser(t *testing.T) {
	t.Parallel()
	msgs := []RoleContent{
		testMsg{role: "assistant", content: "only assistant"},
	}
	if got := LastUserMessage(msgs); got != "" {
		t.Fatalf("expected empty when no user message, got %q", got)
	}
}
