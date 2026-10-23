# 交接文档

**交接时间**：2026-10-23 12:40
**交接状态**：设计完成；服务端 P0–P6 主体 + P7 客户端导出 + P8 验收测试已落地，**进度以 `docs/feat.md` 为准**
**下一位接手者**：请按本文末尾「第一天做什么」开始

---

## 1. 一句话现状

设计文档已定稿到 v0.0.5 并通过一轮评审；**服务端代码已开工**，`server/` 下约 9,000 行实现 + 3,500 行测试，`go build` / `go vet` / `go test ./...` 全部通过（契约集成 REST+errors 24 通过 / 5 跳过，WS 7 通过，P8 验收场景 6 条通过）。**P7 客户端导出已落地**（`extension/src/export.js`，20 条 Node 测试 + 真实服务端端到端验证）。逐项进度与缺口见 `docs/feat.md`。**未完成**：扩展端其余部分（`manifest.json` / sidepanel / page 适配器）、page 模式 DOM、Apifox 实际导入、真实样本批量回放。

**上一轮为何中止**（2026-10-23 09:26）：不是代码问题 —— 主会话上下文过大（约 348k token），auto 权限模式的 Bash 安全分类器连续超时，最后一次模型请求无响应。工作区无半成品，10:30 已从零复核全绿。**长会话要勤 `/clear`**；常用命令建议加进 `permissions.allow` 以免走分类器。

---

## 2. 仓库现状

```
Muti-sourceFactVerify/
├── CLAUDE.md              项目记忆（每次会话自动加载；已移出 .gitignore，待提交）
├── docs/
│   ├── MVP-PLAN.md        MVP 开发计划（9 阶段，11.5–12.5 人日）
│   ├── feat.md            开发进度与已实现功能（带时间戳，事实来源）
│   └── handoff.md         本文
├── manual/
│   ├── design/   ← 唯一有效设计文档（12 份）
│   ├── external/          外部接口已核实事实
│   ├── ValidateRules/     事实核验 Agent 提示词（head / full / tail 三份）；已统一为 raw_key_text，与本项目 07 的合并方式待定，见 discussion.md D14
│   ├── discussion.md      **待讨论事项 D1–D16**（2026-10-23 重建，见文档头说明）
│   ├── example.xlsx       **样本唯一来源**：100 条真实事实点 + 人工参考回答
│   ├── example.csv        旧导出，有 20 条空填充行且丢失 ®/™/©；仅追溯，勿用
│   └── example.inspect.json 旧 CSV 的解析快照（历史）
├── extension/
│   ├── src/export.js      客户端导出（已完成，见缺口 22：尚无 sidepanel 入口）
│   ├── test/export.test.js  20 条（`cd extension && npm test`，无依赖）
│   ├── package.json       仅定义 test 脚本，无第三方依赖
│   └── lib/xlsx.full.min.js   客户端导出依赖
├── compose/
│   └── docker-compose.yml     MySQL 8 + Redis 7（13306 / 16379）
├── server/
│   ├── .env               三个真实 key（**不要提交**）
│   ├── cmd/{api,worker,contractgen}/
│   ├── internal/          Go 代码（实现 ~9,000 行、测试 ~3,400 行）
│   ├── migrations/        0001_init.sql（23 张表）
│   ├── internal/domain/prompt/blocks/  提示词默认区块（8 个 md，编译时嵌入）
│   └── testdata/
│       ├── contracts/     契约样本 48 个
│       ├── samples/       样本集说明（README）
│       └── generated/     contractgen 产物，勿手改（已 gitignore）
└── .gitignore             已排除 .env 与 generated/
```

**已被删除**：`former/`（旧版扩展源码，与 v0.0.5 不兼容）。不要试图找回，也不要基于它开发。

**已是 git 仓库**（分支 `main`）。`.gitignore` 已排除 `.env` 与 `generated/`；提交前确认 `.env` 未入库。

**未提交的状态**：截至 2026-10-23 12:40，`server/`、`compose/`、`docs/`、`CLAUDE.md`、`manual/`、`extension/src`、`extension/test` 均处于 untracked / modified，**尚未 commit**。仓库里只有三次历史提交（`first commit`、删旧文档、P1–P7 主体）。要保存进度就得提交一次；提交前跑 `git status` 确认 `.env` 不在列表里。

### 2.1 代码地图（接手时先看这几处）

