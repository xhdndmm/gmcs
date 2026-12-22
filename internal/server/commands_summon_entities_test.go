//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

// TestSummonSimpleEntities 验证 /summon 支持 tnt/item/experience_orb/
// falling_block 等常见非生物实体及其基础 NBT 字段。
func TestSummonSimpleEntities(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)

	instance.handleCommand(player, "/summon minecraft:tnt 4 70 4 {Fuse:40}")
	instance.entityMu.Lock()
	var tnt *primedTnt
	for _, candidate := range instance.tnts {
		tnt = candidate
	}
	instance.entityMu.Unlock()
	if tnt == nil || tnt.Fuse != 40 || tnt.X != 4.5 || tnt.Y != 70 || tnt.Z != 4.5 {
		t.Fatalf("/summon tnt 结果 = %+v", tnt)
	}

	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:item 5 70 5 {Item:{id:"minecraft:diamond",count:3},PickupDelay:7}`)
	instance.entityMu.Lock()
	var gotItem *itemEntity
	for _, candidate := range instance.items {
		gotItem = candidate
	}
	instance.entityMu.Unlock()
	if gotItem == nil || gotItem.Stack.Count != 3 || gotItem.PickupDelayTicks != 7 {
		t.Fatalf("/summon item 结果 = %+v", gotItem)
	}
	if name, _ := registry.ItemName(gotItem.Stack.ItemID); name != "minecraft:diamond" {
		t.Fatalf("/summon item id = %q, want diamond", name)
	}

	buffer.Reset()
	instance.handleCommand(player, "/summon minecraft:experience_orb 6 70 6 {Value:17}")
	instance.entityMu.Lock()
	var orbValue int32
	for _, orb := range instance.xpOrbs {
		orbValue = orb.Value
	}
	instance.entityMu.Unlock()
	if orbValue != 17 {
		t.Fatalf("/summon experience_orb Value = %d, want 17", orbValue)
	}

	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:falling_block 7 70 7 {BlockState:{Name:"minecraft:sand"}}`)
	instance.entityMu.Lock()
	var falling *fallingBlock
	for _, f := range instance.fallingBlocks {
		falling = f
	}
	instance.entityMu.Unlock()
	wantState, ok := registry.BlockStateIDs["minecraft:sand"]
	if !ok {
		t.Fatal("sand state missing")
	}
	if falling == nil || falling.State != wantState || falling.X != 7.5 || falling.Y != 70 || falling.Z != 7.5 {
		t.Fatalf("/summon falling_block 结果 = %+v", falling)
	}

	// 闪电实体：/summon lightning_bolt 立即触发落雷实体。
	buffer.Reset()
	instance.handleCommand(player, "/summon minecraft:lightning_bolt 10 70 10")
	instance.entityMu.Lock()
	bolts := len(instance.lightningBolts)
	instance.entityMu.Unlock()
	if bolts != 1 {
		t.Fatalf("/summon lightning_bolt 后闪电实体数 = %d, want 1", bolts)
	}

	// 载具：矿车与船通过 vehicleSpec/实体类型注册表生成。
	buffer.Reset()
	instance.handleCommand(player, "/summon minecraft:minecart 9 70 9")
	instance.entityMu.Lock()
	vehicleCount := len(instance.vehicles)
	instance.entityMu.Unlock()
	if vehicleCount != 1 {
		t.Fatalf("/summon minecart 后载具数 = %d, want 1", vehicleCount)
	}

	buffer.Reset()
	instance.handleCommand(player, "/summon minecraft:item 8 70 8 {Item:{id:\"minecraft:not_a_block\",count:1}}")
	if out := sessionOutputText(t, buffer.Bytes()); out == "" {
		t.Fatal("无效 /summon item 没有报错")
	}
}
