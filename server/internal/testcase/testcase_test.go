package testcase

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeFixture drops a fixture into a temp dir and returns its path.
func writeFixture(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

type sampleRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Body    map[string]any    `json:"body"`
}

type sampleCase struct {
	ID      string        `json:"id"`
	Doc     string        `json:"doc"`
	Request sampleRequest `json:"request"`
	Vars    map[string]string `json:"vars"`
}

func TestLoadDecodesIntoStructPointer(t *testing.T) {
	path := writeFixture(t, "rest/tasks.create.json", `{
		"id": "rest.tasks.create.page",
		"doc": "06 §2.3",
		"request": {
			"method": "POST",
			"path": "/api/v1/tasks",
			"headers": { "X-Api-Key": "$API_KEY$" },
			"body": { "source": "page" }
		}
	}`)

	var c sampleCase
	if _, err := Load(path, &c); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.ID != "rest.tasks.create.page" {
		t.Errorf("ID = %q", c.ID)
	}
	if c.Request.Method != "POST" {
		t.Errorf("Method = %q", c.Request.Method)
	}
	if got := c.Request.Headers["X-Api-Key"]; got != "$API_KEY$" {
		t.Errorf("header = %q, want the raw identifier before Bind", got)
	}
}

func TestLoadRejectsNonPointer(t *testing.T) {
	path := writeFixture(t, "x.json", `{"id":"x","doc":"06"}`)
	var c sampleCase
	_, err := Load(path, c)
	if err == nil {
		t.Fatal("expected an error for a non-pointer target")
	}
	if !strings.Contains(err.Error(), "pointer") {
		t.Errorf("error should mention pointer, got %v", err)
	}
}

func TestLoadRejectsMalformedJSONWithPath(t *testing.T) {
	path := writeFixture(t, "bad.json", `{"id":`)
	_, err := Load(path, &sampleCase{})
	if err == nil {
		t.Fatal("expected a JSON error")
	}
}

func TestBindReplacesIdentifiersRecursively(t *testing.T) {
	path := writeFixture(t, "ws/claim.json", `{
		"id": "ws.claim.submit",
		"doc": "06 §3",
		"request": {
			"method": "GET",
			"path": "$BASE_URL$/api/v1/items/$ITEM_ID$?date=$DATE$",
			"headers": { "X-Api-Key": "$API_KEY$", "X-Static": "keep-me" },
			"body": {
				"task_id": "$TASK_ID$",
				"nested": { "list": ["$ITEM_ID$", 42, true] }
			}
		}
	}`)
	var c sampleCase
	cs, err := Load(path, &c)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	vars := Vars{
		"BASE_URL": "http://127.0.0.1:18080",
		"ITEM_ID":  "it_u1_t1_f1",
		"DATE":     "2026-11-13",
		"API_KEY":  "ak_live_123",
		"TASK_ID":  "tk_1",
	}
	if err := cs.Bind(vars); err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if want := "http://127.0.0.1:18080/api/v1/items/it_u1_t1_f1?date=2026-11-13"; c.Request.Path != want {
		t.Errorf("path = %q, want %q", c.Request.Path, want)
	}
	if got := c.Request.Headers["X-Static"]; got != "keep-me" {
		t.Errorf("static header changed: %q", got)
	}
	if got := c.Request.Body["task_id"]; got != "tk_1" {
		t.Errorf("body.task_id = %v", got)
	}
	nested, ok := c.Request.Body["nested"].(map[string]any)
	if !ok {
		t.Fatalf("nested is %T", c.Request.Body["nested"])
	}
	list, ok := nested["list"].([]any)
	if !ok || len(list) != 3 {
		t.Fatalf("nested.list = %v", nested["list"])
	}
	if list[0] != "it_u1_t1_f1" {
		t.Errorf("nested.list[0] = %v", list[0])
	}
	if list[1] != float64(42) || list[2] != true {
		t.Errorf("non-string values must be untouched, got %v", list)
	}
}

func TestBindLeavesFormatPlaceholdersAlone(t *testing.T) {
	var body = struct {
		Path string `json:"path"`
	}{Path: "/api/v1/items/<item_id>"}
	if err := Bind(&body, Vars{"ITEM_ID": "x"}); err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if body.Path != "/api/v1/items/<item_id>" {
		t.Errorf("Bind must not touch <...> placeholders, got %q", body.Path)
	}
}

