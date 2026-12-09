# Alpha 功能清单

**目标**：做出**三个可运行的前端**——用户前端、管理员前端、sidepanel 拓展——全部跑在真实后端上。

**当前基线**（2026-11-07）：服务端 **28 条 `/api/v1` 路由 + 14 条 `/admin/v1` 路由**已实现，
本文 D 节的接口缺口**全部关闭**；数据库为 PostgreSQL 17 + pgvector；条目版本语义为
「`attempt = 0` 是当前版本」（02 §2.3）。

三个前端的**静态骨架**已落地——`web/user/`、`web/admin/`、`extension/sidepanel/`；
2026-11-13 起改为 React 19 + TypeScript + Vite（ADR-045），下文「零构建」相关描述按新栈阅读。
**2026-11-06 起三个前端都能接真实后端**（本文 §H）：默认仍是页面内 mock 演示，加 `?api=live`
或切换 sidepanel 的「数据来源」即打到 `cmd/api`；三端对真实后端的自动化联测见 §H。

作业平台的 DOM 结构已按实际运行的拓展核清，见
[`design/14-作业平台DOM结构.md`](design/14-作业平台DOM结构.md)。

**范围原则**：交付「能走通主流程、能自己操作」的最小前端。不追求视觉完成度，不包含
设计文档里标注「后期补」的能力（灰度、支付、缓存管理、域名规则审核等）。

---

## 0. 总览

| 部分 | 交付物 | 服务端就绪度 |
|---|---|---|
| **A. 用户前端** | 注册 / 登录 / Key 管理 / 积分与流水 / 任务与条目 / 用户手册 | 接口齐备；**已接真实后端**（§H） |
| **B. 管理员前端** | 登录 / 仪表盘 / 条目查询 / 用户查询 / 审计日志 / 提示词只读 | 接口齐备；**已接真实后端**（§H） |
| **C. sidepanel 拓展** | 配置 / 工作台 / 条目卡片 / 证据行 / 反馈 / 导出 / 日志 | WS 与 REST 齐备；**已接真实后端 + 真实 WS**（§H）；**C5/C6/C7 已接真实页面**（§I）；真实站点联调仍需真机 |
| **D. 服务端补齐** | A/B 需要的缺口接口 | **全部完成** |

---

## A. 用户前端（`web/user/`）

纯静态可部署，用 JWT 调 `/api/v1/*`。

### A1. 账号

| 功能 | 说明 | 服务端 |
|---|---|---|
| 注册页 | 先调 `GET /auth/signup-policy` 决定是否显示邀请码输入（05 §1.2） | ✅ `POST /auth/register` |
| 登录页 | 邮箱 + 密码，存 access + refresh | ✅ `POST /auth/login` |
| 登出 | 清本地 token；服务端无需撤销（JWT 无状态） | ✅ 无需接口 |
| Token 刷新 | access 过期前用 refresh 换新（refresh 轮换，旧 token 立即失效） | ✅ `POST /auth/refresh` |
| 邀请码升级 | `basic` 账号输入邀请码升为 `cobuilder`，升级后 `rigors` 含 `lite` | ✅ `POST /me/invite-upgrade` |
| 账号信息 | `GET /me` 返回 `user_id` / `email` / `authority` / `role` / `credits` / `rigors` / `preferences` | ✅ |

### A2. Key 管理

| 功能 | 说明 | 服务端 |
|---|---|---|
| 列表 | 前缀 + 掩码、备注、状态、创建时间、最近使用时间 | ✅ `GET /keys` |
| 创建 | **完整 key 只展示一次**，需明确提示用户复制 | ✅ `POST /keys` |
| 禁用 | 可恢复的日常操作；二次确认 | ✅ `PATCH /keys/{id}`（`{"status":"disabled"}`） |
| 删除 | 物理删除，不可恢复；二次确认 | ✅ `DELETE /keys/{id}` |

> 「禁用」与「删除」是两个动词，各自记审计（`key_disable` / `key_delete`）。
> 不要用 `DELETE` 做禁用——那是旧语义，已改。

### A3. 积分

