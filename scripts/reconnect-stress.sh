#!/bin/bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# gmcs 重连压力脚本：重复用同一批用户名登录/断开，验证重复登录替换旧会话、
# 断开后会话与区块资源释放，并记录 RSS / goroutine / fd(句柄) / 实体计数
# 是否回到基线。
#
# 用法：
#   scripts/reconnect-stress.sh --pid <服务器PID> [选项]
#   scripts/reconnect-stress.sh --launch-config <配置文件> [选项]
#
# 例：
#   # 100 次连接：10 轮 × 10 个同名客户端，每轮在线 2s
#   scripts/reconnect-stress.sh --pid 12345 --connections 100 --players 10 --round-duration 2s
#
# 说明：
#   - 每轮使用相同的用户名前缀（默认 Reconnect），因此同一玩家会反复
#     “登录 → 替换旧会话 → 断开”，覆盖重复登录与断线清理路径；
#   - gmcsload 仅支持离线模式；真实客户端的重连视觉表现仍需人工验证；
#   - 默认判定线：连接数全部成功进入世界、结束后 Players=0、
#     goroutine 与 fd 相对基线不增长超过 --max-goroutine-delta /
#     --max-fd-delta。判定线可用参数调整，脚本会打印实际数字。
#
# 选项：
#   --connections <N>        总连接次数（默认 100）
#   --players <N>            每轮并发客户端数（默认 1）
#   --round-duration <时长>  每轮在线时长（默认 2s）
#   --round-sleep <秒>       两轮之间的间隔（默认 1）
#   --settle <秒>            最后一轮结束后等待再采末次样本（默认 35）
#   --pid <PID>              已运行的服务器进程；与 --launch-config 二选一
#   --launch-config <文件>   由本脚本启动服务器（结束后发送 TERM）
#   --server-bin <路径>      服务器可执行文件（默认 dist/gmcs）
#   --pprof <URL>            诊断端点基地址（默认 http://127.0.0.1:25566）
#   --addr <host:port>       gmcsload 连接地址（默认 127.0.0.1:25565）
#   --prefix <名称>          用户名前缀（默认 Reconnect）
#   --client-args <参数>     gmcsload 额外参数（默认随机漫游 100ms/包）
#   --load-bin <路径>        gmcsload 可执行文件（默认 dist/gmcsload）
#   --server-log <文件>      服务器日志文件；提供时扫描 error/panic
#   --max-goroutine-delta <N>  goroutine 相对基线允许增长（默认 4）
#   --max-fd-delta <N>         fd/句柄相对基线允许增长（默认 8）
#   --out <目录>             结果目录（默认 logs/reconnect-<UTC 时间戳>）
#   -h, --help               显示帮助
#
# 输出：<out>/rounds.csv、<out>/summary.txt、<out>/gmcsload.log、<out>/server.log
# 退出码：0 = 全部判定通过；1 = 有判定未通过或取不到指标。

set -eu

export PATH="${HOME}/tools-go/go/bin:${PATH}"
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root_dir=$(dirname -- "$script_dir")
cd "$root_dir"
# shellcheck source=scripts/lib/metrics.sh
. "$script_dir/lib/metrics.sh"

usage() {
	cat <<'EOF'
用法：scripts/reconnect-stress.sh --pid <服务器PID> [选项]
      scripts/reconnect-stress.sh --launch-config <配置文件> [选项]

常用：--connections 100 --players 10 --round-duration 2s --settle 35
EOF
}

connections=100
players=1
round_duration=2s
round_sleep=1
settle=35
pid=""
launch_config=""
server_bin=""
pprof=http://127.0.0.1:25566
addr=127.0.0.1:25565
prefix=Reconnect
client_args="-random-move -move-radius 32 -move-interval 100ms"
load_bin=""
server_log=""
max_goroutine_delta=4
max_fd_delta=8
out=""

