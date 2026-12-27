//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestTemplateSharedRandomConsumesRandomizableContainerOnce 锁定原版
// StructureTemplate.placeInWorld 的共享随机流消耗：当前区块内每个带 NBT 的
// RandomizableContainer 方块实体（含未声明 LootTable 的容器）消耗一次
// nextLong 写入 LootTableSeed；无 NBT 方块、非容器方块实体与区块外方块不消耗。
func TestTemplateSharedRandomConsumesRandomizableContainerOnce(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chestNBT := nbtCompound{
		"id":        "minecraft:chest",
		"LootTable": "minecraft:chests/abandoned_mineshaft",
	}
	template := &structureTemplate{
		Size: [3]int{6, 1, 1},
		Palette: []SurfaceBlock{
			{Name: "minecraft:chest"},
			{Name: "minecraft:barrel"},
			{Name: "minecraft:oak_sign"},
		},
		Blocks: []templateBlock{
			{Pos: [3]int{1, 0, 1}, State: 0, NBT: chestNBT},
			{Pos: [3]int{2, 0, 1}, State: 1, NBT: nbtCompound{"id": "minecraft:barrel"}},
			{Pos: [3]int{3, 0, 1}, State: 0},
			{Pos: [3]int{4, 0, 1}, State: 2, NBT: nbtCompound{"id": "minecraft:oak_sign"}},
			{Pos: [3]int{20, 0, 1}, State: 0, NBT: chestNBT},
		},
	}
	shared := newLegacyRandom(42)
	placeTemplateWithWorldProjectionAnchor(chunk, nil, template, 0, 64, 0, rotateNone, false,
		newLegacyRandom(1), shared, "rigid", [3]int{}, true)

	want := newLegacyRandom(42)
	want.nextLong()
	want.nextLong()
	if got, expected := shared.nextLong(), want.nextLong(); got != expected {
		t.Fatalf("共享随机流未精确消耗两次 nextLong：got %d want %d", got, expected)
	}
}

// TestPlaceStructurePiecesSkipsNonIntersectingPieceSharedRandom 锁定
// StructureStart.placeInChunk 的区块相交门控：区块外片段不放置也不消耗共享
// 随机流，相交片段中的容器仍消耗一次 nextLong。
func TestPlaceStructurePiecesSkipsNonIntersectingPieceSharedRandom(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:chest"}},
		Blocks: []templateBlock{{
			Pos: [3]int{0, 0, 0}, State: 0,
			NBT: nbtCompound{"id": "minecraft:chest", "LootTable": "minecraft:chests/abandoned_mineshaft"},
		}},
	}
	outside := structurePiece{
		template: template, templateName: "test:outside",
		origin: [3]int{100, 64, 100}, size: [3]int{1, 1, 1},
	}
	shared := newLegacyRandom(7)
	router.placeStructurePieces(chunk, []structurePiece{outside}, nil, shared, nil, true)
	if got := shared.nextLong(); got != newLegacyRandom(7).nextLong() {
		t.Fatal("区块外片段不应消耗共享随机流")
	}

	inside := structurePiece{
		template: template, templateName: "test:inside",
		origin: [3]int{1, 64, 1}, size: [3]int{1, 1, 1},
	}
	shared = newLegacyRandom(7)
	router.placeStructurePieces(chunk, []structurePiece{inside}, nil, shared, nil, true)
	want := newLegacyRandom(7)
	want.nextLong()
	if got, expected := shared.nextLong(), want.nextLong(); got != expected {
		t.Fatalf("区块内容器片段应消耗一次 nextLong：got %d want %d", got, expected)
	}
}
