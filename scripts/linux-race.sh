#!/bin/bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# Linux `-race` / 全量测试入口，并把结果按固定格式落盘，便于多人复核。
# 与 CI 使用同一套分组（scripts/test-groups.py + scripts/rerun-tests.py），
# 因此本地跑出的分组名与 CI job 一一对应。
#
# 用法：
#   scripts/linux-race.sh                     按分组矩阵跑全部 race（同 CI）
#   scripts/linux-race.sh --full              一次性 go test -race ./...
#   scripts/linux-race.sh --unit              同上分组矩阵，但不开 race
#   scripts/linux-race.sh --groups server/world,protocol
#                                             只跑指定分组（快速定向验证）
#
# 选项：
#   --full                    全仓单次 go test（-race 或 --unit 时不开 race）
#   --unit                    不开 race，只跑分组矩阵的普通单元测试
#   --groups <名,名>          只跑指定分组；分组名见 scripts/test-groups.py --list
#   --run <正则>              附加 -run 正则（配合 --full/--unit 定向到少量测试）
#   --packages <包列表>       --full 时指定包（默认 ./...）
#   --out <目录>              结果目录（默认 logs/race-<sha>-<UTC 时间戳>）
#   --timeout <时长>          单包测试超时（默认 20m，同 CI）
#   -h, --help                显示帮助
#
# 前置条件：Linux（race 需要 CGO 与 C 编译器）、可用的 go 工具链、python3。
# 本机不能跑 race 时脚本会先打印阻塞原因并退出 2，不会写出伪造结果。
#
# 输出（<out>/）：
#   header.txt     环境与提交信息（系统、CPU、Go、提交、工作区改动数）
#   summary.txt    每个分组的 结果/耗时/日志文件，末尾给出总计与判定
#   <group>.log    该分组的完整输出（rerun-tests.py 已写入 logs/test-json.log）
#
# 退出码：0 = 全部通过；1 = 有分组失败（含 DATA RACE）；2 = 环境不满足。

set -eu

export PATH="${HOME}/tools-go/go/bin:${PATH}"
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root_dir=$(dirname -- "$script_dir")
cd "$root_dir"
# shellcheck source=scripts/lib/metrics.sh
. "$script_dir/lib/metrics.sh"

usage() {
	cat <<'EOF'
用法：scripts/linux-race.sh [--full | --unit | --groups a,b] [选项]

默认按 CI 分组矩阵跑 go test -race（GOFLAGS=-race）。
--unit 只跑普通单元测试（不开 race），--full 单次跑全仓。
EOF
}

mode=groups-race
groups=""
run_regex=""
packages="./..."
out=""
test_timeout=20m

while [ $# -gt 0 ]; do
	case $1 in
		--full) mode=full && shift ;;
		--unit) mode=groups && shift ;;
		--groups) groups=${2:?--groups 需要参数} && mode=groups-race && shift 2 ;;
		--run) run_regex=${2:?--run 需要参数} && shift 2 ;;
		--packages) packages=${2:?--packages 需要参数} && shift 2 ;;
		--out) out=${2:?--out 需要参数} && shift 2 ;;
		--timeout) test_timeout=${2:?--timeout 需要参数} && shift 2 ;;
		-h | --help) usage && exit 0 ;;
		*)
			echo "错误：未知选项：$1" >&2
			usage >&2
			exit 2
			;;
	esac
done

# ---------- 环境检查：race 需要 Linux + CGO + C 编译器 ----------
go_os=$(go env GOOS)
go_arch=$(go env GOARCH)
cgo=$(go env CGO_ENABLED)
cc=$(go env CC)
blockers=""
if [ "$mode" != groups ]; then
	[ "$go_os" = linux ] ||
		blockers="${blockers}- 当前 GOOS=${go_os}（本项目的 race 门禁在 Linux 上执行；其他平台请用 --unit 或 scripts/test.sh --no-race）"$'\n'
	if [ "$cgo" = 0 ]; then
		blockers="${blockers}- CGO_ENABLED=0（-race 需要 cgo：设置 CGO_ENABLED=1 并提供 C 编译器）"$'\n'
	elif ! command -v "$cc" >/dev/null 2>&1; then
		blockers="${blockers}- 找不到 C 编译器 \"${cc}\"（-race 需要 gcc/clang）"$'\n'
	fi
