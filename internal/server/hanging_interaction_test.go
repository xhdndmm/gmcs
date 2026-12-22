//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestItemFrameDropsWhenSupportRemoved 验证物品展示框在支撑墙被移除后消失，
// 掉落展示框本体与内容物（原版 ItemFrame.survives 支撑判定）。
func TestItemFrameDropsWhenSupportRemoved(t *testing.T) {
	instance := f25PaintingTestServer(t)
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(spawnX)+6, int(spawnY)+5, int(spawnZ)+6
	// 清出空间。
	for dx := 0; dx <= 2; dx++ {
		for dy := -1; dy <= 2; dy++ {
			for dz := -1; dz <= 1; dz++ {
				w.SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	stone := registry.BlockStateIDs["minecraft:stone"]
	if !w.SetBlock(baseX, baseY, baseZ, stone) {
		t.Fatal("放置支撑墙失败")
	}
	player, _ := f25PaintingTestPlayer(instance, world.DimensionOverworld,
		float64(baseX)+1.5, float64(baseY), float64(baseZ)+2.5)
	players := []*session{player}
	instance.playersSnap.Store(&players)
	frameItem, err := item.FromName("minecraft:item_frame", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), frameItem)
	if !instance.tryPlaceItemFrame(player, w, world.DimensionOverworld, protocol.UseItemOn{
		X: baseX, Y: baseY, Z: baseZ, Direction: 5,
	}, stone) {
		t.Fatal("展示框放置失败")
	}
	var frame *frameEntity
	instance.entityMu.Lock()
	for _, f := range instance.frames {
		frame = f
	}
	instance.entityMu.Unlock()
	if frame == nil {
		t.Fatal("展示框实体缺失")
	}
	// 放入物品，验证支撑移除同时掉落框与内容物。
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:diamond", 1))
	if !instance.tryUseItemFrame(player, frame.ID, 0) {
		t.Fatal("展示框放入物品失败")
	}
	beforeItems := len(instance.items)
	w.SetBlock(baseX, baseY, baseZ, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, baseX, baseY, baseZ, int32(world.AirBlock))
	instance.entityMu.Lock()
	count := len(instance.frames)
	afterItems := len(instance.items)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("支撑移除后展示框仍存在：%d", count)
	}
	if afterItems-beforeItems < 2 {
		t.Fatalf("展示框应掉落框与内容物：增加 %d 个掉落物", afterItems-beforeItems)
	}
}

// TestItemFrameDropsWhenSpaceOccupied 验证展示框所在空气格被方块侵入后移除。
func TestItemFrameDropsWhenSpaceOccupied(t *testing.T) {
	instance := f25PaintingTestServer(t)
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(spawnX)+6, int(spawnY)+6, int(spawnZ)-6
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(baseX, baseY, baseZ, stone)
	for dy := -1; dy <= 2; dy++ {
		w.SetBlock(baseX+1, baseY+dy, baseZ, world.AirBlock)
	}
	player, _ := f25PaintingTestPlayer(instance, world.DimensionOverworld,
		float64(baseX)+1.5, float64(baseY), float64(baseZ)+2.5)
	players := []*session{player}
	instance.playersSnap.Store(&players)
	frameItem, _ := item.FromName("minecraft:item_frame", 1)
	player.inventory.Set(player.selectedHotbarSlot(), frameItem)
	if !instance.tryPlaceItemFrame(player, w, world.DimensionOverworld, protocol.UseItemOn{
		X: baseX, Y: baseY, Z: baseZ, Direction: 5,
	}, stone) {
		t.Fatal("展示框放置失败")
	}
	w.SetBlock(baseX+1, baseY, baseZ, stone)
	instance.broadcastBlockUpdate(world.DimensionOverworld, baseX+1, baseY, baseZ, int32(stone))
	instance.entityMu.Lock()
	count := len(instance.frames)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("占位被占后展示框仍存在：%d", count)
	}
}

