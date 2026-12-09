//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// newShulkerTeleportServer 创建只含一只潜影贝的测试服务器：地面是测试生成器
// 的平地（y=64 草方块、上方空气），不需要玩家连接，也不启用后台 Tick。
func newShulkerTeleportServer(t *testing.T) (*Server, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("close worlds: %v", err)
		}
	})
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	shulker := instance.addMob(world.DimensionOverworld, mobShulker, spawnX, spawnY, spawnZ)
	if shulker == nil {
		t.Fatal("shulker spawn failed: registry data missing")
	}
	return instance, shulker
}

// shulkerSnapshot 读取潜影贝的位置、朝向与传送冷却（entityMu 保护）。
func shulkerSnapshot(instance *Server, shulker *mob) (x, y, z float64, yaw, pitch float32, cooldown int) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return shulker.X, shulker.Y, shulker.Z, shulker.Yaw, shulker.Pitch, shulker.ShulkerTeleportCooldown
}

// requireStandableShulkerPosition 校验 (x,y,z) 是潜影贝可站立的位置：
// 脚下是非流体的实体方块，脚部与上方一格是空气。
func requireStandableShulkerPosition(t *testing.T, instance *Server, x, y, z float64) {
	t.Helper()
	w := instance.testWorld()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	if feet := w.BlockAt(bx, by, bz); feet != world.AirBlock {
		t.Fatalf("teleport target (%d,%d,%d) feet state = %#x, want air", bx, by, bz, feet)
	}
	if head := w.BlockAt(bx, by+1, bz); head != world.AirBlock {
		t.Fatalf("teleport target (%d,%d,%d) head state = %#x, want air", bx, by, bz, head)
	}
	support := w.BlockAt(bx, by-1, bz)
	if support == world.AirBlock || isWaterState(support) || isLavaState(support) {
		t.Fatalf("teleport target (%d,%d,%d) support state = %#x, want solid block", bx, by, bz, support)
	}
}

// TestShulkerTeleportWhenHurt 验证潜影贝受击后传送到附近随机可站立位置：
// 位置发生变化、落在传送半径内、目标位置可站立，并进入传送冷却。
func TestShulkerTeleportWhenHurt(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ShulkerHitter")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	shulker := instance.addMob(world.DimensionOverworld, mobShulker, spawnX, spawnY, spawnZ+2)
	if shulker == nil {
		t.Fatal("shulker spawn failed: registry data missing")
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)

	startX, startY, startZ, _, _, _ := shulkerSnapshot(instance, shulker)
	sendAttack(t, conn, shulker.ID)
	// 受击传送在攻击处理路径里完成；轮询位置避免读到处理完成前的状态。
	var x, y, z float64
	var cooldown int
	deadline := time.Now().Add(3 * time.Second)
	for {
		x, y, z, _, _, cooldown = shulkerSnapshot(instance, shulker)
		if math.Hypot(x-startX, z-startZ) > 0.5 || math.Abs(y-startY) > 0.5 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("shulker did not teleport after taking damage")
		}
		time.Sleep(5 * time.Millisecond)
	}
	dx, dz := x-startX, z-startZ
	if math.Abs(dx) > shulkerTeleportRadius || math.Abs(dz) > shulkerTeleportRadius {
		t.Fatalf("teleport offset (%.2f,%.2f) exceeds radius %d", dx, dz, shulkerTeleportRadius)
	}
	requireStandableShulkerPosition(t, instance, x, y, z)
	if cooldown <= 0 || cooldown > shulkerTeleportCooldownTicks {
		t.Fatalf("teleport cooldown = %d, want 1..%d", cooldown, shulkerTeleportCooldownTicks)
	}
}

// TestShulkerTeleportWhenSupportRemoved 验证失去脚下支撑（附着方块被破坏）的
// 潜影贝在下一个 mob tick 周期性传送到可站立位置，并且传送保留朝向；
// 有支撑时即使冷却为 0 也不会周期性乱跳。
func TestShulkerTeleportWhenSupportRemoved(t *testing.T) {
	instance, shulker := newShulkerTeleportServer(t)
	w := instance.testWorld()

	instance.entityMu.Lock()
	shulker.ShulkerTeleportCooldown = 0
	shulker.Yaw, shulker.Pitch = 90, 15
	startX, startY, startZ := shulker.X, shulker.Y, shulker.Z
	instance.entityMu.Unlock()

	for i := 0; i < 40; i++ {
		instance.tickMobs(nil)
	}
	x, y, z, _, _, _ := shulkerSnapshot(instance, shulker)
	if x != startX || y != startY || z != startZ {
		t.Fatalf("supported shulker moved to (%.2f,%.2f,%.2f), want (%.2f,%.2f,%.2f)",
			x, y, z, startX, startY, startZ)
	}

	if !w.SetBlock(int(math.Floor(startX)), int(math.Floor(startY))-1, int(math.Floor(startZ)), world.AirBlock) {
		t.Fatal("failed to remove the support block below the shulker")
	}
	instance.tickMobs(nil)
	x, y, z, yaw, pitch, cooldown := shulkerSnapshot(instance, shulker)
	if math.Hypot(x-startX, z-startZ) <= 0.5 && math.Abs(y-startY) <= 0.5 {
		t.Fatal("shulker did not teleport after losing its support block")
	}
	requireStandableShulkerPosition(t, instance, x, y, z)
	if yaw != 90 || pitch != 15 {
		t.Fatalf("teleport changed orientation to yaw=%v pitch=%v, want yaw=90 pitch=15", yaw, pitch)
	}
	if cooldown != shulkerTeleportCooldownTicks {
		t.Fatalf("cooldown after teleport = %d, want %d", cooldown, shulkerTeleportCooldownTicks)
	}
}

