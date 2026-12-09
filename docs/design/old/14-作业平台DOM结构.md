# 作业平台 DOM 结构（实测记录）

**来源**：作业平台上实际运行的那版拓展中 `page-process.js`、`sidepanel.js`、`copilit.js`
的页面读写代码。它已在真实作业平台上长期使用，本文件记录的就是它读写页面时实际依赖的结构。

**用途**：`extension/src/selectors.js` 与 `extension/demo/platform.html` 以本文件为准；
`docs/design/03 §2.2` 的选择器表与此一致。平台改版时先改这里，再改适配器。

---

## 1. 事实点卡片

平台用 Ant Design Pro 的卡片组件承载每条待核查记录，一个页面同时存在多张卡片。

| 位置 | 选择器 | 说明 |
|---|---|---|
| 卡片根 | `.ant-pro-card` | 页面上所有卡片；按标题文本区分用途 |
| 卡片标题元素 | `.ant-pro-card-title` | 标题容器 |
| 标题文本 | `.ant-pro-card-title span[style*="margin-left: 10px"]` | 实际的文本节点；取不到时回退到整个标题容器的 `textContent` |
| 卡片正文 | `.ant-pro-card-body .content .llm-mt-8.llm-mb-3` | 正文容器，**只取 `textContent`** |

**按标题取值**（标题文本经 `\s+ → 单个空格`、`trim` 归一后**全等**比较，不是包含匹配）：

| 业务含义 | 卡片标题 |
|---|---|
| 待查证陈述 | `待改写事实点` |
| 事实点主键 | `Fact_ID` |
| 完整检索式（仅记日志，不上行） | `完整Query` |

取值失败时不抛错：返回 `null`，并把页面上见到的所有候选标题写进日志，供运营反馈。

## 1.1 页面标题与 task_id

`task_id` 不在任何表单控件里，而是**页面头部标题文本中的一段**。实测结构：

```html
<span class="ant-page-header-heading-title css-qifyub"><div><span data-spm-anchor-id="…">快速模式自动化评测-事实校验主需_batch38_703_1113_万象</span><span><span aria-describedby=":rg:" data-spm-anchor-id="…">/53ff</span></span></div></span>
```

| 观察 | 结论 |
|---|---|
| 批次标识形如 `_batch38_` | 用正则 `_batch([0-9A-Za-z]+)_` 提取，取回 `batch38`（含 `batch` 前缀） |
| 前缀 `快速模式自动化评测-事实校验主需_` 与后缀 `703_1113_万象` **每个任务都会变** | 不得全等匹配整串，只能按正则取中间段 |
| `data-spm-anchor-id`、`css-qifyub` 是埋点属性与生成类名 | 不得作为选择器；改版即变（与 §1 的「不用 `css-qifyub`」同一条纪律） |
| 标题只应出现一个 batch 段 | 命中 2 个及以上不同值时视为结构不认识：返回 `null`，把候选写进日志，不猜 |

**取值顺序**（`extension/src/claim-adapter.js` 的 `readTaskId`）：

1. `.ant-page-header-heading-title` 内的 `_batch<token>_`（主路径）；
2. 兜底容器（`h1`–`h3`、`[class*="page-title"]`、`[class*="heading-title"]`，上限 200 个节点）；
3. 样例页的 `[data-msfv-task-id]`；
4. URL `/task/<id>`（不是平台保证的行为，仅兜底）。

取不到时返回 `null`，**不得填入任何默认值**：拓展端以 `task_id` 判定事件归属与回填目标，
一个写死的 id 会让两个窗口串台（03 §8）。

## 2. 表单控件

控件用固定 `id` 定位，不依赖类名：

| 业务含义 | 选择器 | 控件类型 |
|---|---|---|
| 采纳情况 | `#adoption_status` 下的 `input[type=radio]` | 单选组 |
| 改写后事实点 | `#rewritten_fact` | textarea |
| 查证说明 | `#verification_explanation` | textarea |
| 证据链接 | `#evidence_link` | textarea（**每行一条 URL**） |

