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

// 荆棘（thorns）附魔的行为测试：每件带荆棘的护甲按自己的等级概率
// （I/II/III = 15%/30%/45%）独立反弹伤害给攻击者，触发时该件护甲
// 损耗 2 点耐久。反弹伤害是 [1,5) 的均匀随机值（见 enchants.go）。

// TestThornsChanceBoundaries 验证触发概率按 15%×等级计算，且 0–99 的掷骰
// 命中次数与概率百分比逐一对应（无附魔永不触发，超过 100% 时封顶）。
func TestThornsChanceBoundaries(t *testing.T) {
	cases := []struct {
		level  int32
		chance int
	}{
		{-1, 0},
		{0, 0},
		{1, 15},
		{2, 30},
		{3, 45},
		{4, 60},  // 异常等级组件不会把概率截断在 max_level
		{7, 100}, // 105% 封顶为 100%
	}
	for _, tc := range cases {
		if got := thornsChancePercent(tc.level); got != tc.chance {
			t.Fatalf("thornsChancePercent(%d) = %d, want %d", tc.level, got, tc.chance)
		}
		hits := 0
		for roll := uint64(0); roll < 100; roll++ {
			if thornsRollHits(tc.level, roll) {
				hits++
			}
		}
		if hits != tc.chance {
			t.Errorf("等级 %d 的 100 个掷骰命中 %d 次, want %d", tc.level, hits, tc.chance)
		}
	}
}

// TestThornsReflectDamage 验证反弹伤害是 [1,5) 的均匀随机值，且与等级无关。
func TestThornsReflectDamage(t *testing.T) {
	if got := thornsReflectDamage(-1, 0); got != 0 {
		t.Errorf("thornsReflectDamage(-1) = %v, want 0", got)
	}
	if got := thornsReflectDamage(0, 1234); got != 0 {
		t.Errorf("thornsReflectDamage(0) = %v, want 0", got)
	}
	for level := int32(1); level <= 3; level++ {
		if got := thornsReflectDamage(level, 0); got != 1 {
			t.Errorf("thornsReflectDamage(%d, 0) = %v, want 1", level, got)
		}
		if got := thornsReflectDamage(level, 5000); got != 3 {
			t.Errorf("thornsReflectDamage(%d, 5000) = %v, want 3", level, got)
		}
	}
}

// TestThornsRollFixedSeed 验证荆棘掷骰在固定种子下可复现：同一颗种子两次
// 连续 2000 次掷骰的结果完全相同，且命中率与 15%×等级 相符（±5%）。
func TestThornsRollFixedSeed(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	const trials = 2000
	roll := func(seed uint64, level int32) int {
		instance.randState.Store(seed)
		hits := 0
		for i := 0; i < trials; i++ {
			if instance.rollThorns(level) > 0 {
				hits++
			}
		}
		return hits
	}
	for _, level := range []int32{1, 2, 3} {
		first := roll(0x5DEECE66D, level)
		if second := roll(0x5DEECE66D, level); second != first {
			t.Fatalf("等级 %d 同一颗种子两次掷骰命中 %d / %d 次，不可复现", level, first, second)
		}
		want := trials * thornsChancePercent(level) / 100
		if diff := first - want; diff > trials/20 || diff < -trials/20 {
			t.Errorf("等级 %d 命中 %d 次, want %d±%d", level, first, want, trials/20)
		}
	}
}

// TestPlayerThornsReflectsMeleeDamage 验证玩家被近战攻击时按护甲荆棘等级
// 反弹伤害给攻击者，并在触发时额外损耗护甲耐久。
func TestPlayerThornsReflectsMeleeDamage(t *testing.T) {
	instance, player, zombie := thornsTestArena(t, "Thorned")
	equipThornsArmor(t, player, 3)
	before, _, _ := player.healthStatus()
	armorBefore := thornsArmorDamage(player)
	mobBefore := thornsMobHealth(instance, zombie)

	// 固定种子：让第一次荆棘掷骰命中（荆棘 III = 45%），第二次掷骰决定伤害。
	seed := thornsSeedForRoll(t, instance, 3, true)
	instance.randState.Store(seed)
	_ = instance.nextRandom() // 触发判定
	reflect := thornsReflectDamage(3, instance.nextRandom()%10000)
	instance.randState.Store(seed)
	position := thornsPlayerPosition(player)
	if !instance.damagePlayer(player, 4, mobKinds[mobZombie].name, zombie.ID, instance.mobAttackDamageTypeID, &position) {
		t.Fatal("近战伤害未生效")
	}

	// 反弹伤害是 [1,5) 的随机值（由同一颗种子的第二次掷骰决定）。
	if got, want := thornsMobHealth(instance, zombie), mobBefore-reflect; got != want {
		t.Errorf("攻击者生命 = %v, want %v（反弹 %v 点）", got, want, reflect)
	}
	// 护甲耐久：受伤本身 max(1, 4/4) = 1 点 + 荆棘触发 2 点。
	if got := thornsArmorDamage(player) - armorBefore; got != 3 {
		t.Errorf("护甲耐久损耗 = %d, want 3（受伤 1 + 荆棘 2）", got)
	}
	if after, _, _ := player.healthStatus(); after >= before {
		t.Errorf("玩家生命 = %v，未受到近战伤害（受伤前 %v）", after, before)
	}
}

