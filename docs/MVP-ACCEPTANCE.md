# MVP 验收记录

**验收日期**：2026-10-23
**对应标准**：`docs/MVP-PLAN.md` §4 的 7 条
**结论**：**5 条满足，2 条不满足**

> 这份记录按「现在的实际情况」写，不是按「关掉之后的样子」写。不满足的两条在第 1 节末尾，原因与下一步动作都列了。

---

## 1. 逐条判定

| # | 标准 | 判定 | 证据 |
|---|---|---|---|
| 1 | 契约测试：12 §4 覆盖清单全部样本通过，**无跳过** | ✅ **满足** | 见 §2 |
| 2 | Apifox：测试用例可批量导入；至少 3 个场景人工验证通过 | ❌ **不满足** | 产物可生成但**从未在 Apifox 中导入过**；`_meta.format` 自述 `native import shape unverified` |
| 3 | page 模式：提交真实陈述，条目落库，`GET /tasks/{id}/stats` 计数正确 | ✅ **满足（服务端层）** | `TestAcceptancePageModeAndStats` |
| 4 | xlsx 模式：上传 100 行（含 3 行非法），`accepted_rows = 97`，导出结构完整 | ✅ **满足** | `TestAcceptanceXlsxHundredRows` |
| 5 | 信息边界：`argument` / `provider` / `prompt_version` / `detail` 不出现在用户端响应 | ✅ **满足** | `TestAcceptanceForbiddenKeysEverywhere` + 契约层逐样本检查 |
| 6 | `E_QUOTA_EXCEEDED` 原样返回，不折叠成 `E_INTERNAL` | ✅ **满足** | `TestAcceptanceQuotaNotFolded` |
| 7 | 预算：超预算条目的 `budget_exhausted = 1` 且不计费 | ✅ **满足** | `TestAcceptanceBudgetExhaustedNotCharged` |

### 不满足的两条

**第 2 条（Apifox）**

- 需要：有人在 Apifox 里实际导入一次 `server/testdata/generated/apifox-test-cases.json`，按界面显示的字段回改 `internal/contracts/gen`，再人工跑注册 / 提交陈述 / 查询结果三个场景。
- 现状：生成器能稳定产出（`TestGeneratedFilesAreCurrent` 防手改），但导入格式是**按文档推测**的。
- 阻塞程度：不阻塞代码交付，阻塞「双重验证」这条验收口径。

**第 8 条（P7b 扩展端，2026-10-23 新增范围）**

MVP-PLAN §1 与 §6 在 2026-10-23 的决议（D5）中把扩展端纳入 MVP。当前 `extension/` 只有 `src/export.js`（导出）与其测试，缺：

- `manifest.json`、`background.js`、`sidepanel.html/js`、`ws-client.js`、`selectors.js`、`theme.css`
- `claim-adapter.js`（page 模式读题 / 回填 / 点击）
- `evidence-probe.js`（三级校验）

**这不是 §4 七条之一**，但按新范围它属于 MVP 交付物。

---

## 2. 第 1 条的执行证据

**命令**

```bash
cd server
GOROOT="C:/Program Files/Go" \
MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./... -count=1
```

**结果（2026-10-23 18:40 实测）**

- `contracttest` REST+errors：**24 通过 / 0 跳过**
- `contracttest` WS：**8 通过 / 0 跳过**（新增 `claim.submit.partial_fail`）
- 全包约 116 秒

**跳过项的处置**

12 §4.3 有 4 个 `errors.folding.*` 样本用 `fixtures.simulate_error` 描述折叠规则，而公共 API 故意没有故障注入口。按决议 D2，它们不再走 HTTP runner，改由 `contracttest/folding_test.go` 通过**真实路径**验证（模型传输错误 → 公开投影；余额为 0 → `blocked` 不扣费）。因此 HTTP runner 的样本集不含它们，也就没有 SKIP。

