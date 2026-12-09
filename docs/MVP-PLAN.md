# MVP 开发计划

**目标**：跑通「提交陈述 → 核查 → 拿到结果」的完整链路，page 与 xlsx 双模式可用，接口行为可由 Apifox 与自动化脚本双重验证。

**扩展端属于 MVP 交付范围**（2026-10-23 决议，D5）：拓展承担网页注入、平台按钮点击（提交并继续 / 提交并结束）、人工编辑提交内容等作业侧功能；网页端只负责注册、Key 管理、充值与账单查询。

**依据**：`docs/design/new/`（00–08，唯一有效设计）；`docs/design/old/` 已归档。本文只排期与切分，不重复设计细节。

**Alpha 已单独立项**：三个前端（用户前端、管理员前端、sidepanel 拓展）的功能清单见 `docs/ALPHA-PLAN.md`。

---

## 1. 范围

### 做

| 模块 | MVP 边界 |
|---|---|
| 账号 | 邀请码注册 + 公开注册开关；登录 / 刷新 |
| Key | 创建、列表、禁用 |
| 任务 | page 隐式建任务、xlsx 上传建任务、状态查询、统计 |
| 条目 | 落库、列表、详情、人工编辑、重试、重新核查 |
| 核查 | full 档单模型；search / fetch；资源预算；解析与校验 |
| 计费 | 积分扣减、余额检查前置、消费流水 |
| 导出 | `GET /tasks/{id}/export-data` 分页数据（客户端组装） |
| WS | hello、claim.submit、item.created/updated、task.state、error、重连补发 |
| 测试 | 契约样本集 + 生成器 + 自动化测试 + Apifox 导入文件（测试用例） |

### 不做（后期补）

xlsx 列映射 UI、作业流程转换、转写节点、提示词灰度、域名规则治理、额度自动降并发、管理站前端、用户站前端、norm / lite 档、支付回调。

> 不做 ≠ 不设计。这些在 design 里都有定论，只是 MVP 不实现。**接口预留位置，不要堵死。**

---

## 2. 阶段与依赖

```
P0 骨架 ──► P1 数据层 ──► P2 契约样本 ──► P3 账号 ──► P4 任务与条目 ──► P5 核查核心 ──► P6 计费 ──► P7 导出 ──► P8 验收
                                                        │
                                                        └──► P5 可与 P4 并行（打桩）
```

### P0 · 骨架（半天）

- `go mod init`，目录按 10 §1
- 配置加载（环境变量 → struct），`.env.example`
- `docker-compose.yml`：mysql 8、redis 7
- `cmd/api`、`cmd/worker`、`cmd/contractgen` 三个入口的空壳
- 健康检查 `/healthz` `/readyz`

**验收**：`docker compose up -d` 后 `go run ./cmd/api` 能起，`/healthz` 返回 200。

### P1 · 数据层（1 天）

- `migrations/0001_init.sql`：02 §4 全部表 + 索引 + Redis 键说明
- `store/` 的 DAO 骨架（每表一个 Repository 接口）
- 迁移命令 `api migrate`

**验收**：空库执行迁移成功；重复执行幂等；`SHOW TABLES` 与 02 §4 一致。

**易错**：
- `items` 唯一键是 `(user_id, task_id, fact_id, attempt)`，不是 `(task_id, fact_id)`
- `utf8mb4_0900_ai_ci` 不区分大小写，email 入库前转小写
- 时间统一 `DATETIME(3)` + UTC

### P2 · 契约样本（1 天，**先于实现**）

- `testdata/contracts/` 按 12 §4 的覆盖清单写 JSON
- `cmd/contractgen`：contracts → Apifox 导入文件（测试用例）+ `.http` 集合
- 测试框架：读契约 → 发请求 → 断言

**验收**：`go run ./cmd/contractgen` 产出两份文件；Apifox 能批量导入测试用例。

**为什么排在这里**：契约先定，后面的实现才有对齐目标。后写契约一定会写成「记录当前行为」而非「规定应有行为」。

### P3 · 账号（1 天）

- 注册（邀请码 / 公开 + 风控）、登录、刷新（refresh 轮换）
- JWT 签发与校验中间件
- API Key 创建 / 校验（只存哈希，缓存 5 分钟）

**验收**：契约 `auth.*`、`keys.*` 全绿。

### P4 · 任务与条目（2 天）

- `POST /tasks`（幂等）
- `claim.submit` 隐式建任务（02 §1.6）
- 条目落库、`content_id` 生成
- `GET /tasks`、`/tasks/{id}`、`/tasks/{id}/items`、`/items/{id}`
- `GET /tasks/{id}/stats`

**验收**：契约 `tasks.*`、`items.get*`、`ws.claim.*` 全绿。

**易错**：
- page 模式必须落库；`row_seq` 是当日提交序号
- `claim.submit` 幂等命中发 `item.updated` 而非 `item.created`
- 他人条目返回 `E_NOT_FOUND`（404），不是 403

### P5 · 核查核心（3–4 天）

分三步，每步可独立验收：

**P5a 打桩链路**（1 天）
- 编排骨架：`queued → verifying → ready`
- 模型适配层接口 + 固定 JSON 打桩实现
- 解析器 + 结构校验（07 §3、04 §4.4）
- `explanation` 拼装（02 §1.5）—— **这一步就要做对，B5 的边界在这里**

