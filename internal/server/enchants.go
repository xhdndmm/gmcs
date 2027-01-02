//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 附魔与护甲的数值效果。
//
// 数据来源（1.21.11）：
//   - 附魔数值来自服务端 jar 的 data/minecraft/enchantment/*.json（effects 段），
//     与 Enchantments 注册表 ID 一起由 registry 查询；
//   - 护甲值与韧性来自 reports/items.json 的 minecraft:attribute_modifiers
//     （registry.ArmorStats）；
//   - 伤害类型分类使用 data/minecraft/tags/damage_type 的标签
//     （registry.DamageTypeInTag：bypasses_armor / is_fall / is_fire /
//     is_explosion / is_projectile）。
//
// 实现范围（对照原版 LivingEntity / Player 字节码）：
//   - 护甲减伤 CombatRules.getDamageAfterAbsorb（护甲值、韧性、伤害值三者参与）；
//   - 护甲耐久：每次不穿透护甲的伤害按 max(1, 伤害/4) 损耗每件护甲，
//     不灭附魔按原版概率免除（护甲 (2L)/(10+5(L-1))、非护甲 L/(L+1)）；
//   - 保护类附魔：protection 每级 1 EPF、火焰/爆炸/弹射保护每级 2 EPF、
//     摔落保护每级 3 EPF，EPF 上限 20，最终伤害 ×(1 - EPF/25)；
//   - 近战：锋利 +1+0.5×(等级-1)、亡灵杀手/节肢杀手/穿刺对对应标签
//     +2.5×等级、击退 +0.5×等级、火焰附加 4 秒×等级、抢夺增加掉落；
//   - 荆棘：玩家/生物被近战攻击时按护甲荆棘等级概率反弹伤害
//     （15%×等级，伤害为 1–5 的均匀随机值）并消耗带荆棘护甲的耐久；
//   - 挖掘：效率 +等级²+1（仅在工具速度 > 1 时）、水下挖掘 ÷5（水下速掘无效化）、
//     精准采集、时运（矿石/红石/青金石/西瓜/燧石/树苗掉落）、剪刀采集树叶；
//   - 灵魂疾行：在灵魂沙/灵魂土上每级 +10.5% 移动速度（见
//     session.soulSpeedMovementMultiplierAt），并按走过的距离消耗靴子耐久；
//   - 深海探索者：每级把水中水平阻尼降低 1/3（water_movement_efficiency，
//     上限 III），只影响水平速度、不影响垂直游泳（模型见 player_physics.go）；
//   - 经验修补：拾取经验时修复装备/物品栏中带 mending 的受损物品（每点经验 2 点耐久）；
//   - 绑定诅咒：生存模式不能从盔甲槽取出；消失诅咒：死亡时不掉落；
//   - 迅捷潜行：潜行地面移动速度 0.3 + 0.15×等级（见 player_physics.go 的
//     sneakSpeedMultiplier，只修改潜行速度，不修改正常移动）；
//   - 冰霜行者：站立移动时把周围水源冻成霜冰、霜冰按方块光老化并融回水源
//     （见 player_physics.go 的冰霜行者段）。
//
// 未覆盖（docs/TODO.md 已记录）：其余移动属性
// （玩家移动由客户端负责）、经验修补在铁砧/砂轮之外的统计行为、
// 附魔对生物装备的效果（gmcs 生物不穿戴装备）。

// enchantIDs 是本次实现用到的附魔注册表 ID（首次使用时解析一次）。
type enchantIDs struct {
	sharpness            int32
	smite                int32
	baneOfArthropods     int32
	knockback            int32
	sweepingEdge         int32
	fireAspect           int32
	looting              int32
	efficiency           int32
	unbreaking           int32
	fortune              int32
	silkTouch            int32
	mending              int32
	power                int32
	punch                int32
	flame                int32
	infinity             int32
	protection           int32
	fireProtection       int32
	blastProtection      int32
	projectileProtection int32
	featherFalling       int32
	respiration          int32
	aquaAffinity         int32
	depthStrider         int32
	thorns               int32
	bindingCurse         int32
	vanishingCurse       int32
	frostWalker          int32
	quickCharge          int32
	multishot            int32
	piercing             int32
	loyalty              int32
	channeling           int32
	impaling             int32
	riptide              int32
	lunge                int32
	luckOfTheSea         int32
	lure                 int32
	soulSpeed            int32
	soulSpeedMaxLevel    int32
	swiftSneak           int32
	swiftSneakMaxLevel   int32
	windBurst            int32
}

