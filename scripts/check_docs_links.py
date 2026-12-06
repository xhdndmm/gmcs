#!/usr/bin/env python3
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
"""Check relative Markdown links in docs/ and README files.

External URLs and anchors are ignored. Missing local targets make the command
exit non-zero, which keeps the docs/test-sync gate useful in CI.
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
files = list((ROOT / "docs").glob("*.md")) + list((ROOT / "audit").glob("*.md")) + [ROOT / "README.md"]
pattern = re.compile(r"\[[^\]]*\]\(([^)]+)\)")
missing = []
for path in files:
    if not path.exists():
        continue
    for raw in pattern.findall(path.read_text(encoding="utf-8", errors="ignore")):
        target = raw.strip().split("#", 1)[0]
        if not target or "://" in target or target.startswith("mailto:"):
            continue
        if not (path.parent / target).exists():
            missing.append(f"{path.relative_to(ROOT)} -> {target}")
if missing:
    print("broken documentation links:", file=sys.stderr)
    print("\n".join(missing), file=sys.stderr)
    sys.exit(1)
print(f"documentation links OK ({len(files)} files)")
