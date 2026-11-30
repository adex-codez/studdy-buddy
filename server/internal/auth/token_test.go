package auth

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestNewSessionToken(t *testing.T) {
	token, digest, err := NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken() error = %v", err)
	}

	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("token is not base64url: %v", err)
	}
	if len(raw) != SessionTokenBytes {
		t.Fatalf("token entropy = %d bytes, want %d", len(raw), SessionTokenBytes)
	}
	if !bytes.Equal(digest, HashSessionToken(token)) {
		t.Fatal("returned digest does not match HashSessionToken(token)")
	}
	if len(digest) != 32 {
		t.Fatalf("digest length = %d, want 32", len(digest))
	}
}

func TestNewSessionTokenIsUnique(t *testing.T) {
	seen := make(map[string]bool, 100)

	for range 100 {
		token, _, err := NewSessionToken()
		if err != nil {
			t.Fatalf("NewSessionToken() error = %v", err)
		}
		if seen[token] {
			t.Fatal("NewSessionToken() returned a duplicate token")
		}
		seen[token] = true
	}
}

func TestHashSessionTokenDoesNotStoreTheToken(t *testing.T) {
	token := "exposed-token"

	digest := HashSessionToken(token)
	if string(digest) == token {
		t.Fatal("digest equals the raw token")
	}
	if !bytes.Equal(digest, HashSessionToken(token)) {
		t.Fatal("hashing is not deterministic")
	}
	if bytes.Equal(digest, HashSessionToken(token+"x")) {
		t.Fatal("different tokens produced the same digest")
	}
}
