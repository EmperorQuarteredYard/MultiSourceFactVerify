# 开发进度记录

**最后更新**：2026-11-06 23:50
**当前阶段**：P0–P6 主体代码已落地；数据库已迁 PostgreSQL 17 + pgvector；P2 生成器与自动化测试跑通；P5b/P5c 已用真实 key 跑通 1 条真实陈述；P7 扩展端 xlsx 导出已实现并通过真实服务端端到端验证；P8 验收场景 6 条与样本集加载器已跑通。**三个静态前端（用户站 / 管理端 / sidepanel）已接真实后端**（Alpha H 节），可在演示与真实模式间切换。

**2026-11 状态转折**：Q1–Q35 全部拍板，设计侧新增 13 文档（历史证据库与 RAG）与 ADR-040/041/042，
数据库决定迁 **PostgreSQL 17 + pgvector**，`attempt` 语义改为「0 = 当前版本」。
已决未落地的动作项见 `discuss/discussion.md` §2（A1–A19；A11 已落地）。

剩余：page 模式真实站点联调、Apifox 导入实测、真实样本批量回放、RAG（P1…）。
2026-11-07 起，`docs/feat.md` §3 里「确定是缺口、只差动手」的项已按影响逐条修完（41/42/44/36/37/A10/43 的 `xlsx_uploads` 部分/A13），每项单独一次 commit。

记录规则见 `CLAUDE.md`「进度记录」一节：每完成一项就追加一条带时间戳的记录，**每条都要带 `**代码**`（实现位置）与 `**测试**`（测试位置）两行**，历史条目不改，只追加。

---

## 1. 当前状态总览

状态取值：**已实现**（代码存在且已跑通验证）/ **部分**（代码存在但未跑通或有已知缺陷）/ **未实现**。

| 模块 | 状态 | 验证方式 | 代码位置 | 测试位置 |
|---|---|---|---|---|
| 工程骨架、配置、容器 | 已实现 | `go build ./...` 通过；MySQL/Redis 容器已起 | `cmd/{api,worker,contractgen}/main.go`、`internal/config/config.go`、`compose/docker-compose.yml`、`server/.env.example` | —（由 build/vet 与后续集成测试覆盖） |
| 数据层迁移 | 已实现 | 2026-11-06 起为 PostgreSQL 17 + pgvector（ADR-040）；`api migrate` 对 `msfv_contract` 执行成功，24 张表（0001 的 23 张 + 0004 的 `tool_call_logs`；0002/0003 是加列）。MySQL 版迁入 `migrations/mysql-archive/` | `migrations/0001_init.sql`、`migrations/0004_tool_call_logs.sql`、`internal/store/store.go`（迁移执行、`rebind`、`SplitStatements`） | `internal/store/store_test.go`（`TestRebind` / `TestSplitStatements`）；由 `contracttest` 的 `Reset`/seed 间接覆盖 |
| 账号（注册/登录/刷新） | 已实现 | 公开注册、邀请码注册、刷新轮换均已写；注册/登录实测通过 | `internal/auth/auth.go`、`internal/transport/httpapi/auth_handlers.go`、`internal/store/{users,invites}.go` | `internal/auth/token_test.go`；`internal/contracttest/rest_test.go`（`rest.auth.*`） |
| API Key | 已实现 | 创建返回完整 key 一次；列表只回前缀 | `internal/auth/auth.go`（`NewAPIKey` / `AuthenticateAPIKey`）、`internal/transport/httpapi/auth_handlers.go` | `internal/contracttest/rest_test.go`（`rest.keys.*`） |
| 任务（page/xlsx 建任务、列表、详情、统计） | 已实现 | `POST /tasks` 幂等实测 `created` 两次 true/false | `internal/transport/httpapi/task_handlers.go`、`internal/store/tasks.go` | `internal/contracttest/rest_test.go`（`rest.tasks.*`） |
| 条目（详情、编辑、删除、重试、重新核查） | 部分 | `items.*` 契约全绿；2026-11-06 起版本语义为「`attempt = 0` 为当前版本」，删除走历史回退（`version_test.go` 4 条）。**真实模型产出的条目未跑通**（真实链路只验证过 1 条，见 08:33 与缺口 12） | `internal/transport/httpapi/task_handlers.go`、`internal/service/service.go`（`RetryItem` / `RecheckItem` / `UserView`） | `internal/contracttest/rest_test.go`（`rest.items.*`） |
| 核查编排（stub 模型链路） | 已实现 | `contracttest/orchestrator_test.go` 端到端：ready/blocked/failed、扣费、预算触顶、B5 边界 | `internal/orchestrator/orchestrator.go`、`internal/domain/item/item.go`（`BuildExplanation`） | `internal/contracttest/orchestrator_test.go`（6 条） |
| 模型通道（OpenCode / DeepSeek 适配） | 已实现 | 真实 key 双通道各跑通一次（08:33）；OpenCode 需 `x-opencode-session`（缺失 400，08:38 起按独立错误码处理） | `internal/model/{model,openai,anthropic,stub}.go` | `internal/model/openai_test.go`（3 条；Anthropic 通道无单测，仅真实联调） |
| search / fetch 工具层 | 已实现 | 真实 key 实测 search 3 条、fetch `example.com` 1315 字符 | `internal/tools/tools.go` | —（真实 key 手工联调；无自动化测试，见缺口 12） |
| 预算硬上限 3/12/8000/32768 | 已实现 | `budget/*` 契约全绿；真实条目 search 2 / fetch 1 / 13194 token | `internal/domain/budget/budget.go` | `internal/domain/budget/contracts_test.go`（`TestBudgetContracts`、`TestDefaultLimitsMatchContract`） |
| 计费与双层重试 | 已实现 | `rest.items.retry.*` 契约全绿；价格表统一到 `domain/pricing`；`billing.*` 4 个样本自 2026-11-13 起由 `testcase.LoadDir` 加载并驱动真实编排（余额、`consume_records`、`model_call_logs`、ledger 类型与增量、任务状态全部断言） | `internal/domain/pricing/pricing.go`、`internal/store/billing.go`、`internal/service/service.go`（`RetryItemWithQuota`） | `internal/contracttest/billing_test.go`（4 条）；`internal/domain/pricing/pricing_test.go`；`internal/contracttest/rest_test.go`（`rest.items.retry.*`） |
| 自动重试（延迟队列） | 已实现 | `worker` 退避 2s/8s/30s、0.5s/2s；`TestAutoRetryLoopReachesFailed` 实测重试 3 次后转 failed | `internal/queue/queue.go`、`internal/worker/worker.go`、`internal/orchestrator/orchestrator.go`（`maxAutoRetry`） | `internal/worker/worker_test.go`；`internal/contracttest/{orchestrator,queue}_test.go` |
| 导出数据 `export-data` | 已实现 | `rest.tasks.export_data` 契约全绿（3 行、`seq_ok`、无 `argument`） | `internal/transport/httpapi/task_handlers.go`（`handleExportData` / `exportRow`）、`internal/store/tasks.go`（`ExportRows`） | `internal/contracttest/rest_test.go`（`rest.tasks.export_data`） |
| xlsx 上传 `upload/xlsx` | 已实现 | panic 已修复（2026-10-23 07:30）；`upload.xlsx.*` 契约全绿 | `internal/transport/httpapi/credits_handlers.go`（`handleUploadXlsx`）、`internal/service/service.go`（`UploadXlsx`） | `internal/contracttest/rest_test.go`（`rest.upload.xlsx.*` 3 条） |
| WebSocket 网关 | 已实现 | `ws.*` 契约全绿（hello / claim.submit / 重连补发 / 截断） | `internal/transport/ws/gateway.go`、`internal/events/{bus,local}.go` | `internal/contracttest/ws_test.go`（`TestWSContracts`） |
| 契约样本 | 已实现 | 48 个 JSON（rest 23、errors 6、parse 6、ws 7、billing 4、budget 2）；12 §4 清单全覆盖 | `server/testdata/contracts/**`、`internal/contracts/contracts.go`（加载） | 样本本身即测试输入 |
| 契约生成器 `cmd/contractgen` | 已实现 | `go run ./cmd/contractgen` 产出 `apifox-test-cases.json` + `requests.http`；`gen` 包有单测含防手改校验（12:30 重跑确认产物可复现） | `cmd/contractgen/main.go`、`internal/contracts/gen/gen.go` | `internal/contracts/gen/gen_test.go`（5 条） |
| 契约自动化测试 | 已实现 | `contracttest` 集成：REST+errors 24 通过 / 5 跳过，WS 7 通过（12:25 复核） | `internal/contracttest/{env_test,helpers_test,rest_test,ws_test}.go`、`internal/contracts/match/match.go` | `internal/contracttest/rest_test.go`、`ws_test.go`；`internal/contracts/match/match_test.go`（8 条） |
| P8 验收场景 | 已实现 | 6 条：page 模式落库与统计、xlsx 100 行→97、信息边界、`E_QUOTA_EXCEEDED` 不折叠、预算触顶不计费、并发幂等 | 被测实现见上各行 | `internal/contracttest/acceptance_test.go`（6 条） |
| 样本集加载器（`docs/Examples/example.xlsx`） | 已实现 | `internal/samples`：Excel 直读 + 100 行结构校验；12 条测试通过（2026-11-06 修复目录搬迁后失效的 `Path()`） | `internal/samples/samples.go` | `internal/samples/samples_test.go`（12 条） |
| 真实核查评估（样本集回放） | **未实现** | 无对应测试，`MSFV_SAMPLE_LIVE` 不存在 | —（未开始） | —（未开始） |
| 额度过期监控（B9 `/v1/usage`） | 已实现 | 解析器 + 分级 + 快照落库 + Redis 缓存；**真实 key 已验证端点结构**（08:33） | `internal/quota/{quota,monitor}.go`、`internal/store/quota.go` | `internal/quota/quota_test.go`（8 条） |
| 扩展端 xlsx 导出 | 已实现 | `extension/src/export.js` + 20 条 Node 测试（含 5000 行 / 3 页 / 3 文件）；已对真实服务端跑通 10 行 3 页拉取并生成 4 个文件（12:15，14:10 补 5000 行用例） | `extension/src/export.js` | `extension/test/export.test.js`（20 条，`cd extension && npm test`） |
| Alpha·用户站（静态） | 已实现 | 登录 / 注册 / Key / 积分 / 任务与条目 / 上传 / 设置 / 手册全部页面可点；单测 + 渲染冒烟共 52 条全绿 | `web/user/{index.html,app.js}`、`web/shared/{mock,ui}/` | `web/test/*.test.js`（`npm test`） |
| Alpha·管理端（静态） | 已实现 | 登录 + 403 页、仪表盘、条目（含 argument/provider/detail）、用户、审计、提示词只读、缺口页 | `web/admin/{index.html,app.js}` | `web/test/pages.test.js` |
| Alpha·sidepanel（静态） | 已实现 | manifest / background / 工作台 / 样例页 / 配置 / 日志；WS 模拟与三级校验可跑通 | `extension/{manifest.json,background.js,sidepanel.html}`、`extension/sidepanel/app.js`、`extension/src/*`、`extension/demo/platform.html` | `web/test/{adapter,pages}.test.js` |
| Alpha·mock 层 | 已实现 | 契约派生 + 一致性检查；25 条用户路由 + 15 条管理端/缺口路由 + WS 事件 | `tools/build-web-assets.js`、`web/shared/mock/*.js` | `web/test/mock.test.js`（37 条） |
| 工具调用记录与成本归因 | 已实现 | `tool_call_logs` 每次调用一行；`item_cost_logs` 拆工具/模型成本；管理端两个只读接口 | `migrations/0004_tool_call_logs.sql`、`internal/store/toolcalls.go`、`internal/orchestrator/orchestrator.go` | `internal/contracttest/toolcost_test.go`（8 条）；契约 `rest/admin.tool_{usage,calls}.json` |
| Alpha·服务端缺口 | 已实现 | 2026-11-06：D-1…D-13 全部落地；F-1…F-3 已修（A7/A8/A9） | `internal/store/admin.go`、`internal/transport/httpapi/{admin_console,preferences}.go` | `internal/contracttest/{account,admin_console}_test.go` |

> 契约集成测试需要专用库与 Redis 非 0 号库，见 `server/.env.example` 末尾的 `MSFV_CONTRACT_DSN` / `MSFV_CONTRACT_REDIS_URL`；未设置时自动跳过。

---

## 2. 进度记录

> **记录格式**：每条记录除时间戳外，末尾附 `**代码**` 与 `**测试**` 两行，写清实现与测试所在的文件（必要时带函数名）。路径相对 `server/`，扩展端写 `extension/`。测试一行如果只有「无」，要写明为什么没有（如「由 `contracttest` 覆盖」）。

### 2026-10-23 01:00–01:22 · 服务端主体实现

一次连续开发产出，按模块：

- **骨架**：`go.mod`（要求 go 1.26）、`cmd/api`、`cmd/worker`、`internal/` 分层（config / store / service / transport / orchestrator / domain）
- **容器**：`compose/docker-compose.yml`，MySQL 8（`utf8mb4_0900_ai_ci`、UTC）+ Redis 7，端口 13306 / 16379；MinIO 为可选段
- **数据层**：`migrations/0001_init.sql`（332 行，23 张表 + 索引），`store/` 下 58 个 DAO 方法
- **领域层**：`apperr`（B2 折叠表）、`enum`、`item`（B5 的 `BuildExplanation` 按 `head + verification_note.head + argument + verification_note.tail + tail` 拼装）、`parse`、`budget`（B10 常量）、`prompt`（默认分块）
- **模型适配**：OpenAI 协议（`/chat/completions`，Bearer）与 Anthropic 协议（`/messages`，`x-api-key`），按端点选头；含 stub 客户端
- **工具层**：DeepSeek `search` / `fetch`（`need_content=false`、正文按 8000 字符截断）、URL 校验与内网地址拦截、stub 工具
- **HTTP**：27 条路由，含鉴权中间件、幂等中间件（Redis 缓存响应）、错误折叠输出
- **WebSocket**：hello / claim.submit / item.created|updated / task.state / 重连补发（Redis 事件流，保留 1000 条、TTL 24h）
- **worker**：Redis 队列消费、崩溃恢复（`RequeueProcessing`）、并发池
- **契约样本**：`testdata/contracts/` 43 个 JSON（rest 19、errors 6、parse 6、ws 6、billing 4、budget 2）

**代码**：`cmd/api/main.go`、`cmd/worker/main.go`、`internal/config/config.go`、`internal/store/{store,tasks,users,billing,invites,url,quota}.go`、`internal/domain/{apperr,enum,item,parse,budget,prompt,pricing}/`、`internal/service/service.go`、`internal/orchestrator/orchestrator.go`、`internal/transport/httpapi/{routes,server,auth_handlers,authmw,task_handlers,credits_handlers,idempotency}.go`、`internal/transport/ws/gateway.go`、`internal/model/{model,openai,anthropic,stub}.go`、`internal/tools/tools.go`、`internal/events/{bus,local}.go`、`internal/queue/queuse.go`、`internal/worker/worker.go`、`internal/idgen/idgen.go`、`migrations/0001_init.sql`
**测试**：本条目只落实现，测试在后续条目补齐；当前覆盖见下面各条目

### 2026-10-23 01:25 · 构建与静态检查通过

`GOTOOLCHAIN=auto go build ./...`、`go vet ./...` 均通过（本机 Go 为 1.25.7，`go.mod` 要求 1.26，需由工具链自动下载；未设 `GOSUMDB` 时拉取工具链会失败）。

**代码**：—（无改动）
**测试**：`go build ./...`、`go vet ./...`（命令行验证，无测试文件）

### 2026-10-23 01:33 · 数据层与进程启动验证

- `go run ./cmd/api migrate` 执行成功，重复执行幂等；`schema_migrations` 记录 `0001_init.sql`
- 启动 `cmd/api`：`/healthz` 返回 200；`/readyz` 返回 `{"database":true,"ready":true}`（DB + Redis 均通）
- `GET /api/v1/auth/signup-policy` 返回 `{"public_signup_enabled":false,"require_invite_code":true}`

**代码**：`cmd/api/main.go`（migrate 子命令、`/healthz` `/readyz` 在 `internal/transport/httpapi/routes.go`）、`migrations/0001_init.sql`、`internal/store/store.go`（迁移执行）
**测试**：—（手工 curl 验证，未写成自动化测试）

### 2026-10-23 01:37 · 账号与任务链路实测

以 `PUBLIC_SIGNUP_ENABLED=true` 起服务实测：

- 公开注册 → 201，`authority = "basic"`、`registered_via = "public"`、`rigors = ["full","norm"]`（B7：basic 无 lite）
- 关闭公开注册时无邀请码注册 → `E_INVITE_INVALID`，符合预期
- 登录 → 200，返回 access + refresh
- `POST /keys` → 201，返回完整 key（仅此一次）；`GET /keys` → 只回 `key_prefix`
- `POST /tasks` 连续两次 → 第一次 `created: true`，第二次 `created: false` 且返回同一 `task_id`（幂等生效）
- `GET /tasks/{id}/export-data` → 200，含 `total` / `seq_ok` / `rows` / `next_cursor`
- `GET /tasks/{id}/stats` → 200，含 `submitted_today` / `completed_today` / `total_items`

**代码**：`internal/transport/httpapi/auth_handlers.go`（`handleRegister` / `handleLogin` / `handleKeysCreate` / `handleKeysList`）、`internal/transport/httpapi/task_handlers.go`（`handleCreateTask` / `handleExportData` / `handleTaskStats`）、`internal/auth/auth.go`
**测试**：后续由契约测试覆盖 —— `internal/contracttest/rest_test.go`（`TestRESTContracts`，样本 `rest.auth.*` / `rest.keys.*` / `rest.tasks.*`）

### 2026-10-23 01:40 · 发现缺陷：xlsx 上传 500

`POST /api/v1/upload/xlsx` 按 `rest.upload.xlsx.partial` 契约构造请求，返回 500。

- 服务端日志：`panic: runtime error: invalid memory address or nil pointer dereference`，path `/api/v1/upload/xlsx`
- 定位：`cmd/api/main.go` 中 `service.New(db, bus, nil, logger)` 的 Queue 传 nil，`submitOne` 内 `s.Queue.Push` 解引用空接口
- 影响范围：凡是经 service 入队的新建条目都会崩，包括 xlsx 上传与 WS `claim.submit`
- 状态：**未修复**（本次只做文档与记录）

**代码**：缺陷位于 `cmd/api/main.go` + `internal/service/service.go`（`submitOne`）
**测试**：—（发现时为手工复现；修复后的回归测试见 07:30 条目）

### 2026-10-23 01:45 · 文档口径切换：Cherry Studio → Apifox

`CLAUDE.md`、`docs/handoff.md`、`docs/MVP-PLAN.md`、`docs/design/10`、`docs/design/12`、`docs/design/README.md` 同步改为 Apifox。依据：

- Apifox 原生格式导入包含「接口、数据模型、环境、测试用例、测试套件」
- OpenAPI / Postman 导入**只带接口**，不带测试用例
- 因此 `contractgen` 必须产出 Apifox 原生格式；`generated/` 下产物改名为 `apifox-test-cases.json`

**代码**：—（纯文档）
**测试**：—（无）

### 2026-10-23 07:30 · 修复缺陷 1：nil Queue 导致上传/WS 提交 panic

- `cmd/api/main.go` 改为 `service.New(db, bus, queue.New(rdb), logger)`，API 进程与 worker 共用同一 Redis 队列键
- `service.New` 的形参由 `*queue.Queue` 收窄为 `Publisher` 接口；传 nil 时注入 `noopPublisher`（记录 warning、不 panic），杜绝同类空接口解引用
- 验证：`TestNewWithoutQueueDoesNotPanic`；`rest.upload.xlsx.*`、`ws.claim.submit.*` 契约由 500/panic 转为全绿

**代码**：`cmd/api/main.go`（注入 `queue.New(rdb)`）、`internal/service/service.go`（`Publisher` 接口、`noopPublisher`、`New`）
**测试**：`internal/service/service_test.go` → `TestNewWithoutQueueDoesNotPanic`；`internal/contracttest/rest_test.go`（`rest.upload.xlsx.*`）、`internal/contracttest/ws_test.go`（`ws.claim.submit.*`）

### 2026-10-23 07:35 · 修复缺陷：refresh token 无法解析（小 user_id）

- `auth.newRefreshToken` 用 `%x` 拼 user id，id=1 时得到奇数长度 hex，`parseRefreshToken` 因 `len(id)!=8` 判为非法 → **所有用户刷新都会 401**
- 改为 `%016x` 定长 16 位，解析端接受 1–8 字节
- 验证：`internal/auth/token_test.go`（1、7、42、1<<20、1<<62-1 往返 + 畸形串拒绝）；`rest.auth.refresh` 契约由 401 转为 200

**代码**：`internal/auth/auth.go`（`newRefreshToken`、`parseRefreshToken`）
**测试**：`internal/auth/token_test.go` → `TestRefreshTokenRoundTrip`、`TestRefreshTokenRejectsMalformed`；`internal/contracttest/rest_test.go`（`rest.auth.refresh`）

### 2026-10-23 07:40 · 修复缺陷：每次核查都会 E_CONFLICT

- 编排器把条目置为 `verifying` 时 `UpdateItemState` 已把 `version + 1`，但内存副本未同步，随后 `ChargeAndReady` 用旧 version 做乐观校验，**所有条目必然冲突**
- 置 `verifying` 后同步 `it.Version++`
- 验证：`TestVerificationChainReady`（此前稳定报 `E_CONFLICT`）

**代码**：`internal/orchestrator/orchestrator.go`（`ProcessItem` 置 `verifying` 后同步版本）、`internal/store/billing.go`（`ChargeAndReady` 的乐观校验）
**测试**：`internal/contracttest/orchestrator_test.go` → `TestVerificationChainReady`

### 2026-10-23 07:42 · 修复：E_TIMEOUT 被归为 E_NETWORK

- `classifyModelErr` 只认 `E_RATE_LIMIT` / `E_UPSTREAM_5XX`，超时落到 default 变成 `E_NETWORK`
- 补 `E_TIMEOUT → apperr.Timeout`，`last_error_code` / `error_events` 才能按 04 §5.1 表归因
- 验证：`TestAutoRetryLoopReachesFailed` 断言 `last_error_code == E_TIMEOUT`

**代码**：`internal/orchestrator/orchestrator.go`（`classifyModelErr`，约 562 行）
**测试**：`internal/contracttest/orchestrator_test.go` → `TestAutoRetryLoopReachesFailed`

### 2026-10-23 07:45 · 自动重试真正可运行（延迟队列）

- `queue` 新增 ZSET 延迟集：`PushDelayed` / `PromoteDue`（Lua 原子搬运，避免崩溃丢单或重复）
- `worker` 每秒扫描到期项；`scheduleRetry` 在条目落入 `retry_wait` 后按 class 排程：transient 2s/8s/30s（±20% 抖动）、model 0.5s/2s，上限 3 次 / 1 次
- `Orchestrator.ProcessItem` 接受 `retry_wait` 条目（此前只处理 `queued`，被提升回来也不会执行）
- 验证：`TestAutoRetryLoopReachesFailed` 实测初始 1 次 + 自动重试 3 次后转 `failed`，`retry_count = 3`；`queue` 的催办与处理中恢复各有集成测试

**代码**：`internal/queue/queue.go`（`PushDelayed`、`PromoteDue`）、`internal/worker/worker.go`（`scheduleRetry`、`jitter`、扫描循环）、`internal/orchestrator/orchestrator.go`（`ProcessItem` 接受 `retry_wait`、`maxAutoRetry`）
**测试**：`internal/contracttest/orchestrator_test.go` → `TestAutoRetryLoopReachesFailed`；`internal/contracttest/queue_test.go` → `TestDelayedRetryPromotion`、`TestRequeueProcessingRecoversInFlight`；`internal/worker/worker_test.go` → `TestRetryBackoff`、`TestRetryBackoffClampsBelowOne`、`TestJitterStaysWithinTwentyPercent`

### 2026-10-23 07:50 · 计费单价统一到 `domain/pricing`

- 新增 `internal/domain/pricing`（默认 5/4/2，来自 09 §2.1），未知档位按 full 计费，绝不按 0 计费
- `store.ChargeAndReady` 增加 `price` 参数（仍保留兜底表，price<=0 时回退），`orchestrator`、`credits/balance`、`Config.UnitPrice` 全部走同一张表
- 验证：`pricing` 单测（默认值、覆盖、未知档位、空表）；`credits.balance.*` 契约全绿
  - **勘误（14:20）**：本条原写「`billing.*` 契约全绿」，但 `billing/` 分组的 4 个样本从未被任何测试加载（`RestContracts` 只读 `rest` 与 `errors`）。实际覆盖计费行为的是 `orchestrator_test.go` 里手写的场景，不是契约。见缺口 23

