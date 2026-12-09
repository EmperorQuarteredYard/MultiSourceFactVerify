# 多源事实核验系统

接收一条待查证陈述，使用LLM对陈述进行查证，给出采纳情况判断：采纳/改写/无需查证等，给出支撑做出采纳情况的判断的网页证据，一一对应的查证说明、改写后陈述，并可选地提供关键原文、从陈述中分离出子陈述后进行粒度更细的查证。
配套地，建立了完整的账号、key等功能

To C 产品：用户站、管理端、Chrome 侧边栏三端共用一个后端，其中侧边栏作为chorme拓展，提供主要的用户交互功能。

**当前状态**：服务端 P0–P6 主体 + P8 验收已完成，28 条 `/api/v1` 与 14 条 `/admin/v1` 路由可用；
三端前端为 React 19 + TypeScript + Vite，可切演示 / 真实后端。

---

## 1. 快速开始

### 1.1 前置

| 依赖 | 说明 |
|---|---|
| Docker Desktop | 起 PostgreSQL 17 + pgvector、Redis 7，以及 api / worker 两个进程 |
| Node 20+ | 前端（React 19 + TS + Vite）构建与测试、扩展端测试 |

### 1.2 配置

```bash
cp server/.env.example server/.env
```

三个 key 互相独立，真实核查时三个都要填；缺任何一个都跑不通真实链路。

| 变量 | 用途 |
|---|---|
| `OPENCODE_API_KEY` | 主模型通道 |
| `DEEPSEEK_API_KEY` | 备用**模型**通道 |
| `DS_WEBSEARCH_KEY` | `search` / `fetch` 工具专用 |

示例配置里 `MODEL_PROVIDER=stub` / `TOOL_PROVIDER=stub`，此时不填 key 也能起服务（核查链路走打桩结果）；要跑真实核查，填好 key 后把两项都改成 `live` 并重建容器。

### 1.3 起服务

```bash
# 一条命令：迁移 → api(:18080) → worker，顺带拉起 postgres(:15432) / redis(:16379)
docker compose -f compose/docker-compose.yml up -d --build api worker
curl -s http://127.0.0.1:18080/readyz      # {"database":true,"ready":true}
```

改了 Go 代码必须带 `--build`，否则容器跑的还是旧镜像。

### 1.4 打开三个前端

| 端 | 入口 | 说明 |
|---|---|---|
| 用户站 | 浏览器打开 `web/user/index.html` | 默认演示模式，页面内 mock 应答 |
| 管理端 | 浏览器打开 `web/admin/index.html` | 同上 |
| 侧边栏 | `chrome://extensions` → 加载已解压的扩展程序 → `extension/` | 演示页 `extension/demo/platform.html` |

接本机后端：页面加 `?api=live&apiBase=http://127.0.0.1:18080`，或在 sidepanel 的配置页把「数据来源」切到真实后端。
接在线服务：功能待完成
三个页面的请求都走 `web/shared/api/client.js`：演示 / 真实后端切换、token 与 401 自动 refresh、幂等键都只在这个文件里，页面自己不写 `fetch`。
接口字段名以 `server/testdata/contracts/` 为准，页面直接读写 snake_case 字段（如 `adoption_status`）。

### 1.5 跑测试

```bash
# 服务端：构建 + 静态检查 + 单测
cd server
go build ./... && go vet ./...
go test ./... -count=1

# 集成测试：不设变量时自动起一套临时 PG + Redis 容器，跑完即删
go test ./internal/contracttest ./internal/livetest -count=1

# 想复用已启动的 compose 栈就显式给变量（此时不起容器）
MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./internal/contracttest -count=1

# 前端与扩展端（先 npm install）
npm test                       # vitest：用户站 / 管理站 / sidepanel
cd web/user && npm run build
cd extension && npm run build && node --test test/export.test.js
```

`go test` **永远带 `-count=1`**：Go 会缓存测试结果，环境问题会被缓存掩盖。

**集成测试的容器策略**（`server/internal/teststack`）：`contracttest` 与 `livetest` 各起一套独立栈
（项目名 `msfv-test-contracttest` / `msfv-test-livetest`），因为两边都会 TRUNCATE / FLUSHDB。
此前共用一个 `msfv_contract` 时，默认并行的 `go test ./...` 会互相踩库而失败；现在默认并行即可全绿。

