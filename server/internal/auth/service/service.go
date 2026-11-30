package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"backend/internal/auth"
	"backend/internal/auth/oauth"
	shared "backend/internal/service"
)

const (
	minPasswordLength = 8
	maxPasswordLength = 128
	maxEmailLength    = 254
	maxNameLength     = 100
)

type CreateUserParams struct {
	Email         string
	DisplayName   string
	PasswordHash  string
	EmailVerified bool
}

type CreateSessionParams struct {
	UserID    int64
	Digest    []byte
	ExpiresAt time.Time
}

type CreateIdentityParams struct {
	UserID   int64
	Provider string
	Subject  string
	Email    string
}

// Store is the persistence port for the auth service. It returns found=false
// for a missing row so a zero value is never mistaken for a real record.
type Store interface {
	CreateUser(context.Context, CreateUserParams) (auth.User, error)
	UserByEmail(context.Context, string) (auth.User, bool, error)
	UserByID(context.Context, int64) (auth.User, bool, error)

	CreateSession(context.Context, CreateSessionParams) error
	SessionByDigest(context.Context, []byte) (auth.Session, auth.User, bool, error)
	DeleteSession(context.Context, []byte) error

	IdentityBySubject(context.Context, string, string) (auth.Identity, bool, error)
	CreateIdentity(context.Context, CreateIdentityParams) error
}

type Config struct {
	Store      Store
	Hasher     auth.PasswordHasher
	Providers  map[string]oauth.Provider
	SessionTTL time.Duration
	Now        func() time.Time
}

type Service struct {
	store      Store
	hasher     auth.PasswordHasher
	providers  map[string]oauth.Provider
	sessionTTL time.Duration
	now        func() time.Time
	dummyHash  string
}

func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 30 * 24 * time.Hour
	}

	dummyHash, _ := cfg.Hasher.Hash("not-a-real-password")

	return &Service{
		store:      cfg.Store,
		hasher:     cfg.Hasher,
		providers:  cfg.Providers,
		sessionTTL: cfg.SessionTTL,
		now:        cfg.Now,
		dummyHash:  dummyHash,
	}
}

type Credentials struct {
	Email       string
	Password    string
	DisplayName string
}

// SignUp creates a password account and immediately starts a session.
func (s *Service) SignUp(ctx context.Context, in Credentials) (auth.User, string, error) {
	email, fields := normalizeEmail(in.Email)
	name, nameField := normalizeName(in.DisplayName)
	password, passwordField := validatePassword(in.Password)

	if passwordField != "" {
		fields["password"] = passwordField
	}
	if nameField != "" {
		fields["displayName"] = nameField
	}
	if len(fields) > 0 {
		return auth.User{}, "", shared.ValidationError{Fields: fields}
	}

	hash, err := s.hasher.Hash(password)
	if err != nil {
		return auth.User{}, "", fmt.Errorf("hash password: %w", err)
	}

	user, err := s.store.CreateUser(ctx, CreateUserParams{
		Email:        email,
		DisplayName:  name,
		PasswordHash: hash,
	})
	if err != nil {
		return auth.User{}, "", err
	}

	token, err := s.startSession(ctx, user.ID)
	if err != nil {
		return auth.User{}, "", err
	}

	return user, token, nil
}

// SignIn checks a password account and starts a session. Unknown emails and
// accounts without a password still pay for one hash so response timing does
// not reveal which accounts exist.
func (s *Service) SignIn(ctx context.Context, email, password string) (auth.User, string, error) {
	normalized, fields := normalizeEmail(email)
	if len(fields) > 0 {
		s.equalizeTiming(password)
		return auth.User{}, "", auth.ErrInvalidCredentials
	}

	user, found, err := s.store.UserByEmail(ctx, normalized)
	if err != nil {
		return auth.User{}, "", err
	}
	if !found || !user.HasPassword() {
		s.equalizeTiming(password)
		return auth.User{}, "", auth.ErrInvalidCredentials
	}

	matches, err := s.hasher.Verify(user.PasswordHash, password)
	if err != nil {
		return auth.User{}, "", fmt.Errorf("verify password: %w", err)
	}
	if !matches {
		return auth.User{}, "", auth.ErrInvalidCredentials
	}

	token, err := s.startSession(ctx, user.ID)
	if err != nil {
		return auth.User{}, "", err
	}

	return user, token, nil
}

func (s *Service) Session(ctx context.Context, token string) (auth.User, error) {
	if token == "" {
		return auth.User{}, auth.ErrUnauthorized
	}

	session, user, found, err := s.store.SessionByDigest(ctx, auth.HashSessionToken(token))
	if err != nil {
		return auth.User{}, err
	}
	if !found || !session.ExpiresAt.After(s.now()) {
		return auth.User{}, auth.ErrUnauthorized
	}

	return user, nil
}

// SignOut is idempotent: an absent or stale token succeeds.
func (s *Service) SignOut(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}

	return s.store.DeleteSession(ctx, auth.HashSessionToken(token))
}

type OAuthStart struct {
	URL      string
	State    string
	Nonce    string
	Verifier string
}

func (s *Service) BeginOAuth(ctx context.Context, providerName string) (OAuthStart, error) {
	provider, ok := s.providers[providerName]
	if !ok || provider == nil {
		return OAuthStart{}, auth.ErrProviderUnavailable
	}

	state, err := auth.NewRandomToken(32)
	if err != nil {
		return OAuthStart{}, err
	}
	nonce, err := auth.NewRandomToken(32)
	if err != nil {
		return OAuthStart{}, err
	}
	verifier, err := auth.NewRandomToken(64)
	if err != nil {
		return OAuthStart{}, err
	}

	url, err := provider.AuthCodeURL(ctx, state, nonce, verifier)
	if err != nil {
		return OAuthStart{}, fmt.Errorf("%w: %w", auth.ErrProviderUnavailable, err)
	}

	return OAuthStart{URL: url, State: state, Nonce: nonce, Verifier: verifier}, nil
}