// TestItemFramePlacementRejectsNonSolidSupport 验证火把等非 solid 方块不能
// 支撑物品展示框（原版 ItemFrame.survives：isSolid 或红石二极管）。
func TestItemFramePlacementRejectsNonSolidSupport(t *testing.T) {
	instance := f25PaintingTestServer(t)
	w := instance.testWorld()
	x, y, z := 0, 100, 0
	torch := registry.BlockStateIDs["minecraft:torch"]
	if !w.SetBlock(x, y, z, torch) {
		t.Fatal("放置火把失败")
	}
	player, _ := f25PaintingTestPlayer(instance, world.DimensionOverworld, 1.5, float64(y), 1.5)
	frameItem, _ := item.FromName("minecraft:item_frame", 1)
	player.inventory.Set(player.selectedHotbarSlot(), frameItem)
	if instance.tryPlaceItemFrame(player, w, world.DimensionOverworld, protocol.UseItemOn{
		X: x, Y: y, Z: z, Direction: 5,
	}, torch) {
		t.Fatal("火把不应能支撑物品展示框")
	}
	if len(instance.frames) != 0 {
		t.Fatal("失败的展示框放置生成了实体")
	}
}

// TestExplosionRemovesPaintingsAndFramesWithSupport 验证爆炸批量摧毁支撑墙后
// 画与物品展示框都会被复核移除（explode 不逐格 broadcastBlockUpdate，需要显式刷新）。
func TestExplosionRemovesPaintingsAndFramesWithSupport(t *testing.T) {
	instance := f25PaintingTestServer(t)
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(spawnX)+8, int(spawnY)+5, int(spawnZ)+8
	stone := registry.BlockStateIDs["minecraft:stone"]
	for dx := 0; dx <= 4; dx++ {
		for dy := -1; dy <= 3; dy++ {
			for dz := -1; dz <= 1; dz++ {
				w.SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	// 展示框支撑墙与占位。
	if !w.SetBlock(baseX, baseY, baseZ, stone) {
		t.Fatal("放置支撑墙失败")
	}
	player, _ := f25PaintingTestPlayer(instance, world.DimensionOverworld,
		float64(baseX)+1.5, float64(baseY)+1, float64(baseZ)+2.5)
	players := []*session{player}
	instance.playersSnap.Store(&players)
	frameItem, _ := item.FromName("minecraft:item_frame", 1)
	player.inventory.Set(player.selectedHotbarSlot(), frameItem)
	if !instance.tryPlaceItemFrame(player, w, world.DimensionOverworld, protocol.UseItemOn{
		X: baseX, Y: baseY, Z: baseZ, Direction: 5,
	}, stone) {
		t.Fatal("展示框放置失败")
	}
	// 画：直接插入一个 1x1 变体画，支撑墙在 baseX+3。
	variant := f25PaintingVariantID(t, "minecraft:alban")
	// alban 尺寸 1x1；锚点固定在支撑墙东侧空气格。
	p := &paintingEntity{
		ID: instance.entityIDs.Add(1), Dim: world.DimensionOverworld,
		X: float64(baseX+3) + 1.5, Y: float64(baseY) + 0.5, Z: float64(baseZ) + 0.5,
		Direction: 5, Variant: variant,
	}
	if !w.SetBlock(baseX+3, baseY, baseZ, stone) {
		t.Fatal("放置画支撑墙失败")
	}
	f25PaintingInsert(instance, p)
	if !paintingSpaceValid(w, p, true) {
		t.Fatal("测试画空间应有效")
	}
	// 在两面墙之间引爆，确保两处支撑都被炸毁。
	instance.explode(world.DimensionOverworld, float64(baseX)+2.5, float64(baseY)+0.5,
		float64(baseZ)+0.5, 2.5, 1, "Tnt", false)
	instance.entityMu.Lock()
	frameCount := len(instance.frames)
	paintingCount := len(instance.paintings)
	instance.entityMu.Unlock()
	if frameCount != 0 {
		t.Fatalf("爆炸摧毁支撑后展示框仍存在：%d", frameCount)
	}
	if paintingCount != 0 {
		t.Fatalf("爆炸摧毁支撑后画仍存在：%d", paintingCount)
	}
}
