# 功能摘要清单（开发跟踪）

> 本文件是**开发跟踪清单**：按依赖顺序拆出功能单元，记录状态、代码位置与对应提交。
> 进度事实仍以 `docs/feat.md` 为准（追加式、带时间戳、必带「代码 / 测试」两行）；本文件只做索引，不替代它。
> 状态：`未开始` / `进行中` / `部分` / `已完成`。每完成一项提交一次，commit subject 与条目编号对应。

| 编号 | 功能摘要 | 依赖 | 状态 | 提交 |
|---|---|---|---|---|
| F01 | 工程骨架：`server/` 目录、`go.mod`、`cmd/server` 入口、配置加载、结构化日志、`/healthz` | — | 已完成 | `feat(server):搭建工程骨架与配置加载` |
| F02 | 错误码与响应包络：`msvcErrors` 折叠表、`dto` 包络、`recovery/trace/cors/credential` 中间件 | F01 | 已完成 | `feat(server):实现错误码折叠与响应包络` |
| F03 | 数据模型与迁移：`0001_init.sql`（00 §4 全表）、GORM 模型、`msfv-server migrate` | F01 | 已完成 | `feat(server):建立业务表迁移与 GORM 模型` |
| F04 | 契约测试基建：`testcase.Load/Bind`、`contracts/match`、`internal/teststack`、`contracttest` 首个用例 | F02 F03 | 已完成 | `test(server):建立契约样本加载与集成测试栈` |
| F05 | 账号：注册（邀请/公开/风控）、登录、refresh 家族轮换、登出、`/me`、偏好、邀请码升级 | F03 F04 | 已完成 | `feat(server):实现账号注册登录与双令牌轮换` |
| F06 | API Key：创建（完整 key 仅一次）、列表、禁用、删除、Key 鉴权 | F05 | 已完成 | `feat(server):实现 API Key 管理与鉴权缓存` |
| F07 | 积分：余额与低额度级别、流水、消费明细、充值占位、订单查询 | F05 | 已完成 | `feat(server):实现积分余额流水与消费明细`（内测不启用充值，D27） |
| F08 | 批次与入库：`POST /batches`、批量任务入库（全有或全无）、列表、详情、改名/档位、pause/resume/stop | F07 | 已完成 | `feat(server):实现批次管理与任务批量入库` |
| F09 | 标注任务查询与编辑：列表（用户态筛选/游标）、按 `(batch_id,fact_id)` 查询、详情、PATCH 人工编辑、DELETE 回退、历史版本 | F08 | 已完成 | `feat(server):实现标注任务查询编辑与版本回退` |
| F10 | 重试与重新核查：双层配额、`retry`、`recheck`、计费口径 | F09 | 已完成 | `feat(server):实现双层重试配额与重新核查` |
| F11 | 反馈与说明重排：`POST /feedback`、`domain/explain` 拼装、`unrelated` 剔除与 version+1 | F09 | 已完成 | `feat(server):实现证据反馈与说明重排` |
| F12 | 核验引擎：`LLM` 流式（TTFT/TTAFT/token/s）、`agentTool` 注册表与预算、`search/fetch/RAG`、解析与权威性 | F10 | 部分 | `feat(verify):实现模型流式通道、工具层与输出解析`（失效判定 Agent 未实现；2026-12-14 已按 D32 取消行情/天气注册） |
| F13 | 核验调度：Redis 队列 + 进程内协程池、状态机流转、扣费事务、事件发布 | F12 | 部分 | `feat(server):实现核验协程池与扣费事务`（事件发布待 F14） |
| F14 | WebSocket 网关：hello/鉴权、事件序号与重放、`task.submit`/`review`/`probe.report`/`batch.*` | F13 | 部分 | `feat(server):实现 WebSocket 网关与事件重放`（幂等表、选择器下发未实现） |
| F15 | MCP Server：`initialize`、`tools/list`、`verify_fact`/`create_batch`/`get_batch`/`get_task`/`retry_task` | F13 | 部分 | `feat(mcp):实现 MCP Server 工具端点`（同步轮询，无流式模式） |
| F16 | 导出与统计：`export-data` 有序分页与 `seq_ok`、`stats` | F09 | 已完成 | `feat(server):实现导出分页与当日统计` |
| F17 | 管理端 API：metrics、通道额度、工具与成本、model-calls、用户、批次任务全量视图、邀请码、提示词、域名规则、缓存、预算配置、审计 | F13 | 部分 | `feat(admin):实现管理端驾驶舱与运营治理接口`（实时指标 WS、group_by、预览调模型未实现） |
| F18 | `MSFV-knowledge`：容器、`rag` schema、embedding、检索、入库校验与内部 HTTP 接口 | F12 | 部分 | `feat(knowledge):实现 rag 入库校验与向量检索服务`（embedding 端点待核实、清理任务未实现） |
| F19 | 用户端前端：React 19 + Vite，`web/shared/api/client.ts`、演示/真实模式、账户/Key/积分/批次/任务页面 | F16 | 已完成 | `feat(web):实现用户端前端与契约生成器`（真实后端 E2E 未跑，偏好的读取接口待补） |
| F20 | 管理端前端：数据驾驶舱与运营治理页面 | F17 F19 | 已完成 | `feat(web):实现管理端前端与演示数据`（`/admin/v1/stream` 与部分字段与 06/06 有差异，见 feat.md） |
| F21 | 拓展端：Chrome MV3（background/content/sidepanel/copilot/xlsx），作业平台 DOM 适配与回填 | F14 | 已完成 | `feat(extension):实现 MV3 拓展端与侧边栏核心 loop`（未在真实 Chrome 装载验证，见 feat.md） |
| F22 | 部署骨架：`compose/docker-compose.yml`、两个 Dockerfile、migrate 一次性服务、内存上限与环境注入 | F13 F19 F20 | 已完成 | `chore(deploy):新增镜像与 compose 编排`（只含骨架与 `compose config` 校验；其余部署工作拆为 F23–F28） |
| F23 | 镜像构建与全栈联调：实际构建 server / knowledge 镜像，拉起 postgres / redis / migrate / server / knowledge，验证健康检查、迁移、REST / WS / MCP 冒烟与内存占用 | F22 | 已完成 | `feat(server):新增初始管理员命令与冒烟工具`、`chore(deploy):补齐镜像健康检查与全栈冒烟脚本`（全栈 healthy、smoke 全 PASS） |
| F24 | 静态站点托管：用户端 / 管理端构建产物部署到 Vercel（D26），配置 SPA 回退、缓存头、`VITE_API_BASE=https://api.msfv.liushang.cyou` 与自定义域名（D29） | F20 F23 | 部分 | 本地新增 `web/*/vercel.json` 与 `docs/deploy/vercel.md`，未在 Vercel 实际部署 |
| F25 | 反向代理与访问控制：宿主机 Caddy / Nginx TLS 终止、`api.msfv.liushang.cyou` 与 WebSocket upgrade、管理端 IP 白名单、日志与超时配置（D29） | F23 F24 | 部分 | `feat(deploy):新增反向代理示例与访问控制说明`（示例只做静态校验，未跑 `caddy validate` / `nginx -t`；页面由 Vercel 托管，代理只覆盖 API / WS） |
| F26 | 备份与恢复：PostgreSQL 每日全量 + WAL、30 天分层保留、恢复脚本与季度演练；Redis 不备份的口径说明；首发不做异地副本（D36） | F23 | 已完成 | `feat(deploy):新增备份恢复脚本与 WAL 归档`（备份 / 恢复演练 / WAL 归档实测通过） |
| F27 | 拓展打包与发布：`tools/pack-extension.js` 产出 zip、版本号与 manifest 校验、权限说明与商店材料、包内提示词泄漏扫描 | F21 | 已完成 | `feat(tools):新增拓展打包、图标与提示词泄漏扫描`（zip 252KB / 10 文件；真机装载仍属联调项） |
| F28 | CI 流水线与门禁：lint / 单测 / 契约 / `gen:check` / 三端构建 / 提示词泄漏扫描 / 镜像打 `git sha`，落到 PR 与合并门禁 | F19 F20 F21 | 部分 | `ci(*):新增 lint、测试、构建与镜像流水线`（YAML 已校验，尚未在 GitHub 实际运行） |
| F29 | 生产构建默认 live：`VITE_API_MODE=live`；demo 通过 `?api=demo` 或独立 Vercel 项目（D28） | F19 F20 F24 | 已完成 | 本地实现，未提交（`web/shared/api/client.ts`） |
| F30 | 登录 / 注册限流：Redis 滑窗、IP + 账号双键、`429 E_RATE_LIMIT` + `Retry-After`（D30） | F05 F23 | 已完成 | 本地实现，未提交（`middleware/ratelimit.go`、`cache/ratelimit.go`） |
| F31 | 管理员重置密码：内测期关闭邮件找回，管理端 / 运维提供重置入口（D31） | F05 F17 | 已完成 | 本地实现，未提交（`POST /admin/v1/users/{user_id}/password-reset`） |
| F32 | 拓展权限收窄：content script 限定作业平台域名，证据页探测走 `activeTab` / 可选宿主权限（D33） | F21 F27 | 未开始 | |
| F33 | 隐私与注销：Vercel `/privacy`、`/terms`；`DELETE /me` 撤销令牌、禁用 Key、30 天清理（D34） | F05 F19 F24 | 部分 | 本地实现，未提交（接口、页面与注销 UI 完成；30 天物理清理任务未实现） |
| F34 | 准确率评估与免责：`docs/examples` 样本回放、页面「AI 辅助判断」声明（D35 / D37） | F19 F20 | 部分 | 免责声明与协议页完成；样本回放评估未实现 |