**P5b 真实模型**（1–2 天）
- OpenCode Go 适配（按端点选认证头：`/chat/completions` 用 Bearer，`/messages` 用 `x-api-key`）
- DeepSeek 兜底
- 提示词拼装（`prompts/` 按 07 §1.1 分块）

**P5c 工具层**（1–2 天）
- `search` / `fetch` 封装（08 §1–2），使用独立的 `DS_WEBSEARCH_KEY`
- 抓取缓存（Redis 元数据 + 对象存储）
- 失效判定 Agent（可先固定 TTL，灰度）
- **资源预算硬上限**（B10）

**验收**：`parse/*`、`budget/*` 契约全绿；真实跑通一条陈述并落库。

**易错**：
- 预算计数跨重试累加，不重置（08 §1）
- `search` / `fetch` 触顶返回结构化错误给模型，不抛异常
- 黑名单不阻止 `fetch` 读取（08 §3.5）

### P6 · 计费（1 天）

- 余额检查前置（`queued → verifying` 之前）
- 扣费事务（`FOR UPDATE` + 乐观版本校验）
- `consume_records` 唯一键 `(item_id, attempt)`
- 双层重试配额

**验收**：`billing.*`、`items.retry.*` 契约全绿。

### P7 · 导出与 xlsx（1 天）

- `POST /upload/xlsx`（行级校验、`rejected_rows`）
- `GET /tasks/{id}/export-data`（分页、`seq_ok`）
- 拓展端 `export.js`：拉取 → 校验 → SheetJS 组装

**验收**：5000 行数据可拉完并组装；有 `argument` 的字段确认不出现在响应里。

### P7b · 扩展端外壳与 page 适配器（5–7 天，2026-10-23 起属于 MVP）

- `manifest.json`、`background.js`、`sidepanel.html/js`、`ws-client.js`、`selectors.js`、`theme.css`
- `claim-adapter.js`：读题、回填、点击「提交并继续 / 提交并结束」
- `evidence-probe.js`：页面状态、内容类型、`raw_key_text` 命中
- 三级校验与颜色编码（03 §4）
- `export.js` 接到 sidepanel 的导出按钮

**验收**：在真实作业平台上完成一条 page 模式闭环（读题 → 核查 → 回填 → 提交 → 自动进入下一题）；xlsx 模式可导入并导出。

**依赖**：page 适配器需要真实平台 DOM（03 §2.2 的选择器表先按现版本实现，联调时再改）。

### P8 · 验收（1 天）

- Apifox 导入测试用例，按场景人工验证
- 全量契约测试通过
- 真实 key 跑 20 条样本，记录成本与延迟

---

## 3. 交付物清单

| 文件 | 阶段 |
|---|---|
| `server/go.mod`、`cmd/*`、`internal/*` | P0 |
| `compose/docker-compose.yml`、`.env.example` | P0 |
| `server/migrations/0001_init.sql` | P1 |
| `server/testdata/contracts/**`（48 个 JSON，与 12 §4 覆盖清单逐项对应，无缺口） | P2 |
| `server/testdata/generated/apifox-test-cases.json` | P2 |
| `server/testdata/generated/requests.http` | P2 |
| `server/internal/domain/prompt/blocks/*.md`（提示词默认区块，编译时嵌入） | P5b |
| `extension/src/export.js`（客户端导出，B4） | P7 |
| `docs/MVP-ACCEPTANCE.md`（验收记录） | P8 |

---

## 4. 验收标准

MVP 完成的判定（全部满足）：

1. **契约测试**：12 §4 覆盖清单全部样本通过，无跳过
2. **Apifox**：测试用例可批量导入；至少 3 个场景人工验证通过（注册、提交陈述、查询结果）
3. **page 模式**：提交一条真实陈述，条目落库，`GET /tasks/{id}/stats` 返回正确计数
4. **xlsx 模式**：上传 100 行（含 3 行非法），`accepted_rows = 97`，导出数据结构完整
5. **信息边界**：响应中**不存在** `argument`、`provider`、`prompt_version`、`detail`（用户端）
6. **错误码**：`E_QUOTA_EXCEEDED` 原样返回，不折叠成 `E_INTERNAL`
7. **预算**：构造超预算条目，确认 `budget_exhausted = 1` 且不计费

---

## 5. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| 作业平台 DOM 结构未知 | page 模式无法联调 | P4 之前需要真实页面；先用 `POST /tasks` + 手工构造 claim 验证后端 |
| 模型输出不稳定 | 解析器覆盖不足 | P5a 打桩先跑通；真实样本跑够 50 条再定解析容错 |
| 上游接口变更 | 适配层返工 | 外部事实集中在 `manual/external/`，改动只影响 `model/` 与 `tools/` |
| 契约与实现漂移 | 测试失真 | 契约先行（P2）；禁止手改 `generated/`；测试不得内联期望值 |
| `server/.env` 含真实 key | 泄露 | 该文件已在工作区，**不要提交**；`.gitignore` 加 `.env` |

---

## 6. 时间估算

| 阶段 | 人日 |
|---|---|
| P0 | 0.5 |
| P1 | 1 |
| P2 | 1 |
| P3 | 1 |
| P4 | 2 |
| P5 | 3–4 |
| P6 | 1 |
| P7 | 1 |
| P7b 扩展端（新增范围） | 5–7 |
| P8 | 1 |
| **合计** | **16.5–19.5 人日** |

不含用户站 / 管理站前端。
