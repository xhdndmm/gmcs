//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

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
	if player == nil || out == nil {
		return
	}
	sanitize := func(stack item.Stack) item.Stack {
		if stack.Count <= 0 {
			return item.Empty()
		}
		return stack
	}
	slot := player.selectedHotbarSlot()
	if slot >= item.SlotHotbarStart && slot <= item.SlotHotbarEnd {
		out[protocol.EquipmentMainHand] = sanitize(player.inventory.Get(slot))
	} else {
		out[protocol.EquipmentMainHand] = item.Empty()
	}
	out[protocol.EquipmentOffHand] = sanitize(player.inventory.Get(item.SlotOffhand))
	out[protocol.EquipmentFeet] = sanitize(player.inventory.Get(item.SlotFeet))
	out[protocol.EquipmentLegs] = sanitize(player.inventory.Get(item.SlotLegs))
	out[protocol.EquipmentChest] = sanitize(player.inventory.Get(item.SlotChest))
	out[protocol.EquipmentHead] = sanitize(player.inventory.Get(item.SlotHead))
}

// encodeEquipmentPacket 把 6 个装备槽编码为 Set Equipment 包（含空槽，
// 空槽负载为单个 0x00，客户端会清空该槽位）。
func encodeEquipmentPacket(entityID int32, stacks *[protocol.EquipmentSlotCount]item.Stack) []byte {
	if stacks == nil {
		return nil
	}
	var entries [protocol.EquipmentSlotCount]protocol.EquipmentSlotEntry
	var rawBuf [protocol.EquipmentSlotCount * 16]byte
	var starts, ends [protocol.EquipmentSlotCount]int
	buf := rawBuf[:0]
	for slot := byte(0); slot < protocol.EquipmentSlotCount; slot++ {
		starts[slot] = len(buf)
		buf = stacks[slot].AppendSlot(buf)
		ends[slot] = len(buf)
	}
	for slot := byte(0); slot < protocol.EquipmentSlotCount; slot++ {
		entries[slot] = protocol.EquipmentSlotEntry{
			Slot: slot,
			Data: buf[starts[slot]:ends[slot]],
		}
	}
	return protocol.EncodeSetEquipment(entityID, entries[:])
}

type armorSlotModifierMeta struct {
	slot           byte
	armorModID     string
	armorName      string
	toughnessModID string
	toughnessName  string
}

var playerArmorModifierMeta = sync.OnceValue(func() [4]armorSlotModifierMeta {
	return [4]armorSlotModifierMeta{
		{
			slot:           protocol.EquipmentHead,
			armorModID:     equipmentAttributeModifierID("head", attrArmor),
			armorName:      "Helmet armor",
			toughnessModID: equipmentAttributeModifierID("head", attrArmorToughness),
			toughnessName:  "Helmet armor toughness",
		},
		{
			slot:           protocol.EquipmentChest,
			armorModID:     equipmentAttributeModifierID("chest", attrArmor),
			armorName:      "Chestplate armor",
			toughnessModID: equipmentAttributeModifierID("chest", attrArmorToughness),
			toughnessName:  "Chestplate armor toughness",
		},
		{
			slot:           protocol.EquipmentLegs,
			armorModID:     equipmentAttributeModifierID("legs", attrArmor),
			armorName:      "Leggings armor",
			toughnessModID: equipmentAttributeModifierID("legs", attrArmorToughness),
			toughnessName:  "Leggings armor toughness",
		},
		{
			slot:           protocol.EquipmentFeet,
			armorModID:     equipmentAttributeModifierID("feet", attrArmor),
			armorName:      "Boots armor",
			toughnessModID: equipmentAttributeModifierID("feet", attrArmorToughness),
			toughnessName:  "Boots armor toughness",
		},
	}
})

var mainHandAttackDamageModID = sync.OnceValue(func() string {
	return equipmentAttributeModifierID("mainhand", attrAttackDamage)
})

var equipmentSyncedAttributes = [...]attributeID{attrArmor, attrArmorToughness, attrAttackDamage}

// equipmentAttributeModifiers 汇总当前装备派生的属性修饰符。
//
// 主手武器按 registry.ItemCombatStats（reports/items.json 的
// minecraft:attribute_modifiers）提供 attack_damage 修饰符：玩家属性基础值
// 为 1，钻石剑 +6 → 7、下界合金斧 +9 → 10，与原版一致。攻击速度不进入
// 属性系统（gmcs 没有 attack_speed 属性），由 player_combat.go 直接按物品
// 读取。每个槽位使用固定修饰符 ID，装备刷新时替换而不是累积。
func r1406AppendEquipmentAttributeModifiers(modifiers []equipmentAttributeModifier, stacks *[protocol.EquipmentSlotCount]item.Stack) []equipmentAttributeModifier {
	if stacks == nil {
		return modifiers
	}
	armorMeta := playerArmorModifierMeta()
	if mainHand := stacks[protocol.EquipmentMainHand]; !mainHand.IsEmpty() {
		if stat, ok := registry.ItemCombatStat(mainHand.ItemID); ok && stat.AttackDamage != 0 {
			modifiers = append(modifiers, equipmentAttributeModifier{
				Attribute: attrAttackDamage,
				Modifier: attributeModifier{
					ID:        mainHandAttackDamageModID(),
					Name:      "Main hand attack damage",
					Amount:    float64(stat.AttackDamage),
					Operation: attributeAdd,
				},
			})
		}
	}
	for i := range armorMeta {
		meta := &armorMeta[i]
		stack := stacks[meta.slot]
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
					ID:        meta.armorModID,
					Name:      meta.armorName,
					Amount:    float64(stats.Armor),
					Operation: attributeAdd,
				},
			})
		}
		if stats.Toughness != 0 {
			modifiers = append(modifiers, equipmentAttributeModifier{
				Attribute: attrArmorToughness,
				Modifier: attributeModifier{
					ID:        meta.toughnessModID,
					Name:      meta.toughnessName,
					Amount:    float64(stats.Toughness),
					Operation: attributeAdd,
				},
			})
		}
	}
	return modifiers
}

func equipmentAttributeModifiers(stacks *[protocol.EquipmentSlotCount]item.Stack) []equipmentAttributeModifier {
	if stacks == nil {
		return nil
	}
	modifiers := make([]equipmentAttributeModifier, 0, len(playerArmorModifierMeta())*2+1)
	return r1406AppendEquipmentAttributeModifiers(modifiers, stacks)
}

// refreshEquipmentSnapshot 重算装备快照并在有变化时标记待广播。
// 必须在会话读循环（会话 goroutine）内调用：物品栏由会话串行访问。
func (s *session) refreshEquipmentSnapshot() {
	if s == nil {
		return
	}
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
	var packetBuf [len(equipmentSyncedAttributes)][]byte
	attributePackets := packetBuf[:0]
	if changed {
		s.equipSnapshot = current
		s.equipPending = true
		s.equipDirty.Store(true)
		// 装备变化同时重建护甲/韧性属性修饰符；固定 ID 保证替换而非累积。
		var modBuf [9]equipmentAttributeModifier
		s.replaceEquipmentAttributeModifiersLocked(r1406AppendEquipmentAttributeModifiers(modBuf[:0], &current))
		// 装备属性修饰符（护甲/韧性/主手攻击）必须随装备变化同步给客户端，
		// 否则客户端护甲条与属性缓存不会更新。
		for _, id := range equipmentSyncedAttributes {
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
	if s == nil || player == nil {
		return nil
	}
	snapshot := player.equipmentSnapshot()
	return encodeEquipmentPacket(player.entityID, &snapshot)
}
