# OpenCode Go API

> 来源：OpenCode Go 公开技术资料整理。本系统的模型路由见 04 §4.1。

## 1. 概述

OpenCode Go 是 OpenCode 提供的托管模型访问服务，定位为 OpenCode 生态中的 **provider**，提供对一系列开源/开放编程模型的访问。

## 2. 订阅与密钥

| 计划 | 价格 | 说明 |
|---|---|---|
| Go | $10/月 | 较低成本访问下列模型 |
| Go Plus | $40/月 | 更高的用量限额 |

获取 Key：

1. 登录 OpenCode Console（`opencode.ai/auth`）；
2. 订阅 Go 或 Go Plus；
3. 复制 API Key（Key 体系与 OpenCode 共享，环境变量常用 `OPENCODE_GO_API_KEY` 或 `OPENCODE_API_KEY`）。

### 2.1 用量限额（官方文档，2026-10-22 核实）

限额以**美元额度**定义，**按模型分别计算**：

- 5 小时窗口 = 该模型月度额度的 **20%**
- 每周窗口 = 该模型月度额度的 **50%**
- 每月窗口 = 该模型月度额度的 **100%**

**额度按模型区分，不是一个统一的总池。** 同一订阅下，GLM-5.3 的月度额度是 $15，而 GLM-5.3-Flash 是 $60；Go Plus 档位下这些数字整体放大（如 GLM-5.3 为 $120、GLM-5.3-Flash 为 $180）。

部分模型的月度额度（Go 档）：

| 模型 | 月度额度 |
|---|---|
| GLM-5.3 | $15 |
| GLM-5.3-Flash | $60 |
| Kimi K3 | $15 |
| Kimi K2.7 Code | $60 |
| Qwen3.8 Max | $15 |
| Qwen3.8 Flash | $30 |
| MiniMax M3 | $60 |
| DeepSeek V4.1 Flash | $80 |
| DeepSeek V4 Pro | $15 |
| Claude Haiku 5.5 | $15 |
| Grok 4.7 | $15 |
| GPT 6 Luna | $15 |

> 完整表格与各模型 token 单价见官方 `https://opencode.ai/docs/go/`。本系统只需关心**实际选用模型**的那一行。

**超出限额后**：若 Console 余额中有 credits 且开启了 Extra usage，Go 会在限额用尽后回退到按量计费余额；否则请求被阻断。

## 3. 用量查询端点

```
GET https://opencode.ai/zen/go/v1/usage
Authorization: Bearer <API_KEY>
```

响应：

```json
{ "usage": {
  "rolling": { "status": "ok", "percent": 4,  "resetsAt": "2026-10-22T16:27:38.287Z" },
  "weekly":  { "status": "ok", "percent": 12, "resetsAt": "2026-10-27T00:00:00.000Z" },
  "monthly": { "status": "ok", "percent": 31, "resetsAt": "2026-11-13T06:06:01.287Z" }
} }
```

| 字段 | 含义 |
|---|---|
| `rolling` | 滚动 5 小时窗口 |
| `weekly` | 周窗口 |
| `monthly` | 月窗口 |
| `status` | `ok` 或 `rate-limited` |
| `percent` | 已用百分比（0–100 整数） |
| `resetsAt` | 该窗口重置时刻（ISO 8601） |

**关键事实**：

- **只返回百分比与重置时间**，不返回 `used` / `limit` / `remaining` 的金额明细。
- 美元金额需由 `percent × 该模型月度额度` 反推，是**换算值而非官方返回值**。
- 该调用**不消耗订阅额度**（纯账户状态读取）。
- 认证用普通 Bearer API Key，不需要 workspace ID 或 console cookie。
- 同级路径 `/usage/limits`、`/usage/tokens`、`/subscription`、`/plan` 均返回 404；`/v1/usage` 是全部用量查询面。
- 响应结构属较新特性（社区记录为 2026-08-11 前后上线），可能随版本变化。

> 早期资料（含本文件 2026-10 之前的版本）曾出现「5h $12 / 周 $30 / 月 $60」的固定三档说法。官方文档现为「按模型区分的月度额度 × 20% / 50% / 100%」。以官方文档与 `/v1/usage` 实测为准；固定数值不再引用。

