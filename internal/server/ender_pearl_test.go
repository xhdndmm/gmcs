//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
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
