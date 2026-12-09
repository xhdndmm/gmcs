//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFeedBabyCowSpeedsGrowth 验证喂食幼年牛会消耗食物并推进成长计时。
func TestFeedBabyCowSpeedsGrowth(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "Feeder")
	player := activeSession(t, instance, "Feeder")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	cow := instance.addMob(world.DimensionOverworld, mobCow, x+2, y, z)
	cow.Baby = true
	cow.AgeTicks = mobBabyGrowTicks
	wheat, err := item.FromName("minecraft:wheat", 3)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), wheat)

	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: cow.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if cow.AgeTicks >= mobBabyGrowTicks {
		t.Fatalf("喂食后成长计时未减少：%d", cow.AgeTicks)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 2 {
		t.Fatalf("喂食后小麦数量 = %d，want 2", got.Count)
	}
}

// TestBreedTwoCowsSpawnsBaby 验证两只求偶牛接触后生成幼年牛并进入冷却。
func TestBreedTwoCowsSpawnsBaby(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "Breeder")
	player := activeSession(t, instance, "Breeder")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	first := instance.addMob(world.DimensionOverworld, mobCow, x+2, y, z)
	second := instance.addMob(world.DimensionOverworld, mobCow, x+2.5, y, z)
	for _, cow := range []*mob{first, second} {
		cow.Baby = false
		cow.AgeTicks = 0
	}
	wheat, err := item.FromName("minecraft:wheat", 8)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), wheat)
	for _, cow := range []*mob{first, second} {
		instance.handleInteract(player, protocol.InteractDetails{
			TargetID: cow.ID, Action: protocol.InteractActionInteract, Hand: 0,
		})
		if cow.LoveTicks != mobLoveTicks {
			t.Fatalf("牛 %d 求偶计时 = %d", cow.ID, cow.LoveTicks)
		}
	}

	instance.tickMobs([]*session{player})

	var babies int
	instance.entityMu.Lock()
	for _, m := range instance.mobs {
		if m.Kind == mobCow && m.Baby {
			babies++
		}
	}
	instance.entityMu.Unlock()
	if babies != 1 {
		t.Fatalf("幼年牛数量 = %d，want 1", babies)
	}
	// 繁殖帧内先处理的一方在同帧不再递减，后处理的一方会递减 1 tick。
	if first.BreedCooldown < mobBreedCooldownTicks-1 || first.BreedCooldown > mobBreedCooldownTicks ||
		second.BreedCooldown < mobBreedCooldownTicks-1 || second.BreedCooldown > mobBreedCooldownTicks {
		t.Fatalf("繁殖冷却 = %d/%d", first.BreedCooldown, second.BreedCooldown)
	}
}

// TestMilkCowWithBucket 验证成年牛可用桶挤奶并替换手持物品。
func TestMilkCowWithBucket(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "Milker")
	player := activeSession(t, instance, "Milker")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	cow := instance.addMob(world.DimensionOverworld, mobCow, x+2, y, z)
	cow.Baby = false
	cow.AgeTicks = 0
	bucket, err := item.FromName("minecraft:bucket", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), bucket)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: cow.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	got := player.inventory.Get(player.selectedHotbarSlot())
	if !isItem(got, "minecraft:milk_bucket") {
		t.Fatalf("挤奶后手持物品 = %+v", got)
	}
}

// TestChickenLaysEgg 验证成年鸡倒计时归零后在脚下生成鸡蛋并重置倒计时。
func TestChickenLaysEgg(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "EggFarmer")
	player := activeSession(t, instance, "EggFarmer")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	chicken := instance.addMob(world.DimensionOverworld, mobChicken, x+2, y, z)
	chicken.Baby = false
	chicken.AgeTicks = 0
	chicken.EggTicks = 1

	instance.tickMobs([]*session{player})

	if chicken.EggTicks < mobChickenEggMinTicks || chicken.EggTicks > mobChickenEggMaxTicks {
		t.Fatalf("下蛋后倒计时 = %d", chicken.EggTicks)
	}
	eggs := 0
	instance.entityMu.Lock()
	for _, e := range instance.items {
		if isItem(e.Stack, "minecraft:egg") {
			eggs++
		}
	}
	instance.entityMu.Unlock()
	if eggs != 1 {
		t.Fatalf("鸡蛋掉落物数量 = %d, want 1", eggs)
	}
}

func TestSheepShearingAndMooshroomStew(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "FriendlyUse")
	player := activeSession(t, instance, "FriendlyUse")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)

	sheep := instance.addMob(world.DimensionOverworld, mobSheep, x+2, y, z)
	sheep.Baby = false
	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), shears)
	instance.handleInteract(player, protocol.InteractDetails{TargetID: sheep.ID, Action: protocol.InteractActionInteract, Hand: 0})
	if !sheep.Sheared {
		t.Fatal("sheep was not marked sheared")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 1 {
		t.Fatalf("shears consumed unexpectedly: %+v", got)
	}

	mooshroom := instance.addMob(world.DimensionOverworld, mobMooshroom, x+3, y, z)
	mooshroom.Baby = false
	bowl, err := item.FromName("minecraft:bowl", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), bowl)
	instance.handleInteract(player, protocol.InteractDetails{TargetID: mooshroom.ID, Action: protocol.InteractActionInteract, Hand: 0})
	name, ok := registry.ItemName(player.inventory.Get(player.selectedHotbarSlot()).ItemID)
	if !ok || name != "minecraft:mushroom_stew" {
		t.Fatalf("mooshroom result = %q, ok=%v", name, ok)
	}
}

// TestTamedPetSitAndFollow 验证空手右键切换坐下，以及未坐下宠物向主人移动。
func TestTamedPetSitAndFollow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PetOwner")
	player := activeSession(t, instance, "PetOwner")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	// 空手切换坐姿必须位于原版实体交互距离内；跟随行为在下方单独移到
	// FollowOwnerGoal 的 3 格阈值之外验证。
	wolf := instance.addMob(world.DimensionOverworld, mobWolf, x+2, y, z)
	wolf.Tamed = true
	wolf.Owner = player.name
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	if !instance.tryToggleTamedSitting(player, protocol.InteractDetails{TargetID: wolf.ID, Hand: 0}) {
		t.Fatal("tamed wolf sit toggle was not handled")
	}
	if !wolf.Sitting {
		t.Fatal("wolf did not sit")
	}
	oldX := wolf.X
	instance.tickMobs([]*session{player})
	if wolf.X != oldX {
		t.Fatalf("sitting wolf moved: %v -> %v", oldX, wolf.X)
	}
	if !instance.tryToggleTamedSitting(player, protocol.InteractDetails{TargetID: wolf.ID, Hand: 0}) || wolf.Sitting {
		t.Fatal("wolf did not stand")
	}
	instance.entityMu.Lock()
	wolf.X = x + 6
	oldX = wolf.X
	instance.entityMu.Unlock()
	instance.tickMobs([]*session{player})
	ownerX, _, _, _, _ := player.playerPosition()
	if math.Abs(wolf.X-ownerX) >= math.Abs(oldX-ownerX) {
		t.Fatalf("standing wolf did not follow owner: old=%v new=%v owner=%v", oldX, wolf.X, ownerX)
	}
}
