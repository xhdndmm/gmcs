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

func TestDolphinLeadingMoveAndFeeding(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.WorldSeed = 4321
	instance, conn := joinServer(t, cfg, "ResDolphinGuide")
	defer conn.Close()
	player := findSession(t, instance, "ResDolphinGuide")
	px, py, pz, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(px), int(py), int(pz)
	w := instance.testWorld()
	for dx := -1; dx <= 6; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 0; dy <= 2; dy++ {
				w.SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	d := instance.addMob(world.DimensionOverworld, mobDolphin, float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5)
	if d == nil {
		t.Fatal("生成海豚失败")
	}
	instance.entityMu.Lock()
	d.PersistenceRequired = true
	d.dolphinState().GuideX = float64(baseX+5) + 0.5
	d.dolphinState().GuideZ = float64(baseZ) + 0.5
	d.dolphinState().GuideTicks = 1200
	d.dolphinState().GuidePlayer = player.name
	instance.entityMu.Unlock()
	startX := d.X
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	moved := d.X > startX
	ticks := d.dolphinState().GuideTicks
	instance.entityMu.Unlock()
	if !moved || ticks >= 1200 {
		t.Fatalf("海豚引路未移动: x %v -> %v ticks=%d", startX, d.X, ticks)
	}
	// 玩家喂食生鳕鱼设置引路（若该种子 12 区块内有 buried_treasure）。
	player.setPlayerPosition(d.X, d.Y, d.Z, 0, 0)
	instance.entityMu.Lock()
	d.dolphinState().GuideTicks = 0
	instance.entityMu.Unlock()
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:cod", 1))
	instance.handleInteract(player, protocol.InteractDetails{TargetID: d.ID, Action: protocol.InteractActionInteract, Hand: 0})
	instance.entityMu.Lock()
	guideTicks := d.dolphinState().GuideTicks
	instance.entityMu.Unlock()
	if guideTicks <= 0 {
		t.Fatalf("喂食后海豚未获得引路记忆: %d", guideTicks)
	}
}
