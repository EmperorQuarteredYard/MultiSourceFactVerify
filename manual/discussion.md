# 待讨论事项

**最后更新**：2026-10-23 20:05
**用途**：只记录**仍需你拍板**的问题。已决议的条目见 §2 索引。

> **决议正本**：`manual/discussResult.md`。

---

## 1. 仍需你拍板

### Q1. 作业平台 DOM：03 §2.2 的选择器表能否直接用？

**决议**：先按这套写，联调时再改。→ **已确认，不再是待讨论项。**（实现时选择器集中在 `selectors.js` 并带版本号）

**残留的一小问**：03 §2.2 的选择器表在 `docs/handoff.md` 里仍标着「未验证」。要不要我把那句改成「按 2026-10-23 决议先采用，待联调确认」？

---

### Q2. explanation 重写的通道优先级细节

**决议**：不计费；优先级 opencode → deepseek 官方 → 不经模型直接返回；只在 `explanation` 实际变化时调用。

**已实现**：`internal/rewrite/`，8 条单测（含降级到 fallback、失败退回原文、输出过短拒绝替换）。

**残留的一小问**：`ANTHROPIC` 协议下 OpenCode 需要 `x-opencode-session` 头，而重写调用没有 `item_id` 可作为 session。当前实现**不传 session**，这意味：

- 如果生产用 `OPENCODE_PROTOCOL=messages`，重写会因缺 session 返回 400 → 自动降级到 DeepSeek → 若 DeepSeek 也失败则返回原文。
- 如果生产用 `chat_completions`（默认），需要 session 头吗？08:33 的记录说 OpenCode **不带** `x-opencode-session` 会 400。

**要你定**：重写调用用什么 session 值？

- (a) 复用被编辑条目的 `item.PublicID`（需要把 item 传进 rewriter）
- (b) 用一个固定前缀如 `rw_<user_id>`（同一用户的润色共用一个 session）
- (c) 逐次随机（每次润色独立 session）

**我的建议**：(a)。理由：`item.PublicID` 已经是核查调用的 session 值，重写属于同一条目的操作，复用最自然；也便于在 OpenCode 侧按条目追踪。

---

### Q3~Q5

已全部决议并实现，见 §2。

---

### Q6. 模型倾向「采纳」，改写档位判断偏保守

**事实**：2026-10-23 的 20 条回放中，参考集标为「改写」的有 4 条，模型产出的 `adoption_status` 全部是「采纳」（其中 2 条因预算失败，实际可比的是 2 条）。也就是说，**只要有结果，模型就倾向判采纳**。

**影响**：改写档位的产出率为 0，而这个档位恰恰是产品的核心价值之一（把「基本对但不严谨」的陈述改准确）。

**可能原因**（都未验证）：
1. 提示词对「改写」的触发条件写得比「采纳」窄；
2. `ValidateRules/instruction-head.md` 的判定规则里，「改写」要求「事实基本成立但存在表述模糊、过绝对、条件缺失、时效不清、逻辑问题」，模型可能把这些问题判为「不影响结论」；
3. 示例只给了「采纳」和「改写」各一例，且改写例的证据冲突很明确。

**要你定**：是否把「提高改写召回」列为下一步的提示词调优目标？如果是，建议先在 20 条上做对比（改提示词前后各跑一次 `cmd/replay`，看 `adoption_match` 与 `rewrite_filled` 的变化），而不是直接改。

**我的建议**：先积累更多回放样本（比如 50 条）再调，否则容易被 2 条样本带偏。

---

## 2. 已决议（索引）

