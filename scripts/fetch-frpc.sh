#!/usr/bin/env bash
# 下载并校验官方 frp 发布包，提取 frpc/frps/LICENSE 到 third_party/frp/v<版本>/linux-<架构>/。
# 用法：scripts/fetch-frpc.sh <版本> <架构>
# 架构：amd64 或 arm64；校验和来自官方 frp_sha256_checksums.txt。
# 下载会先尝试 GitHub 官方地址，失败时回退到 gh-proxy 镜像（仍用官方校验和验证）。
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "用法：$0 <version> <arch>" >&2
  exit 1
fi

VERSION="$1"
ARCH="$2"

case "${ARCH}" in
  amd64|arm64) ;;
  *)
    echo "错误：不支持的架构：${ARCH}（仅支持 amd64/arm64）" >&2
    exit 1
    ;;
esac

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
DEST_DIR="${ROOT_DIR}/third_party/frp/v${VERSION}/linux-${ARCH}"
ARCHIVE_NAME="frp_${VERSION}_linux_${ARCH}.tar.gz"
BASE_URL="https://github.com/fatedier/frp/releases/download/v${VERSION}"
CHECKSUM_FILE="${ROOT_DIR}/.tmp/frp-dl/frp_sha256_checksums_${VERSION}.txt"
TMP_DIR="${ROOT_DIR}/.tmp/frp-dl/${VERSION}-${ARCH}"
ARCHIVE_PATH="${TMP_DIR}/${ARCHIVE_NAME}"
URLS=(
  "${BASE_URL}/${ARCHIVE_NAME}"
  "https://gh-proxy.com/${BASE_URL}/${ARCHIVE_NAME}"
)

if [ -x "${DEST_DIR}/frpc" ] && [ -f "${DEST_DIR}/frps" ] && [ -f "${DEST_DIR}/LICENSE" ] && [ -f "${DEST_DIR}/.sha256.ok" ]; then
  echo "frpc v${VERSION} ${ARCH} 已存在：${DEST_DIR}"
  exit 0
fi

mkdir -p "${DEST_DIR}" "${TMP_DIR}" "$(dirname "${CHECKSUM_FILE}")"

# 校验和文件：官方优先，失败回退镜像。
if [ ! -s "${CHECKSUM_FILE}" ]; then
  echo "下载校验和文件：${BASE_URL}/frp_sha256_checksums.txt"
  if ! curl -fsSL --retry 2 --connect-timeout 10 --max-time 60 -o "${CHECKSUM_FILE}.part" "${BASE_URL}/frp_sha256_checksums.txt"; then
    echo "官方校验和下载失败，尝试镜像..."
    curl -fsSL --retry 2 --connect-timeout 10 --max-time 60 -o "${CHECKSUM_FILE}.part" "https://gh-proxy.com/${BASE_URL}/frp_sha256_checksums.txt"
  fi
  mv "${CHECKSUM_FILE}.part" "${CHECKSUM_FILE}"
fi

EXPECTED_SHA="$(awk -v f="${ARCHIVE_NAME}" '$2 == f {print $1; exit}' "${CHECKSUM_FILE}")"
if [ -z "${EXPECTED_SHA}" ]; then
  echo "错误：校验和文件中找不到 ${ARCHIVE_NAME}" >&2
  exit 1
fi

ACTUAL_SHA=""
if [ -f "${ARCHIVE_PATH}" ]; then
  ACTUAL_SHA="$(sha256sum "${ARCHIVE_PATH}" | awk '{print $1}')"
  if [ "${ACTUAL_SHA}" != "${EXPECTED_SHA}" ]; then
    echo "已有发布包校验失败，重新下载：${ARCHIVE_PATH}" >&2
    rm -f "${ARCHIVE_PATH}"
    ACTUAL_SHA=""
  fi
fi

if [ -z "${ACTUAL_SHA}" ]; then
  downloaded=0
  for url in "${URLS[@]}"; do
    echo "下载发布包：${url}"
    rm -f "${ARCHIVE_PATH}.part"
    if curl -fSL --retry 3 --retry-all-errors --retry-delay 2 --connect-timeout 15 --max-time 600 -o "${ARCHIVE_PATH}.part" "${url}"; then
      CANDIDATE_SHA="$(sha256sum "${ARCHIVE_PATH}.part" | awk '{print $1}')"
      if [ "${CANDIDATE_SHA}" = "${EXPECTED_SHA}" ]; then
        mv "${ARCHIVE_PATH}.part" "${ARCHIVE_PATH}"
        ACTUAL_SHA="${CANDIDATE_SHA}"
        downloaded=1
        break
      fi
      echo "校验失败：${url}（期望 ${EXPECTED_SHA}，实际 ${CANDIDATE_SHA}）" >&2
    fi
    rm -f "${ARCHIVE_PATH}.part"
  done
  if [ "${downloaded}" -ne 1 ]; then
    echo "错误：无法下载并校验 ${ARCHIVE_NAME}" >&2
    exit 1
  fi
fi

EXTRACT_DIR="${TMP_DIR}/extract"
rm -rf "${EXTRACT_DIR}"
mkdir -p "${EXTRACT_DIR}"
tar -xzf "${ARCHIVE_PATH}" -C "${EXTRACT_DIR}"

SRC_DIR="${EXTRACT_DIR}/frp_${VERSION}_linux_${ARCH}"
if [ ! -f "${SRC_DIR}/frpc" ] || [ ! -f "${SRC_DIR}/frps" ]; then
  echo "错误：发布包内缺少 frpc/frps：${SRC_DIR}" >&2
  exit 1
fi

install -m 0755 "${SRC_DIR}/frpc" "${DEST_DIR}/frpc"
install -m 0755 "${SRC_DIR}/frps" "${DEST_DIR}/frps"
if [ -f "${SRC_DIR}/LICENSE" ]; then
  install -m 0644 "${SRC_DIR}/LICENSE" "${DEST_DIR}/LICENSE"
fi
printf '%s\n' "${ACTUAL_SHA}" > "${DEST_DIR}/.sha256.ok"
echo "已准备 frpc v${VERSION} ${ARCH}：${DEST_DIR}"
