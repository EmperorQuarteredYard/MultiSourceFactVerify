package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/jwt"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// disposableDomains 是注册风控的最小黑名单（可运营期扩充）。
var disposableDomains = map[string]bool{
	"mailinator.com": true, "tempmail.com": true, "guerrillamail.com": true,
	"10minutemail.com": true, "yopmail.com": true, "trashmail.com": true,
}

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func validateEmail(email string) error {
	if email == "" || len(email) > 254 || !emailRe.MatchString(email) {
		return msvcErrors.New(msvcErrors.EValidation).WithField("email", "邮箱格式不合法")
	}
	return nil
}

func validatePassword(pw string) error {
	if len(pw) < 8 || len(pw) > 128 {
		return msvcErrors.New(msvcErrors.EValidation).WithField("password", "密码长度需为 8–128 字符")
	}
	hasLetter, hasDigit := false, false
	for _, r := range pw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			hasLetter = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return msvcErrors.New(msvcErrors.EValidation).WithField("password", "密码需同时包含字母与数字")
	}
	return nil
}

// Register 处理注册（邀请码 / 公开 / 风控）。
func (s *Service) Register(ctx context.Context, in dto.RegisterRequest) (dto.AuthResponse, error) {
	email := normalizeEmail(in.Email)
	if err := validateEmail(email); err != nil {
		return dto.AuthResponse{}, err
	}
	if err := validatePassword(in.Password); err != nil {
		return dto.AuthResponse{}, err
	}
	policy, err := s.SignupPolicy(ctx)
	if err != nil {
		return dto.AuthResponse{}, err
	}
	if policy.RequireInviteCode && strings.TrimSpace(in.InviteCode) == "" {
		return dto.AuthResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("invite_code", "当前必须填写邀请码")
	}
	if domain := email[strings.LastIndex(email, "@")+1:]; disposableDomains[domain] {
		_ = s.Repo.AddSignupRiskEvent(ctx, &repository.SignupRiskEvent{
			EmailDomain: domain, Result: "reject", Reason: "临时邮箱域名", CreatedAt: s.now(),
		})
		return dto.AuthResponse{}, msvcErrors.New(msvcErrors.ERegistrationRejected)
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return dto.AuthResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	authority, via := enum.AuthorityBasic, enum.RegisteredViaPublic
	var out dto.AuthResponse
	err = s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		if _, err := tx.Users().ByEmail(ctx, email); err == nil {
			return msvcErrors.New(msvcErrors.EConflict).WithMessage("邮箱已注册")
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var invite *repository.InviteCode
		if code := strings.TrimSpace(in.InviteCode); code != "" {
			inv, err := s.lockValidInvite(ctx, tx, code)
			if err != nil {
				return err
			}
			invite = inv
			authority, via = enum.AuthorityCobuilder, enum.RegisteredViaInvite
		}
		user := &repository.User{
			PublicID: utils.PublicID("u", 6), Email: email, PasswordHash: hash,
			Authority: authority, Role: enum.RoleUser, Status: enum.StatusActive,
			RegisteredVia: via, DefaultRigor: enum.RigorFull, LowCreditAlertEnabled: true,
			CreatedAt: s.now(), UpdatedAt: s.now(),
		}
		if err := tx.Users().Create(ctx, user); err != nil {
			if isUniqueViolation(err) {
				return msvcErrors.New(msvcErrors.EConflict).WithMessage("邮箱已注册")
			}
			return err
		}
		if invite != nil {
			if err := tx.Invites().IncrementUsed(ctx, invite.ID); err != nil {
				return err
			}
			if err := tx.Invites().CreateUsage(ctx, invite.ID, user.ID); err != nil {
				return err
			}
		}
		_, err := s.issueAuth(ctx, tx, user, "", &out)
		return err
	})
	return out, err
}

// Login 处理登录；失败不区分原因，避免账号枚举。
func (s *Service) Login(ctx context.Context, in dto.LoginRequest) (dto.AuthResponse, error) {
	email := normalizeEmail(in.Email)
	var out dto.AuthResponse
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		user, err := tx.Users().ByEmail(ctx, email)
		if err != nil || !CheckPassword(user.PasswordHash, in.Password) {
			return msvcErrors.New(msvcErrors.EUnauthorized).WithMessage("邮箱或密码错误")
		}
		if user.Status != enum.StatusActive {
			return msvcErrors.New(msvcErrors.EUnauthorized).WithMessage("邮箱或密码错误")
		}
		_, err = s.issueAuth(ctx, tx, user, "", &out)
		return err
	})
	return out, err
}

// Refresh 轮换刷新令牌；重放检测会撤销整族。
func (s *Service) Refresh(ctx context.Context, refreshToken string) (dto.AuthResponse, error) {
	hash := jwt.HashToken(strings.TrimSpace(refreshToken))
	var out dto.AuthResponse
	replay := false
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		row, err := tx.Tokens().LockByHash(ctx, hash)
		if err != nil {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		if row.RevokedAt != nil {
			if _, err := tx.Tokens().RevokeFamily(ctx, row.FamilyID, s.now()); err != nil {
				return err
			}
			replay = true
			return nil
		}
		if s.now().After(row.ExpiresAt) {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		user, err := tx.Users().ByID(ctx, row.UserID)
		if err != nil || user.Status != enum.StatusActive {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		newHash, err := s.issueAuth(ctx, tx, user, row.FamilyID, &out)
		if err != nil {
			return err
		}
		return tx.Tokens().Revoke(ctx, row.ID, newHash, s.now())
	})
	if err != nil {
		return dto.AuthResponse{}, err
	}
	if replay {
		return dto.AuthResponse{}, msvcErrors.New(msvcErrors.EUnauthorized).WithMessage("凭据已失效，请重新登录")
	}
	return out, nil
}
