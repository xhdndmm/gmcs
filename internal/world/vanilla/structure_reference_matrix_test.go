//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

const structureReferenceMatrixPath = "testdata/structure_reference_matrix.txt"

// TestStructureReferenceMatrix 为全部已接入结构定义生成固定种子/固定原点的
// 逐结构摘要矩阵（片段数、模板方块数、片段模板/原点/旋转摘要），作为结构
// 起点选择、jigsaw 展开与专用生成器的逐结构回归基准。官方逐方块残差仍由
// tools/vancmp 与 docs/VANILLA_DIFF_128.md 单独跟踪。
func TestStructureReferenceMatrix(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	overworld, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	endRouter, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(runtime.defs))
	for name := range runtime.defs {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) != 34 {
		t.Fatalf("structure definitions = %d, want 34", len(names))
	}
	update := os.Getenv("UPDATE_STRUCTURE_MATRIX") == "1"
	var golden map[string]string
	if !update {
		raw, err := os.ReadFile(structureReferenceMatrixPath)
		if err != nil {
			t.Fatal(err)
		}
		golden = make(map[string]string)
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "|", 3)
			if len(parts) != 3 {
				t.Fatalf("invalid structure matrix line: %q", line)
			}
			golden[parts[0]] = parts[1] + "|" + parts[2]
		}
	}
	var out strings.Builder
	out.WriteString("# structure reference matrix: name|type|pieces|blocks|sha256\n")
	out.WriteString("# seed=4321 origin=(0,0); UPDATE_STRUCTURE_MATRIX=1 可更新。\n")
	for _, name := range names {
		def := runtime.defs[name]
		router := overworld
		if def.Type == "minecraft:end_city" {
			router = endRouter
		}
		start := runtime.buildStructure(def, 4321, 0, 0, 0, 0, router)
		if start == nil || len(start.pieces) == 0 {
			t.Fatalf("结构 %s (%s) 在参考原点无法生成", name, def.Type)
		}
		hash := sha256.New()
		blocks := 0
		for index, piece := range start.pieces {
			templateBlocks := len(piece.blocks)
			templateSize := piece.size
			if piece.template != nil {
				templateBlocks = len(piece.template.Blocks)
				templateSize = piece.template.Size
			}
			if templateBlocks == 0 && piece.feature == "" && piece.fortress == nil && piece.monument == nil && piece.stronghold == nil && piece.mineshaft == nil && piece.scattered == nil && piece.igloo == nil && piece.oceanRuin == nil && len(piece.children) == 0 {
				t.Fatalf("结构 %s 片段 %d (%s) 既没有模板方块也没有专用生成器/地物", name, index, piece.templateName)
			}
			blocks += templateBlocks
			fmt.Fprintf(hash, "%d|%s|%s|%s|%v|%v|%d|%d|%d\n",
				index, piece.templateName, piece.name, piece.feature, piece.origin, piece.rotation, piece.placementPriorityForMatrix(), templateBlocks, templateSize[1])
			for _, child := range piece.children {
				childBlocks := len(child.blocks)
				if child.template != nil {
					childBlocks = len(child.template.Blocks)
				}
				blocks += childBlocks
				fmt.Fprintf(hash, "child|%s|%v|%d\n", child.templateName, child.origin, childBlocks)
			}
		}
		digest := hex.EncodeToString(hash.Sum(nil))
		line := fmt.Sprintf("%s|%s|%d|%d|%s", name, def.Type, len(start.pieces), blocks, digest)
		out.WriteString(line + "\n")
		if !update {
			expected, ok := golden[name]
			if !ok {
				t.Fatalf("缺少结构参考矩阵条目 %s（UPDATE_STRUCTURE_MATRIX=1 可更新）", name)
			}
			got := fmt.Sprintf("%s|%d|%d|%s", def.Type, len(start.pieces), blocks, digest)
			if got != expected {
				t.Fatalf("结构 %s 参考矩阵变化：got %s want %s", name, got, expected)
			}
		}
	}
	if update {
		if err := os.WriteFile(structureReferenceMatrixPath, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// placementPriorityForMatrix 把片段连接点优先级纳入摘要；不修改结构状态。
func (p structurePiece) placementPriorityForMatrix() int {
	maxPriority := 0
	for _, connector := range p.connectors {
		if connector.placementPriority > maxPriority {
			maxPriority = connector.placementPriority
		}
	}
	return maxPriority
}
