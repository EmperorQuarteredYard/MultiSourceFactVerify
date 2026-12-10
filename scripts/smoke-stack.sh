#!/usr/bin/env bash
# 起全栈并跑最小链路冒烟（F23）：healthz → 登录 → Key → 批次/任务/导出 → WS → MCP。
# 用法：scripts/smoke-stack.sh
set -euo pipefail
cd "$(dirname "$0")/.."

BASE="${SMOKE_BASE:-http://127.0.0.1:18080}"
EMAIL="${SMOKE_EMAIL:-smoke@example.com}"
PASSWORD="${SMOKE_PASSWORD:-Passw0rd!}"
COMPOSE=(docker compose -f compose/docker-compose.yml)

echo "==> 构建并启动全栈"
"${COMPOSE[@]}" up -d --build

echo "==> 等待 healthz"
for i in $(seq 1 60); do
  if curl -fsS "$BASE/healthz" >/dev/null 2>&1; then break; fi
  if [ "$i" -eq 60 ]; then
    echo "healthz 在 120 秒内未就绪" >&2
    "${COMPOSE[@]}" ps >&2
    exit 1
  fi
  sleep 2
done

echo "==> 确保初始管理员（幂等；会重置该账号密码）"
"${COMPOSE[@]}" exec -T server msfv-server create-admin -email "$EMAIL" -password "$PASSWORD"

echo "==> 冒烟"
"${COMPOSE[@]}" exec -T server msfv-smoke -base "$BASE" -email "$EMAIL" -password "$PASSWORD"
