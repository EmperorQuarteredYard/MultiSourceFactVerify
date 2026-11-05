// Tool-call logging and cost attribution (migration 0004, 09 §8).
//
// The property under test is that the tool half of the cost is auditable:
// every invocation leaves a row, cache hits are marked, and item_cost_logs
// splits tool spend from model spend. Without this the admin console can only
// say "12 fetches", never "12 fetches cost 6 fen".
package contracttest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/prompt"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/orchestrator"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/tools"
)

// toolLoopClient asks for one search and one fetch, then returns the canonical
// valid result. It is the smallest model that exercises both tool paths.
type toolLoopClient struct {
	round    int
	searches int
	fetches  int
}

func (c *toolLoopClient) Complete(ctx context.Context, req *model.Request) (*model.Response, error) {
	c.round++
	switch c.round {
	case 1:
		c.searches++
		return &model.Response{
			Text: "先检索。",
			ToolCalls: []model.ToolCall{{
				ID: "call_s", Name: "search", Arguments: `{"query":"公司 成立 时间"}`,
			}},
			Usage:    model.Usage{InputTokens: 1000, OutputTokens: 20, CacheMissTokens: 1000},
			Provider: "stub", Model: "stub-model",
		}, nil
	case 2:
		c.fetches++
		return &model.Response{
			Text: "再抓取。",
			ToolCalls: []model.ToolCall{{
				ID: "call_f", Name: "fetch", Arguments: `{"url":"https://example.gov.cn/about"}`,
			}},
			Usage: model.Usage{InputTokens: 2000, OutputTokens: 30, CacheHitTokens: 2000},
			// A cache hit is what makes the split meaningful.
			Provider: "stub", Model: "stub-model",
		}, nil
	default:
		return &model.Response{
			Text:     model.StubFullJSON,
			Usage:    model.Usage{InputTokens: 1500, OutputTokens: 200, CacheHitTokens: 1000, CacheMissTokens: 500},
			Provider: "stub", Model: "stub-model",
		}, nil
	}
}

func (c *toolLoopClient) Name() string     { return "stub" }
func (c *toolLoopClient) Model() string    { return "stub-model" }
func (c *toolLoopClient) Protocol() string { return "stub" }

func newToolOrch(t *testing.T, env *Env, client model.Client) *orchestrator.Orchestrator {
	t.Helper()
	stub := tools.NewStubTools()
	return orchestrator.New(orchestrator.Options{
		DB:          env.DB,
		Bus:         env.Bus,
		Router:      model.NewRouter(client, nil),
		Tools:       stub,
		Fetcher:     stub,
		Blocks:      prompt.DefaultBlocks(),
		Limits:      budget.Limits{MaxSearch: 3, MaxFetch: 12, MaxChars: 8000, MaxTokens: 32768},
		Prices:      pricing.Default(),
		ToolRates:   pricing.ToolRates{Search: 0.005, Fetch: 0.005},
		ModelRates:  pricing.ModelRates{CacheHit: 0.02, CacheMiss: 1.0, Output: 4.0},
		ItemTimeout: 20 * time.Second,
	})
}

