# 开发进度

> 事实来源是代码与验证结果，不是计划。追加式记录，每条带时间戳，末尾必须有 **代码** 与 **测试** 两行；未跑通标「部分」，没写标「未实现」。

## 2026-12-10 01:17 设计重构，代码库清空

- 2026-12-09 提交 `fd4d0e5 refactor(*):清理了大部分文件`，删除 `server/`、`web/`、`extension/`、`compose/`、`tools/`；当前仓库只保留 `docs/`、`README.md`、`CLAUDE.md`。
- 目标态设计见 `docs/design/00–08`；拍板记录见 `docs/design/11-设计决策记录.md`。
- 当前没有任何可运行功能：服务端、用户端、管理端、拓展端、`MSFV-knowledge` 均为「未实现」。

**代码**：无（仓库已清空，`server/`、`web/`、`extension/` 不存在）
**测试**：无（无代码可测；旧测试基线随代码删除而失效）

## 2026-12-10 02:23 F01 工程骨架与配置

- 重建 `server/` Go 模块（`module msfv`，`go 1.26.0`），入口 `cmd/server` 支持 `server` / `migrate` / `version` 三个子命令，`migrate` 按文件名字典序执行 `migrations/*.sql`（只增不改，独立命令，不在启动时自动跑）。
- `internal/config`：进程环境变量 > `server/.env` > 默认值；支持 `KEY = value` 空格写法；`DATABASE_URL` / `REDIS_URL` 缺失即报错，Redis 为必需依赖（D24）。
- `internal/utils`：slog JSON 日志、可注入时钟、base62 公开标识、文本截断/归一化、URL 规范化与内网/云元数据地址拒绝。
- `internal/repository`：GORM + pgx、go-redis 连接与可达性检查、显式 `Tx` 包装、`Ping`。
- `GET /healthz` 返回服务版本与 postgres / redis 依赖状态。
- 尚未实现：错误码包络、业务表迁移、路由表（后续 F02/F03 跟进）。

**代码**：`server/cmd/server/main.go`、`server/internal/config/config.go`、`server/internal/utils/{log,clock,idgen,text,url}.go`、`server/internal/repository/{repository,migrate}.go`、`server/internal/controller/engine.go`
**测试**：`server/internal/utils/url_test.go`、`server/internal/config/config_test.go`（`go test ./internal/... -count=1` 通过）

## 2026-12-10 02:31 F02 错误码、响应包络与基础中间件

- `internal/msvcErrors`：22 个业务码的码表（分类 / HTTP / 中文文案 / Retry-After）、统一 `*Error` 类型、`Translate` 唯一转译出口；只折叠 `transient` / `model` / `internal` 三类（B2），`E_QUOTA_EXCEEDED` 等原样返回；`E_VALIDATION` 带 `fields`、`E_RETRY_LIMIT` 带 `scope`；未知错误兜底 `E_INTERNAL`。
- `internal/dto`：唯一响应包络 `{code,message,data[,trace_id][,detail]}`、分页 `{items,next_cursor,total}`、邮箱与 Key 掩码（服务端完成掩码）。
- 中间件：`recovery`（panic → E_INTERNAL，不泄露堆栈）、`trace`（`X-Trace-Id` 透传或生成 `tr_xxxxxx`）、`cors`（反射 Origin、OPTIONS 204、暴露 `Idempotent-Replay` / `Retry-After`）、`credential`（只提取 Bearer / X-Api-Key 原文，鉴权留给 service）。
- `controller.Base.writeErr/writeOK`：唯一错误出口；`detail` 仅在管理端路由（`AdminScope`）下发；404/405 也走统一包络。
- `ratelimit` / `idempotency` 中间件尚未实现（依赖缓存拆分，随后续接口落地）。

**代码**：`server/internal/msvcErrors/{code,error,translate}.go`、`server/internal/dto/{envelope,mask}.go`、`server/internal/controller/middleware/{trace,recovery,cors,credential}.go`、`server/internal/controller/{base,engine}.go`
**测试**：`server/internal/msvcErrors/translate_test.go`、`server/internal/dto/mask_test.go`、`server/internal/controller/base_test.go`（`go test ./internal/... -count=1` 通过）

## 2026-12-10 02:31 F03 数据模型与迁移

- `server/migrations/0001_init.sql`：按 00 §4 建 29 张表（业务表 23 + `rag` schema 3 + `schema_migrations` 等），含 `pgvector` 扩展、`rag.retrieval_vectors` 的 HNSW 索引、`annotation_tasks` 软删局部唯一索引、`consume_records(annotation_task_id, attempt)` 幂等唯一键、`system_config` 初始值。
- 实现补充（文档未列但接口需要）：`users.default_rigor` / `low_credit_warn_absolute` / `low_credit_alert_enabled`（PATCH `/me/preferences`）、`password_reset_tokens`（找回密码）、`orders`（充值占位）、`annotation_tasks.last_error_code`、`annotation_batches.last_pause_reason`。
- GORM 模型一表一结构，显式列名；jsonb 用 `datatypes.JSON`；软删列不使用 GORM 自动软删，查询条件显式书写（02 §4.2）。
- 已验证：对 `pgvector/pgvector:pg17` 临时库执行 `msfv-server migrate` 成功建 29 张表，重复执行为 no-op；临时容器已清理。
- 尚未实现：数据访问方法（repository 只含连接与模型，查询方法随 F05 起按用例补充）。

**代码**：`server/migrations/0001_init.sql`、`server/internal/repository/models_{user,billing,batch}.go`、`server/internal/repository/migrate.go`
**测试**：`server/internal/repository/models_test.go`（表名与关键列守护）；迁移在临时 pgvector 容器实测通过

## 2026-12-10 02:37 F04 契约测试基建

- `internal/testcase`：`Load` 严格解析（未知字段即失败，防契约拼写错误）、`Bind` 递归替换 `$NAME$`，未知标识符直接报错。
- `internal/contracts`：`Match` 支持 `<uuid>` / `<iso8601>` / `<date>` / `<number>` / `<int>` / `<bool>` / `<string>` / `<email>`；对象按「期望键必须存在」匹配（允许 actual 多字段），数组同长；未知占位符失败。
- `internal/teststack`：临时 PostgreSQL(pgvector) + Redis；显式 `MSFV_CONTRACT_DSN` / `MSFV_LIVE_*` 优先，`MSFV_TEST_STACK=off` 或 Docker 不可用时跳过；容器名带随机后缀，contracttest 与 livetest 互不干扰。
- `internal/contracttest`：`TestMain` 起栈 + 迁移 + `repository.Open` + `httptest` gin；契约样本支持 `setup` 步骤与 `store`（JSON 路径提取运行期变量）；首个样本 `testdata/contracts/rest/health.ok.json`。
- 实测：Docker 在跑时 `go test ./... -count=1` 全绿，contracttest 真起容器并执行 `GET /healthz` 契约。

**代码**：`server/internal/testcase/testcase.go`、`server/internal/contracts/match.go`、`server/internal/teststack/teststack.go`、`server/internal/contracttest/{contract.go,harness_test.go,client_test.go,contracts_test.go}`、`server/testdata/contracts/rest/health.ok.json`
**测试**：`server/internal/testcase/testcase_test.go`、`server/internal/contracts/match_test.go`、`server/internal/contracttest/contracts_test.go`（`go test ./... -count=1` 全绿）

## 2026-12-10 02:48 F05 账号与鉴权

- 接口：`POST /auth/register|login|refresh|logout`、`GET /auth/signup-policy`、`POST /auth/password/{forgot,reset,change}`、`GET /me`、`PATCH /me/preferences`、`POST /me/invite-upgrade`。
- 双令牌：access HS256（15 分钟，含 `uid`/`sub`/`role`/`authority`/`fid`），refresh 为不透明 `rf_*` 且只存 sha256；刷新时同族轮换并标记 `replaced_by`，已撤销令牌重放会撤销整族（提交后返回 401，不在回滚里丢撤销）；登出撤销当前家族；改密 / 重置 / 封禁撤销全部家族。
- 注册：邀请码（锁定校验 `active` / 过期 / 用尽）→ `cobuilder` + `registered_via=invite`；公开注册 → `basic`；公开注册关闭且无邀请码返回 `E_VALIDATION.fields.invite_code`；临时邮箱域名拒绝并写 `signup_risk_events`；邮箱唯一冲突 `E_CONFLICT`；密码 bcrypt。
- 登录失败统一 `E_UNAUTHORIZED`「邮箱或密码错误」，不区分账号不存在与密码错。
- 偏好：`default_rigor` 不在可用户档位内返回 `E_FORBIDDEN`；`low_credit_warn_absolute` 支持显式 `null` 恢复默认（`json.RawMessage` 区分缺失与 null）。
- 邀请码升级：只允许一次，`registered_via` 不变、写 `upgraded_at` 与审计。
- 实现补充：找回密码邮件通道未接入，开发环境把一次性令牌写日志（30 分钟有效，只存哈希）；生产环境只记事件。
- 测试基建：契约支持独立声明的 `seed`（邀请码 / 用户 / `system_config`）；修复 `testcase.Bind` 对 `map[string]any` / interface 值的替换。

