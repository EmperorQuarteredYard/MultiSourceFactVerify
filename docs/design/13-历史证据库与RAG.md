# 13 历史证据库与 RAG

**状态**：设计稿 v4（2026-11-06）。Q22–Q35 全部由 `discuss/discussResult.md` 拍板，正文按决议改写。
本文没有未定项；剩余动作项见 `discuss/discussion.md` §2（A1–A19）。

**一句话**：把每次核验过程中**已经付过费拿到手**的东西存下来，下次遇到同一 URL、同一检索式、
同一段页面内容时直接复用，而不是再买一次。

---

## 1. 定位与边界

### 1.1 要解决的问题

`08 §5` 把成本控制按「每元投入能省多少」排序，前两条都是缓存：

| # | 措施 | 状态 |
|---|---|---|
| 1 | 实现 `fetch` 缓存（同一 URL 在 TTL 内只抓一次） | **代码未实现**，Redis 里没有任何 `fetch:` / `search:` 键 |
| 2 | 实现 `search` 缓存（10 分钟） | 同上 |

实测口径（`docs/Examples/replay-report.md` §14）：工具调用占总成本一半上下，每条目平均 0.9 次 `fetch`，
跨条目重复率高。**现状是每次核验都从零开始**——`fetch` 拿到的正文用完即弃，除了 `chars_out`
一个计数（`tool_call_logs.chars_out`）什么都没留下。

所以本设计的第一目标不是「语义问答」，而是**把已经付费的内容变成可复用资产**。

### 1.2 不做什么

| 不做 | 理由 |
|---|---|
| 不做基于用户陈述的相似核验推荐（「这条你查过」） | 撞 `06 §5`：不返回检索过程、不返回其他用户数据。见 Q26 |
| 不做「仅权威来源」过滤的 RAG 版 | B8 |
| 不做向量之外的图 / 知识库推理 | 需求未出现 |
| 不做独立向量数据库 | 量级不需要；跨库一致性成本高于收益（Q22 建议 (a) 的前提） |
| 不改变条目单价与计费口径 | 09 §2：扣费按条目单价，RAG 只影响成本侧观测 |

### 1.3 与 08 的关系

`08 §3.2` 已经定义了 `fetch` 的缓存优先流程（Redis 元数据 + 对象存储正文 + 失效判定 Agent）。
本设计**不取代它**，而是补上它缺的两块：

1. **持久化**：`08` 的缓存是 TTL 过即失效的短生命周期缓存；本设计是长期保留、可检索的库。
2. **跨条目召回**：`08` 的键是精确 URL；本设计支持「没见过这个 URL，但见过同一事件的其他页面」。

`08 §3.2` 的 Redis 层仍然是**第一层**（毫秒级、精确键），本设计是**第二层**（毫秒到十毫秒级、
带归一化与相似度）。查询顺序见 §6。

---

## 2. 数据来源

四类，按是否已有落库路径分组。

| # | 数据 | 现有载体 | 上游是否已有 | 备注 |
|---|---|---|---|---|
| S1 | `search` 检索式与返回结果（标题 / URL / snippet / summary / `published_at` / `rank_score`） | `tool_call_logs.target` 只有检索式，**结果没存** | 有 | 进 `retrieval_vectors.result_snapshot`（§4.1） |
| S2 | `fetch` 正文 | **没有任何表**；正文只在进程内传给模型后被丢弃 | 有 | 进 `web_pages.content`；`08` 要求「对象存储保留完整正文」，但当前对象存储是可选段（compose `profiles: ["objectstore"]`），实际走本地目录 |
| S3 | 客户端提取到的正文 | **无上行通道** | Q21 已拍板：WS `probe.report` 批量上报 | P4 再做（§11） |
| S4 | 页面可达性与命中判定（`page_state` / `hit_result`） | `evidence_links` 有列，但服务端**只写死 `unchecked` / `n/a`**（`orchestrator.go:697-698`） | 同上 | P4 再做 |

**拍板结论（Q27）**：RAG 命中**不占** `search` / `fetch` 次数，但注入的正文**计入条目 token 预算**。
Q28 的提案把「向量化什么」按档位区分，已采纳；Q29 修正为 **`full` / `norm` 用子事实点，`lite` 用待查证事实点**（§4.6）。

### 2.1 关于「客户端提取到的正文」

Q21 已拍板「WS 批量上报」，自动置无关 / 自动提交**在拓展端可开关**。本设计只消费其结论
（`page_state` / `hit_result` / 保留的用户可见链接），**不上行完整正文**：

| 理由 | 说明 |
|---|---|
| 隐私面 | 客户端正文可能是登录墙后页面、内部系统页；一旦进共享库就再也收不回来 |
| 增量价值小 | 服务端 `fetch` 已能拿到公开正文；客户端正文唯一的增量是「登录墙后内容」，而那类内容本不该进共享库 |
| 传输成本 | 每条证据 ≤ 8000 字，单任务 5000 条即 40 MB |

**这条不影响 Q21 的决议**：`probe.report` 照常上报 `page_state` / `hit_result` / `client_excerpt`（≤ 2000 字，
仅用于展示与人工复核），只是**不写入 RAG 的 `web_pages.content`**。

---

## 3. 为什么需要 PostgreSQL

仅就上表 S1 + S2 而言，MySQL 加一张文本表也能做。需要 PG 的是三件事：

| 需求 | MySQL 8 | PostgreSQL |
|---|---|---|
| 向量近邻检索 | 无原生支持 | `pgvector`（`hnsw` / `ivfflat`） |
| 中文/英文词法检索 | `FULLTEXT` 默认分词不适用中文；需 `ngram` parser | `pg_trgm` 三元组 + `tsvector`，或 `zhparser` / `pg_jieba` |
| URL 归一化去重 | 应用层 | 应用层（相同） |

另外 PG 提供 `jsonb`、`GIN` 索引、`ON CONFLICT … DO UPDATE`（比 `ON DUPLICATE KEY UPDATE` 语义更完整，
可返回 `RETURNING`），对 `store` 层的 `LastInsertId()` 可以换成 `RETURNING id`，少 4 处脆弱调用。

> **已拍板（Q22 / Q23 / Q24）**：迁移到 PostgreSQL；`0001–0004` 重写为 PG 方言，MySQL 版移入
> `migrations/mysql-archive/` 只作参考；向量扩展用 `pgvector`。无生产数据，直接重建。
> ADR-040 取代 ADR-019（§12）。