| 你要改的 | 去这里 |
|---|---|
| 路由 / 鉴权 / 幂等中间件 | `server/internal/transport/httpapi/routes.go`、`middleware*.go` |
| REST 处理器 | `server/internal/transport/httpapi/*_handlers.go`（27 条路由；`GET /tasks` 与 `GET /tasks/{id}/items` 的游标见 06 §1/§2.3） |
| WS 网关（hello / claim.submit / 补发） | `server/internal/transport/ws/gateway.go` |
| 核查编排（状态机、工具循环、预算、扣费） | `server/internal/orchestrator/orchestrator.go` |
| 提示词 | 区块文件 `server/internal/domain/prompt/blocks/*.md`；拼装 `internal/domain/prompt/prompt.go`；加载 `defaults.go` |
| 模型适配（OpenAI / Anthropic 协议） | `server/internal/model/{openai,anthropic,stub,model}.go`（无 `router.go`，路由逻辑在 `model.go`） |
| 模型错误 → 业务码分类 | `orchestrator.go` 的 `classifyModelErr` |
| search / fetch | `server/internal/tools/` |
| 解析与结构校验 | `server/internal/domain/parse/` |
| B5 说明拼装 | `server/internal/domain/item/`（`BuildExplanation`） |
| B10 预算常量 | `server/internal/domain/budget/` |
| 单价表 | `server/internal/domain/pricing/` |
| 错误码折叠 | `server/internal/domain/apperr/` |
| B9 额度监控 | `server/internal/quota/` |
| 数据访问 | `server/internal/store/`（58 个 DAO 方法） |
| 延迟重试队列 | `server/internal/queue/` + `server/internal/worker/` |
| 样本集加载 | `server/internal/samples/` |
| 扩展端导出 | `extension/src/export.js`（拉取 → 校验 → 双 sheet → 切片；`applyWrapStyle` 是 SheetJS 社区版不写样式的补丁） |
| 契约加载 / 断言比对 / 生成 | `server/internal/contracts/{,match,gen}/`（`match` 支持 `<number>` 类型占位符；WS 多事件样本用 `expected.events[]`，见 `contracttest/ws_test.go` 的 `checkEventSet`） |
| 集成测试与服务夹具 | `server/internal/contracttest/`（`env_test.go` 里是起服务和 seed 的完整逻辑） |

---

## 3. 关键决策（不要重开）

这些都经过评审并有记录，理由见 `manual/design/11-设计决策记录.md` 的对应 ADR。摘要：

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

**B5 是唯一一个在本次交接中被做错过一次的**：第一版把用户可见说明改成只由结论字段拼装，被要求回退。原结构是 `head` + `verification_note.head` + `argument` + `verification_note.tail` + `tail`，不要改。

---

## 4. 文档权威性

**唯一有效**：`manual/design/`

| 场景 | 以谁为准 |
|---|---|
| 行为语义 | design 对应章节 |
| 接口具体值 | `server/testdata/contracts/`（48 个） |
| 上游接口事实 | `manual/external/` |
| 决策理由 | `11-设计决策记录.md` |
| **待拍板的问题** | `manual/discussion.md`（D1–D16）。它**不是**设计依据；在拍板前，实现按 `manual/design/` 走 |

冲突时：先确认哪个对，再同时改，不允许只改一边。

---

## 5. 已核实的外部事实

这些是查证过的，可以直接用，不要重新猜：

### OpenCode Go

```
GET https://opencode.ai/zen/go/v1/usage
Authorization: Bearer <key>
→ { usage: { rolling|weekly|monthly: { status, percent, resetsAt } } }
```

- 三窗口：5h = 模型月度额度的 20%，周 = 50%，月 = 100%
- **额度按模型区分**，不是一个总池
- **只给百分比，不给金额**；调用不消耗额度
- 详见 `manual/external/opencode-go-api.md`

### 模型端点认证头（易错）

| 端点 | 正确头 |
|---|---|
| `POST /zen/go/v1/chat/completions` | `Authorization: Bearer` |
| `POST /zen/go/v1/messages` | `x-api-key`（用 Bearer 会 401） |
| `POST api.deepseek.com/anthropic/v1/messages` | `x-api-key` |

**按端点选头，不按供应商选。**

### DeepSeek 工具接口

- `POST https://api.deepseek.com/v1/tools/search` — `need_content` 恒为 `false`
- `POST https://api.deepseek.com/v1/tools/fetch` — 返回 `{title, content}`（Markdown）
- 详见 `manual/external/deepseek-{search,fetch}-api.md`

### 陈旧说法（不要引用）