**采纳情况的取值**：透传页面上 `input.value` 的原值，表现为中文：

```
采纳 / 改写 / 无法确定 / 无需查证 / 语义不明
```

写入时按 `input.value` 全等匹配后点击其所在 `<label>`（点击 label 比点 input 更稳，
React 的受控组件对 label 点击也会走 change）。

> 本仓库的 `extension/src/selectors.js` 曾把上表映射成 `adopt` / `rewrite` / `undetermined`
> 等英文枚举，与实测不符。**页面侧的取值就是中文原文**，业务侧存储枚举（`adopt` / `rewrite` /
> `no_need` / `undetermined` / `ambiguous`）另行映射。

**只能写入选中的采纳情况需要的字段**：仅当采纳情况为 `改写` 时才写 `#rewritten_fact`；
其余情况不写（避免把旧值留在框里）。

## 3. 提交按钮

```html
<button class="submit-btn primary-submit">提交并继续抢单</button>
<button class="submit-btn">提交并停止抢单</button>
```

- 按**文本全等**匹配 `button`，不按 id / class。
- 候选顺序：`button.submit-btn.primary-submit` → `button.submit-btn` → 任意 `button`。
- 点击后平台会清空表单、按钮进入 loading 或弹出提示；**「点击了」不等于「提交成功」**。

## 4. 提交是否生效的判据

点击后 3 秒内轮询（100ms 一次），**任一**成立即视为平台已接收：

| # | 判据 | 说明 |
|---|---|---|
| 1 | 按钮从 DOM 消失 | 平台换题时整块重绘 |
| 2 | 按钮由「不忙」变「忙」 | `disabled`、`className` 含 `loading`、或含 `.anticon-loading` / `.ant-spin` / `.ant-btn-loading-icon` |
| 3 | 按钮文案改变 | 从「提交并继续抢单」变成别的 |
| 4 | 出现新的反馈元素 | `.ant-message` / `.ant-notification` / `.ant-alert` / `.ant-modal-confirm` / `[class*="toast"]` / `[role="alert"]` |
| 5 | 原本有值的表单被清空 | `#verification_explanation` 与 `#evidence_link` 都变空 |

超时未见任一变化 → 视为点击未生效，**保留本轮证据链接显示**，便于人工核对后重试。

## 5. 写入是否生效的判据

写入页面后不直接提交，而是逐字段比对「期望值 == 页面当前值」：

- 期望值：采纳情况、查证说明、证据链接（**写入前按 URL 归一后去重**，同一地址只出现一行）。
- 比对前做归一：去首尾空白、去每行行尾空白、`\r\n → \n`。
- 不一致就重写，最多 3 次，总超时 3 秒。
- 字段允许为空（例如「无需查证」没有查证说明），此时只要求控件已挂载。

字段级不一致会逐个报出来（`adoption_status` / `verification_explanation` / `evidence_link`），
sidepanel 据此提示「回填失败：<字段名>」。

## 6. 页面生命周期

| 行为 | 事实 |
|---|---|
| 当前页 active tab | sidepanel 绑定一个目标 tab；「提交并继续」前会先把它切到前台，避免后台标签页被定时器节流 |
| 新题 | 平台在**同一个 tab 内**换内容，不新开 tab；主循环按「`待改写事实点` 文本变了」判断进入下一轮 |
| 主循环轮询 | 无题时 1.5s 查一次；有题但文本未变时 0.6s 一次；提交后 0.5s 再进下一轮 |
| 等待新题 | 提交并继续后最多等 30s（二开页为 25s） |
| 自动提交间隔 | 可选配置，默认关闭；开启后按正态分布 `N(B, (S/2.5)²)` 在 `[B−S, B+S]` 内取值，作为「拿到题 → 点击提交」的时长；重试轮不设间隔 |

