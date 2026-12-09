package pricing

import "testing"

func TestUnitPrice(t *testing.T) {
	cases := map[string]int{"full": 5, "norm": 4, "lite": 2, "unknown": 5}
	for rigor, want := range cases {
		if got := UnitPrice(rigor); got != want {
			t.Errorf("UnitPrice(%s) = %d，期望 %d", rigor, got, want)
		}
	}
}

func TestToolCostMicrosSeparate(t *testing.T) {
	if got := ToolCostMicros(3, 0.005); got != 15000 {
		t.Fatalf("ToolCostMicros = %d，期望 15000", got)
	}
	if got := ToolCostMicros(0, 0.005); got != 0 {
		t.Fatalf("零调用应为 0，得到 %d", got)
	}
}

func TestEstimatedTasks(t *testing.T) {
	if got := EstimatedTasks(128, "full"); got != 25 {
		t.Fatalf("EstimatedTasks = %d", got)
	}
	if got := EstimatedTasks(3, "full"); got != 0 {
		t.Fatalf("余额不足应为 0，得到 %d", got)
	}
}

func TestCreditsForYuan(t *testing.T) {
	if CreditsForYuan(30) != 300 {
		t.Fatal("1 元 = 10 积分")
	}
}