网上广泛流传 OpenCode Go「5h $12 / 周 $30 / 月 $60」。官方现行口径是按模型区分的月度额度 × 20%/50%/100%。已核实，旧数字不再成立。

---

## 6. 未核实 / 阻塞项

| 项 | 状态 | 影响 |
|---|---|---|
| 作业平台真实 DOM | **未验证** | page 模式无法联调；`manual` 里的选择器来自已删除的旧代码 |
| Apifox 批量测试 | **格式待实测** | 生成器已产出 `apifox-test-cases.json`，但**从未在 Apifox 中实际导入过**；断言字段以导入结果为准 |
| 上游 `/v1/usage` 响应稳定性 | 较新特性 | 解析器需容错，失败不得阻断核查（已 fail-open）；结构已于 08:33 实测一次 |
| MySQL / Redis | **已在跑** | 13306 / 16379；`msfv` 与 `msfv_contract` 两库均已建好 |

---

## 7. 环境

- `server/.env` 已有三个 key（真实值）：
  - `OPENCODE_API_KEY` — 主模型通道
  - `DEEPSEEK_API_KEY` — 备用**模型**通道
  - `DS_WEBSEARCH_KEY` — **`search` / `fetch` 工具专用**，独立 key
- **三个 key 不得混用，也不得在配置里写成别名**。模型通道按 token 计费，工具按调用次数计费；混用会让成本无法归集，单个 key 的配额也会互相挤占。见 10 §3、08 §1.1。
- 开发机：Windows 11，shell 是 Git Bash，Go 1.27.3
- **`GOROOT` 环境变量是错的**（指向 `C:\Users\12090\Go`，那是 GOPATH）。所有 Go 命令写成 `GOROOT="C:/Program Files/Go" go …`，否则报 `package context is not in std`。根治：`setx GOROOT "C:\Program Files\Go"` 后重开终端
- 容器：MySQL `127.0.0.1:13306`、Redis `127.0.0.1:16379`，**已在运行**
- 测试基线：`go test ./...` 全绿；`contracttest` 需 `MSFV_CONTRACT_DSN` + `MSFV_CONTRACT_REDIS_URL`（Redis 非 0 号库），未设置时自动跳过。完整命令见 `docs/feat.md` §4

---

## 8. 遗留的文档待办

设计文档里已知的、不影响开工但应补的：

| 位置 | 内容 |
|---|---|
| 03 §2.2 | 选择器表来源标注为旧代码，需在真实页面上重新确认 |
| 07 §1.1 | ~~区块文件尚未产出~~ 已于 2026-10-23 17:30 拆为 `internal/domain/prompt/blocks/*.md` |
| 04 §9.2 | `/v1/usage` 的价格表需在 P5b 实测后校准权重 |
| 12 §2 | ~~目录树中的样本文件名与实际不符~~ | 12:20 已补 `tasks.list` / `tasks.items` / `upload.xlsx.ok` / `claim.submit.partial_fail`，目录树同步 |
| 12 §4 | ~~清单中 4 项尚无样本~~ | 12:20 全部补齐并接入自动化；12 §4 清单复核仍是最小集 |

---

## 9. 第一天做什么

1. 读 `CLAUDE.md`（已自动加载）
2. 读 `docs/feat.md`：§1 状态总览看哪些是「已实现 / 部分 / 未实现」，§3 看缺口
3. **先跑一遍基线**，确认环境和文档一致（约 2 分钟）：
   ```bash
   GOROOT="C:/Program Files/Go" go build ./... && \
   GOROOT="C:/Program Files/Go" go vet ./...
   GOROOT="C:/Program Files/Go" MSFV_CONTRACT_DSN='…' MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
     go test ./... -count=1
   ```
   预期全绿；不绿先查环境（GOROOT、容器、两个库），不要直接改代码
4. 剩余工作按此顺序（都不需要设计决策）：
   - **扩展端外壳**：`manifest.json` + `sidepanel.html/js`，把 `export.js` 的 `exportTask()` 接到下载按钮上（缺口 22）。`save` 参数可注入，浏览器里用 `downloadSaver`
   - **Apifox 实测**：缺口 11，导入一次 `generated/apifox-test-cases.json`，按实际字段回改生成器
   - **P8 成本观测**：缺口 21，把 `manual/example.xlsx`（100 条）跑真实模型，记录成本与延迟
5. page 模式 DOM（缺口 13）**需要外部输入**：要真实作业平台页面。没有它不要动前端适配器
6. 每完成一项就按 `CLAUDE.md` 的规则往 `feat.md` 末尾追加带时间戳的记录

