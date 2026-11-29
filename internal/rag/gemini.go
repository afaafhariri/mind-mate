package rag

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const geminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// ErrMissingAPIKey indicates Gemini API key has not been set yet.
var ErrMissingAPIKey = errors.New("Gemini API key is not configured — set GEMINI_API_KEY or add it in Settings [6]")

// GeminiClient is a lightweight native Go HTTP client for the Gemini REST API.
// Used strictly for: (1) RAG embeddings, (2) streaming RAG chat, and (3) voice dictation transcription.
type GeminiClient struct {
	mu         sync.RWMutex
	apiKey     string
	chatModel  string
	embedModel string
	httpClient *http.Client
}

// NewGeminiClient constructs a Gemini API client.
func NewGeminiClient(apiKey, chatModel, embedModel string) *GeminiClient {
	if chatModel == "" {
		chatModel = "gemini-2.5-flash"
	}
	if embedModel == "" {
		embedModel = "gemini-embedding-001"
	}
	return &GeminiClient{
		apiKey:     strings.TrimSpace(apiKey),
		chatModel:  chatModel,
		embedModel: embedModel,
		httpClient: &http.Client{Timeout: 90 * time.Second},
	}
}

// SetCredentials updates API key and models dynamically (e.g. from Settings view).
func (c *GeminiClient) SetCredentials(apiKey, chatModel, embedModel string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.apiKey = strings.TrimSpace(apiKey)
	if chatModel != "" {
		c.chatModel = chatModel
	}
	if embedModel != "" {
		c.embedModel = embedModel
	}
}

// HasAPIKey reports whether a Gemini API key is configured.
func (c *GeminiClient) HasAPIKey() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.apiKey != ""
}

func (c *GeminiClient) snapshot() (key, chatModel, embedModel string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.apiKey, c.chatModel, c.embedModel
}

// Embed generates a vector embedding for a document chunk or query.
func (c *GeminiClient) Embed(ctx context.Context, text string, taskType string) ([]float32, error) {
	apiKey, _, embedModel := c.snapshot()
	if apiKey == "" {
		return nil, ErrMissingAPIKey
	}

	modelName := embedModel
	if !strings.HasPrefix(modelName, "models/") {
		modelName = "models/" + modelName
	}

	reqBody := map[string]any{
		"model": modelName,
		"content": map[string]any{
			"parts": []map[string]string{{"text": text}},
		},
	}
	if taskType != "" {
		reqBody["taskType"] = taskType
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/%s:embedContent", geminiBaseURL, modelName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini embed request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("gemini embed HTTP %d: %s", resp.StatusCode, extractAPIError(raw))
	}

	var parsed struct {
		Embedding struct {
			Values []float32 `json:"values"`
		} `json:"embedding"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode embedding: %w", err)
	}
	if len(parsed.Embedding.Values) == 0 {
		return nil, errors.New("empty embedding returned by Gemini")
	}
	return parsed.Embedding.Values, nil
}

// StreamDelta represents a single streamed chunk or terminal error from Gemini RAG chat.
type StreamDelta struct {
	Text string
	Done bool
	Err  error
}

// ChatTurn represents a message turn sent to Gemini.
type ChatTurn struct {
	Role string // "user" or "model"
	Text string
}

// StreamChat streams a grounded RAG answer from Gemini using SSE.
func (c *GeminiClient) StreamChat(ctx context.Context, systemPrompt string, turns []ChatTurn) (<-chan StreamDelta, error) {
	apiKey, chatModel, _ := c.snapshot()
	if apiKey == "" {
		return nil, ErrMissingAPIKey
	}

	modelName := chatModel
	if !strings.HasPrefix(modelName, "models/") {
		modelName = "models/" + modelName
	}

	contents := make([]map[string]any, 0, len(turns))
	for _, t := range turns {
		contents = append(contents, map[string]any{
			"role":  t.Role,
			"parts": []map[string]string{{"text": t.Text}},
		})
	}

	reqBody := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		},
		"contents": contents,
		"generationConfig": map[string]any{
			"temperature":     0.35,
			"maxOutputTokens": 1200,
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/%s:streamGenerateContent?alt=sse", geminiBaseURL, modelName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini stream request: %w", err)
	}

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		resp.Body.Close()
		return nil, fmt.Errorf("gemini chat HTTP %d: %s", resp.StatusCode, extractAPIError(raw))
	}

	out := make(chan StreamDelta, 32)
	go func() {
		defer close(out)
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)

		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			jsonStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if jsonStr == "" || jsonStr == "[DONE]" {
				continue
			}

			var chunk struct {
				Candidates []struct {
					Content struct {
						Parts []struct {
							Text string `json:"text"`
						} `json:"parts"`
					} `json:"content"`
				} `json:"candidates"`
			}
			if err := json.Unmarshal([]byte(jsonStr), &chunk); err != nil {
				continue
			}
			for _, cand := range chunk.Candidates {
				for _, part := range cand.Content.Parts {
					if part.Text != "" {
						select {
						case out <- StreamDelta{Text: part.Text}:
						case <-ctx.Done():
							return
						}
					}
				}
			}
		}

		if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
			out <- StreamDelta{Err: err}
			return
		}
		out <- StreamDelta{Done: true}
	}()

	return out, nil
}

// TranscribeWAV transcribes recorded WAV audio bytes cleanly into verbatim journal text.
func (c *GeminiClient) TranscribeWAV(ctx context.Context, wavBytes []byte) (string, error) {
	apiKey, chatModel, _ := c.snapshot()
	if apiKey == "" {
		return "", ErrMissingAPIKey
	}

	modelName := chatModel
	if !strings.HasPrefix(modelName, "models/") {
		modelName = "models/" + modelName
	}

	reqBody := map[string]any{
		"contents": []map[string]any{
			{
				"role": "user",
				"parts": []map[string]any{
					{
						"text": "Transcribe the spoken voice dictation verbatim with natural punctuation and capitalization. Output ONLY the transcribed words, with no commentary, prefixes, or markdown formatting. If there is only silence or background noise, output an empty string.",
					},
					{
						"inline_data": map[string]string{
							"mime_type": "audio/wav",
							"data":      base64.StdEncoding.EncodeToString(wavBytes),
						},
					},
				},
			},
		},
		"generationConfig": map[string]any{
			"temperature":     0.0,
			"maxOutputTokens": 1024,
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/%s:generateContent", geminiBaseURL, modelName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("gemini audio transcription request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("gemini transcription HTTP %d: %s", resp.StatusCode, extractAPIError(raw))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("decode transcription: %w", err)
	}

	var sb strings.Builder
	for _, cand := range parsed.Candidates {
		for _, part := range cand.Content.Parts {
			sb.WriteString(part.Text)
		}
	}
	return strings.TrimSpace(sb.String()), nil
}

func extractAPIError(raw []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err == nil && parsed.Error.Message != "" {
		return parsed.Error.Message
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}
