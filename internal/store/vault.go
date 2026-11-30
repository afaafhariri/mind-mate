package store

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/afaafhariri/mind-mate/internal/crypto"
)

// ErrVaultLocked is returned when data access is attempted before unlocking an encrypted vault.
var ErrVaultLocked = errors.New("journal vault is locked — enter your passphrase to unlock")

func (s *Store) loadVaultMeta() error {
	var enabled int
	var saltB64, verifier string
	err := s.db.QueryRow(`SELECT enabled, salt, verifier FROM vault_meta WHERE id = 1`).
		Scan(&enabled, &saltB64, &verifier)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	s.vaultEnabled = enabled == 1
	s.vaultVerifier = verifier
	if saltB64 != "" {
		salt, decErr := base64.StdEncoding.DecodeString(saltB64)
		if decErr != nil {
			return fmt.Errorf("decode vault salt: %w", decErr)
		}
		s.vaultSalt = salt
	}
	return nil
}

// IsEncrypted reports whether at-rest encryption is enabled for this database.
func (s *Store) IsEncrypted() bool {
	s.vaultMu.RLock()
	defer s.vaultMu.RUnlock()
	return s.vaultEnabled
}

// IsLocked reports whether the vault requires a passphrase before reading/writing journals.
func (s *Store) IsLocked() bool {
	s.vaultMu.RLock()
	defer s.vaultMu.RUnlock()
	return s.vaultEnabled && s.cipher == nil
}

func (s *Store) activeCipher() (*crypto.VaultCipher, bool, error) {
	s.vaultMu.RLock()
	defer s.vaultMu.RUnlock()
	if s.vaultEnabled && s.cipher == nil {
		return nil, true, ErrVaultLocked
	}
	return s.cipher, s.vaultEnabled, nil
}

func (s *Store) encryptField(plain string) (string, error) {
	vc, _, err := s.activeCipher()
	if err != nil {
		return "", err
	}
	if vc == nil {
		return plain, nil
	}
	return vc.Encrypt(plain)
}

func (s *Store) decryptField(raw string) (string, error) {
	vc, _, err := s.activeCipher()
	if err != nil {
		return "", err
	}
	if vc == nil {
		return raw, nil
	}
	return vc.Decrypt(raw)
}

// Unlock derives the vault key from passphrase, verifies it, and loads decrypted RAG vectors into RAM.
func (s *Store) Unlock(passphrase string) error {
	s.vaultMu.RLock()
	enabled := s.vaultEnabled
	salt := s.vaultSalt
	verifier := s.vaultVerifier
	s.vaultMu.RUnlock()

	if !enabled {
		return nil
	}

	vc, err := crypto.DeriveCipher(passphrase, salt)
	if err != nil {
		return err
	}
	if err := vc.Verify(verifier); err != nil {
		return err
	}

	s.vaultMu.Lock()
	s.cipher = vc
	s.vaultMu.Unlock()

	return s.ReloadVectorCache()
}

