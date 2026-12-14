# 08 CI/CD 与测试

> 两类维度交叉：**按测试范围**分单元 / 集成 / 端到端；**按被测试者**分服务端 / 拓展端 / 用户端 / 管理端。
> 本文件定义每一格的归属、工具、命令、通过标准与流水线。
> 契约样本的唯一性规则见 §3；本项目的硬约束是「不允许内联期望值」。

## 1. 测试矩阵

|  | 单元测试 | 集成测试 | 端到端测试 |
|---|---|---|---|
| **服务端** | `go test ./internal/...`（domain / msvcErrors / agentTool / LLM / jwt / parse） | `go test ./internal/contracttest`（临时 PG + Redis + httptest）；`./internal/livetest`（真跑 `cmd/server`）；MCP 端点契约（`tools/list` / `tools/call`） | 容器内起 `MSFV-server` + `pgvector` + `MSFV-knowledge`，用 harness 提交陈述到拿到结果 |
| **拓展端** | `node --test extension/test/`（xlsx 导出、选择器、状态映射） | sidepanel + 假 server（mock WS 与 REST），验证核心 loop 与断线恢复 | 真实 Chrome + 样例作业页（`extension/demo/platform.html`）+ 真实 `cmd/server` |
| **用户端** | `vitest`（`web/test/*.test.ts`）：纯函数、formatter、状态映射 | 页面组件 + mock adapter（演示模式），断言渲染与交互 | 真实浏览器 + 真实后端：注册 → 建 key → 上传 → 查看标注任务 → 编辑 → 删除 |
| **管理端** | `vitest`：表格格式化、过滤器构造、指标计算 | 页面组件 + mock adapter | 真实浏览器 + 真实后端：登录 → 各面板数据非空 → 关键操作写审计 |

**原则**：越往下成本越高、越慢、越不稳；**能用单元测就不用集成测，能用集成测就不用 E2E**。
E2E 只覆盖**跨进程的链路**与**难以用 mock 复现的行为**（真实模型、真实页面、真实支付回调）。

## 2. 服务端

### 2.1 单元测试

| 包 | 覆盖 | 关键用例 |
|---|---|---|
| `domain/enum` | 双向枚举映射 | **必须覆盖全部枚举值**，新增枚举漏映射要立刻失败 |
| `domain/explain` | `explanation` 拼装 | 单 / 多子事实点、空 `head`/`tail`、全部 `unrelated` 时的「证据不足」分支 |
| `domain/budget` | 预算上限计算 | 按 `rigor` 分档；默认值与契约常量一致 |
| `domain/pricing` | 单价与成本 | 工具成本与模型成本**分别**计算；峰谷时段 |
| `msvcErrors` | 折叠表 | **表驱动**覆盖 `transient` / `model` / `internal` / `permanent` / `user_action` / `protocol` 全部分类 |
| `dto` | 白名单投影 | `ToTaskView` 产出的 JSON **不含** `argument` / `provider` / `prompt_version` / 成本字段 |
| `agentTool` | 工具注册与预算 | 注册查找；触顶返回结构化错误描述而非异常；缓存命中路径 |
| `LLM` | 流式解析与指标计量 | SSE chunk 拼接；TTFT = 首个非空 delta 到达时刻 − 请求发出时刻；TTAFT 仅 `turn_index ≥ 1` 计算；token/s = 输出 token ÷ 生成阶段耗时；空响应 / 中途断流 |
| `jwt` | 令牌签发与轮换 | 过期拒绝；家族重放检测触发整族撤销 |
| `service/verify/parse` | 输出解析 | 全量合法 / 缺 `raw_key_text`（质量缺陷）/ 非法枚举 / `rewrite` 无改写 / `authority = null` |

**要求**：

- 单元测试**不连数据库、不发网络请求**；需要时间的用 `utils.Clock` 注入。
- 表驱动优先；同一逻辑的多分支用一个表加 `t.Run` 子测试。

### 2.2 集成测试

**`internal/contracttest`**：

