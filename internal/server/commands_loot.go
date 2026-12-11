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
	"gmcs/internal/world"
)

const lootCommandUsage = "用法：/loot give <目标> loot <战利品表> | /loot spawn <x> <y> <z> loot <战利品表> | " +
	"/loot insert <x> <y> <z> loot <战利品表> | " +
	"/loot replace block <x> <y> <z> <槽位> loot <战利品表> | " +
	"/loot replace entity <目标> <槽位> loot <战利品表>"

// handleLootCommand 实现 /loot 的战利品表来源：
//
//	/loot give <targets> loot <table-id>
//	/loot spawn <x> <y> <z> loot <table-id>
//	/loot insert <x> <y> <z> loot <table-id>
//	/loot replace block <x> <y> <z> <slot> loot <table-id>
//	/loot replace entity <targets> <slot> loot <table-id>
//
// 表 id 支持命名空间与原版简写（无命名空间时补 minecraft:）；注册表中不
// 存在的表会先尝试从世界 datapacks 惰性加载。
func (s *Server) handleLootCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
		return
	}
	switch strings.ToLower(fields[0]) {
	case "give":
		if len(fields) != 4 || !strings.EqualFold(fields[2], "loot") {
			player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
			return
		}
		s.executeLootGive(player, source, fields[1], fields[3])
	case "spawn":
		if len(fields) != 6 || !strings.EqualFold(fields[4], "loot") {
			player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
			return
		}
		x, y, z, err := parseCommandPositionFrom(source, fields[1], fields[2], fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		if _, ok := world.SectionIndex(int(y)); !ok {
			player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
			return
		}
		s.executeLootSpawn(player, source.dim, x, y, z, fields[5])
	case "insert":
		if len(fields) != 6 || !strings.EqualFold(fields[4], "loot") {
			player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
			return
		}
		x, y, z, err := commandBlockPositionFrom(source, fields[1], fields[2], fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		if _, ok := world.SectionIndex(y); !ok {
			player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
			return
		}
		s.executeLootInsert(player, source.dim, x, y, z, fields[5])
	case "replace":
		if len(fields) < 2 {
			player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
			return
		}
		switch strings.ToLower(fields[1]) {
		case "block":
			if len(fields) != 8 || !strings.EqualFold(fields[6], "loot") {
				player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
				return
			}
			x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
				return
			}
			if _, ok := world.SectionIndex(y); !ok {
				player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
				return
			}
			slot, err := strconv.Atoi(fields[5])
			if err != nil || slot < 0 {
				player.tryWrite(protocol.EncodeSystemChat("无效槽位：" + fields[5] + "（方块容器只接受非负整数槽位）"))
				return
			}
			s.executeLootReplaceBlock(player, source.dim, x, y, z, slot, fields[7])
		case "entity":
			if len(fields) != 6 || !strings.EqualFold(fields[4], "loot") {
				player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
				return
			}
			s.executeLootReplaceEntity(player, source, fields[2], fields[3], fields[5])
		default:
			player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
	}
}

// executeLootGive 为每个目标独立抽取一次战利品表，把掉落实体堆栈放入其
// 物品栏（放不下的部分掉落在目标脚下），并报告总物品数。
func (s *Server) executeLootGive(executor *session, source commandSource, targetText, tableID string) {
	targets, err := s.resolveCommandTargetsFrom(executor, source, targetText)
	if err != nil {
		executor.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	table, err := s.lootCommandTable(tableID)
	if err != nil {
		executor.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	total := int64(0)
	for _, target := range targets {
		for _, stack := range rollLootTable(s, table, lootRollContext{}) {
			total += int64(stack.Count)
			s.givePlayerItem(target, stack)
		}
	}
	if len(targets) == 1 {
		executor.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"已给予 %s %d 个物品", targets[0].name, total)))
		return
	}
	executor.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
		"已给予 %d 名玩家共 %d 个物品", len(targets), total)))
}

