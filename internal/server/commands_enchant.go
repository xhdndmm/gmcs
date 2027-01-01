//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// handleEnchantCommand 实现 /enchant [<目标>] <附魔> [等级]。
// 省略目标时作用于执行者主手；目标支持玩家名与 @p/@a/@r/@s。
func (s *Server) handleEnchantCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	fields := strings.Fields(strings.ToLower(argument))
	if len(fields) < 1 || len(fields) > 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/enchant [<目标>] <附魔> [等级]"))
		return
	}
	targets := []*session{player}
	offset := 0
	if len(fields) >= 2 && (strings.HasPrefix(fields[0], "@") || s.findJoinedPlayer(fields[0]) != nil) {
		resolved, err := s.resolveCommandTargetsFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		targets = resolved
		offset = 1
	}
	if len(fields)-offset < 1 || len(fields)-offset > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/enchant [<目标>] <附魔> [等级]"))
		return
	}
	name := qualifyEntityName(fields[offset])
	enchantID, ok := registry.EnchantmentID(name)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知附魔：" + fields[offset]))
		return
	}
	level := int32(1)
	if len(fields)-offset == 2 {
		parsed, err := strconv.ParseInt(fields[offset+1], 10, 32)
		if err != nil || parsed < 1 || parsed > 255 {
			player.tryWrite(protocol.EncodeSystemChat("等级无效（1–255）。"))
			return
		}
		level = int32(parsed)
	}
	for _, target := range targets {
		if target == nil || target.isDead() || (target != player && !target.isJoined()) {
			continue
		}
		slot := target.selectedHotbarSlot()
		stack := target.inventory.Get(slot)
		if stack.IsEmpty() {
			player.tryWrite(protocol.EncodeSystemChat(target.name + " 主手没有物品。"))
			continue
		}
		if !registry.EnchantmentSupported(enchantID, stack.ItemID) {
			player.tryWrite(protocol.EncodeSystemChat("该附魔不能作用于 " + target.name + " 的主手物品。"))
			continue
		}
		stack = stack.WithEnchantment(enchantID, level)
		target.inventory.Set(slot, stack)
		target.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已为 %s 的 %s 附加 %s %d", target.name, itemNameForChat(stack), name, level)))
	}
}

// itemNameForChat 返回物品注册名（用于命令反馈）。
func itemNameForChat(stack item.Stack) string {
	if name, ok := registry.ItemName(stack.ItemID); ok {
		return name
	}
	return "物品"
}