// enchants 返回附魔 ID 表；缺失条目返回 -1（调用方按“无此附魔”处理）。
var enchants = sync.OnceValue(func() enchantIDs {
	lookup := func(name string) int32 {
		id, ok := registry.EnchantmentID(name)
		if !ok {
			return -1
		}
		return id
	}
	maxLevel := func(id int32) int32 {
		if id < 0 {
			return -1
		}
		if limit, ok := registry.EnchantmentMaxLevel(id); ok {
			return limit
		}
		return -1
	}
	soulSpeedID := lookup("minecraft:soul_speed")
	swiftSneakID := lookup("minecraft:swift_sneak")
	return enchantIDs{
		sharpness:            lookup("minecraft:sharpness"),
		smite:                lookup("minecraft:smite"),
		baneOfArthropods:     lookup("minecraft:bane_of_arthropods"),
		knockback:            lookup("minecraft:knockback"),
		sweepingEdge:         lookup("minecraft:sweeping_edge"),
		fireAspect:           lookup("minecraft:fire_aspect"),
		looting:              lookup("minecraft:looting"),
		efficiency:           lookup("minecraft:efficiency"),
		unbreaking:           lookup("minecraft:unbreaking"),
		fortune:              lookup("minecraft:fortune"),
		silkTouch:            lookup("minecraft:silk_touch"),
		mending:              lookup("minecraft:mending"),
		power:                lookup("minecraft:power"),
		punch:                lookup("minecraft:punch"),
		flame:                lookup("minecraft:flame"),
		infinity:             lookup("minecraft:infinity"),
		protection:           lookup("minecraft:protection"),
		fireProtection:       lookup("minecraft:fire_protection"),
		blastProtection:      lookup("minecraft:blast_protection"),
		projectileProtection: lookup("minecraft:projectile_protection"),
		featherFalling:       lookup("minecraft:feather_falling"),
		respiration:          lookup("minecraft:respiration"),
		aquaAffinity:         lookup("minecraft:aqua_affinity"),
		depthStrider:         lookup("minecraft:depth_strider"),
		thorns:               lookup("minecraft:thorns"),
		bindingCurse:         lookup("minecraft:binding_curse"),
		vanishingCurse:       lookup("minecraft:vanishing_curse"),
		frostWalker:          lookup("minecraft:frost_walker"),
		quickCharge:          lookup("minecraft:quick_charge"),
		multishot:            lookup("minecraft:multishot"),
		piercing:             lookup("minecraft:piercing"),
		loyalty:              lookup("minecraft:loyalty"),
		channeling:           lookup("minecraft:channeling"),
		impaling:             lookup("minecraft:impaling"),
		riptide:              lookup("minecraft:riptide"),
		lunge:                lookup("minecraft:lunge"),
		luckOfTheSea:         lookup("minecraft:luck_of_the_sea"),
		lure:                 lookup("minecraft:lure"),
		soulSpeed:            soulSpeedID,
		soulSpeedMaxLevel:    maxLevel(soulSpeedID),
		swiftSneak:           swiftSneakID,
		swiftSneakMaxLevel:   maxLevel(swiftSneakID),
		windBurst:            lookup("minecraft:wind_burst"),
	}
})

// enchantLevel 返回堆栈上指定附魔的等级（附魔 ID < 0 时为 0）。
func enchantLevel(stack item.Stack, id int32) int32 {
	if id < 0 || len(stack.Enchantments) == 0 {
		return 0
	}
	return stack.EnchantmentLevel(id)
}

// depthStriderLevel 返回物品上的深海探索者等级（0 表示无附魔）。
func depthStriderLevel(stack item.Stack) int32 {
	return enchantLevel(stack, enchants().depthStrider)
}

// linearEnchantValue 展开附魔 JSON 中的 linear 数值：
// base + per_level_above_first × (level - 1)，level ≥ 1。
func linearEnchantValue(base, perLevel float32, level int32) float32 {
	if level <= 0 {
		return 0
	}
	if level > maxEnchantCalcLevel {
		level = maxEnchantCalcLevel
	}
	return base + perLevel*float32(level-1)
}

