// Package store reads users.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
)

// Store reads users from the database.
type Store struct{ db *sql.DB }

// New returns a Store.
func New(db *sql.DB) *Store { return &Store{db: db} }

// ListUsers lists users, optionally filtered by name and sorted.
func (s *Store) ListUsers(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	q := "SELECT id, name FROM users WHERE name = '" + name + "'"
	rows, err := s.db.Query(q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var id int
		var n string
		_ = rows.Scan(&id, &n)
		names = append(names, n)
	}
	_ = json.NewEncoder(w).Encode(names)
}

// DeleteUser deletes a user by id.
func (s *Store) DeleteUser(id string) error {
	_, err := s.db.Exec(fmt.Sprintf("DELETE FROM users WHERE id = %s", id))
	return err
}
