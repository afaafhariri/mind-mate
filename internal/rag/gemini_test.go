package rag

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func mockResponse(status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestStreamChatFallbackOnBusy503(t *testing.T) {
	var hitPaths []string
	client := NewGeminiClient("test-key", "gemini-3.8-flash", "gemini-embedding-001")
	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hitPaths = append(hitPaths, r.URL.Path)
			if strings.Contains(r.URL.Path, "gemini-3.8-flash") {
				return mockResponse(http.StatusServiceUnavailable, "application/json", `{"error":{"message":"model overloaded"}}`), nil
			}
			return mockResponse(
				http.StatusOK,
				"text/event-stream",
				"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hello from fallback\"}]}}]}\n\n",
			), nil
		}),
	}

	ch, err := client.StreamChat(context.Background(), "sys", []ChatTurn{{Role: "user", Text: "hi"}})
	if err != nil {
		t.Fatalf("expected fallback to succeed, got err: %v", err)
	}

	var got strings.Builder
	for d := range ch {
		if d.Err != nil {
			t.Fatalf("unexpected stream error: %v", d.Err)
		}
		got.WriteString(d.Text)
	}

	if got.String() != "Hello from fallback" {
		t.Fatalf("expected fallback text, got %q", got.String())
	}
	if len(hitPaths) != 2 {
		t.Fatalf("expected 2 requests (primary 503 + fallback 200), got %d: %v", len(hitPaths), hitPaths)
	}
}

func TestTranscribeWAVFallbackOnRateLimit429(t *testing.T) {
	attempts := 0
	client := NewGeminiClient("test-key", "gemini-3.5-flash-lite", "gemini-embedding-001")
	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempts++
			if attempts == 1 {
				return mockResponse(http.StatusTooManyRequests, "application/json", `{"error":{"message":"rate limited"}}`), nil
			}
			return mockResponse(
				http.StatusOK,
				"application/json",
				`{"candidates":[{"content":{"parts":[{"text":"Feeling calm today."}]}}]}`,
			), nil
		}),
	}

	txt, err := client.TranscribeWAV(context.Background(), []byte("RIFFmockwav"))
	if err != nil {
		t.Fatalf("expected transcription fallback to succeed, got: %v", err)
	}
	if txt != "Feeling calm today." {
		t.Fatalf("unexpected transcription: %q", txt)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts)
	}
}

func TestNonRetryable401DoesNotFallback(t *testing.T) {
	attempts := 0
	client := NewGeminiClient("bad-key", "gemini-3.5-flash-lite", "gemini-embedding-001")
	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempts++
			return mockResponse(http.StatusUnauthorized, "application/json", `{"error":{"message":"invalid API key"}}`), nil
		}),
	}

	_, err := client.StreamChat(context.Background(), "sys", []ChatTurn{{Role: "user", Text: "hi"}})
	if err == nil {
		t.Fatalf("expected 401 error")
	}
	if attempts != 1 {
		t.Fatalf("expected immediate stop on 401 (1 attempt), got %d", attempts)
	}
}