## 3. 端点

根地址：

```
https://opencode.ai/zen/go/v1
```

| 端点 | 协议 | 适用 |
|---|---|---|
| `POST /v1/chat/completions` | OpenAI Chat Completions 兼容 | 大多数 OpenAI 协议族模型 |
| `POST /v1/messages` | Anthropic Messages 兼容 | Anthropic 协议族模型（如 MiniMax M2.7 等） |

模型发现：`GET /v1/models`。

## 4. 认证（按端点区分，最易出错）

| 端点 | 正确认证头 | 错误用法 |
|---|---|---|
| `POST /v1/chat/completions` | `Authorization: Bearer <API_KEY>` | — |
| `POST /v1/messages` | `x-api-key: <API_KEY>` | 使用 `Authorization: Bearer` 会返回 **401** |

> 社区总结与 PR 均确认：`/zen/go/v1/messages` 必须用 `x-api-key`，且不应携带 Bearer Authorization header。

## 5. 调用示例

### 5.1 Chat Completions（OpenAI 兼容）

```bash
curl https://opencode.ai/zen/go/v1/chat/completions \
  -H "Authorization: Bearer $OPENCODE_GO_API_KEY" \
  -H "Content-Type: application/json" \
  -H "User-Agent: my-coding-agent/1.0" \
  -d '{
    "model": "deepseek-v4-flash",
    "messages": [{"role": "user", "content": "You are a helpful assistant."}]
  }'
```

请求体遵循标准 OpenAI Chat Completions 格式，支持 `stream`、`temperature`、`max_tokens`、`tools` 等。

### 5.2 Anthropic 兼容端点

```bash
curl https://opencode.ai/zen/go/v1/messages \
  -H "x-api-key: $OPENCODE_GO_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "minimax-m2.7",
    "max_tokens": 1024,
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

## 6. 可用模型（截至文档抓取时）

- **Grok**：Grok 4.7、Grok 4.6
- **GLM**：GLM-5.3-Flash、GLM-5.3、GLM-5.2
- **GPT**：GPT 6 Luna、GPT 5.6 Luna
- **Claude**：Claude Haiku 5.5
- **Kimi**：Kimi K3、Kimi K2.7 Code、Kimi K2.6
- **LongCat**：LongCat-2.0、LongCat 2.5 Preview Free
- **MiMo**：MiMo-V2.6-Flash、MiMo-V2.6-Pro、MiMo-V2.5、MiMo-V2.5-Pro
- **MiniMax**：MiniMax M3、MiniMax M2.7
- **Qwen**：Qwen3.8 Max、Qwen3.8 Flash、Qwen3.7 Plus、Qwen3 Embedding 8B（2026-12-10 用户确认，端点与维度待核实）
- **DeepSeek**：DeepSeek V4.1 Flash、DeepSeek V4 Pro、DeepSeek V4 Flash、DeepSeek V4 Flash Vision Exp
- **其他**：Step 5 Preview Free、Hy4 preview、Hy3、Space Bunny

> 列表可能随测试与新增模型变化；以 `GET /v1/models` 为准。

## 7. 客户端最佳实践

OpenCode Go 明确要求客户端：

1. 发送典型的编程 agent 流量；
2. 使用**自己的 User-Agent**（如 `my-coding-agent/1.0`），而非通用 SDK 或 HTTP 库默认名；
3. 在每个对话中发送稳定的 **session ID**，放在 `x-opencode-session` header，便于优化路由与 prompt 缓存。

此外，截至 2026-10 的公开资料称 OpenCode Go **不提供 embedding 端点**。**2026-12-10 用户确认** `/zen/go/v1` 下有 **Qwen3 Embedding 8B**；端点路径、鉴权头与输出维度仍待用 `GET /v1/models` 与一次真实调用核实，核实后更新本节。

## 8. 对本系统的约束

- 认证头按端点选择，不按供应商选择；`/messages` 使用 `x-api-key` 是硬性要求（见 04 §4.1）。
- 以 `item_id` 作为 `x-opencode-session`，最大化 prompt 缓存命中。
- 使用自有 User-Agent，便于供应商侧识别流量类型。
- 模型列表变更时，由配置中心更新可用模型，不硬编码。
