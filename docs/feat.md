# 开发进度记录

**最后更新**：2026-10-23 10:43
**当前阶段**：P0–P6 主体代码已落地；P2 生成器与自动化测试跑通；**P5b/P5c 已用真实 key 跑通 1 条真实陈述**（08:33）；P8 验收场景 6 条与样本集加载器已跑通（09:20 复核全绿）。剩余：P7 扩展端导出、page 模式 DOM、Apifox 导入实测。

记录规则见 `CLAUDE.md`「进度记录」一节：每完成一项就追加一条带时间戳的记录，历史条目不改，只追加。

---

## 1. 当前状态总览

状态取值：**已实现**（代码存在且已跑通验证）/ **部分**（代码存在但未跑通或有已知缺陷）/ **未实现**。

| 模块 | 状态 | 验证方式 |
|---|---|---|
| 工程骨架、配置、容器 | 已实现 | `go build ./...` 通过；MySQL/Redis 容器已起 |
| 数据层迁移 | 已实现 | `api migrate` 执行成功，库中 23 张表 |
| 账号（注册/登录/刷新） | 已实现 | 公开注册、邀请码注册、刷新轮换均已写；注册/登录实测通过 |
| API Key | 已实现 | 创建返回完整 key 一次；列表只回前缀 |
| 任务（page/xlsx 建任务、列表、详情、统计） | 已实现 | `POST /tasks` 幂等实测 `created` 两次 true/false |
| 条目（详情、编辑、删除、重试、重新核查） | 部分 | `items.*` 契约全绿；**真实模型产出的条目未跑通**（真实链路只验证过 1 条，见 08:33 与缺口 12） |
| 核查编排（stub 模型链路） | 已实现 | `contracttest/orchestrator_test.go` 端到端：ready/blocked/failed、扣费、预算触顶、B5 边界 |
| 模型通道（OpenCode / DeepSeek 适配） | 已实现 | 真实 key 双通道各跑通一次（08:33）；OpenCode 需 `x-opencode-session`（缺失 400，08:38 起按独立错误码处理） |
| search / fetch 工具层 | 已实现 | 真实 key 实测 search 3 条、fetch `example.com` 1315 字符 |
| 预算硬上限 3/12/8000/32768 | 已实现 | `budget/*` 契约全绿；真实条目 search 2 / fetch 1 / 13194 token |
| 计费与双层重试 | 部分 | `billing.*`、`items.retry.*` 契约全绿；价格表统一到 `domain/pricing`；真实条目扣 5 分（真实链路仅 1 条） |
| 自动重试（延迟队列） | 已实现 | `worker` 退避 2s/8s/30s、0.5s/2s；`TestAutoRetryLoopReachesFailed` 实测重试 3 次后转 failed |
| 导出数据 `export-data` | 已实现 | `rest.tasks.export_data` 契约全绿（3 行、`seq_ok`、无 `argument`） |
| xlsx 上传 `upload/xlsx` | 已实现 | panic 已修复（2026-10-23 07:30）；`upload.xlsx.*` 契约全绿 |
| WebSocket 网关 | 已实现 | `ws.*` 契约全绿（hello / claim.submit / 重连补发 / 截断） |
| 契约样本 | 已实现 | 44 个 JSON（rest 20、errors 6、parse 6、ws 6、billing 4、budget 2）；覆盖缺口见 §3 缺口 20 |
| 契约生成器 `cmd/contractgen` | 已实现 | `go run ./cmd/contractgen` 产出 `apifox-test-cases.json` + `requests.http`；`gen` 包有单测含防手改校验（10:34 重跑确认产物可复现） |
| 契约自动化测试 | 已实现 | `contracttest` 集成：REST+errors 27 通过 / 5 跳过，WS 6 通过（10:30 复核） |
| P8 验收场景 | 已实现 | `contracttest/acceptance_test.go` 6 条：page 模式落库与统计、xlsx 100 行→97、信息边界、`E_QUOTA_EXCEEDED` 不折叠、预算触顶不计费、并发幂等 |
| 样本集加载器（`manual/example.csv`） | 已实现 | `internal/samples`：GB18030 解码 + 120 行结构校验；`go test ./internal/samples` 通过（10:31 复核） |
| 真实核查评估（样本集回放） | **未实现** | 无对应测试，`MSFV_SAMPLE_LIVE` 不存在 |
| 额度过期监控（B9 `/v1/usage`） | 已实现 | 解析器 + 分级 + 快照落库 + Redis 缓存；**真实 key 已验证端点结构**（08:33） |
| 扩展端 xlsx 导出 | **未实现** | `extension/` 仅剩 `lib/xlsx.full.min.js` |

