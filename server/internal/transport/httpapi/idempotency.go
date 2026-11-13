// Package httpapi — idempotency middleware backed by Redis (06 §1).
package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"github.com/gin-gonic/gin"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/redis/go-redis/v9"
)

// IdempotencyStore caches the first response for a given key.
type IdempotencyStore struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewIdempotencyStore(rdb *redis.Client, ttl time.Duration) *IdempotencyStore {
	return &IdempotencyStore{rdb: rdb, ttl: ttl}
}

type cachedResponse struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

// Middleware implements the Idempotency-Key contract. Required for the endpoints
// listed in 06 §1; other write routes skip the middleware entirely.
func (s *IdempotencyStore) Middleware(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("Idempotency-Key")
		if key == "" {
			writeErr(c, apperr.Validation("缺少 Idempotency-Key 请求头"))
			c.Abort()
			return
		}
		user := mustUser(c)
		if user == nil {
			writeErr(c, apperr.Unauthorized())
			c.Abort()
			return
		}
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 4<<20))
		if err != nil {
			writeErr(c, apperr.Validation("读取请求体失败"))
			c.Abort()
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))

		sum := sha256.Sum256(body)
		repoKey := "idem:" + itoa64(user.ID) + ":" + key
		bodyHash := hex.EncodeToString(sum[:])

		if raw, err := s.rdb.Get(c.Request.Context(), repoKey).Bytes(); err == nil {
			var cached cachedResponse
			if json.Unmarshal(raw, &cached) == nil {
				// Same key, different body → conflict (06 §1).
				if stored, err := s.rdb.Get(c.Request.Context(), repoKey+":hash").Result(); err == nil && stored != bodyHash {
					writeErr(c, apperr.Conflict("该 Idempotency-Key 已用于另一个请求"))
					c.Abort()
					return
				}
				c.Header("Idempotent-Replay", "true")
				c.Header("Content-Type", "application/json; charset=utf-8")
				c.Status(cached.Status)
				_, _ = c.Writer.Write(cached.Body)
				c.Abort()
				return
			}
		}
		// Store the body hash alongside the response to detect key reuse.
		_ = s.rdb.Set(c.Request.Context(), repoKey+":hash", bodyHash, s.ttl).Err()

		rec := &ginRecorder{ResponseWriter: c.Writer, status: 200, key: repoKey, store: s}
		c.Writer = rec
		next(c)
		rec.persist(c.Request.Context())
	}
}

// ginRecorder captures the response so a successful write can be replayed.
// It embeds gin.ResponseWriter so the context's writer still satisfies the
// interface the framework expects.
type ginRecorder struct {
	gin.ResponseWriter
	status  int
	buf     bytes.Buffer
	key     string
	store   *IdempotencyStore
	written bool
}

func (rec *ginRecorder) WriteHeader(code int) {
	if rec.written {
		return
	}
	rec.status = code
	rec.written = true
	rec.ResponseWriter.WriteHeader(code)
}

func (rec *ginRecorder) Write(b []byte) (int, error) {
	rec.buf.Write(b)
	if !rec.written {
		rec.written = true
		rec.ResponseWriter.WriteHeader(rec.status)
	}
	return rec.ResponseWriter.Write(b)
}

// persist caches successful (2xx) responses only; errors are not replayed.
func (rec *ginRecorder) persist(ctx context.Context) {
	if rec.status < 200 || rec.status >= 300 || rec.store == nil {
		return
	}
	c := cachedResponse{Status: rec.status, Body: rec.buf.Bytes()}
	buf, err := json.Marshal(c)
	if err != nil {
		return
	}
	_ = rec.store.rdb.Set(ctx, rec.key, buf, rec.store.ttl).Err()
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
