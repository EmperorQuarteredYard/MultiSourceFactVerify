// Package embed 调用 Embedding 通道（OpenCode Go Qwen3 Embedding 8B）。
// 端点路径与鉴权头在 docs/external 中标注为「待核实」；这里全部由配置注入，不写死。
package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client 是 OpenAI 兼容的 embedding 客户端。
type Client struct {
	BaseURL string
	APIKey  string
	Model   string
	Dim     int
	HTTP    *http.Client
}

// New 构造客户端。
func New(baseURL, apiKey, model string, dim int) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, Model: model, Dim: dim,
		HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Enabled 表示是否配置了 embedding 通道。
func (c *Client) Enabled() bool { return c != nil && c.BaseURL != "" }

// Embed 生成向量；维度不符返回错误（维度变更需迁移 rag schema）。
func (c *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("embed: 未配置 EMBEDDING_BASE_URL")
	}
	body, _ := json.Marshal(map[string]any{"model": c.Model, "input": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("embed: upstream %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil || len(out.Data) == 0 {
		return nil, fmt.Errorf("embed: 响应非法")
	}
	vec := out.Data[0].Embedding
	if c.Dim > 0 && len(vec) != c.Dim {
		return nil, fmt.Errorf("embed: 维度 %d 与 schema 的 %d 不一致", len(vec), c.Dim)
	}
	return vec, nil
}
