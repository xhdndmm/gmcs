//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f23 批次僵尸鹦鹉螺（minecraft:zombie_nautilus）的定向测试：
//   - 只主动攻击 #minecraft:nautilus_hostiles（当前仅河豚），且只在水中搜索；
//     受到攻击时反击攻击者，不主动追击普通玩家；
//   - ChargeAttack：0.5 格/tick 冲刺、80 tick 间隔、3 点伤害；
//   - 用 minecraft:nautilus_taming_items 驯服，驯服后可无鞍骑乘；
//   - 已驯服个体可把鹦鹉螺铠甲装备到 body 槽；
//   - 玩家击杀掉落 0–3 个腐肉（抢夺增加数量），且永不生成幼年个体。
//
// 反编译依据：1.21.11 cwn.java（AbstractNautilus）、cwq.java
// （ZombieNautilus）、cwp.java/cwr.java（NautilusAi/ZombieNautilusAi）、
// cji.java（ChargeAttack）与数据包 nautilus_hostiles.json、
// nautilus_taming_items、can_wear_nautilus_armor、zombie_nautilus.json。

// f23ZNautTestServer 清出一块平地并创建测试玩家；返回地面顶面 Y。
func f23ZNautTestServer(t *testing.T, name string) (*Server, *session, int) {
	t.Helper()
	instance := newHopperTestServer(t)
	const floorY = 64
	for x := 1; x <= 20; x++ {
		for z := 1; z <= 12; z++ {
			instance.testWorld().SetBlock(x, floorY, z, world.StoneBlock)
			for dy := 1; dy <= 6; dy++ {
				instance.testWorld().SetBlock(x, floorY+dy, z, world.AirBlock)
			}
		}
	}
	player := trialChamberTestPlayer(t, instance, 8.5, float64(floorY+1), 8.5)
	player.name = name
	return instance, player, floorY
}

// f23ZNautSpawn 在测试平地上生成一只僵尸鹦鹉螺。
func f23ZNautSpawn(t *testing.T, instance *Server, x, y, z float64) *mob {
	t.Helper()
	m := instance.addMob(world.DimensionOverworld, mobZombieNautilus, x, y, z)
	if m == nil {
		t.Fatal("生成僵尸鹦鹉螺失败")
	}
	return m
}

// f23ZNautFillWater 把测试场地的一层水体填到 y 与 y+1（waterBodyAt 需要
// 脚部与身体中部都是水）。
func f23ZNautFillWater(t *testing.T, instance *Server, x0, x1, z0, z1, y int) {
	t.Helper()
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			if !instance.testWorld().SetBlock(x, y, z, source) ||
				!instance.testWorld().SetBlock(x, y+1, z, source) {
				t.Fatalf("放置水源失败 (%d,%d,%d)", x, y, z)
			}
		}
	}
}

// TestF23ZNautTargetsOnlyWaterPufferfishAndRetaliates 验证僵尸鹦鹉螺的
// 索敌语义：不在水中时不主动寻找河豚、不主动追击普通玩家；进入水中后
// 以 11 格内的河豚为目标；受到生物或玩家攻击时优先反击攻击者。
func TestF23ZNautTargetsOnlyWaterPufferfishAndRetaliates(t *testing.T) {
	instance, player, floorY := f23ZNautTestServer(t, "F23ZNautTarget")
	nautilus := f23ZNautSpawn(t, instance, 8.5, float64(floorY+1), 8.5)
	puffer := instance.addMob(world.DimensionOverworld, mobPufferfish, 14.5, float64(floorY+1), 8.5)
	if puffer == nil {
		t.Fatal("生成河豚失败")
	}
	pig := instance.addMob(world.DimensionOverworld, mobPig, 11.5, float64(floorY+1), 8.5)
	if pig == nil {
		t.Fatal("生成猪失败")
	}
	targets := []mobTargetPlayer{{
		player: player, dim: world.DimensionOverworld,
		x: 9.5, y: float64(floorY + 1), z: 8.5, attackable: true,
	}}

	prey, playerTarget := instance.f23ZNautilusHostileTargetLocked(nautilus, targets)
	if prey != nil || playerTarget != nil {
		t.Fatalf("陆地上不应主动索敌：prey=%v player=%v", prey, playerTarget)
	}

	// 僵尸鹦鹉螺进入水体后才会搜索 nautilus_hostiles（河豚）。
	f23ZNautFillWater(t, instance, 8, 15, 8, 8, floorY+1)
	prey, playerTarget = instance.f23ZNautilusHostileTargetLocked(nautilus, targets)
	if prey != puffer || playerTarget != nil {
		t.Fatalf("水中目标 = prey:%v player:%v, want 河豚/无", prey, playerTarget)
	}

	// 受到生物攻击时优先反击该生物（ANGRY_AT）。
	nautilus.HurtByMobID = pig.ID
	nautilus.HurtByMobTicks = f23ZNautilusAngerTicks
	prey, playerTarget = instance.f23ZNautilusHostileTargetLocked(nautilus, targets)
	if prey != pig || playerTarget != nil {
		t.Fatalf("生物反击目标 = prey:%v player:%v, want 猪/无", prey, playerTarget)
	}

	// 受到玩家攻击时反击该玩家；未受击的玩家不会被主动锁定。
	nautilus.HurtByMobID = 0
	nautilus.HurtByMobTicks = 0
	nautilus.HurtByName = player.name
	nautilus.HurtByTicks = f23ZNautilusAngerTicks
	prey, playerTarget = instance.f23ZNautilusHostileTargetLocked(nautilus, targets)
	if prey != nil || playerTarget == nil || playerTarget.player != player {
		t.Fatalf("玩家反击目标 = prey:%v player:%v, want nil/玩家", prey, playerTarget)
	}

	// 11 格之外的河豚不再是目标。
	puffer.X = 20.5
	nautilus.HurtByName = ""
	nautilus.HurtByTicks = 0
	prey, playerTarget = instance.f23ZNautilusHostileTargetLocked(nautilus, targets)
	if prey != nil || playerTarget != nil {
		t.Fatalf("11 格外的河豚不应成为目标：prey=%v player=%v", prey, playerTarget)
	}
}

