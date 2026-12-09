# 交接说明

> 接手先读本文件，再按「读什么」进入设计文档。进度事实以 `docs/feat.md` 为准。

## 1. 当前状态（2026-12-10）

- **代码库已清空**：`server/`、`web/`、`extension/`、`compose/`、`tools/` 均不存在；最近提交 `fd4d0e5 refactor(*):清理了大部分文件`。
- 当前仓库只有设计文档、`README.md`、`CLAUDE.md`。所有功能均为「未实现」。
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

1. 按 `docs/design/00–08` 重建 `server/` 骨架：`cmd/server`、`controller`、`service`、`repository`、`LLM`、`agentTool`、`domain`、`msvcErrors`、`dto`、`jwt`、`utils`。
2. 建 `server/testdata/contracts/` 契约样本（唯一来源），再写 `internal/testcase` / `contracttest`。
3. 按 `docs/design/06-API接口/` 实现 REST / WS / MCP，先做账号、批次、任务入库、核验主链路。
4. 重建 `web/` 与 `extension/`；请求层统一 `web/shared/api/client.ts`。
5. 按 `docs/design/07` §5 接入 `MSFV-knowledge`（`rag` schema 由它独占，`MSFV-server` 只走内部 HTTP）。
6. 每完成一项，在 `docs/feat.md` 追加带时间戳的条目，并写清 **代码** / **测试** 两行。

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
