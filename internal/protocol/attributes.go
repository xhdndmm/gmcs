//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// Update Attributes（clientbound）：把实体属性的基础值与修饰符同步给客户端。
//
// 1.21.11（协议 774）布局（ClientboundUpdateAttributesPacket，反编译类 ahu）：
//
//	Entity ID        VarInt
//	Attribute count  VarInt
//	每个属性：
//	  Attribute      VarInt（minecraft:attribute 注册表 ID）
//	  Base value     double
//	  Modifier count VarInt
//	  每个修饰符：
//	    ID           Identifier（VarInt 长度 + UTF-8，例如
//	                 minecraft:base_attack_damage；1.21 起
//	                 AttributeModifier.STREAM_CODEC 用 ResourceLocation，
//	                 不再用 1.20 及更早的 16 字节 UUID）
//	    Amount       double
//	    Operation    VarInt（0 = add_value、1 = add_multiplied_base、
//	                  2 = add_multiplied_total）
//
// 属性 ID 是内置 minecraft:attribute 注册表的注册顺序。1.21.11 的属性表在
// Attributes（反编译类 cis）的静态初始化中按源码声明顺序注册，cis 是唯一
// 向 mi.t（minecraft:attribute 注册表）注册条目的类，因此字段顺序即注册表
// 顺序：
//
//	0 armor                              1 armor_toughness
//	2 attack_damage                      3 attack_knockback
//	4 attack_speed                       5 block_break_speed
//	6 block_interaction_range            7 burning_time
//	8 camera_distance                    9 explosion_knockback_resistance
//	10 entity_interaction_range          11 fall_damage_multiplier
//	12 flying_speed                      13 follow_range
//	14 gravity                           15 jump_strength
//	16 knockback_resistance              17 luck
//	18 max_absorption                    19 max_health
//	20 mining_efficiency                 21 movement_efficiency
//	22 movement_speed                    23 oxygen_bonus
//	24 safe_fall_distance                25 scale
//	26 sneaking_speed                    27 spawn_reinforcements
//	28 step_height                       29 submerged_mining_speed
//	30 sweeping_damage_ratio              31 tempt_range
//	32 water_movement_efficiency         33 waypoint_transmit_range
//	34 waypoint_receive_range
//
// 这里只暴露 gmcs 属性系统用到的条目；其余 ID 未使用，避免无依据的常量。
const (
	AttributeRegistryArmor                 int32 = 0
	AttributeRegistryArmorToughness        int32 = 1
	AttributeRegistryAttackDamage          int32 = 2
	AttributeRegistryLuck                  int32 = 17
	AttributeRegistryMaxHealth             int32 = 19
	AttributeRegistryMovementSpeed         int32 = 22
	AttributeRegistryWaypointTransmitRange int32 = 33
	AttributeRegistryWaypointReceiveRange  int32 = 34
)

// 属性修饰符结算方式（AttributeModifier.Operation 的协议序号）。
const (
	AttributeOperationAddValue           int32 = 0
	AttributeOperationAddMultipliedBase  int32 = 1
	AttributeOperationAddMultipliedTotal int32 = 2
)

// AttributeModifierSnapshot 是 Update Attributes 中的一条属性修饰符。
type AttributeModifierSnapshot struct {
	// ID 是修饰符的 Identifier（namespace:path，如 minecraft:base_attack_damage），
	// 不是 1.20 及更早的 16 字节 UUID。调用方必须填入合法 Identifier，
	// 否则客户端解析资源位置时断线。
	ID        string
	Amount    float64
	Operation int32
}

// AttributeSnapshot 是 Update Attributes 中的一个属性条目。
type AttributeSnapshot struct {
	// AttributeID 是 minecraft:attribute 注册表 ID（AttributeRegistry* 常量）。
	AttributeID int32
	Base        float64
	Modifiers   []AttributeModifierSnapshot
}

// EncodeUpdateAttributes 编码 Update Attributes 包。
func EncodeUpdateAttributes(entityID int32, attributes []AttributeSnapshot) []byte {
	size := varIntLen(int32(PlayPacketIDUpdateAttributes)) + varIntLen(entityID) + varIntLen(int32(len(attributes)))
	for i := range attributes {
		attribute := &attributes[i]
		size += varIntLen(attribute.AttributeID) + 8 + varIntLen(int32(len(attribute.Modifiers)))
		for j := range attribute.Modifiers {
			modifier := &attribute.Modifiers[j]
			size += varIntLen(int32(len(modifier.ID))) + len(modifier.ID) + 8 + varIntLen(modifier.Operation)
		}
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDUpdateAttributes))
	packet = AppendVarInt(packet, entityID)
	packet = AppendVarInt(packet, int32(len(attributes)))
	for i := range attributes {
		attribute := &attributes[i]
		packet = AppendVarInt(packet, attribute.AttributeID)
		packet = AppendFloat64(packet, sanitizeFiniteFloat64(attribute.Base))
		packet = AppendVarInt(packet, int32(len(attribute.Modifiers)))
		for j := range attribute.Modifiers {
			modifier := &attribute.Modifiers[j]
			packet = AppendString(packet, modifier.ID)
			packet = AppendFloat64(packet, sanitizeFiniteFloat64(modifier.Amount))
			packet = AppendVarInt(packet, modifier.Operation)
		}
	}
	return packet
}
