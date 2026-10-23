# 提示词区块

本目录是提示词的**默认区块**，编译时嵌入二进制；数据库 `prompt_versions` 可以覆盖（07 §1.1）。**这里的内容不得出现在任何客户端产物中**（07 §8.1）。

## 文件与区块的对应

| 文件 | 区块 | 拼装位置 |
|---|---|---|
| `role.md` | `role` | 系统提示第一段 |
| `workflow.md` | `workflow` | 角色之后 |
| `budget.md` | `budget` | 检索预算段（拼装时注入具体的 `search` / `fetch` 上限） |
| `authority.md` | `authority` | 权威性判定段 |
| `format.full.md` | `format.full` | 严谨档输出格式 |
| `format.norm.md` | `format.norm` | 标准档输出格式 |
| `format.lite.md` | `format.lite` | 简洁档输出格式 |
| `constraints.md` | `constraints` | 最后一段 |
| （动态） | `blacklist` | 由 `PROMPT_BLACKLIST_DOMAINS` 与 `domain_rules` 表注入，无静态文件 |
| （用户可选） | `language` | 证据链接语言偏好，作为追加项拼在末尾 |

## 修改约定

- 改这里等于改**默认值**；已经有 `prompt_versions` 记录的部署不会自动跟随，需要走上线流程。
- 三档共用 `role` / `workflow` / `budget` / `authority` / `constraints`，只有 `format.*` 不同（07 §1）。
- 改完必须跑 `go test ./internal/domain/prompt`：它会检查每个区块非空、三档格式齐全、且提示词文本没有出现在客户端产物目录里。
- 文件缺失或为空会让 `DefaultBlocks()` panic，而不是带着半个提示词启动。

## 与 `manual/ValidateRules/` 的关系

`manual/ValidateRules/` 是另一个项目的提示词，作为内容来源参考。本目录以 `manual/design/07-提示词设计.md` 为准，吸收了 `instruction-head.md` 的特殊场景策略（时效、地域、法规、计算、玄学、气温）与 `instruction-norm.md` / `instruction-lite.md` 的档位格式。差异清单见 `manual/ValidateRules/README.md`。
