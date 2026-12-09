package dto

import "strings"

// MaskEmail 保留邮箱本地部分前 2 位与完整域名：us***@example.com（README §6）。
func MaskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok {
		return "***"
	}
	keep := 2
	r := []rune(local)
	if len(r) < keep {
		keep = len(r)
	}
	return string(r[:keep]) + "***@" + domain
}

// MaskAPIKey 返回 ak_live_9f3c****（前 12 位 + 4 个星号）。
func MaskAPIKey(key string) string {
	const keep = 12
	if len(key) <= keep {
		return key + "****"
	}
	return key[:keep] + "****"
}

// MaskHash 返回哈希前 8 位（ip_hash 等）。
func MaskHash(h string) string {
	if len(h) <= 8 {
		return h
	}
	return h[:8]
}