fi
if [ -n "$blockers" ]; then
	echo "错误：当前环境不能满足本次运行：" >&2
	printf '%s' "$blockers" >&2
	echo "提示：在 Linux 机器上执行，或先用 scripts/linux-race.sh --unit 跑普通测试。" >&2
	exit 2
fi
python_bin=""
for candidate in python3 python; do
	if command -v "$candidate" >/dev/null 2>&1 && "$candidate" -c 'import sys' >/dev/null 2>&1; then
		python_bin=$candidate
		break
	fi
done
[ -n "$python_bin" ] || { echo "错误：未找到可用的 Python（分组与结果汇总依赖 scripts/*.py）" >&2; exit 2; }

if [ -z "$out" ]; then
	out="logs/race-$(git rev-parse --short HEAD 2>/dev/null || echo nogit)-$(date -u +%Y%m%dT%H%M%SZ)"
fi
mkdir -p "$out"

export TEST_TIMEOUT="$test_timeout"
if [ "$mode" = groups-race ] || [ "$mode" = full ]; then
	export GOFLAGS="-race ${GOFLAGS:-}"
fi

cat >"$out/header.txt" <<EOF
# gmcs 测试运行记录

时间（UTC）：$(date -u +%Y-%m-%dT%H:%M:%SZ)
模式：${mode}（GOFLAGS="${GOFLAGS:-}"）
主机：$(uname -srm 2>/dev/null || echo unknown)
CPU：$(gmcs_cpu_model)（nproc=$(nproc 2>/dev/null || echo unknown)）
Go：$(go version)
CGO_ENABLED：${cgo}，CC=${cc}
单包超时：${test_timeout}
提交：$(git rev-parse HEAD 2>/dev/null || echo nogit)
提交摘要：$(git log -1 --pretty=%s 2>/dev/null || echo nogit)
工作区改动：$(git status --porcelain 2>/dev/null | wc -l | tr -d ' ') 个文件
EOF
echo "==> 运行记录：$out/header.txt"

# CI 使用的分组矩阵（.github/workflows/ci.yml 的 race job）。
ci_groups="server-commands server-entities server-gameplay server-blocks server-world world-storage world-core vanilla-structures vanilla-features vanilla-terrain vanilla-data protocol cmd tools"
selected=""
if [ -n "$groups" ]; then
	selected=$(printf '%s' "$groups" | tr ',' ' ')
fi
[ -n "$selected" ] || selected=$ci_groups

group_command() { # <group> -> 打印该分组要执行的命令（不含 python 前缀）
	case $1 in
		server-commands) echo "--suite server --group commands" ;;
		server-entities) echo "--suite server --group entities" ;;
		server-gameplay) echo "--suite server --group gameplay" ;;
		server-blocks) echo "--suite server --group blocks" ;;
		server-world) echo "--suite server --group world" ;;
		world-storage) echo "--suite world --group storage" ;;
		world-core) echo "--suite world --group core" ;;
		vanilla-structures) echo "--suite vanilla --group structures" ;;
		vanilla-features) echo "--suite vanilla --group features" ;;
		vanilla-terrain) echo "--suite vanilla --group terrain" ;;
		vanilla-data) echo "--suite vanilla --group data" ;;
		protocol) echo "PACKAGES ./internal/protocol ./internal/registry" ;;
		cmd) echo "PACKAGES ./cmd/... ./internal/config ./internal/item ./internal/logging" ;;
		tools) echo "PACKAGES ./tools/..." ;;
		*) return 1 ;;
	esac
}

failures=0
total=0
results_file="$out/results.tsv"
: >"$results_file"

