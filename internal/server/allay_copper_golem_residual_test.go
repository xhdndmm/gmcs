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

// 本文件覆盖 Allay/铜傀儡本批残差：Allay 到期把物品交给玩家物品栏、
// 无安全落点时保留物品、Allay/铜傀儡携带与氧化状态持久化、铜傀儡向
// 铜箱子投递。测试名与辅助函数统一使用 f20Allay 前缀，便于本批回归筛选。

// f20AllayTestRegisterPlayer 把测试会话加入在线列表并刷新无锁快照；
// tickMobs 只从 playerSnapshot 读取玩家，直接构造的 session 不会被看到。
func f20AllayTestRegisterPlayer(t *testing.T, instance *Server, player *session) {
	t.Helper()
	instance.mu.Lock()
	instance.players[player.uuid] = player
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	t.Cleanup(func() {
		instance.mu.Lock()
		if instance.players[player.uuid] == player {
			delete(instance.players, player.uuid)
		}
		instance.publishPlayersSnapshotLocked()
		instance.mu.Unlock()
	})
}

// f20AllayTestGroundCount 返回地面上指定物品的总数量。
func f20AllayTestGroundCount(instance *Server, name string) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	total := int32(0)
	for _, entity := range instance.items {
		if itemName, _ := registry.ItemName(entity.Stack.ItemID); itemName == name {
			total += entity.Stack.Count
		}
	}
	return total
}

// f20AllayTestHeld 返回 Allay 当前携带物品的副本。
func f20AllayTestHeld(instance *Server, allay *mob) item.Stack {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return allay.AllayHeld
}

// f20AllayTestMobByKind 返回指定类型的第一只生物；测试失败时终止。
func f20AllayTestMobByKind(t *testing.T, instance *Server, kind mobKind) *mob {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, candidate := range instance.mobs {
		if candidate.Kind == kind {
			return candidate
		}
	}
	t.Fatalf("没有找到生物 %s", mobKinds[kind].name)
	return nil
}

// f20AllayTestPersistenceServer 创建一个使用临时世界目录的服务器。
func f20AllayTestPersistenceServer(t *testing.T) (*Server, config.Config) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	return instance, cfg
}

// f20AllayTestRestart 保存实体、关闭旧世界并按同一目录新建服务器。
func f20AllayTestRestart(t *testing.T, first *Server, cfg config.Config) *Server {
	t.Helper()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.testWorld().Close() })
	return second
}

// f20AllayTestPlaceCopperChest 放置单格铜箱子并写入空方块实体；
// 返回按需构造的容器定义。注册表缺铜箱子数据时返回 ok=false。
func f20AllayTestPlaceCopperChest(t *testing.T, instance *Server, x, y, z int) (*containerDef, bool) {
	t.Helper()
	def, ok := instance.copperGolemContainerDef("minecraft:copper_chest")
	if !ok {
		return nil, false
	}
	state, ok := registry.BlockStateIDs["minecraft:copper_chest"]
	if !ok {
		return nil, false
	}
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatal("放置铜箱子失败")
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: def.BlockEntityTypeID,
		Items:  make([]world.ContainerItem, def.Slots),
	}); err != nil {
		t.Fatal(err)
	}
	return def, true
}

