// Package auth provides password hashing, JWT access tokens, opaque refresh
// tokens, and API key generation/validation.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

// Service owns token issuance and credential checks.
type Service struct {
	secret      []byte
	accessTTL   time.Duration
	refreshTTL  time.Duration
	db          *store.DB
	rdb         *redis.Client
	keyCacheTTL time.Duration
}

func New(db *store.DB, rdb *redis.Client, secret string, accessTTL, refreshTTL time.Duration) *Service {
	return &Service{
		secret:      []byte(secret),
		accessTTL:   accessTTL,
		refreshTTL:  refreshTTL,
		db:          db,
		rdb:         rdb,
		keyCacheTTL: 5 * time.Minute, // 04 §2.1
	}
}

// HashPassword produces a bcrypt hash. Cost is bcrypt.DefaultCost.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword verifies a plaintext password against a hash.
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// Claims are the JWT access token claims.
type Claims struct {
	UserID    int64  `json:"uid"`
	PublicID  string `json:"sub"`
	Authority string `json:"auth"`
	jwt.RegisteredClaims
}

// Tokens is the response to login/refresh.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

// Issue mints an access token and a fresh opaque refresh token. The refresh
// token's hash is stored in Redis under the user's rotation slot, so presenting
// an old token after rotation fails (06 §2.1).
func (s *Service) Issue(ctx context.Context, u *store.User) (*Tokens, error) {
	now := time.Now().UTC()
	claims := Claims{
		UserID:    u.ID,
		PublicID:  u.PublicID,
		Authority: u.Authority,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.PublicID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
			Issuer:    "msfv",
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return nil, err
	}
	raw, hash, err := newRefreshToken(u.ID)
	if err != nil {
		return nil, err
	}
	if err := s.rdb.Set(ctx, refreshKey(u.ID), hash, s.refreshTTL).Err(); err != nil {
		return nil, err
	}
	return &Tokens{AccessToken: tok, RefreshToken: raw, ExpiresIn: int(s.accessTTL.Seconds())}, nil
}

// Rotate validates a refresh token and issues a new pair, invalidating the old.
func (s *Service) Rotate(ctx context.Context, raw string) (*store.User, *Tokens, error) {
	userID, hash, ok := parseRefreshToken(raw)
	if !ok {
		return nil, nil, apperr.Unauthorized()
	}
	// Atomic compare-and-delete: only the current token can be rotated.
	script := redis.NewScript(`
		local cur = redis.call('GET', KEYS[1])
		if cur == ARGV[1] then
			redis.call('DEL', KEYS[1])
			return 1
		end
		return 0`)
	res, err := script.Run(ctx, s.rdb, []string{refreshKey(userID)}, hash).Int()
	if err != nil {
		return nil, nil, err
	}
	if res != 1 {
		return nil, nil, apperr.Unauthorized()
	}
	u, err := s.db.UserByID(ctx, userID)
	if err != nil {
		return nil, nil, apperr.Unauthorized()
	}
	t, err := s.Issue(ctx, u)
	if err != nil {
		return nil, nil, err
	}
	return u, t, nil
}

// ParseAccess validates an access token and returns its claims.
func (s *Service) ParseAccess(raw string) (*Claims, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return s.secret, nil
	}, jwt.WithIssuer("msfv"))
	if err != nil {
		return nil, apperr.Unauthorized()
	}
	return &claims, nil
}

// Principal is the authenticated caller resolved by middleware.
type Principal struct {
	User      *store.User
	APIKeyID  int64
	ViaAPIKey bool
}

// AuthenticateAPIKey validates an X-Api-Key value, using a 5-minute cache.
func (s *Service) AuthenticateAPIKey(ctx context.Context, raw string) (*Principal, error) {
	if raw == "" {
		return nil, apperr.KeyInvalid()
	}
	hash := hashKey(raw)
	cacheKey := "apikey:" + hash

	if vals, err := s.rdb.HMGet(ctx, cacheKey, "uid", "kid").Result(); err == nil && len(vals) == 2 && vals[0] != nil {
		var uid, kid int64
		fmt.Sscan(fmt.Sprint(vals[0]), &uid)
		fmt.Sscan(fmt.Sprint(vals[1]), &kid)
		if uid > 0 {
			u, err := s.db.UserByID(ctx, uid)
			if err != nil {
				return nil, apperr.KeyInvalid()
			}
			if u.Status != "active" {
				return nil, apperr.KeyInvalid()
			}
			return &Principal{User: u, APIKeyID: kid, ViaAPIKey: true}, nil
		}
	}

	k, err := s.db.APIKeyByHash(ctx, hash)
	if err != nil {
		return nil, apperr.KeyInvalid()
	}
	u, err := s.db.UserByID(ctx, k.UserID)
	if err != nil || u.Status != "active" {
		return nil, apperr.KeyInvalid()
	}
	_ = s.rdb.HSet(ctx, cacheKey, "uid", u.ID, "kid", k.ID).Err()
	_ = s.rdb.Expire(ctx, cacheKey, s.keyCacheTTL).Err()
	go s.db.TouchAPIKey(context.Background(), k.ID, time.Now().UTC())
	return &Principal{User: u, APIKeyID: k.ID, ViaAPIKey: true}, nil
}

// NewAPIKey generates a key, returning the full value (shown once) and its parts.
func NewAPIKey() (full, prefix, hash, publicID string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return
	}
	body := base64.RawURLEncoding.EncodeToString(buf)
	full = "ak_live_" + body
	prefix = full[:16]
	hash = hashKey(full)
	publicID = "k_" + full[8:16]
	return
}

func hashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newRefreshToken(userID int64) (raw, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return
	}
	// Layout: rf.<userIDHex>.<secret>. The user id lets Rotate locate the
	// rotation slot without a database scan. The id is zero-padded to a fixed
	// 16 hex characters so small ids (1, 2, …) still decode on the way back.
	raw = fmt.Sprintf("rf.%016x.%s", userID, base64.RawURLEncoding.EncodeToString(buf))
	sum := sha256.Sum256([]byte(raw))
	hash = hex.EncodeToString(sum[:])
	return
}

func refreshKey(userID int64) string { return fmt.Sprintf("refresh:%d", userID) }

func parseRefreshToken(raw string) (userID int64, hash string, ok bool) {
	sum := sha256.Sum256([]byte(raw))
	hash = hex.EncodeToString(sum[:])
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[0] != "rf" {
		return 0, hash, false
	}
	id, err := hex.DecodeString(parts[1])
	if err != nil || len(id) == 0 || len(id) > 8 {
		return 0, hash, false
	}
	var n int64
	for _, b := range id {
		n = n<<8 | int64(b)
	}
	return n, hash, true
}

// ErrNoRefreshToken is returned when a token cannot be parsed.
var ErrNoRefreshToken = errors.New("auth: invalid refresh token")
