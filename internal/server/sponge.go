//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海绵吸水（原版 SpongeBlock.water）：
//   - 放置后从海绵位置按 BFS 扫描曼哈顿距离 ≤ 6 的连通水/含水方块；
//   - 只吸收水源/流动水与 waterlogged 方块中的水，最多 65 格；
//   - 吸收到至少一格时把海绵自身变成 wet_sponge，并广播 block.sponge.absorb。
const (
	spongeAbsorbRadius = 6
	spongeAbsorbLimit  = 65
)

var cachedSpongeAbsorbSoundID = sync.OnceValue(func() cachedStaticID {
	id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.sponge.absorb")
	return cachedStaticID{id: id, ok: ok}
})

const (
	r1907SpongeNotAbsorbable uint16 = 0xFFFF
)

// r1907WaterOrWaterloggedBits caches a flat bitset over all water and waterlogged block states.
// Built once on first use and shared by concrete.go and sugar_cane.go.
var r1907WaterOrWaterloggedBits = sync.OnceValue(func() []uint64 {
	maxState := 0
	for st := uint32(0); st <= 65535; st++ {
		id := uint16(st)
		if isWaterState(id) || registry.IsWaterloggedState(id) {
			maxState = int(st)
		}
	}
	if maxState == 0 {
		return nil
	}
	bits := make([]uint64, (maxState>>6)+1)
	for st := uint32(0); st <= uint32(maxState); st++ {
		id := uint16(st)
		if isWaterState(id) || registry.IsWaterloggedState(id) {
			bits[st>>6] |= uint64(1) << (st & 63)
		}
	}
	return bits
})

func r1907IsWaterOrWaterlogged(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	bits := r1907WaterOrWaterloggedBits()
	idx := int(state >> 6)
	if idx >= len(bits) {
		return false
	}
	return bits[idx]&(uint64(1)<<(state&63)) != 0
}

// r1907SpongeAbsorbTable caches the post-absorption block state for every water/waterlogged state.
// Value r1907SpongeNotAbsorbable means non-absorbable; world.AirBlock means water; any other value
// is the precomputed dried state for a waterlogged block (avoiding BlockStateWaterloggedPair binary search).
var r1907SpongeAbsorbTable = sync.OnceValue(func() []uint16 {
	maxState := 0
	for st := uint32(0); st <= 65535; st++ {
		id := uint16(st)
		if isWaterState(id) || registry.IsWaterloggedState(id) {
			maxState = int(st)
		}
	}
	if maxState == 0 {
		return nil
	}
	table := make([]uint16, maxState+1)
	for i := range table {
		table[i] = r1907SpongeNotAbsorbable
	}
	for st := uint32(0); st <= uint32(maxState); st++ {
		id := uint16(st)
		if isWaterState(id) {
			table[id] = world.AirBlock
			continue
		}
		if registry.IsWaterloggedState(id) {
			if dry, ok := registry.WaterloggedState(id, false); ok {
				table[id] = dry
			}
		}
	}
	return table
})

type spongeBFSNode struct {
	x    int
	y    int
	z    int
	dist int
}

type r1907SpongeBFSNode struct {
	dx, dy, dz int8
	dist       uint8
}

// absorbSpongeWater 从海绵位置按 BFS 吸收周围连通的水，返回吸收的方块数。
// 调用方负责在实际放置海绵后调用，并在返回值 > 0 时把海绵替换为湿海绵。
func (s *Server) absorbSpongeWater(dim world.Dimension, w *world.World, x, y, z int) int {
	if s == nil || w == nil {
		return 0
	}
	const maxY = world.WorldMinY + world.WorldHeight
	if y < world.WorldMinY || y >= maxY {
		return 0
	}
	absorbTable := r1907SpongeAbsorbTable()
	tableLen := len(absorbTable)
	var queue [spongeAbsorbLimit + 1]r1907SpongeBFSNode
	queue[0] = r1907SpongeBFSNode{}
	head, tail := 0, 1
	absorbed := 0
	for head < tail && absorbed < spongeAbsorbLimit {
		cur := queue[head]
		head++
		if cur.dist >= spongeAbsorbRadius {
			continue
		}
		ndist := cur.dist + 1
		cx, cy, cz := x+int(cur.dx), y+int(cur.dy), z+int(cur.dz)
		for _, d := range neighborOffsets6 {
			if absorbed >= spongeAbsorbLimit {
				break
			}
			bx, by, bz := cx+d[0], cy+d[1], cz+d[2]
			if by < world.WorldMinY || by >= maxY {
				continue
			}
			state := w.BlockAtNoLoad(bx, by, bz)
			if state == world.AirBlock || int(state) >= tableLen {
				continue
			}
			next := absorbTable[state]
			if next == r1907SpongeNotAbsorbable {
				continue
			}
			if !w.SetBlock(bx, by, bz, next) {
				continue
			}
			s.broadcastBlockUpdate(dim, bx, by, bz, int32(next))
			absorbed++
			if ndist < spongeAbsorbRadius && tail < len(queue) {
				queue[tail] = r1907SpongeBFSNode{
					dx:   cur.dx + int8(d[0]),
					dy:   cur.dy + int8(d[1]),
					dz:   cur.dz + int8(d[2]),
					dist: ndist,
				}
				tail++
			}
		}
	}
	if absorbed > 0 {
		if sound := cachedSpongeAbsorbSoundID(); sound.ok {
			s.writeToNearbyPlayers(protocol.EncodeSoundEffect(sound.id, protocol.SoundCategoryBlock,
				float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, 0),
				dim, float64(x)+0.5, float64(z)+0.5, nil)
		}
	}
	return absorbed
}
