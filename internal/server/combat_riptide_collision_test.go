//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/world"
)

// 激流（Riptide）碰撞回归测试：弹射瞬间对沿视线胶囊内的近距实体结算一次
// 伤害与击退，每个实体每次弹射只结算一次，发射者自己不受伤害。
//
// 近似说明见 combat_riptide.go：胶囊长度/半径与伤害数值按等级单调取值，
// 未与 1.21.11 jar 逐值对拍。

// newRiptideTestPlayer 在测试场地 (40,40) 建一块平台，返回站在水面上的
// 激流玩家与地面顶面高度 y。level 是激流附魔等级。
func newRiptideTestPlayer(t *testing.T, instance *Server, name string, level int32) (*session, float64) {
	t.Helper()
	floorTop := float64(hopperTestPad(t, instance, 40, 40, 24) + 1)
	player := newOfflineTestSession(t, instance, name, 31, nil)
	player.setPlayerPosition(40.5, floorTop, 40.5, 0, 0)
	// 脚下放水：满足激流的水中/雨中条件。
	instance.testWorld().SetBlock(40, int(floorTop), 40, world.WaterBlock)
	trident := testStack(t, "minecraft:trident", 1).WithEnchantment(enchants().riptide, level)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, trident)
	player.tridentSlot = slot
	player.tridentItemID = trident.ItemID
	player.tridentStart = time.Now().Add(-2 * time.Second)
	return player, floorTop
}

// mobHealthSnapshot 返回生物当前生命值。
func mobHealthSnapshot(instance *Server, m *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.Health
}

// TestRiptideCollisionDamagesNearbyMobs 验证激流弹射对视线前方胶囊内的生物
// 造成一次伤害（8 点，激流 I），背后的生物不受影响，发射者自己不掉血。
func TestRiptideCollisionDamagesNearbyMobs(t *testing.T) {
	instance := newHopperTestServer(t)
	player, floorTop := newRiptideTestPlayer(t, instance, "Riptider", 1)
	// yaw 0 指向 +Z：前方 2 格命中，背后与 6 格外不命中。
	front := instance.addMob(world.DimensionOverworld, mobZombie, 40.5, floorTop, 42.5)
	back := instance.addMob(world.DimensionOverworld, mobZombie, 40.5, floorTop, 38.5)
	far := instance.addMob(world.DimensionOverworld, mobZombie, 40.5, floorTop, 46.5)
	if front == nil || back == nil || far == nil {
		t.Fatal("生成测试僵尸失败")
	}

	instance.firePlayerTrident(player)

	if got, want := mobHealthSnapshot(instance, front), mobKinds[mobZombie].health-riptideCollisionDamage(1); got != want {
		t.Fatalf("前方生物生命 = %v, want %v（每次弹射只结算一次）", got, want)
	}
	for name, m := range map[string]*mob{"背后": back, "超出胶囊": far} {
		if got := mobHealthSnapshot(instance, m); got != mobKinds[mobZombie].health {
			t.Fatalf("%s的生物生命 = %v, want %v", name, got, mobKinds[mobZombie].health)
		}
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("发射者生命 = %v, want %v（不伤害自己）", health, maxPlayerHealth)
	}
	// 激流不生成三叉戟实体。
	instance.entityMu.Lock()
	projectiles := len(instance.arrows)
	instance.entityMu.Unlock()
	if projectiles != 0 {
		t.Fatalf("激流生成了 %d 个投射物", projectiles)
	}
}

// TestRiptideCollisionDamagesPlayer 验证激流弹射同样命中视线前方的其他玩家
// （8 点伤害），发射者自己不受伤害。
func TestRiptideCollisionDamagesPlayer(t *testing.T) {
	instance := newHopperTestServer(t)
	player, floorTop := newRiptideTestPlayer(t, instance, "Riptider", 1)
	target := newOfflineTestSession(t, instance, "Victim", 32, nil)
	target.setPlayerPosition(40.5, floorTop, 42.0, 0, 0)

	instance.firePlayerTrident(player)

	if health, _, _ := target.healthStatus(); health != maxPlayerHealth-riptideCollisionDamage(1) {
		t.Fatalf("被撞玩家生命 = %v, want %v", health, maxPlayerHealth-riptideCollisionDamage(1))
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("发射者生命 = %v, want %v", health, maxPlayerHealth)
	}
}

// TestRiptideCollisionScalesWithLevel 验证碰撞伤害随激流等级提高（III 级
// 12 点），且胶囊长度随等级变长（III 级 5 格可以命中 4 格外的生物）。
func TestRiptideCollisionScalesWithLevel(t *testing.T) {
	instance := newHopperTestServer(t)
	player, floorTop := newRiptideTestPlayer(t, instance, "Riptider", 3)
	front := instance.addMob(world.DimensionOverworld, mobZombie, 40.5, floorTop, 44.5)
	if front == nil {
		t.Fatal("生成测试僵尸失败")
	}

	instance.firePlayerTrident(player)

	if got, want := mobHealthSnapshot(instance, front), mobKinds[mobZombie].health-riptideCollisionDamage(3); got != want {
		t.Fatalf("激流 III 生物生命 = %v, want %v", got, want)
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("发射者生命 = %v, want %v", health, maxPlayerHealth)
	}
}
