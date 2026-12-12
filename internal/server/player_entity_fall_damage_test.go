//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// 落到实体上的摔落伤害回归测试：玩家落在生物（或载具）顶面时不结算摔落
// 伤害（原版 Entity.checkFallDamage 只在方块 onGround 时结算），普通方块
// 落地仍按每格 1 点结算。
//
// 近似说明见 player_physics.go 的 landedOnEntity：生物碰撞盒用统一近似尺寸
// （mobBox 0.6×1.95），载具用 vehicleBox；原版“踩在实体上”的判定依赖实体
// 碰撞盒与碰撞顺序，未与真实客户端对拍。

// TestFallOntoEntitySkipsFallDamage 验证同样 20 格落差下：落到僵尸顶面不掉血，
// 直接落到地面仍受到 17 点摔落伤害。
func TestFallOntoEntitySkipsFallDamage(t *testing.T) {
	instance := newHopperTestServer(t)
	floorTop := float64(hopperTestPad(t, instance, 40, 40, 24) + 1)
	player := newOfflineTestSession(t, instance, "Stacker", 41, nil)
	player.setPlayerPosition(40.5, floorTop, 40.5, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 40.5, floorTop, 40.5)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	w := instance.testWorld()

	// 从 20 格高处落到生物顶面：不结算摔落伤害。
	mobTop := mobBox(40.5, floorTop, 40.5).MaxY
	player.updateFallState(w, 40.5, floorTop+20, 40.5)
	player.updateFallState(w, 40.5, mobTop, 40.5)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("落在生物顶面后生命 = %v, want %v", health, maxPlayerHealth)
	}
	if player.airborne.Load() {
		t.Fatal("落在生物顶面后仍处于下落状态")
	}

	// 同样的 20 格落差直接落到地面：17 点摔落伤害仍然结算。
	player.resetFallState()
	player.updateFallState(w, 40.5, floorTop+20, 40.5)
	player.updateFallState(w, 40.5, floorTop, 40.5)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-17 {
		t.Fatalf("普通落地后生命 = %v, want %v", health, maxPlayerHealth-17)
	}
}

// TestFallOntoBoatSkipsFallDamage 验证落在船顶面同样不结算摔落伤害
// （载具走 vehicleBox 的碰撞盒分支）。
func TestFallOntoBoatSkipsFallDamage(t *testing.T) {
	instance := newHopperTestServer(t)
	floorTop := float64(hopperTestPad(t, instance, 40, 40, 24) + 1)
	player := newOfflineTestSession(t, instance, "BoatStacker", 42, nil)
	player.setPlayerPosition(40.5, floorTop, 40.5, 0, 0)
	boat := &vehicle{
		ID: 4711, UUID: newEntityUUID(), Kind: vehicleBoat, ItemName: "minecraft:oak_boat",
		Dim: world.DimensionOverworld, X: 40.5, Y: floorTop, Z: 40.5,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[boat.ID] = boat
	instance.entityMu.Unlock()

	w := instance.testWorld()
	player.updateFallState(w, 40.5, floorTop+20, 40.5)
	player.updateFallState(w, 40.5, vehicleBox(boat).MaxY, 40.5)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("落在船顶面后生命 = %v, want %v", health, maxPlayerHealth)
	}
}
