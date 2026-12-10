# 交接说明

> 接手先读本文件，再按「读什么」进入设计文档。进度事实以 `docs/feat.md` 为准。

## 1. 当前状态（2026-12-10）

- `server/` 已按 F01–F15 重建：配置 / 错误码 / 迁移 / 契约测试基建 / 账号与 Key / 积分 / 批次与任务 / 重试 / 反馈 / 导出 / 核验引擎与协程池 / WS / MCP 均已有可运行实现，`go test ./... -count=1` 全绿（含 `contracttest`、`enginetest`、`wstest` 真起临时 PG + Redis）。
- 进度与逐项「代码 / 测试」记录见 `docs/feat.md`；功能索引与状态见 `docs/feature-list.md`。
- **尚未实现**：管理端 API（F17）、`MSFV-knowledge` 服务（F18）、用户端 / 管理端前端（F19/F20）、拓展端（F21）、`compose/` 与 Dockerfile（F22）；核验引擎的抓取失效判定 Agent、行情 / 天气上游仍为占位。
- 目标态：客户层（拓展端 / 用户端 / 管理端，不建容器）→ 服务层 `MSFV-server`（gin 单进程）→ 基础层（大模型、搜索、`MSFV-knowledge`、PostgreSQL 17 + pgvector、Redis）。
- 拍板结果：`discuss/solution.md`（`discuss/` 被 `.gitignore` 排除）；设计决策摘要见 `docs/design/11-设计决策记录.md`。

## 2. 先读什么

| 任务 | 先读 |
|---|---|
| 数据模型 / 迁移 | `docs/design/00-业务术语与关键数据模型.md` |
| 接口 / 测试 | `docs/design/06-API接口/` → `docs/design/08-CI-CD与测试.md` §3 |
| 服务端分层 / 错误码 | `docs/design/02-服务端设计.md` → `docs/design/07-关键业务逻辑.md` |
| 计费 / 重试 | `docs/design/07-关键业务逻辑.md` §7–§8 |
| 三端 | `docs/design/03` / `04` / `05` |
| 上游接口 | `docs/external/` |
| 作业平台 DOM | `docs/design/03-拓展端设计.md` §4 |
| 决策背景 | `docs/design/11-设计决策记录.md` |

## 3. 下一步（按依赖顺序）

1. F17 管理端 API：`/admin/v1/*`（metrics、通道额度、工具与成本、model-calls、用户、批次任务全量视图、邀请码、提示词版本、域名规则、缓存、预算配置、审计与 `detail` 下发）。
2. F18 `MSFV-knowledge`：容器、`rag` schema 读写、embedding（Qwen3 Embedding 8B，端点与维度待核实）、检索与入库校验、内部 HTTP 接口（`web_fetch` L2/L3 与 `RAG_search` 已预留调用）。
3. F19/F20 用户端与管理端前端（React 19 + Vite，统一 `web/shared/api/client.ts`，契约生成 TS 类型）。
4. F21 拓展端（Chrome MV3，侧边栏核心 loop 与作业平台 DOM 适配）。
5. F22 `compose/docker-compose.yml` + Dockerfile + `migrate` 一次性服务 + 静态产物托管。
6. 每完成一项，在 `docs/feat.md` 追加带时间戳的条目，并写清 **代码** / **测试** 两行；同步 `docs/feature-list.md` 状态。

## 4. 当前阻塞 / 未确认

| 事项 | 现状 | 处理 |
|---|---|---|
| Qwen3 Embedding 8B（OpenCode Go） | 用户确认 `/zen/go/v1` 下有该模型；但 `docs/external/opencode-go-api.md` §7 仍写「不提供 embedding 端点」，端点路径与向量维度未核实 | 接入前用 `GET /v1/models` + 一次真实 embedding 调用核实；确认后更新 `docs/external/` 与 `vector(1024)` |
| 支付通道 | 未接入，`POST /credits/recharge` 返回 `E_PAYMENT_UNAVAILABLE` | 选定渠道后补 `docs/external/` |
| `get_stock_data` / `get_weather` 上游 | 未确认 | 选定上游后再定 `Tool` 实现 |
| 真实链路评估 | 未实现，依赖真实 key 与人工标注样本 | 不属于 CI 门禁，按批次手动跑 |

## 5. 环境提醒

- 开发机 Windows 11 + Git Bash；Docker Desktop 常被关闭。
- 目标部署 2 核 2GB / 50GB / 4Mbps；Redis 必需，无对象存储。
- `server/.env` 被 `.gitignore` 排除，不得提交。
- 三个 key 独立：`OPENCODE_API_KEY`（主模型 + Embedding）、`DEEPSEEK_API_KEY`（备用模型）、`DS_WEBSEARCH_KEY`（search / fetch）。