while [ $# -gt 0 ]; do
	case $1 in
		--connections) connections=${2:?--connections 需要参数} && shift 2 ;;
		--players) players=${2:?--players 需要参数} && shift 2 ;;
		--round-duration) round_duration=${2:?--round-duration 需要参数} && shift 2 ;;
		--round-sleep) round_sleep=${2:?--round-sleep 需要参数} && shift 2 ;;
		--settle) settle=${2:?--settle 需要参数} && shift 2 ;;
		--pid) pid=${2:?--pid 需要参数} && shift 2 ;;
		--launch-config) launch_config=${2:?--launch-config 需要参数} && shift 2 ;;
		--server-bin) server_bin=${2:?--server-bin 需要参数} && shift 2 ;;
		--pprof) pprof=${2:?--pprof 需要参数} && shift 2 ;;
		--addr) addr=${2:?--addr 需要参数} && shift 2 ;;
		--prefix) prefix=${2:?--prefix 需要参数} && shift 2 ;;
		--client-args) client_args=${2:?--client-args 需要参数} && shift 2 ;;
		--load-bin) load_bin=${2:?--load-bin 需要参数} && shift 2 ;;
		--server-log) server_log=${2:?--server-log 需要参数} && shift 2 ;;
		--max-goroutine-delta) max_goroutine_delta=${2:?需要参数} && shift 2 ;;
		--max-fd-delta) max_fd_delta=${2:?需要参数} && shift 2 ;;
		--out) out=${2:?--out 需要参数} && shift 2 ;;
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

round_seconds=$(gmcs_duration_seconds "$round_duration") || {
	echo "错误：无法解析 --round-duration $round_duration" >&2
	exit 2
}
for pair in "connections:$connections" "players:$players" "round-sleep:$round_sleep" "settle:$settle"; do
	name=${pair%%:*}
	value=${pair#*:}
	case $value in
		'' | *[!0-9]*) echo "错误：--$name 必须为非负整数" >&2 && exit 2 ;;
	esac
done
[ "$players" -ge 1 ] || { echo "错误：--players 必须为正整数" >&2; exit 2; }
[ "$connections" -ge 1 ] || { echo "错误：--connections 必须为正整数" >&2; exit 2; }

if [ -z "$pid" ] && [ -z "$launch_config" ]; then
	echo "错误：必须提供 --pid 或 --launch-config" >&2
	exit 2
fi
if [ -n "$pid" ] && [ -n "$launch_config" ]; then
	echo "错误：--pid 与 --launch-config 只能二选一" >&2
	exit 2
fi

rounds=$(((connections + players - 1) / players))
if [ -z "$out" ]; then
	out="logs/reconnect-$(date -u +%Y%m%dT%H%M%SZ)"
fi
mkdir -p "$out"
csv="$out/rounds.csv"
summary="$out/summary.txt"
load_log="$out/gmcsload.log"

