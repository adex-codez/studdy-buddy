package handler_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"backend/internal/auth"
	"backend/internal/auth/handler"
	"backend/internal/auth/oauth"
	"backend/internal/auth/service"
	"backend/internal/auth/storefake"
)

type fakeProvider struct {
	name     string
	identity oauth.Identity
	err      error
}

func (p *fakeProvider) Name() string { return p.name }

func (p *fakeProvider) AuthCodeURL(context.Context, string, string, string) (string, error) {
	return "https://provider.example/authorize", nil
}

func (p *fakeProvider) Exchange(context.Context, string, string, string) (oauth.Identity, error) {
	return p.identity, p.err
}

type envelope struct {
	Success bool              `json:"success"`
	Data    json.RawMessage   `json:"data"`
	Error   string            `json:"error"`
	Code    string            `json:"code"`
	Fields  map[string]string `json:"fields"`
}

type sessionBody struct {
	User struct {
		ID            int64  `json:"id"`
		Email         string `json:"email"`
		DisplayName   string `json:"displayName"`
		EmailVerified bool   `json:"emailVerified"`
		HasPassword   bool   `json:"hasPassword"`
	} `json:"user"`
}

type testServer struct {
	engine   *gin.Engine
	store    *storefake.Store
	provider *fakeProvider
}

func newTestServer(t *testing.T, secure bool) *testServer {
	t.Helper()

	gin.SetMode(gin.TestMode)

	store := storefake.New()
	provider := &fakeProvider{
		name: "google",
		identity: oauth.Identity{
			Provider:      "google",
			Subject:       "subject-1",
			Email:         "social@example.com",
			EmailVerified: true,
			Name:          "Social User",
		},
	}

	svc := service.New(service.Config{
		Store:  store,
		Hasher: lowCostHasher(),
		Providers: map[string]oauth.Provider{
			"google": provider,
		},
		SessionTTL: time.Hour,
	})

	engine := gin.New()
	handler.New(svc, handler.Config{
		WebAppURL:  "http://web.test",
		Secure:     secure,
		SessionTTL: time.Hour,
	}).Register(engine.Group("/api"))

	return &testServer{engine: engine, store: store, provider: provider}
}

func lowCostHasher() auth.PasswordHasher {
	return auth.PasswordHasher{
		Memory:      64,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  8,
		KeyLength:   16,
	}
}

func jsonRequest(method, path string, body any) *http.Request {
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	}

	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://web.test")

	return request
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) envelope {
	t.Helper()

	var body envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}

	return body
}

func findCookie(recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

func TestSignUpSetsSessionCookie(t *testing.T) {
	server := newTestServer(t, false)

	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, jsonRequest(http.MethodPost, "/api/auth/signup", map[string]string{
		"email":       "ada@example.com",
		"password":    "correct horse",
		"displayName": "Ada Lovelace",
	}))

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", recorder.Code, recorder.Body.String())
	}

	body := decodeEnvelope(t, recorder)
	if !body.Success {
		t.Fatalf("success = false: %s", recorder.Body.String())
	}

	var data sessionBody
	if err := json.Unmarshal(body.Data, &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	if data.User.Email != "ada@example.com" || !data.User.HasPassword {
		t.Errorf("user = %+v, want a password account", data.User)
	}

	cookie := findCookie(recorder, "sb_session")
	if cookie == nil {
		t.Fatal("no session cookie")
	}
	if !cookie.HttpOnly {
		t.Error("session cookie is not HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Errorf("Path = %q, want /", cookie.Path)
	}
	if cookie.Secure {
		t.Error("Secure = true in insecure mode")
	}

	sessionRequest := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	sessionRequest.AddCookie(cookie)
	sessionRecorder := httptest.NewRecorder()
	server.engine.ServeHTTP(sessionRecorder, sessionRequest)

	if sessionRecorder.Code != http.StatusOK {
		t.Fatalf("session status = %d, want 200: %s", sessionRecorder.Code, sessionRecorder.Body.String())
	}

	var sessionData sessionBody
	if err := json.Unmarshal(decodeEnvelope(t, sessionRecorder).Data, &sessionData); err != nil {
		t.Fatalf("decode session data: %v", err)
	}
	if sessionData.User.Email != "ada@example.com" {
		t.Errorf("session email = %q, want ada@example.com", sessionData.User.Email)
	}
}

func TestSignUpValidation(t *testing.T) {
	server := newTestServer(t, false)

	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, jsonRequest(http.MethodPost, "/api/auth/signup", map[string]string{
		"email":    "not-an-email",
		"password": "short",
	}))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}

	body := decodeEnvelope(t, recorder)
	if body.Code != "validation_failed" {
		t.Errorf("code = %q, want validation_failed", body.Code)
	}
	if body.Fields["email"] == "" || body.Fields["password"] == "" {
		t.Errorf("fields = %v, want email and password messages", body.Fields)
	}
	if findCookie(recorder, "sb_session") != nil {
		t.Error("a failed sign-up set a session cookie")
	}
}

