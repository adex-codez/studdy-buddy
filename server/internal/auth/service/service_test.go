package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"backend/internal/auth"
	"backend/internal/auth/oauth"
	"backend/internal/auth/service"
	"backend/internal/auth/storefake"
	shared "backend/internal/service"
)

func testHasher() auth.PasswordHasher {
	return auth.PasswordHasher{
		Memory:      64,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  8,
		KeyLength:   16,
	}
}

type fakeProvider struct {
	name     string
	identity oauth.Identity
	err      error
	url      string
}

func (p *fakeProvider) Name() string { return p.name }

func (p *fakeProvider) AuthCodeURL(context.Context, string, string, string) (string, error) {
	if p.url == "" {
		return "https://provider.example/authorize", nil
	}

	return p.url, nil
}

func (p *fakeProvider) Exchange(context.Context, string, string, string) (oauth.Identity, error) {
	return p.identity, p.err
}

func newService(t *testing.T, now *time.Time, providers map[string]oauth.Provider) (*service.Service, *storefake.Store) {
	t.Helper()

	store := storefake.New()
	svc := service.New(service.Config{
		Store:      store,
		Hasher:     testHasher(),
		Providers:  providers,
		SessionTTL: 24 * time.Hour,
		Now:        func() time.Time { return *now },
	})

	return svc, store
}

func validCredentials() service.Credentials {
	return service.Credentials{
		Email:       " Ada@Example.com ",
		Password:    "correct horse",
		DisplayName: " Ada Lovelace ",
	}
}

func TestSignUpCreatesUserAndSession(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	svc, store := newService(t, &now, nil)

	user, token, err := svc.SignUp(context.Background(), validCredentials())
	if err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}

	if user.Email != "ada@example.com" {
		t.Errorf("Email = %q, want normalized lowercase", user.Email)
	}
	if user.DisplayName != "Ada Lovelace" {
		t.Errorf("DisplayName = %q, want trimmed", user.DisplayName)
	}
	if !user.HasPassword() {
		t.Error("HasPassword() = false, want true")
	}
	if user.EmailVerified {
		t.Error("EmailVerified = true, want false until verification exists")
	}
	if token == "" {
		t.Fatal("token is empty")
	}
	if store.SessionCount() != 1 {
		t.Errorf("SessionCount() = %d, want 1", store.SessionCount())
	}

	sessionUser, err := svc.Session(context.Background(), token)
	if err != nil {
		t.Fatalf("Session() error = %v", err)
	}
	if sessionUser.ID != user.ID {
		t.Errorf("Session user ID = %d, want %d", sessionUser.ID, user.ID)
	}
}

func TestSignUpValidatesFields(t *testing.T) {
	now := time.Now()
	svc, _ := newService(t, &now, nil)

	cases := []struct {
		name  string
		in    service.Credentials
		field string
	}{
		{
			name:  "invalid email",
			in:    service.Credentials{Email: "not-an-email", Password: "correct horse"},
			field: "email",
		},
		{
			name:  "display name with address",
			in:    service.Credentials{Email: "Ada <ada@example.com>", Password: "correct horse"},
			field: "email",
		},
		{
			name:  "short password",
			in:    service.Credentials{Email: "ada@example.com", Password: "short"},
			field: "password",
		},
		{
			name:  "empty password",
			in:    service.Credentials{Email: "ada@example.com"},
			field: "password",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := svc.SignUp(context.Background(), tc.in)

			var validation shared.ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("SignUp() error = %v, want a ValidationError", err)
			}
			if validation.Fields[tc.field] == "" {
				t.Errorf("fields = %v, want a message for %q", validation.Fields, tc.field)
			}
		})
	}
}

func TestSignUpRejectsDuplicateEmail(t *testing.T) {
	now := time.Now()
	svc, _ := newService(t, &now, nil)

	if _, _, err := svc.SignUp(context.Background(), validCredentials()); err != nil {
		t.Fatalf("first SignUp() error = %v", err)
	}

	duplicate := validCredentials()
	duplicate.Email = "ADA@example.com"

	if _, _, err := svc.SignUp(context.Background(), duplicate); !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("second SignUp() error = %v, want ErrEmailTaken", err)
	}
}

func TestSignIn(t *testing.T) {
	now := time.Now()
	svc, _ := newService(t, &now, nil)

	user, _, err := svc.SignUp(context.Background(), validCredentials())
	if err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}

	signedIn, token, err := svc.SignIn(context.Background(), "ada@example.com", "correct horse")
	if err != nil {
		t.Fatalf("SignIn() error = %v", err)
	}
	if signedIn.ID != user.ID {
		t.Errorf("SignIn user ID = %d, want %d", signedIn.ID, user.ID)
	}
	if _, err := svc.Session(context.Background(), token); err != nil {
		t.Fatalf("Session() after SignIn error = %v", err)
	}
}

