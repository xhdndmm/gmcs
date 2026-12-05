//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// TestEnderPearlTeleportsAndDamages 验证末影珍珠命中方块后传送玩家并造成伤害。
func TestEnderPearlTeleportsAndDamages(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:ender_pearl*2"}
	instance, conn := joinServer(t, cfg, "Pearler")
	if instance.enderPearlTypeID == 0 {
		t.Skip("ender pearl entity type missing")
	}
	player := findSession(t, instance, "Pearler")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	clearCorridor(instance, baseX, int(math.Floor(spawnY))-1, baseZ, 1, 8)
	// 在 +Z 方向放一堵墙，珍珠命中后传送。
	for dy := 0; dy < 3; dy++ {
		instance.testWorld().SetBlock(baseX, int(spawnY)+dy, baseZ+4, world.StoneBlock)
	}
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)
	sendUseItem(t, conn)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) > 0
	}, "ender pearl did not spawn")
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil || !projectile.EnderPearl || !projectile.NoDrop {
		t.Fatalf("ender pearl projectile = %+v", projectile)
	}
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	px, _, pz, _, _ := player.playerPosition()
	if pz <= spawnZ+1 {
		t.Fatalf("player did not teleport: z=%v want > %v", pz, spawnZ+1)
	}
	if px < spawnX-1 || px > spawnX+1 {
		t.Fatalf("teleport x = %v, want near %v", px, spawnX)
	}
	health, _, _ := player.healthStatus()
	if health >= maxPlayerHealth {
		t.Fatalf("ender pearl did not damage player: health=%v", health)
	}
	if stack := player.inventory.Get(player.selectedHotbarSlot()); !stack.IsEmpty() {
		// 第二颗珍珠仍在同一槽位，数量应为 1。
		if stack.Count != 1 {
			t.Fatalf("pearl stack after throw = %+v", stack)
		}
	}
}

// TestEnderPearlCooldown 验证末影珍珠使用后 20 tick 内不能再次投掷，
// 冷却期间不消耗物品；冷却结束后恢复（对应 1.21.11 use_cooldown 默认值）。
func TestEnderPearlCooldown(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PearlCooldown")
	defer conn.Close()
	player := findSession(t, instance, "PearlCooldown")

	pearl, err := item.FromName("minecraft:ender_pearl", 2)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, pearl)
	instance.throwEnderPearl(player, 0, pearl)
	if got := player.enderPearlCooldown.Load(); got != enderPearlCooldownTicks {
		t.Fatalf("cooldown = %d, want %d", got, enderPearlCooldownTicks)
	}
	instance.entityMu.Lock()
	arrows := len(instance.arrows)
	instance.entityMu.Unlock()
	if arrows != 1 {
		t.Fatalf("arrows after first throw = %d, want 1", arrows)
	}

	// 冷却期间再次使用：不生成投射物、不消耗物品。
	stack := player.inventory.Get(0)
	if stack.Count != 1 {
		t.Fatalf("stack after first throw = %d, want 1", stack.Count)
	}
	instance.throwEnderPearl(player, 0, stack)
	instance.entityMu.Lock()
	arrows = len(instance.arrows)
	instance.entityMu.Unlock()
	if arrows != 1 {
		t.Fatalf("arrows during cooldown = %d, want 1", arrows)
	}
	if got := player.inventory.Get(0).Count; got != 1 {
		t.Fatalf("stack during cooldown = %d, want 1", got)
	}

	for i := 0; i < enderPearlCooldownTicks; i++ {
		instance.tickPortals([]*session{player})
	}
	if got := player.enderPearlCooldown.Load(); got != 0 {
		t.Fatalf("cooldown after ticks = %d, want 0", got)
	}
	instance.throwEnderPearl(player, 0, player.inventory.Get(0))
	instance.entityMu.Lock()
	arrows = len(instance.arrows)
	instance.entityMu.Unlock()
	if arrows != 2 {
		t.Fatalf("arrows after cooldown = %d, want 2", arrows)
	}
	if got := player.inventory.Get(0).Count; got != 0 {
		t.Fatalf("stack after second throw = %d, want 0", got)
	}
}
