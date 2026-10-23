package samples

import (
	"strings"
	"testing"
)

func loadOrSkip(t *testing.T) *Set {
	t.Helper()
	set, err := Load(Path())
	if err != nil {
		t.Fatalf("Load(%s): %v", Path(), err)
	}
	return set
}

// TestLoadRealSampleFile decodes the GB18030 file and checks the invariants the
// reference set promises (see testdata/samples/README.md §3).
func TestLoadRealSampleFile(t *testing.T) {
	set := loadOrSkip(t)
	if len(set.Rows) != 120 {
		t.Errorf("rows = %d, want 120", len(set.Rows))
	}
	c := set.Count()
	if c.Adopt != 88 || c.Rewrite != 12 || c.NoNeed != 20 {
		t.Errorf("counts = %+v, want adopt 88 / rewrite 12 / no_need 20", c)
	}
	if c.WithLinks != 100 {
		t.Errorf("rows with links = %d, want 100", c.WithLinks)
	}
	// The first row must decode to real Chinese, not mojibake.
	if !strings.Contains(set.Rows[0].Claim, "陈以勤") {
		t.Errorf("row 1 claim did not decode correctly: %q", truncate(set.Rows[0].Claim))
	}
	if !strings.HasSuffix(set.Rows[0].Rewritten, "。") {
		t.Errorf("row 1 rewrite looks truncated: %q", truncate(set.Rows[0].Rewritten))
	}
	// No URL may keep its trailing quote (a data defect documented in the README).
	for _, r := range set.Rows {
		for _, l := range r.Links {
			if strings.HasSuffix(l, `"`) {
				t.Errorf("row %d link %q still has a trailing quote", r.Line, l)
			}
		}
	}
}

func TestNoNeedRowsHaveNoClaim(t *testing.T) {
	set := loadOrSkip(t)
	for _, r := range set.Rows {
		if r.Adoption == "no_need" && r.Claim != "" {
			t.Errorf("row %d marked no_need but has a claim", r.Line)
		}
	}
}

func TestValidateRejectsInconsistencies(t *testing.T) {
	cases := map[string]*Set{
		"rewrite without text": {Rows: []Row{{Line: 1, Claim: "c", Adoption: "rewrite"}}},
		"adopt with text":      {Rows: []Row{{Line: 1, Claim: "c", Adoption: "adopt", Rewritten: "r", Explanation: "e"}}},
		"no_need with claim":   {Rows: []Row{{Line: 1, Claim: "c", Adoption: "no_need"}}},
		"missing explanation":  {Rows: []Row{{Line: 1, Claim: "c", Adoption: "adopt"}}},
		"relative link":        {Rows: []Row{{Line: 1, Claim: "c", Adoption: "adopt", Explanation: "e", Links: []string{"/x"}}}},
		"empty":                {Rows: nil},
	}
	for name, set := range cases {
		if err := set.Validate(); err == nil {
			t.Errorf("%s: Validate accepted an invalid set", name)
		}
	}
}

func TestLinkDomainsDeduplicates(t *testing.T) {
	r := Row{Links: []string{
		"https://www.example.com/a",
		"https://example.com/b",
		"http://news.cctv.cn/x",
		"not-a-url",
	}}
	got := r.LinkDomains()
	if len(got) != 2 || got[0] != "example.com" || got[1] != "news.cctv.cn" {
		t.Fatalf("LinkDomains() = %v", got)
	}
}

func truncate(s string) string {
	r := []rune(s)
	if len(r) <= 60 {
		return s
	}
	return string(r[:60]) + "…"
}