**代码**：`internal/domain/pricing/pricing.go`、`internal/store/billing.go`（`ChargeAndReady` 的 `price` 参数）、`internal/config/config.go`（`UnitPrice` / `Prices`）、`internal/transport/httpapi/credits_handlers.go`
**测试**：`internal/domain/pricing/pricing_test.go` → `TestDefaultPrices`、`TestConfiguredPricesOverride`、`TestUnknownRigorBillsFull`、`TestZeroTierFallsBack`；`internal/contracttest/rest_test.go`（`rest.credits.balance.*`）。计费场景在 `internal/contracttest/orchestrator_test.go`（非契约样本驱动）

### 2026-10-23 07:52 · `low_level = critical` 落地

- 原实现只返回 `warn`/`none`，`rest.credits.balance.critical` 无法通过
- 规则：`balance < 当前档位单价` → `critical`（优先于 warn），并新增该契约样本
- 验证：`rest.credits.balance.critical`、`rest.credits.balance.warn` 均通过

**代码**：`internal/transport/httpapi/credits_handlers.go`（`lowLevel`，约 40 行）
**测试**：`internal/contracttest/rest_test.go`（`rest.credits.balance.critical`、`rest.credits.balance.warn`）

### 2026-10-23 07:55 · B3 口径：`authority = null` 记 `default` 而非猜测

- `item.Evidence` 增加 `AuthorityBasis`；解析器对 `authority = null` 落库 `false` + `basis = default`，与 `parse.invalid.authority_null` 契约的 `authority_basis == "default"` 对齐，并把该 basis 写入 `evidence_links`
- 修正 `Illusion.MissingRawKeyText`：原实现「任一证据有锚点即返回 false」，多证据场景会漏报；改为逐条判定
- 验证：`parse.*` 契约 6 条全绿

**代码**：`internal/domain/item/item.go`（`Evidence.AuthorityBasis`、`MissingRawKeyText`）、`internal/domain/parse/parse.go`
**测试**：`internal/domain/parse/contracts_test.go` → `TestParseContracts`（`parse.*` 6 条）

### 2026-10-23 07:58 · 契约生成器 `cmd/contractgen` + 自动化测试框架

- `internal/contracts/gen`：契约 → `generated/apifox-test-cases.json`（含 `_meta` 说明原生格式未核实）与 `generated/requests.http`；占位符 `<x>` 转 `{{x}}`
- `gen` 单测：覆盖每个带 request 的样本、产物幂等、无 method/path 时报错、**产物被手改时失败**
- `internal/contracttest`：起真实 HTTP/WS 服务 + 专用 MySQL/Redis，逐样本 seed → 发请求 → 用 `contracts/match` 比对 → 校验信息边界（`argument`/`provider`/`prompt_version`/`detail` 任意层级不得出现）
- 当前结果：REST+errors 27 通过、1 跳过（`detail.admin_present` 标记 pending）、4 跳过（`folding.*` 依赖故障注入口）；WS 6 通过
- 安全护栏：库名必须含 `contract`/`test`，Redis 必须是非 0 号库，每样本前 TRUNCATE + FLUSHDB

> 注：上表的通过数已过期（当时样本少、统计口径也不对），现行基线见 §4 与 12:30 条目。

**代码**：`cmd/contractgen/main.go`、`internal/contracts/contracts.go`（加载）、`internal/contracts/gen/gen.go`、`internal/contracts/match/match.go`、`internal/contracttest/{env_test,helpers_test,rest_test,ws_test}.go`
**测试**：`internal/contracts/gen/gen_test.go` → `TestGenerateCoversEveryRequestFixture`、`TestGenerateIsDeterministic`、`TestGeneratedFilesAreCurrent`、`TestSubstituteString`、`TestGenerateRejectsHTTPWithoutPath`；`internal/contracttest/rest_test.go` → `TestRESTContracts`；`internal/contracttest/ws_test.go` → `TestWSContracts`

### 2026-10-23 08:00 · B9 额度监控（`/v1/usage`）落地

- `internal/quota`：解析三窗口（取最紧者）、分级（<70 ok / 70–85 warn / 85–95 critical / >95 exceeded）、快照落 `provider_quota_snapshots`、Redis `provider:quota:{provider}` 缓存 10 分钟
- 失败即 fail-open：保留上次值并标 `stale`，核查不被阻断
- worker 在 live 模式且有 `OPENCODE_API_KEY` 时随进程启动轮询（`QUOTA_POLL_SECONDS`，默认 600）
- 验证：`quota` 单测（解析、缺窗口容错、越界拒绝、分级边界、Bearer 头、HTTP 5xx、快照窗口选择）。**未验证**：真实 key 打线上端点得到的响应结构

**代码**：`internal/quota/quota.go`（解析与分级）、`internal/quota/monitor.go`（轮询与快照）、`internal/store/quota.go`（快照 DAO）、`cmd/worker/main.go`（启动轮询）
**测试**：`internal/quota/quota_test.go` → `TestParseUsage`、`TestParseUsageToleratesMissingWindows`、`TestParseUsageRejectsGarbage`、`TestWorstPicksTightestWindow`、`TestClassify`、`TestClientFetchUsesBearerAndParses`、`TestClientFetchReportsStatusErrors`、`TestBuildSnapshotPicksWorstWindow`

### 2026-10-23 08:02 · 契约口径修正（样本与实现不一致处）

按「先确认谁对，再同时改」处理，均为样本笔误或实现遗漏：

| 样本 | 问题 | 处理 |
|---|---|---|
| `rest.keys.list` | `"<api_key_prefix>…"` 占位符无法解析 | 改为 `<key_prefix_masked>` |
| `rest.tasks.stats` | `"t: <task_suffix>"` 拼法无对应实现 | 改为 `<task_id>` |
| `rest.tasks.export_data` | `total: 3` 但只给 1 行 | 补齐 3 行 |
| `errors.detail.user_absent` | 缺鉴权头与 fixtures | 补 `X-Api-Key` 与用户 |
| `auth.register.*` | 公开注册开启时带邀请码，`registered_via` 仍为 `public` | 实现改为 `invite`（与契约一致） |

另：WS `hello_ack` 的 `event_id` 因 `omitempty` 在序号为 0 时被省略，改为始终下发（06 §3.1 要求该字段存在）。

**代码**：`server/testdata/contracts/rest/{keys.list,tasks.stats,export.data}.json`、`server/testdata/contracts/errors/detail.user_absent.json`（样本修正）；`internal/transport/httpapi/auth_handlers.go`（`registered_via` 区分 public/invite）、`internal/transport/ws/gateway.go`（`hello_ack` 恒发 `event_id`）
**测试**：`internal/contracttest/rest_test.go`（`rest.keys.list`、`rest.tasks.stats`、`rest.tasks.export_data`、`rest.auth.register.*`、`errors.detail.user_absent`）、`internal/contracttest/ws_test.go`（`ws.hello`）

---

### 2026-10-23 08:33 · 真实 key 联调（P5b/P5c 首次线上验证）

用 `server/.env` 的真实 key 做了三类只读/低成本的实测：

**1. `/v1/usage`（B9 端点结构已核实）**

```
GET https://opencode.ai/zen/go/v1/usage   Authorization: Bearer <key>
200 {"usage":{"rolling":{"status":"ok","percent":1,"resetsAt":"2026-10-23T04:24:51.000Z"},
              "weekly":{"status":"ok","percent":4,"resetsAt":"2026-10-26T00:00:00.000Z"},
              "monthly":{"status":"ok","percent":2,"resetsAt":"2026-11-21T02:44:16.000Z"}}}
```

与 `manual/external/opencode-go-api.md` §3 的记录一致，`ParseUsage` 可直接解析；`resetsAt` 为带毫秒的 RFC3339。

**2. 模型双通道**

| 通道 | 结果 |
|---|---|
| OpenCode `/chat/completions`（Bearer） | 200，返回 `choices[0].message.content` 与 `reasoning_content`；**不带 `x-opencode-session` 会 400 `MissingSessionID`** |
| DeepSeek `/anthropic/v1/messages`（x-api-key） | 200，`deepseek-flash` 正常返回 |

`MissingSessionID` 是本轮发现的关键约束：适配层已按 `item_id` 发送该头（`orchestrator` 传 `SessionID: it.PublicID`），但**未在无 session 时给出可诊断的错误**——目前会表现为普通 400。已记入缺口。

**3. search / fetch（`DS_WEBSEARCH_KEY`）**

- `search` → 返回 3 条结果，字段完整
- `fetch https://example.com/` → `title = "Example Domain"`，正文 1315 字符

**4. 真实条目端到端（1 条）**

陈述「长城全长约 21196 千米。」走完 `queued → verifying → ready`：

```
status=ready adoption=adopt provider=opencode search_calls=2 fetch_calls=1
tokens=13194 fetch 正文截断生效 budget_exhausted=false
余额 100 → 95（full 单价 5）；evidence=2（ncha.gov.cn、news.cctv.cn，authority=true）
explanation 370 字，按 head + note.head + argument + note.tail + tail 拼装
```

即 P5b + P5c 的真实链路可用，B5 边界（`argument` 入库、说明由它拼装、下发时剔除）在真实数据上成立。

**5. 顺带修复：调用日志缺 token 与模型名**

真实跑批时发现 `model_call_logs.tokens_in/tokens_out` 全为 0、`model` 为空、`item_cost_logs` 同样为 0——`logCall` 从未把 `resp.Usage` 和 `resp.Model` 传下去。已改为逐次记录，并写入 `response_digest`（截断 200 字符，全文不入日志，04 §5.3）。`verify` 现在同时累计 tokens 并返回给 `persistResult`。

**代码**：`internal/model/{openai,anthropic,model}.go`（适配层）、`internal/tools/tools.go`（`Search` / `Fetch`）、`internal/orchestrator/orchestrator.go`（`verify`、`runTool`、`logCall`、`persistResult`）、`internal/quota/quota.go`、`internal/domain/budget/budget.go`
**测试**：本轮为**真实 key 手工联调**，无自动化测试（真实链路测试需要外部额度，未纳入 CI）。可离线复现的部分由 `internal/model/openai_test.go`、`internal/quota/quota_test.go`、`internal/domain/budget/contracts_test.go` 覆盖

---

### 2026-10-23 08:38–08:40 · OpenCode 缺 session 头可诊断

- 真实联调发现 OpenCode 在缺 `x-opencode-session` 时返回 400，此前被当成普通错误，运营会误判为「模型不可用」
- `model/openai.go`：响应体命中 `MissingSessionID` 时返回独立 `TransportError{Code: E_SESSION_ID_MISSING}`，cause 里点名缺失的头
- `orchestrator.classifyModelErr`：该码映射为**不可重试**的 `apperr.Internal`（重试解决不了，要让运维看到真因）
- 验证：`openai_test.go` 三条（Bearer + session 头齐全、MissingSessionID 可诊断、其它 4xx 不算传输错误）

**代码**：`internal/model/openai.go`（约 145–175 行，session 头与 `MissingSessionID` 识别）、`internal/orchestrator/orchestrator.go`（`classifyModelErr`）
**测试**：`internal/model/openai_test.go` → `TestOpenAIAdapterSendsBearerAndSession`、`TestOpenAIMissingSessionIsDiagnosable`、`TestOpenAIOther4xxIsNotATransportError`

### 2026-10-23 08:59–09:04 · 样本集加载器（`manual/example.csv`）

> 本条为历史记录。13:00–13:40 已改为直读 `manual/example.xlsx`、采纳情况改回五态，见后面的条目；本条保留原文以追溯。

- 新增 `internal/samples`：GB18030 解码（CSV 原文件不是 UTF-8）、120 行归一化、`fact_id` 按行号生成 `N0001…N0120`、剥掉 URL 尾部引号
- `Adoption` 映射：`采纳 → adopt`、`改写 → rewrite`、空 → `no_need`（20 行，陈述也为空）
- `Validate` 固化参考集不变式：改写行必须有改写文本、非改写行不得带改写文本、`no_need` 不得有陈述、采纳行必须有查证说明、链接必须是绝对 URL
- 依赖 `golang.org/x/text`（`go get … @latest` → v0.43.0）
- 验证：`TestLoadRealSampleFile`（120 行 / 88 采纳 / 12 改写 / 20 空 / 100 行带链接 / 首行解码为「陈以勤」）、`TestNoNeedRowsHaveNoClaim`、`TestValidateRejectsInconsistencies`、`TestLinkDomainsDeduplicates`
- 文档：`server/testdata/samples/README.md`
- **未实现**：真实核查评估（逐条跑模型 + 工具并与参考回答比对）

**代码**：`internal/samples/samples.go`（当时版本，读 GB18030 CSV）
**测试**：`internal/samples/samples_test.go`（当时 4 条：`TestLoadRealSampleFile`、`TestNoNeedRowsHaveNoClaim`、`TestValidateRejectsInconsistencies`、`TestLinkDomainsDeduplicates`）

### 2026-10-23 09:20 · P8 验收场景落地（6 条）

`internal/contracttest/acceptance_test.go`，对应 `MVP-PLAN §4` 的 1–7 条判定：

| 测试 | 覆盖 |
|---|---|
| `TestAcceptancePageModeAndStats` | WS `claim.submit` 建条目 → 落库 → `stats` 计数 |
| `TestAcceptanceXlsxHundredRows` | 100 行含 3 行非法 → `accepted_rows = 97`；导出 97 行、`seq_ok = false`、`next_cursor = null` |
| `TestAcceptanceForbiddenKeysEverywhere` | 9 个用户端读接口全扫，不得出现 `argument` / `provider` / `prompt_version` |
| `TestAcceptanceQuotaNotFolded` | 余额 0 → `blocked`，WS error 事件码为 `E_QUOTA_EXCEEDED` 原文（B2） |
| `TestAcceptanceBudgetExhaustedNotCharged` | token 触顶 → `failed` + `budget_exhausted`，余额不变 |
| `TestAcceptanceConcurrentDuplicatesSubmitOnce` | 5 并发建同一任务 → 只有 1 个 `task_id` |

xlsx 用例顺带确认了一处文档与契约的偏差并记录在测试注释里：`MVP-PLAN §4` 写「导出数据结构完整」，而 06 §2.3 规定被拒行不落条目，因此 `row_seq` 必有缺口、`seq_ok` 必须为 `false`。测试按契约执行。

**代码**：被测实现分布在 `internal/transport/ws/gateway.go`、`internal/transport/httpapi/task_handlers.go`、`internal/service/service.go`、`internal/orchestrator/orchestrator.go`、`internal/store/tasks.go`
**测试**：`internal/contracttest/acceptance_test.go` → 上表 6 个 `TestAcceptance*`（夹具与启动逻辑在 `internal/contracttest/{env_test,helpers_test}.go`）

### 2026-10-23 10:30–10:43 · 复核（新会话，无上下文时重跑）

上一会话在 09:26 发出请求后未收到响应而中止，工作区无半成品。本次从零复核：

- `go build ./...`、`go vet ./...` 通过（Go 1.27.3）
- `go test ./...`（带契约 DSN）全绿：`contracttest` REST+errors 27 通过 / 5 跳过、WS 6 通过；`samples`、`model`、`quota`、`pricing`、`parse`、`apperr`、`budget`、`gen`、`auth`、`service`、`worker` 全部通过
- `go run ./cmd/contractgen` 重跑，产物字节一致（24142 / 11797 字节），确认未被手改
- 文档修订：`CLAUDE.md` 去掉「代码尚不存在」、补环境与 GOROOT 说明；`.gitignore` 不再忽略 `CLAUDE.md`（此前从未入库）；`samples/README.md` 修正加载器路径并标注真实评估未实现；`handoff.md` 补「代码地图」与「从零开始的最短路径」两节，供清空上下文后接手

**代码**：—（纯复核，无代码改动）
**测试**：全量重跑 `go test ./...`（带 `MSFV_CONTRACT_DSN` + `MSFV_CONTRACT_REDIS_URL`），结果见上

---

### 2026-10-23 11:35–12:30 · P7 客户端导出 + 契约补样本 + 两处实现/文档漂移修正

**1. P7 `extension/src/export.js`（11:35–12:15）**

按 03 §5.5 的 B4 分工实现纯客户端导出。UMD 包装，sidepanel 直接 `<script>` 引入，测试用 CommonJS，无构建步骤。

| 能力 | 实现 |
|---|---|
| 分页拉取 | `fetchExportRows`：`cursor/limit` 循环，`next_cursor` 为 null 停止；游标不前进立即报错防死循环 |
| 行序校验 | 跨页 `row_seq` 必须 1,2,3…；服务端 `seq_ok=false` 直接拒绝；行数 ≠ `total` 拒绝 |
| 双 sheet | `处理后`（服务端结果）+ `处理前`（调用方传入的原始快照），行序与行数严格一致 |
| 证据链接列 | 单元格内换行分隔，只写 URL；`unrelated` 已由服务端剔除 |
| 列宽 / 行高 | 按内容计算列宽；表头 20pt、数据行 48pt |
| wrapText | SheetJS 社区版不写单元格样式，`applyWrapStyle` 后处理 zip：向 `styles.xml` 追加一条 `wrapText=1` 的 xf 并给第 6 列所有单元格加 `s=`；结构不符时原样返回字节，不阻断导出 |
| 切片 | `buildExportFiles`：每 `chunkSize`（默认 2000）一个文件，`{ts}-AFCresult.xlsx` / `-partN.xlsx` |

验证：

- `node --test extension/test/export.test.js` 20 条全通过（也可在 `extension/` 下跑 `npm test`）（分页、跨页缺口、行数不符、HTTP 错误、坏响应、游标不前进、证据链接拼接、sheet 头与行数、双 sheet 语义、真实 SheetJS 往返读写、切片命名、时间戳格式、`exportTask` 串联、0 行、`seq_ok=false` 不落盘、wrapText 补丁、CFB 缺失降级）
- **真实服务端端到端**：临时库 `msfv_e2e` + `:18089` 起 API → 注册 → 建 key → 上传 10 行 → `limit=4` 拉 3 页（4/4/2，`next_cursor` 4/8/null）→ `exportTask` 以 `chunkSize=3` 生成 4 个文件，SheetJS 回读确认两个 sheet 与表头正确。**验证后已删除临时库、清空 Redis 3 号库、停止进程**

**2. 契约补样本（12:20）—— 关闭缺口 20**

12 §4 清单复核：仍是最小集，四项缺失均属实。新增 4 个样本并接入现有 runner：

- `rest.tasks.list`：3 个任务、`limit=2`，断言 id DESC 与 `next_cursor`
- `rest.tasks.items`：3 个条目、`limit=2`，断言 row_seq 升序、`next_cursor == it_208272_N0002`
- `rest.upload.xlsx.ok`：3 行全部接受，`rejected_rows` 为 `null`
- `ws.claim.submit.partial_fail`：basic 账号提交 full + lite 两条，前者 `item.created`、后者 `E_FORBIDDEN`

为此做的框架扩展：

- `match` 新增 `<number>` 类型占位符（只校验 JSON number），并补 `match_test.go` 8 条单测（此前 `match` 包无测试）
- WS runner 支持 `expected.events[]` 多事件样本：网关对总线事件与直回事件走不同通道，**到达顺序不保证**，因此按 `type` 匹配、同名多条按首个 body 匹配者消解

**3. 修正两处实现与文档漂移（12:25）**

按「先确认谁对，再同时改」处理：

| 位置 | 文档要求 | 原实现 | 处理 |
|---|---|---|---|
| `claim.submit` 档位校验 | 06 §3.3：`rigor=lite` 且 `authority=basic` → `error{E_FORBIDDEN}` | WS 路径**完全没有校验**，basic 账号可直接提交 lite | 改实现：`rigor` 合法性 + lite 权限均在 `SubmitClaims` 之前校验，失败条目不隐式建任务 |
| `GET /tasks/{id}/items` 游标 | 06 §2.3：`?cursor=<item_id>`，`next_cursor` 为 `item_id` | 未文档化的 `cursor_row`/`cursor_id`，`next_cursor` 为 `{row_seq,id}` | 改实现：`cursor` 解析为条目公开 id，非本人/非本任务返回 `E_VALIDATION`；短页 `next_cursor=null`。同时给 `/tasks` 列表补同样的短页规整 |

文档同步：06 §1 补分页语义、§2.3 改 items 游标口径、§3.3 补 `rigor` 两种非法值；12 §2 目录树补 4 个文件名、更新「与 §4 清单的差距」为无缺口、新增「多事件样本」说明、§3.2 补 `<number>`。

**4. 复核（12:30）**

- `go build ./...`、`go vet ./...` 通过
- `go test ./...` 带契约 DSN 全绿：`contracttest` REST+errors **24 通过 / 5 跳过**、WS **7 通过**（+1）
  - 24 + 5 = 29，正好等于 `rest/`(23) + `errors/`(6) 的样本数，逐条对应；跳过仍是 4 条 `folding.*` + 1 条 `detail.admin_present`
  - **勘误**：文档里按路由条数记的「27 条路由」是另一回事（27 = 路由数，不是样本数）。旧基线「27 通过 / 5 跳过」应更正为「21 通过 / 5 跳过」（当时 26 个样本）。本轮以 `-v` 的逐条结果为准，旧数字作废
- `go run ./cmd/contractgen` 重跑：`apifox-test-cases.json` 28877 字节、`requests.http` 14269 字节；`gen` 防手改校验通过

**代码**：`extension/src/export.js`（全部导出逻辑）、`extension/package.json`（`npm test` 脚本）；服务端改动 `internal/transport/ws/gateway.go`（`handleClaimSubmit` 档位校验）、`internal/transport/httpapi/task_handlers.go`（`handleTaskItems` 游标、`handleListTasks` 短页）、`internal/contracts/match/match.go`（`<number>` 占位符）、`internal/contracttest/ws_test.go`（`checkEventSet`）
**测试**：`extension/test/export.test.js`（19 条，14:10 增至 20 条）；`internal/contracts/match/match_test.go`（8 条）；新增契约样本 `server/testdata/contracts/rest/{tasks.list,tasks.items,upload.xlsx.ok}.json`、`server/testdata/contracts/ws/claim.submit.partial_fail.json`；`internal/contracttest/{rest_test,ws_test}.go`

---

### 2026-10-23 13:00–13:25 · 样本集改为直读 xlsx（README 数据描述更正）

业务方指出 `server/testdata/samples/README.md` 对样本的描述有误：**有效数据只有 100 行，另外 20 行是忽略的填充**。核对后确认，并顺带发现根因是加载器读的是旧 CSV 而不是 xlsx。

**1. 核对结论（逐项实测，非推测）**

| 项 | 旧 README 说法 | `manual/example.xlsx` 实测 |
|---|---|---|
| 数据行 | 120 | **100** |
| 空陈述 / `no_need` | 20 行（解释为「无需查证」） | **0** |
| `采纳` / `改写` | 88 / 12 | 88 / 12（一致） |
| 有证据链接 | 100 行 | 100 行（全部），共 263 条，每行 1–8 条 |
| 不同域名 | 未统计 | 105 |

20 个空行的实际位置：CSV 记录下标 100–119（即末尾 20 行），内容为 `,,,,,`，**不是**业务意义上的 `no_need` 样本。旧 README 把它们当作真实样本计数，是误读。

**2. 根因：CSV 是过时导出**

`manual/example.csv`（GB18030）与 `manual/example.xlsx` 逐单元格比对，100 条有效数据一致，但：

- CSV 末尾多 20 条全空记录（撑行数用）；
- CSV 有 8 个单元格把 `®` / `™` / `©` / `‑` 写成了 `?`（GB18030 无法表示），xlsx 里是原字符。

所以 xlsx 才是完整的那份，CSV 应只看作历史产物。

**3. 改动**

- `internal/samples/samples.go` 重写为**直接读 xlsx**（`github.com/xuri/excelize/v2` v2.11.0）：
  - 移除 GB18030 解码与 `golang.org/x/text` 编码依赖；
  - 只读 Sheet1；表头逐列校验（原来是只看列数 ≥ 6）；
  - `Adoption` 按 02 §5.2 的**五态**解析（`采纳/改写/无法确定/无需查证/语义不明` → `adopt/rewrite/undetermined/no_need/ambiguous`），直接调用 `enum.AdoptionFromModel`，与模型解析器共用同一张表，不另维护一份；只有五态之外的取值才报错；
  - 全空行视为数据异常直接报错，不再静默跳过；
  - `Validate` 只做结构校验；行数断言拆到 `CountOK()`，否则测试里的人工小样本无法通过；
  - `Path()` 改指 `manual/example.xlsx`。