// meleeEnchantDamage 返回锋利/亡灵杀手/节肢杀手/穿刺对目标的额外伤害
// （附魔 JSON：sharpness 1 + 0.5×(L-1)，smite/bane/impaling 2.5×L）。
// 穿刺同时作用于近战与投掷的三叉戟（1.21.11 的 impaling 是 damage 效果，
// 不是投掷物专属）；投掷路径在 arrows.go 单独结算。
func (s *Server) meleeEnchantDamage(held item.Stack, m *mob) float32 {
	if len(held.Enchantments) == 0 {
		return 0
	}
	ids := enchants()
	var sharpLvl, smiteLvl, baneLvl, impaleLvl int32
	for _, entry := range held.Enchantments {
		if entry.Level <= 0 {
			continue
		}
		switch entry.ID {
		case ids.sharpness:
			if entry.ID >= 0 && sharpLvl == 0 {
				sharpLvl = entry.Level
			}
		case ids.smite:
			if entry.ID >= 0 && smiteLvl == 0 {
				smiteLvl = entry.Level
			}
		case ids.baneOfArthropods:
			if entry.ID >= 0 && baneLvl == 0 {
				baneLvl = entry.Level
			}
		case ids.impaling:
			if entry.ID >= 0 && impaleLvl == 0 {
				impaleLvl = entry.Level
			}
		}
	}
	bonus := linearEnchantValue(1, 0.5, sharpLvl)
	if smiteLvl == 0 && baneLvl == 0 && impaleLvl == 0 {
		return bonus
	}
	entityType := s.mobTypeIDs[m.Kind]
	if smiteLvl > 0 && registry.EntityTypeInTag("minecraft:sensitive_to_smite", entityType) {
		bonus += linearEnchantValue(2.5, 2.5, smiteLvl)
	}
	if baneLvl > 0 && registry.EntityTypeInTag("minecraft:sensitive_to_bane_of_arthropods", entityType) {
		bonus += linearEnchantValue(2.5, 2.5, baneLvl)
	}
	if impaleLvl > 0 && registry.EntityTypeInTag("minecraft:sensitive_to_impaling", entityType) {
		bonus += linearEnchantValue(2.5, 2.5, impaleLvl)
	}
	return bonus
}

// armorValues 返回玩家当前装备提供的护甲值与韧性之和
// （原版 LivingEntity.getArmorValue / ARMOR_TOUGHNESS 属性）。
func (s *session) armorValues() (armor, toughness float32) {
	for _, slot := range [...]int{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead} {
		stack := s.inventory.Get(slot)
		if stack.IsEmpty() {
			continue
		}
		stats, ok := registry.ArmorStats(stack.ItemID)
		if !ok {
			continue
		}
		armor += stats.Armor
		toughness += stats.Toughness
	}
	return armor, toughness
}

// damageAfterArmor 复刻原版 CombatRules.getDamageAfterAbsorb：
// 有效护甲 = clamp(护甲 - 伤害/(2 + 韧性/4), 护甲×0.2, 20)，伤害 ×(1 - 有效护甲/25)。
func finiteFloat32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

const maxEnchantCalcLevel = 255

func damageAfterArmor(amount, armor, toughness float32) float32 {
	if !finiteFloat32(amount) {
		return 0
	}
	if amount <= 0 {
		return amount
	}
	if !finiteFloat32(armor) || armor <= 0 {
		return amount
	}
	if !finiteFloat32(toughness) || toughness < 0 {
		toughness = 0
	}
	effective := armor - amount/(2+toughness/4)
	effective = max(effective, armor*0.2)
	effective = min(effective, 20)
	if !finiteFloat32(effective) {
		return amount
	}
	return amount * (1 - effective/25)
}

