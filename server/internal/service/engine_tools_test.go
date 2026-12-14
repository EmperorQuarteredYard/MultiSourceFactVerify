package service

import (
	"testing"

	"msfv/internal/agentTool"
	"msfv/internal/config"
)

func TestNewToolRegistrySkipsUnconfirmedUpstreams(t *testing.T) {
	cfg := &config.Config{SearchBaseURL: "http://search", KnowledgeURL: "http://knowledge"}
	r := newToolRegistry(cfg, agentTool.NewRedisCache(nil))

	for _, name := range []string{"web_search", "web_fetch", "RAG_search"} {
		if _, ok := r.Tools[name]; !ok {
			t.Fatalf("缺少已确认工具 %q", name)
		}
	}
	for _, name := range []string{"get_stock_data", "get_weather"} {
		if _, ok := r.Tools[name]; ok {
			t.Fatalf("上游未确认的工具不应注册：%q（D32）", name)
		}
	}
}
