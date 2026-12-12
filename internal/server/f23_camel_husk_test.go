//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f23 CamelHusk 行为测试：
//   - CamelHusk 继承 Camel 的鞍槽、双乘客座位与冲刺；
//   - camel_husk_food 只包含 rabbit_foot，受伤时恢复 2 点生命且不进入求偶；
//   - CamelHusk.interact 设置 PersistenceRequired，但 removeWhenFarAway 仍为
//     true（Camel.isTamed 恒 true 不阻止反弃用）；
//   - MobCategory 为 monster，只加入沙漠敌对池，不惧阳光/水；
//   - CamelAi 没有攻击目标，因此基础属性不能保留敌对近战伤害。
//
// 原版依据：1.21.11 CamelHusk.java（cua）与 Camel.java（cty）反编译；
// CamelHusk 覆盖 removeWhenFarAway/isFood/getDashingSound/getDashReadySound/
// getSaddleSound/canMate/canFallInLove/getBreedOffspring，并继承 Camel 的
// getPassengerAttachmentPoint、getAgeScale 与冲刺路径。

// f23CamelHuskTestServer 启动手动 tick 的测试服务器，并在出生点地面放置
// 一名测试玩家。返回的 y 是脚底高度（testGenerator 的 SurfaceY + 1）。
func f23CamelHuskTestServer(t *testing.T, name string) (*Server, *session, float64, float64, float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	t.Cleanup(func() { _ = w.Close() })

	px, _, pz := instance.spawnPositionFor(world.DimensionOverworld)
	groundY := float64(w.SurfaceY(int(math.Floor(px)), int(math.Floor(pz))) + 1)
	player := newEntityTestSession(t, instance, name, 701)
	player.setPlayerPosition(px, groundY, pz, 0, 0)
	return instance, player, px, groundY, pz
}

// f23CamelHuskSpawn 在出生点生成一只 CamelHusk。
func f23CamelHuskSpawn(t *testing.T, instance *Server, x, y, z float64) *mob {
	t.Helper()
	husk := instance.addMob(world.DimensionOverworld, mobCamelHusk, x, y, z)
	if husk == nil {
		t.Fatal("无法生成 CamelHusk")
	}
	return husk
}

// TestF23CamelHuskSaddleAndTwoPassengers 验证 CamelHusk 的鞍槽与 Camel
// 双乘客座位：第一乘客 (Y=+2.0, Z=+0.5)，第二乘客 (Y=+2.0, Z=-0.7)；
// 第三名乘客被拒绝，且右键交互设置 PersistenceRequired。
func TestF23CamelHuskSaddleAndTwoPassengers(t *testing.T) {
	instance, first, px, groundY, pz := f23CamelHuskTestServer(t, "F23CamelHuskRide")
	husk := f23CamelHuskSpawn(t, instance, px, groundY, pz)
	second := newEntityTestSession(t, instance, "F23CamelHuskBack", 702)
	second.setPlayerPosition(px, groundY, pz, 0, 0)
	third := newEntityTestSession(t, instance, "F23CamelHuskThird", 703)
	third.setPlayerPosition(px, groundY, pz, 0, 0)

	first.inventory.Set(first.selectedHotbarSlot(), testStack(t, "minecraft:saddle", 1))
	if !instance.tryPigInteraction(first, husk.ID) {
		t.Fatal("给 CamelHusk 上鞍失败")
	}
	instance.entityMu.Lock()
	saddled := husk.Saddle
	tamed := husk.Tamed
	persistent := husk.PersistenceRequired
	instance.entityMu.Unlock()
	if !saddled || !tamed || !persistent {
		t.Fatalf("上鞍后状态 = saddle:%v tamed:%v persistent:%v, want true/true/true",
			saddled, tamed, persistent)
	}
	if !first.inventory.Get(first.selectedHotbarSlot()).IsEmpty() {
		t.Fatal("生存模式上鞍应消耗一个鞍")
	}

	if !instance.tryPigInteraction(first, husk.ID) {
		t.Fatal("第一乘客未能骑乘 CamelHusk")
	}
	if !instance.tryPigInteraction(second, husk.ID) {
		t.Fatal("第二乘客未能骑乘 CamelHusk")
	}
	if instance.tryPigInteraction(third, husk.ID) {
		t.Fatal("CamelHusk 不应接受第三名乘客")
	}
	if got := mobMaxPassengers(mobCamelHusk); got != 2 {
		t.Fatalf("CamelHusk 乘客上限 = %d, want 2", got)
	}
	if !mobRequiresSaddle(mobCamelHusk) {
		t.Fatal("CamelHusk 骑乘应要求鞍")
	}

	instance.entityMu.Lock()
	front := husk.Passenger == first
	back := husk.Passenger2 == second
	ids := mobPassengerIDs(husk)
	instance.entityMu.Unlock()
	if !front || !back || len(ids) != 2 || ids[0] != first.entityID || ids[1] != second.entityID {
		t.Fatalf("CamelHusk 乘客状态错误：front=%v back=%v ids=%v", front, back, ids)
	}
	fx, fy, fz, _, _ := first.playerPosition()
	bx, by, bz, _, _ := second.playerPosition()
	if math.Abs(fx-px) > 1e-9 || math.Abs(fy-(groundY+camelSeatHeight)) > 1e-9 ||
		math.Abs(fz-(pz+camelFirstSeatZ)) > 1e-9 {
		t.Fatalf("第一乘客座位 = (%v,%v,%v), want (%v,%v,%v)",
			fx, fy, fz, px, groundY+camelSeatHeight, pz+camelFirstSeatZ)
	}
	if math.Abs(bx-px) > 1e-9 || math.Abs(by-(groundY+camelSeatHeight)) > 1e-9 ||
		math.Abs(bz-(pz+camelSecondSeatZ)) > 1e-9 {
		t.Fatalf("第二乘客座位 = (%v,%v,%v), want (%v,%v,%v)",
			bx, by, bz, px, groundY+camelSeatHeight, pz+camelSecondSeatZ)
	}
}

