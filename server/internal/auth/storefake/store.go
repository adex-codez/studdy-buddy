// Package storefake provides an in-memory auth store for tests. It is not used
// by the running server.
package storefake

import (
	"context"
	"sync"
	"time"

	"backend/internal/auth"
	"backend/internal/auth/service"
)

type Store struct {
	mu sync.Mutex

	users      map[int64]auth.User
	byEmail    map[string]int64
	sessions   map[string]auth.Session
	identities map[string]auth.Identity

	nextUser     int64
	nextSession  int64
	nextIdentity int64
}

func New() *Store {
	return &Store{
		users:      make(map[int64]auth.User),
		byEmail:    make(map[string]int64),
		sessions:   make(map[string]auth.Session),
		identities: make(map[string]auth.Identity),
	}
}

func (s *Store) CreateUser(_ context.Context, params service.CreateUserParams) (auth.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.byEmail[params.Email]; exists {
		return auth.User{}, auth.ErrEmailTaken
	}

	s.nextUser++
	user := auth.User{
		ID:            s.nextUser,
		Email:         params.Email,
		DisplayName:   params.DisplayName,
		PasswordHash:  params.PasswordHash,
		EmailVerified: params.EmailVerified,
	}
	s.users[user.ID] = user
	s.byEmail[user.Email] = user.ID

	return user, nil
}

func (s *Store) UserByEmail(_ context.Context, email string) (auth.User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, ok := s.byEmail[email]
	if !ok {
		return auth.User{}, false, nil
	}

	return s.users[id], true, nil
}

func (s *Store) UserByID(_ context.Context, id int64) (auth.User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[id]

	return user, ok, nil
}

func (s *Store) CreateSession(_ context.Context, params service.CreateSessionParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nextSession++
	s.sessions[string(params.Digest)] = auth.Session{
		ID:        s.nextSession,
		UserID:    params.UserID,
		ExpiresAt: params.ExpiresAt,
	}

	return nil
}

func (s *Store) SessionByDigest(_ context.Context, digest []byte) (auth.Session, auth.User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[string(digest)]
	if !ok {
		return auth.Session{}, auth.User{}, false, nil
	}

	user, ok := s.users[session.UserID]
	if !ok {
		return auth.Session{}, auth.User{}, false, nil
	}

	return session, user, true, nil
}

func (s *Store) DeleteSession(_ context.Context, digest []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.sessions, string(digest))

	return nil
}

func (s *Store) IdentityBySubject(_ context.Context, provider, subject string) (auth.Identity, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	identity, ok := s.identities[identityKey(provider, subject)]

	return identity, ok, nil
}

func (s *Store) CreateIdentity(_ context.Context, params service.CreateIdentityParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := identityKey(params.Provider, params.Subject)
	if _, exists := s.identities[key]; exists {
		return auth.ErrIdentityTaken
	}

	s.nextIdentity++
	s.identities[key] = auth.Identity{
		ID:       s.nextIdentity,
		UserID:   params.UserID,
		Provider: params.Provider,
		Subject:  params.Subject,
		Email:    params.Email,
	}

	return nil
}

// SeedUser inserts a user without going through the service, for tests that
// start from an existing account.
func (s *Store) SeedUser(user auth.User) auth.User {
	s.mu.Lock()
	defer s.mu.Unlock()

	if user.ID == 0 {
		s.nextUser++
		user.ID = s.nextUser
	} else if user.ID > s.nextUser {
		s.nextUser = user.ID
	}
	s.users[user.ID] = user
	s.byEmail[user.Email] = user.ID

	return user
}

func (s *Store) UserCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.users)
}

func (s *Store) SessionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.sessions)
}

func (s *Store) IdentityCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.identities)
}

func (s *Store) SeedSession(userID int64, digest []byte, expiresAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nextSession++
	s.sessions[string(digest)] = auth.Session{ID: s.nextSession, UserID: userID, ExpiresAt: expiresAt}
}

func identityKey(provider, subject string) string {
	return provider + "\x00" + subject
}
