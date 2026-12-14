# 文档索引

| 路径 | 内容 |
|---|---|
| [`design/`](design/README.md) | 目标态设计：业务模型、架构、服务端、三端、接口契约、关键逻辑、测试与部署、设计决策 |
| [`deploy/`](deploy/) | Vercel 前端托管、反向代理与访问控制、备份与恢复 |
| [`external/`](external/) | 上游接口事实（模型、搜索、抓取、Embedding） |
| [`examples/`](examples/) | 标注样本与回放输出；准确率评估样本见 `示例数据-115条.xlsx` |
| [`reference/prompts/`](reference/prompts/README.md) | 迁移参考提示词；**以 `design/07-关键业务逻辑.md` §2 为准**，不直接作为运行期提示词 |
| [`reference/git-commit.md`](reference/git-commit.md) | commit message 规范 |
| [`feat.md`](feat.md) | 开发进度（唯一事实来源，追加式、带时间戳） |
| [`feature-list.md`](feature-list.md) | 功能索引与状态 |
| [`handoff.md`](handoff.md) | 交接状态与下一步 |

## 阅读顺序

- 产品 / 需求：`design/01` → `design/00` → `design/04` → `design/07` §7 → `design/05`
- 前端（拓展）：`design/01` → `design/00` §2 → `design/03` → `design/06-API接口/05-WebSocket.md` → `design/07` §6
- 前端（用户 / 管理）：`design/01` → `design/00` §1.3 → `design/04`（或 `05`）→ `design/06`
- 后端：`design/01` → `design/00` → `design/02` → `design/06` → `design/07` → `design/08`
- 测试：`design/00` §2 → `design/06` → `design/07` → `design/08`
- 运维：`design/01` §6 → `design/08` §8 → `design/05` §4

> `discuss/` 是本地讨论目录，被 `.gitignore` 排除；拍板结果以 `design/11-设计决策记录.md` 为准。