func TestSignUpRequiresJSONAndAllowedOrigin(t *testing.T) {
	server := newTestServer(t, false)

	plain := httptest.NewRequest(http.MethodPost, "/api/auth/signup", strings.NewReader(`{"email":"a@b.com"}`))
	plain.Header.Set("Content-Type", "text/plain")
	plainRecorder := httptest.NewRecorder()
	server.engine.ServeHTTP(plainRecorder, plain)
	if plainRecorder.Code != http.StatusBadRequest {
		t.Errorf("text/plain status = %d, want 400", plainRecorder.Code)
	}

	foreign := jsonRequest(http.MethodPost, "/api/auth/signup", map[string]string{
		"email":    "a@b.com",
		"password": "correct horse",
	})
	foreign.Header.Set("Origin", "https://evil.example")
	foreignRecorder := httptest.NewRecorder()
	server.engine.ServeHTTP(foreignRecorder, foreign)
	if foreignRecorder.Code != http.StatusForbidden {
		t.Errorf("foreign origin status = %d, want 403", foreignRecorder.Code)
	}
	if decodeEnvelope(t, foreignRecorder).Code != "forbidden" {
		t.Errorf("foreign origin code = %q, want forbidden", decodeEnvelope(t, foreignRecorder).Code)
	}
}

func TestSignInAndSignOut(t *testing.T) {
	server := newTestServer(t, false)

	signUp := httptest.NewRecorder()
	server.engine.ServeHTTP(signUp, jsonRequest(http.MethodPost, "/api/auth/signup", map[string]string{
		"email":    "ada@example.com",
		"password": "correct horse",
	}))
	if signUp.Code != http.StatusCreated {
		t.Fatalf("sign up status = %d, want 201: %s", signUp.Code, signUp.Body.String())
	}

	wrong := httptest.NewRecorder()
	server.engine.ServeHTTP(wrong, jsonRequest(http.MethodPost, "/api/auth/login", map[string]string{
		"email":    "ada@example.com",
		"password": "wrong password",
	}))
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", wrong.Code)
	}
	if decodeEnvelope(t, wrong).Code != "invalid_credentials" {
		t.Errorf("wrong password code = %q, want invalid_credentials", decodeEnvelope(t, wrong).Code)
	}

	login := httptest.NewRecorder()
	server.engine.ServeHTTP(login, jsonRequest(http.MethodPost, "/api/auth/login", map[string]string{
		"email":    "ada@example.com",
		"password": "correct horse",
	}))
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", login.Code, login.Body.String())
	}

	cookie := findCookie(login, "sb_session")
	if cookie == nil {
		t.Fatal("login did not set a session cookie")
	}

	logoutRequest := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutRequest.Header.Set("Origin", "http://web.test")
	logoutRequest.AddCookie(cookie)
	logout := httptest.NewRecorder()
	server.engine.ServeHTTP(logout, logoutRequest)

	if logout.Code != http.StatusOK {
		t.Fatalf("logout status = %d, want 200", logout.Code)
	}
	cleared := findCookie(logout, "sb_session")
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("logout cookie = %+v, want a cleared cookie", cleared)
	}

	sessionRequest := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	sessionRequest.AddCookie(cookie)
	session := httptest.NewRecorder()
	server.engine.ServeHTTP(session, sessionRequest)

	if session.Code != http.StatusUnauthorized {
		t.Fatalf("session after logout status = %d, want 401", session.Code)
	}
}

func TestSessionWithoutCookieIsUnauthorized(t *testing.T) {
	server := newTestServer(t, false)

	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/auth/session", nil))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}
	if decodeEnvelope(t, recorder).Code != "unauthorized" {
		t.Errorf("code = %q, want unauthorized", decodeEnvelope(t, recorder).Code)
	}
}

func TestProviders(t *testing.T) {
	server := newTestServer(t, false)

	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}

	var providers map[string]bool
	if err := json.Unmarshal(decodeEnvelope(t, recorder).Data, &providers); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if !providers["google"] || providers["apple"] {
		t.Errorf("providers = %v, want google true and apple false", providers)
	}
}

