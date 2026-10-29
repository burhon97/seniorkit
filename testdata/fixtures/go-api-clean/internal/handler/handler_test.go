package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

type fakeUsers struct{}

func (fakeUsers) CreateUser(context.Context, string, string) (int64, error) { return 7, nil }

func TestCreateUser(t *testing.T) {
	r := chi.NewRouter()
	New(fakeUsers{}).Routes(r)

	tests := []struct {
		body string
		want int
	}{
		{`{"email":"a@b.co","name":"Ann"}`, http.StatusCreated},
		{`{"email":"nope","name":"Ann"}`, http.StatusBadRequest},
		{`{"email":"a@b.co","name":"Ann","admin":true}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(tt.body)))
		require.Equal(t, tt.want, rec.Code, tt.body)
	}
}
