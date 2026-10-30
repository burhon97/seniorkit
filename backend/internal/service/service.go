// Package service holds the business rules: accounts and sessions, API keys,
// report uploads, and the pack registry. It returns domain errors, never
// HTTP status codes; the handler maps them in one place.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/burhon97/senior-kit/backend/internal/auth"
	"github.com/burhon97/senior-kit/backend/internal/repository/db"
)

// Domain errors.
var (
	ErrNotFound           = errors.New("not found")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrEmailTaken         = errors.New("an account with this email already exists")
	ErrProjectConflict    = errors.New("project id belongs to another account")
	// ErrAccountExists: a GitHub sign-in whose email matches a password
	// account. Linking automatically would let whoever controls that email
	// on GitHub take over the account (SPRINT_PLAN OQ3).
	ErrAccountExists = errors.New("an account with this email exists; sign in with your password")
)

// FieldError is one invalid input field.
type FieldError struct{ Field, Message string }

// ValidationError lists invalid input fields.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	var parts []string
	for _, f := range e.Fields {
		parts = append(parts, f.Field+": "+f.Message)
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

// Service implements the use cases.
type Service struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	tokens *auth.Tokens
	log    *slog.Logger
	now    func() time.Time
}

// New returns a Service.
func New(pool *pgxpool.Pool, tokens *auth.Tokens, log *slog.Logger) *Service {
	return &Service{pool: pool, q: db.New(pool), tokens: tokens, log: log, now: time.Now}
}

// Ping checks the database, for readiness.
func (s *Service) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// tx runs fn in a transaction, committing when it returns nil.
func (s *Service) tx(ctx context.Context, fn func(q *db.Queries) error) error {
	t, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = t.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(s.q.WithTx(t)); err != nil {
		return err
	}
	return t.Commit(ctx)
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Session is a signed-in session: a short-lived access token for the API
// and an opaque refresh token for the HttpOnly cookie.
type Session struct {
	AccessToken  string
	RefreshToken string
	User         db.User
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// Register creates a password account and signs it in.
func (s *Service) Register(ctx context.Context, email, password string) (*Session, error) {
	email = normalizeEmail(email)
	hash, err := auth.HashPassword(ctx, password)
	if err != nil {
		return nil, err
	}
	var sess *Session
	err = s.tx(ctx, func(q *db.Queries) error {
		u, err := q.CreateUser(ctx, db.CreateUserParams{Email: email, PasswordHash: &hash})
		if isUniqueViolation(err) {
			return ErrEmailTaken
		}
		if err != nil {
			return err
		}
		sess, err = s.issue(ctx, q, u, uuid.New())
		return err
	})
	return sess, err
}

// Login checks a password. An unknown email, a GitHub-only account, and a
// wrong password all fail the same way and take the same time.
func (s *Service) Login(ctx context.Context, email, password string) (*Session, error) {
	u, err := s.q.GetUserByEmail(ctx, normalizeEmail(email))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err != nil || u.PasswordHash == nil {
		auth.BurnPasswordCheck(ctx, password)
		return nil, ErrInvalidCredentials
	}
	if err := auth.VerifyPassword(ctx, *u.PasswordHash, password); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrInvalidCredentials
	}
	var sess *Session
	err = s.tx(ctx, func(q *db.Queries) error {
		var err error
		sess, err = s.issue(ctx, q, u, uuid.New())
		return err
	})
	return sess, err
}

func (s *Service) issue(ctx context.Context, q *db.Queries, u db.User, family uuid.UUID) (*Session, error) {
	access, err := s.tokens.Issue(u.ID)
	if err != nil {
		return nil, err
	}
	refresh, err := auth.RandomToken(32)
	if err != nil {
		return nil, err
	}
	if err := q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID: u.ID, FamilyID: family, TokenHash: auth.HashToken(refresh), ExpiresAt: s.now().Add(auth.RefreshTTL),
	}); err != nil {
		return nil, err
	}
	return &Session{AccessToken: access, RefreshToken: refresh, User: u}, nil
}