func TestSignInRejectsBadCredentials(t *testing.T) {
	now := time.Now()
	svc, store := newService(t, &now, nil)

	if _, _, err := svc.SignUp(context.Background(), validCredentials()); err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}

	store.SeedUser(auth.User{
		Email:         "social@example.com",
		EmailVerified: true,
	})

	cases := []struct {
		name     string
		email    string
		password string
	}{
		{name: "wrong password", email: "ada@example.com", password: "wrong password"},
		{name: "unknown email", email: "nobody@example.com", password: "correct horse"},
		{name: "invalid email", email: "not-an-email", password: "correct horse"},
		{name: "social only account", email: "social@example.com", password: "correct horse"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := svc.SignIn(context.Background(), tc.email, tc.password); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("SignIn() error = %v, want ErrInvalidCredentials", err)
			}
		})
	}
}

func TestSessionExpires(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	svc, _ := newService(t, &now, nil)

	_, token, err := svc.SignUp(context.Background(), validCredentials())
	if err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}

	now = now.Add(25 * time.Hour)

	if _, err := svc.Session(context.Background(), token); !errors.Is(err, auth.ErrUnauthorized) {
		t.Fatalf("Session() error = %v, want ErrUnauthorized", err)
	}
}

func TestSessionRejectsMissingToken(t *testing.T) {
	now := time.Now()
	svc, _ := newService(t, &now, nil)

	if _, err := svc.Session(context.Background(), ""); !errors.Is(err, auth.ErrUnauthorized) {
		t.Fatalf("Session() error = %v, want ErrUnauthorized", err)
	}
}

func TestSignOutIsIdempotent(t *testing.T) {
	now := time.Now()
	svc, _ := newService(t, &now, nil)

	_, token, err := svc.SignUp(context.Background(), validCredentials())
	if err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}

	if err := svc.SignOut(context.Background(), token); err != nil {
		t.Fatalf("SignOut() error = %v", err)
	}
	if _, err := svc.Session(context.Background(), token); !errors.Is(err, auth.ErrUnauthorized) {
		t.Fatalf("Session() error = %v, want ErrUnauthorized after sign out", err)
	}
	if err := svc.SignOut(context.Background(), ""); err != nil {
		t.Fatalf("SignOut(empty) error = %v, want nil", err)
	}
}

func TestBeginOAuth(t *testing.T) {
	now := time.Now()
	provider := &fakeProvider{name: "google"}
	svc, _ := newService(t, &now, map[string]oauth.Provider{"google": provider})

	start, err := svc.BeginOAuth(context.Background(), "google")
	if err != nil {
		t.Fatalf("BeginOAuth() error = %v", err)
	}

	if start.URL == "" || start.State == "" || start.Nonce == "" || start.Verifier == "" {
		t.Fatalf("BeginOAuth() = %+v, want a URL and non-empty state, nonce, verifier", start)
	}
	if start.State == start.Nonce || start.Nonce == start.Verifier {
		t.Error("state, nonce, and verifier overlap")
	}
}

func TestBeginOAuthRejectsUnknownProvider(t *testing.T) {
	now := time.Now()
	svc, _ := newService(t, &now, nil)

	if _, err := svc.BeginOAuth(context.Background(), "github"); !errors.Is(err, auth.ErrProviderUnavailable) {
		t.Fatalf("BeginOAuth() error = %v, want ErrProviderUnavailable", err)
	}
}

func TestFinishOAuthCreatesUserAndIdentity(t *testing.T) {
	now := time.Now()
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
	svc, store := newService(t, &now, map[string]oauth.Provider{"google": provider})

	user, token, err := svc.FinishOAuth(context.Background(), service.FinishOAuthInput{
		Provider: "google",
		Code:     "code",
		Nonce:    "nonce",
		Verifier: "verifier",
	})
	if err != nil {
		t.Fatalf("FinishOAuth() error = %v", err)
	}

	if user.Email != "social@example.com" || !user.EmailVerified || user.HasPassword() {
		t.Errorf("user = %+v, want a verified social-only account", user)
	}
	if _, err := svc.Session(context.Background(), token); err != nil {
		t.Fatalf("Session() error = %v", err)
	}
	if store.UserCount() != 1 || store.IdentityCount() != 1 || store.SessionCount() != 1 {
		t.Errorf("counts = users %d identities %d sessions %d, want 1/1/1",
			store.UserCount(), store.IdentityCount(), store.SessionCount())
	}
}

