# 交接文档

**交接时间**：2026-11-06
**交接状态**：服务端功能完整（Alpha D 节全部关闭）；三个前端**已接真实后端**（Alpha H 节，2026-11-06），
默认仍是页面内 mock 演示，`?api=live` 或 sidepanel 的「数据来源」切到真实 API。
下一步的主线是**page 模式在真实作业平台上联调**，而不是继续加功能。

**下一位接手者**：先读 §1 现状，再读 §9「第一天做什么」。

---

## 1. 一句话现状

| 层 | 状态 |
|---|---|
| 数据库 | **PostgreSQL 17 + pgvector**（`pgvector/pgvector:pg17`，端口 15432）。MySQL 迁移已归档到 `server/migrations/mysql-archive/`，只作历史参考 |
| 服务端进程 | **api / worker 跑在容器里**（`docker compose up -d --build api worker`，design/04 §10），与本机 `go run` 二选一 |
| 服务端 | **28 条 `/api/v1` + 14 条 `/admin/v1` 路由已实现**（新增 `POST /tasks/{id}/resume`），`go build` / `go vet` / `go test ./... -count=1` 全绿；`contracttest` **100 条顶层测试通过** |
| 条目版本 | `attempt = 0` 是当前版本，`> 0` 是历史；删除走「标记 `deleted_at` + 恢复最近历史版本」 |
| 三个前端 | React 19 + TypeScript + Vite（ADR-045），**可切演示 / 真实后端**：请求层 `web/shared/api/client.ts`，默认 mock adapter 演示；`npm test` 为 vitest |
| 三端联测 | `server/internal/livetest` 起真实 `cmd/api` + `web/test/live.test.js` 驱动页面同款请求层；4 条场景覆盖 §E 三条验收 |
| 作业平台 DOM | 已按实际运行的拓展核清，见 `docs/design/14-作业平台DOM结构.md` |
| RAG | 设计完成（13 号文档），**代码一行未写**；三张 RAG 表都没建 |

**本机实测基线（2026-11-06）**：

| 项 | 结果 |
|---|---|
| `go build ./...` / `go vet ./...` | 通过 |
| `go test ./... -count=1` | **全绿** |
| `contracttest`（需 PG 容器） | **100 条顶层测试通过**，约 25 秒 |
| `node --test web/test/*.test.js` | **85 条（81 通过 / 4 跳过）** |
| `cd extension && node --test test/export.test.js` | 20 条通过 |
| `go test ./internal/livetest -count=1`（需 `MSFV_LIVE_*`） | **4 条全通过** |

> `go test ./...` **必须带 `-count=1`**。Go 会缓存测试结果；目录搬迁这类「代码没变、环境变了」
> 的故障会被缓存掩盖。

---

## 2. 仓库现状

```
MultiSourceFactVerify/
├── CLAUDE.md              项目记忆（每次会话自动加载）
├── docs/
│   ├── ALPHA-PLAN.md      Alpha 功能清单；§H 是「三端接真实后端」的待办
│   ├── MVP-PLAN.md        MVP 开发计划
│   ├── MVP-ACCEPTANCE.md  MVP 验收记录
│   ├── feat.md            开发进度与已实现功能（带时间戳，**进度事实来源**）
│   ├── handoff.md         本文
│   ├── 规范你的Git Commit.md  commit message 规范
│   ├── design/            设计文档（01–14，**唯一有效设计**）
│   │   └── 14-作业平台DOM结构.md   ← 2026-11-06 新增，源自实际运行的拓展
│   ├── external/          外部接口已核实事实（OpenCode Go / DeepSeek 三个接口）
│   ├── ValidateRules/     事实核验 Agent 提示词的来源参考（**以 design/07 为准**）
│   └── Examples/          example.xlsx（样本唯一来源）/ replay-report.md
├── discuss/               被 .gitignore 排除
│   ├── discussion.md      当前待办：§1 无待拍板项；§2 动作项
│   ├── discussResult.md   用户拍板的正本
│   └── archive/           历史问答备份
├── extension/             Chrome MV3（manifest / background / sidepanel / src / demo / test）
├── web/                   React 19 + TS + Vite 前端（user / admin / shared / test）
├── tools/                 build-web-types.js（契约 → TS 类型）、build-web-assets.js、replay-summary.js
├── compose/docker-compose.yml   PostgreSQL 17（15432）+ Redis 7（16379）+ 可选 MinIO
├── package.json           仓库根，定义 web 测试与资源生成脚本
└── server/
    ├── .env               三个真实 key（**不要提交**）
    ├── cmd/{api,worker,contractgen,replay}/
    ├── internal/          Go 代码
    ├── migrations/        0001–0007（PG 方言，编号连续）；mysql-archive/ 是旧版
    └── testdata/
        ├── contracts/     契约样本 53 个（rest / ws / errors / parse / billing / budget）
        └── generated/     contractgen 产物，勿手改（gitignore）
```

