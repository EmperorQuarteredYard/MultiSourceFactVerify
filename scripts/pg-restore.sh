#!/usr/bin/env bash
# 从全量备份恢复到临时库并校验（F26）。默认只做演练，不覆盖生产库。
# 用法：scripts/pg-restore.sh backups/msfv-xxx.dump [--keep]
set -euo pipefail
cd "$(dirname "$0")/.."

DUMP="${1:?用法: scripts/pg-restore.sh <dump 文件> [--keep]}"
KEEP="${2:-}"
if [ ! -f "$DUMP" ]; then echo "找不到备份文件：$DUMP" >&2; exit 1; fi

COMPOSE=(docker compose -f compose/docker-compose.yml)
RESTORE_DB="msfv_restore_$(date +%s)"
PSQL=("${COMPOSE[@]}" exec -T postgres psql -U msfv -v ON_ERROR_STOP=1)

echo "==> 创建恢复库 $RESTORE_DB"
"${PSQL[@]}" -d postgres -c "CREATE DATABASE $RESTORE_DB;"

cleanup() {
  if [ "$KEEP" != "--keep" ]; then
    echo "==> 删除恢复库 $RESTORE_DB"
    "${PSQL[@]}" -d postgres -c "DROP DATABASE IF EXISTS $RESTORE_DB;" >/dev/null
  else
    echo "==> 保留恢复库 $RESTORE_DB（--keep）"
  fi
}
trap cleanup EXIT

echo "==> 还原（pg_restore）"
"${COMPOSE[@]}" exec -T postgres pg_restore -U msfv -d "$RESTORE_DB" --no-owner --no-privileges < "$DUMP"

echo "==> 校验关键表行数"
"${PSQL[@]}" -d "$RESTORE_DB" -c "
SELECT 'users' AS table_name, COUNT(*) FROM users
UNION ALL SELECT 'annotation_tasks', COUNT(*) FROM annotation_tasks
UNION ALL SELECT 'verify_results', COUNT(*) FROM verify_results
UNION ALL SELECT 'credit_ledger', COUNT(*) FROM credit_ledger;"

echo "恢复演练通过：$RESTORE_DB"
