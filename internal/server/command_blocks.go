//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"strings"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 命令方块（CommandBlockEntity）的最小完整实现：三种方块均作为红石消费者/
// 计划执行体，保存 Command/SuccessCount/TrackOutput/Powered/Auto 数据，
// 重复型每个 tick 在自动或通电状态执行，脉冲型在通电上升沿执行，连锁型
// 沿命令方块朝向链式执行，并受 maxCommandChainLength 限制。

type r1909CommandBlockEntry struct {
	dim    world.Dimension
	pos    [3]int
	state  uint16
	kind   string
	entity world.BlockEntity
}

var (
	r1909CommandBlockKinds = sync.OnceValue(func() map[uint16]string {
		table := make(map[uint16]string, 36)
		defs := [3]struct {
			name string
			kind string
		}{
			{"minecraft:command_block", "impulse"},
			{"minecraft:repeating_command_block", "repeating"},
			{"minecraft:chain_command_block", "chain"},
		}
		for _, def := range defs {
			if base, err := registry.BlockStateID(def.name); err == nil {
				if r, ok := registry.BlockStateRangeOf(base); ok {
					for s := r.Start; s <= r.End; s++ {
						table[s] = def.kind
					}
				} else {
					table[base] = def.kind
				}
			}
		}
		return table
	})

	r1909CommandBlockTypeID = sync.OnceValue(func() int32 {
		typeID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:command_block")
		return typeID
	})

	r1909CommandBlockEntryPool = sync.Pool{
		New: func() any {
			buf := make([]r1909CommandBlockEntry, 0, 16)
			return &buf
		},
	}

	r1909CommandBlockVisitedPool = sync.Pool{
		New: func() any {
			return make(map[[3]int]struct{}, 16)
		},
	}
)

func commandBlockKind(state uint16) string {
	return r1909CommandBlockKinds()[state]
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
	if s == nil || w == nil {
		return
	}
	kind := commandBlockKind(state)
	if kind == "" {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if !w.ChunkLoaded(pos[0], pos[2]) {
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return
	}
	if entity.TypeID == 0 {
		if typeID := r1909CommandBlockTypeID(); typeID != 0 {
			entity.TypeID = typeID
		}
	}
	powered := s.bestNeighborSignal(w, pos) > 0
	changed := entity.CommandBlockPowered != powered
	entity.CommandBlockPowered = powered
	if changed {
		_ = w.SetBlockEntity(pos[0], pos[1], pos[2], entity)
	}
	if powered && changed && kind == "impulse" {
		budget := s.rules.maxCommandChainLengthLimit()
		if budget > maxCommandBlockChainCap {
			budget = maxCommandBlockChainCap
		}
		visited := r1909CommandBlockVisitedPool.Get().(map[[3]int]struct{})
		s.executeCommandBlockChain(dim, pos, state, entity, visited, &budget)
		clear(visited)
		r1909CommandBlockVisitedPool.Put(visited)
	}
}

// tickCommandBlocks 每 tick 推进重复型命令方块并保持传送门/红石兼容。
func (s *Server) tickCommandBlocks() {
	if s == nil || !s.rules.commandBlocksWorkEnabled() {
		return
	}
	var worldBuf [4]*world.World
	worlds := worldBuf[:0]
	if cache := s.worldsCache.Load(); cache != nil {
		for _, gameWorld := range cache {
			if gameWorld != nil {
				worlds = append(worlds, gameWorld)
			}
		}
	} else {
		s.worldMu.RLock()
		if len(s.worlds) > len(worldBuf) {
			worlds = make([]*world.World, 0, len(s.worlds))
		}
		for _, gameWorld := range s.worlds {
			if gameWorld != nil {
				worlds = append(worlds, gameWorld)
			}
		}
		s.worldMu.RUnlock()
	}
	if len(worlds) == 0 {
		return
	}
	kinds := r1909CommandBlockKinds()
	entriesPtr := r1909CommandBlockEntryPool.Get().(*[]r1909CommandBlockEntry)
	entries := (*entriesPtr)[:0]
	for _, gameWorld := range worlds {
		gameWorld.ForEachBlockEntity(func(dim world.Dimension, x, y, z int, entity world.BlockEntity) {
			if _, ok := world.SectionIndex(y); !ok {
				return
			}
			state := gameWorld.BlockAtNoLoad(x, y, z)
			kind := kinds[state]
			if kind != "repeating" {
				return
			}
			entries = append(entries, r1909CommandBlockEntry{dim: dim, pos: [3]int{x, y, z}, state: state, kind: kind, entity: entity})
		})
	}
	if len(entries) > 0 {
		visited := r1909CommandBlockVisitedPool.Get().(map[[3]int]struct{})
		for _, e := range entries {
			w := s.worldFor(e.dim)
			if w == nil {
				continue
			}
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
				clear(visited)
				s.executeCommandBlockChain(e.dim, e.pos, e.state, e.entity, visited, &budget)
			}
		}
		clear(visited)
		r1909CommandBlockVisitedPool.Put(visited)
	}
	clear(entries)
	*entriesPtr = entries[:0]
	r1909CommandBlockEntryPool.Put(entriesPtr)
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
	if commandText != "" && len(commandText) <= maxCommandBlockCommandLen && !strings.ContainsAny(commandText, "\r\n\x00") {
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
	kinds := r1909CommandBlockKinds()
	typeID := r1909CommandBlockTypeID()
	// 沿当前命令方块朝向触发相邻的连锁命令方块。
	for _, offset := range neighborOffsets6 {
		nextPos := [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
		if _, ok := world.SectionIndex(nextPos[1]); !ok {
			continue
		}
		nextState := w.BlockAtNoLoad(nextPos[0], nextPos[1], nextPos[2])
		if kinds[nextState] != "chain" {
			continue
		}
		nextEntity, err := w.BlockEntityAt(nextPos[0], nextPos[1], nextPos[2])
		if err != nil {
			continue
		}
		if nextEntity.TypeID == 0 && typeID != 0 {
			nextEntity.TypeID = typeID
		}
		s.executeCommandBlockChain(dim, nextPos, nextState, nextEntity, visited, budget)
		if *budget <= 0 || len(visited) >= maxCommandBlockRecursionDepth {
			return
		}
	}
}
