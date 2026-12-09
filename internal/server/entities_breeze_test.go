//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件覆盖旋风人风弹：发射 breeze_wind_charge、命中玩家的伤害/击退与
// 投射物移除、两发之间的冷却，以及只有旋风人才会发射风弹（其他远程生物，
// 包括超出风弹射程的旋风人，都不得退化发射烈焰人小火球）。
//
// 数值来源（原版 1.21.11 反编译 + 官方 mappings）：
//   - Shoot.ATTACK_RANGE_MAX_SQRT = 256 → 射程 16 格；
//   - Shoot.PROJECTILE_MOVEMENT_SCALE = 0.7 格/tick；
//   - Shoot 由 15 tick 蓄力 + 4 tick 恢复 + 10 tick BREEZE_SHOOT_COOLDOWN
//     组成，两发间隔约 30 tick（gmcs 不建模蓄力动画）；
//   - AbstractWindCharge.onHitEntity 直接命中造成 1.0 点伤害，随后的
//     BreezeWindCharge.explode（半径 3.0，damagesEntities=false）只施加击退；
//     gmcs 近似为沿飞行方向的速度（水平 1.2、垂直 +0.5），未建模范围击退。
// 客户端表现（粒子/音效/动画）以及范围击退本文件不做验证。

// decodeBreezeTestLpVec3 按 1.21.2+ 的 LpVec3 格式读取低精度向量，
// 与 protocol.appendLpVec3 / internal/protocol/entity_test.go 的参考实现一致。
func decodeBreezeTestLpVec3(t *testing.T, data []byte, offset int) [3]float64 {
	t.Helper()
	first := data[offset]
	if first == 0 {
		return [3]float64{}
	}
	second := data[offset+1]
	high := binary.BigEndian.Uint32(data[offset+2:])
	packed := uint64(high)*65536 + uint64(second)<<8 + uint64(first)
	scale := float64(first & 3)
	if first&4 == 4 {
		varInt, _, err := protocol.DecodeVarInt(data[offset+6:])
		if err != nil {
			t.Fatalf("decode lpVec3 scale: %v", err)
		}
		scale = float64(varInt)*4 + float64(first&3)
	}
	unpack := func(shift uint) float64 {
		quantized := math.Min(float64((packed>>shift)&0x7FFF), 32766)
		return quantized*2/32766 - 1
	}
	return [3]float64{unpack(3) * scale, unpack(18) * scale, unpack(33) * scale}
}

// decodeBreezeTestVelocity 解码 Set Entity Motion 包体，返回目标实体 ID 与速度。
func decodeBreezeTestVelocity(t *testing.T, packet []byte) (int32, [3]float64) {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != protocol.PlayPacketIDEntityVelocity {
		t.Fatalf("packet ID = %#x (err=%v), want %#x", packetID, err, protocol.PlayPacketIDEntityVelocity)
	}
	entityID, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("decode entity ID: %v", err)
	}
	return entityID, decodeBreezeTestLpVec3(t, packet, offset+size)
}

// findBreezeWindChargeLocked 返回飞行列表中的第一枚风弹（调用方持 entityMu）。
func findBreezeWindChargeLocked(instance *Server) *arrowEntity {
	for _, arrow := range instance.arrows {
		if arrow.WindCharge {
			return arrow
		}
	}
	return nil
}

