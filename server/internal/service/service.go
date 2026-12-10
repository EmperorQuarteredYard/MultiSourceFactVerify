// Package service 是业务层：鉴权、事务边界与用例编排（02 §3）。
// service 不感知传输协议，方法签名不出现 gin / http 类型。
package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"msfv/internal/config"
	"msfv/internal/domain/enum"
	"msfv/internal/jwt"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

// Service 持有底层能力与横切依赖。
type Service struct {
	Repo  *repository.Repository
	JWT   *jwt.Manager
	Cfg   *config.Config
	Clock utils.Clock

	enqueuer Enqueuer
}

// New 装配 service。
func New(cfg *config.Config, repo *repository.Repository) *Service {
	return &Service{
		Repo:  repo,
		JWT:   jwt.New(cfg.JWTSecret, cfg.JWTSecretPrev, cfg.AccessTTL, cfg.RefreshTTL),
		Cfg:   cfg,
		Clock: utils.RealClock{},
	}
}

// SetEnqueuer 注入核验队列（main 在构造 Engine 后调用）。
func (s *Service) SetEnqueuer(e Enqueuer) { s.enqueuer = e }

func (s *Service) enqueue(ctx context.Context, ids ...int64) {
	if s.enqueuer == nil || len(ids) == 0 {
		return
	}
	if err := s.enqueuer.EnqueueVerify(ctx, ids...); err != nil {
		slog.Warn("核验入队失败", "err", err)
	}
}

// Actor 是鉴权后的调用者。
type Actor struct {
	UserID    int64
	PublicID  string
	Role      string
	Authority string
	APIKeyID  *int64
}

// IsAdmin 判定管理员。
func (a Actor) IsAdmin() bool { return a.Role == enum.RoleAdmin }

// Credential 是原始凭据（由 controller 从请求头提取）。
type Credential struct {
	Bearer string
	APIKey string
}

// HashPassword 生成 bcrypt 哈希。
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword 校验密码。
func CheckPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// Verify 校验凭据并加载用户；needAdmin 要求 role = admin。
// 支持 JWT 与 API Key；account 级敏感操作走 VerifyJWT。
func (s *Service) Verify(ctx context.Context, cred Credential, needAdmin bool) (Actor, error) {
	raw := strings.TrimSpace(cred.Bearer)
	if raw == "" && cred.APIKey != "" {
		raw = cred.APIKey
	}
	if raw == "" {
		return Actor{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	if strings.HasPrefix(raw, "ak_") || strings.HasPrefix(raw, "ak_live_") {
		return s.verifyAPIKey(ctx, raw)
	}
	claims, err := s.JWT.ParseAccess(raw)
	if err != nil {
		return Actor{}, msvcErrors.Wrap(msvcErrors.EUnauthorized, err, "凭据无效")
	}
	user, err := s.Repo.Users().ByID(ctx, claims.UserID)
	if err != nil {
		return Actor{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	if user.Status != enum.StatusActive {
		return Actor{}, msvcErrors.New(msvcErrors.EForbidden).WithMessage("账号已被封禁")
	}
	actor := Actor{UserID: user.ID, PublicID: user.PublicID, Role: user.Role, Authority: user.Authority}
	if needAdmin && !actor.IsAdmin() {
		return Actor{}, msvcErrors.New(msvcErrors.EForbidden)
	}
	return actor, nil
}

func (s *Service) now() time.Time { return s.Clock.Now() }
