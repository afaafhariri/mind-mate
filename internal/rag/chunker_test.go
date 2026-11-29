package rag

import (
	"strings"
	"testing"
)

func TestChunkJournalShortAndLong(t *testing.T) {
	short := ChunkJournal("Quiet Evening", "Drank chamomile tea and read a chapter.")
	if len(short) != 1 {
		t.Fatalf("expected 1 chunk for short entry, got %d", len(short))
	}
	if !strings.Contains(short[0], "Topic: Quiet Evening") {
		t.Fatalf("expected topic prefix in chunk, got %q", short[0])
	}

	para := strings.Repeat("Reflecting on mindful habits and calm breathing today. ", 15)
	longBody := para + "\n\n" + para + "\n\n" + para
	chunks := ChunkJournal("Deep Reflection", longBody)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple overlapping chunks for long entry, got %d", len(chunks))
	}
	for i, ch := range chunks {
		if !strings.HasPrefix(ch, "Topic: Deep Reflection\n") {
			t.Fatalf("chunk %d missing topic header: %q", i, ch)
		}
	}
}
