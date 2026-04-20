package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OpenAICompatibleProvider talks to any OpenAI-compatible chat endpoint.
type OpenAICompatibleProvider struct {
	baseURL      string
	apiKey       string
	defaultModel string
	client       *http.Client
}

// NewOpenAICompatibleProvider creates a provider backed by an OpenAI-compatible server.
func NewOpenAICompatibleProvider(baseURL, apiKey, defaultModel string) *OpenAICompatibleProvider {
	return &OpenAICompatibleProvider{
		baseURL:      strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:       strings.TrimSpace(apiKey),
		defaultModel: strings.TrimSpace(defaultModel),
		client: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (p *OpenAICompatibleProvider) Name() string { return "openai-compatible" }

// Models fetches the remote model list.
func (p *OpenAICompatibleProvider) Models(ctx context.Context) ([]ModelInfo, error) {
	if p.baseURL == "" {
		return nil, errors.New("base url is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.endpointURL("/v1/models"), nil)
	if err != nil {
		return nil, err
	}
	p.applyAuth(req)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("model list request failed: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var payload struct {
		Data []struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	models := make([]ModelInfo, 0, len(payload.Data))
	for _, item := range payload.Data {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		models = append(models, ModelInfo{ID: item.ID, Object: firstNonEmpty(item.Object, "model"), OwnedBy: item.OwnedBy})
	}
	return models, nil
}

// ChatCompletion proxies a request to an OpenAI-compatible endpoint.
func (p *OpenAICompatibleProvider) ChatCompletion(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	if p.baseURL == "" {
		return ChatResponse{}, errors.New("base url is required")
	}

	payload := map[string]any{
		"model":    defaultModelOr(req.Model, p.defaultModel),
		"messages": req.Messages,
		"stream":   req.Stream,
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		payload["top_p"] = *req.TopP
	}
	if req.MaxTokens != nil {
		payload["max_tokens"] = *req.MaxTokens
	}
	if req.Metadata != nil {
		for k, v := range req.Metadata {
			payload[k] = v
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return ChatResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL("/v1/chat/completions"), bytes.NewReader(body))
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	p.applyAuth(httpReq)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return ChatResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ChatResponse{}, fmt.Errorf("chat completion failed: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var result ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return ChatResponse{}, err
	}
	if result.Model == "" {
		result.Model = defaultModelOr(req.Model, p.defaultModel)
	}
	if result.Object == "" {
		result.Object = "chat.completion"
	}
	if result.Created == 0 {
		result.Created = NowUnix()
	}
	return result, nil
}

// StreamCompletion sends a streaming request and pushes chunks into out.
func (p *OpenAICompatibleProvider) StreamCompletion(ctx context.Context, req ChatRequest, out chan<- StreamChunk) error {
	if p.baseURL == "" {
		return errors.New("base url is required")
	}
	req.Stream = true
	payload := map[string]any{
		"model":    defaultModelOr(req.Model, p.defaultModel),
		"messages": req.Messages,
		"stream":   true,
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.MaxTokens != nil {
		payload["max_tokens"] = *req.MaxTokens
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL("/v1/chat/completions"), bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	p.applyAuth(httpReq)

	// Use a client without timeout for streaming.
	streamClient := &http.Client{}
	resp, err := streamClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("stream request failed: %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	model := defaultModelOr(req.Model, p.defaultModel)
	chunkID := fmt.Sprintf("stream-%d", time.Now().UnixNano())
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 512)
	for {
		n, rerr := resp.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				idx := bytes.IndexByte(buf, '\n')
				if idx < 0 {
					break
				}
				line := strings.TrimSpace(string(buf[:idx]))
				buf = buf[idx+1:]
				if !strings.HasPrefix(line, "data:") {
					continue
				}
				data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if data == "[DONE]" {
					out <- StreamChunk{ID: chunkID, Model: model, Done: true}
					return nil
				}
				var delta struct {
					ID      string `json:"id"`
					Model   string `json:"model"`
					Choices []struct {
						Delta struct {
							Content string `json:"content"`
						} `json:"delta"`
						FinishReason *string `json:"finish_reason"`
					} `json:"choices"`
				}
				if err2 := json.Unmarshal([]byte(data), &delta); err2 != nil {
					continue
				}
				if delta.ID != "" {
					chunkID = delta.ID
				}
				if delta.Model != "" {
					model = delta.Model
				}
				if len(delta.Choices) > 0 {
					content := delta.Choices[0].Delta.Content
					done := delta.Choices[0].FinishReason != nil
					out <- StreamChunk{ID: chunkID, Model: model, Content: content, Done: done}
					if done {
						return nil
					}
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	out <- StreamChunk{ID: chunkID, Model: model, Done: true}
	return nil
}

func (p *OpenAICompatibleProvider) applyAuth(req *http.Request) {
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
}

func (p *OpenAICompatibleProvider) endpointURL(path string) string {
	if p.baseURL == "" {
		return path
	}
	u, err := url.Parse(p.baseURL)
	if err != nil {
		return p.baseURL + path
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	return u.String()
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
