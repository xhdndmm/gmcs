//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

// TestPlaceTemplateBlockEntitiesMergeClearExisting 验证模板放置的方块实体
// 合并到世界已有方块实体时保留未覆盖槽位，clear 修改器即使方块状态未变也
// 会显式移除已有方块实体；未知方块实体类型被安全忽略。
func TestPlaceTemplateBlockEntitiesMergeClearExisting(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	ground := hopperTestPad(t, instance, 2, 2, 4)
	x, y, z := 2, ground+1, 2
	placeBlockAt(t, instance, x, y, z, "minecraft:chest")
	chestType, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chest")
	if !ok {
		t.Fatal("缺少箱子方块实体类型")
	}
	apple, err := item.FromName("minecraft:apple", 3)
	if err != nil {
		t.Fatal(err)
	}
	appleID, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: chestType,
		Items: []world.ContainerItem{{
			ItemID: appleID, Count: apple.Count,
		}},
	}); err != nil {
		t.Fatal(err)
	}

	// append_loot 只提供 LootTable，合并后已有苹果槽位应保留。
	changed, err := instance.applyPlacementBlockEntities(world.DimensionOverworld, w, []vanilla.TemplateBlockEntityChange{{
		X: x, Y: y, Z: z,
		Entity: vanilla.GeneratedBlockEntity{
			Type:      "minecraft:chest",
			LootTable: "minecraft:chests/simple_dungeon",
		},
	}})
	if err != nil || changed != 1 {
		t.Fatalf("合并方块实体 changed=%d err=%v", changed, err)
	}
	merged, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if merged.TypeID != chestType || merged.LootTable != "minecraft:chests/simple_dungeon" {
		t.Fatalf("合并后方块实体 = %+v", merged)
	}
	if len(merged.Items) != 1 || merged.Items[0].ItemID != appleID || merged.Items[0].Count != 3 {
		t.Fatalf("合并丢失已有物品槽位: %+v", merged.Items)
	}

	// 显式 clear 移除已有方块实体。
	changed, err = instance.applyPlacementBlockEntities(world.DimensionOverworld, w, []vanilla.TemplateBlockEntityChange{{
		X: x, Y: y, Z: z, Clear: true,
	}})
	if err != nil || changed != 1 {
		t.Fatalf("清除方块实体 changed=%d err=%v", changed, err)
	}
	cleared, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.TypeID != 0 || !cleared.Empty() {
		t.Fatalf("clear 后方块实体仍存在: %+v", cleared)
	}

	// 未知方块实体类型不写入且不报错。
	changed, err = instance.applyPlacementBlockEntities(world.DimensionOverworld, w, []vanilla.TemplateBlockEntityChange{{
		X: x, Y: y, Z: z,
		Entity: vanilla.GeneratedBlockEntity{Type: "minecraft:unknown_entity"},
	}})
	if err != nil || changed != 0 {
		t.Fatalf("未知方块实体 changed=%d err=%v, want 0/nil", changed, err)
	}
}

// TestPlaceTemplateSignStyleMerge 验证结构模板告示牌样式经
// BlockEntityFromVanilla/MergePlacedBlockEntity 写入世界方块实体，并保留
// 已有文本槽位当 incoming 只提供样式时。
func TestPlaceTemplateSignStyleMerge(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	ground := hopperTestPad(t, instance, 2, 2, 4)
	x, y, z := 2, ground+1, 2
	placeBlockAt(t, instance, x, y, z, "minecraft:oak_sign")
	signType, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:sign")
	if !ok {
		t.Fatal("缺少告示牌方块实体类型")
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: signType, FrontText: [4]string{"old", "", "", ""},
	}); err != nil {
		t.Fatal(err)
	}
	changed, err := instance.applyPlacementBlockEntities(world.DimensionOverworld, w, []vanilla.TemplateBlockEntityChange{{
		X: x, Y: y, Z: z,
		Entity: vanilla.GeneratedBlockEntity{
			Type: "minecraft:oak_sign", HasSignStyle: true,
			SignFrontColor: 14, SignFrontGlowing: true, SignBackColor: 11,
			SignBackGlowing: true, SignWaxed: true,
			SignFrontFiltered: [4]string{"safe", "", "", ""},
		},
	}})
	if err != nil || changed != 1 {
		t.Fatalf("告示牌样式放置 changed=%d err=%v", changed, err)
	}
	got, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if !got.HasSignStyle || got.SignFrontColor != 14 || !got.SignFrontGlowing ||
		got.SignBackColor != 11 || !got.SignBackGlowing || !got.SignWaxed ||
		got.FrontText != ([4]string{"old", "", "", ""}) ||
		got.SignFrontFiltered != ([4]string{"safe", "", "", ""}) {
		t.Fatalf("合并告示牌样式 = %+v", got)
	}
}
