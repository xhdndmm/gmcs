#!/bin/bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# gmcs soak 采样脚本：在可配置时长内周期性采集服务器 tick 延迟、RSS、
# goroutine、文件描述符/句柄、区块队列与实体数量，输出 CSV 与摘要，
# 用于长时稳定性观测（60s 烟测到 2h soak 使用同一入口）。
#
# 用法：
#   scripts/soak.sh --pid <服务器PID> [选项]
#   scripts/soak.sh --launch-config <配置文件> [选项]
#
# 例：
#   scripts/soak.sh --pid 12345 --duration 60s --players 4
#   scripts/soak.sh --launch-config logs/soak/gmcs.json --duration 2h \
#     --interval 15s --players 8 --load-args "-random-move -move-radius 512"
#
# 采样口径（全部是服务端侧数字，不代表真实客户端的渲染/可交互时间）：
#   tick P50/P95/P99、单帧最大耗时：/debug/metrics 的 TickP*Nanos/MaxTickNanos
#   RSS：Linux /proc/<pid>/status VmRSS；Windows WorkingSet64
#   goroutine：/debug/pprof/goroutine?debug=1 首行 total
#   fd：Linux /proc/<pid>/fd 条目数；Windows HandleCount（口径不同，只做同平台前后对比）
#   区块队列：/debug/metrics 的 ChunkQueue、PendingChunks、LoadedChunks、
#            ChunkFillMaxNanos、ChunkStreamCatchUpMaxNanos、ChunkStreamHolesMax
#   玩家/实体数：/debug/metrics 的 Players/Mobs/Items/XPOrbs/Vehicles/Hoppers
#
# 采样开销：Linux 每个样本只有几次 /proc 读取与 1 次 awk（<0.1s）；Windows
# 每个样本需要 2 次 curl + 1 次 PowerShell + 1 次 awk，实测约 4–5s，因此
# Windows 上 --interval 应明显大于该开销（建议 ≥10s），否则实际采样点数会
# 少于窗口/间隔的估算值。样本数总是写进 summary.txt。
#
# 选项：
#   --duration <时长>       采样窗口（默认 60s；支持 2h、90m、1h30m 等）
#   --interval <秒>         采样间隔（默认 10）
#   --pid <PID>             已运行的服务器进程；与 --launch-config 二选一
#   --launch-config <文件>  由本脚本启动服务器（结束后发送 TERM，不回滚世界数据）
#   --server-bin <路径>     --launch-config 使用的服务器可执行文件（默认 dist/gmcs）
#   --pprof <URL>           诊断端点基地址（默认 http://127.0.0.1:25566）
#   --addr <host:port>      gmcsload 连接地址（默认 127.0.0.1:25565）
#   --players <N>           压测客户端数（0 表示不启动 gmcsload，只做空载采样）
#   --load-args <参数>      gmcsload 的参数（默认随机漫游 100ms/包）
#   --load-bin <路径>       gmcsload 可执行文件（默认 dist/gmcsload，缺失时构建）
#   --label <名称>          结果目录标签（默认 soak）
#   --out <目录>            结果目录（默认 logs/<label>-<UTC 时间戳>）
#   --max-rss-growth-mib <N>  可选：首末 RSS 增长上限，超出记为“未通过”
#   --min-tps <N>           可选：采样窗口内推导 TPS 下限，低于记为“未通过”
#   -h, --help              显示帮助
#
# 输出：<out>/samples.csv、<out>/summary.txt、<out>/server.log（--launch-config 时）
# 退出码：0 = 采样完成且（未设阈值或阈值通过）；1 = 采不到指标或阈值未通过。

set -eu

export PATH="${HOME}/tools-go/go/bin:${PATH}"
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root_dir=$(dirname -- "$script_dir")
cd "$root_dir"
# shellcheck source=scripts/lib/metrics.sh
. "$script_dir/lib/metrics.sh"

