// Package httpapi — authentication middleware and principal resolution.
package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/ratelimit"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// AuthService is the auth facade the transport depends on.
type AuthService struct {
	Core *auth.Service
}

// Principal is the resolved caller.
type Principal = auth.Principal

// requireAPIKey authenticates via X-Api-Key (extension traffic).
func (s *Server) requireAPIKey(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-Api-Key")
		p, err := s.Auth.Core.AuthenticateAPIKey(c.Request.Context(), key)
		if err != nil {
			writeErr(c, err)
			c.Abort()
			return
		}
		c.Request = c.Request.WithContext(withPrincipal(c.Request.Context(), p))
		next(c)
	}
}

// requireUser accepts either a Bearer access token (user site) or an X-Api-Key
// (extension). Both resolve to the same account (B1).
func (s *Server) requireUser(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := s.resolveUser(c)
		if err != nil {
			writeErr(c, err)
			c.Abort()
			return
		}
		// Throttle writes only: reads are cheap and a client that is behind
		// should be able to catch up (D11). Fail-open on limiter errors.
		if isWriteMethod(c.Request.Method) && s.Limiter != nil {
			res := s.Limiter.Allow(c.Request.Context(), ratelimit.KeyFor(p.User.ID))
			if !res.Allowed {
				c.Header("Retry-After", strconv.Itoa(int(res.RetryAfter.Seconds()+0.5)))
				writeErr(c, apperr.RateLimited())
				c.Abort()
				return
			}
		}
		c.Request = c.Request.WithContext(withPrincipal(c.Request.Context(), p))
		next(c)
	}
}

// requireAdmin gates the admin console (ADR-039). It reuses the normal JWT and
// only checks `role = admin`; a valid non-admin token gets E_FORBIDDEN, not 401,
// so the client can tell "wrong account" from "not logged in".
func (s *Server) requireAdmin(next gin.HandlerFunc) gin.HandlerFunc {
	return s.requireUser(func(c *gin.Context) {
		u := mustUser(c)
		if u.Role != RoleAdmin {
			writeErr(c, apperr.Forbidden("需要管理员权限"))
			c.Abort()
			return
		}
		next(c)
	})
}

// Role values (ADR-039).
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

func isWriteMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
		return true
	}
	return false
}

// resolveUser prefers Bearer when present, else falls back to the API key.
func (s *Server) resolveUser(c *gin.Context) (*Principal, error) {
	r := c.Request
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		claims, err := s.Auth.Core.ParseAccess(strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			return nil, err
		}
		u, err := s.Store.UserByID(c.Request.Context(), claims.UserID)
		if err != nil {
			return nil, apperr.Unauthorized()
		}
		if u.Status != "active" {
			return nil, apperr.Unauthorized()
		}
		return &Principal{User: u}, nil
	}
	return s.Auth.Core.AuthenticateAPIKey(c.Request.Context(), r.Header.Get("X-Api-Key"))
}

func withPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxPrincipal, p)
}

// mustUser returns the caller; middleware guarantees presence.
func mustUser(c *gin.Context) *store.User {
	if p := principalFrom(c.Request.Context()); p != nil {
		return p.User
	}
	return nil
}

// callerKeyID returns the api key the request authenticated with, 0 for JWT
// callers. It travels onto the item so the worker can attribute the charge to a
// key (02 §4, gap 42).
func callerKeyID(c *gin.Context) int64 {
	if p := principalFrom(c.Request.Context()); p != nil && p.ViaAPIKey {
		return p.APIKeyID
	}
	return 0
}
