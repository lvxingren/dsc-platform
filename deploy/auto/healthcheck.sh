#!/usr/bin/env bash
# 健康检查自动化：/healthz + 扫描任务卡滞 + 磁盘水位；异常退出码 1 并可选 webhook 告警。
# 手动: bash healthcheck.sh；定时: dsc-health.timer（每 5 分钟）。
# 告警: ALERT_WEBHOOK 环境变量（POST JSON {"text": ...}，兼容企业微信/钉钉/飞书自定义格式自行适配）。
set -uo pipefail
PORT="${DSC_PORT:-8080}"
ROOT="${DSC_ROOT:-/opt/dsc}"
MSGS=()

curl -sf -m 5 "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1 \
  || MSGS+=("healthz 不可达（端口 ${PORT}）")

# 扫描卡滞：running 且 30 分钟无心跳的 job（psql 存在时检查）
if command -v psql >/dev/null 2>&1 && [ -f "${ROOT}/dsc.env" ]; then
  set -a; . "${ROOT}/dsc.env"; set +a
  STUCK=$(psql "${DSC_DATABASE_URL}" -tAc \
    "SELECT count(*) FROM scan_jobs WHERE status='running' AND updated_at < now() - interval '30 minutes'" 2>/dev/null || echo 0)
  [ "${STUCK:-0}" -gt 0 ] && MSGS+=("扫描 job 卡滞 ${STUCK} 个（>30min 无心跳）")
fi

# 磁盘水位（安装根所在分区 >90%）
USE=$(df -P "${ROOT}" 2>/dev/null | awk 'NR==2 {gsub("%","",$5); print $5}')
[ "${USE:-0}" -gt 90 ] && MSGS+=("磁盘水位 ${USE}%")

if [ "${#MSGS[@]}" -gt 0 ]; then
  TEXT="DSC 告警: $(IFS='; '; echo "${MSGS[*]}")"
  echo "${TEXT}" >&2
  if [ -n "${ALERT_WEBHOOK:-}" ]; then
    curl -sf -m 5 -X POST "${ALERT_WEBHOOK}" -H 'Content-Type: application/json' \
      -d "{\"text\": \"${TEXT}\"}" >/dev/null 2>&1 || true
  fi
  exit 1
fi
echo "== 健康检查通过"