//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// TestCopperGolemPicksUpSingleItemAndStopsWhenHolding 验证铜傀儡一次只拾取
// 1 件掉落物，且携带物品期间不会继续拾取第二件。
func TestCopperGolemPicksUpSingleItemAndStopsWhenHolding(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled || !instance.itemsEnabled {
		t.Skip("生物或掉落物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, 8.5, float64(groundY+1), 8.5)
	if golem == nil {
		t.Fatal("生成铜傀儡失败")
	}
	stack := behaviorTestStack(t, "minecraft:diamond")
	stack.Count = 2
	dropped := instance.spawnItem(world.DimensionOverworld, stack, 9.0, float64(groundY+1), 8.5, 0, 0, 0, 0)
	if dropped == nil {
		t.Fatal("生成掉落物失败")
	}

	instance.entityMu.Lock()
	var pickups []pendingCopperPickup
	var sources []pendingCopperSource
	var deliveries []pendingCopperDelivery
	var envs []mobEnvironment
	handled, _ := instance.tickCopperGolem(gameWorld, golem, &pickups, &sources, &deliveries, &envs)
	held := golem.CopperHeld
	remaining := dropped.Stack.Count
	instance.entityMu.Unlock()
	if !handled {
		t.Fatal("铜傀儡没有接管拾取任务")
	}
	if held.Count != 1 || held.ItemID != dropped.Stack.ItemID {
		t.Fatalf("铜傀儡携带 = %+v, want 1 个掉落物物品", held)
	}
	if remaining != 1 {
		t.Fatalf("掉落物剩余数量 = %d, want 1", remaining)
	}

	// 携带期间出现第二件掉落物：不应重复拾取。
	second := instance.spawnItem(world.DimensionOverworld, behaviorTestStack(t, "minecraft:emerald"),
		7.5, float64(groundY+1), 8.5, 0, 0, 0, 0)
	if second == nil {
		t.Fatal("生成第二件掉落物失败")
	}
	instance.entityMu.Lock()
	handled, _ = instance.tickCopperGolem(gameWorld, golem, &pickups, &sources, &deliveries, &envs)
	held = golem.CopperHeld
	secondCount := second.Stack.Count
	instance.entityMu.Unlock()
	if !handled || held.Count != 1 || held.ItemID != dropped.Stack.ItemID {
		t.Fatalf("携带期间应保持原物品，当前 = %+v (handled=%v)", held, handled)
	}
	if secondCount != 1 {
		t.Fatalf("携带期间第二件掉落物数量 = %d, want 1（不应被拾取）", secondCount)
	}
}

// TestCopperGolemDeliversToChest 验证携带物品的铜傀儡把物品放入空箱子并
// 清空携带状态。
func TestCopperGolemDeliversToChest(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, 8.5, float64(groundY+1), 8.5)
	if golem == nil {
		t.Fatal("生成铜傀儡失败")
	}
	placeChest(t, instance, 9, groundY+1, 8)
	held := behaviorTestStack(t, "minecraft:diamond")
	instance.entityMu.Lock()
	golem.CopperHeld = held
	instance.entityMu.Unlock()

	instance.deliverCopperHeld(pendingCopperDelivery{
		mobID: golem.ID, dim: world.DimensionOverworld,
		pos: [3]int{9, groundY + 1, 8}, stack: held,
	})
	entity, err := instance.testWorld().BlockEntityAt(9, groundY+1, 8)
	if err != nil {
		t.Fatalf("读取箱子方块实体失败: %v", err)
	}
	if len(entity.Items) == 0 {
		t.Fatal("箱子没有收到铜傀儡投递的物品")
	}
	got := stackFromContainer(entity.Items[0])
	if got.ItemID != held.ItemID || got.Count != 1 {
		t.Fatalf("箱子槽位 0 = %+v, want 1 个投递物品", got)
	}
	instance.entityMu.Lock()
	heldAfter := golem.CopperHeld
	instance.entityMu.Unlock()
	if !heldAfter.IsEmpty() {
		t.Fatalf("投递成功后铜傀儡仍携带 %+v", heldAfter)
	}
}

// TestCopperGolemKeepsItemWhenChestFullOrMissing 验证容器已满或没有容器时
// 携带物品不会被销毁。
func TestCopperGolemKeepsItemWhenChestFullOrMissing(t *testing.T) {
	t.Run("fullChest", func(t *testing.T) {
		instance := newHopperTestServer(t)
		if !instance.mobsEnabled {
			t.Skip("生物系统未启用")
		}
		groundY := hopperTestPad(t, instance, 8, 8, 6)
		golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, 8.5, float64(groundY+1), 8.5)
		if golem == nil {
			t.Fatal("生成铜傀儡失败")
		}
		placeChest(t, instance, 9, groundY+1, 8)
		def := instance.containerDefs["minecraft:chest"]
		if def == nil {
			t.Fatal("缺少箱子容器定义")
		}
		stone := behaviorTestStack(t, "minecraft:stone")
		stone.Count = 64
		items := make([]world.ContainerItem, def.Slots)
		for i := range items {
			items[i] = containerItemFromStack(stone)
		}
		if err := instance.testWorld().SetBlockEntity(9, groundY+1, 8, world.BlockEntity{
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
			mobID: golem.ID, dim: world.DimensionOverworld,
			pos: [3]int{9, groundY + 1, 8}, stack: held,
		})
		entity, err := instance.testWorld().BlockEntityAt(9, groundY+1, 8)
		if err != nil {
			t.Fatal(err)
		}
		if len(entity.Items) != def.Slots {
			t.Fatalf("满箱子槽位数 = %d, want %d", len(entity.Items), def.Slots)
		}
		for i, slot := range entity.Items {
			if got := stackFromContainer(slot); got.ItemID != stone.ItemID {
				t.Fatalf("满箱子槽位 %d = %+v, want 石头", i, got)
			}
		}
		instance.entityMu.Lock()
		heldAfter := golem.CopperHeld
		instance.entityMu.Unlock()
		if heldAfter.IsEmpty() || heldAfter.ItemID != held.ItemID || heldAfter.Count != held.Count {
			t.Fatalf("满箱子投递失败后携带 = %+v, want %+v", heldAfter, held)
		}
	})

	t.Run("noContainer", func(t *testing.T) {
		instance := newHopperTestServer(t)
		if !instance.mobsEnabled || !instance.itemsEnabled {
			t.Skip("生物或掉落物系统未启用")
		}
		groundY := hopperTestPad(t, instance, 8, 8, 6)
		gameWorld := instance.testWorld()
		golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, 8.5, float64(groundY+1), 8.5)
		if golem == nil {
			t.Fatal("生成铜傀儡失败")
		}
		held := behaviorTestStack(t, "minecraft:diamond")
		instance.entityMu.Lock()
		golem.CopperHeld = held
		instance.entityMu.Unlock()
		instance.entityMu.Lock()
		var pickups []pendingCopperPickup
		var sources []pendingCopperSource
		var deliveries []pendingCopperDelivery
		var envs []mobEnvironment
		handled, _ := instance.tickCopperGolem(gameWorld, golem, &pickups, &sources, &deliveries, &envs)
		heldAfter := golem.CopperHeld
		instance.entityMu.Unlock()
		if !handled {
			t.Fatal("携带物品的铜傀儡应由投递状态机接管")
		}
		if heldAfter.IsEmpty() || heldAfter.ItemID != held.ItemID || heldAfter.Count != held.Count {
			t.Fatalf("无容器时携带 = %+v, want %+v", heldAfter, held)
		}
	})
}