### 2.1 代码地图

| 你要改的 | 去这里 |
|---|---|
| 路由 / 鉴权 / 幂等 / CORS 中间件 | `server/internal/transport/httpapi/{routes,authmw,idempotency,cors}.go` |
| REST 处理器（用户侧） | `server/internal/transport/httpapi/{task_handlers,credits_handlers,auth_handlers,preferences}.go` |
| REST 处理器（管理端） | `server/internal/transport/httpapi/{admin_handlers,admin_console}.go` |
| WS 网关（hello / claim.submit / item.review / 补发） | `server/internal/transport/ws/gateway.go` |
| 核查编排 | `server/internal/orchestrator/orchestrator.go` |
| 提示词 | `internal/domain/prompt/blocks/*.md`，拼装 `prompt.go` |
| 模型适配 | `internal/model/{openai,anthropic,stub,model}.go` |
| search / fetch | `internal/tools/tools.go` |
| B5 说明拼装 | `internal/domain/item/`（`BuildExplanation`） |
| 错误码折叠 | `internal/domain/apperr/` |
| 数据访问 | `internal/store/`（含 `admin.go` 的管理端读模型、`config.go` 的 `system_config`） |
| **PG 连接与占位符改写** | `internal/store/store.go`（`Open` / `rebind` / `SplitStatements`） |
| 契约加载 / 生成 | `internal/contracts/{,match,gen,apifox}/` |
| 集成测试与夹具 | `internal/contracttest/`（`env_test.go` 是起服务和 seed 的完整逻辑） |
| 前端 mock / 页面 | `web/shared/mock/scenario.js`、`web/{user,admin}/app.js`、`extension/sidepanel/app.js` |
| **三端请求层 / 模式切换 / refresh** | `web/shared/api/client.js` |
| **三端对真实后端的联测** | `server/internal/livetest/`、`web/test/live.test.js`、`web/test/client.test.js` |
| **拓展端页面适配器** | `extension/src/{selectors,claim-adapter,evidence-probe,export,download}.js`，结构见 `design/14` |

---

## 3. 关键决策（不要重开）

| 编号 | 结论 | 最容易被误做成的样子 |
|---|---|---|
| B1 | 不隔离 To C 与作业模式 | 拆两套鉴权域、两套接口前缀 |
| B2 | 只折叠 `transient`/`model`/`internal` | 把所有业务码都折叠成 `E_INTERNAL` |
| B3 | `authority` 只有 true/false | 加「未知」第三态 |
| B4 | xlsx 由客户端生成 | 服务端生成文件放对象存储 |
| B5 | `argument` 不下发但参与拼装说明 | 把说明改成纯结论、新增 `conclusion` 字段 |
| B6 | 双层重试上限（条目 3 次 + 用户级） | 只按条目限 3 次 |
| B7 | 公开注册默认 `basic`，不可用 lite | 公开注册也给 `cobuilder` |
| B8 | 不做「仅权威来源」过滤 | 加「仅权威」开关 |
| B9 | 额度走官方 `/v1/usage` | 自己写抓取脚本或估算为主 |
| B10 | 预算硬上限 3/12/8000/32768 | 沿用旧的 10/10/16384 |
| ADR-040 | 数据库 = PostgreSQL 17 + pgvector | 继续在 MySQL 上加向量表 |
| ADR-041 | 历史证据跨用户复用，但不声明来源 | 按用户隔离，或回传「别人查过」 |
| ADR-042 | 入库前校验用其他用户的浏览器 | 用服务端 `fetch` 重试 |
| Q12 | `PATCH /keys/{id}` 禁用、`DELETE /keys/{id}` 物理删除 | 用 `DELETE` 做禁用（旧语义） |
| Q18 | `items.attempt = 0` 是当前版本，`≥1` 是历史 | 沿用 `attempt + 1` 且读路径不过滤 |
| Q17 | `public_item_id` 带用户段：`it_<user>_<task>_<fact>` | 去掉用户段（跨用户会撞全局唯一键） |
| Q21 | 三级校验由客户端 `probe.report` 上报，服务端只存 | 服务端自己打开链接去验 |
| 缺口 41 | `paused` 的唯一出口是客户端显式 `task.resume` | 以为充值后会自动恢复 |

