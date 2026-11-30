package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"backend/internal/auth"
	"backend/internal/auth/service"
)

const userColumns = `id, email, display_name, COALESCE(password_hash, ''), email_verified`

// Postgres is the pgx adapter for the auth service's store port.
type Postgres struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Postgres {
	return &Postgres{db: db}
}

var _ service.Store = (*Postgres)(nil)

func (r *Postgres) CreateUser(ctx context.Context, params service.CreateUserParams) (auth.User, error) {
	row := r.db.QueryRow(ctx,
		`INSERT INTO users (email, display_name, password_hash, email_verified)
		 VALUES ($1, $2, NULLIF($3, ''), $4)
		 RETURNING `+userColumns,
		params.Email, params.DisplayName, params.PasswordHash, params.EmailVerified,
	)

	user, err := scanUser(row)
	if isUniqueViolation(err, "users_email_key") {
		return auth.User{}, auth.ErrEmailTaken
	}
	if err != nil {
		return auth.User{}, err
	}

	return user, nil
}

func (r *Postgres) UserByEmail(ctx context.Context, email string) (auth.User, bool, error) {
	user, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, false, nil
	}
	if err != nil {
		return auth.User{}, false, err
	}

	return user, true, nil
}

func (r *Postgres) UserByID(ctx context.Context, id int64) (auth.User, bool, error) {
	user, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, false, nil
	}
	if err != nil {
		return auth.User{}, false, err
	}

	return user, true, nil
}

func (r *Postgres) CreateSession(ctx context.Context, params service.CreateSessionParams) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		params.UserID, params.Digest, params.ExpiresAt,
	)

	return err
}

func (r *Postgres) SessionByDigest(ctx context.Context, digest []byte) (auth.Session, auth.User, bool, error) {
	var session auth.Session
	var user auth.User

	err := r.db.QueryRow(ctx,
		`SELECT s.id, s.user_id, s.expires_at,
		        u.id, u.email, u.display_name, COALESCE(u.password_hash, ''), u.email_verified
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now()`,
		digest,
	).Scan(
		&session.ID, &session.UserID, &session.ExpiresAt,
		&user.ID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.EmailVerified,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Session{}, auth.User{}, false, nil
	}
	if err != nil {
		return auth.Session{}, auth.User{}, false, err
	}

	return session, user, true, nil
}

func (r *Postgres) DeleteSession(ctx context.Context, digest []byte) error {
	_, err := r.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, digest)

	return err
}

func (r *Postgres) IdentityBySubject(ctx context.Context, provider, subject string) (auth.Identity, bool, error) {
	var identity auth.Identity

	err := r.db.QueryRow(ctx,
		`SELECT id, user_id, provider, provider_user_id, email
		 FROM oauth_accounts
		 WHERE provider = $1 AND provider_user_id = $2`,
		provider, subject,
	).Scan(&identity.ID, &identity.UserID, &identity.Provider, &identity.Subject, &identity.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Identity{}, false, nil
	}
	if err != nil {
		return auth.Identity{}, false, err
	}

	return identity, true, nil
}

func (r *Postgres) CreateIdentity(ctx context.Context, params service.CreateIdentityParams) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO oauth_accounts (user_id, provider, provider_user_id, email)
		 VALUES ($1, $2, $3, $4)`,
		params.UserID, params.Provider, params.Subject, params.Email,
	)
	if isUniqueViolation(err, "oauth_accounts_provider_subject_key") {
		return auth.ErrIdentityTaken
	}

	return err
}

func scanUser(row pgx.Row) (auth.User, error) {
	var user auth.User

	err := row.Scan(&user.ID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.EmailVerified)
	if err != nil {
		return auth.User{}, err
	}

	return user, nil
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}

	return pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}
