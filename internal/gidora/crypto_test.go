package gidora

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestParseKey(t *testing.T) {
	t.Parallel()
	var want [32]byte
	for i := range want {
		want[i] = byte(i + 1)
	}
	for name, raw := range map[string]string{
		"hex":        hex.EncodeToString(want[:]),
		"std-b64":    base64.StdEncoding.EncodeToString(want[:]),
		"raw-b64":    base64.RawStdEncoding.EncodeToString(want[:]),
		"url-b64":    base64.URLEncoding.EncodeToString(want[:]),
		"raw-url":    base64.RawURLEncoding.EncodeToString(want[:]),
		"whitespace": "  " + hex.EncodeToString(want[:]) + "\n",
	} {
		got, err := ParseKey(raw)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if got != want {
			t.Fatalf("%s: got %x, want %x", name, got, want)
		}
	}
	for _, bad := range []string{"", "short", "zzzz", hex.EncodeToString(want[:16]), base64.StdEncoding.EncodeToString(want[:31])} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("ParseKey(%q) succeeded, want error", bad)
		}
	}
}

func TestSealOpen(t *testing.T) {
	t.Parallel()
	var key, wrongKey [32]byte
	for i := range key {
		key[i] = byte(i)
		wrongKey[i] = byte(255 - i)
	}
	secret := []byte("refresh-token-value-12345")

	ct1, err := seal(key, secret)
	if err != nil {
		t.Fatalf("seal 1: %v", err)
	}
	ct2, err := seal(key, secret)
	if err != nil {
		t.Fatalf("seal 2: %v", err)
	}
	if bytes.Equal(ct1, ct2) {
		t.Fatal("two seals of the same plaintext produced identical ciphertext (nonce reuse)")
	}
	if bytes.Contains(ct1, secret) {
		t.Fatal("ciphertext contains plaintext")
	}

	got, err := open(key, ct1)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(got, secret) {
		t.Fatalf("open = %q, want %q", got, secret)
	}

	// Wrong key must fail.
	if _, err := open(wrongKey, ct1); err == nil {
		t.Error("open with wrong key succeeded")
	}

	// Tampering with any byte must fail.
	tampered := bytes.Clone(ct1)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := open(key, tampered); err == nil {
		t.Error("open with tampered ciphertext succeeded")
	}

	// Truncated ciphertext must fail.
	if _, err := open(key, ct1[:10]); err == nil {
		t.Error("open with truncated ciphertext succeeded")
	}
}
