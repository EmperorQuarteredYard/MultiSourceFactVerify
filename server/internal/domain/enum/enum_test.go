package enum

import "testing"

func TestAdoptionRoundTrip(t *testing.T) {
	all := []string{Adopt, Rewrite, Undetermined, NoNeed, Ambiguous}
	for _, v := range all {
		zh := AdoptionToChinese(v)
		if zh == "" {
			t.Fatalf("%s 缺中文映射", v)
		}
		if got := AdoptionFromChinese(zh); got != v {
			t.Fatalf("%s → %s → %s", v, zh, got)
		}
	}
	if AdoptionFromChinese("不存在的值") != "" {
		t.Fatal("未知中文值应返回空串")
	}
}

func TestRigorsForAuthority(t *testing.T) {
	if got := len(RigorsFor(AuthorityBasic)); got != 2 {
		t.Fatalf("basic 可用档位数 = %d", got)
	}
	if !CanUseRigor(AuthorityCobuilder, RigorLite) || CanUseRigor(AuthorityBasic, RigorLite) {
		t.Fatal("lite 档位权限错误")
	}
}

func TestStateForStatus(t *testing.T) {
	cases := map[string]string{
		"verify_queued": "processing", "verify_failed": "pending", "verify_blocked": "pending", "verify_ready": "processing",
		"confirm_queued": "pending", "confirm_retry": "pending",
		"finish": "done", "ignore": "archived", "": "",
	}
	for status, want := range cases {
		if got := StateForStatus(status); got != want {
			t.Errorf("StateForStatus(%s) = %s，期望 %s", status, got, want)
		}
	}
}

func TestValidWorkflow(t *testing.T) {
	cases := map[string]string{
		"":       "pending",
		"待处理":    "pending",
		"忽略":     "ignore",
		"ignore": "ignore",
		"已复核":    "已复核",
	}
	for in, want := range cases {
		if got := ValidWorkflow(in); got != want {
			t.Errorf("ValidWorkflow(%q) = %q，期望 %q", in, got, want)
		}
	}
}