**B5 是唯一在交接中被做错过一次的**：用户可见说明必须由
`head` + `verification_note.head` + `argument` + `verification_note.tail` + `tail` 拼装，不要改。

---

## 4. 文档权威性

| 场景 | 以谁为准 |
|---|---|
| 行为语义 | `docs/design/` 对应章节 |
| 接口具体值 | `server/testdata/contracts/`（53 个） |
| 上游接口事实 | `docs/external/` |
| 作业平台 DOM | `docs/design/14-作业平台DOM结构.md` |
| 决策理由 | `docs/design/11-设计决策记录.md` |
| 当前进度 | `docs/feat.md` |
| 待办与已决未落地 | `discuss/discussion.md` §2 |

冲突时：先确认哪个对，再同时改，不允许只改一边。

---

## 5. 已核实的外部事实

### PostgreSQL 连接

```
postgres://msfv:msfv_pass@127.0.0.1:15432/msfv?sslmode=disable
```

### OpenCode Go

```
GET https://opencode.ai/zen/go/v1/usage
Authorization: Bearer <key>
→ { usage: { rolling|weekly|monthly: { status, percent, resetsAt } } }
```

- 三窗口：5h = 模型月度额度的 20%，周 = 50%，月 = 100%；**按模型区分**，不是一个总池
- **只给百分比，不给金额**；调用不消耗额度
- **不提供 embedding 端点**

### 模型端点认证头（易错）

| 端点 | 正确头 |
|---|---|
| `POST /zen/go/v1/chat/completions` | `Authorization: Bearer` |
| `POST /zen/go/v1/messages` | `x-api-key`（用 Bearer 会 401） |
| `POST api.deepseek.com/anthropic/v1/messages` | `x-api-key` |

**按端点选头，不按供应商选。** 另：OpenCode 缺 `x-opencode-session` 会 400，
所以核查与重写两处调用都传 `item.PublicID` 作为 session。

### 智谱 Embedding-2（RAG 用，尚未接入）

```
POST https://open.bigmodel.cn/api/paas/v4/embeddings
Authorization: Bearer <ZHIPU_API_KEY>
{ "model": "embedding-2", "input": "…" | ["…", "…"] }
```

- 维度**固定 1024**；单条 ≤ 512 tokens；单请求数组总长 ≤ 8K tokens
- **未核实**：价格与限流档位——需登录智谱控制台确认

---

## 6. 未核实 / 阻塞项

| 项 | 状态 | 影响 |
|---|---|---|
| page 模式真实站点联调 | **只能真机做** | 结构已知（14 号），反爬/限流表现需真实账号观察 |
| ~~服务端多值 `state=` 未实现~~ | 2026-11-07 已实现：`?state=` 服务端翻译四态；`status=` 保留多值给管理端 | 已关闭 |
| ~~`GOROOT` 指向 GOPATH~~ | 2026-11-09 已修正：用户级 `GOROOT = C:\Program Files\Go`，`go env GOROOT` 同值，不带前缀 `go build ./...` 退出码 0 | 已关闭。若再次出现 `package context is not in std`，先查 `go env GOROOT` 是否被改回 GOPATH |
| Docker Desktop 常被关闭 | 环境问题 | 容器起不来时 `contracttest` 全部跳过；先启动 Docker |
| 作业平台的反爬 / 限流表现 | 只能真机观察，本仓库没有对应记录 | 14 号文档的结构是实测的；站点对自动化请求的响应需在真实账号下观察 |
| Apifox 批量测试 | **格式待实测** | 生成器已产出，但从未在 Apifox 中实际导入过 |
| pgvector `CREATE EXTENSION` 权限 | 未在目标环境验证 | 托管 PG 上需 superuser 预建；本机镜像自带 |
| 智谱 embedding 的价格与限流 | **未核实** | 影响成本归集，不影响功能 |

---

## 7. 环境

