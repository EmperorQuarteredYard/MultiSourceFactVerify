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