| 情形 | 行为 |
|---|---|
| 显式设了 `MSFV_CONTRACT_DSN` / `MSFV_LIVE_DSN` | 不起容器，用你给的库 |
| `MSFV_TEST_STACK=off` | 强制跳过集成测试 |
| Docker 未启动 | 两包按原行为跳过，不会把单测拖红 |
| 上一次被强杀留下容器 | 下次启动前先 `down -v` 清掉 |

### 1.6 常见坑

| 现象 | 原因 | 处理 |
|---|---|---|
| 契约 / 联测整包 skip | Docker 未起，或没设 `MSFV_*` 环境变量 | 起容器、按 §1.5 设置 |
| 契约测试拒绝启动 | 库名不含 `contract`/`test`，或 Redis 用了 0 号库 | 安全护栏，故意的 |
| 改了 Go 代码行为没变 | 镜像没重建 | `up -d --build api worker` |
| 宿主 api 起不来（18080 被占） | 容器里的 api 正在跑 | 二选一，`docker compose stop api` |
| `npm test` 报生成物过期 | 改了契约没重新生成类型 / mock | `node tools/build-web-assets.js` |

---

## 2. 本项目解决的重要问题

| 存在问题 | 解决方法 |
|---|---|
| **模型幻觉** | 不把模型内部知识当证据。提示词强制「先检索、再抓取、再结论」；只允许输出结构化 JSON，服务端解析后做结构校验（枚举合法、`rewrite` 必有改写文本、证据非空），不合格按 `model` 类错误重试 |
| **成本控制** | 条目级**硬预算**：`search ≤ 3`、`fetch ≤ 12`、单次正文截断 8000 字符、累计 token ≤ 32768。触顶不是异常，而是收敛手段：工具返回结构化错误让模型用已有证据下结论，token 触顶且解析不出结果则判 `failed` 且**不计费** |
| **模型无法调用** | 主通道 OpenCode Go，备用 DeepSeek Anthropic 兼容层；只在熔断、超时、4xx/5xx 时切换，不做常态分流。额度走官方 `GET /zen/go/v1/usage` 三窗口百分比，接近上限先降并发。适配层**按协议族而非按供应商**划分，认证头**按端点选**（`/chat/completions` 用 Bearer，`/messages` 必须 `x-api-key`） |
| **长任务、断线、重复执行** | WebSocket 长连接 + `last_event_id` 断线补发；服务端是唯一状态权威。worker 从 Redis 队列取任务，领取 + 可见性超时 + 心跳避免重复；`retry_wait` 走延迟队列；积分不足时任务 `paused`，充值后由客户端显式 `task.resume` 复活 |
| **搜索结果过时或模型幻觉** | 每条证据带 `raw_key_text`（网页原文的极短片段，可以只是一个数字）。扩展端做**三级校验**：页面可达性（含 502/跳首页/下载/登录页识别）、原文命中率、权威性着色；红 → 自动置无关，人工反馈优先且不被告警覆盖 |
| **服务端压力优化** | xlsx **客户端生成**（SheetJS）：服务端只提供按 `row_seq` 有序、带连续性校验的分页数据 `GET /tasks/{id}/export-data`，既不产文件也不进对象存储；上传的文件只做留档 |
| **计费与滥用** | 积分制按条目计费（失败、预算耗尽不计费）；幂等键三处兜底（WS `client_msg_id`、REST `Idempotency-Key`、`(user_id, task_id, fact_id, attempt)` 唯一约束）；人工重试双层配额 = 条目 3 次 + 用户级 `floor(0.5 × 近 3 天条目数) + 10`；注册风控含邮箱域名、同 IP 频次 |
| **提示词被套取** | 提示词只在服务端拼接（`server/internal/domain/prompt/blocks/*.md`），任何接口、错误体、WS 事件都不返回提示词、模型原始输出、thinking、检索 query、`argument`；注入模式识别 + 出口过滤 + 错误脱敏 |
| **接口实现各处走偏** | **契约样本唯一来源**：`server/testdata/contracts/` 是手写正本，测试脚本、Apifox 导入用例、前端 mock 三者都从它生成，禁止在测试里内联期望值，禁止手改 `generated/` |

### 技术栈

