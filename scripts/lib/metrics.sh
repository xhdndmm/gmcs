#!/bin/bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# gmcs 运行期采样函数，被 scripts/soak.sh 与 scripts/reconnect-stress.sh
# `source` 使用。全部是只读操作：读取 /proc（Linux）、PowerShell 进程计数
# （Windows）以及服务器的 /debug/metrics、/debug/pprof/goroutine 端点，
# 不修改服务器状态，也不向服务器发送游戏数据。
#
# 约定：
#   - 指标取不到时输出空串而不是 0，调用方据此区分“真实为 0”与“没有采到”，
#     避免把缺失数据写成通过；
#   - Windows 上进程启动开销很大（实测 PowerShell ≈2s、curl ≈1s），因此每个
#     采样周期只做固定几次外部调用，量大的字段用一次 awk 解析，不要在循环里
#     逐字段 fork。

# gmcs_exe_suffix 返回当前平台可执行文件后缀（windows 为 .exe，其余为空）。
gmcs_exe_suffix() {
	case $(go env GOOS 2>/dev/null || echo unknown) in
		windows) printf '.exe' ;;
		*) printf '' ;;
	esac
}

# gmcs_duration_seconds <60s|2h|90|1m30s> 把时长转换为秒数；非法输入返回 1。
gmcs_duration_seconds() {
	local rest=$1 total=0 num unit
	[ -n "$rest" ] || return 1
	while [ -n "$rest" ]; do
		case $rest in
			[0-9]*) ;;
			*) return 1 ;;
		esac
		num=${rest%%[!0-9]*}
		rest=${rest#"$num"}
		case $rest in
			h*) unit=3600 && rest=${rest#h} ;;
			m*) unit=60 && rest=${rest#m} ;;
			s*) unit=1 && rest=${rest#s} ;;
			*) unit=1 ;;
		esac
		total=$((total + num * unit))
	done
	[ "$total" -gt 0 ] || return 1
	printf '%s' "$total"
}

# gmcs_pprof_get <pprof-base> <path> 取诊断端点正文；失败时输出空串。
gmcs_pprof_get() {
	curl -fsS --max-time 5 "$1$2" 2>/dev/null || true
}

# gmcs_metrics_json <pprof-base> 返回 /debug/metrics 的 JSON（单行）。
gmcs_metrics_json() {
	gmcs_pprof_get "$1" "/debug/metrics"
}