**任务标识不在页面上**：那版拓展只读 `Fact_ID`、`待改写事实点`、`完整Query` 三张卡片，
**没有任何读取 `task_id` 的代码**，也没有从 URL 解析 task id 的逻辑。
`task_id` 由使用者在 sidepanel 配置区手工填写。

## 7. 证据链接的三级校验

做法来自 `copilit.js`，与本仓库 `docs/design/03 §4` 的判定一致：

| 层 | 做法 | 通过条件 |
|---|---|---|
| 可达性 | 经 background 的 `fetch` 代理抓 URL（绕开 sidepanel 的跨域限制），跟随重定向 | HTTP 2xx/3xx |
| 内容类型 | 看 `Content-Type` 与 `Content-Disposition` | 附件 / 二进制 → 直接判通过（无法文本比对） |
| 相关性 | 把 `raw_key_text` 在页面正文里做**子串匹配**，算命中比例 | 命中比例 ≥ 阈值（可配置，默认见配置区） |

补充规则（实测得出，非推测）：

- 跳转到 Microsoft 文档域（`docs.microsoft.com`、`sharepoint.com`、`onedrive.live.com`、
  `login.microsoftonline.com` 等）视为**可访问即通过**：这些页面要么要登录、要么脚本渲染，抓不到正文。
- 直接触发下载的链接（`Content-Disposition: attachment` 或明确的二进制类型）**判通过**，不比对文本。
  PDF 不在此列：PDF 有文本提取逻辑，按相关性判定。
- 抓不到页面文本（扫描件 PDF、纯脚本渲染页）→ **不作判定、不删除**，保持原状态。
  把「我们读不到」当成「页面不支撑」会误删有效证据。
- 没有 `raw_key_text` 的链接 → 不作判定，保持原状态。

**判定来源**（`keepSource`）三态，且 `copilit` 不得覆盖 `human`：

| 值 | 含义 | 面板按钮染色 |
|---|---|---|
| `unedit` | 模型初值，未改动 | 中性 |
| `human` | 人工点选，**最终裁定** | 相关绿 / 无关红 |
| `copilit` | 自动校验写入 | 相关蓝 / 无关橙 |

## 8. 权限与能力

`manifest.json` 的权限即平台侧实际需要的全部：

```json
"permissions": ["storage", "tabs", "tabGroups", "scripting", "sidePanel"],
"host_permissions": ["https://api.deepseek.com/*", "https://opencode.ai/*",
                     "http://127.0.0.1/*", "http://localhost/*", "<all_urls>"]
```

- `content_scripts` 注入 `broker-api.js`、`page-process.js` 等，`run_at: document_idle`，`all_frames: false`。
- 后台 `fetch` 代理抓证据页，因此证据页不需要额外权限。
- `tabGroups` 用于把同一事实点的证据链接收进一个标签组，**组内 tab 全部 `active: false`**，
  当前外发的组展开、其余折叠。

## 9. 与本仓库适配器的差异

| 项 | 实测 | 本仓库 `extension/src/*` |
|---|---|---|
| 卡片标题匹配 | 归一后**全等** | 用 `indexOf` 包含匹配（更宽松，见下） |
| 采纳情况取值 | 中文原文（`采纳` / `改写`…） | 映射表按英文枚举写 |
| 提交按钮 | 文本全等 + 三类候选 | 文本全等（同类） |
| 提交生效判据 | 5 条任一 | 只 `click()` 后返回（缺判据） |
| 写入后比对 | 逐字段比对 + 重写 | 无 |
| `task_id` | 手工填写 | **页面标题 `_batch<token>_` 自动提取**（§1.1；URL `/task/<id>` 与 `[data-msfv-task-id]` 仅兜底） |

**包含匹配是有意的**：标题里偶有多余字符时全等会失效，而包含匹配对本项目的三类标题
（`Fact_ID` / `待改写事实点` / `完整Query`）不会误命中。若平台新增同名近似的卡片，需改回全等。
