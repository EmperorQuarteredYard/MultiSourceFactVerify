# DeepSeek Anthropic 兼容 API

> 来源：DeepSeek 官方 API 文档摘要。本文只描述该接口本身，业务用法见 `docs/design/01` §5.1 与 `docs/design/02` §9.4。

## 1. 概述

DeepSeek API 提供 Anthropic Messages 格式兼容层，`base_url` 为 `https://api.deepseek.com/anthropic`，可接入 Anthropic 生态（Claude Code、Claude Desktop developer 模式等）。

## 2. 快速接入

```bash
pip install anthropic
export ANTHROPIC_BASE_URL=https://api.deepseek.com/anthropic
export ANTHROPIC_API_KEY=${YOUR_API_KEY}
```

```python
import anthropic

client = anthropic.Anthropic()
message = client.messages.create(
    model="deepseek-flash",
    max_tokens=1000,
    system="You are a helpful assistant.",
    messages=[{"role": "user", "content": [{"type": "text", "text": "Hi, how are you?"}]}],
)
print(message.content)
```

## 3. 模型名映射

| 传入模型名 | 实际映射到 | 计费 |
|---|---|---|
| `claude-opus*` | `deepseek-v4-pro` | 按 V4 Pro 价格 |
| `claude-haiku*` / `claude-sonnet*` | `deepseek-flash` | 按对应模型价格 |
| 不以 `claude` 开头的未知模型名 | **400 错误** | — |

映射使 Claude Desktop developer 模式只需改 `base_url` 与 `api_key` 即可接入 DeepSeek。

## 4. 兼容性

### 4.1 HTTP Header

| Header | 支持情况 |
|---|---|
| `anthropic-beta` | `/messages` 忽略；`source.type = file` 的图片必须携带 `files-api-2025-04-14`；Files API 端点必须携带 |
| `anthropic-version` | 忽略 |
| `x-api-key` | 完全支持 |

### 4.2 核心字段

| 字段 | 支持情况 |
|---|---|
| `model` | 使用 DeepSeek 模型 |
| `max_tokens` | 完全支持 |
| `system` | 完全支持 |
| `temperature` | 支持，范围 `[0.0, 2.0]` |
| `stream` | 完全支持 |
| `stop_sequences` | 完全支持 |
| `thinking` | 支持（`budget_tokens` 被忽略） |
| `top_p` | 因模型而异：`deepseek-flash` 思考模式生效（下限 0.95），非思考模式恒为 1.0；`deepseek-v4-pro` 思考模式忽略传入值，非思考模式生效 |
| `top_k` | 忽略 |
| `container` / `mcp_servers` / `service_tier` | 忽略 |
| `metadata` | 支持 `user_id`，其他字段忽略 |
| `output_config` | 仅支持 `effort` |

### 4.3 Tool 相关

- `tools` 中的 `name`、`input_schema`、`description` 完全支持；`cache_control` 忽略。
- `tool_choice` 支持 `none` 与 `auto`。

## 5. 对本系统的约束

- 认证头固定使用 `x-api-key`。
- 不得透传未知模型名（会被 400 拒绝），模型名由配置映射表集中管理。
- 不发送 `top_k`、`container`、`mcp_servers`、`service_tier`。
- `thinking` 可用于调试，但**不得作为结果依据**（见 `docs/design/07` §2.9）。
