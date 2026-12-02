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

// handleEnchantCommand 实现 /enchant <附魔> [等级]（作用于主手物品）。
func (s *Server) handleEnchantCommand(player *session, argument string) {
	fields := strings.Fields(strings.ToLower(argument))
	if len(fields) < 1 || len(fields) > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/enchant <附魔> [等级]"))
		return
	}
	name := qualifyEntityName(fields[0])
	enchantID, ok := registry.EnchantmentID(name)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知附魔：" + fields[0]))
		return
	}
	level := int32(1)
	if len(fields) == 2 {
		parsed, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil || parsed < 1 || parsed > 255 {
			player.tryWrite(protocol.EncodeSystemChat("等级无效（1–255）。"))
			return
		}
		level = int32(parsed)
	}
	slot := player.selectedHotbarSlot()
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		player.tryWrite(protocol.EncodeSystemChat("主手没有物品。"))
		return
	}
	if !registry.EnchantmentSupported(enchantID, stack.ItemID) {
		player.tryWrite(protocol.EncodeSystemChat("该附魔不能作用于主手物品。"))
		return
	}
	stack = stack.WithEnchantment(enchantID, level)
	player.inventory.Set(slot, stack)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已为 %s 附加 %s %d", itemNameForChat(stack), name, level)))
}

// itemNameForChat 返回物品注册名（用于命令反馈）。
func itemNameForChat(stack item.Stack) string {
	if name, ok := registry.ItemName(stack.ItemID); ok {
		return name
	}
	return "物品"
}