---

## 4. 存储模型

### 4.0 设计取舍：为什么不像「两张表」那么简

Q28 的提案直觉是对的——pgvector 就是「一张带向量列的表」——但**向量化的原文和它指向的网页正文
生命周期不同，必须分表**：

| | 向量化原文 | 网页正文 |
|---|---|---|
| 内容 | **检索式** / **待查证事实点** / **子事实点** | 网页 Markdown |
| 变不变 | 核验一次产生一次，内容不再变 | 页面会改版、失效、404 |
| 何时失效 | 按条目/任务归属清理；事实点随任务归档 | 按 `expires_at`（08 §3.3 失效判定） |
| 检索目的 | 「这条陈述以前查过吗」 | 「这个页面以前抓过吗」/「这段内容出现在哪」 |
| 多对多 | 一个事实点可关联多个页面 | 一个页面可服务多个事实点 |

如果塞进一张表，`expires_at` 只能有一个含义，而这两个含义在业务上互斥：事实点的向量不应该因为
某个网页过期而失效，网页正文也不应该因为某个任务归档而消失。所以：

- `retrieval_vectors` —— **被向量化的原文** + 向量 + 来源类型；
- `web_pages` —— **规范化 URL + 正文 + 有效期**；
- `vector_page_links` —— 两者之间的多对多，带**保留状态**（Q28 的「仅当链接被保留时保存」）。

`web_pages` 与 `retrieval_vectors` **之间不建外键**（全库 0 外键的惯例，§4.4）。

### 4.1 三张新表

全部挂在 PG 上，主键 `BIGINT GENERATED ALWAYS AS IDENTITY`（PG 10+ 标准写法，优于 `BIGSERIAL`），
时间 `timestamptz`，向量 `vector(1024)`（Embedding-2 固定 1024 维，见 §4.3）。

```
retrieval_vectors                被向量化的原文（检索式 / 子事实点 / 待查证事实点）
  id                bigint pk
  kind              varchar(16)  search_query | fact_point | claim_text
                                 -- Q29：full / norm → fact_point；lite → claim_text
  text              text         原文（向量由它生成，也保留它以便回溯与重建）
  text_hash         char(64)     sha256(kind || '\x00' || normalized_text)，联合唯一键的一半
  embedding         vector(1024) NULL    -- 允许先落原文、后补向量（§4.5）
  model             varchar(32)  生成向量用的模型名（如 embedding-2）；换模型时据此重算
  source_item_id    bigint       产生它的条目（应用层引用 items.id；可空）
  source_user_id    bigint       仅用于清理与审计，**不参与检索过滤**（Q26 跨用户复用）
  rigor             varchar(24)  full | norm | lite
  result_snapshot   jsonb        **仅 kind = search_query**：该检索式的原始返回
                                 （title / url / snippet / summary / published_at / rank_score / site_name）
                                 -- 保存它是因为搜索结果本身有价值，且页面未必都能通过校验；
                                 -- 没有这一列，L2 命中一个检索式却拿不出结果列表
  expires_at        timestamptz  **仅 kind = search_query**：检索结果的短 TTL（10 分钟，08 §2.3）；
                                 事实点类为 NULL
  hit_count         int          被召回次数，用于热度排序
  last_hit_at       timestamptz
  created_at        timestamptz
  唯一键 (kind, text_hash)

web_pages                        规范化 URL 一份正文（**只存通过入库前校验的页面**，§7.4）
  id                bigint pk
  url_norm          text         规范化后、拓展最终打开的链接（§5.1），唯一
  url_hash          char(64)     sha256(url_norm)，与 evidence_links.url_hash 同算法
  domain            text
  title             text
  content           text         正文；来源优先级见 §4.2
  content_chars     int
  content_source    varchar(16)  fetch | client_probe  ← content 的出处（§4.2）
  fetch_status      varchar(24)  ok | error | error_custom | redirect_home | download | login_required
                                 -- 只有 ok 能入库；其余在写入前即被拦下，落库后不可变
  http_status       int
  content_type      varchar(64)
  verified_at       timestamptz  可达性验证通过的时间
  verify_source     varchar(16)  server_fetch | client_probe（§7）
  verify_ms         int          校验耗时（`server_fetch` 为 fetch 本身的耗时）
  fetched_at        timestamptz
  expires_at        timestamptz  由 08 §3.3 失效判定给出；NULL 表示不过期
  created_at        timestamptz
  updated_at        timestamptz

vector_page_links                向量 ↔ 页面，多对多（**只写保留且校验通过的链接**，Q31）
  id                bigint pk
  vector_id         bigint  → retrieval_vectors.id
  page_id           bigint  → web_pages.id
  rank_score        double precision  search 返回的 rank_score（search_query 来源时）
  created_at        timestamptz  写入时间 = 保留时间（表里没有独立的 retained 列，§4.1 下方）
  唯一键 (vector_id, page_id)
  索引 (page_id) / (vector_id)
```

**关于 `retained`（Q31 已拍板为写入条件）**：v2 稿把 `retained` 当作注入时的过滤标记，
**这个做法已被否决**——理由是 502 页面进了库就是污染，事后过滤不掉已经造成的错误召回。
现在：

1. 链接先进入**待校验队列**（Redis，§7.4.2），不落 `web_pages`；
2. 校验通过（真的能打开 + 有正文 + 相关）才写 `web_pages` + `vector_page_links`；
3. 校验失败的链接**只记一条审计**（`tool_call_logs.error_code`），不产生页面行。

因此链接表里**既没有 `retained` 也没有 `retained_at`**——凡是存在的，都是保留且校验过的；
保留时间就是 `created_at`。多一个 `retained_at` 列会让读者以为存在 `retained = false` 的行。

**代价（必须写清楚）**：v2 方案能省下「同一 URL 被反复抓、反复丢弃」的重复付费，现在这笔钱省不掉了。
但 Q31 的判断是对的：知识库里混进 502 页面会让整个召回的可信度崩塌，召回错一次的代价（模型基于废页
下结论、用户看到假证据）远高于多抓一次的工具费。省钱的前提是省下来的东西是对的。

**收敛**：服务端已成功 `fetch` 过的链接**不重复校验**（`verify_source = server_fetch`，§7），
因此「同一 URL 被反复抓」的浪费只发生在**从未抓到过正文**的链接上——那部分本来也进不了库。

