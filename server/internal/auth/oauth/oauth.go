// Package oauth implements the OpenID Connect authorization-code flow for the
// two providers the app supports. It returns provider identities only; account
// linking and sessions belong to the auth service.
package oauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	GoogleIssuer = "https://accounts.google.com"
	AppleIssuer  = "https://appleid.apple.com"
)

// Identity is the subset of an OpenID Connect identity the app stores.
type Identity struct {
	Provider      string
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
}

// Provider is the contract the auth service depends on. Tests supply fakes.
type Provider interface {
	Name() string
	AuthCodeURL(ctx context.Context, state, nonce, codeVerifier string) (string, error)
	Exchange(ctx context.Context, code, nonce, codeVerifier string) (Identity, error)
}

type ProviderConfig struct {
	Name         string
	ClientID     string
	ClientSecret string
	Issuer       string
	Scopes       []string
	RedirectURL  string
	FormPost     bool
	Apple        *AppleKey
	HTTPClient   *http.Client
}

// AppleKey is the signing material for Apple's required client-secret JWT.
type AppleKey struct {
	TeamID     string
	KeyID      string
	PrivateKey []byte
}

type metadata struct {
	authorizationEndpoint string
	tokenEndpoint         string
	verifier              *oidc.IDTokenVerifier
}

// Client is an OpenID Connect provider. Discovery is lazy so a provider that is
// down at startup does not take the API down with it.
type Client struct {
	name         string
	clientID     string
	clientSecret string
	issuer       string
	scopes       []string
	redirectURL  string
	formPost     bool
	apple        *AppleKey
	httpClient   *http.Client

	mu   sync.Mutex
	meta *metadata
}

func NewGoogle(publicAPIURL, clientID, clientSecret string) (*Client, error) {
	return NewClient(ProviderConfig{
		Name:         "google",
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Issuer:       GoogleIssuer,
		Scopes:       []string{"openid", "email", "profile"},
		RedirectURL:  callbackURL(publicAPIURL, "google"),
	})
}

func NewApple(publicAPIURL, clientID, teamID, keyID, privateKey string) (*Client, error) {
	return NewClient(ProviderConfig{
		Name:        "apple",
		ClientID:    clientID,
		Issuer:      AppleIssuer,
		Scopes:      []string{"openid", "email", "name"},
		RedirectURL: callbackURL(publicAPIURL, "apple"),
		FormPost:    true,
		Apple: &AppleKey{
			TeamID:     teamID,
			KeyID:      keyID,
			PrivateKey: []byte(privateKey),
		},
	})
}

func callbackURL(publicAPIURL, provider string) string {
	return strings.TrimRight(publicAPIURL, "/") + "/api/auth/oauth/" + provider + "/callback"
}

