//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f23NautFixture 构造一只位于测试平台上的成年鹦鹉螺与同位置玩家。
func f23NautFixture(t *testing.T) (*Server, *session, *mob, int) {
	t.Helper()
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	nautilus := instance.addMob(world.DimensionOverworld, mobNautilus, 8.5, float64(groundY+1), 8.5)
	if nautilus == nil {
		t.Fatal("生成鹦鹉螺失败")
	}
	instance.entityMu.Lock()
	nautilus.Baby = false
	nautilus.AgeTicks = 0
	instance.entityMu.Unlock()
	return instance, player, nautilus, groundY
}

// f23NautInteract 让玩家以当前手持物右键鹦鹉螺一次。
func f23NautInteract(t *testing.T, instance *Server, player *session, targetID int32) {
	t.Helper()
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
}

// f23NautMount 给鹦鹉螺上鞍并让玩家骑乘（用于冲刺测试）。
func f23NautMount(t *testing.T, instance *Server, player *session, nautilus *mob) {
	t.Helper()
	instance.entityMu.Lock()
	nautilus.Tamed = true
	nautilus.Owner = player.name
	instance.entityMu.Unlock()
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:saddle", 1))
	if !instance.tryPigInteraction(player, nautilus.ID) {
		t.Fatal("给鹦鹉螺上鞍失败")
	}
	if !instance.tryPigInteraction(player, nautilus.ID) {
		t.Fatal("骑乘鹦鹉螺失败")
	}
}

// TestF23NautLandStrandingDrowns 验证鹦鹉螺离开水体后氧气耗尽并受到 2 点
// 溺水伤害（1.21.11 Nautilus.handleAirSupply 的陆地窒息路径）。
func TestF23NautLandStrandingDrowns(t *testing.T) {
	instance, _, nautilus, _ := f23NautFixture(t)
	nautilus.Health = 20
	nautilus.AirTicks = -20
	env := mobEnvironment{dim: nautilus.Dim, kind: nautilus.Kind, x: nautilus.X, z: nautilus.Z}

	instance.tickNautilusLandAir(instance.testWorld(), nautilus, &env)
	if nautilus.Health != 18 {
		t.Fatalf("搁浅鹦鹉螺生命 = %v, want 18", nautilus.Health)
	}
	if nautilus.AirTicks != 0 {
		t.Fatalf("搁浅鹦鹉螺氧气 = %d, want 0（伤害后重置）", nautilus.AirTicks)
	}
	if len(env.packets) == 0 {
		t.Fatal("陆地窒息未产生受击/伤害事件包")
	}
}

// TestF23NautWaterResetsLandAir 验证鹦鹉螺在水体中重置 300 tick 氧气且不
// 受到陆地窒息伤害。
func TestF23NautWaterResetsLandAir(t *testing.T) {
	instance, _, nautilus, groundY := f23NautFixture(t)
	gameWorld := instance.testWorld()
	if !gameWorld.SetBlock(8, groundY+1, 8, world.WaterBlock) ||
		!gameWorld.SetBlock(8, groundY+2, 8, world.WaterBlock) {
		t.Fatal("放置水体失败")
	}
	nautilus.Health = 20
	nautilus.AirTicks = -20
	env := mobEnvironment{dim: nautilus.Dim, kind: nautilus.Kind, x: nautilus.X, z: nautilus.Z}

	instance.tickNautilusLandAir(gameWorld, nautilus, &env)
	if nautilus.Health != 20 || nautilus.AirTicks != 300 {
		t.Fatalf("水中鹦鹉螺 health=%v air=%d, want 20/300", nautilus.Health, nautilus.AirTicks)
	}
}