// TestShulkerTeleportCooldown 验证两次传送之间的冷却：受击/周期传送共用
// 同一个冷却，冷却期间失去支撑也不会立即再传送，冷却到期后才重新尝试。
func TestShulkerTeleportCooldown(t *testing.T) {
	instance, shulker := newShulkerTeleportServer(t)
	w := instance.testWorld()

	instance.entityMu.Lock()
	shulker.ShulkerTeleportCooldown = 0
	first := instance.tryShulkerTeleport(shulker)
	x, y, z := shulker.X, shulker.Y, shulker.Z
	cooldown := shulker.ShulkerTeleportCooldown
	retry := instance.tryShulkerTeleport(shulker)
	retryX, retryY, retryZ := shulker.X, shulker.Y, shulker.Z
	instance.entityMu.Unlock()
	if !first {
		t.Fatal("first shulker teleport failed on flat terrain")
	}
	if cooldown != shulkerTeleportCooldownTicks {
		t.Fatalf("cooldown after teleport = %d, want %d", cooldown, shulkerTeleportCooldownTicks)
	}
	if retry || retryX != x || retryY != y || retryZ != z {
		t.Fatal("shulker teleported again before the cooldown expired")
	}
	// 原版把潜影贝传送到目标方块中心；本实现同样对齐到 x/z + 0.5。
	if fracX, fracZ := x-math.Floor(x), z-math.Floor(z); math.Abs(fracX-0.5) > 1e-9 || math.Abs(fracZ-0.5) > 1e-9 {
		t.Fatalf("teleport target (%.3f,%.3f) is not block centered", x, z)
	}

	if !w.SetBlock(int(math.Floor(x)), int(math.Floor(y))-1, int(math.Floor(z)), world.AirBlock) {
		t.Fatal("failed to remove the support block below the shulker")
	}
	for i := 0; i < shulkerTeleportCooldownTicks; i++ {
		instance.entityMu.Lock()
		moved := instance.tickShulkerTeleport(w, shulker)
		instance.entityMu.Unlock()
		if moved {
			t.Fatalf("shulker teleported on cooldown tick %d (cooldown is %d ticks)",
				i, shulkerTeleportCooldownTicks)
		}
	}
	instance.entityMu.Lock()
	cooldown = shulker.ShulkerTeleportCooldown
	moved := instance.tickShulkerTeleport(w, shulker)
	movedX, movedY, movedZ := shulker.X, shulker.Y, shulker.Z
	instance.entityMu.Unlock()
	if cooldown != 0 {
		t.Fatalf("cooldown after %d ticks = %d, want 0", shulkerTeleportCooldownTicks, cooldown)
	}
	if !moved {
		t.Fatal("shulker did not teleport after the cooldown expired")
	}
	requireStandableShulkerPosition(t, instance, movedX, movedY, movedZ)
}

// TestShulkerTeleportWithoutStandableSpot 验证附近没有可站立位置时不传送：
// 潜影贝站在悬空石柱上，30 格内唯一的支撑面就在脚下（原地不算传送），
// 其余列的地面比当前位置低 35 格（超出传送半径），因此每次尝试都原地不动。
// 这条用例同时覆盖“尝试次数用尽后放弃”：搜索固定尝试
// shulkerTeleportAttempts 次后返回，而不是一路找到更远的支撑面。
func TestShulkerTeleportWithoutStandableSpot(t *testing.T) {
	instance, shulker := newShulkerTeleportServer(t)
	w := instance.testWorld()

	const pillarTop = 100
	instance.entityMu.Lock()
	shulker.Y = pillarTop
	shulker.ShulkerTeleportCooldown = 0
	startX, startZ := shulker.X, shulker.Z
	instance.entityMu.Unlock()
	if !w.SetBlock(int(math.Floor(startX)), pillarTop-1, int(math.Floor(startZ)), world.StoneBlock) {
		t.Fatal("failed to build the pillar below the shulker")
	}

	for i := 0; i < 20; i++ {
		instance.entityMu.Lock()
		moved := instance.tryShulkerTeleport(shulker)
		cooldown := shulker.ShulkerTeleportCooldown
		shulker.ShulkerTeleportCooldown = 0
		x, y, z := shulker.X, shulker.Y, shulker.Z
		instance.entityMu.Unlock()
		if moved {
			t.Fatalf("attempt %d teleported to (%.2f,%.2f,%.2f) without a standable spot", i, x, y, z)
		}
		if cooldown != shulkerTeleportCooldownTicks {
			t.Fatalf("attempt %d cooldown = %d, want %d: a failed attempt still consumes the cooldown",
				i, cooldown, shulkerTeleportCooldownTicks)
		}
		if x != startX || y != pillarTop || z != startZ {
			t.Fatalf("attempt %d moved shulker to (%.2f,%.2f,%.2f), want (%.2f,%d,%.2f)",
				i, x, y, z, startX, pillarTop, startZ)
		}
	}
}
