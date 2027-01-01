//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

var (
	mobArmorEquipSlots = [4]int{protocol.EquipmentHead, protocol.EquipmentChest, protocol.EquipmentLegs, protocol.EquipmentFeet}
	mobArmorAllSlots   = [5]int{protocol.EquipmentHead, protocol.EquipmentChest, protocol.EquipmentLegs, protocol.EquipmentFeet, protocol.EquipmentBody}
	emptySlotBytes     = [1]byte{0}

	tridentIDOnce      sync.Once
	cachedTridentID    int32
	ironSpearOnce      sync.Once
	ironSpearAvailable bool
)

// equipmentRandomFloat 返回 [0,1) 随机数（一次 nextRandom 调用，对应原版
// RandomSource.nextFloat 的 24 位尾数）。
func (s *Server) equipmentRandomFloat() float32 {
	return float32(s.nextRandom()&0xFFFFFF) / float32(1<<24)
}

// equipmentDifficultyMultiplier 返回原版 Difficulty.getSpecialMultiplier()。
func (s *Server) equipmentDifficultyMultiplier() float32 {
	switch s.difficultyID() {
	case uint8(config.DifficultyEasy):
		return 0.75
	case uint8(config.DifficultyHard):
		return 1.5
	default:
		return 1
	}
}

// 原版 Mob.getEquipmentForSlot 的护甲表（0 leather .. 5 diamond）。
var mobArmorByType = [6][4]string{
	{"minecraft:leather_helmet", "minecraft:leather_chestplate", "minecraft:leather_leggings", "minecraft:leather_boots"},
	{"minecraft:copper_helmet", "minecraft:copper_chestplate", "minecraft:copper_leggings", "minecraft:copper_boots"},
	{"minecraft:golden_helmet", "minecraft:golden_chestplate", "minecraft:golden_leggings", "minecraft:golden_boots"},
	{"minecraft:chainmail_helmet", "minecraft:chainmail_chestplate", "minecraft:chainmail_leggings", "minecraft:chainmail_boots"},
	{"minecraft:iron_helmet", "minecraft:iron_chestplate", "minecraft:iron_leggings", "minecraft:iron_boots"},
	{"minecraft:diamond_helmet", "minecraft:diamond_chestplate", "minecraft:diamond_leggings", "minecraft:diamond_boots"},
}

// rollMobEquipment 为自然生成的僵尸/骷髅随机装备武器与盔甲。
// 僵尸按原版 Mob.populateDefaultEquipmentSlots + Zombie.populateDefaultEquipmentSlots：
//   - 15% × 难度倍率触发盔甲，单次选择材质并可能向上偏移；
//   - 首件之后普通难度每槽 25%、困难 10% 继续补齐，避免满地满甲僵尸；
//   - 主手武器仅 1%（困难 5%）触发。
func (s *Server) rollMobEquipment(m *mob) {
	if s == nil || m == nil {
		return
	}
	switch m.Kind {
	case mobZombie:
		hard := s.difficultyID() == uint8(config.DifficultyHard)
		if s.equipmentRandomFloat() < 0.15*s.equipmentDifficultyMultiplier() {
			armorType := s.nextInt(3)
			for i := 0; i < 3; i++ {
				if s.equipmentRandomFloat() < 0.1087 {
					armorType++
				}
			}
			if armorType > 5 {
				armorType = 5
			}
			partialChance := float32(0.25)
			if hard {
				partialChance = 0.1
			}
			first := true
			for index, slot := range mobArmorEquipSlots {
				if !first && s.equipmentRandomFloat() < partialChance {
					break
				}
				first = false
				if !m.Equipment[slot].IsEmpty() {
					continue
				}
				if stack, err := item.FromName(mobArmorByType[armorType][index], 1); err == nil {
					m.Equipment[slot] = stack
				}
			}
		}
		weaponChance := float32(0.01)
		if hard {
			weaponChance = 0.05
		}
		if s.equipmentRandomFloat() < weaponChance && m.Equipment[protocol.EquipmentMainHand].IsEmpty() {
			roll := s.nextInt(6)
			name := "minecraft:iron_shovel"
			if roll == 0 {
				name = "minecraft:iron_sword"
			} else if roll == 1 {
				ironSpearOnce.Do(func() {
					_, err := registry.ItemID("minecraft:iron_spear")
					ironSpearAvailable = err == nil
				})
				if ironSpearAvailable {
					name = "minecraft:iron_spear"
				}
			}
			if stack, err := item.FromName(name, 1); err == nil {
				m.Equipment[protocol.EquipmentMainHand] = stack
			}
		}
	case mobPillager:
		if stack, err := item.FromName("minecraft:crossbow", 1); err == nil {
			m.Equipment[protocol.EquipmentMainHand] = stack
		}
	case mobVindicator:
		if stack, err := item.FromName("minecraft:iron_axe", 1); err == nil {
			m.Equipment[protocol.EquipmentMainHand] = stack
		}
	case mobPiglinBrute:
		// 猪灵蛮兵默认持金斧（仅显示，近战伤害使用 mobStats）。
		if stack, err := item.FromName("minecraft:golden_axe", 1); err == nil {
			m.Equipment[protocol.EquipmentMainHand] = stack
		}
	case mobDrowned:
		// 溺尸有概率携带三叉戟并远程投掷（原版自然装备概率的简化）。
		if s.nextRandom()%100 < 15 {
			if stack, err := item.FromName("minecraft:trident", 1); err == nil {
				m.Equipment[protocol.EquipmentMainHand] = stack
			}
		}
	case mobSkeleton:
		// 骷髅的弓只用于显示；射击逻辑仍由现有的箭矢 AI 处理。
		if stack, err := item.FromName("minecraft:bow", 1); err == nil {
			m.Equipment[protocol.EquipmentMainHand] = stack
		}
	case mobSnowGolem:
		// 原版雪傀儡默认戴雕刻南瓜；右键剪刀可取下并掉落南瓜。
		if stack, err := item.FromName("minecraft:carved_pumpkin", 1); err == nil {
			m.Equipment[protocol.EquipmentHead] = stack
		}
	}
}