type FinishOAuthInput struct {
	Provider string
	Code     string
	Nonce    string
	Verifier string
	Name     string
}

// FinishOAuth exchanges the authorization code, resolves the provider identity
// to an account, and starts a session.
func (s *Service) FinishOAuth(ctx context.Context, in FinishOAuthInput) (auth.User, string, error) {
	provider, ok := s.providers[in.Provider]
	if !ok || provider == nil {
		return auth.User{}, "", auth.ErrProviderUnavailable
	}

	identity, err := provider.Exchange(ctx, in.Code, in.Nonce, in.Verifier)
	if err != nil {
		return auth.User{}, "", fmt.Errorf("%w: %w", auth.ErrOAuthFailed, err)
	}
	if identity.Subject == "" {
		return auth.User{}, "", fmt.Errorf("%w: provider returned no subject", auth.ErrOAuthFailed)
	}
	if identity.Name == "" {
		identity.Name = in.Name
	}

	user, err := s.resolveOAuthUser(ctx, identity)
	if err != nil {
		return auth.User{}, "", err
	}

	token, err := s.startSession(ctx, user.ID)
	if err != nil {
		return auth.User{}, "", err
	}

	return user, token, nil
}

func (s *Service) Providers() map[string]bool {
	return map[string]bool{
		"google": s.providers["google"] != nil,
		"apple":  s.providers["apple"] != nil,
	}
}

func (s *Service) resolveOAuthUser(ctx context.Context, identity oauth.Identity) (auth.User, error) {
	linked, found, err := s.store.IdentityBySubject(ctx, identity.Provider, identity.Subject)
	if err != nil {
		return auth.User{}, err
	}
	if found {
		return s.userByID(ctx, linked.UserID)
	}

	if identity.Email == "" {
		return auth.User{}, fmt.Errorf("%w: provider returned no email", auth.ErrOAuthFailed)
	}

	user, found, err := s.store.UserByEmail(ctx, identity.Email)
	if err != nil {
		return auth.User{}, err
	}
	if found && !user.EmailVerified {
		return auth.User{}, auth.ErrAccountNotLinked
	}

	if !found {
		user, err = s.store.CreateUser(ctx, CreateUserParams{
			Email:         identity.Email,
			DisplayName:   identity.Name,
			EmailVerified: identity.EmailVerified,
		})
		if errors.Is(err, auth.ErrEmailTaken) {
			user, found, err = s.store.UserByEmail(ctx, identity.Email)
			if err != nil {
				return auth.User{}, err
			}
			if !found {
				return auth.User{}, auth.ErrAccountNotLinked
			}
		} else if err != nil {
			return auth.User{}, err
		}
	}

	err = s.store.CreateIdentity(ctx, CreateIdentityParams{
		UserID:   user.ID,
		Provider: identity.Provider,
		Subject:  identity.Subject,
		Email:    identity.Email,
	})
	if errors.Is(err, auth.ErrIdentityTaken) {
		linked, found, err := s.store.IdentityBySubject(ctx, identity.Provider, identity.Subject)
		if err != nil {
			return auth.User{}, err
		}
		if !found {
			return auth.User{}, auth.ErrOAuthFailed
		}
		return s.userByID(ctx, linked.UserID)
	}
	if err != nil {
		return auth.User{}, err
	}

	return user, nil
}

func (s *Service) userByID(ctx context.Context, id int64) (auth.User, error) {
	user, found, err := s.store.UserByID(ctx, id)
	if err != nil {
		return auth.User{}, err
	}
	if !found {
		return auth.User{}, fmt.Errorf("%w: linked account is missing", auth.ErrOAuthFailed)
	}

	return user, nil
}

func (s *Service) startSession(ctx context.Context, userID int64) (string, error) {
	token, digest, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}

	err = s.store.CreateSession(ctx, CreateSessionParams{
		UserID:    userID,
		Digest:    digest,
		ExpiresAt: s.now().Add(s.sessionTTL),
	})
	if err != nil {
		return "", err
	}

	return token, nil
}

func (s *Service) equalizeTiming(password string) {
	if s.dummyHash != "" {
		_, _ = s.hasher.Verify(s.dummyHash, password)
	}
}

func normalizeEmail(raw string) (string, map[string]string) {
	trimmed := strings.TrimSpace(raw)
	fields := map[string]string{}

	if trimmed == "" {
		fields["email"] = "email is required"
		return "", fields
	}
	if len(trimmed) > maxEmailLength {
		fields["email"] = "email is too long"
		return "", fields
	}

	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Name != "" || parsed.Address != trimmed {
		fields["email"] = "email must be a valid address"
		return "", fields
	}

	return strings.ToLower(trimmed), fields
}

func normalizeName(raw string) (string, string) {
	name := strings.TrimSpace(raw)
	if utf8.RuneCountInString(name) > maxNameLength {
		return "", fmt.Sprintf("display name must be at most %d characters", maxNameLength)
	}

	return name, ""
}

func validatePassword(password string) (string, string) {
	length := utf8.RuneCountInString(password)
	if length < minPasswordLength {
		return "", fmt.Sprintf("password must be at least %d characters", minPasswordLength)
	}
	if length > maxPasswordLength {
		return "", fmt.Sprintf("password must be at most %d characters", maxPasswordLength)
	}

	return password, ""
}
