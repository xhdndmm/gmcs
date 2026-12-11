//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海绵吸水（原版 SpongeBlock.water）：
//   - 放置后扫描 7×7×7（半径 6）范围；
//   - 只吸收水源/流动水与 waterlogged 方块中的水，最多 65 格；
//   - 吸收到至少一格时把海绵自身变成 wet_sponge，并广播 block.sponge.absorb。
//
// 近似：原版按“先近后远”的层叠顺序吸收并有更精细的 65 格边界；这里用
// 确定性坐标遍历 + 65 格上限，方块选择顺序不影响可观察的“水被吸走”结果。
const (
	spongeAbsorbRadius = 6
	spongeAbsorbLimit  = 65
)

// absorbSpongeWater 从海绵位置吸收周围的水，返回吸收的方块数。调用方负责
// 在实际放置海绵后调用，并在返回值 > 0 时把海绵替换为湿海绵。
func (s *Server) absorbSpongeWater(dim world.Dimension, w *world.World, x, y, z int) int {
	if w == nil {
		return 0
	}
	absorbed := 0
	for dx := -spongeAbsorbRadius; dx <= spongeAbsorbRadius && absorbed < spongeAbsorbLimit; dx++ {
		for dy := -spongeAbsorbRadius; dy <= spongeAbsorbRadius && absorbed < spongeAbsorbLimit; dy++ {
			for dz := -spongeAbsorbRadius; dz <= spongeAbsorbRadius && absorbed < spongeAbsorbLimit; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				bx, by, bz := x+dx, y+dy, z+dz
				if _, ok := world.SectionIndex(by); !ok {
					continue
				}
				state := w.BlockAtNoLoad(bx, by, bz)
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
			}
		}
	}
	if absorbed > 0 {
		if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.sponge.absorb"); ok {
			s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
				float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, 0),
				dim, float64(x)+0.5, float64(z)+0.5, nil)
		}
	}
	return absorbed
}

// spongeIsWaterloggedAt 报告方块是否含水（水源/流动水/waterlogged）；保留为
// 小工具以便测试和后续方块交互复用。
func spongeIsWaterloggedAt(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	state := w.BlockAtNoLoad(x, y, z)
	return isWaterState(state) || registry.IsWaterloggedState(state)
}
