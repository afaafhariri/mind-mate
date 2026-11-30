package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afaafhariri/mind-mate/internal/crypto"
	"github.com/afaafhariri/mind-mate/internal/domain"
)

func TestVaultEnableUnlockSearchAndDisable(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "vault.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	j := &domain.Journal{
		Topic:          "Private Midnight Note",
		Body:           "Contains a unique-secret-phrase about mental clarity.",
		MoodScore:      8,
		AnxietyLevel:   2,
		SleepQuality:   8,
		PrimaryEmotion: "calm",
		Triggers:       []string{"rest", "nature"},
	}
	if err := st.CreateJournal(j); err != nil {
		t.Fatalf("create journal: %v", err)
	}
	if err := st.ReplaceJournalChunks(j.ID, []domain.JournalChunk{
		{Content: j.Body, Embedding: []float32{0.8, 0.2, 0.0}},
	}); err != nil {
		t.Fatalf("replace chunks: %v", err)
	}

	// Enable at-rest encryption
	if err := st.EnableEncryption("calm-secret-123"); err != nil {
		t.Fatalf("enable encryption: %v", err)
	}
	if !st.IsEncrypted() || st.IsLocked() {
		t.Fatalf("expected encrypted & unlocked immediately after enabling")
	}

	// Verify raw SQLite rows on disk hold ciphertext, never plaintext!
	var rawTopic, rawBody, rawChunk string
	if err := st.db.QueryRow(`SELECT topic, body FROM journals WHERE id = ?`, j.ID).Scan(&rawTopic, &rawBody); err != nil {
		t.Fatalf("read raw journal: %v", err)
	}
	if !strings.HasPrefix(rawTopic, crypto.EncPrefix) || strings.Contains(rawBody, "unique-secret-phrase") {
		t.Fatalf("expected encrypted columns on disk, got topic=%q body=%q", rawTopic, rawBody)
	}
	if err := st.db.QueryRow(`SELECT content FROM journal_chunks WHERE journal_id = ?`, j.ID).Scan(&rawChunk); err != nil {
		t.Fatalf("read raw chunk: %v", err)
	}
	if !strings.HasPrefix(rawChunk, crypto.EncPrefix) || strings.Contains(rawChunk, "unique-secret-phrase") {
		t.Fatalf("expected encrypted RAG chunk on disk, got %q", rawChunk)
	}

	// Verify FTS5 plaintext table was wiped
	var ftsHits int
	_ = st.db.QueryRow(`SELECT COUNT(*) FROM journals_fts WHERE journals_fts MATCH '"clarity"'`).Scan(&ftsHits)
	if ftsHits != 0 {
		t.Fatalf("expected 0 plaintext FTS5 rows after enabling encryption, got %d", ftsHits)
	}
	_ = st.Close()

	// Reopen DB from disk -> must start locked!
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer st2.Close()

	if !st2.IsEncrypted() || !st2.IsLocked() {
		t.Fatalf("expected reopened encrypted DB to start locked")
	}
	if _, err := st2.ListJournals(domain.SortNewest, ""); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked before unlock, got %v", err)
	}

	// Wrong passphrase fails cleanly
	if err := st2.Unlock("wrong-pass"); !errors.Is(err, crypto.ErrWrongPassphrase) {
		t.Fatalf("expected ErrWrongPassphrase, got %v", err)
	}

	// Correct passphrase unlocks & enables decrypted search + Hybrid RAG
	if err := st2.Unlock("calm-secret-123"); err != nil {
		t.Fatalf("unlock failed: %v", err)
	}
	if st2.IsLocked() {
		t.Fatalf("expected unlocked after valid passphrase")
	}

	list, err := st2.ListJournals(domain.SortNewest, "unique-secret-phrase")
	if err != nil || len(list) != 1 || list[0].Topic != "Private Midnight Note" {
		t.Fatalf("expected decrypted search match, got len=%d err=%v", len(list), err)
	}

	ragHits, err := st2.HybridSearch("mental clarity", []float32{0.8, 0.2, 0.0}, 3)
	if err != nil || len(ragHits) != 1 || ragHits[0].JournalID != j.ID {
		t.Fatalf("expected decrypted HybridSearch hit, got %+v (err=%v)", ragHits, err)
	}

	// Disable encryption -> decrypts back to plaintext & rebuilds FTS5
	if err := st2.DisableEncryption("calm-secret-123"); err != nil {
		t.Fatalf("disable encryption: %v", err)
	}
	if st2.IsEncrypted() || st2.IsLocked() {
		t.Fatalf("expected unencrypted after DisableEncryption")
	}
	if err := st2.db.QueryRow(`SELECT topic FROM journals WHERE id = ?`, j.ID).Scan(&rawTopic); err != nil {
		t.Fatalf("read decrypted topic: %v", err)
	}
	if rawTopic != "Private Midnight Note" {
		t.Fatalf("expected plaintext topic after disabling encryption, got %q", rawTopic)
	}
}
