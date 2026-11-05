// Package samples loads docs/Examples/example.xlsx, the business-provided 100-row
// sample set with human reference answers (see testdata/samples/README.md).
//
// The source workbook is read directly: an earlier CSV export of the same data
// padded the file to 120 rows with 20 fully blank records and turned characters
// GB18030 cannot represent (®, ™, ©, ‑) into "?". The .xlsx is the authoritative
// copy; the CSV is kept only as a historical artifact.
package samples

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/xuri/excelize/v2"
)

// Header is the column layout the fixture must have (03 §5.3).
var Header = []string{"待改写事实点", "采纳情况", "改写后事实点", "查证说明", "补充截图", "证据链接"}

// ExpectedRows is the number of data rows the reference set contains.
const ExpectedRows = 100

// Row is one sample line, normalized.
type Row struct {
	Line            int      // 1-based data row (header excluded)
	FactID          string   // generated: N0001 …
	Claim           string   // 待改写事实点
	AdoptionDisplay string   // 采纳情况 as written (采纳 / 改写 / 无法确定 / 无需查证 / 语义不明)
	Adoption        string   // storage enum: adopt / rewrite / undetermined / no_need / ambiguous
	Rewritten       string   // 改写后事实点
	Explanation     string   // 查证说明
	Links           []string // 证据链接, one per line
}

// Set is the whole file.
type Set struct {
	Rows []Row
}

// Counts summarizes the set for reports. All five adoption states in 02 §5.2
// are counted; a state with no rows simply stays zero.
type Counts struct {
	Total, Adopt, Rewrite, Undetermined, NoNeed, Ambiguous, WithLinks int
}

// Count returns the distribution of adoption statuses.
func (s *Set) Count() Counts {
	var c Counts
	c.Total = len(s.Rows)
	for _, r := range s.Rows {
		switch r.Adoption {
		case enum.Adopt:
			c.Adopt++
		case enum.Rewrite:
			c.Rewrite++
		case enum.Undetermined:
			c.Undetermined++
		case enum.NoNeed:
			c.NoNeed++
		case enum.Ambiguous:
			c.Ambiguous++
		}
		if len(r.Links) > 0 {
			c.WithLinks++
		}
	}
	return c
}

// Path returns the absolute location of example.xlsx in the repository.
func Path() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return filepath.Join("..", "..", "..", "docs", "Examples", "example.xlsx")
	}
	// server/internal/samples/samples.go → repo root
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file))))
	return filepath.Join(root, "docs", "Examples", "example.xlsx")
}

// Load reads and normalizes the workbook. Only the first sheet is used; the
// fixture's other sheets are empty and carry no data.
func Load(path string) (*Set, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("%s has no sheets", path)
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("read sheet %q: %w", sheets[0], err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s: sheet %q is empty", path, sheets[0])
	}
	if err := checkHeader(rows[0]); err != nil {
		return nil, err
	}

	set := &Set{}
	for _, rec := range rows[1:] {
		// The fixture has no blank records; treat a fully empty row as a data
		// regression rather than silently skipping it.
		if isBlankRecord(rec) {
			return nil, fmt.Errorf("row %d is entirely blank", len(set.Rows)+2)
		}
		line := len(set.Rows) + 1
		cell := func(i int) string {
			if i >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[i])
		}
		row := Row{
			Line:            line,
			FactID:          fmt.Sprintf("N%04d", line),
			Claim:           cell(0),
			AdoptionDisplay: cell(1),
			Rewritten:       cell(2),
			Explanation:     cell(3),
		}
		// The five adoption states come from the same mapping the model parser
		// uses (02 §5.2, and the agent prompt in docs/ValidateRules). The
		// reference file happens to use only 采纳 / 改写, but nothing here may
		// assume that: 无法确定 / 无需查证 / 语义不明 must load unchanged.
		adoption, ok := enum.AdoptionFromModel(row.AdoptionDisplay)
		if !ok {
			return nil, fmt.Errorf("row %d: unknown 采纳情况 %q (want one of 采纳/改写/无法确定/无需查证/语义不明)",
				line, row.AdoptionDisplay)
		}
		row.Adoption = adoption
		row.Links = splitLinks(cell(5))
		set.Rows = append(set.Rows, row)
	}
	if err := set.Validate(); err != nil {
		return nil, err
	}
	return set, nil
}

