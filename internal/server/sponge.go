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

type spongeBFSNode struct {
	x    int
	y    int
	z    int
	dist int
}

// absorbSpongeWater 从海绵位置按 BFS 吸收周围连通的水，返回吸收的方块数。
// 调用方负责在实际放置海绵后调用，并在返回值 > 0 时把海绵替换为湿海绵。
func (s *Server) absorbSpongeWater(dim world.Dimension, w *world.World, x, y, z int) int {
	if s == nil || w == nil {
		return 0
	}
	if _, ok := world.SectionIndex(y); !ok {
		return 0
	}
	var queue [spongeAbsorbLimit + 1]spongeBFSNode
	queue[0] = spongeBFSNode{x: x, y: y, z: z, dist: 0}
	head, tail := 0, 1
	absorbed := 0
	for head < tail && absorbed < spongeAbsorbLimit {
		cur := queue[head]
		head++
		if cur.dist >= spongeAbsorbRadius {
			continue
		}
		ndist := cur.dist + 1
		for _, d := range neighborOffsets6 {
			if absorbed >= spongeAbsorbLimit {
				break
			}
			bx, by, bz := cur.x+d[0], cur.y+d[1], cur.z+d[2]
			if _, ok := world.SectionIndex(by); !ok {
				continue
			}
			state := w.BlockAtNoLoad(bx, by, bz)
			if state == world.AirBlock {
				continue
			}
			next := world.AirBlock
			switch {
			case isWaterState(state):
			case registry.IsWaterloggedState(state):
				dry, ok := registry.WaterloggedState(state, false)
				if !ok {
					continue
				}
				next = dry
			default:
				continue
			}
			if !w.SetBlock(bx, by, bz, next) {
				continue
			}
			s.broadcastBlockUpdate(dim, bx, by, bz, int32(next))
			absorbed++
			if ndist < spongeAbsorbRadius && tail < len(queue) {
				queue[tail] = spongeBFSNode{x: bx, y: by, z: bz, dist: ndist}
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
