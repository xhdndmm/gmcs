#!/usr/bin/env bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# 低/中/高三档内存模式 × 1c1g / 4c4g / full 环境 × 10/50/500 玩家的
# loopback 性能矩阵采样脚本。每个场景使用全新世界、独立服务器进程与
# 真实 gmcsload 客户端；CPU/内存环境用 GOMAXPROCS 与 memory_limit_mib
# 模拟（不是真实虚拟机/cgroup），因此结果只用于同机横向对比。
# 所有 loopback 客户端共享 127.0.0.1，脚本在每个场景显式关闭连接阶段单 IP
# 限流与预认证配额（connection_rate_limit.enabled=false），以覆盖满员进入压力；
# 生产默认配置仍保持限流开启。
#
# 用法：
#   scripts/perf-matrix.sh [--out logs/perf-matrix]
#                          [--envs "1c1g 4c4g full"]
#                          [--modes "low mid high"]
#                          [--players "10 50 500"]
#                          [--duration 60s] [--duration-500 90s]
#                          [--addr 127.0.0.1:25600] [--pprof 127.0.0.1:6061]
#                          [--server-bin dist/gmcs] [--load-bin dist/gmcsload]
#
# 输出：<out>/matrix.csv 以及每个场景的 server.log / gmcsload.log /
# metrics_last.json / samples.csv。
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root_dir=$(dirname -- "$script_dir")
cd "$root_dir"

out="logs/perf-matrix-$(date -u +%Y%m%dT%H%M%SZ)"
envs="1c1g 4c4g full"
modes="low mid high"
players_list="10 50 500"
duration=60s
duration500=90s
addr=127.0.0.1:25600
pprof_cfg=127.0.0.1:6061
server_bin="dist/gmcs"
load_bin="dist/gmcsload"
while [ $# -gt 0 ]; do
	case $1 in
		--out) out=${2:?--out 需要参数} && shift 2 ;;
		--envs) envs=${2:?--envs 需要参数} && shift 2 ;;
		--modes) modes=${2:?--modes 需要参数} && shift 2 ;;
		--players) players_list=${2:?--players 需要参数} && shift 2 ;;
		--duration) duration=${2:?--duration 需要参数} && shift 2 ;;
		--duration-500) duration500=${2:?--duration-500 需要参数} && shift 2 ;;
		--addr) addr=${2:?--addr 需要参数} && shift 2 ;;
		--pprof) pprof_cfg=${2:?--pprof 需要参数} && shift 2 ;;
		--server-bin) server_bin=${2:?--server-bin 需要参数} && shift 2 ;;
		--load-bin) load_bin=${2:?--load-bin 需要参数} && shift 2 ;;
		-h | --help) sed -n '2,24p' "$0" && exit 0 ;;
		*) echo "未知选项：$1" >&2; exit 2 ;;
	esac
done
mkdir -p "$out"
pprof="http://$pprof_cfg"

if [ ! -x "$server_bin" ]; then
	echo "==> 构建 $server_bin"
	go build -o "$server_bin" ./cmd/gmcs
fi
if [ ! -x "$load_bin" ]; then
	echo "==> 构建 $load_bin"
	go build -o "$load_bin" ./cmd/gmcsload
fi

csv="$out/matrix.csv"
printf '%s\n' "env,mode,players,duration_s,join_ok,join_failed,join_p95_ms,tick_p50_ms,tick_p95_ms,tick_p99_ms,max_tick_ms,tick_overruns,peak_rss_mib,peak_cpu_pct,avg_cpu_pct,peak_loaded_chunks,peak_players,chunks_sent,chunk_fill_max_ms" >"$csv"

clk=$(getconf CLK_TCK)
server_pid=""
cleanup() {
	if [ -n "$server_pid" ]; then
		kill -TERM "$server_pid" 2>/dev/null || true
		for _ in $(seq 1 20); do kill -0 "$server_pid" 2>/dev/null || break; sleep 0.5; done
		kill -KILL "$server_pid" 2>/dev/null || true
		wait "$server_pid" 2>/dev/null || true
		server_pid=""
	fi
}
trap cleanup EXIT INT TERM

cpu_ticks() {
	awk '{print $14+$15}' "/proc/$1/stat" 2>/dev/null || echo 0
}
rss_mib() {
	awk '/^VmRSS:/ {printf "%d", $2/1024}' "/proc/$1/status" 2>/dev/null || echo 0
}
metrics_get() {
	curl -fsS --max-time 5 "$pprof/debug/metrics" 2>/dev/null || true
}

