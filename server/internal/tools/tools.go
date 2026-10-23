// Package tools wraps the DeepSeek web search and fetch APIs behind a stable
// interface, with per-item resource budgets. Authority: manual/design/08.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// SearchResult is the normalized search hit.
type SearchResult struct {
	Title          string  `json:"title"`
	URL            string  `json:"url"`
	Snippet        string  `json:"snippet"`
	Summary        string  `json:"summary"`
	PublishedAt    *string `json:"published_at,omitempty"`
	RankScore      float64 `json:"rank_score"`
	AuthorityScore int     `json:"authority_score"`
	SiteName       string  `json:"site_name,omitempty"`
}

// SearchResponse is one search call's output.
type SearchResponse struct {
	Results   []SearchResult `json:"results"`
	FromCache bool           `json:"from_cache"`
}

// FetchResponse is one fetch call's output.
type FetchResponse struct {
	FinalURL    string `json:"final_url"`
	Title       string `json:"title"`
	Status      int    `json:"status"`
	ContentType string `json:"content_type"`
	Text        string `json:"text"`
	FetchedAt   string `json:"fetched_at"`
	ExpiresAt   string `json:"expires_at,omitempty"`
	FromCache   bool   `json:"from_cache"`
}

// Searcher performs web search.
type Searcher interface {
	Search(ctx context.Context, query string, limit int) (*SearchResponse, error)
}

// Fetcher retrieves a page as Markdown.
type Fetcher interface {
	Fetch(ctx context.Context, rawURL string) (*FetchResponse, error)
}

// DeepSeekTools is the real upstream implementation. It uses DS_WEBSEARCH_KEY,
// which is independent of DEEPSEEK_API_KEY (08 §1.1) and is sent as a Bearer
// token by both tool endpoints (external/README.md §1).
type DeepSeekTools struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func NewDeepSeekTools(baseURL, apiKey string) *DeepSeekTools {
	return &DeepSeekTools{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 15 * time.Second},
	}
}

type dsSearchRequest struct {
	Query       string `json:"query"`
	Count       int    `json:"count"`
	OriQuestion string `json:"ori_question,omitempty"`
	// need_content is always false: bodies come from fetch only (08 §2.2).
	NeedContent bool `json:"need_content"`
}

type dsSearchResult struct {
	RerankScore float64 `json:"rerank_score"`
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	Snippet     string  `json:"snippet"`
	Summary     string  `json:"summary"`
	SiteName    *string `json:"site_name"`
	Date        *string `json:"date"`
	Authority   int     `json:"authority"`
}

