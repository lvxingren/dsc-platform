#!/usr/bin/env bash
# 目标机安装自动化套件（root）：备份/健康检查脚本 + systemd timer。
# 在仓库根执行: sudo bash deploy/auto/install-auto.sh
set -euo pipefail
SRC="$(cd "$(dirname "$0")" && pwd)"
ROOT="${DSC_ROOT:-/opt/dsc}"
mkdir -p "${ROOT}/auto"
cp "${SRC}/backup.sh" "${SRC}/healthcheck.sh" "${ROOT}/auto/"
chmod 755 "${ROOT}/auto/"*.sh
cp "${SRC}/systemd/"*.service "${SRC}/systemd/"*.timer /etc/systemd/system/
if [ ! -f "${ROOT}/backup.env" ]; then
  cp "${SRC}/backup.env.example" "${ROOT}/backup.env"
  chmod 640 "${ROOT}/backup.env"
fi
systemctl daemon-reload
systemctl enable --now dsc-backup.timer dsc-health.timer
echo "== 自动化套件就绪：备份每日 02:30，健康检查每 5 分钟；journalctl -u dsc-health -f 查看"