| 功能 | 说明 | 服务端 |
|---|---|---|
| 余额展示 | 顶栏常驻；`low_level` 为 `warn` / `critical` 时变色（05 §1.5） | ✅ `GET /credits/balance` |
| 流水 | 时间、类型、数量、余额、关联对象；游标分页 | ✅ `GET /credits/ledger` |
| 消费明细筛选 | 按类型 / 时间范围（`from` 含、`to` 不含，接受 RFC3339 与 `YYYY-MM-DD`） | ✅ 同上 |
| 低额度预警设置 | 按积分绝对值覆写阈值、开关提醒、默认档位 | ✅ `PATCH /me/preferences` |
| 充值 | 只做占位页，说明「尚未开放」，按钮调接口拿到 `E_PAYMENT_UNAVAILABLE` 并展示 | ✅ `POST /credits/recharge` |

### A4. 任务与条目

| 功能 | 说明 | 服务端 |
|---|---|---|
| 任务列表 | 游标分页、状态、进度、条目数 | ✅ `GET /tasks` |
| 任务详情 | 进度、各状态计数、`counts` | ✅ `GET /tasks/{id}` |
| 条目列表 | 按任务筛选、按状态筛选、游标分页 | ✅ `GET /tasks/{id}/items`（单值内部状态） |
| 用户态筛选 | 「处理中 / 待处理 / 已完成 / 已归档」四态筛选 | ⚠️ 前端可在四态映射后本地过滤；服务端多值 `state=` 尚未实现（见 discussion A3） |
| 条目详情 | 陈述、采纳情况、改写后陈述、查证说明、证据链接 + `raw_key_text` + `authority`；**不展示 `argument`** | ✅ `GET /items/{id}`（含 `claim_text`） |
| 人工编辑 | 改采纳情况 / 改写后陈述 / 查证说明 / 证据链接；保存后所有读取路径立即生效 | ✅ `PATCH /items/{id}` |
| 删除 | 删除当前版本并从历史恢复最近一版；无历史则条目消失；二次确认 | ✅ `DELETE /items/{id}` |
| 重试 | 受条目级 + 用户级额度约束，不重复计费 | ✅ `POST /items/{id}/retry` |
| 重新核查 | 新建当前版本（`attempt = 0`），旧版本转历史；计费 | ✅ `POST /items/{id}/recheck` |
| 反馈 | 对单条证据标「相关 / 无关」 | ✅ `POST /feedback` |
| 上传 xlsx | 选文件、本地筛选、列映射、预览、上传 | ✅ `POST /upload/xlsx` |
| 导出 xlsx | 拉 `export-data` → 校验 `seq_ok` → 客户端组装 | ✅ 接口 + `extension/src/export.js` 可复用 |

**用户态映射**（05 §1.6）必须在前端做，不能把 `queued` / `verifying` 等内部值直接显示：

| 用户态 | 内部状态 |
|---|---|
| 处理中 | `queued` / `verifying` / `retry_wait` |
| 待处理 | `blocked` / `failed` / `editing` |
| 已完成 | `ready` / `confirmed` / `submitted` |
| 已归档 | `archived` |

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

### B1. 账号

| 功能 | 服务端 |
|---|---|
| 登录（复用用户登录接口，登录后校验 `GET /me` 的 `role`） | ✅ `GET /me` 返回 `role` |
| 非管理员访问 `/admin/*` 时展示 403 页 | ✅ 返回 `E_FORBIDDEN` |

### B2. 仪表盘

| 功能 | 数据 | 服务端 |
|---|---|---|
| 总量卡片 | 用户数、任务数、条目数、失败数、待处理数、预算触顶数 | ✅ `GET /admin/v1/stats` |
| 按通道的调用与失败 | `provider`、调用数、失败数 | ✅ 同上 |
| 计费概览 | 余额分布、当日与 30 天消费 / 赠送 / 退款、失败不计费条目数 | ✅ `GET /admin/v1/billing` |
| 模型与成本 | 按 `(provider, model, prompt_version)` 分组的调用数 / 失败数 / token / P50 | ✅ `GET /admin/v1/providers` |
| 工具用量与成本 | 检索 / 抓取次数、缓存命中率、工具与模型成本拆分、按天命中率、抓取最多的域名、调用明细 | ✅ `GET /admin/v1/tool-usage`、`GET /admin/v1/tool-calls` |
| 额度水位 | 三窗口百分比、重置时间、`stale` 标记、最紧窗口 | ✅ `GET /admin/v1/quota` |

### B3. 条目查询

| 功能 | 说明 | 服务端 |
|---|---|---|
| 按 `item_id` 查询 | **管理端可见 `argument` / `provider` / `prompt_version` / `detail`** | ✅ `GET /admin/v1/items/{id}` |
| 列表与筛选 | 按 `fact_id` / `item_id` 搜索，按状态 / 任务 / 用户 / 时间筛选 | ✅ `GET /admin/v1/items` |

