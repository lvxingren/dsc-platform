#!/usr/bin/env bash
# 本地端到端运行：brew PostgreSQL（端口 5433，避免与既有实例冲突）
# 用法：./run_local.sh setup   初始化本地库 + 种子数据
#       ./run_local.sh up      起 API(:8080) + worker×2
#       ./run_local.sh down    停 API/worker/PG
set -euo pipefail
cd "$(dirname "$0")"

PG_BIN="/opt/homebrew/opt/postgresql@16/bin"
PGDATA="$PWD/pgdata"
PGPORT=5433
PGLOG="$PWD/pg.log"
export PATH="$PG_BIN:$PATH"

# 本地运行密钥（仅本机验证用；生产请用 openssl 重新生成）
export DSC_DATABASE_URL="postgres://dsc:dsc_local_pw@127.0.0.1:${PGPORT}/dsc?sslmode=disable"
export DSC_JWT_SECRET="local-dev-jwt-secret-0123456789abcdef0123456789"
export DSC_MASTER_KEY="$(cat "$PWD/master.key" 2>/dev/null || true)"
export DSC_ADMIN_PASSWORD="Admin@12345"
export DSC_REPORT_DIR="$PWD/reports"

setup() {
  [ -x "$PG_BIN/initdb" ] || { echo "缺少 postgresql@16：brew install postgresql@16"; exit 1; }
  if [ ! -d "$PGDATA" ]; then
    "$PG_BIN/initdb" -D "$PGDATA" -U postgres --auth-local=trust --auth-host=trust -E UTF8 >/dev/null
  fi
  "$PG_BIN/pg_ctl" -D "$PGDATA" -l "$PGLOG" -o "-p $PGPORT -c listen_addresses=127.0.0.1" start || true
  sleep 2
  psql -h 127.0.0.1 -p $PGPORT -U postgres -tc "SELECT 1 FROM pg_roles WHERE rolname='dsc'" | grep -q 1 || \
    psql -h 127.0.0.1 -p $PGPORT -U postgres -c "CREATE ROLE dsc LOGIN PASSWORD 'dsc_local_pw'"
  psql -h 127.0.0.1 -p $PGPORT -U postgres -tc "SELECT 1 FROM pg_database WHERE datname='dsc'" | grep -q 1 || \
    psql -h 127.0.0.1 -p $PGPORT -U postgres -c "CREATE DATABASE dsc OWNER dsc"
  psql -h 127.0.0.1 -p $PGPORT -U postgres -tc "SELECT 1 FROM pg_database WHERE datname='dsc_target'" | grep -q 1 || \
    psql -h 127.0.0.1 -p $PGPORT -U postgres -c "CREATE DATABASE dsc_target OWNER dsc"
  # 只读扫描账号（模拟生产最小权限）
  psql -h 127.0.0.1 -p $PGPORT -U postgres -tc "SELECT 1 FROM pg_roles WHERE rolname='dsc_ro'" | grep -q 1 || \
    psql -h 127.0.0.1 -p $PGPORT -U postgres -c "CREATE ROLE dsc_ro LOGIN PASSWORD 'dsc_ro_pw'"
  psql -h 127.0.0.1 -p $PGPORT -U postgres -d dsc_target -c "GRANT CONNECT ON DATABASE dsc_target TO dsc_ro; GRANT USAGE ON SCHEMA public TO dsc_ro; GRANT SELECT ON ALL TABLES IN SCHEMA public TO dsc_ro;"
  # 种子数据（幂等：已存在则跳过）
  psql -h 127.0.0.1 -p $PGPORT -U dsc -d dsc_target -tc "SELECT 1 FROM information_schema.tables WHERE table_name='t_customer'" | grep -q 1 || \
    psql -h 127.0.0.1 -p $PGPORT -U dsc -d dsc_target -f seed_target.sql
  psql -h 127.0.0.1 -p $PGPORT -U postgres -d dsc_target -c "GRANT SELECT ON ALL TABLES IN SCHEMA public TO dsc_ro;"
  [ -f master.key ] || openssl rand -hex 32 > master.key
  echo "本地库就绪：平台库 dsc / 目标库 dsc_target（端口 ${PGPORT}，只读账号 dsc_ro/dsc_ro_pw）"
}

up() {
  [ -f master.key ] || { echo "先执行 ./run_local.sh setup"; exit 1; }
  export DSC_MASTER_KEY="$(cat master.key)"
  # PG 未运行则拉起（down 会停 PG）
  "$PG_BIN/pg_ctl" -D "$PGDATA" status >/dev/null 2>&1 || \
    "$PG_BIN/pg_ctl" -D "$PGDATA" -l "$PGLOG" -o "-p ${PGPORT} -c listen_addresses=127.0.0.1" start
  mkdir -p bin reports logs
  # 幂等重启：先清旧进程，避免重复 worker 写同一日志
  pkill -x api 2>/dev/null || true
  pkill -x worker 2>/dev/null || true
  sleep 1
  (cd ../../server && go build -o "$PWD/../deploy/local/bin/api" ./cmd/api && go build -o "$PWD/../deploy/local/bin/worker" ./cmd/worker)
  nohup ./bin/api > logs/api.log 2>&1 & echo $! > api.pid
  WORKER_ID=local-w1 nohup ./bin/worker > logs/worker1.log 2>&1 & echo $! > worker1.pid
  WORKER_ID=local-w2 nohup ./bin/worker > logs/worker2.log 2>&1 & echo $! > worker2.pid
  echo "API :8080（admin / ${DSC_ADMIN_PASSWORD}），worker×2 已启动，日志在 logs/"
}

down() {
  for f in api.pid worker1.pid worker2.pid; do
    [ -f "$f" ] && kill "$(cat "$f")" 2>/dev/null && rm -f "$f" || true
  done
  "$PG_BIN/pg_ctl" -D "$PGDATA" stop 2>/dev/null || true
  echo "已停止"
}

case "${1:-}" in
  setup) setup ;;
  up) up ;;
  down) down ;;
  *) echo "用法: $0 {setup|up|down}"; exit 1 ;;
esac