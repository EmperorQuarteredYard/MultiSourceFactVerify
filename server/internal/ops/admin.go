// Package ops 承载运维脚本命令（初始管理员、冒烟检查等），不进入 HTTP 路由。
package ops

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/repository"
	"msfv/internal/service"
	"msfv/internal/utils"
)

// CreateAdminInput 是 create-admin 子命令的输入。
type CreateAdminInput struct {
	Email     string
	Password  string
	Authority string
}

// ValidateCreateAdmin 校验输入；密码规则与注册一致（8–128、字母 + 数字）。
func ValidateCreateAdmin(in CreateAdminInput) error {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if email == "" || !strings.Contains(email, "@") || strings.HasPrefix(email, "@") || strings.HasSuffix(email, "@") {
		return fmt.Errorf("邮箱格式不正确")
	}
	if len(in.Password) < 8 || len(in.Password) > 128 {
		return fmt.Errorf("密码长度需为 8–128 字符")
	}
	letter, digit := false, false
	for _, r := range in.Password {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9':
			digit = true
		}
	}
	if !letter || !digit {
		return fmt.Errorf("密码需同时包含字母与数字")
	}
	if in.Authority != "" && in.Authority != enum.AuthorityBasic && in.Authority != enum.AuthorityCobuilder {
		return fmt.Errorf("authority 只能是 basic / cobuilder")
	}
	return nil
}

// EnsureAdmin 创建或提升一个管理员账号；已存在时重置密码并确保 role=admin。
// 初始管理员由运维脚本创建（05 §2），不提供默认账号。
func EnsureAdmin(ctx context.Context, repo *repository.Repository, in CreateAdminInput) (repository.User, bool, error) {
	if err := ValidateCreateAdmin(in); err != nil {
		return repository.User{}, false, err
	}
	email := strings.TrimSpace(strings.ToLower(in.Email))
	authority := in.Authority
	if authority == "" {
		authority = enum.AuthorityCobuilder
	}
	hash, err := service.HashPassword(in.Password)
	if err != nil {
		return repository.User{}, false, err
	}
	now := utils.RealClock{}.Now()

	var existing repository.User
	err = repo.DB.WithContext(ctx).Where("email = ?", email).First(&existing).Error
	if err == nil {
		updates := map[string]any{
			"password_hash": hash,
			"role":          enum.RoleAdmin,
			"status":        enum.StatusActive,
			"updated_at":    now,
		}
		if in.Authority != "" {
			updates["authority"] = authority
		}
		if err := repo.DB.WithContext(ctx).Model(&repository.User{}).Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
			return repository.User{}, false, err
		}
		existing.Role = enum.RoleAdmin
		existing.Status = enum.StatusActive
		if in.Authority != "" {
			existing.Authority = authority
		}
		return existing, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return repository.User{}, false, err
	}

	user := repository.User{
		PublicID:              utils.PublicID("u", 6),
		Email:                 email,
		PasswordHash:          hash,
		Authority:             authority,
		Role:                  enum.RoleAdmin,
		Status:                enum.StatusActive,
		CreditBalance:         0,
		RegisteredVia:         enum.RegisteredViaPublic,
		DefaultRigor:          enum.RigorFull,
		LowCreditAlertEnabled: true,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := repo.DB.WithContext(ctx).Create(&user).Error; err != nil {
		return repository.User{}, false, err
	}
	return user, true, nil
}