### B4. 用户查询

| 功能 | 说明 | 服务端 |
|---|---|---|
| 按用户 id 查询 | 余额、authority、role、状态、注册方式 | ✅ `GET /admin/v1/users/{id}` |
| 用户列表与筛选 | 按邮箱 / `user_id` / 状态 / 等级 | ✅ `GET /admin/v1/users` |
| 赠送积分 | 二次确认，记审计 `credit_grant` | ✅ `POST /admin/v1/credits/grant` |
| 修改 `role` | 升 / 降管理员，记审计 `role_change`；不能撤销自己的管理员权限 | ✅ `PATCH /admin/v1/users/{id}/role` |

### B5. 审计日志

| 功能 | 服务端 |
|---|---|
| 列表 + 按操作人 / 动作 / 时间检索 + 动作字典 | ✅ `GET /admin/v1/audit` |

### B6. 提示词

| 功能 | 服务端 |
|---|---|
| 列出默认区块（8 个）的元数据与字符数 | ✅ `GET /admin/v1/prompts` |
| 拼装顺序预览（按档位） | ✅ 同上 |
| 版本列表（`prompt_versions`） | ✅ 同上 |
| **正文展示 / 编辑 / 灰度 / 回滚** | ❌ 不在 Alpha 范围（06 §5 要求任何前端都不含提示词正文） |

### B7. 明确不做的管理端功能

- 公开注册开关（涉及 `system_config` 写）
- 邀请码创建 / 禁用 / 批量
- 风控事件审核队列
- 域名规则审核（统计、推荐、加黑加白）
- 缓存用量与手动清理
- 管理端的通道切换与并发调整（涉及运行时配置）

理由：这些要么依赖尚未实现的运行时机制（缓存、并发策略），要么影响线上资金与准入，
需要比 Alpha 更严格的确认与审计流程。

---

## C. sidepanel 拓展（`extension/`）

Chrome MV3，`side_panel` 常驻（03 §1）。要的是**能在真实页面上完成一条 page 模式闭环**。

### C1. 基础

| 功能 | 说明 |
|---|---|
| `manifest.json` | 权限：`storage`、`sidePanel`、`tabs`、`tabGroups`、`scripting`、`webNavigation`、`downloads`、`host_permissions: <all_urls>` |
| sidepanel 骨架 | 工作台 / 配置 / 日志三个区块，宽 300–520px |
| 配置持久化 | key、数据源、档位、队列参数存 `chrome.storage` |
| `theme.css` | 颜色走 CSS 变量（03 §4.5 要求，不硬编码） |

### C2. 配置区

| 功能 | 说明 | 服务端 |
|---|---|---|
| 应用 key | 填入后用 `hello` 握手校验 | ✅ WS `hello` / `hello_ack` |
| 账号信息 | `hello_ack` 带回 `authority` 与 `rigors`，据此过滤档位 | ✅ |
| 档位选择 | full / norm / lite，`lite` 仅 `cobuilder` | ✅ 服务端也校验 |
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
| 今日提交数 | `GET /tasks/{id}/stats?date=`，**不在本地累加** | ✅ |
| 进度条 | `task.state` 的 `progress` | ✅ |
| 开始 / 停止 | `task.stop` 只停调度，进行中的跑完 | ✅ |
| 当前条目卡片 | 事实点标识（`task_id` / `fact_id`）、陈述、证据行、反馈按钮、编辑入口 | ✅ |
| 预览队列 | 折叠展示后续条目 | 纯前端 |
| 导出区 | 拉 `export-data` → SheetJS 组装 | ✅（`export.js` 已实现） |

### C5. page 模式适配器

平台结构见 [`design/14-作业平台DOM结构.md`](design/14-作业平台DOM结构.md)。

| 功能 | 说明 |
|---|---|
| `claim-adapter.js` | 读 `fact_id` / 陈述；回填采纳情况 → 改写后陈述 → 查证说明 → 证据链接；点「提交并继续 / 提交并停止」 |
| React 受控组件写入 | 取原生 `value` setter 赋值，再派发 `input` 与 `change`（03 §2.2） |
| 写入后比对 | 逐字段比对「期望值 == 页面当前值」，不一致就重写，最多 3 次 |
| 提交生效判据 | 点击后 3 秒内，按钮消失 / 变忙 / 文案变化 / 出现反馈元素 / 表单被清空，任一成立才算成功 |
| 监听换题 | `MutationObserver` + 每 2 秒兜底比对，「待改写事实点」文本变化则进入下一题 |
| 选择器集中管理 | 全部放 `selectors.js` 并带版本号，便于整表替换 |