如果只有 30 分钟：做第 1–3 步 + 通读 `02`（数据模型）和 `06`（接口），再决定从哪开工。

**不要做的事**：不要在没跑通基线前加功能；不要手改 `testdata/generated/`；不要重开 B1–B10。

---

## 10. 遇到问题先查哪里

| 问题 | 查 |
|---|---|
| 这个字段该不该下发 | 01 §1.2、02 §1.3、06 §5 |
| 这个错误码怎么返回 | 04 §5.1（折叠表是权威） |
| 状态怎么迁移 | 02 §2（两个状态机） |
| 扣费还是不计费 | 09 §3.3 |
| 该调几次 search | 04 §4.2、08 §1 |
| 为什么这么设计 | `11-设计决策记录.md` 对应 ADR |
| 为什么否决了某个方案 | `11-设计决策记录.md` 对应 ADR（「背景」「明确不做的」两段） |

---

## 11. 从零开始的最短路径（新会话照抄即可）

```bash
cd C:/CodingProjects/InteractiveProject/MultiSourceFactVerify

# 0. 确认环境：容器在跑
docker compose -f compose/docker-compose.yml ps      # 期望两个 healthy

# 1. 构建 + 静态检查
cd server
GOROOT="C:/Program Files/Go" go build ./...
GOROOT="C:/Program Files/Go" go vet ./...

# 2. 单元测试（不需要外部依赖，约 15 秒）
GOROOT="C:/Program Files/Go" go test ./...

# 3. 契约集成测试（约 100 秒；不设 DSN 会自动跳过这一层）
GOROOT="C:/Program Files/Go" \
MSFV_CONTRACT_DSN='msfv:msfv_pass@tcp(127.0.0.1:13306)/msfv_contract?charset=utf8mb4&parseTime=true&loc=UTC' \
MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./internal/contracttest -count=1

# 4. 起服务（可选）——两种方式任选
#    a) 容器（README 默认路径）：
docker compose -f compose/docker-compose.yml up -d
#       migrate 是一次性任务，跑完 api/worker 才启动；配置读 server/.env
#    b) 本机（调试用；真实模型需 MODEL_PROVIDER=live）：
GOROOT="C:/Program Files/Go" go run ./cmd/api        # :18080
GOROOT="C:/Program Files/Go" go run ./cmd/worker     # 消费核查队列
```

> **容器与测试互不影响**：`contracttest` 用 `httptest` 在进程内起服务，不走 18080，也不依赖 `cmd/api`。容器只用于「对着真实 HTTP 服务跑」的场景。
>
> **Git Bash 的坑**：`docker exec <容器> /app/api ...` 会被路径转换毁掉，需加前缀 `MSYS_NO_PATHCONV=1`。

**基线数字**（2026-10-23 12:30 实测，偏离即为回归）：
`contracttest` REST+errors 24 通过 / 5 跳过、WS 7 通过、验收场景 6 条通过；`samples` 4 条、`model` 3 条、`gen` 5 条、`match` 8 条通过；扩展端 `node --test extension/test/export.test.js` 20 条通过。

> **勘误**：旧文档的「REST+errors 27 通过 / 5 跳过」应更正为「21 通过 / 5 跳过」（当时 26 个样本）。27 是路由条数，不是样本数。以 `-v` 逐条结果为准。

**几个容易踩的坑**：

| 现象 | 原因 | 处理 |
|---|---|---|
| `package context is not in std` | `GOROOT` 指向 GOPATH | 命令前加 `GOROOT="C:/Program Files/Go"` |
| 契约测试整包 skip | 没设 `MSFV_CONTRACT_DSN` / `MSFV_CONTRACT_REDIS_URL` | 见上文第 3 步 |
| 契约测试拒绝启动 | 库名不含 `contract`/`test`，或 Redis 用的是 0 号库 | 安全护栏，故意的，别绕过 |
| `gen` 包测试失败说产物被改 | 手改过 `testdata/generated/` | 重跑 `go run ./cmd/contractgen` |
| `E_SESSION_ID_MISSING` | 调 OpenCode 时 `SessionID` 为空 | 检查 `orchestrator` 是否传了 `it.PublicID` |
| 样本读成乱码 / 行数对不上 | `manual/example.csv` 是旧的 GB18030 导出，含 20 条空填充行且丢失 ®/™/© | 一律用 `internal/samples.Load` 读 `manual/example.xlsx`；CSV 不要再用 |
