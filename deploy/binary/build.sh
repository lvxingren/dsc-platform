#!/usr/bin/env bash
# 一体化单包构建（EASM 式）：前端静态导出 embed 进 Go 二进制，worker 并入同进程。
# 产物：单个可执行文件 dsc + dsc.env 模板；目标机解压、填 env、./dsc 直接执行。
# 用法: bash deploy/binary/build.sh [版本号] [amd64|arm64] [linux|darwin]
set -euo pipefail
cd "$(dirname "$0")/../.."

VER="${1:-$(date +%Y%m%d-%H%M%S)}"
ARCH="${2:-amd64}"
OS="${3:-linux}"
NAME="dsc-${VER}-${OS}-${ARCH}"
OUT="dist/${NAME}"

echo "== Next.js 静态导出（NEXT_OUTPUT=export）"
(cd web && npm ci --no-audit --no-fund && NEXT_OUTPUT=export npm run build)

echo "== 填充 embed 目录"
rm -rf server/internal/webui/dist
mkdir -p server/internal/webui/dist
cp -R web/out/. server/internal/webui/dist/
touch server/internal/webui/dist/.gitkeep

echo "== Go 一体化静态二进制（${OS}/${ARCH}，CGO 关闭，UI+API+OpenAPI+worker）"
mkdir -p "${OUT}"
(cd server && CGO_ENABLED=0 GOOS="${OS}" GOARCH="${ARCH}" \
  go build -trimpath -ldflags="-s -w" -o "../${OUT}/dsc" ./cmd/dsc)

cp deploy/binary/dsc.env.example "${OUT}/dsc.env.example"
cp deploy/binary/systemd/dsc.service "${OUT}/"
cp deploy/binary/nginx-dsc.conf "${OUT}/"   # 可选：TLS 反代

tar -czf "dist/${NAME}.tar.gz" -C dist "${NAME}"
echo "== 产物: dist/${NAME}.tar.gz"
echo "   目标机: tar -xzf ${NAME}.tar.gz && cd ${NAME}"
echo "           cp dsc.env.example dsc.env && vi dsc.env   # 填 DSN/密钥"
echo "           ./dsc                                      # 直接执行，单端口提供全部能力"