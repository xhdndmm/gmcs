//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"bufio"
	"compress/gzip"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestBlockLightMatchesOfficialSnapshot 逐状态对比生成的紧凑表与官方
// 1.21.11 BlockLight 导出快照（tools/vgoracle/BlockLight.java）。
func TestBlockLightMatchesOfficialSnapshot(t *testing.T) {
	file, err := os.Open("testdata/block_light_1.21.11.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	scanner := bufio.NewScanner(reader)
	count := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			t.Fatalf("快照第 %d 条字段数 = %d, want 3", count, len(fields))
		}
		id, err := strconv.Atoi(fields[0])
		if err != nil {
			t.Fatal(err)
		}
		if id != count {
			t.Fatalf("快照状态 ID = %d, want %d", id, count)
		}
		wantEmission, err := strconv.Atoi(fields[1])
		if err != nil {
			t.Fatal(err)
		}
		wantBlock, err := strconv.Atoi(fields[2])
		if err != nil {
			t.Fatal(err)
		}
		gotEmission, gotBlock := BlockLightAttributes(uint16(id))
		if int(gotEmission) != wantEmission || int(gotBlock) != wantBlock {
			t.Fatalf("状态 %d 光照 = emit %d/block %d, want %d/%d",
				id, gotEmission, gotBlock, wantEmission, wantBlock)
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count != BlockLightStateCount {
		t.Fatalf("官方快照状态数 = %d, BlockLightStateCount = %d", count, BlockLightStateCount)
	}
	if BlockLightStateCount != len(blockStateShapes) {
		t.Fatalf("光照表状态数 = %d, 方块状态表长度 = %d", BlockLightStateCount, len(blockStateShapes))
	}
	if len(blockLightTable) != BlockLightStateCount*2 {
		t.Fatalf("光照表字节数 = %d, want %d", len(blockLightTable), BlockLightStateCount*2)
	}
}

// TestBlockLightSpecialStates 覆盖树叶、水、台阶、积雪和 lit/unlit 发光方块。
// 期望值均来自官方 BlockLight 快照。
func TestBlockLightSpecialStates(t *testing.T) {
	cases := []struct {
		name       string
		props      map[string]string
		emission   uint8
		lightBlock uint8
	}{
		{"minecraft:oak_leaves", nil, 0, 1},
		{"minecraft:water", nil, 0, 1},
		{"minecraft:oak_slab", map[string]string{"type": "bottom", "waterlogged": "false"}, 0, 0},
		{"minecraft:oak_slab", map[string]string{"type": "bottom", "waterlogged": "true"}, 0, 1},
		{"minecraft:oak_slab", map[string]string{"type": "double", "waterlogged": "false"}, 0, 15},
		{"minecraft:snow", map[string]string{"layers": "1"}, 0, 0},
		{"minecraft:snow", map[string]string{"layers": "8"}, 0, 15},
		{"minecraft:snow_block", nil, 0, 15},
		{"minecraft:ice", nil, 0, 1},
		{"minecraft:slime_block", nil, 0, 1},
		{"minecraft:barrier", nil, 0, 0},
		{"minecraft:torch", nil, 14, 0},
		{"minecraft:glowstone", nil, 15, 15},
		{"minecraft:sea_lantern", nil, 15, 15},
		{"minecraft:end_portal", nil, 15, 0},
		{"minecraft:light", nil, 15, 0},
		{"minecraft:furnace", map[string]string{"facing": "north", "lit": "true"}, 13, 15},
		{"minecraft:furnace", map[string]string{"facing": "north", "lit": "false"}, 0, 15},
		{"minecraft:redstone_ore", map[string]string{"lit": "true"}, 9, 15},
		{"minecraft:redstone_ore", map[string]string{"lit": "false"}, 0, 15},
		{"minecraft:redstone_lamp", map[string]string{"lit": "true"}, 15, 15},
		{"minecraft:redstone_lamp", map[string]string{"lit": "false"}, 0, 15},
		{"minecraft:copper_bulb", map[string]string{"lit": "true", "powered": "false"}, 15, 15},
		{"minecraft:copper_bulb", map[string]string{"lit": "false", "powered": "false"}, 0, 15},
		{"minecraft:candle", map[string]string{"candles": "1", "lit": "true", "waterlogged": "false"}, 3, 0},
		{"minecraft:candle", map[string]string{"candles": "1", "lit": "false", "waterlogged": "false"}, 0, 0},
		{"minecraft:campfire", map[string]string{"facing": "north", "lit": "true", "signal_fire": "false", "waterlogged": "false"}, 15, 0},
		{"minecraft:campfire", map[string]string{"facing": "north", "lit": "false", "signal_fire": "false", "waterlogged": "false"}, 0, 0},
	}
	for _, tc := range cases {
		state := blockStateForTest(t, tc.name, tc.props)
		emission, lightBlock := BlockLightAttributes(state)
		if emission != tc.emission || lightBlock != tc.lightBlock {
			t.Fatalf("%s %v 光照 = emit %d/block %d, want %d/%d",
				tc.name, tc.props, emission, lightBlock, tc.emission, tc.lightBlock)
		}
	}
}

// blockStateForTest 按方块名与完整属性集合查找状态 ID；props 为 nil 时使用默认状态。
func blockStateForTest(t *testing.T, name string, props map[string]string) uint16 {
	t.Helper()
	base, err := BlockStateID(name)
	if err != nil {
		t.Fatal(err)
	}
	if props == nil {
		return base
	}
	r, ok := BlockStateRangeOf(base)
	if !ok {
		t.Fatalf("%s 不是属性方块", name)
	}
	for id := r.Start; ; id++ {
		_, stateProps, ok := StateProps(id)
		if ok && len(stateProps) == len(props) {
			match := true
			for key, value := range props {
				if stateProps[key] != value {
					match = false
					break
				}
			}
			if match {
				return id
			}
		}
		if id == r.End {
			break
		}
	}
	t.Fatalf("%s 找不到属性 %v 的状态", name, props)
	return 0
}
