# 06.05 WebSocket

> 拓展端与 server 的实时通道。**核心 loop 在 sidepanel**（03 §5），因此长连接由 sidepanel 持有。
> 通用约定见 `README.md`；事件序号与重放见 02 §11；状态机见 00 §2。

## 1. 连接

`wss://<host>/ws`

```json
{ "v": 1, "type": "hello", "payload": {
    "app_key": "ak_live_9f3c...", "client_version": "1.2.0", "last_event_id": 128 } }
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `app_key` | string | **是** | 用户的 API Key（**只传一次，建连即校验**） |
| `client_version` | string | **是** | 拓展版本，用于分发选择器表版本与排查 |
| `last_event_id` | int | 否 | 上次收到的最大 `event_id`；首连省略或 `0` |

**服务端 `hello_ack`**

```json
{ "v": 1, "type": "hello_ack", "event_id": 129, "ts": "2026-11-15T02:00:00Z", "payload": {
    "session_id": "s_1", "user_id": "u_7K3M9Q", "authority": "cobuilder",
    "rigors": ["full", "norm", "lite"],
    "replay_truncated": false,
    "selectors_version": 5 } }
```

| 字段 | 说明 |
|---|---|
| `replay_truncated` | `true` 表示 `last_event_id` 已超出保留窗口（最近 1000 条 / 24h），客户端须走 REST 全量对齐 |
| `selectors_version` | 当前生效的选择器表版本；与本地内置版本不同则拉取新表（03 §3.2） |

**鉴权失败**：返回 `error{E_KEY_INVALID}` 后**关闭连接**，客户端进入未授权态。

---

## 2. 信封

```json
{ "v": 1, "type": "task.created", "event_id": 130, "ts": "2026-11-15T02:00:03Z", "payload": {} }
```

**`event_id` 的作用域是「用户」而非「连接」**：按 `user_id` 单调递增，该用户的全部连接共享一条序列。

- 若按连接维护，重连即从 0 开始，`last_event_id` 无法对齐，补发机制失效。
- 代价：同一用户多端在线时各端看到同一条事件流，**必须按 `batch_id` 归域**（03 §9）——
  不属于本端批次的事件不得应用。
- 重放窗口：Redis 最近 1000 条，TTL 24h。超窗 → `replay_truncated = true` → 走 REST 全量对齐。
- 心跳：客户端每 30s 发 `ping`，服务端回 `pong`；连续 2 次无 `pong` 客户端断开重连。
- 退避：1 / 2 / 4 / 8 / 16 / 30 秒。

---

## 3. 上行消息（C → S）

| type | payload 要点 | 幂等键 | 响应 |
|---|---|---|---|
| `hello` | `app_key`, `client_version`, `last_event_id` | — | `hello_ack` |
| `task.submit` | `client_msg_id`, `annotation_tasks[]` | `client_msg_id` | 无 ack，见 §5 |
| `feedback.submit` | `items[]` | 无（最后一次为准） | `feedback.accepted` |
| `task.review` | `task_id`, `action`, `external_action` | — | `task.updated` |
| `probe.report` | `task_id`, `client_msg_id`, `results[]` | `client_msg_id` | `probe.reviewed` |
| `batch.stop` | `task` | — | `batch.state` |
| `batch.resume` | `task` | — | `batch.resumed` |
| `ping` | `ts` | — | `pong` |

> `task` 字段同时接受 `batch_id` 与 `batch_name`，服务端先按 `batch_id` 解析、失败再按 `batch_name`（`README §5.1`）。

---

## 4. 下行消息（S → C）

| type | payload 要点 |
|---|---|
| `hello_ack` | 见 §1 |
| `task.created` | `task`（用户可见标注任务） |
| `task.updated` | `task` + `version` |
| `group.open` | `[{id, links[]}]` |
| `batch.state` | `batch_id`, `batch_name`, `stage`, `progress`, `counts` |
| `batch.done` | `batch_id`, `batch_name`, `summary` |
| `batch.resumed` | `batch_id`, `requeued` |
| `credit.low` | `balance`, `low_level`, `estimated_remaining_tasks` |
| `feedback.accepted` | `updated`, `skipped` |
| `probe.reviewed` | `task_id`, `stored`, `skipped` |
| `log` | `level`, `msg`, `data`（仅诊断用，不承载业务信息） |
| `error` | `code`, `message`, `trace_id`, `task_id?`, `scope?` |
| `pong` | `ts` |

---

## 5. `task.submit`

```json
{ "v": 1, "type": "task.submit", "payload": {
    "client_msg_id": "cm_1763169600_ab12",
    "annotation_tasks": [{
      "batch_id": "batch38",
      "batch_name": "万象批次 38",
      "fact_id": "N0021",
      "task_text": "公司于 1999 年成立于深圳",
      "rigor": "full"
    }]
} }
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `client_msg_id` | string | **是** | 24h 幂等键 |
| `annotation_tasks[]` | array | **是** | 1–100 项 |
| `annotation_tasks[].batch_id` | string | 条件必填 | 与 `batch_name` **至少一个** |
| `annotation_tasks[].batch_name` | string | 条件必填 | 与 `batch_id` 至少一个；同时给时看 `batch_id` |
| `annotation_tasks[].fact_id` | string | **是** | 批次内唯一 |
| `annotation_tasks[].task_text` | string | **是** | 1–2000 字符 |
| `annotation_tasks[].rigor` | string | 否 | 缺省取账号默认档 |

