# 外部接口汇总对照

> 汇总 DeepSeek Anthropic、DeepSeek Search/Fetch、OpenCode Go 三者的关键差异。详细说明见同目录各分册。

## 1. 对照表

| 项目 | DeepSeek Anthropic | DeepSeek Search | DeepSeek Fetch | OpenCode Go Chat | OpenCode Go Messages |
|---|---|---|---|---|---|
| 协议格式 | Anthropic Messages | 自定义 JSON | 自定义 JSON | OpenAI Chat Completions | Anthropic Messages |
| Base URL | `api.deepseek.com/anthropic` | `api.deepseek.com/v1/tools/search` | `api.deepseek.com/v1/tools/fetch` | `opencode.ai/zen/go/v1` | `opencode.ai/zen/go/v1` |
| 路径 | `/v1/messages` | — | — | `/v1/chat/completions` | `/v1/messages` |
| 认证头 | `x-api-key` | `Authorization: Bearer` | `Authorization: Bearer` | `Authorization: Bearer` | **`x-api-key`** |
| 核心用途 | 模型推理 | 网页搜索 | 网页抓取 | 模型推理（OpenAI 生态） | 模型推理（Anthropic 生态） |
| 本系统角色 | 备用模型通道 | `search` 工具上游 | `fetch` 工具上游 | 主模型通道 | 主模型通道（Anthropic 族模型） |

## 2. 本系统使用方式

```
                  ┌─ OpenCode Go /chat/completions（Bearer）
模型路由 ─────────┤
                  ├─ OpenCode Go /messages（x-api-key）
                  └─ DeepSeek /anthropic/v1/messages（x-api-key）  ← 兜底

工具层 ── search ──▶ DeepSeek /v1/tools/search（Bearer）
       └── fetch  ──▶ DeepSeek /v1/tools/fetch（Bearer）
```

- 模型通道按「可用性 + 熔断」路由，与工具层解耦；工具始终由服务端提供，不依赖模型内置检索。
- 认证头**按端点**而非按供应商选择，这是接入时的高发错误点（见 opencode-go-api.md §4）。

## 3. 易错点清单

| 易错点 | 后果 | 规避 |
|---|---|---|
| 对 OpenCode `/messages` 用 Bearer | 401 | 适配层按端点分支，单测覆盖 |
| 向 DeepSeek 传未知模型名 | 400 | 模型名映射表集中管理，不透传 |
| 向任一通道发送 `top_k` / `mcp_servers` | 被忽略（不报错，但配置无效） | 不发送 |
| 把 `thinking` 当结果依据 | 结果不可靠 | thinking 仅调试用 |
| 搜索时开启 `need_content` | 与 fetch 重复计费、正文两份不一致 | 恒为 `false` |
| fetch 传入含用户名/密码的 URL | 上游拒绝 | 本地校验 |
| 未带 `x-opencode-session` | prompt 缓存命中率低 | 以 `item_id` 作为 session id |
| 使用 SDK 默认 UA 调 OpenCode | 可能被识别为非目标流量 | 使用自有 UA |
