# Alpha 0.0.1 功能清单

**目标**：做出**三个可运行的前端**——管理员前端、用户前端、sidepanel 拓展——覆盖各自的基础功能。

**当前基线**（2026-10-24 复核）：服务端 25 条 `/api/v1` 路由 + 5 条 `/admin/v1` 路由已实现；`extension/` 原有 `src/export.js`（导出）与其 20 条测试，Alpha 静态骨架已落地——`web/user/`、`web/admin/`、`extension/sidepanel/` 三个页面连同 `web/shared/mock/`（契约派生的 mock 层）与 `web/test/` 52 条测试。**页面可点，接口仍按本文 D 节逐项补齐**。

**范围原则**：Alpha 0.0.1 交付「能走通主流程、能自己操作」的最小前端。不追求视觉完成度，不包含设计文档里标注「后期补」的能力（灰度、支付、缓存管理、管理站写操作等）。每项都在清单里标了服务端是否已就绪。

---

## 0. 总览

| 部分 | 交付物 | 服务端就绪度 |
|---|---|---|
| **A. 用户前端** | 注册 / 登录 / Key 管理 / 积分与流水 / 任务与条目 / 用户手册 | 约 80%，缺 5 个接口 |
| **B. 管理员前端** | 登录 / 仪表盘 / 条目查询 / 用户查询 / 审计日志 / 提示词只读 | 约 40%，缺 6 组接口 |
| **C. sidepanel 拓展** | 配置 / 工作台 / 条目卡片 / 证据行 / 反馈 / 导出 / 日志 | 约 60%，缺 2 个 WS 事件语义确认 |
| **D. 服务端补齐** | A/B 需要的缺口接口 | — |

> **静态阶段的交付形态**（2026-10-24）：三个前端已按「零构建原生 HTML/CSS/JS」落地，
> 请求由 `web/shared/mock/` 在页面内应答，**不连后端**。mock 数据由
> `server/testdata/contracts/` 派生（`node tools/build-web-assets.js`），
> 有 52 条测试守护（`npm test`）。接真实后端时只需把 `MSFV.api.install()` 换成真 `fetch`；
> 但**必须先解决** `manual/discussion.md` §0 的 Q7 / Q9 / Q13 三条阻塞项。

---

## A. 用户前端（`web/user/`）

技术选型不在此清单内；要求是纯静态可部署、能用 JWT 调 `/api/v1/*`。

### A1. 账号

| 功能 | 说明 | 服务端 |
|---|---|---|
| 注册页 | 先调 `GET /auth/signup-policy` 决定是否显示邀请码输入；两种模式见 05 §1.2 | ✅ `POST /auth/register` |
| 登录页 | 邮箱 + 密码，存 access + refresh | ✅ `POST /auth/login` |
| 登出 | 清本地 token；服务端无需撤销（JWT 无状态） | ✅ 无需接口 |
| Token 刷新 | access 过期前用 refresh 换新（refresh 轮换，旧 token 立即失效） | ✅ `POST /auth/refresh` |
| 邀请码升级 | `basic` 账号输入邀请码升为 `cobuilder`，升级后 `rigors` 含 `lite` | ✅ `POST /me/invite-upgrade` |

### A2. Key 管理

| 功能 | 说明 | 服务端 |
|---|---|---|
| 列表 | 前缀 + 掩码、备注、状态、创建时间、最近使用时间 | ✅ `GET /keys` |
| 创建 | **完整 key 只展示一次**，需明确提示用户复制 | ✅ `POST /keys` |
| 禁用 | 二次确认后禁用 | ✅ `DELETE /keys/{id}` |
| 删除 | 物理删除（设计 05 §1.3 要求，当前实现只有禁用） | ❌ 需新增，但**先定语义**（见 discussion Q12） |

### A3. 积分

| 功能 | 说明 | 服务端 |
|---|---|---|
| 余额展示 | 顶栏常驻；`low_level` 为 `warn` / `critical` 时变色（05 §1.5） | ✅ `GET /credits/balance` |
| 流水 | 时间、类型、数量、余额、关联对象；游标分页 | ✅ `GET /credits/ledger`（类型枚举待定，见 discussion Q10） |
| 消费明细筛选 | 按类型 / 时间范围 | ⚠️ 06 §2.2 已写 `from` / `to`，实现只读了 `type` —— 是**实现缺口**，不是新接口 |
| 低额度预警设置 | 按积分绝对值覆写阈值、开关提醒 | ❌ 需新增 `PATCH /me/preferences` |
| 充值 | Alpha **只做占位页**，说明「尚未开放」，按钮调接口拿到 `E_PAYMENT_UNAVAILABLE` 并展示 | ✅ `POST /credits/recharge`（返回占位错误，但该码不在 06 §4 表中，见 discussion Q11） |