// executeLootSpawn 在指定位置抽取一次战利品表并生成带拾取延迟的掉落实体。
func (s *Server) executeLootSpawn(player *session, dim world.Dimension, x, y, z float64, tableID string) {
	table, err := s.lootCommandTable(tableID)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	total := int64(0)
	for _, stack := range rollLootTable(s, table, lootRollContext{}) {
		total += int64(stack.Count)
		s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已生成 %d 个物品", total)))
}

// executeLootInsert 在指定方块位置抽取一次战利品表，把掉落尽量插入该位置
// 的容器；容器放不下的部分掉落在方块中心。
func (s *Server) executeLootInsert(player *session, dim world.Dimension, x, y, z int, tableID string) {
	table, err := s.lootCommandTable(tableID)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	target, blockName, err := s.lootBlockContainer(dim, x, y, z)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	defer target.close()

	inserted := int64(0)
	overflow := int64(0)
	var leftovers []item.Stack
	for _, stack := range rollLootTable(s, table, lootRollContext{}) {
		remaining := target.insert(stack, "")
		inserted += int64(stack.Count - remaining.Count)
		if !remaining.IsEmpty() {
			overflow += int64(remaining.Count)
			leftovers = append(leftovers, remaining)
		}
	}
	target.commit()
	for _, stack := range leftovers {
		s.spawnItem(dim, stack, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
			0, 0.2, 0, itemPickupDelayPlayer)
	}
	message := fmt.Sprintf("已向容器 %s 插入 %d 个物品", blockName, inserted)
	if overflow > 0 {
		message += fmt.Sprintf("，%d 个物品掉落在容器位置", overflow)
	}
	player.tryWrite(protocol.EncodeSystemChat(message))
}

// executeLootReplaceBlock 在指定方块位置抽取一次战利品表，并用第一个掉落
// 替换容器的指定槽位；表中没有掉落时清空该槽位。
func (s *Server) executeLootReplaceBlock(player *session, dim world.Dimension, x, y, z, slot int, tableID string) {
	table, err := s.lootCommandTable(tableID)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	target, blockName, err := s.lootBlockContainer(dim, x, y, z)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	defer target.close()
	if slot >= len(target.items) {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"槽位超出容器范围：%d（有效范围 0–%d）", slot, len(target.items)-1)))
		return
	}
	var replaced item.Stack
	if stacks := rollLootTable(s, table, lootRollContext{}); len(stacks) > 0 {
		replaced = stacks[0]
	}
	target.items[slot] = replaced
	target.markTouched(slot)
	target.commit()
	if replaced.IsEmpty() {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"已清空容器 %s 的槽位 %d", blockName, slot)))
		return
	}
	itemName, ok := registry.ItemName(replaced.ItemID)
	if !ok {
		itemName = fmt.Sprintf("#%d", replaced.ItemID)
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
		"已将容器 %s 的槽位 %d 替换为 %s ×%d", blockName, slot, itemName, replaced.Count)))
}

// executeLootReplaceEntity 抽取一次战利品表，并用第一个掉落替换每个目标
// 玩家指定槽位；表中没有掉落时清空槽位。槽位名由 /item replace entity 的
// 解析器处理（hotbar.N、inventory.N、weapon.*、armor.* 或原始槽位编号）。
func (s *Server) executeLootReplaceEntity(executor *session, source commandSource, targetText, slotText, tableID string) {
	targets, err := s.resolveCommandTargetsFrom(executor, source, targetText)
	if err != nil {
		executor.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	table, err := s.lootCommandTable(tableID)
	if err != nil {
		executor.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	slotText = strings.ToLower(slotText)
	slots := make([]int, len(targets))
	for i, target := range targets {
		slot, ok := itemReplaceEntitySlot(target, slotText)
		if !ok {
			executor.tryWrite(protocol.EncodeSystemChat("未知槽位：" + slotText + "（" + itemReplaceSlotHint + "）"))
			return
		}
		slots[i] = slot
	}
	var replaced item.Stack
	if stacks := rollLootTable(s, table, lootRollContext{}); len(stacks) > 0 {
		replaced = stacks[0]
	}
	itemName := ""
	if !replaced.IsEmpty() {
		name, ok := registry.ItemName(replaced.ItemID)
		if !ok {
			name = fmt.Sprintf("#%d", replaced.ItemID)
		}
		itemName = name
	}
	for i, target := range targets {
		slot := slots[i]
		target.inventory.Set(slot, replaced)
		target.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), replaced.AppendSlot(nil)))
		if replaced.IsEmpty() {
			executor.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"已清空 %s 的槽位 %s", target.name, slotText)))
			continue
		}
		executor.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"已将 %s 的槽位 %s 替换为 %s ×%d", target.name, slotText, itemName, replaced.Count)))
	}
}

// lootBlockContainer 取得方块位置处容器的槽位事务：非容器、维度不可用或
// 方块实体读取失败时返回可展示给玩家的错误。调用方必须调用 close。
func (s *Server) lootBlockContainer(dim world.Dimension, x, y, z int) (*transferTarget, string, error) {
	w := s.worldFor(dim)
	if w == nil {
		return nil, "", fmt.Errorf("当前维度不可用")
	}
	_, blockName, ok := s.containerForState(w.BlockAt(x, y, z))
	if !ok {
		if blockName == "" {
			blockName = fmt.Sprintf("(%d, %d, %d)", x, y, z)
		}
		return nil, "", fmt.Errorf("该方块不是容器：%s", blockName)
	}
	target := s.acquireTransferTarget(dim, [3]int{x, y, z})
	if target == nil {
		return nil, "", fmt.Errorf("无法读取容器：%s", blockName)
	}
	return target, blockName, nil
}

// lootCommandTable 按 id 查找战利品表；缺失时先惰性加载世界数据包中的
// loot_table/*.json 再重试，仍未找到则返回可展示给玩家的错误。
func (s *Server) lootCommandTable(id string) (lootTable, error) {
	if table, ok := s.lootTableByID(id); ok {
		return table, nil
	}
	if err := s.loadLootTableDatapack(s.config.WorldDir); err != nil {
		return lootTable{}, fmt.Errorf("加载战利品表数据包失败：%w", err)
	}
	if table, ok := s.lootTableByID(id); ok {
		return table, nil
	}
	return lootTable{}, fmt.Errorf("未知战利品表：%s", id)
}