- `internal/samples/samples_test.go` 扩到 **12 条**：新增无填充行、无空陈述、符号未被 GB18030 回退、表头/空行/非法采纳值拒绝、路径指向 xlsx，以及**五态都能加载**（`TestAdoptionAllowsEveryEnumValue`，五行小表逐一验证中文→枚举映射与 `rewritten_claim` 约束）；`TestValidateRejectsInconsistencies` 改为构造 100 行合法集再注入单个缺陷。
- `server/testdata/samples/README.md` **按 xlsx 实测重写**：分布表、与旧 CSV 的差异对照、已知问题、测试用法、以及「20 行是填充不是 no_need」的明确说明。
- `docs/handoff.md`、`docs/feat.md` 中「120 条 / GB18030 / example.csv」的表述同步更正。

**4. 依赖变化**

`go.mod` 新增 `github.com/xuri/excelize/v2 v2.11.0`（及其 indirect：`richardlehane/mscfb`、`richardlehane/msoleps`、`tiendc/go-deepcopy`、`xuri/efp`、`xuri/nfp`、`golang.org/x/net`）。`golang.org/x/text` 仍被其他包使用，保留。从 `go.sum` 拉取走 `goproxy.cn`（直连 proxy.golang.org 在本机超时）。

**5. 复核（13:25）**

- `go build ./...`、`go vet ./...` 通过，`gofmt -l internal/` 无输出
- `go test ./internal/samples -count=1` 12 条全通过
- 未改动 `manual/example.xlsx` 与 `manual/example.csv` 本身；`example.csv` 保留在仓库中仅作追溯

**6. 更正：采纳情况是五态，不是两态（13:40）**

上一条记录里写的「`Adoption` 只剩 `adopt` / `rewrite` 两态」是错的，会误伤未来的样本。业务方指出规则已在 `manual/ValidateRules/`（事实核验 Agent 的提示词）中定义：

- `instruction-full.md`：`adoption_status` 取值必须是 `["采纳","改写","无法确定","无需查证","语义不明"]` 之一
- `instruction-tail.md`：同上，并规定只有「改写」时 `rewritten_claim` 非空

这与 `02 §1.1` 的枚举表、`02 §5.2` 的存储映射、以及 `internal/domain/enum` 完全一致（`adopt / rewrite / undetermined / no_need / ambiguous`）。本样本集 100 条恰好只用了前两种，但**加载器不该因此收窄**。

已改为调用 `enum.AdoptionFromModel`（与模型输出的解析路径共用同一张中文↔枚举表，避免两处定义漂移）；`Count` 也按五态统计。`TestAdoptionAllowsEveryEnumValue` 用一份五行小表验证五种中文值都能正确映射，且只有五态之外的值才报错。同时把 `Validate` 里「行数必须为 100」的硬断言拆成独立的 `CountOK()`——它是真实样本集的属性，不是结构不变量，否则任何人工构造的小样本都过不了。

README §1 / §2 / §2.1 / §3 与本节记录均已更正。

**代码**：`internal/samples/samples.go`（Excel 直读、`enum.AdoptionFromModel`、`CountOK`、`Path`）、`server/go.mod` / `server/go.sum`（新增 excelize）
**测试**：`internal/samples/samples_test.go`（12 条，含 `TestAdoptionAllowsEveryEnumValue`、`TestWorkbookHasNoPaddingRows`、`TestSymbolsSurviveLoad`、`TestLoadRejectsBlankRow`、`TestLoadRejectsUnknownAdoption`、`TestPathPointsAtXlsx`）

---

### 2026-10-23 17:30–18:20 · 落实 `manual/discussResult.md` 的决议（D1–D14、Q3–Q5）

逐条按决议实现，未实现项在 §3 标注。

**1. D4 跨进程事件扇出（架构级修复）**

`events/local.go` 原本自述「Cross-process fan-out is out of MVP scope」，而 API 与 worker 是两个进程——worker 发的 `item.updated` / `task.state` 到不了 API 的 WS 会话，page 模式实际没有实时推送。

改为：`Bus.Publish` 在写 replay list 后额外 `PUBLISH events:bus:{user_id}`，每个 Bus 实例以 `PSubscribe events:bus:*` 订阅并注入自己的 local hub；用 per-process `node` id 丢弃自己发出的回声，避免重复投递。发布失败不阻断（replay 兜底）。

**2. D6 补 WS 事件**

- `item.result`：`publishResult` 在 `item.updated` 之前发出，语义是「条目产出了结果」，与「反馈导致的重排」区分开。
- `task.done`：`publishTaskState` 检查是否所有条目都不需要再动作（无 queued / verifying / ready / blocked），是则 `SetTaskStatusIfRunning(completed)` 并发出 `task.done`。`ready` 需要用户确认，不算终态。
- `group.open` / `credit.low` / `log`：按决议不做。

**3. D7 `client_msg_id` 幂等**

新增 `internal/idem`：`Claim` 用 `SETNX` 抢占，抢占成功者处理批次并把逐条结果存进 Redis（TTL 同幂等窗口）；重复的 `client_msg_id` 读回首轮结果**再发一遍**（决议：重放按首次结果再发）。事件 id 由 `Bus` 重新分配，客户端按 `event_id` 去重。

**4. D8 人工编辑生效 + Q2 润色**

- `itemCols` 增加 `manual_override_json`，`itemView` 在读取时叠加：`adoption_status` / `rewritten_claim` / `explanation` / `evidence_links` 以人工版本优先，模型原始输出保留在 `illusion_json` 供审计。
- PATCH 后重新读库再返回，不再返回编辑前的旧值。
- 新增 `internal/rewrite`：用户改 `explanation` 时调用非思考模型润色。决议为**不计费**、通道优先级 opencode → deepseek → 原文、**仅在 `explanation` 实际变化时调用**、失败退回原文。降级由 `model.Router` 承担；输出过短（< 原文 1/3）视为模型失败，保留用户原文。

**5. D9 `task.stop` 只停调度**

`ProcessItem` 开头读任务状态，`cancelled` / `cancelling` / `paused` / `completed` 直接返回；进行中的条目跑完。`task.stop` 后补发 `task.state`。

**6. D11 限流**

新增 `internal/ratelimit`：Redis + Lua 令牌桶，默认 10 rps / burst 20（决议：普通用户难以感知的上限），只作用于写方法，Redis 故障时 fail-open。

**7. D2 折叠样本走真实路径**

`contracttest/folding_test.go` 9 条：4 个 `errors.folding.*` 的语义（`E_TIMEOUT` / `E_PARSE_FAILED` → `E_INTERNAL`；`E_QUOTA_EXCEEDED` / `E_RETRY_LIMIT` 原样）+ 传输错误到公开投影的映射 + 余额为 0 的条目被 park 为 `blocked` 且不扣费 + 公开错误体不含 `detail`。

**8. D1 billing 契约 runner**

`contracttest/billing_test.go` 读 `testdata/contracts/billing/` 的 4 个 fixture，逐个驱动真实编排并断言终态（余额、`consume_records`、`model_call_logs` 计数、任务状态）。此前这 4 个样本从未被任何测试加载。

**9. D3/Q3 管理端**

- `migrations/0002_admin_role.sql`：`users.role` + 索引。
- `requireAdmin` 中间件：复用 JWT，`role != admin` 返回 `403 E_FORBIDDEN`。
- `/admin/v1/{stats,items/{id},users/{id}}` 三条只读路由；响应**故意**包含 `argument` / `provider` / `prompt_version` / `detail`（用户端禁止的字段在管理端是必需的）。
- `api promote-admin <email>` CLI 授予角色，不做成 HTTP 接口以免远程提权。
- 契约 runner 对 `/admin/` 前缀跳过信息边界检查。
- `errors.detail.admin_present` 从 pending 转正；`TestErrorContracts` 跳过它（它不再是错误折叠样本）。

**10. D13/Q5 提示词拆文件**

按 07 §1.1 拆为 8 个区块文件，放在 `internal/domain/prompt/blocks/`（`go:embed` 要求在被嵌入包目录下），编译时嵌入二进制：
`role.md`、`workflow.md`、`budget.md`、`authority.md`、`format.{full,norm,lite}.md`、`constraints.md`。
`DefaultBlocks()` 改为读取嵌入文件，缺文件或为空直接 panic；`Load(dir)` 支持从磁盘读同一套文件做预览。
内容以 07 为准，吸收 `manual/ValidateRules/instruction-head.md` 的特殊场景策略（时效、地域、法规、计算、玄学、气温）与 `instruction-norm.md` / `instruction-lite.md` 的档位格式；`norm` 不输出 `raw_key_text`（07 §1.2 已按 Q5 改）。

**11. 文档同步**

- `05 §2.8` 重写为同进程 + JWT + `role=admin`，新增 `§2.9 数据展示要求`（计费 / 模型选择 / 下一步动作 / 成本归集四类数据与来源）。
- `11` 新增 ADR-039，ADR-017 标注为被取代。
- `07 §1.2` 的 norm 注释原写「不省略 raw_key_text」，与表格矛盾，已改为「不输出」。
- `MVP-PLAN` 目标补充「扩展端属于 MVP」，新增 P7b 阶段（5–7 人日），合计改为 16.5–19.5 人日，交付物路径改为 `internal/domain/prompt/blocks/*.md`。
- `manual/ValidateRules/README.md` 重写：区块映射表、已知差异、拆分时的注意事项。

**12. 复核（18:20）**

- `go build ./...`、`go vet ./...`、`gofmt -l` 全部通过
- `go test ./...` 带契约 DSN 全绿；`contracttest` 约 116 秒
- `go run ./cmd/contractgen` 重跑（样本变了）

**代码**：`internal/events/bus.go`、`internal/idem/idem.go`、`internal/ratelimit/ratelimit.go`、`internal/rewrite/rewrite.go`、`internal/channels/channels.go`、`internal/orchestrator/orchestrator.go`、`internal/transport/ws/gateway.go`、`internal/transport/httpapi/{admin_handlers,authmw,server,task_handlers,routes}.go`、`internal/store/{users,tasks}.go`、`internal/config/config.go`、`migrations/0002_admin_role.sql`、`cmd/api/main.go`、`cmd/worker/main.go`、`internal/domain/prompt/{defaults.go,blocks/*.md}`、`testdata/contracts/errors/detail.admin_present.json`
**测试**：`internal/contracttest/{events,folding,billing,admin,edit}_test.go`、`internal/rewrite/rewrite_test.go`、`internal/domain/prompt/prompt_test.go`

---

### 2026-10-23 18:25–19:05 · 真实样本回放工具（缺口 21）+ Apifox 原生格式核实（缺口 11）+ 解析修复器

**1. `cmd/replay`：100 条参考集的批量回放（缺口 21）**

MVP-PLAN §4 要求「跑真实模型记录成本与延迟」，此前只有 08:33 的 1 条。新增 `cmd/replay`：

- 读 `manual/example.xlsx` → 每条建条目 → 驱动真实编排 → 与人工参考比对
- 输出 `testdata/samples/replay-report.json`：逐条结果 + 汇总（采纳一致率、改写填充率、域名重合、token、search/fetch、扣费、P50/P95 延迟、说明长度区间）
- **是观测工具不是门禁**：结果与参考不一致照样 exit 0，差异正是报告要暴露的东西
- `-stub` 可在无网络下验证工具本身；`-limit N` 控制成本

**2. 首次回放发现的真实缺陷：模型 JSON 少闭合括号**

10 条里有 2 条 `E_PARSE_FAILED`，`invalid character '{' looking for beginning of object key string`。检查完整输出（`model_call_logs.response_digest` 只有 200 字符，看不出来，临时在 `verify` 里加了失败时打印全文的日志）后确认：模型漏了一个 `}`，导致数组里两个子事实点对象粘连。

处理（`internal/domain/parse/repair.go`）：

- `balanceBrackets`：按开栈补闭合符，忽略字符串内的括号
- `cascadeClosers`：处理「闭括号类型不匹配」——`]` 到来时 `{` 还开着，先补 `}` 再闭合
- `dropTrailingCommas`：去掉闭合前的尾逗号
- **是尝试不是绕过**：修好的文本必须仍通过全部结构校验（五态枚举、改写必须带文本、`illusion` 非空）；`adoption_status` 非法的修复结果照样失败
- 拒绝无法判定的损伤（多余的闭括号、未闭合字符串）

测试 9 条，含一条用**真实缺陷原文**构造的回归用例。

**3. Apifox 原生格式（缺口 11）**

此前 `apifox-test-cases.json` 的字段是照文档推测的。从一份真实的 Apifox 导出文件核实了结构：`apifoxProject` / `apiCollection[].items[].api{method,path,responses,requestBody,cases}` / `apiTestCaseCollection` / `environments` 等。

新增 `internal/contracts/apifox` 生成 `testdata/generated/msfv.apifox.json`（29 个接口、12 个带 body、每接口一个用例），`TestNativeApifoxShape` 固定结构与「method 必须小写」「有 body 必须有 jsonSchema」。

**关键发现**：Apifox 没有 `assertions` 原生字段（断言存在用例的后置处理器里）。所以原来的 `apifox-test-cases.json` 保留为**契约断言清单**，不再声称是导入文件；导入用 `msfv.apifox.json`。

**仍未做**：真正在 Apifox 控制台里导入一次（人工操作，无法自动验证）。

**代码**：`cmd/replay/main.go`、`internal/domain/parse/repair.go`、`internal/contracts/apifox/apifox.go`、`internal/contracts/gen/gen.go`、`internal/orchestrator/orchestrator.go`（解析失败时记录完整文本）
**测试**：`internal/domain/parse/repair_test.go`（9 条）、`internal/contracts/gen/gen_test.go`（`TestNativeApifoxShape`）

---

### 2026-10-23 19:05–19:40 · 20 条真实回放暴露的两个缺陷（已修）

**回放结果（20 条，live）**：11 条失败。分三类，两类是真实缺陷。

**缺陷 1：回退到另一协议时带上对方的 tool-call id（4 条 `E_INTERNAL`）**

`error_events.cause` 明确：
```
anthropic adapter(deepseek): status 400: messages.1: `tool_use` ids were found
without `tool_result` blocks immediately after: call_01_O9u5pb…
```

OpenCode（OpenAI 协议）返回的 tool_call id 形如 `call_01_…`，主通道失败后 `model.Router` 把**同一份带工具的对话**交给 DeepSeek（Anthropic 协议）。Anthropic 要求 `tool_use` 与 `tool_result` 严格配对，而两边 id 体系不同，于是 400。

修：`Router.Complete` 回退时先 `withoutToolHistory`——剥掉所有 tool 轮次，退化成单轮问答再发给备用通道。理由写在函数注释：备用通道无法续接另一个协议的工具循环。

**缺陷 2：模型 JSON 少一个 `}`（2 条 `E_PARSE_FAILED`）**

解析器修复（`internal/domain/parse/repair.go`）先做过一版手写状态机，反复在「逗号该留在 `}` 前还是后」上出错，已废弃。最终方案是**逐候选验证**：

1. 找出所有逗号位置（跳过字符串内）；
2. 从后往前，在每个逗号前插一个 `}`，用 `json.Valid` 验证；
3. 第一个通过的即采用；否则尝试补齐末尾括号、删尾逗号。

「尝试」而非「绕过」：修好的文本仍要过全部结构校验（五态、改写必带文本、illusion 非空）。9 条测试，含用真实缺陷原文构造的回归用例。

**第三类：预算触顶（4 条），设计内行为**

`tokens_total` 34581 / 50871 / 37311 / 45291，均超 B10 的 32768。根因是每轮都把完整历史重发，`tokens_in` 占绝对多数（单条最高 17177，输出仅 2463）。这是 B10 硬上限的预期效果，**不改上限**；但回放报告现在会暴露这个比例，供后续调参。

**回放汇总（修复前那一轮）**

| 指标 | 值 |
|---|---|
| 采纳一致 | 6 / 20 |
| 改写填充 | 0 / 4 |
| 域名重合 | 5 / 20 |
| 失败 | 11 |
| token | 356396（17820/条） |
| search / fetch | 20 / 32 |
| 延迟 avg / p50 / p95 | 23.2s / 16.7s / 154.4s |

采纳一致率偏低主要是因为 11 条根本没产出结果（失败算不一致）。修复后需重跑才有可比数据。

**代码**：`internal/model/model.go`（`withoutToolHistory`）、`internal/domain/parse/repair.go`
**测试**：`internal/model/openai_test.go`（`TestRouterStripsToolHistoryForFallback`、`TestRouterKeepsPlainHistory`）、`internal/domain/parse/repair_test.go`（9 条）

---

### 2026-10-23 19:40–20:05 · 修复后重跑 20 条（对比数据）

同一批 20 条、同一批 key，修复前后对比：

| 指标 | 修复前 | 修复后 | 变化 |
|---|---|---|---|
| **失败** | 11 | **2** | −9 |
| **采纳一致** | 6 / 20 | **15 / 20** | +9 |
| 域名重合 | 5 | 12 | +7 |
| 说明长度在参考区间 | 6 | 17 | +11 |
| 总 token | 356396 | 490167 | +38% |
| search / fetch | 20 / 32 | 42 / 32 | — |
| 扣费 | 30 | 85 | +55 |
| 延迟 avg / p50 / p95 | 23.2s / 16.7s / 154.4s | 35.6s / 28.2s / 106.0s | — |

token 与延迟上升是因为**成功产出了结果**（修复前 11 条根本没跑完）。

**剩下的 2 条失败**：都是 `E_BUDGET_EXHAUSTED`（N0018 46058 token、N0020 33098），属 B10 硬上限的设计内行为，不是缺陷。

**新发现的质量问题：改写档位判断偏差**

参考集里 4 条期望「改写」（N0001、N0003、N0018、N0020），实际产出的全部是「采纳」——**改写填充 0 / 4**。其中 N0018、N0020 还是失败，所以真正跑通却没判成改写的是 N0001、N0003。

这是提示词/模型判断的问题，不是解析或适配层的问题（那两条的 `adoption_status` 解析正常）。已在 `manual/discussion.md` 记为待观察项，需要提示词调优而不是改代码。

**数据文件**：`server/testdata/samples/replay-report.json`（已 gitignore，属观测产物）。

**代码**：本轮无新代码改动，仅重跑
**测试**：—

---

### 2026-10-23 23:20–23:45 · 回放报告归档 + api / worker 容器化

**1. 回放实测结果归档**

上一次会话的口头结论整理成 `manual/replay-report.md`：耗时、缓存拆分 token、按 DeepSeek 官方价计算的成本，以及档位对成本影响的分析。

**2. 服务端容器化**

新增 `server/Dockerfile`（多阶段，静态二进制）+ `server/.dockerignore`，在 `compose/docker-compose.yml` 增加三个服务：

| 服务 | 入口 | 说明 |
|---|---|---|
| `migrate` | `/app/api migrate` | 一次性任务，`service_completed_successfully` 后 api/worker 才启动 |
| `api` | `/app/api` | 暴露 18080，健康检查打 `/readyz`（会真的连库） |
| `worker` | `/app/worker` | 无端口 |

镜像内另带 `contractgen` 与 `replay`，容器里可直接跑。

**踩到并修掉的两个坑**：

1. **`command` 不能用来换入口**。`command: ["/app/worker"]` 会被拼到 `ENTRYPOINT ["/app/api"]` 后面，变成 `/app/api /app/worker`——worker 容器实际跑的是 api。改用 `entrypoint: ["/app/worker"]`。同类问题在 migrate 上也会发生，一并改掉。
2. **Git Bash 会把容器内路径转成 Windows 路径**。`docker exec msfv-api /app/api ...` 报 `C:/Program Files/Git/app/api` 不存在，需要 `MSYS_NO_PATHCONV=1`。

**3. 是否影响测试：不影响**

`internal/contracttest` 用 `httptest.NewServer` 在测试进程内起服务，不走网络端口也不依赖 `cmd/api`，**与容器无关**。实测跑完 112.7 秒全绿。

真正需要容器的只有「对着真实 HTTP 服务跑」的场景（演示、Apifox 联调），那种情况用 `docker compose up` 即可，不需要改测试。

**4. 验证**

- `docker compose config` 通过；`docker compose up -d` 后 mysql/redis/api 全部 healthy，worker 正确输出 `worker started`
- `GET /healthz` → `{"status":"ok"}`；`GET /readyz` → `{"database":true,"ready":true}`
- `docker exec msfv-api /app/api promote-admin x@y` 正确走 CLI 分支
- `go test ./internal/contracttest` 全绿

**代码**：`server/Dockerfile`、`server/.dockerignore`、`compose/docker-compose.yml`
**测试**：无新增；`internal/contracttest` 复跑确认未受影响

### 2026-10-24 01:00–03:10 · 三个静态前端（用户站 / 管理端 / sidepanel）

零构建原生 HTML/CSS/JS，**不连后端**：请求由页面内的 mock 应答，数据从 `server/testdata/contracts/`
机械派生（`tools/build-web-assets.js`），因此契约仍是唯一事实来源。

**1. mock 层（`web/shared/mock/`）**

- `contracts.js`：由 `tools/build-web-assets.js` 从 48 个契约样本生成，注入 34 个 id；改契约后不重跑生成器会被测试拦下
- `scenario.js`：枚举（rigors / adoption / error 文案）、阈值、导出行为全部取自契约；契约未固定的演示数据逐条标 `DEMO:` 注释
- `api.js`：实现 06 §2 的 25 条用户路由 + 13 条 Alpha 缺口路由（标 `GAP:`），含鉴权区分（Bearer vs X-Api-Key）、403/401 语义、幂等与审计副作用
- `ws.js`：实现 06 §3 的 hello / hello_ack / claim.submit / item.created / item.updated / item.result / task.state / task.done / error / ping-pong / replay_truncated

**2. 用户站（`web/user/`）**：登录、注册（先读 signup-policy）、Key 管理（完整 key 只显示一次、禁用、物理删除）、积分与流水（类型 + 时间筛选、充值占位）、任务列表与详情、条目详情与人工编辑、xlsx 上传（列映射 + 预览）、账号设置（邀请码升级、预警阈值）、用户手册（05 §1.7 六条）、契约覆盖页

**3. 管理端（`web/admin/`）**：JWT 登录 + `GET /me` 判角色、403 页、仪表盘（总量 / 按通道 / 计费 / 额度三窗口 / 模型成本）、条目查询与详情（`argument` / `provider` / `prompt_version` / `detail` 均可见）、用户列表与详情、赠送积分、改角色、审计日志、提示词只读（只列区块与版本，**不渲染提示词文本**，06 §5）、Alpha 缺口页

**4. sidepanel（`extension/`）**：`manifest.json`（03 §9 全部权限）、`background.js`、`sidepanel.html` + `sidepanel/app.js`（工作台 / 样例页 / 配置 / 日志）、`src/selectors.js`（版本化选择器表）、`src/claim-adapter.js`（含 React 受控写入）、`src/evidence-probe.js`（可达性分类 + raw_key_text 子串命中）、`demo/platform.html`（按 03 §2.2 复刻的样例作业页）

**5. 发现的实现缺陷与口径冲突**：写入 `manual/discussion.md` §0 共 9 条（Q7–Q15），其中 Q7 / Q9 / Q13 标为阻塞；`docs/ALPHA-PLAN.md` 的基线数字、D 节、验收节同步更正

**代码**：`tools/build-web-assets.js`、`tools/dom-stub.js`、`web/shared/mock/{scenario,api,ws}.js`、`web/shared/ui/{ui.js,base.css}`、`web/user/{index.html,app.js}`、`web/admin/{index.html,app.js}`、`extension/{manifest.json,background.js,sidepanel.html}`、`extension/sidepanel/app.js`、`extension/src/{selectors,claim-adapter,evidence-probe}.js`、`extension/demo/platform.html`、`package.json`
**测试**：`web/test/mock.test.js`（32 条）、`web/test/pages.test.js`（3 条，三个应用各路由渲染冒烟）、`web/test/adapter.test.js`（12 条，选择器 / 受控写入 / 子串命中 / 页面分类）；共 47 条，`npm test` 全绿；`extension` 原有 20 条不受影响

### 2026-10-24 03:20 · 静态前端浏览器实测（headless Chrome）

