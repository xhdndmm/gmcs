//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// /attribute 命令：查看/修改玩家的基础属性与修饰符。
//
//	/attribute <目标> <属性> get
//	/attribute <目标> <属性> base get
//	/attribute <目标> <属性> base set <值>
//	/attribute <目标> <属性> modifier add <uuid> <名称> <值> <add_value|add_multiplied_base|add_multiplied_total>
//	（保留 add、multiply_base、multiply_total 旧写法）
//	/attribute <目标> <属性> modifier remove <uuid>
//	/attribute <目标> <属性> modifier value get <uuid>
//
// 已知限制：装备派生的修饰符使用 gmcs:equipment/... 的稳定 ID，按既有行为
// 不下发到客户端（只参与服务端结算）；指令添加的 UUID 修饰符会完整同步，
// 下发时映射成 gmcs:<32 位 hex> 的 Identifier（1.21+ 的
// AttributeModifier.STREAM_CODEC 是 ResourceLocation，不再是 16 字节 UUID）。

const (
	attributeCommandUsage    = "用法：/attribute <目标> <属性> get | base get|set <值> | modifier add <uuid> <名称> <值> <add_value|add_multiplied_base|add_multiplied_total> | modifier remove <uuid> | modifier value get <uuid>"
	maxAttributeCommandValue = 1e6
)

var r1810ErrModifierNameTooLong = "属性修饰符名称长度不能超过 " + strconv.Itoa(maxAttributeModifierNameLen) + " 字节"

// attributeCommandNames 返回 /attribute 支持的属性名（不带命名空间）。
// 属性 ID 在 attributes.go 中连续编号，补全候选按 ID 顺序给出。
func attributeCommandNames() []string {
	names := make([]string, 0, 6)
	for id := attrMaxHealth; id <= attrLuck; id++ {
		names = append(names, attributeName(id))
	}
	return names
}

// handleAttributeCommand 实现 /attribute：目标可以是玩家名或玩家选择器，
// 属性名可带或不带 "minecraft:" 命名空间。
func (s *Server) handleAttributeCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [10]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	if len(fields) < 3 {
		player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[0])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	id, ok := parseAttributeCommandName(fields[1])
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知属性：" + fields[1] +
			"（可用 max_health、movement_speed、attack_damage、armor、armor_toughness、luck）"))
		return
	}
	switch r1810ToLowerASCII(fields[2]) {
	case "get":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		displayName := attributeCommandDisplayName(id)
		var buf [192]byte
		for _, target := range targets {
			if target == nil {
				continue
			}
			b := append(buf[:0], target.name...)
			b = append(b, " 的 "...)
			b = append(b, displayName...)
			b = append(b, " 当前值为 "...)
			b = strconv.AppendFloat(b, target.attributeValue(id), 'f', -1, 64)
			b = append(b, "（基础值 "...)
			b = strconv.AppendFloat(b, target.attributeBase(id), 'f', -1, 64)
			b = append(b, "）"...)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	case "base":
		s.handleAttributeBaseCommand(player, targets, id, fields[3:])
	case "modifier":
		s.handleAttributeModifierCommand(player, targets, id, fields[3:])
	default:
		player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
	}
}