### 4.2 正文来源优先级（Q28 第 2 条）

> 「网页原文 - 优先为 fetch 获取到的，其次为 search 得到的 content。这部分逻辑不要写死到数据层，
> 因为上层端口可能随时变动。」

采纳。实现方式是**表里存 `content_source` 标注，不存「哪个更好」的规则**：

```
写入时（应用层 resolveContent）：
  候选 = [fetch 拿到的正文（若有）] + [client_probe 读回的正文（若有）]
  按 source 优先级选一个 → 写入 web_pages.content + content_source
  规则由配置决定（fetch > client_probe），不写在 SQL 或迁移里

读取时：
  直接返回 web_pages.content；上层根据 content_source 自行判断是否需要重新 fetch
```

- 优先级常量放在 `internal/tools` 的 `contentSourcePriority`，运维可通过配置覆盖；
- **数据层不认识优先级**：数据库只回答「这一份正文是从哪来的」，不回答「该用哪一份」；
- 后续若新增端口（例如另一个抓取服务），只需在 `content_source` 加一个枚举值 + 在应用层加一条规则，
  迁移与表结构不变。

> **`search` 的 summary 不作为正文来源**（2026-11-06 收紧）：`summary` 是检索方加工的摘要，
> 页面可能早已失效。`search` 结果必须等 `client_probe` 读回真实正文才落库（§7）；
> 若校验没通过，这条结果只留在 `retrieval_vectors` 的搜索结果里，不进 `web_pages`。

**`expires_at` 与来源的关系**：两种来源都拿到了真实正文，TTL 一律按 08 §3.3 的失效判定计算。
`fetch` 与 `client_probe` 唯一的差别是出口不同，不改变内容本身的时效属性。

### 4.3 embedding 模型（Q25 = 智谱 Embedding-2）

| 项 | 值 | 来源 |
|---|---|---|
| 端点 | `POST https://open.bigmodel.cn/api/paas/v4/embeddings` | 智谱开放文档 |
| 认证 | `Authorization: Bearer <key>` | 同上 |
| 模型名 | `embedding-2` | 同上 |
| 维度 | **固定 1024**（embedding-2 不可调） | 同上 |
| 单条输入上限 | 512 tokens；**单次数组总长 ≤ 8K tokens** | 同上 |
| 响应 | `{data: [{embedding, index, object}], usage: {prompt_tokens, total_tokens}}` | 同上 |

**未核实**：embedding-2 的价格（按 token 计的具体费率）与限流档位。核实方式：登录智谱控制台查看
`Embedding-2` 的计费页与「速率限制」页（文档给出并发档位 50/100/300/500，但对应哪个账号等级未写明）。

**配置项**（新增，进 `.env.example`）：

| 变量 | 说明 |
|---|---|
| `ZHIPU_API_KEY` | 智谱 key，**独立于现有三个 key**（CLAUDE.md 凭据表要加一行） |
| `EMBEDDING_BASE_URL` | 默认 `https://open.bigmodel.cn/api/paas/v4` |
| `EMBEDDING_MODEL` | 默认 `embedding-2` |
| `EMBEDDING_DIM` | 默认 `1024`；用于校验返回值长度，防止换模型时静默写错维度 |

**批次策略**：单条上限 512 tokens 决定了切片不能太大（512 tokens ≈ 中文 300–500 字），
与 §5.3 的 400–800 字冲突——**切片上限改为 480 字**，低于 512 tokens 的安全线。
单次请求建议 16 条一组（远低于 8K tokens 总限），便于失败时只重试单批。

### 4.4 不建外键

现有 24 张表 0 个外键（`migrations/` 全库 grep 确认）。保留这一惯例：避免迁移时引入新的约束语义
（删除顺序、级联行为），也避免写入路径多一层失败模式。删除靠应用层与定期清理任务（§7.3）。

### 4.5 向量回填

`embedding` 允许 NULL，写入分两步：

1. **同步**写 `retrieval_vectors` / `web_pages`（纯文本，快）；
2. **异步**批量算向量并 `UPDATE … SET embedding = ?`。

这样即使智谱接口不可用，条目处理也不受影响；`embedding IS NULL` 的行在检索时被跳过
（用 `WHERE embedding IS NOT NULL`），并在清理任务里重试。

### 4.6 档位映射与链接形态（Q29–Q32 已拍板）

Q29–Q32 已全部由 `discuss/discussResult.md` 答复，本节记录最终口径，**不再有未定项**。

**Q29. 向量化原文的档位映射**（原提案有误，已修正）

| 档位 | 向量化原文 | `retrieval_vectors.kind` |
|---|---|---|
| `full` | **子事实点**（`illusion.content[].fact_point`） | `fact_point` |
| `norm` | **子事实点** | `fact_point` |
| `lite` | 待查证事实点（`claim_text`） | `claim_text` |

我原先把 `norm` 归到「待查证事实点」，**这是误读**。你的修正意思是：**只要档位输出子事实点，
就用子事实点生成向量**——`full` 与 `norm` 的结构相同（07 §3 第 26–27 行），所以两者都用 `fact_point`；
`lite` 是扁平结构（`head / content[link, argument] / tail`），没有子事实点，才退到 `claim_text`。

这条与 `raw_key_text` 无关——`norm` 不输出 `raw_key_text` 只是影响三级校验，不影响子事实点本身是否存在。

**Q30. 外链形态**：独立链接表 `vector_page_links`，见 §4.1。

**Q31. 「仅当链接被保留时保存」是写入条件**：见 §4.1 与 §7.4。写入前必须通过入库前校验。

**Q32. 页面切片向量后续再做**：`kind = 'page_chunk'` 的扩展位保留在 `retrieval_vectors` 的类型枚举里，
P1–P3 只做事实点级召回。你提出「不了解 RAG 不敢让别人做」，因此切片这部分**只写设计、不排期**，
等 P3 跑出 `rag_l3_hit` 数据后再评估。

### 4.7 索引

| 索引 | 表 | 用途 | 何时建 |
|---|---|---|---|
| `unique (kind, text_hash)` | `retrieval_vectors` | 精确去重 | 建表时 |
| `unique (url_norm)` | `web_pages` | 精确去重（L2） | 建表时 |
| `hnsw (embedding vector_cosine_ops)` | `retrieval_vectors` | 向量召回 | **回填完成后**建；`CREATE INDEX CONCURRENTLY` |
| `(page_id)` / `(vector_id)` | `vector_page_links` | join | 建表时 |
| `(expires_at)` / `(domain)` | `web_pages` | 清理与运营 | 建表时 |

