#!/usr/bin/env bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# 用官方 1.21.11 服务端生成可复现的参考世界，供 tools/vancmp 逐方块对拍。
#
# 用法：
#   scripts/gen-reference-world.sh <server.zip> <output-dir> [seed] [x1 z1 x2 z2]
#
# 示例（森林窗口，种子 4321，区块 5..10 × 35..39）：
#   scripts/gen-reference-world.sh \
#       /path/to/mc-server-mojang-1.21.11.zip /tmp/mcref 4321 80 560 175 639
#
# forceload 参数是方块坐标；官方服务器会把对应区块生成并保存到
# <output-dir>/Mojang-1.21.11/world/region/。脚本默认关闭结构，保留
# 完整地物/雕刻器，以便与 gmcs 的默认生成路径对拍。
#
# 环境变量：
#   JAVA_BIN         java 可执行文件（默认 java）
#   JAVA_MEM         最大堆（默认 2G）
#   STARTUP_TIMEOUT  等待服务器就绪的秒数（默认 180）
#   FORCELOAD_SETTLE_SECONDS  forceload 后等待区块生成的秒数（默认 15）
#   SAVE_SETTLE_SECONDS      save-all flush 后等待落盘的秒数（默认 5）
#   GENERATE_STRUCTURES 设为 true 时保留结构（默认 false）
#   KEEP_EXTRACTED   设为 1 时保留下载 zip 解压出的服务端文件（默认保留）

set -euo pipefail

zip="${1:?用法: $0 <server.zip> <output-dir> [seed] [x1 z1 x2 z2]}"
out="${2:?缺少输出目录}"
seed="${3:-4321}"
x1="${4:-80}"
z1="${5:-560}"
x2="${6:-175}"
z2="${7:-639}"
java_bin="${JAVA_BIN:-java}"
java_mem="${JAVA_MEM:-2G}"
startup_timeout="${STARTUP_TIMEOUT:-180}"
forceload_settle="${FORCELOAD_SETTLE_SECONDS:-15}"
save_settle="${SAVE_SETTLE_SECONDS:-5}"
structures="${GENERATE_STRUCTURES:-false}"
forceload_timeout="${FORCELOAD_TIMEOUT:-600}"

for coord_name in seed x1 z1 x2 z2; do
	if ! [[ "${!coord_name}" =~ ^-?[0-9]+$ ]]; then
		echo "错误：参数 $coord_name 必须为整数：${!coord_name}" >&2
		exit 2
	fi
done
for num_name in startup_timeout forceload_settle save_settle forceload_timeout; do
	if ! [[ "${!num_name}" =~ ^[0-9]+$ ]]; then
		echo "错误：参数 $num_name 必须为非负整数：${!num_name}" >&2
		exit 2
	fi
done
case "$structures" in
	true|false) ;;
	*)
		echo "错误：GENERATE_STRUCTURES 必须为 true 或 false：$structures" >&2
		exit 2
		;;
esac
if ! [[ "$java_mem" =~ ^[0-9]+[kKmMgG]?$ ]]; then
	echo "错误：JAVA_MEM 格式无效：$java_mem" >&2
	exit 2
fi

if [ ! -f "$zip" ]; then
	echo "错误：找不到服务器压缩包：$zip" >&2
	exit 1
fi
if ! command -v "$java_bin" >/dev/null 2>&1; then
	echo "错误：找不到 Java 可执行文件：$java_bin" >&2
	exit 1
fi

mkdir -p "$out"
if [ -z "$(find "$out" -maxdepth 2 -name 'Mojang-*.jar' -print -quit)" ]; then
	echo "==> 解压官方服务端到 $out"
	unzip -q "$zip" -d "$out"
fi

server_dir="$(dirname "$(find "$out" -maxdepth 2 -name 'Mojang-*.jar' -print -quit)")"
[ -n "$server_dir" ] || { echo "错误：压缩包中未找到 Mojang-*.jar" >&2; exit 1; }
cd "$server_dir"

if [ -f eula.txt ]; then
	sed -i 's/^eula=false$/eula=true/' eula.txt
else
	printf 'eula=true\n' > eula.txt
fi

# 通过逐项替换保留用户其余 server.properties；不依赖具体的文件顺序。
set_property() {
	local key="$1" value="$2" key_re escaped_value
	if ! [[ "$key" =~ ^[A-Za-z0-9._-]+$ ]]; then
		echo "错误：无效的配置键名：$key" >&2
		exit 2
	fi
	case "$value" in
		*$'\n'*|*$'\r'*)
			echo "错误：配置值不能包含换行符：$key" >&2
			exit 2
			;;
	esac
	key_re=${key//./\\.}
	escaped_value=${value//\\/\\\\}
	escaped_value=${escaped_value//&/\\&}
	escaped_value=${escaped_value//|/\\|}
	if grep -q "^${key_re}=" server.properties 2>/dev/null; then
		sed -i "s|^${key_re}=.*|${key}=${escaped_value}|" server.properties
	else
		printf '%s=%s\n' "$key" "$value" >>server.properties
	fi
}
[ -f server.properties ] || : >server.properties
set_property level-seed "$seed"
set_property level-name world
set_property level-type 'minecraft\:normal'
set_property generate-structures "$structures"
set_property online-mode false
set_property spawn-protection 0
set_property spawn-chunk-radius 0
set_property max-tick-time -1
set_property sync-chunk-writes true
set_property view-distance 10
set_property simulation-distance 10
set_property server-port 25599

rm -rf world
fifo_dir="$(mktemp -d)"
fifo="$fifo_dir/server.stdin"
mkfifo -m 600 "$fifo"
log="$out/server.log"
: >"$log"

cleanup() {
	rm -rf "$fifo_dir"
}
trap cleanup EXIT INT TERM

# 等服务器打印 "Done" 后再通过控制台写入命令，避免固定 sleep 在慢机器上失败。
(
	ready=0
	for _ in $(seq 1 "$startup_timeout"); do
		if grep -q 'Done (' "$log" 2>/dev/null; then
			ready=1
			break
		fi
		sleep 1
	done
	if [ "$ready" != 1 ]; then
		echo "==> 等待服务器启动超时，尝试继续发送命令（详见 $log）" >&2
	fi
	printf 'forceload add %s %s %s %s\n' "$x1" "$z1" "$x2" "$z2"
	sleep "$forceload_settle"
	printf 'save-all flush\n'
	sleep "$save_settle"
	printf 'stop\n'
) >"$fifo" &

echo "==> 启动官方服务器（seed=$seed，forceload $x1 $z1 $x2 $z2）"
set +e
timeout "${FORCELOAD_TIMEOUT:-600}" "$java_bin" -Xmx"$java_mem" -jar "$server_dir"/Mojang-*.jar nogui <"$fifo" >"$log" 2>&1
status=$?
set -e
if [ "$status" -ne 0 ]; then
	echo "错误：官方服务器退出码 $status；日志：$log" >&2
	tail -30 "$log" >&2 || true
	exit "$status"
fi

region_dir="$server_dir/world/region"
if ! ls "$region_dir"/*.mca >/dev/null 2>&1; then
	echo "错误：未生成区域文件：$region_dir" >&2
	exit 1
fi
echo "==> 参考世界已生成：$region_dir"
echo "    vancmp 示例：go run ./tools/vancmp -mca $region_dir/r.0.1.mca -seed $seed -cx-min 7 -cx-max 10 -cz-min 36 -cz-max 39 -structures=false -only-block 'minecraft:oak_log,minecraft:oak_leaves,minecraft:birch_log,minecraft:birch_leaves'"
