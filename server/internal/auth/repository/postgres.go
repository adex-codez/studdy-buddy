package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"backend/internal/auth"
	"backend/internal/auth/service"
	dbgen "backend/internal/database/generated"
)

// Postgres is the pgx adapter for the auth service's store port.
type Postgres struct {
	queries *dbgen.Queries
}

func New(db *pgxpool.Pool) *Postgres {
	return &Postgres{queries: dbgen.New(db)}
}

var _ service.Store = (*Postgres)(nil)

func (r *Postgres) CreateUser(ctx context.Context, params service.CreateUserParams) (auth.User, error) {
	row, err := r.queries.CreateUser(ctx, dbgen.CreateUserParams{
		Email:         params.Email,
		DisplayName:   params.DisplayName,
		PasswordHash:  params.PasswordHash,
		EmailVerified: params.EmailVerified,
	})
	if isUniqueViolation(err, "users_email_key") {
		return auth.User{}, auth.ErrEmailTaken
	}
	if err != nil {
		return auth.User{}, err
	}

	return newUser(row.ID, row.Email, row.DisplayName, row.PasswordHash, row.EmailVerified), nil
}

func (r *Postgres) UserByEmail(ctx context.Context, email string) (auth.User, bool, error) {
	row, err := r.queries.UserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, false, nil
	}
	if err != nil {
		return auth.User{}, false, err
	}

	return newUser(row.ID, row.Email, row.DisplayName, row.PasswordHash, row.EmailVerified), true, nil
}

func (r *Postgres) UserByID(ctx context.Context, id int64) (auth.User, bool, error) {
	row, err := r.queries.UserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, false, nil
	}
	if err != nil {
		return auth.User{}, false, err
	}

	return newUser(row.ID, row.Email, row.DisplayName, row.PasswordHash, row.EmailVerified), true, nil
}

func (r *Postgres) CreateSession(ctx context.Context, params service.CreateSessionParams) error {
	return r.queries.CreateSession(ctx, dbgen.CreateSessionParams{
		UserID:    params.UserID,
		TokenHash: params.Digest,
		ExpiresAt: pgtype.Timestamptz{Time: params.ExpiresAt, Valid: true},
	})
}

func (r *Postgres) SessionByDigest(ctx context.Context, digest []byte) (auth.Session, auth.User, bool, error) {
	row, err := r.queries.SessionByDigest(ctx, digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Session{}, auth.User{}, false, nil
	}
	if err != nil {
		return auth.Session{}, auth.User{}, false, err
	}

	session := auth.Session{
		ID:        row.SessionID,
		UserID:    row.UserID,
		ExpiresAt: row.SessionExpiresAt.Time,
	}
	user := newUser(row.UserID, row.UserEmail, row.UserDisplayName, row.UserPasswordHash, row.UserEmailVerified)

	return session, user, true, nil
}

func (r *Postgres) DeleteSession(ctx context.Context, digest []byte) error {
	return r.queries.DeleteSession(ctx, digest)
}

func (r *Postgres) IdentityBySubject(ctx context.Context, provider, subject string) (auth.Identity, bool, error) {
	row, err := r.queries.IdentityBySubject(ctx, dbgen.IdentityBySubjectParams{
		Provider:       provider,
		ProviderUserID: subject,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Identity{}, false, nil
	}
	if err != nil {
		return auth.Identity{}, false, err
	}

	identity := auth.Identity{
		ID:       row.ID,
		UserID:   row.UserID,
		Provider: row.Provider,
		Subject:  row.ProviderUserID,
		Email:    row.Email,
	}

	return identity, true, nil
}

func (r *Postgres) CreateIdentity(ctx context.Context, params service.CreateIdentityParams) error {
	err := r.queries.CreateIdentity(ctx, dbgen.CreateIdentityParams{
		UserID:         params.UserID,
		Provider:       params.Provider,
		ProviderUserID: params.Subject,
		Email:          params.Email,
	})
	if isUniqueViolation(err, "oauth_accounts_provider_subject_key") {
		return auth.ErrIdentityTaken
	}

	return err
}

func newUser(id int64, email, displayName, passwordHash string, emailVerified bool) auth.User {
	return auth.User{
		ID:            id,
		Email:         email,
		DisplayName:   displayName,
		PasswordHash:  passwordHash,
		EmailVerified: emailVerified,
	}
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}

	return pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}