# gmcs_metrics_vars <json> <Field...> 用一次 awk 把整数字段解析成
# `M_<Field>=<value>` 赋值语句，调用方 eval 后即可用 M_Ticks 等变量。
# 缺失字段不输出赋值，调用方需要在 eval 前清除上一轮的值。
gmcs_metrics_vars() {
	local json=$1 f safe_fields=""
	shift
	for f in "$@"; do
		if [[ "$f" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
			safe_fields="${safe_fields:+$safe_fields }$f"
		fi
	done
	[ -n "$safe_fields" ] || return 0
	printf '%s' "$json" | awk -v fields="$safe_fields" '
		BEGIN { n = split(fields, f, " ") }
		{
			for (i = 1; i <= n; i++) {
				if (match($0, "\"" f[i] "\":-?[0-9]+")) {
					v = substr($0, RSTART, RLENGTH)
					sub(/.*:/, "", v)
					printf "M_%s=%s\n", f[i], v
				}
			}
		}'
}

# gmcs_sample_probe <pid> <pprof-base> <工作目录>
# 并行采集三类指标，避免串行累加进程启动开销（Windows 上 curl 约 1s、
# PowerShell 约 2s，串行会明显拖长采样周期）。结果写入工作目录下的
# probe-stats / probe-metrics / probe-goroutines 三个文件。
gmcs_sample_probe() {
	local pid=$1 base=$2 dir=$3 stats_pid metrics_pid goroutines_pid
	gmcs_process_stats "$pid" >"$dir/probe-stats" &
	stats_pid=$!
	gmcs_pprof_get "$base" "/debug/metrics" >"$dir/probe-metrics" &
	metrics_pid=$!
	gmcs_pprof_get "$base" "/debug/pprof/goroutine?debug=1" >"$dir/probe-goroutines" &
	goroutines_pid=$!
	wait "$stats_pid" "$metrics_pid" "$goroutines_pid" || true
}

# gmcs_parse_sample <工作目录> <Field...> 解析 gmcs_sample_probe 的结果，
# 设置 S_rss / S_fd / S_goroutines 与 M_<Field> 变量（缺失则保留空值）。
gmcs_parse_sample() {
	local dir=$1
	shift
	local stats json header total field k v allowed=" "
	stats=$(cat "$dir/probe-stats" 2>/dev/null)
	S_rss=${stats%% *}
	S_fd=${stats##* }
	header=$(head -n1 "$dir/probe-goroutines" 2>/dev/null)
	total=""
	case $header in
		*"total "*) total=${header##*total } ;;
	esac
	S_goroutines=""
	case $total in
		'' | *[!0-9]*) ;;
		*) S_goroutines=$total ;;
	esac
	json=$(cat "$dir/probe-metrics" 2>/dev/null)
	S_metrics_json=$json
	for field in "$@"; do
		if [[ "$field" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
			unset "M_$field"
			allowed="${allowed}${field} "
		fi
	done
	while IFS='=' read -r k v; do
		if [[ "$k" =~ ^M_([A-Za-z_][A-Za-z0-9_]*)$ ]]; then
			field=${BASH_REMATCH[1]}
			if [[ "$v" =~ ^-?[0-9]+$ ]]; then
				case $allowed in
					*" $field "*) printf -v "$k" '%s' "$v" ;;
				esac
			fi
		fi
	done < <(gmcs_metrics_vars "$json" "$@")
}

# gmcs_goroutines <pprof-base> 从 goroutine profile 首行取 goroutine 总数。
# 解析用 bash 内建字符串操作，避免为每个样本多 fork 一个 sed。
gmcs_goroutines() {
	local header total
	header=$(gmcs_pprof_get "$1" "/debug/pprof/goroutine?debug=1" | head -n1)
	case $header in
		*"total "*) total=${header##*total } ;;
		*) return 0 ;;
	esac
	case $total in
		'' | *[!0-9]*) return 0 ;;
	esac
	printf '%s' "$total"
}

# gmcs_native_pid <pid> 把 MSYS/Git Bash 的 PID 映射成 Windows PID
# （/proc/<pid>/winpid）；非 MSYS 环境原样返回。
gmcs_native_pid() {
	local pid=$1 winpid=""
	if ! [[ "$pid" =~ ^[0-9]+$ ]]; then
		return 1
	fi
	if [ -r "/proc/$pid/winpid" ]; then
		winpid=$(tr -d '\r\n' <"/proc/$pid/winpid" 2>/dev/null)
	fi
	if ! [[ "$winpid" =~ ^[0-9]+$ ]]; then
		winpid=$pid
	fi
	printf '%s' "$winpid"
}

# gmcs_platform 归一化平台：linux / windows / other。
# 注意 Git Bash/MSYS 也有 /proc/<pid>/status 但没有 fd 条目，不能只看
# /proc 是否存在来判定平台。
gmcs_platform() {
	case $(uname -s 2>/dev/null) in
		Linux*) printf 'linux' ;;
		MINGW* | MSYS* | CYGWIN*) printf 'windows' ;;
		*) printf 'other' ;;
	esac
}

