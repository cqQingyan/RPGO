package rag

import (
	"context"
	"sort"
	"strings"
)

// SearchHit pairs a chunk with its similarity score.
type SearchHit struct {
	DocID      string
	DocTitle   string
	Chunk      string
	ChunkIndex int
	TotalChunks int
	Score      float64
}

// Engine orchestrates chunking, embedding and retrieval for RAG documents.
type Engine struct {
	embedder Embedder
	chunkCfg ChunkConfig
}

// NewEngine creates a RAG engine with the given embedder and chunk config.
func NewEngine(embedder Embedder, chunkCfg ChunkConfig) *Engine {
	if embedder == nil {
		embedder = NewBagOfWordsEmbedder()
	}
	return &Engine{embedder: embedder, chunkCfg: chunkCfg}
}

// SearchResult holds a ranked document with its best-matching chunk.
type SearchResult struct {
	DocID       string
	DocTitle    string
	BestChunk   string
	ChunkCount  int
	Score       float64
}

// RankDocuments scores each document against the query and returns the top-k.
func (e *Engine) RankDocuments(ctx context.Context, query string, docs []DocContent, limit int) ([]SearchResult, error) {
	if strings.TrimSpace(query) == "" || len(docs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}

	qVec, err := e.embedder.Embed(ctx, query)
	if err != nil {
		return nil, err
	}

	type scored struct {
		result SearchResult
		score  float64
	}
	results := make([]scored, 0, len(docs))

	for _, doc := range docs {
		chunks := SplitIntoChunks(doc.Content, e.chunkCfg)
		if len(chunks) == 0 {
			continue
		}
		bestScore := -1.0
		bestChunk := ""
		for _, chunk := range chunks {
			cVec, err := e.embedder.Embed(ctx, chunk)
			if err != nil {
				continue
			}
			s := CosineSimilarity(qVec, cVec)
			if s > bestScore {
				bestScore = s
				bestChunk = chunk
			}
		}
		if bestScore <= 0 {
			continue
		}
		results = append(results, scored{
			result: SearchResult{
				DocID:      doc.ID,
				DocTitle:   doc.Title,
				BestChunk:  bestChunk,
				ChunkCount: len(chunks),
				Score:      bestScore,
			},
			score: bestScore,
		})
	}

	sort.SliceStable(results, func(i, j int) bool {
		return results[i].score > results[j].score
	})
	if len(results) > limit {
		results = results[:limit]
	}

	out := make([]SearchResult, len(results))
	for i, r := range results {
		out[i] = r.result
	}
	return out, nil
}

// DocContent is a minimal document representation for the RAG engine.
type DocContent struct {
	ID      string
	Title   string
	Content string
}

// ChunkDocument splits a single document into chunks using the engine config.
func (e *Engine) ChunkDocument(content string) []string {
	return SplitIntoChunks(content, e.chunkCfg)
}

// EmbedderName returns the name of the configured embedder.
func (e *Engine) EmbedderName() string {
	return e.embedder.Name()
}

// TFIDFEmbedder returns the underlying TFIDFEmbedder if the engine uses one.
func (e *Engine) TFIDFEmbedder() (*TFIDFEmbedder, bool) {
	t, ok := e.embedder.(*TFIDFEmbedder)
	return t, ok
}

// ChunkStrategy returns the configured chunking strategy.
func (e *Engine) ChunkStrategy() ChunkStrategy {
	return e.chunkCfg.Strategy
}