// mobHasEquipment 报告生物是否有任意非空装备槽。
func mobHasEquipment(m *mob) bool {
	if m == nil {
		return false
	}
	for _, stack := range m.Equipment {
		if !stack.IsEmpty() {
			return true
		}
	}
	return false
}

// mobEquipmentPacket 编码生物全部 7 个装备槽；没有装备时返回 nil。
func mobEquipmentPacket(m *mob) []byte {
	if !mobHasEquipment(m) {
		return nil
	}
	return mobEquipmentPacketAlways(m)
}

// mobEquipmentPacketAlways 编码生物全部 7 个装备槽（即使全部为空也下发，
// 用于清空客户端最后一格装备）。
func mobEquipmentPacketAlways(m *mob) []byte {
	if m == nil {
		return nil
	}
	var entries [protocol.EquipmentSlotCount]protocol.EquipmentSlotEntry
	for slot := byte(0); slot < protocol.EquipmentSlotCount; slot++ {
		var data []byte
		if m.Equipment[slot].IsEmpty() {
			data = emptySlotBytes[:]
		} else {
			data = m.Equipment[slot].AppendSlot(nil)
		}
		entries[slot] = protocol.EquipmentSlotEntry{
			Slot: slot,
			Data: data,
		}
	}
	return protocol.EncodeSetEquipment(m.ID, entries[:])
}

// damageMobHeadEquipmentLocked 处理阳光点燃前的头部装备损耗（原版
// Zombie/AbstractSkeleton.aiStep）：有头盔时不点燃，随机消耗 0–1 点耐久，
// 耐久归零则移除并广播装备槽。返回 true 表示头部装备挡住了阳光燃烧。
// 调用方必须持有 entityMu。
func (s *Server) damageMobHeadEquipmentLocked(m *mob, env *mobEnvironment) bool {
	if s == nil || m == nil {
		return false
	}
	stack := m.Equipment[protocol.EquipmentHead]
	if stack.IsEmpty() {
		return false
	}
	if maxDamage, ok := registry.MaxDamage(stack.ItemID); ok && maxDamage > 0 {
		if s.nextInt(2) > 0 {
			stack.Damage++
			if stack.Damage >= maxDamage {
				stack = item.Empty()
			}
			m.Equipment[protocol.EquipmentHead] = stack
			if env != nil {
				if packet := mobEquipmentPacketAlways(m); packet != nil {
					env.packets = append(env.packets, packet)
				}
			}
		}
	}
	return true
}

// mobArmorValues 汇总生物盔甲（含 body 槽马铠/鹦鹉螺铠）的护甲值与韧性。
func mobArmorValues(m *mob) (armor, toughness float32) {
	if m == nil {
		return 0, 0
	}
	for _, slot := range mobArmorAllSlots {
		stack := m.Equipment[slot]
		if stack.IsEmpty() {
			continue
		}
		if stats, ok := registry.ArmorStats(stack.ItemID); ok {
			armor += stats.Armor
			toughness += stats.Toughness
		}
	}
	return armor, toughness
}

// applyMobBodyArmorReduction 按原版 CombatRules.getDamageAfterAbsorb 对穿戴
// body 槽护甲（马铠/鹦鹉螺铠等，不含已单独走狼铠吸收的狼）的生物减免伤害。
func applyMobBodyArmorReduction(m *mob, damage float32, damageTypeID int32) float32 {
	if !isFiniteFloat32(damage) {
		return 0
	}
	if m == nil || damage <= 0 || m.Kind == mobWolf {
		return damage
	}
	body := m.Equipment[protocol.EquipmentBody]
	if body.IsEmpty() || registry.DamageTypeInTag("minecraft:bypasses_armor", damageTypeID) {
		return damage
	}
	stats, ok := registry.ArmorStats(body.ItemID)
	if !ok || stats.Armor <= 0 {
		return damage
	}
	return damageAfterArmor(damage, stats.Armor, stats.Toughness)
}

// strayArrowPotion 返回怪物箭矢携带的药水内容（0 = 普通箭）。
// 流浪者的箭矢在原版中附加 30 秒缓慢效果。
func strayArrowPotion(kind mobKind) int32 {
	if kind == mobStray {
		return registry.PotionSlowness + 1
	}
	if kind == mobBogged {
		return registry.PotionPoison + 1
	}
	return 0
}

// mobHoldsTrident 报告生物主手是否持有三叉戟。
func mobHoldsTrident(m *mob) bool {
	if m == nil {
		return false
	}
	return isItem(m.Equipment[protocol.EquipmentMainHand], "minecraft:trident")
}

// tridentItemID 返回三叉戟物品 ID（注册表缺失时为 0）。
func tridentItemID() int32 {
	tridentIDOnce.Do(func() {
		cachedTridentID, _ = registry.ItemID("minecraft:trident")
	})
	return cachedTridentID
}

// mobCanPickUpItem 报告生物是否允许拾取该物品作为装备：
// 1.21.11 规则下，骷髅变种（骷髅/流浪者/沼骸/凋灵骷髅/干尸）与溺尸不再拾取任何长矛。
func mobCanPickUpItem(kind mobKind, stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	switch kind {
	case mobSkeleton, mobStray, mobBogged, mobWitherSkeleton, mobParched, mobDrowned:
		if isSpearStack(stack) {
			return false
		}
	}
	return true
}
