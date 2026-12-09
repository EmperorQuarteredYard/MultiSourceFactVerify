package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
)

// Recovery 把 panic 转成标准 E_INTERNAL 包络，不泄露堆栈（02 §2.3）。
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered", "panic", r, "path", c.Request.URL.Path, "stack", string(debug.Stack()))
				info := msvcErrors.Lookup(msvcErrors.EInternal)
				c.AbortWithStatusJSON(http.StatusInternalServerError,
					dto.Fail(string(msvcErrors.EInternal), info.Message, TraceID(c)))
			}
		}()
		c.Next()
	}
}
