# 交接说明

> 接手先读本文件，再按「读什么」进入设计文档。进度事实以 `docs/feat.md` 为准。

## 1. 当前状态（2026-12-10）

- `server/` 已按 F01–F17 重建：配置 / 错误码 / 迁移 / 契约测试基建 / 账号与 Key / 积分 / 批次与任务 / 重试 / 反馈 / 导出 / 核验引擎与协程池 / WS / MCP / 管理端 API 均已有可运行实现，`go test ./... -count=1` 全绿（20 个包，含 `contracttest` 77 条 REST 契约、`enginetest`、`wstest` 真起临时 PG + Redis）。
- `knowledge/`（F18）已实现 `rag` 独占的入库校验、页面查询与向量检索，单元测试通过；embedding 端点仍待用真实 Key 核实。
- `compose/docker-compose.yml` 与两个 Dockerfile（F22）已就绪，`docker compose config` 通过，镜像尚未联调。
- `web/`（F19）已落地用户端：根级 `package.json` + Vite/vitest，`tools/` 从契约生成 TS 类型与演示夹具，`web/user/` 覆盖账户、Key、积分、批次、标注任务、设置与手册；演示模式内置可推进的内存世界，`?api=live&apiBase=...` 打真实后端。
- `web/admin/`（F20）已落地管理端：仪表盘、用户与治理、标注任务全量视图、批次、工具与成本、对账、注册治理、提示词、域名规则、预算与缓存、审计；`role=admin` 才放行。REST 契约 109 条，`npm test` 77 条通过，`npm run build:admin` 通过，并做了 Playwright 浏览器验收。
- `extension/`（F21）已落地 Chrome MV3：content 适配器（batch/fact 读取、回填与提交判定）、background（broker/代理/证据组/探测缓存）、sidepanel（工作台+配置+日志、WS 重连与归域、REST 兜底）、copilot 判定与 xlsx 双 sheet 导出；`npm --prefix extension test` 41 条通过，构建产物在 `extension/dist` 与 `extension/sidepanel/dist`。
- 部署侧（F23/F25/F26/F27/F28）：镜像已实际构建（server 34.9MB / knowledge 30MB），五服务栈全部 healthy，`scripts/smoke-stack.sh` 的 REST/WS/MCP 冒烟全 PASS；`create-admin` 引导初始管理员；备份/恢复演练与 WAL 归档实测通过；拓展 zip 与泄漏扫描可用；CI 工作流已入库。静态站点托管（F24）仍未做。
- 进度与逐项「代码 / 测试」记录见 `docs/feat.md`；功能索引与状态见 `docs/feature-list.md`。
- **尚未实现**：静态站点托管（F24，Vercel 配置已备但未实际部署）、拓展权限收窄（F32，待作业平台域名）、30 天注销清理任务、准确率回放评估（F34）；拓展未在真实 Chrome `--load-extension` 装载验证；用户端与管理端未跑真实后端 E2E、未消费 `/ws` / `/admin/v1/stream`；核验引擎的抓取失效判定 Agent 未实现，行情 / 天气上游未接且不注册（D32）；管理端指标缺 `latency`/`alerts`/`group_by`、提示词预览不调模型、灰度放量未实现。
- 目标态：客户层（拓展端 / 用户端 / 管理端，不建容器）→ 服务层 `MSFV-server`（gin 单进程）→ 基础层（大模型、搜索、`MSFV-knowledge`、PostgreSQL 17 + pgvector、Redis）。
- 拍板结果：`discuss/decision.md`（`discuss/` 被 `.gitignore` 排除）；设计决策摘要见 `docs/design/11-设计决策记录.md`。

## 2. 先读什么

| 任务 | 先读 |
|---|---|
| 数据模型 / 迁移 | `docs/design/00-业务术语与关键数据模型.md` |
| 接口 / 测试 | `docs/design/06-API接口/` → `docs/design/08-CI-CD与测试.md` §3 |
| 服务端分层 / 错误码 | `docs/design/02-服务端设计.md` → `docs/design/07-关键业务逻辑.md` |
| 计费 / 重试 | `docs/design/07-关键业务逻辑.md` §7–§8 |
| 三端 | `docs/design/03` / `04` / `05` |
| 上游接口 | `docs/external/` |
| 作业平台 DOM | `docs/design/03-拓展端设计.md` §4 |
| 决策背景 | `docs/design/11-设计决策记录.md` |