func (t *DeepSeekTools) Search(ctx context.Context, query string, limit int) (*SearchResponse, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("query must not be blank")
	}
	if r := []rune(q); len(r) > 128 {
		q = string(r[:128])
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	body, err := json.Marshal(dsSearchRequest{Query: q, Count: limit, OriQuestion: q, NeedContent: false})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+"/v1/tools/search", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.apiKey)

	resp, err := t.http.Do(req)
	if err != nil {
		return nil, &ToolError{Kind: "network", Err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, &ToolError{Kind: "network", Err: err}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &ToolError{Kind: "upstream", Status: resp.StatusCode, Detail: truncate(string(raw), 300)}
	}
	var out struct {
		Results []dsSearchResult `json:"results"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, &ToolError{Kind: "decode", Err: err}
	}
	sr := &SearchResponse{Results: make([]SearchResult, 0, len(out.Results))}
	for _, r := range out.Results {
		site := ""
		if r.SiteName != nil {
			site = *r.SiteName
		}
		sr.Results = append(sr.Results, SearchResult{
			Title:          r.Title,
			URL:            r.URL,
			Snippet:        r.Snippet,
			Summary:        r.Summary,
			PublishedAt:    r.Date,
			RankScore:      r.RerankScore,
			AuthorityScore: r.Authority,
			SiteName:       site,
		})
	}
	sortByRank(sr.Results)
	return sr, nil
}

func (t *DeepSeekTools) Fetch(ctx context.Context, rawURL string) (*FetchResponse, error) {
	if err := ValidateURL(rawURL); err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]string{"url": rawURL})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+"/v1/tools/fetch", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.apiKey)

	resp, err := t.http.Do(req)
	if err != nil {
		return nil, &ToolError{Kind: "network", Err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, &ToolError{Kind: "network", Err: err}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &ToolError{Kind: "upstream", Status: resp.StatusCode, Detail: truncate(string(raw), 300)}
	}
	var out struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, &ToolError{Kind: "decode", Err: err}
	}
	now := time.Now().UTC()
	return &FetchResponse{
		FinalURL:    rawURL,
		Title:       out.Title,
		Status:      http.StatusOK,
		ContentType: "text/markdown",
		Text:        out.Content,
		FetchedAt:   now.Format(time.RFC3339),
		ExpiresAt:   now.AddDate(0, 0, 1).Format(time.RFC3339),
	}, nil
}

// ToolError classifies tool failures. Tool failures are returned to the model as
// text, never raised as exceptions that abort the item (04 §4.2).
type ToolError struct {
	Kind   string // network | upstream | decode | validation
	Status int
	Detail string
	Err    error
}

func (e *ToolError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("tool %s: %v", e.Kind, e.Err)
	}
	return fmt.Sprintf("tool %s (status %d): %s", e.Kind, e.Status, e.Detail)
}

func (e *ToolError) Unwrap() error { return e.Err }

// ValidateURL enforces the SSRF-facing rules in 08 §3.5.
func ValidateURL(raw string) error {
	if len(raw) > 8192 {
		return &ToolError{Kind: "validation", Detail: "url too long"}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return &ToolError{Kind: "validation", Detail: "url unparseable"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return &ToolError{Kind: "validation", Detail: "scheme must be http/https"}
	}
	if u.Hostname() == "" {
		return &ToolError{Kind: "validation", Detail: "url must contain host"}
	}
	if u.User != nil {
		return &ToolError{Kind: "validation", Detail: "url must not carry credentials"}
	}
	if isPrivateHost(u.Hostname()) {
		return &ToolError{Kind: "validation", Detail: "url resolves to a private address"}
	}
	return nil
}

func isPrivateHost(host string) bool {
	h := strings.ToLower(host)
	switch h {
	case "localhost", "::1", "0.0.0.0", "metadata.google.internal", "169.254.169.254":
		return true
	}
	if strings.HasPrefix(h, "127.") || strings.HasPrefix(h, "10.") ||
		strings.HasPrefix(h, "192.168.") || strings.HasPrefix(h, "169.254.") ||
		strings.HasPrefix(h, "fc") || strings.HasPrefix(h, "fd") {
		return true
	}
	// 172.16.0.0/12
	if strings.HasPrefix(h, "172.") {
		var a, b int
		if _, err := fmt.Sscanf(h, "%d.%d.", &a, &b); err == nil && a == 172 && b >= 16 && b <= 31 {
			return true
		}
	}
	return false
}

func sortByRank(rs []SearchResult) {
	// Insertion sort: result sets are small (<=50) and this keeps determinism.
	for i := 1; i < len(rs); i++ {
		for j := i; j > 0 && rs[j].RankScore > rs[j-1].RankScore; j-- {
			rs[j], rs[j-1] = rs[j-1], rs[j]
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// StubTools serves canned results for P5a bring-up and contract tests.
type StubTools struct {
	mu       sync.Mutex
	searches int
}

func NewStubTools() *StubTools { return &StubTools{} }

func (s *StubTools) Search(ctx context.Context, query string, limit int) (*SearchResponse, error) {
	s.mu.Lock()
	s.searches++
	s.mu.Unlock()
	return &SearchResponse{Results: []SearchResult{{
		Title:          "关于我们",
		URL:            "https://example.gov.cn/about",
		Snippet:        "……成立于 2001 年……",
		Summary:        "该公司成立于 2001 年，总部位于深圳南山区。",
		RankScore:      2.4,
		AuthorityScore: 3,
		SiteName:       "示例市政府",
	}}}, nil
}

func (s *StubTools) Fetch(ctx context.Context, rawURL string) (*FetchResponse, error) {
	if err := ValidateURL(rawURL); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	return &FetchResponse{
		FinalURL:    rawURL,
		Title:       "关于我们",
		Status:      200,
		ContentType: "text/markdown",
		Text:        "# 关于我们\n\n本公司成立于 2001 年，总部位于深圳南山区。",
		FetchedAt:   now.Format(time.RFC3339),
		ExpiresAt:   now.AddDate(0, 0, 1).Format(time.RFC3339),
	}, nil
}
