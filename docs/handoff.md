# 交接文档

**交接时间**：2026-10-23
**交接状态**：设计完成，代码未开工
**下一位接手者**：请按本文末尾「第一天做什么」开始

---

## 1. 一句话现状

设计文档已定稿到 v0.0.5 并通过一轮评审；**代码一行都没有**，`server/` 下只有一个含真实 API key 的 `.env`。下一步是按 `docs/MVP-PLAN.md` 从 P0 开始。

---

## 2. 仓库现状

```
Muti-sourceFactVerify/
├── CLAUDE.md              项目记忆（50 行，每次会话自动加载）
├── docs/
│   ├── MVP-PLAN.md        MVP 开发计划（9 阶段，11.5–12.5 人日）
│   └── handoff.md         本文
├── manual/
│   ├── 多源事实核验项目文档-v0.0.5/   ← 唯一有效设计文档（12 份）
│   ├── external/          外部接口已核实事实
│   ├── 评审回执-v0.0.5.md  B1–B10 的采纳说明与否决理由
│   ├── revise recommand.md B1–B10 拍板输入
│   ├── discussion.md      v0.0.4 的评审记录（历史）
│   └── 互联网项目架构设计-v0.0.{1,2}.md（历史，勿用）
├── extension/
│   └── lib/xlsx.full.min.js   客户端导出依赖
├── server/
│   └── .env               OpenCode + DeepSeek 的真实 key（**不要提交**）
└── .gitignore             已排除 .env 与 generated/
```

**已被删除**：`former/`（旧版扩展源码，与 v0.0.5 不兼容）。不要试图找回，也不要基于它开发。

**不是 git 仓库**：当前 `Is a git repository: false`。若执行 `git init`，第一件事是确认 `.gitignore` 生效，`.env` 不得入库。

---

## 3. 关键决策（不要重开）

这些都经过评审并有记录，理由见 `manual/评审回执-v0.0.5.md`。摘要：

| 编号 | 结论 | 最容易被误做成的样子 |
|---|---|---|
| B1 | 不隔离 To C 与作业模式 | 拆两套鉴权域、两套接口前缀 |
| B2 | 只折叠 `transient`/`model`/`internal` | 把所有业务码都折叠成 `E_INTERNAL` |
| B3 | `authority` 只有 true/false | 加「未知」第三态 |
| B4 | xlsx 由客户端生成 | 服务端生成文件放对象存储 |
| B5 | `argument` 不下发但参与拼装说明 | 把说明改成纯结论、新增 `conclusion` 字段 |
| B6 | 双层重试上限 | 只按条目限 3 次 |
| B7 | 公开注册默认 `basic` | 公开注册也给 `cobuilder` |
| B8 | 不做权威来源过滤 | 加「仅权威」开关 |
| B9 | 额度走官方 `/v1/usage` | 自己写抓取脚本或估算为主 |
| B10 | 预算硬上限 3/12/8000/32768 | 沿用旧的 10/10/16384 |

**B5 是唯一一个在本次交接中被做错过一次的**：第一版把用户可见说明改成只由结论字段拼装，被要求回退。原结构是 `head` + `verification_note.head` + `argument` + `verification_note.tail` + `tail`，不要改。

---

## 4. 文档权威性

**唯一有效**：`manual/多源事实核验项目文档-v0.0.5/`

| 场景 | 以谁为准 |
|---|---|
| 行为语义 | v0.0.5 对应章节 |
| 接口具体值 | `server/testdata/contracts/`（待建） |
| 上游接口事实 | `manual/external/` |
| 决策理由 | `评审回执-v0.0.5.md` + `11-设计决策记录.md` |
| v0.0.1–v0.0.4、`discussion.md` | **仅追溯，不实现** |

冲突时：先确认哪个对，再同时改，不允许只改一边。

---

## 5. 已核实的外部事实

这些是查证过的，可以直接用，不要重新猜：

### OpenCode Go

```
GET https://opencode.ai/zen/go/v1/usage
Authorization: Bearer <key>
→ { usage: { rolling|weekly|monthly: { status, percent, resetsAt } } }
```