- 开发机：Windows 11 + Git Bash；Go 1.27.3；`go.mod` 要求 1.26.0
- **`GOROOT` 已修正**（2026-11-09 核实：用户级环境变量为 `C:\Program Files\Go`，与 `go env GOROOT` 一致）。
  Go 命令直接执行即可。若报 `package context is not in std`，说明该变量又被指到了 GOPATH，
  用 `setx GOROOT "C:\Program Files\Go"` 修正后重开终端
- 容器：PostgreSQL `127.0.0.1:15432`、Redis `127.0.0.1:16379`

三个 key 独立，不得混用或写成别名（`server/.env`，已在 `.gitignore` 中）：

| 变量 | 用途 |
|---|---|
| `OPENCODE_API_KEY` | 主模型通道 |
| `DEEPSEEK_API_KEY` | 备用**模型**通道 |
| `DS_WEBSEARCH_KEY` | **`search` / `fetch` 工具专用** |
| `ZHIPU_API_KEY` | 待加：`embedding-2`，与上面三个都不通用 |

---

## 8. 遗留的文档待办

| 位置 | 内容 |
|---|---|
| `docs/feat.md` §3「已知缺口」 | 部分条目已关闭但未标注（如缺口 8、14、18、31 等），需要一次复核 |
| `docs/feat.md` §3「运行方式」 | DSN 仍是 MySQL 形式，要改 PG |
| `docs/MVP-ACCEPTANCE.md` | 契约测试命令里的 DSN 仍是 MySQL 形式 |
| `docs/design/06 §3.3` | 需补 `probe.report`（Q21）与 `verify.assign` / `verify.result`（RAG P1b） |
| `docs/design/13 §7.4` | 校验阈值（正文 ≥ 200 字）是假设，需实测 |

---

## 9. 第一天做什么

1. 读 `CLAUDE.md`（自动加载）→ 本文 §1 → `docs/ALPHA-PLAN.md` §H
2. **启动 Docker Desktop**，再跑基线（约 2 分钟）：
   ```bash
   # 服务端（api + worker + migrate）在容器里跑，见 design/04 §10。
   # 第一次要构建镜像；改了 Go 代码后加 --build。
   docker compose -f compose/docker-compose.yml up -d --build api worker
   docker compose -f compose/docker-compose.yml logs -f api worker   # 另开一窗看日志

   cd server
   go build ./... && go vet ./...
   go test ./... -count=1
   MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
   MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
     go test ./internal/contracttest -count=1
   # 三端联测（会自己构建并起一个 cmd/api 子进程，用的是 18081 之类的随机端口）
   MSFV_LIVE_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
   MSFV_LIVE_REDIS_URL='redis://127.0.0.1:16379/15' \
     go test ./internal/livetest -count=1
   cd .. && node tools/build-web-assets.js && node --test web/test/*.test.js
   ```
   不绿先查环境（GOROOT、容器、数据库），**不要直接改代码**。
   Go 命令仍然需要本机工具链：**测试**在宿主上跑（`contracttest` 用 `httptest`，不依赖容器里的 api），
   **只有 api / worker 两个进程**放进容器。
3. **主线是 page 模式在真实作业平台上联调**：`extension/src/claim-adapter.js` 的选择器与
   `docs/design/14` 对齐，写入/提交判据按 14 号文档的 5 条；反爬与限流只能在真实账号下观察。
   三端的接口对接已由 §H 的联测守住，**再加接口不需要手工回归三端**。
4. 改接口时以 `server/testdata/contracts/` 为接口事实来源；前端字段名以契约与
   `docs/design/02 §1.3`（用户可见条目）为准。
5. 每完成一项按 `CLAUDE.md` 的规则往 `docs/feat.md` 末尾追加带时间戳的记录
   （**必须带 `**代码**` 与 `**测试**` 两行**），并**单独 commit**（格式见
   `docs/规范你的Git Commit.md`：`<type>(<scope>): <subject>`）。

如果只有 30 分钟：做第 1–2 步 + 读 `docs/design/06` 的接口与错误码部分，再决定先动哪一块。

**不要做的事**：不要在没跑通基线前加功能；不要手改 `testdata/generated/`；
不要重开 B1–B10 或 ADR-040–042；不要在 MySQL 上继续加表。

---

## 10. 遇到问题先查哪里