**代码**：`server/internal/domain/enum/enum.go`、`server/internal/jwt/jwt.go`、`server/internal/repository/{user,auth_extra}.go`、`server/internal/service/{service,auth,auth_extra,auth_password}.go`、`server/internal/controller/user/{auth,auth_extra}.go`、`server/internal/controller/{engine,router,base}.go`、`server/internal/dto/user.go`
**测试**：`server/internal/service/auth_test.go`、`server/internal/jwt/jwt_test.go`、`server/internal/domain/enum/enum_test.go`、`server/internal/contracttest/*`、`server/testdata/contracts/rest/auth.*.json`（15 条 REST 契约；`go test ./... -count=1` 全绿）

## 2026-12-10 02:52 F06 API Key 管理

- 接口：`GET/POST /keys`、`PATCH/DELETE /keys/{key_id}`；账户级操作（Key 管理、改密、偏好）走 `VerifyJWT`，拒绝 API Key。
- Key 形如 `ak_live_<32 hex>`，库里只存 sha256；`key_prefix` 取前 12 位，`masked = prefix + "****"`；完整明文只在 201 响应出现一次。
- 扩展端 / MCP 凭据复用同一套 `X-Api-Key`；鉴权缓存 `apikey:{hash}` 5 分钟，禁用 / 删除时主动失效；`last_used_at` 异步更新；认证用户或 Key 非 active 返回 `E_KEY_INVALID`。
- 列表游标为 `key_id`（倒序），cursor 非法返回 `E_VALIDATION` 而不是静默从头；`PATCH` 仅接受 `disabled`；删除为物理删除并写审计（只写 `key_prefix`）。
- 缓存实现移到 `repository.Cache()`（Go 不允许跨包给外部类型加方法），`repository/cache` 只依赖 redis 客户端，避免与 repository 形成导入环。

**代码**：`server/internal/repository/{apikey,cache_repo}.go`、`server/internal/repository/cache/apikey.go`、`server/internal/service/keys.go`、`server/internal/dto/key.go`、`server/internal/controller/user/key.go`、`server/internal/controller/router.go`
**测试**：`server/internal/service/auth_test.go`（key 格式）、`server/testdata/contracts/rest/keys.*.json`（创建 / 列表 / 鉴权 / 禁用失效 / 删除；`go test ./... -count=1` 全绿）

## 2026-12-10 02:55 F07 积分与消费

- 接口：`GET /credits/balance`、`GET /credits/ledger`、`GET /credits/consume`、`POST /credits/recharge`（占位）、`GET /orders/{order_id}`。
- 余额以 `users.credit_balance` 为权威（D17）；`low_level` 全部由服务端计算：`warn` 阈值 = 用户覆写值，否则 `max(50, 近 30 天日均消费 × 3)`；`critical` 阈值 = 进行中批次「剩余任务 × 档位单价」的最大值，无进行中批次时为 `null`；关闭提醒时 `thresholds.warn = null` 且 `low_level = none`（06 §2）。
- `domain/pricing`：档位单价 5/4/2、`1 元 = 10 积分`、工具成本按次（微元）与模型成本分列。
- 流水按 id 倒序游标分页，关联出 `batch_id` / `rigor`（来自 `consume_records`）；`type` 多值过滤；日期闭区间。
- 消费明细支持 `key_id` / `batch_id` / 日期筛选并返回筛选范围 `summary`；`key_id` 非本人返回 `E_NOT_FOUND`。
- 充值接口保持占位：合法金额（10/30/100/300）返回 `E_PAYMENT_UNAVAILABLE`，非法金额返回字段级 `E_VALIDATION`。
- 修正用户态映射（04 §7.2）：`verify_failed` / `verify_blocked` 归 `pending`，`verify_ready` 归 `processing`。

**代码**：`server/internal/domain/pricing/pricing.go`、`server/internal/repository/{billing,apikey}.go`、`server/internal/service/credits.go`、`server/internal/dto/credits.go`、`server/internal/controller/user/credits.go`、`server/internal/controller/router.go`
**测试**：`server/internal/domain/pricing/pricing_test.go`、`server/testdata/contracts/rest/credits.*.json`、`orders.not_found.json`（`go test ./... -count=1` 全绿）

## 2026-12-10 03:02 F08 批次管理与任务入库

- 接口：`POST/GET /batches`、`GET/PATCH /batches/{batch}`、`POST /batches/{batch}/tasks`、`pause|resume|stop`；路径参数同时接受 `batch_id` 与 `batch_name`（先 `batch_id`、失败再按名）。
- 创建：`(owner,batch_id)` 幂等（重复返回 `created=false` 与既有批次，忽略新 rigor）；只给 `batch_name` 且已被占用返回 `E_CONFLICT`；`rigor=lite` 需 `cobuilder`；`queue_length` 1–200、`preload_size` 1–20；`metadata` 原样存 `metadata_json`。
- 批量入库：1–5000 行；提供 `row_seq` 时必须全部提供且从 1 连续；`fact_id` 必填 / 批内唯一 / 已存在视为 `duplicate`；`task_text` 1–2000；任一行非法 → 整请求 `400 E_VALIDATION` + `rejected_rows`，不落任何行（D14）；成功 202 并在同一事务重算 `total_tasks`。
- `workflow_raw` → `workflow`：空/「待处理」→ `pending`，「忽略/跳过/ignore」→ `ignore`，其余截断到 32 字符。
- 列表/详情：`counts` 按 stage 聚合，`blocked` / `failed` 单列且不计入 `progress = finish/total`；`submitted_today` 按 UTC 日期统计；列表按创建时间倒序、游标为 `batch_id`。
- 阶段：暂停仅 `running`；恢复仅 `paused`（其余阶段原样返回 `requeued=0`、不报错），同一事务清空暂停原因并把 `verify_blocked` 置回 `verify_queued`；停止 → `cancelling`，已结束返回 `E_CONFLICT`。
- 尚未实现：入库后未真正入队（核验协程池在 F13）；`resume` 的重新入队只改状态。

**代码**：`server/internal/repository/{batch,task}.go`、`server/internal/service/{batch,batch_ops,batch_stage}.go`、`server/internal/dto/batch.go`、`server/internal/controller/user/batch.go`、`server/internal/controller/router.go`、`server/internal/domain/enum/enum.go`
**测试**：`server/internal/domain/enum/enum_test.go`（workflow 映射）、`server/testdata/contracts/rest/batches.*.json`（创建 / 幂等 / 入库 / 拒绝 / 行序 / 重复 / 详情 / 列表 / 暂停 / 恢复 / 档位权限；`go test ./... -count=1` 全绿）

## 2026-12-10 03:10 F09 标注任务查询与人工编辑

- 接口：`GET /batches/{batch}/tasks`（state / status / row_seq / updated_since / 游标）、`GET /tasks?batch_id=&fact_id=`、`GET/PATCH/DELETE /tasks/{task}`、`GET /tasks/{task}/versions`。
- 读模型严格按 00 §1.3 白名单：不含 `argument` / `provider` / `prompt_version` / 成本与流式指标；`unrelated` 证据不进入用户可见 `evidence_links`。
- 用户态筛选在 SQL 完成（`state` 优先于 `status`，非法值 400），游标为上一页最后一条 `task_id`，非法游标返回 `E_VALIDATION` 而不是静默从头。
- `GET /tasks/{task}` 同时接受当前任务 id 与历史版本 id；历史版本的 `task_id` 取版本 id（D15），他人资源统一 `E_NOT_FOUND`。
- 人工编辑（D10）：新建 `source=manual` 的 `verify_results`（`attempt=0`、新版本 id），旧当前行 `attempt ← 最大值+1`；不调模型、不计费；`finish` 状态需 `confirm=true`；证据整体替换（只带 `content_id` 保留、带 `link` 新增 `ct_m_NN`、未出现即删除并写 `feedback_history`）；未带 `explanation` 时按剩余 `argument` 重拼（`domain/explain`），新增人工证据在末尾注明条数；写审计。
- 删除：当前版本软删并 `attempt ← 最大值+1`，有历史则提升最小 `attempt` 为当前并还原 `status_snapshot`，无历史则整体软删；任务 id 不变。
- `domain/explain`：单 / 多子事实点、空 head/tail、全部无关时的「证据不足」分支均由单测覆盖。
- 测试基建：契约支持 `seed.results`（在 setup 之后落当前/历史版本与证据），用于编辑 / 删除 / 版本用例。