usage() {
	cat <<'EOF'
用法：scripts/soak.sh --pid <服务器PID> [选项]
      scripts/soak.sh --launch-config <配置文件> [选项]

选项见脚本头部注释；常用：
  --duration 60s|2h   --interval 10   --players 4   --pprof http://127.0.0.1:25566
EOF
}

duration=60s
interval=10
pid=""
launch_config=""
server_bin=""
pprof=http://127.0.0.1:25566
addr=127.0.0.1:25565
players=4
load_args="-random-move -move-radius 256 -move-interval 100ms"
load_bin=""
label=soak
out=""
max_rss_growth=""
min_tps=""

while [ $# -gt 0 ]; do
	case $1 in
		--duration) duration=${2:?--duration 需要参数} && shift 2 ;;
		--interval) interval=${2:?--interval 需要参数} && shift 2 ;;
		--pid) pid=${2:?--pid 需要参数} && shift 2 ;;
		--launch-config) launch_config=${2:?--launch-config 需要参数} && shift 2 ;;
		--server-bin) server_bin=${2:?--server-bin 需要参数} && shift 2 ;;
		--pprof) pprof=${2:?--pprof 需要参数} && shift 2 ;;
		--addr) addr=${2:?--addr 需要参数} && shift 2 ;;
		--players) players=${2:?--players 需要参数} && shift 2 ;;
		--load-args) load_args=${2:?--load-args 需要参数} && shift 2 ;;
		--load-bin) load_bin=${2:?--load-bin 需要参数} && shift 2 ;;
		--label) label=${2:?--label 需要参数} && shift 2 ;;
		--out) out=${2:?--out 需要参数} && shift 2 ;;
		--max-rss-growth-mib) max_rss_growth=${2:?--max-rss-growth-mib 需要参数} && shift 2 ;;
		--min-tps) min_tps=${2:?--min-tps 需要参数} && shift 2 ;;
		-h | --help) usage && exit 0 ;;
		*)
			echo "错误：未知选项：$1" >&2
			usage >&2
			exit 2
			;;
	esac
done

case $pprof in
	http://* | https://*) ;;
	*) pprof="http://$pprof" ;;
esac
pprof=${pprof%/}

duration_s=$(gmcs_duration_seconds "$duration") || {
	echo "错误：无法解析 --duration $duration（示例：60s、90m、2h）" >&2
	exit 2
}
case $interval in
	'' | *[!0-9]*) echo "错误：--interval 必须为正整数秒" >&2 && exit 2 ;;
esac
[ "$interval" -ge 1 ] || { echo "错误：--interval 必须为正整数秒" >&2 && exit 2; }
case $players in
	'' | *[!0-9]*) echo "错误：--players 必须为 0 或正整数" >&2 && exit 2 ;;
esac

if [ -z "$pid" ] && [ -z "$launch_config" ]; then
	echo "错误：必须提供 --pid 或 --launch-config" >&2
	exit 2
fi
if [ -n "$pid" ] && [ -n "$launch_config" ]; then
	echo "错误：--pid 与 --launch-config 只能二选一" >&2
	exit 2
fi

if [ -z "$out" ]; then
	out="logs/soak-${label}-$(date -u +%Y%m%dT%H%M%SZ)"
fi
mkdir -p "$out"
csv="$out/samples.csv"
summary="$out/summary.txt"

started_server=""
server_pid=""
load_pid=""
cleanup() {
	if [ -n "$load_pid" ]; then
		kill -TERM "$load_pid" 2>/dev/null || true
		wait "$load_pid" 2>/dev/null || true
	fi
	if [ -n "$started_server" ]; then
		kill -TERM "$started_server" 2>/dev/null || true
		for _ in $(seq 1 20); do
			kill -0 "$started_server" 2>/dev/null || break
			sleep 1
		done
		kill -KILL "$started_server" 2>/dev/null || true
		wait "$started_server" 2>/dev/null || true
	fi
}
trap cleanup EXIT INT TERM