`errors.detail.admin_present` 从 pending 转正：管理端已按 ADR-039 落地（`/admin/v1/*`、`role=admin`），样本改指向 `/admin/v1/items/{id}`，由 HTTP runner 与 `contracttest/admin_test.go` 共同覆盖。

**billing 分组**

按决议 D1 新增 `contracttest/billing_test.go`，读取 `testdata/contracts/billing/` 的 4 个 fixture 并驱动真实编排，断言余额、`consume_records`、`model_call_logs` 计数与任务状态。此前这 4 个样本**没有任何测试加载**。

---

## 3. 其余各条的测试清单

| 标准 | 测试 | 位置 |
|---|---|---|
| 3 page 模式 | `TestAcceptancePageModeAndStats` | `internal/contracttest/acceptance_test.go` |
| 4 xlsx | `TestAcceptanceXlsxHundredRows` | 同上 |
| 5 信息边界 | `TestAcceptanceForbiddenKeysEverywhere`；`TestRESTContracts` 的逐样本检查；`TestAdminSeesInternalsUserDoesNot`（管理端**应当**可见，对照） | `acceptance_test.go`、`rest_test.go`、`admin_test.go` |
| 6 配额不折叠 | `TestAcceptanceQuotaNotFolded`；`TestFoldingQuotaThroughHandler`；`billing.insufficient` | `acceptance_test.go`、`folding_test.go`、`billing_test.go` |
| 7 预算不计费 | `TestAcceptanceBudgetExhaustedNotCharged`；`billing.not_charged_on_budget` | `acceptance_test.go`、`billing_test.go` |

### 第 4 条的语义偏差（已知并接受）

`MVP-PLAN §4` 写「导出数据结构完整」，而 06 §2.3 规定被拒行不落条目，因此 `row_seq` 必有缺口、`seq_ok` 必须为 `false`。测试按契约执行（断言 `seq_ok = false`），偏差记录在 `acceptance_test.go` 的注释与 `docs/feat.md` 里。

---

## 4. 覆盖范围

| 项 | 说明 |
|---|---|
| ~~真实模型批量回放~~ | **已有数据**：2026-10-23 用 `cmd/replay` 跑了 20 条（live），修复两个缺陷后失败 2/20、采纳一致 15/20，逐条与汇总见 `server/testdata/samples/replay-report.json`（gitignore）。成本与延迟见 `feat.md` 19:40 条目。**100 条全量未跑** |
| 改写档位召回 | 参考集标「改写」的 4 条，模型全部判成「采纳」。属提示词质量问题，见 `discussion.md` Q6 |
| 真实作业平台 DOM | 结构已确认，见 `docs/design/14-作业平台DOM结构.md`；`extension/src/*` 的适配器尚未按它对齐 |
| Apifox 导入 | 见第 2 条 |
| 扩展端端到端 | `export.js` 已对真实服务端验证（10 行 3 页 → 4 个文件），但无 sidepanel 入口，用户无法触发 |

---

## 5. 下一步

按投入产出排序：

1. **Apifox 实测导入**（0.5 天）——关掉第 2 条，同时产出人工验证记录
2. **P7b 扩展端外壳**（5–7 天）——MVP 新范围内的最大缺口
3. **真实样本批量回放**（0.5–1 天）——补成本与延迟数据，也是提示词调优的依据
4. **page 适配器联调**（依赖外部输入：真实平台页面）

---

## 6. 复现方式

```bash
# 1. 容器
docker compose -f compose/docker-compose.yml up -d postgres redis

# 2. 单元测试（不需要外部依赖）
cd server && GOROOT="C:/Program Files/Go" go test ./internal/... -count=1

# 3. 契约集成测试
GOROOT="C:/Program Files/Go" \
MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable' \
MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15' \
go test ./internal/contracttest -count=1 -v

# 4. 扩展端导出测试
cd ../extension && npm test
```
