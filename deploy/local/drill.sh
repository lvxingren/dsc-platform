#!/usr/bin/env bash
# 本机部署/备份/健康/回滚演练（macOS darwin 包）。
set -euo pipefail
cd "$(dirname "$0")/../.."
OUT=dist/dsc-drill-darwin-arm64
mkdir -p "$OUT"
(cd server && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "../${OUT}/dsc" ./cmd/dsc)
cp deploy/binary/dsc.env.example deploy/binary/systemd/dsc.service deploy/binary/nginx-dsc.conf "$OUT/"
tar -czf "dist/${OUT##*/}.tar.gz" -C dist "${OUT##*/}"

R="$PWD/deploy/local/aio-root"
echo "== [1] 部署 darwin 包"
DSC_ROOT="$R" bash deploy/auto/deploy.sh local "dist/${OUT##*/}.tar.gz" 8188
echo "== [2] 健康检查"
DSC_ROOT="$R" DSC_PORT=8188 bash deploy/auto/healthcheck.sh
echo "== [3] 备份"
DSC_ROOT="$R" BACKUP_DIR="$R/backups" bash deploy/auto/backup.sh
ls "$R/backups" | head -3

echo "== [4] 坏包回滚演练"
BAD=/tmp/dsc-bad-darwin-arm64
mkdir -p "$BAD"
printf '#!/bin/sh\nexit 1\n' > "$BAD/dsc"; chmod 755 "$BAD/dsc"
cp deploy/binary/dsc.env.example "$BAD/"
tar -czf /tmp/dsc-bad-darwin-arm64.tar.gz -C /tmp dsc-bad-darwin-arm64
if DSC_ROOT="$R" bash deploy/auto/deploy.sh local /tmp/dsc-bad-darwin-arm64.tar.gz 8188; then
  echo "!! 坏包竟部署成功（不应发生）"; exit 1
else
  echo "== 坏包部署失败退出（预期）"
fi
CUR="$(readlink "$R/current")"
case "$CUR" in
  *dsc-drill-darwin-arm64) echo "== 回滚生效: current=$CUR" ;;
  *) echo "!! 回滚未生效: $CUR"; exit 1 ;;
esac
sleep 2
DSC_ROOT="$R" DSC_PORT=8188 bash deploy/auto/healthcheck.sh
echo "== [5] 清理演练进程"
kill "$(cat "$R/dsc.pid")" 2>/dev/null || true
echo "== 演练全部通过"