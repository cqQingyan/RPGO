package rag

import (
	"context"
	"math"
	"strings"
)

// Vector is a sparse term-frequency vector keyed by token.
type Vector map[string]float64

// Embedder computes a vector representation for a piece of text.
type Embedder interface {
	Embed(ctx context.Context, text string) (Vector, error)
	Name() string
}

// BagOfWordsEmbedder produces normalised term-frequency vectors.
type BagOfWordsEmbedder struct{}

func NewBagOfWordsEmbedder() *BagOfWordsEmbedder { return &BagOfWordsEmbedder{} }

func (b *BagOfWordsEmbedder) Name() string { return "bag-of-words" }

func (b *BagOfWordsEmbedder) Embed(_ context.Context, text string) (Vector, error) {
	return EmbedText(text), nil
}

// TFIDFEmbedder extends bag-of-words with inverse-document-frequency weighting.
// Call Fit with a corpus before embedding queries so that common words are
// down-weighted relative to rare, discriminative terms.
type TFIDFEmbedder struct {
	idf map[string]float64
	n   int
}

func NewTFIDFEmbedder() *TFIDFEmbedder {
	return &TFIDFEmbedder{idf: make(map[string]float64)}
}

func (t *TFIDFEmbedder) Name() string { return "tfidf" }

// Fit computes IDF weights from a set of documents.
func (t *TFIDFEmbedder) Fit(docs []string) {
	df := make(map[string]int)
	t.n = len(docs)
	for _, doc := range docs {
		seen := make(map[string]bool)
		for _, tok := range tokenize(doc) {
			if !seen[tok] {
				df[tok]++
				seen[tok] = true
			}
		}
	}
	t.idf = make(map[string]float64, len(df))
	for tok, count := range df {
		t.idf[tok] = math.Log(float64(t.n+1)/float64(count+1)) + 1
	}
}

func (t *TFIDFEmbedder) Embed(_ context.Context, text string) (Vector, error) {
	tokens := tokenize(text)
	if len(tokens) == 0 {
		return Vector{}, nil
	}
	tf := make(Vector, len(tokens))
	for _, tok := range tokens {
		tf[tok]++
	}
	for tok, freq := range tf {
		idf := 1.0
		if w, ok := t.idf[tok]; ok {
			idf = w
		}
		tf[tok] = freq * idf
	}
	normalizeVector(tf)
	return tf, nil
}

// EmbedText produces a normalised bag-of-words vector (legacy helper).
func EmbedText(text string) Vector {
	tokens := tokenize(text)
	if len(tokens) == 0 {
		return Vector{}
	}
	vec := make(Vector, len(tokens))
	for _, t := range tokens {
		vec[t]++
	}
	normalizeVector(vec)
	return vec
}

// CosineSimilarity computes the cosine similarity between two sparse vectors.
func CosineSimilarity(a, b Vector) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	dot := 0.0
	for k, av := range a {
		if bv, ok := b[k]; ok {
			dot += av * bv
		}
	}
	if dot < 0 {
		return 0
	}
	return dot
}

func tokenize(text string) []string {
	raw := strings.Fields(strings.ToLower(strings.TrimSpace(text)))
	tokens := make([]string, 0, len(raw))
	for _, t := range raw {
		if t != "" {
			tokens = append(tokens, t)
		}
	}
	return tokens
}

func normalizeVector(vec Vector) {
	norm := 0.0
	for _, v := range vec {
		norm += v * v
	}
	if norm == 0 {
		return
	}
	norm = math.Sqrt(norm)
	for k, v := range vec {
		vec[k] = v / norm
	}
}
