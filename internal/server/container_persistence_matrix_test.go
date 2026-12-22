//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestContainerBlockEntitiesPersistAcrossReopen 覆盖容器/处理型方块实体在
// “保存 → 关闭世界 → 重新打开”后的完整恢复：箱子物品、熔炉/酿造台/营火
// 进度与槽位、堆肥桶 level7 计划刻重建、漏斗物品与传送冷却，以及重开后
// 漏斗继续向箱子搬运。
func TestContainerBlockEntitiesPersistAcrossReopen(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := first.testWorld()
	x0, y0, z0 := buildSpotNearSpawn(t, first)
	dim := world.DimensionOverworld
	// 清出测试区域。
	for dx := -1; dx <= 10; dx++ {
		for dy := -1; dy <= 3; dy++ {
			for dz := -1; dz <= 3; dz++ {
				w.SetBlock(x0+dx, y0+dy, z0+dz, world.AirBlock)
			}
		}
	}
	for dx := -1; dx <= 10; dx++ {
		for dz := -1; dz <= 3; dz++ {
			w.SetBlock(x0+dx, y0-1, z0+dz, world.StoneBlock)
		}
	}

	// 1) 箱子：直接写方块实体内容。
	chestX, chestY, chestZ := x0, y0, z0
	placeBlockAt(t, first, chestX, chestY, chestZ, "minecraft:chest")
	chestType, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chest")
	if !ok {
		t.Fatal("缺少箱子方块实体类型")
	}
	seedStack := testStack(t, "minecraft:diamond", 3)
	if err := w.SetBlockEntity(chestX, chestY, chestZ, world.BlockEntity{
		TypeID: chestType, Items: []world.ContainerItem{containerItemFromStack(seedStack)},
	}); err != nil {
		t.Fatal(err)
	}

	// 2) 熔炉：槽位与进度。
	furnaceX, furnaceY, furnaceZ := x0+2, y0, z0
	placeBlockAt(t, first, furnaceX, furnaceY, furnaceZ, "minecraft:furnace")
	furnace := first.registerFurnace(dim, furnaceX, furnaceY, furnaceZ)
	if furnace == nil {
		t.Fatal("熔炉注册失败")
	}
	furnace.mu.Lock()
	furnace.slots[0] = testStack(t, "minecraft:iron_ore", 2)
	furnace.slots[1] = testStack(t, "minecraft:coal", 1)
	furnace.burnRemaining = 123
	furnace.burnTotal = 200
	furnace.cookProgress = 77
	furnace.cookTotal = 200
	furnace.mu.Unlock()
	first.flushFurnace(furnace)

	// 3) 酿造台：药水/材料/燃料与进度。
	brewX, brewY, brewZ := x0+4, y0, z0
	placeBlockAt(t, first, brewX, brewY, brewZ, "minecraft:brewing_stand")
	brew := first.registerBrewing(dim, brewX, brewY, brewZ)
	if brew == nil {
		t.Fatal("酿造台注册失败")
	}
	potionID := mustItemID(t, "minecraft:potion")
	wartID := mustItemID(t, "minecraft:nether_wart")
	blazeID := mustItemID(t, "minecraft:blaze_powder")
	brew.mu.Lock()
	brew.slots[0] = item.Stack{ItemID: potionID, Count: 1, PotionID: registry.PotionHealing + 1}
	brew.slots[3] = item.Stack{ItemID: wartID, Count: 2}
	brew.slots[4] = item.Stack{ItemID: blazeID, Count: 3}
	brew.brewTime = 222
	brew.fuel = 4
	brew.mu.Unlock()
	first.flushBrewing(brew)

	// 4) 营火：食物槽与烹饪进度。
	campX, campY, campZ := x0+6, y0, z0
	placeBlockAt(t, first, campX, campY, campZ, campfireBlockName)
	camp := first.registerCampfire(dim, campX, campY, campZ)
	if camp == nil {
		t.Fatal("营火注册失败")
	}
	beefID := mustItemID(t, "minecraft:beef")
	camp.mu.Lock()
	camp.slots[0] = item.Stack{ItemID: beefID, Count: 1}
	camp.progress[0] = 150
	camp.total[0] = 600
	camp.mu.Unlock()
	first.flushCampfire(camp)

	// 5) 堆肥桶：level 7 定时转换在重开/加载区块后应重新登记。
	compX, compY, compZ := x0+8, y0, z0
	compState, ok := composterStateWithLevel(7)
	if !ok {
		t.Fatal("缺少 composter level=7 状态")
	}
	if !w.SetBlock(compX, compY, compZ, compState) {
		t.Fatal("放置堆肥桶失败")
	}

	// 6) 漏斗：物品与冷却，并位于箱子上方以便重开后继续搬运。
	hopperX, hopperY, hopperZ := chestX, chestY+1, chestZ
	placeBlockAt(t, first, hopperX, hopperY, hopperZ, hopperBlockName)
	hopper := first.registerHopper(dim, hopperX, hopperY, hopperZ)
	if hopper == nil {
		t.Fatal("漏斗注册失败")
	}
	hopper.mu.Lock()
	hopper.slots[0] = testStack(t, "minecraft:stone", 4)
	hopper.cooldown = 8
	hopper.mu.Unlock()
	first.flushHopper(hopper)

	if err := first.closeWorlds(); err != nil {
		t.Fatal(err)
	}

	// 重新启动同一世界目录。
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	w2 := second.testWorld()
	// 显式读取各位置以确保区块加载进入内存。
	for _, pos := range [][3]int{
		{chestX, chestY, chestZ}, {furnaceX, furnaceY, furnaceZ},
		{brewX, brewY, brewZ}, {campX, campY, campZ},
		{compX, compY, compZ}, {hopperX, hopperY, hopperZ},
	} {
		_ = w2.BlockAt(pos[0], pos[1], pos[2])
	}

	// 箱子内容。
	chestEntity, err := w2.BlockEntityAt(chestX, chestY, chestZ)
	if err != nil || len(chestEntity.Items) == 0 {
		t.Fatalf("重开后箱子内容缺失：%+v err=%v", chestEntity, err)
	}
	if got := stackFromContainer(chestEntity.Items[0]); got.ItemID != seedStack.ItemID || got.Count != 3 {
		t.Fatalf("重开后箱子物品 = %+v, want diamond×3", got)
	}

	// 熔炉进度与槽位：扫描注册后从方块实体恢复。
	second.scanFurnaces()
	second.furnaceMu.Lock()
	furnace2 := second.furnaces[containerKey{dim: dim, x: furnaceX, y: furnaceY, z: furnaceZ}]
	second.furnaceMu.Unlock()
	if furnace2 == nil {
		t.Fatal("重开后熔炉未注册")
	}
	furnace2.mu.Lock()
	if furnace2.burnRemaining != 123 || furnace2.cookProgress != 77 ||
		furnace2.slots[0].ItemID == 0 || furnace2.slots[0].Count != 2 ||
		furnace2.slots[1].ItemID == 0 || furnace2.slots[1].Count != 1 {
		furnace2.mu.Unlock()
		t.Fatalf("重开后熔炉状态错误")
	}
	furnace2.mu.Unlock()

	// 酿造台。
	second.scanBrewingStands()
	second.brewingMu.Lock()
	brew2 := second.brewings[containerKey{dim: dim, x: brewX, y: brewY, z: brewZ}]
	second.brewingMu.Unlock()
	if brew2 == nil {
		t.Fatal("重开后酿造台未注册")
	}
	brew2.mu.Lock()
	if brew2.brewTime != 222 || brew2.fuel != 4 ||
		brew2.slots[0].PotionID != registry.PotionHealing+1 ||
		brew2.slots[3].ItemID != wartID || brew2.slots[3].Count != 2 ||
		brew2.slots[4].ItemID != blazeID || brew2.slots[4].Count != 3 {
		brew2.mu.Unlock()
		t.Fatalf("重开后酿造台状态错误")
	}
	brew2.mu.Unlock()

	// 营火。
	second.scanCampfires()
	second.campfireMu.Lock()
	camp2 := second.campfires[containerKey{dim: dim, x: campX, y: campY, z: campZ}]
	second.campfireMu.Unlock()
	if camp2 == nil {
		t.Fatal("重开后营火未注册")
	}
	camp2.mu.Lock()
	if camp2.slots[0].ItemID != beefID || camp2.progress[0] != 150 || camp2.total[0] != 600 {
		camp2.mu.Unlock()
		t.Fatalf("重开后营火状态错误")
	}
	camp2.mu.Unlock()

	// 堆肥桶：加载区块后登记 20 tick 计划刻，到期变 level 8。
	second.registerLoadedChunkBlocks()
	second.gameTicks.Add(25)
	second.tickComposters()
	if got := composterLevelOf(w2.BlockAt(compX, compY, compZ)); got != 8 {
		t.Fatalf("重开后堆肥桶 level = %d, want 8", got)
	}

	// 漏斗：恢复物品与冷却；冷却结束后继续向下方箱子搬运。
	second.scanHoppers()
	second.hopperMu.Lock()
	hopper2 := second.hoppers[containerKey{dim: dim, x: hopperX, y: hopperY, z: hopperZ}]
	second.hopperMu.Unlock()
	if hopper2 == nil {
		t.Fatal("重开后漏斗未注册")
	}
	hopper2.mu.Lock()
	if hopper2.slots[0].ItemID == 0 || hopper2.slots[0].Count != 4 || hopper2.cooldown != 8 {
		hopper2.mu.Unlock()
		t.Fatalf("重开后漏斗状态错误")
	}
	hopper2.mu.Unlock()
	for i := 0; i < 10; i++ {
		second.tickHoppers()
	}
	hopper2.mu.Lock()
	remaining := hopper2.slots[0].Count
	hopper2.mu.Unlock()
	if remaining != 3 {
		t.Fatalf("重开后漏斗未继续搬运：剩余 %d, want 3", remaining)
	}
	chestAfter, err := w2.BlockEntityAt(chestX, chestY, chestZ)
	if err != nil {
		t.Fatal(err)
	}
	totalChestItems := int32(0)
	for _, ci := range chestAfter.Items {
		totalChestItems += ci.Count
	}
	if totalChestItems != 4 {
		t.Fatalf("重开后箱子物品总数 = %d, want 4（原 3 + 漏斗搬入 1）", totalChestItems)
	}
}
