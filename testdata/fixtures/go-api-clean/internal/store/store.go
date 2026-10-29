// Package store persists users in Postgres with parameterized queries.
package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store reads and writes users.
type Store struct{ pool *pgxpool.Pool }

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// CreateUser inserts a user and returns its id.
func (s *Store) CreateUser(ctx context.Context, email, name string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (email, name) VALUES ($1, $2) RETURNING id`, email, name,
	).Scan(&id)
	return id, err
}