HNSW 参数：`m = 16`、`ef_construction = 64`（pgvector 默认值，中小规模够用）。
若召回率不足再调；**未实测**，核实方式见 §10 的 `rag_l3_hit` 判据。

---

## 5. 归一化与去重

去重质量决定命中率，命中率决定回本速度。三处归一化都必须**先归一化再哈希**，哈希进唯一键。

### 5.1 URL

在现有 `store.NormalizeURL`（小写 scheme/host、去 fragment）基础上补：

| 步骤 | 处理 |
|---|---|
| 1 | scheme / host 小写，去 fragment（现有） |
| 2 | 去除默认端口（`:80` / `:443`） |
| 3 | 去除追踪参数：`utm_*`、`spm`、`from`、`share_token`、`fbclid`、`gclid` |
| 4 | 查询参数按键名排序（`?b=2&a=1` → `?a=1&b=2`） |
| 5 | 路径末尾 `/` 归一（`/about/` → `/about`），仅当路径长度 > 1 |
| 6 | 移除 `www.` 前缀**仅在查询时**做等价匹配，不写进 `url_norm`（避免与 `domain` 列不一致） |

第 3 步是保守的：只删已知追踪参数，不删未知参数（可能承载页面内容，如 `?id=123`）。

### 5.2 检索式

`search` 的 `query` 可能直接包含用户陈述原文（`08 §5` 第 2 条要求缓存检索式）。
共享前提是**不暴露谁搜的**，因此：

| 步骤 | 处理 |
|---|---|
| 1 | 去首尾空白，连续空白折叠为单个空格 |
| 2 | 全角转半角，统一大小写 |
| 3 | 去除「XX 公司 / 该公司 / 他 / 她 / 它」这类指代**不做**——会损害检索质量，且无法可靠识别 |
| 4 | `query_norm` 入库用于**去重与检索**，但**不随任何用户接口下发**（`06 §5`） |

> 检索式含个人信息时的处理：用户自己的检索式对用户自己可见（就是他自己提交的陈述派生的），
> 但对他人不可见。跨用户命中时只返回**结果集**，不返回命中的 `query_norm`。见 Q26。

### 5.3 切片（仅第二阶段需要）

第一阶段（事实点级召回）**不切片**：向量化原文就是检索式 / 事实点整句，长度天然在 512 tokens 内。

第二阶段若要「哪段网页内容与当前问题相关」，再按 Markdown 段落切：

- 单切片 **≤ 480 字**（Embedding-2 单条上限 512 tokens，中文 1 字≈1 token，留 6% 余量）；
- 相邻切片重叠 80 字，避免答案跨边界被切断；
- 代码块、表格不切；
- 切片结果写成 `retrieval_vectors.kind = 'page_chunk'`（§4.6 / Q32），表结构不变。

---

## 6. 读取路径

工具层的调用顺序（`08 §3.2` 的三层 + 本设计的召回层）：

```
fetch(url)
  → 校验（http/https、含 host、不含用户名密码、非内网）         ← 08 §3.1
    → NormalizeURL（§5.1）
      → L1  Redis  fetch:{url_norm}，未过期 → 返回               ← 08 §3.2，毫秒级
        → L2  PG    web_pages where url_norm = ? and expires_at > now() → 返回并回填 L1
          → L3  RAG 按当前事实点向量召回 vector_page_links → **作为参考材料注入，不冒充本次抓取的正文**
            → L4  调上游 fetch → 落库（web_pages + links）→ 回填 L1 → 返回
```

**L3 的查询形态**（与 Q28 的表设计对应）：

```sql
-- 1) 当前事实点的向量（已在 retrieval_vectors 里，按 kind + text_hash 精确命中）
WITH q AS (SELECT embedding FROM retrieval_vectors WHERE kind = ? AND text_hash = ?)
-- 2) 召回相似事实点 → 取它们保留过的页面（表中无 retained 列：存在即保留且已校验，§4.1）
SELECT v.kind, v.text, p.url_norm, p.title, p.content, p.expires_at, l.rank_score
  FROM retrieval_vectors v
  JOIN vector_page_links l ON l.vector_id = v.id
  JOIN web_pages p ON p.id = l.page_id AND (p.expires_at IS NULL OR p.expires_at > now())
 WHERE q.embedding IS NOT NULL
   AND v.embedding IS NOT NULL
   AND v.id <> (SELECT id FROM retrieval_vectors WHERE kind = ? AND text_hash = ?)
 ORDER BY v.embedding <=> q.embedding
 LIMIT 5;
```

- `order by <=>` 是 pgvector 的余弦距离算子，HNSW 索引只在 `ORDER BY … LIMIT` 形态下生效；
- **不按 `source_user_id` 过滤**（Q26：跨用户复用，且不声明来源用户）；
- 命中后 `hit_count += 1`、`last_hit_at = now()`（异步更新，不阻塞主路径）。

**L3 与 L1/L2 的关键区别**：L1/L2 是**同一 URL 的同一内容**，可以直接当作 `fetch` 的结果返回；
L3 是**别的页面**，只能作为「参考材料」注入上下文，并在提示里标明来源 URL，让模型自行判断。

**为什么 L3 不能冒充 L2**：`fetch` 的语义是「抓这个 URL」，返回值要能支撑 `raw_key_text` 子串匹配
（03 §4.3）。用别的页面冒充会让三级校验的「命中」变成假信号，这是**产品正确性问题**，不是性能问题。

### 6.1 检索式的读取路径

```
search(query, limit)
  → 归一化（§5.2）→ 算 embedding（或直接查已存在的向量）
    → L1  Redis search:{query_hash}，10 分钟内 → 返回        ← 08 §2.3
      → L2  retrieval_vectors where kind='search_query' and text_hash = ? and expires_at > now()
             → 返回 result_snapshot（不返回别人的检索式文本，Q26）
        → 上游 search → 落库（retrieval_vectors + links）→ 返回
```

检索式在 L3 阶段可以被**相似检索式**召回（`kind = 'search_query'` 参与向量检索），但**命中后不复用别人的检索式文本**，
只复用其结果集（Q26）。这是本设计与「纯精确缓存」的唯一区别。