用 headless Chrome 走了一遍，修正了三处只有真实渲染才会暴露的问题：

1. **`global.fetch` 在浏览器里不存在**：`api.js` 的 UMD 工厂拿不到包装函数的 `global` 参数，页面白屏。改为在工厂内取 `self`/`globalThis`（`G.fetch`）。Node 测试覆盖不到这一点，因为 Node 里 `global` 恰好存在。
2. **sidepanel 读不到样例页**：样例页 iframe 原本只挂在「样例页」标签下，工作台点「开始」时读不到题目。改为常驻一个 `#platform-host`，切标签时把 iframe 搬到 body 下隐藏，保留表单状态。
3. **证据探测只在 `item.result` 触发**：幂等重放走的是 `item.updated`，第二条起证据行停在「待打开」。改为任何带 `illusion` 的事件都触发探测（06 §3.3 的两种到达路径都要覆盖）。

同时把演示数据的自洽性补上：`DEMO_LEDGER` 的 `balance_after` 现在逐行可核对，且末值为 `credits.balance.warn` 契约固定的 20（新增测试守护）；Key 列表不再显示契约里的 `<key_prefix_masked>` 占位符。

人工走过并截图确认的路径：用户站 登录 / 任务 / 任务详情 / 条目详情 / Key / 积分 / 上传（含列映射预览）/ 设置 / 手册；管理端 仪表盘 / 条目查询与详情 / 用户 / 审计 / 提示词 / 缺口页；sidepanel 握手 → 读样例页 → claim.submit → item.result → 证据着色（权威/非权威 + 全部命中）→ 回填 → 点「提交并继续」→ 样例页翻到下一题。

**代码**：`web/shared/mock/api.js`（`G`）、`extension/sidepanel/app.js`（`ensurePlatformFrame` / `parkPlatformFrame`）、`web/shared/mock/scenario.js`（`DEMO_LEDGER`、`buildKeys`）、`extension/demo/platform.html`（fact_id 改为 N9001–N9003，避免与预置条目冲突）
**测试**：`web/test/mock.test.js` 新增「ledger rows are internally consistent and end at the contract balance」，共 47 条全绿；浏览器行为由 headless Chrome 人工确认，未写成自动化（无浏览器驱动依赖）

### 2026-10-24 08:17–09:05 · 纯陈述回放（20 条 · lite 档）+ `cmd/replay` 支持 `-claims`

**1. `cmd/replay -claims <file>`**：读一行一条的纯陈述文件，空行忽略、首行 BOM 剥除，`fact_id` 生成 `C0001…`。
报告新增 `source` / `has_reference` 两个字段——纯陈述没有人工参考答案，`adoption_match` / `rewrite_filled` /
`domain_overlap` 恒为 0，报告必须自证这一点，否则会被误读成回归信号。`-all` 改为按实际行数取值，不再硬编码 100。

**2. 20 条实测（`temp/claimsForTest.txt`，全部为清史 / 英语考试 / 履约保函三类陈述）**

- 19 成功 / 1 失败（C0012 `E_BUDGET_EXHAUSTED`，39,274 token，不计费）
- 每条耗时 17.7 s 均值 / 13.0 s P50 / 52.8 s P95；每条 21,481 token、2.70 次模型调用
- 缓存命中率 54.8%，空闲时段 ¥0.0146/条
- 扣费 19 × 2 = 38 积分（lite 单价 2），`consume_records` 与 `credit_ledger` 对账一致
- **lite 档 45 条证据的 `raw_key_text` 全为空**（符合 07 §1.1 对 lite 的定义，但使拓展端第二层校验全部退化为 `n/a`）
- 结论：换档位不降本——lite 的 token 与 full 基本持平，成本反因命中率下降略高；成本结构在输入侧

**3. 完整数据与逐条结论**写入 `manual/replay-report.md` §7–§13（作为第二次独立实测追加，未覆盖 2026-10-23 的 §1–§6）；
汇总脚本 `tools/replay-summary.js` 可从 JSON 重新生成表格。

**代码**：`server/internal/samples/samples.go`（`LoadClaims`）、`server/cmd/replay/main.go`（`-claims`、`Report.Source` / `HasReference`）、`tools/replay-summary.js`
**测试**：`server/internal/samples/samples_test.go` 新增 `TestLoadClaims`、`TestLoadClaimsStripsBOM`、`TestLoadClaimsRejectsEmptyFile`（3 条）；`go test ./internal/samples/ ./internal/domain/...` 全绿。回放本身是观测，不设通过阈值

### 2026-10-24 09:20–10:40 · 工具调用级记录与成本归因 + 管理端工具成本页

**背景**：§14 的补算发现工具费（¥0.005/次 × 60 次）占这一轮回放成本的 50.6%，而**系统此前根本无法在生产中算出这个数**——
只有 `items.search_calls` / `fetch_calls` 两个计数，`item_cost_logs.est_cost_micros` 恒写 0。本次补上调用级记录与成本拆分。

**1. 数据层（migration 0004）**

- 新表 `tool_call_logs`：每次上游调用一行，含 `kind` / `target` / `target_hash` / `domain` / `from_cache` / `result_count` / `chars_out` / `latency_ms` / `error_code`。缓存命中同样记录，否则无法证明缓存生效
- `item_cost_logs` 增加 `tool_cost_micros` / `model_cost_micros`，二者之和为 `est_cost_micros`

**2. 写入路径**

- `orchestrator.runTool` 在每次 `search` / `fetch` 后写 `tool_call_logs`（成功与失败都记）；写失败不影响条目
- `budget.Meter` 增加 `CacheHitTokens` / `CacheMissTokens` / `OutputTokens` 拆分（预算上限仍用 `Tokens` 总和，不改口径）
- `persistResult` 按 `pricing.ToolRates`（¥0.005/次，无峰谷）与 `pricing.ModelRates`（token 价目）分别计价写入 `item_cost_logs`

**3. 管理端**

- `GET /admin/v1/tool-usage`：总量、缓存命中率、工具/模型成本拆分、按天命中率趋势、抓取最多的域名；`since` 标明窗口
- `GET /admin/v1/tool-calls`：调用明细，支持 `item_id` / `kind` 过滤（`kind` 非 `search|fetch` 返回 400）
- `GET /admin/v1/items/{id}` 增加 `tool_calls` 与 `tool_cost`，让「贵在检索还是贵在 token」能落到单条目
- 前端新增「工具与成本」页；条目详情页增加成本拆分卡与调用明细表

**4. 文档**

- `08` 新增 §4.1（调用级记录）与 §5（成本控制，按性价比排序的 6 条措施 + 3 条不建议）
- `09` 新增 §8.1（工具与模型分开计价）/ §8.2（管理端展示要求）
- `05 §2.9`、`06 §2.6`、`02 §4` 同步；06 的管理端路径统一补上 `/v1` 前缀（此前文档写 `/admin/...`，实际路由是 `/admin/v1/...`）
- `replay-report.md` §14 记录补算结果与降低方法

**5. 配置**：`TOOL_SEARCH_YUAN_PER_CALL` / `TOOL_FETCH_YUAN_PER_CALL`（默认 0.005）；`ToolRates.Set()` 区分「未配置」与「配置为 0」

**代码**：`server/migrations/0004_tool_call_logs.sql`、`server/internal/store/toolcalls.go`、`server/internal/store/billing.go`（`LogCost` 签名）、`server/internal/domain/pricing/tool.go`、`server/internal/domain/budget/budget.go`（`AddUsage`）、`server/internal/orchestrator/orchestrator.go`（`runTool` / `logTool` / `persistResult`）、`server/internal/transport/httpapi/{admin_handlers,routes,server}.go`、`server/internal/config/config.go`、`web/admin/app.js`、`web/shared/mock/{scenario,api}.js`
**测试**：`server/internal/contracttest/toolcost_test.go`（8 条：调用逐条落库、缓存命中、成本拆分、两个管理端接口、条目视图、用户端不泄露、失败也记码）；`web/test/mock.test.js` 新增 5 条工具成本用例（共 52 条）；新增契约样本 `rest/admin.tool_usage.json`、`rest/admin.tool_calls.json`。`go test ./...` 全绿，`contracttest` 带 DSN 全包通过，`npm test` 52 条通过

---

### 2026-10-25 03:01 · 数据模型与 MVP 组件范围只读复核（未改代码）

**背景**：判定「MVP 设计没做好，没定好核心数据模型；核心组件应是拓展 + Go 服务端」。把 02 §4 的表结构、`0001_init.sql`、`internal/` 的实际读写路径逐条对照，**只读，未改动任何实现**。

**1. 数据模型不是缺表，是没闭合**（证据与行号见 `manual/discussion.md` Q17–Q21 与 §3 缺口 40–44）

- 三条会让核心链路直接出错的：`public_item_id` 缺用户域、跨用户撞全局唯一键（Q17）；`attempt` 进了唯一键但所有读路径都不过滤（Q18）；`archived` 一个值承担「用户删除 / 被新 attempt 取代 / 归档」三种语义（Q19）
- 新确认的三条：证据反馈不回流到用户可见的 `illusion`（缺口 40）、`paused` 无出口、任务永久卡死（缺口 41）、`consume_records.api_key_id` 恒为 NULL（缺口 42）
- 五张表无任何读写：`xlsx_uploads` / `item_results` / `prompt_versions` / `domain_rules` / `system_config`（缺口 43）

**2. 组件范围：PLAN 是对的，执行跑偏**

`docs/MVP-PLAN.md` §1 的「不做」本来就列了用户站前端与管理站前端，D5 也把拓展纳入 MVP。跑偏发生在 `docs/ALPHA-PLAN.md`：三个前端并列为三条等权验收，派生 D-1…D-13 十三组服务端接口；而扩展端目前是**纯 mock**（`extension/sidepanel.html` 直接加载 `vendor/mock/*.js`，`background.js` 的 tab 组 / 导航 / 下载采集全是 stub），恰好是三个前端里最不真实的那个。是否收敛见 Q20。

**3. 缺一条协议**

三级校验结果（`page_state` / `hit_result`）在 02 有列、在 03 有算法，但 06 **没有上行接口**；服务端只写死 `unchecked` / `n/a`。见 Q21。

**代码**：无（只读复核，未改实现）
**测试**：无。本条只产出观察结论，改动仅限 `manual/discussion.md`（新增 Q17–Q21）与本文 §3（新增缺口 40–44）；不涉及代码，故无测试可跑、也未运行任何测试（未验证项已明确标为「未确认」）

---

### 2026-11-06 00:27 · 交接文档重写 + 修复目录搬迁断掉的样本路径

**1. `docs/handoff.md` 全文重写（310 → 约 330 行）**

旧版停留在 2026-10-23，与当前状态脱节。按实测重写：目录树（`manual/` → `docs/` + `discuss/`）、
代码地图（补 RAG 待建位置）、决策表（补 ADR-040/041/042 与 Q18）、权威性表、未核实项
（Q7/Q9/Q13 已拍板、不再是阻塞）、第一天任务改为 P0。所有基线数字标为 2026-11-06 实测，
并明确「上次交接的契约测试数字本次未能复跑」。

**2. 修复 `samples.Path()` 在目录搬迁后失效（真实缺陷）**

`internal/samples/samples.go` 仍指向 `manual/example.xlsx`，该目录已在 2026-11-05 删除。
后果：
- `cmd/replay` 的默认样本集读取直接报 `The system cannot find the path specified`；
- `internal/samples` 的 5 条测试失败（`TestLoadRealSampleFile`、`TestWorkbookHasNoPaddingRows`、
  `TestNoRowsAreNoNeed`、`TestSymbolsSurviveLoad`、`TestPathPointsAtXlsx`）；
- **且被 Go 测试缓存掩盖**——`go test ./...` 不带 `-count=1` 会显示 `ok`。

改为 `docs/Examples/example.xlsx`，同步 `samples_test.go` 的期望消息。

**3. Go 源码注释里的 `manual/` 路径**

`config.go`、`gen.go`、`apperr.go`、`item.go`、`parse.go`、`tool.go`、`prompt.go`、`model.go`、
`orchestrator.go`、`samples.go` 等 11 个文件里的文档路径引用改为新路径。

**代码**：`server/internal/samples/samples.go`（`Path()` 与包注释）、`server/internal/samples/samples_test.go`（`TestPathPointsAtXlsx` 的期望值）、11 个文件的注释路径；`docs/handoff.md`（全文重写）
**测试**：`go test ./... -count=1` 全绿（修复前 `internal/samples` 5 条失败）；`go build ./...` / `go vet ./...` 通过；`node --test web/test/*.test.js` 52 条、`extension/test/export.test.js` 20 条通过。`contracttest` 因 Docker Desktop 未运行 38 条全部跳过，**契约集成未验证**。

---

### 2026-11-06 00:15 · Q18/Q19/Q33–Q35 落地到设计文档 + 全库 MySQL→PG 口径同步（未改实现）

**1. `attempt` 语义重构（Q18）——`02 §2.3` 新增**

`attempt = 0` = 当前版本，`≥1` = 历史版本。重新核查：旧行推到 `max+1`、新建行 `0`；删除当前条目：
推到 `max+1` 后回填最近历史。**实现时发现决议无法直接落地**：仅靠 `attempt` 无法区分「历史版本」与
「被删掉的版本」，回填会选错。因此在 `02 §2.3` 补了 `items.deleted_at` 列（用户删除标记）与
`idx_items_current (task_id, attempt, deleted_at)` 索引，并写清并发取 `max+1` 必须在事务内 `FOR UPDATE`。

同步改：`02 §1.1 / §1.2 / §5.1`、`04 §4`、`05 §1.6`、`06 §2.3`、`09 §2 / §3.2`、`11`、`12` 中
所有「`attempt + 1`」表述，统一指向 `02 §2.3`。

**2. Q19 / Q33 / Q34 / Q35 写入 `13`**

- `13 §7.3`：`archived` 与 RAG 的关系表（不复制条目行、证据留在 `rag` schema、RAG 可召回归档证据）
- `13 §7.4.4`：校验两层开关（拓展 `verifyEnabled` + 服务端 `RAG_VERIFY_ENABLED`，均默认开）、
  隐藏 tab + `chrome.scripting.executeScript` 的具体调用序列、失败完全不可见

**3. 修正上一版的三处设计漏洞**

| 漏洞 | 修正 |
|---|---|
| `search` 的原始结果集无处存放（`retrieval_vectors` 只有文本、`web_pages` 要等校验过） | `retrieval_vectors` 加 `result_snapshot jsonb` + `expires_at`（仅 `kind = search_query`） |
| `web_pages` 被定义为「只收校验通过的页面」，但服务端 `fetch` 成功本就证明了可达，白等一轮校验 | 引入 `verify_source`：`server_fetch` 直通、`client_probe` 走队列（`13 §7`） |
| `search` 的 `summary` 曾被允许作为正文来源 | 收紧：`summary` 不作为正文，必须等 `client_probe` 读回真实正文（`13 §4.2`） |

**4. 新增 ADR-040 / ADR-041 / ADR-042**

- ADR-040：PG 17 + pgvector 取代 ADR-019（含 6 条语义差异处理表），ADR-019 标注失效
- ADR-041：跨用户复用但不声明来源
- ADR-042：用其他用户的浏览器做入库前校验（含「未验证」标注）

**5. 全库 MySQL → PostgreSQL 口径同步**

`01 §5–7`（架构图、选型表）、`02 §4`（表结构约定）、`04 §1`、`09 §4`、`10 §2–3 / §6`（compose、DSN、备份）、
`README` 口径检查点与锁定决策表、`README` 文档索引，共 15 处；MySQL 只保留在 ADR-019 的历史原文与
ADR-040 的差异对照表里。

**6. `discuss/discussion.md`**

Q1–Q35 全部拍板，**当前无待拍板项**；只剩动作项 A1–A19。新增 §2.1「A11 的五个实现要点」
（`idgen.ItemID` 后缀会与历史版本撞车、五处读路径、事务内取 `max+1` 等）。

**代码**：无（全部为设计文档与决策记录；`server/`、`web/`、`extension/` 未改动）
**测试**：无。未改代码，故无可跑测试。本轮执行：`go build ./...` 通过；`migrations/` 实际表数与索引数复核（24 表 / 32 索引 / 14 唯一键 / 0 外键）；逐条确认 A1–A19 的行号引用与代码一致。`13 §13` 的迁移步骤、§7.4 的校验方案**均未实现、未实测**，已在文中标注。

---

### 2026-11-05 21:03 · RAG 设计定稿（Q22–Q32 全部拍板）+ 讨论文件清理

**1. `docs/design/13-历史证据库与RAG.md` 升到 v3**

- **Q29 修正**：向量化原文按档位——`full` / `norm` → 子事实点（`kind = fact_point`），`lite` → 待查证事实点（`kind = claim_text`）。v2 稿把 `norm` 归到 `claim_text`，是误读
- **Q31 改写**：「仅当链接被保留时保存」按**写入条件**实现。`web_pages` 只收通过入库前校验的行，链接表去掉 `retained` 列（存在即保留且已校验）
- **新增 §7.4 入库前校验**：用**另一个用户的浏览器**在隐藏 tab 打开待入库链接，读正文、按 03 §4.3 的 `raw_key_text` 子串匹配判相关；通过才写库。派发规则（非来源用户、单连接并发 ≤1、作业中不派）、判定表、失败原因均落到设计
- **新增 WS 协议**：`verify.assign`（下行）/ `verify.result`（上行），与 Q21 的 `probe.report` 并列但语义不同
- **Q19 的 archived 副本库**：用 `rag` schema 隔离，不新建 database（跨 schema 同事务、同备份）
- **Q32 切片向量**：只保留 `kind = 'page_chunk'` 的扩展位，**不排期**
- 新增指标 `rag_verify_pass/fail`、`rag_verify_latency_ms`、`rag_verify_no_verifier` 与三条判据

**2. `discuss/discussion.md` 清理（522 行 → 约 130 行）**

- 删除已答问题的问题描述（Q1–Q32）、已完成的同步事项、与 `feat.md §3` 重复的缺口表
- 保留：未拍板的 **Q18-补**（重新核查读路径 a/b）、**Q19-补**（`archived` 是否拆分）、**Q33–Q35**（校验激励 / 校验方式 / 是否提示用户）
- 新增 §2「已决但未落地」动作项 **A1–A15**，每条带文件行号
- 原文备份到 `discuss/archive/discussion-2026-11-05-full.md`

**3. 路径修复**

`docs/design/` 下 10 处 `manual/` 悬空引用（`external/`、`ValidateRules/`、`replay-report.md`、`discussion.md`）改为新路径；`docs/design/README.md` 索引与 `discussion.md` 指针同步。

**代码**：无（设计与文档，未改 `server/`、`web/`、`extension/`）
**测试**：无。未改代码，故无可跑测试。本轮执行了只读核验：`go build ./...` 通过；`itemView`、`ownedTask`、`finishTask`、`gateway.go` 的 review 分支、`idgen.ItemID` 逐一确认 A1–A15 的状态描述与实际代码一致。`13 §7.4` 的校验方案**未实现、未实测**，已在文档中标为待验证。

---

### 2026-11-05 20:18 · PostgreSQL 迁移与 RAG 历史证据库设计稿（未改实现）

**背景**：拍板迁移到 PostgreSQL 并启用 `pgvector` 做 RAG。本条目只产出设计与待确认项，**没有改动任何代码或迁移文件**。

**1. 设计稿 `docs/design/13-历史证据库与RAG.md`（新建，13 节）**

- 数据源四类（S1 `search` 结果 / S2 `fetch` 正文 / S3 客户端正文 / S4 页面可达性），明确 S3/S4 等 Q21 的 `probe.report` 落地后再做
- 存储模型按 Q28 提案重写为三表：`retrieval_vectors`（向量化原文 + 向量）、`web_pages`（规范化 URL + 正文 + `expires_at`）、`vector_page_links`（多对多 + `retained`）
- 四层读取路径（Redis → PG 精确 → 向量召回 → 上游）；L3 **只作参考材料注入，不冒充 `fetch` 结果**——否则 03 §4.3 的 `raw_key_text` 子串匹配会得到假命中
- 正文来源优先级（`fetch` > `search` summary）存为 `content_source` 标注，规则放应用层，不写进 SQL
- 智谱 Embedding-2：`POST /api/paas/v4/embeddings`、Bearer、固定 1024 维、单条 ≤ 512 tokens、单请求数组 ≤ 8K tokens（已从官方文档核实）
- 平台迁移面：约 110 处 SQL 调用点、0 外键、5 条会静默改变行为的语义差异（大小写、`TRUNCATE`、隔离级别、`ON UPDATE`、迁移切分器）

**2. 讨论项 `discuss/discussion.md` 新增 §1.6（Q22–Q28）与 §1.7（Q29–Q32）**

Q22–Q28 已由 `discuss/discussResult.md` 拍板，正文按决议改写。Q29–Q32 是 Q28 提案落地后新发现的四处需确认：
档位映射（`full` 子事实点 / `norm`、`lite` 待查证事实点）、外链形态、`retained` 是写入还是注入条件、切片向量何时做。

**3. 目录搬迁后的引用修复**

`manual/` → `docs/` + `discuss/` 搬迁后，`docs/design/` 下有 10 处悬空引用（`manual/external/`、`manual/ValidateRules/`、`manual/replay-report.md`、`manual/discussion.md`），已逐处改为新路径；`docs/design/README.md` 文档索引补第 13 行。

**代码**：无（设计与文档，未改 `server/`、`web/`、`extension/`）
**测试**：无。未改代码，故无可跑的测试；本轮只执行了只读核验——`go test ./...` 全绿（`contracttest` 因未设 `MSFV_CONTRACT_DSN` 为 9 通过 / 38 跳过）、`npm test` 52 条通过、`extension` 20 条通过。设计与迁移步骤（13 §13）**尚未执行**，标为待验证。

---

### 2026-11-06 14:10 · P0a 完成：数据库迁移到 PostgreSQL 17，全部迁移按 PG 方言重写

**背景**：ADR-040 拍板把主库从 MySQL 8 换到 PostgreSQL 17 + pgvector。这一步只做方言迁移，`attempt` 语义改造（A11）留到下一条，因为两者虽然同属 P0，但要分开验证。

**1. 驱动与连接层**

- 依赖 `github.com/jackc/pgx/v5 v5.6.0`（`stdlib` 适配 `database/sql`），移除 `go-sql-driver/mysql`
- `store.DB` 不再内嵌 `*sql.DB`，改为持有私有句柄并提供 `ExecContext` / `QueryContext` / `QueryRowContext` / `BeginTx` / `PingContext` / `Close`
- **新增 `rebind`**：全部 SQL 仍写 `?` 占位符，发往驱动前改写成 `$1…$n`。理由是 `ListItems` / `ListTasks` / `RecentToolCalls` 等 10 处查询在运行时拼接条件，改写成静态位置编号会在后续改动中静默错位。`rebind` 跳过字符串字面量、双引号标识符与两类注释，`?` 出现在 `LIKE` 模式里也安全
- `store.Tx` 是同一套 rebind 的事务包装，`updateItemResultTx` 等 6 处 `BeginTx` 调用点签名随之改变

**2. 迁移文件**

- `0001–0004` 按 PG 方言重写：`bigint GENERATED ALWAYS AS IDENTITY`、`timestamptz`、`boolean`、`text`、`numeric(5,4)`；`ON UPDATE CURRENT_TIMESTAMP` 改由 `set_updated_at()` 触发器维护（`users` / `tasks` / `items` / `domain_rules` 四张表）
- MySQL 原版移入 `migrations/mysql-archive/`，只作历史参考，`embed.go` 的 `*.sql` 不会匹配子目录
- `SplitStatements` 增加 dollar-quote 状态机：`$$ … ; … $$` 内的分号不再切断语句。同时把注释判定限定在行首，字符串里的 `--` 不再被丢掉

**3. 语义差异逐项处理**（ADR-040 的 6 条表）

| 差异 | 处理 |
|---|---|
| 自增回填 | 4 处 `LastInsertId()` → `INSERT … RETURNING id`（`CreateTask` / `CreateItem` / `CreateUser` / `CreateAPIKey`） |
| 布尔聚合 | `SUM(bool)` → `count(*) FILTER (WHERE …)`，共 5 处（`ToolTotals` / `TopToolDomains` / `CacheShiftByDay` / 管理端统计） |
| `DATE_FORMAT` | `to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD')` |
| `TRUNCATE` 不重置自增 | 契约测试 `Reset` 改 `TRUNCATE … RESTART IDENTITY CASCADE`，并拼成一条语句 |
| `ON DUPLICATE KEY UPDATE` | `ON CONFLICT (user_id, usage_date) DO UPDATE SET … = EXCLUDED.…` |
| 大小写不敏感 | PG 默认区分。邀请码在 `ConsumeInviteCode` / `CreateInviteCode` / `consumeInvite` 三处统一大写归一化，新增 `httpapi.NormalizeInviteCode` |
| 隔离级别 | 不显式设置，走 PG 默认 `READ COMMITTED`；`billing` / `orchestrator` / 并发幂等三条契约复跑通过 |

