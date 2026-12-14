# 多源事实核验系统

接收一条待查证陈述，调用大模型与检索工具取证，判定真伪并给出可回溯的网页证据、查证说明与改写结果。产品定位为**辅助工具**，不替代人工复核；首发为**邀请制内测**。包含用户端、管理端、Chrome 拓展三个前端，服务端 `MSFV-server` 与知识库 `MSFV-knowledge` 两个后端。

> 本项目为个人学习与求职展示项目；API 域名解析到境内主机，对外提供服务前需完成 ICP 备案（D39）。

> **当前状态（2026-12-12）**：F01–F28 已完成或部分落地（服务端主链路、知识库、三端前端、部署骨架、备份与 CI）；F24 静态站点托管未开始（改由 Vercel 托管，D26），F28 CI 尚未在 GitHub 实跑。进度以 [`docs/feat.md`](docs/feat.md) 为准，功能索引见 [`docs/feature-list.md`](docs/feature-list.md)，接手先看 [`docs/handoff.md`](docs/handoff.md)。

## 1. 架构

整体分为**客户层 / 服务层 / 基础层**：

```
客户层（不建容器）
  拓展端（Chrome MV3）   用户端（React）   管理端（React）   外部 MCP 客户端
        │ WSS + HTTPS              │ JWT              │ JWT              │ API Key
        ▼                          ▼                  ▼                  ▼
服务层：MSFV-server（gin 单进程）
  controller → service → repository / LLM / agentTool
  内置 REST / WS / MCP、核验协程池
        │                          │                  │
        ▼                          ▼                  ▼
基础层：PostgreSQL 17 + pgvector   Redis 7   MSFV-knowledge   OpenCode Go / DeepSeek / DeepSeek Search·Fetch
```

- **服务层是单进程**：REST、WS、MCP 与后台核验调度在同一 Go 进程内，通过有界协程池消费 Redis 队列。
- **客户层不占容器**：用户端与管理端构建为静态产物，部署到 Vercel（D26）；拓展端是 Chrome MV3 插件。
- **服务端不感知导入载体**：批次与标注任务入库接口只接收结构化数据，不关心来自页面 DOM 还是 xlsx；xlsx 的解析与生成全部在客户端完成。
- **天然 MCP Server**：API Key 鉴权与统一 service 层让外部智能体可以直接调用事实核验、批次与任务查询。

## 2. 技术栈

| 层 | 选型 | 说明 |
|---|---|---|
| 服务端 | Go 1.26、gin、`coder/websocket` | 单二进制、单容器；流式 SSE 调用大模型 |
| 数据访问 | GORM | `service` 通过事务控制边界；复杂聚合可在 `repository` 内写原生 SQL |
| 数据库 | PostgreSQL 17 + pgvector | 业务表 + `rag` schema 向量索引；`MSFV-knowledge` 独占 `rag` 读写 |
| 缓存 / 队列 | Redis 7（go-redis v9） | **必需依赖**：限流、幂等、WS 事件重放、任务队列 |
| 前端 | React 19 + TypeScript + Vite | 用户端 / 管理端 / sidepanel；请求层统一 `web/shared/api/client.ts` |
| 拓展 | Chrome MV3 + 原生 JS content script | 作业平台 DOM 适配、证据页探测、xlsx 导入导出 |
| 认证 | JWT（用户端 / 管理端）+ API Key（拓展端 / MCP） | Key 只存哈希，完整明文仅创建时返回一次 |
| 测试 | TDD：契约 JSON + `httptest` 契约测试 + vitest + `node --test` | 契约样本 `server/testdata/contracts/` 是唯一来源 |

**不使用**：对象存储（MinIO 等）、独立 api/worker 二进制、前端容器、Prometheus/Grafana 本地部署。抓取正文存 `pgvector` 的 `rag.web_pages`，模型响应只存截断摘要。

## 3. 核心数据模型

```
annotation_batch（标注批次）
 └── annotation_task（标注任务）
      └── verify_results（核验版本，attempt = 0 为当前）
           ├── adoption_status：adopt / rewrite / undetermined / no_need / ambiguous
           ├── rewritten_claim
           ├── explanation（由各子事实点的 argument 拼装）
           └── evidence_links（link / raw_key_text / authority / feedback）
```

- **一个标注任务多个版本**：重新核查新建 `attempt = 0`，旧版本转历史；任务 id 与版本 id 都不可变。
- **B5 边界**：`argument` 不作为字段下发给用户，但参与拼装 `explanation`；用户看得到论证内容，看不到「哪条链接对应哪段论证」。
- **动态证据**：每条证据带 `raw_key_text`（页面原文短片段）与 `authority`；拓展端做可达性、命中、权威性三级校验。

## 4. 核查链路

```
提交（WS task.submit / REST POST /batches/{batch}/tasks）
  → 入队（row_seq 排序）
    → 协程池取任务：检查批次状态、积分、Key、重试配额
      → 先查余额，再调模型（避免成本已发生）
        → 流式 Agent loop：LLM + search / fetch / RAG（受单条预算约束）
          → 解析 → 结构校验 → 权威性与名单 → 拼装 explanation
            → 同一事务：写结果 + 扣积分 + 状态迁至 confirm_queued
              → 推送 WS 事件 → 异步交给 MSFV-knowledge 入库
```

