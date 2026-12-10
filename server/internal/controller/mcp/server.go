// Package mcp 是 MCP Server 协议适配（02 §2.4）：JSON-RPC 2.0 over HTTP。
// 只做协议解析与白名单投影，业务全部走 service。
package mcp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/middleware"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// Server 实现 MCP 端点。
type Server struct {
	Svc *service.Service
}

// NewServer 构造 MCP Server。
func NewServer(svc *service.Service) *Server { return &Server{Svc: svc} }

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func rpcResult(id json.RawMessage, result any) gin.H {
	return gin.H{"jsonrpc": "2.0", "id": id, "result": result}
}

func rpcFail(id json.RawMessage, code int, msg string) gin.H {
	return gin.H{"jsonrpc": "2.0", "id": id, "error": rpcError{Code: code, Message: msg}}
}

// Handle POST /mcp/v1。
func (s *Server) Handle(c *gin.Context) {
	cred := middleware.FromContext(c)
	actor, err := s.Svc.Verify(c.Request.Context(), service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey}, false)
	if err != nil || actor.APIKeyID == nil {
		c.JSON(http.StatusOK, rpcFail(nil, -32001, "invalid api key"))
		return
	}
	var req rpcRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, rpcFail(nil, -32700, "parse error"))
		return
	}
	switch req.Method {
	case "initialize":
		c.JSON(http.StatusOK, rpcResult(req.ID, gin.H{
			"protocolVersion": "2025-06-18",
			"capabilities":    gin.H{"tools": gin.H{}},
			"serverInfo":      gin.H{"name": "msfv-server", "version": "1.0"},
		}))
	case "tools/list":
		c.JSON(http.StatusOK, rpcResult(req.ID, gin.H{"tools": toolList()}))
	case "tools/call":
		s.callTool(c, actor, req)
	case "notifications/initialized", "ping":
		c.JSON(http.StatusOK, rpcResult(req.ID, gin.H{}))
	default:
		c.JSON(http.StatusOK, rpcFail(req.ID, -32601, "method not found"))
	}
}

func (s *Server) callTool(c *gin.Context, actor service.Actor, req rpcRequest) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		c.JSON(http.StatusOK, rpcFail(req.ID, -32602, "invalid params"))
		return
	}
	out, err := s.dispatch(c, actor, params.Name, params.Arguments)
	if err != nil {
		pub := msvcErrors.Translate(err)
		body, _ := json.Marshal(map[string]any{"code": string(pub.Code), "message": pub.Message})
		c.JSON(http.StatusOK, rpcResult(req.ID, gin.H{
			"content": []gin.H{{"type": "text", "text": string(body)}},
			"isError": true,
		}))
		return
	}
	raw, _ := json.Marshal(out)
	c.JSON(http.StatusOK, rpcResult(req.ID, gin.H{
		"content": []gin.H{{"type": "text", "text": string(raw)}},
		"isError": false,
	}))
}

func toolList() []gin.H {
	return []gin.H{
		{"name": "verify_fact", "description": "提交一条或多条待查证陈述并等待核验结果",
			"inputSchema": json.RawMessage(`{"type":"object","properties":{"tasks":{"type":"array","items":{"type":"object","properties":{"fact_id":{"type":"string"},"task_text":{"type":"string"}},"required":["fact_id","task_text"]}},"batch_id":{"type":"string"},"batch_name":{"type":"string"},"rigor":{"type":"string","enum":["full","norm","lite"]}},"required":["tasks"]}`)},
		{"name": "create_batch", "description": "创建批次并可批量入库标注任务",
			"inputSchema": json.RawMessage(`{"type":"object","properties":{"batch_id":{"type":"string"},"batch_name":{"type":"string"},"rigor":{"type":"string"},"tasks":{"type":"array"}}}`)},
		{"name": "get_batch", "description": "查询批次进度",
			"inputSchema": json.RawMessage(`{"type":"object","properties":{"batch_id":{"type":"string"},"batch_name":{"type":"string"}}}`)},
		{"name": "get_task", "description": "按 task_id 或 (batch_id, fact_id) 查询标注任务",
			"inputSchema": json.RawMessage(`{"type":"object","properties":{"task_id":{"type":"string"},"batch_id":{"type":"string"},"fact_id":{"type":"string"}}}`)},
		{"name": "retry_task", "description": "对失败或待确认任务发起重试（不计费，受额度约束）",
			"inputSchema": json.RawMessage(`{"type":"object","properties":{"task_id":{"type":"string"}},"required":["task_id"]}`)},
	}
}

func refOf(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

var _ = slog.Debug
