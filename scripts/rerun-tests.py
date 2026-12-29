#!/usr/bin/env python3
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
"""运行 go test -json，汇总耗时/失败用例，并对失败测试做一次定向重跑。

用法：
  python3 scripts/rerun-tests.py [--run REGEX] [go test 的包列表...]

默认包列表为 ./...。环境变量 TEST_TIMEOUT 控制单次 go test 超时（默认 20m）。
`--run` 会把正则原样传给 `go test -run`，用于按测试组隔离执行；失败重跑
仍只使用实际失败的顶层测试名，不会扩大测试范围。
输出：
  - 最慢的 10 个包；
  - 失败包 / 失败测试；
  - 重跑后仍失败的测试（persistent）与重跑通过的测试（flaky）。

退出码：0 = 全部通过或仅 flaky；1 = 存在 persistent 失败或 go test 启动失败。
原始 JSON 事件写入 logs/test-json.log，便于 CI 归档。

说明：race 模式（GOFLAGS 含 -race）或输出中出现 DATA RACE 时不重跑，
任何失败都按 persistent 处理，避免用重跑掩盖数据竞争。
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import time
from collections import defaultdict, deque
from pathlib import Path


def run_go_test(packages: list[str], run_regex: str | None = None, verbose: bool = False):
    cmd = ["go", "test", "-json", "-count=1", "-timeout", os.environ.get("TEST_TIMEOUT", "20m")]
    if run_regex:
        cmd += ["-run", run_regex]
    if verbose:
        cmd.append("-v")
    cmd += packages
    return subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, encoding="utf-8", errors="replace")


def parse_events(proc, raw_log):
    failed_tests: dict[str, set[str]] = defaultdict(set)
    failed_packages: set[str] = set()
    package_elapsed: dict[str, float] = {}
    # 只保留每个测试/包最近若干行，避免完整 -json 输出常驻内存。
    test_output: dict[tuple[str, str], deque[str]] = defaultdict(lambda: deque(maxlen=20))
    build_output: dict[str, deque[str]] = defaultdict(lambda: deque(maxlen=30))
    for line in proc.stdout:
        raw_log.write(line)
        raw_log.flush()
        line = line.rstrip("\n")
        if not line.startswith("{"):
            # go test 在启动/panic 时可能输出非 JSON 行。
            if "panic:" in line or "build failed" in line:
                print(line, file=sys.stderr)
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        action = event.get("Action")
        package = event.get("Package", "")
        test = event.get("Test", "")
        if action == "output":
            output = event.get("Output", "")
            if test:
                test_output[(package, test)].append(output)
            elif "build failed" in output or "FAIL" in output:
                build_output[package].append(output)
        elif action == "fail":
            if test:
                failed_tests[package].add(test)
            else:
                failed_packages.add(package)
        elif action in ("pass", "skip") and not test:
            try:
                package_elapsed[package] = float(event.get("Elapsed", 0.0))
            except (TypeError, ValueError):
                pass
    proc.wait()
    return failed_tests, failed_packages, package_elapsed, test_output, build_output


def short_package(package: str) -> str:
    return package.removeprefix("gmcs/")


def race_mode() -> bool:
    return "-race" in os.environ.get("GOFLAGS", "").split()


def has_data_race(test_output: dict[tuple[str, str], deque[str]]) -> bool:
    return any("DATA RACE" in line for lines in test_output.values() for line in lines)


def print_summary(elapsed: dict[str, float], failed_packages: set[str], failed_tests: dict[str, set[str]]):
    if elapsed:
        print("\n最慢的 10 个包：")
        for package, seconds in sorted(elapsed.items(), key=lambda item: item[1], reverse=True)[:10]:
            print(f"  {short_package(package):48s} {seconds:8.2f}s")
    if failed_packages:
        print("\n失败包：")
        for package in sorted(failed_packages):
            print(f"  {short_package(package)}")


def rerun(packages: list[str], failed_tests: dict[str, set[str]], raw_log):
    still_failing: list[str] = []
    flaky: list[str] = []
    for package in sorted(failed_tests):
        tests = sorted(failed_tests[package])
        if not tests:
            continue
        pattern = "^(?:" + "|".join(re.escape(name) for name in tests) + ")$"
        print(f"\n重跑 {short_package(package)}：{len(tests)} 个失败测试")
        proc = run_go_test([package], run_regex=pattern, verbose=True)
        sub_failed, sub_packages, _, _, _ = parse_events(proc, raw_log)
        persistent = sub_failed.get(package, set())
        for name in tests:
            label = f"{short_package(package)}::{name}"
            if name in persistent or sub_packages:
                still_failing.append(label)
            else:
                flaky.append(label)
    return still_failing, flaky


def main() -> int:
    parser = argparse.ArgumentParser(description="运行 go test 并汇总、定向重跑失败用例")
    parser.add_argument("--run", dest="run_regex", default="", help="传给 go test 的顶层测试正则")
    parser.add_argument("packages", nargs="*", help="go test 包列表；默认 ./...")
    args = parser.parse_args()
    packages = args.packages or ["./..."]
    Path("logs").mkdir(exist_ok=True)
    started = time.time()
    with open("logs/test-json.log", "w", encoding="utf-8") as raw_log:
        regex_suffix = f"（-run {args.run_regex}）" if args.run_regex else ""
        print(f"运行 go test -json{regex_suffix}：{' '.join(packages)}")
        proc = run_go_test(packages, run_regex=args.run_regex or None)
        failed_tests, failed_packages, elapsed, test_output, build_output = parse_events(proc, raw_log)
        print_summary(elapsed, failed_packages, failed_tests)
        if proc.returncode == 0 and not failed_tests and not failed_packages:
            print(f"\n全部通过，用时 {time.time() - started:.1f}s；原始事件：logs/test-json.log")
            return 0
        for package, tests in sorted(failed_tests.items()):
            if not tests:
                continue
            print(f"\n失败输出 {short_package(package)}：")
            for test in sorted(tests):
                lines = list(test_output.get((package, test), []))[-400:]
                for line in lines:
                    print("  " + line.rstrip())
        for package in sorted(failed_packages):
            lines = list(build_output.get(package, []))
            if lines:
                print(f"\n包级失败输出 {short_package(package)}：")
                for line in lines:
                    print("  " + line.rstrip())
        if failed_packages and not failed_tests:
            print(f"\n包级失败（无具体测试），用时 {time.time() - started:.1f}s")
            return 1
        if proc.returncode != 0 and not failed_tests and not failed_packages:
            # go test 可能因启动失败、构建脚本错误或被信号杀死而退出，
            # 但没有发出 fail 事件；不能把它当成通过。
            print(f"\ngo test 退出码 {proc.returncode}，但未解析到失败用例；按失败处理。")
            return 1
        if race_mode() or has_data_race(test_output):
            print("\nrace 模式或检测到 DATA RACE：不重跑，失败按 persistent 处理。")
            return 1
        still_failing, flaky = rerun(list(failed_tests), failed_tests, raw_log)
        if still_failing:
            print("\n重跑后仍失败（persistent）：")
            for label in still_failing:
                print("  " + label)
        if flaky:
            print("\n首次失败但重跑通过（疑似 flaky / 资源竞争）：")
            for label in flaky:
                print("  " + label)
        print(f"\n用时 {time.time() - started:.1f}s；原始事件：logs/test-json.log")
        return 1 if still_failing else 0


if __name__ == "__main__":
    raise SystemExit(main())
