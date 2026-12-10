package budget

import "testing"

func TestBudgetLimits(t *testing.T) {
	b := New()
	for i := 0; i < DefaultMaxSearch; i++ {
		if !b.Allow(ClassSearch) {
			t.Fatalf("第 %d 次 search 应允许", i+1)
		}
		b.Charge(ClassSearch)
	}
	if b.Allow(ClassSearch) {
		t.Fatal("第 4 次 search 应触顶")
	}
	if b.Allow(ClassOther) == false {
		t.Fatal("other 类不受次数限制")
	}
}

func TestChargeTokens(t *testing.T) {
	b := New()
	if err := b.ChargeTokens(DefaultMaxTokens); err != nil {
		t.Fatalf("刚好到上限不应报错: %v", err)
	}
	if err := b.ChargeTokens(1); err != ErrExhausted {
		t.Fatalf("超限应返回 ErrExhausted，得到 %v", err)
	}
}