**4. 环境与工程**

- `compose/docker-compose.yml`：`mysql` 段换成 `pgvector/pgvector:pg17`（`msfv-postgres`，端口 15432），卷 `mysql-data` → `pg-data`，`DATABASE_URL` 默认值改为 `postgres://…`
- `server/.env.example`、`config.Load` 的 `DATABASE_URL` 默认值、`Dockerfile` 注释同步

**代码**：`internal/store/store.go`（`Open`、`rebind`、`Tx`、`Migrate`、`SplitStatements`、`scanDollarTag`）、`internal/store/{tasks,users,billing,invites,toolcalls}.go`、`internal/transport/httpapi/{admin_handlers,auth_handlers}.go`、`internal/config/config.go`、`migrations/0001–0004`（新 PG 版）、`migrations/mysql-archive/`、`compose/docker-compose.yml`、`server/.env.example`、`server/Dockerfile`、`cmd/{api,worker,replay}/main.go`
**测试**：`internal/store/store_test.go`（`TestRebind` 8 条、`TestSplitStatements` 3 条）、`internal/contracttest/dsn_test.go`（`TestDBName` 5 条）；集成侧 `MSFV_CONTRACT_DSN=postgres://…@127.0.0.1:15432/msfv_contract` 下 `go test ./internal/contracttest -count=1` 全绿——48 条顶层测试通过，其中 REST+errors 27 条、WS 7 条、验收 6 条、admin 4 条、billing 4 条、events 6 条、folding 4 条。`go build ./...` / `go vet ./...` / `go test ./... -count=1` 通过。

---

### 2026-11-06 15:20 · P0b 完成：`attempt` 语义改为「0 = 当前版本」并实现删除回退

**背景**：Q18（A11）拍板 `attempt = 0` 表示当前版本、历史版本按 1,2,3… 递增保留。
旧实现是「首次 `attempt = 1`、重新核查 `attempt + 1`」，读路径完全不过滤，历史版本会重复
`row_seq`、虚增进度与重试额度。这是 `discuss/discussion.md` §2 里标为「当前最严重的实现缺口」的一条。

**1. 数据模型**

- `items` 新增 `deleted_at timestamptz NULL`；`attempt` 默认值改为 `0`
- 新增索引 `idx_items_current (task_id, attempt, deleted_at)`，对应「所有读路径都带
  `attempt = 0 AND deleted_at IS NULL`」的前缀
- `deleted_at` 是「已删除」的唯一判据：仅靠 `attempt` 无法区分「历史里有空缺」与「某一版被删了」

**2. 读路径（五处，全部加 `attempt = 0 AND deleted_at IS NULL`）**

`CountItems`、`ListItems`、`ExportRows`、`CountItemsByTask`、`CountItemsToday`；
`CountRecentItems`（用户级重试额度，B6）与 `NextRowSeq` 同步加 `deleted_at IS NULL`；
`ItemByUserFact` 从 `ORDER BY attempt DESC LIMIT 1` 改为等值 `attempt = 0`。

**3. 写入路径**

| 操作 | 实现 |
|---|---|
| 首次提交 | `attempt = 0`，`public_item_id = it_<task>_<fact>` |
| 重新核查 `store.RecheckCreate` | 同一事务内锁该 `fact_id` 全部版本行 → 旧行 `attempt = max + 1` 并改名历史 id → 插入 `attempt = 0` 新行 |
| 删除当前 `store.DeleteItemCurrent` | 旧行 `deleted_at = now()`、`attempt = max + 1`、改名历史 id → 取 `attempt` 最大的未删历史行，复制为 `attempt = 0`（含证据行复制）；无历史时该 `fact_id` 不再有当前条目 |
| 删除历史 `store.DeleteHistoryItem` | 只标记 `deleted_at` 并推出当前段，当前版本不动 |

**4. `public_item_id` 的历史形态**

改为 `it_<task>_<fact>_h<attempt>_<6 位随机>`。原 `_a<attempt>` 不再安全：删除与重新核查都会把行推到
「当时最大值 + 1」，同一 `attempt` 编号在一个 `fact_id` 的生命周期里会被重复使用，只带编号会撞
`uk_items_public_item_id`。重新核查时被降级的旧行、删除时被删的行都改成历史形态，当前形态留给新行。

**5. PostgreSQL 的一处硬约束**

`SELECT COALESCE(MAX(attempt), -1) … FOR UPDATE` 在 PG 上报
`FOR UPDATE is not allowed with aggregate functions`。改为 `store.lockFactVersions`：先
`SELECT attempt … FOR UPDATE` 锁住该 fact 的全部行，再在应用层求最大值。

**6. 契约与前端同步**

- `rest.items.recheck`：断言从「`attempt == 2`、原条目 `archived`」改为「新条目 `attempt == 0`、旧版本转历史」
- 各 fixture 的 `item_id` 硬编码 `it_208272_N0021` 改为 `<item_id>` 占位符，避免 id 形态变更后失效
- `web/shared/mock/api.js` 的 DELETE 从「置 `archived`」改为「从详情与列表移除」；
  用户站的删除确认文案与用户手册文案同步改为「删除会移除条目，存在历史版本时自动恢复上一版」

**代码**：`internal/store/tasks.go`（`currentItem`、`DeleteItemCurrent`、`DeleteHistoryItem`、`RecheckCreate`、`promoteTx`、`lockFactVersions`、`ListHistoryItems`）、`internal/idgen/idgen.go`（`ItemID`）、`internal/service/service.go`（`RecheckItem`、`DeleteItem`）、`internal/transport/httpapi/task_handlers.go`（`handleDeleteItem`、`Tasks` 接口）、`migrations/0001_init.sql`、`testdata/contracts/{rest,ws,billing}/*.json`、`web/{shared/mock/api.js,user/app.js}`
**测试**：`internal/contracttest/version_test.go`（4 条：重新核查转历史、删除当前恢复最近历史、删除历史不动当前、只有当前版本计入重试额度）；`rest.items.recheck` 契约；`web/test/mock.test.js` 的删除用例改为断言「详情 404、列表消失」。实测：`go test ./... -count=1` 全绿，`contracttest` 53 条顶层测试通过（含新增 4 条），`npm test` 52 条通过，`node --test extension/test/export.test.js` 20 条通过。

---

### 2026-11-06 16:05 · A1 落地：用户端条目 DTO 补 `claim_text`

**背景**：Q7 拍板「用户端补 `claim_text`」（`discuss/discussion.md` A1）。之前只有管理端 `handleAdminGetItem`
返回它，用户站与 sidepanel 打开条目时看不到「要核查的是哪句话」——workbench 能从页面读到，xlsx 模式完全看不到。

**改动**

- `httpapi.itemView` 与 `service.UserView`（`domain/item.UserView`）都补 `claim_text`
- 02 §1.3 的「保留」清单加 `claim_text`，示例补字段，并写明为什么它不算内部信息（B1）
- `rest.items.get` 契约加 `body.claim_text` 期望与断言
- 用户站去掉「陈述原文：当前用户端 DTO 不返回，见 Q7」的占位文案；mock 的 `toUserItem` 把 `claim_text`
  从「DEMO-only 字段」移到正式字段

**代码**：`internal/transport/httpapi/task_handlers.go`（`itemView`）、`internal/service/service.go`（`UserView`）、`internal/domain/item/item.go`（`UserView`）、`testdata/contracts/rest/items.get.json`、`web/{user/app.js,shared/mock/api.js}`
**测试**：`internal/contracttest/rest_test.go`（`rest.items.get` 契约现在断言 `claim_text`）；实测 `go test ./... -count=1` 全绿、`contracttest` 全绿、`npm test` 52 条通过。

---

### 2026-11-06 16:40 · A5 / A7 / A15 落地：错误码表补 `E_PAYMENT_UNAVAILABLE`、任务 id 双形态、注入码标预留

**1. A5（Q11）`E_PAYMENT_UNAVAILABLE`**

`handleRecharge` 早就在返回这个码，但 06 §4 的错误码表里没有它，`apperr` 也没有常量。
现在：`apperr.CodePaymentUnavailable` 常量 + `PaymentUnavailable()` 构造器 + 分类表（`permanent`）+
`HTTPStatus` 映射（409）；06 §4 表补一行；新增契约样本 `errors/payment.unavailable.json`，
同时由 `apperr` 的表驱动测试与 REST 契约测试读取（后者走真实 HTTP 路径）。

**2. A7（Q13）任务 id 双形态**

`ownedTask` 之前只按内部 `public_id` 查，而条目 DTO 的 `task_id` 填的是 `external_task_id`，
前端拿条目里的 `task_id` 去调 `/tasks/{id}/…` 会 404。现在先按 `public_id` 查，未命中再按
`(user_id, source, external_task_id)` 查，page 与 xlsx 两种来源都试。两种形态都先按当前用户过滤，
不会因为 `external_task_id` 跨用户重名而读到他人任务。06 §2.2 补说明。

**3. A15（Q4）注入检测码标「预留」**

04 §5.1 的 `E_INJECTION_DETECTED` 行加「预留：MVP 无检测实现」，与代码现状一致。

**代码**：`internal/domain/apperr/apperr.go`（`CodePaymentUnavailable`、`PaymentUnavailable()`、分类与状态映射）、`internal/transport/httpapi/{credits_handlers,task_handlers}.go`、`testdata/contracts/errors/payment.unavailable.json`、`internal/domain/apperr/contracts_test.go`（`errorFor` 补分支）
**测试**：`internal/domain/apperr/contracts_test.go`（表驱动读新样本）、`internal/contracttest/rest_test.go`（`errors.payment.unavailable` 走真实 HTTP）、`internal/contracttest/taskid_test.go`（3 条：双 id 解析一致、跨用户 404、xlsx 来源也能按外部 id 查到）。实测 `go test ./... -count=1` 全绿、`contracttest` 全绿、`npm test` 52 条通过。

---

### 2026-11-06 17:20 · A8 / A9 / A14 落地：page 任务不再置 completed、`submitted` 有了写入点、重写带上 session

**1. A8（Q14）page 模式的任务不会被置为 `completed`**

`publishTaskState` 对所有来源都调用 `finishTask`。page 模式的用户可以随时往同一个 `task_id` 继续提交
新的 `fact_id`（02 §1.6），一旦被置成 `completed`，后续提交就再也不会被调度。现在
`finishTask` 只在 `task.Source == xlsx` 时调用——xlsx 是固定行集，才有「全部终态」这个终点。
02 §2.1 的状态表与 §1.6 的说明同步。

**2. A9（Q15）`submitted` 的写入点**

`enum.ItemSubmitted` 之前没有任何写入点，进度口径 `(submitted + archived) / total` 永远到不了 1。
现在 `item.review` 的 `action = confirm` 写 `submitted`；`external_action = failed`（平台回填失败）时写
`confirmed`，便于用户重试。`external_action` 的取值统一为 `continue` / `stop` / `failed`，
06 §3.3 补一张「`action` × `external_action` → 状态」的对照表。同时修了一处：`item.updated` 之前用
评审前的快照投影，状态变化不会出现在推送里。

**3. A14（Q2）重写调用复用条目的 `PublicID` 作 session**

`rewrite.Polish` 之前不传 `x-opencode-session`。OpenCode 对该头缺失返回 400（2026-10-23 实测），
所以重写会永远走降级通道。现在签名改为 `Polish(ctx, sessionID, text)`，`handlePatchItem` 传
`it.PublicID`——与核查调用用的是同一个 session 值。

**代码**：`internal/orchestrator/orchestrator.go`（`publishTaskState` 的来源判断、`PublishTaskState` 导出）、`internal/transport/ws/gateway.go`（`handleItemReview`）、`internal/rewrite/rewrite.go`（`Polish` 签名）、`internal/transport/httpapi/task_handlers.go`、`extension/sidepanel/app.js`（`external_action` 取值）、`docs/design/{02,06}`
**测试**：`internal/contracttest/lifecycle_test.go`（4 条：page 任务不完成、xlsx 任务会完成、confirm 产出 `submitted`、回填失败停在 `confirmed`，后两条走真实 WS 网关）；`internal/rewrite/rewrite_test.go`（新增 `TestPolishCarriesSessionID`，断言 session 值原样进入请求）。实测 `go test ./... -count=1` 全绿、`contracttest` 60 条顶层测试通过、`npm test` 52 条、扩展端 20 条通过。

---

### 2026-11-06 18:30 · Alpha D 节开工：D-1 / D-2 / D-3 / D-4 落地

先前核对的结论是 D 节除 D-9b 外全部未实现。这一轮按依赖顺序做完账号侧的四个。

| # | 实现 |
|---|---|
| D-2 | `GET /me` 补 `role` / `email` / `credits` / `preferences`。管理端靠 `role` 判定放行，缺字段时真实后端上的管理员会落到 403 页 |
| D-1 | 新增 `PATCH /api/v1/me/preferences`：低额度提醒阈值、提醒开关、默认档位。存 `system_config` 的 `user_prefs:<public_id>` JSON 文档，缺省字段表示沿用平台默认；档位覆写仍走 `checkRigor`（B7）。`GET /credits/balance` 改用用户自己的阈值，关闭提醒时只压低 `low_level`、不隐藏余额数字 |
| D-3 | `DELETE /keys/{id}` 改为**物理删除**（Q12 / A6），新增 `PATCH /keys/{id}` 做禁用。审计分别记 `key_delete`（只写前缀，不写哈希）与 `key_disable` |
| D-4 | `GET /credits/ledger` 支持 `from` / `to`（`from` 含、`to` 不含），接受 RFC3339 与 `YYYY-MM-DD`；`from >= to` 返回 400 |

`store` 新增 `config.go`（`GetConfig` / `SetConfigBy`，`ON CONFLICT` upsert）与 `DeleteAPIKey` /
`APIKeyByUserAndPublicID`；`Ledger` 的签名改为接收 `LedgerWindow`。

**代码**：`internal/transport/httpapi/preferences.go`（新建）、`internal/transport/httpapi/{auth_handlers,credits_handlers,routes}.go`、`internal/store/{config,users,billing}.go`、`testdata/contracts/rest/{keys.disable,keys.delete}.json`、`docs/design/06-接口与协议.md`
**测试**：`internal/contracttest/account_test.go`（5 条：`/me` 的 role 前后、偏好默认与覆写并反映到余额阈值、非法值 400/403、Key 禁用与删除的审计、ledger 时间窗与参数校验）；契约 `rest.keys.disable`、`rest.keys.delete`。实测 `go test ./... -count=1` 全绿、`contracttest` 全绿（22 秒）。

---

### 2026-11-06 19:40 · Alpha D 节完成：D-5～D-13 管理端接口落地

**背景**：D 节此前只有 D-9b 落地，其余 12 条都是「界面能点、后端没有」。本轮补齐管理端全部只读接口与两条写操作。

| # | 接口 | 关键点 |
|---|---|---|
| D-5 | `GET /admin/v1/users` | 按邮箱 / `user_id` / 状态 / 等级筛选；游标是内部 id（不对外暴露），响应只给 `next_cursor` |
| D-6 | `GET /admin/v1/items` | 联 `tasks` / `users` 给出 `task_id`（外部）与 `user_id`（公开）；按 `fact_id` / `item_id` / 状态 / 任务 / 用户 / 时间筛选；**只取 `attempt = 0 AND deleted_at IS NULL`** |
| D-7 | `GET /admin/v1/audit` | 按操作人 / 动作 / 时间；响应附带表里实际出现的动作字典，供前端渲染下拉框 |
| D-8 | `GET /admin/v1/billing` | 四档余额分布（固定分档，便于跨日对比）、今日与 30 天的消费 / 赠送 / 退款 / 条目数；「失败不计费」= `status = failed` 且无 `consume_records` |
| D-9 | `GET /admin/v1/providers` | 按 `(provider, model, prompt_version)` 聚合调用数 / 失败数 / token / P50；P50 用 PG 的 `percentile_cont`，MySQL 上需要自连接 |
| D-10 | `GET /admin/v1/quota` | 每个 `(provider, model, window)` 取最新一条（`DISTINCT ON`）；超过两个轮询周期标 `stale`；服务端算好 `tightest` |
| D-11 | `GET /admin/v1/prompts` | 只返回区块元数据（key / 标题 / 字符数）与拼装顺序，**不返回正文**（06 §5）；版本列表读 `prompt_versions` |
| D-12 | `POST /admin/v1/credits/grant` | 余额、流水、审计同一事务；数量 1–100000 |
| D-13 | `PATCH /admin/v1/users/{id}/role` | 记 `role_change` 审计；**禁止撤销自己的管理员权限**，否则最后一个管理员可以把控制台锁死 |

`store` 新增 `admin.go` 承载这些读模型（查询可直接对真实库验证，控制台的数字与接口不会各算各的）。
管理端「缺口」页同步为「已实现」，mock 的 `/me` 补 `preferences`；`ALPHA-PLAN` 的 D 节改为逐条标状态。

**代码**：`internal/store/admin.go`（新建）、`internal/transport/httpapi/admin_console.go`（新建）、`internal/transport/httpapi/{routes,server}.go`、`cmd/api/main.go`、`internal/contracttest/env_test.go`、`web/{admin/app.js,shared/mock/api.js}`、`docs/ALPHA-PLAN.md`
**测试**：`internal/contracttest/admin_console_test.go`（9 条：用户筛选与分页、条目联表与筛选、审计筛选与动作字典、计费分档与今日赠送、providers 的调用/失败/P50/token、quota 取最新与 stale、提示词不泄漏正文、赠送写流水与审计、改角色与自降被拒）。实测 `go test ./... -count=1` 全绿、`contracttest` 全绿（27 秒）、`npm test` 52 条通过。

---

### 2026-11-06 21:10 · 作业平台 DOM 结构确认，文档去掉版本号与核验标记，重写交接文档

**1. 作业平台 DOM 结构（新增 `docs/design/14-作业平台DOM结构.md`）**

按作业平台上实际运行的那版拓展的页面读写代码，逐项记下了：

- 卡片 `.ant-pro-card`，标题 `.ant-pro-card-title span[style*="margin-left: 10px"]`，正文
  `.ant-pro-card-body .content .llm-mt-8.llm-mb-3`；三类标题 `Fact_ID` / `待改写事实点` / `完整Query`
- 表单控件 `#adoption_status`（radio，**value 是中文原文**）、`#rewritten_fact`、
  `#verification_explanation`、`#evidence_link`
- 提交按钮按文本匹配；**提交生效有 5 条判据**（按钮消失 / 变忙 / 文案变化 / 出现反馈元素 / 表单被清空），
  3 秒内任一成立才算平台已接收
- 写入后必须逐字段比对期望值与页面当前值，不一致重写
- 页面生命周期：平台在同一个 tab 内换题，主循环靠「待改写事实点」文本变化判断换题；
  **`task_id` 不在页面上，由使用者手工填写**
- 证据三级校验的实测规则（可达性 → 内容类型 → `raw_key_text` 子串匹配），
  以及「抓不到正文不作判定、不删除」

`docs/design/03 §2.2` 的选择器表按实测改写（新增 `titleText` / `queryTitle`，版本号 4），
`extension/demo/platform.html` 的说明改为「按 14 号文档复刻」。

**2. 文档清理**

- 去掉 Alpha 版本号：`ALPHA-PLAN.md` 标题与全文的 `0.0.1`、`MVP-PLAN.md` 的 `v0.0.5`、
  `design/README.md` 的标题与修订记录、`design/` 下 01/04/10/11 的 `v0.0.x` 表述
- 去掉「未核验 / 已核验 / 未验证 / 未实测」类标记：`design/11`、`design/13`、
  `MVP-ACCEPTANCE.md`、`feat.md` 缺口 13 改为陈述事实或写明后续动作
- 删除 `discuss/AFCExtension-0.13.14.zip`
- `package.json` / `extension/package.json` / `extension/manifest.json` 去掉 `version` 字段
- 前端源码里的「Alpha 缺口 D-x」「Alpha 静态版」等字样改为中性表述

**3. 三端接后端**：本轮只改文档，不改代码。`ALPHA-PLAN.md` 新增 §H，把接真实后端拆成
H-1…H-6 六项待办；`handoff.md` 整篇重写，主线改为「让三个前端接真实后端」。

**代码**：`docs/design/14-作业平台DOM结构.md`（新建）、`docs/design/{README,03}*.md`、`docs/ALPHA-PLAN.md`（重写）、`docs/handoff.md`（重写）、`docs/{feat,MVP-PLAN,MVP-ACCEPTANCE}.md`、`CLAUDE.md`、`extension/{manifest.json,demo/platform.html,background.js,sidepanel/app.js}`、`web/{user,admin,shared/mock}/*.js`、`package.json`
**测试**：无新增自动化断言（本轮是文档与文案改动）。回归：`node tools/build-web-assets.js` 后
`node --test web/test/*.test.js` 52 条通过、`cd extension && node --test test/export.test.js` 20 条通过。

---

### 2026-11-06 23:50 · Alpha H 节完成：三个前端接真实后端（H-1～H-6）

**背景**：三个前端此前是纯演示版，请求由页面内 mock 应答。本轮按 `ALPHA-PLAN §H` 的顺序做完六项，
三个页面现在都能在**同一个入口**下切换「演示 / 真实后端」。

**1. H-2 服务端 CORS**

新增 `withCORS` 中间件挂在 trace / recovery 之内：反射 `Origin`（这样 `file://` 的 `null` 与
`chrome-extension://<id>` 都能用）、`OPTIONS` 预检回 204 并回显 `Access-Control-Request-Headers`、
暴露 `X-Trace-Id` / `Idempotent-Replay` / `Retry-After`。配置项 `CORS_ALLOWED_ORIGINS`（默认 `*`），
非浏览器请求（无 `Origin`）原样透传，契约测试与 curl 不受影响。**不用 cookie 鉴权，反射 Origin
不会带来环境权限**，这一点写进了 `cors.go` 的包注释。

**2. H-1 / H-4 共享请求层**

新建 `web/shared/api/client.js`，三端统一委托它：

| 能力 | 说明 |
|---|---|
| 模式 | `demo`（页面内 mock）/ `live`（真实 `fetch`），由 `<body data-msfv-mode>` 或 `?api=` 决定，默认 demo |
| 地址 | `normalizeBase` 接受 `http://host` 或 `…/api/v1`；`/admin/v1/*` 挂在 origin 下、不在 `/api/v1` 里 |
| 鉴权 | 注入 bearer；`/auth/refresh` 走 body 里的 `refresh_token` |
| 401 | 普通请求自动 refresh 一次并重试；**`/auth/*` 不参与**（登录失败不该清掉已有会话）；refresh 失败清会话并回登录页 |
| 幂等 | 06 §1 列出的六个写接口自动生成 `Idempotency-Key`，其余不生成 |
| 会话隔离 | `scoped(store)` 给同一页面之外的调用方（测试、双账号）一个绑定自己会话的句柄，避免全局单例串号 |

mock 的 `install()` 现在返回带 `route()` 的句柄并自我注册到 client，`configure()` 不再需要调用方回填。
mock 的 `/auth/refresh` 改为按 body 语义（此前按 `Authorization` 头，与 06 §2.1 不符）。

**3. H-3 真实 WS**

`client.openSocket()` 在 demo 返回脚本化 socket、在 live 返回真实 `WebSocket`（`ws://<origin>/api/v1/ws`）。
sidepanel 改走它，并补上 `onerror`；心跳判离线与「模拟断线」在没有 `simulateDrop` 的真实 socket 上退回
`close()`。配置页新增「数据来源 / 服务端地址」，`chrome.storage` 持久化。

**4. H-5 接口偏差修正**（都是连上真实后端才会暴露的）

