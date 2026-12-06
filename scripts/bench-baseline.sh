#!/usr/bin/env bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# Fixed benchmark entry point for 1.21.11 chunk generation / tick / save work.
# Usage: scripts/bench-baseline.sh [count]
set -euo pipefail
count="${1:-5}"
export PATH="${HOME}/tools-go/go/bin:${PATH}"

echo "== chunk generation / warm cache =="
go test ./internal/world/vanilla -run '^$' -bench 'BenchmarkGenerateChunk$|BenchmarkGenerateChunkWarm$' -benchmem -count="$count"

echo "== chunk encoding / storage =="
go test ./internal/world -run '^$' -bench 'BenchmarkEncodeChunkPayload$|BenchmarkSaveChunkPayload$|BenchmarkLoadChunkPayload$' -benchmem -count="$count"

echo "== server tick =="
go test ./internal/server -run '^$' -bench 'BenchmarkServerTick$|BenchmarkServerTickManyPlayers$|BenchmarkEntityTracking$' -benchmem -count="$count"

echo "== historical baselines =="
echo "See docs/PERFORMANCE.md sections 3.x; record the machine, Go version and date with every run."