func checkHeader(header []string) error {
	if len(header) < len(Header) {
		return fmt.Errorf("header has %d columns, want %d", len(header), len(Header))
	}
	for i, want := range Header {
		got := strings.TrimSpace(header[i])
		if got != want {
			return fmt.Errorf("header column %d is %q, want %q", i+1, got, want)
		}
	}
	return nil
}

func isBlankRecord(rec []string) bool {
	for _, v := range rec {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

// LoadClaims reads a plain-text claim list: one claim per line, blank lines
// ignored, no reference answer.
//
// This exists for spot checks against statements that did not come from the
// business workbook. Rows carry no 采纳情况 / 查证说明, so every comparison in a
// replay report degrades to "no reference" rather than to a wrong verdict —
// callers must not treat the resulting set as a conformance fixture.
func LoadClaims(path string) (*Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	set := &Set{}
	text := strings.TrimPrefix(string(data), "\ufeff") // strip a leading BOM
	for _, line := range strings.Split(text, "\n") {
		claim := strings.TrimSpace(line)
		if claim == "" {
			continue
		}
		n := len(set.Rows) + 1
		set.Rows = append(set.Rows, Row{
			Line:   n,
			FactID: fmt.Sprintf("C%04d", n),
			Claim:  claim,
		})
	}
	if len(set.Rows) == 0 {
		return nil, fmt.Errorf("%s: no claims found", path)
	}
	return set, nil
}

// splitLinks handles the one-per-line convention documented in 03 §5.5. A few
// historical cells carry a stray trailing quote; it is trimmed here rather than
// edited out of the source workbook.
func splitLinks(raw string) []string {
	var out []string
	for _, l := range strings.Split(raw, "\n") {
		l = strings.TrimSpace(l)
		l = strings.TrimSpace(strings.TrimRight(l, `"`))
		if l == "" {
			continue
		}
		out = append(out, l)
	}
	return out
}

// Validate enforces the structural invariants the reference file is supposed to
// satisfy. A violation means the data changed shape, not that the product is
// wrong. The canonical row count is checked separately (see CountOK) so tests
// can validate small synthetic sets.
func (s *Set) Validate() error {
	if len(s.Rows) == 0 {
		return fmt.Errorf("sample set is empty")
	}
	for _, r := range s.Rows {
		if !enum.IsAdoption(r.Adoption) {
			return fmt.Errorf("row %d (%s): %q is not a valid adoption enum", r.Line, r.FactID, r.Adoption)
		}
		// 02 §1.1: only 改写 carries a rewritten claim; the other four states
		// must leave it empty.
		if r.Adoption == enum.Rewrite && r.Rewritten == "" {
			return fmt.Errorf("row %d (%s): 改写 without 改写后事实点", r.Line, r.FactID)
		}
		if r.Adoption != enum.Rewrite && r.Rewritten != "" {
			return fmt.Errorf("row %d (%s): 采纳情况 %q carries a 改写后事实点", r.Line, r.FactID, r.AdoptionDisplay)
		}
		if r.Claim == "" {
			return fmt.Errorf("row %d (%s): empty claim with 采纳情况 %q", r.Line, r.FactID, r.AdoptionDisplay)
		}
		if r.Explanation == "" {
			return fmt.Errorf("row %d (%s): missing 查证说明", r.Line, r.FactID)
		}
		for _, l := range r.Links {
			if !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
				return fmt.Errorf("row %d (%s): link %q is not an absolute URL", r.Line, r.FactID, l)
			}
		}
	}
	return nil
}

// CountOK reports whether the set has the canonical number of rows. The real
// fixture must pass; synthetic sets in tests may not.
func (s *Set) CountOK() bool { return len(s.Rows) == ExpectedRows }

// LinkDomains returns the distinct host names referenced by a row.
func (r Row) LinkDomains() []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range r.Links {
		d := domainOf(l)
		if d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

func domainOf(raw string) string {
	i := strings.Index(raw, "://")
	if i < 0 {
		return ""
	}
	rest := raw[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	rest = strings.TrimPrefix(rest, "www.")
	return strings.ToLower(rest)
}