// TestF23CamelHuskDashUsesCamelHuskSounds 验证 CamelHusk 继承 Camel 的
// START_RIDING_JUMP 冲刺：55 tick 冷却、DASH 速度与服务端位移；冲刺/冷却
// 音效名切换为 entity.camel_husk.*。
func TestF23CamelHuskDashUsesCamelHuskSounds(t *testing.T) {
	instance, player, px, groundY, pz := f23CamelHuskTestServer(t, "F23CamelHuskDash")
	husk := f23CamelHuskSpawn(t, instance, px, groundY, pz)
	instance.entityMu.Lock()
	husk.Saddle = true
	husk.Tamed = true
	instance.entityMu.Unlock()
	if !instance.tryPigInteraction(player, husk.ID) {
		t.Fatal("未能骑乘 CamelHusk")
	}

	if got := camelDashSoundName(mobCamelHusk, false); got != "minecraft:entity.camel_husk.dash" {
		t.Fatalf("CamelHusk 冲刺音效 = %q", got)
	}
	if got := camelDashSoundName(mobCamelHusk, true); got != "minecraft:entity.camel_husk.dash_ready" {
		t.Fatalf("CamelHusk 冲刺冷却完成音效 = %q", got)
	}
	for _, name := range []string{"minecraft:entity.camel_husk.dash", "minecraft:entity.camel_husk.dash_ready"} {
		if _, ok := registry.StaticEntryID("minecraft:sound_event", name); !ok {
			t.Fatalf("注册表缺少音效 %s", name)
		}
	}

	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)
	instance.entityMu.Lock()
	dashing := husk.CamelDashing
	cooldown := husk.CamelDashCooldown
	vx, vy, vz := husk.CamelDashVelX, husk.CamelDashVelY, husk.CamelDashVelZ
	startX, startZ := husk.X, husk.Z
	instance.entityMu.Unlock()
	if !dashing || cooldown != camelDashCooldownTicks {
		t.Fatalf("冲刺状态 = dashing:%v cooldown:%d, want true/%d",
			dashing, cooldown, camelDashCooldownTicks)
	}
	if math.Hypot(vx, vz) <= 0 || vy <= 0 {
		t.Fatalf("冲刺速度 = (%v,%v,%v), want 水平>0 且竖直>0", vx, vy, vz)
	}

	instance.tick()
	instance.entityMu.Lock()
	movedX, movedZ := husk.X, husk.Z
	instance.entityMu.Unlock()
	if math.Hypot(movedX-startX, movedZ-startZ) < 0.01 {
		t.Fatalf("CamelHusk 冲刺后没有移动：(%v,%v) -> (%v,%v)", startX, startZ, movedX, movedZ)
	}
}

