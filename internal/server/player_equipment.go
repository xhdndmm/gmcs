//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 玩家装备同步（Set Equipment，0x64）：让其他玩家看到手持物品与盔甲。
//
// 变更检测：物品栏由会话串行访问，因此 6 个装备槽的快照在会话读循环里维护
// （每收到一个数据包刷新一次；原版客户端每 tick 都会发包），Tick 线程只读取
// 快照，在有变更时把全部 6 个槽位广播给附近玩家（与原版 `LivingEntity`
// 逐 tick 检测装备变更后 `broadcastAndSend` 一致；一次发全 6 槽可保证
// “槽位变空”也能同步给所有观察者）。
//
// 槽位来源：主手 = 当前选中的快捷栏槽位，副手 = 40，靴子/护腿/胸甲/头盔 = 36–39。
// 生物装备由 mob_equipment.go 处理；本文件只负责玩家装备同步。

// playerEquipmentStacks 把玩家的 6 个装备槽写入 out（索引即 Set Equipment 槽位编号）。
func playerEquipmentStacks(player *session, out *[protocol.EquipmentSlotCount]item.Stack) {
	out[protocol.EquipmentMainHand] = player.inventory.Get(player.selectedHotbarSlot())
	out[protocol.EquipmentOffHand] = player.inventory.Get(item.SlotOffhand)
	out[protocol.EquipmentFeet] = player.inventory.Get(item.SlotFeet)
	out[protocol.EquipmentLegs] = player.inventory.Get(item.SlotLegs)
	out[protocol.EquipmentChest] = player.inventory.Get(item.SlotChest)
	out[protocol.EquipmentHead] = player.inventory.Get(item.SlotHead)
}

// encodeEquipmentPacket 把 6 个装备槽编码为 Set Equipment 包（含空槽，
// 空槽负载为单个 0x00，客户端会清空该槽位）。
func encodeEquipmentPacket(entityID int32, stacks *[protocol.EquipmentSlotCount]item.Stack) []byte {
	entries := make([]protocol.EquipmentSlotEntry, 0, protocol.EquipmentSlotCount)
	for slot := byte(0); slot < protocol.EquipmentSlotCount; slot++ {
		entries = append(entries, protocol.EquipmentSlotEntry{
			Slot: slot,
			Data: stacks[slot].AppendSlot(nil),
		})
	}
	return protocol.EncodeSetEquipment(entityID, entries)
}

// playerArmorEquipmentSlots 把玩家盔甲槽映射到固定修饰符 ID 前缀与显示名。
// 盔甲值/韧性只来自 registry.ArmorStats（原版 minecraft:attribute_modifiers
// 的 minecraft:armor / minecraft:armor_toughness）。
var playerArmorEquipmentSlots = [...]struct {
	slot        byte
	name        string
	displayName string
}{
	{protocol.EquipmentHead, "head", "Helmet"},
	{protocol.EquipmentChest, "chest", "Chestplate"},
	{protocol.EquipmentLegs, "legs", "Leggings"},
	{protocol.EquipmentFeet, "feet", "Boots"},
}

// equipmentAttributeModifiers 汇总当前装备派生的属性修饰符。
//
// 主手武器按 registry.ItemCombatStats（reports/items.json 的
// minecraft:attribute_modifiers）提供 attack_damage 修饰符：玩家属性基础值
// 为 1，钻石剑 +6 → 7、下界合金斧 +9 → 10，与原版一致。攻击速度不进入
// 属性系统（gmcs 没有 attack_speed 属性），由 player_combat.go 直接按物品
// 读取。每个槽位使用固定修饰符 ID，装备刷新时替换而不是累积。
func equipmentAttributeModifiers(stacks *[protocol.EquipmentSlotCount]item.Stack) []equipmentAttributeModifier {
	modifiers := make([]equipmentAttributeModifier, 0, len(playerArmorEquipmentSlots)*2+1)
	if mainHand := stacks[protocol.EquipmentMainHand]; !mainHand.IsEmpty() {
		if stat, ok := registry.ItemCombatStat(mainHand.ItemID); ok && stat.AttackDamage != 0 {
			modifiers = append(modifiers, equipmentAttributeModifier{
				Attribute: attrAttackDamage,
				Modifier: attributeModifier{
					ID:        equipmentAttributeModifierID("mainhand", attrAttackDamage),
					Name:      "Main hand attack damage",
					Amount:    float64(stat.AttackDamage),
					Operation: attributeAdd,
				},
			})
		}
	}
	for _, armorSlot := range playerArmorEquipmentSlots {
		stack := stacks[armorSlot.slot]
		if stack.IsEmpty() {
			continue
		}
		stats, ok := registry.ArmorStats(stack.ItemID)
		if !ok {
			continue
		}
		if stats.Armor != 0 {
			modifiers = append(modifiers, equipmentAttributeModifier{
				Attribute: attrArmor,
				Modifier: attributeModifier{
					ID:        equipmentAttributeModifierID(armorSlot.name, attrArmor),
					Name:      armorSlot.displayName + " armor",
					Amount:    float64(stats.Armor),
					Operation: attributeAdd,
				},
			})
		}
		if stats.Toughness != 0 {
			modifiers = append(modifiers, equipmentAttributeModifier{
				Attribute: attrArmorToughness,
				Modifier: attributeModifier{
					ID:        equipmentAttributeModifierID(armorSlot.name, attrArmorToughness),
					Name:      armorSlot.displayName + " armor toughness",
					Amount:    float64(stats.Toughness),
					Operation: attributeAdd,
				},
			})
		}
	}
	return modifiers
}

