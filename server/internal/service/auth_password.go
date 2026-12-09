package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/jwt"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

// InviteUpgrade 用邀请码把 basic 升级为 cobuilder；registered_via 不变。
func (s *Service) InviteUpgrade(ctx context.Context, actor Actor, code string) (dto.InviteUpgradeResponse, error) {
	var out dto.InviteUpgradeResponse
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		user, err := tx.Users().LockByID(ctx, actor.UserID)
		if err != nil {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		if user.Authority == enum.AuthorityCobuilder {
			return msvcErrors.New(msvcErrors.EConflict).WithMessage("已是 cobuilder")
		}
		inv, err := s.lockValidInvite(ctx, tx, strings.TrimSpace(code))
		if err != nil {
			return err
		}
		if err := tx.Users().UpgradeAuthority(ctx, user.ID, enum.AuthorityCobuilder, s.now()); err != nil {
			return err
		}
		if err := tx.Invites().IncrementUsed(ctx, inv.ID); err != nil {
			return err
		}
		if err := tx.Invites().CreateUsage(ctx, inv.ID, user.ID); err != nil {
			return err
		}
		_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
			ActorType: "user", ActorID: user.PublicID, Action: "invite_upgrade",
			Target: "user:" + user.PublicID, CreatedAt: s.now(),
		})
		out = dto.InviteUpgradeResponse{Authority: enum.AuthorityCobuilder, Rigors: enum.RigorsFor(enum.AuthorityCobuilder)}
		return nil
	})
	return out, err
}

// ForgotPassword 恒定返回成功，避免账号枚举。
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	u, err := s.Repo.Users().ByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	plain := "pr_" + utils.RandomString(40)
	row := &repository.PasswordResetToken{
		UserID: u.ID, TokenHash: jwt.HashToken(plain),
		ExpiresAt: s.now().Add(30 * time.Minute), CreatedAt: s.now(),
	}
	if err := s.Repo.PasswordResets().Create(ctx, row); err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	// 邮件通道未接入：开发环境把令牌写到日志，生产只记录事件。
	if s.Cfg.Env != "prod" {
		slog.Info("密码重置令牌（邮件通道未接入）", "user", u.PublicID, "token", plain)
	}
	return nil
}

// ResetPassword 凭一次性令牌重置密码，并撤销全部刷新家族。
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		row, err := tx.PasswordResets().LockByHash(ctx, jwt.HashToken(strings.TrimSpace(token)))
		if err != nil || row.UsedAt != nil || s.now().After(row.ExpiresAt) {
			return msvcErrors.New(msvcErrors.EValidation).WithField("token", "令牌无效或已使用")
		}
		if err := tx.Users().UpdatePasswordHash(ctx, row.UserID, hash); err != nil {
			return err
		}
		if err := tx.PasswordResets().MarkUsed(ctx, row.ID, s.now()); err != nil {
			return err
		}
		_, err = tx.Tokens().RevokeAllForUser(ctx, row.UserID, s.now())
		return err
	})
}

// ChangePassword 校验旧密码后修改，并撤销全部刷新家族。
func (s *Service) ChangePassword(ctx context.Context, actor Actor, oldPassword, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		u, err := tx.Users().LockByID(ctx, actor.UserID)
		if err != nil {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		if !CheckPassword(u.PasswordHash, oldPassword) {
			return msvcErrors.New(msvcErrors.EValidation).WithField("old_password", "旧密码不正确")
		}
		if err := tx.Users().UpdatePasswordHash(ctx, u.ID, hash); err != nil {
			return err
		}
		_, err = tx.Tokens().RevokeAllForUser(ctx, u.ID, s.now())
		return err
	})
}
