package config

import (
	"strings"
	"testing"
	"time"
)

func clearAuthEnv(t *testing.T) {
	t.Helper()

	for _, name := range []string{
		"DATABASE_URL", "PORT", "HOST", "GIN_MODE",
		"SESSION_TTL", "SESSION_COOKIE_SECURE",
		"WEB_APP_URL", "PUBLIC_API_URL",
		"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET",
		"APPLE_CLIENT_ID", "APPLE_TEAM_ID", "APPLE_KEY_ID", "APPLE_PRIVATE_KEY",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("DATABASE_URL", "postgres://app:app@localhost:5432/app")
}

func TestLoadAuthDefaults(t *testing.T) {
	clearAuthEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Auth.SessionTTL != DefaultSessionTTL {
		t.Errorf("SessionTTL = %v, want %v", cfg.Auth.SessionTTL, DefaultSessionTTL)
	}
	if cfg.Auth.CookieSecure {
		t.Error("CookieSecure = true, want false by default")
	}
	if cfg.Auth.WebAppURL != DefaultWebAppURL {
		t.Errorf("WebAppURL = %q, want %q", cfg.Auth.WebAppURL, DefaultWebAppURL)
	}
	if cfg.Auth.PublicAPIURL != DefaultWebAppURL {
		t.Errorf("PublicAPIURL = %q, want the web origin %q", cfg.Auth.PublicAPIURL, DefaultWebAppURL)
	}
	if cfg.Auth.Google.Enabled() || cfg.Auth.Apple.Enabled() {
		t.Error("a provider is enabled without credentials")
	}
}

func TestLoadAuthSessionTTL(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("SESSION_TTL", "12h")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Auth.SessionTTL != 12*time.Hour {
		t.Errorf("SessionTTL = %v, want 12h", cfg.Auth.SessionTTL)
	}
}

func TestLoadAuthRejectsInvalidSessionTTL(t *testing.T) {
	clearAuthEnv(t)

	for _, value := range []string{"soon", "-1h", "0s"} {
		t.Setenv("SESSION_TTL", value)
		if _, err := Load(); err == nil {
			t.Errorf("Load() with SESSION_TTL=%q error = nil, want an error", value)
		}
	}
}

func TestLoadAuthTrimsTrailingSlash(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("WEB_APP_URL", "https://studdy.example/")
	t.Setenv("PUBLIC_API_URL", "https://api.studdy.example/")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Auth.WebAppURL != "https://studdy.example" {
		t.Errorf("WebAppURL = %q, want no trailing slash", cfg.Auth.WebAppURL)
	}
	if cfg.Auth.PublicAPIURL != "https://api.studdy.example" {
		t.Errorf("PublicAPIURL = %q, want no trailing slash", cfg.Auth.PublicAPIURL)
	}
}

func TestLoadAuthRejectsRelativeURLs(t *testing.T) {
	clearAuthEnv(t)

	for _, name := range []string{"WEB_APP_URL", "PUBLIC_API_URL"} {
		t.Setenv(name, "/relative")
		if _, err := Load(); err == nil {
			t.Errorf("Load() with %s=/relative error = nil, want an error", name)
		}
		t.Setenv(name, "")
	}
}

func TestLoadAuthRejectsPartialGoogleConfig(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("GOOGLE_CLIENT_ID", "client-id")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "GOOGLE_CLIENT_ID") {
		t.Fatalf("Load() error = %v, want a Google configuration error", err)
	}
}

func TestLoadAuthRejectsPartialAppleConfig(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("APPLE_CLIENT_ID", "service-id")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "APPLE_CLIENT_ID") {
		t.Fatalf("Load() error = %v, want an Apple configuration error", err)
	}
}

func TestLoadAuthUnescapesApplePrivateKey(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("APPLE_CLIENT_ID", "service-id")
	t.Setenv("APPLE_TEAM_ID", "team-id")
	t.Setenv("APPLE_KEY_ID", "key-id")
	t.Setenv("APPLE_PRIVATE_KEY", `-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !strings.Contains(cfg.Auth.Apple.PrivateKey, "\n") {
		t.Fatalf("PrivateKey = %q, want real newlines", cfg.Auth.Apple.PrivateKey)
	}
}
