// Package httpapi — account, key, and profile endpoints (06 §2.1–2.2, §2.5).
package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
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

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !validEmail(email) {
		writeErr(w, r, apperr.Validation("邮箱格式不正确"))
		return
	}
	if len(req.Password) < 8 || len(req.Password) > 128 {
		writeErr(w, r, apperr.Validation("密码长度需为 8–128 个字符"))
		return
	}

	ctx := r.Context()
	authority := enum.AuthorityBasic
	via := enum.ViaPublic

	switch {
	case !s.Settings.PublicSignup:
		// Cold start: an invite code is mandatory.
		if strings.TrimSpace(req.InviteCode) == "" {
			writeErr(w, r, apperr.InviteInvalid())
			return
		}
		if err := s.consumeInvite(ctx, req.InviteCode, 0); err != nil {
			writeErr(w, r, err)
			return
		}
		authority, via = enum.AuthorityCobuilder, enum.ViaInvite

	default:
		// Public signup on: optional invite code upgrades the account. Risk checks
		// apply only to public registration (05 §1.2).
		if code := strings.TrimSpace(req.InviteCode); code != "" {
			if err := s.consumeInvite(ctx, code, 0); err != nil {
				writeErr(w, r, err)
				return
			}
			authority = enum.AuthorityCobuilder
			via = enum.ViaInvite
		} else {
			if err := s.runRiskChecks(ctx, email, clientIP(r)); err != nil {
				writeErr(w, r, err)
				return
			}
		}
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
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
	if err := s.DB.CreateUser(ctx, u); err != nil {
		if isDuplicate(err) {
			writeErr(w, r, apperr.Conflict("该邮箱已注册"))
			return
		}
		writeErr(w, r, apperr.Internal(err))
		return
	}
	if req.InviteCode != "" && via == enum.ViaInvite {
		_ = s.linkInviteUsage(ctx, req.InviteCode, u.ID)
	}
	tok, err := s.Auth.Core.Issue(ctx, u)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusCreated, registerResp{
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

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	u, err := s.DB.UserByEmail(r.Context(), email)
	if err != nil || !auth.CheckPassword(u.PasswordHash, req.Password) {
		// Never reveal which field was wrong (06 §2.1).
		writeErr(w, r, apperr.Unauthorized())
		return
	}
	if u.Status != enum.UserActive {
		writeErr(w, r, apperr.Unauthorized())
		return
	}
	tok, err := s.Auth.Core.Issue(r.Context(), u)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, loginResp{
		UserID: u.PublicID, Authority: u.Authority,
		Rigors:      enum.RigorsFor(u.Authority, s.liteAllowed(u.Authority)),
		AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresIn: tok.ExpiresIn,
	})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	u, tok, err := s.Auth.Core.Rotate(r.Context(), req.RefreshToken)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, loginResp{
		UserID: u.PublicID, Authority: u.Authority,
		Rigors:      enum.RigorsFor(u.Authority, s.liteAllowed(u.Authority)),
		AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresIn: tok.ExpiresIn,
	})
}

func (s *Server) handleSignupPolicy(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"public_signup_enabled": s.Settings.PublicSignup,
		"require_invite_code":   !s.Settings.PublicSignup,
	})
}

// handleMe is the account snapshot every client starts from. `role` decides
// whether the admin console lets the user in (ADR-039); without it the console
// has to guess, and a real admin would land on the 403 page.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":        u.PublicID,
		"email":          u.Email,
		"authority":      u.Authority,
		"role":           u.Role,
		"credits":        u.CreditBalance,
		"registered_via": u.RegisteredVia,
		"rigors":         enum.RigorsFor(u.Authority, s.liteAllowed(u.Authority)),
		"preferences":    s.preferences(r.Context(), u),
	})
}

