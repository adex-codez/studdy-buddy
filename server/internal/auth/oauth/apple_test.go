package oauth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
)

func appleTestKeyPEM(t *testing.T, curve elliptic.Curve) (*ecdsa.PrivateKey, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatalf("generate ECDSA key: %v", err)
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func TestAppleClientSecret(t *testing.T) {
	key, pemText := appleTestKeyPEM(t, elliptic.P256())

	client, err := NewApple("https://api.studdy.example", "service-id", "team-id", "key-id", pemText)
	if err != nil {
		t.Fatalf("NewApple() error = %v", err)
	}

	secret, err := client.secret()
	if err != nil {
		t.Fatalf("secret() error = %v", err)
	}

	if err := verifyAppleSecret(secret, &key.PublicKey); err != nil {
		t.Fatalf("apple client secret does not verify: %v", err)
	}

	parts := splitJWT(secret)
	if len(parts) != 3 {
		t.Fatalf("secret has %d parts, want 3", len(parts))
	}

	var header map[string]string
	decodeJWTPart(t, parts[0], &header)
	if header["alg"] != "ES256" || header["kid"] != "key-id" {
		t.Errorf("header = %v, want alg ES256 and kid key-id", header)
	}

	var claims map[string]any
	decodeJWTPart(t, parts[1], &claims)
	if claims["iss"] != "team-id" {
		t.Errorf("iss = %v, want team-id", claims["iss"])
	}
	if claims["aud"] != AppleIssuer {
		t.Errorf("aud = %v, want %s", claims["aud"], AppleIssuer)
	}
	if claims["sub"] != "service-id" {
		t.Errorf("sub = %v, want service-id", claims["sub"])
	}
	if exp, _ := claims["exp"].(float64); exp == 0 {
		t.Error("exp is missing")
	}
}

func TestNewAppleRejectsNonP256Key(t *testing.T) {
	_, pemText := appleTestKeyPEM(t, elliptic.P384())

	if _, err := NewApple("https://api.studdy.example", "service-id", "team-id", "key-id", pemText); err == nil {
		t.Fatal("NewApple() error = nil, want a P-256 requirement")
	}
}

func TestNewAppleRejectsBadPEM(t *testing.T) {
	if _, err := NewApple("https://api.studdy.example", "service-id", "team-id", "key-id", "not a key"); err == nil {
		t.Fatal("NewApple() error = nil, want a PEM error")
	}
}

func TestNewClientRequiresSecret(t *testing.T) {
	client, err := NewClient(ProviderConfig{
		Name:        "google",
		ClientID:    "client-id",
		Issuer:      "https://issuer.example",
		Scopes:      []string{"openid"},
		RedirectURL: "https://api.example/callback",
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	if _, err := client.secret(); err == nil || !strings.Contains(err.Error(), "client secret") {
		t.Fatalf("secret() error = %v, want a missing secret error", err)
	}
}

func decodeJWTPart(t *testing.T, part string, value any) {
	t.Helper()

	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		t.Fatalf("decode JWT part: %v", err)
	}
	if err := json.Unmarshal(raw, value); err != nil {
		t.Fatalf("unmarshal JWT part: %v", err)
	}
}
