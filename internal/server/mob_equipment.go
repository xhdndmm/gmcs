//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// rollMobEquipment 为自然生成的僵尸/骷髅随机装备武器与盔甲。
// 原版装备概率受难度影响；这里使用固定的低概率表，避免生物过强。
func (s *Server) rollMobEquipment(m *mob) {
	switch m.Kind {
	case mobZombie:
		if s.nextRandom()%100 < 40 {
			// 僵尸主手：铁剑/铁锹等；这里用铁剑。
			if stack, err := item.FromName("minecraft:iron_sword", 1); err == nil {
				m.Equipment[protocol.EquipmentMainHand] = stack
			}
		}
		for _, slot := range []int{protocol.EquipmentHead, protocol.EquipmentChest, protocol.EquipmentLegs, protocol.EquipmentFeet} {
			if s.nextRandom()%100 >= 18 {
				continue
			}
			name := map[int]string{
				protocol.EquipmentHead:  "minecraft:iron_helmet",
				protocol.EquipmentChest: "minecraft:iron_chestplate",
				protocol.EquipmentLegs:  "minecraft:iron_leggings",
				protocol.EquipmentFeet:  "minecraft:iron_boots",
			}[slot]
			if stack, err := item.FromName(name, 1); err == nil {
				m.Equipment[slot] = stack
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
	for _, stack := range m.Equipment {
		if !stack.IsEmpty() {
			return true
		}
	}
	return false
}

// mobEquipmentPacket 编码生物全部 7 个装备槽；没有装备时返回 nil。
func mobEquipmentPacket(m *mob) []byte {
	hasEquipment := false
	for _, stack := range m.Equipment {
		if !stack.IsEmpty() {
			hasEquipment = true
			break
		}
	}
	if !hasEquipment {
		return nil
	}
	entries := make([]protocol.EquipmentSlotEntry, 0, protocol.EquipmentSlotCount)
	for slot := byte(0); slot < protocol.EquipmentSlotCount; slot++ {
		entries = append(entries, protocol.EquipmentSlotEntry{
			Slot: slot,
			Data: m.Equipment[slot].AppendSlot(nil),
		})
	}
	return protocol.EncodeSetEquipment(m.ID, entries)
}

// mobArmorValues 汇总生物盔甲的护甲值与韧性。
func mobArmorValues(m *mob) (armor, toughness float32) {
	for _, slot := range []int{protocol.EquipmentHead, protocol.EquipmentChest, protocol.EquipmentLegs, protocol.EquipmentFeet} {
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
	return isItem(m.Equipment[protocol.EquipmentMainHand], "minecraft:trident")
}

// tridentItemID 返回三叉戟物品 ID（注册表缺失时为 0）。
func tridentItemID() int32 {
	id, _ := registry.ItemID("minecraft:trident")
	return id
}
