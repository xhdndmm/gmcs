#!/usr/bin/env python3
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
"""区分真实 gofmt 问题与 Windows CRLF 检出噪声。

从 stdin 读取 `gofmt -l` 输出的文件列表；对每个文件在临时目录写入
LF 规范化副本并再次 gofmt，只有规范化后仍不格式化的文件才输出。
退出码：0 = 没有真实问题（可能打印 CRLF 提示）；1 = 存在真实格式问题。
"""

from __future__ import annotations

import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path


def main() -> int:
    listed = [line.strip() for line in sys.stdin if line.strip()]
    if not listed:
        return 0
    real: list[str] = []
    crlf: list[str] = []
    with tempfile.TemporaryDirectory(prefix="gmcs-gofmt-") as temp:
        temp_path = Path(temp)
        for index, name in enumerate(listed):
            source = Path(name)
            try:
                data = source.read_bytes()
            except OSError as exc:
                print(f"无法读取 {name}: {exc}", file=sys.stderr)
                real.append(name)
                continue
            normalized = data.replace(b"\r\n", b"\n")
            target = temp_path / f"file-{index}.go"
            target.write_bytes(normalized)
            result = subprocess.run(["gofmt", "-l", str(target)], capture_output=True, text=True)
            if result.returncode != 0:
                print(f"gofmt 运行失败 {name}: {result.stderr.strip()}", file=sys.stderr)
                real.append(name)
                continue
            if result.stdout.strip():
                real.append(name)
            else:
                crlf.append(name)
    if crlf:
        print(f"提示：{len(crlf)} 个文件仅因 CRLF 行尾被 gofmt 标记，CI（LF）不受影响：")
        for name in crlf[:8]:
            print(f"  {name}")
        if len(crlf) > 8:
            print(f"  ... 其余 {len(crlf) - 8} 个")
    if real:
        print("以下文件存在真实 gofmt 格式问题：")
        for name in real:
            print(name)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
