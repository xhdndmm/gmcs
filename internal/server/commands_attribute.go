//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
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
	fields := strings.Fields(argument)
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
	switch strings.ToLower(fields[2]) {
	case "get":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		for _, target := range targets {
			if target == nil {
				continue
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("%s 的 %s 当前值为 %s（基础值 %s）",
				target.name, attributeCommandDisplayName(id),
				formatAttributeCommandValue(target.attributeValue(id)),
				formatAttributeCommandValue(target.attributeBase(id)))))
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
	switch strings.ToLower(fields[0]) {
	case "get":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		for _, target := range targets {
			if target == nil {
				continue
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("%s 的 %s 基础值为 %s",
				target.name, attributeCommandDisplayName(id),
				formatAttributeCommandValue(target.attributeBase(id)))))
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
		for _, target := range targets {
			if target == nil {
				continue
			}
			target.setAttributeBase(id, value)
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %s 的 %s 基础值设为 %s",
				target.name, attributeCommandDisplayName(id), formatAttributeCommandValue(value))))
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
	switch strings.ToLower(fields[0]) {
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
		name := strings.TrimSpace(fields[2])
		if name == "" {
			player.tryWrite(protocol.EncodeSystemChat("属性修饰符名称不能为空"))
			return
		}
		if len(name) > maxAttributeModifierNameLen {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("属性修饰符名称长度不能超过 %d 字节", maxAttributeModifierNameLen)))
			return
		}
		amount, err := parseAttributeCommandValue(fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		operation, ok := parseAttributeCommandOperation(strings.ToLower(fields[4]))
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知修饰符操作：" + fields[4] +
				"（可用 add_value、add_multiplied_base、add_multiplied_total；兼容 add、multiply_base、multiply_total）"))
			return
		}
		modifier := attributeModifier{ID: modifierID, Name: name, Amount: amount, Operation: operation}
		for _, target := range targets {
			if target == nil {
				continue
			}
			// 原版 AttributeCommand.addModifier 在目标属性已存在同 UUID
			// 修饰符时抛 ERROR_MODIFIER_DUPLICATE；gmcs 底层
			// addAttributeModifier 为了刷新装备会替换同 ID 条目，因此
			// 命令层必须在调用前拒绝重复 UUID，避免静默覆盖。
			if _, exists := target.attributeModifierValue(id, modifierID); exists {
				player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
					"%s 的 %s 已存在同一 UUID 的修饰符 %s，不能重复添加",
					target.name, attributeCommandDisplayName(id), modifierID)))
				return
			}
			if err := target.addAttributeModifier(id, modifier); err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已为 %s 的 %s 添加修饰符 %s（%s %s）",
				target.name, attributeCommandDisplayName(id), name,
				attributeOperationName(operation), formatAttributeCommandValue(amount))))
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
		for _, target := range targets {
			if target == nil {
				continue
			}
			if target.removeAttributeModifier(id, modifierID) {
				player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已移除 %s 的 %s 的修饰符 %s",
					target.name, attributeCommandDisplayName(id), modifierID)))
				continue
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("未找到 %s 的 %s 的修饰符 %s",
				target.name, attributeCommandDisplayName(id), modifierID)))
		}
	case "value":
		if len(fields) != 3 || !strings.EqualFold(fields[1], "get") {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		modifierID, err := parseAttributeModifierID(fields[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		for _, target := range targets {
			if target == nil {
				continue
			}
			value, found := target.attributeModifierValue(id, modifierID)
			if !found {
				player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("未找到 %s 的 %s 的修饰符 %s",
					target.name, attributeCommandDisplayName(id), modifierID)))
				continue
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("%s 的 %s 修饰符 %s 的值为 %s",
				target.name, attributeCommandDisplayName(id), modifierID,
				formatAttributeCommandValue(value))))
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
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(text)), "minecraft:")
	return attributeIDFromName(name)
}

// parseAttributeCommandValue 解析有限且在安全范围内的 float64 属性数值。
func parseAttributeCommandValue(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || !finiteFloat64(value) || math.Abs(value) > maxAttributeCommandValue {
		return 0, fmt.Errorf("无效的属性数值：%s", text)
	}
	return value, nil
}

// parseAttributeModifierID 解析修饰符 UUID 并返回规范化的连字符形式，
// 使带/不带连字符、大小写不同的写法指向同一个修饰符。
func parseAttributeModifierID(text string) (string, error) {
	uuid, err := parseUndashedUUID(text)
	if err != nil {
		return "", fmt.Errorf("无效的修饰符 UUID：%s", text)
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16]), nil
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