func TestFinishOAuthReturnsExistingUser(t *testing.T) {
	now := time.Now()
	provider := &fakeProvider{
		name: "google",
		identity: oauth.Identity{
			Provider:      "google",
			Subject:       "subject-1",
			Email:         "social@example.com",
			EmailVerified: true,
		},
	}
	svc, store := newService(t, &now, map[string]oauth.Provider{"google": provider})

	first, _, err := svc.FinishOAuth(context.Background(), service.FinishOAuthInput{Provider: "google"})
	if err != nil {
		t.Fatalf("first FinishOAuth() error = %v", err)
	}

	provider.identity.Email = "changed@example.com"
	provider.identity.Name = "Changed"

	second, _, err := svc.FinishOAuth(context.Background(), service.FinishOAuthInput{Provider: "google"})
	if err != nil {
		t.Fatalf("second FinishOAuth() error = %v", err)
	}

	if second.ID != first.ID {
		t.Errorf("second user ID = %d, want %d", second.ID, first.ID)
	}
	if second.Email != first.Email {
		t.Errorf("second email = %q, want the stored %q", second.Email, first.Email)
	}
	if store.UserCount() != 1 || store.IdentityCount() != 1 {
		t.Errorf("counts = users %d identities %d, want 1/1", store.UserCount(), store.IdentityCount())
	}
}

func TestFinishOAuthLinksVerifiedEmail(t *testing.T) {
	now := time.Now()
	provider := &fakeProvider{
		name: "google",
		identity: oauth.Identity{
			Provider:      "google",
			Subject:       "subject-2",
			Email:         "existing@example.com",
			EmailVerified: true,
		},
	}
	svc, store := newService(t, &now, map[string]oauth.Provider{"google": provider})

	existing := store.SeedUser(auth.User{
		Email:         "existing@example.com",
		EmailVerified: true,
		PasswordHash:  "hash",
	})

	user, _, err := svc.FinishOAuth(context.Background(), service.FinishOAuthInput{Provider: "google"})
	if err != nil {
		t.Fatalf("FinishOAuth() error = %v", err)
	}
	if user.ID != existing.ID {
		t.Errorf("user ID = %d, want the existing %d", user.ID, existing.ID)
	}
	if store.UserCount() != 1 || store.IdentityCount() != 1 {
		t.Errorf("counts = users %d identities %d, want 1/1", store.UserCount(), store.IdentityCount())
	}
}

func TestFinishOAuthRefusesUnverifiedEmail(t *testing.T) {
	now := time.Now()
	provider := &fakeProvider{
		name: "google",
		identity: oauth.Identity{
			Provider:      "google",
			Subject:       "subject-3",
			Email:         "unverified@example.com",
			EmailVerified: true,
		},
	}
	svc, store := newService(t, &now, map[string]oauth.Provider{"google": provider})

	store.SeedUser(auth.User{
		Email:        "unverified@example.com",
		PasswordHash: "hash",
	})

	if _, _, err := svc.FinishOAuth(context.Background(), service.FinishOAuthInput{Provider: "google"}); !errors.Is(err, auth.ErrAccountNotLinked) {
		t.Fatalf("FinishOAuth() error = %v, want ErrAccountNotLinked", err)
	}
	if store.IdentityCount() != 0 {
		t.Errorf("IdentityCount() = %d, want 0", store.IdentityCount())
	}
}

func TestFinishOAuthWrapsProviderFailure(t *testing.T) {
	now := time.Now()
	provider := &fakeProvider{name: "google", err: errors.New("token endpoint unavailable")}
	svc, _ := newService(t, &now, map[string]oauth.Provider{"google": provider})

	_, _, err := svc.FinishOAuth(context.Background(), service.FinishOAuthInput{Provider: "google"})
	if !errors.Is(err, auth.ErrOAuthFailed) {
		t.Fatalf("FinishOAuth() error = %v, want ErrOAuthFailed", err)
	}
}

func TestProviders(t *testing.T) {
	now := time.Now()
	svc, _ := newService(t, &now, map[string]oauth.Provider{
		"google": &fakeProvider{name: "google"},
	})

	providers := svc.Providers()
	if !providers["google"] {
		t.Error("google = false, want true")
	}
	if providers["apple"] {
		t.Error("apple = true, want false")
	}
}
