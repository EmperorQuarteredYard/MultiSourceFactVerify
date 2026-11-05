# 交接文档

**交接时间**：2026-11-06 00:27
**交接状态**：设计已拍板到 Q35，**代码尚未跟上设计**。`docs/design/` 是唯一有效设计；
实际实现了什么看 `docs/feat.md`；两者之间的差距看 `discuss/discussion.md` §2 的动作项 A1–A19。
**下一位接手者**：先读 §1，再按 §9「第一天做什么」开始。

---

## 1. 一句话现状

**设计侧**：v0.0.5 定稿后追加了 13 文档（历史证据库与 RAG）；Q1–Q35 全部拍板
（含数据库迁 PostgreSQL 17 + pgvector、智谱 Embedding-2、跨用户复用、入库前校验）。
新增 ADR-040 / 041 / 042，ADR-019（MySQL）已标注被取代。

**代码侧**：仍是 **MySQL**，仍是 `attempt + 1` 的旧语义，13 文档的三张 RAG 表**一张都没建**。
`server/` 约 11,700 行实现 + 5,700 行测试；`go build ./...` / `go vet ./...` 通过。

**本机实测基线（2026-11-06 00:20）**：

| 项 | 结果 |
|---|---|
| `go build ./...` / `go vet ./...` | 通过 |
| `go test ./... -count=1` | **全绿**（见下方注意） |
| `contracttest` | **38 条全部跳过**——Docker Desktop 未运行，没有 `MSFV_CONTRACT_DSN` |
| `node --test web/test/*.test.js` | 52 条通过 |
| `cd extension && node --test test/export.test.js` | 20 条通过 |

> ⚠️ **`go test ./...` 必须带 `-count=1`**。目录从 `manual/` 搬到 `docs/` 时，
> `internal/samples.Path()` 没跟着改，`TestLoadRealSampleFile` 等 5 条会失败；
> 但由于 Go 的测试缓存，**不加 `-count=1` 会显示 ok（用的是搬迁前的缓存结果）**。
> 该问题已于 2026-11-06 00:40 修复（`samples.go` 指向 `docs/Examples/example.xlsx`），
> 但仍建议永远带 `-count=1`。
>
> 上次交接写的「契约集成 REST+errors 24 通过 / WS 7 通过」是 2026-10-23 的记录，
> **本次未能复跑**。不要把它当作当前基线。

---

## 2. 仓库现状

```
MultiSourceFactVerify/
├── CLAUDE.md              项目记忆（每次会话自动加载）
├── docs/
│   ├── MVP-PLAN.md        MVP 开发计划
│   ├── ALPHA-PLAN.md      Alpha 0.0.1 功能清单与验收标准
│   ├── MVP-ACCEPTANCE.md  MVP 验收记录（5 满足 / 2 不满足）
│   ├── feat.md            开发进度与已实现功能（带时间戳，**进度事实来源**）
│   ├── handoff.md         本文
│   ├── design/            **唯一有效设计文档（13 份 + README）**
│   │   ├── 01 … 12        既有设计
│   │   └── 13-历史证据库与RAG.md   ← 2026-11 新增，758 行
│   ├── external/          外部接口已核实事实（OpenCode Go / DeepSeek 三个接口）
│   ├── ValidateRules/     事实核验 Agent 提示词的来源参考（**以 design/07 为准**）
│   └── Examples/          example.xlsx（样本唯一来源）/ example.csv（废弃）/ replay-report.md
├── discuss/               （.gitignore 排除）
│   ├── discussion.md      当前待办：§1 无待拍板项；§2 动作项 A1–A19
│   ├── discussResult.md   用户拍板的正本（注意：被覆盖式写入，历史决议只在 git 里的
│   │                      `manual/discussResult.md` 与 `discuss/archive/` 中）
│   └── archive/           2026-11-05 的完整问答备份
├── extension/             Chrome MV3（manifest / background / sidepanel / src / demo / test）
├── web/                   Alpha 静态前端（user / admin / shared / test），零构建
├── tools/                 build-web-assets.js、dom-stub.js、replay-summary.js
├── compose/docker-compose.yml   MySQL 8 + Redis 7（13306 / 16379）+ 可选 MinIO
├── package.json           仓库根，定义 web 测试与资源生成脚本
└── server/
    ├── .env               三个真实 key（**不要提交**）
    ├── cmd/{api,worker,contractgen,replay}/
    ├── internal/          Go 代码
    ├── migrations/        0001–0004（23+1 张表；**MySQL 方言**）
    └── testdata/
        ├── contracts/     契约样本 50 个（rest 25 / ws / errors / parse / billing / budget）
        └── generated/     contractgen 产物，勿手改（gitignore）
```

