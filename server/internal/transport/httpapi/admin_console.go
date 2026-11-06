// Package httpapi — admin console endpoints (05 §2, ADR-039).
//
// Everything under /admin/v1 is gated by requireAdmin and is allowed to expose
// the fields the user DTO strips: argument, provider, prompt_version, detail
// (06 §5). The read models live in store/admin.go.
package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/prompt"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// adminActor returns the operator's public id for audit rows.
func adminActor(r *http.Request) string { return mustUser(r).PublicID }

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 50, 1, 200)
	cursor := int64(queryInt(r, "cursor", 0, 0, 1<<30))
	users, err := s.DB.AdminListUsers(r.Context(), store.ListUsersFilter{
		Query:     strings.TrimSpace(r.URL.Query().Get("q")),
		Status:    r.URL.Query().Get("status"),
		Authority: r.URL.Query().Get("authority"),
		Cursor:    cursor,
		Limit:     limit,
	})
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	// The cursor is the row's internal id, which the DTO does not expose; the
	// client echoes back what it was given, so return it alongside.
	var next any
	if len(users) == limit {
		next = users[len(users)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users, "next_cursor": next})
}

func (s *Server) handleAdminListItems(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 50, 1, 200)
	var since *time.Time
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeErr(w, r, apperr.Validation("since 需为 RFC3339"))
			return
		}
		since = &t
	}
	items, err := s.DB.AdminListItems(r.Context(), store.ListItemsFilter{
		Query:  strings.TrimSpace(r.URL.Query().Get("q")),
		Status: r.URL.Query().Get("status"),
		TaskID: r.URL.Query().Get("task_id"),
		UserID: r.URL.Query().Get("user_id"),
		Since:  since,
		Cursor: int64(queryInt(r, "cursor", 0, 0, 1<<30)),
		Limit:  limit,
	})
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	var next any
	if len(items) == limit {
		next = items[len(items)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

func (s *Server) handleAdminAudit(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 100, 1, 500)
	var since *time.Time
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeErr(w, r, apperr.Validation("since 需为 RFC3339"))
			return
		}
		since = &t
	}
	entries, err := s.DB.AdminListAudit(r.Context(), store.ListAuditFilter{
		ActorID: strings.TrimSpace(r.URL.Query().Get("actor")),
		Action:  r.URL.Query().Get("action"),
		Since:   since,
		Cursor:  int64(queryInt(r, "cursor", 0, 0, 1<<30)),
		Limit:   limit,
	})
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	actions, err := s.DB.DistinctAuditActions(r.Context())
	if err != nil {
		actions = []string{}
	}
	var next any
	if len(entries) == limit {
		next = entries[len(entries)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "actions": actions, "next_cursor": next})
}

func (s *Server) handleAdminBilling(w http.ResponseWriter, r *http.Request) {
	now := utcNow()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	snap, err := s.DB.AdminBilling(r.Context(), today, now.AddDate(0, 0, -30))
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleAdminProviders(w http.ResponseWriter, r *http.Request) {
	var since *time.Time
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeErr(w, r, apperr.Validation("since 需为 RFC3339"))
			return
		}
		since = &t
	}
	groups, err := s.DB.AdminProviders(r.Context(), since)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (s *Server) handleAdminQuota(w http.ResponseWriter, r *http.Request) {
	poll := time.Duration(s.Settings.QuotaPollSeconds) * time.Second
	if poll <= 0 {
		poll = 10 * time.Minute
	}
	snaps, err := s.DB.AdminQuota(r.Context(), 2*poll, utcNow())
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	// The banner reads "the tightest window", so the server picks it rather than
	// letting each client reimplement the rule (B9: percentage, per model).
	tightest := ""
	best := -1
	for _, sn := range snaps {
		if sn.Percent > best {
			best = sn.Percent
			tightest = sn.WindowKind
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": snaps, "tightest": tightest})
}

func (s *Server) handleAdminPrompts(w http.ResponseWriter, r *http.Request) {
	blocks := prompt.DefaultBlocks()
	// Only block metadata is returned, never the text: the console is a preview
	// of the assembly order, and 06 §5 keeps prompt content off any client.
	type blockInfo struct {
		Key     string `json:"key"`
		Title   string `json:"title"`
		Chars   int    `json:"chars"`
		Version string `json:"version"`
	}
	entries := []struct {
		key, title, body string
	}{
		{"role", "角色与总则", blocks.Role},
		{"workflow", "工作流程", blocks.Workflow},
		{"budget", "检索预算", blocks.Budget},
		{"authority", "权威性判定", blocks.Authority},
		{"format_full", "输出模板（full）", blocks.FormatFull},
		{"format_norm", "输出模板（norm）", blocks.FormatNorm},
		{"format_lite", "输出模板（lite）", blocks.FormatLite},
		{"constraints", "强制约束", blocks.Constraints},
	}
	out := make([]blockInfo, 0, len(entries))
	for _, e := range entries {
		out = append(out, blockInfo{
			Key: e.key, Title: e.title, Chars: len([]rune(e.body)), Version: s.PromptVersion,
		})
	}
	versions, err := s.DB.AdminPromptVersions(r.Context(), 50)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	// Title order per rigor, matching prompt.Build (07 §1.2).
	assemblies := map[string]string{
		"full": "角色 → 工作流程 → 检索预算 → 权威性判定 → 输出模板（full）→ 强制约束（含禁用域名）",
		"norm": "角色 → 工作流程 → 检索预算 → 权威性判定 → 输出模板（norm）→ 强制约束（含禁用域名）",
		"lite": "角色 → 工作流程 → 检索预算 → 权威性判定 → 输出模板（lite）→ 强制约束（含禁用域名）",
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"blocks": out, "assemblies": assemblies, "versions": versions,
		"blocks_source": "embedded", "prompt_version": s.PromptVersion,
	})
}

func (s *Server) handleAdminGrantCredits(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
		Delta  int    `json:"delta"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	if req.UserID == "" {
		writeErr(w, r, apperr.Validation("user_id 必填"))
		return
	}
	if req.Delta <= 0 || req.Delta > 100000 {
		writeErr(w, r, apperr.Validation("赠送数量需在 1–100000 之间"))
		return
	}
	balance, err := s.DB.GrantCreditsAndAudit(r.Context(), adminActor(r), req.UserID, req.Delta, req.Reason)
	if err != nil {
		writeErr(w, r, apperr.NotFound())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": req.UserID, "delta": req.Delta, "credit_balance": balance,
	})
}

func (s *Server) handleAdminSetRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	if req.Role != RoleAdmin && req.Role != RoleUser {
		writeErr(w, r, apperr.Validation("role 只能是 admin 或 user"))
		return
	}
	id := r.PathValue("id")
	// An admin must not lock themselves out: the last admin is the only account
	// that can undo a role change.
	if req.Role == RoleUser && id == adminActor(r) {
		writeErr(w, r, apperr.Conflict("不能撤销自己的管理员权限"))
		return
	}
	role, err := s.DB.SetUserRoleAndAudit(r.Context(), adminActor(r), id, req.Role)
	if err != nil {
		writeErr(w, r, apperr.NotFound())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": id, "role": role})
}