run_group() { # <group>
	local group=$1 spec status start elapsed log
	spec=$(group_command "$group") || {
		echo "错误：未知分组 $group（可用：$ci_groups）" >&2
		return 2
	}
	log="$out/$group.log"
	start=$SECONDS
	set +e
	if [ "${spec%% *}" = PACKAGES ]; then
		# shellcheck disable=SC2086
		"$python_bin" scripts/rerun-tests.py ${spec#PACKAGES } >"$log" 2>&1
	else
		# shellcheck disable=SC2086
		"$python_bin" scripts/test-groups.py $spec >"$log" 2>&1
	fi
	status=$?
	set -e
	elapsed=$((SECONDS - start))
	total=$((total + 1))
	if [ "$status" -ne 0 ]; then
		failures=$((failures + 1))
	fi
	printf '%s\t%s\t%s\t%s\n' "$group" "$status" "${elapsed}s" "$log" >>"$results_file"
	printf '[%s] %s（%ss，日志 %s）\n' \
		"$([ "$status" -eq 0 ] && echo 通过 || echo 失败)" "$group" "$elapsed" "$log"
}

if [ "$mode" = full ]; then
	log="$out/full.log"
	start=$SECONDS
	set +e
	if [ -n "$run_regex" ]; then
		# shellcheck disable=SC2086
		"$python_bin" scripts/rerun-tests.py --run "$run_regex" $packages >"$log" 2>&1
	else
		# shellcheck disable=SC2086
		"$python_bin" scripts/rerun-tests.py $packages >"$log" 2>&1
	fi
	status=$?
	set -e
	elapsed=$((SECONDS - start))
	total=$((total + 1))
	[ "$status" -eq 0 ] || failures=$((failures + 1))
	printf 'full\t%s\t%ss\t%s\n' "$status" "$elapsed" "$log" >>"$results_file"
	printf '[%s] full（%ss，日志 %s）\n' "$([ "$status" -eq 0 ] && echo 通过 || echo 失败)" "$elapsed" "$log"
else
	for group in $selected; do
		run_group "$group" || true
	done
fi

race_lines=0
if [ -d "$out" ]; then
	race_lines=$(grep -l "DATA RACE" "$out"/*.log 2>/dev/null | wc -l | tr -d ' ')
fi

verdict="通过"
if [ "$failures" -gt 0 ]; then
	verdict="未通过"
fi
{
	echo "# gmcs 测试结果汇总"
	echo
	sed -n '3,20p' "$out/header.txt"
	echo
	echo "## 结果"
	echo
	echo "| 分组 | 状态 | 耗时 | 日志 |"
	echo "| --- | --- | ---: | --- |"
	while IFS=$'\t' read -r group status elapsed log; do
		[ -n "$group" ] || continue
		[ "$status" -eq 0 ] && state=通过 || state=失败
		echo "| $group | $state | $elapsed | $(basename "$log") |"
	done <"$results_file"
	echo
	echo "- 分组总数：$total，失败：$failures"
	echo "- 含 DATA RACE 的日志文件数：$race_lines"
	echo "- 原始 JSON 事件：logs/test-json.log（脚本共用路径，最后一次运行的覆盖值）"
	echo "- 判定：$verdict"
	echo
	echo "## 记录模板（可粘贴到 docs/TODO.md P0-1）"
	echo
	echo '```text'
	echo "commit <sha>，<机器/CPU>，Go <version>，$(uname -srm 2>/dev/null || echo linux)"
	echo "scripts/linux-race.sh ${mode} → 分组 $total 个，失败 $failures 个，DATA RACE 日志 $race_lines 个（$verdict）"
	echo "产物：$out/summary.txt、$out/header.txt、$out/<group>.log"
	echo '```'
} >"$out/summary.txt"

echo
echo "==> 汇总：$out/summary.txt"
cat "$out/summary.txt"
if [ "$failures" -gt 0 ]; then
	exit 1
fi
exit 0
