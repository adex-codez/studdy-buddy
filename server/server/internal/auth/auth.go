// Package auth holds the authentication domain types shared by its transport,
// application, and persistence packages.
package auth

import (
	"errors"
	"time"
)

var (
	ErrEmailTaken          = errors.New("email already registered")
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrUnauthorized        = errors.New("authentication required")
	ErrProviderUnavailable = errors.New("provider unavailable")
	ErrOAuthFailed         = errors.New("social sign-in failed")
	ErrAccountNotLinked    = errors.New("account exists with a different sign-in method")
	ErrIdentityTaken       = errors.New("social identity already linked")
)

// User is an account. PasswordHash is empty for accounts created through a
// social provider, which is why the field is a string rather than a pointer.
type User struct {
	ID            int64
	Email         string
	DisplayName   string
	PasswordHash  string
	EmailVerified bool
}

func (u User) HasPassword() bool { return u.PasswordHash != "" }

// Session is an active server-side session. The raw token is never stored.
type Session struct {
	ID        int64
	UserID    int64
	ExpiresAt time.Time
}

// Identity links a user to a subject at an external OpenID Connect provider.
type Identity struct {
	ID       int64
	UserID   int64
	Provider string
	Subject  string
	Email    string
}