func (s *Server) handleInviteUpgrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InviteCode string `json:"invite_code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	u := mustUser(r)
	if u.Authority == enum.AuthorityCobuilder {
		writeErr(w, r, apperr.Conflict("账号已是高等级，无需升级"))
		return
	}
	ctx := r.Context()
	if err := s.consumeInvite(ctx, req.InviteCode, u.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := s.DB.UpgradeAuthority(ctx, u.ID, enum.AuthorityCobuilder, utcNow()); err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	s.DB.Audit(ctx, "user", u.PublicID, "invite_upgrade", u.PublicID, "{}")
	writeJSON(w, http.StatusOK, map[string]any{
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
	ok, codeID, err := s.DB.ConsumeInviteCode(ctx, code, utcNow())
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.InviteInvalid()
	}
	if userID > 0 {
		_ = s.DB.RecordInviteUsage(ctx, codeID, userID)
	}
	// Remember the code id so register can record the usage after the user row
	// exists.
	pendingInviteCodeID.Store(code, codeID)
	return nil
}

func (s *Server) linkInviteUsage(ctx context.Context, code string, userID int64) error {
	if v, ok := pendingInviteCodeID.LoadAndDelete(code); ok {
		return s.DB.RecordInviteUsage(ctx, v.(int64), userID)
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
			_ = s.DB.RecordRiskEvent(ctx, domain, hashIP(ip), "reject", "blocked email domain")
			return apperr.RegistrationRejected()
		}
	}
	if s.Signup.IPLimit > 0 {
		n, err := s.DB.CountRiskEventsByIP(ctx, hashIP(ip), utcNow().Add(-s.Signup.RiskWindow))
		if err == nil && n >= s.Signup.IPLimit {
			_ = s.DB.RecordRiskEvent(ctx, domain, hashIP(ip), "reject", "ip registration limit")
			return apperr.RegistrationRejected()
		}
	}
	_ = s.DB.RecordRiskEvent(ctx, domain, hashIP(ip), "pass", "")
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

func (s *Server) handleKeysCreate(w http.ResponseWriter, r *http.Request) {
	var req keyCreateReq
	if err := decodeJSON(r, &req); err != nil && err.Error() != "EOF" {
		writeErr(w, r, err)
		return
	}
	u := mustUser(r)
	full, prefix, hash, publicID, err := auth.NewAPIKey()
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	k := &store.APIKey{
		UserID: u.ID, PublicID: publicID, KeyPrefix: prefix, KeyHash: hash,
		Note: req.Note, Status: "active",
	}
	if err := s.DB.CreateAPIKey(r.Context(), k); err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	// The full key is returned exactly once (06 §2.2).
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": k.PublicID, "key": full, "key_prefix": prefix, "note": k.Note,
		"status": "active", "created_at": utcNow().Format(time.RFC3339),
	})
}

func (s *Server) handleKeysList(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	keys, err := s.DB.ListAPIKeys(r.Context(), u.ID)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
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
	writeJSON(w, http.StatusOK, map[string]any{"keys": out})
}

// handleKeysPatch disables a key. Disabling is the frequent, reversible
// operation, so it gets its own verb rather than sharing DELETE with the
// irreversible removal (Q12 / A6).
func (s *Server) handleKeysPatch(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	if req.Status != "disabled" {
		writeErr(w, r, apperr.Validation("status 只接受 disabled"))
		return
	}
	if err := s.DB.DisableAPIKey(r.Context(), u.ID, id); err != nil {
		writeErr(w, r, apperr.NotFound())
		return
	}
	s.DB.Audit(r.Context(), "user", u.PublicID, "key_disable", id, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "disabled"})
}

// handleKeysDelete removes a key permanently (Q12 / A6). The audit row keeps the
// prefix only: the hash is what authenticates, so it never leaves the table.
func (s *Server) handleKeysDelete(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	id := r.PathValue("id")
	key, err := s.DB.APIKeyByUserAndPublicID(r.Context(), u.ID, id)
	if err != nil {
		writeErr(w, r, apperr.NotFound())
		return
	}
	if err := s.DB.DeleteAPIKey(r.Context(), u.ID, id); err != nil {
		writeErr(w, r, apperr.NotFound())
		return
	}
	s.DB.Audit(r.Context(), "user", u.PublicID, "key_delete", key.KeyPrefix, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "deleted": true})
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

func clientIP(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		if i := strings.IndexByte(v, ','); i > 0 {
			return strings.TrimSpace(v[:i])
		}
		return strings.TrimSpace(v)
	}
	host := r.RemoteAddr
	if i := strings.LastIndexByte(host, ':'); i > 0 {
		return host[:i]
	}
	return host
}

func hashIP(ip string) string {
	sum := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(sum[:12])
}
