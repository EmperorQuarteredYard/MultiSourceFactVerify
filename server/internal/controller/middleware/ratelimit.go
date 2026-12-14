package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository/cache"
)

const maxPeekBody = 1 << 20

// AuthRateLimit 返回按路由挂载的认证限流中间件（D30）：
// 账号键取请求体 email，IP 键取直连地址（仅回环时信任 X-Forwarded-For）。
func AuthRateLimit(limiter *cache.RateLimiter, window time.Duration, accountLimit, ipLimit int) func(scope string) gin.HandlerFunc {
	return func(scope string) gin.HandlerFunc {
		return func(c *gin.Context) {
			if limiter == nil || (accountLimit <= 0 && ipLimit <= 0) {
				c.Next()
				return
			}
			ctx := c.Request.Context()
			if accountLimit > 0 {
				if email := peekEmail(c); email != "" {
					ok, retry, err := limiter.Allow(ctx, "rl:auth:acct:"+scope+":"+hashKey(email), accountLimit, window)
					if err == nil && !ok {
						abortRateLimit(c, retry)
						return
					}
				}
			}
			if ipLimit > 0 {
				if ip := clientIP(c); ip != "" {
					ok, retry, err := limiter.Allow(ctx, "rl:auth:ip:"+scope+":"+hashKey(ip), ipLimit, window)
					if err == nil && !ok {
						abortRateLimit(c, retry)
						return
					}
				}
			}
			c.Next()
		}
	}
}

func abortRateLimit(c *gin.Context, retry time.Duration) {
	seconds := int(retry.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	pub := msvcErrors.Translate(msvcErrors.New(msvcErrors.ERateLimit))
	pub.RetryAfter = seconds
	c.Header("Retry-After", strconv.Itoa(seconds))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, dto.Response{
		Code: string(pub.Code), Message: pub.Message, Data: nil, TraceID: TraceID(c),
	})
}

func hashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func peekEmail(c *gin.Context) string {
	if c.Request.Body == nil {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxPeekBody))
	if err != nil {
		return ""
	}
	c.Request.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), c.Request.Body))
	var in struct {
		Email string `json:"email"`
	}
	if json.Unmarshal(body, &in) != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(in.Email))
}

func clientIP(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		host = c.Request.RemoteAddr
	}
	host = strings.TrimSpace(host)
	if host == "127.0.0.1" || host == "::1" {
		if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
			if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
				return first
			}
		}
	}
	return host
}
