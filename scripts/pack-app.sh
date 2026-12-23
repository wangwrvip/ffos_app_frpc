#!/usr/bin/env bash
# 将应用目录打包为 .opkg（tar.gz），manifest.json 位于包根。
# 用法：scripts/pack-app.sh <app-dir> <output.opkg>
# 拒绝未构建的 bin/server 占位脚本、缺失或不可执行的 bin/frpc；排除开发垃圾与临时目录。
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "用法：$0 <app-dir> <output.opkg>" >&2
  exit 1
fi

APP_DIR="$1"
OUTPUT="$2"

if [ ! -d "$APP_DIR" ]; then
  echo "错误：应用目录不存在：$APP_DIR" >&2
  exit 1
fi
if [ ! -f "$APP_DIR/manifest.json" ]; then
  echo "错误：应用目录缺少 manifest.json：$APP_DIR" >&2
  exit 1
fi
if [ -f "$APP_DIR/bin/server" ] && grep -q "ffos-app-unbuilt-placeholder" "$APP_DIR/bin/server" 2>/dev/null; then
  echo "错误：bin/server 尚未构建，请先执行 make build" >&2
  exit 1
fi
if [ ! -x "$APP_DIR/bin/server" ]; then
  echo "错误：bin/server 不存在或不可执行，请先执行 make build" >&2
  exit 1
fi
if [ ! -x "$APP_DIR/bin/frpc" ]; then
  echo "错误：bin/frpc 不存在或不可执行，请先执行 make fetch-frpc && make build" >&2
  exit 1
fi

OUT_DIR="$(dirname "$OUTPUT")"
mkdir -p "$OUT_DIR"
OUT_ABS="$(cd "$OUT_DIR" && pwd)/$(basename "$OUTPUT")"

(
  cd "$APP_DIR"
  shopt -s dotglob nullglob
  entries=(*)
  if [ "${#entries[@]}" -eq 0 ]; then
    echo "错误：应用目录为空：$APP_DIR" >&2
    exit 1
  fi
  tar -czf "$OUT_ABS" \
    --exclude='.git' --exclude='.claude' --exclude='.doc-kit' --exclude='.superpowers' --exclude='fnos.host' \
    --exclude='node_modules' --exclude='dist' --exclude='.ffos-dev' \
    --exclude='.tmp' --exclude='build' --exclude='third_party' --exclude='tools' --exclude='docs' \
    --exclude='*.opkg' -- "${entries[@]}"
)

echo "已生成应用包：$OUTPUT"
