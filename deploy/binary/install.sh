#!/usr/bin/env bash
# 可选守护化安装（root）：一体化包默认 ./dsc 直接执行即可；
# 需要开机自启/崩溃自愈时执行本脚本安装 systemd 单元。在解压后的包目录内运行。
set -euo pipefail
SRC="$(cd "$(dirname "$0")" && pwd)"
ROOT="${DSC_ROOT:-/opt/dsc}"

id dsc &>/dev/null || useradd --system --home-dir "${ROOT}" --shell /usr/sbin/nologin dsc
mkdir -p "${ROOT}/reports"
cp "${SRC}/dsc" "${ROOT}/dsc"
chmod 755 "${ROOT}/dsc"
if [ ! -f "${ROOT}/dsc.env" ]; then
  cp "${SRC}/dsc.env.example" "${ROOT}/dsc.env"
  chmod 640 "${ROOT}/dsc.env"
  chown root:dsc "${ROOT}/dsc.env"
  echo "!! 编辑 ${ROOT}/dsc.env 后: systemctl start dsc"
fi
chown -R dsc:dsc "${ROOT}/reports"
cp "${SRC}/dsc.service" /etc/systemd/system/dsc.service
systemctl daemon-reload
systemctl enable dsc
echo "== 完成。填写 dsc.env 后 systemctl start dsc；日志 journalctl -u dsc -f"