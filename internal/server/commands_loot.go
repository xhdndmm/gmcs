//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

const lootCommandUsage = "用法：/loot give <目标> loot <战利品表> | /loot spawn <x> <y> <z> loot <战利品表>"

// handleLootCommand 实现 /loot 的战利品表来源：
//
//	/loot give <targets> loot <table-id>
//	/loot spawn <x> <y> <z> loot <table-id>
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
