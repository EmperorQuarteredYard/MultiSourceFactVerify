package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/datatypes"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

// AdminInviteCodes 列出邀请码。
func (s *Service) AdminInviteCodes(ctx context.Context, actor Actor, status string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Repo.Admin().InviteCodes(ctx, status, cursor, limit+1)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	next := int64(0)
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]any{
			"id": r.ID, "code": r.Code, "status": r.Status, "max_uses": r.MaxUses,
			"used_count": r.UsedCount, "expires_at": r.ExpiresAt, "note": r.Note, "created_at": r.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

// AdminCreateInvites 批量生成邀请码。
func (s *Service) AdminCreateInvites(ctx context.Context, actor Actor, count, maxUses int, expiresAt *time.Time, note string) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if count < 1 || count > 100 {
		return nil, msvcErrors.New(msvcErrors.EValidation).WithField("count", "范围 1–100")
	}
	if maxUses < 1 {
		maxUses = 1
	}
	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		code := "INV-" + utils.RandomString(6)
		row := &repository.InviteCode{
			Code: code, Status: "active", MaxUses: maxUses, ExpiresAt: expiresAt,
			Note: note, CreatedBy: &actor.UserID, CreatedAt: s.now(),
		}
		if err := s.Repo.Invites().Create(ctx, row); err != nil {
			return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		codes = append(codes, code)
	}
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "invite_create",
		Target: fmt.Sprintf("count:%d", count), CreatedAt: s.now(),
	})
	return map[string]any{"codes": codes, "count": count}, nil
}

// AdminDisableInvite 禁用邀请码。
func (s *Service) AdminDisableInvite(ctx context.Context, actor Actor, id int64) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	n, err := s.Repo.Admin().UpdateInviteStatus(ctx, id, "disabled")
	if err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	if n == 0 {
		return msvcErrors.New(msvcErrors.ENotFound)
	}
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "invite_disable",
		Target: fmt.Sprintf("invite:%d", id), CreatedAt: s.now(),
	})
	return nil
}

// AdminSignupPolicy 读取注册策略。
func (s *Service) AdminSignupPolicy(ctx context.Context, actor Actor) (dto.SignupPolicyResponse, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.SignupPolicyResponse{}, err
	}
	return s.SignupPolicy(ctx)
}

// AdminPatchSignupPolicy 切换公开注册并写审计。
func (s *Service) AdminPatchSignupPolicy(ctx context.Context, actor Actor, enabled bool, reason string) (dto.SignupPolicyResponse, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.SignupPolicyResponse{}, err
	}
	raw, _ := json.Marshal(enabled)
	rawReq, _ := json.Marshal(!enabled)
	if err := s.Repo.Configs().Set(ctx, "public_signup_enabled", datatypes.JSON(raw), &actor.UserID); err != nil {
		return dto.SignupPolicyResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	if err := s.Repo.Configs().Set(ctx, "require_invite_code", datatypes.JSON(rawReq), &actor.UserID); err != nil {
		return dto.SignupPolicyResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "signup_policy_patch",
		Target: fmt.Sprintf("public_signup_enabled:%t", enabled), CreatedAt: s.now(),
	})
	return dto.SignupPolicyResponse{PublicSignupEnabled: enabled, RequireInviteCode: !enabled, InviteCodeOptional: enabled}, nil
}

// AdminRiskEvents 返回注册风控事件。
func (s *Service) AdminRiskEvents(ctx context.Context, actor Actor, result, domain string, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Repo.Admin().RiskEvents(ctx, result, domain, limit)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]any{
			"id": r.ID, "email_domain": r.EmailDomain, "ip_hash": maskHash(r.IPHash),
			"result": r.Result, "reason": r.Reason, "created_at": r.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": nil, "total": nil}, nil
}

func maskHash(v *string) any {
	if v == nil {
		return nil
	}
	return dto.MaskHash(*v)
}