func TestToolCallsAreLoggedPerInvocation(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	it := seedOneItem(t, env, 100)

	orch := newToolOrch(t, env, &toolLoopClient{})
	if err := orch.ProcessItem(context.Background(), it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	calls, err := env.DB.RecentToolCalls(context.Background(), it.PublicID, "", 50)
	if err != nil {
		t.Fatalf("RecentToolCalls: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("tool calls = %d, want 2 (one search, one fetch)", len(calls))
	}
	// Newest first: the fetch comes last, so it is row 0.
	if calls[0].Kind != "fetch" || calls[1].Kind != "search" {
		t.Fatalf("kinds = %q,%q, want fetch,search", calls[0].Kind, calls[1].Kind)
	}
	if calls[1].Target != "公司 成立 时间" {
		t.Errorf("search target = %q, want the query text", calls[1].Target)
	}
	if calls[0].Domain != "example.gov.cn" {
		t.Errorf("fetch domain = %q, want example.gov.cn", calls[0].Domain)
	}
	if calls[0].CharsOut == 0 {
		t.Error("fetch chars_out = 0; the console needs it to explain token growth")
	}
}

func TestToolCallsRecordCacheHits(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	it := seedOneItem(t, env, 100)

	// A fetcher that always reports a cache hit models the second item that
	// references the same URL within the TTL.
	orch := orchestrator.New(orchestrator.Options{
		DB:          env.DB,
		Bus:         env.Bus,
		Router:      model.NewRouter(&toolLoopClient{}, nil),
		Tools:       cachedTools{},
		Fetcher:     cachedTools{},
		Blocks:      prompt.DefaultBlocks(),
		Limits:      budget.Limits{MaxSearch: 3, MaxFetch: 12, MaxChars: 8000, MaxTokens: 32768},
		Prices:      pricing.Default(),
		ToolRates:   pricing.ToolRates{Search: 0.005, Fetch: 0.005},
		ItemTimeout: 20 * time.Second,
	})
	if err := orch.ProcessItem(context.Background(), it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	usage, err := env.DB.ToolTotals(context.Background(), nil)
	if err != nil {
		t.Fatalf("ToolTotals: %v", err)
	}
	if usage.Searches != 1 || usage.Fetches != 1 {
		t.Fatalf("searches/fetches = %d/%d, want 1/1", usage.Searches, usage.Fetches)
	}
	if usage.CacheHits != 2 {
		t.Errorf("cache hits = %d, want 2 (both calls report a hit)", usage.CacheHits)
	}
}

// cachedTools reports from_cache on every call.
type cachedTools struct{}

func (cachedTools) Search(ctx context.Context, query string, limit int) (*tools.SearchResponse, error) {
	return &tools.SearchResponse{FromCache: true, Results: []tools.SearchResult{{
		Title: "关于我们", URL: "https://example.gov.cn/about", Snippet: "成立于 2001 年",
	}}}, nil
}

func (cachedTools) Fetch(ctx context.Context, rawURL string) (*tools.FetchResponse, error) {
	return &tools.FetchResponse{
		FinalURL: rawURL, Title: "关于我们", Status: 200, ContentType: "text/markdown",
		Text: "本公司成立于 2001 年", FromCache: true,
	}, nil
}

func TestItemCostSplitsToolAndModelSpend(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	it := seedOneItem(t, env, 100)

	orch := newToolOrch(t, env, &toolLoopClient{})
	if err := orch.ProcessItem(context.Background(), it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	cost, err := env.DB.ItemCost(context.Background(), it.ID)
	if err != nil {
		t.Fatalf("ItemCost: %v", err)
	}
	if !cost.HasCostDetail {
		t.Fatal("has_cost_detail = false; the split was not written")
	}
	if cost.SearchCalls != 1 || cost.FetchCalls != 1 {
		t.Errorf("calls = %d/%d, want 1/1", cost.SearchCalls, cost.FetchCalls)
	}
	// 2 calls × 0.005 CNY = 0.01 CNY = 10,000 micros.
	if cost.ToolMicros != 10_000 {
		t.Errorf("tool micros = %d, want 10000", cost.ToolMicros)
	}
	if cost.ModelMicros <= 0 {
		t.Errorf("model micros = %d, want > 0", cost.ModelMicros)
	}
	if cost.TotalMicros != cost.ToolMicros+cost.ModelMicros {
		t.Errorf("total %d != tool %d + model %d", cost.TotalMicros, cost.ToolMicros, cost.ModelMicros)
	}
}

func TestAdminToolUsageEndpoint(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	user := env.seedUserWithRole(t, "user@example.com", "user")
	it := seedItemFor(t, env, user.User)

	// Two logged calls so the aggregate has something to count.
	for _, c := range []*store.ToolCallLog{
		{ItemID: it.ID, UserID: user.User.ID, Kind: "search", Target: "查询一", ResultCount: 3, CharsOut: 400},
		{ItemID: it.ID, UserID: user.User.ID, Kind: "fetch", Target: "https://a.example/x",
			Domain: "a.example", CharsOut: 1200, FromCache: true},
	} {
		env.DB.LogToolCall(context.Background(), c)
	}

	var usage struct {
		Since  string `json:"since"`
		Totals struct {
			Searches     int     `json:"searches"`
			Fetches      int     `json:"fetches"`
			CacheHits    int     `json:"cache_hits"`
			CacheHitRate float64 `json:"cache_hit_rate"`
		} `json:"totals"`
		Cost struct {
			ToolMicros  int64 `json:"tool_micros"`
			ModelMicros int64 `json:"model_micros"`
		} `json:"cost"`
		Rates struct {
			SearchPerCall float64 `json:"search_per_call"`
			FetchPerCall  float64 `json:"fetch_per_call"`
		} `json:"rates"`
		TopDomains []map[string]any `json:"top_domains"`
	}
	if code := env.getJSON(t, admin, "/admin/v1/tool-usage", &usage); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if usage.Totals.Searches != 1 || usage.Totals.Fetches != 1 {
		t.Errorf("totals = %d/%d, want 1/1", usage.Totals.Searches, usage.Totals.Fetches)
	}
	if usage.Totals.CacheHits != 1 {
		t.Errorf("cache hits = %d, want 1", usage.Totals.CacheHits)
	}
	if usage.Rates.SearchPerCall != 0.005 || usage.Rates.FetchPerCall != 0.005 {
		t.Errorf("rates = %v/%v, want 0.005/0.005", usage.Rates.SearchPerCall, usage.Rates.FetchPerCall)
	}
	if len(usage.TopDomains) != 1 || usage.TopDomains[0]["domain"] != "a.example" {
		t.Errorf("top_domains = %v, want the single fetched domain", usage.TopDomains)
	}
	if usage.Since == "" {
		t.Error("since is empty; the console must label the window")
	}
}

func TestAdminToolCallsEndpointFiltersByItem(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	user := env.seedUserWithRole(t, "user@example.com", "user")
	it := seedItemFor(t, env, user.User)

	env.DB.LogToolCall(context.Background(), &store.ToolCallLog{
		ItemID: it.ID, UserID: user.User.ID, Kind: "fetch", Target: "https://b.example/y",
		Domain: "b.example", CharsOut: 900,
	})

	var body struct {
		Calls []map[string]any `json:"calls"`
	}
	path := "/admin/v1/tool-calls?item_id=" + it.PublicID
	if code := env.getJSON(t, admin, path, &body); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if len(body.Calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(body.Calls))
	}
	if body.Calls[0]["kind"] != "fetch" {
		t.Errorf("kind = %v, want fetch", body.Calls[0]["kind"])
	}
	if body.Calls[0]["fact_id"] != it.FactID {
		t.Errorf("fact_id = %v, want %s", body.Calls[0]["fact_id"], it.FactID)
	}

	// A non-admin gets 403, same as every other admin route.
	var forbidden map[string]any
	if code := env.getJSON(t, user, path, &forbidden); code != http.StatusForbidden {
		t.Errorf("ordinary user status = %d, want 403", code)
	}
}

func TestAdminItemExposesToolSpend(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	user := env.seedUserWithRole(t, "user@example.com", "user")
	it := seedItemFor(t, env, user.User)

	env.DB.LogToolCall(context.Background(), &store.ToolCallLog{
		ItemID: it.ID, UserID: user.User.ID, Kind: "fetch",
		Target: "https://c.example/z", Domain: "c.example", CharsOut: 500,
	})
	if _, err := env.DB.ExecContext(context.Background(),
		`INSERT INTO item_cost_logs (item_id, provider, search_calls, fetch_calls,
		 tool_cost_micros, model_cost_micros, tokens_in, tokens_out, est_cost_micros)
		 VALUES (?, 'stub', 0, 1, 5000, 2000, 100, 50, 7000)`, it.ID); err != nil {
		t.Fatalf("seed cost row: %v", err)
	}

	var view map[string]any
	if code := env.getJSON(t, admin, "/admin/v1/items/"+it.PublicID, &view); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	calls, ok := view["tool_calls"].([]any)
	if !ok || len(calls) != 1 {
		t.Fatalf("tool_calls = %v, want one entry", view["tool_calls"])
	}
	cost, ok := view["tool_cost"].(map[string]any)
	if !ok {
		t.Fatalf("tool_cost missing: %v", view["tool_cost"])
	}
	if cost["tool_cost_micros"] != float64(5000) {
		t.Errorf("tool_cost_micros = %v, want 5000", cost["tool_cost_micros"])
	}
	if cost["model_cost_micros"] != float64(2000) {
		t.Errorf("model_cost_micros = %v, want 2000", cost["model_cost_micros"])
	}
}

// The user DTO must not gain any of this: cost is admin-side information
// (06 §5 forbids exposing token/检索 counts to users).
func TestUserItemStaysCleanOfToolCost(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	user := env.seedUserWithRole(t, "user@example.com", "user")
	it := seedItemFor(t, env, user.User)

	raw, err := json.Marshal(user.User.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	_ = raw

	var view map[string]any
	if code := env.getJSON(t, user, "/api/v1/items/"+it.PublicID, &view); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	for _, k := range []string{"tool_calls", "tool_cost", "search_calls", "fetch_calls", "tokens_total"} {
		if _, ok := view[k]; ok {
			t.Errorf("user item view leaked %q", k)
		}
	}
}

func TestToolFailureIsLoggedWithCode(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	it := seedOneItem(t, env, 100)

	orch := orchestrator.New(orchestrator.Options{
		DB:          env.DB,
		Bus:         env.Bus,
		Router:      model.NewRouter(&toolLoopClient{}, nil),
		Tools:       failingTools{},
		Fetcher:     failingTools{},
		Blocks:      prompt.DefaultBlocks(),
		Limits:      budget.Limits{MaxSearch: 3, MaxFetch: 12, MaxChars: 8000, MaxTokens: 32768},
		Prices:      pricing.Default(),
		ToolRates:   pricing.ToolRates{Search: 0.005, Fetch: 0.005},
		ItemTimeout: 20 * time.Second,
	})
	if err := orch.ProcessItem(context.Background(), it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	calls, err := env.DB.RecentToolCalls(context.Background(), it.PublicID, "", 50)
	if err != nil {
		t.Fatalf("RecentToolCalls: %v", err)
	}
	var failed int
	for _, c := range calls {
		if c.ErrorCode != "" {
			failed++
			if c.ErrorCode[:7] != "E_TOOL_" {
				t.Errorf("error code %q does not start with E_TOOL_", c.ErrorCode)
			}
		}
	}
	if failed != 2 {
		t.Errorf("failed calls = %d, want 2", failed)
	}
}

type failingTools struct{}

func (failingTools) Search(ctx context.Context, query string, limit int) (*tools.SearchResponse, error) {
	return nil, &tools.ToolError{Kind: "upstream", Status: 502}
}

func (failingTools) Fetch(ctx context.Context, rawURL string) (*tools.FetchResponse, error) {
	return nil, &tools.ToolError{Kind: "network", Err: fmt.Errorf("timeout")}
}

var _ = enum.ItemReady