// TestF23ZNautChargeAttackDamageCooldownAndKnockback 验证 ChargeAttack：
// 以 0.5 格/tick 冲向目标，进入 2.2 格后造成 3 点伤害并写入 80 tick 冷却；
// 对玩家目标产生带 f23ZNautilusCharge 标记的攻击（击退由 performMobAttack
// 按 1.1/0.4 同步）。
func TestF23ZNautChargeAttackDamageCooldownAndKnockback(t *testing.T) {
	instance, player, floorY := f23ZNautTestServer(t, "F23ZNautCharge")
	nautilus := f23ZNautSpawn(t, instance, 8.5, float64(floorY+1), 8.5)
	puffer := instance.addMob(world.DimensionOverworld, mobPufferfish, 12.5, float64(floorY+1), 8.5)
	if puffer == nil {
		t.Fatal("生成河豚失败")
	}
	f23ZNautFillWater(t, instance, 8, 14, 8, 8, floorY+1)
	nautilus.AttackCooldown = 0
	stats := mobKinds[mobZombieNautilus]
	var attacks []pendingAttack
	var envs []mobEnvironment

	handled, moved := instance.tickF23ZNautilusHostile(instance.testWorld(), nautilus, stats,
		nil, &attacks, &envs)
	if !handled || !moved {
		t.Fatalf("首次 ChargeAttack handled=%v moved=%v, want true/true", handled, moved)
	}
	if math.Abs(nautilus.X-9.0) > 1e-6 {
		t.Fatalf("冲刺后 X = %v, want 9.0（0.5 格/tick）", nautilus.X)
	}

	// 把河豚放到攻击距离内；再次冲刺应命中并进入 80 tick 冷却。
	puffer.X, puffer.Y, puffer.Z = nautilus.X+1.0, nautilus.Y, nautilus.Z
	handled, moved = instance.tickF23ZNautilusHostile(instance.testWorld(), nautilus, stats,
		nil, &attacks, &envs)
	if !handled || moved {
		t.Fatalf("近战 ChargeAttack handled=%v moved=%v, want true/false", handled, moved)
	}
	if !puffer.Dead {
		t.Fatal("3 点 ChargeAttack 应击杀 3 点生命的河豚")
	}
	if nautilus.AttackCooldown != f23ZNautilusAttackCooldown {
		t.Fatalf("ChargeAttack 冷却 = %d, want %d", nautilus.AttackCooldown, f23ZNautilusAttackCooldown)
	}
	if len(envs) == 0 || !envs[0].drop {
		t.Fatal("河豚死亡应产生战利品结算事件")
	}

	// 玩家反击：生成 pendingAttack 并带上 ChargeAttack 标记。
	player.setPlayerPosition(nautilus.X+1.0, nautilus.Y, nautilus.Z, 0, 0)
	nautilus.AttackCooldown = 0
	nautilus.HurtByName = player.name
	nautilus.HurtByTicks = f23ZNautilusAngerTicks
	targets := []mobTargetPlayer{{
		player: player, dim: world.DimensionOverworld,
		x: nautilus.X + 1.0, y: nautilus.Y, z: nautilus.Z, attackable: true,
	}}
	attacks = attacks[:0]
	handled, moved = instance.tickF23ZNautilusHostile(instance.testWorld(), nautilus, stats,
		targets, &attacks, &envs)
	if !handled || moved {
		t.Fatalf("玩家 ChargeAttack handled=%v moved=%v, want true/false", handled, moved)
	}
	if len(attacks) != 1 {
		t.Fatalf("玩家 ChargeAttack 次数 = %d, want 1", len(attacks))
	}
	if !attacks[0].f23ZNautilusCharge || attacks[0].damage != stats.damage ||
		attacks[0].player != player {
		t.Fatalf("玩家 ChargeAttack = %+v", attacks[0])
	}
	if stats.health != 15 || stats.damage != 3 {
		t.Fatalf("僵尸鹦鹉螺属性 health/damage = %v/%v, want 15/3", stats.health, stats.damage)
	}
}

