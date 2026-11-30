package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/afaafhariri/mind-mate/internal/crypto"
	_ "modernc.org/sqlite"
)

// Store manages the local SQLite database, optional AES-256-GCM vault cipher, and in-memory vector cache.
type Store struct {
	db     *sql.DB
	dbPath string

	vaultMu       sync.RWMutex
	vaultEnabled  bool
	vaultSalt     []byte
	vaultVerifier string
	cipher        *crypto.VaultCipher

	vecMu    sync.RWMutex
	vecCache []cachedVector
}

type cachedVector struct {
	ChunkID      int64
	JournalID    int64
	JournalTopic string
	JournalDate  int64 // Unix seconds
	MoodScore    int
	Emotion      string
	Content      string
	Embedding    []float32
	Norm         float64
}

// Open initializes or opens the local SQLite database with WAL + FTS5 + migrations.
func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	dsn := dbPath
	if dbPath != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", dbPath)
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite single-writer best practice

	// Ensure foreign keys even for :memory:
	if _, err := db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}

	if dbPath != ":memory:" {
		_ = os.Chmod(dbPath, 0o600)
	}

	s := &Store{
		db:     db,
		dbPath: dbPath,
	}

	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}

	if err := s.loadVaultMeta(); err != nil {
		db.Close()
		return nil, fmt.Errorf("load vault metadata: %w", err)
	}

	if !s.IsLocked() {
		if err := s.ReloadVectorCache(); err != nil {
			db.Close()
			return nil, fmt.Errorf("load vector cache: %w", err)
		}
	}

	return s, nil
}

// Close shuts down the database cleanly.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS journals (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		topic           TEXT    NOT NULL,
		body            TEXT    NOT NULL,
		mood_score      INTEGER NOT NULL DEFAULT 0,
		anxiety_level   INTEGER NOT NULL DEFAULT 0,
		sleep_quality   INTEGER NOT NULL DEFAULT 0,
		primary_emotion TEXT    NOT NULL DEFAULT '',
		triggers_json   TEXT    NOT NULL DEFAULT '[]',
		created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_journals_created_at ON journals(created_at DESC);

	CREATE VIRTUAL TABLE IF NOT EXISTS journals_fts USING fts5(
		topic,
		body,
		primary_emotion,
		triggers_text,
		content='journals',
		content_rowid='id'
	);

	CREATE TABLE IF NOT EXISTS journal_chunks (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		journal_id  INTEGER NOT NULL REFERENCES journals(id) ON DELETE CASCADE,
		chunk_index INTEGER NOT NULL,
		content     TEXT    NOT NULL,
		embedding   BLOB    NOT NULL,
		created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(journal_id, chunk_index)
	);

	CREATE INDEX IF NOT EXISTS idx_journal_chunks_journal_id ON journal_chunks(journal_id);

	CREATE TABLE IF NOT EXISTS vault_meta (
		id       INTEGER PRIMARY KEY CHECK (id = 1),
		enabled  INTEGER NOT NULL DEFAULT 0,
		salt     TEXT    NOT NULL DEFAULT '',
		verifier TEXT    NOT NULL DEFAULT ''
	);
	`

	_, err := s.db.Exec(schema)
	return err
}