// TestBreezeFiresWindChargeProjectile 验证旋风人在风弹射程内发射
// breeze_wind_charge：实体类型、归属、初速、1 点伤害与不可拾取。
func TestBreezeFiresWindChargeProjectile(t *testing.T) {
	wantTypeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:breeze_wind_charge")
	if !ok {
		t.Fatal("registry missing minecraft:breeze_wind_charge")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BreezeBolt")
	if instance.breezeWindChargeTypeID != wantTypeID {
		t.Fatalf("breezeWindChargeTypeID = %d, want registry ID %d",
			instance.breezeWindChargeTypeID, wantTypeID)
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 10)
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px, py, pz+6)
	if breeze == nil {
		t.Fatal("spawn breeze failed")
	}
	instance.entityMu.Lock()
	breeze.ShootCooldown = 0
	instance.entityMu.Unlock()

	instance.tick()

	instance.entityMu.Lock()
	wind := findBreezeWindChargeLocked(instance)
	var (
		typeID  int32
		shooter int32
		damage  float32
		noDrop  bool
		vx, vz  float64
		angle   float64
	)
	if wind != nil {
		typeID, shooter, damage, noDrop = wind.TypeID, wind.ShooterMobID, wind.Damage, wind.NoDrop
		vx, vz = wind.VelX, wind.VelZ
		angle = math.Atan2(vz, vx) * 180 / math.Pi
	}
	instance.entityMu.Unlock()
	if wind == nil {
		t.Fatal("breeze did not fire a breeze_wind_charge")
	}
	if typeID != instance.breezeWindChargeTypeID {
		t.Fatalf("projectile type = %d, want %d", typeID, instance.breezeWindChargeTypeID)
	}
	if shooter != breeze.ID {
		t.Fatalf("projectile shooter = %d, want breeze %d", shooter, breeze.ID)
	}
	if damage != 1 {
		t.Fatalf("wind charge damage = %v, want 1 (原版直接命中 1.0)", damage)
	}
	if !noDrop {
		t.Fatal("wind charge must not leave a pickable projectile")
	}
	// 初速 0.7 格/tick 朝向玩家；玩家在 pz，旋风人在 pz+6，水平方向为 -Z。
	if speed := math.Hypot(vx, vz); math.Abs(speed-breezeWindChargeSpeed) > 0.05 {
		t.Fatalf("wind charge horizontal speed = %v, want ~%v", speed, breezeWindChargeSpeed)
	}
	if math.Abs(angle+90) > 5 {
		t.Fatalf("wind charge heading = %v deg, want ~-90 (towards the player)", angle)
	}
}

// TestBreezeWindChargeHitsPlayer 验证风弹命中玩家：1 点伤害、沿飞行方向的
// 击退速度包，以及命中后从飞行列表移除。
func TestBreezeWindChargeHitsPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BreezeHit")
	player := findSession(t, instance, "BreezeHit")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 10)
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px, py, pz+6)
	if breeze == nil {
		t.Fatal("spawn breeze failed")
	}
	instance.entityMu.Lock()
	breeze.ShootCooldown = 0
	instance.entityMu.Unlock()

	instance.tick()
	damaged := false
	for i := 0; i < 20; i++ {
		instance.tick()
		if health, _, _ := player.healthStatus(); health < maxPlayerHealth {
			damaged = true
			break
		}
	}
	if !damaged {
		t.Fatal("wind charge never hit the player")
	}
	health, _, _ := player.healthStatus()
	if want := float32(maxPlayerHealth - 1); math.Abs(float64(health-want)) > 0.01 {
		t.Fatalf("player health after wind charge = %v, want %v", health, want)
	}
	// 命中后风弹从飞行列表移除。
	instance.entityMu.Lock()
	remaining := len(instance.arrows)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("arrows after wind charge hit = %d, want 0", remaining)
	}
	// 击退以 Set Entity Motion 包下发：水平 1.2 格/tick、垂直 +0.5，方向沿飞行方向。
	entityID, velocity := decodeBreezeTestVelocity(t,
		expectPlayPacket(t, conn, protocol.PlayPacketIDEntityVelocity))
	if entityID != player.entityID {
		t.Fatalf("velocity packet entity = %d, want player %d", entityID, player.entityID)
	}
	if math.Abs(velocity[1]-0.5) > 0.05 {
		t.Fatalf("knockback vertical = %v, want ~0.5", velocity[1])
	}
	if horizontal := math.Hypot(velocity[0], velocity[2]); math.Abs(horizontal-1.2) > 0.05 {
		t.Fatalf("knockback horizontal = %v, want ~1.2", horizontal)
	}
	// 风弹从 +Z 飞向玩家，击退沿同一方向继续（-Z）。
	if velocity[2] > -1.0 {
		t.Fatalf("knockback z = %v, want ~-1.2 (away from the breeze)", velocity[2])
	}
}

