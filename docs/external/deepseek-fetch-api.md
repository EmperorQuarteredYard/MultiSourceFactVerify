# DeepSeek 网页抓取 API

> 来源：DeepSeek 官方 API 文档摘要。本系统的工具封装与缓存策略见 `docs/design/02` §8 与 `docs/design/07` §3.4。

## 1. 端点

```
POST https://api.deepseek.com/v1/tools/fetch
Content-Type: application/json
Authorization: Bearer <API_KEY>
```

## 2. 请求体

| 参数 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `url` | string | 是 | 网页地址，长度 ≤ 8192；必须是含 `host` 的 HTTP/HTTPS URL，**不能携带用户名或密码** |

## 3. 响应（200 OK）

| 字段 | 类型 | 说明 |
|---|---|---|
| `title` | string | 页面标题；缺失时为空字符串 |
| `content` | string | 抓取后的 Markdown 正文 |

## 4. curl 示例

```bash
curl -L -X POST 'https://api.deepseek.com/v1/tools/fetch' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json' \
  -H 'Authorization: Bearer <API_KEY>' \
  --data-raw '{"url": "string"}'
```

## 5. 对本系统的约束

- 抓取结果按 Markdown 保存与返还，字段映射为 `{title, content → text}`（见 `docs/design/07` §3.4）。
- 抓取成功后必须经过失效判定 Agent 给出有效期，再写入缓存（见 `docs/design/07` §3.5）。
- 入参校验：协议仅 http/https、必须含 host、不得含用户名密码、不得为内网地址。
- 上游错误统一映射为 `fetch_error` 指标，并按 `docs/design/02` §7 的业务码规则处理。
- 错误处理与计费以官方「网页搜索与抓取指南」为准。
