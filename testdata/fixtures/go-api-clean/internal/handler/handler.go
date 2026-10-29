// Package handler exposes the HTTP API.
package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/mail"
	"strings"

	"github.com/go-chi/chi/v5"
)

// UserCreator is the storage the handler needs.
type UserCreator interface {
	CreateUser(ctx context.Context, email, name string) (int64, error)
}

// Handler serves user endpoints.
type Handler struct{ users UserCreator }

// New returns a Handler.
func New(users UserCreator) *Handler { return &Handler{users: users} }

// Routes registers the endpoints.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/users", h.createUser)
}

type createUserRequest struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (r createUserRequest) valid() bool {
	_, err := mail.ParseAddress(r.Email)
	name := strings.TrimSpace(r.Name)
	return err == nil && name != "" && len(name) <= 100
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	var req createUserRequest
	if err := dec.Decode(&req); err != nil || !req.valid() {
		http.Error(w, "invalid input", http.StatusBadRequest)
		return
	}
	id, err := h.users.CreateUser(r.Context(), req.Email, req.Name)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]int64{"id": id})
}
