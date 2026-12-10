package agentTool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"msfv/internal/domain/budget"
)

// RAGSearch 检索历史证据库（MSFV-knowledge）；返回参考材料，不冒充本次抓取。
type RAGSearch struct {
	KnowledgeURL string
	HTTP         *http.Client
}

// NewRAGSearch 构造工具。
func NewRAGSearch(knowledgeURL string) *RAGSearch {
	return &RAGSearch{KnowledgeURL: knowledgeURL, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

func (r *RAGSearch) Name() string { return "RAG_search" }

func (r *RAGSearch) Description() string {
	return "检索历史证据库中的相关页面作为参考材料；它们不是本次抓取结果，需自行核对。"
}

func (r *RAGSearch) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"待检索的陈述或事实点"},"limit":{"type":"integer","minimum":1,"maximum":10,"default":5}},"required":["text"]}`)
}

func (r *RAGSearch) BudgetClass() budget.Class { return budget.ClassOther }

// Call 调 MSFV-knowledge；不可达时返回空参考，不让核验失败。
func (r *RAGSearch) Call(ctx context.Context, raw json.RawMessage) (Result, error) {
	var in struct {
		Text  string `json:"text"`
		Limit int    `json:"limit"`
	}
	if err := json.Unmarshal(raw, &in); err != nil || strings.TrimSpace(in.Text) == "" {
		return Result{Content: "检索文本为空", RAGLevel: "miss"}, nil
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	body, _ := json.Marshal(map[string]any{"text": in.Text, "limit": limit})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(r.KnowledgeURL, "/")+"/internal/rag/search", bytes.NewReader(body))
	if err != nil {
		return Result{Content: "历史证据库不可用", RAGLevel: "miss"}, nil
	}
	req.Header.Set("Content-Type", "application/json")
	client := r.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{Content: "历史证据库不可用", RAGLevel: "miss"}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{Content: "历史证据库不可用", RAGLevel: "miss"}, nil
	}
	var out struct {
		Items []struct {
			URL       string  `json:"url"`
			Title     string  `json:"title"`
			Content   string  `json:"content"`
			RankScore float64 `json:"rank_score"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil || len(out.Items) == 0 {
		return Result{Content: "历史证据库无相关材料", RAGLevel: "miss"}, nil
	}
	var b strings.Builder
	b.WriteString("以下是历史证据库中的参考材料（不是本次抓取结果）：\n")
	refs := make([]Ref, 0, len(out.Items))
	for _, it := range out.Items {
		fmt.Fprintf(&b, "- %s\n  来源: %s\n  内容: %s\n", it.Title, it.URL, it.Content)
		refs = append(refs, Ref{URL: it.URL})
	}
	return Result{Content: b.String(), Refs: refs, RAGLevel: "l3", ResultCount: len(out.Items)}, nil
}
