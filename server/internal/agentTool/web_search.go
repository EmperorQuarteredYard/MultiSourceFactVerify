package agentTool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"msfv/internal/domain/budget"
	"msfv/internal/msvcErrors"
	"msfv/internal/utils"
)

// WebSearch 对接搜索服务提供商（07 §3.3）。
type WebSearch struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
	Cache   Cache
	TTL     time.Duration
}

// NewWebSearch 构造工具。
func NewWebSearch(baseURL, apiKey string, cache Cache) *WebSearch {
	return &WebSearch{BaseURL: baseURL, APIKey: apiKey, Cache: cache,
		HTTP: &http.Client{Timeout: 30 * time.Second}, TTL: 10 * time.Minute}
}

func (w *WebSearch) Name() string { return "web_search" }

func (w *WebSearch) Description() string {
	return "按查询串检索网页，返回标题、URL 与摘要；不返回网页正文（正文请用 web_fetch）。"
}

func (w *WebSearch) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"检索词，1-128 字符"},"count":{"type":"integer","minimum":1,"maximum":50,"default":10}},"required":["query"]}`)
}

func (w *WebSearch) BudgetClass() budget.Class { return budget.ClassSearch }

type searchItem struct {
	Title     string  `json:"title"`
	URL       string  `json:"url"`
	Snippet   string  `json:"snippet"`
	Summary   string  `json:"summary"`
	RankScore float64 `json:"rerank_score"`
	Authority int     `json:"authority"`
	Date      string  `json:"date"`
}

type searchResponse struct {
	Results []searchItem `json:"results"`
}

// Call 执行检索；10 分钟内同 query 命中缓存。
func (w *WebSearch) Call(ctx context.Context, raw json.RawMessage) (Result, error) {
	var in struct {
		Query string `json:"query"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{}, msvcErrors.New(msvcErrors.EValidation).WithMessage("query 参数非法")
	}
	query := utils.NormalizeSpace(in.Query)
	if query == "" || len([]rune(query)) > 128 {
		return Result{}, msvcErrors.New(msvcErrors.EValidation).WithMessage("query 必须为 1-128 字符")
	}
	count := in.Count
	if count <= 0 {
		count = 10
	}
	if count > 50 {
		count = 50
	}
	key := "search:" + utils.URLHash(query)
	if w.Cache != nil {
		if cached, ok := w.Cache.Get(ctx, key); ok {
			var resp searchResponse
			if err := json.Unmarshal([]byte(cached), &resp); err == nil {
				return buildSearchResult(resp.Results, true), nil
			}
		}
	}
	body, _ := json.Marshal(map[string]any{"query": query, "count": count, "need_content": false})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.BaseURL, bytes.NewReader(body))
	if err != nil {
		return Result{}, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+w.APIKey)
	client := w.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return Result{}, msvcErrors.New(msvcErrors.EUpstream5xx).WithDetail(fmt.Sprintf("search %d: %s", resp.StatusCode, trim(string(b))))
	}
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Result{}, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	var out searchResponse
	if err := json.Unmarshal(rawBody, &out); err != nil {
		return Result{}, msvcErrors.Wrap(msvcErrors.EParseFailed, err, "")
	}
	if w.Cache != nil {
		ttl := w.TTL
		if ttl <= 0 {
			ttl = 10 * time.Minute
		}
		w.Cache.Set(ctx, key, string(rawBody), ttl)
	}
	return buildSearchResult(out.Results, false), nil
}

func buildSearchResult(items []searchItem, fromCache bool) Result {
	sort.SliceStable(items, func(i, j int) bool { return items[i].RankScore > items[j].RankScore })
	var b strings.Builder
	refs := make([]Ref, 0, len(items))
	for _, it := range items {
		summary := it.Summary
		if summary == "" {
			summary = it.Snippet
		}
		fmt.Fprintf(&b, "- %s\n  URL: %s\n  摘要: %s\n  排序分: %.2f 权威分: %d\n", it.Title, it.URL, utils.Truncate(summary, 600), it.RankScore, it.Authority)
		refs = append(refs, Ref{URL: it.URL})
	}
	return Result{Content: b.String(), Refs: refs, FromCache: fromCache, ResultCount: len(items)}
}

func trim(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
