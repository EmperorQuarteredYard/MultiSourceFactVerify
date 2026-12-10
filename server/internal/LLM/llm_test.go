package LLM

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIStreamParsesDeltasAndTools(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("路径错误: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer key" {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\",\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"function\":{\"name\":\"web_search\",\"arguments\":\"{\\\"query\\\":\"}}]}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"x\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n")
		fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":3}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	c := &OpenAIClient{BaseURL: srv.URL, APIKey: "key", Model: "m"}
	resp, err := c.Stream(context.Background(), Request{System: "s", Messages: []Message{{Role: "user", Content: "hi"}}}, 0)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if resp.Content != "你好" || len(resp.ToolCalls) != 1 {
		t.Fatalf("内容/工具调用解析错误: %+v", resp)
	}
	if resp.ToolCalls[0].Name != "web_search" || string(resp.ToolCalls[0].Arguments) != `{"query":"x"}` {
		t.Fatalf("工具参数拼装错误: %s", resp.ToolCalls[0].Arguments)
	}
	if resp.Metrics.TTFTMs == nil || resp.Metrics.Tokens.Out != 3 {
		t.Fatalf("指标错误: %+v", resp.Metrics)
	}
}

func TestAnthropicStreamParsesTextAndToolUse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-api-key"); got != "key" {
			t.Errorf("x-api-key = %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("Anthropic 端点不应带 Authorization: %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7}}}\n\n")
		fmt.Fprint(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"结论\"}}\n\n")
		fmt.Fprint(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"tool_use\",\"id\":\"tu_1\",\"name\":\"web_fetch\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"url\\\":\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"\\\"https://a\\\"}\"}}\n\n")
		fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":5}}\n\n")
	}))
	defer srv.Close()
	c := &AnthropicClient{BaseURL: srv.URL, APIKey: "key", Model: "m"}
	resp, err := c.Stream(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, 1)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if resp.Content != "结论" || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "web_fetch" {
		t.Fatalf("解析错误: %+v", resp)
	}
	if string(resp.ToolCalls[0].Arguments) != `{"url":"https://a"}` {
		t.Fatalf("参数拼装错误: %s", resp.ToolCalls[0].Arguments)
	}
	if resp.Metrics.TTAFTMs == nil || resp.Metrics.TTFTMs != nil {
		t.Fatalf("turn>=1 应记 TTAFT: %+v", resp.Metrics)
	}
}