**目录已在 2026-11-05 从 `manual/` 迁到 `docs/` + `discuss/`**。若看到任何文档引用 `manual/xxx`，
那是搬迁遗漏，按新路径改（`manual/design` → `docs/design`，`manual/external` → `docs/external`，
`manual/discussion.md` / `discussResult.md` → `discuss/`）。

**已是 git 仓库**（`main`）。工作区有大量未提交改动：`docs/design/`、`docs/ALPHA-PLAN.md`、
`docs/Examples/`、`docs/ValidateRules/`、`docs/external/` 是 untracked，`manual/` 下是已 staged 的删除。
`discuss/` 与 `temp/` 被 `.gitignore` 排除。

### 2.1 代码地图（接手时先看这几处）

| 你要改的 | 去这里 |
|---|---|
| 路由 / 鉴权 / 幂等中间件 | `server/internal/transport/httpapi/routes.go`、`middleware*.go`（25 条 `/api/v1` + 5 条 `/admin/v1`） |
| REST 处理器 | `server/internal/transport/httpapi/*_handlers.go` |
| WS 网关（hello / claim.submit / 补发） | `server/internal/transport/ws/gateway.go` |
| 核查编排（状态机、工具循环、预算、扣费） | `server/internal/orchestrator/orchestrator.go` |
| 提示词 | `internal/domain/prompt/blocks/*.md`，拼装 `prompt.go`，加载 `defaults.go` |
| 模型适配（OpenAI / Anthropic） | `internal/model/{openai,anthropic,stub,model}.go` |
| search / fetch | `internal/tools/tools.go` |
| 解析与结构校验 | `internal/domain/parse/` |
| B5 说明拼装 | `internal/domain/item/`（`BuildExplanation`） |
| B10 预算常量 | `internal/domain/budget/` |
| 单价表 / 工具计费 | `internal/domain/pricing/` |
| 错误码折叠 | `internal/domain/apperr/` |
| B9 额度监控 | `internal/quota/` |
| 数据访问 | `internal/store/`（68 个 DAO 方法） |
| 延迟重试队列 | `internal/queue/` + `internal/worker/` |
| 样本集加载 / 回放 | `internal/samples/`、`cmd/replay/` |
| 扩展端导出 | `extension/src/export.js` |
| 契约加载 / 断言 / 生成 | `internal/contracts/{,match,gen,apifox}/` |
| 集成测试与夹具 | `internal/contracttest/`（`env_test.go` 里是起服务和 seed 的完整逻辑） |
| 前端 mock / 页面 | `web/shared/mock/scenario.js`、`web/{user,admin}/app.js`、`extension/sidepanel/app.js` |
| **PG 迁移（待做）** | `migrations/`、`internal/store/store.go`、`compose/docker-compose.yml`、`server/.env.example` |
| **RAG 三表（待建）** | `rag` schema：`retrieval_vectors` / `web_pages` / `vector_page_links`，见 `docs/design/13 §4.1` |

---

## 3. 关键决策（不要重开）

直觉判断不力时，先看理由再动手；每条都有 ADR。

| 编号 | 结论 | 最容易被误做成的样子 |
|---|---|---|
| B1 | 不隔离 To C 与作业模式 | 拆两套鉴权域、两套接口前缀 |
| B2 | 只折叠 `transient`/`model`/`internal` | 把所有业务码都折叠成 `E_INTERNAL` |
| B3 | `authority` 只有 true/false | 加「未知」第三态 |
| B4 | xlsx 由客户端生成 | 服务端生成文件放对象存储 |
| B5 | `argument` 不下发但参与拼装说明 | 把说明改成纯结论、新增 `conclusion` 字段 |
| B6 | 双层重试上限 | 只按条目限 3 次 |
| B7 | 公开注册默认 `basic` | 公开注册也给 `cobuilder` |
| B8 | 不做权威来源过滤 | 加「仅权威」开关 |
| B9 | 额度走官方 `/v1/usage` | 自己写抓取脚本或估算为主 |
| B10 | 预算硬上限 3/12/8000/32768 | 沿用旧的 10/10/16384 |
| **ADR-040** | **数据库 = PostgreSQL 17 + pgvector**（取代 ADR-019） | 继续在 MySQL 上加向量表 / 换 VectorChord（AGPL，需法务） |
| **ADR-041** | 历史证据跨用户复用，但不声明来源 | 按用户隔离（缓存等于白建）或回传「别人查过」 |
| **ADR-042** | 入库前校验用**其他用户**的浏览器完成 | 用服务端 `fetch` 重试（同出口，验不出真实可达性） |
| **Q18** | `items.attempt = 0` 是当前版本，`≥1` 是历史版本 | 沿用 `attempt + 1` 且读路径不过滤（导出会重复 `row_seq`） |