// TestF20AllayDeliversHeldItemToPlayerInventory 验证 Allay 到期后把物品交给
// 8 格内玩家：先按堆叠规则并入同类堆栈，物品栏满时放不下的剩余部分掉落。
func TestF20AllayDeliversHeldItemToPlayerInventory(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled || !instance.itemsEnabled {
		t.Skip("生物或掉落物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)
	f20AllayTestRegisterPlayer(t, instance, player)

	// 先填满全部快捷栏/主背包，只留 0 号槽 63 个钻石。Allay 携带 64 个
	// 钻石时，1 个并入 0 号槽，剩余 63 个没有空槽可放，必须掉到地面。
	stone := behaviorTestStack(t, "minecraft:stone")
	stone.Count = 64
	for slot := item.SlotHotbarStart; slot <= item.SlotMainEnd; slot++ {
		player.inventory.Set(slot, stone)
	}
	diamonds := behaviorTestStack(t, "minecraft:diamond")
	diamonds.Count = 63
	player.inventory.Set(item.SlotHotbarStart, diamonds)

	held := behaviorTestStack(t, "minecraft:diamond")
	held.Count = 64
	instance.entityMu.Lock()
	allay.AllayHeld = held
	allay.AllayHeldTicks = 1
	instance.entityMu.Unlock()

	instance.tick()

	if got := player.inventory.Get(item.SlotHotbarStart); got.ItemID != held.ItemID || got.Count != 64 {
		t.Fatalf("玩家 0 号槽 = %+v, want 64 个钻石（先合并同类堆栈）", got)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:diamond"); got != 63 {
		t.Fatalf("地面剩余钻石 = %d, want 63（满栏时放不下的部分掉落）", got)
	}
	if got := f20AllayTestHeld(instance, allay); !got.IsEmpty() {
		t.Fatalf("投递后 Allay 仍携带 %+v", got)
	}
}

// TestF20AllayKeepsHeldItemWhenDropPositionUnsafe 验证投递没有安全落点时
// 不把物品写进实心方块；打开脚下空气格后下一 tick 必须落出物品。
func TestF20AllayKeepsHeldItemWhenDropPositionUnsafe(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled || !instance.itemsEnabled {
		t.Skip("生物或掉落物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	// 用石头包住 Allay 所在格、上一格和周围一圈，制造没有空气落点的
	// “卡墙”场景。地面本身已是石头。
	for dx := -1; dx <= 1; dx++ {
		for dy := 0; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				instance.testWorld().SetBlock(8+dx, groundY+1+dy, 8+dz, world.StoneBlock)
			}
		}
	}
	held := behaviorTestStack(t, "minecraft:diamond")
	instance.entityMu.Lock()
	allay.AllayHeld = held
	allay.AllayHeldTicks = 1
	instance.entityMu.Unlock()

	instance.tick()

	if got := f20AllayTestHeld(instance, allay); got.IsEmpty() || got.Count != 1 {
		t.Fatalf("无安全落点时携带 = %+v, want 1 个钻石", got)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:diamond"); got != 0 {
		t.Fatalf("无安全落点时地面钻石 = %d, want 0", got)
	}

	// 打开脚下格：安全检查通过，下一 tick 必须把物品放出来。
	instance.testWorld().SetBlock(8, groundY+1, 8, world.AirBlock)
	instance.tick()

	if got := f20AllayTestHeld(instance, allay); !got.IsEmpty() {
		t.Fatalf("出现安全落点后 Allay 仍携带 %+v", got)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:diamond"); got != 1 {
		t.Fatalf("出现安全落点后地面钻石 = %d, want 1", got)
	}

	// 把另一列从地面清空到世界底部，制造“下方整列空气”的虚空列；
	// 直接检查列支撑判定，不把生物放到非法 Y 上驱动 AI。
	voidX, voidZ := 10, 10
	for y := groundY; y >= world.WorldMinY; y-- {
		instance.testWorld().SetBlock(voidX, y, voidZ, world.AirBlock)
	}
	if allayDropColumnHasSupport(instance.testWorld(), voidX, groundY+2, voidZ) {
		t.Fatal("下方整列空气的虚空列被判定为有支撑")
	}
}

// TestF20AllayHeldItemPersistence 验证 Allay 携带物品与投递倒计时随
// entities.json 恢复，避免重启时物品丢失。
func TestF20AllayHeldItemPersistence(t *testing.T) {
	first, cfg := f20AllayTestPersistenceServer(t)
	spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
	allay := first.addMob(world.DimensionOverworld, mobAllay, spawnX+1, spawnY, spawnZ+1)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	held := behaviorTestStack(t, "minecraft:diamond")
	held.Count = 3
	first.entityMu.Lock()
	allay.AllayHeld = held
	allay.AllayHeldTicks = 17
	first.entityMu.Unlock()

	second := f20AllayTestRestart(t, first, cfg)
	restored := f20AllayTestMobByKind(t, second, mobAllay)
	second.entityMu.Lock()
	gotHeld, gotTicks := restored.AllayHeld, restored.AllayHeldTicks
	second.entityMu.Unlock()
	if gotHeld.ItemID != held.ItemID || gotHeld.Count != held.Count {
		t.Fatalf("恢复的 Allay 携带 = %+v, want %+v", gotHeld, held)
	}
	if gotTicks != 17 {
		t.Fatalf("恢复的 Allay 投递倒计时 = %d, want 17", gotTicks)
	}
}

// TestF20AllayCopperGolemStatePersistence 验证铜傀儡携带物品、氧化阶段、
// 打蜡与 next_weather_age 随 entities.json 恢复。
func TestF20AllayCopperGolemStatePersistence(t *testing.T) {
	cases := []struct {
		name  string
		state uint8
		waxed bool
		at    int64
	}{
		{name: "waxed", state: copperGolemWeatherWeathered, waxed: true, at: copperGolemWeatherAtWaxed},
		{name: "scheduled", state: copperGolemWeatherExposed, waxed: false, at: 123456},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			first, cfg := f20AllayTestPersistenceServer(t)
			spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
			golem := first.addMob(world.DimensionOverworld, mobCopperGolem, spawnX+1, spawnY, spawnZ+1)
			if golem == nil {
				t.Fatal("生成铜傀儡失败")
			}
			held := behaviorTestStack(t, "minecraft:diamond")
			first.entityMu.Lock()
			golem.CopperHeld = held
			golem.CopperWeatherState = testCase.state
			golem.CopperWaxed = testCase.waxed
			golem.CopperWeatherAt = testCase.at
			first.entityMu.Unlock()

			second := f20AllayTestRestart(t, first, cfg)
			restored := f20AllayTestMobByKind(t, second, mobCopperGolem)
			second.entityMu.Lock()
			gotHeld := restored.CopperHeld
			gotState := restored.CopperWeatherState
			gotWaxed := restored.CopperWaxed
			gotAt := restored.CopperWeatherAt
			second.entityMu.Unlock()
			if gotHeld.ItemID != held.ItemID || gotHeld.Count != held.Count {
				t.Fatalf("恢复的铜傀儡携带 = %+v, want %+v", gotHeld, held)
			}
			if gotState != testCase.state {
				t.Fatalf("恢复的氧化阶段 = %d, want %d", gotState, testCase.state)
			}
			if gotWaxed != testCase.waxed {
				t.Fatalf("恢复的打蜡状态 = %v, want %v", gotWaxed, testCase.waxed)
			}
			if gotAt != testCase.at {
				t.Fatalf("恢复的 next_weather_age = %d, want %d", gotAt, testCase.at)
			}
		})
	}
}

