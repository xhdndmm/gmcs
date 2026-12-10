//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// /attribute 命令：查看/修改玩家的基础属性与修饰符。
//
//	/attribute <目标> <属性> get
//	/attribute <目标> <属性> base get
//	/attribute <目标> <属性> base set <值>
//	/attribute <目标> <属性> modifier add <uuid> <名称> <值> <add|multiply_base|multiply_total>
//	/attribute <目标> <属性> modifier remove <uuid>
//	/attribute <目标> <属性> modifier value get <uuid>
//
// 已知限制：客户端 Update Attributes 数据包尚未实现。max_health 的变化
// 必须同步到客户端（生命条与伤害计算都依赖它），否则客户端与服务端会
// 不同步，因此本命令只允许读取 max_health，拒绝修改它的基础值或修饰符。
// 其余属性目前只参与服务端逻辑，修改不会造成客户端不同步。

const attributeCommandUsage = "用法：/attribute <目标> <属性> get | base get|set <值> | modifier add <uuid> <名称> <值> <add|multiply_base|multiply_total> | modifier remove <uuid> | modifier value get <uuid>"

// attributeMaxHealthReadOnlyMessage 说明 max_health 修改被拒绝的原因。
const attributeMaxHealthReadOnlyMessage = "暂不支持修改 max_health：客户端 Update Attributes 数据包尚未实现，修改会导致客户端与服务端生命值不同步（get 仍可用）"

// attributeCommandNames 返回 /attribute 支持的属性名（不带命名空间）。
// 属性 ID 在 attributes.go 中连续编号，补全候选按 ID 顺序给出。
func attributeCommandNames() []string {
	names := make([]string, 0, 5)
	for id := attrMaxHealth; id <= attrArmorToughness; id++ {
		names = append(names, attributeName(id))
	}
	return names
}

// handleAttributeCommand 实现 /attribute：目标可以是玩家名或玩家选择器，
// 属性名可带或不带 "minecraft:" 命名空间。
func (s *Server) handleAttributeCommand(player *session, source commandSource, argument string) {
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
			"（可用 max_health、movement_speed、attack_damage、armor、armor_toughness）"))
		return
	}
	switch strings.ToLower(fields[2]) {
	case "get":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		for _, target := range targets {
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
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("%s 的 %s 基础值为 %s",
				target.name, attributeCommandDisplayName(id),
				formatAttributeCommandValue(target.attributeBase(id)))))
		}
	case "set":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat(attributeCommandUsage))
			return
		}
		if id == attrMaxHealth {
			player.tryWrite(protocol.EncodeSystemChat(attributeMaxHealthReadOnlyMessage))
			return
		}
		value, err := parseAttributeCommandValue(fields[1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		for _, target := range targets {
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
		if id == attrMaxHealth {
			player.tryWrite(protocol.EncodeSystemChat(attributeMaxHealthReadOnlyMessage))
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
		amount, err := parseAttributeCommandValue(fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		operation, ok := attributeOperationFromName(strings.ToLower(fields[4]))
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知修饰符操作：" + fields[4] +
				"（可用 add、multiply_base、multiply_total）"))
			return
		}
		modifier := attributeModifier{ID: modifierID, Name: name, Amount: amount, Operation: operation}
		for _, target := range targets {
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
		if id == attrMaxHealth {
			player.tryWrite(protocol.EncodeSystemChat(attributeMaxHealthReadOnlyMessage))
			return
		}
		modifierID, err := parseAttributeModifierID(fields[1])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		for _, target := range targets {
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

// parseAttributeCommandName 解析属性参数：接受带或不带 "minecraft:"
// 命名空间的名称，未知属性返回 false。
func parseAttributeCommandName(text string) (attributeID, bool) {
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(text)), "minecraft:")
	return attributeIDFromName(name)
}

// parseAttributeCommandValue 解析有限的 float64 属性数值。
func parseAttributeCommandValue(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || !finiteFloat64(value) {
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
