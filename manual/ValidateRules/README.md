# ValidateRules

事实核验 Agent 的提示词，来自另一个项目的迁移。**本项目以 `manual/design/07-提示词设计.md` 为准**；本目录用作内容来源与写法参考。

| 文件 | 对应 07 §1.1 的区块 |
|---|---|
| `instruction-head.md` | `role` + `workflow`（角色、职责边界、工作流程、特殊场景策略） |
| `instruction-full.md` | `format.full`（严谨档输出格式与示例） |
| `instruction-norm.md` | `format.norm`（标准档，**不输出 `raw_key_text`**） |
| `instruction-lite.md` | `format.lite`（简洁档，扁平结构） |
| `instruction-tail.md` | `constraints`（强制约束） |

## 已知差异（2026-10-23 决议）

- **采纳情况**：五态一致（采纳 / 改写 / 无法确定 / 无需查证 / 语义不明）。
- **原文摘录字段**：统一为 `raw_key_text`（原 `exact_text` 已全部替换）。
- **`authority`**：`instruction-full.md` 已补上该字段（B3：只能是 `true` / `false`）。
- **`norm` 档**：本项目 `07 §1.2` 已改为「不保留 `raw_key_text`」，与本目录一致。
- **禁用域名**：本目录把 wikipedia / chemicalbook.cn 写死在提示词里；本项目走 `blacklist` 区块动态注入（运维可改），拆 prompts 时需迁移。
- **本目录没有的**：抵抗提示注入、预算触顶后收敛两条约束。它们在 `internal/domain/prompt/defaults.go` 的 `Constraints` 里，拆 prompts 时要保留。

## 使用方式

拆 `server/prompts/*.md`（D13）时，按上表把内容映射到 07 §1.1 的九个区块，**不要整段照搬**：本目录面向「标注人」，本项目面向「服务端编排 + 用户回填」，个别规则依赖调用方传入的信息（如「输入中可能含不可采用链接」），`claim.submit` 并没有对应字段。