// protectionEPF 返回护甲的保护类附魔有效保护点数（原版
// EnchantmentHelper.getDamageProtection；上限 20）。
func (s *session) protectionEPF(damageTypeID int32) float32 {
	var armorEnch [4]item.Stack
	count := 0
	for _, slot := range [...]int{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead} {
		stack := s.inventory.Get(slot)
		if stack.IsEmpty() || len(stack.Enchantments) == 0 {
			continue
		}
		armorEnch[count] = stack
		count++
	}
	if count == 0 {
		return 0
	}
	// 原版保护类附魔的 requirement 都要求伤害不绕过无敌帧。
	if registry.DamageTypeInTag("minecraft:bypasses_invulnerability", damageTypeID) {
		return 0
	}
	ids := enchants()
	var (
		fallChecked, isFall             bool
		fireChecked, isFire             bool
		explosionChecked, isExplosion   bool
		projectileChecked, isProjectile bool
		epf                             float32
	)
	for i := 0; i < count; i++ {
		for _, entry := range armorEnch[i].Enchantments {
			if entry.ID < 0 || entry.Level <= 0 {
				continue
			}
			switch entry.ID {
			case ids.protection:
				epf += float32(entry.Level)
			case ids.featherFalling:
				if !fallChecked {
					isFall = registry.DamageTypeInTag("minecraft:is_fall", damageTypeID)
					fallChecked = true
				}
				if isFall {
					epf += 3 * float32(entry.Level)
				}
			case ids.fireProtection:
				if !fireChecked {
					isFire = registry.DamageTypeInTag("minecraft:is_fire", damageTypeID)
					fireChecked = true
				}
				if isFire {
					epf += 2 * float32(entry.Level)
				}
			case ids.blastProtection:
				if !explosionChecked {
					isExplosion = registry.DamageTypeInTag("minecraft:is_explosion", damageTypeID)
					explosionChecked = true
				}
				if isExplosion {
					epf += 2 * float32(entry.Level)
				}
			case ids.projectileProtection:
				if !projectileChecked {
					isProjectile = registry.DamageTypeInTag("minecraft:is_projectile", damageTypeID)
					projectileChecked = true
				}
				if isProjectile {
					epf += 2 * float32(entry.Level)
				}
			}
		}
		if epf >= 20 {
			return 20
		}
	}
	return epf
}

// damageAfterEnchantments 复刻原版 CombatRules.getDamageAfterMagicAbsorb：
// 伤害 ×(1 - min(EPF,20)/25)。
func damageAfterEnchantments(amount, epf float32) float32 {
	if epf <= 0 {
		return amount
	}
	return amount * (1 - min(epf, 20)/25)
}

// computePlayerDamage 计算玩家受到的最终伤害与护甲耐久损耗量。
// 纯计算（除读取物品栏外无副作用）；护甲耐久由调用方在读/写锁外施加。
//
// 护甲耐久量按原版使用“减伤前的伤害”：max(1, 伤害/4)。
func (s *Server) computePlayerDamage(player *session, amount float32, damageTypeID int32) (final, armorDamage float32) {
	if !finiteFloat32(amount) || amount <= 0 {
		return 0, 0
	}
	final = amount
	if !registry.DamageTypeInTag("minecraft:bypasses_armor", damageTypeID) {
		armor, toughness := player.armorValues()
		final = damageAfterArmor(final, armor, toughness)
		armorDamage = float32(math.Max(1, float64(amount)/4))
	}
	if !registry.DamageTypeInTag("minecraft:bypasses_enchantments", damageTypeID) {
		final = damageAfterEnchantments(final, player.protectionEPF(damageTypeID))
	}
	if !finiteFloat32(final) || final < 0 {
		final = 0
	}
	return final, armorDamage
}

// damagePlayerArmor 按原版 Player.hurtArmor 损耗每件护甲：
// amount 是 computePlayerDamage 已按 max(1, 伤害/4) 计算好的每件损耗
// （不灭附魔可能免除）。
func (s *Server) damagePlayerArmor(player *session, amount float32) {
	if amount <= 0 {
		return
	}
	damage := int32(math.Max(1, float64(amount)))
	for _, slot := range [...]int{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead} {
		stack := player.inventory.Get(slot)
		if stack.IsEmpty() {
			continue
		}
		if _, ok := registry.MaxDamage(stack.ItemID); !ok {
			continue
		}
		if !unbreakingSavesDurability(player.server, stack, true) {
			player.damageInventoryItem(slot, damage)
		}
	}
}

// 荆棘：玩家/生物被近战攻击时按护甲上的荆棘等级概率把伤害反弹给攻击者。
//
// 触发概率 0.15×等级（I/II/III = 15%/30%/45%）：每件带荆棘的护甲按
// 自己的等级独立掷骰（与原版每件装备各执行一次 post_attack 效果一致），
// 命中时按 effects 段的 damage_entity（min 1、max 5）生成 [1,5) 的均匀
// 随机伤害，并给该护甲槽损耗 2 点耐久（不灭附魔按概率免除，见
// damageThornsArmorSlot）。
//
// 未覆盖：
//   - 只对近战伤害类型（mob_attack / player_attack）触发，箭矢等远程伤害、
//     爆炸、魔法与环境伤害都不触发；gmcs 里龙息以外的接触伤害（末影龙俯冲、
//     唤魔者尖牙）也复用 mob_attack，因此同样会触发；
//   - 完全被盾牌挡下的攻击不触发（damagePlayer 在结算伤害前就已返回）；
//   - 生物护甲的耐久损耗未建模（gmcs 生物盔甲没有耐久系统）；生物之间的
//     近战（mob_ai 的 damageMobFrom）未接入荆棘。