**结果集存在 `retrieval_vectors.result_snapshot`（jsonb）**，而不是等校验通过后由 `web_pages` 反推：
搜索结果（title / url / snippet / rank_score）本身的用途是「下次同样的检索式不必再付费检索」，
这个收益与页面能否打开无关。`web_pages` 与 `vector_page_links` 是**另一条线**——它们只在页面通过校验后才有。

**注意**：`search` 的返回**不直接产生 `web_pages`**——结果里的每条 URL 先入校验队列（§7），
校验通过才有页面行。因此一次 `search` 的落库是两步的，中间可能隔几分钟。

---

## 7. 写入路径

**总原则（Q31）**：写 `web_pages` 前必须有**一次成功的可达性验证**。验证有两条来源，记在 `verify_source`：

| `verify_source` | 何时 | 是否走校验队列 |
|---|---|---|
| `server_fetch` | 服务端 `fetch` 拿到 2xx + 正文 | **不走**——它已经证明了「这一次能打开、有正文」 |
| `client_probe` | 拓展在隐藏 tab 打开并读回正文（§7.4.4） | 走 |

`search` 的结果**不能**用它的 `summary` 直接当验证——`summary` 是检索方给的摘要，页面可能早已 502。
所以 `search` 的每条结果一律进校验队列，等 `client_probe` 回来才落库。

> **为什么服务端 `fetch` 成功可以直通**：`fetch` 的失败面（502 / 超时 / 空正文）在写入前已经排除了；
> Q31 担心的是「**没抓过的链接**被 `search` 摘要假证明为可用」。已经抓过且拿到正文的，不需要再验一次。
> 代价是服务端出口看到的是「正常」，而用户环境可能被反爬挡住——这种差异无法用服务端自证，
> 只能靠 L2 命中后的 `expires_at` 兜底（`fetch` 结果的 TTL 由 08 §3.3 给出，不会永久有效）。

| 时机 | 写什么 | 位置 |
|---|---|---|
| `fetch` 返回 2xx + 正文 | upsert `web_pages`（按 `url_norm`），`content_source = fetch`、`verify_source = server_fetch` | `tools` 层或 `orchestrator` 的 fetch 分支（`orchestrator.go:277-297`） |
| `fetch` 失败 / 非 2xx / 空正文 | **不写 `web_pages`**；记 `tool_call_logs.error_code` | 同上 |
| `search` 返回 | upsert `retrieval_vectors`（kind=`search_query`，`result_snapshot` 存完整结果、`expires_at = +10min`）；每条结果**进待校验队列** | `orchestrator` 的 search 分支 |
| 校验通过（`client_probe`） | 写 `web_pages`（`content_source = client_probe`，正文取校验时读回的页面正文）+ `vector_page_links`（带 `rank_score`） | 校验 worker（§7.4） |
| 条目产出结果 | upsert `retrieval_vectors`（kind 按 §4.6 / Q29；`full` / `norm` → `fact_point`，`lite` → `claim_text`），关联该条目**保留且已通过校验**的链接 | `orchestrator` 的结果落库处 |
| 用户把链接标为无关 | 删 `vector_page_links` 该行；`web_pages` 保留（其他条目可能引用了它） | `UpdateFeedback` |
| 磁盘/库异常 | **吞掉错误**，不影响条目处理 | 与 `LogToolCall` 同策略 |

**写入必须是异步的**：校验是网络往返（可能要十几秒），embedding 是网络往返 + 计费，放进条目处理
关键路径会拉长条目耗时（当前均值 17.7 s）。建议单 worker 内的内存队列 + 批量写入，背压时丢弃——
缓存可重建，条目的正确性不可丢。

### 7.1 与 `tool_call_logs` 的关系

`tool_call_logs` 是**调用级审计**（回答「调了什么、值不值」），`web_pages` 是**内容资产**（回答「有什么」）。
两者不合并：一条 `tool_call_logs` 可能对应 0 次落库（失败 / 校验未通过）、1 次落库、或 0 次网络但 1 次 L2/L3 命中。

在 `tool_call_logs` 上加一列 `page_id`（可空）与 `rag_level`（`l1|l2|l3|miss`），即把审计与内容、命中层级对上。

### 7.2 过期与清理

| 对象 | 过期 | 清理 |
|---|---|---|
| `web_pages` | `expires_at`（按 08 §3.3 计算，与 `content_source` 无关，§4.2） | 过期不删，只不参与召回；每日任务清理 `expires_at < now() - 90d` 且**无任何链接引用**的行 |
| `retrieval_vectors` | 只有 `kind = 'search_query'` 按 `expires_at` 过期（10 分钟）；事实点类不按时间过期 | 过期的 `search_query` 行每日清理；事实点随 `source_item_id` 的条目归档一并清理（Q19） |
| `vector_page_links` | 不单独过期 | 随两端任一删除而删 |

### 7.3 与 Q19「archived 副本库」的关系

Q19 已拍板：「`archived` 是服务端语义，用于后续服务的优化；单独建一个 archived 数据库存储副本，后续做进 RAG」。
2026-11-06 追加：「（archived 的处理）与当前加入 RAG 的逻辑一致」。

本设计的落地方式（与 Q19 一致）：

| 问题 | 本设计的做法 |
|---|---|
| 归档的条目要不要留副本 | **不复制条目行**。条目仍在 `items`，状态 `archived` |
| 归档条目的证据要不要留 | **要**。其保留的链接已在 `rag.web_pages` 与 `rag.vector_page_links`，`archived` 不影响这两张表 |
| 是否新建独立数据库 | **否**。用 `rag` schema 隔离（见下） |
| 用户能看到归档条目吗 | 能看（`GET /tasks/{id}/items?state=archived`，Q9 的四态之一），只读 |
| RAG 能召回归档条目的证据吗 | **能**。`archived` 只影响条目在用户侧的状态，不影响页面资产 |

**为什么用 `rag` schema 而不是第二个 database**：同实例、同事务、同备份；跨 schema 查询不需要 `dblink`，
只需 `search_path` 或显式 `rag.` 前缀。若坚持 `CREATE DATABASE msfv_rag`，代价是跨库查询要 `dblink`
或应用层两次往返、备份要分两次、embedding 回填任务要连第二个 DSN——**不建议**，但没有硬性阻碍。

