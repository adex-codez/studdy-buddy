package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Auth     AuthConfig
}

type ServerConfig struct {
	Host            string
	Port            int
	Mode            string
	StartupTimeout  time.Duration
	ShutdownTimeout time.Duration
}

type DatabaseConfig struct {
	URL string
}

// AuthConfig carries everything the auth feature needs at composition time.
// Empty provider credentials disable that provider instead of failing startup;
// a partially configured provider is a configuration error.
type AuthConfig struct {
	SessionTTL   time.Duration
	CookieSecure bool
	WebAppURL    string
	PublicAPIURL string
	Google       OAuthClientConfig
	Apple        AppleConfig
}

type OAuthClientConfig struct {
	ClientID     string
	ClientSecret string
}

type AppleConfig struct {
	ClientID   string
	TeamID     string
	KeyID      string
	PrivateKey string
}

func (c OAuthClientConfig) Enabled() bool {
	return c.ClientID != "" || c.ClientSecret != ""
}

func (c AppleConfig) Enabled() bool {
	return c.ClientID != "" || c.TeamID != "" || c.KeyID != "" || c.PrivateKey != ""
}

const (
	DefaultStartupTimeout  = 10 * time.Second
	DefaultShutdownTimeout = 10 * time.Second
	DefaultSessionTTL      = 30 * 24 * time.Hour
	DefaultWebAppURL       = "http://localhost:3000"
)

// LoadDotEnv loads a .env file from the working directory when one exists.
func LoadDotEnv() error {
	return godotenv.Load()
}

func Load() (Config, error) {
	_ = LoadDotEnv()

	port := 8080
	if value := os.Getenv("PORT"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("invalid PORT %q", value)
		}
		port = parsed
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	host := os.Getenv("HOST")
	if host == "" {
		host = "0.0.0.0"
	}

	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = "debug"
	}
	if mode != "debug" && mode != "release" && mode != "test" {
		return Config{}, fmt.Errorf("invalid GIN_MODE %q", mode)
	}

	auth, err := loadAuth()
	if err != nil {
		return Config{}, err
	}

	return Config{
		Server: ServerConfig{
			Host:            host,
			Port:            port,
			Mode:            mode,
			StartupTimeout:  DefaultStartupTimeout,
			ShutdownTimeout: DefaultShutdownTimeout,
		},
		Database: DatabaseConfig{URL: databaseURL},
		Auth:     auth,
	}, nil
}

func loadAuth() (AuthConfig, error) {
	sessionTTL := DefaultSessionTTL
	if value := os.Getenv("SESSION_TTL"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return AuthConfig{}, fmt.Errorf("invalid SESSION_TTL %q", value)
		}
		sessionTTL = parsed
	}

	cookieSecure := false
	if value := os.Getenv("SESSION_COOKIE_SECURE"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return AuthConfig{}, fmt.Errorf("invalid SESSION_COOKIE_SECURE %q", value)
		}
		cookieSecure = parsed
	}

	webAppURL, err := absoluteURL("WEB_APP_URL", DefaultWebAppURL)
	if err != nil {
		return AuthConfig{}, err
	}

	// The browser reaches /api through the web origin, so that is the default
	// OAuth callback origin. A deployment that serves the API elsewhere sets
	// PUBLIC_API_URL explicitly.
	publicAPIURL, err := absoluteURL("PUBLIC_API_URL", webAppURL)
	if err != nil {
		return AuthConfig{}, err
	}

	google := OAuthClientConfig{
		ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
	}
	if google.ClientID == "" != (google.ClientSecret == "") {
		return AuthConfig{}, fmt.Errorf("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET must be set together")
	}

	apple := AppleConfig{
		ClientID:   os.Getenv("APPLE_CLIENT_ID"),
		TeamID:     os.Getenv("APPLE_TEAM_ID"),
		KeyID:      os.Getenv("APPLE_KEY_ID"),
		PrivateKey: strings.ReplaceAll(os.Getenv("APPLE_PRIVATE_KEY"), `\n`, "\n"),
	}
	if apple.Enabled() && (apple.ClientID == "" || apple.TeamID == "" || apple.KeyID == "" || apple.PrivateKey == "") {
		return AuthConfig{}, fmt.Errorf("APPLE_CLIENT_ID, APPLE_TEAM_ID, APPLE_KEY_ID and APPLE_PRIVATE_KEY must be set together")
	}

	return AuthConfig{
		SessionTTL:   sessionTTL,
		CookieSecure: cookieSecure,
		WebAppURL:    webAppURL,
		PublicAPIURL: publicAPIURL,
		Google:       google,
		Apple:        apple,
	}, nil
}

func absoluteURL(env, fallback string) (string, error) {
	value := os.Getenv(env)
	if value == "" {
		value = fallback
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid %s %q", env, value)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("invalid %s %q: scheme must be http or https", env, value)
	}

	return strings.TrimRight(value, "/"), nil
}

func (c ServerConfig) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}
