//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"sync"
	"sync/atomic"

	"gmcs/internal/registry"
)

// 常用无属性方块的固定 ID（与 globalBlockTable 初始表严格对应）。
// blockIDAir 必须为 0：新分配/复用的 []uint16 经 clear() 清零即全空气。
const (
	blockIDAir uint16 = iota
	blockIDStone
	blockIDWater
	blockIDLava
	blockIDDeepslate
	blockIDBedrock
	blockIDDirt
	blockIDGrassBlock
	blockIDCaveAir
	blockIDVoidAir
	blockIDNetherrack
	blockIDEndStone
	blockIDSand
	blockIDGravel
	blockIDWaterLevel0
)

type internedBlock struct {
	block      SurfaceBlock
	isAir      bool
	isWater    bool
	isLava     bool
	hasFluid   bool
	oceanFloor bool
}

type blockInternSnapshot struct {
	entries []internedBlock
	byName  map[string]uint16
	byHash  map[uint64][]uint16
	byExact map[string]uint16
}

var (
	blockInternMu   sync.Mutex
	blockInternSnap atomic.Pointer[blockInternSnapshot]
)

func init() {
	initial := []SurfaceBlock{
		blockIDAir:         {Name: "minecraft:air"},
		blockIDStone:       {Name: "minecraft:stone"},
		blockIDWater:       {Name: "minecraft:water"},
		blockIDLava:        {Name: "minecraft:lava"},
		blockIDDeepslate:   {Name: "minecraft:deepslate"},
		blockIDBedrock:     {Name: "minecraft:bedrock"},
		blockIDDirt:        {Name: "minecraft:dirt"},
		blockIDGrassBlock:  {Name: "minecraft:grass_block"},
		blockIDCaveAir:     {Name: "minecraft:cave_air"},
		blockIDVoidAir:     {Name: "minecraft:void_air"},
		blockIDNetherrack:  {Name: "minecraft:netherrack"},
		blockIDEndStone:    {Name: "minecraft:end_stone"},
		blockIDSand:        {Name: "minecraft:sand"},
		blockIDGravel:      {Name: "minecraft:gravel"},
		blockIDWaterLevel0: {Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
	}
	snap := &blockInternSnapshot{
		entries: make([]internedBlock, len(initial)),
		byName:  make(map[string]uint16, 256),
		byHash:  make(map[uint64][]uint16, 256),
		byExact: make(map[string]uint16, 256),
	}
	for i, b := range initial {
		id := uint16(i)
		snap.entries[i] = makeInternedBlock(b)
		if len(b.Properties) == 0 {
			snap.byName[b.Name] = id
		} else {
			h := blockPaletteHash(b)
			snap.byHash[h] = append(snap.byHash[h], id)
			snap.byExact[compactBlockKey(b)] = id
		}
	}
	blockInternSnap.Store(snap)
}

func makeInternedBlock(b SurfaceBlock) internedBlock {
	var props map[string]string
	if len(b.Properties) > 0 {
		props = make(map[string]string, len(b.Properties))
		for k, v := range b.Properties {
			props[k] = v
		}
	}
	cloned := SurfaceBlock{Name: b.Name, Properties: props}
	isAir := cloned.IsAir()
	isWater := cloned.Name == "minecraft:water"
	isLava := cloned.Name == "minecraft:lava"
	// OCEAN_FLOOR_WG 使用官方 BlockStateBase::blocksMotion 谓词（不是简单
	// 的“非空气非流体”）；在方块 intern 时缓存，供 SetBlock/高度图更新复用。
	oceanFloor := false
	if !isAir && !isWater && !isLava {
		if state, ok := blockStateIDForPredicate(cloned); ok {
			oceanFloor = registry.BlockStateBlocksMotion(state)
		} else {
			oceanFloor = true
		}
	}
	return internedBlock{
		block:      cloned,
		isAir:      isAir,
		isWater:    isWater,
		isLava:     isLava,
		hasFluid:   isWater || isLava,
		oceanFloor: oceanFloor,
	}
}

// internBlock 把 SurfaceBlock 映射为全局不可变的 uint16 编号。
// 热路径（常见无属性方块与 water[level=0]）走常量分支，零锁零查表；
// 其余已见过方块走无锁原子快照查表，仅首次遇到新状态时加锁写时复制。
func internBlock(b SurfaceBlock) uint16 {
	if len(b.Properties) == 0 {
		switch b.Name {
		case "minecraft:air", "":
			return blockIDAir
		case "minecraft:stone":
			return blockIDStone
		case "minecraft:water":
			return blockIDWater
		case "minecraft:lava":
			return blockIDLava
		case "minecraft:deepslate":
			return blockIDDeepslate
		case "minecraft:bedrock":
			return blockIDBedrock
		case "minecraft:dirt":
			return blockIDDirt
		case "minecraft:grass_block":
			return blockIDGrassBlock
		case "minecraft:cave_air":
			return blockIDCaveAir
		case "minecraft:void_air":
			return blockIDVoidAir
		case "minecraft:netherrack":
			return blockIDNetherrack
		case "minecraft:end_stone":
			return blockIDEndStone
		case "minecraft:sand":
			return blockIDSand
		case "minecraft:gravel":
			return blockIDGravel
		}
		snap := blockInternSnap.Load()
		if id, ok := snap.byName[b.Name]; ok {
			return id
		}
		return internBlockSlow(b)
	}
	if len(b.Properties) == 1 && b.Name == "minecraft:water" && b.Properties["level"] == "0" {
		return blockIDWaterLevel0
	}
	h := blockPaletteHash(b)
	snap := blockInternSnap.Load()
	if ids, ok := snap.byHash[h]; ok {
		for _, id := range ids {
			if snap.entries[id].block.Equal(b) {
				return id
			}
		}
	}
	return internBlockSlowExact(b, h)
}

func appendInternedEntry(old []internedBlock, entry internedBlock) ([]internedBlock, uint16) {
	id := uint16(len(old))
	if cap(old) > len(old) {
		entries := old[:len(old)+1]
		entries[id] = entry
		return entries, id
	}
	newCap := len(old) * 2
	if newCap < 256 {
		newCap = 256
	}
	if newCap > 1<<16 {
		newCap = 1 << 16
	}
	entries := make([]internedBlock, len(old)+1, newCap)
	copy(entries, old)
	entries[id] = entry
	return entries, id
}

func internBlockSlow(b SurfaceBlock) uint16 {
	blockInternMu.Lock()
	defer blockInternMu.Unlock()
	old := blockInternSnap.Load()
	if id, ok := old.byName[b.Name]; ok {
		return id
	}
	if len(old.entries) >= 1<<16 {
		return blockIDAir
	}
	entries, id := appendInternedEntry(old.entries, makeInternedBlock(b))
	byName := make(map[string]uint16, len(old.byName)+1)
	for k, v := range old.byName {
		byName[k] = v
	}
	byName[b.Name] = id
	blockInternSnap.Store(&blockInternSnapshot{
		entries: entries,
		byName:  byName,
		byHash:  old.byHash,
		byExact: old.byExact,
	})
	return id
}

func internBlockSlowExact(b SurfaceBlock, h uint64) uint16 {
	exact := compactBlockKey(b)
	blockInternMu.Lock()
	defer blockInternMu.Unlock()
	old := blockInternSnap.Load()
	if id, ok := old.byExact[exact]; ok {
		return id
	}
	if len(old.entries) >= 1<<16 {
		if id, ok := old.byName[b.Name]; ok {
			return id
		}
		return blockIDAir
	}
	entries, id := appendInternedEntry(old.entries, makeInternedBlock(b))
	byHash := make(map[uint64][]uint16, len(old.byHash)+1)
	for k, v := range old.byHash {
		byHash[k] = v
	}
	bucket := append([]uint16(nil), byHash[h]...)
	byHash[h] = append(bucket, id)
	byExact := make(map[string]uint16, len(old.byExact)+1)
	for k, v := range old.byExact {
		byExact[k] = v
	}
	byExact[exact] = id
	blockInternSnap.Store(&blockInternSnapshot{
		entries: entries,
		byName:  old.byName,
		byHash:  byHash,
		byExact: byExact,
	})
	return id
}

func blockEntryByID(id uint16) internedBlock {
	snap := blockInternSnap.Load()
	if snap == nil || len(snap.entries) == 0 {
		return internedBlock{block: SurfaceBlock{Name: "minecraft:air"}, isAir: true}
	}
	if int(id) >= len(snap.entries) {
		return snap.entries[blockIDAir]
	}
	return snap.entries[id]
}

// SurfaceBlockByID 根据内部方块状态 ID 返回对应的 SurfaceBlock（供接线层做 ID→状态缓存）。
func SurfaceBlockByID(id uint16) SurfaceBlock {
	snap := blockInternSnap.Load()
	if snap == nil || int(id) >= len(snap.entries) {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	return snap.entries[id].block
}
