package rag

import (
	"context"
	"fmt"
	"strings"

	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/store"
)

const ragSystemPrompt = `You are Mind Mate, a calm, grounded personal journaling RAG companion.
Answer the user's question ONLY using the retrieved journal excerpts provided in the context below.
Guidelines:
- Cite supporting journal entries inline using bracketed numbers like [1], [2].
- Be warm, clear, concise, and reflective.
- If the retrieved journal entries do not contain the answer, honestly say you don't see that in their recorded journals yet.
- Never fabricate dates, events, or emotions not present in the excerpts.
- Safety: Never encourage or validate self-harm or suicidal thoughts; respond with genuine empathy and gently encourage speaking with a trusted person or crisis support line.`

// Service orchestrates RAG indexing and grounded hybrid retrieval + streaming Q&A.
type Service struct {
	store  *store.Store
	gemini *GeminiClient
}

// NewService constructs a RAG service backed by SQLite vector storage and Gemini.
func NewService(st *store.Store, gemini *GeminiClient) *Service {
	return &Service{
		store:  st,
		gemini: gemini,
	}
}

// IsReady returns true when Gemini API key is configured.
func (s *Service) IsReady() bool {
	return s.gemini != nil && s.gemini.HasAPIKey()
}

// IndexJournal chunks and embeds a single journal entry into SQLite.
func (s *Service) IndexJournal(ctx context.Context, j *domain.Journal) error {
	if !s.IsReady() || j == nil {
		return nil
	}
	texts := ChunkJournal(j.Topic, j.Body)
	if len(texts) == 0 {
		return nil
	}

	chunks := make([]domain.JournalChunk, 0, len(texts))
	for i, text := range texts {
		vec, err := s.gemini.Embed(ctx, text, "RETRIEVAL_DOCUMENT")
		if err != nil {
			return fmt.Errorf("embed chunk %d: %w", i, err)
		}
		chunks = append(chunks, domain.JournalChunk{
			JournalID:  j.ID,
			ChunkIndex: i,
			Content:    text,
			Embedding:  vec,
		})
	}
	return s.store.ReplaceJournalChunks(j.ID, chunks)
}

// ReindexMissing embeds any journals that don't yet have vector chunks.
func (s *Service) ReindexMissing(ctx context.Context) (int, error) {
	if !s.IsReady() {
		return 0, nil
	}
	ids, err := s.store.UnindexedJournalIDs()
	if err != nil {
		return 0, err
	}
	indexed := 0
	for _, id := range ids {
		select {
		case <-ctx.Done():
			return indexed, ctx.Err()
		default:
		}
		j, err := s.store.GetJournal(id)
		if err != nil || j == nil {
			continue
		}
		if err := s.IndexJournal(ctx, j); err != nil {
			return indexed, err
		}
		indexed++
	}
	return indexed, nil
}

// QueryResult bundles the retrieved citations and the live response token stream.
type QueryResult struct {
	Citations []domain.Citation
	Stream    <-chan StreamDelta
}

// AskStream runs hybrid vector+FTS5 retrieval and streams a grounded Gemini response.
func (s *Service) AskStream(ctx context.Context, query string, history []domain.ChatMessage) (*QueryResult, error) {
	if !s.IsReady() {
		return nil, ErrMissingAPIKey
	}

	// Best-effort query embedding (if embedding fails transiently, FTS5 hybrid fallback still retrieves context).
	qVec, _ := s.gemini.Embed(ctx, query, "RETRIEVAL_QUERY")

	retrieved, err := s.store.HybridSearch(query, qVec, 6)
	if err != nil {
		return nil, fmt.Errorf("retrieve context: %w", err)
	}

	citations := make([]domain.Citation, 0, len(retrieved))
	var ctxBuilder strings.Builder
	if len(retrieved) == 0 {
		ctxBuilder.WriteString("(No journal entries recorded yet.)")
	} else {
		for i, ch := range retrieved {
			idx := i + 1
			dateStr := ch.JournalDate.Local().Format("2006-01-02")
			snippet := strings.ReplaceAll(strings.TrimSpace(ch.Content), "\n", " ")
			if len(snippet) > 90 {
				snippet = snippet[:90] + "..."
			}
			citations = append(citations, domain.Citation{
				Index:     idx,
				JournalID: ch.JournalID,
				Topic:     ch.JournalTopic,
				Date:      dateStr,
				Snippet:   snippet,
			})

			meta := fmt.Sprintf("[%d] Date: %s | Topic: %s", idx, dateStr, ch.JournalTopic)
			if ch.MoodScore > 0 {
				meta += fmt.Sprintf(" | Mood: %d/10", ch.MoodScore)
			}
			if ch.Emotion != "" {
				meta += fmt.Sprintf(" | Emotion: %s", ch.Emotion)
			}
			ctxBuilder.WriteString(meta + "\n")
			ctxBuilder.WriteString(ch.Content + "\n\n")
		}
	}

	// Include recent conversation turns (last 4 messages) for follow-up continuity.
	var turns []ChatTurn
	start := 0
	if len(history) > 4 {
		start = len(history) - 4
	}
	for _, m := range history[start:] {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		turns = append(turns, ChatTurn{Role: role, Text: m.Content})
	}

	augmentedUserPrompt := fmt.Sprintf("Retrieved Journal Context:\n%s\nUser Question: %s", ctxBuilder.String(), query)
	turns = append(turns, ChatTurn{Role: "user", Text: augmentedUserPrompt})

	stream, err := s.gemini.StreamChat(ctx, ragSystemPrompt, turns)
	if err != nil {
		return nil, err
	}

	return &QueryResult{
		Citations: citations,
		Stream:    stream,
	}, nil
}