**响应语义（无 ack）**：

| 结果 | 服务端行为 |
|---|---|
| 新建标注任务 | 发 `task.created` |
| 幂等命中（同 `(owner, batch_id, fact_id)` 已存在） | **不发 `task.created`**，发 `task.updated` 带既有标注任务快照 |
| `client_msg_id` 重复（24h 内） | 不重复建标注任务，只重放首次结果 |
| 校验失败 | 发 `error`，`task_id` 为空，`fact_id` 在 `payload` 内 |

- **单条失败不整批回滚**：数组内其余标注任务照常处理，错误逐条通过 `error` 回传。
- `rigor` 非法 → 该条 `error{E_VALIDATION}`；`rigor = lite` 且 `authority = basic` → 该条 `error{E_FORBIDDEN}`。
  两处校验都在**隐式建批次之前**，失败标注任务不建批次。
- 混合成功时 `task.created` 与 `error` **到达顺序不保证**，客户端按 `type` 分派，不做顺序假设。

**隐式建批次**：`(owner, batch_id)` 不存在时自动建批次（`stage = running`）；`batch_id` 由客户端从作业页面提取。
`batch_name` 缺省取 `batch_id`；若该名字已被本人其他批次占用，则**追加序号**（`batch38-2`）而不是报错——
拓展不可能因为命名冲突而卡住。

---

## 6. `task.review`

```json
{ "v": 1, "type": "task.review", "payload": {
    "task_id": "at_u7K3M9Q_batch38_N0021",
    "action": "confirm", "external_action": "continue" } }
```

| 字段 | 取值 | 含义 |
|---|---|---|
| `action` | `confirm` / `skip` / `manual` | 用户对结果的处置 |
| `external_action` | `continue` / `stop` / `failed` | 平台侧回填结果（仅 `confirm` 有意义） |

**状态落点**：

| `action` | `external_action` | 写入 `status` |
|---|---|---|
| `confirm` | `continue` / `stop` | `finish` |
| `confirm` | `failed` | `confirm_retry`（已接受但未写回平台，可重试） |
| `skip` | — | `ignore` |
| `manual` | — | `confirm_processing` |

> `finish` 由这里写入，是进度口径 `finish / total` 唯一能到 100% 的来源。

---

## 7. `probe.report`

承载 copilot 的**第一层（可达性）与第二层（命中）**；第三层 `authority` 本来就在证据项上，不上行（B3）。

```json
{ "v": 1, "type": "probe.report", "payload": {
    "client_msg_id": "cm_probe_ct_1_01_1763169600",
    "task_id": "at_u7K3M9Q_batch38_N0021",
    "results": [{ "content_id": "ct_1_01", "page_state": "ok", "hit_result": "all" }]
} }
```

- `page_state` / `hit_result` 任一为空串表示「本次没算出这个值」，**服务端保留原值不动**——
  只学到可达性时不会把命中结果覆盖掉。
