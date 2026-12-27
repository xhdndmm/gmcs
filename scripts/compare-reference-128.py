#!/usr/bin/env python3
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
"""对官方 1.21.11 参考世界做 128×128 区块逐方块比较。

参考世界必须由 scripts/gen-reference-world.sh 的扩展/forceload 网格流程生成，
区块范围默认 0..127。本脚本把 128×128 拆成 8×8 窗口，调用 tools/vancmp，
避免一次读取 32×32 区域文件的 1,610,612,736 个方块导致内存耗尽。

用法示例：
  py -3 scripts/compare-reference-128.py \
    --ref /tmp/mcref128 --out /tmp/mcref128/cmp128 \
    --vancmp /tmp/vancmp --jobs 4

输出：
  report.json   汇总、区块不匹配、方块转移统计
  chunks.csv    每个区块的 mismatch/total/ratio
  diff-map.png  每区块 8×8 像素的差异热力图
  summary.txt   文本摘要
"""
import argparse, concurrent.futures, json, os, re, struct, subprocess, sys, time, zlib
from pathlib import Path

CHUNK_RE = re.compile(r"^chunk \((-?\d+),(-?\d+)\): 不一致 (\d+) / (\d+)")
TOTAL_RE = re.compile(r"^合计：(\d+) / (\d+) 个方块不一致")
DIFF_RE = re.compile(r"^\s{3}(\S+) -> (\S+)\s+(\d+)\s*$")

def png_chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)

def write_png(path, width, height, pixel):
    raw = bytearray()
    for y in range(height):
        raw.append(0)
        for x in range(width):
            raw.extend(pixel(x, y))
    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)
    with open(path, "wb") as f:
        f.write(b"\x89PNG\r\n\x1a\n")
        f.write(chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)))
        f.write(chunk(b"IDAT", zlib.compress(bytes(raw), 9)))
        f.write(chunk(b"IEND", b""))

