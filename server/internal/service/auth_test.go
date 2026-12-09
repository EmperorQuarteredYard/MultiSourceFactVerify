package service

import "testing"

func TestValidateEmail(t *testing.T) {
	cases := map[string]bool{
		"user@example.com": true,
		"a@b.cn":           true,
		"no-at-sign":       false,
		"a@b":              false,
		"":                 false,
	}
	for in, ok := range cases {
		if err := validateEmail(in); (err == nil) != ok {
			t.Errorf("validateEmail(%q) 结果 = %v，期望合法=%v", in, err, ok)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	cases := map[string]bool{
		"Passw0rd!":  true,
		"a1b2c3d4":   true,
		"short1":     false,
		"allletters": false,
		"12345678":   false,
	}
	for in, ok := range cases {
		if err := validatePassword(in); (err == nil) != ok {
			t.Errorf("validatePassword(%q) 结果 = %v，期望合法=%v", in, err, ok)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got := normalizeEmail("  User@Example.COM "); got != "user@example.com" {
		t.Fatalf("normalizeEmail = %q", got)
	}
}

func TestGenerateAPIKeyFormat(t *testing.T) {
	plain, prefix, hash := generateAPIKey()
	if len(plain) != len("ak_live_")+32 || prefix != plain[:12] || len(hash) != 64 {
		t.Fatalf("key 格式错误: %q prefix=%q hash=%d", plain, prefix, len(hash))
	}
	plain2, _, hash2 := generateAPIKey()
	if plain == plain2 || hash == hash2 {
		t.Fatal("每次生成的 key 必须不同")
	}
}

func TestUserRetryQuota(t *testing.T) {
	cases := []struct {
		n    int64
		want int64
	}{
		{1, 10}, {20, 20}, {400, 210}, {0, 10},
	}
	for _, c := range cases {
		if got := userRetryQuota(c.n, 0.5, 10); got != c.want {
			t.Errorf("userRetryQuota(%d) = %d，期望 %d", c.n, got, c.want)
		}
	}
}