started_server=""
server_pid=""
cleanup() {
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
	server_log=${server_log:-$out/server.log}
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

if [ -z "$load_bin" ]; then
	load_bin="dist/gmcsload$(gmcs_exe_suffix)"
fi
gmcs_ensure_binary "$load_bin" ./cmd/gmcsload

reconnect_fields="Players LoadedChunks ChunkQueue TickP99Nanos Mobs"
gmcs_sample() { # 并行采样一次，结果写入 S_rss/S_goroutines/S_fd 与 M_<Field>
	gmcs_sample_probe "$server_pid" "$pprof" "$out"
	gmcs_parse_sample "$out" $reconnect_fields
}

gmcs_sample
base_rss=$S_rss
base_goroutines=$S_goroutines
base_fd=$S_fd
base_players=${M_Players:-}
echo "==> 基线：rss=${base_rss:-?}MiB goroutines=${base_goroutines:-?} fd=${base_fd:-?} players=${base_players:-?}"

printf '%s\n' "round,connections,joined,failed,rss_mib,goroutines,fd,players,loaded_chunks,chunk_queue,tick_p99_ms" >"$csv"
: >"$load_log"

total_joined=0
total_failed=0
peak_goroutines=$base_goroutines
peak_fd=$base_fd
peak_rss=$base_rss
failed_rounds=0
done_connections=0

for round in $(seq 1 "$rounds"); do
	connections_in_round=$players
	if [ $((done_connections + connections_in_round)) -gt "$connections" ]; then
		connections_in_round=$((connections - done_connections))
	fi
	done_connections=$((done_connections + connections_in_round))
	echo "==> 第 $round/$rounds 轮：$connections_in_round 个客户端（累计 $done_connections/$connections）"
	echo "--- 第 $round 轮（$connections_in_round 个客户端）" >>"$load_log"
	round_output=$(
		# shellcheck disable=SC2086
		"$load_bin" -addr "$addr" -players "$connections_in_round" -prefix "$prefix" \
			-duration "${round_seconds}s" $client_args 2>&1
	) || true
	printf '%s\n' "$round_output" >>"$load_log"

	joined=$(printf '%s\n' "$round_output" |
		sed -n 's/.*成功进入世界 \([0-9][0-9]*\)，失败 \([0-9][0-9]*\).*/\1/p' | tail -n1)
	failed=$(printf '%s\n' "$round_output" |
		sed -n 's/.*成功进入世界 \([0-9][0-9]*\)，失败 \([0-9][0-9]*\).*/\2/p' | tail -n1)
	joined=${joined:-0}
	failed=${failed:-0}
	if [ "$joined" -lt "$connections_in_round" ]; then
		failed_rounds=$((failed_rounds + 1))
	fi
	total_joined=$((total_joined + joined))
	total_failed=$((total_failed + failed))

	sleep "$round_sleep"
	gmcs_sample
	rss=$S_rss
	goroutines=$S_goroutines
	fd=$S_fd
	players_now=${M_Players:-}
	loaded=${M_LoadedChunks:-}
	queue=${M_ChunkQueue:-}
	p99=$(gmcs_ns_to_ms "${M_TickP99Nanos:-}")
	printf '%s\n' "$round,$done_connections,$joined,$failed,$rss,$goroutines,$fd,$players_now,$loaded,$queue,$p99" >>"$csv"
	printf '[reconnect] round=%s conns=%s joined=%s failed=%s rss=%sMiB goroutines=%s fd=%s players=%s chunks=%s queue=%s\n' \
		"$round" "$done_connections" "$joined" "$failed" "${rss:-?}" "${goroutines:-?}" "${fd:-?}" \
		"${players_now:-?}" "${loaded:-?}" "${queue:-?}"
	peak_goroutines=$(gmcs_max_value "$peak_goroutines" "$goroutines")
	peak_fd=$(gmcs_max_value "$peak_fd" "$fd")
	peak_rss=$(gmcs_max_value "$peak_rss" "$rss")
done

if [ "$settle" -gt 0 ]; then
	echo "==> 等待 ${settle}s 让会话与区块释放完成，再采末次样本"
	sleep "$settle"
fi
gmcs_sample
final_rss=$S_rss
final_goroutines=$S_goroutines
final_fd=$S_fd
final_players=${M_Players:-}
final_loaded=${M_LoadedChunks:-}
final_queue=${M_ChunkQueue:-}
peak_goroutines=$(gmcs_max_value "$peak_goroutines" "$final_goroutines")
peak_fd=$(gmcs_max_value "$peak_fd" "$final_fd")
peak_rss=$(gmcs_max_value "$peak_rss" "$final_rss")

goroutine_delta=""
[ -n "$base_goroutines" ] && [ -n "$final_goroutines" ] &&
	goroutine_delta=$((final_goroutines - base_goroutines))
fd_delta=""
[ -n "$base_fd" ] && [ -n "$final_fd" ] && fd_delta=$((final_fd - base_fd))
rss_delta=""
[ -n "$base_rss" ] && [ -n "$final_rss" ] && rss_delta=$((final_rss - base_rss))

failures=0
verdict=""
check() { # <描述> <0=通过>
	if [ "$2" -eq 0 ]; then
		verdict="${verdict}通过：$1"$'\n'
	else
		verdict="${verdict}未通过：$1"$'\n'
		failures=$((failures + 1))
	fi
}
[ "$total_joined" -eq "$connections" ] && ok=0 || ok=1
check "成功进入世界 $total_joined/$connections 次（失败 $total_failed）" "$ok"
if [ -n "$final_players" ]; then
	[ "$final_players" -eq 0 ] && ok=0 || ok=1
	check "空闲 ${settle}s 后服务器 Players=$final_players（期望 0，会话已清理）" "$ok"
else
	verdict="${verdict}未判定：末次 Players（没有采到指标）"$'\n'
fi
if [ -n "$goroutine_delta" ]; then
	[ "$goroutine_delta" -le "$max_goroutine_delta" ] && ok=0 || ok=1
	check "goroutine 基线 ${base_goroutines} → 末次 ${final_goroutines}（Δ ${goroutine_delta}，上限 ${max_goroutine_delta}）" "$ok"
else
	verdict="${verdict}未判定：goroutine 变化（没有采到指标）"$'\n'
fi
if [ -n "$fd_delta" ]; then
	[ "$fd_delta" -le "$max_fd_delta" ] && ok=0 || ok=1
	check "fd/句柄 基线 ${base_fd} → 末次 ${final_fd}（Δ ${fd_delta}，上限 ${max_fd_delta}）" "$ok"
else
	verdict="${verdict}未判定：fd 变化（没有采到指标）"$'\n'
fi

log_errors=""
if [ -n "$server_log" ] && [ -f "$server_log" ]; then
	log_errors=$(grep -c -E '"level":"(ERROR|error)"|panic:|level=ERROR' "$server_log" 2>/dev/null || true)
	log_errors=${log_errors:-0}
	[ "$log_errors" -eq 0 ] && ok=0 || ok=1
	check "服务器日志 $server_log 中 error/panic 行数=${log_errors}（期望 0）" "$ok"
else
	verdict="${verdict}未判定：服务器日志错误扫描（未提供 --server-log 或不存在的文件）"$'\n'
fi

cat >"$summary" <<EOF
# gmcs 重连压力摘要

时间（UTC）：$(date -u +%Y-%m-%dT%H:%M:%SZ)
主机：$(uname -srm 2>/dev/null || echo unknown)
CPU：$(gmcs_cpu_model)
Go：$(go version 2>/dev/null || echo unknown)
提交：$(git rev-parse --short HEAD 2>/dev/null || echo unknown) （工作区 $(git status --porcelain 2>/dev/null | wc -l | tr -d ' ') 个改动）
服务器 PID：${server_pid}
诊断端点：${pprof}
连接计划：${connections} 次（${rounds} 轮 × 最多 ${players} 个客户端，每轮在线 ${round_duration}，轮间隔 ${round_sleep}s）
末次采样前空闲：${settle}s
用户名前缀：${prefix}（同一批名字重复登录，覆盖重复登录替换旧会话）
CSV：rounds.csv

## 观测值

| 指标 | 基线 | 峰值 | 末次 |
| --- | ---: | ---: | ---: |
| RSS (MiB) | ${base_rss:-?} | ${peak_rss:-?} | ${final_rss:-?} |
| goroutine | ${base_goroutines:-?} | ${peak_goroutines:-?} | ${final_goroutines:-?} |
| fd/句柄 | ${base_fd:-?} | ${peak_fd:-?} | ${final_fd:-?} |
| Players | ${base_players:-?} | - | ${final_players:-?} |
| LoadedChunks | - | - | ${final_loaded:-?} |
| ChunkQueue | - | - | ${final_queue:-?} |

- 连接：成功进入世界 ${total_joined}/${connections}，失败 ${total_failed}，未达标的轮次 ${failed_rounds}
- RSS 基线 → 末次：${rss_delta:-?} MiB
- 每轮明细见 rounds.csv；gmcsload 原始输出见 gmcsload.log

## 判定

${verdict}
## 记录模板（可粘贴到 docs/TODO.md P0-3）

\`\`\`text
commit <sha>，<机器/CPU>，Go <version>，重连 <N> 次（<轮> 轮 × <客户端>，每轮 <时长>）
成功进入世界 <joined>/<N>，失败 <failed>；空闲 <settle>s 后 Players=<N>，
goroutine <base>→<peak>→<final>，fd <base>→<peak>→<final>，RSS <base>→<peak>→<final> MiB，
服务器日志 error/panic <N> 行。原始产物：<out>/rounds.csv、<out>/summary.txt
\`\`\`
EOF

echo
echo "==> 摘要：$summary"
sed -n '/^## 观测值/,/^## 记录模板/p' "$summary"
if [ "$failures" -gt 0 ]; then
	echo "错误：$failures 项判定未通过（见 $summary）" >&2
	exit 1
fi
exit 0
