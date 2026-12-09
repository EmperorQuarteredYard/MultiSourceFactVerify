// Package middleware 是接入层的横切中间件。
// 顺序固定：recovery → trace → cors → ratelimit → credential → idempotency → handler（02 §2.2）。
package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"msfv/internal/utils"
)

// TraceIDKey 是上下文与响应头中的 trace id 键。
const TraceIDKey = "trace_id"

// Trace 注入 trace_id：沿用客户端 X-Trace-Id（限制长度），否则生成 tr_xxxxxx。
func Trace() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := strings.TrimSpace(c.GetHeader("X-Trace-Id"))
		if len(id) == 0 || len(id) > 64 {
			id = utils.PublicID("tr", 6)
		}
		c.Set(TraceIDKey, id)
		c.Header("X-Trace-Id", id)
		c.Next()
	}
}

// TraceID 读取当前请求的 trace id。
func TraceID(c *gin.Context) string {
	if v, ok := c.Get(TraceIDKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
