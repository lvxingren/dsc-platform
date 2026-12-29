#!/usr/bin/env bash
# 平台备份自动化：pg_dump 平台库 + reports + dsc.env，保留 N 天。
# 手动: bash backup.sh；定时: dsc-backup.timer（每日 02:30）。
# 依赖: 本机 pg_dump（PostgreSQL client）；DSN 从安装根 dsc.env 读取。
set -euo pipefail
ROOT="${DSC_ROOT:-/opt/dsc}"
DEST="${BACKUP_DIR:-/var/backups/dsc}"
DAYS="${BACKUP_KEEP_DAYS:-14}"
STAMP="$(date +%Y%m%d-%H%M%S)"
mkdir -p "${DEST}"

set -a; . "${ROOT}/dsc.env"; set +a
pg_dump "${DSC_DATABASE_URL}" -Fc -f "${DEST}/dsc-db-${STAMP}.dump"
tar -czf "${DEST}/dsc-files-${STAMP}.tar.gz" -C "${ROOT}" reports dsc.env
find "${DEST}" -name "dsc-*" -type f -mtime +"${DAYS}" -delete
echo "== 备份完成: ${STAMP}（db dump + files tar，保留 ${DAYS} 天）"