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

// TestFishingWaitDecreasesFasterInRain 验证雨天等待阶段每 tick 扣 2、
// 晴天扣 1；只在浮标所在位置确实暴露在雨中时生效。
func TestFishingWaitDecreasesFasterInRain(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FishingRain")
	player := findSession(t, instance, "FishingRain")
	// 浮标生命周期要求主手/副手仍持有鱼竿；否则 tick 会按原版清理浮标，
	// 无法进入等待计时断言。
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:fishing_rod", 1))
	x, y, z := fishingTestPool(t, instance)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
	w := instance.testWorld()

	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		t.Skip("fishing_bobber entity type missing")
	}
	bobber := &arrowEntity{
		ID: 500, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.5, Y: float64(y) + 0.8, Z: float64(z) + 0.5,
		TypeID: typeID, Fishing: true,
		FishingInWater: true, FishingWait: 100,
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle

	instance.setWeatherParameters(0, 6000, false, false)
	instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	if bobber.FishingWait != 99 {
		t.Fatalf("晴天一 tick 后等待 = %d, want 99", bobber.FishingWait)
	}

	bobber.FishingWait = 100
	instance.setWeatherParameters(0, 6000, true, false)
	if !instance.isRainingAt(world.DimensionOverworld, x, y+1, z) {
		t.Skip("测试水池上方被遮挡，无法验证雨天加速")
	}
	instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	if bobber.FishingWait != 98 {
		t.Fatalf("雨天一 tick 后等待 = %d, want 98", bobber.FishingWait)
	}
	// 雨天只在浮标上方暴露时加速：用石块遮挡后恢复为每 tick 扣 1。
	if !w.SetBlock(x, y+2, z, world.StoneBlock) {
		t.Fatal("无法遮挡测试水池")
	}
	bobber.FishingWait = 100
	instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	if bobber.FishingWait != 99 {
		t.Fatalf("遮挡后雨天等待 = %d, want 99", bobber.FishingWait)
	}
}