- 取值必须在 00 §5.1 的枚举内；非法值**逐条跳过**并以 `skipped` 计数，不整批失败、不影响会话。
- 未知 `content_id` 同样计入 `skipped`。他人的 `task_id` 返回 `error{E_NOT_FOUND}`。
- `client_msg_id` 与 `task.submit` 共用 24h 幂等表。
- 回包 `probe.reviewed` 携带 `stored` / `skipped`，工作台据此判断是否需要重探。
- **服务端不据此改反馈**：`hit_result = none` 时的自动置无关仍由**客户端**发起
  `feedback.submit`（`source = copilot`，`reason = page_error`），见 03 §7.7。

---

## 8. `batch.state`

```json
{ "v": 1, "type": "batch.state", "event_id": 152, "ts": "...", "payload": {
    "batch_id": "batch38", "batch_name": "万象批次 38",
    "stage": "running", "progress": 0.42,
    "counts": { "total": 120, "verify": 23, "confirm": 30, "finish": 64, "ignore": 0, "blocked": 1, "failed": 2 } } }
```

- `progress = finish / total`；`total = 0` 时为 `0`。
- **下发外部 `batch_id`（即 `batch_name` 与 `batch_id` 都是业务标识）**：拓展端按它归域。
  内部主键**从不出现在 WS 事件里**。
- `blocked` / `failed` 单独计数，不计入 `progress`。
- 推送时机：批次阶段变化、标注任务进入终态、每累计 10 条变化后节流一次，避免高频刷屏。

---

## 9. `error`

```json
{ "v": 1, "type": "error", "event_id": 153, "ts": "...", "payload": {
    "code": "E_RETRY_LIMIT", "message": "今日重试额度已用完，可明日再试",
    "trace_id": "tr_9f3c2a", "task_id": "at_u7K3M9Q_batch38_N0021",
    "scope": "user" } }
```

- `code` 遵循 `README §3` 的折叠表：`transient` / `model` / `internal` 一律折叠为 `E_INTERNAL`。
- `scope` 仅在 `E_RETRY_LIMIT` 时出现（`task` / `user`）。
- **用户端 WS 事件中不存在 `detail` 字段**（与 REST 一致）。
- **只有 `E_KEY_INVALID` 关闭连接**；其余 `error` 不关闭。

---

## 10. 时序（page 模式）

```
拓展                                 服务端
 │ hello(app_key, last_event_id) ───▶  │
 │ ◀─────────────────────── hello_ack  │
 │ task.submit ────────────────────▶  │ 隐式建批次 + 建标注任务 verify_queued
 │                                     ├─ 余额检查 → 模型 + 工具（受预算约束）
 │                                     └─ verify_ready → confirm_queued（同步扣费）
 │ ◀────────── task.created + group.open
 │ probe.report（可达性 / 命中）──────▶ │ 写 evidence_links 的 page_state / hit_result
 │ ◀──────────────────── probe.reviewed │
 │ feedback.submit（copilot 置无关）──▶ │ 重排 → task.updated
 │ task.review(confirm, continue) ───▶ │ finish
 │ ◀────────────── batch.state / credit.low（余额接近阈值时）
```

---

## 11. 断线重连

| 情形 | 处理 |
|---|---|
| 网络中断 < 24h 且事件未超窗 | 带 `last_event_id` 重连，服务端补发 |
| 事件超窗（`replay_truncated = true`） | 客户端调 `GET /batches` + `GET /batches/{batch}/tasks?updated_since=` 全量对齐 |
| 离线 > 24h | 同超窗处理 |
| `E_KEY_INVALID` | 不重连，进未授权态，提示用户重新填 key |

- 断线期间：**只读离线态**，禁止提交（03 §5.4）。服务端批次继续执行。
- 未上行的反馈存本地队列（`sessionStorage`），重连后补传。
- 游标按 `batch_id` 分键存 `sessionStorage`：`localStorage` 全窗口共享会让两个面板互相推进游标。

---

## 12. 字段规则速查

| 消息 | 必填 | 冲突优先级 |
|---|---|---|
| `hello` | `app_key`, `client_version` | — |
| `task.submit` | `client_msg_id`, `annotation_tasks[].fact_id`, `annotation_tasks[].task_text` | `annotation_tasks[].batch_id` 优先于 `batch_name`；两者至少一个 |
| `task.review` | `task_id`, `action` | `external_action` 仅 `action = confirm` 时生效 |
| `probe.report` | `client_msg_id`, `task_id`, `results[].content_id` | `page_state` / `hit_result` 空串表示不更新该项 |
| `batch.stop` / `batch.resume` | `task` | `batch_id` 优先于 `batch_name` |