> 契约集成测试需要专用库与 Redis 非 0 号库，见 `server/.env.example` 末尾的 `MSFV_CONTRACT_DSN` / `MSFV_CONTRACT_REDIS_URL`；未设置时自动跳过。

---

## 2. 进度记录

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

### 2026-10-23 01:25 · 构建与静态检查通过

`GOTOOLCHAIN=auto go build ./...`、`go vet ./...` 均通过（本机 Go 为 1.25.7，`go.mod` 要求 1.26，需由工具链自动下载；未设 `GOSUMDB` 时拉取工具链会失败）。

### 2026-10-23 01:33 · 数据层与进程启动验证

- `go run ./cmd/api migrate` 执行成功，重复执行幂等；`schema_migrations` 记录 `0001_init.sql`
- 启动 `cmd/api`：`/healthz` 返回 200；`/readyz` 返回 `{"database":true,"ready":true}`（DB + Redis 均通）
- `GET /api/v1/auth/signup-policy` 返回 `{"public_signup_enabled":false,"require_invite_code":true}`

### 2026-10-23 01:37 · 账号与任务链路实测

以 `PUBLIC_SIGNUP_ENABLED=true` 起服务实测：

- 公开注册 → 201，`authority = "basic"`、`registered_via = "public"`、`rigors = ["full","norm"]`（B7：basic 无 lite）
- 关闭公开注册时无邀请码注册 → `E_INVITE_INVALID`，符合预期
- 登录 → 200，返回 access + refresh
- `POST /keys` → 201，返回完整 key（仅此一次）；`GET /keys` → 只回 `key_prefix`
- `POST /tasks` 连续两次 → 第一次 `created: true`，第二次 `created: false` 且返回同一 `task_id`（幂等生效）
- `GET /tasks/{id}/export-data` → 200，含 `total` / `seq_ok` / `rows` / `next_cursor`
- `GET /tasks/{id}/stats` → 200，含 `submitted_today` / `completed_today` / `total_items`

### 2026-10-23 01:40 · 发现缺陷：xlsx 上传 500

`POST /api/v1/upload/xlsx` 按 `rest.upload.xlsx.partial` 契约构造请求，返回 500。

- 服务端日志：`panic: runtime error: invalid memory address or nil pointer dereference`，path `/api/v1/upload/xlsx`
- 定位：`cmd/api/main.go` 中 `service.New(db, bus, nil, logger)` 的 Queue 传 nil，`submitOne` 内 `s.Queue.Push` 解引用空接口
- 影响范围：凡是经 service 入队的新建条目都会崩，包括 xlsx 上传与 WS `claim.submit`
- 状态：**未修复**（本次只做文档与记录）

### 2026-10-23 01:45 · 文档口径切换：Cherry Studio → Apifox

`CLAUDE.md`、`docs/handoff.md`、`docs/MVP-PLAN.md`、`manual/design/10`、`manual/design/12`、`manual/design/README.md` 同步改为 Apifox。依据：

- Apifox 原生格式导入包含「接口、数据模型、环境、测试用例、测试套件」
- OpenAPI / Postman 导入**只带接口**，不带测试用例
- 因此 `contractgen` 必须产出 Apifox 原生格式；`generated/` 下产物改名为 `apifox-test-cases.json`

### 2026-10-23 07:30 · 修复缺陷 1：nil Queue 导致上传/WS 提交 panic

- `cmd/api/main.go` 改为 `service.New(db, bus, queue.New(rdb), logger)`，API 进程与 worker 共用同一 Redis 队列键
- `service.New` 的形参由 `*queue.Queue` 收窄为 `Publisher` 接口；传 nil 时注入 `noopPublisher`（记录 warning、不 panic），杜绝同类空接口解引用
- 验证：`TestNewWithoutQueueDoesNotPanic`；`rest.upload.xlsx.*`、`ws.claim.submit.*` 契约由 500/panic 转为全绿

### 2026-10-23 07:35 · 修复缺陷：refresh token 无法解析（小 user_id）

- `auth.newRefreshToken` 用 `%x` 拼 user id，id=1 时得到奇数长度 hex，`parseRefreshToken` 因 `len(id)!=8` 判为非法 → **所有用户刷新都会 401**
- 改为 `%016x` 定长 16 位，解析端接受 1–8 字节
- 验证：`internal/auth/token_test.go`（1、7、42、1<<20、1<<62-1 往返 + 畸形串拒绝）；`rest.auth.refresh` 契约由 401 转为 200