// TestF23NautTamingOnlyAcceptsPufferfish 验证未驯服成年鹦鹉螺拒绝普通鱼，
// 但吃 pufferfish 并按 1/3 概率驯服。
func TestF23NautTamingOnlyAcceptsPufferfish(t *testing.T) {
	instance, player, nautilus, _ := f23NautFixture(t)
	nautilus.Health = mobKinds[mobNautilus].health
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:cod", 1))

	f23NautInteract(t, instance, player, nautilus.ID)
	if nautilus.Tamed {
		t.Fatal("未驯服成年鹦鹉螺不应吃普通鳕鱼")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 1 {
		t.Fatalf("普通鳕鱼被错误消耗：%+v", got)
	}

	tamed := false
	for seed := uint64(1); seed <= 128; seed++ {
		player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:pufferfish", 1))
		instance.randState.Store(seed)
		f23NautInteract(t, instance, player, nautilus.ID)
		if nautilus.Tamed {
			tamed = true
			break
		}
	}
	if !tamed {
		t.Fatal("128 个固定种子内喂 pufferfish 未驯服鹦鹉螺")
	}
	if nautilus.Owner != player.name {
		t.Fatalf("鹦鹉螺主人 = %q, want %q", nautilus.Owner, player.name)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("驯服成功后 pufferfish 未消耗：%+v", got)
	}
}

// TestF23NautTamingBucketLeavesBucket 验证用 pufferfish_bucket 驯服后手持槽
// 变成空桶（AbstractNautilus.usePlayerItem 的 nautilus_bucket_food 分支）。
func TestF23NautTamingBucketLeavesBucket(t *testing.T) {
	instance, player, nautilus, _ := f23NautFixture(t)
	nautilus.Health = mobKinds[mobNautilus].health
	tamed := false
	for seed := uint64(1); seed <= 128; seed++ {
		player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:pufferfish_bucket", 1))
		instance.randState.Store(seed)
		f23NautInteract(t, instance, player, nautilus.ID)
		if nautilus.Tamed {
			tamed = true
			break
		}
	}
	if !tamed {
		t.Fatal("128 个固定种子内喂 pufferfish_bucket 未驯服鹦鹉螺")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !isItem(got, "minecraft:bucket") {
		t.Fatalf("鱼桶驯服后手持物 = %+v, want minecraft:bucket", got)
	}
}

// TestF23NautTamedEatingHeals 验证已驯服鹦鹉螺吃鱼恢复 2 × 营养值（鳕鱼 2
// 点营养 → 4 点生命）并消耗食物。
func TestF23NautTamedEatingHeals(t *testing.T) {
	instance, player, nautilus, _ := f23NautFixture(t)
	instance.entityMu.Lock()
	nautilus.Tamed = true
	nautilus.Owner = player.name
	nautilus.Health = 5
	instance.entityMu.Unlock()
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:cod", 1))

	f23NautInteract(t, instance, player, nautilus.ID)
	if nautilus.Health != 9 {
		t.Fatalf("喂食鳕鱼后生命 = %v, want 9", nautilus.Health)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("治疗成功未消耗鳕鱼：%+v", got)
	}
}

// TestF23NautBabyEatsFishToGrow 验证幼年鹦鹉螺吃 nautilus_food 加速成长。
func TestF23NautBabyEatsFishToGrow(t *testing.T) {
	instance, player, nautilus, _ := f23NautFixture(t)
	instance.entityMu.Lock()
	nautilus.Baby = true
	nautilus.AgeTicks = mobBabyGrowTicks
	instance.entityMu.Unlock()
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:cod", 1))

	f23NautInteract(t, instance, player, nautilus.ID)
	if nautilus.AgeTicks >= mobBabyGrowTicks {
		t.Fatalf("幼年鹦鹉螺成长计时未减少：%d", nautilus.AgeTicks)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("幼年成长未消耗鳕鱼：%+v", got)
	}
}

// TestF23NautSaddleRequiresTamingAndAllowsRiding 验证原版 canUseSlot：未驯服
// 的鹦鹉螺不能上鞍；驯服后上鞍可骑乘，座位使用 EntityType 的 1.1375 附着高度。
func TestF23NautSaddleRequiresTamingAndAllowsRiding(t *testing.T) {
	instance, player, nautilus, _ := f23NautFixture(t)
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:saddle", 1))

	if instance.tryPigInteraction(player, nautilus.ID) {
		t.Fatal("未驯服鹦鹉螺不应接受鞍")
	}
	if nautilus.Saddle {
		t.Fatal("未驯服鹦鹉螺被上鞍")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 1 {
		t.Fatalf("未驯服上鞍失败却消耗了鞍：%+v", got)
	}

	instance.entityMu.Lock()
	nautilus.Tamed = true
	nautilus.Owner = player.name
	instance.entityMu.Unlock()
	if !instance.tryPigInteraction(player, nautilus.ID) {
		t.Fatal("驯服后上鞍失败")
	}
	if !nautilus.Saddle {
		t.Fatal("驯服后鞍未写入鹦鹉螺状态")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("上鞍未消耗鞍：%+v", got)
	}
	if !instance.tryPigInteraction(player, nautilus.ID) {
		t.Fatal("已上鞍鹦鹉螺骑乘失败")
	}
	if nautilus.Passenger != player || player.mountedVehicle.Load() != nautilus.ID {
		t.Fatalf("骑乘状态 = passenger:%v vehicle:%d, want player/%d",
			nautilus.Passenger != nil, player.mountedVehicle.Load(), nautilus.ID)
	}
	px, py, _, _, _ := player.playerPosition()
	wantY := nautilus.Y + 1.1375
	if math.Abs(px-nautilus.X) > 1e-6 || math.Abs(py-wantY) > 1e-6 {
		t.Fatalf("骑手座位 = (%.4f, %.4f), want (%.4f, %.4f)", px, py, nautilus.X, wantY)
	}
}

// TestF23NautMoveVehicleControlsMountedNautilus 验证已上鞍的鹦鹉螺接受骑手的
// Move Vehicle 位置/朝向，并把玩家固定在鹦鹉螺座位上。
func TestF23NautMoveVehicleControlsMountedNautilus(t *testing.T) {
	instance, player, nautilus, _ := f23NautFixture(t)
	f23NautMount(t, instance, player, nautilus)

	instance.handleMoveVehicle(player, protocol.MoveVehicle{
		X: 9.5, Y: nautilus.Y, Z: 8.5, Yaw: 90, Pitch: 15, OnGround: true,
	})
	if math.Abs(nautilus.X-9.5) > 1e-9 || nautilus.Yaw != 90 || nautilus.Pitch != 15 {
		t.Fatalf("Move Vehicle 后鹦鹉螺 = (%.3f, yaw %.1f, pitch %.1f), want (9.5, 90, 15)",
			nautilus.X, nautilus.Yaw, nautilus.Pitch)
	}
	px, py, pz, yaw, pitch := player.playerPosition()
	if math.Abs(px-9.5) > 1e-9 || math.Abs(pz-8.5) > 1e-9 ||
		math.Abs(py-(nautilus.Y+1.1375)) > 1e-9 || yaw != 90 || pitch != 15 {
		t.Fatalf("骑手位置 = (%.3f, %.3f, %.3f, yaw %.1f, pitch %.1f), want 鹦鹉螺座位",
			px, py, pz, yaw, pitch)
	}
}

// TestF23NautDashLandAndWaterMomentum 验证 PlayerRideableJumping 冲刺：
// 40 tick 冷却、DASH 状态、陆地 0.5/水中 1.2 冲量，以及冷却结束后的 DASH
// 清除和 dash_ready 音效。
func TestF23NautDashLandAndWaterMomentum(t *testing.T) {
	if nautilusDashMetadataIndex != 19 {
		t.Fatalf("nautilus DASH metadata index = %d, want 19", nautilusDashMetadataIndex)
	}
	tests := []struct {
		name     string
		water    bool
		wantVelZ float64
	}{
		{name: "陆地", water: false, wantVelZ: nautilusDashMomentumOnLand},
		{name: "水中", water: true, wantVelZ: nautilusDashMomentumInWater},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			instance, player, nautilus, groundY := f23NautFixture(t)
			if tc.water {
				if !instance.testWorld().SetBlock(8, groundY+1, 8, world.WaterBlock) {
					t.Fatal("放置水体失败")
				}
			}
			nautilus.Yaw, nautilus.Pitch = 0, 0
			f23NautMount(t, instance, player, nautilus)

			instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)
			if !nautilus.NautilusDashing {
				t.Fatal("START_RIDING_JUMP 未进入 DASH 状态")
			}
			if nautilus.NautilusDashCooldown != nautilusDashCooldownTicks {
				t.Fatalf("冲刺冷却 = %d, want %d", nautilus.NautilusDashCooldown, nautilusDashCooldownTicks)
			}
			if math.Abs(nautilus.NautilusDashVelZ-tc.wantVelZ) > 1e-9 {
				t.Fatalf("冲刺 Z 速度 = %v, want %v", nautilus.NautilusDashVelZ, tc.wantVelZ)
			}
			// 第二次冲刺在冷却内必须被拒绝，速度不被覆盖。
			before := nautilus.NautilusDashVelZ
			instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)
			if nautilus.NautilusDashVelZ != before {
				t.Fatalf("冷却内冲刺被重复触发：%v -> %v", before, nautilus.NautilusDashVelZ)
			}

			var packets []pendingPacket
			for i := 0; i < nautilusDashCooldownTicks; i++ {
				instance.tickNautilusDash(nautilus, instance.testWorld(), &packets)
			}
			if nautilus.NautilusDashing {
				t.Fatal("冷却结束后 DASH 未清除")
			}
			if nautilus.NautilusDashCooldown != 0 {
				t.Fatalf("冷却结束值 = %d, want 0", nautilus.NautilusDashCooldown)
			}
			if len(packets) == 0 {
				t.Fatal("冲刺结束未排队 DASH=false / dash_ready 广播")
			}
		})
	}
}