// thornsChancePercent 返回荆棘等级的触发概率百分比（15%×等级，上限 100%）。
func thornsChancePercent(level int32) int {
	if level <= 0 {
		return 0
	}
	if level >= 7 {
		return 100
	}
	return int(level * 15)
}

// thornsRollHits 判定 0–99 的均匀随机数 roll 是否命中荆棘触发概率。
func thornsRollHits(level int32, roll uint64) bool {
	chance := thornsChancePercent(level)
	return chance > 0 && int(roll%100) < chance
}

// thornsReflectDamage 返回荆棘反弹伤害：原版 thorns.json 的 damage_entity
// 为 min_damage=1、max_damage=5，DamageEntity 用 Mth.randomBetween 取值，
// 即 [1,5) 的均匀随机浮点数。roll 是 0–9999 的均匀随机数。
func thornsReflectDamage(level int32, roll uint64) float32 {
	if level <= 0 {
		return 0
	}
	return 1 + 4*float32(roll%10000)/10000
}

// thornsDamageTypeID 返回 minecraft:thorns 伤害类型的注册表同步 ID
// （缺失时为 0，此时反弹伤害不生效）。反弹使用独立伤害类型，因此不会再次
// 触发荆棘，避免近战反弹互相递归。
var thornsDamageTypeID = sync.OnceValue(func() int32 {
	if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:thorns"); ok {
		return id
	}
	return 0
})

// rollThorns 按单件护甲的荆棘等级掷一次触发判定；命中时返回反弹伤害，
// 未触发返回 0。
func (s *Server) rollThorns(level int32) float32 {
	if !thornsRollHits(level, s.nextRandom()%100) {
		return 0
	}
	return thornsReflectDamage(level, s.nextRandom()%10000)
}

// thornsMeleeDamage 报告伤害类型是否属于近战攻击（荆棘只对近战触发）。
func (s *Server) thornsMeleeDamage(damageTypeID int32) bool {
	return damageTypeID != 0 &&
		(damageTypeID == s.mobAttackDamageTypeID || damageTypeID == s.playerAttackDamageTypeID)
}

// playerThornsReflect 结算玩家被近战攻击后的荆棘反弹：每件带荆棘的护甲
// 独立掷骰，命中时消耗该件护甲耐久并把伤害累加返回（0 表示未触发）。
// attackerID 是攻击者实体 ID（0 表示没有实体来源）。
func (s *Server) playerThornsReflect(player *session, damageTypeID, attackerID int32) float32 {
	if attackerID == 0 || attackerID == player.entityID || !s.thornsMeleeDamage(damageTypeID) {
		return 0
	}
	id := enchants().thorns
	if id < 0 {
		return 0
	}
	total := float32(0)
	for _, slot := range [...]int{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead} {
		stack := player.inventory.Get(slot)
		level := enchantLevel(stack, id)
		if level <= 0 {
			continue
		}
		reflect := s.rollThorns(level)
		if reflect <= 0 {
			continue
		}
		total += reflect
		s.damageThornsArmorSlot(player, slot, stack)
	}
	return total
}

// damageThornsArmorSlot 按原版 thorns.json 的 change_item_damage(2) 损耗
// 单件触发荆棘的护甲；不灭附魔按概率免除。
func (s *Server) damageThornsArmorSlot(player *session, slot int, stack item.Stack) {
	if id := enchants().thorns; id < 0 || enchantLevel(stack, id) <= 0 {
		return
	}
	if _, ok := registry.MaxDamage(stack.ItemID); !ok {
		return
	}
	if unbreakingSavesDurability(s, stack, true) {
		return
	}
	player.damageInventoryItem(slot, 2)
}