- 用 `httptest` 起 gin engine，不依赖容器里的 `MSFV-server`。
- 自己起一套临时 PostgreSQL + Redis（`internal/teststack`），跑完 `down -v`。
- 读 `server/testdata/contracts/` 的 JSON，走 `internal/testcase.Load` 填入调用方结构体，
  `Bind` 替换 `$NAME$` 运行期标识符。
- **`contracttest` 与 `livetest` 必须各起一套栈**——两者都会 TRUNCATE / FLUSHDB，
  共用库时默认并行的 `go test ./...` 会互相踩。

```bash
go test ./... -count=1        # 默认并行即可全绿；没有任何 skip（Docker 可用时）
```

变量优先级：显式 `MSFV_CONTRACT_DSN` / `MSFV_LIVE_DSN` → 不起容器用你的库；
`MSFV_TEST_STACK=off` → 强制跳过；Docker 未启动 → 两个包按原行为 skip（单测不受影响）。

**`internal/livetest`**：以子进程真跑 `cmd/server`，用真实 HTTP / WS / MCP 打，覆盖「启动装配是否正确」——
包括配置加载、路由注册、迁移执行、CORS、健康检查、MCP 握手与 `tools/list`。

### 2.3 端到端测试

**harness**：容器内起 `MSFV-server + pgvector + MSFV-knowledge`（`compose/docker-compose.yml`），
用脚本提交陈述并轮询结果。覆盖：

| 场景 | 断言 |
|---|---|
| 页面采集首次提交 | 隐式建批次、标注任务落库、状态到 `confirm_queued`、扣费 1 次；`model_call_logs` 有 `ttft_ms` |
| 批量入库 100 行（含 3 行空陈述） | 客户端过滤 3 行空陈述 → 97 行入库、97 条走模型、导出 97 行且 `seq_ok` |
| 积分不足 | 标注任务 `verify_blocked`、批次 `paused`、**不发起模型调用**、不计费 |
| 预算触顶 | `budget_exhausted` 且**不计费** |
| 并发幂等 | 同一 `(owner, task, fact_id)` 并发提交两次 → 只建一条、只扣一次 |
| 断线重连 | 断开 → 继续提交 → 重连补发 → 无遗漏、无重复 |
| MCP 调用 | `initialize` → `tools/list` 含 `verify_fact` → `tools/call` 返回用户可见结构且不含 `argument` |
| 流式指标落库 | 一次含工具调用的核验产生 ≥ 2 行 `model_call_logs`，首轮有 `ttft_ms`、工具后有 `ttaft_ms` |

### 2.4 真实链路评估（未实现）

用 `docs/examples/示例数据-115条.xlsx` 的样本集回放，与人工标注比对准确率（D35）。
**当前状态：未实现**，需要真实 key 与人工标注样本；不属于 CI 门禁，按批次手动跑并记录到 `docs/feat.md`。

## 3. 契约样本集

### 3.1 唯一事实来源

```
server/testdata/contracts/          ← 手写，唯一来源
        ├──▶ internal/testcase ──▶ 测试脚本（结构体指针 + 运行期标识符）
        ├──▶ cmd/contractgen   ──▶ generated/{msfv.apifox.json, requests.http, apifox-test-cases.json}
        └──▶ tools/build-web-assets ──▶ web/shared/types/（TS 类型与 mock）
```

**生成产物不手改**：`generated/` 与 `web/shared/types/` 都必须从契约重新生成。
改契约后不重跑生成器 → 类型与后端漂移 → 由测试守护（§3.4）。

### 3.2 两种占位符分工固定

| 语法 | 出现位置 | 语义 | 解析者 |
|---|---|---|---|
| `$NAME$`（`$BASE_URL$`、`$API_KEY$`、`$CLAIM_ID$`…） | `request` / `fixtures` | 运行期替换成真实值 | `testcase.Bind` |
| `<name>`（`<uuid>`、`<iso8601>`、`<number>`） | `expected` | 只校验类型 / 格式 | `contracts/match` |

- **不得互换**：`$...$` 出现在 `expected` 里不会被解析（当普通字符串比较）；
  `<...>` 出现在 `request` 里会原样发给服务端。