if [ -n "$launch_config" ]; then
	[ -f "$launch_config" ] || { echo "错误：找不到配置文件 $launch_config" >&2; exit 2; }
	if [ -z "$server_bin" ]; then
		server_bin="dist/gmcs$(gmcs_exe_suffix)"
	fi
	gmcs_ensure_binary "$server_bin" ./cmd/gmcs
	echo "==> 启动服务器：$server_bin -config $launch_config"
	"$server_bin" -config "$launch_config" >"$out/server.log" 2>&1 &
	started_server=$!
	server_pid=$started_server
	wait_until=$((SECONDS + 180))
	while [ -z "$(gmcs_metrics_json "$pprof")" ]; do
		if ! kill -0 "$server_pid" 2>/dev/null; then
			echo "错误：服务器进程已退出，日志见 $out/server.log" >&2
			tail -n 20 "$out/server.log" >&2 || true
			exit 1
		fi
		if [ "$SECONDS" -ge "$wait_until" ]; then
			echo "错误：180s 内 $pprof/debug/metrics 没有响应；请检查配置中的 pprof_address" >&2
			exit 1
		fi
		sleep 1
	done
else
	case $pid in
		'' | *[!0-9]*) echo "错误：--pid 必须为进程号" >&2 && exit 2 ;;
	esac
	kill -0 "$pid" 2>/dev/null || { echo "错误：进程 $pid 不存在" >&2; exit 2; }
	server_pid=$pid
	if [ -z "$(gmcs_metrics_json "$pprof")" ]; then
		echo "错误：无法从 $pprof/debug/metrics 取到指标；服务器需要在配置中启用 pprof_address" >&2
		exit 1
	fi
fi

if [ "$players" -gt 0 ]; then
	if [ -z "$load_bin" ]; then
		load_bin="dist/gmcsload$(gmcs_exe_suffix)"
	fi
	gmcs_ensure_binary "$load_bin" ./cmd/gmcsload
	echo "==> 启动负载：$load_bin -addr $addr -players $players -duration ${duration_s}s $load_args"
	# shellcheck disable=SC2086
	"$load_bin" -addr "$addr" -players "$players" -duration "${duration_s}s" \
		$load_args >"$out/gmcsload.log" 2>&1 &
	load_pid=$!
fi

soak_fields="Ticks TickP50Nanos TickP95Nanos TickP99Nanos MaxTickNanos TickOverruns \
Players Mobs Items XPOrbs Vehicles Hoppers LoadedChunks PendingChunks ChunkQueue \
ChunkCacheSize ChunksSent ChunkFillMaxNanos ChunkStreamCatchUpMaxNanos \
ChunkStreamHolesMax ChunkStreamQueueMax"

printf '%s\n' "elapsed_s,rss_mib,goroutines,fd,tick_p50_ms,tick_p95_ms,tick_p99_ms,max_tick_ms,tick_overruns,players,mobs,items,xp_orbs,vehicles,hoppers,loaded_chunks,pending_chunks,chunk_queue,chunk_cache_size,chunks_sent,chunk_fill_max_ms,chunk_catchup_max_ms,chunk_holes_max,chunk_stream_queue_max" >"$csv"

samples=0
sample_seconds=0
missing_metrics=0
missing_process=0
missing_goroutines=0
rss_first=""
rss_peak=""
rss_last=""
goroutines_first=""
goroutines_peak=""
goroutines_last=""
fd_first=""
fd_peak=""
fd_last=""
p99_peak=""
max_tick_peak=""
queue_peak=""
queue_last=""
loaded_peak=""
fill_max=""
catchup_max=""
holes_max=""
stream_queue_max=""
players_last=""
mobs_last=""
items_last=""
xp_last=""
vehicles_last=""
hoppers_last=""
overruns_first=""
overruns_last=""
ticks_first=""
ticks_last=""
chunks_first=""
chunks_last=""