## 3. 下一步（按依赖顺序）

1. F24 静态站点托管（唯一未做的部署项）：用户端 / 管理端产物部署到 Vercel（D26），配置 SPA 回退、缓存头与 `VITE_API_BASE`；F25 只负责 API / WS 反代与白名单。
2. 真实环境验证：目标机跑 `caddy validate` / `nginx -t` 与白名单回归（F25）；GitHub 上首跑 CI（F28）；真实 Chrome `--load-extension` 装载拓展，验证 content ↔ background ↔ sidepanel 与真实后端的 WS 链路、证据组与隐藏 tab 探测。
3. 拓展遗留：选择器表在线下发、xlsx 筛选/列映射编辑 UI。
4. 两端遗留：补 `GET /me/preferences`；用真实后端跑 F19/F20 E2E；用户端与管理端接入实时事件。
5. 管理端口径补齐：`metrics` 的 `latency`/`alerts`/`group_by`、`/admin/v1/stream`、提示词预览调模型与灰度放量、工具/模型明细的任务关联字段、对账 `notes`、域名规则排序与游标、缓存 TTL 分桶。
6. 补齐已标「部分」的项：抓取失效判定 Agent、`get_stock_data` / `get_weather` 上游、WS `client_msg_id` 幂等、通道额度定时采集、knowledge 过期清理。
7. 每完成一项，在 `docs/feat.md` 追加带时间戳的条目，并写清 **代码** / **测试** 两行；同步 `docs/feature-list.md` 状态。
8. 按 D27–D38 补齐新增项：F29 生产默认 live、F30 限流、F31 管理员重置、F33 隐私与注销已完成（本地未提交）；F32 权限收窄待作业平台域名，F34 准确率回放评估未做。

## 4. 当前阻塞 / 未确认

| 事项 | 现状 | 处理 |
|---|---|---|
| Qwen3 Embedding 8B（OpenCode Go） | 用户确认 `/zen/go/v1` 下有该模型；但 `docs/external/opencode-go-api.md` §7 仍写「不提供 embedding 端点」，端点路径与向量维度未核实 | 接入前用 `GET /v1/models` + 一次真实 embedding 调用核实；确认后更新 `docs/external/` 与 `vector(1024)` |
| 支付通道 | 未接入，`POST /credits/recharge` 返回 `E_PAYMENT_UNAVAILABLE` | 内测不接支付（D27）；商业上架时再补 `docs/external/` |
| `get_stock_data` / `get_weather` 上游 | 未确认 | 未接上游前不注册（D32），代码保留在 `stubs.go` |
| 真实链路评估 | 未实现；人工标注样本在 `docs/examples/示例数据-115条.xlsx`（D35） | 不属于 CI 门禁，按批次手动跑 |
| 拓展真机装载 | 只做了构建产物预览与 jsdom 单测，未在真实 Chrome 装载 | 用 `chrome://extensions` 加载 `extension/`（先 `npm --prefix extension run build`）后按 03 §4 样例页回归 |
| 反向代理示例 | 当前环境 Docker Hub 不可达，无法拉取 Caddy/Nginx 镜像 `validate`；仅做静态检查 | 目标机执行 `caddy validate --config /etc/caddy/Caddyfile` 与 `nginx -t` |
| CI 首跑 | 工作流已入库但未在 GitHub 实际执行 | push 后看 Actions 四个 job；契约测试依赖 runner 自带 Docker 起临时 PG/Redis |
| ICP 备案 | 需要备案（D39）；`api.msfv.liushang.cyou` 解析到境内主机，备案完成前不对外提供 80/443 | 走备案流程，完成后接入 Caddy / Nginx |
| `GET /me/preferences` | 契约与实现都没有，只有 `PATCH`；用户端设置页无法回显提醒阈值/开关 | 按「先写契约 JSON → 再改文档 → 再写实现」补 |

## 5. 环境提醒

- 开发机 Windows 11 + Git Bash；Docker Desktop 常被关闭。
- 目标部署 2 核 2GB / 50GB / 4Mbps；Redis 必需，无对象存储。
- `server/.env` 被 `.gitignore` 排除，不得提交。
- 三个 key 独立：`OPENCODE_API_KEY`（主模型 + Embedding）、`DEEPSEEK_API_KEY`（备用模型）、`DS_WEBSEARCH_KEY`（search / fetch）。