- 未知标识符**即失败**（不做「原样保留」），否则拼错会变成请求打到字面量路径，失败原因错位。

### 3.3 目录与覆盖清单

```
server/testdata/contracts/
├── rest/
│   ├── auth.register.{invite,public,rejected}.json
│   ├── auth.{login,refresh}.json
│   ├── keys.{create,list}.json
│   ├── batches.create.json
│   ├── batches.tasks.{ok,rejected,seq_gap,duplicate}.json
│   ├── tasks.{list,stats}.json
│   ├── tasks.get.{ok,not_own}.json
│   ├── tasks.retry.{task_limit,user_limit}.json
│   ├── tasks.recheck.json
│   ├── tasks.delete.restore.json
│   ├── feedback.submit.json
│   ├── credits.balance.{warn,critical}.json
│   └── export.data.json
├── mcp/
│   ├── tools.list.json
│   ├── verify_fact.{ok,bad_key}.json
│   └── batch.create.json
├── ws/
│   ├── hello.{json,bad_key.json}
│   ├── task.submit.{new,idempotent,partial_fail}.json
│   ├── probe.report.json
│   └── reconnect.{replay,truncated}.json
├── errors/
│   ├── folding.{transient,model,quota,retry_limit}.json
│   └── detail.{user_absent,admin_present}.json
├── parse/
│   ├── full.{valid,missing_raw_key_text}.json
│   ├── lite.flat.json
│   └── invalid.{authority_null,bad_enum,rewrite_no_task}.json
├── billing/
│   └── {insufficient,charged_on_ready,not_charged_on_budget,retry_free}.json
└── budget/
    └── {search_hit,token_hit}.json
```

**最小覆盖要求**（每一项都必须有一条样本）：

| 分组 | 验证点 |
|---|---|
| 账号 | 邀请码注册得 `cobuilder`；公开注册得 `basic` 且 `rigors` 不含 `lite`；风控拒绝；登录错误不区分原因；refresh 轮换与旧 token 失效 |
| Key | 完整 key 仅创建时返回；列表不含完整 key |
| 批次 | `created` 第一次 `true`、第二次 `false`；`batch_id` / `batch_name` 二选一定位；`resume` 只对 `paused` 生效 |
| 标注任务 | 详情不含 `argument`；他人标注任务返回 `E_NOT_FOUND`（不是 403）；重试双层额度各一条；删除回退 |
| 反馈 | 批量提交逐条结果；`copilot` 不覆盖 `human` |
| 批量入库 | 全部接受 / 任一行非法 → 整请求 400 + `rejected_rows` / `row_seq` 不连续整请求 400 / 重复 `fact_id` 整请求 400、不重复计费 |
| 积分 | `low_level` 两档；充值占位返回 `E_PAYMENT_UNAVAILABLE` |
| WS | 缺 `last_event_id` 首连不补发；超窗 `replay_truncated`；幂等不重复建；部分失败不整批回滚 |
| 错误码 | `transient`/`model` → `E_INTERNAL`；`E_QUOTA_EXCEEDED` 原样；`E_RETRY_LIMIT` 带 `scope` |
| 解析 | 缺 `raw_key_text` 按质量缺陷；`authority = null` 按 `false`；`bad_enum` 失败 |
| 计费 | 成功扣费、预算耗尽不计费、重试不计费、余额不足不发起调用 |
| 预算 | 第 4 次 `search` 被拒；超 32768 终止 |
| 流式指标 | 首轮 `ttft_ms` 非空且 `ttaft_ms` 为 null；含工具调用时第二轮 `ttaft_ms` 非空；`tokens_per_sec > 0` |
| MCP | `tools/list` 的工具名与 Schema 与 `agentTool` 注册表一致；`tools/call` 不返回 `argument` |

### 3.4 守护测试

| 测试 | 作用 |
|---|---|
| 契约结构校验 | 每个 JSON 的 `id` 全局唯一、`doc` 非空、`expected` 结构合法 |
| 生成器可复现 | 两次生成产物字节一致；产物 hash 与上次一致（防手改 `generated/`） |
| 类型同步 | `web/shared/types/` 与契约一致（漂移即失败） |
| 折叠表覆盖 | `errors/` 样本覆盖 `msvcErrors` 码表里的每个分类 |

