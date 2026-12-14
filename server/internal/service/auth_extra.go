package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// issueAuth 在同一事务内签发 access + refresh（refresh 属同一 family）。
func (s *Service) issueAuth(ctx context.Context, tx *repository.Tx, user *repository.User, familyID string, out *dto.AuthResponse) (string, error) {
	plain, hash, newFamily := s.JWT.NewRefreshToken()
	if familyID == "" {
		familyID = newFamily
	}
	now := s.now()
	row := &repository.RefreshToken{
		UserID: user.ID, JTIHash: hash, FamilyID: familyID,
		IssuedAt: now, ExpiresAt: now.Add(s.JWT.RefreshTTL()),
	}
	if err := tx.Tokens().Create(ctx, row); err != nil {
		return "", err
	}
	access, expiresIn, err := s.JWT.SignAccess(user.ID, user.PublicID, user.Role, user.Authority, familyID, now)
	if err != nil {
		return "", msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	*out = dto.AuthResponse{
		UserID: user.PublicID, Email: dto.MaskEmail(user.Email), Authority: user.Authority,
		RegisteredVia: user.RegisteredVia, Rigors: enum.RigorsFor(user.Authority),
		AccessToken: access, RefreshToken: plain, ExpiresIn: expiresIn,
	}
	return hash, nil
}

func (s *Service) lockValidInvite(ctx context.Context, tx *repository.Tx, code string) (*repository.InviteCode, error) {
	inv, err := tx.Invites().ByCode(ctx, code, true)
	if err != nil {
		return nil, msvcErrors.New(msvcErrors.EInviteInvalid)
	}
	if inv.Status != "active" || inv.UsedCount >= inv.MaxUses {
		return nil, msvcErrors.New(msvcErrors.EInviteInvalid)
	}
	if inv.ExpiresAt != nil && s.now().After(*inv.ExpiresAt) {
		return nil, msvcErrors.New(msvcErrors.EInviteInvalid)
	}
	return inv, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return strings.Contains(err.Error(), "duplicate key")
}

// Logout 撤销 access 令牌所属的刷新家族。
func (s *Service) Logout(ctx context.Context, bearer string) (dto.LogoutResponse, error) {
	claims, err := s.JWT.ParseAccess(strings.TrimSpace(bearer))
	if err != nil {
		return dto.LogoutResponse{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	n, err := s.Repo.Tokens().RevokeFamily(ctx, claims.FamilyID, s.now())
	if err != nil {
		return dto.LogoutResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return dto.LogoutResponse{Revoked: n}, nil
}

// DeleteAccount 注销账号：撤销令牌、禁用 Key、标记删除（D34）。
func (s *Service) DeleteAccount(ctx context.Context, actor Actor) (dto.DeleteAccountResponse, error) {
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		if _, err := tx.Users().LockByID(ctx, actor.UserID); err != nil {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		if _, err := tx.Tokens().RevokeAllForUser(ctx, actor.UserID, s.now()); err != nil {
			return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		if err := tx.APIKeys().DisableAllForUser(ctx, actor.UserID); err != nil {
			return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		if err := tx.Users().SoftDelete(ctx, actor.UserID, s.now()); err != nil {
			return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		return nil
	})
	if err != nil {
		return dto.DeleteAccountResponse{}, err
	}
	return dto.DeleteAccountResponse{Deleted: true}, nil
}

// SignupPolicy 读取运行期注册策略（system_config）。
func (s *Service) SignupPolicy(ctx context.Context) (dto.SignupPolicyResponse, error) {
	enabled := false
	if raw, err := s.Repo.Configs().Get(ctx, "public_signup_enabled"); err == nil {
		enabled = strings.TrimSpace(string(raw)) == "true"
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.SignupPolicyResponse{}, err
	}
	return dto.SignupPolicyResponse{
		PublicSignupEnabled: enabled,
		RequireInviteCode:   !enabled,
		InviteCodeOptional:  enabled,
	}, nil
}

// Me 返回当前账号信息。
func (s *Service) Me(ctx context.Context, actor Actor) (dto.MeResponse, error) {
	u, err := s.Repo.Users().ByID(ctx, actor.UserID)
	if err != nil {
		return dto.MeResponse{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	return dto.MeResponse{
		UserID: u.PublicID, Email: dto.MaskEmail(u.Email), Authority: u.Authority,
		RegisteredVia: u.RegisteredVia, Role: u.Role, Rigors: enum.RigorsFor(u.Authority),
		DefaultRigor: u.DefaultRigor, CreditBalance: u.CreditBalance,
		CreatedAt: u.CreatedAt.UTC(), UpgradedAt: u.UpgradedAt,
	}, nil
}

// UpdatePreferences 更新默认档位与提醒设置。
func (s *Service) UpdatePreferences(ctx context.Context, actor Actor, in dto.PreferencesRequest) (dto.PreferencesResponse, error) {
	u, err := s.Repo.Users().ByID(ctx, actor.UserID)
	if err != nil {
		return dto.PreferencesResponse{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	rigor := u.DefaultRigor
	if in.DefaultRigor != nil {
		if !enum.CanUseRigor(u.Authority, *in.DefaultRigor) {
			return dto.PreferencesResponse{}, msvcErrors.New(msvcErrors.EForbidden).WithMessage("当前等级不可使用该档位")
		}
		rigor = *in.DefaultRigor
	}
	warn := u.LowCreditWarnAbsolute
	if len(in.LowCreditWarnAbsolute) > 0 {
		if strings.TrimSpace(string(in.LowCreditWarnAbsolute)) == "null" {
			warn = nil
		} else {
			var n int
			if err := json.Unmarshal(in.LowCreditWarnAbsolute, &n); err != nil || n < 0 {
				return dto.PreferencesResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("low_credit_warn_absolute", "必须为非负整数或 null")
			}
			warn = &n
		}
	}
	alert := u.LowCreditAlertEnabled
	if in.LowCreditAlertEnabled != nil {
		alert = *in.LowCreditAlertEnabled
	}
	if err := s.Repo.Users().UpdatePreferences(ctx, u.ID, rigor, warn, alert); err != nil {
		return dto.PreferencesResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return dto.PreferencesResponse{DefaultRigor: rigor, LowCreditWarnAbsolute: warn, LowCreditAlertEnabled: alert}, nil
}