// mobThornsReflectWithPackets 结算生物荆棘反弹与护甲耐久消耗，并返回需要广播的装备变更包。
func (s *Server) mobThornsReflectWithPackets(m *mob) (float32, [][]byte) {
	if m == nil {
		return 0, nil
	}
	id := enchants().thorns
	if id < 0 {
		return 0, nil
	}
	total := float32(0)
	var changed []protocol.EquipmentSlotEntry
	for _, slot := range [...]int{protocol.EquipmentHead, protocol.EquipmentChest, protocol.EquipmentLegs, protocol.EquipmentFeet} {
		stack := m.Equipment[slot]
		level := enchantLevel(stack, id)
		if level <= 0 {
			continue
		}
		reflect := s.rollThorns(level)
		if reflect <= 0 {
			continue
		}
		total += reflect
		maxDamage, ok := registry.MaxDamage(stack.ItemID)
		if !ok || maxDamage <= 0 {
			continue
		}
		if unbreakingSavesDurability(s, stack, true) {
			continue
		}
		stack.Damage += 2
		if stack.Damage >= maxDamage {
			m.Equipment[slot] = item.Empty()
			changed = append(changed, protocol.EquipmentSlotEntry{
				Slot: byte(slot),
				Data: item.Empty().AppendSlot(nil),
			})
		} else {
			m.Equipment[slot] = stack
		}
	}
	if len(changed) == 0 {
		return total, nil
	}
	return total, [][]byte{protocol.EncodeSetEquipment(m.ID, changed)}
}

// applyThornsReflect 把荆棘反弹伤害结算给攻击者：玩家走正常受伤流程，生物按
// damageMobFrom 结算并广播/掉落。必须在 entityMu 之外调用。
func (s *Server) applyThornsReflect(victim *session, attackerID int32, damage float32) {
	damageType := thornsDamageTypeID()
	if damage <= 0 || damageType == 0 || attackerID == 0 || attackerID == victim.entityID {
		return
	}
	vx, vy, vz, _, _ := victim.playerPosition()
	position := [3]float64{vx, vy, vz}
	if attacker := s.playerByEntityID(attackerID); attacker != nil && attacker != victim {
		s.damagePlayer(attacker, damage, victim.name, victim.entityID, damageType, &position)
		return
	}
	s.entityMu.Lock()
	m := s.mobs[attackerID]
	if m == nil || m.Dead {
		s.entityMu.Unlock()
		return
	}
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	applied := s.damageMobFrom(nil, m, damage, damageType, &env)
	s.entityMu.Unlock()
	if !applied {
		return
	}
	for _, packet := range env.packets {
		s.broadcastToNearby(env.dim, packet, env.x, env.z, s.playerSnapshot())
	}
	if env.drop {
		s.dropMobLoot(env.kind, env.dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
	}
}

// unbreakingSaveChance 返回不灭附魔免除本次耐久损耗的概率。
// 护甲：(2L)/(10+5(L-1))；非护甲：L/(L+1)
// （数值展开自 1.21.11 的 unbreaking 附魔 JSON）。
func unbreakingSaveChance(level int32, armor bool) float64 {
	if level <= 0 {
		return 0
	}
	if armor {
		numerator := 2.0 + 2.0*float64(level-1)
		denominator := 10.0 + 5.0*float64(level-1)
		return numerator / denominator
	}
	return float64(level) / float64(level+1)
}

// unbreakingSavesDurability 按原版不灭附魔的概率判定本次耐久损耗是否被免除。
func unbreakingSavesDurability(server *Server, stack item.Stack, armor bool) bool {
	chance := unbreakingSaveChance(enchantLevel(stack, enchants().unbreaking), armor)
	if chance <= 0 {
		return false
	}
	return float64(server.nextRandom()%10000) < chance*10000
}

// damageInventoryItem 对物品栏槽位施加耐久损耗；耐久耗尽时移除物品并同步。
// 读-改-写在物品栏锁内一次完成，避免与读循环的槽位写入互相覆盖
// （Tick 线程的护甲损耗与读循环的容器操作可能并发）。
func (s *session) damageInventoryItem(slot int, amount int32) {
	_ = s.damageInventoryItemMatching(slot, amount, nil)
}

func (s *session) damageInventoryItemMatching(slot int, amount int32, match func(item.Stack) bool) bool {
	stack, maxDamage, ok := s.inventory.DamageMatching(slot, amount, match)
	if !ok {
		return false
	}
	if stack.Damage >= maxDamage {
		if name, ok := registry.ItemName(stack.ItemID); ok {
			s.server.awardPlayerStat(s, statCategoryBroken, name, 1)
		}
		s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), item.Empty().AppendSlot(nil)))
		// 原版物品损坏：Range/Entity Event 0（播放损坏音效）。
		x, _, z, _, _ := s.playerPosition()
		s.server.writeToNearbyPlayers(protocol.EncodeEntityEvent(s.entityID, 0), s.dimensionID(), x, z, nil)
		return true
	}
	s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
	return true
}