### 7.4 入库前校验（Q31 的核心设计）

> 「如果链接 502，那么放进来就纯属污染知识库。在放入知识库前可以使用另一个（尽量是另一个）用户的
> 浏览器，后台验证是否真的可打开、相关，并返回正文。」

#### 7.4.1 为什么用「别的用户的浏览器」

工具层的 `fetch` 与服务端是同一个出口 IP、同一个 `DS_WEBSEARCH_KEY`。若某个站点对该 key / IP
返回 502，再抓一次大概率还是 502——**同一个出口验不出真实可达性**。

用户的浏览器是不同的 IP、不同的 UA、正常的登录态与 Cookie，是**唯一能验出「这个页面在真实环境里能不能开」**的通道。
这也解释了为什么校验要「尽量是另一个用户」的：同一个用户刚抓失败过，他的浏览器可能命中同一套风控。

#### 7.4.2 队列与调度

```
写入侧（任一 worker）
  → RPUSH  rag:verify:queue  {url_norm, url, source, rank_score, vector_id}
  → 去重：SETNX rag:verify:seen:{url_hash} EX 3600（一小时内的同一 URL 只验一次）

校验侧（拓展，复用已有的 WS 连接）
  ← 服务端推 verify.assign（携带 ≤ 3 个 URL + 任务 id）
  → 拓展后台开 tab / 用 chrome.scripting 在隐藏 tab 打开
  → 读 document.title / body.innerText（截断 8000 字）/ status
  → 上报 verify.result（client_msg_id 幂等，§7.4.3）
```

**调度规则**：

| 规则 | 说明 |
|---|---|
| 服务端开关 `RAG_VERIFY_ENABLED` 为关 | **全站不派发**（§7.4.4 / Q33）；队列不出队 |
| 只派给**在线的、非产生该链接的**用户 | `source_user_id != 该连接用户`；找不到就等（30 秒后重试），不降级给自己 |
| 单连接并发 ≤ 1 个校验任务 | 不能影响用户自己的作业；拓展端 `verifyEnabled` 为关时**不派** |
| 单 URL 最长 30 秒 | 超时算 `error`，不阻塞队列 |
| 派发前检查用户在作业中 | 用户正在 `claim.submit` 流程中时不派，避免抢 tab |

**与 Q21 的关系**：`verify.result` 与 `probe.report` 是两条不同的消息——
`probe.report` 是用户**正在看**的页面的三级校验结果，`verify.result` 是校验 worker 打开的**待入库链接**。
两者共用 `client_msg_id` 幂等表，但不合并。

#### 7.4.3 校验判定

| 结果 | 动作 |
|---|---|
| 2xx / 3xx + 正文长度 ≥ 200 字 + 与 `raw_key_text` 或检索词有交集 | **通过**，写 `web_pages` + `vector_page_links` |
| 2xx 但正文与检索词完全无交集 | **不通过**（可能被重定向到首页 / 反爬页），丢弃 |
| 4xx / 5xx / 超时 / 下载 / 登录墙 | **不通过**，丢弃 |
| 无可用校验用户（离线超过 24 小时） | **不通过**，丢弃；但 URL 留在 `rag:verify:seen` 30 天后可重试 |

**「相关」怎么判**：不调用模型——用 03 §4.3 同一套 `raw_key_text` 子串匹配（客户端已实现，`evidence-probe.js`）。
这是确定性的、零成本的，也避免校验环节引入模型调用成本。

#### 7.4.4 三条运营口径（Q33–Q35 已拍板）

**Q33. 激励：不给。两层开关，都默认开**

| 开关 | 位置 | 默认 | 关闭后的行为 |
|---|---|---|---|
| 拓展端 `verifyEnabled` | `chrome.storage`，sidepanel 配置区 | **开** | 该连接不再接收 `verify.assign` |
| 服务端 `RAG_VERIFY_ENABLED` | 环境变量 + `system_config` 运行期覆盖 | **开** | 全站停止派发；队列继续累积但不再出队（`rag:verify:queue` 保留 24h 后丢弃） |

两个开关是**与**关系：任一关闭即不派发。服务端开关用于故障时快速止血（例如发现校验导致拓展异常），
不需要用户逐个改设置。配置项进 `.env.example`，按 10 §3 的既有格式。

**Q34. 校验方式：拓展在隐藏 tab 打开 + `chrome.scripting` 读正文**

```
chrome.tabs.create({url, active: false})     // 隐藏 tab（非 active，不抢焦点）
  → 等 webNavigation.onCompleted（≤ 30s）
  → chrome.scripting.executeScript({target: {tabId}, func: readBody})
  → 读 { status, finalUrl, title, text: body.innerText.slice(0, 8000) }
  → chrome.tabs.remove(tabId)
```

- 用 `active: false` 创建，不抢用户焦点；如所在窗口不可见，Chrome 会把它排在后方。
- 读正文走 `chrome.scripting.executeScript`，**不走 content script 的常驻注入**——一次性执行完即销毁，
  不给用户留常驻脚本。
- 关闭 tab 用 `finally`，异常路径也要关，避免残留。

> **未实测**：真实站点的反爬行为（`navigator.webdriver`、无头特征、频率限制）。
> 核实方式：取 5 个常见错误页（502 / 404 / 登录墙 / 首页重定向 / 空白页）与 5 个正常页面各跑一遍，
> 看 §7.4.3 的判别表是否与人工判断一致。**在实测前，7.4.3 的判定阈值（正文 ≥ 200 字）视为假设。**

**Q35. 不做任何用户提示**

校验失败对用户完全不可见：不写 `evidence_links`、不改变条目状态、不产生 WS 事件、不在界面加标记。
失败只进服务端指标（`rag_verify_fail`）与审计。

理由：任何提示都会暴露「系统在后台校验链接」这一内部过程（`06 §5`）；而且用户点开链接自己就知道能不能打开，
提示不增加信息量。

---

## 8. 与预算、计费的关系

| 项 | 处理 | 依据 |
|---|---|---|
| L1/L2 命中是否算一次 `fetch` | **不算**（没调上游），但 `tool_call_logs` 仍写一行，`from_cache = true` | 08 §4.1「命中也要记」 |
| L3 命中是否算一次 `fetch` | **不算**（Q27 已拍板）；但注入正文计入 token | Q27 |
| 注入正文是否计入 token 预算 | **计入**，走 `budget.Meter.Truncate` 的同一套记账 | B10 / Q27 |
| 条目单价是否变化 | **不变** | 09 §2 |
| embedding 调用成本 | 并入 `model_cost_micros`，`model_call_logs.provider = 'zhipu'`，`model = 'embedding-2'` | 09 §8.1（两条曲线不合并） |