**代码**：`server/internal/domain/explain/explain.go`、`server/internal/domain/enum/enum.go`、`server/internal/repository/{result,task}.go`、`server/internal/service/{tasks_read,tasks_edit,tasks_evidence,tasks_delete}.go`、`server/internal/dto/task.go`、`server/internal/controller/user/task.go`、`server/internal/controller/router.go`
**测试**：`server/internal/domain/explain/explain_test.go`、`server/internal/service/tasks_test.go`、`server/testdata/contracts/rest/tasks.*.json`（查询 / 筛选 / 他人 / 编辑 / 二次确认 / 删除回退 / 版本；`go test ./... -count=1` 全绿）

## 2026-12-10 03:14 F10 重试与重新核查

- 接口：`POST /tasks/{task}/retry`（202，不计费）、`POST /tasks/{task}/recheck`（202，新建版本计费）。
- 重试：允许 `verify_retry_wait`（立即重试，仅跳过退避、**不消耗**人工额度）/ `verify_failed` / `confirm_queued` / `ignore`；其余状态 `E_CONFLICT`。
- 双层额度（B6 + D18）：单条级 `manual_retry_count < 3`（`MAX_MANUAL_RETRY`）；用户级 `floor(0.5 × 近 3 天 annotation_tasks 行数) + 10`，按 UTC 自然日累计；校验与自增在同一事务（用户行 + 当日用量行 `FOR UPDATE`），任一耗尽返回 `E_RETRY_LIMIT` + `scope=task|user`；响应带剩余 `task_remaining` / `user_remaining`。
- 重新核查：同一任务已有进行中核查 → `E_CONFLICT`；余额 < 新档单价 → `E_QUOTA_EXCEEDED` 且不排队；允许改档（需档位权限）；旧当前版本 `attempt ← 最大值+1`，新版本待核验产出（`attempt=0`），返回 `previous_attempt` 与 `charged_units_estimate`（D23）；此时不扣费，扣费由核验成功事务完成（F13）。
- 测试基建：契约新增 `seed.retry_usage`（预设当日已用额度）与 `seed.results[].manual_retry_count`。

**代码**：`server/internal/repository/{retryquota,task}.go`、`server/internal/service/{retry}.go`、`server/internal/dto/retry.go`、`server/internal/controller/user/task.go`、`server/internal/controller/router.go`
**测试**：`server/internal/service/auth_test.go`（配额公式）、`server/testdata/contracts/rest/tasks.retry.*.json` / `tasks.recheck.*.json`（成功 / 单条上限 / 用户上限 / 改档 / 余额不足 / 并发冲突；`go test ./... -count=1` 全绿）

## 2026-12-10 03:17 F11 证据反馈与说明重排

- 接口：`POST /feedback`（1–200 项，逐条返回 `ok` / `code`，不整批失败）。
- 写入：`feedback` + `feedback_source`（human / copilot），每次变更写 `feedback_history`（from → to、source、reason、operator），只增不改。
- **人工优先**：`source=copilot` 不得覆盖 `feedback_source=human`，逐条返回 `ok=false, code=E_CONFLICT` 并计入 `skipped`。
- 重排：变更后若 `explanation_source != manual`，按当前反馈剔除 `unrelated` 证据后重拼 `explanation` 并 `version+1`；人工说明保持不变、只递增 `version`；全程不调模型、不检索、不计费。
- 用户可见 `evidence_links` 只含非 `unrelated` 证据；契约验证反馈后列表与 `version` 同步变化。
- 测试基建：契约新增 `after_seed` 阶段（在结果种子之后、主请求之前执行步骤），解决「反馈依赖已生成结果」的时序问题。

**代码**：`server/internal/service/feedback.go`、`server/internal/repository/result.go`、`server/internal/dto/feedback.go`、`server/internal/controller/user/feedback.go`、`server/internal/controller/router.go`
**测试**：`server/testdata/contracts/rest/feedback.*.json`（批量 / copilot 不覆盖 / 剔除与重排；`go test ./... -count=1` 全绿）

## 2026-12-10 03:19 F16 导出数据与统计

- 接口：`GET /batches/{batch}/export-data`（游标为上一页最后 `row_seq`，默认/上限 2000）、`GET /batches/{batch}/stats`（日期缺省当日、限最近 30 天）。
- 导出：按 `row_seq` 升序（无 `row_seq` 排末尾），只读当前版本；每行含英文 `adoption_status` 与中文 `adoption_status_display`；证据只含 `link` 与 `raw_key_text`（不含 `argument` / `authority` / `feedback`），`unrelated` 证据剔除；`seq_ok` 由服务端按批次全量 `row_seq` 检查是否从 1 连续；每次拉取写审计。服务端不生成文件（B4）。
- 统计：`submitted_today` 按 `created_at` UTC 日期；`finished_today` / `failed_today` 以 `updated_at` + 当前状态近似（无状态历史表，已在此注明口径）；`total_tasks` 与日期无关。
- 与 `06/04` 契约一致：导出字段只增不减，便于旧版拓展长期兼容。

**代码**：`server/internal/repository/export.go`、`server/internal/service/export.go`、`server/internal/dto/export.go`、`server/internal/controller/user/export.go`、`server/internal/controller/router.go`
**测试**：`server/testdata/contracts/rest/export.data.json`、`export.stats.json`（`go test ./... -count=1` 全绿）

## 2026-12-10 08:04 F12 核验引擎：模型通道、工具层与解析

- `internal/LLM`：OpenAI Chat Completions 与 Anthropic Messages 两条流式实现；OpenAI 用 `Authorization: Bearer` + `x-opencode-session`，Anthropic 用 `x-api-key`（按端点而非供应商选认证头）；逐块拼装 `content` / `reasoning_content` / `tool_calls` 参数与 Anthropic `tool_use` 输入；`Router` 连续 10 次 transient 失败熔断 60s 自动切备用（D07）。
- 指标：TTFT（turn=0）/ TTAFT（turn≥1）、token/s = 输出 token ÷ 生成阶段耗时、总耗时与 token 统计，随 `model_call_logs` 落库（F13）。
- `internal/domain/budget`：search ≤ 3 / fetch ≤ 12 / token ≤ 32768；触顶返回结构化提示而不是异常。
- `internal/agentTool`：注册表统一施加预算、8000 字符截断与 `tool_call_logs` 审计；`web_search`（10 分钟 Redis 缓存、`need_content=false`、按 `rerank_score` 排序）、`web_fetch`（L1 Redis → MSFV-knowledge L2 → 上游，私有/元数据地址拒绝，TTL 至少到次日）、`RAG_search`（知识库不可达返回空参考，不阻断核验）；`get_stock_data` / `get_weather` 为「上游未确认」占位。
- `service/verify`：提示词装配（head = role+workflow+budget+language+authority，按档位选 format，tail=constraints+动态黑名单）、输出解析（中文五值→英文、`illusion/content/verification_note` 映射、lite 扁平归一为单子事实点、`authority` 缺省按 false + 质量缺陷、full 缺 `raw_key_text` 记质量缺陷、黑名单丢弃 / 白名单覆盖权威性）、流式 Agent loop（工具回填、轮次与预算收敛）。
- 部分未实现：抓取失效判定仍是「至少到次日」的规则式 TTL，未接入 07 §3.5 的判定 Agent；`get_stock_data` / `get_weather` 上游未确认；模型成本 `model_cost_micros` 暂记 0（供应商价格表未落地）。

**代码**：`server/internal/LLM/{types,sse,openai,anthropic,router}.go`、`server/internal/agentTool/{tool,registry,web_search,web_fetch,rag_search,stubs,rediscache}.go`、`server/internal/domain/budget/budget.go`、`server/internal/service/verify/{prompt,parse,loop}.go`、`server/prompts/defaults.json`
**测试**：`server/internal/LLM/llm_test.go`（SSE 拼装与 TTAFT）、`server/internal/agentTool/registry_test.go`（预算触顶 / 截断 / 缓存 / 内网拒绝）、`server/internal/domain/budget/budget_test.go`、`server/internal/service/verify/parse_test.go` + `server/testdata/contracts/parse/*.json`（合法 / 缺命中片段 / authority null / 非法枚举 / 改写缺文本 / lite 扁平 / 黑白名单）

