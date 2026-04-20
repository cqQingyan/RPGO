package rag

import (
	"strings"
	"unicode"
)

// ChunkStrategy names the available chunking algorithms.
type ChunkStrategy string

const (
	ChunkFixed     ChunkStrategy = "fixed"
	ChunkSentence  ChunkStrategy = "sentence"
	ChunkParagraph ChunkStrategy = "paragraph"
)

// ChunkConfig controls how documents are split into chunks.
type ChunkConfig struct {
	Strategy ChunkStrategy
	Size     int
	Overlap  int
}

// DefaultChunkConfig returns a sensible default.
func DefaultChunkConfig() ChunkConfig {
	return ChunkConfig{Strategy: ChunkFixed, Size: 400, Overlap: 80}
}

// SplitIntoChunks dispatches to the selected strategy.
func SplitIntoChunks(content string, cfg ChunkConfig) []string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil
	}
	switch cfg.Strategy {
	case ChunkSentence:
		return splitBySentence(trimmed, cfg.Size, cfg.Overlap)
	case ChunkParagraph:
		return splitByParagraph(trimmed, cfg.Size, cfg.Overlap)
	default:
		return splitFixed(trimmed, cfg.Size, cfg.Overlap)
	}
}

// splitFixed splits on rune boundaries with a sliding window.
func splitFixed(content string, chunkSize, overlap int) []string {
	runes := []rune(content)
	if chunkSize <= 0 || len(runes) <= chunkSize {
		return []string{content}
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

// splitBySentence groups sentences until the chunk size is reached.
func splitBySentence(content string, maxSize, overlap int) []string {
	sentences := segmentSentences(content)
	if len(sentences) == 0 {
		return nil
	}
	if maxSize <= 0 {
		maxSize = 400
	}

	chunks := make([]string, 0)
	var current []string
	currentLen := 0

	for _, sent := range sentences {
		sentLen := len([]rune(sent))
		if currentLen+sentLen > maxSize && len(current) > 0 {
			chunks = append(chunks, strings.Join(current, " "))
			// keep the last few sentences for overlap
			overlapSents := overlapFromEnd(current, overlap)
			current = overlapSents
			currentLen = runeLen(current)
		}
		current = append(current, sent)
		currentLen += sentLen
	}
	if len(current) > 0 {
		chunk := strings.TrimSpace(strings.Join(current, " "))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
	}
	return chunks
}

// splitByParagraph uses double-newline boundaries.
func splitByParagraph(content string, maxSize, overlap int) []string {
	paragraphs := splitParagraphs(content)
	if len(paragraphs) == 0 {
		return nil
	}
	if maxSize <= 0 {
		maxSize = 400
	}

	chunks := make([]string, 0)
	var current []string
	currentLen := 0

	for _, para := range paragraphs {
		paraLen := len([]rune(para))
		if currentLen+paraLen > maxSize && len(current) > 0 {
			chunks = append(chunks, strings.Join(current, "\n\n"))
			overlapParas := overlapFromEnd(current, overlap)
			current = overlapParas
			currentLen = runeLen(current)
		}
		current = append(current, para)
		currentLen += paraLen
	}
	if len(current) > 0 {
		chunk := strings.TrimSpace(strings.Join(current, "\n\n"))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
	}
	return chunks
}

func segmentSentences(text string) []string {
	terminators := []rune{'。', '！', '？', '.', '!', '?', '；', ';'}
	isTerminator := func(r rune) bool {
		for _, t := range terminators {
			if r == t {
				return true
			}
		}
		return false
	}
	runes := []rune(text)
	sentences := make([]string, 0)
	start := 0
	for i, r := range runes {
		if isTerminator(r) {
			end := i + 1
			sent := strings.TrimSpace(string(runes[start:end]))
			if sent != "" {
				sentences = append(sentences, sent)
			}
			start = end
		}
	}
	if start < len(runes) {
		tail := strings.TrimSpace(string(runes[start:]))
		if tail != "" {
			sentences = append(sentences, tail)
		}
	}
	return sentences
}

func splitParagraphs(text string) []string {
	raw := strings.Split(text, "\n")
	paragraphs := make([]string, 0)
	var current strings.Builder
	for _, line := range raw {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if current.Len() > 0 {
				paragraphs = append(paragraphs, strings.TrimSpace(current.String()))
				current.Reset()
			}
			continue
		}
		if current.Len() > 0 {
			current.WriteRune(' ')
		}
		current.WriteString(trimmed)
	}
	if current.Len() > 0 {
		p := strings.TrimSpace(current.String())
		if p != "" {
			paragraphs = append(paragraphs, p)
		}
	}
	// drop whitespace-only entries
	result := make([]string, 0, len(paragraphs))
	for _, p := range paragraphs {
		t := strings.TrimFunc(p, unicode.IsSpace)
		if t != "" {
			result = append(result, t)
		}
	}
	return result
}

func overlapFromEnd(parts []string, maxRunes int) []string {
	if maxRunes <= 0 {
		return nil
	}
	total := 0
	start := len(parts)
	for i := len(parts) - 1; i >= 0; i-- {
		total += len([]rune(parts[i]))
		if total > maxRunes {
			break
		}
		start = i
	}
	if start >= len(parts) {
		return nil
	}
	out := make([]string, len(parts)-start)
	copy(out, parts[start:])
	return out
}

func runeLen(parts []string) int {
	n := 0
	for _, p := range parts {
		n += len([]rune(p))
	}
	return n
}