// TestF20AllayCopperGolemDeliversToCopperChest 验证铜傀儡能向铜箱子投递，
// 且满箱时保留携带物品（不丢失）。铜箱子的打开窗口尚未接入，但投递走
// 同一套容器库存事务。
func TestF20AllayCopperGolemDeliversToCopperChest(t *testing.T) {
	for _, name := range []string{
		"minecraft:copper_chest",
		"minecraft:waxed_oxidized_copper_chest",
	} {
		if !copperGolemContainerBlock(name) {
			t.Fatalf("铜傀儡容器判定不识别 %s", name)
		}
	}

	t.Run("empty", func(t *testing.T) {
		instance := newHopperTestServer(t)
		if !instance.mobsEnabled {
			t.Skip("生物系统未启用")
		}
		groundY := hopperTestPad(t, instance, 8, 8, 6)
		golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, 8.5, float64(groundY+1), 8.5)
		if golem == nil {
			t.Fatal("生成铜傀儡失败")
		}
		pos := [3]int{9, groundY + 1, 8}
		def, ok := f20AllayTestPlaceCopperChest(t, instance, pos[0], pos[1], pos[2])
		if !ok {
			t.Skip("注册表缺少铜箱子容器数据")
		}
		instance.entityMu.Lock()
		found, foundContainer := instance.nearestCopperGolemContainerLocked(instance.testWorld(), golem)
		instance.entityMu.Unlock()
		if !foundContainer || found != pos {
			t.Fatalf("铜傀儡选择的容器 = %v (ok=%v), want 铜箱子 %v", found, foundContainer, pos)
		}
		held := behaviorTestStack(t, "minecraft:diamond")
		instance.entityMu.Lock()
		golem.CopperHeld = held
		instance.entityMu.Unlock()

		instance.deliverCopperHeld(pendingCopperDelivery{
			mobID: golem.ID, dim: world.DimensionOverworld, pos: pos, stack: held,
		})

		entity, err := instance.testWorld().BlockEntityAt(pos[0], pos[1], pos[2])
		if err != nil {
			t.Fatalf("读取铜箱子方块实体失败: %v", err)
		}
		if len(entity.Items) != def.Slots {
			t.Fatalf("铜箱子槽位数 = %d, want %d", len(entity.Items), def.Slots)
		}
		got := stackFromContainer(entity.Items[0])
		if got.ItemID != held.ItemID || got.Count != 1 {
			t.Fatalf("铜箱子槽位 0 = %+v, want 1 个投递物品", got)
		}
		instance.entityMu.Lock()
		heldAfter := golem.CopperHeld
		instance.entityMu.Unlock()
		if !heldAfter.IsEmpty() {
			t.Fatalf("投递成功后铜傀儡仍携带 %+v", heldAfter)
		}
	})

	t.Run("full", func(t *testing.T) {
		instance := newHopperTestServer(t)
		if !instance.mobsEnabled {
			t.Skip("生物系统未启用")
		}
		groundY := hopperTestPad(t, instance, 8, 8, 6)
		golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, 8.5, float64(groundY+1), 8.5)
		if golem == nil {
			t.Fatal("生成铜傀儡失败")
		}
		pos := [3]int{9, groundY + 1, 8}
		def, ok := f20AllayTestPlaceCopperChest(t, instance, pos[0], pos[1], pos[2])
		if !ok {
			t.Skip("注册表缺少铜箱子容器数据")
		}
		stone := behaviorTestStack(t, "minecraft:stone")
		stone.Count = 64
		items := make([]world.ContainerItem, def.Slots)
		for i := range items {
			items[i] = containerItemFromStack(stone)
		}
		if err := instance.testWorld().SetBlockEntity(pos[0], pos[1], pos[2], world.BlockEntity{
			TypeID: def.BlockEntityTypeID,
			Items:  items,
		}); err != nil {
			t.Fatal(err)
		}
		held := behaviorTestStack(t, "minecraft:diamond")
		instance.entityMu.Lock()
		golem.CopperHeld = held
		instance.entityMu.Unlock()

		instance.deliverCopperHeld(pendingCopperDelivery{
			mobID: golem.ID, dim: world.DimensionOverworld, pos: pos, stack: held,
		})

		entity, err := instance.testWorld().BlockEntityAt(pos[0], pos[1], pos[2])
		if err != nil {
			t.Fatalf("读取铜箱子方块实体失败: %v", err)
		}
		if len(entity.Items) != def.Slots {
			t.Fatalf("满铜箱子槽位数 = %d, want %d", len(entity.Items), def.Slots)
		}
		for i, slot := range entity.Items {
			if got := stackFromContainer(slot); got.ItemID != stone.ItemID {
				t.Fatalf("满铜箱子槽位 %d = %+v, want 石头", i, got)
			}
		}
		instance.entityMu.Lock()
		heldAfter := golem.CopperHeld
		instance.entityMu.Unlock()
		if heldAfter.IsEmpty() || heldAfter.ItemID != held.ItemID || heldAfter.Count != held.Count {
			t.Fatalf("满铜箱子投递失败后携带 = %+v, want %+v", heldAfter, held)
		}
	})
}
