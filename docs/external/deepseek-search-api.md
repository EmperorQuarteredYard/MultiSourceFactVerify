# DeepSeek 网页搜索 API

> 来源：DeepSeek 官方 API 文档摘要。本系统的工具封装见 `docs/design/02` §8 与 `docs/design/07` §3。

## 1. 端点

```
POST https://api.deepseek.com/v1/tools/search
Content-Type: application/json
Authorization: Bearer <API_KEY>
```

## 2. 请求体

| 参数 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `query` | string | 是 | 搜索词，1–128 个 Unicode 字符，不能全为空白；支持 `site:`、`-site:`、引号等语法 |
| `count` | integer | 否 | 返回条数，`1–50`，默认 `10` |
| `ori_question` | string / null | 否 | 触发搜索的用户原始问题，1–128 字符，有助于理解搜索意图 |
| `localization` | string | 否 | 用于优先返回本地化结果的 IP 地址，默认空字符串 |
| `need_content` | boolean | 否 | 是否在 `content` 中返回网页正文。默认 `false`；为 `false` 时 `content` 恒为空字符串 |

## 3. 响应（200 OK）

`results` 数组，每条包含：

| 字段 | 类型 | 说明 |
|---|---|---|
| `rerank_score` | float | 排序分数 0–3，综合考虑相关性、权威性、时效性；**≥ 1.5 为优质结果** |
| `title` | string | 标题 |
| `url` | string | 链接 |
| `snippet` | string | 短摘要，约 100–200 字符，适合前端展示 |
| `summary` | string | 长摘要，约 600–800 字符，适合给模型阅读 |
| `content` | string | 网页正文；`need_content=false` 或正文缺失时为空字符串 |
| `site_name` | string / null | 站点名称 |
| `site_icon` | string / null | 站点图标 URL |
| `date` | date-time / null | 发布时间，UTC RFC 3339 |
| `authority` | integer | 网页权威性 0–4，`-1` 表示未知；**≥ 3 为极权威结果** |

## 4. curl 示例

```bash
curl -L -X POST 'https://api.deepseek.com/v1/tools/search' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json' \
  -H 'Authorization: Bearer <API_KEY>' \
  --data-raw '{
    "query": "string",
    "count": 10,
    "ori_question": "string",
    "localization": "string",
    "need_content": false
  }'
```

## 5. 对本系统的约束

- `need_content` 恒为 `false`：正文统一由 fetch 接口获取并缓存，避免重复计费与两份正文不一致（见 `docs/design/07` §3.3）。
- 字段映射与使用约定见 `docs/design/07` §3.3：`rerank_score → rank_score`、`authority → authority_score`。
- 搜索与抓取接口的错误处理与计费以官方「网页搜索与抓取指南」为准。