sample_once() {
	local elapsed=$1 rss fd goroutines row p99 max_tick
	gmcs_sample_probe "$server_pid" "$pprof" "$out"
	gmcs_parse_sample "$out" $soak_fields
	[ -n "$S_metrics_json" ] || missing_metrics=$((missing_metrics + 1))
	rss=$S_rss
	fd=$S_fd
	goroutines=$S_goroutines
	[ -n "$rss$fd" ] || missing_process=$((missing_process + 1))
	[ -n "$goroutines" ] || missing_goroutines=$((missing_goroutines + 1))

	p99=$(gmcs_ns_to_ms "${M_TickP99Nanos:-}")
	max_tick=$(gmcs_ns_to_ms "${M_MaxTickNanos:-}")
	row="$elapsed,$rss,$goroutines,$fd"
	row="$row,$(gmcs_ns_to_ms "${M_TickP50Nanos:-}"),$(gmcs_ns_to_ms "${M_TickP95Nanos:-}"),$p99,$max_tick"
	row="$row,${M_TickOverruns:-},${M_Players:-},${M_Mobs:-},${M_Items:-},${M_XPOrbs:-},${M_Vehicles:-},${M_Hoppers:-}"
	row="$row,${M_LoadedChunks:-},${M_PendingChunks:-},${M_ChunkQueue:-},${M_ChunkCacheSize:-},${M_ChunksSent:-}"
	row="$row,$(gmcs_ns_to_ms "${M_ChunkFillMaxNanos:-}"),$(gmcs_ns_to_ms "${M_ChunkStreamCatchUpMaxNanos:-}")"
	row="$row,${M_ChunkStreamHolesMax:-},${M_ChunkStreamQueueMax:-}"
	printf '%s\n' "$row" >>"$csv"

	printf '[soak] t=%ss rss=%sMiB goroutines=%s fd=%s p99=%sms max_tick=%sms players=%s chunks=%s queue=%s\n' \
		"$elapsed" "${rss:-?}" "${goroutines:-?}" "${fd:-?}" "${p99:-?}" "${max_tick:-?}" \
		"${M_Players:-?}" "${M_LoadedChunks:-?}" "${M_ChunkQueue:-?}"

	samples=$((samples + 1))
	rss_first=${rss_first:-$rss}
	rss_last=${rss:-$rss_last}
	rss_peak=$(gmcs_max_value "$rss_peak" "$rss")
	goroutines_first=${goroutines_first:-$goroutines}
	goroutines_last=${goroutines:-$goroutines_last}
	goroutines_peak=$(gmcs_max_value "$goroutines_peak" "$goroutines")
	fd_first=${fd_first:-$fd}
	fd_last=${fd:-$fd_last}
	fd_peak=$(gmcs_max_value "$fd_peak" "$fd")
	p99_peak=$(gmcs_max_value "$p99_peak" "$p99")
	max_tick_peak=$(gmcs_max_value "$max_tick_peak" "$max_tick")
	queue_peak=$(gmcs_max_value "$queue_peak" "${M_ChunkQueue:-}")
	queue_last=${M_ChunkQueue:-$queue_last}
	loaded_peak=$(gmcs_max_value "$loaded_peak" "${M_LoadedChunks:-}")
	players_last=${M_Players:-$players_last}
	mobs_last=${M_Mobs:-$mobs_last}
	items_last=${M_Items:-$items_last}
	xp_last=${M_XPOrbs:-$xp_last}
	vehicles_last=${M_Vehicles:-$vehicles_last}
	hoppers_last=${M_Hoppers:-$hoppers_last}
	overruns_first=${overruns_first:-${M_TickOverruns:-}}
	overruns_last=${M_TickOverruns:-$overruns_last}
	ticks_first=${ticks_first:-${M_Ticks:-}}
	ticks_last=${M_Ticks:-$ticks_last}
	chunks_first=${chunks_first:-${M_ChunksSent:-}}
	chunks_last=${M_ChunksSent:-$chunks_last}
	fill_max=$(gmcs_max_value "$fill_max" "$(gmcs_ns_to_ms "${M_ChunkFillMaxNanos:-}")")
	catchup_max=$(gmcs_max_value "$catchup_max" "$(gmcs_ns_to_ms "${M_ChunkStreamCatchUpMaxNanos:-}")")
	holes_max=$(gmcs_max_value "$holes_max" "${M_ChunkStreamHolesMax:-}")
	stream_queue_max=$(gmcs_max_value "$stream_queue_max" "${M_ChunkStreamQueueMax:-}")
}