| 编号 | 事项 | 决议 | 落地状态 |
|---|---|---|---|
| D1 | billing 契约未执行 | 补 runner | ✅ `contracttest/billing_test.go`，4 个 fixture 全通过 |
| D2 | folding 4 个样本跳过 | 真实路径 + mock | ✅ `contracttest/folding_test.go`，9 条 |
| D3 | admin_present 无被测对象 | 需要最小管理端 | ✅ `/admin/v1/{stats,items,users}` + `role=admin`；4 条测试 + 契约样本 |
| D4 | 跨进程事件扇出断裂 | Redis Pub/Sub | ✅ `events/bus.go` + 6 条测试 |
| D5 | 扩展端是否算 MVP | **算** | ✅ `MVP-PLAN` 目标、P7b、时间表已改 |
| D6 | 缺 5 个 WS 事件 | 补 `item.result`/`task.done`；`group.open` 由拓展维护；`credit.low` 不做 | ✅ 前两个已实现 |
| D7 | `client_msg_id` 幂等 | 重放按首次结果再发一遍 | ✅ `idem/` + gateway |
| D8 | PATCH 不生效 | 改实现；explanation 用非思考模型重写 | ✅ 读取路径 + `rewrite/`（通道细节见 Q2） |
| D9 | `task.stop` 不停止 | 只停调度 | ✅ `ProcessItem` 检查任务状态 |
| D10 | 4 个死错误码 | 见决议 | ⬜ 注入检测待做（Q4 已决议：先返回原文，不调用检测） |
| D11 | 无限流 | 10/s 上限 | ✅ `ratelimit/`，默认 10 rps / burst 20 |
| D12 | generated 被忽略 | 移出 | ✅ |
| D13 | prompts 未拆文件 | 按 07 §1.1 拆（重要） | ✅ `internal/domain/prompt/blocks/*.md`，9 条测试 |
| D14 | ValidateRules 合并 | 其他差异采用 07；norm 行改为不保留 `raw_key_text` | ✅ 07 已改；`ValidateRules/README.md` 需要同步（见下） |
| D15 | 历史文档悬空引用 | 关闭 | ✅ 12 处改接 |
| D16 | 缺验收记录 | 先写诚实版 | ✅ `docs/MVP-ACCEPTANCE.md`（5 满足 / 2 不满足） |
| Q3 | 管理端鉴权 | 同进程、JWT + `role=admin`、独立前端页面、尽量多显示数据 | ✅ ADR-039、05 §2.8/§2.9、`admin_handlers.go` |
| Q4 | 提示词泄露检测 | 先返回原文，不调用检测，文档标注为预留改进点 | ⬜ 文档标注待补 |
| Q5 | ValidateRules 与 07 | 采用 07；norm 不保留 `raw_key_text` | ⚠️ 见下 |

---

## 3. 需要同步但无需你拍板的事项

| 事项 | 说明 |
|---|---|
| `manual/ValidateRules/README.md` 仍写「以设计文档作为主要判断依据」 | 这与 Q5「采用 07」方向一致，可以保留；但 §1 里说「其他差异采用现行版本」的措辞容易读反。**不需要你决定**，我按「以 07 为准」统一 |
| `docs/handoff.md` 的 03 §2.2 标注 | 待 Q1 的残留小问 |
| `MVP-PLAN` 目标表述（D5） | 需要改「page 与 xlsx 双模式可用」与 §6 的「不含前端拓展」 |
| `docs/MVP-ACCEPTANCE.md`（D16） | 需要写 |
| `server/prompts/*.md`（D13） | 需要拆 |
| D10 的注入检测 | Q4 已决定先不调用，需在 04 §5.1 标注「预留」 |

---

## 4. 实施中发现的偏差（不需要拍板，仅记录）

| 事项 | 说明 |
|---|---|
| `E_RATE_LIMIT` 的 HTTP 状态 | 它是 `transient` 类，对外折叠为 `E_INTERNAL`，但状态码是 429 而非 500。两者不矛盾，写测试时容易先入为主按 500 断言 |
| `Replay(since=0)` | 新连接不补发任何事件，按 06 §3.2 应走 REST 全量对齐 |
| 测试环境不跑 worker | 条目入队后不会自动处理，必须显式调 `env.processItem` |
| 任务完成判定 | `task.done` 触发条件为「无 queued/verifying/ready/blocked」。`ready` 需要用户确认，不算终态 |
| billing fixture 的 `status` 字段 | 描述的是「该场景要到达的状态」，不是前置条件——`ProcessItem` 只接受 `queued`/`retry_wait` |
| `errors.detail.admin_present` | 不再是错误折叠样本；`TestErrorContracts` 已跳过它，改由 HTTP 契约与 `admin_test.go` 覆盖 |
| 契约产物需重新生成 | 改任何 `testdata/contracts/*.json` 后必须跑 `go run ./cmd/contractgen`，否则 `gen` 的防手改测试会失败 |
