package jwt

import (
	"testing"
	"time"
)

func TestSignAndParseAccess(t *testing.T) {
	m := New("secret", "", 15*time.Minute, 30*24*time.Hour)
	now := time.Now().UTC()
	tok, exp, err := m.SignAccess(7, "u_ABC", "user", "basic", "fam1", now)
	if err != nil || exp != 900 {
		t.Fatalf("签发失败: %v exp=%d", err, exp)
	}
	claims, err := m.ParseAccess(tok)
	if err != nil {
		t.Fatalf("验签失败: %v", err)
	}
	if claims.UserID != 7 || claims.PublicID != "u_ABC" || claims.FamilyID != "fam1" {
		t.Fatalf("claims 错误: %+v", claims)
	}
}

func TestExpiredRejected(t *testing.T) {
	m := New("secret", "", time.Millisecond, time.Hour)
	tok, _, _ := m.SignAccess(1, "u", "user", "basic", "f", time.Now().Add(-time.Hour))
	if _, err := m.ParseAccess(tok); err == nil {
		t.Fatal("过期令牌应被拒绝")
	}
}

func TestPreviousSecretAccepted(t *testing.T) {
	old := New("old", "", time.Minute, time.Hour)
	tok, _, _ := old.SignAccess(1, "u", "user", "basic", "f", time.Now())
	rotated := New("new", "old", time.Minute, time.Hour)
	if _, err := rotated.ParseAccess(tok); err != nil {
		t.Fatalf("上一把密钥应可验签: %v", err)
	}
}