**B5 是唯一一个在交接中被做错过一次的**：第一版把用户可见说明改成只由结论字段拼装，被要求回退。
原结构是 `head` + `verification_note.head` + `argument` + `verification_note.tail` + `tail`，不要改。

---

## 4. 文档权威性

| 场景 | 以谁为准 |
|---|---|
| 行为语义 | `docs/design/` 对应章节 |
| 接口具体值 | `server/testdata/contracts/`（50 个） |
| 上游接口事实 | `docs/external/` |
| 决策理由 | `docs/design/11-设计决策记录.md` |
| 当前进度 | `docs/feat.md` |
| **待办与已决未落地** | `discuss/discussion.md` §2（A1–A19）。它**不是**设计依据 |

冲突时：先确认哪个对，再同时改，不允许只改一边。

---

## 5. 已核实的外部事实

### OpenCode Go

```
GET https://opencode.ai/zen/go/v1/usage
Authorization: Bearer <key>
→ { usage: { rolling|weekly|monthly: { status, percent, resetsAt } } }
```

- 三窗口：5h = 模型月度额度的 20%，周 = 50%，月 = 100%；**按模型区分**，不是一个总池
- **只给百分比，不给金额**；调用不消耗额度
- **不提供 embedding 端点**
- 详见 `docs/external/opencode-go-api.md`

### 模型端点认证头（易错）

| 端点 | 正确头 |
|---|---|
| `POST /zen/go/v1/chat/completions` | `Authorization: Bearer` |
| `POST /zen/go/v1/messages` | `x-api-key`（用 Bearer 会 401） |
| `POST api.deepseek.com/anthropic/v1/messages` | `x-api-key` |

**按端点选头，不按供应商选。**

### 智谱 Embedding-2（2026-11 新核实）

```
POST https://open.bigmodel.cn/api/paas/v4/embeddings
Authorization: Bearer <ZHIPU_API_KEY>
{ "model": "embedding-2", "input": "…" | ["…", "…"] }
→ { data: [{ embedding, index, object }], usage: { prompt_tokens, total_tokens } }
```

- 维度**固定 1024**（embedding-2 不可调；embedding-3 才支持 `dimensions`）
- 单条输入 ≤ 512 tokens；一次请求数组总长 ≤ 8K tokens
- **未核实**：价格与限流档位——需登录智谱控制台确认

### DeepSeek 工具接口

- `POST https://api.deepseek.com/v1/tools/search` — `need_content` 恒为 `false`
- `POST https://api.deepseek.com/v1/tools/fetch` — 返回 `{title, content}`（Markdown）
- 详见 `docs/external/deepseek-{search,fetch}-api.md`

### 陈旧说法（不要引用）

网上流传 OpenCode Go「5h $12 / 周 $30 / 月 $60」。官方现行口径是按模型区分的月度额度 × 20%/50%/100%。

---

## 6. 未核实 / 阻塞项

| 项 | 状态 | 影响 |
|---|---|---|
| **Docker Desktop 未运行** | **当前环境如此** | 容器起不来，契约集成测试 38 条全部跳过；P0 迁移无法验证。先启动 Docker |
| 作业平台真实 DOM | **未验证** | page 模式无法联调；`extension/demo/platform.html` 只是「我们期望的 DOM」，不是证据 |
| Apifox 批量测试 | **格式待实测** | 生成器已产出，但**从未在 Apifox 中实际导入过** |
| 入库前校验的反爬表现 | **未实测** | `13 §7.4` 的判定阈值（正文 ≥ 200 字）目前是假设；核实方式见 `13 §7.4.4` |
| pgvector `CREATE EXTENSION` 权限 | 未在目标环境验证 | 托管 PG 上需 superuser 预建；本机 `pgvector/pgvector:pg17` 镜像自带，不受影响 |
| 智谱 embedding 的价格与限流 | **未核实** | 影响成本归集，不影响功能 |

