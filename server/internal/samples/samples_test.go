package samples

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/xuri/excelize/v2"
)

func loadOrSkip(t *testing.T) *Set {
	t.Helper()
	set, err := Load(Path())
	if err != nil {
		t.Fatalf("Load(%s): %v", Path(), err)
	}
	return set
}

// TestLoadRealSampleFile checks the reference workbook end to end: 100 data
// rows, the documented distribution, and clean text (see
// testdata/samples/README.md §2).
func TestLoadRealSampleFile(t *testing.T) {
	set := loadOrSkip(t)
	if !set.CountOK() {
		t.Errorf("rows = %d, want %d", len(set.Rows), ExpectedRows)
	}
	c := set.Count()
	// This fixture happens to contain only 采纳 / 改写, but the loader accepts
	// all five states from 02 §5.2 — see TestAdoptionAllowsEveryEnumValue.
	if c.Adopt != 88 || c.Rewrite != 12 {
		t.Errorf("counts = %+v, want adopt 88 / rewrite 12", c)
	}
	if c.Undetermined+c.NoNeed+c.Ambiguous != 0 {
		t.Errorf("counts = %+v, want the other three states empty in this fixture", c)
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
	// fact_id is positional.
	if set.Rows[0].FactID != "N0001" || set.Rows[99].FactID != "N0100" {
		t.Errorf("fact ids = %q … %q, want N0001 … N0100", set.Rows[0].FactID, set.Rows[99].FactID)
	}
}

// TestWorkbookHasNoPaddingRows pins the property that made the old CSV export
// misleading: it was padded to 120 records with 20 fully blank rows.
func TestWorkbookHasNoPaddingRows(t *testing.T) {
	f, err := excelize.OpenFile(Path())
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetList()[0])
	if err != nil {
		t.Fatalf("read rows: %v", err)
	}
	if len(rows) != ExpectedRows+1 {
		t.Fatalf("sheet rows = %d (excluding would-be header), want %d data rows + header", len(rows), ExpectedRows)
	}
	for i, rec := range rows[1:] {
		if isBlankRecord(rec) {
			t.Errorf("row %d is blank", i+2)
		}
	}
}

// TestNoRowsAreNoNeed documents that the canonical fixture has no empty claims:
// every row carries a real claim and a human reference answer.
func TestNoRowsAreNoNeed(t *testing.T) {
	set := loadOrSkip(t)
	for _, r := range set.Rows {
		if r.Claim == "" {
			t.Errorf("row %d has an empty claim", r.Line)
		}
	}
}

// TestSymbolsSurviveLoad guards the reason the CSV was replaced: GB18030 could
// not represent ®, ™, © and ‑, which turned into "?" on export.
func TestSymbolsSurviveLoad(t *testing.T) {
	set := loadOrSkip(t)
	var joined strings.Builder
	for _, r := range set.Rows {
		joined.WriteString(r.Explanation)
	}
	text := joined.String()
	for _, sym := range []string{"®", "™", "©"} {
		if !strings.Contains(text, sym) {
			t.Errorf("explanations no longer contain %q; the fixture may have been re-exported through GB18030", sym)
		}
	}
}

func TestSplitLinks(t *testing.T) {
	cases := map[string][]string{
		"":                    nil,
		"https://a.example/1": {"https://a.example/1"},
		"https://a.example/1\nhttps://b.example/2":     {"https://a.example/1", "https://b.example/2"},
		"https://a.example/1\r\nhttps://b.example/2\n": {"https://a.example/1", "https://b.example/2"},
		`https://a.example/1"`:                         {"https://a.example/1"},
		"  \n  ":                                       nil,
	}
	for in, want := range cases {
		got := splitLinks(in)
		if len(got) != len(want) {
			t.Errorf("splitLinks(%q) = %v, want %v", in, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("splitLinks(%q)[%d] = %q, want %q", in, i, got[i], want[i])
			}
		}
	}
}

