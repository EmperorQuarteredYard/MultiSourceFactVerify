package service

import (
	"context"
	"time"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// AdminUsers 返回用户列表。
func (s *Service) AdminUsers(ctx context.Context, actor Actor, q, authority, role, status string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Repo.Admin().ListUsers(ctx, q, authority, role, status, cursor, limit+1)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	next := int64(0)
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	items := make([]dto.AdminUserView, 0, len(rows))
	for _, u := range rows {
		keys, _ := s.Repo.Admin().UserKeyCount(ctx, u.ID)
		items = append(items, dto.AdminUserView{
			UserID: u.PublicID, Email: dto.MaskEmail(u.Email), Authority: u.Authority, Role: u.Role,
			Status: u.Status, CreditBalance: u.CreditBalance, RegisteredVia: u.RegisteredVia,
			Keys: keys, CreatedAt: u.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

// AdminUserDetail 返回用户详情。
func (s *Service) AdminUserDetail(ctx context.Context, actor Actor, userID string) (dto.AdminUserDetail, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.AdminUserDetail{}, err
	}
	u, err := s.Repo.Users().ByPublicID(ctx, userID)
	if err != nil {
		return dto.AdminUserDetail{}, msvcErrors.New(msvcErrors.ENotFound)
	}
	keys, _ := s.Repo.Admin().UserKeyCount(ctx, u.ID)
	consume, _ := s.Repo.Admin().UserConsumeSum(ctx, u.ID, 30)
	batches, _ := s.Repo.Admin().RecentBatches(ctx, u.ID, 5)
	recent := make([]map[string]any, 0, len(batches))
	for _, b := range batches {
		recent = append(recent, map[string]any{
			"batch_id": b.BatchID, "batch_name": b.BatchName, "stage": b.Stage,
			"rigor": b.Rigor, "total_tasks": b.TotalTasks, "created_at": b.CreatedAt,
		})
	}
	return dto.AdminUserDetail{
		AdminUserView: dto.AdminUserView{
			UserID: u.PublicID, Email: dto.MaskEmail(u.Email), Authority: u.Authority, Role: u.Role,
			Status: u.Status, CreditBalance: u.CreditBalance, RegisteredVia: u.RegisteredVia,
			Keys: keys, CreatedAt: u.CreatedAt.UTC(),
		},
		DefaultRigor: u.DefaultRigor, Consume30d: consume, RecentBatches: recent,
		UpgradedAt: u.UpgradedAt,
	}, nil
}

// AdminPatchUser 调整状态 / 等级 / 角色；封禁会撤销刷新令牌并禁用 Key。
func (s *Service) AdminPatchUser(ctx context.Context, actor Actor, userID string, status, authority, role *string) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	fields := map[string]any{}
	if status != nil {
		if *status != enum.StatusActive && *status != enum.StatusSuspended {
			return msvcErrors.New(msvcErrors.EValidation).WithField("status", "必须为 active / suspended")
		}
		fields["status"] = *status
	}
	if authority != nil {
		if *authority != enum.AuthorityBasic && *authority != enum.AuthorityCobuilder {
			return msvcErrors.New(msvcErrors.EValidation).WithField("authority", "必须为 basic / cobuilder")
		}
		fields["authority"] = *authority
	}
	if role != nil {
		if *role != enum.RoleUser && *role != enum.RoleAdmin {
			return msvcErrors.New(msvcErrors.EValidation).WithField("role", "必须为 user / admin")
		}
		fields["role"] = *role
	}
	if len(fields) == 0 {
		return msvcErrors.New(msvcErrors.EValidation).WithField("body", "至少提供一个字段")
	}
	u, err := s.Repo.Users().ByPublicID(ctx, userID)
	if err != nil {
		return msvcErrors.New(msvcErrors.ENotFound)
	}
	if err := s.Repo.Admin().UpdateUser(ctx, u.ID, fields); err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	if status != nil && *status == enum.StatusSuspended {
		_, _ = s.Repo.Tokens().RevokeAllForUser(ctx, u.ID, s.now())
		_ = s.Repo.APIKeys().DisableAllForUser(ctx, u.ID)
	}
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "user_patch",
		Target: "user:" + u.PublicID, CreatedAt: s.now(),
	})
	return nil
}

// AdminResetPassword 管理员直接重置用户密码（D31）：撤销该用户全部 refresh 家族并写审计。
func (s *Service) AdminResetPassword(ctx context.Context, actor Actor, userID, newPassword string) (dto.AdminResetPasswordResponse, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.AdminResetPasswordResponse{}, err
	}
	if err := validatePassword(newPassword); err != nil {
		return dto.AdminResetPasswordResponse{}, err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return dto.AdminResetPasswordResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var out dto.AdminResetPasswordResponse
	err = s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		u, err := tx.Users().ByPublicID(ctx, userID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		if err := tx.Users().UpdatePasswordHash(ctx, u.ID, hash); err != nil {
			return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		if _, err := tx.Tokens().RevokeAllForUser(ctx, u.ID, s.now()); err != nil {
			return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		out = dto.AdminResetPasswordResponse{UserID: u.PublicID, Reset: true}
		return s.Repo.AddAudit(ctx, &repository.AuditLog{
			ActorType: "admin", ActorID: actor.PublicID, Action: "password_reset_admin",
			Target: "user:" + u.PublicID, CreatedAt: s.now(),
		})
	})
	return out, err
}

// AdminGrantCredits 赠送积分并写流水与审计。
func (s *Service) AdminGrantCredits(ctx context.Context, actor Actor, in dto.GrantCreditsRequest) (dto.GrantCreditsResponse, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.GrantCreditsResponse{}, err
	}
	if in.Credits < 1 || in.Credits > 10000 {
		return dto.GrantCreditsResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("credits", "范围 1–10000")
	}
	var out dto.GrantCreditsResponse
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		u, err := tx.Users().ByPublicID(ctx, in.UserID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		balance, err := tx.Users().AddBalance(ctx, u.ID, in.Credits)
		if err != nil {
			return err
		}
		ledger := &repository.CreditLedger{
			UserID: u.ID, Delta: in.Credits, BalanceAfter: balance, Type: "grant",
			RefType: "grant", RefID: actor.PublicID, CreatedAt: s.now(),
		}
		if err := tx.Billing().AppendLedger(ctx, ledger); err != nil {
			return err
		}
		out = dto.GrantCreditsResponse{UserID: u.PublicID, Credits: in.Credits, BalanceAfter: balance, LedgerID: ledger.ID}
		return s.Repo.AddAudit(ctx, &repository.AuditLog{
			ActorType: "admin", ActorID: actor.PublicID, Action: "credits_grant",
			Target: "user:" + u.PublicID, CreatedAt: s.now(),
		})
	})
	return out, err
}

// AdminReconcile 对账（07 §7.6）。
func (s *Service) AdminReconcile(ctx context.Context, actor Actor, day time.Time) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	end := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).Add(24 * time.Hour)
	ledgerSum, err := s.Repo.Admin().LedgerSum(ctx, end)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	balanceSum, err := s.Repo.Admin().UsersBalanceSum(ctx)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	consume, _ := s.Repo.Admin().ConsumeCount(ctx, day)
	missing, _ := s.Repo.Admin().MissingCharge(ctx, day)
	if missing == nil {
		missing = []int64{}
	}
	return map[string]any{
		"date": day.Format("2006-01-02"), "ledger_sum": ledgerSum, "users_balance_sum": balanceSum,
		"balanced": ledgerSum == balanceSum, "consume_records": consume,
		"charged_annotation_tasks": consume, "missing_charge": missing,
	}, nil
}
