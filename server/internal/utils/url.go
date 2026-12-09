package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// NormalizeURL 规范化 URL：小写 scheme/host、去默认端口、去片段、排序查询参数。
func NormalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("url: 仅允许 http/https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("url: 缺少 host")
	}
	if u.User != nil {
		return "", fmt.Errorf("url: 不得携带用户名或密码")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}
	switch {
	case port != "":
		u.Host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"): // IPv6 字面量必须带方括号
		u.Host = "[" + host + "]"
	default:
		u.Host = host
	}
	u.Fragment = ""
	u.RawQuery = u.Query().Encode()
	return u.String(), nil
}

// URLHash 返回规范化 URL 的 sha256 hex（索引与缓存键）。
func URLHash(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// IsPrivateHost 判定内网地址（07 §3.4 的安全约束）。
func IsPrivateHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	// fc00::/7 已由 IsPrivate 覆盖；再显式挡住云元数据地址。
	return ip.Equal(net.ParseIP("169.254.169.254"))
}

// ValidateFetchURL 校验并规范化待抓取 URL。
func ValidateFetchURL(raw string) (string, error) {
	norm, err := NormalizeURL(raw)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(norm)
	if err != nil || u == nil {
		return "", fmt.Errorf("url: 规范化结果非法")
	}
	if IsPrivateHost(u.Hostname()) {
		return "", fmt.Errorf("url: 拒绝内网地址")
	}
	return norm, nil
}

// DomainOf 返回 host（不含端口）。
func DomainOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