> `09 §8.1` 明确「工具曲线与模型曲线分开记，不得合并成一个数」。embedding 按 token 计费，属模型侧；
> 用 `provider` 列区分后，「核验花的钱」与「建库花的钱」仍可分别回答——管理端按 `provider != 'zhipu'` 聚合即可。

---

## 9. 隐私与信息暴露

`06 §5` 的约束全部继续适用。RAG 引入的新面只有一条：**跨用户命中**。

| 场景 | 允许 | 说明 |
|---|---|---|
| 命中其他用户抓过的公开网页 | ✅ | 摘要 + URL 注入模型的工具返回值；不注入 `user_id` / `task_id` / 陈述 |
| 命中其他用户的检索式 | ❌ 不返回检索式本身 | 只返回其结果集；`query_norm` 不下发 |
| 命中其他用户上传的 xlsx 内容 | ❌ | 上传内容不进 RAG（本设计不覆盖 S5） |
| 登录墙后的客户端正文 | ❌ | 见 §2.1，不上行 |
| 命中记录写日志 | 只写 `page_id` / `query_hash`，不写来源用户 | 便于复盘命中率，不泄露归属 |
| **校验任务的派发** | 只下发 URL 与校验任务 id，**不下发**该 URL 属于谁的条目、检索式或陈述 | §7.4.2；校验者看到的就是一个普通网页地址 |

**跨用户去重的边界**：S2 的正文是公开网页，任何人自己 `fetch` 也能拿到，复用不构成泄露；
S1 的检索式可能含陈述原文，因此只复用结果、不复用检索式文本。

**校验环节的额外边界**（§7.4）：被派发校验的用户，浏览器里会短暂打开一个不属于他的 URL。
这不泄露任何业务数据（URL 是公开网页），但会暴露「这个站点正在被核验」。因此：

- 只派发 `http/https` 公开页面，`verify.assign` 不下发任何用户相关字段；
- 拓展端在派发前检查「用户是否在作业中」，避免打断；
- 用户可在拓展设置里关闭「后台校验」，关闭后不再派发。

`06 §5` 的「不返回检索过程」指：用户的接口响应里不出现「这条证据来自我们的检索式缓存」。
L3 注入时，模型看到的工具返回里带来源 URL 是**必须的**（否则无法核对），但这条 URL 是原页面 URL，
不是检索式。

---

## 10. 指标

| 指标 | 定义 | 用途 |
|---|---|---|
| `rag_l1_hit` / `rag_l2_hit` | Redis / PG 精确命中率 | 判断现有缓存是否生效（对应 08 §4 的 `fetch_cache_hit`） |
| `rag_l3_hit` | 相似召回率 | 判断是否值得继续投向量 |
| `rag_injected_chars` | 注入模型的字符数 | 与 `tool_call_logs.chars_out` 对齐，算 token 增量 |
| `rag_page_total` / `rag_page_expired` | 库容量与过期比例 | 清理策略 |
| `rag_vector_total` / `rag_vector_null` | 向量总数与待回填数 | 回填进度 |
| `rag_write_dropped` | 背压丢弃数 | 队列深度是否够 |
| `rag_embedding_cost_micros` | 建库成本（`provider = 'zhipu'`） | 与核验成本分开看 |
| `rag_verify_pass` / `rag_verify_fail` | 入库前校验通过 / 失败数（按原因：`http_5xx` / `empty` / `irrelevant` / `timeout` / `no_verifier`） | 校验成本与知识库纯度 |
| `rag_verify_latency_ms` | 从入队到校验完成的耗时（P50 / P95） | 队列积压 |
| `rag_verify_no_verifier` | 因无可用校验用户而丢弃的链接数 | 校验覆盖率；持续偏高说明在线拓展太少 |

**判据**：
- 上线两周后若 `rag_l3_hit < 5%`，说明相似召回没有价值，把 `kind` 限定回精确匹配即可（表结构不变，只关掉 L3 的 join）；
- 若 `rag_verify_fail / (pass+fail) > 50%`，说明 `search` 结果里的死链比例过高，RAG 的收益会被校验成本吃掉，应先修检索策略而不是加向量；
- 若 `rag_verify_no_verifier` 持续 > 20%，说明在线拓展不足以支撑校验，应重新评估 Q33（已定为「不给激励」）或降级为「仅服务端可达性初筛」。

---

## 11. 分阶段落地

| 阶段 | 内容 | 依赖 | 工作量估计 |
|---|---|---|---|
| P0 | **PG 迁移**：方言重写 `0001–0004`、换驱动 `pgx` 或 `lib/pq`、`LastInsertId → RETURNING`、`SUM(bool) → count(*) filter (where …)`、`DATE_FORMAT → to_char`、`TRUNCATE … RESTART IDENTITY`、`updated_at` 触发器、大小写归一化补齐、compose 换镜像；**同时改 `attempt` 语义（02 §2.3 / A11）**——它改的是既有表的读写路径，和方言迁移是同一批文件 | Q22 Q23 Q18 | 5–7 天（含契约测试全部重跑） |
| P1 | 建 `retrieval_vectors` / `web_pages` / `vector_page_links` 三表（`rag` schema）；`search` / `fetch` 落库（`fetch` 走 `server_fetch` 直通）；L1/L2 精确命中；**不算向量** | P0 | 2–3 天 |
| P1b | 入库前校验（§7.4）：`verify.assign` / `verify.result` 两条 WS 消息、Redis 队列、拓展端隐藏 tab 打开与正文读取；`search` 结果经校验才进 `web_pages` | P1 + Q21 的 `probe.report` 通道 | 3–5 天 |
| P2 | 接入智谱 Embedding-2：配置项、批量计算、异步回填、HNSW 索引 | P1b | 2–3 天 |
| P3 | L3 召回：向量 join、注入格式、命中统计 | P2 | 2–3 天 |
| P4 | 客户端 `probe.report` 的 `page_state` / `hit_result` 入库（S3/S4） | Q21 | 未排期（Q21 已拍板，但依赖拓展真实客户端先落地） |
| P5 | （可选）`kind = 'page_chunk'` 的段落级召回 | Q32：**只写设计、不排期** | — |

