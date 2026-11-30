package oauth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

type testOIDC struct {
	server      *httptest.Server
	key         *rsa.PrivateKey
	claims      map[string]any
	tokenStatus int
	noIDToken   bool
	tokenForm   url.Values

	mu sync.Mutex
}

func newTestOIDC(t *testing.T) *testOIDC {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	o := &testOIDC{key: key}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"issuer":                                o.server.URL,
			"authorization_endpoint":                o.server.URL + "/authorize",
			"token_endpoint":                        o.server.URL + "/token",
			"jwks_uri":                              o.server.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA",
				"kid": "test-key",
				"use": "sig",
				"alg": "RS256",
				"n":   base64.RawURLEncoding.EncodeToString(o.key.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(o.key.E)).Bytes()),
			}},
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}

		o.mu.Lock()
		o.tokenForm = r.PostForm
		o.mu.Unlock()

		if o.tokenStatus != 0 {
			w.WriteHeader(o.tokenStatus)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}

		if o.noIDToken {
			writeJSON(t, w, map[string]any{"access_token": "access-token", "token_type": "Bearer"})
			return
		}

		writeJSON(t, w, map[string]any{
			"access_token": "access-token",
			"token_type":   "Bearer",
			"id_token":     signTestIDToken(t, o.key, o.claims),
		})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	o.server = httptest.NewServer(mux)
	t.Cleanup(o.server.Close)

	return o
}

func (o *testOIDC) client(t *testing.T) *Client {
	t.Helper()

	client, err := NewClient(ProviderConfig{
		Name:         "test",
		ClientID:     "test-client",
		ClientSecret: "test-secret",
		Issuer:       o.server.URL,
		Scopes:       []string{"openid", "email", "profile"},
		RedirectURL:  "http://api.test/api/auth/oauth/test/callback",
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	return client
}

func (o *testOIDC) validClaims(nonce string) map[string]any {
	now := time.Now()

	return map[string]any{
		"iss":            o.server.URL,
		"aud":            "test-client",
		"sub":            "subject-1",
		"iat":            now.Unix(),
		"exp":            now.Add(5 * time.Minute).Unix(),
		"nonce":          nonce,
		"email":          "User@Example.com",
		"email_verified": true,
		"name":           "Ada Lovelace",
	}
}

func TestAuthCodeURL(t *testing.T) {
	o := newTestOIDC(t)
	client := o.client(t)

	raw, err := client.AuthCodeURL(context.Background(), "state-value", "nonce-value", "verifier-value")
	if err != nil {
		t.Fatalf("AuthCodeURL() error = %v", err)
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse auth URL: %v", err)
	}
	if got := parsed.Scheme + "://" + parsed.Host + parsed.Path; got != o.server.URL+"/authorize" {
		t.Errorf("authorization endpoint = %q, want %q", got, o.server.URL+"/authorize")
	}

	query := parsed.Query()
	challenge := sha256.Sum256([]byte("verifier-value"))
	want := map[string]string{
		"client_id":             "test-client",
		"redirect_uri":          "http://api.test/api/auth/oauth/test/callback",
		"response_type":         "code",
		"scope":                 "openid email profile",
		"state":                 "state-value",
		"nonce":                 "nonce-value",
		"code_challenge":        base64.RawURLEncoding.EncodeToString(challenge[:]),
		"code_challenge_method": "S256",
	}
	for name, expected := range want {
		if got := query.Get(name); got != expected {
			t.Errorf("%s = %q, want %q", name, got, expected)
		}
	}
}

func TestExchangeReturnsIdentity(t *testing.T) {
	o := newTestOIDC(t)
	o.claims = o.validClaims("nonce-value")
	client := o.client(t)

	identity, err := client.Exchange(context.Background(), "auth-code", "nonce-value", "verifier-value")
	if err != nil {
		t.Fatalf("Exchange() error = %v", err)
	}

	if identity.Provider != "test" {
		t.Errorf("Provider = %q, want test", identity.Provider)
	}
	if identity.Subject != "subject-1" {
		t.Errorf("Subject = %q, want subject-1", identity.Subject)
	}
	if identity.Email != "user@example.com" {
		t.Errorf("Email = %q, want lowercased", identity.Email)
	}
	if !identity.EmailVerified {
		t.Error("EmailVerified = false, want true")
	}
	if identity.Name != "Ada Lovelace" {
		t.Errorf("Name = %q, want Ada Lovelace", identity.Name)
	}

	o.mu.Lock()
	form := o.tokenForm
	o.mu.Unlock()

	wantForm := map[string]string{
		"grant_type":    "authorization_code",
		"code":          "auth-code",
		"redirect_uri":  "http://api.test/api/auth/oauth/test/callback",
		"client_id":     "test-client",
		"client_secret": "test-secret",
		"code_verifier": "verifier-value",
	}
	for name, expected := range wantForm {
		if got := form.Get(name); got != expected {
			t.Errorf("token form %s = %q, want %q", name, got, expected)
		}
	}
}

func TestExchangeRejectsNonceMismatch(t *testing.T) {
	o := newTestOIDC(t)
	o.claims = o.validClaims("other-nonce")
	client := o.client(t)

	if _, err := client.Exchange(context.Background(), "auth-code", "nonce-value", "verifier-value"); err == nil {
		t.Fatal("Exchange() error = nil, want a nonce mismatch")
	}
}

func TestExchangeRejectsWrongAudience(t *testing.T) {
	o := newTestOIDC(t)
	o.claims = o.validClaims("nonce-value")
	o.claims["aud"] = "another-client"
	client := o.client(t)

	if _, err := client.Exchange(context.Background(), "auth-code", "nonce-value", "verifier-value"); err == nil {
		t.Fatal("Exchange() error = nil, want an audience mismatch")
	}
}

func TestExchangeRejectsMissingIDToken(t *testing.T) {
	o := newTestOIDC(t)
	o.noIDToken = true
	client := o.client(t)

	if _, err := client.Exchange(context.Background(), "auth-code", "nonce-value", "verifier-value"); err == nil {
		t.Fatal("Exchange() error = nil, want a missing id_token error")
	}
}

func TestExchangeRejectsTokenEndpointFailure(t *testing.T) {
	o := newTestOIDC(t)
	o.claims = o.validClaims("nonce-value")
	o.tokenStatus = http.StatusBadRequest
	client := o.client(t)

	if _, err := client.Exchange(context.Background(), "auth-code", "nonce-value", "verifier-value"); err == nil {
		t.Fatal("Exchange() error = nil, want a token endpoint failure")
	}
}

func TestFlexBoolAcceptsString(t *testing.T) {
	var value struct {
		Verified flexBool `json:"email_verified"`
	}

	if err := json.Unmarshal([]byte(`{"email_verified":"true"}`), &value); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if !bool(value.Verified) {
		t.Fatal("email_verified = false, want true")
	}
}

func signTestIDToken(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()

	header, err := json.Marshal(map[string]string{"alg": "RS256", "kid": "test-key", "typ": "JWT"})
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signingInput))

	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign id token: %v", err)
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode response: %v", err)
	}
}
