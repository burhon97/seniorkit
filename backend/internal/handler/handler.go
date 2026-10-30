// Package handler adapts the service to the generated OpenAPI server: it
// authenticates requests, validates them against the spec, and maps domain
// errors to RFC 9457 problems in one place.
package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/google/uuid"
	middleware "github.com/oapi-codegen/nethttp-middleware"

	"github.com/burhon97/senior-kit/backend/internal/apigen"
	"github.com/burhon97/senior-kit/backend/internal/auth"
	"github.com/burhon97/senior-kit/backend/internal/github"
	"github.com/burhon97/senior-kit/backend/internal/server"
	"github.com/burhon97/senior-kit/backend/internal/service"
)

// Config is what the handler needs beyond the service.
type Config struct {
	FrontendURL string
	// StateKey signs the OAuth state cookie.
	StateKey []byte
	// GitHub is nil when GitHub sign-in is disabled.
	GitHub *github.Client
	// APIKeyLimiter rate-limits each API key.
	APIKeyLimiter *server.Limiter
}

// Handler implements apigen.StrictServerInterface.
type Handler struct {
	svc *service.Service
	cfg Config
	log *slog.Logger
}

var _ apigen.StrictServerInterface = (*Handler)(nil)

// New returns the /v1 API: spec validation, authentication, then handlers.
func New(svc *service.Service, cfg Config, log *slog.Logger) (http.Handler, error) {
	h := &Handler{svc: svc, cfg: cfg, log: log}
	spec, err := apigen.GetSpec()
	if err != nil {
		return nil, err
	}
	spec.Servers = nil // match any host
	validate := middleware.OapiRequestValidatorWithOptions(spec, &middleware.Options{
		SilenceServersWarning: true,
		Options: openapi3filter.Options{
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc, // enforced per route below
			MultiError:         true,
			ExcludeRequestBody: false,
		},
		ErrorHandlerWithOpts: validationError,
	})
	strict := apigen.NewStrictHandlerWithOptions(h, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, _ error) {
			server.WriteProblem(w, r, server.Problem{Status: http.StatusBadRequest, Detail: "malformed request"})
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			h.log.ErrorContext(r.Context(), "handler error", "request_id", server.RequestID(r.Context()), "err", err)
			server.WriteProblem(w, r, server.Problem{Status: http.StatusInternalServerError})
		},
	})
	api := apigen.HandlerWithOptions(strict, apigen.StdHTTPServerOptions{
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, _ error) {
			server.WriteProblem(w, r, server.Problem{Status: http.StatusBadRequest, Detail: "invalid parameter"})
		},
	})
	return server.Chain(api, validate, h.authenticate), nil
}

// validationError reports spec violations by field pointer and reason only,
// never echoing the submitted value (it may be a password).
func validationError(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts middleware.ErrorHandlerOpts) {
	if opts.MatchedRoute == nil {
		server.WriteProblem(w, r, server.Problem{Status: http.StatusNotFound})
		return
	}
	p := server.Problem{Status: http.StatusBadRequest, Title: "Invalid request", Detail: "the request does not match the API schema"}
	var me openapi3.MultiError
	if !errors.As(err, &me) {
		me = openapi3.MultiError{err}
	}
	for _, e := range me {
		p.Errors = append(p.Errors, fieldErrors(e)...)
	}
	server.WriteProblem(w, r, p)
}

func fieldErrors(err error) []server.ProblemField {
	var out []server.ProblemField
	var re *openapi3filter.RequestError
	var se *openapi3.SchemaError
	var nested openapi3.MultiError
	switch {
	case errors.As(err, &nested) && len(nested) > 0 && !errors.Is(err, nested[0]):
		for _, n := range nested {
			out = append(out, fieldErrors(n)...)
		}
	case errors.As(err, &se):
		field := "/" + strings.Join(se.JSONPointer(), "/")
		if errors.As(err, &re) && re.Parameter != nil {
			field = re.Parameter.In + "." + re.Parameter.Name
		}
		out = append(out, server.ProblemField{Field: field, Message: se.Reason})
	case errors.As(err, &re) && re.Parameter != nil:
		out = append(out, server.ProblemField{Field: re.Parameter.In + "." + re.Parameter.Name, Message: "invalid"})
	case errors.As(err, &re):
		out = append(out, server.ProblemField{Field: "body", Message: "invalid"})
	default:
		out = append(out, server.ProblemField{Field: "request", Message: "invalid"})
	}
	return out
}

