//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// f21AnimalWolfInteractionServer 构造一只可交互的狼与同位置测试玩家。
func f21AnimalWolfInteractionServer(t *testing.T) (*Server, *session, *mob) {
	t.Helper()
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	wolf := instance.addMob(world.DimensionOverworld, mobWolf, 8.5, float64(groundY+1), 8.5)
	if wolf == nil {
		t.Fatal("生成狼失败")
	}
	instance.entityMu.Lock()
	wolf.Baby = false
	wolf.AgeTicks = 0
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	player.name = "F21WolfOwner"
	return instance, player, wolf
}

// f21AnimalInteractMob 让玩家以指定物品右键目标一次。
func f21AnimalInteractMob(t *testing.T, instance *Server, player *session, targetID int32) {
	t.Helper()
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
}

// TestF21AnimalWolfTameRaisesMaxHealth 验证驯服后最大生命从 8 提高到 40，
// 且驯服成功时生命补满；未驯服状态仍保持 8。
func TestF21AnimalWolfTameRaisesMaxHealth(t *testing.T) {
	instance, player, wolf := f21AnimalWolfInteractionServer(t)
	if got := wolfMaxHealth(wolf); got != 8 {
		t.Fatalf("未驯服狼最大生命 = %v, want 8", got)
	}

	beef := testStack(t, "minecraft:beef", 1)
	tamed := false
	for seed := uint64(1); seed <= 128; seed++ {
		player.inventory.Set(player.selectedHotbarSlot(), beef)
		// handleInteract 的驯服判定按 nextRandom()%3 成功；固定种子序列让
		// 测试不受服务器此前随机消耗影响。
		instance.randState.Store(seed)
		f21AnimalInteractMob(t, instance, player, wolf.ID)
		if wolf.Tamed {
			tamed = true
			break
		}
	}
	if !tamed {
		t.Fatal("128 个固定种子内喂食未驯服狼")
	}
	instance.entityMu.Lock()
	health := wolf.Health
	maxHealth := wolfMaxHealth(wolf)
	owner := wolf.Owner
	instance.entityMu.Unlock()
	if maxHealth != wolfTamedMaxHealth {
		t.Fatalf("驯服狼最大生命 = %v, want %v", maxHealth, wolfTamedMaxHealth)
	}
	if health != wolfTamedMaxHealth {
		t.Fatalf("驯服时生命 = %v, want %v（原版 setTame 会补满）", health, wolfTamedMaxHealth)
	}
	if owner != player.name {
		t.Fatalf("驯服归属 = %q, want %q", owner, player.name)
	}
}

// TestF21AnimalWolfFeedingHealsToTamedCap 验证已驯服狼吃狼食物每次恢复 2 点，
// 且治疗上限是 40 而不是未驯服的 8。
func TestF21AnimalWolfFeedingHealsToTamedCap(t *testing.T) {
	instance, player, wolf := f21AnimalWolfInteractionServer(t)
	instance.entityMu.Lock()
	wolf.Tamed = true
	wolf.Owner = player.name
	wolf.Health = 5
	instance.entityMu.Unlock()

	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:beef", 1))
	f21AnimalInteractMob(t, instance, player, wolf.ID)
	instance.entityMu.Lock()
	health := wolf.Health
	instance.entityMu.Unlock()
	if health != 7 {
		t.Fatalf("喂食一次后生命 = %v, want 7", health)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("治疗成功未消耗狼食物：%+v", got)
	}

	for i := 0; i < 10; i++ {
		player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:beef", 1))
		f21AnimalInteractMob(t, instance, player, wolf.ID)
	}
	instance.entityMu.Lock()
	health = wolf.Health
	instance.entityMu.Unlock()
	if health != wolfTamedMaxHealth {
		t.Fatalf("持续治疗后生命 = %v, want %v", health, wolfTamedMaxHealth)
	}

	// 满血时原版不再消耗狼食物。
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:beef", 1))
	f21AnimalInteractMob(t, instance, player, wolf.ID)
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 1 {
		t.Fatalf("满血喂食消耗了狼食物：count=%d, want 1", got.Count)
	}
}

// TestF21AnimalWolfHealthPersistence 验证 entities.json 往返后驯服狼仍以 40
// 为上限，未驯服狼仍以 8 为上限。
func TestF21AnimalWolfHealthPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	tamed := first.addMob(world.DimensionOverworld, mobWolf, x+1, y, z+1)
	untamed := first.addMob(world.DimensionOverworld, mobWolf, x+2, y, z+1)
	if tamed == nil || untamed == nil {
		t.Fatal("生成持久化测试狼失败")
	}
	first.entityMu.Lock()
	tamed.Baby = false
	tamed.Tamed = true
	tamed.Owner = "F21WolfStore"
	tamed.Health = wolfTamedMaxHealth
	untamed.Baby = false
	untamed.Tamed = false
	untamed.PersistenceRequired = true
	untamed.Health = wolfUntamedMaxHealth
	first.entityMu.Unlock()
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
	defer second.testWorld().Close()
	second.entityMu.Lock()
	var restoredTamed, restoredUntamed *mob
	for _, m := range second.mobs {
		if m.Kind != mobWolf {
			continue
		}
		if m.Tamed && m.Owner == "F21WolfStore" {
			restoredTamed = m
		} else if !m.Tamed && m.PersistenceRequired {
			restoredUntamed = m
		}
	}
	var tamedHealth, tamedMax, untamedHealth, untamedMax float32
	if restoredTamed != nil {
		tamedHealth = restoredTamed.Health
		tamedMax = wolfMaxHealth(restoredTamed)
	}
	if restoredUntamed != nil {
		untamedHealth = restoredUntamed.Health
		untamedMax = wolfMaxHealth(restoredUntamed)
	}
	second.entityMu.Unlock()
	if restoredTamed == nil || restoredUntamed == nil {
		t.Fatalf("狼未恢复：tamed=%v untamed=%v", restoredTamed != nil, restoredUntamed != nil)
	}
	if tamedHealth != wolfTamedMaxHealth || tamedMax != wolfTamedMaxHealth {
		t.Fatalf("驯服狼恢复 = health:%v max:%v, want %v/%v",
			tamedHealth, tamedMax, wolfTamedMaxHealth, wolfTamedMaxHealth)
	}
	if untamedHealth != wolfUntamedMaxHealth || untamedMax != wolfUntamedMaxHealth {
		t.Fatalf("未驯服狼恢复 = health:%v max:%v, want %v/%v",
			untamedHealth, untamedMax, wolfUntamedMaxHealth, wolfUntamedMaxHealth)
	}
}
