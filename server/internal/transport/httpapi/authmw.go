// Package httpapi — authentication middleware and principal resolution.
package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// AuthService is the auth facade the transport depends on.
type AuthService struct {
	Core *auth.Service
}

// Principal is the resolved caller.
type Principal = auth.Principal

// requireAPIKey authenticates via X-Api-Key (extension traffic).
func (s *Server) requireAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Api-Key")
		p, err := s.Auth.Core.AuthenticateAPIKey(r.Context(), key)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		next(w, r.WithContext(withPrincipal(r.Context(), p)))
	}
}

// requireUser accepts either a Bearer access token (user site) or an X-Api-Key
// (extension). Both resolve to the same account (B1).
func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := s.resolveUser(r)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		next(w, r.WithContext(withPrincipal(r.Context(), p)))
	}
}

// resolveUser prefers Bearer when present, else falls back to the API key.
func (s *Server) resolveUser(r *http.Request) (*Principal, error) {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		claims, err := s.Auth.Core.ParseAccess(strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			return nil, err
		}
		u, err := s.DB.UserByID(r.Context(), claims.UserID)
		if err != nil {
			return nil, apperr.Unauthorized()
		}
		if u.Status != "active" {
			return nil, apperr.Unauthorized()
		}
		return &Principal{User: u}, nil
	}
	return s.Auth.Core.AuthenticateAPIKey(r.Context(), r.Header.Get("X-Api-Key"))
}

func withPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxPrincipal, p)
}

// mustUser returns the caller; middleware guarantees presence.
func mustUser(r *http.Request) *store.User {
	if p := principalFrom(r.Context()); p != nil {
		return p.User
	}
	return nil
}