| 层 | 选型 | 为什么 |
|---|---|---|
| 后端 | **Go 1.26**，**gin** 路由 + `coder/websocket` | 大量 IO 等待适合并发模型；单二进制、容器镜像小；handler 只依赖 `Store` / `Service` 接口，便于打桩（ADR-044） |
| 数据访问 | `pgx/v5`（无 ORM，占位符在 `store.rebind` 统一改写） | SQL 可见、可解释计划；迁移是版本化 SQL 文件 |
| 数据库 | **PostgreSQL 17 + pgvector** | 结构化数据、`jsonb` 存条目结构；向量检索复用主库，不引入独立向量库（历史证据库与 RAG 设计见 `docs/design/new/07-关键业务逻辑.md` §5） |
| 缓存 / 队列 | **Redis 7**（go-redis v9） | 幂等键、限流、事件补发流、延迟队列、`fetch`/`search` 缓存、重试配额预检 |
| 对象存储 | MinIO（S3 兼容，compose 可选 profile） | xlsx 原件、原始模型响应、抓取快照 |
| 前端 | **React 19 + TypeScript + Vite**（用户站 / 管理站 / sidepanel） | 契约生成 TS 类型，字段改名在编译期暴露；请求层可插拔演示 / 真实后端（ADR-045） |
| 扩展 | **Chrome MV3** + content script 适配器 | 按标题文本而非哈希类名定位 DOM，选择器表可版本化下发 |
| xlsx | SheetJS（客户端）、`excelize`（服务端只用于读样本与测试） | 导出发生在用户机器上 |
| 认证 | JWT（`golang-jwt/jwt/v5`）+ API Key（只存哈希） | 用户站用短期 access token + refresh；扩展用 `X-Api-Key` |
| 测试 | **TDD**：`internal/testcase` 加载 JSON 用例 + `httptest` 契约集成测试 + vitest | 测试在宿主跑，不依赖容器里的 api；用例是唯一事实来源（ADR-043） |

---

## 3. 核心设计

### 3.1 分层

```
浏览器：claim-adapter / evidence-probe  ──▶  background（消息中继 / tab 组）
                                              └▶ sidepanel（工作台 / WS 客户端 / xlsx 导入导出）
                                                        │ WSS + HTTPS
┌───────────────────────────────────────────────────────▼──────────────────────┐
│ 接入层  REST / WS / 鉴权 / 限流 / 注册（邀请码或公开）                          │
├───────────────────────────────────────────────────────────────────────────────┤
│ 编排层  任务调度 / 模型路由 / 工具调用 / 并发控制 / 条目级资源预算              │
├───────────────────────────────────────────────────────────────────────────────┤
│ 领域层  解析 / 采纳判定 / 权威性 / 条目聚合 / 说明拼装 / 计费与重试配额          │
├───────────────────────────────────────────────────────────────────────────────┤
│ 存储层  PostgreSQL（含 pgvector）/ Redis / 对象存储                             │
└───────────────────────────────────────────────────────────────────────────────┘
        ▼                        ▼                          ▼
  OpenCode Go（主）        DeepSeek（备）              search / fetch
```

- **api / worker 同镜像不同入口**：REST+WS 与核查编排分离，worker 可多副本；迁移是独立的一次性容器，不在应用启动时改表。
- **长连接放在 sidepanel**，不放 background：MV3 service worker 会被休眠。
- **模型调用只在后端**：凭据不下发客户端，便于限流、计费、诊断与提示词版本治理。

### 3.2 数据模型：事实点 → 条目 → 子事实点 → 证据

```
task（任务，page 或 xlsx 来源）
 └── item（一次核查的结果单元，attempt=0 为当前版本）
      ├── adoption_status：adopt / rewrite / undetermined / no_need / ambiguous
      ├── rewritten_claim
      └── illusion
           ├── head / tail
           └── content[]  ← 子事实点（“1999 年成立”与“位于深圳”各自判真）
                └── verification_note{head, content[], tail}
                     └── 证据：link / argument / raw_key_text[] / authority(bool) / feedback
```

- **两层嵌套是必要的**：一条陈述常含多个可独立判真的子事实点，证据挂在子事实点下；同一 URL 在不同子事实点下分别记录、分别反馈。
- **`content_id`** 是证据项在条目内的稳定标识（`ct_{fact_point_seq}_{content_seq}`），由服务端生成；重试会整体重建证据集，因此反馈默认清零。
- **版本语义**：`attempt = 0` 是当前版本，`> 0` 是历史版本。重新核查把旧行推到 `当时最大值 + 1`、新建 `attempt = 0` 的行；删除走「标记 `deleted_at` + 恢复最近历史版本」。唯一键 `(user_id, task_id, fact_id, attempt)` 不变。
- **用户可见条目是投影，不是同一份 JSON**：不下发 `argument`，但 `explanation` 由 `illusion.head` + `verification_note.head` + 全部 `argument` + `tail` 拼装 —— 用户能看到完整结论性说明，看不到「哪条链接对应哪段论证」的逐条对应（B5）。
- 状态机分离：任务级 `created/running/paused/cancelling/cancelled/completed`，条目级 `queued/verifying/retry_wait/blocked/failed/ready/editing/confirmed/submitted/archived`。**单条失败不终止整批**。