`extension/demo/platform.html` 按 14 号文档复刻了一份样例页，适配器与探测脚本可在其上跑通。

**2026-11-06 补完桥接**（此前 C5/C6/C7 只有样例页那一条路，真实页面上既读不到题也回填不了）：

| 项 | 落点 |
|---|---|
| sidepanel ↔ 内容脚本 | `extension/sidepanel/page-bridge.js`（新）；`live` 走 background 中继，`demo` 直驱 iframe |
| background 中继 | `background.js`：`relay` / `query-tab` / `focus-tab` / `probe-evidence` / 证据组 / 下载 |
| 写入校验、提交判据 | `claim-adapter.js` 的 `writeVerified` / `submitAndWait`（14 §4、§5） |
| 目标标签页 | 工作台「绑定当前标签页」；回填前先切到前台（03 §7.2） |

尚未验证：真实作业平台上的选择器与反爬表现；`chrome.tabGroups` / `webNavigation` 只在假 `chrome` 对象下测过。

### C6. 证据探测与三级校验

| 功能 | 说明 |
|---|---|
| `evidence-probe.js` | 上报页面状态、内容类型、`raw_key_text` 命中 |
| 第一层：页面可达性 | ok / error / error_custom / redirect_home / download / login_required；**导航事实由 background 的 `webNavigation` 采集**（状态码、最终 URL、跳首页、下载） |
| 第二层：`raw_key_text` 命中 | 子串匹配（不分词、不做语义匹配）；空值 → `n/a` |
| 第三层：权威性 | 直接取证据项的 `authority` |
| 颜色编码 | prefix 与 body 两段，颜色走 CSS 变量；**同时配图标或文字**，不靠颜色单一传达 |
| 探测复用 | 同一 URL 5 分钟内只探测一次 |

### C7. 证据组

| 功能 | 说明 |
|---|---|
| tab 组管理 | 组名 `第{fact_id}号`（page 模式）；只为 `related` / `unreviewed` 创建；**2026-11-06 起由 background 用 `chrome.tabGroups` 真正创建与折叠** |
| 当前组展开、其余折叠 | 同步时把当前组 `collapsed: false`，其余组置 `collapsed: true` |
| 同一 URL 只保留一个 tab | 按归一化 URL 去重，重复的旧 tab 关闭 |

> `group.open` 事件**不由服务端下发**，组列表由拓展端自己维护。

### C8. 日志

| 功能 | 说明 |
|---|---|
| 缓冲上限 800 条 | 03 §1 |
| 清空 / 复制 | — |

---

## D. 服务端补齐（全部完成）

| # | 接口 | 被谁用 | 说明 |
|---|---|---|---|
| D-1 | `PATCH /me/preferences` | A3 | 阈值覆写、提醒开关、默认档位；存 `system_config` 的 `user_prefs:<public_id>` |
| D-2 | `GET /me` 的 `role` 字段 | B1 | 同时返回 `email` / `credits` / `preferences` |
| D-3 | `DELETE /keys/{id}` 物理删除 + `PATCH /keys/{id}` 禁用 | A2 | 两个动词分开，各自记审计 |
| D-4 | `GET /credits/ledger` 的 `from` / `to` | A3 | `from` 含、`to` 不含 |
| D-5 | `GET /admin/v1/users` | B4 | 邮箱 / `user_id` / 状态 / 等级筛选，游标分页 |
| D-6 | `GET /admin/v1/items` | B3 | 多条件筛选；只取当前版本 |
| D-7 | `GET /admin/v1/audit` | B5 | 操作人 / 动作 / 时间；附带动作字典 |
| D-8 | `GET /admin/v1/billing` | B2 | 余额分布、今日与 30 天收支 |
| D-9 | `GET /admin/v1/providers` | B2 | 按 provider + model + prompt_version 聚合，P50 |
| D-9b | `GET /admin/v1/tool-usage` / `tool-calls` | B2 | 工具用量与成本拆分 |
| D-10 | `GET /admin/v1/quota` | B2 | 每窗口最新一条；`stale` 标记；`tightest` |
| D-11 | `GET /admin/v1/prompts` | B6 | 区块元数据与拼装顺序；不返回正文 |
| D-12 | `POST /admin/v1/credits/grant` | B4 | 余额、流水、审计同事务 |
| D-13 | `PATCH /admin/v1/users/{id}/role` | B4 | 记审计；禁止撤销自己的管理员权限 |