// TestPlayerThornsRollMissNoReflect 验证掷骰未命中时不反弹伤害，护甲只损耗
// 受伤本身的耐久。
func TestPlayerThornsRollMissNoReflect(t *testing.T) {
	instance, player, zombie := thornsTestArena(t, "Unlucky")
	equipThornsArmor(t, player, 3)
	armorBefore := thornsArmorDamage(player)
	mobBefore := thornsMobHealth(instance, zombie)

	instance.randState.Store(thornsSeedForRoll(t, instance, 3, false))
	position := thornsPlayerPosition(player)
	if !instance.damagePlayer(player, 4, mobKinds[mobZombie].name, zombie.ID, instance.mobAttackDamageTypeID, &position) {
		t.Fatal("近战伤害未生效")
	}

	if got := thornsMobHealth(instance, zombie); got != mobBefore {
		t.Errorf("未命中时攻击者生命 = %v, want %v（不应反弹）", got, mobBefore)
	}
	if got := thornsArmorDamage(player) - armorBefore; got != 1 {
		t.Errorf("护甲耐久损耗 = %d, want 1（只有受伤本身）", got)
	}
}

// TestThornsWithoutEnchantDoesNotReflect 验证没有荆棘附魔时的对照组：
// 同样被近战攻击，不反弹伤害也不额外损耗护甲耐久。
func TestThornsWithoutEnchantDoesNotReflect(t *testing.T) {
	instance, player, zombie := thornsTestArena(t, "Plain")
	equipThornsArmor(t, player, 0) // 无附魔胸甲
	armorBefore := thornsArmorDamage(player)
	mobBefore := thornsMobHealth(instance, zombie)

	// 即使随机序列落在荆棘命中区间，无附魔也不应触发。
	instance.randState.Store(thornsSeedForRoll(t, instance, 3, true))
	position := thornsPlayerPosition(player)
	if !instance.damagePlayer(player, 4, mobKinds[mobZombie].name, zombie.ID, instance.mobAttackDamageTypeID, &position) {
		t.Fatal("近战伤害未生效")
	}

	if got := thornsMobHealth(instance, zombie); got != mobBefore {
		t.Errorf("无附魔时攻击者生命 = %v, want %v（不应反弹）", got, mobBefore)
	}
	if got := thornsArmorDamage(player) - armorBefore; got != 1 {
		t.Errorf("护甲耐久损耗 = %d, want 1（只有受伤本身）", got)
	}
}

// TestThornsIgnoresProjectileDamage 验证箭矢等远程伤害不触发荆棘：
// 即使穿戴荆棘 III 且随机序列落在命中区间，也不反弹伤害。
func TestThornsIgnoresProjectileDamage(t *testing.T) {
	instance, player, zombie := thornsTestArena(t, "Sniper")
	equipThornsArmor(t, player, 3)
	armorBefore := thornsArmorDamage(player)
	mobBefore := thornsMobHealth(instance, zombie)

	instance.randState.Store(thornsSeedForRoll(t, instance, 3, true))
	position := thornsPlayerPosition(player)
	if !instance.damagePlayer(player, 4, "minecraft:skeleton", zombie.ID, instance.arrowDamageTypeID, &position) {
		t.Fatal("箭矢伤害未生效")
	}

	if got := thornsMobHealth(instance, zombie); got != mobBefore {
		t.Errorf("远程伤害后射手生命 = %v, want %v（荆棘不应对远程触发）", got, mobBefore)
	}
	if got := thornsArmorDamage(player) - armorBefore; got != 1 {
		t.Errorf("护甲耐久损耗 = %d, want 1（远程伤害不触发荆棘耐久）", got)
	}
}