// TestF23NautRiderGetsBreathEffect 验证骑手获得 60 tick Breath of the
// Nautilus，并按 40 tick 节奏刷新（AbstractNautilus.applyEffects）。
func TestF23NautRiderGetsBreathEffect(t *testing.T) {
	instance, player, nautilus, _ := f23NautFixture(t)
	nautilus.Passenger = player
	nautilus.NautilusRiderEffectTicks = 0

	target := instance.tickNautilusRiderEffect(nautilus)
	if target != player {
		t.Fatal("首次骑乘 tick 未选中骑手")
	}
	if packet := player.applyEffect(registry.MobEffectBreathOfTheNautilus,
		nautilusRiderEffectDurationTicks, 0, true); packet == nil {
		t.Fatal("Breath of the Nautilus 效果包为空")
	}
	effect := player.effects[registry.MobEffectBreathOfTheNautilus]
	if !effect.active || effect.duration != 60 || !effect.ambient {
		t.Fatalf("Breath 效果 = active:%v duration:%d ambient:%v, want true/60/true",
			effect.active, effect.duration, effect.ambient)
	}
	if instance.tickNautilusRiderEffect(nautilus) != nil {
		t.Fatal("40 tick 刷新窗口内不应重复施加")
	}
	nautilus.NautilusRiderEffectTicks = 1
	if instance.tickNautilusRiderEffect(nautilus) != player {
		t.Fatal("刷新倒计时归零后未再次施加")
	}
}

