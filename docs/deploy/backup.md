# 备份与恢复（F26）

> 口径来自 `docs/design/08-CI-CD与测试.md` §8.3 / §8.6。备份在**宿主机**执行，不放进应用进程。
> **首发不做异地副本与异地保留期（D36）**：只保留同盘备份，接受单盘损坏风险；异地副本后置。

## 1. 策略

| 对象 | 策略 | 保留 |
|---|---|---|
| PostgreSQL（业务表 + `rag` schema） | 每日全量 `pg_dump -Fc`；开启 WAL 归档（`archive_timeout=300`） | 全量 30 天；WAL 按磁盘容量滚动 |
| Redis | **不备份**：只承载缓存、幂等键、事件重放与队列，队列可由标注任务状态重建 | — |
| `MSFV-knowledge` 数据 | 与业务同库，随 PG 备份；向量可由原文与 `model` 重建 | 同 PG |
| 拓展 / 前端产物 | 由代码与构建生成，不备份 | — |

- **RPO**：≤ 5 分钟（WAL 归档间隔）；**RTO**：≤ 30 分钟（单机全量恢复 + 迁移校验）。
- 迁移**不做自动回滚**；恢复演练只还原到临时库，确认后再决定是否切库。

## 2. 每日全量

```bash
scripts/pg-backup.sh                 # 输出到 backups/msfv-YYYYmmdd-HHMMSS.dump
RETENTION_DAYS=30 scripts/pg-backup.sh /data/backups
```

- 脚本会校验文件头必须是 `PGDMP`，避免把错误信息写成「备份」。
- 建议宿主机 cron：`30 2 * * * cd /srv/msfv && scripts/pg-backup.sh /data/backups >> /var/log/msfv-backup.log 2>&1`
- 备份目录不要与 `pgdata` 放在同一块盘；目标机 50GB 下按 7/30 天分层保留（脚本先删 30 天前，周备可另存）。

## 3. WAL 归档（可选增强）

```bash
docker compose -f compose/docker-compose.yml -f compose/docker-compose.backup.yml up -d postgres
```

- 归档目录：宿主 `backups/wal/`（容器内 `/var/lib/postgresql/wal-archive`）。
- `archive_timeout=300` 强制至少每 5 分钟切一个段；`pg_switch_wal()` 可手动触发。
- 校验：切换一次 WAL 后 `ls backups/wal` 应出现 `000000010000...` 文件。
- 归档失败不会阻塞主库（PG 会重试并告警日志），但 RPO 会退化到「上一次成功归档」。

## 4. 恢复演练（每季度一次）

```bash
# 1) 取最近一份全量
ls -lt backups/msfv-*.dump | head -1
# 2) 还原到临时库并校验行数（默认结束后删除临时库）
scripts/pg-restore.sh backups/msfv-20261210-115104.dump
# 3) 需要保留临时库做比对
scripts/pg-restore.sh backups/msfv-20261210-115104.dump --keep
```

脚本会打印 `users / annotation_tasks / verify_results / credit_ledger` 的行数。演练通过标准：

1. `pg_restore` 无错误（`--no-owner --no-privileges`，不依赖原角色）；
2. 四张关键表行数与备份时点一致；
3. 应用指向临时库能启动并通过 `scripts/smoke-stack.sh` 的 REST/WS/MCP 冒烟（把 `DATABASE_URL` 指向 `msfv_restore_*` 后起一个临时 server）。

## 5. 生产切换（人工）

1. 停 `MSFV-server`（`docker compose stop server`），避免写入；
2. 用全量 + WAL 恢复到新库（PITR：`recovery_target_time`），验证行数与冒烟；
3. 改 `DATABASE_URL` 指向新库，启动 server；
4. 保留旧库只读至少 24 小时，再按磁盘情况删除。