### 2026-10-23 07:40 · 修复缺陷：每次核查都会 E_CONFLICT

- 编排器把条目置为 `verifying` 时 `UpdateItemState` 已把 `version + 1`，但内存副本未同步，随后 `ChargeAndReady` 用旧 version 做乐观校验，**所有条目必然冲突**
- 置 `verifying` 后同步 `it.Version++`
- 验证：`TestVerificationChainReady`（此前稳定报 `E_CONFLICT`）

### 2026-10-23 07:42 · 修复：E_TIMEOUT 被归为 E_NETWORK

- `classifyModelErr` 只认 `E_RATE_LIMIT` / `E_UPSTREAM_5XX`，超时落到 default 变成 `E_NETWORK`
- 补 `E_TIMEOUT → apperr.Timeout`，`last_error_code` / `error_events` 才能按 04 §5.1 表归因
- 验证：`TestAutoRetryLoopReachesFailed` 断言 `last_error_code == E_TIMEOUT`

### 2026-10-23 07:45 · 自动重试真正可运行（延迟队列）

- `queue` 新增 ZSET 延迟集：`PushDelayed` / `PromoteDue`（Lua 原子搬运，避免崩溃丢单或重复）
- `worker` 每秒扫描到期项；`scheduleRetry` 在条目落入 `retry_wait` 后按 class 排程：transient 2s/8s/30s（±20% 抖动）、model 0.5s/2s，上限 3 次 / 1 次
- `Orchestrator.ProcessItem` 接受 `retry_wait` 条目（此前只处理 `queued`，被提升回来也不会执行）
- 验证：`TestAutoRetryLoopReachesFailed` 实测初始 1 次 + 自动重试 3 次后转 `failed`，`retry_count = 3`；`queue` 的催办与处理中恢复各有集成测试

### 2026-10-23 07:50 · 计费单价统一到 `domain/pricing`

- 新增 `internal/domain/pricing`（默认 5/4/2，来自 09 §2.1），未知档位按 full 计费，绝不按 0 计费
- `store.ChargeAndReady` 增加 `price` 参数（仍保留兜底表，price<=0 时回退），`orchestrator`、`credits/balance`、`Config.UnitPrice` 全部走同一张表
- 验证：`pricing` 单测（默认值、覆盖、未知档位、空表）；`billing.*` 与 `credits.balance.*` 契约全绿

### 2026-10-23 07:52 · `low_level = critical` 落地

- 原实现只返回 `warn`/`none`，`rest.credits.balance.critical` 无法通过
- 规则：`balance < 当前档位单价` → `critical`（优先于 warn），并新增该契约样本
- 验证：`rest.credits.balance.critical`、`rest.credits.balance.warn` 均通过

### 2026-10-23 07:55 · B3 口径：`authority = null` 记 `default` 而非猜测

- `item.Evidence` 增加 `AuthorityBasis`；解析器对 `authority = null` 落库 `false` + `basis = default`，与 `parse.invalid.authority_null` 契约的 `authority_basis == "default"` 对齐，并把该 basis 写入 `evidence_links`
- 修正 `Illusion.MissingRawKeyText`：原实现「任一证据有锚点即返回 false」，多证据场景会漏报；改为逐条判定
- 验证：`parse.*` 契约 6 条全绿

### 2026-10-23 07:58 · 契约生成器 `cmd/contractgen` + 自动化测试框架

- `internal/contracts/gen`：契约 → `generated/apifox-test-cases.json`（含 `_meta` 说明原生格式未核实）与 `generated/requests.http`；占位符 `<x>` 转 `{{x}}`
- `gen` 单测：覆盖每个带 request 的样本、产物幂等、无 method/path 时报错、**产物被手改时失败**
- `internal/contracttest`：起真实 HTTP/WS 服务 + 专用 MySQL/Redis，逐样本 seed → 发请求 → 用 `contracts/match` 比对 → 校验信息边界（`argument`/`provider`/`prompt_version`/`detail` 任意层级不得出现）
- 当前结果：REST+errors 27 通过、1 跳过（`detail.admin_present` 标记 pending）、4 跳过（`folding.*` 依赖故障注入口）；WS 6 通过
- 安全护栏：库名必须含 `contract`/`test`，Redis 必须是非 0 号库，每样本前 TRUNCATE + FLUSHDB