## 2026-12-10 08:04 F13 核验调度、扣费事务与端到端链路

- Redis 队列 `verify:queue`（LPUSH/BRPOP）+ 进程内有界协程池（`MAX_VERIFY_CONCURRENCY`），随 `cmd/server` 启停；入库、人工重试、重新核查、批次恢复后自动入队（`Service.SetEnqueuer`）。
- 调度前预检（短事务）：先锁用户行查余额，余额 < 单价 → 任务 `verify_blocked` + 批次 `paused`（`E_QUOTA_EXCEEDED`），**不发起模型调用**；否则置 `verify_processing`。
- 失败分类：`user_action` → blocked + 暂停批次；`transient` → 2s/8s/30s 退避自动重试至 3 次（状态 `verify_retry_wait` → 重新入队）；`model` → 自动重试 1 次；其余 → `verify_failed`；全部写 `error_events`。
- 结算（同一事务）：用户行锁 → `consume_records` 先以 `(task_id, attempt)` 幂等插入，只有首次插入才扣减余额并写 `credit_ledger` → 覆盖当前版本（旧结果与证据删除）→ 写 `verify_results` / `evidence_links` / `task_cost_logs` → 任务转 `confirm_queued`；结算时余额不足则转 `verify_blocked` + 暂停批次、不扣费。
- 归因日志：每轮流式请求写 `model_call_logs`（`turn_index`、TTFT/TTAFT、token/s、token 数、provider/model/prompt_version/server_version），每次工具调用写 `tool_call_logs`（含缓存命中与 RAG 层级）；成本只记 `tool_cost_micros`（模型价格表未落地，`model_cost_micros` 暂为 0）。
- 端到端验证：`internal/enginetest` 用临时 PG/Redis + 假 OpenAI SSE 通道跑通「入队 → 流式 → 解析 → 扣费 5 分 → confirm_queued」，并验证余额为 0 时任务 blocked、批次 paused 且**零模型调用**。
- 未实现：事件 Publisher 目前为空实现（F14 WS 接入）；批次全部终态自动 `finished` 未实现；`prompt_versions` 未参与装配（使用 `server/prompts/defaults.json`）；`raw_key_text` 缺失后的「交付后再重试一次」未实现。

**代码**：`server/internal/service/{engine,engine_process,engine_settle,service}.go`、`server/internal/repository/{cache/queue,ops,billing,result,task}.go`、`server/cmd/server/main.go`、`server/internal/controller/engine.go`、`server/internal/service/{batch_ops,batch_stage,retry}.go`
**测试**：`server/internal/enginetest/engine_test.go`（端到端扣费 / 余额不足阻断；`go test ./... -count=1` 全绿）

## 2026-12-10 08:07 F14 WebSocket 网关

- `GET /ws`（coder/websocket）：首条消息必须是 `hello`（`app_key` 经 `VerifyAPIKey` 校验，失败发 `error{E_KEY_INVALID}` 后关闭）；`hello_ack` 返回 `user_id` / `authority` / `rigors` / `replay_truncated` / `selectors_version`。
- 事件：`events:seq:{uid}` 单调递增，`events:{uid}` 保留最近 1000 条、TTL 24h；带 `last_event_id` 重连按序补发，超窗置 `replay_truncated=true`；同一用户多连接共享同一事件流并广播。
- 上行：`ping`→`pong`、`task.submit`（逐条处理，失败逐条 `error`，不整批回滚；隐式建批次，名字冲突追加 `-2` 序号；已存在 `fact_id` 发 `task.updated` 而非重复创建）、`feedback.submit`、`task.review`（confirm+continue/stop→finish、confirm+failed→confirm_retry、skip→ignore、manual→confirm_processing）、`probe.report`（空串保留原值、非法值逐条 skipped）、`batch.stop` / `batch.resume`。
- 下行：`hello_ack` / `task.created` / `task.updated` / `feedback.accepted` / `probe.reviewed` / `batch.state` / `batch.resumed` / `pong` / `error`；错误码遵循同一折叠表，用户端不含 `detail`。
- 端到端验证：`internal/wstest` 用临时 PG/Redis 跑通 hello → ping → task.submit（创建任务并发布事件）→ task.review（落库 finish）。
- 未实现：`client_msg_id` 24h 幂等表、选择器表版本下发、`/admin/v1/stream` 实时指标 WS、`batch.state` 节流。

**代码**：`server/internal/service/{events,ws_service}.go`、`server/internal/controller/ws/{gateway,handlers}.go`、`server/internal/dto/ws.go`、`server/internal/controller/{router,engine}.go`、`server/cmd/server/main.go`
**测试**：`server/internal/wstest/ws_test.go`（hello / ping / submit / review；`go test ./... -count=1` 全绿）

## 2026-12-10 08:09 F15 MCP Server

- `POST /mcp/v1`：JSON-RPC 2.0，鉴权复用 `X-Api-Key` / `Authorization: Bearer <api_key>`（必须是 Key，JWT 不可用），无效 Key 返回 `error.code=-32001`（HTTP 200，符合 MCP 传输习惯）。
- 方法：`initialize`（协议版本与 tools 能力）、`tools/list`、`tools/call`、`ping` / `notifications/initialized`。
- 工具：`verify_fact`（逐条提交并轮询到终态，最长 120s）、`create_batch`（可带 tasks 批量入库）、`get_batch`、`get_task`（task_id 或 batch_id+fact_id）、`retry_task`；业务错误以 `isError=true` 的 content 返回，不破坏 JSON-RPC 通道。
- 输出遵守用户可见白名单（`argument` / 内部指标不出现）。
- 测试基建：契约新增 `seed.api_keys`。
- 未实现：MCP 流式 / 异步返回模式（当前同步轮询）；`tools/call` 的 verify_fact 未接假模型做端到端契约（引擎链路已由 F13 覆盖）。

**代码**：`server/internal/controller/mcp/{server,tools}.go`、`server/internal/controller/router.go`、`server/internal/contracttest/{contract,seed_test}.go`
**测试**：`server/testdata/contracts/mcp/{initialize,tools.list,bad_key}.json`（`go test ./... -count=1` 全绿）

## 2026-12-10 08:36 F17 管理端 API

- 路由组 `/admin/v1/*`：JWT + `role=admin`（非管理员 403）；错误响应带 `detail`。
- 驾驶舱：`GET /metrics`（吞吐、TTFT/TTAFT/token-s 分位数、成功/预算触顶率、工具与模型成本分列）、`GET /provider-quota`（读最近快照，无数据 stale）、`POST /provider-quota/fallback`（写 `system_config` + 审计）。
- 工具与成本：`GET /tool-usage`（按 kind 聚合、缓存命中率、Top 域名、RAG 层级、成本合计 = 工具 + 模型）、`/tool-calls`、`/model-calls`、`/cost-summary`（按 provider/model/prompt_version 聚合 P50/P90/P99）。
- 计费：`POST /credits/grant`（1–10000、写流水与审计）、`GET /reconcile`（流水和 vs 余额和、消费条数、`missing_charge`）。
- 用户：`GET /users`（邮箱掩码、Key 计数）、`GET /users/{id}`（近 30 天消费 + 最近批次）、`PATCH /users/{id}`（封禁时撤销全部 refresh 家族并禁用 Key）。
- 批次 / 任务：`GET /batches`、`GET /tasks`（batch/status/adoption/budget_exhausted/domain 筛选）、`GET /tasks/{id}` 全量视图（`argument`、`provider`、`prompt_version`、流式指标、成本、证据、版本）。
- 治理：邀请码列表 / 批量生成 / 禁用、注册策略读写、风控事件、提示词版本列表 / 草稿编辑 / 激活 / 回滚 / 预览（仅装配摘要）、域名规则列表与修改、L1 缓存统计与按 `url_hash` 删除、单任务预算读写、审计查询。
- 契约隔离修复：注册策略用例显式声明 `system_config`，避免管理端切换开关污染后续用例；用户列表用例按邮箱过滤。
- 未实现：`/admin/v1/stream` 实时指标 WS；`metrics` 的 `group_by` 拆分；提示词预览未真实调用模型；上游通道额度定时采集（只有读取快照）。

