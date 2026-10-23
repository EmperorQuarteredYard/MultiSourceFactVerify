// Package samples loads manual/example.csv, the business-provided 120-row
// sample set with human reference answers (see testdata/samples/README.md).
//
// The file is GB18030-encoded; reading it as UTF-8 yields mojibake, so decoding
// lives here rather than in the test.
package samples

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// Row is one sample line, normalized.
type Row struct {
	Line            int      // 1-based data row (header excluded)
	FactID          string   // generated: N0001 …
	Claim           string   // 待改写事实点
	AdoptionDisplay string   // 采纳情况 as written (采纳 / 改写 / "")
	Adoption        string   // adopt / rewrite / no_need
	Rewritten       string   // 改写后事实点
	Explanation     string   // 查证说明
	Links           []string // 证据链接, one per line, quotes trimmed
}

// Set is the whole file.
type Set struct {
	Rows []Row
}

// Counts summarizes the set for reports.
type Counts struct {
	Total, Adopt, Rewrite, NoNeed, WithLinks int
}

// Count returns the distribution of adoption statuses.
func (s *Set) Count() Counts {
	var c Counts
	c.Total = len(s.Rows)
	for _, r := range s.Rows {
		switch r.Adoption {
		case "adopt":
			c.Adopt++
		case "rewrite":
			c.Rewrite++
		case "no_need":
			c.NoNeed++
		}
		if len(r.Links) > 0 {
			c.WithLinks++
		}
	}
	return c
}

// Path returns the absolute location of example.csv in the repository.
func Path() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return filepath.Join("..", "..", "..", "manual", "example.csv")
	}
	// server/internal/samples/samples.go → repo root
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file))))
	return filepath.Join(root, "manual", "example.csv")
}

// Load reads and normalizes the CSV.
func Load(path string) (*Set, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	decoded := transform.NewReader(f, simplifiedchinese.GB18030.NewDecoder())
	reader := csv.NewReader(decoded)
	reader.FieldsPerRecord = -1 // tolerate ragged rows; validated below
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	if len(header) < 6 {
		return nil, fmt.Errorf("header has %d columns, want 6", len(header))
	}

	set := &Set{}
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", len(set.Rows)+2, err)
		}
		for len(rec) < 6 {
			rec = append(rec, "")
		}
		line := len(set.Rows) + 1
		row := Row{
			Line:            line,
			FactID:          fmt.Sprintf("N%04d", line),
			Claim:           strings.TrimSpace(rec[0]),
			AdoptionDisplay: strings.TrimSpace(rec[1]),
			Rewritten:       strings.TrimSpace(rec[2]),
			Explanation:     strings.TrimSpace(rec[3]),
		}
		switch row.AdoptionDisplay {
		case "采纳":
			row.Adoption = "adopt"
		case "改写":
			row.Adoption = "rewrite"
		case "":
			row.Adoption = "no_need"
		default:
			return nil, fmt.Errorf("row %d: unknown 采纳情况 %q", line, row.AdoptionDisplay)
		}
		for _, l := range strings.Split(rec[5], "\n") {
			l = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(l), `"`))
			if l == "" {
				continue
			}
			row.Links = append(row.Links, l)
		}
		set.Rows = append(set.Rows, row)
	}
	if err := set.Validate(); err != nil {
		return nil, err
	}
	return set, nil
}

// Validate enforces the invariants the reference file is supposed to satisfy.
// A violation means the data changed shape, not that the product is wrong.
func (s *Set) Validate() error {
	if len(s.Rows) == 0 {
		return fmt.Errorf("sample set is empty")
	}
	for _, r := range s.Rows {
		if r.Adoption == "rewrite" && r.Rewritten == "" {
			return fmt.Errorf("row %d (%s): 改写 without 改写后事实点", r.Line, r.FactID)
		}
		if r.Adoption != "rewrite" && r.Rewritten != "" {
			return fmt.Errorf("row %d (%s): 采纳情况 %q carries a 改写后事实点", r.Line, r.FactID, r.AdoptionDisplay)
		}
		if r.Adoption == "no_need" {
			if r.Claim != "" {
				return fmt.Errorf("row %d (%s): empty 采纳情况 but non-empty claim", r.Line, r.FactID)
			}
			continue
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
