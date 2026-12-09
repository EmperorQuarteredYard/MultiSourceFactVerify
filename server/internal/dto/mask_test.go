package dto

import "testing"

func TestMaskEmail(t *testing.T) {
	cases := map[string]string{
		"user@example.com": "us***@example.com",
		"a@b.cn":           "a***@b.cn",
	}
	for in, want := range cases {
		if got := MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestMaskAPIKey(t *testing.T) {
	got := MaskAPIKey("ak_live_9f3c8a2e4b6d0f1a3c5e7b9d2f4a6c8e")
	if got != "ak_live_9f3c****" {
		t.Errorf("MaskAPIKey = %q", got)
	}
}