## 4. 拓展端

### 4.1 单元测试

```bash
cd extension && node --test test/
```

| 文件 | 覆盖 |
|---|---|
| `test/export.test.js` | xlsx 组装：单页 / 多页 / 5000 行 / 双 sheet / `row_seq` 不连续时拒绝生成 / 证据链接换行与 `wrapText` |
| `test/task-id.test.js` | `_batch<token>_` 提取：正常、前后缀变化、多个不同值返回 `null`、无匹配返回 `null` |

**新增的选择器与状态映射必须补单测**——它们是纯函数，测试成本极低。

### 4.2 集成测试

sidepanel + **假 server**（内存 mock 的 WS 与 REST），验证核心 loop：

| 场景 | 断言 |
|---|---|
| 正常一轮 | 提交 → 收 `task.created` → 渲染 → 回填 → 提交 → 上报 `task.review` |
| 断线 | 提交被禁用；反馈进本地队列；重连后补传 |
| 多窗口 | 收到其他 `batch_id` 的事件不切换当前标注任务、不探测 |
| 回填失败 | 字段级不一致被逐个报出，进入 `confirm_retry` 分支 |
| 提交未生效 | 5 条判据全不成立时保留证据显示并记 warn |

### 4.3 端到端测试

真实 Chrome（`--load-extension`）+ `extension/demo/platform.html` + 真实 `cmd/server`：

| 场景 | 断言 |
|---|---|
| page 模式全链路 | 读题 → 核查 → 回填 → 提交 → 平台侧字段正确 |
| 证据页探测 | 可达性 / 命中 / 权威性三层染色正确；`copilot` 不覆盖人工 |
| 表格模式 | 本地解析 → 批量入库 → 队列 → 逐条确认 → 导出文件行数与行序一致 |

> E2E 需要真实后端与 key，**不进 CI 门禁**；在发布前手动跑并记录结果。

## 5. 用户端与管理端

### 5.1 单元测试（vitest）

```bash
npm test        # 仓库根
```

| 范围 | 覆盖 |
|---|---|
| `web/test/client.test.ts` | 请求层：模式切换、base URL、refresh、幂等键、错误映射 |
| `web/test/mock.test.ts` | mock adapter 与契约一致 |
| `web/test/world.test.ts` | 演示数据的世界状态推进（分页、状态迁移） |
| `web/test/scope.test.ts` | 作用域与权限过滤 |
| `web/test/pages.test.tsx` | 页面渲染冒烟：每个页面在演示模式下能渲染、关键交互可点 |

### 5.2 集成测试

页面组件 + mock adapter，断言交互链路（表单校验、分页、筛选在 URL 上、错误提示）。

> **筛选必须在 URL 上**（`?state=pending&cursor=...`）：刷新与分享都依赖它；只在组件 state 里会丢。

### 5.3 端到端测试

| 端 | 场景 |
|---|---|
| 用户端 | 注册 → 登录 → 建 key（完整 key 只出现一次）→ 建批次并批量入库 → 查看标注任务 → 编辑 → 删除回退 → 重试（额度耗尽提示）→ 重新核查（扣费）→ 导出数据分页 |
| 管理端 | 登录 → 各面板数据非空 → 切公开注册开关（写审计）→ 赠送积分（写流水）→ 回滚提示词 → 非管理员访问返回 403 |

## 6. 静态检查

| 检查 | 命令 | 门禁 |
|---|---|---|
| Go 编译 | `go build ./...` | 是 |
| Go vet | `go vet ./...` | 是 |
| Go 格式 | `gofmt -l` 输出为空 | 是 |
| TS 类型 | `npm run build`（含 `tsc`） | 是 |
| 前端构建 | `npm run build` | 是 |
| **提示词泄漏扫描** | 扫描拓展包与前端产物，命中提示词文本 / 区块标题 / 示例句式即失败 | 是 |
| 禁止手改生成物 | 生成产物 hash 与生成结果比对 | 是 |