**代码**：`server/internal/repository/{admin,admin_ops}.go`、`server/internal/service/{admin,admin_users,admin_invites,admin_prompts,admin_rules,admin_tasks}.go`、`server/internal/dto/admin.go`、`server/internal/controller/admin/{admin,batches,invites,prompts,rules}.go`、`server/internal/controller/router.go`
**测试**：`server/testdata/contracts/rest/admin.*.json`（非管理员 403 / 指标 / 用户掩码 / 赠送积分 / 注册策略 / 预算 / 邀请码 / 任务全量视图 / 审计；`go test ./... -count=1` 全绿，69 条 REST 契约）

## 2026-12-10 08:38 F18 MSFV-knowledge 服务

- 新 Go 模块 `knowledge/`（`msfv-knowledge`）：独占 `rag` schema，通过内部 HTTP 提供页面查询、入库、检索与 probe 校验写入（D06）。
- 入库前校验：`fetch_status=ok` + 非空正文 + `verify_source ∈ {server_fetch, client_probe}`；TTL 钳制为「抓取日次日 ≤ expires_at ≤ 次月同日」。
- `POST /internal/rag/ingest`：upsert `rag.web_pages`；配置了 embedding 时同时写 `rag.retrieval_vectors`（`kind+text_hash` 唯一）与 `vector_page_links`，向量化失败**不影响页面入库**。
- `POST /internal/rag/probe`：仅接受拓展端回传的 `client_probe`；受 `RAG_VERIFY_ENABLED` 控制。
- `GET /internal/rag/page?url_norm=`：仅返回未过期页面，供 `web_fetch` L2。
- `POST /internal/rag/search`：embedding 后按 pgvector 余弦距离召回（`LIMIT 5`，按 `url_norm` 去重），异步更新命中计数；embedding 未配置或失败时返回空列表而不是 5xx。
- Embedding 客户端按 OpenAI 兼容 `/embeddings` 实现，端点 / Key / 模型 / 维度全部来自环境变量；维度与 `vector(1024)` 不一致时报错（不静默截断）。
- 未实现 / 未确认：Embedding 端点路径与输出维度仍待用真实 Key 核实（`docs/handoff.md` §4）；页面过期清理、`search_query` 向量与待校验队列未实现；无真实数据库集成测试（仅纯函数与 HTTP 客户端单测）。

**代码**：`knowledge/cmd/knowledge/main.go`、`knowledge/internal/rag/{validate,store}.go`、`knowledge/internal/embed/client.go`、`knowledge/go.mod`、`knowledge/Dockerfile`
**测试**：`knowledge/internal/rag/validate_test.go`（入库校验 / TTL 钳制）、`knowledge/internal/embed/client_test.go`（向量解析 / 维度不符 / 未配置；`cd knowledge && go test ./... -count=1` 通过）

## 2026-12-10 08:38 F22 部署骨架（compose / Dockerfile）

- `server/Dockerfile`、`knowledge/Dockerfile`：多阶段构建（golang:1.26-alpine → alpine），二进制 + `migrations/` + `prompts/` 进镜像；`server/.dockerignore` 挡住 `.env`。
- `compose/docker-compose.yml`：`postgres`(pgvector:pg17) / `redis`(7) / `migrate`(一次性，成功后 server 才启动) / `server`(18080) / `knowledge`(8081)；内存上限按 08 §8.1（768m / 128m / 384m / 256m），server 注入 `GOMEMLIMIT=320MiB`，密钥通过 `env_file: ../server/.env` 与 compose 变量注入。
- 已验证：`docker compose -f compose/docker-compose.yml config -q` 通过。
- 未实现：镜像未实际构建/启动验证；静态站点托管（用户端 / 管理端构建产物）与三端前端、拓展端均未实现；TLS 反代与备份策略未落地。

**代码**：`server/Dockerfile`、`knowledge/Dockerfile`、`server/.dockerignore`、`knowledge/.dockerignore`、`compose/docker-compose.yml`
**测试**：`docker compose config -q`（镜像构建与容器联调未验证，已在条目中标注）

## 2026-12-10 09:20 F19 用户端前端与契约生成器

- 仓库首次落地 `web/` 与根级前端工程：`package.json`（React 19 / Vite 6 / vitest 3 / TS 5.7）、`tsconfig.json`、`vitest.config.ts`。`npm run gen` 由契约生成 TS 类型与演示夹具，`npm run build` 产出 `web/user/dist/`（产物不入库）。
- 契约生成器：`tools/api-routes.js` 是与 `router.go` 对齐的 74 条路由表；`tools/build-web-types.js` 把 `server/testdata/contracts/` 的样本按「METHOD 路径模板」推导成 `web/shared/types/contracts.ts`（`ApiData` / `ApiBody` / `ApiCode` + `coveredRoutes` / `uncoveredRoutes`），请求体字段统一按可选处理（样本不证明必填）；无法匹配路由的样本、非 REST 样本与故意 404 样本（`rest/errors.not_found.json`）显式排除。`tools/build-web-assets.js` 生成 `web/shared/mock/contracts.js`（76 条样本）。两者都支持 `--check`，`npm run gen:check` 与 `web/test/types.test.ts` 守护漂移。
- 请求层 `web/shared/api/client.ts`：`?api=live&apiBase=...` 切真实后端、缺省演示模式；统一解包 `{code,message,data,trace_id}`，失败抛 `ApiError`（保留 `code` / `fields` / `retryScope` / `trace_id`）；access 只在内存，401 单飞 refresh 后重试一次；`Idempotency-Key` 覆盖文档 §4 列出的写接口；路径参数替换、查询串拼接、WS 工厂（演示模式返回内存桩）。会话持久化只写 refresh 与用户摘要，localStorage 不可用时降级为内存。
- 演示模式：`web/shared/mock/world.ts` 是可推进的内存世界，覆盖登录 / 注册 / 偏好 / Key / 积分 / 批次 / 标注任务 / 反馈 / 导出，含游标分页、用户态筛选、人工编辑（新版本、旧版转历史）、删除回退、重试双层额度、重新核查扣费、`human` 反馈不被 `copilot` 覆盖。
- 页面（`web/user/`）：登录/注册、概览（余额、可完成任务数、额度级别、最近批次）、批次列表与新建、批次详情（改名/切档、暂停/恢复/停止、粘贴批量入库、用户态筛选、导出预览）、标注任务详情（结论戳、证据反馈、人工编辑、删除/重试/重新核查、历史版本）、API Key（完整 Key 只展示一次）、积分与流水（类型/日期筛选、消费明细）、设置（默认档位、提醒阈值、邀请码升级、改密）、使用手册（04 §8 的用户承诺）。筛选条件全部走 URL；低额度横幅由服务端 `low_level` 驱动。
- 契约与测试夹具补齐：新增 `rest/{batches.patch,batches.stop,keys.disable.ok,tasks.get,tasks.edit.finish,credits.ledger.rows,credits.consume.rows,auth.preferences.reset}.json`，并给 `auth.me`、`batches.list/detail`、`tasks.list.state_pending`、`tasks.versions`、`tasks.edit`、`credits.balance.warn` 补全字段断言。`internal/contracttest` 的 seed 新增 `credit_ledger` 与 `consume_records` 两组种子。
- 部分 / 未实现：后端没有读取偏好的接口（只有 `PATCH /me/preferences`），设置页无法回显已保存的提醒阈值与开关，初始值取默认（需补 `GET /me/preferences` 契约后再回填）；`POST /credits/recharge`、`GET /orders/{id}` 无成功样本，类型手写在 `endpoints.ts`；用户端页面未消费 `/ws` 实时事件（`/ws` 的 `hello.app_key` 是拓展端凭据）；未跑真实后端 E2E（F19 的验证止于 vitest 与演示模式），未做浏览器截图验收；管理端 F20 未开始。

**代码**：`web/shared/api/{client,session,endpoints,errors,bootstrap}.ts`、`web/shared/domain/labels.ts`、`web/shared/mock/{world,adapter}.ts`、`web/shared/ui/{router,components,context,format}.tsx|ts`、`web/shared/ui/app.css`、`web/user/{main.tsx,App.tsx,vite.config.ts,index.html}`、`web/user/pages/*.tsx`、`tools/{api-routes,contracts,build-web-types,build-web-assets}.js`、`package.json`、`tsconfig.json`、`vitest.config.ts`、`server/internal/contracttest/{contract,seed_test,harness_test}.go`
**测试**：`web/test/{client,mock,world,scope,pages,types}.test.ts(x)` 69 条通过（`npm test`）；`server/testdata/contracts/rest/` 77 条 REST 契约全绿、`go test ./... -count=1` 20 包全 ok；`npm run build` 通过（`web/user/dist/` 309 KB JS / 11.7 KB CSS）