# gmcs_process_stats <pid> 输出 "<RSS MiB> <fd/句柄数>"，缺失字段为空。
# Linux 直接读 /proc；Windows 走一次 PowerShell（WorkingSet64 + HandleCount），
# 并把 MSYS PID 换成 Windows PID。Windows 句柄数含非文件句柄，口径与 Linux
# fd 不同，只能同平台前后对比。
gmcs_process_stats() {
	local pid=$1 rss="" fd="" out="" winpid=""
	if ! [[ "$pid" =~ ^[0-9]+$ ]]; then
		printf ' '
		return 1
	fi
	case $(gmcs_platform) in
		linux)
			if [ -r "/proc/$pid/status" ]; then
				rss=$(awk '/^VmRSS:/ {printf "%d", $2/1024}' "/proc/$pid/status" 2>/dev/null)
				fd=$(ls -1 "/proc/$pid/fd" 2>/dev/null | wc -l | tr -d ' ')
			fi
			;;
		windows)
			if command -v powershell >/dev/null 2>&1; then
				winpid=$(gmcs_native_pid "$pid") || winpid=""
				if [[ "$winpid" =~ ^[0-9]+$ ]]; then
					out=$(GMCS_WINPID="$winpid" powershell -NoProfile -Command \
						'$p = Get-Process -Id ([int]$env:GMCS_WINPID) -ErrorAction SilentlyContinue; if ($p) { [string][int]($p.WorkingSet64/1MB) + " " + [string]$p.HandleCount }' 2>/dev/null | tr -d '\r')
					# shellcheck disable=SC2086
					set -- $out
					rss=${1:-}
					fd=${2:-}
				fi
			fi
			;;
	esac
	case $rss in
		'' | *[!0-9]*) rss="" ;;
	esac
	case $fd in
		'' | *[!0-9]*) fd="" ;;
	esac
	printf '%s %s' "$rss" "$fd"
}

# gmcs_ns_to_ms <纳秒> 转为毫秒（两位小数）；输入为空或非数字时输出空串。
# 用 bash 内建 printf，避免每个样本多次 fork 外部 awk。
gmcs_ns_to_ms() {
	local ns=$1 ms frac
	case $ns in
		'' | *[!0-9]*) return 0 ;;
	esac
	ms=$((ns / 1000000))
	frac=$(((ns % 1000000) / 10000))
	printf '%d.%02d' "$ms" "$frac"
}

# gmcs_hundredths <整数或两位小数> 转为“百分之一”为单位的整数，
# 供 gmcs_max_value 做不依赖外部进程的比较。
gmcs_hundredths() {
	local value=$1 int frac
	case $value in
		*.*) int=${value%%.*} && frac=${value#*.} ;;
		*) int=$value && frac="" ;;
	esac
	case $int in
		'' | *[!0-9]*) return 1 ;;
	esac
	frac="${frac}00"
	frac=${frac:0:2}
	case $frac in
		'' | *[!0-9]*) return 1 ;;
	esac
	printf '%s' "$((int * 100 + 10#$frac))"
}

# gmcs_max_value <a> <b> 返回两者中较大的值（空值忽略）；都为空时输出空串。
gmcs_max_value() {
	local ai bi
	[ -n "$1" ] || {
		printf '%s' "$2"
		return 0
	}
	[ -n "$2" ] || {
		printf '%s' "$1"
		return 0
	}
	ai=$(gmcs_hundredths "$1") || {
		printf '%s' "$2"
		return 0
	}
	bi=$(gmcs_hundredths "$2") || {
		printf '%s' "$1"
		return 0
	}
	if [ "$ai" -ge "$bi" ]; then
		printf '%s' "$1"
	else
		printf '%s' "$2"
	fi
}

# gmcs_cpu_model 返回 CPU 型号，用于结果记录的可比性说明。
gmcs_cpu_model() {
	local model=""
	case $(gmcs_platform) in
		linux)
			if [ -r /proc/cpuinfo ]; then
				model=$(sed -n 's/^model name[[:space:]]*: //p' /proc/cpuinfo | head -n1)
			fi
			;;
		windows)
			if command -v powershell >/dev/null 2>&1; then
				model=$(powershell -NoProfile -Command \
					"(Get-CimInstance Win32_Processor).Name" 2>/dev/null | tr -d '\r' | head -n1)
			fi
			;;
	esac
	printf '%s' "$model"
}

# gmcs_ensure_binary <输出路径> <go 包> 在缺少可执行文件时构建一次。
gmcs_ensure_binary() {
	local out=$1 pkg=$2
	[ -x "$out" ] && return 0
	echo "==> 构建 $out（go build -o $out $pkg）" >&2
	go build -o "$out" "$pkg"
}
