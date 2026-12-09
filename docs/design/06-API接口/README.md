# 06 API 接口

> 本目录定义**对外契约**。实现可以变，契约不能变；契约变更必须同步 `server/testdata/contracts/`。
>
> | 文件 | 内容 |
> |---|---|
> | `README.md`（本文件） | 通用约定、响应包络、错误码与掩码、字段定位规则 |
> | `01-账号与密钥.md` | 注册、登录、刷新、改密、`/me`、API Key |
> | `02-积分与消费.md` | 余额、流水、消费明细、充值、赠送（管理端操作） |
> | `03-批次与标注任务.md` | 批次 CRUD、标注任务列表 / 详情 / 编辑 / 删除 / 重试 / 重新核查、反馈 |
> | `04-导出与统计.md` | 导出数据分页、提交统计 |
> | `05-WebSocket.md` | 连接、信封、上行与下行消息、重连 |
> | `06-管理端.md` | `/admin/v1/*` 全部接口 |
>
> 数据模型见 00；错误码分类与折叠见 02 §7；状态机见 00 §2。

---

## 1. 通用约定

| 项 | 约定 |
|---|---|
| Base URL | `https://<host>/api/v1`（用户端与拓展）、`https://<host>/admin/v1`（管理端） |
| 鉴权 | 用户端 / 管理端：`Authorization: Bearer <access_token>`；拓展端与 MCP 客户端：`X-Api-Key: ak_...`（MCP 亦接受 `Authorization: Bearer <api_key>`） |
| 内容类型 | 请求与响应均为 `application/json; charset=utf-8`；上传为 `multipart/form-data` |
| 时间 | 请求与响应一律 UTC、ISO 8601（`2026-11-15T02:11:00Z`）；仅文档展示用北京时间 |
| 金额 | 积分是整数，单位「分」以外的字段一律 `*_micros`（微元），整数 |
| 分页 | `cursor`（不透明）+ `limit`（默认 50，上限 200；导出另有 2000 上限） |
| 幂等 | 写操作支持 `Idempotency-Key` 头；语义见 §4 |
| 跨域 | 反射 `Origin`（默认 `*`），`OPTIONS` 预检回 204；鉴权只用 header，**不使用 cookie 传递业务凭据** |

## 2. 响应包络（唯一形态）

**所有 HTTP 响应（含错误）统一为**：

```json
{
  "code": "OK",
  "message": "成功",
  "data": { }
}
```

| 字段 | 类型 | 必出现 | 说明 |
|---|---|---|---|
| `code` | string | 是 | 业务码。成功恒为 `"OK"`；失败见 §3 |
| `message` | string | 是 | 业务码的中文描述，**可直接展示给用户** |
| `data` | object \| array \| null | 是 | 业务数据。失败时为 `null`（**不是省略**） |
| `trace_id` | string | 失败时 | 仅失败出现，用于客服排查 |

**HTTP 状态码仍表达语义**（400/401/403/404/409/402/422/429/5xx），与 `code` 一一对应；
**`code` 才是程序判断依据**，客户端不得只看 HTTP 状态。

> 分页列表的 `data` 形态固定为 `{ "items": [...], "next_cursor": <不透明值|null>, "total": <int|null> }`。

**失败响应示例**：

```json
{ "code": "E_QUOTA_EXCEEDED", "message": "积分不足，请充值后继续", "data": null, "trace_id": "tr_9f3c2a" }
```

**字段命名**：`snake_case`。响应中**不得出现** `argument`、`provider`、`prompt_version`、
内部堆栈、上游响应片段、成本与额度数值（管理端除外，见 `06-管理端.md`）。

## 3. 通用业务码

### 3.1 成功码

| `code` | HTTP | 说明 |
|---|---|---|
| `OK` | 200 / 201 / 202 | 成功。创建类用 201，异步受理用 202 |

### 3.2 协议层错误码