## 2026-12-10 10:37 F20 管理端前端

- 契约补齐：新增 26 条管理端契约样本（metrics 全量 / provider-quota 空与有快照 / 工具用量与明细 / 模型调用 / 成本归集 / 对账 / 用户详情与三种 PATCH / 批次与任务列表 / 邀请码列表与禁用 / 注册策略 / 风控事件 / 提示词列表·创建·编辑·激活·回滚·预览 / 域名规则与修改 / 缓存汇总与删除 / 预算读取 / 审计）。`contracttest` 的 seed 新增 `provider_quotas`、`tool_calls`、`model_calls`、`cost_logs`、`domain_rules`、`risk_events`、`prompts`，`results` 增加 `ttft_ms`/`ttaft_ms`/`tokens_per_sec`/`duration_ms`/`raw_response`/资源计数。REST 契约从 77 条增至 109 条。
- 契约匹配器支持 `<bool>` 占位符（actual 为布尔），此前只能校验字符串/数字。
- 后端口径修正（与 06/06 对齐）：管理端列表与明细时间统一输出 UTC；`/admin/v1/batches` 的 `owner_id` 输出公开 id；任务详情当前版本 `task_id` 用任务 id；工具/模型调用的 `task_id` 过滤按公开 id 子查询（此前拿字符串比 bigint，恒为空）；RAG 层级补 `l1/l2/l3/miss` 零值；任务详情 `cost` 无成本记录时返回三项 0 而不是空对象。
- 管理端前端 `web/admin/`：独立入口与 Vite 配置，复用 `web/shared/api/client.ts`、生成的类型与 UI 组件；`role=admin` 才放行，普通账号显示 403 提示；演示模式邮箱含 `admin` 即为管理员，会话里的角色会恢复演示世界。
- 页面：仪表盘（窗口指标、流式 P50/P95、成本、通道三窗口水位与手动切备用）、用户列表与详情（等级/状态/角色治理 + 赠送积分）、标注任务列表与全量详情（argument、provider、prompt_version、资源、流式指标、成本拆分、版本）、批次、工具与成本（用量/调用/模型调用/成本归集四个标签）、计费与对账、注册治理（公开注册开关、邀请码、风控事件）、提示词（列表/新建/编辑/激活/回滚/预览）、域名规则、预算与缓存、审计。筛选与标签状态全走 URL。
- 演示数据：`web/shared/mock/admin.ts` 提供与契约同形的管理端世界（指标、额度、用户、任务全量视图、提示词、规则、审计等），操作会推进状态并写演示审计。
- 浏览器验收：Playwright 实测管理端登录 → 仪表盘 → 额度 → 工具 → 用户详情 → 任务详情（argument 可见）→ 提示词/注册/预算页面，控制台除 favicon 404 外无错误；用户端回归登录 → 概览正常。
- 与 06/06 的已知差异（未实现，页面已标注）：`metrics` 缺 `latency`/`alerts`/`group_by`，`success` 两项都按「完成/(完成+失败)」近似；`provider-quota` 缺 `plan`/`estimated`/`checked_at`；`tool-calls` 明细缺 `task_id`/`fact_id`/`target_hash`/`page_id`；`model-calls` 缺 `trace_id`/`task_id`/`attempt`/`retry_count`；`cost-summary` 缺成功率与重试率；任务详情的 `model_calls`/`tool_calls` 是计数而非数组，缺 `server_version`/`errors`/逐轮 `turns`；`reconcile` 缺 `notes`；用户详情 `last_active_at` 恒为 null；域名规则不支持排序与游标；缓存只有条目数；提示词列表不返回 blocks、预览不调模型、无灰度放量；`WS /admin/v1/stream` 未实现，页面未消费实时事件。

**代码**：`web/admin/{main.tsx,App.tsx,vite.config.ts,index.html}`、`web/admin/pages/*.tsx`、`web/shared/mock/admin.ts`、`web/shared/mock/respond.ts`、`web/shared/mock/world.ts`、`web/shared/api/{endpoints,bootstrap,session}.ts`、`tools/api-routes.js`、`server/testdata/contracts/rest/admin.*.json`、`server/internal/contracttest/{contract,seed_test,harness_test}.go`、`server/internal/contracts/match.go`、`server/internal/{service,repository}/admin*.go`
**测试**：`web/test/admin.test.tsx` 7 条 + 全量 `npm test` 77 条通过；`server/testdata/contracts/rest/` 109 条契约全绿、`go test ./... -count=1` 全 ok；`npm run build:admin` 产出 346 KB JS；Playwright 浏览器验收（截图在 `temp/`，不入库）

## 2026-12-10 11:01 F21 拓展端（Chrome MV3）

- `extension/manifest.json`：MV3，`side_panel` 常驻侧边栏、`background` service worker（module）、content script 注入 `<all_urls>`，权限按 03 §4.5（`storage/tabs/tabGroups/scripting/sidePanel/webNavigation/downloads`）。`extension/dist/` 与 `extension/sidepanel/dist/` 为构建产物，不入库。
- `page-process`（`src/page-adapter.js` + `src/content.js`）：按卡片标题（`Fact_ID` / `待改写事实点` / `完整Query`）读正文；`batch_id` 从页面标题 `_batch<token>_` 提取（多值/无命中返回 null，不填默认值），兜底 h1–h3、`[data-msfv-task-id]`、`/task/<id>`；写入走原生 value setter + `input`/`change`（React 受控组件可用），采纳情况按中文 radio 的 `value` 点 label；证据链接按 URL 归一后去重、每行一条；逐字段比对（最多由调用方重试），`rewrite` 才写改写后事实点。
- 提交判定：按文本全等找按钮，点击后 3 秒内轮询「按钮消失 / 变忙 / 文案变化 / 出现反馈元素 / 表单被清空」任一成立即视为平台已接收；否则保留证据并上报 `confirm_retry` 分支。
- `background`（`src/background.js`）：broker 信封统一扇出（`__broker` 外的消息一律丢弃）、`/api` 跨域代理（附 `X-Api-Key`）、证据组 tab 创建与折叠、`webNavigation` / `downloads` 事件采集、探测缓存（5 分钟）、隐藏 tab 探测入口。长连接不在 background。
- `copilot`（`src/judge.js` + `src/copilot.js`）：`raw_key_text` 子串匹配（原文优先、归一化兜底，不分词），`all/partial/none/n/a` 与命中率；页面状态 `ok/error/error_custom/redirect_home/download/login_required/n/a`；错误页与「正文全不命中」自动置无关（`source = copilot, reason = page_error|text_missing`），下载类/登录页/无 key 不自动置无关；`human` 不被 copilot 覆盖。
- `sidepanel`（React 19 + Vite，`sidepanel/`）：工作台（状态呼吸点、今日提交走 `GET /stats`、进度与队列、当前任务卡片、证据前缀+正文双层染色与文案、人工反馈、人工编辑、预览队列）、配置（后端地址 / 应用 key / 数据源 / 档位 / queueLength / preloadSize / exportPageSize / copilot / 选择器版本只读）、日志（上限 800、清空/复制）。WS 客户端在 sidepanel：hello → 心跳 30s（连续 2 次无 pong 重连）→ 1/2/4/8/16/30s 退避；游标存 sessionStorage；按 `batch_id` 归域，其他窗口事件只计数；断线只读；`task.submit` / `task.review` / `feedback.submit` / `probe.report` 走 WS，长连接不可用时 REST 兜底提交。
- `xlsx-process`（`src/xlsx.js`）：表头归一与自动列映射、AND 筛选（空串表示空值）、空陈述过滤、5000 行上限、`row_seq` 重排、作业流程映射与默认动作；导出为双 sheet（处理前/处理后）、证据列换行与 `wrapText`、按 `exportPageSize` 分页、`seq_ok=false` 拒绝生成、文件名 `YYYY-MM-DD-HH-mm-ss-AFCresult.xlsx`。sidepanel 提供导入/导出按钮。
- 样例页 `extension/demo/platform.html` 复刻 03 §4 的 DOM（页头 `_batch38_`、三张卡片、radio/textarea、两个提交按钮），并模拟「提交后换下一题」，用于适配器回归与浏览器验收。
- 浏览器验收：Playwright 打开 sidepanel 构建产物（预览模式，无 chrome runtime）→ 点开始 → 演示世界返回 `task.created` 与 `batch.state`，任务卡片/证据染色/编辑区渲染；回填并提交后自动进入下一题；配置页与样例页提交换题均正常，控制台除 favicon 404 外无错误。
- 未验证 / 未实现：未在真实 Chrome 里 `--load-extension` 装载（当前工具只能预览构建产物，content script 与 background 的联调靠 jsdom 单测覆盖）；隐藏 tab 探测只留了入口，实际走 background `fetch` 代理；选择器表在线下发未接（版本只读展示）；自动提交间隔只保留开关；xlsx 的筛选/列映射/流程规则编辑 UI 未做（解析层已支持，导入时用自动匹配与默认动作）；sidepanel 打包 742 KB（SheetJS 未拆包）；`probe.report` 只上报命中结果、`page_state` 传空串表示不更新。