**已不再是阻塞**：Q7（用户端补 `claim_text`）、Q9（用户态筛选）、Q13（`task_id` 双 id）三条已于
2026-11-05 拍板，现在只是待实现的动作项 A1 / A3 / A7。

---

## 7. 环境

- `server/.env` 已有三个 key（真实值）。**第四个 key `ZHIPU_API_KEY` 尚未加入**（设计已定，见 `13 §4.3`）：

| 变量 | 用途 |
|---|---|
| `OPENCODE_API_KEY` | 主模型通道 |
| `DEEPSEEK_API_KEY` | 备用**模型**通道 |
| `DS_WEBSEARCH_KEY` | **`search` / `fetch` 工具专用**，独立 key |
| `ZHIPU_API_KEY` | **待加**：`embedding-2`，与上面三个都不通用 |

- **key 不得混用或写成别名**。模型按 token 计费，工具按调用次数计费；混用会让成本无法归集。
- 开发机：Windows 11 + Git Bash；Go 1.27.3；`go.mod` 要求 1.26.0
- **`GOROOT` 是错的**（指向 `C:\Users\12090\Go`，那是 GOPATH）。所有 Go 命令写成
  `GOROOT="C:/Program Files/Go" go …`，否则报 `package context is not in std`。
  根治：`setx GOROOT "C:\Program Files\Go"` 后重开终端
- 容器：MySQL `127.0.0.1:13306`、Redis `127.0.0.1:16379`。**当前 Docker Desktop 未运行，需先启动**
- 测试基线见 §1 的表；契约测试需要 `MSFV_CONTRACT_DSN` + `MSFV_CONTRACT_REDIS_URL`（Redis 非 0 号库）

---

## 8. 遗留的文档待办

| 位置 | 内容 |
|---|---|
| `docs/design/03 §2.2` | 选择器表来源标注为旧代码，需在真实页面上重新确认 |
| `docs/design/04 §5.1` | `E_INJECTION_DETECTED` 行需标注「预留」（A15） |
| `docs/design/06 §3.3` | 需补 `probe.report`（Q21）与 `verify.assign` / `verify.result`（Q34）三条 WS 消息 |
| `docs/design/06 §4` | 需补 `E_PAYMENT_UNAVAILABLE` / 409（A5） |
| `docs/design/07 §3` | 第 30 行仍引用 `manual/ValidateRules/`，应改为 `docs/ValidateRules/` |
| `docs/ALPHA-PLAN.md:96` | 仍写「管理端只有 3 条只读路由」，实际已是 5 条 |
| `CLAUDE.md` | 环境段仍是 MySQL 端口；凭据表缺 `ZHIPU_API_KEY` |

---

## 9. 第一天做什么

1. 读 `CLAUDE.md`（自动加载）→ 本文 §1 → `docs/feat.md` §1 状态总览
2. **先启动 Docker Desktop**，再跑基线（约 3 分钟）：
   ```bash
   docker compose -f compose/docker-compose.yml ps     # 期望 mysql / redis healthy
   cd server
   GOROOT="C:/Program Files/Go" go build ./... && GOROOT="C:/Program Files/Go" go vet ./...
   GOROOT="C:/Program Files/Go" go test ./... -count=1
   GOROOT="C:/Program Files/Go" \
   MSFV_CONTRACT_DSN='msfv:msfv_pass@tcp(127.0.0.1:13306)/msfv_contract?charset=utf8mb4&parseTime=true&loc=UTC' \
   MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
     go test ./internal/contracttest -count=1
   ```
   预期全绿。不绿先查环境（GOROOT、容器、两个库），**不要直接改代码**。
3. **主线是 P0：PG 方言迁移 + `attempt` 语义改造**。两者必须一起做——它们改的是同一批文件
   （`migrations/`、`store/`、`service/`）。改动点清单见：
   - `docs/design/13 §11`（阶段表）与 §13（compose / 扩展开 / 契约测试库 / 切分器改造）
   - `docs/design/11 ADR-040`（6 条语义差异表）
   - `discuss/discussion.md §2.1`（A11 的五个实现要点，含 `idgen.ItemID` 后缀会撞车的坑）