### A4. 任务与条目

| 功能 | 说明 | 服务端 |
|---|---|---|
| 任务列表 | 游标分页、状态、进度、条目数 | ✅ `GET /tasks` |
| 任务详情 | 进度、各状态计数、`counts` | ✅ `GET /tasks/{id}` |
| 条目列表 | 按任务筛选、按状态筛选、游标分页 | ⚠️ `GET /tasks/{id}/items` 只支持单值内部状态；按用户态筛选需先定口径（见 discussion Q9） |
| 条目详情 | 陈述、采纳情况、改写后陈述、查证说明、证据链接 + `raw_key_text` + `authority`；**不展示 `argument`** | ⚠️ `GET /items/{id}` 就绪，但**不返回陈述原文**（见 discussion Q7） |
| 人工编辑 | 改采纳情况 / 改写后陈述 / 查证说明 / 证据链接；保存后所有读取路径立即生效 | ✅ `PATCH /items/{id}` |
| 删除 | 软删除（`archived`），二次确认 | ✅ `DELETE /items/{id}` |
| 重试 | 受条目级 + 用户级额度约束，不重复计费 | ✅ `POST /items/{id}/retry` |
| 重新核查 | 生成 `attempt + 1` 新条目，计费 | ✅ `POST /items/{id}/recheck` |
| 反馈 | 对单条证据标「相关 / 无关」 | ✅ `POST /feedback` |
| 上传 xlsx | 选文件、本地筛选、列映射、预览、上传 | ✅ `POST /upload/xlsx` |
| 导出 xlsx | 拉 `export-data` → 校验 `seq_ok` → 客户端组装 | ✅ 接口 + `extension/src/export.js` 可直接复用 |

**A4 的一个约束**：用户态映射（05 §1.6）要把内部状态折成四个用户态（处理中 / 待处理 / 已完成 / 已归档），前端必须做这层映射，不能直接显示 `queued` / `verifying` 等内部值。

### A5. 用户手册（静态页）

05 §1.7 规定的六条必须出现，属于产品对用户的承诺：

1. `task_id` / `fact_id` 的用途（用户自己的标识，不含内部信息）
2. 权威性只是辅助判断，不是结论正确性的唯一依据
3. 查证说明概括结论与依据，但不逐条标注「哪条链接支撑哪句话」
4. 不提供「仅权威来源」过滤（B8）
5. 积分与重试的计费口径
6. 数据与隐私

---

## B. 管理员前端（`web/admin/`）

独立页面，**不是**用户站的一部分，也不通过拓展登录。同进程调 `/admin/v1/*`，JWT + `role = admin`（ADR-039）。

> **注意**：当前管理端只有 3 条只读路由。设计 05 §2.1 的功能清单大部分还没有服务端支撑。Alpha 0.0.1 只做「只读 + 少量安全写操作」，写操作的完整能力留给后续版本。

### B1. 账号

| 功能 | 服务端 |
|---|---|
| 登录（复用用户登录接口，登录后校验 `GET /me` 的角色） | ⚠️ `GET /me` 当前**不返回 `role`**，需补 |
| 非管理员访问 `/admin/*` 时展示 403 页 | ✅ 已返回 `E_FORBIDDEN` |

### B2. 仪表盘

| 功能 | 数据 | 服务端 |
|---|---|---|
| 总量卡片 | 用户数、任务数、条目数、失败数、待处理数、预算触顶数 | ✅ `GET /admin/v1/stats` |
| 按通道的调用与失败 | `provider`、调用数、失败数 | ✅ 同上 |
| 计费概览 | 余额分布、当日消费、失败不计费条目数 | ❌ 需新增聚合接口 |
| 模型与成本 | 按 `(provider, model, prompt_version)` 分组的 token 与成功率 | ❌ 需新增 |
| **工具用量与成本** | 检索 / 抓取次数、缓存命中率、工具与模型成本拆分、按天命中率、抓取最多的域名、调用明细 | ✅ `GET /admin/v1/tool-usage`、`GET /admin/v1/tool-calls`（2026-10-24 实现，migration 0004） |
| 额度水位 | 三窗口百分比、重置倒计时、`stale` 标记 | ❌ 需新增（数据源已有 `provider_quota_snapshots`） |

