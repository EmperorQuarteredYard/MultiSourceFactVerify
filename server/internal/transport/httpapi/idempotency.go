// Package httpapi — idempotency middleware backed by Redis (06 §1).
package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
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
func (s *IdempotencyStore) Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			writeErr(w, r, apperr.Validation("缺少 Idempotency-Key 请求头"))
			return
		}
		user := mustUser(r)
		if user == nil {
			writeErr(w, r, apperr.Unauthorized())
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeErr(w, r, apperr.Validation("读取请求体失败"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		sum := sha256.Sum256(body)
		repoKey := "idem:" + itoa64(user.ID) + ":" + key
		bodyHash := hex.EncodeToString(sum[:])

		if cached, err := s.rdb.Get(r.Context(), repoKey).Bytes(); err == nil {
			var c cachedResponse
			if json.Unmarshal(cached, &c) == nil {
				// Same key, different body → conflict (06 §1).
				if stored, err := s.rdb.Get(r.Context(), repoKey+":hash").Result(); err == nil && stored != bodyHash {
					writeErr(w, r, apperr.Conflict("该 Idempotency-Key 已用于另一个请求"))
					return
				}
				w.Header().Set("Idempotent-Replay", "true")
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(c.Status)
				_, _ = w.Write(c.Body)
				return
			}
		}
		// Store the body hash alongside the response to detect key reuse.
		_ = s.rdb.Set(r.Context(), repoKey+":hash", bodyHash, s.ttl).Err()

		rec := &recorder{ResponseWriter: w, status: 200, key: repoKey, store: s}
		next(rec, r)
		rec.persist(r.Context())
	}
}

type recorder struct {
	http.ResponseWriter
	status  int
	buf     bytes.Buffer
	key     string
	store   *IdempotencyStore
	written bool
}

func (rec *recorder) WriteHeader(code int) {
	if rec.written {
		return
	}
	rec.status = code
	rec.written = true
	rec.ResponseWriter.WriteHeader(code)
}

func (rec *recorder) Write(b []byte) (int, error) {
	rec.buf.Write(b)
	if !rec.written {
		rec.written = true
		rec.ResponseWriter.WriteHeader(rec.status)
	}
	return rec.ResponseWriter.Write(b)
}

// persist caches successful (2xx) responses only; errors are not replayed.
func (rec *recorder) persist(ctx context.Context) {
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