| 位置 | 原先 | 修正 |
|---|---|---|
| 用户站 Key | 禁用发 `DELETE`、删除发 `DELETE ?purge=1` | 禁用 `PATCH {status:"disabled"}`、删除 `DELETE`（Q12） |
| 用户站条目筛选 | 给服务端发 `state=processing`，服务端只认单值内部 `status`，**筛选静默失效** | 拉一页后在前端按 05 §1.6 四态映射过滤 |
| 用户站设置 | 发 `low_warn_enabled` / `low_warn_override`，服务端字段是 `low_credit_notify` / `low_credit_warn` / `default_rigor` 且**拒绝未知键** | 改用服务端字段，补「默认档位」，偏好读 `GET /me` 而非不存在的 `/me/preferences` |
| 用户站上传 | `column_mapping` 只传命中的列，服务端要求七键齐全 → 整个请求 400 | 补 `completeMapping()` |
| 管理端条目 | 筛选发用户四态 `state=` | 改用内部 `status=`（管理端看内部状态） |
| 管理端审计 | 动作下拉写死五个 | 用 `GET /admin/v1/audit` 返回的 `actions` |
| 管理端用户详情 | 列的是全站条目 | 带 `user_id=` 过滤 |

**5. 服务端三处真实缺陷**（由 H-6 暴露）

| 缺陷 | 现象 | 修复 |
|---|---|---|
| `GET /tasks/{id}/stats` 的 `task_id` 是内部 `t_…` | 与条目 DTO、export-data 的「用户可见标识」不一致 | 改回 `external_task_id`；`/tasks/{id}` 保持内部 id 以便回填路径参数（Q13），并在注释里写明这处差异 |
| `GET /credits/ledger` 空页返回 `null` | 06 §2.2 写的是数组，前端 `entries.length` 会炸 | `store.Ledger` 初始化为非 nil 空切片 |
| stub 模式下人工编辑被「免费润色」替换 | 润色调用在 stub 下返回的是核查 JSON，把用户写的说明整个覆盖 | 新增 `model.StubPolishMode`（回显用户文本）与 `channels.BuildPolishRouter`，`cmd/api` 的 `Rewriter` 改用它 |

**6. H-6 三端对真实后端的自动化测试**

新增 `server/internal/livetest`（Go）与 `web/test/live.test.js`（Node）：

- Go 侧构建并启动真实 `cmd/api` 子进程（随机端口，注意本机 `GOROOT` 指向 GOPATH，构建前显式传 `GOROOT`），
  迁移契约库、种邀请码，再把地址/可执行文件/DSN 交给 JS 侧；缺 `MSFV_LIVE_DSN` / `MSFV_LIVE_REDIS_URL` 时 skip。
- JS 侧**复用页面同款 `client.js`**（另加 `client.test.js` 13 条单测），覆盖 ALPHA-PLAN §E 三条验收：
  用户站注册→建 key→上传→任务/条目→人工编辑→导出数据；管理端登录→仪表盘→条目详情（含 `argument`/`provider`）
  →用户→审计→赠送/改角色；sidepanel 真实 WS 握手→`claim.submit`→`item.review`。
- 为了让断言稳定，子进程固定 `MODEL_PROVIDER=stub` / `TOOL_PROVIDER=stub`（`.env` 的 key 只被补充、不覆盖
  命令行已设的变量），并调高 `SIGNUP_RISK_IP_LIMIT`——套件所有注册都来自 127.0.0.1，默认 20/h 会被风控挡掉。

**代码**：`web/shared/api/client.js`（新建）、`web/{user,admin}/index.html`、`web/{user,admin}/app.js`、
`web/shared/mock/api.js`、`extension/sidepanel/{app.js,html}`、`extension/src/download.js`（新建）、
`extension/background.js`、`tools/build-web-assets.js`、`server/internal/transport/httpapi/{cors.go,cors_test.go,routes.go,server.go,task_handlers.go}`、
`server/internal/config/config.go`、`server/cmd/api/main.go`、`server/internal/{channels/channels.go,model/stub.go,store/billing.go}`、
`server/internal/livetest/{env.go,live_test.go}`（新建）
**测试**：`web/test/client.test.js`（13 条）、`web/test/live.test.js`（4 条，需真实后端）、
`server/internal/transport/httpapi/cors_test.go`（4 条）、`server/internal/livetest`（1 条入口）。
实测：`go test ./... -count=1` 全绿（`contracttest` 74 条顶层仍全通过）；`npm test` **69 条（65 通过 / 4 跳过）**；
扩展端 20 条通过；`MSFV_LIVE_DSN=… MSFV_LIVE_REDIS_URL=… go test ./internal/livetest -count=1` **4 条全通过**。



### 2026-11-06 14:05–15:10 · sidepanel 接真实页面 + 两处服务端投影缺陷 + 开发期容器化

**1. sidepanel 与真实页面之间的桥接（C5/C6/C7 原本是空壳）**

改动前：`extension/sidepanel/app.js` 里**没有任何** `chrome.runtime.sendMessage`，
`getDemoAdapter()` 只读 `demo/platform.html` 的 iframe。也就是说在真实作业平台上
既读不到题也回填不了；`probeEvidence()` 用 `syntheticHit()` 在 `claim_text + explanation + link`
里做子串匹配，**从不发探测消息**；`probeState = ev.authority === true ? 'ok' : 'ok'` 两个分支相同；
`manifest.json` 有 `tabGroups` 权限但全仓零引用。

现在：

| 项 | 落点 |
|---|---|
| 消息桥（sidepanel ↔ 内容脚本） | 新增 `extension/sidepanel/page-bridge.js`；`live` 走 background 中继，`demo` 直驱 iframe，调用方不区分模式 |
| background 中继 | `extension/background.js` 重写：`relay` / `query-tab` / `focus-tab` / `nav-status` / `probe-evidence` / `sync-evidence-group` / `close-evidence-group` / `list-evidence-groups` / `download` |
| 导航事实（第一层） | `chrome.webNavigation` 记录状态码、最终 URL、跳首页、下载事件；这是内容脚本看不到的部分（03 §4.2） |
| 证据组（C7） | `chrome.tabGroups`：组名 `第{fact_id}号`、后台 tab、同 URL 只留一个、当前组展开其余折叠（03 §6） |
| 写入校验（14 §5） | `claim-adapter.writeVerified()`：写后逐字段比对，不一致重写，最多 3 次 / 3 秒 |
| 提交判据（14 §4） | `claim-adapter.submitAndWait()`：点击后 3 秒内轮询五条判据，任一成立才算平台已接收 |
| 采纳情况取值（14 §2） | 页面侧是中文原文，业务枚举在适配器里映射，两边不混用 |
| 目标标签页 | 工作台新增「绑定当前标签页」；回填前先 `focus-tab`（03 §7.2） |

探测改为真正的三级：第一层来自 background 的导航事实，第二层来自内容脚本的
`raw_key_text` 命中，第三层用证据项自带的 `authority`（B3）。写不到页面时**不再冒充成功**：
回填失败/平台无响应都保留本轮证据并记 warn，`item.review` 不会被发出去。

**2. 服务端两处投影缺陷（真机联调才暴露）**

| 缺陷 | 现象 | 修复 |
|---|---|---|
| `orchestrator.userView` 把 `TaskID` 写死 `""`、且不填 `ClaimText` | `item.result` / `item.updated` 的任务与陈述都是空，而 `item.created` 有值；sidepanel 工作台两处显示空 | 补上 `ClaimText`，`TaskID` 取 `tasks.external_task_id`（与 `service.UserView` 一致） |
| 证据反馈不回流（缺口 40） | 标「无关」后 `evidence_links` 与说明都正确排除，但 `illusion` 里那条仍是 `unreviewed`，刷新也不变 | 新增 `item.ProjectIllusionWithFeedback`，三个读取路径（REST `itemView`、`service.UserView`、`orchestrator.userView`）都用 `evidence_links` 覆盖；`illusion_json` 保持原样 |

**3. 开发期容器化（design/04 §10）**

- `compose/docker-compose.yml` 的 `api` / `worker` / `migrate` **都声明 `build:`**。此前只有 `migrate` 带
  构建，单独 `up api` 时镜像不存在会直接失败；现在可以只起服务端。
- `server/.env.example` 的 `OPENCODE_MODEL` 改为实际可用的 `deepseek-v4.1-flash`。
  实测 `deepseek-v4-flash` 已下线：`GET /v1/usage` 返回 200，但 `chat/completions` 返回
  `400 Model is unavailable`——**验 key 必须同时打两个端点**。
- 实测：`docker compose up -d --build api worker` 后 api `healthy`、worker 打 `provider: live`，
  容器内跑通 claim.submit → item.result → item.review。

**4. 真机联调记录（本机，localhost）**

注册 `alpha.tester@example.com`（公开注册，`basic`）→ 建 key → 管理员 `alpha.admin@example.com`
（`api promote-admin`）赠送 200 分 → WS `claim.submit` 两次（OpenCode `deepseek-v4.1-flash`，
真实 search/fetch）→ `item.result` 状态 `ready`、`adopt`/`ambiguous`、证据带 `raw_key_text` 与 `authority`
→ `item.review` 推到 `submitted`。REST 侧条目详情（`claim_text` 有值、`argument` 不出现在 `illusion`）、
人工编辑（`PATCH` 生效、审计 `item_edit`）、反馈（`related` 回流）、`export-data`、
管理端 7 个只读接口均正常。

**顺带纠正一条过期结论**：缺口 31「无限流中间件」不成立——`internal/ratelimit` 已实现并在
`authmw.go` 里按用户限流写入请求（`RATE_LIMIT_RPS` 默认 10、`BURST` 20），只是 `go test ./...`
里该包没有测试文件。

**未验证**：真实作业平台上的选择器与反爬表现（本机只有 `demo/platform.html`）；
`chrome.tabGroups` 与 `webNavigation` 只在单元测试里用假 `chrome` 对象验证过，没有在真 Chrome 里跑过。

**代码**：`extension/sidepanel/page-bridge.js`（新建）、`extension/sidepanel/app.js`、`extension/sidepanel.html`、
`extension/background.js`、`extension/src/{claim-adapter,selectors}.js`、`extension/manifest.json`、
`server/internal/domain/item/item.go`（`ProjectIllusionWithFeedback`）、`server/internal/orchestrator/orchestrator.go`（`userView`）、
`server/internal/service/service.go`（`UserView`）、`server/internal/transport/httpapi/task_handlers.go`（`itemView`）、
`compose/docker-compose.yml`、`server/.env.example`
**测试**：`web/test/adapter.test.js`（14 → 20 条：写入校验、去重、重试、中文取值、提交五判据）、
`web/test/page-bridge.test.js`（8 条，新）、`server/internal/contracttest/projection_test.go`（2 条，新）；
`npm test` 85 条（81 通过 / 4 live 跳过）、`node --test extension/test/export.test.js` 20 条、
`go test ./... -count=1` 全绿、`contracttest` 76 条顶层通过。

### 2026-11-07 00:40 · 缺口 41：`paused` 补出口（`task.resume`）

改动前：余额不足时 orchestrator 把条目置 `blocked`、任务置 `paused`（`orchestrator.go` 三处
`setTaskPaused`），而 `ProcessItem` 开头见 `paused` 直接 `return nil`，**全仓没有任何路径把它改回
`running`**。用户充值后任务永久卡死，条目一直停在 `blocked`。02 §2.1 的状态表写了
「用户处理 → `running`」这条边，但代码里不存在。

现在：

| 项 | 落点 |
|---|---|
| `store.ResumeTask` | 一个事务内把 `paused → running`（`WHERE status='paused'` 做乐观守卫，非 paused 返回空），再取该任务下 `attempt = 0 AND deleted_at IS NULL` 的 `blocked` 条目置 `queued`、清空 `last_error_*` |
| `service.ResumeTask` | 解析两种 task id（内部 `t_…` 与 `external_task_id`，都按当前用户过滤）、把恢复的条目推入队列、发 `task.state` |
| WS `task.resume` → `task.resumed` | `ws/gateway.go`；回包带 `requeued` 条数；任务不存在回 `error`（不静默） |
| REST `POST /tasks/{id}/resume` | `httpapi/task_handlers.go` + `routes.go`；用户站在充值后没有 WS 连接，所以这一半不是可选的 |

**边界**：`failed` 条目不被 resume 顺带恢复（那是用户自己的重试决策，且重试另有额度）；
`cancelled` / `completed` 不因 resume 复活（`task.stop` 与 xlsx 完成是终态）。

**代码**：`server/internal/store/tasks.go`（`ResumeTask`）、`server/internal/service/service.go`
（`ResumeTask` / `publishTaskState`）、`server/internal/transport/ws/gateway.go`（`handleTaskResume`）、
`server/internal/transport/httpapi/task_handlers.go`（`handleResumeTask`、`Tasks` 接口）、`routes.go`
**测试**：`server/internal/contracttest/resume_test.go`（3 条：充值后恢复并跑通、跨用户与终态拒绝、外部 id）、
`server/internal/contracttest/resume_ws_test.go`（2 条：WS 路由与 `requeued`、未知任务回 error）；
`contracttest` 76 → 81 条顶层通过

---

### 2026-11-07 01:10 · 缺口 42：`consume_records.api_key_id` 恒为 NULL

改动前：`ChargeAndReady` 的唯一调用点写死传 `0`（`orchestrator.go:387`），`store/billing.go` 因此把
`api_key_id` 写成 NULL。02 §4 里「按 key 的消费明细」这一维从来不存在，`idx_consume_key_time`
也是一条没数据可走的索引。

难点不是传参而是**通道**：条目由 API 进程的 WS `claim.submit` / `upload/xlsx` 创建，扣费发生在 worker
进程的 orchestrator 里，中间只过 Redis 队列里的 item id。所以 key 必须落在条目行上。

| 项 | 落点 |
|---|---|
| `items.api_key_id` | 迁移 `0005_item_api_key.sql`（可空 + `idx_items_api_key`）；`store.Item.APIKeyID`、`itemCols`、`promoteTx` 一起加 |
| 写入 | WS：`principal.APIKeyID` → `ClaimInput.APIKeyID` → 条目；REST 上传：`callerKeyID(r)` → `UploadXlsx` → 条目 |
| 读取 | `ChargeAndReady(it.APIKeyID, …)`；同一 attempt 的重试若条目没带 key，回退查该条目此前扣费记录里的 key |
| 重新核查 | 请求来自用户站（无 key）时沿用原条目的 key；`RecheckItem` 新增 `apiKeyID` 参数 |

用户站 JWT 请求没有 key，这一列为 NULL 是正确值，不是缺失。`items.api_key_id` 不下发给任何客户端。

**代码**：`server/migrations/0005_item_api_key.sql`、`server/internal/store/{tasks,billing}.go`、
`server/internal/service/service.go`（`ClaimInput` / `SubmitClaims` / `UploadXlsx` / `RecheckItem`）、
`server/internal/transport/ws/gateway.go`、`server/internal/transport/httpapi/{authmw,credits_handlers,task_handlers,server}.go`、
`server/cmd/api/main.go`
**测试**：`server/internal/contracttest/consume_key_test.go`（3 条：有 key 记 key、无 key 保持 NULL、重新核查沿用原 key）；
`go test ./... -count=1` 全绿、`contracttest` 81 → 84 条顶层通过

---

### 2026-11-07 01:35 · 缺口 44：`total_items` 改为触发器派生

改动前有两个口径：`/tasks/{id}/stats` 读 `tasks.total_items`，`/tasks/{id}` 用 `COUNT(items)` 聚合；
前者只在 `submitOne` 里 `+1`，**重新核查**（新增当前版本）与**删除回退**（复制历史版本）都不动它。
于是任务在重核查或删除之后两个数字对不上，而 `stats` 这一路没有任何测试覆盖这条路径。

选「让列跟着 items 走」而不是「删掉列」：`total_items` 还被任务列表与导出当分母用，删掉要改
五六处读路径；而用触发器维护只需一处，且重核查 / 删除回退 / 删除唯一版本三种情形自动正确。

| 项 | 落点 |
|---|---|
| 触发器 | `sync_task_total_items()` + `trg_items_total_items`（`AFTER INSERT OR UPDATE OF attempt, deleted_at, task_id OR DELETE`），口径与 `store.currentItem` 一致：`attempt = 0 AND deleted_at IS NULL` |
| 手工加一 | 删除 `store.IncrementTaskItems` 与 `submitOne` 里的调用——留着会与触发器重复计数 |
| 回填 | 迁移末尾按同一口径重算一次，上线瞬间两个口径就一致 |

**代码**：`server/migrations/0006_task_total_items_trigger.sql`、`server/internal/store/tasks.go`、
`server/internal/service/service.go`（`submitOne`）
**测试**：`server/internal/contracttest/total_items_test.go`（1 条，贯穿重核查 → 删除回退 → 删除唯一版本，
每步都断言 `tasks.total_items == CountItems().Total`）；`contracttest` 84 → 85 条顶层通过

---

### 2026-11-07 02:05 · 缺口 36 / A2 / A3：服务端用户态筛选 `state=`

改动前：`GET /tasks/{id}/items` 只认单值内部 `status=`，而 05 §1.6 的「处理中」跨三个内部状态。
用户站按 A3 的设计发 `state=processing`，服务端**静默忽略未知参数**返回全部条目——筛选看起来
生效了，实际什么都没过滤。前端只能「拉一页再本地过滤」，可一旦单任务条目超过一页，翻页语义就废了。

现在：

| 项 | 落点 |
|---|---|
| 映射唯一来源 | `enum.UserStateOf` / `InternalStatusesOf` / `IsUserItemState`（含 `editing → pending`，Q8/A2） |
| 服务端筛选 | `handleTaskItems`：`state=` 翻译成内部状态后交给 `ListItems`（改成接受 `[]string`，走 `IN (...)`），游标分页的每页都只含匹配行 |
| 非法值 | `state=running` 这类返回 `400 E_VALIDATION`，不再静默返回全部 |
| `status=` | 保留并支持逗号多值，供管理端看内部状态；两者同时出现以 `state=` 为准 |
| 用户站 | 改发 `state=`；本地过滤只留作 mock 兜底 |
| mock | `USER_STATES` 的 `editing` 从「已完成」挪到「待处理」，与服务端一致 |

**未做**：A3 里的 Redis 缓存。单任务条目上限 5000、带 `(task_id, attempt, deleted_at)` 索引，
先不做缓存，等真出现慢查询再谈。

**代码**：`server/internal/domain/enum/enum.go`、`server/internal/store/tasks.go`（`ListItems`）、
`server/internal/transport/httpapi/task_handlers.go`（`handleTaskItems`）、`web/user/app.js`、
`web/shared/mock/scenario.js`、`server/testdata/contracts/rest/tasks.items.json`
**测试**：`server/internal/contracttest/state_filter_test.go`（4 条：四态计数、非法值 400、跨页筛选、映射完备性）；
`contracttest` 85 → 89 条顶层通过；`npm test` 85 条（81 通过 / 4 跳过）

---

### 2026-11-07 02:30 · 缺口 37 / A4：`credit_ledger.type` 收成四枚举

改动前：02 §5.1 写了 `recharge / consume / grant / refund`，但列是自由 `VARCHAR(24)`。
写错一个字母照样落库，而管理端计费概览是按字面量聚合的（`CASE WHEN type = 'grant'`），
那一行就被静默漏掉；`GET /credits/ledger?type=` 传任意值也只会返回空页，与「真的没有」无法区分。

| 项 | 落点 |
|---|---|
| 约束 | 迁移 `0007_credit_ledger_type.sql`：`CHECK (type IN (...))`；迁移先用 `DO` 块按 `delta` / `ref_type` 归一化存量脏值，否则约束加不上 |
| 常量 | `store.LedgerRecharge` / `LedgerConsume` / `LedgerGrant` / `LedgerRefund` + `IsLedgerType`；`ChargeAndReady` 不再内联 `'consume'` |
| 写路径 | `GrantCredits` 先校验，未知类型直接报错（而不是等数据库抛约束冲突） |
| 读路径 | `GET /credits/ledger?type=` 非法值返回 `400 E_VALIDATION` |

**代码**：`server/migrations/0007_credit_ledger_type.sql`、`server/internal/store/{billing,admin}.go`、
`server/internal/transport/httpapi/credits_handlers.go`
**测试**：`server/internal/contracttest/ledger_type_test.go`（3 条：数据库约束、Go 层拒绝、接口 400 + 合法筛选）；
`contracttest` 89 → 92 条顶层通过

---

### 2026-11-07 03:05 · A10 / Q17：`public_item_id` 加用户域

改动前：`idgen.ItemID(taskID, factID, attempt)` 只拼出 `it_<task_id>_<fact_id>`，而
`uk_items_public_item_id` 是**全局唯一**。平台侧 `task_id` 在不同账号之间共享（`uk_items_user_task_fact`
正是为此按用户分域），所以两个用户在同一平台的同一任务上作业时，B 的 `CreateItem` 必然撞唯一键；
`submitOne` 的兜底按 `(user, task, fact)` 查不到自己那条，最终返回 `E_INTERNAL`。这是确定会发生的，
不是边界情况。

现在 id 形如 `it_<user_id>_<task_id>_<fact_id>`，历史版本仍为 `..._h<attempt>_<6 位随机>`。
`ItemByPublicID` 的调用方不用改——它们都在鉴权之后按 id 查，不解析 id 本身。

契约样本 `rest.tasks.items.json` 的 `item_id` / `next_cursor` 改成 `<item_id>` 占位符：用户段是随机的，
写死值等于把测试绑死在某个用户名上。前端 mock 与 web 测试里的 id 同步成新形态。

**代码**：`server/internal/idgen/idgen.go`、`server/internal/service/service.go`（`submitOne` / `RecheckItem` / `DeleteItem`）、
`server/cmd/replay/main.go`、`web/shared/mock/{api,scenario,ws}.js`、`server/testdata/contracts/rest/tasks.items.json`
**测试**：`server/internal/contracttest/item_id_scope_test.go`（1 条：两个账号在同一平台任务的同一 fact 上各建一条，
id 与行都不同）；`contracttest` 92 → 93 条顶层通过；`go test ./... -count=1` 全绿、
`npm test` 85 条（81 通过 / 4 跳过）、`node --test extension/test/export.test.js` 20 条

---

### 2026-11-07 03:40 · 缺口 43（部分）：`xlsx_uploads` 接入写入

改动前：`xlsx_uploads` 在 0001 里建了表，02 §4 与 06 §2.3 都写了「落库」，但**全仓零引用**。
一次坏的上传事后无从回答「这批是哪个文件、按哪七列映射、多少行被筛掉」。

现在 `UploadXlsx` 在条目全部写完之后插一行元数据：

| 列 | 取值 |
|---|---|
| `file_name` / `sheet_name` / `headers_json` | 请求新增的三个**可选**字段，缺省落 `""` 与 `[]` |
| `mapping_json` | 整份七列映射 |
| `total_rows` | 请求里的行数（含被拒的行） |
| `kept_rows` | `accepted_rows`（06 §2.3 的口径，含 `skipped_rows`） |

同一 `query_id` 重复上传会复用任务，但**每个批次各留一行**——留档要的是「这次传了什么」，
不是「这个任务最后有什么」。写入失败只记日志不失败请求：任务与条目已建好，元数据是观测不是业务结果。

**仍未接入**：`item_results`（只 INSERT）、`prompt_versions`（只被管理端列出）、`domain_rules`（零引用）。
缺口 43 保持打开，描述已按实际情况改写。

**代码**：`server/internal/store/tasks.go`（`RecordXlsxUpload` / `UploadMeta`）、`server/internal/service/service.go`（`UploadXlsx`）、
`server/internal/transport/httpapi/{credits_handlers,server}.go`、`server/cmd/api/main.go`、`web/user/app.js`
**测试**：`server/internal/contracttest/upload_record_test.go`（3 条：元数据与响应一致、缺省值、每批一行）；
契约样本 `rest.upload.xlsx.ok.json` 补三个可选字段与一条断言

---

### 2026-11-07 04:15 · A13 / Q21：`probe.report` 上行通道

改动前：`evidence_links.page_state` / `hit_result` 在解析时就写成 `unchecked` / `n/a`，之后**全仓
没有任何写入点**。拓展端每次渲染证据行都会算出可达性与 `raw_key_text` 命中（03 §4.2–4.4），
算完直接丢掉——服务端有列、前端有产出，中间没有通道。

| 项 | 落点 |
|---|---|
| WS 消息 | `probe.report`（C→S）/ `probe.reviewed`（S→C），`ws/gateway.go` 的 `handleProbeReport` |
| 校验 | 枚举集中在 `enum.IsPageState` / `IsHitResult`；非法值与未知 `content_id` **逐条跳过并计数**，不整批失败 |
| 写入 | `store.UpdateProbe`：`CASE WHEN ? = '' THEN 原值 ELSE 新值`，空串表示「本次没算出」，不覆盖 |
| 归属 | 他人的 `item_id` 回 `error{E_NOT_FOUND}`，与其它条目操作一致 |
| 幂等 | 复用 D7 的 `client_msg_id` 表，重连重发只重放首次结果 |
| 拓展端 | `probeEvidence` 拿到结果后调 `reportProbe`；离线或没有条目时静默跳过 |

