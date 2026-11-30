package crypto

import (
	"errors"
	"strings"
	"testing"
)

func TestVaultCipherRoundTripAndVerification(t *testing.T) {
	salt, err := GenerateSalt()
	if err != nil {
		t.Fatalf("generate salt: %v", err)
	}

	vc, err := DeriveCipher("my-secret-passphrase", salt)
	if err != nil {
		t.Fatalf("derive cipher: %v", err)
	}

	verifier, err := vc.CreateVerifier()
	if err != nil {
		t.Fatalf("create verifier: %v", err)
	}
	if err := vc.Verify(verifier); err != nil {
		t.Fatalf("expected correct passphrase to verify: %v", err)
	}

	// Wrong passphrase must fail verification and decryption
	wrong, err := DeriveCipher("wrong-passphrase", salt)
	if err != nil {
		t.Fatalf("derive wrong cipher: %v", err)
	}
	if err := wrong.Verify(verifier); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("expected ErrWrongPassphrase, got %v", err)
	}

	msg := "Deeply personal daily journal entry about calm reflection."
	enc, err := vc.Encrypt(msg)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !strings.HasPrefix(enc, EncPrefix) || strings.Contains(enc, "personal") {
		t.Fatalf("expected opaque encrypted envelope, got %q", enc)
	}

	dec, err := vc.Decrypt(enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if dec != msg {
		t.Fatalf("round-trip mismatch: got %q, want %q", dec, msg)
	}

	if _, err := wrong.Decrypt(enc); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("expected wrong cipher to reject ciphertext, got %v", err)
	}

	// Plaintext legacy values pass through untouched
	legacy, err := vc.Decrypt("plain legacy text")
	if err != nil || legacy != "plain legacy text" {
		t.Fatalf("expected legacy plaintext passthrough, got %q (err=%v)", legacy, err)
	}
}