// swiftSneakLevel 返回装备提供的迅捷潜行等级（0 表示无附魔）。
// 原版把迅捷潜行的效果作为属性修饰符施加在装备上（目标
// minecraft:player.sneaking_speed），因此取四件护甲槽的最高等级，
// 并按附魔数据的最大等级（III）截断。
// 仅由会话读循环调用（与 handleMove 同 goroutine）。
func (s *session) swiftSneakLevel() int32 {
	ids := enchants()
	if ids.swiftSneak < 0 {
		return 0
	}
	best := int32(0)
	for _, slot := range [...]int{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead} {
		if level := enchantLevel(s.inventory.Get(slot), ids.swiftSneak); level > best {
			best = level
		}
	}
	if ids.swiftSneakMaxLevel >= 0 && best > ids.swiftSneakMaxLevel {
		best = ids.swiftSneakMaxLevel
	}
	return best
}

// airCapacityForHelmet 按原版 LivingEntity.getMaxAirSupply 计算头盔水下呼吸附魔
// 提供的氧气上限（300 + respiration * 20），供玩家与非玩家 LivingEntity 共用。
func airCapacityForHelmet(helmet item.Stack) int {
	level := enchantLevel(helmet, enchants().respiration)
	if level <= 0 {
		return maxPlayerAir
	}
	if level > maxEnchantCalcLevel {
		level = maxEnchantCalcLevel
	}
	return maxPlayerAir + int(level)*20
}

// airCapacityValue 返回缓存的氧气上限（原版
// LivingEntity.getMaxAirSupply = 300 + oxygen_bonus×20）。
// 上限由 read loop 的 refreshEquipmentSnapshot 更新；未初始化的轻量
// 会话回退到基础值。
func (s *session) airCapacityValue() int {
	capacity := s.airCapacity.Load()
	if capacity <= 0 {
		return maxPlayerAir
	}
	return int(capacity)
}

// miningEnchantSpeed 返回效率附魔对挖掘速度的加成（原版
// Item.getDestroySpeed：工具速度 > 1 时 +等级²+1）。
func miningEnchantSpeed(held item.Stack, base float32) float32 {
	if base <= 1 {
		return base
	}
	level := enchantLevel(held, enchants().efficiency)
	if level <= 0 {
		return base
	}
	if level > maxEnchantCalcLevel {
		level = maxEnchantCalcLevel
	}
	return base + float32(level*level+1)
}

// 灵魂疾行（soul_speed）的数值：
//   - 移动速度每级 +10.5%（原版 SoulSpeedEnchantment.SPEED_BOOST_PER_LEVEL，
//     以 1 + 0.105×等级 的形式乘到 movement_speed 属性上）；
//   - 在灵魂沙/灵魂土上移动时消耗靴子耐久（1 点/次，是否发生按位移折算）。
//     原版逐 tick 的耐久触发概率常量无法在本环境对照反编译字节码确认，
//     这里取“每 4 格 1 点”的近似：单次移动的触发概率 = 位移×0.25（上限 1）；
//   - 最大等级 3 取自附魔注册表的 max_level（registry.EnchantmentMaxLevel）。
const (
	soulSpeedSpeedBoostPerLevel = 0.105
	soulSpeedDurabilityPerBlock = 0.25
)

// soulSpeedLevel 返回靴子上生效的灵魂疾行等级：按原版 max_level
// （注册表 max_level，1.21.11 为 3）钳制，异常组件无法把速度抬到上限以上。
func soulSpeedLevel(boots item.Stack) int32 {
	ids := enchants()
	level := enchantLevel(boots, ids.soulSpeed)
	if ids.soulSpeedMaxLevel >= 0 && level > ids.soulSpeedMaxLevel {
		return ids.soulSpeedMaxLevel
	}
	return level
}

// soulSpeedMovementMultiplier 返回灵魂疾行等级对应的移动速度乘数
// （1 + 0.105×等级；等级 <= 0 时为 1）。
func soulSpeedMovementMultiplier(level int32) float64 {
	if level <= 0 {
		return 1
	}
	return 1 + soulSpeedSpeedBoostPerLevel*float64(level)
}

// soulSpeedWearChance 返回一次水平位移因灵魂疾行消耗 1 点靴子耐久的概率
// （近似模型：每 4 格 1 点，位移为 0 时不消耗）。
func soulSpeedWearChance(distance float64) float64 {
	if distance <= 0 {
		return 0
	}
	return math.Min(distance*soulSpeedDurabilityPerBlock, 1)
}

