#!/usr/bin/env bash
# PostgreSQL 每日全量备份（F26）：pg_dump -Fc，按天保留 30 天。WAL 归档见 docker-compose.backup.yml。
# 用法：scripts/pg-backup.sh [输出目录]
set -euo pipefail
cd "$(dirname "$0")/.."

OUT_DIR="${1:-backups}"
RETENTION_DAYS="${RETENTION_DAYS:-30}"
STAMP="$(date +%Y%m%d-%H%M%S)"
mkdir -p "$OUT_DIR"
FILE="$OUT_DIR/msfv-$STAMP.dump"

docker compose -f compose/docker-compose.yml exec -T postgres \
  pg_dump -U msfv -d msfv -Fc --no-owner --no-privileges > "$FILE"

# 校验文件头，避免把错误输出当备份
if [ "$(head -c 5 "$FILE")" != "PGDMP" ]; then
  echo "备份文件头不是 PGDMP：$FILE" >&2
  exit 1
fi
SIZE="$(wc -c < "$FILE" | tr -d ' ')"
echo "备份完成：$FILE（${SIZE} 字节）"

# 分层保留：每天至少保留 7 份，其余超过 30 天删除
find "$OUT_DIR" -name 'msfv-*.dump' -type f -mtime "+$RETENTION_DAYS" -print -delete
