package agentTool

import (
	"context"
	"encoding/json"

	"msfv/internal/domain/budget"
)

// stubTool 是「上游未确认」的占位工具（07 §3.2）。
type stubTool struct{ name, desc string }

func (s *stubTool) Name() string              { return s.name }
func (s *stubTool) Description() string       { return s.desc + "（上游未确认，暂不可用）" }
func (s *stubTool) BudgetClass() budget.Class { return budget.ClassOther }

func (s *stubTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{},"additionalProperties":true}`)
}

func (s *stubTool) Call(context.Context, json.RawMessage) (Result, error) {
	return Result{Content: s.desc + " 的上游尚未确认，暂不可用；请使用其它工具取证。", RAGLevel: "miss"}, nil
}

// NewGetStockData 返回股票行情占位工具。
func NewGetStockData() Tool {
	return &stubTool{name: "get_stock_data", desc: "查询股票行情与财报"}
}

// NewGetWeather 返回天气占位工具。
func NewGetWeather() Tool { return &stubTool{name: "get_weather", desc: "查询天气"} }
