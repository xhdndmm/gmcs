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

// TestBlockMotionSnapshot 校验 blocksMotion 与官方 1.21.11 导出一致。
// blocksMotion 不是碰撞形状：雪层/地毯有碰撞形状但为 false，蜘蛛网则相反。
func TestBlockMotionSnapshot(t *testing.T) {
	if BlockMotionStateCount != len(blockStateShapes) {
		t.Fatalf("BlockMotionStateCount = %d，形状表 = %d", BlockMotionStateCount, len(blockStateShapes))
	}
	cases := []struct {
		name       string
		wantMotion bool
		wantSolid  bool
	}{
		{"minecraft:stone", true, true},
		{"minecraft:oak_leaves", true, false},
		{"minecraft:glass", true, false},
		{"minecraft:oak_slab", true, false},
		{"minecraft:short_grass", false, false},
		{"minecraft:water", false, false},
		{"minecraft:lava", false, false},
		{"minecraft:snow", false, false},
		{"minecraft:cobweb", false, false},
		{"minecraft:white_carpet", false, false},
	}
	for _, c := range cases {
		id, ok := BlockStateIDs[c.name]
		if !ok {
			t.Fatalf("缺少方块 %s 的默认状态 ID", c.name)
		}
		if got := BlockStateBlocksMotion(id); got != c.wantMotion {
			t.Fatalf("%s blocksMotion = %v，want %v", c.name, got, c.wantMotion)
		}
		if got := BlockStateSolidRender(id); got != c.wantSolid {
			t.Fatalf("%s solidRender = %v，want %v", c.name, got, c.wantSolid)
		}
	}
}

// TestBlockMotionMatchesOfficialSnapshot 逐状态对比生成的位集与官方
// 1.21.11 BlockMotion 导出快照（tools/vgoracle/BlockMotion.java）。
func TestBlockMotionMatchesOfficialSnapshot(t *testing.T) {
	file, err := os.Open("testdata/block_motion_1.21.11.txt.gz")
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
		wantMotion := fields[1] == "1"
		if got := BlockStateBlocksMotion(uint16(id)); got != wantMotion {
			t.Fatalf("状态 %d blocksMotion = %v, want %v", id, got, wantMotion)
		}
		wantSolid := fields[2] == "1"
		if got := BlockStateSolidRender(uint16(id)); got != wantSolid {
			t.Fatalf("状态 %d solidRender = %v, want %v", id, got, wantSolid)
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count != BlockMotionStateCount {
		t.Fatalf("官方快照状态数 = %d, BlockMotionStateCount = %d", count, BlockMotionStateCount)
	}
}