// EnableEncryption encrypts all existing journals & RAG chunks in place and wipes plaintext FTS5 rows.
func (s *Store) EnableEncryption(passphrase string) error {
	if len(strings.TrimSpace(passphrase)) < 4 {
		return errors.New("passphrase must be at least 4 characters")
	}
	if s.IsEncrypted() {
		return errors.New("encryption is already enabled")
	}

	salt, err := crypto.GenerateSalt()
	if err != nil {
		return err
	}
	vc, err := crypto.DeriveCipher(passphrase, salt)
	if err != nil {
		return err
	}
	verifier, err := vc.CreateVerifier()
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Re-encrypt all journal rows.
	type jRow struct {
		id                                  int64
		topic, body, emotion, triggersJSON string
	}
	rows, err := tx.Query(`SELECT id, topic, body, primary_emotion, triggers_json FROM journals`)
	if err != nil {
		return err
	}
	var allJournals []jRow
	for rows.Next() {
		var r jRow
		if err := rows.Scan(&r.id, &r.topic, &r.body, &r.emotion, &r.triggersJSON); err != nil {
			rows.Close()
			return err
		}
		allJournals = append(allJournals, r)
	}
	rows.Close()

	for _, r := range allJournals {
		encTopic, err := vc.Encrypt(r.topic)
		if err != nil {
			return err
		}
		encBody, err := vc.Encrypt(r.body)
		if err != nil {
			return err
		}
		encEmo, err := vc.Encrypt(r.emotion)
		if err != nil {
			return err
		}
		encTrigs, err := vc.Encrypt(r.triggersJSON)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`
			UPDATE journals SET topic = ?, body = ?, primary_emotion = ?, triggers_json = ? WHERE id = ?
		`, encTopic, encBody, encEmo, encTrigs, r.id); err != nil {
			return fmt.Errorf("encrypt journal %d: %w", r.id, err)
		}
	}

	// 2. Re-encrypt all RAG chunk texts.
	type cRow struct {
		id      int64
		content string
	}
	cRows, err := tx.Query(`SELECT id, content FROM journal_chunks`)
	if err != nil {
		return err
	}
	var allChunks []cRow
	for cRows.Next() {
		var cr cRow
		if err := cRows.Scan(&cr.id, &cr.content); err != nil {
			cRows.Close()
			return err
		}
		allChunks = append(allChunks, cr)
	}
	cRows.Close()

	for _, cr := range allChunks {
		encContent, err := vc.Encrypt(cr.content)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE journal_chunks SET content = ? WHERE id = ?`, encContent, cr.id); err != nil {
			return fmt.Errorf("encrypt chunk %d: %w", cr.id, err)
		}
	}

	// 3. Wipe plaintext FTS5 index so zero unencrypted journal text remains on disk.
	if _, err := tx.Exec(`INSERT INTO journals_fts(journals_fts) VALUES('delete-all')`); err != nil {
		return fmt.Errorf("wipe fts5 plaintext: %w", err)
	}

	// 4. Persist vault metadata (salt + verifier, never key/passphrase).
	saltB64 := base64.StdEncoding.EncodeToString(salt)
	if _, err := tx.Exec(`
		INSERT INTO vault_meta (id, enabled, salt, verifier) VALUES (1, 1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET enabled = 1, salt = excluded.salt, verifier = excluded.verifier
	`, saltB64, verifier); err != nil {
		return fmt.Errorf("save vault_meta: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	s.vaultMu.Lock()
	s.vaultEnabled = true
	s.vaultSalt = salt
	s.vaultVerifier = verifier
	s.cipher = vc
	s.vaultMu.Unlock()

	return s.ReloadVectorCache()
}

// DisableEncryption verifies passphrase, decrypts all stored entries back to plaintext, and rebuilds FTS5.
func (s *Store) DisableEncryption(passphrase string) error {
	s.vaultMu.RLock()
	enabled := s.vaultEnabled
	salt := s.vaultSalt
	verifier := s.vaultVerifier
	s.vaultMu.RUnlock()

	if !enabled {
		return errors.New("encryption is not enabled")
	}

	vc, err := crypto.DeriveCipher(passphrase, salt)
	if err != nil {
		return err
	}
	if err := vc.Verify(verifier); err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Decrypt all journal rows and rebuild FTS5.
	type jRow struct {
		id                                  int64
		topic, body, emotion, triggersJSON string
	}
	rows, err := tx.Query(`SELECT id, topic, body, primary_emotion, triggers_json FROM journals`)
	if err != nil {
		return err
	}
	var allJournals []jRow
	for rows.Next() {
		var r jRow
		if err := rows.Scan(&r.id, &r.topic, &r.body, &r.emotion, &r.triggersJSON); err != nil {
			rows.Close()
			return err
		}
		allJournals = append(allJournals, r)
	}
	rows.Close()

	_, _ = tx.Exec(`INSERT INTO journals_fts(journals_fts) VALUES('delete-all')`)

	for _, r := range allJournals {
		decTopic, err := vc.Decrypt(r.topic)
		if err != nil {
			return err
		}
		decBody, err := vc.Decrypt(r.body)
		if err != nil {
			return err
		}
		decEmo, err := vc.Decrypt(r.emotion)
		if err != nil {
			return err
		}
		decTrigs, err := vc.Decrypt(r.triggersJSON)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`
			UPDATE journals SET topic = ?, body = ?, primary_emotion = ?, triggers_json = ? WHERE id = ?
		`, decTopic, decBody, decEmo, decTrigs, r.id); err != nil {
			return err
		}
		trigs := unmarshalTriggers(decTrigs)
		if _, err := tx.Exec(`
			INSERT INTO journals_fts (rowid, topic, body, primary_emotion, triggers_text)
			VALUES (?, ?, ?, ?, ?)
		`, r.id, decTopic, decBody, decEmo, strings.Join(trigs, " ")); err != nil {
			return err
		}
	}

	// 2. Decrypt all RAG chunk rows.
	type cRow struct {
		id      int64
		content string
	}
	cRows, err := tx.Query(`SELECT id, content FROM journal_chunks`)
	if err != nil {
		return err
	}
	var allChunks []cRow
	for cRows.Next() {
		var cr cRow
		if err := cRows.Scan(&cr.id, &cr.content); err != nil {
			cRows.Close()
			return err
		}
		allChunks = append(allChunks, cr)
	}
	cRows.Close()

	for _, cr := range allChunks {
		decContent, err := vc.Decrypt(cr.content)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE journal_chunks SET content = ? WHERE id = ?`, decContent, cr.id); err != nil {
			return err
		}
	}

	// 3. Clear vault_meta.
	if _, err := tx.Exec(`
		INSERT INTO vault_meta (id, enabled, salt, verifier) VALUES (1, 0, '', '')
		ON CONFLICT(id) DO UPDATE SET enabled = 0, salt = '', verifier = ''
	`); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	s.vaultMu.Lock()
	s.vaultEnabled = false
	s.vaultSalt = nil
	s.vaultVerifier = ""
	s.cipher = nil
	s.vaultMu.Unlock()

	return s.ReloadVectorCache()
}