echo "==> 采样窗口 ${duration}（${duration_s}s），间隔 ${interval}s；CSV：$csv"
window_start=$SECONDS
deadline=$((window_start + duration_s))
sample_once 0
while :; do
	[ "$SECONDS" -ge "$deadline" ] && break
	sleep "$interval"
	sample_once $((SECONDS - window_start))
done
sample_seconds=$((SECONDS - window_start))

if [ "$missing_metrics" -ge "$samples" ]; then
	echo "错误：整个采样窗口都没有取到 /debug/metrics（$pprof）" >&2
	exit 1
fi

# TPS 用 tick 计数增量除以实际采样跨度（不是 --duration，采样本身有开销）。
elapsed_for_tps=$sample_seconds
[ "$elapsed_for_tps" -gt 0 ] || elapsed_for_tps=$duration_s
tps=""
if [ -n "$ticks_first" ] && [ -n "$ticks_last" ]; then
	tps=$(awk -v a="$ticks_first" -v b="$ticks_last" -v d="$elapsed_for_tps" \
		'BEGIN { printf "%.2f", (b-a)/d }')
fi
rss_growth=""
if [ -n "$rss_first" ] && [ -n "$rss_last" ]; then
	rss_growth=$((rss_last - rss_first))
fi
overruns_delta=""
if [ -n "$overruns_first" ] && [ -n "$overruns_last" ]; then
	overruns_delta=$((overruns_last - overruns_first))
fi

failures=0
verdict=""
judge() { # <描述> <0=通过>
	if [ "$2" -eq 0 ]; then
		verdict="${verdict}通过：$1"$'\n'
	else
		verdict="${verdict}未通过：$1"$'\n'
		failures=$((failures + 1))
	fi
}
if [ -n "$max_rss_growth" ]; then
	if [ -z "$rss_growth" ]; then
		verdict="${verdict}未判定：RSS 增长（没有采到 RSS）"$'\n'
	elif [ "$rss_growth" -le "$max_rss_growth" ]; then
		judge "RSS 首末增长 ${rss_growth} MiB <= ${max_rss_growth} MiB" 0
	else
		judge "RSS 首末增长 ${rss_growth} MiB <= ${max_rss_growth} MiB" 1
	fi
fi
if [ -n "$min_tps" ]; then
	if [ -z "$tps" ]; then
		verdict="${verdict}未判定：TPS（没有采到 Ticks）"$'\n'
	elif awk -v t="$tps" -v m="$min_tps" 'BEGIN { exit !(t+0 >= m+0) }'; then
		judge "推导 TPS ${tps} >= ${min_tps}（跨度 ${elapsed_for_tps}s）" 0
	else
		judge "推导 TPS ${tps} >= ${min_tps}（跨度 ${elapsed_for_tps}s）" 1
	fi
fi
if [ -z "$max_rss_growth" ] && [ -z "$min_tps" ]; then
	verdict="未设置阈值（--max-rss-growth-mib / --min-tps），本脚本只记录数据，不做通过/失败判定。"$'\n'
fi

cat >"$summary" <<EOF
# gmcs soak 采样摘要

