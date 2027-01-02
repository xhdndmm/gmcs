#!/usr/bin/env python3
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
"""按源码职责发现并隔离运行大型测试包中的顶层测试。

Go 的 `-run` 只接受测试名正则，不提供“按测试文件运行”的官方参数。
本脚本扫描 `_test.go` 中的 Test/Example 定义，按文件名职责分组，再把
精确的测试名集合交给 rerun-tests.py。这样每个测试只会进入一个分组，
同时保留失败重跑、JSON 日志和 race 不重跑逻辑。

用法：
  python3 scripts/test-groups.py --verify
  python3 scripts/test-groups.py --suite server --group commands
  python3 scripts/test-groups.py --suite vanilla --group features
  python3 scripts/test-groups.py --suite server --list
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parent.parent
TEST_DEFINITION = re.compile(
    r"^func\s+((?:Test|Example)[A-Za-z0-9_]*)\s*\(",
    re.MULTILINE,
)

SUITES: dict[str, dict[str, object]] = {
    "server": {
        "package": "./internal/server",
        "directory": "internal/server",
        "rules": (
            (
                "commands",
                (
                    "command",
                    "gamerule",
                    "bossbar",
                    "ban",
                    "console",
                    "difficulty",
                    "forceload",
                    "gamemode",
                    "^ops",
                    "whitelist",
                ),
            ),
            (
                "entities",
                (
                    "mob",
                    "entity",
                    "entities",
                    "dragon",
                    "phantom",
                    "merchant",
                    "villager",
                    "gossip",
                    "vehicle",
                    "leash",
                    "nametag",
                    "spawn",
                    "arrow",
                    "projectile",
                    "trident",
                    "potion",
                    "ender_pearl",
                    "fishing",
                    "piglin",
                    "display_entities",
                    "end_gateway",
                    "mannequin",
                    "nether_content",
                    "paintings",
                    "item_frames",
                    "thrown_items",
                    "xp_orbs",
                    "ai_",
                    "fangs",
                    "flying_path",
                    "f_path",
                    "f46_path",
                    "trial_",
                    "f21_animal",
                    "f23_",
                    "f24_",
                    "f25_",
                    "allay_f25",
                    "p2_residual",
                    "p3_residual",
                    "p5_residual",
                    "p5_crystal",
                    "feature_gap",
                ),
            ),
            (
                "gameplay",
                (
                    "adventure",
                    "anticheat",
                    "advancement",
                    "anvil",
                    "beds",
                    "benchmark",
                    "block_drops",
                    "brewing",
                    "combat",
                    "container",
                    "crafting",
                    "death",
                    "decorated_pot",
                    "eating",
                    "effect",
                    "enchant",
                    "ender_chest",
                    "equip",
                    "farming",
                    "elytra_glide_f46",
                    "fx_residuals_f45",
                    "f36_food",
                    "f36_trade",
                    "f37pack",
                    "status_f37",
                    "gameplay",
                    "health",
                    "hopper",
                    "interaction",
                    "item_",
                    "maps",
                    "mining",
                    "quickmove",
                    "recipebook",
                    "scoreboard",
                    "stats_",
                    "sculk",
                    "smithing",
                    "teams",
                    "tellraw",
                    "window",
                    "player_attack_reach",
                    "cartography",
                    "regression_fixes",
                    "issues_",
                    "creative_components",
                    "client_visible",
                    "content_boundary",
                    "todo_partial",
                ),
            ),
            (
                "blocks",
                (
                    "candle",
                    "cauldron",
                    "chorus",
                    "climb",
                    "composter",
                    "copper",
                    "dispenser",
                    "dripstone",
                    "dripleaf",
                    "explosion",
                    "fall",
                    "fence",
                    "fire",
                    "flower",
                    "fluid",
                    "furnace",
                    "grindstone",
                    "head_block",
                    "honey",
                    "magma",
                    "noteblock",
                    "openable",
                    "p1_residual",
                    "residual_p2",
                    "placement",
                    "pressure",
                    "processing",
                    "rails",
                    "redstone",
                    "scheduled",
                    "sleep",
                    "special_support",
                    "support_drop",
                    "tnt",
                    "tripwire",
                    "waterlogged",
                    "f21_moss",
                    "f22_cont",
                    "f27_farm",
                    "f30_interact",
                    "f28_loot",
                    "f28_recipe",
                    "f30_bundle",
                    "f31_",
                ),
            ),
            (
                "world",
                (
                    "auth",
                    "cache",
                    "chat",
                    "chunk",
                    "a4_",
                    "dimension",
                    "environment",
                    "idle",
                    "keepalive",
                    "level_state",
                    "light_",
                    "lightning",
                    "memory_baseline",
                    "metrics",
                    "movement",
                    "f29_move",
                    "f32_path",
                    "physics",
                    "player_sync",
                    "players_",
                    "portal",
                    "precipitation",
                    "save",
                    "security",
                    "server",
                    "session",
                    "skin",
                    "vanilla_storage",
                    "vanilla_player",
                    "sunburn",
                    "tick",
                    "weather",
                    "world",
                    "cookie",
                    "opt_r14_",
                    "opt_r15_",
                    "opt_r16_",
                    "opt_r17_",
                    "opt_r18_",
                    "opt_r19_",
                    "opt_r20_",
                    "opt_r21_",
                    "opt_r22_",
                    "opt_r23_",
                    "opt_r24_",
                    "security_audit_r",
                ),
            ),
        ),
    },
    "world": {
        "package": "./internal/world",
        "directory": "internal/world",
        "rules": (
            ("storage", ("storage", "unload", "region", "memcheck", "async_save")),
            (
                "core",
                (
                    "benchmark",
                    "chunk",
                    "collision",
                    "column",
                    "dimension",
                    "light",
                    "loaded",
                    "memory",
                    "pathfind",
                    "prefetch",
                    "section",
                    "spawn",
                    "security",
                    "vanilla_generator",
                    "vanilla_block_entity",
                    "biome_set",
                    "f32_path",
                    "opt_r14_",
                    "opt_r15_",
                    "opt_r16_",
                    "opt_r17_",
                    "opt_r18_",
                    "opt_r19_",
                    "opt_r20_",
                    "opt_r21_",
                    "opt_r22_",
                    "opt_r23_",
                    "opt_r24_",
                ),
            ),
        ),
    },
    "vanilla": {
        "package": "./internal/world/vanilla",
        "directory": "internal/world/vanilla",
        "rules": (
            (
                "structures",
                (
                    "structure",
                    "processor",
                    "heightmap",
                    "family",
                    "jigsaw",
                    "beardifier",
                    "village",
                    "monument",
                    "mansion",
                    "end_city",
                    "end_gateway",
                    "ai_ruined",
                    "f20_portal",
                    "f22_portal",
                ),
            ),
            (
                "features",
                (
                    "feature",
                    "tree",
                    "end_spikes",
                    "nether_biome",
                    "nether_exact",
                    "official_ore",
                    "residual_fix",
                    "residual_p0",
                    "testdata",
                    "ai_lava",
                    "issues_",
                ),
            ),
            (
                "terrain",
                (
                    "aquifer",
                    "base_chunk_cache",
                    "biome",
                    "blended",
                    "carver",
                    "chunk",
                    "density",
                    "dimension",
                    "interpolated",
                    "legacy_wiring",
                    "noise",
                    "router",
                    "region_worker",
                    "simplex",
                    "surface",
                    "f32_worldgen",
                    "worldgen_perf",
                    "b5_diagnostic",
                    "opt_r6_",
                    "opt_r14_",
                    "opt_r15_",
                    "opt_r16_",
                    "opt_r17_",
                    "opt_r18_",
                    "opt_r19_",
                    "opt_r20_",
                    "opt_r21_",
                    "opt_r22_",
                    "opt_r23_",
                    "opt_r24_",
                    "security_audit_r",
                ),
            ),
            (
                "data",
                (
                    "cache",
                    "data",
                    "nbt",
                    "performance",
                    "random",
                    "registry",
                    "storage_benchmark",
                    "stream_bench",
                ),
            ),
        ),
    },
}


def classify_file(stem: str, rules: tuple[tuple[str, tuple[str, ...]], ...]) -> str:
    for group, patterns in rules:
        if any(
            stem == pattern[1:] if pattern.startswith("^") else pattern in stem
            for pattern in patterns
        ):
            return group
    return "misc"


def discover(suite_name: str) -> tuple[dict[str, dict[str, str]], dict[str, str]]:
    suite = SUITES[suite_name]
    directory = ROOT / str(suite["directory"])
    groups = [group for group, _ in suite["rules"]]  # type: ignore[misc]
    groups.append("misc")
    tests: dict[str, dict[str, str]] = {group: {} for group in groups}
    owners: dict[str, str] = {}

    for path in sorted(directory.glob("*_test.go")):
        group = classify_file(path.stem.removesuffix("_test"), suite["rules"])  # type: ignore[arg-type]
        text = path.read_text(encoding="utf-8")
        for name in TEST_DEFINITION.findall(text):
            if name == "TestMain":
                continue
            previous = owners.get(name)
            if previous is not None:
                raise RuntimeError(
                    f"{suite_name}: 测试 {name} 同时定义在 {previous} 和 {path.name}"
                )
            owners[name] = path.name
            tests[group][name] = path.name
    return tests, owners


def verify() -> int:
    failed = False
    for suite_name, suite in SUITES.items():
        tests, owners = discover(suite_name)
        print(
            f"{suite_name}: {len(owners)} 个测试，"
            f"{len(tests)} 个分组（{suite['package']}）"
        )
        for group, names in tests.items():
            print(f"  {group:12s} {len(names):4d}")
            if group == "misc" and names:
                print(
                    f"错误：{suite_name} 存在未分类测试；请更新 scripts/test-groups.py 规则",
                    file=sys.stderr,
                )
                failed = True
            elif group != "misc" and not names:
                print(f"错误：测试组 {suite_name}/{group} 为空", file=sys.stderr)
                failed = True
    return 1 if failed else 0


def list_groups(suite_name: str, group: str | None = None) -> int:
    tests, owners = discover(suite_name)
    print(f"{suite_name}: {len(owners)} 个测试（{SUITES[suite_name]['package']}）")
    selected = [group] if group else list(tests)
    for group_name in selected:
        if group_name not in tests:
            print(f"未知测试组 {suite_name}/{group_name}", file=sys.stderr)
            return 2
        names = tests[group_name]
        print(f"{group_name}\t{len(names)}")
        for name in sorted(names):
            print(f"  {name}\t{names[name]}")
    return 0


def parse_shard(value: str) -> tuple[int, int]:
    try:
        index_text, total_text = value.split("/", 1)
        index, total = int(index_text), int(total_text)
    except (ValueError, AttributeError) as exc:
        raise argparse.ArgumentTypeError("--shard 需要 INDEX/TOTAL，例如 1/2") from exc
    if total < 1 or index < 1 or index > total:
        raise argparse.ArgumentTypeError("--shard 需要 1 <= INDEX <= TOTAL")
    return index, total


def run_group(suite_name: str, group: str, shard: tuple[int, int]) -> int:
    suite = SUITES[suite_name]
    tests, _ = discover(suite_name)
    if group not in tests:
        available = ", ".join(tests)
        print(f"未知测试组 {suite_name}/{group}；可用：{available}", file=sys.stderr)
        return 2
    names = sorted(tests[group])
    total_names = len(names)
    shard_index, shard_total = shard
    if shard_total > 1:
        # 按排序后的测试名交错分配，保证新增测试仍确定地落到某个 shard；
        # 不依赖 map 顺序，也不改变测试集合。
        names = names[shard_index - 1 :: shard_total]
    if not names:
        print(f"测试组 {suite_name}/{group} 没有顶层测试")
        return 0
    pattern = "^(?:" + "|".join(re.escape(name) for name in names) + ")$"
    shard_label = f" shard {shard_index}/{shard_total}" if shard_total > 1 else ""
    print(
        f"测试组 {suite_name}/{group}{shard_label}: {len(names)}/{total_names} 个测试，"
        f"包 {suite['package']}"
    )
    return subprocess.call(
        [
            sys.executable,
            str(ROOT / "scripts" / "rerun-tests.py"),
            "--run",
            pattern,
            str(suite["package"]),
        ],
        cwd=ROOT,
    )


def main() -> int:
    parser = argparse.ArgumentParser(description="发现并隔离运行大型 Go 测试包")
    parser.add_argument("--verify", action="store_true", help="检查分组覆盖，不运行测试")
    parser.add_argument("--suite", choices=sorted(SUITES), help="测试套件")
    parser.add_argument("--group", help="测试组名")
    parser.add_argument("--shard", type=parse_shard, default=(1, 1), metavar="INDEX/TOTAL",
                        help="只运行该组的第 INDEX 个 shard（按排序测试名交错分配）")
    parser.add_argument("--list", action="store_true", help="列出测试组和测试名")
    args = parser.parse_args()

    if args.verify:
        if args.suite or args.group or args.list or args.shard != (1, 1):
            parser.error("--verify 不能与 --suite/--group/--list/--shard 同时使用")
        return verify()
    if not args.suite:
        parser.error("必须指定 --suite，或使用 --verify")
    tests, _ = discover(args.suite)
    if args.list:
        return list_groups(args.suite, args.group)
    if not args.group:
        parser.error(f"必须指定 --group；可用：{', '.join(tests)}")
    return run_group(args.suite, args.group, args.shard)


if __name__ == "__main__":
    raise SystemExit(main())
