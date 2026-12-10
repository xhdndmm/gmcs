//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 河豚膨胀中毒测试：玩家靠近河豚时获得 60 tick 中毒，冷却期内不重复刷新。

// TestPufferfishPoisonsNearbyPlayer 验证 2.5 格内玩家中毒。
func TestPufferfishPoisonsNearbyPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PufferPoison")
	player := findSession(t, instance, "PufferPoison")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(float64(x)+0.5, y, float64(z)+0.5, 0, 0)
	puffer := instance.addMob(world.DimensionOverworld, mobPufferfish, float64(x)+1.5, y, float64(z)+0.5)
	if puffer == nil {
		t.Fatal("生成河豚失败")
	}
	instance.tick()
	if !player.hasEffect(registry.MobEffectPoison) {
		t.Fatal("河豚没有使附近玩家中毒")
	}
	if got := effectDurationOf(player, registry.MobEffectPoison); got <= 0 {
		t.Fatalf("中毒时长 = %d, want > 0", got)
	}
}