实现位置：读模型 `server/internal/store/admin.go`，handler `server/internal/transport/httpapi/admin_console.go`
（D-5…D-13）与 `preferences.go`（D-1）。测试见 `server/internal/contracttest/{account,admin_console}_test.go`。

**原有的三个实现缺陷已修复**：

| # | 缺陷 | 修复 |
|---|---|---|
| F-1 | 条目 DTO 的 `task_id` 是 `external_task_id`，而 `GET /tasks/{id}` 只认 `public_id` | `ownedTask` 同时接受两种 id，且都先按当前用户过滤 |
| F-2 | page 模式任务会被置为 `completed` | `finishTask` 只在 xlsx 来源时调用 |
| F-3 | `enum.ItemSubmitted` 无写入点，进度到不了 100% | `item.review` 的 `confirm` 写入 `submitted`；回填失败停在 `confirmed` |

---

## E. 验收标准

完成 = 下面三条都能在**真实后端**上人工走一遍：

1. **用户前端**：新用户注册 → 创建 key → 上传一个 xlsx → 看到任务进度 → 打开条目 → 改一条查证说明并保存 → 导出结果。
2. **管理员前端**：管理员登录 → 仪表盘看到总量与按通道的调用 → 搜到一个条目并看到 `argument` / `provider` → 搜到一个用户 → 看到审计日志里有刚才那条人工编辑。
3. **sidepanel**：填入 key → 在作业平台页面点开始 → 读到题目并提交 → 收到 `item.result` → 看到证据行着色 → 点「提交并继续」完成回填 → 平台进入下一题。

第 1、2 条不依赖外部输入；第 3 条的页面结构已知（14 号文档），但真实站点的反爬与限流表现
只能在真机上观察。

---

## F. 明确不做

| 项 | 原因 |
|---|---|
| 支付与充值 | 09 文档只定了积分口径，支付通道未选型 |
| 提示词编辑 / 灰度 / 回滚 | 需要版本管理与灰度机制；Alpha 只做只读元数据 |
| 域名规则审核 | 依赖无关反馈的统计积累 |
| 缓存管理与失效判定 Agent | 缓存层尚未实现 |
| 管理端的公开注册开关、邀请码管理 | 影响准入，需要更严格的确认流程 |
| 用户站的书签 / 分享 / 团队协作 | 设计文档未定义 |
| 移动端适配 | 设计只定义了 300–520px 的侧栏与桌面站 |

---

## G. 目录与约束

```
web/
├── shared/
│   ├── api/           client.js（模式切换 / base URL / refresh / 幂等键 / WS 工厂）
│   ├── mock/          contracts.js（生成） / scenario.js / api.js / ws.js
│   ├── ui/            ui.js / base.css
│   └── vendor/        export.js / xlsx.full.min.js（生成，复制自 extension/）
├── user/              index.html / app.js
├── admin/             index.html / app.js
└── test/              mock.test.js / pages.test.js / adapter.test.js / client.test.js / live.test.js
extension/
├── manifest.json      MV3，权限按 03 §9
├── background.js      service worker（sidePanel 开关 + 消息中继 + 导出下载）
├── sidepanel.html     侧边栏入口
├── sidepanel/app.js   工作台 / 样例页 / 配置 / 日志
├── src/               selectors.js / claim-adapter.js / evidence-probe.js / export.js / download.js
├── demo/platform.html 样例作业页（按 14 号文档复刻）
└── vendor/            生成，复制自 web/shared/
server/internal/livetest/   三端对真实 cmd/api 的联测（H-6）
tools/
├── build-web-types.js   契约 → TS 类型与契约原文（生成物不入库）
└── build-web-assets.js  同步 extension/vendor（content script 副本）
```

**硬约束**：

- `web/` 与 `extension/` 内**不得出现提示词正文**（06 §5）。管理端提示词页只列区块与版本。
- mock 只能派生自 `server/testdata/contracts/`，新增数据要标 `DEMO:` 注释；
  `node tools/build-web-types.js --check` 在测试里守护生成物是否过期。
- 证据颜色只走 CSS 变量，且每行必须同时有图标与文字（03 §4.5）。

**首次运行**（生成物不入库，`.gitignore` 已排除）：