type principalKey struct{}

type principal struct {
	user   uuid.UUID
	apiKey bool
}

// authenticate resolves the bearer credential: a CLI API key or a JWT. A
// present but invalid credential is always 401; routes decide what they need.
func (h *Handler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authz := r.Header.Get("Authorization")
		if authz == "" {
			next.ServeHTTP(w, r)
			return
		}
		cred, ok := strings.CutPrefix(authz, "Bearer ")
		if !ok || cred == "" {
			unauthorized(w, r)
			return
		}
		var p principal
		if auth.IsAPIKey(cred) {
			if h.cfg.APIKeyLimiter != nil {
				sum := sha256.Sum256([]byte(cred))
				if ok, wait := h.cfg.APIKeyLimiter.Allow("key:" + base64.RawURLEncoding.EncodeToString(sum[:12])); !ok {
					server.TooMany(w, r, wait)
					return
				}
			}
			user, err := h.svc.AuthenticateAPIKey(r.Context(), cred)
			if err != nil {
				if !errors.Is(err, service.ErrUnauthorized) {
					h.log.ErrorContext(r.Context(), "api key lookup", "err", err)
					server.WriteProblem(w, r, server.Problem{Status: http.StatusInternalServerError})
					return
				}
				unauthorized(w, r)
				return
			}
			p = principal{user: user, apiKey: true}
		} else {
			user, err := h.svc.Authenticate(cred)
			if err != nil {
				unauthorized(w, r)
				return
			}
			p = principal{user: user}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}

func unauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="seniorkit"`)
	server.WriteProblem(w, r, server.Problem{Status: http.StatusUnauthorized, Detail: "missing or invalid credentials"})
}

// errNeedUser and errNeedAPIKey are mapped to 401.
var (
	errNeedUser   = errors.New("sign in required")
	errNeedAPIKey = errors.New("an API key is required")
)

// user returns the signed-in dashboard user. API keys are not accepted on
// dashboard routes: a leaked CLI key can upload, nothing else.
func user(ctx context.Context) (uuid.UUID, error) {
	p, ok := ctx.Value(principalKey{}).(principal)
	if !ok || p.apiKey {
		return uuid.Nil, errNeedUser
	}
	return p.user, nil
}

func apiKeyUser(ctx context.Context) (uuid.UUID, error) {
	p, ok := ctx.Value(principalKey{}).(principal)
	if !ok || !p.apiKey {
		return uuid.Nil, errNeedAPIKey
	}
	return p.user, nil
}

// problem maps an error to a problem body. Unexpected errors are logged and
// become a generic 500; their text never reaches the client.
func (h *Handler) problem(ctx context.Context, err error) apigen.Problem {
	var ve *service.ValidationError
	status, detail := http.StatusInternalServerError, ""
	var fields *[]struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	}
	switch {
	case errors.As(err, &ve):
		status, detail = http.StatusUnprocessableEntity, "the request content is invalid"
		fs := make([]struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		}, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fs = append(fs, struct {
				Field   string `json:"field"`
				Message string `json:"message"`
			}{f.Field, f.Message})
		}
		fields = &fs
	case errors.Is(err, errNeedUser), errors.Is(err, errNeedAPIKey), errors.Is(err, service.ErrUnauthorized):
		status, detail = http.StatusUnauthorized, "missing or invalid credentials"
		if errors.Is(err, errNeedAPIKey) {
			detail = errNeedAPIKey.Error()
		}
	case errors.Is(err, service.ErrInvalidCredentials):
		status, detail = http.StatusUnauthorized, service.ErrInvalidCredentials.Error()
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrEmailTaken), errors.Is(err, service.ErrProjectConflict), errors.Is(err, service.ErrAccountExists):
		status, detail = http.StatusConflict, err.Error()
	default:
		h.log.ErrorContext(ctx, "request failed", "err", err)
	}
	p := apigen.Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Errors: fields}
	if detail != "" {
		p.Detail = &detail
	}
	return p
}

// sign and verifySigned protect the OAuth state cookie from tampering.
func (h *Handler) sign(v string) string {
	m := hmac.New(sha256.New, h.cfg.StateKey)
	m.Write([]byte("oauth-state:" + v))
	return v + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (h *Handler) verifySigned(s string) (string, bool) {
	i := strings.LastIndexByte(s, '.')
	if i < 0 {
		return "", false
	}
	v := s[:i]
	return v, hmac.Equal([]byte(h.sign(v)), []byte(s))
}
