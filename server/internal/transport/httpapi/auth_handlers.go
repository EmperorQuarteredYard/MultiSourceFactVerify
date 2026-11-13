// Package httpapi — account, key, and profile endpoints (06 §2.1–2.2, §2.5).
package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/gin-gonic/gin"
	"strings"
	"sync"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// SignupService implements invite-code and public-registration rules (04 §2.3).
type SignupService struct {
	DB            *store.DB
	PublicSignup  bool
	BlockedDomain []string
	IPLimit       int
	RiskWindow    time.Duration
	LiteAllowed   func(authority string) bool
}

type registerReq struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	InviteCode string `json:"invite_code"`
}

type registerResp struct {
	UserID        string   `json:"user_id"`
	Email         string   `json:"email"`
	Authority     string   `json:"authority"`
	RegisteredVia string   `json:"registered_via"`
	Rigors        []string `json:"rigors"`
	AccessToken   string   `json:"access_token"`
	RefreshToken  string   `json:"refresh_token"`
	ExpiresIn     int      `json:"expires_in"`
}

func (s *Server) handleRegister(c *gin.Context) {
	var req registerReq
	if err := decodeJSON(c, &req); err != nil {
		writeErr(c, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !validEmail(email) {
		writeErr(c, apperr.Validation("邮箱格式不正确"))
		return
	}
	if len(req.Password) < 8 || len(req.Password) > 128 {
		writeErr(c, apperr.Validation("密码长度需为 8–128 个字符"))
		return
	}

	ctx := c.Request.Context()
	authority := enum.AuthorityBasic
	via := enum.ViaPublic

	switch {
	case !s.Settings.PublicSignup:
		// Cold start: an invite code is mandatory.
		if strings.TrimSpace(req.InviteCode) == "" {
			writeErr(c, apperr.InviteInvalid())
			return
		}
		if err := s.consumeInvite(ctx, req.InviteCode, 0); err != nil {
			writeErr(c, err)
			return
		}
		authority, via = enum.AuthorityCobuilder, enum.ViaInvite

	default:
		// Public signup on: optional invite code upgrades the account. Risk checks
		// apply only to public registration (05 §1.2).
		if code := strings.TrimSpace(req.InviteCode); code != "" {
			if err := s.consumeInvite(ctx, code, 0); err != nil {
				writeErr(c, err)
				return
			}
			authority = enum.AuthorityCobuilder
			via = enum.ViaInvite
		} else {
			if err := s.runRiskChecks(ctx, email, clientIP(c)); err != nil {
				writeErr(c, err)
				return
			}
		}
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	u := &store.User{
		PublicID:      idgen.UserID(),
		Email:         email,
		PasswordHash:  hash,
		Authority:     authority,
		Status:        enum.UserActive,
		CreditBalance: 0,
		RegisteredVia: via,
	}
	if err := s.Store.CreateUser(ctx, u); err != nil {
		if isDuplicate(err) {
			writeErr(c, apperr.Conflict("该邮箱已注册"))
			return
		}
		writeErr(c, apperr.Internal(err))
		return
	}
	if req.InviteCode != "" && via == enum.ViaInvite {
		_ = s.linkInviteUsage(ctx, req.InviteCode, u.ID)
	}
	tok, err := s.Auth.Core.Issue(ctx, u)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	writeJSON(c, http.StatusCreated, registerResp{
		UserID: u.PublicID, Email: u.Email, Authority: u.Authority, RegisteredVia: u.RegisteredVia,
		Rigors:      enum.RigorsFor(u.Authority, s.liteAllowed(u.Authority)),
		AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresIn: tok.ExpiresIn,
	})
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResp struct {
	UserID       string   `json:"user_id"`
	Authority    string   `json:"authority"`
	Rigors       []string `json:"rigors"`
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	ExpiresIn    int      `json:"expires_in"`
}

func (s *Server) handleLogin(c *gin.Context) {
	var req loginReq
	if err := decodeJSON(c, &req); err != nil {
		writeErr(c, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	u, err := s.Store.UserByEmail(c.Request.Context(), email)
	if err != nil || !auth.CheckPassword(u.PasswordHash, req.Password) {
		// Never reveal which field was wrong (06 §2.1).
		writeErr(c, apperr.Unauthorized())
		return
	}
	if u.Status != enum.UserActive {
		writeErr(c, apperr.Unauthorized())
		return
	}
	tok, err := s.Auth.Core.Issue(c.Request.Context(), u)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	writeJSON(c, http.StatusOK, loginResp{
		UserID: u.PublicID, Authority: u.Authority,
		Rigors:      enum.RigorsFor(u.Authority, s.liteAllowed(u.Authority)),
		AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresIn: tok.ExpiresIn,
	})
}

func (s *Server) handleRefresh(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(c, &req); err != nil {
		writeErr(c, err)
		return
	}
	u, tok, err := s.Auth.Core.Rotate(c.Request.Context(), req.RefreshToken)
	if err != nil {
		writeErr(c, err)
		return
	}
	writeJSON(c, http.StatusOK, loginResp{
		UserID: u.PublicID, Authority: u.Authority,
		Rigors:      enum.RigorsFor(u.Authority, s.liteAllowed(u.Authority)),
		AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresIn: tok.ExpiresIn,
	})
}

func (s *Server) handleSignupPolicy(c *gin.Context) {
	writeJSON(c, http.StatusOK, map[string]any{
		"public_signup_enabled": s.Settings.PublicSignup,
		"require_invite_code":   !s.Settings.PublicSignup,
	})
}

// handleMe is the account snapshot every client starts from. `role` decides
// whether the admin console lets the user in (ADR-039); without it the console
// has to guess, and a real admin would land on the 403 page.
func (s *Server) handleMe(c *gin.Context) {
	u := mustUser(c)
	writeJSON(c, http.StatusOK, map[string]any{
		"user_id":        u.PublicID,
		"email":          u.Email,
		"authority":      u.Authority,
		"role":           u.Role,
		"credits":        u.CreditBalance,
		"registered_via": u.RegisteredVia,
		"rigors":         enum.RigorsFor(u.Authority, s.liteAllowed(u.Authority)),
		"preferences":    s.preferences(c.Request.Context(), u),
	})
}

func (s *Server) handleInviteUpgrade(c *gin.Context) {
	var req struct {
		InviteCode string `json:"invite_code"`
	}
	if err := decodeJSON(c, &req); err != nil {
		writeErr(c, err)
		return
	}
	u := mustUser(c)
	if u.Authority == enum.AuthorityCobuilder {
		writeErr(c, apperr.Conflict("账号已是高等级，无需升级"))
		return
	}
	ctx := c.Request.Context()
	if err := s.consumeInvite(ctx, req.InviteCode, u.ID); err != nil {
		writeErr(c, err)
		return
	}
	if err := s.Store.UpgradeAuthority(ctx, u.ID, enum.AuthorityCobuilder, utcNow()); err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	s.Store.Audit(ctx, "user", u.PublicID, "invite_upgrade", u.PublicID, "{}")
	writeJSON(c, http.StatusOK, map[string]any{
		"authority": enum.AuthorityCobuilder,
		"rigors":    enum.RigorsFor(enum.AuthorityCobuilder, true),
	})
}

// consumeInvite validates and reserves one use of an invite code.
func (s *Server) consumeInvite(ctx context.Context, code string, userID int64) error {
	code = NormalizeInviteCode(code)
	if code == "" {
		return apperr.InviteInvalid()
	}
	ok, codeID, err := s.Store.ConsumeInviteCode(ctx, code, utcNow())
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.InviteInvalid()
	}
	if userID > 0 {
		_ = s.Store.RecordInviteUsage(ctx, codeID, userID)
	}
	// Remember the code id so register can record the usage after the user row
	// exists.
	pendingInviteCodeID.Store(code, codeID)
	return nil
}

func (s *Server) linkInviteUsage(ctx context.Context, code string, userID int64) error {
	if v, ok := pendingInviteCodeID.LoadAndDelete(code); ok {
		return s.Store.RecordInviteUsage(ctx, v.(int64), userID)
	}
	return nil
}

// NormalizeInviteCode is the single canonical form for invite codes.
//
// The MySQL schema compared with utf8mb4_0900_ai_ci, so INV-TEST-001 and
// inv-test-001 were the same row. PostgreSQL is case-sensitive, so the code is
// upper-cased on both write and lookup rather than relying on the collation.
func NormalizeInviteCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// pendingInviteCodeID bridges invite consumption to the post-insert usage row.
var pendingInviteCodeID sync.Map

func (s *Server) runRiskChecks(ctx context.Context, email string, ip string) error {
	domain := ""
	if i := strings.LastIndex(email, "@"); i >= 0 {
		domain = email[i+1:]
	}
	for _, d := range s.Signup.BlockedDomain {
		if strings.EqualFold(d, domain) {
			_ = s.Store.RecordRiskEvent(ctx, domain, hashIP(ip), "reject", "blocked email domain")
			return apperr.RegistrationRejected()
		}
	}
	if s.Signup.IPLimit > 0 {
		n, err := s.Store.CountRiskEventsByIP(ctx, hashIP(ip), utcNow().Add(-s.Signup.RiskWindow))
		if err == nil && n >= s.Signup.IPLimit {
			_ = s.Store.RecordRiskEvent(ctx, domain, hashIP(ip), "reject", "ip registration limit")
			return apperr.RegistrationRejected()
		}
	}
	_ = s.Store.RecordRiskEvent(ctx, domain, hashIP(ip), "pass", "")
	return nil
}

func (s *Server) liteAllowed(authority string) bool {
	if s.Signup == nil || s.Signup.LiteAllowed == nil {
		return authority == enum.AuthorityCobuilder
	}
	return s.Signup.LiteAllowed(authority)
}

// ---- keys ----

type keyCreateReq struct {
	Note string `json:"note"`
}

func (s *Server) handleKeysCreate(c *gin.Context) {
	var req keyCreateReq
	if err := decodeJSON(c, &req); err != nil && err.Error() != "EOF" {
		writeErr(c, err)
		return
	}
	u := mustUser(c)
	full, prefix, hash, publicID, err := auth.NewAPIKey()
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	k := &store.APIKey{
		UserID: u.ID, PublicID: publicID, KeyPrefix: prefix, KeyHash: hash,
		Note: req.Note, Status: "active",
	}
	if err := s.Store.CreateAPIKey(c.Request.Context(), k); err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	// The full key is returned exactly once (06 §2.2).
	writeJSON(c, http.StatusCreated, map[string]any{
		"id": k.PublicID, "key": full, "key_prefix": prefix, "note": k.Note,
		"status": "active", "created_at": utcNow().Format(time.RFC3339),
	})
}

func (s *Server) handleKeysList(c *gin.Context) {
	u := mustUser(c)
	keys, err := s.Store.ListAPIKeys(c.Request.Context(), u.ID)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		item := map[string]any{
			"id": k.PublicID, "key_prefix": k.KeyPrefix + "…", "note": k.Note,
			"status": k.Status, "created_at": k.CreatedAt.UTC().Format(time.RFC3339),
		}
		if k.LastUsedAt != nil {
			item["last_used_at"] = k.LastUsedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	writeJSON(c, http.StatusOK, map[string]any{"keys": out})
}

// handleKeysPatch disables a key. Disabling is the frequent, reversible
// operation, so it gets its own verb rather than sharing DELETE with the
// irreversible removal (Q12 / A6).
func (s *Server) handleKeysPatch(c *gin.Context) {
	u := mustUser(c)
	id := c.Param("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(c, &req); err != nil {
		writeErr(c, err)
		return
	}
	if req.Status != "disabled" {
		writeErr(c, apperr.Validation("status 只接受 disabled"))
		return
	}
	if err := s.Store.DisableAPIKey(c.Request.Context(), u.ID, id); err != nil {
		writeErr(c, apperr.NotFound())
		return
	}
	s.Store.Audit(c.Request.Context(), "user", u.PublicID, "key_disable", id, "{}")
	writeJSON(c, http.StatusOK, map[string]any{"id": id, "status": "disabled"})
}

// handleKeysDelete removes a key permanently (Q12 / A6). The audit row keeps the
// prefix only: the hash is what authenticates, so it never leaves the table.
func (s *Server) handleKeysDelete(c *gin.Context) {
	u := mustUser(c)
	id := c.Param("id")
	key, err := s.Store.APIKeyByUserAndPublicID(c.Request.Context(), u.ID, id)
	if err != nil {
		writeErr(c, apperr.NotFound())
		return
	}
	if err := s.Store.DeleteAPIKey(c.Request.Context(), u.ID, id); err != nil {
		writeErr(c, apperr.NotFound())
		return
	}
	s.Store.Audit(c.Request.Context(), "user", u.PublicID, "key_delete", key.KeyPrefix, "{}")
	writeJSON(c, http.StatusOK, map[string]any{"id": id, "deleted": true})
}

func validEmail(s string) bool {
	at := strings.LastIndex(s, "@")
	return at > 0 && at < len(s)-1 && strings.Contains(s[at+1:], ".")
}

// isDuplicate reports a unique-constraint violation. MySQL said "Duplicate
// entry"; PostgreSQL says `duplicate key value violates unique constraint
// "uk_…"` (SQLSTATE 23505) — both contain "duplicate", so the check stays a
// string match rather than dragging the driver's error type into transport.
func isDuplicate(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "duplicate")
}

func clientIP(c *gin.Context) string {
	if v := c.GetHeader("X-Forwarded-For"); v != "" {
		if i := strings.IndexByte(v, ','); i > 0 {
			return strings.TrimSpace(v[:i])
		}
		return strings.TrimSpace(v)
	}
	host := c.Request.RemoteAddr
	if i := strings.LastIndexByte(host, ':'); i > 0 {
		return host[:i]
	}
	return host
}

func hashIP(ip string) string {
	sum := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(sum[:12])
}
