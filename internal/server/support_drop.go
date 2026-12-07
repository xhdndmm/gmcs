//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// dropUnsupportedFloorTorches 在方块被移除后检查其上方格的地面火把
// （torch/redstone_torch）。原版通过 canSurvive/neighborChanged 让失去
// 支撑的火把立即消失并掉落自身。这里只覆盖地面火把：墙火把、压力板、
// 铁轨、作物等其余依附方块仍待实现（见 docs/TODO.md）。
func (s *Server) dropUnsupportedFloorTorches(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	aboveY := y + 1
	state := w.BlockAt(x, aboveY, z)
	name, ok := registry.BlockNameByState(state)
	if !ok || (name != "minecraft:torch" && name != "minecraft:redstone_torch") {
		return
	}
	if blockSupportsTorch(w.BlockAt(x, y, z)) {
		return
	}
	if !w.SetBlock(x, aboveY, z, world.AirBlock) {
		return
	}
	s.dropBlockItem(dim, state, x, aboveY, z, item.Empty())
	s.broadcastBlockUpdate(dim, x, aboveY, z, int32(world.AirBlock))
}

// blockSupportsTorch 近似原版 isFaceSturdy(UP)：碰撞形状必须包含覆盖
// 整格顶面的盒（X/Z 0..16、Y2=16）。
func blockSupportsTorch(state uint16) bool {
	for _, box := range registry.BlockStateShape(state) {
		if box.X1 == 0 && box.X2 == 16 && box.Z1 == 0 && box.Z2 == 16 && box.Y2 == 16 {
			return true
		}
	}
	return false
}