// errReused carries a detected refresh token reuse out of the transaction,
// which must commit the family revocation before reporting the failure.
var errReused = errors.New("refresh token reused")

// Refresh rotates a refresh token: the presented token is marked used and a
// new one in the same family is issued. Presenting a used token again means
// it was stolen (or replayed), so the whole family is revoked.
func (s *Service) Refresh(ctx context.Context, refresh string) (*Session, error) {
	if refresh == "" {
		return nil, ErrUnauthorized
	}
	var sess *Session
	var reused uuid.UUID
	err := s.tx(ctx, func(q *db.Queries) error {
		rt, err := q.GetRefreshTokenForUpdate(ctx, auth.HashToken(refresh))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnauthorized
		}
		if err != nil {
			return err
		}
		switch {
		case rt.RevokedAt != nil || !rt.ExpiresAt.After(s.now()):
			return ErrUnauthorized
		case rt.UsedAt != nil:
			if err := q.RevokeRefreshFamily(ctx, rt.FamilyID); err != nil {
				return err
			}
			reused = rt.UserID
			return nil // commit the revocation
		}
		if err := q.MarkRefreshTokenUsed(ctx, rt.ID); err != nil {
			return err
		}
		u, err := q.GetUserByID(ctx, rt.UserID)
		if err != nil {
			return err
		}
		sess, err = s.issue(ctx, q, u, rt.FamilyID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if reused != uuid.Nil {
		s.log.WarnContext(ctx, "refresh token reuse detected; session family revoked", "user_id", reused.String())
		return nil, fmt.Errorf("%w: %w", ErrUnauthorized, errReused)
	}
	return sess, nil
}

// Logout revokes the session family of a refresh token. Unknown tokens are
// ignored so logout always succeeds.
func (s *Service) Logout(ctx context.Context, refresh string) error {
	if refresh == "" {
		return nil
	}
	return s.tx(ctx, func(q *db.Queries) error {
		rt, err := q.GetRefreshTokenForUpdate(ctx, auth.HashToken(refresh))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return q.RevokeRefreshFamily(ctx, rt.FamilyID)
	})
}

// GitHubIdentity is a verified GitHub account.
type GitHubIdentity struct {
	ID    int64
	Email string // primary, verified
}

// GitHubLogin signs in a GitHub user, creating the account on first use.
func (s *Service) GitHubLogin(ctx context.Context, gh GitHubIdentity) (*Session, error) {
	subject := fmt.Sprint(gh.ID)
	var sess *Session
	err := s.tx(ctx, func(q *db.Queries) error {
		u, err := q.GetOAuthUser(ctx, db.GetOAuthUserParams{Provider: "github", Subject: subject})
		switch {
		case err == nil:
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		default:
			email := normalizeEmail(gh.Email)
			if _, err := q.GetUserByEmail(ctx, email); err == nil {
				return ErrAccountExists
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if u, err = q.CreateUser(ctx, db.CreateUserParams{Email: email}); err != nil {
				if isUniqueViolation(err) {
					return ErrAccountExists
				}
				return err
			}
			if err := q.CreateOAuthIdentity(ctx, db.CreateOAuthIdentityParams{Provider: "github", Subject: subject, UserID: u.ID}); err != nil {
				return err
			}
		}
		sess, err = s.issue(ctx, q, u, uuid.New())
		return err
	})
	return sess, err
}

// Authenticate verifies an access token.
func (s *Service) Authenticate(token string) (uuid.UUID, error) {
	id, err := s.tokens.Verify(token)
	if err != nil {
		return uuid.Nil, ErrUnauthorized
	}
	return id, nil
}

// Me returns the user.
func (s *Service) Me(ctx context.Context, user uuid.UUID) (db.User, error) {
	u, err := s.q.GetUserByID(ctx, user)
	return u, notFound(err)
}