func TestValidateRejectsInconsistencies(t *testing.T) {
	valid := func() Row {
		return Row{Line: 1, FactID: "N0001", Claim: "c", Adoption: enum.Adopt, Explanation: "e"}
	}
	fill := func(mutate func([]Row) []Row) *Set {
		rows := make([]Row, ExpectedRows)
		for i := range rows {
			r := valid()
			r.Line, r.FactID = i+1, "N"+strings.Repeat("0", 4)
			rows[i] = r
		}
		return &Set{Rows: mutate(rows)}
	}

	cases := map[string]*Set{
		"rewrite without text": fill(func(rs []Row) []Row {
			rs[0] = Row{Line: 1, Claim: "c", Adoption: enum.Rewrite, Explanation: "e"}
			return rs
		}),
		"adopt with text": fill(func(rs []Row) []Row {
			rs[0].Rewritten = "r"
			return rs
		}),
		"undetermined with text": fill(func(rs []Row) []Row {
			rs[0].Adoption = enum.Undetermined
			rs[0].Rewritten = "r"
			return rs
		}),
		"unknown adoption": fill(func(rs []Row) []Row {
			rs[0].Adoption = "maybe"
			return rs
		}),
		"empty claim": fill(func(rs []Row) []Row {
			rs[0].Claim = ""
			return rs
		}),
		"missing explanation": fill(func(rs []Row) []Row {
			rs[0].Explanation = ""
			return rs
		}),
		"relative link": fill(func(rs []Row) []Row {
			rs[0].Links = []string{"/x"}
			return rs
		}),
		"empty": {Rows: nil},
	}
	for name, set := range cases {
		if err := set.Validate(); err == nil {
			t.Errorf("%s: Validate accepted an invalid set", name)
		}
	}
	if err := fill(func(rs []Row) []Row { return rs }).Validate(); err != nil {
		t.Errorf("Validate rejected a valid set: %v", err)
	}
}

// TestAdoptionAllowsEveryEnumValue pins that the reference set is not limited to
// 采纳 / 改写. The agent prompt in docs/ValidateRules allows five outcomes
// (采纳 / 改写 / 无法确定 / 无需查证 / 语义不明), matching 02 §5.2, so a future
// fixture that uses 无法确定 must load without changes.
func TestAdoptionAllowsEveryEnumValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "five-states.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	header := append([]string(nil), Header...)
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		t.Fatalf("write header: %v", err)
	}

	type tc struct {
		display  string
		wantEnum string
		rewrite  string
	}
	cases := []tc{
		{"采纳", enum.Adopt, ""},
		{"改写", enum.Rewrite, "改写后的事实点"},
		{"无法确定", enum.Undetermined, ""},
		{"无需查证", enum.NoNeed, ""},
		{"语义不明", enum.Ambiguous, ""},
	}
	for i, c := range cases {
		cell := "A" + strconv.Itoa(i+2)
		row := []any{"陈述" + strconv.Itoa(i), c.display, c.rewrite, "查证说明", "", ""}
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatalf("write row %d: %v", i+2, err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save: %v", err)
	}

	set, err := Load(path)
	if err != nil {
		t.Fatalf("Load rejected the five adoption states: %v", err)
	}
	if len(set.Rows) != len(cases) {
		t.Fatalf("rows = %d, want %d", len(set.Rows), len(cases))
	}
	for i, c := range cases {
		got := set.Rows[i]
		if got.Adoption != c.wantEnum {
			t.Errorf("row %d: adoption = %q, want %q", i+1, got.Adoption, c.wantEnum)
		}
		if got.AdoptionDisplay != c.display {
			t.Errorf("row %d: display = %q, want %q", i+1, got.AdoptionDisplay, c.display)
		}
		if got.Rewritten != c.rewrite {
			t.Errorf("row %d: rewritten = %q, want %q", i+1, got.Rewritten, c.rewrite)
		}
	}
	if got := set.Count(); got.Adopt != 1 || got.Rewrite != 1 || got.Undetermined != 1 || got.NoNeed != 1 || got.Ambiguous != 1 {
		t.Errorf("Count() = %+v, want one of each state", got)
	}
}

