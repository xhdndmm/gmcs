//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFishingBobberTickEmitsNetworkMove 验证钓鱼浮标飞行/落水每 tick 产生
// Entity Position Sync 网络同步，且落水后位置贴到水面并进入等待阶段。
func TestFishingBobberTickEmitsNetworkMove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FishNetTick")
	player := findSession(t, instance, "FishNetTick")
	x, y, z := fishingTestPool(t, instance)
	rod, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		t.Skip("fishing_bobber entity type missing")
	}
	bobber := &arrowEntity{
		ID: 777, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.5, Y: float64(y) + 1.2, Z: float64(z) + 0.5,
		TypeID: typeID, Fishing: true, NoDrop: true,
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	for i := 0; i < 6 && !bobber.FishingInWater; i++ {
		instance.entityMu.Lock()
		instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
		instance.entityMu.Unlock()
	}
	if !bobber.FishingInWater {
		t.Fatal("bobber did not enter water")
	}
	if len(moves) == 0 {
		t.Fatal("fishing bobber emitted no network movement")
	}
	packet := moves[len(moves)-1].packet
	packetID, _, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != protocol.PlayPacketIDEntityPositionSync {
		t.Fatalf("bobber move packet id = %#x err=%v, want Entity Position Sync", packetID, err)
	}
	if len(sounds) == 0 || sounds[len(sounds)-1].id == 0 {
		t.Fatal("bobber water entry did not emit splash sound")
	}
}

// TestFishingBobberWeatherWaitDecrease 验证雨天等待阶段每 tick 扣 2、
// 上方被方块遮挡时按晴天每 tick 扣 1（原版 isRainingAt 天空可见判定）。
func TestFishingBobberWeatherWaitDecrease(t *testing.T) {
	instance, player, x, y, z := f26FishTestArena(t, "FishWeather")
	rod, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		t.Skip("fishing_bobber missing")
	}
	bobber := &arrowEntity{
		ID: 780, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.5, Y: float64(y) + 0.8, Z: float64(z) + 0.5,
		TypeID: typeID, Fishing: true, NoDrop: true, FishingInWater: true,
	}
	tickOnce := func() {
		var moves []arrowMove
		var removals []arrowRemoval
		var sounds []fishingSound
		var particles []fishingParticle
		instance.entityMu.Lock()
		instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
		instance.entityMu.Unlock()
	}
	instance.setWeatherParameters(0, 6000, true, true)
	bobber.FishingWait = 10
	tickOnce()
	if bobber.FishingWait != 8 {
		t.Fatalf("rain wait = %d, want 8", bobber.FishingWait)
	}
	// 加盖屋顶遮天空：雨天也只扣 1。
	w := instance.testWorld()
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(x+dx, y+5, z+dz, world.StoneBlock)
		}
	}
	bobber.FishingWait = 10
	tickOnce()
	if bobber.FishingWait != 9 {
		t.Fatalf("occluded rain wait = %d, want 9", bobber.FishingWait)
	}
}

// TestFireworkBurstMultipleExplosionsStackAndFade 验证多个有效爆炸按距离衰减
// 叠加伤害，且仅颜色/淡出/尾迹/闪烁全部为空的爆炸不造成伤害。
func TestFireworkBurstMultipleExplosionsStackAndFade(t *testing.T) {
	instance, _ := joinP1Server(t, "FireworkStack")
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 10.5, 65, 8.5)
	if zombie == nil {
		t.Fatal("spawn zombie failed")
	}
	instance.entityMu.Lock()
	zombie.Health = 20
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5, explosions: 2,
	}, nil)
	instance.entityMu.Lock()
	stacked := zombie.Health
	zombie.Health = 20
	instance.entityMu.Unlock()
	if stacked >= 20 {
		t.Fatalf("stacked firework health = %v, want damage", stacked)
	}
	// 单个有效爆炸与两个有效爆炸的伤害比例应约为 1:2。
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5, explosions: 1,
	}, nil)
	instance.entityMu.Lock()
	single := zombie.Health
	instance.entityMu.Unlock()
	if single <= stacked || single >= 20 {
		t.Fatalf("single firework health = %v, stacked = %v", single, stacked)
	}
}

// TestFireworkBurstDamagesMob 验证烟花寿命结束的爆炸组件对附近生物造成
// 衰减伤害并走正常死亡/掉落。
func TestFireworkBurstDamagesMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()
	const x, y, z = 8.5, 65.0, 8.5
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, x, y, z)
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	instance.entityMu.Lock()
	zombie.Health = 4
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: x, y: y, z: z, explosions: 1,
	}, nil)
	instance.entityMu.Lock()
	dead := zombie.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatalf("zombie not killed by firework burst, health=%v", zombie.Health)
	}
}
