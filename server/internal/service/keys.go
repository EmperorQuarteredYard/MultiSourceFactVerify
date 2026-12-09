package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/repository/cache"
	"msfv/internal/utils"
)

const apiKeyTTL = 5 * time.Minute

func generateAPIKey() (plain, prefix, hash string) {
	plain = "ak_live_" + hex.EncodeToString([]byte(utils.RandomString(16)))
	sum := sha256.Sum256([]byte(plain))
	return plain, plain[:12], hex.EncodeToString(sum[:])
}

// CreateKey 创建 API Key；完整明文只在本次响应出现。
func (s *Service) CreateKey(ctx context.Context, actor Actor, note string) (dto.KeyCreated, error) {
	note = strings.TrimSpace(note)
	if len(note) > 64 {
		return dto.KeyCreated{}, msvcErrors.New(msvcErrors.EValidation).WithField("note", "备注不得超过 64 字符")
	}
	plain, prefix, hash := generateAPIKey()
	now := s.now()
	row := &repository.APIKey{
		UserID: actor.UserID, PublicID: utils.PublicID("k", 6), KeyPrefix: prefix,
		KeyHash: hash, Note: note, Status: "active", CreatedAt: now,
	}
	if err := s.Repo.APIKeys().Create(ctx, row); err != nil {
		return dto.KeyCreated{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return dto.KeyCreated{
		KeyID: row.PublicID, Key: plain, KeyPrefix: prefix, Masked: dto.MaskAPIKey(plain),
		Note: note, Status: row.Status, CreatedAt: now.UTC(),
	}, nil
}

// ListKeys 返回用户 Key 列表。
func (s *Service) ListKeys(ctx context.Context, actor Actor, cursor string, limit int) (dto.Page[dto.KeyView], error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.Repo.APIKeys().ListByUser(ctx, actor.UserID, cursor, limit+1)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.Page[dto.KeyView]{}, msvcErrors.New(msvcErrors.EValidation).WithField("cursor", "游标非法")
		}
		return dto.Page[dto.KeyView]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		id := rows[len(rows)-1].PublicID
		next = &id
	}
	items := make([]dto.KeyView, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.KeyView{
			KeyID: r.PublicID, KeyPrefix: r.KeyPrefix, Masked: r.KeyPrefix + "****",
			Note: r.Note, Status: r.Status, LastUsedAt: r.LastUsedAt, CreatedAt: r.CreatedAt.UTC(),
		})
	}
	total, err := s.Repo.APIKeys().CountByUser(ctx, actor.UserID)
	if err != nil {
		return dto.Page[dto.KeyView]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return dto.NewPage(items, next, &total), nil
}

// DisableKey 禁用 Key（仅接受 disabled）。
func (s *Service) DisableKey(ctx context.Context, actor Actor, keyID string) (map[string]string, error) {
	row, err := s.Repo.APIKeys().ByPublicID(ctx, actor.UserID, keyID)
	if err != nil {
		return nil, msvcErrors.New(msvcErrors.ENotFound)
	}
	if _, err := s.Repo.APIKeys().UpdateStatus(ctx, actor.UserID, keyID, "disabled"); err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	s.Repo.Cache().APIKeys.Delete(ctx, row.KeyHash)
	return map[string]string{"key_id": keyID, "status": "disabled"}, nil
}

// DeleteKey 物理删除 Key。
func (s *Service) DeleteKey(ctx context.Context, actor Actor, keyID string) (map[string]any, error) {
	row, err := s.Repo.APIKeys().ByPublicID(ctx, actor.UserID, keyID)
	if err != nil {
		return nil, msvcErrors.New(msvcErrors.ENotFound)
	}
	n, err := s.Repo.APIKeys().Delete(ctx, actor.UserID, keyID)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	if n == 0 {
		return nil, msvcErrors.New(msvcErrors.ENotFound)
	}
	s.Repo.Cache().APIKeys.Delete(ctx, row.KeyHash)
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "user", ActorID: actor.PublicID, Action: "key_delete",
		Target: "key:" + row.KeyPrefix, CreatedAt: s.now(),
	})
	return map[string]any{"key_id": keyID, "deleted": true}, nil
}

// verifyAPIKey 校验 API Key（缓存优先），返回 Actor。
func (s *Service) verifyAPIKey(ctx context.Context, raw string) (Actor, error) {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	hash := hex.EncodeToString(sum[:])
	ck := s.Repo.Cache().APIKeys
	if e, ok := ck.Get(ctx, hash); ok {
		return Actor{UserID: e.UserID, PublicID: e.PublicID, Role: e.Role, Authority: e.Authority, APIKeyID: &e.KeyID}, nil
	}
	row, err := s.Repo.APIKeys().ByHash(ctx, hash)
	if err != nil || row.Status != "active" {
		return Actor{}, msvcErrors.New(msvcErrors.EKeyInvalid)
	}
	user, err := s.Repo.Users().ByID(ctx, row.UserID)
	if err != nil || user.Status != enum.StatusActive {
		return Actor{}, msvcErrors.New(msvcErrors.EKeyInvalid)
	}
	entry := cache.APIKeyEntry{
		UserID: user.ID, PublicID: user.PublicID, Role: user.Role,
		Authority: user.Authority, KeyID: row.ID,
	}
	ck.Set(ctx, hash, entry, apiKeyTTL)
	go func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.Repo.APIKeys().TouchLastUsed(c, row.ID, s.now()); err != nil {
			slog.Debug("更新 key last_used_at 失败", "err", err)
		}
	}()
	return Actor{UserID: user.ID, PublicID: user.PublicID, Role: user.Role, Authority: user.Authority, APIKeyID: &row.ID}, nil
}

// VerifyJWT 只接受 JWT（账户敏感操作不允许 API Key）。
func (s *Service) VerifyJWT(ctx context.Context, cred Credential) (Actor, error) {
	raw := strings.TrimSpace(cred.Bearer)
	if raw == "" || strings.HasPrefix(raw, "ak_") {
		return Actor{}, msvcErrors.New(msvcErrors.EForbidden).WithMessage("该操作需要登录态")
	}
	return s.Verify(ctx, cred, false)
}