- 三窗口：5h = 模型月度额度的 20%，周 = 50%，月 = 100%
- **额度按模型区分**，不是一个总池
- **只给百分比，不给金额**；调用不消耗额度
- 详见 `manual/external/opencode-go-api.md`

### 模型端点认证头（易错）

| 端点 | 正确头 |
|---|---|
| `POST /zen/go/v1/chat/completions` | `Authorization: Bearer` |
| `POST /zen/go/v1/messages` | `x-api-key`（用 Bearer 会 401） |
| `POST api.deepseek.com/anthropic/v1/messages` | `x-api-key` |

**按端点选头，不按供应商选。**

### DeepSeek 工具接口

- `POST https://api.deepseek.com/v1/tools/search` — `need_content` 恒为 `false`
- `POST https://api.deepseek.com/v1/tools/fetch` — 返回 `{title, content}`（Markdown）
- 详见 `manual/external/deepseek-{search,fetch}-api.md`

### 陈旧说法（不要引用）

网上广泛流传 OpenCode Go「5h $12 / 周 $30 / 月 $60」。官方现行口径是按模型区分的月度额度 × 20%/50%/100%。已核实，旧数字不再成立。

---

## 6. 未核实 / 阻塞项

| 项 | 状态 | 影响 |
|---|---|---|
| 作业平台真实 DOM | **未验证** | page 模式无法联调；`manual` 里的选择器来自已删除的旧代码 |
| Cherry Studio 批量测试 | **做不到** | 它没有通用批量导入测试用例的格式，只能做人工对照验证 |
| 上游 `/v1/usage` 响应稳定性 | 较新特性 | 解析器需容错，失败不得阻断核查 |
| MySQL / Redis | 用户自起 | 用 docker 镜像，VPN 用户自配 |

---

## 7. 环境

- `server/.env` 已有三个 key（真实值）：
  - `OPENCODE_API_KEY` — 主模型通道
  - `DEEPSEEK_API_KEY` — 备用**模型**通道
  - `DS_WEBSEARCH_KEY` — **`search` / `fetch` 工具专用**，独立 key
- **三个 key 不得混用，也不得在配置里写成别名**。模型通道按 token 计费，工具按调用次数计费；混用会让成本无法归集，单个 key 的配额也会互相挤占。见 10 §3、08 §1.1。
- 开发机：Windows 11，shell 是 Git Bash
- 数据库与缓存尚未启动

---

## 8. 遗留的文档待办

设计文档里已知的、不影响开工但应补的：

| 位置 | 内容 |
|---|---|
| 03 §2.2 | 选择器表来源标注为旧代码，需在真实页面上重新确认 |
| 07 §1.1 | `prompts/` 的区块文件尚未产出 |
| 04 §9.2 | `/v1/usage` 的价格表需在 P5b 实测后校准权重 |
| 12 §4 | 契约样本尚未创建（P2 的产出） |

---

## 9. 第一天做什么

1. 读 `CLAUDE.md`（50 行，已自动加载）
2. 读 `docs/MVP-PLAN.md` §2 的 P0–P2
3. 读 `manual/多源事实核验项目文档-v0.0.5/README.md` 的 B1–B10 处置表
4. 起容器：MySQL 8 + Redis 7
5. 按 P0 建 Go 项目骨架
6. **按 P2 先写契约样本**，不要跳到实现

如果只有 30 分钟：只做第 1–3 步，把 `02`（数据模型）和 `06`（接口）通读一遍，再决定怎么开工。

---

## 10. 遇到问题先查哪里

| 问题 | 查 |
|---|---|
| 这个字段该不该下发 | 01 §1.2、02 §1.3、06 §5 |
| 这个错误码怎么返回 | 04 §5.1（折叠表是权威） |
| 状态怎么迁移 | 02 §2（两个状态机） |
| 扣费还是不计费 | 09 §3.3 |
| 该调几次 search | 04 §4.2、08 §1 |
| 为什么这么设计 | `11-设计决策记录.md` 对应 ADR |
| 为什么否决了某个方案 | `评审回执-v0.0.5.md` §二 |
