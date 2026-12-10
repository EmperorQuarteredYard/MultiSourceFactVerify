package contracttest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"msfv/internal/testcase"
)

func (e *env) do(t *testing.T, step *Step, vars map[string]string) (*response, error) {
	t.Helper()
	if err := testcase.Bind(vars, step); err != nil {
		return nil, err
	}
	path := step.Path
	if !strings.HasPrefix(path, "http") {
		path = e.baseURL + path
	}
	var rdr io.Reader
	if step.Body != nil {
		raw, err := json.Marshal(step.Body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(step.Method, path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range step.Headers {
		req.Header.Set(k, v)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := &response{status: resp.StatusCode, raw: raw}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.body)
	}
	return out, nil
}

// lookup 按 a.b.c 取 JSON 值并转成字符串。
func lookup(body map[string]any, path string) (string, error) {
	var cur any = body
	for _, seg := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]any:
			cur = node[seg]
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return "", fmt.Errorf("路径 %s 数组下标非法", path)
			}
			cur = node[idx]
		default:
			return "", fmt.Errorf("路径 %s 不是对象或数组", path)
		}
	}
	switch v := cur.(type) {
	case string:
		return v, nil
	case float64:
		return fmt.Sprintf("%.0f", v), nil
	case bool:
		return fmt.Sprintf("%t", v), nil
	case nil:
		return "", fmt.Errorf("路径 %s 为空", path)
	default:
		raw, _ := json.Marshal(v)
		return string(raw), nil
	}
}

var _ = http.MethodGet
