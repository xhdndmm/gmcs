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

// TestSplashPotionAppliesAreaEffect 验证投掷喷溅药水：物品被消耗、
// 投射物碎裂后对半径内投掷者施加药水效果。
func TestSplashPotionAppliesAreaEffect(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Thrower")
	player := findSession(t, instance, "Thrower")

	splashID, err := registry.ItemID("minecraft:splash_potion")
	if err != nil {
		t.Fatal(err)
	}
	stack := item.Stack{ItemID: splashID, Count: 1, PotionID: registry.PotionHarming + 1}
	if instance.splashPotionTypeID == 0 {
		t.Fatal("splash potion entity type missing")
	}
	player.inventory.Set(item.SlotHotbarStart, stack)
	// 朝正下方投掷，几 tick 后就会命中脚下的地面。
	x, y, z, _, _ := player.playerPosition()
	player.setPlayerPosition(x, y, z, 0, 90)
	sendUseItem(t, conn)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	if got := player.inventory.Get(item.SlotHotbarStart); !got.IsEmpty() {
		t.Fatalf("splash potion should be consumed, got count=%d", got.Count)
	}
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("harming splash should reduce health, got %v", health)
	}
}

// TestSplashWaterExtinguishesFire 验证喷溅水瓶熄灭范围内玩家与生物的火。
func TestSplashWaterExtinguishesFire(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WaterSplash")
	player := findSession(t, instance, "WaterSplash")
	x, y, z, _, _ := player.playerPosition()
	player.fireTicks.Store(100)
	mob := instance.addMob(world.DimensionOverworld, mobZombie, x+1, y, z)
	if mob == nil {
		t.Fatal("生成测试僵尸失败")
	}
	instance.entityMu.Lock()
	mob.FireTicks = 100
	instance.entityMu.Unlock()
	instance.applySplashPotion(world.DimensionOverworld, x, y+1, z, registry.PotionWater+1, instance.playerSnapshot())
	if ticks := player.fireTicks.Load(); ticks != 0 {
		t.Fatalf("玩家着火 tick = %d，want 0", ticks)
	}
	instance.entityMu.Lock()
	mobFire := mob.FireTicks
	instance.entityMu.Unlock()
	if mobFire != 0 {
		t.Fatalf("生物着火 tick = %d，want 0", mobFire)
	}
}

// TestLingeringPotionCreatesCloud 验证滞留药水碎裂后创建效果云，
// 并对范围内玩家反复施加持续效果。
func TestLingeringPotionCreatesCloud(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Lingerer")
	player := findSession(t, instance, "Lingerer")

	lingeringID, err := registry.ItemID("minecraft:lingering_potion")
	if err != nil {
		t.Fatal(err)
	}
	stack := item.Stack{ItemID: lingeringID, Count: 1, PotionID: registry.PotionPoison + 1}
	player.inventory.Set(item.SlotHotbarStart, stack)
	x, y, z, _, _ := player.playerPosition()
	player.setPlayerPosition(x, y, z, 0, 90)
	sendUseItem(t, conn)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	// 原版滞留药水云有 10 tick waitTime；投射物命中地面后再留出余量。
	for i := 0; i < 40; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	clouds := len(instance.potionClouds)
	instance.entityMu.Unlock()
	if clouds == 0 {
		t.Fatal("lingering potion should create an area effect cloud")
	}
	if !player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("lingering cloud should apply poison")
	}
}