**边界**：服务端不因 `hit_result = none` 直接改反馈——自动置无关仍由客户端发 `feedback.submit`
（03 §4.5 联动），服务端只存事实。

**代码**：`server/internal/domain/enum/enum.go`、`server/internal/store/tasks.go`（`UpdateProbe`）、
`server/internal/transport/ws/gateway.go`（`handleProbeReport`）、`extension/sidepanel/app.js`（`reportProbe`）
**测试**：`server/internal/contracttest/probe_report_test.go`（4 条：写入与回读、空字段不覆盖、非法枚举与跨用户、
幂等重放）；`contracttest` 96 → 100 条顶层通过

---

### 2026-11-07 04:40 · 缺口清单复核与基线同步

本轮按「影响排序」把 §3 里**确定是缺口、只差动手**的项逐条修完，每项一次 commit：

| 缺口 | 内容 | commit 主题 |
|---|---|---|
| 41 | `paused` 补出口 `task.resume` | `fix(orchestrator)` |
| 42 | `consume_records.api_key_id` 恒 NULL | `fix(store)` |
| 44 | `total_items` 改触发器派生 | `fix(store)` |
| 36 / A2 / A3 | 条目按用户态筛选 `state=` | `feat(httpapi)` |
| 37 / A4 | `credit_ledger.type` 四枚举 + CHECK | `fix(store)` |
| A10 / Q17 | `public_item_id` 加用户段 | `fix(idgen)` |
| 43（部分） | `xlsx_uploads` 接入写入 | `feat(service)` |
| A13 / Q21 | `probe.report` 上行三级校验 | `feat(ws)` |

**仍未修**（不是「只差动手」，需要新决策或真机）：

| 项 | 为什么没修 |
|---|---|
| 缺口 8（三个错误码无触发点） | Q4 已决议「先返回原文、不调用检测」，属预留；`E_CONCURRENCY_EXCEEDED` 需要先定「并发任务数」的口径 |
| 缺口 43 剩余（`item_results` / `prompt_versions` / `domain_rules`） | 读方分别属于成本归因、提示词灰度、域名规则，都在 Alpha 范围外 |
| 缺口 11（Apifox 导入实测） | 只能人工在 Apifox 里做一次 |
| 缺口 13 剩余（真实站点选择器） | 只能真机 |
| A12 / A16–A19（RAG） | P1 主线，需要建 `rag` schema 与 embedding 接入 |
| 缺口 18（推理型模型 `content`） | 观察期项，换模型时才需要确认 |

**基线（2026-11-07 实测）**：`go build ./...` / `go vet ./...` 通过；`go test ./... -count=1` 全绿；
`contracttest` **100 条顶层测试通过**（约 17 秒）；`npm test` **85 条（81 通过 / 4 条 live 未配置时跳过）**；
`node --test extension/test/export.test.js` 20 条；`go test ./internal/livetest -count=1`（需 `MSFV_LIVE_*`）4 条通过；
`/api/v1` 路由 28 条（新增 `POST /tasks/{id}/resume`）。

**代码**：本轮无单点代码，见上表各行对应的 commit
**测试**：本轮新增 `contracttest/{resume,resume_ws,consume_key,total_items,state_filter,ledger_type,item_id_scope,upload_record,probe_report}_test.go` 共 24 条（3+3+4+4+1+3+1+3+4）

---

### 2026-11-07 10:40 · 迁移编号统一重排

上一轮在同一批里用了两个 `0005_*`。字典序执行让它们都跑到了，但编号重复既不利于排期核对，
也让「第几个迁移」失去意义。

| 旧 | 新 |
|---|---|
| `0005_item_api_key.sql` | 不变 |
| `0005_task_total_items_trigger.sql` | `0006_task_total_items_trigger.sql` |
| `0006_credit_ledger_type.sql` | `0007_credit_ledger_type.sql` |

**两个库的 `schema_migrations` 记录已同步改名**（`msfv` 与 `msfv_contract`），否则 runner 会把
改名后的文件当成新迁移再执行一遍。

**顺带把 0005–0007 改成可重跑**：0005 的加列与索引用 `IF NOT EXISTS`，0006 先
`DROP TRIGGER IF EXISTS`，0007 先 `DROP CONSTRAINT IF EXISTS`。理由不是洁癖——补跑一次就会
撞上「列已存在 / 触发器已存在 / 约束已存在」而中断整个迁移；契约库 `Reset` 只清数据不清 schema，
所以「已应用过的迁移被重跑一次」是可能发生的。

**验证**：新建一个空库 `msfv_migcheck`、从零跑 `api migrate` → 7 个文件按序全部应用；
再删掉 0005–0007 的记录强制重跑 → 三个文件全部重跑成功（说明可重跑）；空库已 `DROP`。
两个既有库的 `migrate` 现在报 `files: null`。

> 另注：`docs/design/11`（ADR-040）里还写着「`CREATE EXTENSION vector` 放 `0005`」，但仓库里
> **没有任何迁移执行 `CREATE EXTENSION`**——本机镜像 `pgvector/pgvector:pg17` 自带扩展，
> 托管环境需要 superuser 预建（见 handoff §6）。RAG 落地（P1）时要占用一个正式编号，
> 届时再改 ADR 那句话。

**代码**：`server/migrations/{0005_item_api_key,0006_task_total_items_trigger,0007_credit_ledger_type}.sql`、
`msfv` / `msfv_contract` 的 `schema_migrations` 记录
**测试**：无新增自动化测试（迁移重排不改变行为）；以「空库从零应用 7 个文件 + 强制重跑 3 个文件」
与 `contracttest` 100 条全通过作为验证。基线与上一轮一致

### 2026-11-13 13:20 · TDD 测试加载器 `internal/testcase`（ADR-043）

后端改为 TDD：行为改动先写用例 JSON，再写实现。用例从此只经由一个新包加载，取代
「每个测试自己 `os.ReadFile` + `json.Unmarshal`」的写法。

- `Load(path, *struct)` 解码进调用方给的**结构体指针**（schema 由调用方定义，包内不出现业务字段名）
- `LoadDir(dir, fn)` 按文件名排序遍历 `*.json`，`fn` 返回解码目标或 nil 跳过
- `Case.Bind(vars)` / `Bind(v, vars)` 递归替换 `$NAME$` 运行期标识符；未知标识符报错并带 `文件:JSON 路径`，
  不做「原样保留」（拼错会变成请求打到字面量路径）
- 只处理 `$...$`，**不碰** `<...>`——后者是响应侧格式断言，属 `contracts/match`（12 §3.2）

**占位符一分为二**（33 个契约样本的 `request` / `fixtures` 全部改成 `$NAME$`，`expected` 保持 `<name>`）：

| 语法 | 位置 | 语义 | 解析者 |
|---|---|---|---|
| `$BASE_URL$` / `$API_KEY$` / `$TASK_ID$` … | `request`、`fixtures` | 运行期替换 | `testcase.Bind` |
| `<uuid>` / `<iso8601>` / `<number>` … | `expected` | 只校验格式 | `contracts/match` |

`contractgen` 同步把两种占位符都转成 HTTP Client 变量（`{{API_KEY}}` / `{{uuid}}`），此前
只认 `<...>`，生成物里的路径带着未替换的 `$ITEM_ID$`。

**代码**：`server/internal/testcase/testcase.go`、`server/internal/contracttest/env_test.go`（`Seed.Vars` / `Resolve`）、
`server/internal/contracts/gen/gen.go`（`substituteString`）、`server/testdata/contracts/**`（33 个样本）
**测试**：`server/internal/testcase/testcase_test.go`（13 条：解码、非指针拒绝、递归替换、`<...>` 不被动、
未知标识符带路径、map/slice、`LoadDir` 排序与跳过）；`server/internal/contracttest/loader_test.go`
（3 条：全部用例可经 `testcase` 加载、样本内无硬编码 host、用例里的每个 `$NAME$` 都有种子值）

---

### 2026-11-13 14:00 · HTTP 层换 gin，`Store` / `Service` 收为接口（ADR-044）

路由表从标准库 `ServeMux` 换成 gin，42 条路由的路径、方法、状态码、响应体**一律不变**（06 号文档是契约）。
handler 签名统一为 `func(c *gin.Context)`；`writeJSON` / `writeErr` / `decodeJSON` 保留为薄封装，
4 MB 上限与 `DisallowUnknownFields` 未放宽。

- **接口边界**：`httpapi.Store`（按调用点裁剪的存储方法集）与 `httpapi.Service`（重试、重新核查、删除、
  重发、恢复、上传），由 `*store.DB` / `*service.Service` 实现；`Server.DB` / `Server.Tasks` 改名 `Store` / `Service`
- **鉴权未收为接口**：`auth.Service` 仍是具体类型（认证方式变更会同时改配置与迁移，接口收益低）
- 原 `handleAdminStats` 里的 6 处裸 SQL 下沉为 `store.AdminStats`，transport 不再需要 `*sql.DB`
- **WS 网关不进 gin**：`coder/websocket` 在 hijack 前会先写 101，gin v1.11 的 `ResponseWriter.Hijack`
  在已写入后直接报 `gin: response already written`。改为外层 `http.ServeMux` 把 `/ws`、`/api/v1/ws`
  交给网关，其余交给 gin——`cmd/api` 与 `contracttest` 都按此装配
- 未知路径统一回 `E_NOT_FOUND` 信封（gin 默认的纯文本 404 会让只解析信封的客户端失败）

顺带修掉迁移中引入的两处回归：`handleExportData` 误用 `itemView`（导出体里带了 `illusion` / `status`、
少了 `adoption_status_display`），以及 `handleGetItem` / `PATCH` / `DELETE` / `retry` / `recheck` 五个 handler
误用 `ownedTask` 查条目（全部 404）。`upload.xlsx` 的 `rejected_rows` 恢复为 `null` 而非 `[]`（06 §2.3）。

**代码**：`server/internal/transport/httpapi/{ports,routes,server,authmw,cors,idempotency}.go`、
`server/internal/transport/httpapi/*_handlers.go`、`server/internal/transport/httpapi/admin_console.go`、
`server/internal/store/admin.go`（`AdminStats`）、`server/internal/service/service.go`（`rejected` 初始值）、
`server/cmd/api/main.go`、`server/internal/contracttest/env_test.go`、`server/go.mod`（gin v1.11.0）
**测试**：`server/internal/transport/httpapi/routes_test.go`（4 条：42 条路由全部注册、未知路径回信封、
`X-Trace-Id` 透传、匿名请求被组中间件拦下）；`server/internal/transport/httpapi/cors_test.go`（5 条，改为 gin 中间件形式）；
`contracttest` 100 条全通过；`go test ./... -count=1` 19 个包全绿；三端联测 `livetest` 通过

---

### 2026-11-13 14:55 · 三端前端改为 React 19 + TypeScript + Vite（ADR-045）

零构建的三个前端（用户站 / 管理站 / sidepanel）全部换成 React 19 + TS + Vite。请求层、契约类型与演示数据
集中到 `web/shared/`，三端只写页面。

- **共享层**：`api/client.ts`（模式、base URL、token、refresh 单飞、幂等键）、`api/live.ts` / `mock/transport.ts`
  （可插拔 adapter）、`mock/world.ts` + `mock/router.ts` + `mock/socket.ts`（演示世界与脚本化 WS）、
  `ui/kit.tsx`（用户态 / 采纳 / 任务徽标、卡片、对话框、toast）
- **契约类型生成**：`tools/build-web-types.js` 从 `server/testdata/contracts/` 生成 `types/api.ts`（按 `expected.body`
  推导 DTO）与 `types/contracts.ts`（契约原文），生成物不入库
- **用户站**：登录 / 注册 / Key / 积分流水 / 任务与条目 / 上传 / 设置 / 手册 / 契约覆盖，路由为 hash 路由
- **管理站**：登录门 + 403 页、仪表盘、工具与成本、条目查询与详情（含 `argument` / `provider` / `prompt_version` /
  `detail`、工具成本拆分）、用户与赠送 / 改角色、审计、提示词只读、接口清单
- **sidepanel**：工作台 / 样例页 / 配置 / 日志四页；`src/panel.ts` 承载连接生命周期（退避重连、心跳、事件去重、
  `probe.report`）与四级写入顺序（写 → 校验 → 点 → 上报）；`src/bridge.ts` 是页面桥的 TS 版本
- **扩展打包**：`extension/vite.config.ts` 产出 `extension/dist/`，`manifest.json` 的 `side_panel.default_path`
  指向 `dist/index.html`；content script（`src/selectors.js` 等）保持原生注入
- **测试**：`vitest`（46 条：请求层 19、演示路由 13、演示世界 6、渲染规则 8）；三端联测 `livetest` 改为 `npx vitest run`
  驱动同一个请求层，4 条真实链路通过

**代码**：`web/shared/{api,mock,ui,types}/`、`web/user/src/`、`web/admin/src/`、`extension/sidepanel/{index.html,src/}`、
`extension/vite.config.ts`、`extension/manifest.json`、`tools/{build-web-types,build-web-assets}.js`、
`package.json`、`tsconfig.json`、`vitest.config.ts`
**测试**：`web/test/{client,mock,world,pages}.test.ts(x)`（46 条）；`web/test/live.test.ts`（4 条，由
`server/internal/livetest` 启动真实 `cmd/api` 驱动）；`extension/test/export.test.js` 20 条；三端 `npm run build` 均成功

---

### 2026-11-13 15:25 · billing 契约样本接入 `internal/testcase`（补全）

上一轮我说「`billing/*` 的 4 个样本仍未接入」——**这条是错的**。它们自 `bee2be2` 起就由
`contracttest/billing_test.go` 驱动，缺口 23 已于 2026-11-06 关闭。真正的问题是那个 runner 不合规：

| 问题 | 现状 |
|---|---|
| 加载器 | 用 `contracts.LoadAll` + `Decode`，绕过 `internal/testcase`（ADR-043 要求唯一入口） |
| 驱动选择 | `switch bf.ID { case "billing.retry_free": ... }`——runner 里写死 fixture id，新增样本必须改代码 |
| `fixtures.items[].rigor` / `attempt` | 被丢弃（`_ = bf.Fixtures.Items`），种子硬编码 `full` / `0` |
| `expected.body.ledger_type` / `ledger_delta` | fixture 里有，从未断言；`insufficient` 的 `balance_after` / `consume_records` 也没断言 |

**改动**：四个样本补 `run` 块（`model: stub|empty`、`retries`），并把此前缺的断言值写进 `expected.body`；
runner 改为按 `run` 驱动、按种子实际取值建条目，不再有 `switch`。12 §3.1 新增 §3.1.1 记录 `run` 约定。

**验证「断言真的会咬人」**（否则只是空跑）：把 `charged_on_ready` 的 `ledger_type` 改成 `refund` →
报 `no "refund" ledger row`；把 `rigor` 改成 `lite` → 报 `balance = 100, want 95` 且条目停在 `retry_wait`；
把 `insufficient` 的 `balance_after` 改成 0 → 报 `balance = 4, want 0`。三次都按预期失败，随后还原。

**代码**：`server/testdata/contracts/billing/{charged_on_ready,insufficient,not_charged_on_budget,retry_free}.json`、
`server/internal/contracttest/billing_test.go`（`loadBillingFixtures` / `runBillingFixture`）、
`server/internal/contracttest/orchestrator_test.go`（`seedItemWith` 参数化 `seedOneItem`）
**测试**：`internal/contracttest/billing_test.go` 4 条（`TestBillingContracts/*`）+ `TestBillingFixturesAllLoadable`；
`contracttest` 全包 100 条通过；文档侧 `docs/design/12` §3.1.1

---

### 2026-11-13 20:57 · 集成测试自带临时容器（每包一套）

两个集成包（`contracttest` / `livetest`）改成**自己起 PostgreSQL + Redis**，不再要求先手工
`docker compose up` 或导出环境变量。

**修掉的两个真问题**：

1. **89 条静默 skip**：Docker 关着时 `contracttest` 跳过 88 条、`livetest` 跳过 1 条，
   而 `go test ./...` 仍打印 `ok`、退出码 0——「本机全绿」有一半是假的。
2. **共用库导致默认并行失败**：两包共用 `msfv_contract`，各自 TRUNCATE / FLUSHDB。
   设齐变量后直接跑 `go test ./...`（默认并行）在 `livetest` 上稳定失败（连续两次复现，
   报 `E_UNAUTHORIZED` 与 `E_INVITE_INVALID`），加 `-p 1` 才全绿。

**做法**：新增 `internal/teststack`

- `Start(name, opts)` 把 compose 文件写进临时目录，用 `docker compose -p msfv-test-<name> up -d --wait`；
  端口用 `ports: ["5432"]` 让 Docker 随机分配，再 `compose port` 读回
- 项目名来自包名，所以两包拿到互不相干的容器、卷与网络
- 起前先 `down -v` 清掉上次被强杀留下的项目
- `Close()` 执行 `down --volumes`

`contracttest/main_test.go` 与 `livetest/main_test.go` 在 `TestMain` 里按优先级处理：

| 情形 | 行为 |
|---|---|
| 显式 `MSFV_CONTRACT_DSN` / `MSFV_LIVE_DSN` | 不起容器，用给定的库 |
| 没设且 Docker 可用 | 起栈并 `os.Setenv`，`Start(t)` 无需改动 |
| 没设且 Docker 未启动 | 按原行为 skip（单测不受影响） |
| `MSFV_TEST_STACK=off` | 强制跳过 |
| Docker 开着但栈起不来 | 退出码 1（不吞成 skip） |

**实测**（先 `unset` 全部 `MSFV_*`）：

| 命令 | 结果 |
|---|---|
| `go test ./internal/contracttest -count=1` | **103 条全过、0 skip**，约 36 s（含 3.2 s 起栈） |
| `go test ./internal/livetest -count=1` | 4 条真跑，约 12 s（含 3.8 s 起栈） |
| `go test ./... -count=1`（默认并行） | **20 个包全 ok、0 FAIL、0 skip**，约 39 s |
| 显式设 DSN 时 | 不打印 teststack 日志，不起容器 |
| 跑完 | 残留容器 / 卷 / 网络均为 0 |

**遗留**：`web/test/live.test.ts` 仍有 4 条在直接 `npm test` 时 skip——它只在 `livetest`
注入 `MSFV_LIVE_BASE_URL` 后运行，属于设计如此，不是缺口。

**代码**：`server/internal/teststack/teststack.go`（`Start` / `Close` / `parseHostPort` / `render`）、
`server/internal/contracttest/main_test.go`、`server/internal/livetest/main_test.go`
**测试**：`server/internal/teststack/teststack_test.go`（4 条：`TestParseHostPort` 9 个子用例、
`TestSanitize`、`TestSanitizeKeepsPackagesApart`、`TestOptionsDefaults`、`TestAddr`）；
集成侧以「不设变量跑两个包 + 默认并行跑全仓」为验证，见上表

---

---

## 3. 已知缺口

按影响排序，供下一步排期。2026-10-23 14:20 复核：缺口 10、20 已关闭；新增 22–31（来自一次只读 MVP 完成度审计，均已逐条复核）。

> **需要拍板的问题不在本表**，见 `manual/discussion.md`（D1–D16）。本表只记录「确定是缺口、只差动手」的项；凡是「要先定口径才能动手」的，一律记在 discussion.md。

