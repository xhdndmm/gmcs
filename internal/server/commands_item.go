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
	"gmcs/internal/world"
)

// /item replace 命令：把玩家物品栏/装备槽或方块容器槽位替换为指定物品。
//
// 支持的实体槽位名与原版槽位编号一致：
//   - hotbar.0..8        快捷栏（物品栏槽位 0–8）
//   - inventory.0..26    主背包（物品栏槽位 9–35）
//   - weapon.mainhand    当前选中的快捷栏槽位
//   - weapon.offhand     副手（40）
//   - armor.feet/legs/chest/head  盔甲（36–39）
//   - 0..40              原始物品栏槽位编号
//
// 方块容器只接受数字槽位；容器类型由方块状态决定（箱子/木桶/熔炉等），
// 内容写入方块实体的 Items。

const itemReplaceUsage = "用法：/item replace entity <目标> <槽位> with <物品> [数量] | " +
	"/item replace block <x> <y> <z> <槽位> with <物品> [数量]"

const itemReplaceSlotHint = "支持 hotbar.0–8、inventory.0–26、weapon.mainhand、weapon.offhand、" +
	"armor.head/chest/legs/feet 或 0–40"

// handleItemCommand 分派 /item replace entity|block。
func (s *Server) handleItemCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "replace") {
		player.tryWrite(protocol.EncodeSystemChat(itemReplaceUsage))
		return
	}
	switch strings.ToLower(fields[1]) {
	case "entity":
		s.handleItemReplaceEntityCommand(player, source, fields)
	case "block":
		s.handleItemReplaceBlockCommand(player, source, fields)
	default:
		player.tryWrite(protocol.EncodeSystemChat(itemReplaceUsage))
	}
}

// handleItemReplaceEntityCommand 实现 /item replace entity。
// fields 已包含命令名之后的全部词元：replace entity <目标> <槽位> with <物品> [数量]。
func (s *Server) handleItemReplaceEntityCommand(player *session, source commandSource, fields []string) {
	if len(fields) < 6 || len(fields) > 7 || !strings.EqualFold(fields[4], "with") {
		player.tryWrite(protocol.EncodeSystemChat(itemReplaceUsage))
		return
	}
	count := int32(1)
	if len(fields) == 7 {
		parsed, err := strconv.ParseInt(fields[6], 10, 32)
		if err != nil || parsed < 1 {
			player.tryWrite(protocol.EncodeSystemChat("数量无效（必须为正整数）。"))
			return
		}
		count = int32(parsed)
	}
	stack, itemName, ok := parseItemReplaceStack(player, fields[5], count)
	if !ok {
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[2])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	slotText := strings.ToLower(fields[3])
	for _, target := range targets {
		slot, ok := itemReplaceEntitySlot(target, slotText)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知槽位：" + slotText + "（" + itemReplaceSlotHint + "）"))
			return
		}
		placed := stack
		target.inventory.Set(int(slot), placed)
		target.tryWrite(protocol.EncodeSetPlayerInventory(slot, placed.AppendSlot(nil)))
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"已将 %s 的槽位 %s 替换为 %s ×%d", target.name, slotText, itemName, placed.Count)))
	}
}

