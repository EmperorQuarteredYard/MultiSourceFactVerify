// Package httpapi — per-user preferences (D-1).
//
// Preferences are small, user-editable overrides of platform defaults: the
// low-credit reminder threshold, whether that reminder is shown at all, and the
// rigor a new task defaults to. They are stored as one JSON document per user in
// `system_config` under the key `user_prefs:<public_id>`, which keeps the table
// (already meant for runtime switches) from needing a schema change.
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// Preferences is the user-editable subset of platform defaults. Absent fields
// mean "use the platform default", so a partial PATCH only changes what it
// names.
type Preferences struct {
	// LowCreditWarn overrides Settings.CreditLowWarn. Nil = platform default.
	LowCreditWarn *int `json:"low_credit_warn,omitempty"`
	// LowCreditNotify turns the reminder off entirely. Nil = on.
	LowCreditNotify *bool `json:"low_credit_notify,omitempty"`
	// DefaultRigor overrides Settings.DefaultRigor for new tasks. Nil = default.
	DefaultRigor *string `json:"default_rigor,omitempty"`
}

func prefsKey(u *store.User) string { return "user_prefs:" + u.PublicID }

// loadPreferences reads the stored document; a missing or unreadable document
// means "no overrides", never an error the caller has to handle.
func (s *Server) loadPreferences(ctx context.Context, u *store.User) Preferences {
	var p Preferences
	raw, err := s.Store.GetConfig(ctx, prefsKey(u))
	if err != nil || raw == "" {
		return p
	}
	_ = json.Unmarshal([]byte(raw), &p)
	return p
}

// preferences returns the effective values: overrides applied over defaults.
func (s *Server) preferences(ctx context.Context, u *store.User) map[string]any {
	p := s.loadPreferences(ctx, u)
	warn := s.Settings.CreditLowWarn
	if p.LowCreditWarn != nil {
		warn = *p.LowCreditWarn
	}
	notify := true
	if p.LowCreditNotify != nil {
		notify = *p.LowCreditNotify
	}
	rigor := s.Settings.DefaultRigor
	if p.DefaultRigor != nil && enum.IsRigor(*p.DefaultRigor) {
		rigor = *p.DefaultRigor
	}
	return map[string]any{
		"low_credit_warn":   warn,
		"low_credit_notify": notify,
		"default_rigor":     rigor,
	}
}

// handlePatchPreferences applies a partial update and returns the effective
// values, so the client never has to merge defaults itself.
func (s *Server) handlePatchPreferences(c *gin.Context) {
	u := mustUser(c)
	var req struct {
		LowCreditWarn   *int    `json:"low_credit_warn"`
		LowCreditNotify *bool   `json:"low_credit_notify"`
		DefaultRigor    *string `json:"default_rigor"`
	}
	if err := decodeJSON(c, &req); err != nil {
		writeErr(c, err)
		return
	}
	if req.LowCreditWarn != nil && (*req.LowCreditWarn < 0 || *req.LowCreditWarn > 100000) {
		writeErr(c, apperr.Validation("提醒阈值需在 0–100000 之间"))
		return
	}
	if req.DefaultRigor != nil {
		if !enum.IsRigor(*req.DefaultRigor) {
			writeErr(c, apperr.Validation("档位取值不合法"))
			return
		}
		// The override cannot grant a rigor the account may not use (B7).
		if err := s.checkRigor(u.Authority, *req.DefaultRigor); err != nil {
			writeErr(c, err)
			return
		}
	}

	ctx := c.Request.Context()
	p := s.loadPreferences(ctx, u)
	if req.LowCreditWarn != nil {
		p.LowCreditWarn = req.LowCreditWarn
	}
	if req.LowCreditNotify != nil {
		p.LowCreditNotify = req.LowCreditNotify
	}
	if req.DefaultRigor != nil {
		p.DefaultRigor = req.DefaultRigor
	}
	if req.LowCreditWarn == nil && req.LowCreditNotify == nil && req.DefaultRigor == nil {
		writeErr(c, apperr.Validation("至少需要提供一个偏好项"))
		return
	}
	doc, _ := json.Marshal(p)
	if err := s.Store.SetConfig(ctx, prefsKey(u), string(doc)); err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	s.Store.Audit(ctx, "user", u.PublicID, "preferences_update", u.PublicID, string(doc))
	writeJSON(c, http.StatusOK, s.preferences(ctx, u))
}