```bash
npm install                       # 首次：React / Vite / vitest / SheetJS
npm run gen                       # 契约 → web/shared/types/（TS 类型与契约原文）
npm test                          # vitest：46 条（4 条真实后端用例未配置时 skip）
npm run build                     # 用户站 / 管理站 / sidepanel 三个产物
cd extension && npm test          # 20 条（导出测试，仍是 node --test）
```

---

## H. 三端接真实后端（已完成 2026-11-06）

三个页面现在都能在**同一个入口**下切换数据来源：

| 端 | 演示（默认） | 真实后端 |
|---|---|---|
| 用户站 `web/user/index.html` | 直接打开 | `?api=live&apiBase=http://127.0.0.1:18080` |
| 管理端 `web/admin/index.html` | 直接打开 | 同上 |
| sidepanel | 配置页「演示」 | 配置页「真实后端」+ 服务端地址，存 `chrome.storage` |

也可以把 `<body data-msfv-mode="live">` 写死。请求层是 `web/shared/api/client.js`，三端共用。

| # | 事项 | 状态 | 落点 |
|---|---|---|---|
| H-1 | 请求层可切换，base URL 可配置 | ✅ | `web/shared/api/client.js`（`configure` / `request` / `normalizeBase`） |
| H-2 | 服务端 CORS 与预检 | ✅ | `server/internal/transport/httpapi/cors.go`；`CORS_ALLOWED_ORIGINS`（默认 `*`） |
| H-3 | WS 换真实连接 | ✅ | `client.openSocket()`；sidepanel 走它，demo/live 同形 |
| H-4 | 登录态与 refresh 轮换，失败回登录页 | ✅ | `client.refresh()`（每会话单飞）；`/auth/*` 的 401 不触发刷新 |
| H-5 | 用户态筛选在前端做；接口偏差修正 | ✅ | `web/user/app.js`（四态本地过滤）、`web/admin/app.js`（内部 `status=`） |
| H-6 | 三端对真实后端的自动化测试 | ✅ | `server/internal/livetest` + `web/test/live.test.js` |

H-5 原计划「服务端多值 `state=` 可后补」——现在仍**没做**，前端按 05 §1.6 本地过滤即可；
若条目量增长到单页装不下，再回到服务端（`discuss/discussion.md` A3 仍在）。

**联测命令**（跳过时说明环境未就绪）：

```bash
cd server
MSFV_LIVE_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
MSFV_LIVE_REDIS_URL='redis://127.0.0.1:16379/15' \
  go test ./internal/livetest -count=1
```

**接手前先读**：`docs/handoff.md`（现状与坑）、`docs/design/new/06-API接口/`（接口与错误码）、
`docs/design/new/04-用户端设计.md` 与 `new/05-管理端设计.md`（页面职责）。

---

## I. sidepanel 接真实页面（2026-11-06）

§H 让三端能连后端；本节让 sidepanel 能真的操作作业平台页面。此前 C5/C6/C7 只对
`extension/demo/platform.html` 生效——`app.js` 里没有任何 `chrome.runtime.sendMessage`，
探测用的是样例文本的本地子串匹配，`tabGroups` 权限申请了却没人用。

| # | 事项 | 落点 |
|---|---|---|
| I-1 | sidepanel ↔ 内容脚本的消息桥 | `extension/sidepanel/page-bridge.js`（新）；对调用方只暴露 `read` / `write` / `submit` / `probe` |
| I-2 | background 中继与导航事实 | `extension/background.js`（重写）：`relay`、`query-tab`、`focus-tab`、`probe-evidence`；`webNavigation` 记状态码 / 最终 URL / 跳首页 / 下载 |
| I-3 | 写入校验与重写（14 §5） | `claim-adapter.writeVerified`：逐字段比对，最多 3 次 / 3 秒 |
| I-4 | 提交判据（14 §4） | `claim-adapter.submitAndWait`：五条判据任一成立才算平台已接收；不成立则**不发** `item.review` |
| I-5 | 证据组（C7） | `chrome.tabGroups`：组名 `第{fact_id}号`、后台 tab、同 URL 去重、当前组展开 |
| I-6 | 绑定目标标签页 | 工作台「绑定当前标签页」；回填前 `focus-tab`（03 §7.2） |

**仍未做**：真实作业平台上的选择器校验与反爬观察（只能真机）；
`chrome.tabGroups` / `webNavigation` 的单元测试用的是假 `chrome` 对象（`web/test/page-bridge.test.js` 8 条）。
