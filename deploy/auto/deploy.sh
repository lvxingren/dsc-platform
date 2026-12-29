#!/usr/bin/env bash
# 一键远程部署 / 回滚（一体化单包）。
# 用法:
#   bash deploy/auto/deploy.sh <user@host> <dsc-*.tar.gz> [port]   # 远程部署（ssh/scp）
#   bash deploy/auto/deploy.sh local <dsc-*.tar.gz> [port]         # 本机部署（验证/单机）
#   DSC_ROOT=/opt/dsc 可覆盖安装根；首装自动生成 dsc.env 模板并提示填写后重跑。
# 流程: 传包 → 解压 releases/<ver> → current 符号链接切换 → 重启（systemd 优先，
#       否则 pidfile 直跑）→ /healthz 探活 15s → 失败自动回滚上一版本。
set -euo pipefail
HOST="${1:?用法: deploy.sh <user@host|local> <pkg.tar.gz> [port]}"
PKG="${2:?缺少部署包路径}"
PORT="${3:-8080}"
VER="$(basename "${PKG}" .tar.gz)"
ROOT="${DSC_ROOT:-/opt/dsc}"

REMOTE_SCRIPT='
set -euo pipefail
VER="$1"; PORT="$2"; ROOT="$3"
mkdir -p "${ROOT}/releases" "${ROOT}/reports"
tar -xzf "/tmp/${VER}.tar.gz" -C "${ROOT}/releases"
PREV="$(readlink "${ROOT}/current" 2>/dev/null || true)"
ln -sfn "${ROOT}/releases/${VER}" "${ROOT}/current"
if [ ! -f "${ROOT}/dsc.env" ]; then
  cp "${ROOT}/current/dsc.env.example" "${ROOT}/dsc.env"
  chmod 640 "${ROOT}/dsc.env"
  echo "!! 首装：编辑 ${ROOT}/dsc.env（DSN/密钥）后重跑本脚本"
  exit 0
fi
restart() {
  if [ -f /etc/systemd/system/dsc.service ]; then
    systemctl restart dsc
  else
    if [ -f "${ROOT}/dsc.pid" ]; then kill "$(cat "${ROOT}/dsc.pid")" 2>/dev/null || true; sleep 1; fi
    (cd "${ROOT}" && nohup ./current/dsc > "${ROOT}/dsc.log" 2>&1 & echo $! > "${ROOT}/dsc.pid")
  fi
}
restart
ok=0
for i in $(seq 1 15); do
  if curl -sf -m 3 "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then ok=1; break; fi
  sleep 1
done
if [ "${ok}" != 1 ]; then
  echo "!! 探活失败，回滚到 ${PREV:-无旧版本}"
  if [ -n "${PREV}" ]; then ln -sfn "${PREV}" "${ROOT}/current"; restart; fi
  exit 1
fi
echo "== 部署成功: ${VER}（healthz 15s 内通过）"
'

if [ "${HOST}" = "local" ]; then
  cp "${PKG}" "/tmp/${VER}.tar.gz"
  bash -c "${REMOTE_SCRIPT}" _ "${VER}" "${PORT}" "${ROOT}"
else
  scp -q "${PKG}" "${HOST}:/tmp/${VER}.tar.gz"
  ssh "${HOST}" "bash -s" -- "${VER}" "${PORT}" "${ROOT}" <<< "${REMOTE_SCRIPT}"
fi