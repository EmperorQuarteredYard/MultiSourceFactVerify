package gen

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// TestNativeApifoxShape pins the verified native format (see
// internal/contracts/apifox): the top-level keys and the shape of one api with
// its case. If Apifox changes its export, this test is the first to notice.
func TestNativeApifoxShape(t *testing.T) {
	files, err := Generate(contracts.Dir())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	raw, ok := files[ApifoxNativeFile]
	if !ok || len(raw) == 0 {
		t.Fatalf("%s missing", ApifoxNativeFile)
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("native file is not JSON: %v", err)
	}
	required := []string{
		"apifoxProject", "info", "apiCollection", "socketCollection", "docCollection",
		"schemaCollection", "apiTestCaseCollection", "apiTestSuiteCollection",
		"environments", "commonScripts", "databaseConnections", "globalVariables",
		"projectSetting",
	}
	for _, k := range required {
		if _, ok := doc[k]; !ok {
			t.Errorf("native file missing top-level key %q", k)
		}
	}

	var version string
	if err := json.Unmarshal(doc["apifoxProject"], &version); err != nil || version == "" {
		t.Errorf("apifoxProject = %q, want a version string", version)
	}

	var folders []struct {
		Name  string `json:"name"`
		Items []struct {
			Name string `json:"name"`
			API  struct {
				ID     string `json:"id"`
				Method string `json:"method"`
				Path   string `json:"path"`
				Status string `json:"status"`
				Cases  []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"cases"`
				RequestBody struct {
					Type       string `json:"type"`
					JSONSchema any    `json:"jsonSchema"`
				} `json:"requestBody"`
			} `json:"api"`
		} `json:"items"`
	}
	if err := json.Unmarshal(doc["apiCollection"], &folders); err != nil {
		t.Fatalf("apiCollection: %v", err)
	}
	if len(folders) == 0 {
		t.Fatal("apiCollection is empty")
	}

	apis := 0
	withBody := 0
	for _, f := range folders {
		for _, it := range f.Items {
			apis++
			if it.API.ID == "" || it.API.Method == "" || it.API.Path == "" {
				t.Errorf("%s: api lacks id/method/path", it.Name)
			}
			if it.API.Method != strings.ToLower(it.API.Method) {
				t.Errorf("%s: method %q must be lowercase in Apifox exports", it.Name, it.API.Method)
			}
			if len(it.API.Cases) == 0 {
				t.Errorf("%s: api has no cases", it.Name)
			}
			for _, c := range it.API.Cases {
				if c.ID == "" || c.Name == "" {
					t.Errorf("%s: case lacks id or name", it.Name)
				}
			}
			if it.API.RequestBody.Type != "none" {
				withBody++
				if it.API.RequestBody.JSONSchema == nil {
					t.Errorf("%s: request body without jsonSchema", it.Name)
				}
			}
		}
	}
	if apis == 0 {
		t.Fatal("no APIs generated")
	}
	if withBody == 0 {
		t.Error("no API carries a request body; body conversion may be broken")
	}
}