**代码**：`extension/manifest.json`、`extension/src/{task-id,judge,page-selectors,page-adapter,broker,copilot,xlsx,loop-core,content,background}.js`、`extension/sidepanel/{main.tsx,App.tsx,config.ts,bridge.ts,ws.ts,vite.config.ts,sidepanel.css,index.html}`、`extension/demo/platform.html`、`extension/package.json`、`web/shared/api/client.ts`（新增 `X-Api-Key` 鉴权）
**测试**：`extension/test/{task-id,judge,xlsx,adapter,broker-copilot,loop-core}.test.js` 38 条通过（`npm --prefix extension test`）；`npm --prefix extension run build` 通过（content/background 打包 + sidepanel 742 KB JS）；`npm test` 77 条、`go test ./... -count=1` 全 ok；Playwright 预览验收

## 2026-12-10 11:35 F22 拆分为 F23–F28

- 原 F22 同时包含镜像构建、静态托管、反向代理/TLS、备份、拓展打包与 CI，颗粒度过大；拆成六项，F22 收窄为「部署骨架」。
- F22 保留 `compose/docker-compose.yml`、两个 Dockerfile、migrate 一次性服务与 `docker compose config` 校验（已完成，commit `chore(deploy):新增镜像与 compose 编排`）。
- F23 镜像构建与全栈联调、F24 静态站点托管、F25 反向代理与访问控制、F26 备份与恢复、F27 拓展打包与发布、F28 CI 流水线与门禁；依赖与状态见 `docs/feature-list.md`，下一步顺序见 `docs/handoff.md` §3。
- 只调整计划文档，未改代码。

**代码**：无（仅 `docs/feature-list.md`、`docs/handoff.md`）
**测试**：无（文档变更，不涉及可执行行为）

## 2026-12-10 12:05 F23 镜像构建与全栈联调

- 两个 Dockerfile 修复构建网络：增加可覆盖的 `GOPROXY`（默认 `https://goproxy.cn,direct`），解决容器内无法访问 `proxy.golang.org` 的问题；server 镜像同时构建 `msfv-smoke`。
- 新增 `create-admin` 子命令（`internal/ops.EnsureAdmin`）：创建或提升管理员、重设密码、幂等；全新部署不再依赖手写 SQL。
- 新增 `cmd/smoke`：healthz → 登录 → 建 Key → 建批次 / 入库 / 任务列表 / 导出（`seq_ok`）→ WS hello/ping → MCP `initialize` / `tools/list`；失败非零退出。
- compose 补齐 `server` / `knowledge` healthcheck（`wget /healthz`），`server` 等 `knowledge` healthy 再启动；四个常驻服务 `restart: unless-stopped`。
- `scripts/smoke-stack.sh`：`up -d --build` → 等 healthz → 幂等 create-admin → 容器内跑 smoke。
- 实测（Docker 29.9.3）：镜像 `msfv-server` 34.9MB、`msfv-knowledge` 30MB；五个服务全部 healthy，migrate 正常退出；`smoke-stack.sh` 全 PASS；`docker stats` 内存 server 10.4MiB / knowledge 6.8MiB / postgres 30.3MiB / redis 4.0MiB（限额 384/256/768/128MiB）。

**代码**：`server/internal/ops/{admin,admin_test}.go`、`server/cmd/smoke/main.go`、`server/cmd/server/main.go`、`server/Dockerfile`、`knowledge/Dockerfile`、`compose/docker-compose.yml`、`scripts/smoke-stack.sh`
**测试**：`go test ./internal/ops` 通过；`go test ./... -count=1` 全 ok；`scripts/smoke-stack.sh` 在真实容器栈上 8 项 PASS

## 2026-12-10 12:06 F25 反向代理与访问控制

- 新增宿主机反向代理示例：`deploy/Caddyfile.example` 与 `deploy/nginx.conf.example`，覆盖 TLS 终止（D08）、`/ws` 的 Upgrade、120s 读写超时、8m 正文上限、HSTS / nosniff / Referrer-Policy。
- 管理端访问控制在代理层：`/admin/`（页面与 `/admin/v1/*`）按来源 IP 白名单放行，其余 403；应用内 `role=admin` 校验保持不变，两层不互相替代。
- `docs/deploy/proxy.md`：拓扑、部署命令、验证清单（TLS、WS、白名单、普通用户 403、大请求）。
- 状态为「部分」：示例只做了花括号与关键指令的静态校验；当前环境无法拉取 Caddy/Nginx 镜像（Docker Hub 不可达），**未执行 `caddy validate` / `nginx -t`**，上线前必须在目标机校验；静态页面路由依赖 F24。

**代码**：`deploy/Caddyfile.example`、`deploy/nginx.conf.example`、`docs/deploy/proxy.md`
**测试**：Node 静态检查（花括号配对、关键指令存在）通过；真实代理二进制校验未执行（见上）

## 2026-12-10 12:07 F26 备份与恢复

- `scripts/pg-backup.sh`：`pg_dump -Fc --no-owner --no-privileges` 输出到 `backups/msfv-<时间戳>.dump`，校验文件头必须为 `PGDMP`，按 30 天删除过期全量。
- `scripts/pg-restore.sh`：还原到 `msfv_restore_<时间戳>` 临时库，打印 `users / annotation_tasks / verify_results / credit_ledger` 行数；默认演练后删除，`--keep` 保留。
- `compose/docker-compose.backup.yml`：`archive_mode=on`、`archive_timeout=300`、归档命令写入 `backups/wal`；`docker compose -f ... -f ... config -q` 通过。
- `docs/deploy/backup.md`：策略表（PG 全量 + WAL、Redis 不备份）、每日 cron、恢复演练步骤、生产切换顺序、RPO ≤5 分钟 / RTO ≤30 分钟。
- 实测：备份文件 75,670 字节；恢复演练创建 → 还原 → 行数校验（users 1 / annotation_tasks 6）→ 删除临时库全程通过；`pg_switch_wal()` 后 `backups/wal` 出现 `000000010000000000000002`。

**代码**：`scripts/pg-backup.sh`、`scripts/pg-restore.sh`、`compose/docker-compose.backup.yml`、`docs/deploy/backup.md`
**测试**：备份 + 恢复演练 + WAL 归档实测通过；`docker compose config -q` 通过

## 2026-12-10 12:08 F27 拓展打包与发布

- `tools/pack-extension.js`：校验 manifest_version=3、manifest 与 `extension/package.json` 版本一致、权限集合与 03 §4.5 完全相同、`<all_urls>`、manifest 引用文件与 `dist/content.js` / `dist/background.js` / `sidepanel/dist/index.html` 存在；扫描包内文本后产出 `dist-packages/msfv-extension-<version>.zip`，支持 `--check` 只校验不写盘。
- `tools/leak-scan.js`：从 `server/prompts/defaults.json` 的 blocks 提取句子级关键词（≥12 字），扫描构建产物与拓展包；另检测 `OPENCODE_API_KEY` / `DEEPSEEK_API_KEY` / `DS_WEBSEARCH_KEY` / `sk-*` / `ak_live_*`；命中即失败。根脚本 `npm run leak:scan`。
- `tools/gen-extension-icons.js`：纯 Node 生成 16/48/128 PNG 图标（无 canvas 依赖），写入 manifest 的 `icons` 与 `action.default_icon`。
- `extension/STORE.md`：商店文案、逐项权限用途、隐私说明、发布前检查清单、版本与产物规则。
- 实测：拓展测试 41 条通过（含打包/泄漏）；`node tools/pack-extension.js` 产出 252.3KB / 10 个文件；`npm run leak:scan` 扫描三端构建产物 11 个文本文件通过。

**代码**：`tools/pack-extension.js`、`tools/leak-scan.js`、`tools/gen-extension-icons.js`、`extension/icons/*`、`extension/manifest.json`、`extension/STORE.md`、`extension/test/pack.test.js`
**测试**：`npm --prefix extension test` 41 条通过；打包与 `--check`、`npm run leak:scan` 实测通过

