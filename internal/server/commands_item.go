//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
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

const itemModifyUsage = "用法：/item modify entity <目标> <槽位> <修饰器> | " +
	"/item modify block <x> <y> <z> <槽位> <修饰器>（修饰器：set_count、set_damage、set_name）"

const itemCommandUsage = itemReplaceUsage + " | " + itemModifyUsage

var (
	errR1710ItemMissingMod   = errors.New("缺少物品修饰器（可用：set_count、set_damage、set_name）")
	errR1710ItemSetCountUse  = errors.New("set_count 用法：set_count <数量>")
	errR1710ItemInvalidCount = errors.New("数量无效（必须为正整数）。")
	errR1710ItemSetDmgUse    = errors.New("set_damage 用法：set_damage <0..1>")
	errR1710ItemInvalidDmg   = errors.New("耐久比例无效（必须在 0..1 之间）。")
	errR1710ItemNoDurability = errors.New("物品没有耐久")
	errR1710ItemSetNameUse   = errors.New("set_name 用法：set_name <文本>")
	errR1710ItemSetNameEmpty = errors.New("set_name 文本不能为空")
	errR1710ItemSetNameLong  = errors.New("set_name 文本过长（最多 256 字节）")
)

func r1710FormatBlockPos(x, y, z int) string {
	var buf [48]byte
	b := append(buf[:0], '(')
	b = strconv.AppendInt(b, int64(x), 10)
	b = append(b, ", "...)
	b = strconv.AppendInt(b, int64(y), 10)
	b = append(b, ", "...)
	b = strconv.AppendInt(b, int64(z), 10)
	b = append(b, ')')
	return string(b)
}

func r1710FormatContainerSlotOOR(slot, maxSlots int) string {
	var buf [96]byte
	b := append(buf[:0], "槽位超出容器范围："...)
	b = strconv.AppendInt(b, int64(slot), 10)
	b = append(b, "（有效范围 0–"...)
	b = strconv.AppendInt(b, int64(maxSlots-1), 10)
	b = append(b, "）"...)
	return string(b)
}

func r1710AppendItemLabel(b []byte, stack item.Stack) []byte {
	name, ok := registry.ItemName(stack.ItemID)
	if ok {
		b = append(b, name...)
	} else {
		b = append(b, '#')
		b = strconv.AppendInt(b, int64(stack.ItemID), 10)
	}
	b = append(b, " ×"...)
	return strconv.AppendInt(b, int64(stack.Count), 10)
}

// handleItemCommand 分派 /item replace 与 /item modify。
func (s *Server) handleItemCommand(player *session, source commandSource, argument string) {
	fields, err := splitSummonFields(argument)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + err.Error()))
		return
	}
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat(itemCommandUsage))
		return
	}
	switch toLowerIfNeeded(fields[0]) {
	case "replace":
		switch toLowerIfNeeded(fields[1]) {
		case "entity":
			s.handleItemReplaceEntityCommand(player, source, fields)
		case "block":
			s.handleItemReplaceBlockCommand(player, source, fields)
		default:
			player.tryWrite(protocol.EncodeSystemChat(itemReplaceUsage))
		}
	case "modify":
		s.handleItemModifyCommand(player, source, fields)
	default:
		player.tryWrite(protocol.EncodeSystemChat(itemCommandUsage))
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
	slotText := toLowerIfNeeded(fields[3])
	var msgBuf [192]byte
	for _, target := range targets {
		slot, ok := itemReplaceEntitySlot(target, slotText)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知槽位：" + slotText + "（" + itemReplaceSlotHint + "）"))
			return
		}
		placed := stack
		target.inventory.Set(int(slot), placed)
		target.tryWrite(protocol.EncodeSetPlayerInventory(slot, placed.AppendSlot(nil)))
		b := append(msgBuf[:0], "已将 "...)
		b = append(b, target.name...)
		b = append(b, " 的槽位 "...)
		b = append(b, slotText...)
		b = append(b, " 替换为 "...)
		b = append(b, itemName...)
		b = append(b, " ×"...)
		b = strconv.AppendInt(b, int64(placed.Count), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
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
		player.tryWrite(protocol.EncodeSystemChat(placeYRangeErrMsg))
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
	if !w.ChunkLoaded(x>>4, z>>4) {
		player.tryWrite(protocol.EncodeSystemChat("目标区块未加载"))
		return
	}
	def, blockName, ok := s.containerForState(w.BlockAtNoLoad(x, y, z))
	if !ok || def == nil {
		name := blockName
		if name == "" {
			name = r1710FormatBlockPos(x, y, z)
		}
		player.tryWrite(protocol.EncodeSystemChat("该方块不是容器：" + name))
		return
	}
	if slot >= def.Slots {
		player.tryWrite(protocol.EncodeSystemChat(r1710FormatContainerSlotOOR(slot, def.Slots)))
		return
	}
	s.containerTransferMu.Lock()
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		s.containerTransferMu.Unlock()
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
		s.containerTransferMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("写入容器失败：" + err.Error()))
		return
	}
	s.containerTransferMu.Unlock()
	// 原版 Level.updateNeighbourForOutputSignal：容器内容变化后必须通知
	// 周围的红石比较器重新读取填充度，否则比较器输出会停留在旧值。
	s.updateRedstoneAround(source.dim, x, y, z)
	var msgBuf [192]byte
	b := append(msgBuf[:0], "已将容器 "...)
	b = append(b, blockName...)
	b = append(b, " 的槽位 "...)
	b = strconv.AppendInt(b, int64(slot), 10)
	b = append(b, " 替换为 "...)
	b = append(b, itemName...)
	b = append(b, " ×"...)
	b = strconv.AppendInt(b, int64(stack.Count), 10)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