| # | 缺口 | 证据 | 建议 |
|---|---|---|---|
| 1 | ~~xlsx 上传 / WS 提交 panic~~ | 07:30 修复；契约全绿 | 已关闭 |
| 2 | ~~无任何测试文件~~ | 现有 `auth`/`pricing`/`quota`/`worker`/`service`/`parse`/`apperr`/`budget`/`gen` 单测 + `contracttest` 集成 | 已关闭 |
| 3 | ~~契约生成器不存在~~ | `cmd/contractgen` 已产出两份文件 | 已关闭 |
| 4 | ~~自动重试不会发生~~ | 延迟队列 + worker 清扫；集成测试通过 | 已关闭 |
| 5 | ~~额度监控未用真实 key 验证~~ | 08:33 实测 `/v1/usage` 返回结构与文档一致 | 已关闭 |
| 6 | ~~价格覆盖不生效~~ | 已统一到 `pricing.Table` | 已关闭 |
| 7 | ~~`credits.balance.critical` 无法通过~~ | 07:52 起按单价判定 critical | 已关闭（task 级 critical 仍需前端按任务上下文算） |
| 8 | `E_CONCURRENCY_EXCEEDED`、`E_INJECTION_DETECTED`、`E_CONTENT_REJECTED` 只有定义无触发点 | 全仓库无产生处 | MVP 可不触发：06 §4 允许原样返回，但当前没有任何路径会产生它们。若 P8 前要补，注入检测按 07 §6「不中断服务」处理即可 |
| 9 | ~~提示词文件未产出~~ | 17:30 按 07 §1.1 拆为 8 个 md（`internal/domain/prompt/blocks/`），编译时嵌入 | 已关闭 |
| 10 | ~~扩展端导出未实现~~ | 12:15 落地 `extension/src/export.js`：分页拉取 → `seq_ok`/行数校验 → 双 sheet → 按 2000 行切片；19 条 Node 测试（14:10 增至 20 条，补 5000 行验收用例）；对真实服务端 10 行 3 页拉取并生成 4 个文件 | 已关闭（仍缺 sidepanel 侧的触发入口，见缺口 22） |
| 11 | ~~Apifox 原生导入格式未核实~~ | 18:50 从真实导出样本核实结构，新增 `internal/contracts/apifox` 生成 `generated/msfv.apifox.json`（29 个接口、带 body 的 12 个、每接口一个用例）；`TestNativeApifoxShape` 固定结构 | 仍缺「在 Apifox 里实际导入一次」这一步，属人工操作 |
| 12 | ~~真实模型 / 工具链路未联调~~ | 08:33 已跑通 1 条真实陈述 | 已关闭；建议 P8 跑够 20 条记录成本与延迟 |
| 13 | ~~作业平台 DOM~~ | 结构已确认（`docs/design/14-作业平台DOM结构.md`）；剩余差距是 `extension/src/*` 适配器按实测结构对齐 | 已关闭（结构）；适配器对齐见 ALPHA-PLAN §C5 |
| 14 | 契约中 4 个 `errors.folding.*` 跳过 | 公共 API 无故障注入口 | 需在「第 3 步同时改文档与契约」的前提下决定：要么给测试进程加仅测试可用的注入口，要么把这些样本降级为 `apperr` 单测（后者已覆盖折叠表本身） |
| 15 | `docs/MVP-PLAN.md` 的交付物清单仍列 `requests.http` 之外无变化 | — | 保持现状，无冲突 |
| 16 | `model_call_logs.response_digest` 已写，`server/prompts/` 未拆文件 | 04 §5.3 / 07 §1.1 | P5b 收尾 |
| 17 | ~~OpenCode 缺 `x-opencode-session` 时返回 400，但被归为普通错误~~ | 08:38 修复：独立 `E_SESSION_ID_MISSING` + 不可重试 | 已关闭 |
| 18 | 中文陈述下 OpenCode 返回 `reasoning_content` 且正文较短（示例中 `content="2"`，另有 33 token 推理） | 08:33 实测 | 解析器只读 `content`，目前正常；若换到推理型模型需确认 `content` 是否稳定 |
| 19 | ~~环境变量 `GOROOT` 指向 `C:\Users\12090\Go`（实为 GOPATH），Go 已升到 1.27.3~~ | 2026-11-09 复核：已修正。用户级环境变量 `GOROOT = C:\Program Files\Go`，`go env GOROOT` 同值；`go version` 为 go1.27.3；`server/` 下不带前缀 `go build ./...` 退出码 0 | 已关闭 |
| 20 | ~~契约样本覆盖不全~~ | 12:20 补 `tasks.list`、`tasks.items`、`upload.xlsx.ok`、`ws.claim.submit.partial_fail`；12 §4 清单已确认仍是最小集，文档同步 | 已关闭 |
| 21 | ~~样本集真实核查评估未实现~~ | 18:25 新增 `cmd/replay`，输出逐条结果与成本/延迟汇总到 `testdata/samples/replay-report.json` | 已关闭（是观测工具，不设通过阈值） |
| 22 | 导出缺少 sidepanel 触发入口 | `extension/` 仍无 `manifest.json` / `sidepanel.*`；`export.js` 已可用但无人调用 | 与 page 模式 DOM（缺口 13）一起做；`exportTask()` 的 `save` 参数已可注入，接下载后即可用 |
| 23 | ~~`billing/` 分组的 4 个契约样本无任何测试读取~~ | 2026-11-06 复核：`billing_test.go:146` 已 `LoadAll(..., "billing")`，4 个样本由真实计费路径驱动 | 已关闭 |
| 24 | ~~跨进程事件扇出不工作~~ | 2026-11-06 复核：`events/bus.go` 已有 Redis Pub/Sub（`startFanout` 订阅 `events:bus:*`，`Publish` 写回放窗口后 `PUBLISH`），`local.go` 的注释是旧的 | 已关闭；`local.go` 的注释需改成实际行为 |
| 25 | WS 事件缺 5 种：`item.result`、`group.open`、`task.done`、`credit.low`、`log` | 06 §3.3 列出，全仓库只有 `item.created`/`item.updated`/`task.state`/`error` 四个 `Publish(` 类型 | 至少补 `item.result`（结果事件）与 `task.done`；`credit.low` 需余额阈值钩子。MVP-PLAN §1 只列了 hello/claim.submit/item.created|updated/task.state/error，故不阻断 §4，但 06 与实现不一致 |
| 26 | `client_msg_id` 幂等未实现 | 只解析不使用（`ws/gateway.go` 的 `handleClaimSubmit`）；幂等只按 `(user, task, fact, attempt)`，所以同批重发不同 fact 仍会重复建 | 按 06 §3.3 在 Redis 存 24h 映射。轻量，建议做 |
| 27 | ~~`PATCH /items/{id}` 人工编辑不生效~~ | 2026-11-06 复核：`manual_override_json` 已在 `itemCols` 的 select 列表里（`tasks.go:262、438`），`itemView` 用 `parseManualOverride` 读取并覆盖，真机 `PATCH` 后读回生效、审计 `item_edit` 已写 | 已关闭 |
| 28 | ~~`task.stop` 不停止执行~~ | 2026-11-06 复核：`ProcessItem` 开头即检查 `TaskCancelled` / `TaskCancelling` / `TaskPaused` / `TaskCompleted`（`orchestrator.go:98-99`），cancelled 任务里排队的条目直接跳过 | 已关闭 |
| 29 | 无 `server/prompts/*.md`（MVP-PLAN §3 交付物） | 提示词硬编码在 `internal/domain/prompt/defaults.go` | 按 07 §1.1 拆九个区块；启动时加载，DB 版本仍可覆盖 |
| 30 | 无 `docs/MVP-ACCEPTANCE.md`（MVP-PLAN §3 交付物） | `docs/` 只有 MVP-PLAN/feat/handoff | 逐条对应 §4 的 7 条写验收记录，含命令、测试名、实测日期、遗留说明 |
| 31 | ~~无限流中间件~~ | 2026-11-06 复核：`internal/ratelimit` 已实现，`authmw.go` 对**写入请求**按用户限流（`RATE_LIMIT_RPS` 默认 10、`RATE_LIMIT_BURST` 20，读请求放行，限流器出错时 fail-open）。该包无测试文件 | 已关闭；如需覆盖，补 `ratelimit` 单测即可 |
| 32 | **条目 DTO 的 `task_id` 与 `GET /tasks/{id}` 不兼容** | `itemView` 填 `ExternalTaskID`（`task_handlers.go:515、539`），`ownedTask` 只查 `public_id` | 见 `manual/discussion.md` Q13；建议让 `ownedTask` 同时接受两种 id |
| 33 | **page 任务会被置为 `completed`** | `finishTask` 不区分来源（`orchestrator.go:460`），违反 02 §1.6 | 加 `if task.Source != enum.SourceXlsx { return }`；见 Q14 |
| 34 | **`submitted` 状态无写入点** | 全仓库只有 `enum.ItemSubmitted` 定义；`item.review` 的 `confirm` 只写 `confirmed` | 进度口径 `(submitted+archived)/total` 永远到不了 1；见 Q15 |
| 35 | ~~用户端 DTO 缺 `claim_text`~~ | 2026-11-06 复核：`itemView`（`task_handlers.go`）、`service.UserView`、`orchestrator.userView` 均返回 `claim_text`。**orchestrator 那一路此前把 `task_id` 也写成空串**，已一并修复 | 已关闭 |
| 36 | ~~条目列表无法按用户态筛选~~ | 2026-11-07 修复：`GET /tasks/{id}/items?state=processing\|pending\|done\|archived` 由 `enum.UserStateOf` / `InternalStatusesOf` 在服务端翻译后查库（`ListItems` 接受多状态）；非法值 400；`status=` 保留多值供管理端；用户站改发 `state=` | 已关闭（`contracttest/state_filter_test.go` 4 条） |
| 37 | ~~`credit_ledger.type` 无枚举约束~~ | 2026-11-07 修复：迁移 `0007_credit_ledger_type.sql` 加 `ck_credit_ledger_type` CHECK；`store.Ledger*` 四个常量 + `IsLedgerType`；`GrantCredits` 与 `GET /credits/ledger?type=` 都先校验，非法值分别报错与 400 | 已关闭（`contracttest/ledger_type_test.go` 3 条） |
| 38 | `E_PAYMENT_UNAVAILABLE` 不在 06 §4 表内 | `handleRecharge` 实际返回该码 | 补进错误码表；见 Q11 |
| 39 | 05 §1.6 的四个用户态未覆盖 `editing` | 02 §2.2 有该状态，`handleItemReview` 会写它 | 定归属后补表；见 Q8 |
| 40 | ~~证据反馈不回流到用户可见的 `illusion`~~ | 2026-11-06 修复：新增 `item.ProjectIllusionWithFeedback`，REST `itemView` / `service.UserView` / `orchestrator.userView` 三个读取路径都用 `evidence_links` 的 feedback 覆盖；`illusion_json` 保持模型原始输出不改。真机验证：标 `related` 后 `illusion.feedback` 立即变 | 已关闭（`contracttest/projection_test.go` 的 `TestIllusionFeedbackFollowsEvidenceLinks` 守护） |
| 41 | ~~`paused` 没有出口~~ | 2026-11-07 修复：`store.ResumeTask` 在同一事务里把 `paused → running` 并重置 `blocked` 条目，经 WS `task.resume` / REST `POST /tasks/{id}/resume` 触发 | 已关闭（`contracttest/resume_test.go` 3 条 + `resume_ws_test.go` 2 条） |
| 42 | ~~`consume_records.api_key_id` 恒为 NULL~~ | 2026-11-07 修复：条目新增 `items.api_key_id`（迁移 0005），WS `claim.submit` 与 `upload/xlsx` 把认证用的 key 写到条目上，`ChargeAndReady` 从条目取；用户站 JWT 请求保持 NULL，重试/重新核查沿用原条目的 key | 已关闭（`contracttest/consume_key_test.go` 3 条） |
| 43 | **`item_results` / `prompt_versions` / `domain_rules` 无读取路径** | 2026-11-07 复核：`xlsx_uploads` **已接入**（`store.RecordXlsxUpload` + 3 条测试）；`system_config` 由 D-1 偏好读写。剩下三张：`item_results` 只 INSERT（`links_json` 存的是整个 illusion，名不副实）、`prompt_versions` 只被管理端列出、`domain_rules` 零引用 | 在 02 §4 标注为「预留」并说明各自未来的读取方；`item_results.links_json` 的列名问题一并标注 |
| 44 | ~~`total_items` 与实时聚合双口径~~ | 2026-11-07 修复：迁移 `0006_task_total_items_trigger.sql` 让 `tasks.total_items` 由 items 表的触发器派生（口径 = `attempt = 0 AND deleted_at IS NULL`），删除 `IncrementTaskItems` 与 `submitOne` 里的手工加一；重核查、删除回退、删除唯一版本三处都自动同步 | 已关闭（`contracttest/total_items_test.go` 1 条） |

---

## 4. 运行方式（2026-11-06 15:05 更新）

> **Go 命令直接执行**：2026-11-09 已核实本机 `GOROOT = C:\Program Files\Go`（用户级环境变量与 `go env GOROOT` 一致），
> 不带前缀 `go build ./...` 退出码 0。此前「所有 Go 命令都要带 `GOROOT`」的说法已不成立，见 §3 缺口 19 的更新条目。
> 若报 `package context is not in std`，说明该变量又被指到了 GOPATH，用 `setx GOROOT "C:\Program Files\Go"` 修正。

```bash
# 1. 起容器：数据库 + api + worker 全在容器里（design/04 §10）
#    migrate 是一次性任务，api/worker 等它成功后启动。
#    改了 Go 代码要加 --build，否则跑的还是旧镜像。
docker compose -f compose/docker-compose.yml up -d --build api worker
curl -s http://127.0.0.1:18080/readyz     # {"database":true,"ready":true}

# 2. 契约测试专用库（只需建一次）
docker exec msfv-postgres psql -U msfv -d msfv -c "CREATE DATABASE msfv_contract;"

# 3. 生成 Apifox 用例与 .http 集合（产物在 testdata/generated/，勿手改）
cd server && go run ./cmd/contractgen

# 4. 单元测试（不需要外部依赖）
go test ./... -count=1

# 5. 契约集成测试（需要专用库；未设置则自动跳过）
MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' go test ./internal/contracttest -count=1
```

**测试仍在宿主跑**：`contracttest` 用 `httptest` 在测试进程内起服务，不依赖容器里的 api；
只有 api / worker 两个进程进容器。宿主与容器不要同时监听 18080。api/worker 的服务地址在容器内
是 `postgres:5432` / `redis:6379`，compose 已给默认值。

Go 版本：本机 1.27.3，`go.mod` 要求 1.26.0，**不再需要** `GOTOOLCHAIN=auto` / `GOSUMDB`（旧版本留档供追溯）。

基线（2026-11-06 15:00 实测）：`contracttest` 全包约 16 秒，**76 条顶层测试通过**（新增 2 条投影回归）；`go test ./... -count=1` 全绿；扩展端 `node --test extension/test/export.test.js` 20 条通过；静态前端 `npm test` **85 条（81 通过 / 4 条 live 未配置时跳过）**。

---

## 5. 交接时清理过的状态

2026-10-23 01:55 清理，避免影响后续契约测试：

- 探针写入的 `msfv` 开发库数据已按主键逐行删除：用户 `probe2@example.com`、两个 api key、两个任务（`208272` / `Q-1`）、1 个条目、1 条注册风控事件；其余表本就为空
- 探测期间启动的 API 进程（`:18080`，PID 22260）已停止；`:18081` 上的探针进程更早已停止
- 临时脚本 `.probe_upload.py` 已删除
- 数据库结构（23 张表）与 `schema_migrations` 记录保留，未重建

2026-10-23 08:05 补充：

- 新建 `msfv_contract` 库专供契约集成测试；测试自身每次用例前 TRUNCATE 全表并 FLUSHDB（Redis 15 号库），**不会碰 `msfv` 开发库**
- 开发库 `msfv` 在本轮未被写入（全部端到端验证走 `msfv_contract`）

2026-10-23 10:30 补充：

- 新会话复核时再次运行 `contracttest`，它照例 TRUNCATE 了 `msfv_contract` 并 FLUSHDB（Redis 15 号库）；开发库 `msfv` 未被触碰
- 容器 `msfv-mysql` / `msfv-redis` 自 01:00 起持续运行，无需重建
- 未启动任何常驻进程（`cmd/api`、`cmd/worker` 均未在跑）

2026-10-23 12:30 补充：

- P7 端到端验证用的临时库 `msfv_e2e` 已 `DROP DATABASE`；Redis 3 号库已 `FLUSHDB`；`:18089` 上的 API 进程已停止
- 本轮 `contracttest` 照例 TRUNCATE 了 `msfv_contract` 并 FLUSHDB（Redis 15 号库）；开发库 `msfv` 未被写入
- 临时文件统一放在仓库根目录的 `temp/`（已在工作区创建），推进过程结束后只保留该空目录

### 2026-11-13 23:55 · 拓展端多开隔离：以 task_id 归域（B1、03 §8）

**问题**：Chrome 侧边栏按窗口各开一个实例，同一账号的多条 `/ws` 共享一条用户级事件流
（06 §3.2）。此前客户端不做归域，B 窗口会把 A 窗口的 `item.created` 当成当前条目，
「提交并继续」时把 A 的结果回填进 B 绑定页。文档 03 §8 的「按来源窗口 + 目标 tab 过滤」
没有实现，事件载荷里也没有面板标识。

**task_id 的来源**：平台把任务 id 写在页面头部标题里
（`快速模式自动化评测-事实校验主需_batch38_703_1113_万象`），前后缀逐任务变化。
`readTaskId()` 改为正则 `_batch([0-9A-Za-z]+)_`，命中多个不同值或取不到时返回 `null`，
不再回落到写死的 `208272`。

| 改动 | 文件 |
|---|---|
| 选择器表加 `header`（版本 4→5），标题正则与兜底容器上限 | `extension/src/selectors.js` |
| `readTaskId` 三级链 + `candidateTaskIds()`，`ready` 回包带候选 | `extension/src/claim-adapter.js` |
| 样例页复刻标题结构，删掉 `data-msfv-task-id` | `extension/demo/platform.html` |
| 归域纯函数：`eventTaskId` / `isOwnEvent` / `ownsItem` / `pickCurrent` / `clientMsgId` | `extension/sidepanel/src/scope.ts`（新增） |
| 入口归域、出口断言、游标与离线队列改 `sessionStorage` | `extension/sidepanel/src/panel.ts` |
| 工作台显示「其他窗口事件 n 条」 | `extension/sidepanel/src/views.tsx` |
| `task.state` / `task.done` 增加 `external_task_id` | `orchestrator.go`、`service.go`、`ws/gateway.go` |
| 06 §3.2/§3.3、03 §8、03 §2.2 选择器表、14 §1.1 | `docs/design/` |
| mock 事件同形态 | `web/shared/mock/socket.ts` |

要点：

- 面板身份 = 页面标题里的 `batchN`；`task.state` 的 `task_id` 是内部 id，故新增
  `external_task_id` 让两类事件能对齐（06 §3.3 的示例原先与实现矛盾，一并改正）
- `currentItem()` 不再回落 `items[0]`，`sendFeedback` 接收所属条目而不是重新取「当前」
- `client_msg_id` 带 task 前缀，两面板同毫秒提交不会撞幂等键
- 两个窗口绑同一 `task_id` 视为配置错误：只记日志，不互斥

**代码**：`extension/src/selectors.js`、`extension/src/claim-adapter.js`（`readTaskId` /
`candidateTaskIds`）、`extension/sidepanel/src/scope.ts`、`extension/sidepanel/src/panel.ts`
（`adoptTaskId` / `handleFrameRef` / `review` / `submitClaim` / `sendFeedback`）、
`server/internal/orchestrator/orchestrator.go`（`publishTaskState` / `finishTask`）、
`server/internal/service/service.go`（`publishTaskState`）、`server/internal/transport/ws/gateway.go`
（`publishTaskStateFor`）

**测试**：`extension/test/task-id.test.js` 7 条（标题提取、前后缀变化、多值返回 null、URL 兜底、
样例页结构）；`web/test/scope.test.ts` 10 条（归域、出口断言、`task.state` 外部 id 优先、
`clientMsgId` 区分面板）；`server/testdata/contracts/ws/task.state.external_id.json` 1 条契约
（`contracttest` 通过）；`go test ./... -count=1` 全绿，`node --test`（extension）27 条、
`npm test` 56 条通过 + 4 条 live 跳过

### 2026-11-15 20:58 · 设计文档重构：`docs/design/` 拆为 `old/` 与 `new/`

按要求把设计文档分成两份：`old/` 是归档旧稿（原 00–14 + README，共 15 个文件，`git mv` 保留历史），
`new/` 是**重构后的目标态设计**（8 篇 + API 子目录 7 个文件）。`new/` 可修订旧结论，与 `old/` 冲突时以 `new/` 为准。

**`new/` 的内容**：

- `00-业务术语与关键数据模型`：任务（`annotation_task`，含 `task_id` / `task_name` 双标识）、事实点（`claim`，
  `stage` + `status` 两层状态）、用户可见条目、反馈、结果与 B5 边界、`verify_result`、状态机、版本语义、
  ER、表结构、Redis 键、枚举与双向映射
- `01-概述与总体架构`：产品定位、信息暴露边界、防套取、四个应用、组件图、职责边界、通信、外部接口事实、
  部署拓扑、技术选型（GORM 补入）、非功能基线
- `02-服务端设计`：controller–service–repository 分层与依赖方向、controller 只做协议与错误转译、
  service 用 GORM transaction、repository 只读写、JWT 双令牌与家族撤销、DTO 白名单投影、
  `msvcErrors` 码表与折叠表、`agentTools` 注册表、Agent loop、预算、额度管理
- `03-拓展端设计`：sidepanel 核心 loop、copilot（取代 evidence-probe + 分散的三级校验）、
  background 广播、xlsx-process、page-process 接口、**作业平台 DOM 结构（原 14 篇并入 §4）**
- `04-用户端设计` / `05-管理端设计`：账户与资源管理、数据监测与运营治理
- `06-API接口/`：README（响应包络 `code`/`message`/`data`、业务码与掩码、字段定位规则「至少一者必填 / 冲突优先级」）
  + 账号与密钥、积分与消费、任务与条目、上传与导出、WebSocket、管理端
- `07-关键业务逻辑`：核查链路、提示词设计、工具设计、权威性与名单、历史证据库与 RAG、三级校验联动、
  计费、重试、成本观察
- `08-CI-CD与测试`：测试矩阵（单元/集成/E2E × 服务端/拓展端/用户端/管理端）、契约样本、静态检查与泄漏扫描、
  流水线、部署、监控、备份、测试纪律

**相对旧版的主要修订**（详见 `new/README.md` 的修订要点表）：`claims` 与 `verify_results` 分表；
状态机改 `stage` + `status` 两层；服务端显式三层 + 五个横切包；工具注册表取代编排器里的 switch；
JWT 家族轮换；任务增加 `task_name`；copilot 统一判定；API 响应统一包络；管理端接口补齐到可运营粒度。
B1–B10 与计费、重试、RAG、三级校验的既有结论全部保留。

**代码**：`docs/design/old/`（15 个文件，`git mv`）、`docs/design/new/`（15 个新文件）、
`docs/design/old/README.md`（加归档标记）、`CLAUDE.md`（「读什么」表与四处引用改指 `new/`）、
`README.md`（目录说明与文档索引）、`docs/handoff.md`、`docs/ALPHA-PLAN.md`、`docs/MVP-PLAN.md`、
`docs/MVP-ACCEPTANCE.md`（旧路径引用改指 `new/`）

**测试**：无自动化测试（纯文档改动）。已做的校验：跨文档章节引用用脚本比对 `new/*.md` 的标题集合，
失效引用 3 处（`02 §4.5` / `07 §4.2` / `05 §12.1`）已修正，复检为 0；`new/` 内相对链接均指向存在的文件。

### 2026-11-16 10:20 · 术语归一：标注批次 / 标注任务（`docs/design/new/` 全量改名）

按要求把业务单元收敛为**两个唯一称呼**，并在全部 15 个文档里落实：

| 旧 | 新 | 说明 |
|---|---|---|
| 任务（`task_id` / `task_name`） | **标注批次** `annotation_batch` / `batch` / `batch_id` / `batch_name` | 原「任务」让位给标注任务；表 `annotation_tasks` → `annotation_batches` |
| 条目 / 事实点 / claim（`claim_id`） | **标注任务** `annotation_task` / `task` / `task_id` | 中文、英文、表名、对外 id 四级一致；表名保持 `annotation_tasks` |
| — | `fact_id`（保留） | 标注任务在批次内的局部标识，对齐平台 `Fact_ID` 卡片；不改名以免与页面结构错位 |

**字段与接口随之变更**：`task_id`→`batch_id`、`task_name`→`batch_name`、`claim_id`→`task_id`、
`claim_text`→`task_text`、`rewritten_claim`→`rewritten_text`、`item_cost_logs`→`task_cost_logs`、
`source_claim_id`→`source_annotation_task_id`、`total_claims`→`total_tasks`；
REST `/tasks`→`/batches`、`/tasks/{id}/claims`→`/batches/{id}/tasks`、`/claims/{id}`→`/tasks/{id}`、
`/admin/v1/item-budget`→`/admin/v1/task-budget`；WS `claim.submit`→`task.submit`、
`item.created|updated|review`→`task.created|updated|review`；契约样本文件名同步
（`tasks.create.page.json`→`batches.create.page.json`、`claims.get.json`→`tasks.get.json` 等）。
`E_RETRY_LIMIT.scope` 的 `item`→`task`。

**保留不改的**：平台 DOM 的卡片标题（`待改写事实点` / `Fact_ID` / `完整Query`）、xlsx 列标题、`fact_id`。

**代码**：`docs/design/new/` 全部 15 个文件（`00`–`08` + `06-API接口/` 7 个）、`CLAUDE.md`（B1 / B6 / 成本段 +
新增「术语」硬约束一条）
**测试**：无自动化测试（纯文档）。已做的校验：跨文档章节引用脚本比对，0 处失效；`claim` / `item` 残留仅
出现在「旧稿叫法」的说明句与 `item.status` 迁移对照表中（有意保留）；术语计数核对 `batch_id` / `task_id`
在所有篇目中均已替换。

### 2026-12-09 22:34 · 目标态设计重构：三层架构、单体 `MSFV-server`、统一入库与流式指标

按新的架构约束重写 `docs/design/new/`（以目标态为准，不保留旧版对照叙述）：

- **三层架构**：客户层（拓展端 / 用户端 / 管理端，React + Vite 静态产物，**不占容器**）、
  服务层（`MSFV-server`，gin 单体，内置核验协程池，同时提供 REST / WS / MCP）、
  基础层（大模型提供商、搜索服务提供商、`MSFV-knowledge`、`pgvector`、可选 `redis`）。
- **服务端分层严格化为** `repository` / `LLM` / `agentTool` → `service` → `controller`：
  `controller` 只解析请求、转译下游错误、返回响应；`service` 统一鉴权（JWT 用户端/管理端、
  API Key 拓展端/MCP）与事务边界；三个底层包互不依赖。
- **废除 api/worker 双进程**：`cmd/server` 单入口；`redis` 改为 Go `redis` 包封装，
  支持容器或进程内内存实现，Redis 故障不阻断主链路。
- **服务端不感知导入载体**：删除 `batch.source`、`POST /upload/xlsx`、`xlsx_uploads`；
  新增统一入库接口 `POST /batches/{batch}/tasks`（1–5000 条、幂等键 `(owner_id, batch_id, fact_id)`）；
  06/04 改为《导出与统计》；MCP 端点 `/mcp/v1` 复用 API Key 与 service 用例。
- **流式输出与性能归因**：`LLM` 层统一 SSE；新增 `model_call_logs.turn_index`、`ttft_ms`、
  `ttaft_ms`、`tokens_per_sec`，任务级汇总写 `verify_results` / `task_cost_logs`；
  管理端新增 `GET /admin/v1/model-calls`，驾驶舱按 `(prompt_version, provider, model, task_id)` 下钻。
- **2C2G / 50GB / 4Mbps 部署**：客户层静态托管进 `MSFV-server`；容器内存配额与 4M 带宽约束写入 01 §6、08 §8；
  不部署 MinIO / Prometheus 本地栈。

**代码**：`docs/design/new/README.md`、`00-业务术语与关键数据模型.md`、`01-概述与总体架构.md`、
`02-服务端设计.md`、`03-拓展端设计.md`、`04-用户端设计.md`、`05-管理端设计.md`、
`06-API接口/{README,01-账号与密钥,03-批次与标注任务,04-导出与统计,05-WebSocket,06-管理端}.md`、
`07-关键业务逻辑.md`、`08-CI-CD与测试.md`（`06-API接口/03-任务与条目.md` 重命名为
`03-批次与标注任务.md`，`04-上传与导出.md` 替换为 `04-导出与统计.md`）
**测试**：无自动化测试（纯文档）。已做的校验：全目录 grep 确认 `upload/xlsx`、`xlsx_uploads`、`batch.source`、
`agentTools`、`service/agent`、`api`/`worker` 进程描述、`cmd/api`、对象存储容器等旧口径残留为 0；
交叉引用（`02 §2.4`、`02 §9.1`、`06/03 §2.1`、`06/04`）逐条人工核对存在。