| `code` | HTTP | 含义 | 用户可见 |
|---|---|---|---|
| `E_UNAUTHORIZED` | 401 | 未认证、token 无效或已过期、邮箱或密码错误（**不区分是哪一项**） | 是 |
| `E_KEY_INVALID` | 401 | API Key 无效、已禁用或已删除 | 是（附「请重新填入 key」） |
| `E_FORBIDDEN` | 403 | 无权限：非本人资源、档位限制（`basic` 用 `lite`）、非管理员访问 `/admin/v1` | 是 |
| `E_NOT_FOUND` | 404 | 资源不存在。**不区分「不存在」与「非本人」**，避免探测 | 是 |
| `E_VALIDATION` | 400 | 参数错误。`data` 为 `{ "fields": { "字段": "原因" } }` | 是 |
| `E_CONFLICT` | 409 | 状态冲突：邮箱已注册、批次名重复、已是 `cobuilder`、幂等键复用不同请求体 | 是 |
| `E_INVITE_INVALID` | 400 | 邀请码不存在 / 已禁用 / 已过期 / 已用尽 | 是 |
| `E_REGISTRATION_REJECTED` | 400 | 注册风控拒绝 | 是 |
| `E_PAYMENT_UNAVAILABLE` | 409 | 充值通道未开放（占位接口） | 是 |
| `E_RATE_LIMIT` | 429 | 平台自身限流（用户 / Key / IP）；响应头带 `Retry-After`。上游模型限流折叠为 `E_INTERNAL`（D22） | 是 |

### 3.3 业务层错误码

| `code` | HTTP | 分类 | 含义 | 用户可见 |
|---|---|---|---|---|
| `E_QUOTA_EXCEEDED` | 402 | `user_action` | 积分不足，批次已暂停 | **是**（必须明确告知） |
| `E_PLAN_EXPIRED` | 402 | `user_action` | 套餐到期（预留） | 是 |
| `E_CONCURRENCY_EXCEEDED` | 429 | `user_action` | 并发批次数超限 | 是 |
| `E_RETRY_LIMIT` | 409 | `user_action` | 重试额度耗尽；`data.scope` 为 `task` / `user` | 是 |
| `E_CONTENT_REJECTED` | 422 | `permanent` | 内容被上游拒绝 | 是（「结果不可用」） |

### 3.4 折叠为 `E_INTERNAL` 的码（**不出现在对外响应里**）

| 内部码 | 分类 | 触发 |
|---|---|---|
| `E_TIMEOUT` | transient | 上游超时 |
| `E_NETWORK` | transient | 连接失败 / DNS / 重置 |
| `E_UPSTREAM_5XX` | transient | 上游 5xx |
| `E_PARSE_FAILED` | model | 非法 JSON 或缺字段 |
| `E_EMPTY_STATUS` | model | 采纳情况为空 |
| `E_BUDGET_EXHAUSTED` | model | 单条标注任务的资源预算耗尽且无有效结果 |
| `E_INTERNAL` | internal | 未分类异常 |

对外统一为 `E_INTERNAL` + `500` + 「内部错误，请稍后重试」，并附 `trace_id`。真实码只出现在
日志、`error_events` 与管理端的 `detail` 中。

> **折叠范围只有 `transient` / `model` / `internal` 三类**（B2）。把 `E_QUOTA_EXCEEDED`
> 折叠成 `E_INTERNAL` 是明确的错误：用户必须知道是余额不足。

### 3.5 管理端的 `detail`

管理端（`/admin/v1/*`）所有失败响应额外带 `detail`：真实业务码、上游状态码、归因摘要。
用户端与拓展端**不存在该字段**（不是空值，是字段不出现）。

## 4. 幂等

| 项 | 约定 |
|---|---|
| 适用方法 | `POST` / `PATCH` / `DELETE` |
| 键格式 | 客户端生成的 UUID v4，或「业务标识 + 时间戳」的稳定串 |
| 存储 | Redis `idem:{key}` → 首次响应的 byte-for-byte 副本，TTL 24h；Redis 是必需依赖（D24） |
| 重复请求 | 原样返回首次响应，附响应头 `Idempotent-Replay: true` |
| 同键不同体 | `409 E_CONFLICT`（客户端复用了键） |
| 必填范围 | `POST /batches`、`POST /batches/{batch}/tasks`、`POST /feedback`、`POST /tasks/{id}/retry`、`POST /tasks/{id}/recheck`、`POST /credits/recharge` |
| 可省略 | 其余写操作；省略时不做幂等保护（如 `POST /keys` 每次都新建） |

## 5. 字段定位规则（必填、非必填、冲突优先级）

**本节的所有规则都是契约的一部分**，实现与测试必须一致。

### 5.1 定位字段的通用模式

许多接口接受「标识」或「名称」二选一定位资源。统一规则：

| 规则 | 表述 |
|---|---|
| **至少一个** | 定位字段组内**至少提供 1 个**；全部缺失返回 `400 E_VALIDATION`，`data.fields` 指出缺失的组 |
| **冲突优先级** | 组内**同时出现时按优先级取第一个有效者**，其余字段**忽略且不报错**（不产生 `E_CONFLICT`） |
| **同时校验** | 只要提供了某字段，它就必须**合法且属于当前用户**；即使它会被优先级更高的字段覆盖，也要校验（防止用非法字段做探测） |

