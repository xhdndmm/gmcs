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

// TestCommandBlockImpulseRepeatAndChain 验证命令方块方块实体：
// 脉冲型在红石上升沿执行、重复型自动逐 tick 执行、连锁型沿相邻命令方块
// 触发，并通过 /data block 读写 Command/SuccessCount/Auto。
func TestCommandBlockImpulseRepeatAndChain(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	ground := hopperTestPad(t, instance, 4, 4, 6)
	x, y, z := 4, ground+1, 4
	commandState, ok := registry.BlockStateIDs["minecraft:command_block"]
	if !ok {
		t.Fatal("缺少 command_block 状态")
	}
	repeatState, ok := registry.BlockStateIDs["minecraft:repeating_command_block"]
	if !ok {
		t.Fatal("缺少 repeating_command_block 状态")
	}
	w := instance.testWorld()
	cbType, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:command_block")
	if !ok {
		t.Fatal("缺少 command_block 方块实体类型")
	}
	if !w.SetBlock(x, y, z, commandState) {
		t.Fatal("放置脉冲命令方块失败")
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{TypeID: cbType}); err != nil {
		t.Fatal(err)
	}
	// 通过 /data block 设置命令和连锁方块。
	chainState, _ := registry.BlockStateIDs["minecraft:chain_command_block"]
	if !w.SetBlock(5, y, 4, chainState) {
		t.Fatal("放置连锁命令方块失败")
	}
	if err := w.SetBlockEntity(5, y, 4, world.BlockEntity{TypeID: cbType}); err != nil {
		t.Fatal(err)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify block `+itoaTest(x)+` `+itoaTest(y)+` `+itoaTest(z)+` Command set "setblock 8 `+itoaTest(y)+` 4 minecraft:stone"`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Command modify block failed: %q", out)
	}
	instance.handleCommand(player, `/data modify block 5 `+itoaTest(y)+` 4 Command set "setblock 9 `+itoaTest(y)+` 4 minecraft:gold_block"`)
	buffer.Reset()
	instance.handleCommand(player, `/data get block `+itoaTest(x)+` `+itoaTest(y)+` `+itoaTest(z)+` Command`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "setblock 8") {
		t.Fatalf("Command block data get = %q", out)
	}
	// 相邻红石块给脉冲命令方块供电，触发其执行并继续触发相邻连锁方块。
	buffer.Reset()
	instance.handleCommand(player, `/setblock 3 `+itoaTest(y)+` 4 minecraft:redstone_block`)
	if out := sessionOutputText(t, buffer.Bytes()); strings.Contains(out, "失败") || strings.Contains(out, "未知") {
		t.Fatalf("redstone block placement failed: %q", out)
	}
	redstoneState, stateErr := registry.BlockStateID("minecraft:redstone_block")
	if stateErr != nil || w.BlockAt(3, y, 4) != redstoneState {
		t.Fatalf("redstone block not placed: state=%d want=%d err=%v", w.BlockAt(3, y, 4), redstoneState, stateErr)
	}
	wantCmd := "setblock 8 " + itoaTest(y) + " 4 minecraft:stone"
	if be, err := w.BlockEntityAt(x, y, z); err != nil || be.Command != wantCmd || be.TypeID != cbType {
		t.Fatalf("command block BE before redstone = %+v err=%v wantCmd=%q", be, err, wantCmd)
	}
	if !isCommandBlockState(w.BlockAt(x, y, z)) {
		t.Fatalf("command block state not recognized: %d", w.BlockAt(x, y, z))
	}
	if sig := instance.bestNeighborSignal(w, [3]int{x, y, z}); sig == 0 {
		t.Fatalf("command block neighbor signal = 0，redstone=%d cmd=%d", w.BlockAt(3, y, 4), w.BlockAt(x, y, z))
	}
	stone, _ := registry.BlockStateID("minecraft:stone")
	gold, _ := registry.BlockStateID("minecraft:gold_block")
	if got := w.BlockAt(8, y, 4); got != stone {
		t.Fatalf("脉冲命令方块执行结果 = %d, want stone %d", got, stone)
	}
	if got := w.BlockAt(9, y, 4); got != gold {
		t.Fatalf("连锁命令方块执行结果 = %d, want gold %d", got, gold)
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil || !entity.CommandBlockPowered || entity.SuccessCount <= 0 {
		t.Fatalf("脉冲命令方块状态 = %+v err=%v", entity, err)
	}
	// 重复命令方块 auto 模式每个 tick 执行。
	if !w.SetBlock(6, y, z, repeatState) {
		t.Fatal("放置重复命令方块失败")
	}
	if err := w.SetBlockEntity(6, y, z, world.BlockEntity{TypeID: cbType}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, `/data modify block 6 `+itoaTest(y)+` 4 Command set "setblock 10 `+itoaTest(y)+` 4 minecraft:diamond_block"`)
	instance.handleCommand(player, `/data modify block 6 `+itoaTest(y)+` 4 auto set 1b`)
	instance.tickCommandBlocks()
	diamond, _ := registry.BlockStateID("minecraft:diamond_block")
	if got := w.BlockAt(10, y, 4); got != diamond {
		t.Fatalf("重复命令方块 auto 执行结果 = %d, want diamond %d", got, diamond)
	}
	repEntity, _ := w.BlockEntityAt(6, y, z)
	if !repEntity.CommandBlockAuto || repEntity.SuccessCount <= 0 {
		t.Fatalf("重复命令方块保存字段 = %+v", repEntity)
	}
	_ = world.AirBlock
}

func itoaTest(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var digits [20]byte
	i := len(digits)
	for v > 0 {
		i--
		digits[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}
