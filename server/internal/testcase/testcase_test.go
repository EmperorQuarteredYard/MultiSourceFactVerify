package testcase

import (
	"os"
	"path/filepath"
	"testing"
)

type sampleReq struct {
	Path string            `json:"path"`
	Body map[string]string `json:"body"`
	Tags []string          `json:"tags"`
}

func TestLoadAndBind(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	body := `{"path":"$BASE_URL$/tasks/$TASK_ID$","body":{"k":"$API_KEY$"},"tags":["$BASE_URL$"]}`
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var req sampleReq
	if err := Load(p, &req); err != nil {
		t.Fatalf("Load: %v", err)
	}
	vars := map[string]string{"BASE_URL": "http://x", "TASK_ID": "at_1", "API_KEY": "ak_live_1"}
	if err := Bind(vars, &req); err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if req.Path != "http://x/tasks/at_1" || req.Body["k"] != "ak_live_1" || req.Tags[0] != "http://x" {
		t.Fatalf("替换结果错误: %+v", req)
	}
}

func TestBindUnknownIdentifierFails(t *testing.T) {
	req := sampleReq{Path: "$NOPE$/x"}
	if err := Bind(map[string]string{"BASE_URL": "x"}, &req); err == nil {
		t.Fatal("未知标识符应失败")
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	_ = os.WriteFile(p, []byte(`{"path":"x","unexpected":1}`), 0o600)
	var req sampleReq
	if err := Load(p, &req); err == nil {
		t.Fatal("未知字段应失败，防止契约拼写错误")
	}
}

func TestBindReplacesInsideInterfaceMaps(t *testing.T) {
	step := struct {
		Body any `json:"body"`
	}{Body: map[string]any{"refresh_token": "$REFRESH$", "nested": map[string]any{"k": "$REFRESH$"}}}
	if err := Bind(map[string]string{"REFRESH": "rf_1"}, &step); err != nil {
		t.Fatal(err)
	}
	body := step.Body.(map[string]any)
	if body["refresh_token"] != "rf_1" {
		t.Fatalf("顶层未替换: %#v", body)
	}
	if body["nested"].(map[string]any)["k"] != "rf_1" {
		t.Fatalf("嵌套未替换: %#v", body)
	}
}