### 2026-10-23 08:00 · B9 额度监控（`/v1/usage`）落地

- `internal/quota`：解析三窗口（取最紧者）、分级（<70 ok / 70–85 warn / 85–95 critical / >95 exceeded）、快照落 `provider_quota_snapshots`、Redis `provider:quota:{provider}` 缓存 10 分钟
- 失败即 fail-open：保留上次值并标 `stale`，核查不被阻断
- worker 在 live 模式且有 `OPENCODE_API_KEY` 时随进程启动轮询（`QUOTA_POLL_SECONDS`，默认 600）
- 验证：`quota` 单测（解析、缺窗口容错、越界拒绝、分级边界、Bearer 头、HTTP 5xx、快照窗口选择）。**未验证**：真实 key 打线上端点得到的响应结构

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

---

### 2026-10-23 08:38–08:40 · OpenCode 缺 session 头可诊断

- 真实联调发现 OpenCode 在缺 `x-opencode-session` 时返回 400，此前被当成普通错误，运营会误判为「模型不可用」
- `model/openai.go`：响应体命中 `MissingSessionID` 时返回独立 `TransportError{Code: E_SESSION_ID_MISSING}`，cause 里点名缺失的头
- `orchestrator.classifyModelErr`：该码映射为**不可重试**的 `apperr.Internal`（重试解决不了，要让运维看到真因）
- 验证：`openai_test.go` 三条（Bearer + session 头齐全、MissingSessionID 可诊断、其它 4xx 不算传输错误）

### 2026-10-23 08:59–09:04 · 样本集加载器（`manual/example.csv`）

- 新增 `internal/samples`：GB18030 解码（CSV 原文件不是 UTF-8）、120 行归一化、`fact_id` 按行号生成 `N0001…N0120`、剥掉 URL 尾部引号
- `Adoption` 映射：`采纳 → adopt`、`改写 → rewrite`、空 → `no_need`（20 行，陈述也为空）
- `Validate` 固化参考集不变式：改写行必须有改写文本、非改写行不得带改写文本、`no_need` 不得有陈述、采纳行必须有查证说明、链接必须是绝对 URL
- 依赖 `golang.org/x/text`（`go get … @latest` → v0.43.0）
- 验证：`TestLoadRealSampleFile`（120 行 / 88 采纳 / 12 改写 / 20 空 / 100 行带链接 / 首行解码为「陈以勤」）、`TestNoNeedRowsHaveNoClaim`、`TestValidateRejectsInconsistencies`、`TestLinkDomainsDeduplicates`
- 文档：`server/testdata/samples/README.md`
- **未实现**：真实核查评估（逐条跑模型 + 工具并与参考回答比对）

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

### 2026-10-23 10:30–10:43 · 复核（新会话，无上下文时重跑）

上一会话在 09:26 发出请求后未收到响应而中止，工作区无半成品。本次从零复核：

- `GOROOT="C:/Program Files/Go" go build ./...`、`go vet ./...` 通过（Go 1.27.3）
- `go test ./...`（带契约 DSN）全绿：`contracttest` REST+errors 27 通过 / 5 跳过、WS 6 通过；`samples`、`model`、`quota`、`pricing`、`parse`、`apperr`、`budget`、`gen`、`auth`、`service`、`worker` 全部通过
- `go run ./cmd/contractgen` 重跑，产物字节一致（24142 / 11797 字节），确认未被手改
- 文档修订：`CLAUDE.md` 去掉「代码尚不存在」、补环境与 GOROOT 说明；`.gitignore` 不再忽略 `CLAUDE.md`（此前从未入库）；`samples/README.md` 修正加载器路径并标注真实评估未实现；`handoff.md` 补「代码地图」与「从零开始的最短路径」两节，供清空上下文后接手

---

## 3. 已知缺口

