package store

import (
	"testing"
	"time"

	"github.com/afaafhariri/mind-mate/internal/domain"
)

func TestStoreCRUDAndHybridRAGSearch(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open memory sqlite: %v", err)
	}
	defer st.Close()

	now := time.Now().UTC()

	j1 := &domain.Journal{
		Topic:          "Morning Forest Walk",
		Body:           "Walked in the quiet pine forest for an hour and felt deeply grounded and peaceful.",
		MoodScore:      9,
		AnxietyLevel:   2,
		SleepQuality:   8,
		PrimaryEmotion: "calm",
		Triggers:       []string{"nature", "exercise"},
		CreatedAt:      now.AddDate(0, 0, -1),
	}
	j2 := &domain.Journal{
		Topic:          "Late Release Crunch",
		Body:           "Stayed up debugging a production incident until 2am. Exhausted and stressed.",
		MoodScore:      4,
		AnxietyLevel:   8,
		SleepQuality:   4,
		PrimaryEmotion: "stressed",
		Triggers:       []string{"work", "sleep"},
		CreatedAt:      now,
	}

	if err := st.CreateJournal(j1); err != nil {
		t.Fatalf("create j1: %v", err)
	}
	if err := st.CreateJournal(j2); err != nil {
		t.Fatalf("create j2: %v", err)
	}

	// Verify list & filter
	list, err := st.ListJournals(domain.SortNewest, "")
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 journals, got %d (err=%v)", len(list), err)
	}
	if list[0].ID != j2.ID {
		t.Fatalf("expected newest journal first, got ID=%d", list[0].ID)
	}

	filtered, err := st.ListJournals(domain.SortNewest, "forest")
	if err != nil || len(filtered) != 1 || filtered[0].ID != j1.ID {
		t.Fatalf("expected 1 filtered journal matching 'forest', got %d (err=%v)", len(filtered), err)
	}

	// Verify vector chunk indexing & Hybrid RRF search
	if err := st.ReplaceJournalChunks(j1.ID, []domain.JournalChunk{
		{Content: j1.Body, Embedding: []float32{0.95, 0.05, 0.0}},
	}); err != nil {
		t.Fatalf("index j1 chunks: %v", err)
	}
	if err := st.ReplaceJournalChunks(j2.ID, []domain.JournalChunk{
		{Content: j2.Body, Embedding: []float32{0.05, 0.95, 0.0}},
	}); err != nil {
		t.Fatalf("index j2 chunks: %v", err)
	}

	if got := st.IndexedChunkCount(); got != 2 {
		t.Fatalf("expected 2 indexed chunks, got %d", got)
	}

	results, err := st.HybridSearch("peaceful pine forest", []float32{0.92, 0.08, 0.0}, 2)
	if err != nil {
		t.Fatalf("hybrid search failed: %v", err)
	}
	if len(results) == 0 || results[0].JournalID != j1.ID {
		t.Fatalf("expected j1 as top hybrid result, got %+v", results)
	}

	// Verify deterministic analytics (streak + averages)
	summary, err := st.ComputeAnalytics(30)
	if err != nil {
		t.Fatalf("compute analytics: %v", err)
	}
	if summary.TotalJournals != 2 {
		t.Fatalf("expected TotalJournals=2, got %d", summary.TotalJournals)
	}
	if summary.CurrentStreak != 2 {
		t.Fatalf("expected CurrentStreak=2, got %d", summary.CurrentStreak)
	}
	if summary.AvgMood != 6.5 {
		t.Fatalf("expected AvgMood=6.5, got %.1f", summary.AvgMood)
	}

	// Verify Update + Delete cascade
	j2.Topic = "Late Release Crunch (Resolved)"
	if err := st.UpdateJournal(j2); err != nil {
		t.Fatalf("update j2: %v", err)
	}
	if err := st.DeleteJournal(j2.ID); err != nil {
		t.Fatalf("delete j2: %v", err)
	}
	if got := st.IndexedChunkCount(); got != 1 {
		t.Fatalf("expected 1 indexed chunk after delete, got %d", got)
	}
}