func TestBindReportsUnknownIdentifierWithJSONPath(t *testing.T) {
	path := writeFixture(t, "rest/bad_var.json", `{
		"id": "rest.bad",
		"doc": "06",
		"request": { "method": "GET", "path": "/api/v1/items/$ITEM_IDS$" }
	}`)
	var c sampleCase
	cs, err := Load(path, &c)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	err = cs.Bind(Vars{"ITEM_ID": "it_1"})
	if err == nil {
		t.Fatal("expected unknown identifier to fail")
	}
	var unknown *UnknownIdentifierError
	if !errors.As(err, &unknown) {
		t.Fatalf("error type = %T, want *UnknownIdentifierError", err)
	}
	if unknown.Name != "ITEM_IDS" {
		t.Errorf("Name = %q", unknown.Name)
	}
	if !strings.Contains(err.Error(), "rest/bad_var.json") {
		t.Errorf("error should carry the file name, got %v", err)
	}
	if !strings.Contains(err.Error(), "request.path") {
		t.Errorf("error should carry the JSON path, got %v", err)
	}
}

func TestBindSubstitutesEmptyStringWhenVarIsEmpty(t *testing.T) {
	var body = struct {
		Value string `json:"v"`
	}{Value: "$OPTIONAL$"}
	if err := Bind(&body, Vars{"OPTIONAL": ""}); err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if body.Value != "" {
		t.Errorf("v = %q, want empty", body.Value)
	}
}

func TestBindAcceptsPlainMaps(t *testing.T) {
	v := map[string]any{"path": "/items/$ITEM_ID$"}
	if err := Bind(v, Vars{"ITEM_ID": "it_9"}); err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if v["path"] != "/items/it_9" {
		t.Errorf("path = %v", v["path"])
	}
}

func TestBindRequiresPointerToStruct(t *testing.T) {
	var c sampleCase
	if err := Bind(c, Vars{}); err == nil {
		t.Fatal("expected error for a non-pointer value")
	}
}

func TestLoadDirWalksSortedAndCarriesGroup(t *testing.T) {
	dir := t.TempDir()
	for name, id := range map[string]string{
		"b.json": "rest.b",
		"a.json": "rest.a",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"id":"`+id+`","doc":"06"}`), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	var seen []string
	err := LoadDir(dir, func(c *Case) (any, error) {
		var s sampleCase
		seen = append(seen, c.Name)
		return &s, nil
	})
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if !reflect.DeepEqual(seen, []string{"a.json", "b.json"}) {
		t.Errorf("order = %v, want sorted", seen)
	}
}

func TestLoadDirSkipsNilTargets(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "skip.json"), []byte(`{"id":"x","doc":"06"}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	called := 0
	err := LoadDir(dir, func(c *Case) (any, error) {
		called++
		return nil, nil
	})
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if called != 1 {
		t.Errorf("callback called %d times", called)
	}
}

func TestLoadDirPropagatesCallbackError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.json"), []byte(`{"id":"x","doc":"06"}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	boom := errors.New("boom")
	if err := LoadDir(dir, func(c *Case) (any, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Fatalf("error = %v, want boom", err)
	}
}

func TestJSONPathInErrorPointsAtNestedField(t *testing.T) {
	var v = struct {
		Body struct {
			Deep []string `json:"deep"`
		} `json:"body"`
	}{}
	v.Body.Deep = []string{"ok", "$MISSING$"}
	err := Bind(&v, Vars{})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "body.deep[1]") {
		t.Errorf("error = %v, want body.deep[1]", err)
	}
}

func TestConstantsHaveNoOverlap(t *testing.T) {
	// $...$ and <...> must stay disjoint: Bind owns the former, match owns the
	// latter (12 §3.2).
	if IdentifierPattern.MatchString("<item_id>") {
		t.Error("identifier pattern must not match <...> placeholders")
	}
	if !IdentifierPattern.MatchString("$ITEM_ID$") {
		t.Error("identifier pattern must match $ITEM_ID$")
	}
}
