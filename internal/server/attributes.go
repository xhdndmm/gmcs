//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"gmcs/internal/protocol"
)

// attributeID 标识玩家属性。属性 ID 是稳定的内部编号，后续的 /attribute
// 命令与 Update Attributes 包需要在协议层把这些编号映射到注册表名称。
type attributeID uint8

const (
	attrMaxHealth attributeID = iota
	attrMovementSpeed
	attrAttackDamage
	attrArmor
	attrArmorToughness
	attrLuck
	attrWaypointTransmitRange
	attrWaypointReceiveRange
)

// attributeOperation 是原版 AttributeModifier.Operation 的三种修饰方式。
// 最终值按原版顺序结算：先累加 ADD，再乘 (1 + MULTIPLY_BASE 之和)，
// 最后乘 (1 + MULTIPLY_TOTAL 之和)。
type attributeOperation uint8

const (
	attributeAdd attributeOperation = iota
	attributeMultiplyBase
	attributeMultiplyTotal
)

// attributeModifier 是属性上的一个具名修饰符。
type attributeModifier struct {
	ID        string
	Name      string
	Amount    float64
	Operation attributeOperation
}

// validate 校验修饰符能否被结算：ID 非空且结算方式已知。
func finiteFloat64(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

const (
	maxAttributeModifiersPerAttr = 64
	maxAttributeModifierIDLen    = 256
	maxAttributeModifierNameLen  = 256
)

func (m attributeModifier) validate() error {
	if m.ID == "" {
		return fmt.Errorf("属性修饰符 ID 不能为空")
	}
	if len(m.ID) > maxAttributeModifierIDLen {
		return fmt.Errorf("属性修饰符 ID 过长（最大 %d）", maxAttributeModifierIDLen)
	}
	if len(m.Name) > maxAttributeModifierNameLen {
		return fmt.Errorf("属性修饰符名称过长（最大 %d）", maxAttributeModifierNameLen)
	}
	if !finiteFloat64(m.Amount) {
		return fmt.Errorf("属性修饰符 %q 的数值无效：%v", m.ID, m.Amount)
	}
	switch m.Operation {
	case attributeAdd, attributeMultiplyBase, attributeMultiplyTotal:
		return nil
	default:
		return fmt.Errorf("属性修饰符 %q 的结算方式无效：%d", m.ID, m.Operation)
	}
}

// equipmentAttributeModifierPrefix 是装备派生修饰符的保留 ID 前缀。
// 装备修饰符是运行时状态：装备刷新时整体替换，不写入 players.json。
const equipmentAttributeModifierPrefix = "gmcs:equipment/"

// equipmentAttributeModifier 是某个装备槽派生的一条属性修饰符。
type equipmentAttributeModifier struct {
	Attribute attributeID
	Modifier  attributeModifier
}

// equipmentAttributeModifierID 返回装备修饰符的稳定 ID（按槽位与属性区分），
// 使重复的装备刷新替换同一条修饰符而不是不断累积。
func equipmentAttributeModifierID(slot string, id attributeID) string {
	return equipmentAttributeModifierPrefix + slot + "/" + attributeName(id)
}

// isEquipmentAttributeModifier 报告修饰符 ID 是否由装备派生的。
func isEquipmentAttributeModifier(modifierID string) bool {
	return strings.HasPrefix(modifierID, equipmentAttributeModifierPrefix)
}

// replaceEquipmentAttributeModifiersLocked 用 modifiers 替换全部装备派生的
// 修饰符，其他来源的修饰符保持不变。装备刷新是幂等的：同 ID 的旧修饰符
// 会先被清除，因此重复调用不会产生重复条目。调用方必须持有 stateMu。
func (s *session) replaceEquipmentAttributeModifiersLocked(modifiers []equipmentAttributeModifier) {
	if len(s.attributes) == 0 && len(modifiers) == 0 {
		return
	}
	for id, instance := range s.attributes {
		if instance == nil || len(instance.Modifiers) == 0 {
			continue
		}
		kept := instance.Modifiers[:0]
		for _, modifier := range instance.Modifiers {
			if !isEquipmentAttributeModifier(modifier.ID) {
				kept = append(kept, modifier)
			}
		}
		instance.Modifiers = kept
		// 空的装备属性恢复惰性状态，避免 players.json 出现无修饰符的
		// armor/armor_toughness 条目（基础值仍为默认值时语义不变）。
		if len(kept) == 0 && instance.Base == attributeDefaultBase(id) {
			delete(s.attributes, id)
		}
	}
	for _, entry := range modifiers {
		instance := s.attributeInstanceLocked(entry.Attribute)
		instance.Modifiers = append(instance.Modifiers, entry.Modifier)
	}
}

// attributeInstance 是一个属性的基础值与修饰符列表。
type attributeInstance struct {
	Base      float64
	Modifiers []attributeModifier
}

// attributeSet 是玩家的属性表。惰性创建：只访问 attributeInstanceLocked
// 涉及的属性才会分配，零值 session 也能直接使用默认值。
type attributeSet map[attributeID]*attributeInstance

// storedAttribute 是玩家属性的持久化格式（players.json 的可选字段）：
//
//	{"id": "max_health", "base": 20, "modifiers": [
//	  {"id": "boost", "name": "示例", "amount": 2, "operation": "add"}]}
//
// id 使用不带命名空间的稳定名称；operation 为 "add"、"multiply_base"
// 或 "multiply_total"。读取规则（保守）：未知属性名、未知 operation、
// 空修饰符 ID 与非有限数值（NaN/Inf）都会被忽略，其余条目照常恢复；
// 整个字段缺失表示全部使用默认值。JSON 类型不匹配仍按文件损坏返回
// 解析错误（与其他字段一致）。
type storedAttribute struct {
	ID        string                    `json:"id"`
	Base      float64                   `json:"base"`
	Modifiers []storedAttributeModifier `json:"modifiers,omitempty"`
}

// storedAttributeModifier 是持久化的一个属性修饰符。
type storedAttributeModifier struct {
	ID        string  `json:"id"`
	Name      string  `json:"name,omitempty"`
	Amount    float64 `json:"amount"`
	Operation string  `json:"operation"`
}

var r1606AttrNames = [attrWaypointReceiveRange + 1]string{
	attrMaxHealth:             "max_health",
	attrMovementSpeed:         "movement_speed",
	attrAttackDamage:          "attack_damage",
	attrArmor:                 "armor",
	attrArmorToughness:        "armor_toughness",
	attrLuck:                  "luck",
	attrWaypointTransmitRange: "waypoint_transmit_range",
	attrWaypointReceiveRange:  "waypoint_receive_range",
}

// attributeName 返回属性在 players.json 中的稳定名称。
func attributeName(id attributeID) string {
	if int(id) < len(r1606AttrNames) {
		return r1606AttrNames[id]
	}
	return ""
}

// attributeIDFromName 把持久化名称解析为属性 ID；未知名返回 false。
func attributeIDFromName(name string) (attributeID, bool) {
	switch name {
	case "max_health":
		return attrMaxHealth, true
	case "movement_speed":
		return attrMovementSpeed, true
	case "attack_damage":
		return attrAttackDamage, true
	case "armor":
		return attrArmor, true
	case "armor_toughness":
		return attrArmorToughness, true
	case "luck":
		return attrLuck, true
	case "waypoint_transmit_range":
		return attrWaypointTransmitRange, true
	case "waypoint_receive_range":
		return attrWaypointReceiveRange, true
	default:
		return 0, false
	}
}

// attributeOperationName 返回修饰符结算方式的持久化名称。
func attributeOperationName(operation attributeOperation) string {
	switch operation {
	case attributeAdd:
		return "add"
	case attributeMultiplyBase:
		return "multiply_base"
	case attributeMultiplyTotal:
		return "multiply_total"
	default:
		return ""
	}
}

// attributeOperationFromName 解析持久化结算方式；未知值返回 false。
func attributeOperationFromName(name string) (attributeOperation, bool) {
	switch name {
	case "add":
		return attributeAdd, true
	case "multiply_base":
		return attributeMultiplyBase, true
	case "multiply_total":
		return attributeMultiplyTotal, true
	default:
		return 0, false
	}
}

// movementSpeedAttributeBaseline 是 movement_speed 属性的原版基础值，
// 同时是移动速度乘数的换算基准：属性最终值 / 基准值 = 属性乘数
// （默认 0.1 / 0.1 = 1 倍，保持原有行为）。
const movementSpeedAttributeBaseline = 0.1

var r1606AttrDefaultBases = [attrWaypointReceiveRange + 1]float64{
	attrMaxHealth:             float64(maxPlayerHealth),
	attrMovementSpeed:         movementSpeedAttributeBaseline,
	attrAttackDamage:          1,
	attrArmor:                 0,
	attrArmorToughness:        0,
	attrLuck:                  0,
	attrWaypointTransmitRange: 60000000,
	attrWaypointReceiveRange:  60000000,
}

func r1606ClampAttributeValue(id attributeID, value float64) float64 {
	if id == attrMaxHealth && value < 1 {
		return 1
	}
	if value < 0 {
		return 0
	}
	return value
}

// attributeDefaultBase 返回属性的原版基础值。未知属性按 0 处理。
func attributeDefaultBase(id attributeID) float64 {
	if int(id) < len(r1606AttrDefaultBases) {
		return r1606AttrDefaultBases[id]
	}
	return 0
}

// attributeInstanceLocked 返回属性实例，按需用默认基础值创建。
// 调用方必须持有 stateMu。
func (s *session) attributeInstanceLocked(id attributeID) *attributeInstance {
	if s.attributes == nil {
		s.attributes = make(attributeSet, 5)
	}
	instance := s.attributes[id]
	if instance == nil {
		instance = &attributeInstance{Base: attributeDefaultBase(id)}
		s.attributes[id] = instance
	}
	return instance
}

// attributeValueLocked 返回属性的最终值（按原版顺序结算全部修饰符）。
// 调用方必须持有 stateMu。
//
// 最终值统一夹到 >= 0：原版所有玩家属性的 RangedAttribute 最小值都不低
// 于 0，负的基础值或修饰符不应产生负属性。max_health 另外夹到至少 1
// （原版 max_health 的下限），避免出现最大生命为 0、玩家立即死亡的
// 状态。movement_speed 只夹到 0，不额外给正的下限：原版允许 0 速度，
// 那是合法的“无法移动”，这里不做静默修正。
func (s *session) attributeValueLocked(id attributeID) float64 {
	// 读取默认值时不创建属性实例：旧 players.json / 零值 session 只读属性
	// 不应产生额外分配（写入路径仍通过 attributeInstanceLocked 惰性创建）。
	defaultBase := attributeDefaultBase(id)
	if len(s.attributes) == 0 {
		return r1606ClampAttributeValue(id, defaultBase)
	}
	instance := s.attributes[id]
	if instance == nil {
		return r1606ClampAttributeValue(id, defaultBase)
	}
	base := defaultBase
	if finiteFloat64(instance.Base) {
		base = instance.Base
	}
	modifiers := instance.Modifiers
	if len(modifiers) == 0 {
		return r1606ClampAttributeValue(id, base)
	}
	add := 0.0
	multiplyBase := 0.0
	multiplyTotal := 0.0
	for i := range modifiers {
		modifier := modifiers[i]
		if !finiteFloat64(modifier.Amount) {
			continue
		}
		switch modifier.Operation {
		case attributeAdd:
			add += modifier.Amount
		case attributeMultiplyBase:
			multiplyBase += modifier.Amount
		case attributeMultiplyTotal:
			multiplyTotal += modifier.Amount
		}
	}
	value := (base + add) * (1 + multiplyBase) * (1 + multiplyTotal)
	if !finiteFloat64(value) {
		value = defaultBase
	}
	return r1606ClampAttributeValue(id, value)
}

// attributeValue 返回属性的最终值（会加 stateMu）。
func (s *session) attributeValue(id attributeID) float64 {
	s.stateMu.Lock()
	value := s.attributeValueLocked(id)
	s.stateMu.Unlock()
	return value
}

// attributeBase 返回属性的基础值（会加 stateMu）。没有属性实例时返回
// 该属性的原版默认基础值。
func (s *session) attributeBase(id attributeID) float64 {
	s.stateMu.Lock()
	base := attributeDefaultBase(id)
	if instance := s.attributes[id]; instance != nil {
		base = instance.Base
	}
	s.stateMu.Unlock()
	return base
}

// attributeModifierValue 返回指定 ID 修饰符的数值（会加 stateMu）。
// 属性实例或修饰符不存在时返回 false。
func (s *session) attributeModifierValue(id attributeID, modifierID string) (float64, bool) {
	s.stateMu.Lock()
	value, found := 0.0, false
	if instance := s.attributes[id]; instance != nil {
		for _, modifier := range instance.Modifiers {
			if modifier.ID == modifierID {
				value, found = modifier.Amount, true
				break
			}
		}
	}
	s.stateMu.Unlock()
	return value, found
}

// storedAttributesLocked 返回属性表的持久化副本（按属性 ID 排序，保证
// players.json 输出稳定）。调用方必须持有 stateMu。未知属性不会写入。
func (s *session) storedAttributesLocked() []storedAttribute {
	if len(s.attributes) == 0 {
		return nil
	}
	out := make([]storedAttribute, 0, len(s.attributes))
	for id := attrMaxHealth; id <= attrWaypointReceiveRange; id++ {
		instance := s.attributes[id]
		if instance == nil {
			continue
		}
		name := attributeName(id)
		if name == "" {
			continue
		}
		stored := storedAttribute{ID: name, Base: instance.Base}
		for _, modifier := range instance.Modifiers {
			// 装备修饰符由装备快照重建，不进入玩家存档。
			if isEquipmentAttributeModifier(modifier.ID) {
				continue
			}
			operation := attributeOperationName(modifier.Operation)
			if operation == "" {
				continue
			}
			stored.Modifiers = append(stored.Modifiers, storedAttributeModifier{
				ID: modifier.ID, Name: modifier.Name, Amount: modifier.Amount, Operation: operation,
			})
		}
		// 只有装备修饰符的属性在存档里等价于属性不存在，跳过以免写
		// 出没有实际内容的条目。
		if len(stored.Modifiers) == 0 && instance.Base == attributeDefaultBase(id) {
			continue
		}
		out = append(out, stored)
	}
	return out
}

// restoreAttributesLocked 用持久化数据替换属性表。未知属性名、未知
// 结算方式、空修饰符 ID 与非有限数值被忽略；字段为空表示全部使用
// 默认值。同 ID 修饰符按最后一条生效（与 addAttributeModifier 的替换
// 语义一致）。调用方必须持有 stateMu。
func (s *session) restoreAttributesLocked(entries []storedAttribute) {
	if len(entries) == 0 {
		s.attributes = nil
		return
	}
	restored := make(attributeSet, len(entries))
	for _, entry := range entries {
		id, ok := attributeIDFromName(entry.ID)
		if !ok || !finiteFloat64(entry.Base) {
			continue
		}
		instance := &attributeInstance{Base: entry.Base}
		for _, stored := range entry.Modifiers {
			if stored.ID == "" || len(stored.ID) > maxAttributeModifierIDLen || len(stored.Name) > maxAttributeModifierNameLen ||
				isEquipmentAttributeModifier(stored.ID) || !finiteFloat64(stored.Amount) {
				continue
			}
			operation, ok := attributeOperationFromName(stored.Operation)
			if !ok {
				continue
			}
			modifier := attributeModifier{ID: stored.ID, Name: stored.Name, Amount: stored.Amount, Operation: operation}
			replaced := false
			for i := range instance.Modifiers {
				if instance.Modifiers[i].ID == modifier.ID {
					instance.Modifiers[i] = modifier
					replaced = true
					break
				}
			}
			if !replaced {
				if len(instance.Modifiers) >= maxAttributeModifiersPerAttr {
					continue
				}
				instance.Modifiers = append(instance.Modifiers, modifier)
			}
		}
		restored[id] = instance
	}
	if len(restored) == 0 {
		s.attributes = nil
		return
	}
	s.attributes = restored
}

// sanitizeStoredAttributes 丢弃无法安全写入 players.json 的属性条目：
// 未知属性、非有限基础值、空修饰符 ID、非有限修饰符数值与未知结算
// 方式。返回是否发生了修改（供调用方记录日志）。
func sanitizeStoredAttributes(entries []storedAttribute) ([]storedAttribute, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	changed := false
	out := make([]storedAttribute, 0, len(entries))
	for _, entry := range entries {
		id, ok := attributeIDFromName(entry.ID)
		if !ok || !finiteFloat64(entry.Base) {
			changed = true
			continue
		}
		stored := storedAttribute{ID: attributeName(id), Base: entry.Base}
		for _, modifier := range entry.Modifiers {
			if modifier.ID == "" || len(modifier.ID) > maxAttributeModifierIDLen || len(modifier.Name) > maxAttributeModifierNameLen ||
				isEquipmentAttributeModifier(modifier.ID) || !finiteFloat64(modifier.Amount) {
				changed = true
				continue
			}
			if len(stored.Modifiers) >= maxAttributeModifiersPerAttr {
				changed = true
				continue
			}
			operation, ok := attributeOperationFromName(modifier.Operation)
			if !ok {
				changed = true
				continue
			}
			stored.Modifiers = append(stored.Modifiers, storedAttributeModifier{
				ID: modifier.ID, Name: modifier.Name, Amount: modifier.Amount,
				Operation: attributeOperationName(operation),
			})
		}
		out = append(out, stored)
	}
	if len(out) == 0 {
		return nil, changed
	}
	return out, changed
}

// attributeProtocolID 返回属性在 1.21.11 minecraft:attribute 注册表中的 ID。
// 该注册表是客户端内置的静态注册表，取值依据见 internal/protocol/attributes.go
// 中记录的注册顺序。未知属性返回 false。
var r1606AttrProtocolIDs = [attrWaypointReceiveRange + 1]int32{
	attrMaxHealth:             protocol.AttributeRegistryMaxHealth,
	attrMovementSpeed:         protocol.AttributeRegistryMovementSpeed,
	attrAttackDamage:          protocol.AttributeRegistryAttackDamage,
	attrArmor:                 protocol.AttributeRegistryArmor,
	attrArmorToughness:        protocol.AttributeRegistryArmorToughness,
	attrLuck:                  protocol.AttributeRegistryLuck,
	attrWaypointTransmitRange: protocol.AttributeRegistryWaypointTransmitRange,
	attrWaypointReceiveRange:  protocol.AttributeRegistryWaypointReceiveRange,
}

func attributeProtocolID(id attributeID) (int32, bool) {
	if int(id) < len(r1606AttrProtocolIDs) {
		return r1606AttrProtocolIDs[id], true
	}
	return 0, false
}

// attributeUpdatePacketLocked 构造只包含 id 一个条目的 Update Attributes 包。
// 包内携带基础值与全部可编码修饰符（客户端按原版顺序自行结算最终值）。
// 修饰符 ID 按 attributeModifierProtocolID 映射成 Identifier；装备派生修饰符
// 也必须下发，否则客户端护甲属性/护甲条一直为 0。调用方必须持有 stateMu。
func (s *session) attributeUpdatePacketLocked(id attributeID) []byte {
	registryID, ok := attributeProtocolID(id)
	if !ok {
		return nil
	}
	base := attributeDefaultBase(id)
	var modifiers []protocol.AttributeModifierSnapshot
	if instance := s.attributes[id]; instance != nil {
		if finiteFloat64(instance.Base) {
			base = instance.Base
		}
		if len(instance.Modifiers) > 0 {
			modifiers = make([]protocol.AttributeModifierSnapshot, 0, len(instance.Modifiers))
			for _, modifier := range instance.Modifiers {
				identifier, ok := attributeModifierProtocolID(modifier.ID)
				if !ok {
					continue
				}
				modifiers = append(modifiers, protocol.AttributeModifierSnapshot{
					ID:        identifier,
					Amount:    modifier.Amount,
					Operation: int32(modifier.Operation),
				})
			}
		}
	}
	return protocol.EncodeUpdateAttributes(s.entityID, []protocol.AttributeSnapshot{{
		AttributeID: registryID,
		Base:        base,
		Modifiers:   modifiers,
	}})
}

// attributeModifierProtocolID 把内部修饰符 ID 映射成 Update Attributes 下发的
// Identifier。1.21 起 AttributeModifier.STREAM_CODEC 是 ResourceLocation
// （VarInt 长度 + UTF-8，如 minecraft:base_attack_damage），不再是 16 字节 UUID；
// 而内部 ID 是运行时身份（/attribute 命令规范化后的 UUID 字符串、
// gmcs:equipment/... 装备修饰符、players.json 里的旧名称），因此需要一次稳定
// 映射：
//   - 已带命名空间的合法 Identifier 原样使用；
//   - UUID 字符串（带/不带连字符、大小写不限）→ "gmcs:" + 32 位小写 hex；
//   - 无命名空间的裸名称 → "gmcs:" + 名称；
//   - 其余（大写、空格等非法字符）返回 false，调用方跳过该修饰符。
//
// 映射只影响下发内容，不改变内部 ID：运行时仍按原 ID 区分修饰符，因此同一条
// 修饰符每次同步得到同一个 Identifier。
func attributeModifierProtocolID(modifierID string) (string, bool) {
	if modifierID == "" {
		return "", false
	}
	if strings.IndexByte(modifierID, ':') >= 0 {
		if protocol.ValidIdentifier(modifierID) {
			return modifierID, true
		}
		return "", false
	}
	if uuid, err := parseUndashedUUID(modifierID); err == nil {
		var buf [5 + 32]byte
		copy(buf[:5], "gmcs:")
		hex.Encode(buf[5:], uuid[:])
		return string(buf[:]), true
	}
	identifier := "gmcs:" + modifierID
	if protocol.ValidIdentifier(identifier) {
		return identifier, true
	}
	return "", false
}

// attributeSyncPacketsLocked 返回属性变更后需要发给该玩家的包：Update
// Attributes，以及 max_health 下降导致当前生命被夹低时的 Set Health。
// 调用方必须持有 stateMu。
func (s *session) attributeSyncPacketsLocked(id attributeID, healthChanged bool) [][]byte {
	packets := make([][]byte, 0, 2)
	if update := s.attributeUpdatePacketLocked(id); update != nil {
		packets = append(packets, update)
	}
	if healthChanged {
		packets = append(packets, protocol.EncodeUpdateHealth(s.health, s.food, s.saturation))
	}
	return packets
}

// sendAttributePackets 尽力发送属性同步包；没有连接的轻量测试会话
// （以及没有真实客户端的内部会话）直接跳过。调用方不得持有 stateMu。
func (s *session) sendAttributePackets(packets ...[]byte) {
	if s.conn == nil {
		return
	}
	for _, packet := range packets {
		if packet != nil {
			s.tryWrite(packet)
		}
	}
}

// setAttributeBase 设置属性的基础值，并在最大生命下降时把当前生命夹到
// 新上限（提高上限不会自动治疗，与原版一致），随后把新属性同步给该玩家。
func (s *session) setAttributeBase(id attributeID, base float64) {
	if !finiteFloat64(base) {
		return
	}
	s.stateMu.Lock()
	s.attributeInstanceLocked(id).Base = base
	healthChanged := id == attrMaxHealth && s.clampHealthLocked()
	packets := s.attributeSyncPacketsLocked(id, healthChanged)
	s.stateMu.Unlock()
	s.sendAttributePackets(packets...)
}

// addAttributeModifier 添加属性修饰符；同 ID 的修饰符会被替换而不是叠加。
func (s *session) addAttributeModifier(id attributeID, modifier attributeModifier) error {
	if err := modifier.validate(); err != nil {
		return err
	}
	s.stateMu.Lock()
	instance := s.attributeInstanceLocked(id)
	replaced := false
	for i := range instance.Modifiers {
		if instance.Modifiers[i].ID == modifier.ID {
			instance.Modifiers[i] = modifier
			replaced = true
			break
		}
	}
	if !replaced {
		if len(instance.Modifiers) >= maxAttributeModifiersPerAttr {
			s.stateMu.Unlock()
			return fmt.Errorf("属性修饰符数量超过上限（%d）", maxAttributeModifiersPerAttr)
		}
		instance.Modifiers = append(instance.Modifiers, modifier)
	}
	healthChanged := id == attrMaxHealth && s.clampHealthLocked()
	packets := s.attributeSyncPacketsLocked(id, healthChanged)
	s.stateMu.Unlock()
	s.sendAttributePackets(packets...)
	return nil
}

// removeAttributeModifier 移除指定 ID 的属性修饰符，报告是否找到并移除。
func (s *session) removeAttributeModifier(id attributeID, modifierID string) bool {
	s.stateMu.Lock()
	instance := s.attributes[id]
	removed := false
	if instance != nil {
		for i := range instance.Modifiers {
			if instance.Modifiers[i].ID == modifierID {
				instance.Modifiers = append(instance.Modifiers[:i], instance.Modifiers[i+1:]...)
				removed = true
				break
			}
		}
	}
	if !removed {
		s.stateMu.Unlock()
		return false
	}
	healthChanged := id == attrMaxHealth && s.clampHealthLocked()
	packets := s.attributeSyncPacketsLocked(id, healthChanged)
	s.stateMu.Unlock()
	s.sendAttributePackets(packets...)
	return true
}