标签：${label}
时间（UTC）：$(date -u +%Y-%m-%dT%H:%M:%SZ)
主机：$(uname -srm 2>/dev/null || echo unknown)
CPU：$(gmcs_cpu_model)
Go：$(go version 2>/dev/null || echo unknown)
提交：$(git rev-parse --short HEAD 2>/dev/null || echo unknown)（工作区 $(git status --porcelain 2>/dev/null | wc -l | tr -d ' ') 个改动）
服务器 PID：${server_pid}
诊断端点：${pprof}
采样窗口：${duration}（目标 ${duration_s}s，实际跨度 ${sample_seconds}s），间隔 ${interval}s，样本数 ${samples}
负载：players=${players} addr=${addr} args="${load_args}"
CSV：samples.csv

## 采样覆盖

指标缺失样本：metrics=${missing_metrics}、进程 RSS/fd=${missing_process}、goroutine=${missing_goroutines}（共 ${samples} 个样本）
goroutine 与 fd 依赖 pprof 端点，以及 Linux 的 /proc 或 Windows 的 PowerShell；
Windows 的 fd 实为 HandleCount，口径与 Linux fd 不同，只能同平台前后对比。
采样自身有开销（Windows 每样本数秒），实际跨度与样本数以上面两行为准。

## 观测值

| 指标 | 首值 | 峰值 | 末值 |
| --- | ---: | ---: | ---: |
| RSS (MiB) | ${rss_first:-?} | ${rss_peak:-?} | ${rss_last:-?} |
| goroutine | ${goroutines_first:-?} | ${goroutines_peak:-?} | ${goroutines_last:-?} |
| fd/句柄 | ${fd_first:-?} | ${fd_peak:-?} | ${fd_last:-?} |
| tick P99 (ms) | - | ${p99_peak:-?} | - |
| 单帧最大耗时 (ms) | - | ${max_tick_peak:-?} | - |
| ChunkQueue | - | ${queue_peak:-?} | ${queue_last:-?} |
| LoadedChunks | - | ${loaded_peak:-?} | - |

- RSS 首末增长：${rss_growth:-?} MiB
- 推导 TPS（(Ticks 末-首)/采样跨度）：${tps:-?}
- tick 超时次数（单帧 > 目标间隔）：${overruns_first:-?} → ${overruns_last:-?}（窗口内新增 ${overruns_delta:-?}）
- 累计发送区块：${chunks_first:-?} → ${chunks_last:-?}
- ChunkFillMax / ChunkStreamCatchUpMax / ChunkStreamHolesMax / ChunkStreamQueueMax：
  ${fill_max:-?} ms / ${catchup_max:-?} ms / ${holes_max:-?} / ${stream_queue_max:-?}
- 末次实体计数：玩家 ${players_last:-?}、生物 ${mobs_last:-?}、掉落物 ${items_last:-?}、
  经验球 ${xp_last:-?}、载具 ${vehicles_last:-?}、漏斗 ${hoppers_last:-?}

## 判定

${verdict}
## 记录模板（可粘贴到 docs/TODO.md 对应条目）

\`\`\`text
commit <sha>，<机器/CPU>，Go <version>，<时长> soak（players=<N>，interval=<N>s）
RSS <first>→<peak>→<last> MiB（增长 <N> MiB），goroutine <first>→<peak>→<last>，
fd <first>→<peak>→<last>，tick P99 峰值 <N> ms，单帧最大 <N> ms，
ChunkQueue 峰值 <N>，LoadedChunks 峰值 <N>，推导 TPS <N>
原始产物：<out>/samples.csv、<out>/summary.txt
\`\`\`
EOF

echo
echo "==> 摘要：$summary"
sed -n '/^## 观测值/,/^## 记录模板/p' "$summary"
if [ "$failures" -gt 0 ]; then
	echo "错误：$failures 项阈值未通过（见 $summary）" >&2
	exit 1
fi
exit 0