func TestLoadRejectsWrongHeader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	if err := f.SetSheetRow(sheet, "A1", &[]any{"claim", "状态"}); err != nil {
		t.Fatalf("write header: %v", err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "header") {
		t.Fatalf("Load accepted a wrong header: %v", err)
	}
}

func TestLoadRejectsBlankRow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "blank.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	header := append([]string(nil), Header...)
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		t.Fatalf("write header: %v", err)
	}
	// A fully blank record is exactly the padding the old CSV carried.
	if err := f.SetSheetRow(sheet, "A3", &[]any{"陈述", "采纳", "", "说明", "", "https://example.com/"}); err != nil {
		t.Fatalf("write row: %v", err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "blank") {
		t.Fatalf("Load accepted a blank row: %v", err)
	}
}

func TestLoadRejectsUnknownAdoption(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad-adoption.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	header := append([]string(nil), Header...)
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		t.Fatalf("write header: %v", err)
	}
	if err := f.SetSheetRow(sheet, "A2", &[]any{"陈述", "无关", "", "说明", "", ""}); err != nil {
		t.Fatalf("write row: %v", err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "采纳情况") {
		t.Fatalf("Load accepted an unknown adoption value: %v", err)
	}
}

func TestPathPointsAtXlsx(t *testing.T) {
	if !strings.HasSuffix(Path(), "example.xlsx") {
		t.Fatalf("Path() = %q, want …/docs/Examples/example.xlsx", Path())
	}
	if _, err := os.Stat(Path()); err != nil {
		t.Fatalf("fixture missing: %v", err)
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

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claims.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp claims: %v", err)
	}
	return path
}

// TestLoadClaims covers the plain-text source used for spot checks: one claim
// per line, blank lines ignored, no reference answer.
func TestLoadClaims(t *testing.T) {
	path := writeTemp(t, "第一条陈述。\n\n  第二条陈述。  \n\n")
	set, err := LoadClaims(path)
	if err != nil {
		t.Fatalf("LoadClaims: %v", err)
	}
	if len(set.Rows) != 2 {
		t.Fatalf("rows = %d, want 2 (blank lines must be skipped)", len(set.Rows))
	}
	if set.Rows[0].Claim != "第一条陈述。" || set.Rows[1].Claim != "第二条陈述。" {
		t.Fatalf("claims not trimmed: %q / %q", set.Rows[0].Claim, set.Rows[1].Claim)
	}
	if set.Rows[0].FactID != "C0001" || set.Rows[1].FactID != "C0002" {
		t.Fatalf("fact ids = %q / %q, want C0001 / C0002", set.Rows[0].FactID, set.Rows[1].FactID)
	}
	for _, r := range set.Rows {
		if r.Adoption != "" || r.Explanation != "" || len(r.Links) != 0 {
			t.Fatalf("row %s carries a reference answer; a claim list must not", r.FactID)
		}
	}
}

// A file saved by Notepad / a Windows editor may start with a BOM. It must not
// end up inside the first claim, or the model sees a stray glyph.
func TestLoadClaimsStripsBOM(t *testing.T) {
	path := writeTemp(t, "\ufeff第一条陈述。\n第二条陈述。\n")
	set, err := LoadClaims(path)
	if err != nil {
		t.Fatalf("LoadClaims: %v", err)
	}
	if set.Rows[0].Claim != "第一条陈述。" {
		t.Fatalf("first claim = %q, want the BOM stripped", set.Rows[0].Claim)
	}
}

func TestLoadClaimsRejectsEmptyFile(t *testing.T) {
	path := writeTemp(t, "\n  \n\n")
	if _, err := LoadClaims(path); err == nil {
		t.Fatal("LoadClaims accepted a file with no claims")
	}
}

func truncate(s string) string {
	r := []rune(s)
	if len(r) <= 60 {
		return s
	}
	return string(r[:60]) + "…"
}