// TestF23CamelHuskRabbitFootHealsWithoutBreeding 验证 camel_husk_food 的
// rabbit_foot 只治疗受伤 CamelHusk 2 点生命；满血不消耗，也不会进入求偶/
// 繁殖（CamelHusk.canFallInLove/canMate/getBreedOffspring 均为否定）。
func TestF23CamelHuskRabbitFootHealsWithoutBreeding(t *testing.T) {
	instance, player, px, groundY, pz := f23CamelHuskTestServer(t, "F23CamelHuskFood")
	husk := f23CamelHuskSpawn(t, instance, px, groundY, pz)
	if mobFoodTag(mobCamelHusk) != "minecraft:camel_husk_food" {
		t.Fatalf("CamelHusk 食物标签 = %q", mobFoodTag(mobCamelHusk))
	}
	if !mobAcceptsFood(mobCamelHusk, testStack(t, "minecraft:rabbit_foot", 1)) {
		t.Fatal("CamelHusk 应接受 rabbit_foot")
	}
	if mobAcceptsFood(mobCamelHusk, testStack(t, "minecraft:cactus", 1)) {
		t.Fatal("CamelHusk 不应接受 Camel 的 cactus 食物")
	}

	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:rabbit_foot", 2))
	instance.entityMu.Lock()
	husk.Health = 10
	instance.entityMu.Unlock()
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: husk.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	health, love, breedCooldown := husk.Health, husk.LoveTicks, husk.BreedCooldown
	instance.entityMu.Unlock()
	if health != 12 {
		t.Fatalf("喂食后生命 = %v, want 12", health)
	}
	if love != 0 || breedCooldown != 0 {
		t.Fatalf("CamelHusk 不应进入求偶：love=%d breedCooldown=%d", love, breedCooldown)
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("喂食消耗后 rabbit_foot 数量 = %d, want 1", got)
	}

	// 满血时 handleEating 返回 false，原版不消耗食物，也不开始求偶。
	instance.entityMu.Lock()
	husk.Health = mobKinds[mobCamelHusk].health
	instance.entityMu.Unlock()
	player.inventory.Set(slot, testStack(t, "minecraft:rabbit_foot", 1))
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: husk.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	love = husk.LoveTicks
	instance.entityMu.Unlock()
	if love != 0 {
		t.Fatalf("满血喂食不应进入求偶：love=%d", love)
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("满血喂食不应消耗食物：数量 = %d, want 1", got)
	}
}

// TestF23CamelHuskInteractPersistenceKeepsDespawn 验证 CamelHusk.interact 的
// setPersistenceRequired：右键后不再反弃用；但 Camel.isTamed() 恒为 true
// 并不会阻止 removeWhenFarAway，未交互的 CamelHusk 仍按 monster 类别反弃用。
func TestF23CamelHuskInteractPersistenceKeepsDespawn(t *testing.T) {
	instance, player, px, groundY, pz := f23CamelHuskTestServer(t, "F23CamelHuskPersist")
	husk := f23CamelHuskSpawn(t, instance, px, groundY, pz)

	instance.entityMu.Lock()
	husk.Tamed = true
	instance.entityMu.Unlock()
	if !mobRemoveWhenFarAway(husk) {
		t.Fatal("驯服状态不应阻止 CamelHusk 反弃用")
	}

	// 空手右键也会走 CamelHusk.interact；骑乘入口返回 false 表示没有上鞍/
	// 骑乘，但持久化标记已经写入。
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	if instance.tryPigInteraction(player, husk.ID) {
		t.Fatal("空手且未上鞍时不应骑乘 CamelHusk")
	}
	instance.entityMu.Lock()
	persistent := husk.PersistenceRequired
	instance.entityMu.Unlock()
	if !persistent {
		t.Fatal("右键 CamelHusk 后应设置 PersistenceRequired")
	}
	if mobRemoveWhenFarAway(husk) {
		t.Fatal("PersistenceRequired 的 CamelHusk 不应反弃用")
	}
	if got := mobDespawnDistance(husk); got != mobDespawnRange {
		t.Fatalf("CamelHusk 反弃用距离 = %v, want %v", got, mobDespawnRange)
	}
}

// TestF23CamelHuskDesertEcologyAndNoMelee 验证 CamelHusk 的生态/属性：
// monster 类别、沙漠敌对池、无阳光燃烧/水敏感、CamelAi 无攻击目标因此
// 不应带有敌对近战伤害或主动索敌。
func TestF23CamelHuskDesertEcologyAndNoMelee(t *testing.T) {
	stats := mobKinds[mobCamelHusk]
	if !stats.passive || stats.damage != 0 || stats.followRange != 0 {
		t.Fatalf("CamelHusk 不应对玩家主动近战：passive=%v damage=%v followRange=%v",
			stats.passive, stats.damage, stats.followRange)
	}
	if stats.walkSpeed != 0.09 {
		t.Fatalf("CamelHusk 移速 = %v, want Camel 的 0.09", stats.walkSpeed)
	}
	if got := mobVanillaCategoryOf(mobCamelHusk); got != vanillaMobMonster {
		t.Fatalf("CamelHusk MobCategory = %v, want monster", got)
	}
	if burnsInDaylight(mobCamelHusk) {
		t.Fatal("CamelHusk 不应在阳光下燃烧")
	}
	if mobSensitiveToWater(mobCamelHusk) {
		t.Fatal("CamelHusk 不应水敏感")
	}

	foundDesert := false
	for _, kind := range biomeHostileMobs["minecraft:desert"] {
		if kind == mobCamelHusk {
			foundDesert = true
			break
		}
	}
	if !foundDesert {
		t.Fatal("CamelHusk 应出现在沙漠敌对生成池")
	}
}