// TestBreezeWindChargeCooldown 验证风弹冷却：发射后进入 breezeShootCooldown，
// 冷却期内不再发射，冷却结束立即再发。
func TestBreezeWindChargeCooldown(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BreezeCooldown")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 10)
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px, py, pz+6)
	if breeze == nil {
		t.Fatal("spawn breeze failed")
	}
	instance.entityMu.Lock()
	breeze.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	first := findBreezeWindChargeLocked(instance)
	cooldown := breeze.ShootCooldown
	instance.entityMu.Unlock()
	if first == nil {
		t.Fatal("breeze did not fire the first wind charge")
	}
	if cooldown != breezeShootCooldown {
		t.Fatalf("shoot cooldown after firing = %d, want %d", cooldown, breezeShootCooldown)
	}
	// 清空飞行列表，逐 tick 统计下一发风弹出现的时刻。
	instance.entityMu.Lock()
	delete(instance.arrows, first.ID)
	instance.entityMu.Unlock()
	next := 0
	for i := 1; i <= breezeShootCooldown+5 && next == 0; i++ {
		instance.tick()
		instance.entityMu.Lock()
		if wind := findBreezeWindChargeLocked(instance); wind != nil {
			next = i
			delete(instance.arrows, wind.ID)
		}
		instance.entityMu.Unlock()
	}
	if next == 0 {
		t.Fatalf("no second wind charge within %d ticks", breezeShootCooldown+5)
	}
	if next != breezeShootCooldown {
		t.Fatalf("second wind charge after %d ticks, want %d", next, breezeShootCooldown)
	}
}

// TestNonBreezeMobsDoNotShootWindCharges 验证只有旋风人发射 breeze_wind_charge：
// 骷髅依旧射箭、烈焰人依旧射小火球；旋风人超出风弹射程时既不发风弹，
// 也不退化为烈焰人小火球。
func TestNonBreezeMobsDoNotShootWindCharges(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BreezeOnly")
	if instance.smallFireballTypeID == 0 || instance.arrowTypeID == 0 {
		t.Fatal("registry data missing: small fireball or arrow entity type")
	}
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 22)
	skeleton := instance.addMob(world.DimensionOverworld, mobSkeleton, px, py, pz+6)
	blaze := instance.addMob(world.DimensionOverworld, mobBlaze, px, py, pz+12)
	// 唤魔者 18 格超出尖牙范围（2–12 格），旋风人 20 格超出风弹射程（16 格）：
	// 两者都曾因 fallthrough 退化为烈焰人小火球，这里断言不再发生。
	evoker := instance.addMob(world.DimensionOverworld, mobEvoker, px, py, pz+18)
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px, py, pz+20)
	if skeleton == nil || blaze == nil || evoker == nil || breeze == nil {
		t.Fatal("spawn skeleton/blaze/evoker/breeze failed")
	}
	instance.entityMu.Lock()
	skeleton.ShootCooldown = 0
	blaze.ShootCooldown = 0
	evoker.ShootCooldown = 0
	breeze.ShootCooldown = 0
	instance.entityMu.Unlock()

	for i := 0; i < 5; i++ {
		instance.tick()
		instance.entityMu.Lock()
		var arrows, fireballs int
		for _, arrow := range instance.arrows {
			if arrow.WindCharge {
				instance.entityMu.Unlock()
				t.Fatalf("wind charge spawned by non-breeze mob or out-of-range breeze at tick %d", i)
			}
			switch instance.arrowTypeIDFor(arrow) {
			case instance.arrowTypeID:
				arrows++
			case instance.smallFireballTypeID:
				fireballs++
			}
		}
		instance.entityMu.Unlock()
		// 首帧断言生成数量：只有骷髅射箭、烈焰人射小火球；之后的 tick
		// 只断言不再出现风弹（箭矢命中后会被移除，数量不再稳定）。
		if i == 0 && (arrows != 1 || fireballs != 1) {
			t.Fatalf("tick 1 projectiles: arrows=%d fireballs=%d, want 1/1", arrows, fireballs)
		}
	}
}