4. P0 全绿后再按 `13 §11` 的顺序做 P1（建 RAG 三表 + `search`/`fetch` 落库）→ P1b（入库前校验）→ P2（向量）。
5. A1–A10、A13–A15 是零散动作项，可穿插做；每做完一项从 `discuss/discussion.md §2` 删掉对应行。
6. 每完成一项按 `CLAUDE.md` 的规则往 `docs/feat.md` 末尾追加带时间戳的记录（**必须带 `**代码**` 与 `**测试**` 两行**）。

如果只有 30 分钟：做第 1–2 步 + 通读 `docs/design/13`（RAG）与 `02 §2.3`（版本语义），再决定从哪开工。

**不要做的事**：不要在没跑通基线前加功能；不要手改 `testdata/generated/`；不要重开 B1–B10 或 ADR-040–042；
**不要在 MySQL 上继续加新表**（P0 会全部重写）。

---

## 10. 遇到问题先查哪里

| 问题 | 查 |
|---|---|
| 这个字段该不该下发 | `01 §1.2`、`02 §1.3`、`06 §5` |
| 这个错误码怎么返回 | `04 §5.1`（折叠表是权威） |
| 状态怎么迁移 | `02 §2`（两个状态机）；版本语义看 `02 §2.3` |
| 扣费还是不计费 | `09 §3` |
| 该调几次 search | `04 §4.2`、`08 §1` |
| RAG 怎么存取 | `13 §4`（表）/ §6（读）/ §7（写） |
| 为什么这么设计 | `11-设计决策记录.md` 对应 ADR |

---

## 11. 从零开始的最短路径（新会话照抄即可）

```bash
cd C:/CodingProjects/InteractiveProject/MultiSourceFactVerify

# 0. 确认 Docker Desktop 已启动，再确认容器状态
docker compose -f compose/docker-compose.yml ps      # 期望 mysql / redis healthy

# 1. 构建 + 静态检查
cd server
GOROOT="C:/Program Files/Go" go build ./...
GOROOT="C:/Program Files/Go" go vet ./...

# 2. 单元测试（不需要外部依赖，约 30 秒）
GOROOT="C:/Program Files/Go" go test ./... -count=1

# 3. 契约集成测试（约 100 秒；不设 DSN 会全部跳过）
GOROOT="C:/Program Files/Go" \
MSFV_CONTRACT_DSN='msfv:msfv_pass@tcp(127.0.0.1:13306)/msfv_contract?charset=utf8mb4&parseTime=true&loc=UTC' \
MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./internal/contracttest -count=1

# 4. 前端与扩展端
cd .. && node --test web/test/*.test.js          # 52 条
cd extension && node --test test/export.test.js  # 20 条
```

**P0 完成后**，上面第 3 步的 DSN 要改成 PG 形式：

```bash
MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable'
```

> **当前代码尚不认 PG DSN**（仍是 `go-sql-driver/mysql` + `tcp(...)` 形式）。P0 之前不要替换。

**几个容易踩的坑**：

| 现象 | 原因 | 处理 |
|---|---|---|
| `package context is not in std` | `GOROOT` 指向 GOPATH | 命令前加 `GOROOT="C:/Program Files/Go"` |
| **`go test ./...` 显示 ok，但改动后明明该 fail** | Go 的测试缓存；目录搬迁这类「代码没变、环境变了」的故障会被缓存掩盖 | **永远带 `-count=1`** |
| 契约测试整包 skip | 没设 DSN/Redis，或 Docker 没起 | 见第 0 与第 3 步 |
| 契约测试拒绝启动 | 库名不含 `contract`/`test`，或 Redis 用 0 号库 | 安全护栏，故意的，别绕过 |
| `gen` 包测试失败说产物被改 | 手改过 `testdata/generated/` | 重跑 `go run ./cmd/contractgen` |
| `E_SESSION_ID_MISSING` | 调 OpenCode 时 `SessionID` 为空 | 检查 `orchestrator` 是否传了 `it.PublicID` |
| 样本读成乱码 | 读了 `docs/Examples/example.csv`（旧的 GB18030 导出） | 一律用 `internal/samples.Load` 读 `example.xlsx` |
| `docker exec <容器> /app/api …` 路径被改 | Git Bash 路径转换 | 加前缀 `MSYS_NO_PATHCONV=1` |
