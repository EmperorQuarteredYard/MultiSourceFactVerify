package utils

import "testing"

func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		in, want string
		wantErr  bool
	}{
		{"HTTPS://Example.COM:443/a?b=2&a=1#frag", "https://example.com/a?a=1&b=2", false},
		{"http://example.com:80", "http://example.com", false},
		{"ftp://example.com", "", true},
		{"https://user:pass@example.com/x", "", true},
		{"/relative", "", true},
	}
	for _, c := range cases {
		got, err := NormalizeURL(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("NormalizeURL(%q) 期望错误，得到 %q", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("NormalizeURL(%q) = %q, %v; 期望 %q", c.in, got, err, c.want)
		}
	}
}

func TestValidateFetchURLRejectsPrivate(t *testing.T) {
	for _, in := range []string{
		"http://127.0.0.1/x", "http://10.1.2.3/", "http://192.168.1.1/",
		"http://172.16.0.1/", "http://169.254.169.254/latest/meta-data", "http://[::1]/", "http://localhost/",
	} {
		if _, err := ValidateFetchURL(in); err == nil {
			t.Errorf("ValidateFetchURL(%q) 期望拒绝", in)
		}
	}
	if _, err := ValidateFetchURL("https://example.gov.cn/about"); err != nil {
		t.Errorf("公网 URL 不应被拒绝: %v", err)
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := Truncate("多源事实核验", 4); got != "多源事…" {
		t.Errorf("Truncate = %q", got)
	}
	if got := Truncate("abc", 10); got != "abc" {
		t.Errorf("Truncate = %q", got)
	}
}
