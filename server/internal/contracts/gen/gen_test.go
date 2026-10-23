package gen

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
)

func TestGenerateCoversEveryRequestFixture(t *testing.T) {
	dir := contracts.Dir()
	files, err := Generate(dir)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, name := range []string{ApifoxFile, HTTPFile} {
		if len(files[name]) == 0 {
			t.Fatalf("%s is empty", name)
		}
	}

	var bundle Bundle
	if err := json.Unmarshal(files[ApifoxFile], &bundle); err != nil {
		t.Fatalf("bundle is not valid JSON: %v", err)
	}

	cs, err := contracts.LoadAll(dir)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	byID := make(map[string]Case, len(bundle.Cases))
	for _, c := range bundle.Cases {
		if _, dup := byID[c.ContractID]; dup {
			t.Errorf("duplicate case for %s", c.ContractID)
		}
		byID[c.ContractID] = c
	}
	for _, c := range cs {
		_, hasCase := byID[c.ID]
		hasRequest := len(c.Request) > 0
		if hasRequest && !hasCase {
			t.Errorf("%s has a request but no generated case", c.ID)
		}
		if !hasRequest && hasCase {
			t.Errorf("%s has no request but a case was generated", c.ID)
		}
	}

	total := 0
	for _, n := range bundle.Meta.Counts {
		total += n
	}
	if total != len(cs) {
		t.Errorf("counts total = %d, fixtures = %d", total, len(cs))
	}
}

// TestGenerateIsDeterministic keeps generated artifacts reviewable: the same
// fixtures must always produce byte-identical output.
func TestGenerateIsDeterministic(t *testing.T) {
	first, err := Generate(contracts.Dir())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	second, err := Generate(contracts.Dir())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for name := range first {
		if !bytes.Equal(first[name], second[name]) {
			t.Errorf("%s changes between runs", name)
		}
	}
}

// TestGeneratedFilesAreCurrent catches hand edits of testdata/generated when the
// artifacts exist locally (the directory is gitignored, so absence is fine).
func TestGeneratedFilesAreCurrent(t *testing.T) {
	outDir := filepath.Join(filepath.Dir(contracts.Dir()), "generated")
	files, err := Generate(contracts.Dir())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for name, want := range files {
		path := filepath.Join(outDir, name)
		got, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			t.Skipf("%s not generated in this workspace; run `go run ./cmd/contractgen`", path)
		}
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale or hand-edited; regenerate with `go run ./cmd/contractgen`", path)
		}
	}
}

func TestSubstituteString(t *testing.T) {
	cases := map[string]string{
		"/api/v1/items/<item_id>": "/api/v1/items/{{item_id}}",
		"<api_key>":               "{{api_key}}",
		"Bearer <jwt>":            "Bearer {{jwt}}",
		"row_seq":                 "row_seq",
		"<not a placeholder>":     "<not a placeholder>",
	}
	for in, want := range cases {
		if got := substituteString(in); got != want {
			t.Errorf("substituteString(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGenerateRejectsHTTPWithoutPath(t *testing.T) {
	dir := t.TempDir()
	bad := `{"id":"rest.bad","doc":"x","request":{"method":"POST"},"expected":{"status":200,"body":{}}}`
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(dir); err == nil {
		t.Fatal("expected an error for an http request without method/path")
	}
}
