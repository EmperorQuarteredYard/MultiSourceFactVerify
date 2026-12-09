package explain

import (
	"strings"
	"testing"
)

func TestSingleSubFact(t *testing.T) {
	got := Build(Body{
		Head: "该陈述基本正确。",
		SubFacts: []SubFact{{
			Head: "关于成立时间",
			Evidences: []Evidence{
				{Argument: "市政府网站记载成立于 2001 年"},
				{Argument: "无关材料", Unrelated: true},
				{Argument: "工商登记显示 2001 年注册"},
			},
			Tail: "故成立时间需改写。",
		}},
		Tail: "综上。",
	})
	want := "该陈述基本正确。 关于成立时间：市政府网站记载成立于 2001 年；工商登记显示 2001 年注册 故成立时间需改写。 综上。"
	if got != want {
		t.Fatalf("Build =\n%q\nwant\n%q", got, want)
	}
}

func TestMultiSubFactEachLine(t *testing.T) {
	got := Build(Body{
		SubFacts: []SubFact{
			{Head: "A", Evidences: []Evidence{{Argument: "a1"}}},
			{Head: "B", Evidences: []Evidence{{Argument: "b1"}}},
		},
	})
	if !strings.Contains(got, "\n") {
		t.Fatalf("多子事实点应分行: %q", got)
	}
}

func TestAllUnrelatedAddsInsufficient(t *testing.T) {
	got := Build(Body{
		SubFacts: []SubFact{{Head: "A", Evidences: []Evidence{{Argument: "x", Unrelated: true}}}},
		Tail:     "结论。",
	})
	if !strings.Contains(got, insufficient) {
		t.Fatalf("应注明证据不足: %q", got)
	}
}

func TestEmptyHeadTailNoDangling(t *testing.T) {
	got := Build(Body{SubFacts: []SubFact{{Evidences: []Evidence{{Argument: "只有论证"}}}}})
	if got != "只有论证" {
		t.Fatalf("空 head/tail 不应产生多余标点: %q", got)
	}
}
