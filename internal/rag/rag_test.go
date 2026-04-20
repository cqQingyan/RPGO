package rag

import (
	"context"
	"strings"
	"testing"
)

func TestBagOfWordsEmbedder(t *testing.T) {
	e := NewBagOfWordsEmbedder()
	if e.Name() != "bag-of-words" {
		t.Fatalf("unexpected name %q", e.Name())
	}
	vec, err := e.Embed(context.Background(), "hello world hello")
	if err != nil {
		t.Fatal(err)
	}
	if len(vec) != 2 {
		t.Fatalf("expected 2 tokens, got %d", len(vec))
	}
	if vec["hello"] <= vec["world"] {
		t.Fatal("hello should have higher weight than world")
	}
}

func TestBagOfWordsEmptyInput(t *testing.T) {
	e := NewBagOfWordsEmbedder()
	vec, err := e.Embed(context.Background(), "   ")
	if err != nil {
		t.Fatal(err)
	}
	if len(vec) != 0 {
		t.Fatalf("expected empty vector, got %d tokens", len(vec))
	}
}

func TestTFIDFEmbedder(t *testing.T) {
	e := NewTFIDFEmbedder()
	e.Fit([]string{
		"the cat sat on the mat",
		"the dog played in the park",
		"a rare gemstone was found",
	})
	if e.Name() != "tfidf" {
		t.Fatalf("unexpected name %q", e.Name())
	}
	vec, err := e.Embed(context.Background(), "rare gemstone")
	if err != nil {
		t.Fatal(err)
	}
	if len(vec) == 0 {
		t.Fatal("expected non-empty vector")
	}
	// "rare" appears in only 1 doc, so IDF should give it a high weight
	if vec["rare"] <= 0 {
		t.Fatal("expected positive weight for rare")
	}
}

func TestCosineSimilarityIdentical(t *testing.T) {
	a := EmbedText("hello world")
	b := EmbedText("hello world")
	sim := CosineSimilarity(a, b)
	if sim < 0.99 {
		t.Fatalf("identical vectors should have similarity ~1.0, got %f", sim)
	}
}

func TestCosineSimilarityDifferent(t *testing.T) {
	a := EmbedText("alpha beta gamma")
	b := EmbedText("delta epsilon zeta")
	sim := CosineSimilarity(a, b)
	if sim != 0 {
		t.Fatalf("disjoint vectors should have similarity 0, got %f", sim)
	}
}

func TestCosineSimilarityEmpty(t *testing.T) {
	if CosineSimilarity(Vector{}, Vector{"a": 1}) != 0 {
		t.Fatal("empty vector should yield 0")
	}
}

func TestSplitFixedChunks(t *testing.T) {
	content := strings.Repeat("abcde", 20) // 100 chars
	cfg := ChunkConfig{Strategy: ChunkFixed, Size: 30, Overlap: 10}
	chunks := SplitIntoChunks(content, cfg)
	if len(chunks) == 0 {
		t.Fatal("expected chunks")
	}
	for _, c := range chunks {
		if len([]rune(c)) > 30 {
			t.Fatalf("chunk exceeds max size: %d", len([]rune(c)))
		}
	}
}

func TestSplitFixedSmallContent(t *testing.T) {
	chunks := SplitIntoChunks("short", ChunkConfig{Strategy: ChunkFixed, Size: 100, Overlap: 10})
	if len(chunks) != 1 || chunks[0] != "short" {
		t.Fatalf("expected single chunk 'short', got %v", chunks)
	}
}

func TestSplitFixedEmpty(t *testing.T) {
	chunks := SplitIntoChunks("", ChunkConfig{Strategy: ChunkFixed, Size: 100, Overlap: 10})
	if len(chunks) != 0 {
		t.Fatalf("expected no chunks, got %d", len(chunks))
	}
}

func TestSplitBySentence(t *testing.T) {
	content := "第一句话。第二句话。第三句话。第四句话。第五句话。"
	cfg := ChunkConfig{Strategy: ChunkSentence, Size: 20, Overlap: 5}
	chunks := SplitIntoChunks(content, cfg)
	if len(chunks) == 0 {
		t.Fatal("expected sentence-based chunks")
	}
	// all chunks should contain at least one sentence terminator or be the tail
	for _, c := range chunks {
		if c == "" {
			t.Fatal("empty chunk")
		}
	}
}

func TestSplitByParagraph(t *testing.T) {
	content := "段落一的内容。\n\n段落二的内容。\n\n段落三的内容。"
	cfg := ChunkConfig{Strategy: ChunkParagraph, Size: 30, Overlap: 5}
	chunks := SplitIntoChunks(content, cfg)
	if len(chunks) == 0 {
		t.Fatal("expected paragraph-based chunks")
	}
}

func TestEngineRankDocuments(t *testing.T) {
	engine := NewEngine(NewBagOfWordsEmbedder(), DefaultChunkConfig())
	docs := []DocContent{
		{ID: "d1", Title: "cats", Content: "cats are common pets they like sleeping and playing with toys"},
		{ID: "d2", Title: "dogs", Content: "dogs are loyal friends they enjoy running and fetching balls"},
		{ID: "d3", Title: "fish", Content: "fish live in water goldfish are popular ornamental species"},
	}
	results, err := engine.RankDocuments(context.Background(), "cats pets sleeping", docs, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("expected results")
	}
	if results[0].DocID != "d1" {
		t.Fatalf("expected d1 to rank first, got %s", results[0].DocID)
	}
}

func TestEngineRankDocumentsEmptyQuery(t *testing.T) {
	engine := NewEngine(NewBagOfWordsEmbedder(), DefaultChunkConfig())
	results, err := engine.RankDocuments(context.Background(), "", nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("expected no results for empty query, got %d", len(results))
	}
}

func TestEngineChunkDocument(t *testing.T) {
	engine := NewEngine(nil, ChunkConfig{Strategy: ChunkFixed, Size: 10, Overlap: 2})
	chunks := engine.ChunkDocument("这是一段比较长的测试文本内容用于分块")
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
}

func TestEngineEmbedderName(t *testing.T) {
	engine := NewEngine(NewTFIDFEmbedder(), DefaultChunkConfig())
	if engine.EmbedderName() != "tfidf" {
		t.Fatalf("unexpected embedder name %q", engine.EmbedderName())
	}
}
