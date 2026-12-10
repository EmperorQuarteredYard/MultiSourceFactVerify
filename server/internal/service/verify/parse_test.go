package verify

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"msfv/internal/testcase"
)

type parseExpected struct {
	AdoptionStatus      string   `json:"adoption_status"`
	RewrittenClaim      string   `json:"rewritten_claim"`
	EvidenceCount       int      `json:"evidence_count"`
	EvidenceAuthority   *bool    `json:"evidence_authority"`
	ContentIDs          []string `json:"content_ids"`
	Defects             []string `json:"defects"`
	ExplanationContains string   `json:"explanation_contains"`
	SubFactCount        *int     `json:"sub_fact_count"`
	Error               bool     `json:"error"`
}

type parseCase struct {
	ID       string          `json:"id"`
	Doc      string          `json:"doc"`
	Rigor    string          `json:"rigor"`
	TaskText string          `json:"task_text"`
	Input    json.RawMessage `json:"input"`
	Expected parseExpected   `json:"expected"`
}

func TestParseContracts(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "contracts", "parse", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("找不到 parse 契约样本: %v", err)
	}
	for _, f := range files {
		f := f
		t.Run(strings.TrimSuffix(filepath.Base(f), ".json"), func(t *testing.T) {
			var c parseCase
			if err := testcase.Load(f, &c); err != nil {
				t.Fatalf("加载契约: %v", err)
			}
			p, err := Parse(string(c.Input), c.Rigor, c.TaskText, nil)
			if c.Expected.Error {
				if err == nil {
					t.Fatal("期望解析失败但成功了")
				}
				return
			}
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			AssignContentIDs(p, c.Rigor)
			if p.AdoptionStatus != c.Expected.AdoptionStatus {
				t.Errorf("adoption = %s，期望 %s", p.AdoptionStatus, c.Expected.AdoptionStatus)
			}
			if c.Expected.RewrittenClaim != "" && p.RewrittenClaim != c.Expected.RewrittenClaim {
				t.Errorf("rewritten = %q，期望 %q", p.RewrittenClaim, c.Expected.RewrittenClaim)
			}
			if len(p.Evidences) != c.Expected.EvidenceCount {
				t.Errorf("证据数 = %d，期望 %d", len(p.Evidences), c.Expected.EvidenceCount)
			}
			if c.Expected.EvidenceAuthority != nil && len(p.Evidences) > 0 {
				if p.Evidences[0].Authority != *c.Expected.EvidenceAuthority {
					t.Errorf("authority = %v，期望 %v", p.Evidences[0].Authority, *c.Expected.EvidenceAuthority)
				}
			}
			for i, id := range c.Expected.ContentIDs {
				if i >= len(p.Evidences) || p.Evidences[i].ContentID != id {
					t.Errorf("content_id[%d] 不匹配，期望 %s", i, id)
				}
			}
			for _, d := range c.Expected.Defects {
				if !contains(p.Defects, d) {
					t.Errorf("缺少缺陷标记 %s，实际 %v", d, p.Defects)
				}
			}
			if len(c.Expected.Defects) == 0 && len(p.Defects) > 0 {
				t.Errorf("不应有缺陷标记: %v", p.Defects)
			}
			if c.Expected.ExplanationContains != "" && !strings.Contains(p.Explanation, c.Expected.ExplanationContains) {
				t.Errorf("explanation 缺少 %q: %q", c.Expected.ExplanationContains, p.Explanation)
			}
			if c.Expected.SubFactCount != nil && len(p.Body.SubFacts) != *c.Expected.SubFactCount {
				t.Errorf("子事实点数 = %d，期望 %d", len(p.Body.SubFacts), *c.Expected.SubFactCount)
			}
		})
	}
}

func TestParseAppliesBlacklistAndWhitelist(t *testing.T) {
	raw := `{"adoption_status":"采纳","illusion":{"content":[{"verification_note":{"content":[
		{"link":"https://spam.example.com/a","argument":"x","raw_key_text":["1"],"authority":false},
		{"link":"https://gov.example.cn/b","argument":"y","raw_key_text":["2"],"authority":false}
	]}}]}}`
	p, err := Parse(raw, "full", "t", []DomainRule{{Domain: "spam.example.com", Kind: "black"}, {Domain: "gov.example.cn", Kind: "white"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Evidences) != 1 || p.DroppedByBlacklist != 1 {
		t.Fatalf("黑名单未丢弃: evidences=%d dropped=%d", len(p.Evidences), p.DroppedByBlacklist)
	}
	if !p.Evidences[0].Authority || p.Evidences[0].AuthorityBasis != "whitelist" {
		t.Fatalf("白名单未覆盖权威性: %+v", p.Evidences[0])
	}
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
