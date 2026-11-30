package oauth

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"time"
)

const appleSecretLifetime = time.Hour

func (c *Client) secret() (string, error) {
	if c.apple == nil {
		if c.clientSecret == "" {
			return "", errors.New("oauth provider has no client secret")
		}
		return c.clientSecret, nil
	}

	return appleClientSecret(c.apple, c.clientID, time.Now())
}

func parseAppleKey(privateKeyPEM []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(privateKeyPEM)
	if block == nil {
		return nil, errors.New("no PEM block")
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}

	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("key is not ECDSA")
	}
	if key.Curve.Params().Name != "P-256" {
		return nil, fmt.Errorf("curve is %s, want P-256", key.Curve.Params().Name)
	}

	return key, nil
}

func appleClientSecret(apple *AppleKey, clientID string, now time.Time) (string, error) {
	key, err := parseAppleKey(apple.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("parse apple private key: %w", err)
	}

	header, err := json.Marshal(map[string]string{
		"alg": "ES256",
		"kid": apple.KeyID,
		"typ": "JWT",
	})
	if err != nil {
		return "", err
	}

	claims, err := json.Marshal(map[string]any{
		"iss": apple.TeamID,
		"iat": now.Unix(),
		"exp": now.Add(appleSecretLifetime).Unix(),
		"aud": AppleIssuer,
		"sub": clientID,
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signingInput))

	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign apple client secret: %w", err)
	}

	size := (key.Curve.Params().BitSize + 7) / 8
	signature := make([]byte, size*2)
	r.FillBytes(signature[:size])
	s.FillBytes(signature[size:])

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func verifyAppleSecret(secret string, key *ecdsa.PublicKey) error {
	parts := splitJWT(secret)
	if len(parts) != 3 {
		return errors.New("jwt does not have three parts")
	}

	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return err
	}

	size := (key.Curve.Params().BitSize + 7) / 8
	if len(signature) != size*2 {
		return fmt.Errorf("signature is %d bytes, want %d", len(signature), size*2)
	}

	r := new(big.Int).SetBytes(signature[:size])
	s := new(big.Int).SetBytes(signature[size:])
	if !ecdsa.Verify(key, digest[:], r, s) {
		return errors.New("signature does not verify")
	}

	return nil
}

func splitJWT(token string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			parts = append(parts, token[start:i])
			start = i + 1
		}
	}

	return append(parts, token[start:])
}
