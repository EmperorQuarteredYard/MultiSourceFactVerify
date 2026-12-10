package agentTool

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msfv/internal/domain/budget"
)

type memCache struct {
	m    map[string]string
	setN int
	getN int
}

func (c *memCache) Get(_ context.Context, key string) (string, bool) {
	if c.m == nil {
		return "", false
	}
	v, ok := c.m[key]
	return v, ok
}

func (c *memCache) Set(_ context.Context, key, value string, _ time.Duration) {
	if c.m == nil {
		c.m = map[string]string{}
	}
	c.m[key] = value
	c.setN++
}

type echoTool struct{ class budget.Class }

func (e *echoTool) Name() string              { return "echo" }
func (e *echoTool) Description() string       { return "echo" }
func (e *echoTool) Schema() json.RawMessage   { return json.RawMessage(`{}`) }
func (e *echoTool) BudgetClass() budget.Class { return e.class }
func (e *echoTool) Call(_ context.Context, in json.RawMessage) (Result, error) {
	return Result{Content: strings.Repeat("x", 100)}, nil
}

func TestRegistryBudgetExhaustedReturnsGuidance(t *testing.T) {
	r := NewRegistry(&echoTool{class: budget.ClassSearch})
	b := budget.New()
	b.Search = b.MaxSearch
	res, err := r.Invoke(context.Background(), "echo", json.RawMessage(`{}`), b)
	if err != nil {
		t.Fatalf("触顶不应返回错误: %v", err)
	}
	if !strings.Contains(res.Content, "上限") {
		t.Fatalf("应返回结构化提示: %q", res.Content)
	}
}

func TestRegistryTruncatesAndCharges(t *testing.T) {
	r := NewRegistry(&echoTool{class: budget.ClassFetch})
	r.MaxChars = 10
	b := budget.New()
	res, err := r.Invoke(context.Background(), "echo", json.RawMessage(`{}`), b)
	if err != nil {
		t.Fatal(err)
	}
	if res.CharsOut > 10 || b.Fetch != 1 {
		t.Fatalf("截断或计费错误: chars=%d fetch=%d", res.CharsOut, b.Fetch)
	}
}

func TestWebSearchCacheHit(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		fmt.Fprint(w, `{"results":[{"title":"T","url":"https://a/x","summary":"S","rerank_score":2}]}`)
	}))
	defer srv.Close()
	cache := &memCache{}
	tool := NewWebSearch(srv.URL, "k", cache)
	in := json.RawMessage(`{"query":"  公司   成立 "}`)
	first, err := tool.Call(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	second, err := tool.Call(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if first.FromCache || !second.FromCache || atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("缓存未生效: firstCache=%v secondCache=%v calls=%d", first.FromCache, second.FromCache, calls)
	}
}

func TestWebFetchRejectsPrivateURL(t *testing.T) {
	tool := NewWebFetch("http://upstream", "k", "", nil)
	if _, err := tool.Call(context.Background(), json.RawMessage(`{"url":"http://127.0.0.1/x"}`)); err == nil {
		t.Fatal("内网地址应被拒绝")
	}
}
