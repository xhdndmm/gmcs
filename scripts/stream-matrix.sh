#!/bin/bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# 区块流送视距矩阵采样：对 view_distance=2/6/10/16 逐一启动真实 gmcs 服务端，
# 用 gmcsload 登录并直线移动，通过 /debug/metrics 采样中心窗口铺满时间、
# 跨区块追平时间、最大空洞数、待发队列/缓存与进程基线。输出 CSV 与摘要，
# 供 docs/PERFORMANCE.md 阶段 A4 复现；不含真实客户端渲染，也不替代长时 soak。
#
# 用法：
#   scripts/stream-matrix.sh [--views "2 6 10 16"] [--duration 5s]
#                            [--players 1] [--out 目录] [--addr 127.0.0.1:25565]
#                            [--pprof 127.0.0.1:25566] [--server-bin dist/gmcs]
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root_dir=$(dirname -- "$script_dir")
cd "$root_dir"
# shellcheck source=scripts/lib/metrics.sh
. "$script_dir/lib/metrics.sh"

views="2 6 10 16"
duration=15s
players=1
out=""
addr=127.0.0.1:25565
pprof=127.0.0.1:25566
pprof_cfg=127.0.0.1:25566
server_bin=""
load_bin=""
while [ $# -gt 0 ]; do
	case $1 in
		--views) views=${2:?--views 需要参数} && shift 2 ;;
		--duration) duration=${2:?--duration 需要参数} && shift 2 ;;
		--players) players=${2:?--players 需要参数} && shift 2 ;;
		--out) out=${2:?--out 需要参数} && shift 2 ;;
		--addr) addr=${2:?--addr 需要参数} && shift 2 ;;
		--pprof) pprof=${2:?--pprof 需要参数} && shift 2 ;;
		--server-bin) server_bin=${2:?--server-bin 需要参数} && shift 2 ;;
		--load-bin) load_bin=${2:?--load-bin 需要参数} && shift 2 ;;
		-h | --help) sed -n '2,20p' "$0" && exit 0 ;;
		*) echo "未知选项：$1" >&2; exit 2 ;;
	esac
done
case $pprof in http://*|https://*) pprof_cfg=${pprof#http://}; pprof_cfg=${pprof_cfg#https://} ;; esac
pprof_cfg=${pprof_cfg%/}
case $pprof in http://*|https://*) ;; *) pprof="http://$pprof" ;; esac
pprof=${pprof%/}
if [ -z "$out" ]; then out="logs/stream-matrix-$(date -u +%Y%m%dT%H%M%SZ)"; fi
mkdir -p "$out"
if [ -z "$server_bin" ]; then server_bin="dist/gmcs$(gmcs_exe_suffix)"; fi
if [ -z "$load_bin" ]; then load_bin="dist/gmcsload$(gmcs_exe_suffix)"; fi
gmcs_ensure_binary "$server_bin" ./cmd/gmcs
gmcs_ensure_binary "$load_bin" ./cmd/gmcsload

fields="TickP50Nanos TickP95Nanos TickP99Nanos MaxTickNanos Players Mobs Items LoadedChunks PendingChunks ChunkQueue ChunkCacheSize ChunksSent ChunkFillSamples ChunkFillMaxNanos ChunkStreamCatchUpSamples ChunkStreamCatchUpMaxNanos ChunkStreamHolesLast ChunkStreamHolesMax ChunkStreamQueueLast ChunkStreamQueueMax"
csv="$out/stream_matrix.csv"
printf '%s\n' "view_distance,players,rss_mib,goroutines,loaded_chunks,chunk_queue,chunk_cache_size,chunks_sent,chunk_fill_max_ms,chunk_catchup_max_ms,chunk_holes_max,chunk_stream_queue_max,tick_p99_ms,max_tick_ms" >"$csv"

server_pid=""
cleanup() {
	if [ -n "$server_pid" ]; then
		kill -TERM "$server_pid" 2>/dev/null || true
		for _ in $(seq 1 20); do kill -0 "$server_pid" 2>/dev/null || break; sleep 1; done
		kill -KILL "$server_pid" 2>/dev/null || true
		wait "$server_pid" 2>/dev/null || true
		server_pid=""
	fi
}
trap cleanup EXIT INT TERM

