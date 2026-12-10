// Command msfv-smoke 对已部署的 MSFV-server 做最小链路冒烟：
// healthz → 登录（可选邀请码注册）→ 建 Key → 建批次/入库/查询/导出 → WS hello/ping → MCP initialize/tools/list。
// 只读 + 建一条 `smoke_*` 批次，可重复执行；失败以非零退出码结束。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type client struct {
	base string
	http *http.Client
}

type envelope struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func main() {
	base := flag.String("base", "http://127.0.0.1:18080", "服务地址（含协议与端口）")
	email := flag.String("email", "smoke@example.com", "登录邮箱")
	password := flag.String("password", "Passw0rd!", "登录密码（至少 8 位，含字母与数字）")
	invite := flag.String("invite", "", "公开注册关闭时用于注册的邀请码")
	keep := flag.Bool("keep", false, "保留 smoke 批次（默认保留，便于排查；传 false 也不删除）")
	flag.Parse()
	_ = keep

	c := &client{base: strings.TrimRight(*base, "/"), http: &http.Client{Timeout: 20 * time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := c.check(ctx, "/healthz", nil); err != nil {
		fail("healthz", err)
	}
	pass("healthz")

	token, err := c.login(ctx, *email, *password)
	if err != nil && *invite != "" {
		if rerr := c.register(ctx, *email, *password, *invite); rerr != nil {
			fail("注册（邀请码）", rerr)
		}
		token, err = c.login(ctx, *email, *password)
	}
	if err != nil {
		fail("登录", err)
	}
	pass("登录")

	var me struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := c.call(ctx, "GET", "/api/v1/me", token, "", nil, &me); err != nil {
		fail("/me", err)
	}
	pass("GET /me（" + me.UserID + "）")

	var keyData struct {
		Key string `json:"key"`
	}
	if err := c.call(ctx, "POST", "/api/v1/keys", token, "", map[string]any{"note": "smoke"}, &keyData); err != nil {
		fail("创建 API Key", err)
	}
	if keyData.Key == "" {
		fail("创建 API Key", fmt.Errorf("响应里没有完整 key"))
	}
	pass("创建 API Key")

	batchID := fmt.Sprintf("smoke_%d", time.Now().Unix())
	if err := c.call(ctx, "POST", "/api/v1/batches", token, "", map[string]any{
		"batch_id": batchID, "batch_name": batchID, "rigor": "norm",
	}, nil); err != nil {
		fail("创建批次", err)
	}
	if err := c.call(ctx, "POST", "/api/v1/batches/"+batchID+"/tasks", token, "", map[string]any{
		"tasks": []map[string]any{
			{"row_seq": 1, "fact_id": "N0001", "task_text": "smoke 冒烟陈述一"},
			{"row_seq": 2, "fact_id": "N0002", "task_text": "smoke 冒烟陈述二"},
		},
	}, nil); err != nil {
		fail("批量入库", err)
	}
	var taskPage struct {
		Items []struct {
			FactID string `json:"fact_id"`
			Status string `json:"status"`
		} `json:"items"`
	}
	if err := c.call(ctx, "GET", "/api/v1/batches/"+batchID+"/tasks?limit=10", token, "", nil, &taskPage); err != nil {
		fail("任务列表", err)
	}
	if len(taskPage.Items) < 2 {
		fail("任务列表", fmt.Errorf("期望至少 2 条，得到 %d", len(taskPage.Items)))
	}
	pass("批次 / 入库 / 任务列表")

	var export struct {
		SeqOK bool  `json:"seq_ok"`
		Total int64 `json:"total"`
	}
	if err := c.call(ctx, "GET", "/api/v1/batches/"+batchID+"/export-data", token, "", nil, &export); err != nil {
		fail("导出数据", err)
	}
	if !export.SeqOK || export.Total < 2 {
		fail("导出数据", fmt.Errorf("seq_ok=%v total=%d", export.SeqOK, export.Total))
	}
	pass("导出数据（seq_ok=true）")

	if err := c.wsHello(ctx, keyData.Key); err != nil {
		fail("WebSocket hello/ping", err)
	}
	pass("WebSocket hello/ping")

	if err := c.mcp(ctx, keyData.Key); err != nil {
		fail("MCP initialize/tools.list", err)
	}
	pass("MCP initialize/tools.list")

	fmt.Println("SMOKE PASS")
}

func pass(name string) { fmt.Printf("PASS  %s\n", name) }

func fail(name string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL  %s: %v\n", name, err)
	os.Exit(1)
}

func (c *client) check(ctx context.Context, path string, headers map[string]string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *client) raw(ctx context.Context, method, path, token, key string, body any) (int, envelope, []byte, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, envelope{}, nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return 0, envelope{}, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("X-Api-Key", key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, envelope{}, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, envelope{}, nil, err
	}
	var env envelope
	_ = json.Unmarshal(raw, &env)
	return resp.StatusCode, env, raw, nil
}

func (c *client) call(ctx context.Context, method, path, token, key string, body, out any) error {
	status, env, raw, err := c.raw(ctx, method, path, token, key, body)
	if err != nil {
		return err
	}
	if status >= 400 || (env.Code != "" && env.Code != "OK") {
		return fmt.Errorf("HTTP %d %s：%s", status, env.Code, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("解析 %s：%w", path, err)
		}
	}
	return nil
}

func (c *client) login(ctx context.Context, email, password string) (string, error) {
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := c.call(ctx, "POST", "/api/v1/auth/login", "", "", map[string]any{"email": email, "password": password}, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("登录响应缺少 access_token")
	}
	return out.AccessToken, nil
}

func (c *client) register(ctx context.Context, email, password, invite string) error {
	return c.call(ctx, "POST", "/api/v1/auth/register", "", "", map[string]any{
		"email": email, "password": password, "invite_code": invite,
	}, nil)
}

func (c *client) wsHello(ctx context.Context, apiKey string) error {
	u, err := url.Parse(c.base)
	if err != nil {
		return err
	}
	scheme := "ws"
	if u.Scheme == "https" {
		scheme = "wss"
	}
	wsURL := scheme + "://" + u.Host + "/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close(websocket.StatusNormalClosure, "smoke done")

	hello, _ := json.Marshal(map[string]any{"v": 1, "type": "hello", "payload": map[string]any{
		"app_key": apiKey, "client_version": "smoke", "last_event_id": 0,
	}})
	if err := conn.Write(ctx, websocket.MessageText, hello); err != nil {
		return err
	}
	readCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	_, msg, err := conn.Read(readCtx)
	if err != nil {
		return fmt.Errorf("等待 hello_ack：%w", err)
	}
	var ack struct {
		Type    string `json:"type"`
		Payload struct {
			UserID string `json:"user_id"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(msg, &ack); err != nil {
		return err
	}
	if ack.Type != "hello_ack" {
		return fmt.Errorf("期望 hello_ack，得到 %q（%s）", ack.Type, string(msg))
	}
	ping, _ := json.Marshal(map[string]any{"v": 1, "type": "ping", "payload": map[string]any{"ts": time.Now().UTC().Format(time.RFC3339)}})
	if err := conn.Write(ctx, websocket.MessageText, ping); err != nil {
		return err
	}
	_, pong, err := conn.Read(readCtx)
	if err != nil {
		return fmt.Errorf("等待 pong：%w", err)
	}
	if !strings.Contains(string(pong), `"pong"`) {
		return fmt.Errorf("期望 pong，得到 %s", string(pong))
	}
	return nil
}

func (c *client) mcp(ctx context.Context, apiKey string) error {
	var initRes struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := c.callMCP(ctx, apiKey, "initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "msfv-smoke", "version": "1.0"},
	}, &initRes); err != nil {
		return err
	}
	var tools struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := c.callMCP(ctx, apiKey, "tools/list", map[string]any{}, &tools); err != nil {
		return err
	}
	names := make([]string, 0, len(tools.Tools))
	for _, t := range tools.Tools {
		names = append(names, t.Name)
	}
	joined := strings.Join(names, ",")
	if !strings.Contains(joined, "verify_fact") {
		return fmt.Errorf("tools/list 中缺少 verify_fact（%s）", joined)
	}
	return nil
}

func (c *client) callMCP(ctx context.Context, apiKey, method string, params, out any) error {
	body := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
	status, _, raw, err := c.raw(ctx, "POST", "/mcp/v1", "", apiKey, body)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("HTTP %d：%s", status, strings.TrimSpace(string(raw)))
	}
	var rpc struct {
		Error  *struct{ Message string } `json:"error"`
		Result json.RawMessage           `json:"result"`
	}
	if err := json.Unmarshal(raw, &rpc); err != nil {
		return err
	}
	if rpc.Error != nil {
		return fmt.Errorf("JSON-RPC error：%s", rpc.Error.Message)
	}
	if out != nil && len(rpc.Result) > 0 {
		return json.Unmarshal(rpc.Result, out)
	}
	return nil
}
