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

// newEndermanTeleportTest 加入一名玩家并返回服务器实例与出生点坐标。
// 测试世界的生成器是平地（草方块在 y=64），因此出生点附近的落点判定可复现。
func newEndermanTeleportTest(t *testing.T, name string) (instance *Server, spawnX, spawnY, spawnZ float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ = joinServer(t, cfg, name)
	spawnX, spawnY, spawnZ = instance.spawnPositionFor(world.DimensionOverworld)
	return instance, spawnX, spawnY, spawnZ
}

// mobPosition 返回生物当前位置（测试辅助，持锁读取）。
func mobPosition(instance *Server, m *mob) (x, y, z float64, angry bool, hurtBy string) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.X, m.Y, m.Z, m.Angry, m.HurtByName
}

// TestEndermanTeleportsWhenHitByProjectile 验证末影人被箭矢/投掷物命中后
// 传送到附近位置，并保留仇恨（Angry 与 HurtByName）。
func TestEndermanTeleportsWhenHitByProjectile(t *testing.T) {
	instance, spawnX, spawnY, spawnZ := newEndermanTeleportTest(t, "Archer")
	if findSession(t, instance, "Archer") == nil {
		t.Fatal("joined player not found")
	}
	clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
		int(math.Floor(spawnZ)), 6, 6)
	// 放在玩家背后（初始 yaw=0 看向 +Z）：避免“被注视”直接激怒，
	// 使下面的激怒只能来自投射物伤害。
	m := instance.addMob(world.DimensionOverworld, mobEnderman, spawnX, spawnY, spawnZ-4)
	startX, startY, startZ, angry, _ := mobPosition(instance, m)
	if angry {
		t.Fatal("enderman should not be angry before being hit")
	}

	// 模拟箭矢命中：投射物在 tickMobs 之外调用 damageMob 结算伤害，并在
	// 有玩家射手时写入 HurtByName（见 arrows.go 的 mobHits 分支）。
	instance.entityMu.Lock()
	var env mobEnvironment
	damaged := instance.damageMob(m, 4, instance.arrowDamageTypeID, &env)
	m.HurtByName = "Archer"
	m.HurtByTicks = 200
	instance.entityMu.Unlock()
	if !damaged {
		t.Fatal("projectile damage was not applied to the enderman")
	}

	instance.tick()

	x, y, z, angry, hurtBy := mobPosition(instance, m)
	if !angry {
		t.Fatal("enderman was not angered by projectile damage")
	}
	if hurtBy != "Archer" {
		t.Fatalf("enderman hurt source = %q after teleport, want %q", hurtBy, "Archer")
	}
	// 一帧的 AI 游荡最多移动约 0.06 格，因此 > 0.5 的变化只能来自传送。
	if distance := math.Hypot(math.Hypot(x-startX, z-startZ), y-startY); distance <= 0.5 {
		t.Fatalf("enderman did not teleport after projectile damage (moved %v blocks)", distance)
	}
}

// TestEndermanTeleportStaysWithinRange 验证传送落点在 ±32 格内且位置确实变化。
func TestEndermanTeleportStaysWithinRange(t *testing.T) {
	instance, spawnX, spawnY, spawnZ := newEndermanTeleportTest(t, "Witness")
	clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
		int(math.Floor(spawnZ)), 6, 6)
	m := instance.addMob(world.DimensionOverworld, mobEnderman, spawnX, spawnY, spawnZ+2)
	startX, startY, startZ, _, _ := mobPosition(instance, m)

	instance.entityMu.Lock()
	teleported := instance.teleportEnderman(m)
	// 落点与起点必须同时满足水平/垂直偏移上限。
	dx, dy, dz := m.X-startX, m.Y-startY, m.Z-startZ
	instance.entityMu.Unlock()

	if !teleported {
		t.Fatal("enderman teleport failed on flat ground with free space")
	}
	if math.Abs(dx) > endermanTeleportRange || math.Abs(dz) > endermanTeleportRange ||
		math.Abs(dy) > endermanTeleportRange {
		t.Fatalf("teleport offset (%.1f, %.1f, %.1f) exceeds %d blocks", dx, dy, dz, endermanTeleportRange)
	}
	if dx == 0 && dz == 0 {
		t.Fatal("teleport did not change the enderman position")
	}
}

// TestEndermanTeleportWithoutSafeSpotStaysPut 验证附近没有安全落点时
// 末影人保持原位（传送返回 false）。
func TestEndermanTeleportWithoutSafeSpotStaysPut(t *testing.T) {
	instance, spawnX, spawnY, spawnZ := newEndermanTeleportTest(t, "Floater")
	// 悬空 35 格：生成器地表在 y=64（可站立高度 y=65），超出 ±32 格窗口，
	// 因此任何落点都不安全。
	m := instance.addMob(world.DimensionOverworld, mobEnderman, spawnX, spawnY+35, spawnZ)
	startX, startY, startZ, _, _ := mobPosition(instance, m)

	instance.entityMu.Lock()
	teleported := instance.teleportEnderman(m)
	x, y, z := m.X, m.Y, m.Z
	instance.entityMu.Unlock()

	if teleported {
		t.Fatalf("enderman teleported to (%.2f, %.2f, %.2f) without a safe spot", x, y, z)
	}
	if x != startX || y != startY || z != startZ {
		t.Fatalf("enderman moved to (%.2f, %.2f, %.2f) without a safe spot", x, y, z)
	}
}

// TestNonEndermanDoesNotTeleportWhenHit 验证同样的投射物伤害不会让非末影人传送。
func TestNonEndermanDoesNotTeleportWhenHit(t *testing.T) {
	instance, spawnX, spawnY, spawnZ := newEndermanTeleportTest(t, "Shooter")
	clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
		int(math.Floor(spawnZ)), 6, 6)
	m := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ-4)
	startX, _, startZ, _, _ := mobPosition(instance, m)

	instance.entityMu.Lock()
	var env mobEnvironment
	damaged := instance.damageMob(m, 4, instance.arrowDamageTypeID, &env)
	m.HurtByName = "Shooter"
	m.HurtByTicks = 200
	instance.entityMu.Unlock()
	if !damaged {
		t.Fatal("projectile damage was not applied to the zombie")
	}

	instance.tick()

	x, _, z, _, _ := mobPosition(instance, m)
	// 僵尸会追向玩家，每帧移动约 0.06 格；> 0.5 的变化才说明发生了传送。
	if distance := math.Hypot(x-startX, z-startZ); distance > 0.5 {
		t.Fatalf("zombie moved %v blocks after being hit, want no teleport", distance)
	}
}