### 5.2 具体分组

| 接口 | 定位字段组 | 优先级 | 说明 |
|---|---|---|---|
| 批次相关全部接口 | `batch_id` \| `batch_name` | **`batch_id` 优先** | 两者至少一个；同时存在看 `batch_id`。路径参数接受 `batch_id` 或 `batch_name` |
| 标注任务相关全部接口 | `task_id`（路径） | — | 路径参数只认 `task_id`；按 `(batch_id, fact_id)` 查询走 `GET /tasks?batch_id=&fact_id=`（D09） |
| `GET /tasks/{task}` 及其子资源 | `task_id`（路径） | — | `row_seq` 只用于在批次内定位单个标注任务，不参与组内优先级；`(batch_id, fact_id)` 走查询接口 |
| 证据反馈 | `content_id` | 无组 | 在 `task_id` 已确定的前提下定位证据项，必填 |
| `GET /batches/{id}/tasks` | `state` \| `status` | **`state` 优先** | `state` 是用户态四值，`status` 是内部状态（多值逗号分隔，管理端与调试用）；同时出现看 `state` |

### 5.3 字段类型与约束

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `batch_id` | string | 组内至少一 | 1–64 字符，`[A-Za-z0-9_\-]+` |
| `batch_name` | string | 组内至少一 | 1–64 字符，用户内唯一 |
| `fact_id` | string | 条件必填 | 1–64 字符，批次内唯一 |
| `task_text` | string | 是 | 1–2000 字符；空陈述由客户端过滤，不入库（D13） |
| `rigor` | string | 否 | `full` / `norm` / `lite`；缺省取账号默认档；`lite` 需 `cobuilder` |
| `row_seq` | int | 否 | ≥ 1；提供了就必须从 1 开始连续、无重复（导出按它排序） |
| `metadata` | object | 否 | 创建批次时由客户端透传，服务端原样存 `metadata_json` |
| `adoption_status` | string | 否 | 五值之一；`rewrite` 时 `rewritten_claim` 必填 |
| `feedback` | string | 是 | `related` / `unrelated` |
| `page_state` / `hit_result` | string | 否 | 见 00 §5.1；空串表示「本次没算出」，服务端保留原值 |
| `limit` | int | 否 | 1–200；导出接口 1–2000 |
| `cursor` | string | 否 | 不透明游标；非法返回 `400 E_VALIDATION`，**不静默从头开始** |

## 6. 字段掩码

响应中的敏感字段必须掩码，且**掩码在服务端完成**，不下发原文再由前端遮。

| 字段 | 下发展示形态 | 说明 |
|---|---|---|
| API Key | `ak_live_9f3c****`（前 12 位 + 4 个星号） | **完整 key 只在 `POST /keys` 的 201 响应中出现一次**；此后任何接口都不再返回 |
| 邮箱 | `us***@example.com`（保留首 2 位与完整域名） | 用于「我的账号」与管理员列表；同一接口内出现多处时一致 |
| 密码 | 永不下发 | 请求里也只收明文一次，落库即哈希 |
| IP | 永不下发明文 | 风控记录只存哈希；管理端展示 `ip_hash` 前 8 位 |
| `refresh_token` | 仅出现在登录 / 刷新响应 | 不进入任何列表接口；不写日志 |
| 支付信息 | 首期不落地 | 充值只返 `order_id` 与跳转地址 |

**掩码规则实现**：集中在 `dto/mask.go`，与 `msvcErrors` 同级；各接口不得自行拼接星号。

## 7. 版本与兼容

- 路径带版本（`/api/v1`），**同一大版本内只增字段、不改语义、不删字段**。
- 新增字段一律可缺省，客户端必须容忍未知字段。
- 破坏性变更升 `/api/v2`，与 v1 并行一个发布周期。
- 导出数据接口额外承诺：**字段只增不减**，因为已安装的旧版拓展依赖它（B4 的直接后果）。

## 8. 与契约样本的关系

`server/testdata/contracts/` 是**唯一事实来源**：本目录描述语义，样本文件固定具体值。
两者冲突时先确认谁错，再同时修改，**不允许只改一边**（详见 08 §3）。
新增接口的固定顺序：**先写契约 JSON → 再改本文 → 再写实现**。