**P0 必须先做完并全绿再谈 RAG**。理由：RAG 的新表与迁移挂同一套机制，
如果方言迁移本身还在改，新表的写法会跟着反复。

---

## 12. 与现有文档的关系

| 文档 | 需要同步的内容 | 时机 |
|---|---|---|
| 01 §5–7、§「存储」 | **已完成**（2026-11-06）：MySQL → PostgreSQL 17 + pgvector | 已完成 |
| 02 §3 ER、§4 表结构 | **已完成**（§4 约定改为 PG）；新增三张表仍待 P1 | P1 |
| **02 §2.3 / §5.1** | 已写入（2026-11-06）：`attempt = 0` 版本规则、`credit_ledger.type` 四枚举 | 已完成 |
| **09 §2 / §3.2、05 §1.6、06 §2.3** | 已写入（2026-11-06）：重新核查语义改为「新建当前版本」，与 02 §2.3 一致 | 已完成 |
| 04 §1 | **已完成**（注释改为 PostgreSQL） | 已完成 |
| 08 §3.2 / §5 | 四层读取路径；第 1、2 条成本措施标记为「已由 13 落地」 | P1 |
| 09 §4 / §8.1 | **§4 已完成**（存储改为 PostgreSQL）；§8.1 的 embedding 成本归入模型曲线仍待 P2 | P2 |
| 10 §2–3、§4、§6 | compose 的 `mysql` → `pgvector/pgvector:pg17`；迁移中 `CREATE EXTENSION vector` 的 superuser 前提；备份 `mysqldump` → `pg_dump` | P0 |
| 11 | **ADR-040**「数据库改为 PostgreSQL」取代 ADR-019；**ADR-041**「历史证据库的复用边界」（Q26）；**ADR-042**「入库前校验用其他用户的浏览器」（Q31） | P0 / P1b |
| README §口径检查点 / §锁定决策 | **已完成**（两处改为 PostgreSQL 17 + pgvector / ADR-040） | 已完成 |
| `CLAUDE.md` | 环境段 MySQL 端口；凭据表加 `ZHIPU_API_KEY` | P0 |
| 06 §3.3 | 新增两条 WS 上行：`verify.assign`（下行）与 `verify.result`（上行），与 `probe.report` 并列 | P1b |
| 03 §9 权限 | 校验用隐藏 tab 需要 `tabs`（已有）；无需新增权限 | P1b |
| 12 | 新增表的契约样本（若有接口暴露）；本设计**不新增用户 REST 接口**，只为 `verify.result` 加一条 WS 契约 | P1b |

**本设计不新增任何面向用户的 REST 接口**；唯一新增的对外协议是 WS 的 `verify.assign` / `verify.result`
（拓展←→服务端），属于 `06 §3` 的扩展，需要同步。管理端若要查看库容量，属于后续运营需求，按 `05 §2.1` 另行设计。

---

## 13. 搭建步骤（P0 + P1 的具体命令）

> 以下为**待执行**的步骤草稿，尚未在本机验证；执行前需要 Docker Desktop 运行。

### 13.1 compose 改动

```yaml
  postgres:
    image: pgvector/pgvector:pg17          # 预装 pgvector，普通 postgres:17 不带
    container_name: msfv-postgres
    environment:
      POSTGRES_DB: ${POSTGRES_DB:-msfv}
      POSTGRES_USER: ${POSTGRES_USER:-msfv}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-msfv_pass}
      TZ: UTC
    ports:
      - "${POSTGRES_PORT:-15432}:5432"     # 15432 避开本机可能已占的 5432
    volumes:
      - pg-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER:-msfv} -d ${POSTGRES_DB:-msfv}"]
      interval: 5s
      timeout: 5s
      retries: 20
```

`DATABASE_URL` 改为 `postgres://msfv:msfv_pass@127.0.0.1:15432/msfv?sslmode=disable`。

### 13.2 扩展与迁移

```sql
-- 0005_pgvector.sql（单独一个文件，见 Q24 的 superuser 前提）
CREATE EXTENSION IF NOT EXISTS vector;
```

```sql
-- 0001_init_pg.sql 的约定（示例片段）
CREATE TABLE users (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id      varchar(32)  NOT NULL UNIQUE,
  email          varchar(255) NOT NULL UNIQUE,
  ...
  created_at     timestamptz  NOT NULL DEFAULT now(),
  updated_at     timestamptz  NOT NULL DEFAULT now()
);
-- updated_at 用触发器维护（MySQL 的 ON UPDATE 无等价写法）
-- 注意：$$ 内的分号会被 store.SplitStatements 切坏，需先把切分器改为忽略 dollar-quoted 块
```

### 13.3 契约测试库

`MSFV_CONTRACT_DSN` 改为 PG DSN；`env_test.go` 的 `Reset` 需要：
- 表名列表改查 `information_schema.tables where table_schema = current_schema() and table_name <> 'schema_migrations'`；
- `TRUNCATE TABLE "x"` 改为 `TRUNCATE TABLE "x" RESTART IDENTITY CASCADE`（一次拼成一条，避免逐表锁）；
- `ON DUPLICATE KEY UPDATE` 改为 `ON CONFLICT (user_id, usage_date) DO UPDATE SET used_count = excluded.used_count`；
- `dbName(dsn)` 的解析要改：PG DSN 是 URL 形式，库名在路径最后一段，`?` 之后是参数——现有实现恰好兼容，
  但要补一个单测固定这个假设（`env_test.go:168`）。

### 13.4 迁移切分器的改造（容易漏）

`store.SplitStatements`（`store.go:87`）按**行尾分号**切语句，且会跳过 `--` 开头的行。改造点：

| 问题 | 后果 | 改法 |
|---|---|---|
| `$$ … ; … $$` 内的分号 | 函数体被切成两半，迁移报语法错 | 增加 dollar-quote 状态：遇到 `$$` 切换「在块内」标志，块内的分号不切 |
| `--` 出现在字符串里 | 该行被当成注释丢掉 | 只在**行首**（允许前导空白）判定注释 |
| 末尾无分号的最后一条 | 已被现有逻辑兜住（`rest` 分支） | 保留 |

建议同时补 3 条单测：`$$` 块、字符串内含 `--`、多语句文件的切分数。