### 3.3 核查链路

```
提交（WS claim.submit / REST upload.xlsx）
  → 入队（row_seq 排序）
    → worker 取条目：检查任务状态、积分、key、重试配额
      → 余额检查先于模型调用（不足直接 blocked，避免成本已发生）
        → 模型路由 + 多轮工具调用（受条目级预算约束；工具结果写 tool_call_logs）
          → 解析 → 结构校验 → 落库（ready / failed / retry_wait / blocked）
            → 推送事件 item.created|updated → 进入 ready 时扣费（同一事务）
```

**计费与重试**：按条目单价扣（full 5 / norm 4 / lite 2 积分），失败、阻塞、预算耗尽不计费；重试不重复计费，重新核查按新条目计费。自动重试 `transient` 3 次（2s/8s/30s）、`model` 1 次，不计入用户配额。

**成本的统计**：工具按调用次数（每次 `tool_call_logs` 一行），模型按 token，条目成本拆 `tool_cost_micros` / `model_cost_micros`，以便观察成本开销。

### 3.4 信息边界（To C 定位的底线）

| 用户可见 | 用户不可见 |
|---|---|
| `task_id` / `fact_id`、采纳情况、改写后陈述、查证说明、证据链接、`raw_key_text`、是否权威、进度、积分流水 | 系统提示词与区块结构、模型供应商与通道、检索 query、工具入参与原始响应、`argument`、thinking、内部错误原因 |

错误码只折叠 `transient` / `model` / `internal` 三类为「内部错误，请稍后重试」；`E_QUOTA_EXCEEDED` 等用户可处理类原样返回并给出可操作提示。

### 3.5 十条硬约束（B1–B10，各有评审记录，不要“优化”回去）

| 编号 | 结论 |
|---|---|
| B1 | 不隔离 To C 与作业模式，共用账号、key、接口；`task_id` / `fact_id` 对用户公开 |
| B2 | 错误码只折叠 `transient` / `model` / `internal` |
| B3 | `authority` 只有 `true` / `false`，没有“未知”第三态 |
| B4 | xlsx 客户端生成，服务端只有 `GET /tasks/{id}/export-data` |
| B5 | `argument` 不作为字段下发，但查证说明由 `argument` 拼装 |
| B6 | 重试双层：条目 3 次 + 用户 `floor(0.5 × 近 3 天条目数) + 10` |
| B7 | 公开注册默认 `basic`，不可用 lite 档 |
| B8 | 不做“仅权威来源”过滤 |
| B9 | 额度走官方 `GET /zen/go/v1/usage`，三窗口百分比，按模型区分 |
| B10 | `search ≤ 3`、`fetch ≤ 12`、单次正文 8000 字符、累计 token ≤ 32768 |

### 3.6 仓库结构

```
server/            Go 服务端
  cmd/{api,worker,contractgen,replay}
  internal/{transport,orchestrator,model,tools,domain,store,quota,contracttest,livetest,...}
  migrations/      0001–0007 PostgreSQL 迁移（mysql-archive/ 为历史归档）
  testdata/contracts/   契约样本（唯一来源）
extension/         Chrome MV3 侧边栏 + content script 适配器
web/{user,admin,shared}   React 19 + TS + Vite 前端；shared/api/client.ts 是唯一请求层
compose/           docker-compose.yml
tools/             前端资源生成、DOM 桩、回放摘要
docs/design/new/   00–08 设计文档（唯一有效设计，目标态）
docs/design/old/   00–14 旧版设计（已归档，仅供追溯）
```

### 3.7 文档索引

| 想知道 | 读 |
|---|---|
| 功能列表 | [`docs/feat.md`](docs/feat.md)（带时间戳，进度事实来源） |
| 接口与错误码 | [`docs/design/new/06-API接口/`](docs/design/new/06-API接口/README.md)、`server/testdata/contracts/` |
| 为什么这么设计 | [`docs/design/new/README.md`](docs/design/new/README.md)（B1–B10 与修订要点）、[`docs/design/old/11-设计决策记录.md`](docs/design/old/11-设计决策记录.md)（ADR 历史） |
| 上游接口事实 | [`docs/external/`](docs/external/) |
| 作业平台 DOM | [`docs/design/new/03-拓展端设计.md`](docs/design/new/03-拓展端设计.md) §4 |
