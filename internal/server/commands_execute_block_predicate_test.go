//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestExecuteIfBlockStatePredicate 验证 /execute if|unless block 支持方块
// 状态属性子集匹配（例如 lever[facing=east]）。
func TestExecuteIfBlockStatePredicate(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	w := instance.testWorld()
	leverEast, ok := registry.BlockStateWithProps("minecraft:lever",
		map[string]string{"face": "floor", "facing": "east", "powered": "false"})
	if !ok {
		t.Fatal("lever facing=east state missing")
	}
	if !w.SetBlock(4, 70, 4, leverEast) {
		t.Fatal("SetBlock lever failed")
	}
	stone := registry.BlockStateIDs["minecraft:stone"]
	instance.handleCommand(player, "/execute if block 4 70 4 minecraft:lever[facing=east] run setblock 5 70 5 minecraft:stone")
	if w.BlockAt(5, 70, 5) != stone {
		t.Fatal("facing=east 谓词应匹配并执行 setblock")
	}
	instance.handleCommand(player, "/execute if block 4 70 4 minecraft:lever[facing=west] run setblock 6 70 6 minecraft:stone")
	if w.BlockAt(6, 70, 6) != world.AirBlock {
		t.Fatal("facing=west 谓词不应匹配")
	}
	instance.handleCommand(player, "/execute unless block 4 70 4 minecraft:lever[facing=west] run setblock 7 70 7 minecraft:stone")
	if w.BlockAt(7, 70, 7) != stone {
		t.Fatal("unless 应匹配反向条件并执行 setblock")
	}
	// 无效属性/未知方块应报错而不是静默通过。
	buffer.Reset()
	instance.handleCommand(player, "/execute if block 4 70 4 minecraft:not_a_block[a=b] run setblock 8 70 8 minecraft:stone")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未知方块") {
		t.Fatalf("未知方块错误输出 = %q", out)
	}
	if w.BlockAt(8, 70, 8) != world.AirBlock {
		t.Fatal("未知方块条件不应执行")
	}
}
