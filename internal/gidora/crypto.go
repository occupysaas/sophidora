// Package gidora connects each Sophidora user to a configured Gidora server
// using OAuth 2.0 Authorization Code + PKCE so pages show live issue details
// and JQL search tables strictly under the viewer's own Gidora permissions.
package gidora

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"strings"
)

const keyBytes = 32

// ParseKey decodes a 32-byte encryption key given as 64 hexadecimal digits or
// standard/URL base64 (with or without padding).
func ParseKey(raw string) ([keyBytes]byte, error) {
	var key [keyBytes]byte
	text := strings.TrimSpace(raw)
	if text == "" {
		return key, errors.New("SOPHIDORA_GIDORA_TOKEN_KEY is empty")
	}
	if len(text) == keyBytes*2 {
		if decoded, err := hex.DecodeString(text); err == nil && len(decoded) == keyBytes {
			copy(key[:], decoded)
			return key, nil
		}
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if decoded, err := enc.DecodeString(text); err == nil && len(decoded) == keyBytes {
			copy(key[:], decoded)
			return key, nil
		}
	}
	return key, errors.New("SOPHIDORA_GIDORA_TOKEN_KEY must be 32 bytes in hex or base64")
}

// seal encrypts plaintext with AES-256-GCM using a fresh 12-byte random nonce
// prefixed to the ciphertext.
func seal(key [keyBytes]byte, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plaintext, nil), nil
}

// open decrypts a ciphertext created by seal.
func open(key [keyBytes]byte, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < aead.NonceSize()+aead.Overhead() {
		return nil, errors.New("ciphertext is too short")
	}
	nonce, body := ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():]
	return aead.Open(nil, nonce, body, nil)
}