### B3. 条目查询

| 功能 | 说明 | 服务端 |
|---|---|---|
| 按 `item_id` 查询 | **管理端可见 `argument` / `provider` / `prompt_version` / `detail`**（用户端禁止的字段） | ✅ `GET /admin/v1/items/{id}` |
| 按任务 / 状态 / 时间浏览条目 | 管理端需要比用户端更强的筛选 | ❌ 需新增列表接口 |
| 搜索 | 按 `fact_id`、`task_id`、用户邮箱 | ❌ 需新增 |

### B4. 用户查询

| 功能 | 说明 | 服务端 |
|---|---|---|
| 按用户 id 查询 | 余额、authority、role、状态、注册方式 | ✅ `GET /admin/v1/users/{id}` |
| 用户列表与筛选 | 按邮箱 / 状态 / 注册时间 | ❌ 需新增 |
| 赠送积分 | 二次确认，记审计 | ❌ 需新增 |
| 修改 `role` | 升 / 降管理员 | ⚠️ 目前只有 CLI `api promote-admin`，按设计应进管理端并记审计 |

### B5. 审计日志

| 功能 | 服务端 |
|---|---|
| 列表 + 按操作人 / 动作 / 时间检索 | ❌ 需新增（表 `audit_logs` 已存在，有 `item_edit` 等写入） |

### B6. 提示词

| 功能 | 服务端 |
|---|---|
| 列出默认区块（8 个 md 的当前内容） | ❌ 需新增（内容在 `internal/domain/prompt/blocks/`，编译时嵌入） |
| 拼装预览：给定示例输入，看最终系统提示 | ❌ 需新增 |
| 版本列表（只读，`prompt_versions` 表） | ❌ 需新增 |
| **编辑 / 灰度 / 回滚** | ❌ **不在 Alpha 范围**，留后续版本（07 §1.1 与 05 §2.6 描述的是完整能力） |

### B7. Alpha 明确不做的管理端功能

按 05 §2.1 列出，但 Alpha 0.0.1 **不做**：

- 公开注册开关（涉及 `system_config` 写）
- 邀请码创建 / 禁用 / 批量
- 风控事件审核队列
- 域名规则审核（统计、推荐、加黑加白）
- 缓存用量与手动清理
- 管理端的通道切换与并发调整（涉及运行时配置）

理由：这些要么依赖尚未实现的运行时机制（缓存、并发策略），要么影响线上资金与准入，需要比 Alpha 更严格的确认与审计流程。

---

## C. sidepanel 拓展（`extension/`）

Chrome MV3，`side_panel` 常驻（03 §1）。Alpha 要的是**能在真实页面上完成一条 page 模式闭环**。

### C1. 基础

| 功能 | 说明 |
|---|---|
| `manifest.json` | 权限按 03 §9：`storage`、`sidePanel`、`tabs`、`tabGroups`、`scripting`、`webNavigation`、`downloads`、`host_permissions: <all_urls>` |
| sidepanel 骨架 | 工作台 / 配置 / 日志三个区块，宽 300–520px |
| 配置持久化 | key、数据源、档位、队列参数存 `chrome.storage` |
| `theme.css` | 颜色走 CSS 变量（03 §4.5 要求，不硬编码） |

### C2. 配置区

| 功能 | 说明 | 服务端 |
|---|---|---|
| 应用 key | 填入后用 `hello` 握手校验 | ✅ WS `hello` / `hello_ack` |
| 账号信息 | `hello_ack` 带回 `authority` 与 `rigors`，据此过滤档位 | ✅ 同上 |
| 档位选择 | full / norm / lite，`lite` 仅 `cobuilder` | ✅ 服务端也校验（WS `claim.submit` 返回 `E_FORBIDDEN`） |
| 数据源 | page / xlsx | 纯前端 |
| 选择器版本 | 只读展示 | 纯前端 |

### C3. WebSocket 客户端

