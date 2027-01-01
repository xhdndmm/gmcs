//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 命令方块（CommandBlockEntity）的最小完整实现：三种方块均作为红石消费者/
// 计划执行体，保存 Command/SuccessCount/TrackOutput/Powered/Auto 数据，
// 重复型每个 tick 在自动或通电状态执行，脉冲型在通电上升沿执行，连锁型
// 沿命令方块朝向链式执行，并受 maxCommandChainLength 限制。

func commandBlockKind(state uint16) string {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return ""
	}
	switch name {
	case "minecraft:command_block":
		return "impulse"
	case "minecraft:repeating_command_block":
		return "repeating"
	case "minecraft:chain_command_block":
		return "chain"
	}
	return ""
}

func isCommandBlockState(state uint16) bool {
	return commandBlockKind(state) != ""
}

const (
	maxCommandBlockCommandLen     = 32500
	maxCommandBlockChainCap       = 65536
	maxCommandBlockRecursionDepth = 512
)

// refreshCommandBlock 在红石邻居变化时更新 powered 标志；脉冲型在上升沿
// 立即执行，重复型由 tickCommandBlocks 在通电/自动状态持续执行。
func (s *Server) refreshCommandBlock(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil || !isCommandBlockState(state) {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return
	}
	if entity.TypeID == 0 {
		if typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:command_block"); ok {
			entity.TypeID = typeID
		}
	}
	powered := s.bestNeighborSignal(w, pos) > 0
	changed := entity.CommandBlockPowered != powered
	entity.CommandBlockPowered = powered
	if changed {
		_ = w.SetBlockEntity(pos[0], pos[1], pos[2], entity)
	}
	if powered && changed && commandBlockKind(state) == "impulse" {
		budget := s.rules.maxCommandChainLengthLimit()
		if budget > maxCommandBlockChainCap {
			budget = maxCommandBlockChainCap
		}
		s.executeCommandBlockChain(dim, pos, state, entity, map[[3]int]struct{}{}, &budget)
	}
}

// tickCommandBlocks 每 tick 推进重复型命令方块并保持传送门/红石兼容。
func (s *Server) tickCommandBlocks() {
	if s == nil {
		return
	}
	var worldBuf [4]*world.World
	s.worldMu.RLock()
	worlds := worldBuf[:0]
	for _, gameWorld := range s.worlds {
		if gameWorld != nil {
			worlds = append(worlds, gameWorld)
		}
	}
	s.worldMu.RUnlock()
	type entry struct {
		dim    world.Dimension
		pos    [3]int
		state  uint16
		entity world.BlockEntity
	}
	var entries []entry
	for _, gameWorld := range worlds {
		gameWorld.ForEachBlockEntity(func(dim world.Dimension, x, y, z int, entity world.BlockEntity) {
			if _, ok := world.SectionIndex(y); !ok {
				return
			}
			state := gameWorld.BlockAtNoLoad(x, y, z)
			if !isCommandBlockState(state) {
				return
			}
			entries = append(entries, entry{dim: dim, pos: [3]int{x, y, z}, state: state, entity: entity})
		})
	}
	for _, e := range entries {
		w := s.worldFor(e.dim)
		if w == nil {
			continue
		}
		kind := commandBlockKind(e.state)
		if kind == "repeating" {
			powered := s.bestNeighborSignal(w, e.pos) > 0
			if e.entity.CommandBlockPowered != powered {
				e.entity.CommandBlockPowered = powered
				_ = w.SetBlockEntity(e.pos[0], e.pos[1], e.pos[2], e.entity)
			}
			if e.entity.CommandBlockAuto || powered {
				budget := s.rules.maxCommandChainLengthLimit()
				if budget > maxCommandBlockChainCap {
					budget = maxCommandBlockChainCap
				}
				s.executeCommandBlockChain(e.dim, e.pos, e.state, e.entity, map[[3]int]struct{}{}, &budget)
			}
		}
	}
}

func (s *Server) executeCommandBlockChain(dim world.Dimension, pos [3]int, state uint16, entity world.BlockEntity, visited map[[3]int]struct{}, budget *int) {
	if s == nil || budget == nil || *budget <= 0 || !s.rules.commandBlocksWorkEnabled() {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if visited == nil {
		visited = make(map[[3]int]struct{})
	}
	if len(visited) >= maxCommandBlockRecursionDepth {
		return
	}
	if _, seen := visited[pos]; seen {
		return
	}
	visited[pos] = struct{}{}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	commandText := r1202TrimSpaceASCII(entity.Command)
	if len(commandText) > 0 && commandText[0] == '/' {
		commandText = r1202TrimSpaceASCII(commandText[1:])
	}
	success := int32(0)
	if commandText != "" && len(commandText) <= maxCommandBlockCommandLen {
		executor := &session{server: s, name: "CommandBlock", writer: io.Discard, system: true, systemLevel: 2}
		source := commandSource{
			x: float64(pos[0]) + 0.5, y: float64(pos[1]), z: float64(pos[2]) + 0.5, dim: dim,
		}
		result := s.executeCommandWithResult(executor, executor, source, commandText)
		if result.success {
			success = int32(result.result)
			if success < 0 {
				success = 0
			}
		}
	}
	entity.SuccessCount = success
	_ = w.SetBlockEntity(pos[0], pos[1], pos[2], entity)
	*budget--
	// 沿当前命令方块朝向触发相邻的连锁命令方块。
	for _, offset := range neighborOffsets6 {
		nextPos := [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
		if _, ok := world.SectionIndex(nextPos[1]); !ok {
			continue
		}
		nextState := w.BlockAtNoLoad(nextPos[0], nextPos[1], nextPos[2])
		if commandBlockKind(nextState) != "chain" {
			continue
		}
		nextEntity, err := w.BlockEntityAt(nextPos[0], nextPos[1], nextPos[2])
		if err != nil {
			continue
		}
		if nextEntity.TypeID == 0 {
			if typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:command_block"); ok {
				nextEntity.TypeID = typeID
			}
		}
		s.executeCommandBlockChain(dim, nextPos, nextState, nextEntity, visited, budget)
		if *budget <= 0 || len(visited) >= maxCommandBlockRecursionDepth {
			return
		}
	}
}
