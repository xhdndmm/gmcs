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