func TestOAuthStartAndCallback(t *testing.T) {
	server := newTestServer(t, false)

	start := httptest.NewRecorder()
	server.engine.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google/start", nil))

	if start.Code != http.StatusFound {
		t.Fatalf("start status = %d, want 302", start.Code)
	}
	if location := start.Header().Get("Location"); location != "https://provider.example/authorize" {
		t.Errorf("Location = %q, want the provider URL", location)
	}

	stateCookie := findCookie(start, "sb_oauth")
	if stateCookie == nil {
		t.Fatal("start did not set the oauth state cookie")
	}
	if !stateCookie.HttpOnly {
		t.Error("oauth cookie is not HttpOnly")
	}
	if stateCookie.Path != "/api/auth/oauth" {
		t.Errorf("oauth cookie Path = %q, want /api/auth/oauth", stateCookie.Path)
	}

	saved := decodeOAuthState(t, stateCookie.Value)

	callbackRequest := httptest.NewRequest(http.MethodGet,
		"/api/auth/oauth/google/callback?code=code&state="+url.QueryEscape(saved.State), nil)
	callbackRequest.AddCookie(stateCookie)
	callback := httptest.NewRecorder()
	server.engine.ServeHTTP(callback, callbackRequest)

	if callback.Code != http.StatusSeeOther {
		t.Fatalf("callback status = %d, want 303: %s", callback.Code, callback.Body.String())
	}
	if location := callback.Header().Get("Location"); location != "http://web.test" {
		t.Errorf("callback Location = %q, want the web app", location)
	}

	sessionCookie := findCookie(callback, "sb_session")
	if sessionCookie == nil {
		t.Fatal("callback did not set a session cookie")
	}

	sessionRequest := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	sessionRequest.AddCookie(sessionCookie)
	session := httptest.NewRecorder()
	server.engine.ServeHTTP(session, sessionRequest)

	if session.Code != http.StatusOK {
		t.Fatalf("session after callback status = %d, want 200", session.Code)
	}

	var data sessionBody
	if err := json.Unmarshal(decodeEnvelope(t, session).Data, &data); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if data.User.Email != "social@example.com" {
		t.Errorf("session email = %q, want social@example.com", data.User.Email)
	}
	if server.store.UserCount() != 1 || server.store.IdentityCount() != 1 {
		t.Errorf("counts = users %d identities %d, want 1/1", server.store.UserCount(), server.store.IdentityCount())
	}
}

func TestOAuthCallbackAcceptsFormPost(t *testing.T) {
	server := newTestServer(t, false)

	start := httptest.NewRecorder()
	server.engine.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google/start", nil))
	stateCookie := findCookie(start, "sb_oauth")
	if stateCookie == nil {
		t.Fatal("start did not set the oauth state cookie")
	}
	saved := decodeOAuthState(t, stateCookie.Value)

	form := url.Values{"code": {"code"}, "state": {saved.State}}
	request := httptest.NewRequest(http.MethodPost, "/api/auth/oauth/google/callback", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(stateCookie)

	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303: %s", recorder.Code, recorder.Body.String())
	}
	if findCookie(recorder, "sb_session") == nil {
		t.Fatal("form_post callback did not set a session cookie")
	}
}

func TestOAuthCallbackRejectsStateMismatch(t *testing.T) {
	server := newTestServer(t, false)

	start := httptest.NewRecorder()
	server.engine.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google/start", nil))
	stateCookie := findCookie(start, "sb_oauth")

	request := httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google/callback?code=code&state=wrong", nil)
	request.AddCookie(stateCookie)
	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "http://web.test/login?error=invalid_state" {
		t.Errorf("Location = %q, want invalid_state", location)
	}
	if findCookie(recorder, "sb_session") != nil {
		t.Error("state mismatch set a session cookie")
	}
}

func TestOAuthCallbackReportsAccountConflict(t *testing.T) {
	server := newTestServer(t, false)
	server.store.SeedUser(auth.User{
		Email:        "social@example.com",
		PasswordHash: "hash",
	})

	start := httptest.NewRecorder()
	server.engine.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google/start", nil))
	stateCookie := findCookie(start, "sb_oauth")
	saved := decodeOAuthState(t, stateCookie.Value)

	request := httptest.NewRequest(http.MethodGet,
		"/api/auth/oauth/google/callback?code=code&state="+url.QueryEscape(saved.State), nil)
	request.AddCookie(stateCookie)
	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, request)

	if location := recorder.Header().Get("Location"); location != "http://web.test/login?error=account_exists" {
		t.Errorf("Location = %q, want account_exists", location)
	}
}

func TestSecureModeUsesHostPrefixAndSameSiteNone(t *testing.T) {
	server := newTestServer(t, true)

	recorder := httptest.NewRecorder()
	server.engine.ServeHTTP(recorder, jsonRequest(http.MethodPost, "/api/auth/signup", map[string]string{
		"email":    "ada@example.com",
		"password": "correct horse",
	}))

	cookie := findCookie(recorder, "__Host-sb_session")
	if cookie == nil {
		t.Fatal("no __Host-sb_session cookie")
	}
	if !cookie.Secure {
		t.Error("secure mode cookie is not Secure")
	}

	start := httptest.NewRecorder()
	server.engine.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google/start", nil))

	oauthCookie := findCookie(start, "__Secure-sb_oauth")
	if oauthCookie == nil {
		t.Fatal("no __Secure-sb_oauth cookie")
	}
	if oauthCookie.SameSite != http.SameSiteNoneMode {
		t.Errorf("SameSite = %v, want None for Apple form_post", oauthCookie.SameSite)
	}
}

type oauthState struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Provider string `json:"provider"`
}

func decodeOAuthState(t *testing.T, value string) oauthState {
	t.Helper()

	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatalf("decode oauth cookie: %v", err)
	}

	var state oauthState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("unmarshal oauth cookie: %v", err)
	}

	return state
}