## 2026-12-10 12:09 F28 CI 流水线与门禁

- 新增 `.github/workflows/ci.yml`，四个并行 job：
  - `go`：gofmt 空输出、`go vet`、`go test ./... -count=1`（teststack 用 runner 自带 Docker 起临时 PG+Redis）、构建 `cmd/server` 与 `cmd/smoke`；
  - `web`：`npm ci` → 契约生成 → vitest → 用户端构建 → 管理端构建 → 泄漏扫描；
  - `extension`：`node --test` → 构建 → `pack-extension --check` → 打包并上传 zip 产物；
  - `image`：构建 server / knowledge 镜像并打 `git sha`。
- 触发：`push main` 与 PR；`concurrency` 按 ref 取消旧任务。
- 状态为「部分」：工作流已通过 YAML 解析校验，本地逐项执行了等价命令（go fmt/vet/test、`npm ci` 之外的同序列、拓展测试与打包、镜像构建），但**尚未在 GitHub 上实际运行过**。

**代码**：`.github/workflows/ci.yml`
**测试**：YAML 解析通过；本地等价步骤全绿（`go test ./...`、`npm test`、`npm --prefix extension test`、三端构建、`leak:scan`、`pack-extension`、`docker compose build`）

## 2026-12-14 10:30 F29 生产构建默认 live、demo 显式

- `web/shared/api/client.ts`：新增 `defaultClientMode()`，按构建期 `VITE_API_MODE` 覆盖；未设置时生产构建（`import.meta.env.PROD`）默认 `live`，开发 / 测试默认 `demo`；`?api=demo` 显式进入演示，`?api=live` 保持兼容。
- `VITE_API_BASE` 作为真实模式下的默认 base URL（未设置时回退同源）。

**代码**：`web/shared/api/client.ts`（`defaultClientMode` / `resolveClientConfig`）
**测试**：`web/test/client.test.ts` 12 条通过（新增「`?api=demo` 显式」与「传入默认模式」两条）

## 2026-12-14 10:31 F30 登录 / 注册限流

- `server/internal/config/config.go`：新增 `AUTH_RATE_LIMIT_WINDOW` / `AUTH_RATE_LIMIT_ACCOUNT` / `AUTH_RATE_LIMIT_IP`，默认 15m / 5 / 20。
- `server/internal/repository/cache/ratelimit.go`：Redis ZSET 滑窗 Lua 脚本，返回是否放行与建议 `Retry-After`。
- `server/internal/controller/middleware/ratelimit.go`：账号键取请求体 `email`（读取后恢复 body），IP 键仅回环时信任 `X-Forwarded-For`；命中返回 `429 E_RATE_LIMIT` + `Retry-After`。
- `server/internal/controller/router.go`：挂到 `/auth/register`、`/auth/login`、`/auth/password/forgot|reset|change`；`compose/docker-compose.yml` 注入三个默认值。

**代码**：`server/internal/config/config.go`、`server/internal/repository/cache/ratelimit.go`、`server/internal/controller/middleware/ratelimit.go`、`server/internal/controller/router.go`、`compose/docker-compose.yml`
**测试**：`server/internal/controller/middleware/ratelimit_test.go`（body 恢复、IP 取值、关闭时 no-op）与 `server/internal/contracttest/ratelimit_test.go`（滑窗放行/拒绝、Retry-After 范围、HTTP 第 3 次返回 `429 E_RATE_LIMIT`）通过

## 2026-12-14 10:31 F31 管理员重置密码（内测 D31）

- `POST /admin/v1/users/{user_id}/password-reset`：管理员直接设置新密码，复用密码强度校验；撤销该用户全部 refresh 家族并写审计 `password_reset_admin`。
- `POST /auth/password/forgot` 文案改为「重置请求已提交」，内测期不投递邮件；`ResetPassword` 接口保留。

**代码**：`server/internal/controller/admin/admin.go`、`server/internal/controller/router.go`、`server/internal/service/admin_users.go`、`server/internal/dto/admin.go`、`server/internal/controller/user/auth_extra.go`、`server/testdata/contracts/rest/admin.reset_password.json`、`tools/api-routes.js`
**测试**：`go test ./internal/contracttest` 中 `TestRESTContracts/admin.reset_password` 通过（只校验响应；旧密码失效未单独断言）

## 2026-12-14 10:32 F33 账号注销与隐私 / 协议页面（D34）

- `DELETE /me`：JWT 专用；事务内撤销全部 refresh 家族、禁用全部 API Key、写 `users.deleted_at` 并置 `status = deleted`；已结算流水与审计保留。
- 迁移 `0002_users_deleted_at.sql`；`users` 模型与仓库补 `deleted_at` / `SoftDelete`；用户状态枚举补 `deleted`。
- 前端：新增 `/privacy`、`/terms` 页面（未登录可访问），设置页加「注销账号」二次确认，手册补 AI 辅助判断、注销与协议链接；演示世界支持 `DELETE /me`。

**代码**：`server/migrations/0002_users_deleted_at.sql`、`server/internal/repository/{models_user.go,user.go}`、`server/internal/service/auth_extra.go`、`server/internal/controller/user/{auth.go,auth_extra.go}`、`server/internal/controller/router.go`、`server/internal/dto/user.go`、`server/testdata/contracts/rest/auth.delete_me.json`、`web/user/pages/{Legal.tsx,Settings.tsx,Manual.tsx}`、`web/user/App.tsx`、`web/shared/api/endpoints.ts`、`web/shared/mock/world.ts`、`tools/api-routes.js`
**测试**：`contracttest/auth.delete_me` 通过；`web/test/pages.test.tsx` 10 条通过（含注销流程与隐私/协议页）。**部分**：30 天后的物理清理任务尚未实现

## 2026-12-14 10:32 补全 F12：未确认上游工具不注册（D32）

- `server/internal/service/engine.go`：抽出 `newToolRegistry`，只注册 `web_search` / `web_fetch` / `RAG_search`；`get_stock_data` / `get_weather` 保留 `stubs.go` 代码但不再注册。

**代码**：`server/internal/service/engine.go`（`newToolRegistry`）
**测试**：`server/internal/service/engine_tools_test.go` 通过（已确认工具存在、未确认工具缺席）

## 2026-12-14 10:32 拓展默认后端地址改为生产 API 域名（D29）

- `extension/sidepanel/config.ts` 的 `DEFAULT_CONFIG.apiBase` 从 `http://127.0.0.1:18080` 改为 `https://api.msfv.liushang.cyou`。

**代码**：`extension/sidepanel/config.ts`
**测试**：常量默认值变更，无行为分支；未新增单测，由真机联调（E01）验收

## 2026-12-14 10:33 清理静态托管残留配置（D26）

- `Config.StaticDirs` 与 `MSFV_STATIC_DIR` / `STATIC_DIR` 读取逻辑已无使用点，删除；服务端不再承载前端静态路由。

**代码**：`server/internal/config/config.go`
**测试**：`go test ./internal/config ./internal/controller/...` 通过（`go build ./...` 通过）

## 2026-12-14 10:40 F24 Vercel 配置与部署说明（部分）

- 新增 `web/user/vercel.json`、`web/admin/vercel.json`：Root Directory 分别为 `web/user` / `web/admin`，安装与构建命令回到仓库根执行，输出 `dist`，SPA 回退到 `index.html`。
- 新增 `docs/deploy/vercel.md`：两个项目的设置、`VITE_API_MODE=live` / `VITE_API_BASE`、预览环境策略、域名与验收清单。

**代码**：`web/user/vercel.json`、`web/admin/vercel.json`、`docs/deploy/vercel.md`
**测试**：JSON 解析通过；`npm run build` 与 `npm run build:admin` 通过；**未在 Vercel 实际部署**（无项目凭据）

## 2026-12-14 10:39 F34 免责声明与协议页（部分）

- 标注任务详情页新增常驻提示「结论由模型与检索辅助生成，可能存在错误，请以来源原文为准并自行复核」。
- 使用手册补充「AI 辅助判断」「账号注销」「政策与协议」三节；`/privacy`、`/terms` 未登录可访问。
- 准确率样本回放评估仍未实现（样本在 `docs/examples/示例数据-115条.xlsx`）。

**代码**：`web/user/pages/{TaskDetail.tsx,Manual.tsx,Legal.tsx}`、`web/user/App.tsx`
**测试**：`web/test/pages.test.tsx` 10 条通过（含详情页免责提示、隐私/协议页、注销流程）