| 功能 | 说明 | 服务端 |
|---|---|---|
| 连接与握手 | `hello` 带 `app_key` / `client_version` / `last_event_id` | ✅ |
| 断线退避 | 1 / 2 / 4 / 8 / 16 / 30 秒（03 §3.1） | 纯前端 |
| 心跳 | 30 秒 `ping`；连续 2 次无 `pong` 判离线 | ✅ `ping`/`pong` |
| 事件按序应用 | 按 `event_id` 去重；缺口时拉 REST 快照 | 纯前端 |
| 重连补发 | 带 `last_event_id`；`replay_truncated` 时全量对齐 | ✅ |
| 断线只读态 | 禁止提交、反馈本地暂存（03 §3.3） | 纯前端 |

### C4. 工作台

| 功能 | 说明 | 服务端 |
|---|---|---|
| 状态条 | 阶段 + 详情 + 呼吸点 | 纯前端 |
| 今日提交数 | `GET /tasks/{id}/stats?date=`，**不在本地累加**（03 §1 Q4） | ✅ |
| 进度条 | `task.state` 的 `progress` | ✅ |
| 开始 / 停止 | `task.stop` 只停调度，进行中的跑完 | ✅ |
| 当前条目卡片 | 事实点标识（`task_id` / `fact_id`）、陈述、证据行、反馈按钮、编辑入口 | ✅ |
| 预览队列 | 折叠展示后续条目 | 纯前端 |
| 导出区 | 拉 `export-data` → SheetJS 组装 | ✅（`export.js` 已实现） |

### C5. page 模式适配器

| 功能 | 说明 |
|---|---|
| `claim-adapter.js` | 读 `task_id` / `fact_id` / 陈述；回填采纳情况 → 改写后陈述 → 查证说明 → 证据链接；点「提交并继续 / 提交并停止」 |
| React 受控组件写入 | 取原生 `value` setter 赋值，再派发 `input` 与 `change`（03 §2.2） |
| 监听 `fact_id` 变化 | `MutationObserver` + 每 2 秒兜底比对，变化则进入下一题 |
| 选择器集中管理 | 全部放 `selectors.js` 并带版本号，便于整表替换 |

> **依赖**：真实作业平台 DOM 未确认。按 2026-10-23 决议，先按 03 §2.2 的现版本实现，联调时改 `selectors.js` 即可。
> **静态阶段的替代**：`extension/demo/platform.html` 按该选择器表复刻了一份样例页，
> 适配器与探测脚本可在其上跑通；它是「我们所期望的 DOM」，**不是**对真实平台的证据。

### C6. 证据探测与三级校验

| 功能 | 说明 |
|---|---|
| `evidence-probe.js` | 上报页面状态、内容类型、`raw_key_text` 命中 |
| 第一层：页面可达性 | ok / error / error_custom / redirect_home / download / login_required |
| 第二层：`raw_key_text` 命中 | 子串匹配（不分词、不做语义匹配）；空值 → `n/a` |
| 第三层：权威性 | 直接取证据项的 `authority` |
| 颜色编码 | prefix 与 body 两段，颜色走 CSS 变量；**同时配图标或文字**，不靠颜色单一传达 |
| 探测复用 | 同一 URL 5 分钟内只探测一次 |

### C7. 证据组

| 功能 | 说明 |
|---|---|
| tab 组管理 | 组名 `第{fact_id}号`（page 模式）；只为 `related` / `unreviewed` 创建 |
| 当前组展开、其余折叠 | — |
| 同一 URL 只保留一个 tab | — |

> 按 D6 决议，`group.open` 事件**不由服务端下发**，组列表由拓展端自己维护。

### C8. 日志

| 功能 | 说明 |
|---|---|
| 缓冲上限 800 条 | 03 §1 |
| 清空 / 复制 | — |

---

## D. 服务端补齐

**状态：全部落地（2026-11-06）。** A 与 B 需要的接口，按被依赖的先后排：