// handleAttributeBaseCommand 处理 /attribute ... base get|set <值>。
func (s *Server) handleAttributeBaseCommand(player *session, targets []*session, id attributeID, fields []string) {
	if player == nil {
		return
	}
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
		return
	}
	displayName := attributeCommandDisplayName(id)
	switch r1810ToLowerASCII(fields[0]) {
	case "get":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		var buf [160]byte
		for _, target := range targets {
			if target == nil {
				continue
			}
			b := append(buf[:0], target.name...)
			b = append(b, " 的 "...)
			b = append(b, displayName...)
			b = append(b, " 基础值为 "...)
			b = strconv.AppendFloat(b, target.attributeBase(id), 'f', -1, 64)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	case "set":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		value, err := parseAttributeCommandValue(fields[1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		var buf [160]byte
		for _, target := range targets {
			if target == nil {
				continue
			}
			target.setAttributeBase(id, value)
			b := append(buf[:0], "已将 "...)
			b = append(b, target.name...)
			b = append(b, " 的 "...)
			b = append(b, displayName...)
			b = append(b, " 基础值设为 "...)
			b = strconv.AppendFloat(b, value, 'f', -1, 64)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
	}
}

// handleAttributeModifierCommand 处理 /attribute ... modifier add|remove|value。
func (s *Server) handleAttributeModifierCommand(player *session, targets []*session, id attributeID, fields []string) {
	if player == nil {
		return
	}
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
		return
	}
	displayName := attributeCommandDisplayName(id)
	switch r1810ToLowerASCII(fields[0]) {
	case "add":
		if len(fields) != 5 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		modifierID, err := parseAttributeModifierID(fields[1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		name := r1810TrimSpaceASCII(fields[2])
		if name == "" {
			player.tryWrite(protocol.EncodeSystemChat("属性修饰符名称不能为空"))
			return
		}
		if len(name) > maxAttributeModifierNameLen {
			player.tryWrite(protocol.EncodeSystemChat(r1810ErrModifierNameTooLong))
			return
		}
		amount, err := parseAttributeCommandValue(fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		operation, ok := parseAttributeCommandOperation(r1810ToLowerASCII(fields[4]))
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知修饰符操作：" + fields[4] +
				"（可用 add_value、add_multiplied_base、add_multiplied_total；兼容 add、multiply_base、multiply_total）"))
			return
		}
		opName := attributeOperationName(operation)
		modifier := attributeModifier{ID: modifierID, Name: name, Amount: amount, Operation: operation}
		var buf [256]byte
		for _, target := range targets {
			if target == nil {
				continue
			}
			// 原版 AttributeCommand.addModifier 在目标属性已存在同 UUID
			// 修饰符时抛 ERROR_MODIFIER_DUPLICATE；gmcs 底层
			// addAttributeModifier 为了刷新装备会替换同 ID 条目，因此
			// 命令层必须在调用前拒绝重复 UUID，避免静默覆盖。
			if _, exists := target.attributeModifierValue(id, modifierID); exists {
				b := append(buf[:0], target.name...)
				b = append(b, " 的 "...)
				b = append(b, displayName...)
				b = append(b, " 已存在同一 UUID 的修饰符 "...)
				b = append(b, modifierID...)
				b = append(b, "，不能重复添加"...)
				player.tryWrite(protocol.EncodeSystemChat(string(b)))
				return
			}
			if err := target.addAttributeModifier(id, modifier); err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			b := append(buf[:0], "已为 "...)
			b = append(b, target.name...)
			b = append(b, " 的 "...)
			b = append(b, displayName...)
			b = append(b, " 添加修饰符 "...)
			b = append(b, name...)
			b = append(b, "（"...)
			b = append(b, opName...)
			b = append(b, ' ')
			b = strconv.AppendFloat(b, amount, 'f', -1, 64)
			b = append(b, "）"...)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	case "remove":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		modifierID, err := parseAttributeModifierID(fields[1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		var buf [192]byte
		for _, target := range targets {
			if target == nil {
				continue
			}
			if target.removeAttributeModifier(id, modifierID) {
				b := append(buf[:0], "已移除 "...)
				b = append(b, target.name...)
				b = append(b, " 的 "...)
				b = append(b, displayName...)
				b = append(b, " 的修饰符 "...)
				b = append(b, modifierID...)
				player.tryWrite(protocol.EncodeSystemChat(string(b)))
				continue
			}
			b := append(buf[:0], "未找到 "...)
			b = append(b, target.name...)
			b = append(b, " 的 "...)
			b = append(b, displayName...)
			b = append(b, " 的修饰符 "...)
			b = append(b, modifierID...)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	case "value":
		if len(fields) != 3 || !r1810EqualFoldASCII(fields[1], "get") {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		modifierID, err := parseAttributeModifierID(fields[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		var buf [224]byte
		for _, target := range targets {
			if target == nil {
				continue
			}
			value, found := target.attributeModifierValue(id, modifierID)
			if !found {
				b := append(buf[:0], "未找到 "...)
				b = append(b, target.name...)
				b = append(b, " 的 "...)
				b = append(b, displayName...)
				b = append(b, " 的修饰符 "...)
				b = append(b, modifierID...)
				player.tryWrite(protocol.EncodeSystemChat(string(b)))
				continue
			}
			b := append(buf[:0], target.name...)
			b = append(b, " 的 "...)
			b = append(b, displayName...)
			b = append(b, " 修饰符 "...)
			b = append(b, modifierID...)
			b = append(b, " 的值为 "...)
			b = strconv.AppendFloat(b, value, 'f', -1, 64)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
	}
}

// parseAttributeCommandOperation 解析 /attribute modifier add 的结算方式。
// 1.21.11 的原版名称是 add_value、add_multiplied_base、
// add_multiplied_total（AttributeModifier.Operation）；gmcs 保留旧的
// add、multiply_base、multiply_total 写法作为兼容别名，
// 持久化仍使用 attributeOperationName 的旧名。
func parseAttributeCommandOperation(name string) (attributeOperation, bool) {
	switch name {
	case "add_value":
		name = "add"
	case "add_multiplied_base":
		name = "multiply_base"
	case "add_multiplied_total":
		name = "multiply_total"
	}
	return attributeOperationFromName(name)
}

// parseAttributeCommandName 解析属性参数：接受带或不带 "minecraft:"
// 命名空间的名称，未知属性返回 false。
func parseAttributeCommandName(text string) (attributeID, bool) {
	name := strings.TrimPrefix(r1810ToLowerASCII(r1810TrimSpaceASCII(text)), "minecraft:")
	return attributeIDFromName(name)
}

// parseAttributeCommandValue 解析有限且在安全范围内的 float64 属性数值。
func parseAttributeCommandValue(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || !finiteFloat64(value) || math.Abs(value) > maxAttributeCommandValue {
		return 0, errors.New("无效的属性数值：" + text)
	}
	return value, nil
}

// parseAttributeModifierID 解析修饰符 UUID 并返回规范化的连字符形式，
// 使带/不带连字符、大小写不同的写法指向同一个修饰符。
func parseAttributeModifierID(text string) (string, error) {
	uuid, err := parseUndashedUUID(text)
	if err != nil {
		return "", errors.New("无效的修饰符 UUID：" + text)
	}
	return r1810FormatUUID(uuid), nil
}

// attributeCommandDisplayName 返回属性在命令输出中的注册名。
func attributeCommandDisplayName(id attributeID) string {
	return "minecraft:" + attributeName(id)
}

// formatAttributeCommandValue 用最短的十进制形式输出属性数值
// （0.1 输出 "0.1"，整数属性输出 "20"）。
func formatAttributeCommandValue(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