按影响排序，供下一步排期。2026-10-23 10:43 复核：缺口 17 已关闭，新增 20、21。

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
| 9 | 提示词文件未产出 | `server/prompts/` 不存在，提示词在 `domain/prompt/defaults.go` | P5b 时按 07 §1.1 拆文件 |
| 10 | 扩展端导出未实现 | `extension/` 只有 SheetJS 库 | P7 |
| 11 | Apifox 原生导入格式未核实 | 未在 Apifox 中实际导入过 | 手工建一条带断言的用例后导出，以实际字段为准；`generated/apifox-test-cases.json` 的 `_meta.note` 已如实标注 |
| 12 | ~~真实模型 / 工具链路未联调~~ | 08:33 已跑通 1 条真实陈述 | 已关闭；建议 P8 跑够 20 条记录成本与延迟 |
| 13 | 作业平台 DOM 未验证 | page 模式前端尚无适配器 | 与 P7 一起做 |
| 14 | 契约中 4 个 `errors.folding.*` 跳过 | 公共 API 无故障注入口 | 需在「第 3 步同时改文档与契约」的前提下决定：要么给测试进程加仅测试可用的注入口，要么把这些样本降级为 `apperr` 单测（后者已覆盖折叠表本身） |
| 15 | `docs/MVP-PLAN.md` 的交付物清单仍列 `requests.http` 之外无变化 | — | 保持现状，无冲突 |
| 16 | `model_call_logs.response_digest` 已写，`server/prompts/` 未拆文件 | 04 §5.3 / 07 §1.1 | P5b 收尾 |
| 17 | ~~OpenCode 缺 `x-opencode-session` 时返回 400，但被归为普通错误~~ | 08:38 修复：独立 `E_SESSION_ID_MISSING` + 不可重试 | 已关闭 |
| 18 | 中文陈述下 OpenCode 返回 `reasoning_content` 且正文较短（示例中 `content="2"`，另有 33 token 推理） | 08:33 实测 | 解析器只读 `content`，目前正常；若换到推理型模型需确认 `content` 是否稳定 |
| 19 | 环境变量 `GOROOT` 指向 `C:\Users\12090\Go`（实为 GOPATH），Go 已升到 1.27.3 | 直接用 `go build` 报 `package context is not in std` | 每会话显式 `GOROOT="C:/Program Files/Go"` 已够用；根治为 `setx GOROOT "C:\Program Files\Go"` 后重开终端。**不改代码** |
| 20 | 契约样本覆盖不全：design 12 §4 要求但仓库没有 `tasks.list`、`tasks.items`、`upload.xlsx.ok`、`ws.claim.submit.partial_fail` | `ls server/testdata/contracts/**` 对照 12 §4 | 这 4 个场景**没有任何自动化覆盖**（接口已实现、路由存在）。补齐需同时确认 12 §4 清单是否仍是最小集；不要只加样本不改文档 |
| 21 | 样本集真实核查评估未实现 | `testdata/samples/README.md` 原写 `MSFV_SAMPLE_LIVE=1`，全仓库无此变量 | 文档已改标「未实现」。若要 P8 的「跑 20 条记录成本与延迟」，这是最省事的落点 |

---

## 4. 运行方式（2026-10-23 10:43 更新）

> **所有 Go 命令都要带 `GOROOT`**：本机该变量指向 `C:\Users\12090\Go`（GOPATH），不加前缀会报 `package context is not in std`。下文为简洁起见省略该前缀，实际按 `GOROOT="C:/Program Files/Go" go …` 执行。

```bash
# 1. 起容器（MySQL 13306 / Redis 16379）
docker compose -f compose/docker-compose.yml up -d

# 2. 铺库
cd server && GOROOT="C:/Program Files/Go" go run ./cmd/api migrate

# 3. 生成 Apifox 用例与 .http 集合（产物在 testdata/generated/，勿手改）
GOROOT="C:/Program Files/Go" go run ./cmd/contractgen

# 4. 单元测试（不需要外部依赖）
GOROOT="C:/Program Files/Go" go test ./...

# 5. 契约集成测试（需要专用库；未设置则自动跳过）
docker exec msfv-mysql mysql -uroot -pmsfv_root -e \
  "CREATE DATABASE IF NOT EXISTS msfv_contract CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci; \
   GRANT ALL PRIVILEGES ON msfv_contract.* TO 'msfv'@'%'; FLUSH PRIVILEGES;"
GOROOT="C:/Program Files/Go" \
MSFV_CONTRACT_DSN='msfv:msfv_pass@tcp(127.0.0.1:13306)/msfv_contract?charset=utf8mb4&parseTime=true&loc=UTC' \
MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./internal/contracttest -count=1
```

Go 版本：本机 1.27.3，`go.mod` 要求 1.26.0，**不再需要** `GOTOOLCHAIN=auto` / `GOSUMDB`（旧版本留档供追溯）。

基线（10:30 实测）：`contracttest` 全包约 100 秒；REST+errors 27 通过 / 5 跳过，WS 6 通过，验收场景 6 条通过。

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