def color_for(ratio):
    if ratio is None: return (70,70,70,255)
    if ratio == 0: return (0,140,0,255)
    if ratio < 0.001: return (80,190,80,255)
    if ratio < 0.005: return (240,220,60,255)
    if ratio < 0.01: return (245,150,40,255)
    if ratio < 0.05: return (220,50,40,255)
    return (110,0,110,255)

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--ref", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--vancmp", required=True)
    ap.add_argument("--seed", type=int, default=4321)
    ap.add_argument("--start", type=int, default=0)
    ap.add_argument("--end", type=int, default=128)
    ap.add_argument("--window", type=int, default=8)
    ap.add_argument("--jobs", type=int, default=4)
    ap.add_argument("--structures", default="true")
    ap.add_argument("--features", default="true")
    ap.add_argument("--carvers", default="true")
    ap.add_argument("--ore-veins", default="true")
    ap.add_argument("--dimension", default="overworld", choices=["overworld", "nether", "end"])
    args = ap.parse_args()
    ref = Path(args.ref); out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    if args.dimension == "nether":
        region_dir = ref / "world" / "DIM-1" / "region"
    elif args.dimension == "end":
        region_dir = ref / "world" / "DIM1" / "region"
    else:
        region_dir = ref / "world" / "region"
    windows = []
    for cz in range(args.start, args.end, args.window):
        for cx in range(args.start, args.end, args.window):
            x1, z1 = cx, cz
            x2 = min(cx + args.window - 1, args.end - 1)
            z2 = min(cz + args.window - 1, args.end - 1)
            rx, rz = x1 // 32, z1 // 32
            mca = region_dir / f"r.{rx}.{rz}.mca"
            windows.append((x1, z1, x2, z2, str(mca)))
    print(f"windows={len(windows)} jobs={args.jobs}", flush=True)

    def run(win):
        x1,z1,x2,z2,mca = win
        cmd = [args.vancmp, "-mca", mca, "-seed", str(args.seed),
               "-dimension", args.dimension,
               "-limit", "1000000", "-cx-min", str(x1), "-cx-max", str(x2),
               "-cz-min", str(z1), "-cz-max", str(z2),
               "-structures="+args.structures, "-features="+args.features,
               "-carvers="+args.carvers, "-ore-veins="+args.ore_veins]
        p = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                           text=True, encoding="utf-8", errors="replace", timeout=1800)
        chunks = {}; trans = {}; total = None
        for line in p.stdout.splitlines():
            m = CHUNK_RE.match(line)
            if m:
                cxx, czz, bad, tot = map(int, m.groups())
                chunks[(cxx,czz)] = (bad, tot)
                continue
            m = TOTAL_RE.match(line)
            if m:
                total = (int(m.group(1)), int(m.group(2)))
                continue
            m = DIFF_RE.match(line)
            if m:
                key = m.group(1) + " -> " + m.group(2)
                trans[key] = trans.get(key, 0) + int(m.group(3))
        if total is None:
            raise RuntimeError(f"window {x1},{z1} parse failed rc={p.returncode}\n" + p.stdout[-4000:])
        return (x1,z1,x2,z2,chunks,trans,total)

    all_chunks = {}; all_trans = {}; total_bad = total_blocks = 0
    done = 0; start_time = time.time()
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs) as ex:
        futs = {ex.submit(run, w): w for w in windows}
        for fut in concurrent.futures.as_completed(futs):
            w = futs[fut]
            x1,z1,x2,z2,chunks,trans,total = fut.result()
            all_chunks.update(chunks)
            for k,v in trans.items(): all_trans[k] = all_trans.get(k,0)+v
            total_bad += total[0]; total_blocks += total[1]
            done += 1
            elapsed = time.time()-start_time
            eta = elapsed/done*(len(windows)-done)
            print(f"[{done}/{len(windows)}] ({x1},{z1})..({x2},{z2}) bad={total[0]} total={total[1]} elapsed={elapsed:.0f}s eta={eta:.0f}s", flush=True)

    # All requested chunks should have been compared. Missing means not full/saved.
    missing = []
    for cz in range(args.start, args.end):
        for cx in range(args.start, args.end):
            if (cx,cz) not in all_chunks:
                missing.append([cx,cz])
    report = {
        "seed": args.seed,
        "chunk_range": {"min_x": args.start, "max_x": args.end-1, "min_z": args.start, "max_z": args.end-1},
        "chunks": args.end-args.start,
        "chunk_width": args.end-args.start,
        "window": args.window,
        "compared_chunks": len(all_chunks),
        "missing_chunks": missing,
        "mismatch_blocks": total_bad,
        "total_blocks": total_blocks,
        "mismatch_ratio": total_bad/total_blocks if total_blocks else None,
        "block_transitions": dict(sorted(all_trans.items(), key=lambda kv: -kv[1])),
        "chunk_mismatches": {f"{x},{z}": {"mismatch": b, "total": t} for (x,z),(b,t) in sorted(all_chunks.items())},
    }
    (out/"report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")
    with (out/"chunks.csv").open("w", encoding="utf-8", newline="") as f:
        f.write("chunk_x,chunk_z,mismatch,total,ratio\n")
        for (x,z),(b,t) in sorted(all_chunks.items()):
            f.write(f"{x},{z},{b},{t},{b/t if t else 0}\n")
    lines = [
        f"seed={args.seed}",
        f"chunk_range={args.start}..{args.end-1} ({args.end-args.start}x{args.end-args.start} chunks)",
        f"compared_chunks={len(all_chunks)} missing_chunks={len(missing)}",
        f"mismatch_blocks={total_bad} total_blocks={total_blocks} ratio={(total_bad/total_blocks if total_blocks else 0):.9f}",
        "",
        "top block transitions:",
    ]
    for k,v in sorted(all_trans.items(), key=lambda kv:-kv[1])[:30]:
        lines.append(f"{v:10d}  {k}")
    (out/"summary.txt").write_text("\n".join(lines)+"\n", encoding="utf-8")

    # 8 px per chunk heatmap; missing = gray.
    scale=8; width=(args.end-args.start)*scale
    def pixel(px,py):
        cx=args.start+px//scale; cz=args.start+py//scale
        v=all_chunks.get((cx,cz))
        return color_for(None if v is None else (v[0]/v[1] if v[1] else 1))
    write_png(str(out/"diff-map.png"), width, width, pixel)
    print(f"done: bad={total_bad}/{total_blocks} ratio={(total_bad/total_blocks if total_blocks else 0):.9f} missing={len(missing)}", flush=True)
    return 0 if not missing else 2

if __name__ == "__main__":
    sys.exit(main())