| # | 接口 | 被谁用 | 说明 | 状态 |
|---|---|---|---|---|
| D-1 | `PATCH /me/preferences` | A3 低额度预警设置 | 阈值覆写、提醒开关、默认档位；存 `system_config` 的 `user_prefs:<public_id>` | ✅ |
| D-2 | `GET /me` 增加 `role` 字段 | B1 登录后判断是否管理员 | 同时补 `email` / `credits` / `preferences` | ✅ |
| D-3 | `DELETE /keys/{id}` 物理删除 + `PATCH /keys/{id}` 禁用 | A2 删除 key | Q12 定案：两个动词分开，各自记审计 | ✅ |
| D-4 | `GET /credits/ledger` 支持 `from` / `to` | A3 消费明细筛选 | `from` 含、`to` 不含；接受 RFC3339 与 `YYYY-MM-DD` | ✅ |
| D-5 | `GET /admin/v1/users`（列表 + 筛选） | B4 | 按邮箱 / `user_id` / 状态 / 等级筛选，游标分页 | ✅ |
| D-6 | `GET /admin/v1/items`（列表 + 筛选） | B3 | 按 `fact_id` / `item_id` / 状态 / 任务 / 用户 / 时间；只取当前版本 | ✅ |
| D-7 | `GET /admin/v1/audit` | B5 | 按操作人 / 动作 / 时间；附带动作字典 | ✅ |
| D-8 | `GET /admin/v1/billing` | B2 计费概览 | 余额分布、今日与 30 天消费 / 赠送 / 退款、失败不计费 | ✅ |
| D-9 | `GET /admin/v1/providers` | B2 模型与成本 | 按 `(provider, model, prompt_version)` 聚合，P50 用 `percentile_cont` | ✅ |
| D-9b | `GET /admin/v1/tool-usage` / `tool-calls` | B2 工具成本 | 已实现（2026-10-24，migration 0004 + `tool_call_logs`） | ✅ |
| D-10 | `GET /admin/v1/quota` | B2 额度水位 | 每个窗口取最新一条；超两个轮询周期标 `stale` | ✅ |
| D-11 | `GET /admin/v1/prompts` | B6 提示词只读 | 区块元数据与拼装顺序；**不返回提示词正文**（06 §5） | ✅ |
| D-12 | `POST /admin/v1/credits/grant` | B4 赠送积分 | 余额、流水、审计同事务；数量 1–100000 | ✅ |
| D-13 | `PATCH /admin/v1/users/{id}/role` | B4 修改角色 | 记审计；禁止撤销自己的管理员权限 | ✅ |

实现位置：读模型在 `server/internal/store/admin.go`，handler 在 `server/internal/transport/httpapi/admin_console.go`（D-5…D-13）与 `preferences.go`（D-1）。测试见 `server/internal/contracttest/{account,admin_console}_test.go`。

**D 之外的三个实现缺陷**（做静态前端时发现，不属于新接口，但会挡住验收）：

| # | 缺陷 | 影响 |
|---|---|---|
| F-1 | 条目 DTO 的 `task_id` 是 `external_task_id`，`GET /tasks/{id}` 只认 `public_id` | 从条目详情返回任务必然 404（discussion Q13） |
| F-2 | `finishTask` 未区分来源 | page 模式任务会被置为 `completed`，违反 02 §1.6（discussion Q14） |
| F-3 | `enum.ItemSubmitted` 无任何写入点 | 进度永远到不了 100%（discussion Q15） |

---

## E. 验收标准

Alpha 0.0.1 完成 = 下面三条都能**人工走一遍**：

1. **用户前端**：新用户注册 → 创建 key → 上传一个 xlsx → 看到任务进度 → 打开条目 → 改一条查证说明并保存 → 导出结果。
2. **管理员前端**：管理员登录 → 仪表盘看到总量与按通道的调用 → 搜到一个条目并看到 `argument` / `provider` → 搜到一个用户 → 看到审计日志里有刚才那条人工编辑。
3. **sidepanel**：填入 key → 在作业平台页面点开始 → 读到题目并提交 → 收到 `item.result` → 看到证据行着色 → 点「提交并继续」完成回填 → 平台进入下一题。

三条里，第 1、2 条不依赖外部输入；第 3 条依赖真实页面 DOM（可先用一份静态样例页代替）。

**静态阶段可以先行验证的部分**（2026-10-24 已可人工走）：

| 验收项 | 静态版状态 | 走法 |
|---|---|---|
| 1. 用户前端 | 可走，除「导出结果」只报告文件名不落盘 | 打开 `web/user/index.html` |
| 2. 管理员前端 | 可走 | 打开 `web/admin/index.html`，用 `admin@example.com` 登录；普通账号会看到 403 页 |
| 3. sidepanel | 可走「样例页」一条：读题 → 100ms 后 `item.result` → 证据着色 → 回填 → 翻页 | 直接在浏览器打开 `extension/sidepanel.html`（mock 全在页内；真实拓展需 `chrome://extensions` 加载 `extension/`） |

