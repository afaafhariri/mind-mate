package voice

import (
	"context"

	"github.com/afaafhariri/mind-mate/internal/rag"
)

// Transcriber converts recorded WAV audio into clean text.
type Transcriber interface {
	Transcribe(ctx context.Context, wavBytes []byte) (string, error)
}

// GeminiTranscriber uses the user's Gemini API key for fast, zero-download voice dictation.
type GeminiTranscriber struct {
	client *rag.GeminiClient
}

// NewGeminiTranscriber creates a Gemini-backed audio transcriber.
func NewGeminiTranscriber(client *rag.GeminiClient) *GeminiTranscriber {
	return &GeminiTranscriber{client: client}
}

// Transcribe sends recorded WAV audio to Gemini and returns verbatim transcribed text.
func (t *GeminiTranscriber) Transcribe(ctx context.Context, wavBytes []byte) (string, error) {
	return t.client.TranscribeWAV(ctx, wavBytes)
}
