#!/usr/bin/env bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# gmcs 服务器观测脚本：运行 gmcsload 压测，并采样服务器 Working Set/RSS。
#
# 用法：
#   scripts/observe.sh <server-pid> [gmcsload-address] [duration]
#
# 例：
#   scripts/observe.sh 12345 127.0.0.1:25565 30s
#
# 环境变量：
#   GMCSLOAD        gmcsload 可执行文件路径（默认 dist/gmcsload.exe）
#   PLAYERS         并发客户端数（默认 4）
#   INTERVAL        采样间隔秒数（默认 1）
#
# 这是服务端侧观测脚本，不替代真实 1.21.11 客户端的区块/实体视觉验证。
set -eu

pid=${1:?用法：scripts/observe.sh <server-pid> [address] [duration]}
if ! [[ "$pid" =~ ^[0-9]+$ ]]; then
  echo "错误：server-pid 必须为纯数字：$pid" >&2
  exit 2
fi
addr=${2:-127.0.0.1:25565}
duration=${3:-30s}
players=${PLAYERS:-4}
interval=${INTERVAL:-1}
load=${GMCSLOAD:-dist/gmcsload.exe}

if [ ! -x "$load" ]; then
  echo "找不到 $load；请先 go build -o $load ./cmd/gmcsload" >&2
  exit 1
fi

log=$(mktemp)
"$load" -addr "$addr" -players "$players" -duration "$duration" \
  -move-interval 50ms -random-move -move-radius 512 -sprint -speed 5.6 \
  >"$log" 2>&1 &
load_pid=$!
max=0

sample() {
  if [ -r "/proc/$pid/status" ]; then
    awk '/^VmRSS:/ {print $2}' "/proc/$pid/status" 2>/dev/null || echo 0
  elif command -v powershell >/dev/null 2>&1; then
    GMCS_PID="$pid" powershell -NoProfile -Command \
      '(Get-Process -Id ([int]$env:GMCS_PID) -ErrorAction SilentlyContinue).WorkingSet64' 2>/dev/null ||
      echo 0
  else
    echo 0
  fi
}

while kill -0 "$load_pid" 2>/dev/null; do
  value=$(sample)
  case "$value" in
    ''|*[!0-9]*) value=0 ;;
  esac
  if [ "$value" -gt "$max" ]; then max=$value; fi
  sleep "$interval"
done
wait "$load_pid" || true
cat "$log"
echo "峰值内存采样：$max"
rm -f "$log"
