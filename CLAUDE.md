# CLAUDE.md

多源事实核验系统：接收待查证陈述，调用大模型 + 检索工具取证，判定真伪并改写。To C。

**服务端已开工**：`server/` 下有 P0–P6 主体 + P8 验收测试，**以 `docs/feat.md` 为进度事实来源**。设计文档 `manual/design/` 是唯一有效版本。

## 读什么

| 任务 | 先读 |
|---|---|
| 写迁移 / 数据模型 | `02-业务术语与数据模型.md` |
| 写接口 / 测试 | `06-接口与协议.md` → `12-测试契约样本集.md` |
| 写核查逻辑 | `04-服务端设计.md`（资源预算、错误码）→ `07`（提示词）→ `08`（search/fetch） |
| 计费与重试 | `09-计费与重试.md` |
| 上游接口 | `manual/external/` |
| 决策背景 | `README.md` 的 B1–B10 表 → `11-设计决策记录.md` |

## 硬约束

改动前先确认没碰这些（每项都有评审记录，不要"优化"回去）：

- **B1** 不隔离 To C 与作业；`task_id` / `fact_id` 对用户公开
- **B2** 错误码只折叠 `transient` / `model` / `internal`；`E_QUOTA_EXCEEDED` 等原样返回
- **B3** `authority` 只有 `true` / `false`，无"未知"态
- **B4** xlsx **客户端生成**；服务端只有 `GET /tasks/{id}/export-data`
- **B5** `argument` 不作为字段下发，**但查证说明由 `argument` 拼装**。
- **B6** 重试双层：条目 3 次 + 用户 `floor(0.5 × 近3天条目数) + 10`
- **B7** 公开注册默认 `basic`，不可用 lite
- **B8** 不做"仅权威来源"过滤
- **B9** 额度走 `GET /zen/go/v1/usage`，三窗口百分比，按模型区分
- **B10** `search ≤ 3`、`fetch ≤ 12`、单次正文 8000 字符、累计 token ≤ 32768

**B5 最容易做错**：字段不下发 ≠ 论证不可见。规则在 02 §1.5。

## 测试

契约样本 `server/testdata/contracts/` 是**唯一来源**：测试脚本与 Apifox 导入文件都从它生成。禁止在测试里内联期望值，禁止手改 `generated/`。详见 12 文档。

Apifox 支持批量导入测试用例：Apifox 原生格式的导入内容含接口、数据模型、环境、测试用例、测试套件；OpenAPI / Postman 导入**只带接口，不带测试用例**。自动化回归仍靠测试脚本。

## 进度记录

`docs/feat.md` 记录**当前开发进度与已实现功能**，事实来源是代码与验证结果，不是计划：

- 每完成一项功能就追加一条，**带时间戳**（`YYYY-MM-DD HH:MM`）
- 追加不覆盖：历史条目保留，状态变化另起一条（如「补全」「回退」）
- 只写已验证为真的内容；未跑通的标「部分」，没写的标「未实现」，不留模糊措辞
- 实现与本文档、`docs/MVP-PLAN.md` 的进度描述冲突时，以 `feat.md` + 代码为准，并回改计划文档

## 协作偏好

- 中文回复
- 文档修订先列改动点，不整篇重写
- 不编造外部接口事实；未核实的写"未确认"并给核实方法
- 实现与文档冲突时先指出，不要默默按实现改文档

## 凭据

三个 key 独立，不得混用或写成别名：

| 变量 | 用途 |
|---|---|
| `OPENCODE_API_KEY` | 主模型 |
| `DEEPSEEK_API_KEY` | 备用模型 |
| `DS_WEBSEARCH_KEY` | `search` / `fetch` 工具 |

`server/.env` 已在工作区且被 `.gitignore` 排除，**不要提交**。

## 环境（每次会话都要注意）

- 开发机 Windows 11 + Git Bash；Go 1.27.3；`go.mod` 要求 1.26.0
- **`GOROOT` 环境变量指向 `C:\Users\12090\Go`，是错的**（那只是 GOPATH）。不在命令里显式指定会报 `package context is not in std`。所有 Go 命令写成：
  ```bash
  GOROOT="C:/Program Files/Go" go build ./...
  ```
  根治：`setx GOROOT "C:\Program Files\Go"` 后重开终端
- 容器已在跑：MySQL `127.0.0.1:13306`、Redis `127.0.0.1:16379`（`compose/docker-compose.yml`）
- 契约集成测试需要 `MSFV_CONTRACT_DSN`（库 `msfv_contract`）与 `MSFV_CONTRACT_REDIS_URL`（非 0 号库），未设置时自动跳过；运行方式见 `docs/feat.md` §4
- 测试全绿时的基线：`go test ./...` 全通过，`contracttest` 为 REST 27 通过 / 5 跳过、WS 6 通过

## 其他

- 开发计划 `docs/MVP-PLAN.md`；开发进度见 `docs/feat.md`；接手先看 `docs/handoff.md`
