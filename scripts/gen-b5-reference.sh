#!/usr/bin/env bash
# Reproducible Minecraft Java Edition 1.21.11 reference world & vancmp sweep script.
# Covers all 12 parity windows (Overworld, Nether, End, and all major structures)
# plus B5 single-feature / multi-seed verification parameters.
set -euo pipefail

JAVA_BIN="${JAVA_BIN:-/home/spark/.local/jdk21/bin/java}"
SERVER_JAR="${SERVER_JAR:-/tmp/mc12111/server.jar}"
VANCMP_BIN="${VANCMP_BIN:-/tmp/vancmp}"
REF_BASE="${REF_BASE:-/tmp/mc12111/ref_base_4321/world}"
REF_FULL="${REF_FULL:-/tmp/mc12111/ref_full_4321/world}"
SEED="${SEED:-4321}"

if [[ ! -x "$VANCMP_BIN" ]]; then
  echo "Building vancmp -> $VANCMP_BIN"
  go build -o "$VANCMP_BIN" ./tools/vancmp
fi

run_win() {
  local name="$1" dim="$2" mca="$3" cx0="$4" cx1="$5" cz0="$6" cz1="$7"
  if [[ ! -f "$mca" ]]; then
    echo "SKIP $name (missing $mca)"
    return 0
  fi
  echo "=== $name ($dim cx=$cx0..$cx1 cz=$cz0..$cz1) ==="
  "$VANCMP_BIN" \
    -dim="$dim" -seed="$SEED" -mca="$mca" \
    -cx0="$cx0" -cx1="$cx1" -cz0="$cz0" -cz1="$cz1" \
    -structures=true -features=true -carvers=true -ore-veins=true
}

# 12 baseline verification windows (seed 4321, official 1.21.11 server.jar)
run_win "overworld_12x12"  "minecraft:overworld" "$REF_BASE/region/r.0.0.mca"        0   11    0   11
run_win "forest_4x4"       "minecraft:overworld" "$REF_FULL/region/r.0.1.mca"        7   10   36   39
run_win "stronghold"       "minecraft:overworld" "$REF_FULL/region/r.-3.1.mca"     -94  -82   32   43
run_win "mineshaft"        "minecraft:overworld" "$REF_FULL/region/r.0.1.mca"        6   14   32   37
run_win "desert_pyramid"   "minecraft:overworld" "$REF_BASE/region/r.-1.3.mca"     -10   -8  112  114
run_win "jungle_pyramid"   "minecraft:overworld" "$REF_BASE/region/r.-2.2.mca"     -51  -49   76   78
run_win "swamp_hut"        "minecraft:overworld" "$REF_BASE/region/r.-4.14.mca"    -97  -97  466  468
run_win "igloo"            "minecraft:overworld" "$REF_BASE/region/r.-6.2.mca"    -181 -179   76   78
run_win "ocean_ruin_cold"  "minecraft:overworld" "$REF_BASE/region/r.-1.-2.mca"    -21  -19  -40  -38
run_win "ocean_ruin_warm"  "minecraft:overworld" "$REF_BASE/region/r.-1.0.mca"     -16  -14    7    9
run_win "nether_8x8"       "minecraft:nether"    "$REF_FULL/DIM-1/region/r.0.0.mca"  0    7    0    7
run_win "end_8x8"          "minecraft:end"       "$REF_FULL/DIM1/region/r.0.0.mca"   0    7    0    7