// itemModifier 修改一个已有物品堆栈；错误时不写回物品栏/容器。
type itemModifier func(item.Stack) (item.Stack, error)

// handleItemModifyCommand 分派 /item modify entity|block。
func (s *Server) handleItemModifyCommand(player *session, source commandSource, fields []string) {
	if len(fields) < 3 {
		player.tryWrite(protocol.EncodeSystemChat(itemModifyUsage))
		return
	}
	switch toLowerIfNeeded(fields[1]) {
	case "entity":
		s.handleItemModifyEntityCommand(player, source, fields)
	case "block":
		s.handleItemModifyBlockCommand(player, source, fields)
	default:
		player.tryWrite(protocol.EncodeSystemChat(itemModifyUsage))
	}
}

// handleItemModifyEntityCommand 实现 /item modify entity <目标> <槽位> <修饰器>。
func (s *Server) handleItemModifyEntityCommand(player *session, source commandSource, fields []string) {
	if len(fields) < 6 {
		player.tryWrite(protocol.EncodeSystemChat(itemModifyUsage))
		return
	}
	modifier, err := parseItemModifier(fields[4:])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[2])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	slotText := toLowerIfNeeded(fields[3])
	var msgBuf [192]byte
	for _, target := range targets {
		slot, ok := itemReplaceEntitySlot(target, slotText)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知槽位：" + slotText + "（" + itemReplaceSlotHint + "）"))
			return
		}
		stack := target.inventory.Get(int(slot))
		if stack.IsEmpty() {
			player.tryWrite(protocol.EncodeSystemChat("槽位 " + slotText + " 没有物品"))
			return
		}
		modified, err := modifier(stack)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		target.inventory.Set(int(slot), modified)
		target.tryWrite(protocol.EncodeSetPlayerInventory(slot, modified.AppendSlot(nil)))
		b := append(msgBuf[:0], "已修改 "...)
		b = append(b, target.name...)
		b = append(b, " 的槽位 "...)
		b = append(b, slotText...)
		b = append(b, " 的物品："...)
		b = r1710AppendItemLabel(b, modified)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	}
}

