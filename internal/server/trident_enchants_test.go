//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestTridentImpalingDamagesAquaticMobs 验证穿刺对
// minecraft:sensitive_to_impaling 目标每级 +2.5 伤害。
func TestTridentImpalingDamagesAquaticMobs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Impaler")
	defer conn.Close()
	player := findSession(t, instance, "Impaler")
	if typeID, ok := instance.mobTypeIDs[mobDrowned]; !ok ||
		!registry.EntityTypeInTag("minecraft:sensitive_to_impaling", typeID) {
		t.Skip("drowned is not in sensitive_to_impaling")
	}
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 6)
	drowned := instance.addMob(world.DimensionOverworld, mobDrowned, spawnX, spawnY, spawnZ+2)
	if drowned == nil {
		t.Fatal("生成测试溺尸失败")
	}
	instance.entityMu.Lock()
	drowned.Health = 30
	instance.entityMu.Unlock()
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 8, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow returned nil")
	}
	instance.entityMu.Lock()
	arrow.Impaling = 1
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	health := drowned.Health
	instance.entityMu.Unlock()
	if health != 30-10.5 {
		t.Fatalf("drowned health after impaling = %v, want %v", health, 30-10.5)
	}
}

// TestTridentLoyaltyReturnsToOwner 验证忠诚三叉戟命中后返回并恢复物品。
func TestTridentLoyaltyReturnsToOwner(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Loyal")
	defer conn.Close()
	player := findSession(t, instance, "Loyal")
	x, y, z, _, _ := player.playerPosition()
	trident, err := item.FromName("minecraft:trident", 1)
	if err != nil {
		t.Fatal(err)
	}
	arrow := instance.spawnProjectile(world.DimensionOverworld, x+2, y+1, z,
		0, 0, 0, tridentThrowDamage, player.entityID, 0, false, 0,
		instance.tridentTypeID, trident.ItemID, "a trident")
	if arrow == nil {
		t.Fatal("spawnProjectile returned nil")
	}
	instance.entityMu.Lock()
	arrow.Loyalty = 1
	arrow.DealtDamage = true
	arrow.ItemStack = trident
	arrow.NoDrop = true
	instance.entityMu.Unlock()
	for i := 0; i < 80; i++ {
		instance.tickArrows([]*session{player})
	}
	found := false
	for _, slot := range player.inventory.Slots() {
		if slot.ItemID == trident.ItemID && slot.Count == 1 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("loyalty trident did not return to owner inventory")
	}
	instance.entityMu.Lock()
	remaining := len(instance.arrows)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("returning trident still in flight: %d", remaining)
	}
}

// TestTridentChannelingStrikesLightning 验证引雷在雷暴命中时生成闪电。
func TestTridentChannelingStrikesLightning(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Channeler")
	defer conn.Close()
	player := findSession(t, instance, "Channeler")
	if !instance.lightningEnabled {
		t.Skip("lightning disabled")
	}
	instance.weatherMu.Lock()
	instance.weather.thundering = true
	instance.weatherMu.Unlock()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 6)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+2)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 8, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow returned nil")
	}
	instance.entityMu.Lock()
	arrow.Channeling = true
	instance.entityMu.Unlock()
	instance.tickArrows([]*session{player})
	instance.entityMu.Lock()
	bolts := len(instance.lightningBolts)
	instance.entityMu.Unlock()
	if bolts == 0 {
		t.Fatal("channeling did not spawn lightning")
	}
}

func TestTridentRiptideLaunchesWithoutProjectile(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Riptide")
	defer conn.Close()
	player := findSession(t, instance, "Riptide")
	x, y, z, _, _ := player.playerPosition()
	w := instance.testWorld()
	w.SetBlock(int(x), int(y), int(z), world.WaterBlock)
	player.setPlayerPosition(x, y, z, 0, 0)
	trident, err := item.FromName("minecraft:trident", 1)
	if err != nil {
		t.Fatal(err)
	}
	trident = trident.WithEnchantment(enchants().riptide, 1)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, trident)
	player.tridentSlot = slot
	player.tridentItemID = trident.ItemID
	player.tridentStart = time.Now().Add(-2 * time.Second)
	instance.firePlayerTrident(player)
	instance.entityMu.Lock()
	count := len(instance.arrows)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("riptide spawned %d projectiles", count)
	}
	if got := player.inventory.Get(slot); got.ItemID != trident.ItemID || got.Count != 1 {
		t.Fatalf("riptide consumed trident: %+v", got)
	}
}