**提示词泄漏扫描**（07 §2.9 的落实）：维护一份关键词表（区块名、约束原文片段、示例句式），
在构建产物的文本文件中搜索。命中即失败，不设白名单——真有误报就改关键词。

## 7. 流水线

```
push / PR
  ├── lint            gofmt / go vet / tsc
  ├── unit            go test ./internal/...（不含 contracttest/livetest）；node --test；vitest
  ├── contract        go test ./internal/contracttest（起临时 PG + Redis）
  ├── generate-check  重跑 contractgen，产物无 diff；TS 类型无 diff
  ├── build           go build；npm run build（三端 + 拓展）
  └── leak-scan       提示词泄漏扫描
merge to main
  └── image           构建镜像，打 `git sha` + 版本号
staging
  ├── migrate         备份 → 迁移 → 部署 → 验证
  ├── live            go test ./internal/livetest（真跑 cmd/server）
  └── e2e-manual      拓展 / 用户端 / 管理端的 E2E（人工触发）
production
  ├── canary          新镜像先以低并发参数上线，观察 30 分钟
  └── rollout         切换 `MSFV-server` 镜像，保留上一版本镜像用于回滚
```

**门禁原则**：

- **单元与契约测试必过**才允许合并；E2E 不进合并门禁（太慢太脆），但**发布前必跑**。
- 契约测试失败时**先确认是契约错了还是实现错了**，不允许「改断言让它过」。

## 8. 部署

### 8.1 组成

目标机为腾讯云 2核 2GB / 50GB / 4Mbps，客户层不占容器。API 域名解析到境内主机，按境内合规要求完成 ICP 备案后再对外提供 80/443 服务（D39）；备案完成前只做本地 / 内测。

```yaml
services:
  migrate:          # 一次性：msfv-server migrate；成功后 server 才启动
  server:           # MSFV-server：REST + WS + MCP；18080
  knowledge:        # MSFV-knowledge：证据清洗 / 向量化 / 检索
  postgres:         # pgvector/pgvector:pg17；业务表 + rag schema
  redis:            # 必需：缓存、幂等、事件重放与队列
```

- **`MSFV-server` 单体镜像**：REST / WS / MCP 与核验协程池同进程；**客户层静态产物由 Vercel 托管（D26），不打进镜像也不挂载只读卷**，镜像只含后端二进制与运行期资源。
- **`redis` 为必需依赖**：`REDIS_URL` 缺失或不可达时服务 fail-fast；不再提供进程内内存降级（D24）。
- **内存配额固定写进 compose**：`postgres.mem_limit=768m`、`server.mem_limit=384m`（`GOMEMLIMIT=320MiB`）、`knowledge.mem_limit=256m`、`redis.mem_limit=128m`。
- **迁移用 `entrypoint` 而非启动时自动迁移**：`msfv-server migrate` 独立执行，失败即停止发布。
- **镜像里不含密钥**：`.env` 由 `.dockerignore` 挡住，运行时 `env_file` 注入。
- **连接串在容器内用服务名**（`postgres:5432` / `redis:6379` / `knowledge:8081`），不是宿主映射端口。

### 8.2 本地开发

```bash
# 依赖与服务（开发期 server 就跑在容器里）
docker compose -f compose/docker-compose.yml up -d --build server

# 改了 Go 代码必须重建：卷里挂的是数据，不是源码
docker compose -f compose/docker-compose.yml up -d --build server

# 测试仍在宿主跑（contracttest 用 httptest，不依赖容器里的 server）
go test ./... -count=1
```

**宿主与容器二选一**，不要同时占 18080。本机 Docker Desktop 常被关闭，起服务前先确认容器在跑。
容器内无法连外网时（4Mbps 或代理受限），`MSFV-knowledge` 的向量化会失败，但不影响核验主链路。

### 8.3 迁移