for vd in $views; do
	case $vd in ''|*[!0-9]*) echo "无效 view_distance: $vd" >&2; exit 2 ;; esac
	work="$out/vd$vd"
	mkdir -p "$work"
	cfg="$work/gmcs.json"
	world_dir="$work/world"
	cat >"$cfg" <<JSON
{
  "listen_address": "$addr",
  "pprof_address": "$pprof_cfg",
  "world_dir": "$world_dir",
  "view_distance": $vd,
  "max_mobs": 0,
  "spawn_monsters": false,
  "online_mode": false,
  "game_mode": "spectator",
  "ops": ["LoadBotSpawn0", "LoadBotMove0", "LoadBot0"],
  "world_seed": 4321,
  "memory_mode": "mid",
  "autosave_seconds": 60,
  "log_file": "",
  "audit_log_file": ""
}
JSON
	echo "==> view_distance=$vd 启动服务端"
	"$server_bin" -config "$cfg" >"$work/server.log" 2>&1 &
	server_pid=$!
	wait_until=$((SECONDS + 120))
	while [ -z "$(gmcs_metrics_json "$pprof")" ]; do
		if ! kill -0 "$server_pid" 2>/dev/null; then
			echo "服务端退出，日志见 $work/server.log" >&2; tail -n 20 "$work/server.log" >&2; exit 1
		fi
		if [ "$SECONDS" -ge "$wait_until" ]; then echo "等待指标端点超时" >&2; exit 1; fi
		sleep 1
	done
	gmcs_process_stats "$server_pid" >"$work/process_base"
	read -r rss_base _ <"$work/process_base" || true
	goroutines_base=$(gmcs_goroutines "$pprof" || true)

	rss_peak=${rss_base:-}
	goroutines_peak=${goroutines_base:-}
	declare -A peak
	for f in $fields; do peak[$f]=0; done
	probe_load() {
		local load_pid sampled_proc elapsed f v rss_now goroutines_now
		"$load_bin" -addr "$addr" -players "$players" -duration "$duration" "$@" >"$work/gmcsload.log" 2>&1 &
		load_pid=$!
		sampled_proc=0
		elapsed=0
		while kill -0 "$load_pid" 2>/dev/null; do
			sleep 1
			elapsed=$((elapsed + 1))
			json=$(gmcs_metrics_json "$pprof")
			while IFS='=' read -r k v; do
				case $k in
					M_*)
						f=${k#M_}
						if [[ "$f" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] && [[ "$v" =~ ^[0-9]+$ ]] && [[ -v "peak[$f]" ]]; then
							if [ "$v" -gt "${peak[$f]}" ]; then peak[$f]=$v; fi
						fi
						;;
				esac
			done < <(gmcs_metrics_vars "$json" $fields)
			if [ "$sampled_proc" -eq 0 ] && [ "$elapsed" -ge 2 ] && kill -0 "$load_pid" 2>/dev/null; then
				gmcs_process_stats "$server_pid" >"$work/process_peak" || true
				read -r rss_now _ <"$work/process_peak" || true
				goroutines_now=$(gmcs_goroutines "$pprof" || true)
				case $rss_now in ''|*[!0-9]*) ;; *) rss_peak=$(gmcs_max_value "$rss_peak" "$rss_now") ;; esac
				case $goroutines_now in ''|*[!0-9]*) ;; *) goroutines_peak=$(gmcs_max_value "$goroutines_peak" "$goroutines_now") ;; esac
				sampled_proc=1
			fi
		done
		wait "$load_pid" 2>/dev/null || true
	}
	# 阶段 1：静止登录，让中心 7×7 窗口铺满（记录 ChunkFill*）。
	probe_load -prefix LoadBotSpawn -move-interval 0 -command-interval 200ms -command /list
	cp "$work/gmcsload.log" "$work/gmcsload_spawn.log" 2>/dev/null || true
	# 阶段 2：直线疾跑移动，记录跨区块追平/空洞/待发队列。
	probe_load -prefix LoadBotMove -move-interval 0 -command-interval 1s -command "/tp LoadBotMove0 ~16 ~ ~"
	cp "$work/gmcsload.log" "$work/gmcsload_move.log" 2>/dev/null || true
	cp "$work/probe-metrics" "$work/metrics_last.json" 2>/dev/null || true
	ms() { awk -v v="${1:-0}" 'BEGIN { printf "%.3f", v/1000000 }'; }
	printf '%s\n' "$vd,$players,${rss_peak:-},${goroutines_peak:-},${peak[LoadedChunks]},${peak[ChunkQueue]},${peak[ChunkCacheSize]},${peak[ChunksSent]},$(ms "${peak[ChunkFillMaxNanos]}"),$(ms "${peak[ChunkStreamCatchUpMaxNanos]}"),${peak[ChunkStreamHolesMax]},${peak[ChunkStreamQueueMax]},$(ms "${peak[TickP99Nanos]}"),$(ms "${peak[MaxTickNanos]}")" >>"$csv"
	echo "    RSS ${rss_base:-?}->${rss_peak:-?}MiB goroutines ${goroutines_base:-?}->${goroutines_peak:-?} loadedMax=${peak[LoadedChunks]} queueMax=${peak[ChunkQueue]} cacheMax=${peak[ChunkCacheSize]} chunksSent=${peak[ChunksSent]} fill=$(ms "${peak[ChunkFillMaxNanos]}")ms catchup=$(ms "${peak[ChunkStreamCatchUpMaxNanos]}")ms holesMax=${peak[ChunkStreamHolesMax]} streamQueueMax=${peak[ChunkStreamQueueMax]}"
	kill -TERM "$server_pid" 2>/dev/null || true
	for _ in $(seq 1 20); do kill -0 "$server_pid" 2>/dev/null || break; sleep 1; done
	kill -KILL "$server_pid" 2>/dev/null || true
	wait "$server_pid" 2>/dev/null || true
	server_pid=""
done
echo "原始 CSV：$csv"