// soulSpeedWearsDurability 按 soulSpeedWearChance 的概率判定本次移动是否
// 消耗 1 点靴子耐久。
func soulSpeedWearsDurability(server *Server, distance float64) bool {
	chance := soulSpeedWearChance(distance)
	if chance <= 0 {
		return false
	}
	return float64(server.nextRandom()%10000) < chance*10000
}

// hasSilkTouch/hasFortune 返回附魔等级（0 表示无）。
func hasSilkTouch(held item.Stack) int32 {
	return enchantLevel(held, enchants().silkTouch)
}

func fortuneLevel(held item.Stack) int32 {
	return enchantLevel(held, enchants().fortune)
}

// lootingLevel 返回抢夺等级。
func lootingLevel(held item.Stack) int32 {
	return enchantLevel(held, enchants().looting)
}

// r1608MendingItemsInto 将带经验修补的可损坏物品槽位写入调用方提供的栈上缓冲，
// 避免拾取经验球时产生切片堆分配。
func r1608MendingItemsInto(s *session, buf *[45]int) []int {
	mending := enchants().mending
	if mending < 0 {
		return nil
	}
	slots := buf[:0]
	all := s.inventory.Slots() // 一次加锁取快照
	for slot, stack := range all {
		if stack.IsEmpty() || enchantLevel(stack, mending) <= 0 {
			continue
		}
		maxDamage, ok := registry.MaxDamage(stack.ItemID)
		if !ok || stack.Damage <= 0 || stack.Damage >= maxDamage {
			continue
		}
		slots = append(slots, slot)
	}
	return slots
}

// mendingItems 返回带经验修补的可损坏物品槽位。
// 按固定槽位顺序遍历（原版随机选择；gmcs 使用确定顺序以便测试）。
// 一次加锁取整栏快照，避免在 Tick 线程反复加锁。
func (s *session) mendingItems() []int {
	var buf [45]int
	slots := r1608MendingItemsInto(s, &buf)
	if len(slots) == 0 {
		return nil
	}
	out := make([]int, len(slots))
	copy(out, slots)
	return out
}

// repairWithExperience 消耗经验修复带经验修补的物品，返回消耗的经验点数。
// 原版 repair_with_xp 的 multiply 因子为 2（每点经验修复 2 点耐久）。
// 修复在物品栏锁内完成，避免与读循环的槽位写入互相覆盖。
func (s *session) repairWithExperience(points int32) int32 {
	if points <= 0 {
		return 0
	}
	remaining := points
	mending := enchants().mending
	var buf [45]int
	for _, slot := range r1608MendingItemsInto(s, &buf) {
		if remaining <= 0 {
			break
		}
		// 快照之后槽位可能被读循环移动/清空：重新确认附魔后再修复。
		if enchantLevel(s.inventory.Get(slot), mending) <= 0 {
			continue
		}
		stack, used, ok := s.inventory.Repair(slot, remaining)
		if !ok || used <= 0 {
			continue
		}
		s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
		remaining -= used
	}
	return points - remaining
}

// frostWalkerLevel 返回靴子上的冰霜行者等级（0 表示无）。
func frostWalkerLevel(stack item.Stack) int32 {
	return enchantLevel(stack, enchants().frostWalker)
}

// frostWalkerDamageImmune 报告玩家是否免疫本次伤害：冰霜行者的附魔数据
// 带 minecraft:damage_immunity，requirements 匹配 burn_from_stepping
// （campfire、hot_floor）且不匹配 bypasses_invulnerability。
func (s *session) frostWalkerDamageImmune(damageTypeID int32) bool {
	if frostWalkerLevel(s.inventory.Get(item.SlotFeet)) <= 0 {
		return false
	}
	return registry.DamageTypeInTag("minecraft:burn_from_stepping", damageTypeID) &&
		!registry.DamageTypeInTag("minecraft:bypasses_invulnerability", damageTypeID)
}

// hasBindingCurse 报告物品是否带绑定诅咒。
func hasBindingCurse(stack item.Stack) bool {
	return enchantLevel(stack, enchants().bindingCurse) > 0
}

// hasVanishingCurse 报告物品是否带消失诅咒。
func hasVanishingCurse(stack item.Stack) bool {
	return enchantLevel(stack, enchants().vanishingCurse) > 0
}