// handleItemReplaceBlockCommand 实现 /item replace block。
// fields：replace block <x> <y> <z> <槽位> with <物品> [数量]。
func (s *Server) handleItemReplaceBlockCommand(player *session, source commandSource, fields []string) {
	if len(fields) < 8 || len(fields) > 9 || !strings.EqualFold(fields[6], "with") {
		player.tryWrite(protocol.EncodeSystemChat(itemReplaceUsage))
		return
	}
	x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"Y 坐标超出世界范围（%d..%d）", world.WorldMinY, world.WorldMinY+world.WorldHeight-1)))
		return
	}
	slot, err := strconv.Atoi(fields[5])
	if err != nil || slot < 0 {
		player.tryWrite(protocol.EncodeSystemChat("无效槽位：" + fields[5] + "（方块容器只接受数字槽位）"))
		return
	}
	count := int32(1)
	if len(fields) == 9 {
		parsed, err := strconv.ParseInt(fields[8], 10, 32)
		if err != nil || parsed < 1 {
			player.tryWrite(protocol.EncodeSystemChat("数量无效（必须为正整数）。"))
			return
		}
		count = int32(parsed)
	}
	stack, itemName, ok := parseItemReplaceStack(player, fields[7], count)
	if !ok {
		return
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("当前维度不可用"))
		return
	}
	def, blockName, ok := s.containerForState(w.BlockAt(x, y, z))
	if !ok || def == nil {
		name := blockName
		if name == "" {
			name = fmt.Sprintf("(%d, %d, %d)", x, y, z)
		}
		player.tryWrite(protocol.EncodeSystemChat("该方块不是容器：" + name))
		return
	}
	if slot >= def.Slots {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"槽位超出容器范围：%d（有效范围 0–%d）", slot, def.Slots-1)))
		return
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("读取容器失败：" + err.Error()))
		return
	}
	if entity.TypeID == 0 {
		entity.TypeID = def.BlockEntityTypeID
	}
	if len(entity.Items) < def.Slots {
		items := make([]world.ContainerItem, def.Slots)
		copy(items, entity.Items)
		entity.Items = items
	}
	entity.Items[slot] = containerItemFromStack(stack)
	if err := w.SetBlockEntity(x, y, z, entity); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("写入容器失败：" + err.Error()))
		return
	}
	// 原版 Level.updateNeighbourForOutputSignal：容器内容变化后必须通知
	// 周围的红石比较器重新读取填充度，否则比较器输出会停留在旧值。
	s.updateRedstoneAround(source.dim, x, y, z)
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
		"已将容器 %s 的槽位 %d 替换为 %s ×%d", blockName, slot, itemName, stack.Count)))
}

// parseItemReplaceStack 解析物品名与数量并按堆叠上限截断。
// 返回实际使用的物品名用于反馈消息。
func parseItemReplaceStack(player *session, itemArg string, count int32) (item.Stack, string, bool) {
	_, name, ok := resolveItemName(itemArg)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知物品：" + itemArg))
		return item.Stack{}, "", false
	}
	stack, err := item.FromName(name, count)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("无法创建物品：" + err.Error()))
		return item.Stack{}, "", false
	}
	if limit := stack.MaxStack(); limit > 0 && stack.Count > limit {
		stack.Count = limit
	}
	return stack, name, true
}

// itemReplaceEntitySlot 把槽位名解析为物品栏槽位编号。
// weapon.mainhand 依赖玩家当前选中的快捷栏槽位，因此按目标玩家解析。
func itemReplaceEntitySlot(player *session, slotText string) (int32, bool) {
	name := strings.ToLower(strings.TrimSpace(slotText))
	switch {
	case strings.HasPrefix(name, "hotbar."):
		index, err := strconv.ParseInt(strings.TrimPrefix(name, "hotbar."), 10, 32)
		if err != nil || index < 0 || index > int64(item.SlotHotbarEnd-item.SlotHotbarStart) {
			return 0, false
		}
		return int32(item.SlotHotbarStart) + int32(index), true
	case strings.HasPrefix(name, "inventory."):
		index, err := strconv.ParseInt(strings.TrimPrefix(name, "inventory."), 10, 32)
		if err != nil || index < 0 || index > int64(item.SlotMainEnd-item.SlotMainStart) {
			return 0, false
		}
		return int32(item.SlotMainStart) + int32(index), true
	}
	switch name {
	case "weapon.mainhand":
		slot := player.selectedHotbarSlot()
		if slot < 0 || slot > item.SlotHotbarEnd-item.SlotHotbarStart {
			return 0, false
		}
		return int32(slot), true
	case "weapon.offhand":
		return int32(item.SlotOffhand), true
	case "armor.head":
		return int32(item.SlotHead), true
	case "armor.chest":
		return int32(item.SlotChest), true
	case "armor.legs":
		return int32(item.SlotLegs), true
	case "armor.feet":
		return int32(item.SlotFeet), true
	}
	slot, err := strconv.ParseInt(name, 10, 32)
	if err != nil || slot < 0 || slot >= int64(item.InventorySlots) {
		return 0, false
	}
	return int32(slot), true
}
