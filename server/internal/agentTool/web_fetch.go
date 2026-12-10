package agentTool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"msfv/internal/domain/budget"
	"msfv/internal/msvcErrors"
	"msfv/internal/utils"
)

// WebFetch 抓取指定 URL 正文；缓存优先（07 §3.4）。
type WebFetch struct {
	BaseURL      string
	APIKey       string
	KnowledgeURL string
	HTTP         *http.Client
	Cache        Cache
}

// NewWebFetch 构造工具。
func NewWebFetch(baseURL, apiKey, knowledgeURL string, cache Cache) *WebFetch {
	return &WebFetch{BaseURL: baseURL, APIKey: apiKey, KnowledgeURL: knowledgeURL, Cache: cache,
		HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (w *WebFetch) Name() string { return "web_fetch" }

func (w *WebFetch) Description() string {
	return "抓取指定 URL 的网页正文（Markdown），正文会按上限截断后返回。"
}

func (w *WebFetch) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"url":{"type":"string","description":"http/https URL，不得含用户名密码"}},"required":["url"]}`)
}

func (w *WebFetch) BudgetClass() budget.Class { return budget.ClassFetch }

type fetchCacheEntry struct {
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	PageID    *int64    `json:"page_id,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (w *WebFetch) Call(ctx context.Context, raw json.RawMessage) (Result, error) {
	var in struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{}, msvcErrors.New(msvcErrors.EValidation).WithMessage("url 参数非法")
	}
	norm, err := utils.ValidateFetchURL(in.URL)
	if err != nil {
		return Result{}, msvcErrors.New(msvcErrors.EValidation).WithMessage(err.Error())
	}
	key := "fetch:" + utils.URLHash(norm)
	now := time.Now().UTC()
	if w.Cache != nil {
		if cached, ok := w.Cache.Get(ctx, key); ok {
			var entry fetchCacheEntry
			if err := json.Unmarshal([]byte(cached), &entry); err == nil && entry.ExpiresAt.After(now) {
				return Result{Content: joinTitleText(entry.Title, entry.Text), Refs: []Ref{{URL: norm, PageID: entry.PageID}},
					FromCache: true, RAGLevel: "l1", ResultCount: 1}, nil
			}
		}
	}
	if w.KnowledgeURL != "" {
		if res, ok := w.fromKnowledge(ctx, norm); ok {
			return res, nil
		}
	}
	res, ok, err := w.fromUpstream(ctx, norm)
	if err != nil {
		return Result{}, err
	}
	if ok {
		return res, nil
	}
	return Result{Content: "抓取失败：该页面没有可读正文", RAGLevel: "miss"}, nil
}

func (w *WebFetch) fromKnowledge(ctx context.Context, norm string) (Result, bool) {
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	u := strings.TrimRight(w.KnowledgeURL, "/") + "/internal/rag/page?url_norm=" + url.QueryEscape(norm)
	req, err := http.NewRequestWithContext(c, http.MethodGet, u, nil)
	if err != nil {
		return Result{}, false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Result{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{}, false
	}
	var entry fetchCacheEntry
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&entry); err != nil || entry.Text == "" {
		return Result{}, false
	}
	return Result{Content: joinTitleText(entry.Title, entry.Text), Refs: []Ref{{URL: norm, PageID: entry.PageID}},
		FromCache: true, RAGLevel: "l2", ResultCount: 1}, true
}

func (w *WebFetch) fromUpstream(ctx context.Context, norm string) (Result, bool, error) {
	body, _ := json.Marshal(map[string]string{"url": norm})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.BaseURL, bytes.NewReader(body))
	if err != nil {
		return Result{}, false, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+w.APIKey)
	client := w.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, false, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return Result{}, false, msvcErrors.New(msvcErrors.EUpstream5xx).
			WithDetail(fmt.Sprintf("fetch %d: %s", resp.StatusCode, trim(string(b))))
	}
	var out struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return Result{}, false, msvcErrors.Wrap(msvcErrors.EParseFailed, err, "")
	}
	if strings.TrimSpace(out.Content) == "" {
		return Result{}, false, nil
	}
	// TTL 规则：默认下限为抓取日次日（07 §3.5；完整失效判定 Agent 尚未实现）。
	expires := time.Now().UTC().AddDate(0, 0, 1)
	if w.Cache != nil {
		raw, _ := json.Marshal(fetchCacheEntry{Title: out.Title, Text: out.Content, ExpiresAt: expires})
		w.Cache.Set(ctx, "fetch:"+utils.URLHash(norm), string(raw), time.Until(expires))
	}
	return Result{Content: joinTitleText(out.Title, out.Content), Refs: []Ref{{URL: norm}},
		RAGLevel: "miss", ResultCount: 1}, true, nil
}

func joinTitleText(title, text string) string {
	if title == "" {
		return text
	}
	return title + "\n\n" + text
}