// TestMobThornsReflectsPlayerMelee 验证生物护甲上的荆棘在玩家近战攻击时
// 反弹伤害给玩家。
func TestMobThornsReflectsPlayerMelee(t *testing.T) {
	instance, player, zombie := thornsTestArena(t, "Pricked")
	thornsID, ok := registry.EnchantmentID("minecraft:thorns")
	if !ok {
		t.Fatal("缺少荆棘附魔")
	}
	instance.entityMu.Lock()
	zombie.Equipment[protocol.EquipmentChest] = item.Stack{
		ItemID: mustItemID(t, "minecraft:diamond_chestplate"), Count: 1,
	}.WithEnchantment(thornsID, 3)
	// 提高生命值：本用例只观测反弹伤害，避免空手攻击直接击杀僵尸。
	zombie.Health = 200
	instance.entityMu.Unlock()
	before, _, _ := player.healthStatus()

	seed := thornsSeedForRoll(t, instance, 3, true)
	instance.randState.Store(seed)
	_ = instance.nextRandom() // 触发判定
	reflect := thornsReflectDamage(3, instance.nextRandom()%10000)
	instance.randState.Store(seed)
	instance.handleAttack(player, zombie.ID)

	// 玩家没有护甲：反弹伤害原样扣血。
	after, _, _ := player.healthStatus()
	if diff := before - after; math.Abs(float64(diff-reflect)) > 1e-3 {
		t.Errorf("玩家受到反弹伤害 %v, want %v（受伤前 %v，受伤后 %v）", diff, reflect, before, after)
	}
	// 空手近战伤害 1 点（原版 attack_damage 基础值）仍然正常结算。
	if got := thornsMobHealth(instance, zombie); got != 199 {
		t.Errorf("僵尸生命 = %v, want 199（空手 1 点伤害）", got)
	}
}

// thornsTestArena 创建测试服务器、清出一块平地，并在玩家 +Z 一格生成一只
// 僵尸；玩家初始没有穿护甲（由用例按需装备）。
func thornsTestArena(t *testing.T, name string) (*Server, *session, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	// 固定为夜晚：白天阳光下亡灵会着火，干扰生命值断言。
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, name)

	px, py, pz, _, _ := player.playerPosition()
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	baseY := int(math.Floor(py)) - 1
	for dx := -2; dx <= 2; dx++ {
		for dz := -1; dz <= 3; dz++ {
			instance.testWorld().SetBlock(baseX+dx, baseY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= 4; dy++ {
				instance.testWorld().SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px, py, pz+1)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	return instance, player, zombie
}

// equipThornsArmor 给玩家胸甲槽装备荆棘胸甲（level 0 表示无附魔的对照胸甲）。
func equipThornsArmor(t *testing.T, player *session, level int32) {
	t.Helper()
	armor := item.Stack{ItemID: mustItemID(t, "minecraft:diamond_chestplate"), Count: 1}
	if level > 0 {
		thornsID, ok := registry.EnchantmentID("minecraft:thorns")
		if !ok {
			t.Fatal("缺少荆棘附魔")
		}
		armor = armor.WithEnchantment(thornsID, level)
	}
	player.inventory.Set(item.SlotChest, armor)
}

// thornsArmorDamage 汇总玩家四件护甲的耐久损耗。
func thornsArmorDamage(player *session) int32 {
	total := int32(0)
	for _, slot := range []int{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead} {
		total += player.inventory.Get(slot).Damage
	}
	return total
}

// thornsMobHealth 读取生物当前生命值（entityMu 保护）。
func thornsMobHealth(instance *Server, m *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.Health
}

// thornsPlayerPosition 返回玩家的伤害来源位置快照。
func thornsPlayerPosition(player *session) [3]float64 {
	x, y, z, _, _ := player.playerPosition()
	return [3]float64{x, y, z}
}

// thornsSeedForRoll 返回让下一次荆棘掷骰命中（hit=true）或未命中的随机种子。
// randState 可以重复写入，因此先用 nextRandom 试算再回写同一个种子，等价于
// 把随机序列退回到试算之前（测试因此不依赖随机源的实现细节）。
func thornsSeedForRoll(t *testing.T, instance *Server, level int32, hit bool) uint64 {
	t.Helper()
	for seed := uint64(1); seed <= 1000; seed++ {
		instance.randState.Store(seed)
		if thornsRollHits(level, instance.nextRandom()%100) == hit {
			instance.randState.Store(seed)
			return seed
		}
	}
	t.Fatalf("在 1000 个种子内找不到命中=%v 的种子", hit)
	return 0
}