run_one() {
	env_name=$1 mode=$2 players=$3
	if [ "$players" = "500" ]; then dur=$duration500; ramp=10ms; else dur=$duration; ramp=20ms; fi
	if [ "$players" = "10" ]; then ramp=100ms; fi
	dur_s=${dur%s}
	work="$out/${env_name}_${mode}_${players}"
	rm -rf "$work"
	mkdir -p "$work"
	world_dir="$work/world"
	cfg="$work/gmcs.json"
	case "$env_name" in
		1c1g)
			gmp=1
			limit=1024
			;;
		4c4g)
			gmp=4
			limit=4096
			;;
		full)
			gmp=20
			limit=0
			;;
		*)
			echo "未知环境：$env_name" >&2
			return 2
			;;
	esac
	cat >"$cfg" <<JSON
{
  "listen_address": "$addr",
  "pprof_address": "$pprof_cfg",
  "world_dir": "$world_dir",
  "view_distance": 10,
  "max_players": 600,
  "max_connections": 1024,
  "max_mobs": 0,
  "spawn_monsters": false,
  "connection_rate_limit": {
    "enabled": false,
    "handshake_burst": 120,
    "handshake_per_sec": 60,
    "login_burst": 30,
    "login_per_sec": 15,
    "max_pre_auth_per_ip": 0
  },
  "online_mode": false,
  "game_mode": "creative",
  "difficulty": "peaceful",
  "world_seed": 4321,
  "memory_mode": "$mode",
  "memory_limit_mib": $limit,
  "autosave_seconds": 600,
  "log_file": "",
  "audit_log_file": ""
}
JSON
	echo "==> [$env_name/$mode/${players}p] GOMAXPROCS=$gmp memory_limit_mib=$limit duration=$dur"
	GOMAXPROCS=$gmp "$server_bin" -config "$cfg" >"$work/server.log" 2>&1 &
	server_pid=$!
	wait_until=$((SECONDS + 120))
	while [ -z "$(metrics_get)" ]; do
		if ! kill -0 "$server_pid" 2>/dev/null; then
			echo "服务端退出，日志见 $work/server.log" >&2
			tail -n 20 "$work/server.log" >&2
			server_pid=""
			return 1
		fi
		if [ "$SECONDS" -ge "$wait_until" ]; then
			echo "等待指标端点超时" >&2
			return 1
		fi
		sleep 0.5
	done

	"$load_bin" -addr "$addr" -players "$players" -duration "$dur" -ramp "$ramp" \
		-move-interval 50ms -random-move -move-radius 256 -speed 5.6 \
		>"$work/gmcsload.log" 2>&1 &
	load_pid=$!

	samples="$work/samples.csv"
	printf '%s\n' "t,rss_mib,cpu_pct,tick_p50_ns,tick_p95_ns,tick_p99_ns,max_tick_ns,overruns,players,loaded_chunks,chunks_sent,chunk_fill_max_ns" >"$samples"
	prev_ticks=$(cpu_ticks "$server_pid")
	prev_time=$(date +%s.%N)
	peak_rss=0
	peak_cpu=0
	cpu_sum=0
	cpu_n=0
	peak_p99=0
	peak_p95=0
	peak_p50=0
	max_tick=0
	overruns=0
	peak_players=0
	peak_loaded=0
	chunks_sent=0
	fill_max=0
	t0=$(date +%s)
	while kill -0 "$load_pid" 2>/dev/null; do
		sleep 1
		now=$(date +%s.%N)
		ticks=$(cpu_ticks "$server_pid" || echo "$prev_ticks")
		rss=$(rss_mib "$server_pid" || echo 0)
		cpu=$(awk -v a="$ticks" -v b="$prev_ticks" -v t="$now" -v p="$prev_time" -v clk="$clk" \
			'BEGIN { d=(a-b)/clk; dt=t-p; if (dt<=0) dt=1; printf "%.1f", 100*d/dt }')
		prev_ticks=$ticks
		prev_time=$now
		json=$(metrics_get)
		line=$(printf '%s' "$json" | python3 -c '
import json,sys
try:
    d=json.load(sys.stdin)
except Exception:
    print("0 0 0 0 0 0 0 0 0 0"); raise SystemExit
keys=["TickP50Nanos","TickP95Nanos","TickP99Nanos","MaxTickNanos","TickOverruns","Players","LoadedChunks","ChunksSent","ChunkFillMaxNanos"]
print(" ".join(str(int(d.get(k,0))) for k in keys))
' 2>/dev/null || echo "0 0 0 0 0 0 0 0 0")
		set -- $line
		p50=$1 p95=$2 p99=$3 mxt=$4 ovr=$5 pl=$6 lc=$7 cs=$8 fm=$9
		case "$rss" in ''|*[!0-9]*) rss=0 ;; esac
		if [ "$rss" -gt "$peak_rss" ]; then peak_rss=$rss; fi
		peak_cpu=$(awk -v a="$peak_cpu" -v b="$cpu" 'BEGIN { print (b>a)?b:a }')
		cpu_sum=$(awk -v a="$cpu_sum" -v b="$cpu" 'BEGIN { print a+b }')
		cpu_n=$((cpu_n + 1))
		if [ "$p99" -gt "$peak_p99" ]; then peak_p99=$p99; fi
		if [ "$p95" -gt "$peak_p95" ]; then peak_p95=$p95; fi
		if [ "$p50" -gt "$peak_p50" ]; then peak_p50=$p50; fi
		if [ "$mxt" -gt "$max_tick" ]; then max_tick=$mxt; fi
		if [ "$ovr" -gt "$overruns" ]; then overruns=$ovr; fi
		if [ "$pl" -gt "$peak_players" ]; then peak_players=$pl; fi
		if [ "$lc" -gt "$peak_loaded" ]; then peak_loaded=$lc; fi
		if [ "$cs" -gt "$chunks_sent" ]; then chunks_sent=$cs; fi
		if [ "$fm" -gt "$fill_max" ]; then fill_max=$fm; fi
		printf '%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n' \
			"$(( $(date +%s) - t0 ))" "$rss" "$cpu" "$p50" "$p95" "$p99" "$mxt" "$ovr" "$pl" "$lc" "$cs" "$fm" >>"$samples"
	done
	wait "$load_pid" 2>/dev/null || true
	# 再取一次最终指标并落盘
	metrics_get >"$work/metrics_last.json" 2>/dev/null || true
	line=$(python3 -c '
import json,sys
try:
    d=json.load(open(sys.argv[1]))
except Exception:
    print("0 0 0 0 0 0 0 0 0"); raise SystemExit
keys=["TickP50Nanos","TickP95Nanos","TickP99Nanos","MaxTickNanos","TickOverruns","Players","LoadedChunks","ChunksSent","ChunkFillMaxNanos"]
print(" ".join(str(int(d.get(k,0))) for k in keys))
' "$work/metrics_last.json" 2>/dev/null || echo "0 0 0 0 0 0 0 0 0")
	set -- $line
	[ "$3" -gt "$peak_p99" ] && peak_p99=$3
	[ "$4" -gt "$max_tick" ] && max_tick=$4
	[ "$5" -gt "$overruns" ] && overruns=$5

	ok=$(sed -n 's/.*成功进入世界 \([0-9]*\)，失败 \([0-9]*\).*/\1/p' "$work/gmcsload.log" | tail -n1)
	fail=$(sed -n 's/.*成功进入世界 \([0-9]*\)，失败 \([0-9]*\).*/\2/p' "$work/gmcsload.log" | tail -n1)
	p95join_ms=$(sed -n 's/.*进入世界耗时：.*p95 \([^，]*\)，.*/\1/p' "$work/gmcsload.log" | tail -n1)
	[ -n "$ok" ] || ok=0
	[ -n "$fail" ] || fail=$players
	avg_cpu=$(awk -v s="$cpu_sum" -v n="$cpu_n" 'BEGIN { if (n<=0) n=1; printf "%.1f", s/n }')
	ms() { awk -v v="${1:-0}" 'BEGIN { printf "%.2f", v/1000000 }'; }
	printf '%s\n' "$env_name,$mode,$players,$dur_s,$ok,$fail,$p95join_ms,$(ms $peak_p50),$(ms $peak_p95),$(ms $peak_p99),$(ms $max_tick),$overruns,$peak_rss,$peak_cpu,$avg_cpu,$peak_loaded,$peak_players,$chunks_sent,$(ms $fill_max)" >>"$csv"
	echo "    join=$ok/$players p95join=$p95join_ms tickP50=$(ms $peak_p50) P95=$(ms $peak_p95) P99=$(ms $peak_p99) max=$(ms $max_tick) overruns=$overruns rss=${peak_rss}MiB cpu=${peak_cpu}%"
	kill -TERM "$server_pid" 2>/dev/null || true
	for _ in $(seq 1 20); do kill -0 "$server_pid" 2>/dev/null || break; sleep 0.5; done
	kill -KILL "$server_pid" 2>/dev/null || true
	wait "$server_pid" 2>/dev/null || true
	server_pid=""
}

for env_name in $envs; do
	for mode in $modes; do
		for players in $players_list; do
			run_one "$env_name" "$mode" "$players" || true
		done
	done
done

echo "矩阵 CSV：$csv"