// handleItemModifyBlockCommand 实现 /item modify block <x> <y> <z> <槽位> <修饰器>。
func (s *Server) handleItemModifyBlockCommand(player *session, source commandSource, fields []string) {
	if len(fields) < 8 {
		player.tryWrite(protocol.EncodeSystemChat(itemModifyUsage))
		return
	}
	x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		player.tryWrite(protocol.EncodeSystemChat(placeYRangeErrMsg))
		return
	}
	slot, err := strconv.Atoi(fields[5])
	if err != nil || slot < 0 {
		player.tryWrite(protocol.EncodeSystemChat("无效槽位：" + fields[5] + "（方块容器只接受数字槽位）"))
		return
	}
	modifier, err := parseItemModifier(fields[6:])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("当前维度不可用"))
		return
	}
	if !w.ChunkLoaded(x>>4, z>>4) {
		player.tryWrite(protocol.EncodeSystemChat("目标区块未加载"))
		return
	}
	def, blockName, ok := s.containerForState(w.BlockAtNoLoad(x, y, z))
	if !ok || def == nil {
		name := blockName
		if name == "" {
			name = r1710FormatBlockPos(x, y, z)
		}
		player.tryWrite(protocol.EncodeSystemChat("该方块不是容器：" + name))
		return
	}
	if slot >= def.Slots {
		player.tryWrite(protocol.EncodeSystemChat(r1710FormatContainerSlotOOR(slot, def.Slots)))
		return
	}
	s.containerTransferMu.Lock()
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		s.containerTransferMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("读取容器失败：" + err.Error()))
		return
	}
	if len(entity.Items) < def.Slots {
		items := make([]world.ContainerItem, def.Slots)
		copy(items, entity.Items)
		entity.Items = items
	}
	if entity.TypeID == 0 {
		entity.TypeID = def.BlockEntityTypeID
	}
	stack := stackFromContainer(entity.Items[slot])
	if stack.IsEmpty() {
		s.containerTransferMu.Unlock()
		var buf [64]byte
		b := append(buf[:0], "容器槽位 "...)
		b = strconv.AppendInt(b, int64(slot), 10)
		b = append(b, " 没有物品"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	modified, err := modifier(stack)
	if err != nil {
		s.containerTransferMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	entity.Items[slot] = containerItemFromStack(modified)
	if err := w.SetBlockEntity(x, y, z, entity); err != nil {
		s.containerTransferMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("写入容器失败：" + err.Error()))
		return
	}
	s.containerTransferMu.Unlock()
	// 与 /item replace block 一致：内容变化后通知比较器重新读取填充度。
	s.updateRedstoneAround(source.dim, x, y, z)
	var msgBuf [192]byte
	b := append(msgBuf[:0], "已修改容器 "...)
	b = append(b, blockName...)
	b = append(b, " 的槽位 "...)
	b = strconv.AppendInt(b, int64(slot), 10)
	b = append(b, " 的物品："...)
	b = r1710AppendItemLabel(b, modified)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

// parseItemModifier 解析 /item modify 的修饰器参数。所有参数在触碰物品前
// 完成校验，保证错误参数不会修改任何物品。
func parseItemModifier(fields []string) (itemModifier, error) {
	if len(fields) == 0 {
		return nil, errR1710ItemMissingMod
	}
	name := toLowerIfNeeded(fields[0])
	switch name {
	case "set_count":
		if len(fields) != 2 {
			return nil, errR1710ItemSetCountUse
		}
		count, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil || count < 1 {
			return nil, errR1710ItemInvalidCount
		}
		return func(stack item.Stack) (item.Stack, error) {
			stack.Count = int32(count)
			limit := stack.MaxStack()
			if limit <= 0 {
				limit = 64
			}
			if stack.Count > limit {
				stack.Count = limit
			}
			return stack, nil
		}, nil
	case "set_damage":
		if len(fields) != 2 {
			return nil, errR1710ItemSetDmgUse
		}
		fraction, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || math.IsNaN(fraction) || math.IsInf(fraction, 0) || fraction < 0 || fraction > 1 {
			return nil, errR1710ItemInvalidDmg
		}
		return func(stack item.Stack) (item.Stack, error) {
			maxDamage, ok := registry.MaxDamage(stack.ItemID)
			if !ok || maxDamage <= 0 {
				return stack, errR1710ItemNoDurability
			}
			damage := int32(math.Floor(fraction * float64(maxDamage-1)))
			if damage < 0 {
				damage = 0
			}
			if damage > maxDamage-1 {
				damage = maxDamage - 1
			}
			stack.Damage = damage
			return stack, nil
		}, nil
	case "set_name":
		if len(fields) < 2 {
			return nil, errR1710ItemSetNameUse
		}
		var rawText string
		if len(fields) == 2 {
			rawText = fields[1]
		} else {
			rawText = strings.Join(fields[1:], " ")
		}
		text := r1710TrimQuotesASCII(rawText)
		if text == "" {
			return nil, errR1710ItemSetNameEmpty
		}
		if len(text) > 256 {
			return nil, errR1710ItemSetNameLong
		}
		return func(stack item.Stack) (item.Stack, error) {
			stack.CustomName = text
			return stack, nil
		}, nil
	default:
		return nil, fmt.Errorf("未知物品修饰器：%s（可用：set_count、set_damage、set_name）", fields[0])
	}
}

// commandItemLabel 返回命令反馈使用的物品名与数量。
func commandItemLabel(stack item.Stack) string {
	var buf [96]byte
	return string(r1710AppendItemLabel(buf[:0], stack))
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
	limit := stack.MaxStack()
	if limit <= 0 {
		limit = 64
	}
	if stack.Count > limit {
		stack.Count = limit
	}
	return stack, name, true
}

// itemReplaceEntitySlot 把槽位名解析为物品栏槽位编号。
// weapon.mainhand 依赖玩家当前选中的快捷栏槽位，因此按目标玩家解析。
func itemReplaceEntitySlot(player *session, slotText string) (int32, bool) {
	name := toLowerIfNeeded(r1710TrimSpaceASCII(slotText))
	if strings.HasPrefix(name, "hotbar.") {
		index, err := strconv.ParseInt(name[len("hotbar."):], 10, 32)
		if err != nil || index < 0 || index > int64(item.SlotHotbarEnd-item.SlotHotbarStart) {
			return 0, false
		}
		return int32(item.SlotHotbarStart) + int32(index), true
	}
	if strings.HasPrefix(name, "inventory.") {
		index, err := strconv.ParseInt(name[len("inventory."):], 10, 32)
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
