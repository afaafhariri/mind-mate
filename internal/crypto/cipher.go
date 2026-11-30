package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const (
	// EncPrefix identifies AES-256-GCM encrypted strings stored in SQLite.
	EncPrefix = "enc:v1:"

	// PBKDF2Iterations follows OWASP 2024+ recommendations for PBKDF2-HMAC-SHA256.
	PBKDF2Iterations = 310_000
	keyLen           = 32 // AES-256
	saltLen          = 16
	verifierToken    = "mindmate-vault-v1-verified"
)

// ErrWrongPassphrase is returned when passphrase verification or GCM tag authentication fails.
var ErrWrongPassphrase = errors.New("incorrect passphrase")

// VaultCipher holds an in-memory AES-256-GCM AEAD instance derived from the user's passphrase.
type VaultCipher struct {
	aead cipher.AEAD
}

// GenerateSalt creates a cryptographically secure random 16-byte salt.
func GenerateSalt() ([]byte, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	return salt, nil
}

// DeriveCipher derives an AES-256-GCM VaultCipher from a passphrase and salt.
func DeriveCipher(passphrase string, salt []byte) (*VaultCipher, error) {
	if len(passphrase) == 0 {
		return nil, errors.New("passphrase cannot be empty")
	}
	if len(salt) < 8 {
		return nil, errors.New("invalid salt length")
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, PBKDF2Iterations, keyLen)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("init aes: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}
	return &VaultCipher{aead: aead}, nil
}

// CreateVerifier encrypts a known verification string to validate future unlocks without storing the key.
func (v *VaultCipher) CreateVerifier() (string, error) {
	return v.Encrypt(verifierToken)
}

// Verify checks whether this cipher matches a previously stored verifier.
func (v *VaultCipher) Verify(verifier string) error {
	plain, err := v.Decrypt(verifier)
	if err != nil || plain != verifierToken {
		return ErrWrongPassphrase
	}
	return nil
}

// Encrypt encrypts plaintext into an "enc:v1:<base64(nonce||ciphertext)>" string.
func (v *VaultCipher) Encrypt(plaintext string) (string, error) {
	if v == nil || v.aead == nil {
		return plaintext, nil
	}
	if strings.HasPrefix(plaintext, EncPrefix) {
		return plaintext, nil
	}
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := v.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return EncPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts an "enc:v1:..." string. Unprefixed legacy plaintext passes through unchanged.
func (v *VaultCipher) Decrypt(raw string) (string, error) {
	if !strings.HasPrefix(raw, EncPrefix) {
		return raw, nil
	}
	if v == nil || v.aead == nil {
		return "", ErrWrongPassphrase
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(raw, EncPrefix))
	if err != nil {
		return "", ErrWrongPassphrase
	}
	ns := v.aead.NonceSize()
	if len(data) < ns {
		return "", ErrWrongPassphrase
	}
	plain, err := v.aead.Open(nil, data[:ns], data[ns:], nil)
	if err != nil {
		return "", ErrWrongPassphrase
	}
	return string(plain), nil
}
