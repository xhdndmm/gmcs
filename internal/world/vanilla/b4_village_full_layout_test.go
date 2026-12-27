//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestVillageJigsawMatchesVanillaAllPieces 锁定官方 1.21.11、seed=4321、
// village_plains 起点 (-136,73) 的全部 174 个 StructureStart 片段。
// 基准直接来自官方区块 NBT 的 structures.starts.Children：模板名、PosX/Y/Z、
// BB 尺寸与 rotation。它覆盖 jigsaw 展开后的完整片段列表，而不只是前缀。
func TestVillageJigsawMatchesVanillaAllPieces(t *testing.T) {
	raw, err := os.ReadFile("testdata/village_plains_4321_-136_73_pieces.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 174 {
		t.Fatalf("官方片段基准行数=%d, want 174", len(lines))
	}

	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	setIndex := -1
	for index, set := range runtime.sets {
		for _, entry := range set.Structures {
			if entry.Name == "minecraft:village_plains" {
				setIndex = index
				break
			}
		}
		if setIndex >= 0 {
			break
		}
	}
	if setIndex < 0 {
		t.Fatal("village_plains structure set missing")
	}
	start := runtime.buildStart(4321, setIndex, -136, 73, biomes, router)
	if start == nil || len(start.pieces) != len(lines) {
		t.Fatalf("gmcs 片段数=%v, want %d", len(start.pieces), len(lines))
	}

	for index, line := range lines {
		// Windows 检出可能把 testdata 转为 CRLF；去掉行尾 \r 后再解析。
		line = strings.TrimSuffix(line, "\r")
		fields := strings.Split(line, "\t")
		if len(fields) != 9 {
			t.Fatalf("基准第 %d 行字段数=%d: %q", index, len(fields), line)
		}
		number := func(value string) int {
			n, err := strconv.Atoi(value)
			if err != nil {
				t.Fatalf("基准第 %d 行整数 %q 无效: %v", index, value, err)
			}
			return n
		}
		wantTemplate := fields[1]
		wantPos := [3]int{number(fields[2]), number(fields[3]), number(fields[4])}
		wantSize := [3]int{number(fields[5]), number(fields[6]), number(fields[7])}
		wantRotation := templateRotation(number(fields[8]))
		piece := start.pieces[index]
		if piece.templateName != wantTemplate || piece.position != wantPos ||
			piece.size != wantSize || piece.rotation != wantRotation {
			t.Fatalf("piece %d: got template=%q pos=%v size=%v rotation=%d; want template=%q pos=%v size=%v rotation=%d",
				index, piece.templateName, piece.position, piece.size, piece.rotation,
				wantTemplate, wantPos, wantSize, wantRotation)
		}
	}
}