// refreshEquipmentSnapshot 重算装备快照并在有变化时标记待广播。
// 必须在会话读循环（会话 goroutine）内调用：物品栏由会话串行访问。
func (s *session) refreshEquipmentSnapshot() {
	var current [protocol.EquipmentSlotCount]item.Stack
	playerEquipmentStacks(s, &current)
	s.stateMu.Lock()
	changed := false
	for i := range current {
		if !current[i].Equal(s.equipSnapshot[i]) {
			changed = true
			break
		}
	}
	var attributePackets [][]byte
	if changed {
		s.equipSnapshot = current
		s.equipPending = true
		s.equipDirty.Store(true)
		// 装备变化同时重建护甲/韧性属性修饰符；固定 ID 保证替换而非累积。
		s.replaceEquipmentAttributeModifiersLocked(equipmentAttributeModifiers(&current))
		// 装备属性修饰符（护甲/韧性/主手攻击）必须随装备变化同步给客户端，
		// 否则客户端护甲条与属性缓存不会更新。
		for _, id := range []attributeID{attrArmor, attrArmorToughness, attrAttackDamage} {
			if packet := s.attributeUpdatePacketLocked(id); packet != nil {
				attributePackets = append(attributePackets, packet)
			}
		}
	}
	// 呼吸附魔影响氧气上限：与装备快照一起更新（Tick 线程只读）。
	s.airCapacity.Store(int32(airCapacityForHelmet(current[protocol.EquipmentHead])))
	s.stateMu.Unlock()
	for _, packet := range attributePackets {
		s.tryWrite(packet)
	}
}

// equipmentSnapshot 返回当前装备快照（只读，不清除待广播标记）。
func (s *session) equipmentSnapshot() [protocol.EquipmentSlotCount]item.Stack {
	s.stateMu.Lock()
	snapshot := s.equipSnapshot
	s.stateMu.Unlock()
	return snapshot
}

// takeEquipmentChange 返回快照并报告自上次调用以来是否有变化（Tick 线程调用）。
func (s *session) takeEquipmentChange() ([protocol.EquipmentSlotCount]item.Stack, bool) {
	if !s.equipDirty.Load() {
		return [protocol.EquipmentSlotCount]item.Stack{}, false
	}
	s.stateMu.Lock()
	snapshot := s.equipSnapshot
	pending := s.equipPending
	s.equipPending = false
	s.equipDirty.Store(false)
	s.stateMu.Unlock()
	return snapshot, pending
}

// tickPlayerEquipment 把装备变化同步给附近玩家（每 tick 检查一次快照）。
func (s *Server) tickPlayerEquipment(players []*session) {
	if !s.playerEntitiesEnabled {
		return
	}
	for _, player := range players {
		if !player.isJoined() {
			continue
		}
		snapshot, changed := player.takeEquipmentChange()
		if !changed {
			continue
		}
		x, _, z, _, _ := player.playerPosition()
		s.writeToNearbyPlayers(encodeEquipmentPacket(player.entityID, &snapshot),
			player.dimensionID(), x, z, nil)
	}
}

// playerEquipmentPacket 构造玩家当前装备的完整 Set Equipment 包
// （用于玩家实体出现在其他玩家视野中：进入世界、维度切换、新玩家加入时）。
func (s *Server) playerEquipmentPacket(player *session) []byte {
	snapshot := player.equipmentSnapshot()
	return encodeEquipmentPacket(player.entityID, &snapshot)
}
