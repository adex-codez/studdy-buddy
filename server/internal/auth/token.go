package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// SessionTokenBytes is the entropy in a session token. The token is stored in
// an HttpOnly cookie; only its SHA-256 digest reaches the database.
const SessionTokenBytes = 32

// NewSessionToken returns the raw token for the cookie and the digest to
// persist.
func NewSessionToken() (token string, digest []byte, err error) {
	raw := make([]byte, SessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("generate session token: %w", err)
	}

	token = base64.RawURLEncoding.EncodeToString(raw)

	return token, HashSessionToken(token), nil
}

func HashSessionToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

// NewRandomToken returns a base64url token with the given entropy. It is used
// for OAuth state, nonce, and PKCE verifier values.
func NewRandomToken(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}