// TestF23ZNautTamesWithNautilusTamingItemsAndRidesWithoutSaddle 验证野生成年
// 僵尸鹦鹉螺只接受 minecraft:nautilus_taming_items（河豚/河豚桶），按 1/3
// 概率驯服并消耗物品；驯服后空手右键即可骑乘，且移动载具包会同步位置。
func TestF23ZNautTamesWithNautilusTamingItemsAndRidesWithoutSaddle(t *testing.T) {
	instance, player, floorY := f23ZNautTestServer(t, "F23ZNautTameRide")
	nautilus := f23ZNautSpawn(t, instance, 9.0, float64(floorY+1), 8.5)
	tamingItem := testStack(t, "minecraft:pufferfish", 1)
	if !registry.ItemInTag("minecraft:nautilus_taming_items", tamingItem.ItemID) {
		t.Fatal("河豚不在 minecraft:nautilus_taming_items 标签中")
	}
	if registry.ItemInTag("minecraft:nautilus_taming_items", testStack(t, "minecraft:cod", 1).ItemID) {
		t.Fatal("生鳕鱼不应驯服僵尸鹦鹉螺")
	}
	if !isTamableMob(mobZombieNautilus) || mobTameFoodTag(mobZombieNautilus) != "minecraft:nautilus_taming_items" {
		t.Fatal("僵尸鹦鹉螺的驯服分类/食物标签错误")
	}

	tamed := false
	slot := player.selectedHotbarSlot()
	for seed := uint64(1); seed <= 128; seed++ {
		player.inventory.Set(slot, tamingItem)
		instance.randState.Store(seed)
		instance.handleInteract(player, protocol.InteractDetails{
			TargetID: nautilus.ID, Action: protocol.InteractActionInteract, Hand: 0,
		})
		if nautilus.Tamed {
			tamed = true
			break
		}
	}
	if !tamed {
		t.Fatal("128 个固定种子内喂食河豚未驯服僵尸鹦鹉螺")
	}
	if nautilus.Owner != player.name {
		t.Fatalf("驯服归属 = %q, want %q", nautilus.Owner, player.name)
	}
	if !player.inventory.Get(slot).IsEmpty() {
		t.Fatal("驯服成功后应消耗 1 个驯服物品")
	}

	// 驯服后空手右键骑乘；AbstractNautilus.doPlayerRide 不要求鞍。
	player.inventory.Set(slot, itemEmptyForZNautTest())
	if nautilus.Saddle {
		t.Fatal("测试前置：僵尸鹦鹉螺不应有鞍")
	}
	if got := mountedMobSeatHeightFor(mobZombieNautilus); got != f23ZNautilusSeatHeight {
		t.Fatalf("僵尸鹦鹉螺座位高度 = %v, want %v", got, f23ZNautilusSeatHeight)
	}
	if !instance.tryPigInteraction(player, nautilus.ID) {
		t.Fatal("已驯服僵尸鹦鹉螺未被骑乘")
	}
	if nautilus.Passenger != player || player.mountedVehicle.Load() != nautilus.ID {
		t.Fatalf("骑乘状态 = passenger:%v mounted:%d, want player/%d",
			nautilus.Passenger, player.mountedVehicle.Load(), nautilus.ID)
	}
	moveX := nautilus.X + 1.0
	instance.handleMoveVehicle(player, protocol.MoveVehicle{
		X: moveX, Y: nautilus.Y, Z: nautilus.Z, Yaw: 90, Pitch: 0, OnGround: true,
	})
	if math.Abs(nautilus.X-moveX) > 1e-6 {
		t.Fatalf("Move Vehicle 后 X = %v, want %v", nautilus.X, moveX)
	}
}

// itemEmptyForZNautTest 返回空物品栈（测试 helper）。
func itemEmptyForZNautTest() item.Stack {
	return item.Empty()
}