- 文件命名 `NNNN_描述.sql`，**只增不改**。
- 上线顺序：**备份 → 迁移 → 部署新版本 → 验证**。
- 回滚：代码可回滚；**迁移不做自动回滚**，需人工评估（提供 `down` 脚本但不自动执行）。
- 迁移由独立命令执行（`msfv-server migrate`），**不由应用启动自动执行**。

### 8.4 发布流程

1. 分支开发 → 单测 → 契约测试。
2. 构建镜像，打标签（`git sha` + 版本号）。
3. 预发跑通：注册（两种模式）、登录、建批次、核查、反馈、导出、重试额度。
4. 灰度：新镜像低并发上线（`MAX_VERIFY_CONCURRENCY=1`），观察 30 分钟。
5. 全量：切回目标并发，保留上一版本镜像用于回滚。
6. 发布后验证：核心指标无异常、`error_events` 无新增类型、`model_call_logs.ttft_ms` 采样率 ≥ 95%。

**拓展发布**：选择器表变更可先通过服务端下发（无需重新审核）；代码变更走商店审核
（`manifest` 权限不变时审核更快）。

**导出逻辑变更的风险**：导出在客户端，行为随拓展版本变化。服务端 `export-data` **必须长期兼容旧版客户端**
（只增字段、不改语义、不删字段），否则已安装的旧版会导出失败。

### 8.5 监控与告警

| 告警 | 条件 |
|---|---|
| 上游不可用 | 连续 10 次 `transient` 失败 |
| 通道额度预警 | 使用率 > 70%（预警）/ > 85%（告警） |
| 备用通道占比 | > 15% 持续 1 天 |
| 解析成功率下降 | 相对上一版本下降 > 5% |
| 预算触顶率上升 | `budget_exhausted` / 总数环比上升 > 10 个百分点 |
| 队列积压 | 待处理标注任务 > 500 持续 5 分钟 |
| 积分异常 | 余额为负或对账不平 |
| 重试配额异常 | 用户级配额触顶用户数占比 > 20% |
| 缓存异常 | 清理失败数 > 0 或数据库磁盘水位 > 85% |
| 数据库 | 连接使用率 > 85%、慢查询 > 1s 数量上升 |
| **TTFT 退化** | P95 相对上一 `prompt_version` 上升 > 20% |
| **TTAFT 退化** | P95 > 3s 且持续 30 分钟（工具返回正文过长或通道变慢） |
| **token/s 下降** | P50 相对同提供商基线下降 > 25% |
| 流式埋点缺失 | `model_call_logs` 中 `ttft_ms` 为空的占比 > 5% |

**日志**：结构化，固定字段 `trace_id` / `batch_id` / `fact_id` / `task_id` / `code` / `class` /
`prompt_version` / `server_version`；保留 30 天，错误事件单独保留 180 天。

### 8.6 备份

| 对象 | 策略 |
|---|---|
| PostgreSQL（含 `rag` schema） | 每日全量 + WAL 归档；保留 30 天；50GB 磁盘下按 7/30 天分层保留 |
| Redis（启用时） | 仅作缓存与队列，不备份；队列可由标注任务状态重建 |
| `MSFV-knowledge` 数据 | 与 `pgvector` 同库，随 PG 备份；向量可由原文与 `model` 列重建 |

**恢复演练每季度一次**，验证从备份恢复到可用状态。

> 首发不做备份异地副本与异地保留期（D36）：只保留同盘备份，接受单盘损坏风险；异地副本后置。

## 9. 测试纪律

| 纪律 | 说明 |
|---|---|
| **TDD** | 行为改动：先写用例 JSON → 跑测试确认失败原因是「实现还没有」→ 写实现 → 重构 → 补 `docs/feat.md` |
| 禁止内联期望值 | 期望值必须从用例 JSON 读取 |
| 禁止从期望响应体反推种子 | 种子数据必须独立声明 |
| 禁止改断言让测试通过 | 失败时先确认是契约错还是实现错 |
| 禁止手改生成物 | `generated/` 与 `web/shared/types/` 只由生成器写 |
| 进度记录 | 每完成一项在 `docs/feat.md` 追加一条带时间戳的记录，必带 `**代码**` 与 `**测试**` 两行 |