**接真实后端前必须先解决**：discussion §0 的 Q7（条目陈述）、Q9（按用户态筛选）、Q13（条目 → 任务的 id 语义）。

---

## F. 明确不在 Alpha 0.0.1

| 项 | 原因 |
|---|---|
| 支付与充值 | 09 文档只定了积分口径，支付通道未选型 |
| 提示词编辑 / 灰度 / 回滚 | 需要版本管理与灰度机制，Alpha 只做只读预览 |
| 域名规则审核 | 依赖无关反馈的统计积累 |
| 缓存管理与失效判定 Agent | 缓存层尚未实现（`feat.md` 缺口 22 之后的项） |
| 管理端的公开注册开关、邀请码管理 | 影响准入，需要更严格的确认流程 |
| 用户站的书签 / 分享 / 团队协作 | 设计文档未定义 |
| 移动端适配 | 设计只定义了 300–520px 的侧栏与桌面站 |

---

## F2. 静态骨架的目录与约束

```
web/
├── shared/
│   ├── mock/          contracts.js（生成） / scenario.js / api.js / ws.js
│   ├── ui/            ui.js / base.css
│   └── vendor/        export.js / xlsx.full.min.js（生成，复制自 extension/）
├── user/              index.html / app.js
├── admin/             index.html / app.js
└── test/              mock.test.js / pages.test.js / adapter.test.js
extension/
├── manifest.json      MV3，权限按 03 §9
├── background.js      service worker（sidePanel 开关 + 消息中继）
├── sidepanel.html     侧边栏入口
├── sidepanel/app.js   工作台 / 样例页 / 配置 / 日志
├── src/               selectors.js / claim-adapter.js / evidence-probe.js / export.js
├── demo/platform.html 样例作业页（按 03 §2.2 复刻）
└── vendor/            生成，复制自 web/shared/
tools/
├── build-web-assets.js  契约 → contracts.js；web/shared → extension/vendor
└── dom-stub.js          测试用最小 DOM
```

**硬约束**：

- `web/` 与 `extension/` 内**不得出现提示词文本**（06 §5）。管理端提示词页只列区块与版本，不渲染内容。
- mock 只能派生自 `server/testdata/contracts/`，新增数据要标 `DEMO:` 注释；`node tools/build-web-assets.js --check` 在测试里守护。
- 三个前端都要求「改一行即可接真实后端」：`MSFV.api.install()` 换成 `fetch`，`MSFV.ws.connect()` 换成 `new WebSocket`。
- 证据颜色只走 CSS 变量，且每行必须同时有图标与文字（03 §4.5）。

**首次运行**（生成物不入库，`.gitignore` 已排除）：

```bash
node tools/build-web-assets.js   # 契约 → web/shared/mock/contracts.js；web/shared → extension/vendor、web/shared/vendor
npm test                          # 52 条
cd extension && npm test          # 20 条（原有导出测试）
```

打开方式：`web/user/index.html`、`web/admin/index.html` 直接双击即可（`file://` 下 mock 不依赖任何网络）；
`extension/sidepanel.html` 同样可直接打开看静态效果；要作为真实拓展加载，用 `chrome://extensions` 的「加载已解压的扩展程序」指向 `extension/`。

---

## G. 建议实施顺序

0. **静态骨架**（2026-10-24 已完成）：三个页面 + mock 层 + 67 条 JS 测试（`npm test` 47 + `cd extension && npm test` 20）
1. **D-2 / D-4 + F-1 / F-2 / F-3**（小改动 + 三个实现缺陷，1 天）
2. **Q7 / Q9 / Q12 拍板后改 D-3 与条目 DTO**（0.5 天）
3. **A1–A3 接真实后端**（用户站账号与 Key，最先能被真实用户使用）
4. **A4**（任务与条目，用户站的主体）
5. **B1–B4**（管理端登录、仪表盘、条目与用户查询，依赖 D-5~D-10）
6. **C1–C4 接真实 WS**（工作台；C1–C3 的静态版已完成）
7. **C5–C7**（page 适配器与三级校验，依赖真实 DOM——选择器表已抽出，样例页已验证路径）
8. **B5–B6 + D-11**（审计与提示词只读）
9. **A5 用户手册**（已完成静态版，可与任意阶段并行）