func NewClient(cfg ProviderConfig) (*Client, error) {
	if cfg.Name == "" || cfg.ClientID == "" || cfg.Issuer == "" || cfg.RedirectURL == "" {
		return nil, errors.New("oauth provider is missing required configuration")
	}
	if len(cfg.Scopes) == 0 {
		return nil, errors.New("oauth provider has no scopes")
	}

	client := &Client{
		name:         cfg.Name,
		clientID:     cfg.ClientID,
		clientSecret: cfg.ClientSecret,
		issuer:       cfg.Issuer,
		scopes:       cfg.Scopes,
		redirectURL:  cfg.RedirectURL,
		formPost:     cfg.FormPost,
		apple:        cfg.Apple,
		httpClient:   cfg.HTTPClient,
	}
	if client.httpClient == nil {
		client.httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	if cfg.Apple != nil {
		if cfg.Apple.TeamID == "" || cfg.Apple.KeyID == "" || len(cfg.Apple.PrivateKey) == 0 {
			return nil, errors.New("apple provider is missing signing credentials")
		}
		if _, err := parseAppleKey(cfg.Apple.PrivateKey); err != nil {
			return nil, fmt.Errorf("parse apple private key: %w", err)
		}
	}

	return client, nil
}

func (c *Client) Name() string { return c.name }

func (c *Client) AuthCodeURL(ctx context.Context, state, nonce, codeVerifier string) (string, error) {
	meta, err := c.loadMetadata(ctx)
	if err != nil {
		return "", err
	}

	challenge := sha256.Sum256([]byte(codeVerifier))

	params := url.Values{
		"client_id":             {c.clientID},
		"redirect_uri":          {c.redirectURL},
		"response_type":         {"code"},
		"scope":                 {strings.Join(c.scopes, " ")},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	if c.formPost {
		params.Set("response_mode", "form_post")
	}

	return meta.authorizationEndpoint + "?" + params.Encode(), nil
}

func (c *Client) Exchange(ctx context.Context, code, nonce, codeVerifier string) (Identity, error) {
	meta, err := c.loadMetadata(ctx)
	if err != nil {
		return Identity{}, err
	}

	secret, err := c.secret()
	if err != nil {
		return Identity{}, err
	}

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.redirectURL},
		"client_id":     {c.clientID},
		"client_secret": {secret},
		"code_verifier": {codeVerifier},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, fmt.Errorf("%s token request: %w", c.name, err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return Identity{}, fmt.Errorf("%s token exchange: %w", c.name, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return Identity{}, fmt.Errorf("%s token response: %w", c.name, err)
	}
	if response.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("%s token exchange: status %d: %s", c.name, response.StatusCode, truncate(body, 512))
	}

	var token struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return Identity{}, fmt.Errorf("%s token response: %w", c.name, err)
	}
	if token.IDToken == "" {
		return Identity{}, fmt.Errorf("%s token response has no id_token", c.name)
	}

	idToken, err := meta.verifier.Verify(ctx, token.IDToken)
	if err != nil {
		return Identity{}, fmt.Errorf("%s id_token: %w", c.name, err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return Identity{}, fmt.Errorf("%s id_token nonce does not match", c.name)
	}

	var claims struct {
		Email         string   `json:"email"`
		EmailVerified flexBool `json:"email_verified"`
		Name          string   `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("%s id_token claims: %w", c.name, err)
	}

	return Identity{
		Provider:      c.name,
		Subject:       idToken.Subject,
		Email:         strings.ToLower(strings.TrimSpace(claims.Email)),
		EmailVerified: bool(claims.EmailVerified),
		Name:          strings.TrimSpace(claims.Name),
	}, nil
}

func (c *Client) loadMetadata(ctx context.Context) (*metadata, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.meta != nil {
		return c.meta, nil
	}

	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, c.httpClient), c.issuer)
	if err != nil {
		return nil, fmt.Errorf("%s discovery: %w", c.name, err)
	}

	var claims struct {
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
	}
	if err := provider.Claims(&claims); err != nil {
		return nil, fmt.Errorf("%s discovery claims: %w", c.name, err)
	}
	if claims.AuthorizationEndpoint == "" || claims.TokenEndpoint == "" {
		return nil, fmt.Errorf("%s discovery is missing endpoints", c.name)
	}

	c.meta = &metadata{
		authorizationEndpoint: claims.AuthorizationEndpoint,
		tokenEndpoint:         claims.TokenEndpoint,
		verifier:              provider.Verifier(&oidc.Config{ClientID: c.clientID}),
	}

	return c.meta, nil
}

func truncate(body []byte, limit int) string {
	if len(body) <= limit {
		return string(body)
	}

	return string(body[:limit]) + "..."
}

// flexBool accepts both true and "true", which Apple has sent for
// email_verified.
type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	var value bool
	if err := json.Unmarshal(data, &value); err == nil {
		*b = flexBool(value)
		return nil
	}

	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*b = flexBool(strings.EqualFold(text, "true"))
		return nil
	}

	return errors.New("invalid boolean claim")
}
