package contracttest

import (
	"context"
	"encoding/json"

	"gorm.io/datatypes"

	"msfv/internal/domain/enum"
	"msfv/internal/repository"
	"msfv/internal/service"
	"msfv/internal/utils"
)

// applySeed 落独立声明的种子数据。
func applySeed(repo *repository.Repository, s *Seed) error {
	ctx := context.Background()
	for key, val := range s.SystemConfig {
		raw, err := json.Marshal(val)
		if err != nil {
			return err
		}
		if err := repo.DB.WithContext(ctx).Exec(
			`INSERT INTO system_config(key, value_json) VALUES (?, ?)
			 ON CONFLICT (key) DO UPDATE SET value_json = EXCLUDED.value_json, updated_at = now()`,
			key, datatypes.JSON(raw)).Error; err != nil {
			return err
		}
	}
	for _, inv := range s.InviteCodes {
		status := inv.Status
		if status == "" {
			status = "active"
		}
		maxUses := inv.MaxUses
		if maxUses == 0 {
			maxUses = 1
		}
		row := &repository.InviteCode{
			Code: inv.Code, Status: status, MaxUses: maxUses,
			ExpiresAt: inv.ExpiresAt, CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Where("code = ?", inv.Code).
			FirstOrCreate(row, &repository.InviteCode{Code: inv.Code}).Error; err != nil {
			return err
		}
	}
	for _, su := range s.Users {
		authority := su.Authority
		if authority == "" {
			authority = enum.AuthorityBasic
		}
		role := su.Role
		if role == "" {
			role = enum.RoleUser
		}
		rigor := su.DefaultRigor
		if rigor == "" {
			rigor = enum.RigorFull
		}
		hash, err := service.HashPassword(su.Password)
		if err != nil {
			return err
		}
		now := utils.RealClock{}.Now()
		u := &repository.User{
			PublicID: utils.PublicID("u", 6), Email: su.Email, PasswordHash: hash,
			Authority: authority, Role: role, Status: enum.StatusActive,
			CreditBalance: su.Credits, RegisteredVia: enum.RegisteredViaPublic,
			DefaultRigor: rigor, LowCreditAlertEnabled: true, CreatedAt: now, UpdatedAt: now,
		}
		if err := repo.DB.WithContext(ctx).Where("email = ?", su.Email).FirstOrCreate(u).Error; err != nil {
			return err
		}
	}
	return nil
}
