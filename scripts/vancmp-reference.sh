#!/usr/bin/env bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# Reproducible worldgen comparison entry point. Paths are supplied by the
# caller; this script keeps the flag set identical to docs/worldgen-features-notes.md.
#
# Usage:
#   scripts/vancmp-reference.sh <reference-world-dir> <output-dir> [seed]
set -euo pipefail
world="${1:?reference world directory}"
out="${2:?output directory}"
seed="${3:-4321}"
mkdir -p "$out"
export PATH="${HOME}/tools-go/go/bin:${PATH}"
go build -o "$out/vancmp" ./tools/vancmp
for region in r.-1.-1 r.-1.0 r.0.-1 r.0.0; do
  mca="$world/region/$region.mca"
  [ -f "$mca" ] || { echo "missing $mca" >&2; exit 2; }
  "$out/vancmp" \
    -mca "$mca" -seed "$seed" -limit 100 \
    -cx-min -4 -cx-max 3 -cz-min -4 -cz-max 3 \
    -carvers=false -ore-veins=false -structures=false \
    >"$out/$region.txt"
done
sha256sum "$out"/*.txt >"$out/SHA256SUMS"
echo "wrote $out"
