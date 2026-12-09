package service

import (
	"testing"

	"gorm.io/datatypes"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/repository"
)

func TestEvidenceViewsDropsUnrelated(t *testing.T) {
	rows := []repository.EvidenceLink{
		{ContentID: "ct_1_01", URL: "https://a.example/x", RawKeyTextJSON: datatypes.JSON(`["2001"]`), Authority: true, Feedback: enum.FeedbackUnreviewed},
		{ContentID: "ct_1_02", URL: "https://b.example/y", Feedback: enum.FeedbackUnrelated},
	}
	got := evidenceViews(rows)
	if len(got) != 1 || got[0].ContentID != "ct_1_01" || got[0].RawKeyText[0] != "2001" {
		t.Fatalf("unrelated 证据应被剔除: %+v", got)
	}
}

func TestPlanEvidenceKeepsRemovesAndAdds(t *testing.T) {
	old := []repository.EvidenceLink{{ID: 1, ContentID: "ct_1_01", URL: "https://a/x"}, {ID: 2, ContentID: "ct_1_02", URL: "https://b/y"}}
	auth := true
	in := []dto.PatchEvidence{
		{ContentID: "ct_1_01"},
		{Link: "https://new.example/z", RawKeyText: []string{"12%"}, Authority: &auth},
	}
	kept, created, removed, err := planEvidence(in, old)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0] != "ct_1_01" || len(created) != 1 || created[0].ContentID != "ct_m_01" {
		t.Fatalf("保留/新增解析错误: kept=%v created=%+v", kept, created)
	}
	if len(removed) != 1 || removed[0].ContentID != "ct_1_02" {
		t.Fatalf("删除解析错误: %+v", removed)
	}
}

func TestPlanEvidenceRejectsBadInput(t *testing.T) {
	old := []repository.EvidenceLink{{ContentID: "ct_1_01", URL: "https://a/x"}}
	if _, _, _, err := planEvidence([]dto.PatchEvidence{{ContentID: "ct_9_99"}}, old); err == nil {
		t.Fatal("未知 content_id 应失败")
	}
	if _, _, _, err := planEvidence([]dto.PatchEvidence{{Link: "http://127.0.0.1/x"}}, old); err == nil {
		t.Fatal("内网链接应失败")
	}
	if _, _, _, err := planEvidence([]dto.PatchEvidence{{Link: "not-a-url"}}, old); err == nil {
		t.Fatal("非法链接应失败")
	}
}