- **预算**：`search ≤ 3`、`fetch ≤ 12`、单次正文 8000 字符、累计 token ≤ 32768。触顶是收敛手段，不是异常。
- **计费**：按标注任务单价 `full 5 / norm 4 / lite 2` 积分；失败、阻塞、预算耗尽不计费；重试不计费；重新核查按新版本计费。
- **重试**：自动重试 `transient` 3 次（2s/8s/30s）、`model` 1 次；人工重试单条 3 次 + 用户级滚动配额；`confirm_retry` 是回填平台失败，不重跑模型。
- **流式指标**：每次模型调用记录 TTFT、TTAFT、token/s，并归因到 `prompt_version`、`provider`、`model`、`task_id`。

## 5. 安全与信息边界

| 用户可见 | 用户不可见 |
|---|---|
| `batch_id` / `fact_id` / `task_id`、采纳情况、改写后陈述、查证说明、证据链接、`raw_key_text`、是否权威、进度、积分流水 | 系统提示词与区块结构、模型通道、检索 query、工具入参与原始响应、`argument`、thinking、内部错误原因 |

- 提示词只在服务端拼接；任何接口、错误体、WS 事件都不返回提示词、模型原始输出或 thinking。
- 错误码只折叠 `transient` / `model` / `internal` 三类；`E_QUOTA_EXCEEDED` 等用户可处理错误原样返回。
- `authority` 只有 `true` / `false`，是辅助判断，不提供「仅权威来源」过滤。

## 6. 部署形态

目标机：腾讯云 **2 核 2GB / 50GB / 4Mbps**，Docker Compose：

| 服务 | 说明 | 内存上限 |
|---|---|---|
| `server` | `MSFV-server`：REST / WS / MCP / 核验协程池 | 384m（`GOMEMLIMIT=320MiB`） |
| `postgres` | PostgreSQL 17 + pgvector：业务表 + `rag` schema | 768m |
| `knowledge` | `MSFV-knowledge`：证据校验、向量化、RAG 检索 | 256m |
| `redis` | 缓存、幂等、事件重放、队列 | 128m |
| `migrate` | 一次性：`msfv-server migrate`，成功后 `server` 才启动 | — |

- 客户层静态产物由 Vercel 托管（D26），不打进镜像也不挂载只读卷。
- TLS 由宿主机 Caddy/Nginx 反代终止（`443 → 18080`）；`MSFV-server` 不直接监听 443。
- `server/.env` 被 `.gitignore` 排除，不得提交。

## 7. 凭据

三个 key 独立，不得混用或写成别名：

| 变量 | 用途 |
|---|---|
| `OPENCODE_API_KEY` | 主模型通道；Embedding（Qwen3 Embedding 8B）共用该 Key |
| `DEEPSEEK_API_KEY` | 备用模型通道 |
| `DS_WEBSEARCH_KEY` | `search` / `fetch` 工具专用 |

## 8. 文档索引

| 想知道 | 读 |
|---|---|
| 业务术语、数据模型、状态机 | [`docs/design/00-业务术语与关键数据模型.md`](docs/design/00-业务术语与关键数据模型.md) |
| 总体架构与外部接口事实 | [`docs/design/01-概述与总体架构.md`](docs/design/01-概述与总体架构.md) |
| 服务端分层、错误码、Agent loop | [`docs/design/02-服务端设计.md`](docs/design/02-服务端设计.md) |
| 拓展端与作业平台 DOM | [`docs/design/03-拓展端设计.md`](docs/design/03-拓展端设计.md) |
| 用户端 / 管理端 | [`docs/design/04-用户端设计.md`](docs/design/04-用户端设计.md) / [`05-管理端设计.md`](docs/design/05-管理端设计.md) |
| 接口契约 | [`docs/design/06-API接口/`](docs/design/06-API接口/README.md) |
| 提示词、工具、RAG、计费与重试 | [`docs/design/07-关键业务逻辑.md`](docs/design/07-关键业务逻辑.md) |
| 测试与部署 | [`docs/design/08-CI-CD与测试.md`](docs/design/08-CI-CD与测试.md) |
| 设计决策（B1–B10 与拍板记录） | [`docs/design/11-设计决策记录.md`](docs/design/11-设计决策记录.md) |
| 开发进度 / 交接 | [`docs/feat.md`](docs/feat.md) / [`docs/handoff.md`](docs/handoff.md) |
| 上游接口 | [`docs/external/`](docs/external/) |

## 9. 测试与进度

后端按 TDD 开发：先写契约/用例 JSON，再写实现，最后在 `docs/feat.md` 追加一条带时间戳的记录，末尾写清 **代码** 与 **测试** 两行。

- 契约样本 `server/testdata/contracts/` 是唯一来源：测试脚本、Apifox 导入、前端类型与 mock 都从它生成。
- 禁止在测试里内联期望值，禁止从期望响应体反推种子，禁止手改 `generated/` 与 `web/shared/types/`。
- 集成测试自己起临时 PostgreSQL + Redis（`internal/teststack`），`contracttest` 与 `livetest` 各用一套栈。

> 当前无代码，测试与运行命令待仓库重建后补；不要照旧版 README 的 `api`/`worker` 命令执行。
