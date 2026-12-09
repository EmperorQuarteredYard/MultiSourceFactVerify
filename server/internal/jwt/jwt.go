// Package jwt 提供访问令牌签发/验签与刷新令牌哈希原语（02 §5.2）。
// 业务校验（家族轮换、重放检测）在 service 层完成。
package jwt

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"

	"msfv/internal/utils"
)

// Claims 是访问令牌载荷；额外携带 family id 以便登出撤销整个刷新家族。
type Claims struct {
	UserID    int64  `json:"uid"`
	PublicID  string `json:"sub"`
	Role      string `json:"role"`
	Authority string `json:"authority"`
	FamilyID  string `json:"fid"`
	jwtlib.RegisteredClaims
}

// Manager 负责签发与验签；支持当前密钥 + 上一把密钥平滑轮换。
type Manager struct {
	secret     []byte
	prev       []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// New 构造 Manager。
func New(secret, previous string, accessTTL, refreshTTL time.Duration) *Manager {
	m := &Manager{secret: []byte(secret), accessTTL: accessTTL, refreshTTL: refreshTTL}
	if previous != "" {
		m.prev = []byte(previous)
	}
	return m
}

// AccessTTL 返回 access 有效期。
func (m *Manager) AccessTTL() time.Duration { return m.accessTTL }

// RefreshTTL 返回 refresh 有效期。
func (m *Manager) RefreshTTL() time.Duration { return m.refreshTTL }

// SignAccess 签发访问令牌，返回 token 与有效期秒数。
func (m *Manager) SignAccess(userID int64, publicID, role, authority, familyID string, now time.Time) (string, int, error) {
	claims := Claims{
		UserID: userID, PublicID: publicID, Role: role, Authority: authority, FamilyID: familyID,
		RegisteredClaims: jwtlib.RegisteredClaims{
			Subject:   publicID,
			ID:        utils.RandomString(16),
			IssuedAt:  jwtlib.NewNumericDate(now),
			ExpiresAt: jwtlib.NewNumericDate(now.Add(m.accessTTL)),
		},
	}
	tok := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, claims)
	s, err := tok.SignedString(m.secret)
	if err != nil {
		return "", 0, err
	}
	return s, int(m.accessTTL.Seconds()), nil
}

// ParseAccess 验签并返回 claims；过期或签名无效均返回错误。
func (m *Manager) ParseAccess(raw string) (*Claims, error) {
	parse := func(key []byte) (*Claims, error) {
		claims := &Claims{}
		_, err := jwtlib.ParseWithClaims(raw, claims, func(t *jwtlib.Token) (any, error) {
			if _, ok := t.Method.(*jwtlib.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("jwt: 非预期签名算法 %v", t.Header["alg"])
			}
			return key, nil
		}, jwtlib.WithValidMethods([]string{"HS256"}))
		return claims, err
	}
	claims, err := parse(m.secret)
	if err == nil {
		return claims, nil
	}
	if m.prev != nil {
		if c, err2 := parse(m.prev); err2 == nil {
			return c, nil
		}
	}
	return nil, errors.New("jwt: 令牌无效或已过期")
}

// NewRefreshToken 生成刷新令牌明文、哈希与家族 id。
func (m *Manager) NewRefreshToken() (plain, hash, familyID string) {
	plain = "rf_" + utils.RandomString(40)
	return plain, HashToken(plain), utils.RandomString(16)
}

// HashToken 返回令牌的 sha256 hex（库里只存哈希）。
func HashToken(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