// TestF23ZNautEquipsNautilusArmorAfterTaming 验证鹦鹉螺铠甲只能由已驯服的
// 僵尸鹦鹉螺装备到 body 槽；未驯服时不消耗物品、不装备。
func TestF23ZNautEquipsNautilusArmorAfterTaming(t *testing.T) {
	instance, player, floorY := f23ZNautTestServer(t, "F23ZNautArmor")
	nautilus := f23ZNautSpawn(t, instance, 8.5, float64(floorY+1), 8.5)
	armor := testStack(t, "minecraft:copper_nautilus_armor", 1)
	if !mobBodyEquipmentAllowed(mobZombieNautilus, armor) {
		t.Fatal("僵尸鹦鹉螺拒绝了鹦鹉螺铠甲")
	}
	if mobBodyEquipmentAllowed(mobZombieNautilus, testStack(t, "minecraft:iron_helmet", 1)) {
		t.Fatal("僵尸鹦鹉螺不应接受普通头盔到 body 槽")
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, armor)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: nautilus.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if !nautilus.Equipment[protocol.EquipmentBody].IsEmpty() {
		t.Fatal("未驯服僵尸鹦鹉螺不应装备鹦鹉螺铠甲")
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("未驯服时物品数量 = %d, want 1", got)
	}

	nautilus.Tamed = true
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: nautilus.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	equipped := nautilus.Equipment[protocol.EquipmentBody]
	if equipped.IsEmpty() {
		t.Fatal("已驯服僵尸鹦鹉螺未装备鹦鹉螺铠甲")
	}
	name, ok := registry.ItemName(equipped.ItemID)
	if !ok || name != "minecraft:copper_nautilus_armor" || equipped.Count != 1 {
		t.Fatalf("body 槽 = %s x%d, want copper_nautilus_armor x1", name, equipped.Count)
	}
	if !player.inventory.Get(slot).IsEmpty() {
		t.Fatal("装备成功后应消耗 1 件鹦鹉螺铠甲")
	}
}

// TestF23ZNautLootAndNeverBaby 验证僵尸鹦鹉螺只被玩家击杀时掉落 0–3 个
// 腐肉（抢夺每级增加 0–1），不再错误掉落鹦鹉螺壳；即使走强制幼年生成
// 路径也不会生成幼年个体（ZombieNautilus.isBaby 恒为 false）。
func TestF23ZNautLootAndNeverBaby(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	const x, y, z = 8, 70, 8
	instance.dropMobLoot(mobZombieNautilus, world.DimensionOverworld, x, y, z, 0, false, false)
	if stacks := mobLootStacksAt(t, instance, x, y, z); len(stacks) != 0 {
		t.Fatalf("非玩家击杀掉落 = %+v，want 空", stacks)
	}

	for i := 0; i < 200; i++ {
		instance.dropMobLoot(mobZombieNautilus, world.DimensionOverworld, x, y, z, 0, false, true)
	}
	stacks := mobLootStacksAt(t, instance, x, y, z)
	if len(stacks) == 0 {
		t.Fatal("玩家击杀 200 次没有掉落腐肉")
	}
	for _, stack := range stacks {
		name, ok := registry.ItemName(stack.ItemID)
		if !ok || name != "minecraft:rotten_flesh" {
			t.Fatalf("掉落物 = %s, want minecraft:rotten_flesh", name)
		}
		if stack.Count < 1 || stack.Count > 3 {
			t.Fatalf("无抢夺腐肉数量 = %d, want 1–3", stack.Count)
		}
	}

	clear(instance.items)
	for i := 0; i < 400; i++ {
		instance.dropMobLoot(mobZombieNautilus, world.DimensionOverworld, x, y, z, 3, false, true)
	}
	maxCount := int32(0)
	for _, stack := range mobLootStacksAt(t, instance, x, y, z) {
		maxCount = max(maxCount, stack.Count)
	}
	if maxCount <= 3 || maxCount > 6 {
		t.Fatalf("抢夺 III 腐肉最大数量 = %d, want 4–6", maxCount)
	}

	baby := instance.addBabyMob(world.DimensionOverworld, mobZombieNautilus, 12.5, float64(y), 12.5)
	if baby == nil {
		t.Fatal("生成强制幼年僵尸鹦鹉螺失败")
	}
	if baby.Baby {
		t.Fatal("僵尸鹦鹉螺不应生成幼年个体")
	}
	if mobKinds[mobZombieNautilus].health != 15 || mobKinds[mobZombieNautilus].damage != 3 {
		t.Fatalf("僵尸鹦鹉螺属性 health/damage = %v/%v, want 15/3",
			mobKinds[mobZombieNautilus].health, mobKinds[mobZombieNautilus].damage)
	}
}
