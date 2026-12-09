package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// Credential 是请求携带的原始凭据字符串。
// credential 中间件只提取，不做业务鉴权（02 §2.2：鉴权统一在 service 层）。
type Credential struct {
	Bearer string // Authorization: Bearer <token>
	APIKey string // X-Api-Key: ak_...
}

// Empty 判断是否没有任何凭据。
func (c Credential) Empty() bool { return c.Bearer == "" && c.APIKey == "" }

const credentialKey = "credential"

// CredentialExtractor 提取 Bearer 与 X-Api-Key 原文。
func CredentialExtractor() gin.HandlerFunc {
	return func(c *gin.Context) {
		cred := Credential{APIKey: strings.TrimSpace(c.GetHeader("X-Api-Key"))}
		if auth := strings.TrimSpace(c.GetHeader("Authorization")); auth != "" {
			if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
				cred.Bearer = strings.TrimSpace(auth[7:])
			}
		}
		// MCP 客户端允许 X-Api-Key 或 Authorization: Bearer <api_key>；
		// 这里只记录原文，具体按 key 还是 JWT 解析由 service 判定。
		c.Set(credentialKey, cred)
		c.Next()
	}
}

// FromContext 读取凭据。
func FromContext(c *gin.Context) Credential {
	if v, ok := c.Get(credentialKey); ok {
		if cred, ok := v.(Credential); ok {
			return cred
		}
	}
	return Credential{}
}
