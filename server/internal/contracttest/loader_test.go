// Loader conformance: every fixture must load through internal/testcase, and
// runtime identifiers must resolve from the seed. This is what makes the loader
// the single entry point rather than one option among several (ADR-043).
package contracttest

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/testcase"
)

var identifierInFile = testcase.IdentifierPattern

// identifiersInFixtures returns every $NAME$ used anywhere in the fixture tree.
func identifiersInFixtures(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	err := filepath.WalkDir(ContractDir(), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range identifierInFile.FindAllSubmatch(b, -1) {
			seen[string(m[1])] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestEveryFixtureLoadsThroughTestcase walks the contract tree with the shared
// loader. Reading the files any other way is how the two paths drift.
func TestEveryFixtureLoadsThroughTestcase(t *testing.T) {
	root := ContractDir()
	var files int
	err := testcase.LoadDir(root, func(c *testcase.Case) (any, error) {
		files++
		var raw map[string]any
		return &raw, nil
	})
	if err != nil {
		t.Fatalf("load contracts: %v", err)
	}
	if files == 0 {
		t.Fatal("no fixtures found")
	}
}

// TestFixturesUseIdentifiersNotLiteralURLs keeps base URLs and credentials out of
// the fixtures: they carry $BASE_URL$ / $API_KEY$, never a real host.
func TestFixturesUseIdentifiersNotLiteralURLs(t *testing.T) {
	literal := regexp.MustCompile(`https?://(127\.0\.0\.1|localhost)`)
	if err := filepath.WalkDir(ContractDir(), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if literal.Match(b) {
			t.Errorf("%s: hardcoded base URL; use $BASE_URL$ (12 §3.2)", path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk: %v", err)
	}
}

// TestBindCoversEveryIdentifierUsedInFixtures fails when a fixture introduces an
// identifier the harness cannot resolve. Without this, a typo only shows up when
// that one case runs — or worse, the literal reaches the server.
func TestBindCoversEveryIdentifierUsedInFixtures(t *testing.T) {
	err := testcase.LoadDir(ContractDir(), func(c *testcase.Case) (any, error) {
		var doc map[string]any
		return &doc, nil
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// A fixture identifier with no seed value surfaces as
	// UnknownIdentifierError. The Vars keys mirror 12 §3.2 and seed.Resolve.
	known := (&Seed{}).Vars()
	for _, name := range identifiersInFixtures(t) {
		if _, ok := known[name]; !ok {
			t.Errorf("fixture uses $%s$ but no seed value exists; add it to 12 §3.2 and Seed.valueOf", name)
		}
	}
}
