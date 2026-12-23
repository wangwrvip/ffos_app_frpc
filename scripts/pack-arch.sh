#!/usr/bin/env bash
# 将指定架构的构建产物暂存后打包为 .opkg，不覆盖本机构建。
# 用法：scripts/pack-arch.sh <amd64|arm64> <output.opkg>
# 依赖 build/linux-<arch>/{server,frpc} 已由 make build-linux-<arch> 生成。
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "用法：$0 <amd64|arm64> <output.opkg>" >&2
  exit 1
fi

ARCH="$1"
OUTPUT="$2"
case "${ARCH}" in
  amd64|arm64) ;;
  *)
    echo "错误：不支持的架构：${ARCH}" >&2
    exit 1
    ;;
esac

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BIN_DIR="${ROOT_DIR}/build/linux-${ARCH}"
STAGE_DIR="${ROOT_DIR}/build/stage-linux-${ARCH}"

if [ ! -x "${BIN_DIR}/server" ] || [ ! -x "${BIN_DIR}/frpc" ]; then
  echo "错误：${BIN_DIR} 缺少 server 或 frpc，请先执行 make build-linux-${ARCH}" >&2
  exit 1
fi

rm -rf "${STAGE_DIR}"
mkdir -p "${STAGE_DIR}/bin"
cp "${ROOT_DIR}/manifest.json" "${ROOT_DIR}/icon.svg" "${STAGE_DIR}/"
cp -R "${ROOT_DIR}/ui" "${STAGE_DIR}/ui"
if [ -f "${ROOT_DIR}/README.md" ]; then cp "${ROOT_DIR}/README.md" "${STAGE_DIR}/"; fi
if [ -f "${ROOT_DIR}/app-key.json" ]; then cp "${ROOT_DIR}/app-key.json" "${STAGE_DIR}/"; fi
install -m 0755 "${BIN_DIR}/server" "${STAGE_DIR}/bin/server"
install -m 0755 "${BIN_DIR}/frpc" "${STAGE_DIR}/bin/frpc"

"${ROOT_DIR}/scripts/pack-app.sh" "${STAGE_DIR}" "${ROOT_DIR}/${OUTPUT}"
