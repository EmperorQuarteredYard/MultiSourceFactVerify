package middleware

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func testContext(t *testing.T, body, remote, xff string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(body))
	req.RemoteAddr = remote
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	c.Request = req
	return c
}

func TestPeekEmailRestoresBody(t *testing.T) {
	c := testContext(t, `{"email":" User@Example.com ","password":"x"}`, "203.0.113.5:1234", "")
	if got := peekEmail(c); got != "user@example.com" {
		t.Fatalf("peekEmail = %q", got)
	}
	restored, err := io.ReadAll(c.Request.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(restored), "User@Example.com") {
		t.Fatalf("请求体未恢复：%q", string(restored))
	}
}

func TestClientIP(t *testing.T) {
	c := testContext(t, "", "203.0.113.5:1234", "198.51.100.9")
	if got := clientIP(c); got != "203.0.113.5" {
		t.Fatalf("直连地址应优先：%q", got)
	}
	c = testContext(t, "", "127.0.0.1:54321", "198.51.100.9, 10.0.0.1")
	if got := clientIP(c); got != "198.51.100.9" {
		t.Fatalf("回环时应取 XFF 首个地址：%q", got)
	}
}

func TestAuthRateLimitDisabledNoop(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{}`))
	called := false
	AuthRateLimit(nil, 0, 0, 0)("login")(c)
	c.Next()
	called = c.IsAborted() == false
	if !called {
		t.Fatal("限流关闭时不应中止请求")
	}
}
