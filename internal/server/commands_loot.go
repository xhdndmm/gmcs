//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var r1810ErrLootDimUnavailable = errors.New("当前维度不可用")

const lootCommandUsage = "用法：/loot give <目标> loot <战利品表> | /loot spawn <x> <y> <z> loot <战利品表> | " +
	"/loot insert <x> <y> <z> loot <战利品表> | " +
	"/loot replace block <x> <y> <z> <槽位> loot <战利品表>"

// handleLootCommand 实现 /loot 的战利品表来源：
//
//	/loot give <targets> loot <table-id>
//	/loot spawn <x> <y> <z> loot <table-id>
//	/loot insert <x> <y> <z> loot <table-id>
//	/loot replace block <x> <y> <z> <slot> loot <table-id>
//
// 表 id 支持命名空间与原版简写（无命名空间时补 minecraft:）；注册表中不
// 存在的表会先尝试从世界 datapacks 惰性加载。
func (s *Server) handleLootCommand(player *session, source commandSource, argument string) {
	var fieldBuf [10]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
		return
	}
	switch r1810ToLowerASCII(fields[0]) {
	case "give":
		if len(fields) != 4 || !r1810EqualFoldASCII(fields[2], "loot") {
			player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
			return
		}
		s.executeLootGive(player, source, fields[1], fields[3])
	case "spawn":
		if len(fields) != 6 || !r1810EqualFoldASCII(fields[4], "loot") {
			player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
			return
		}
		x, y, z, err := parseCommandPositionFrom(source, fields[1], fields[2], fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
			player.tryWrite(protocol.EncodeSystemChat("坐标必须是有限数。"))
			return
		}
		if y < float64(world.WorldMinY) || y >= float64(world.WorldMinY+world.WorldHeight) {
			player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
			return
		}
		if _, ok := world.SectionIndex(int(math.Floor(y))); !ok {
			player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
			return
		}
		s.executeLootSpawn(player, source.dim, x, y, z, fields[5])
	case "insert":
		if len(fields) != 6 || !r1810EqualFoldASCII(fields[4], "loot") {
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
		if len(fields) != 8 || !r1810EqualFoldASCII(fields[1], "block") || !r1810EqualFoldASCII(fields[6], "loot") {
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
	default:
		player.tryWrite(protocol.EncodeSystemChat(lootCommandUsage))
	}
}

// lootRollContextForCommand 根据命令执行者/目标玩家构造战利品表抽取上下文，
// 避免空上下文导致 minecraft:entity_properties、minecraft:killed_by_player 与幸运加成永不命中。
func lootRollContextForCommand(actor *session) lootRollContext {
	if actor == nil {
		return lootRollContext{}
	}
	luck := int32(actor.effectLevel(registry.MobEffectLuck) - actor.effectLevel(registry.MobEffectUnluck))
	return lootRollContext{
		KilledByPlayer: true,
		Luck:           luck,
		OnFire:         actor.fireTicks.Load() > 0,
		EntityType:     "minecraft:player",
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
	if len(targets) == 0 {
		executor.tryWrite(protocol.EncodeSystemChat("没有匹配的玩家。"))
		return
	}
	table, err := s.lootCommandTable(tableID)
	if err != nil {
		executor.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	total := int64(0)
	given := 0
	var lastTarget *session
	for _, target := range targets {
		if target == nil {
			continue
		}
		lastTarget = target
		given++
		ctx := lootRollContextForCommand(target)
		for _, stack := range rollLootTable(s, table, ctx) {
			if stack.IsEmpty() || stack.Count <= 0 {
				continue
			}
			total += int64(stack.Count)
			s.givePlayerItem(target, stack)
		}
	}
	if given == 0 {
		executor.tryWrite(protocol.EncodeSystemChat("没有匹配的玩家。"))
		return
	}
	var buf [128]byte
	if given == 1 {
		b := append(buf[:0], "已给予 "...)
		b = append(b, lastTarget.name...)
		b = append(b, ' ')
		b = strconv.AppendInt(b, total, 10)
		b = append(b, " 个物品"...)
		executor.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	b := append(buf[:0], "已给予 "...)
	b = strconv.AppendInt(b, int64(given), 10)
	b = append(b, " 名玩家共 "...)
	b = strconv.AppendInt(b, total, 10)
	b = append(b, " 个物品"...)
	executor.tryWrite(protocol.EncodeSystemChat(string(b)))
}

// executeLootSpawn 在指定位置抽取一次战利品表并生成带拾取延迟的掉落实体。
func (s *Server) executeLootSpawn(player *session, dim world.Dimension, x, y, z float64, tableID string) {
	w := s.worldFor(dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("当前维度不可用"))
		return
	}
	if !w.ChunkLoaded(int(math.Floor(x)), int(math.Floor(z))) {
		player.tryWrite(protocol.EncodeSystemChat("目标区块未加载"))
		return
	}
	table, err := s.lootCommandTable(tableID)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	total := int64(0)
	ctx := lootRollContextForCommand(player)
	for _, stack := range rollLootTable(s, table, ctx) {
		if stack.IsEmpty() || stack.Count <= 0 {
			continue
		}
		total += int64(stack.Count)
		s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
	var buf [64]byte
	b := append(buf[:0], "已生成 "...)
	b = strconv.AppendInt(b, total, 10)
	b = append(b, " 个物品"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

// executeLootInsert 在指定方块位置抽取一次战利品表，把掉落尽量插入该位置
// 的容器；对照原版 LootCommand.dropBlock，容器放不下的溢出物品不生成地面掉落物。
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
	ctx := lootRollContextForCommand(player)
	for _, stack := range rollLootTable(s, table, ctx) {
		if stack.IsEmpty() || stack.Count <= 0 {
			continue
		}
		remaining := target.insert(stack, "")
		inserted += int64(stack.Count - remaining.Count)
		if !remaining.IsEmpty() {
			overflow += int64(remaining.Count)
		}
	}
	target.commit()
	var buf [192]byte
	b := append(buf[:0], "已向容器 "...)
	b = append(b, blockName...)
	b = append(b, " 插入 "...)
	b = strconv.AppendInt(b, inserted, 10)
	b = append(b, " 个物品"...)
	if overflow > 0 {
		b = append(b, "（"...)
		b = strconv.AppendInt(b, overflow, 10)
		b = append(b, " 个物品因容器已满未插入）"...)
	}
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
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
	var buf [192]byte
	if slot >= len(target.items) {
		b := append(buf[:0], "槽位超出容器范围："...)
		b = strconv.AppendInt(b, int64(slot), 10)
		b = append(b, "（有效范围 0–"...)
		b = strconv.AppendInt(b, int64(len(target.items)-1), 10)
		b = append(b, "）"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	var replaced item.Stack
	if stacks := rollLootTable(s, table, lootRollContextForCommand(player)); len(stacks) > 0 {
		replaced = stacks[0]
	}
	target.items[slot] = replaced
	target.markTouched(slot)
	target.commit()
	if replaced.IsEmpty() {
		b := append(buf[:0], "已清空容器 "...)
		b = append(b, blockName...)
		b = append(b, " 的槽位 "...)
		b = strconv.AppendInt(b, int64(slot), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	b := append(buf[:0], "已将容器 "...)
	b = append(b, blockName...)
	b = append(b, " 的槽位 "...)
	b = strconv.AppendInt(b, int64(slot), 10)
	b = append(b, " 替换为 "...)
	if itemName, ok := registry.ItemName(replaced.ItemID); ok {
		b = append(b, itemName...)
	} else {
		b = append(b, '#')
		b = strconv.AppendInt(b, int64(replaced.ItemID), 10)
	}
	b = append(b, " ×"...)
	b = strconv.AppendInt(b, int64(replaced.Count), 10)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

// lootBlockContainer 取得方块位置处容器的槽位事务：非容器、维度不可用或
// 方块实体读取失败时返回可展示给玩家的错误。调用方必须调用 close。
func (s *Server) lootBlockContainer(dim world.Dimension, x, y, z int) (*transferTarget, string, error) {
	w := s.worldFor(dim)
	if w == nil {
		return nil, "", r1810ErrLootDimUnavailable
	}
	state, loaded := w.BlockAtLoaded(x, y, z)
	if !loaded {
		return nil, "", errors.New("目标区块未加载")
	}
	_, blockName, ok := s.containerForState(state)
	if !ok {
		if blockName == "" {
			var buf [64]byte
			b := append(buf[:0], '(')
			b = strconv.AppendInt(b, int64(x), 10)
			b = append(b, ", "...)
			b = strconv.AppendInt(b, int64(y), 10)
			b = append(b, ", "...)
			b = strconv.AppendInt(b, int64(z), 10)
			b = append(b, ')')
			blockName = string(b)
		}
		return nil, "", errors.New("该方块不是容器：" + blockName)
	}
	target := s.acquireTransferTarget(dim, [3]int{x, y, z})
	if target == nil {
		return nil, "", errors.New("无法读取容器：" + blockName)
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
	return lootTable{}, errors.New("未知战利品表：" + id)
}