| 问题 | 查 |
|---|---|
| 这个字段该不该下发 | `01 §1.2`、`02 §1.3`、`06 §5` |
| 这个错误码怎么返回 | `04 §5.1`（折叠表是权威） |
| 状态怎么迁移 | `02 §2`（两个状态机）；版本语义看 `02 §2.3` |
| 扣费还是不计费 | `09 §3` |
| 该调几次 search | `04 §4.2`、`08 §1` |
| 页面 DOM 怎么读怎么写 | `design/14` |
| RAG 怎么存取 | `13 §4`（表）/ §6（读）/ §7（写） |
| 为什么这么设计 | `11-设计决策记录.md` 对应 ADR |

---

## 11. 从零开始的最短路径

```bash
cd C:/CodingProjects/InteractiveProject/MultiSourceFactVerify

# 0. 启动容器：数据库 + 服务端进程都在容器里（design/04 §10）
docker compose -f compose/docker-compose.yml up -d --build api worker
curl -s http://127.0.0.1:18080/readyz     # {"database":true,"ready":true}

# 1. 构建 + 静态检查
cd server
go build ./...
go vet ./...

# 2. 单元测试（不需要外部依赖，约 30 秒）
go test ./... -count=1

# 3. 契约集成测试（约 25 秒；不设 DSN 会全部跳过）
MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./internal/contracttest -count=1

# 4. 前端与扩展端
cd .. && node tools/build-web-assets.js
node --test web/test/*.test.js          # 85 条（含 4 条 live，未配置时 skip）
cd extension && node --test test/export.test.js   # 20 条

# 5. 三端对真实后端的联测（自行构建并启动 cmd/api，约 3 秒）
cd ../server
MSFV_LIVE_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
MSFV_LIVE_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./internal/livetest -count=1     # 4 条
```

**几个容易踩的坑**：

| 现象 | 原因 | 处理 |
|---|---|---|
| `package context is not in std` | `GOROOT` 被指到了 GOPATH（2026-11-09 前是本机的默认状态，已修正） | 先查 `go env GOROOT`；修正：`setx GOROOT "C:\Program Files\Go"` 后重开终端 |
| `go test ./...` 显示 ok，但改动后明明该 fail | Go 的测试缓存 | **永远带 `-count=1`** |
| 契约测试整包 skip | 没设 DSN/Redis，或 Docker 没起 | 见第 0 与第 3 步 |
| `livetest` / `live.test.js` 整包 skip | 没设 `MSFV_LIVE_DSN` / `MSFV_LIVE_REDIS_URL` | 见第 5 步；`npm test` 里那 4 条 skip 是同一原因 |
| `livetest` 报 `build cmd/api` 失败且 `context is not in std` | 子进程继承了错误的 `GOROOT` | 同上一行；`livetest` 会继承父进程环境 |
| 契约测试拒绝启动 | 库名不含 `contract`/`test`，或 Redis 用 0 号库 | 安全护栏，故意的 |
| `gen` 包测试失败说产物被改 | 手改过 `testdata/generated/` | 重跑 `go run ./cmd/contractgen` |
| `npm test` 报生成物过期 | 改了契约或前端共享代码没重新生成 | `node tools/build-web-assets.js` |
| 前端组件找不到 `$NAME$` 变量 | 用例 JSON 里的标识符没有对应变量 | 补变量表或改用 `<name>` 断言占位（12 §3.2） |
| gin 路由 404 但路径看着没错 | gin 的路径参数语法是 `:id`，不是 `{id}` | 改路由注册；契约里的 `{id}` 只用于文档 |
| 服务端连不上 PG | 端口 15432 没映射，或容器未启动 | `docker compose -f compose/docker-compose.yml ps` |
| 改了 Go 代码但容器行为没变 | 镜像还是旧的；卷挂的是数据不是源码 | `docker compose -f compose/docker-compose.yml up -d --build api worker` |
| worker 日志打 `quota monitor disabled: stub provider` | `server/.env` 里 `MODEL_PROVIDER` 还是 `stub` | 改成 `live` 后重建容器（与 test 无关，测试自己设 stub） |
| 模型报 `400 Model is unavailable` | `OPENCODE_MODEL` 已下线 | 用 `GET /zen/go/v1/models` 取现行 id（2026-11-06 起是 `deepseek-v4.1-flash`） |
| 宿主跑的 api 起不来、报 18080 被占 | 容器里的 api 正在跑 | 二选一，先 `docker compose stop api` |
| 样本读成乱码 | 读了 `docs/Examples/example.csv`（旧的 GB18030 导出） | 一律用 `internal/samples.Load` 读 `example.xlsx` |