// TestF23NautBreedingSpawnsBaby 验证两只求偶成年鹦鹉螺接触后生成幼年个体，
// 双方进入繁殖冷却。
func TestF23NautBreedingSpawnsBaby(t *testing.T) {
	instance, player, first, groundY := f23NautFixture(t)
	second := instance.addMob(world.DimensionOverworld, mobNautilus, 9.3, float64(groundY+1), 8.5)
	if second == nil {
		t.Fatal("生成第二只鹦鹉螺失败")
	}
	instance.entityMu.Lock()
	for _, nautilus := range []*mob{first, second} {
		nautilus.Baby = false
		nautilus.AgeTicks = 0
		nautilus.LoveTicks = mobLoveTicks
		nautilus.BreedCooldown = 0
	}
	instance.entityMu.Unlock()
	if !mobKinds[mobNautilus].ageable || mobFoodTag(mobNautilus) != "minecraft:nautilus_food" {
		t.Fatal("鹦鹉螺繁殖配置缺失")
	}

	instance.tickMobs([]*session{player})

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	babies := 0
	for _, candidate := range instance.mobs {
		if candidate.Kind == mobNautilus && candidate.Baby {
			babies++
		}
	}
	if babies != 1 {
		t.Fatalf("幼年鹦鹉螺数量 = %d, want 1", babies)
	}
	if first.BreedCooldown == 0 || second.BreedCooldown == 0 {
		t.Fatalf("繁殖后冷却未设置：%d/%d", first.BreedCooldown, second.BreedCooldown)
	}
}
