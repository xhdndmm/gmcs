//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 青蛙吞食幼年史莱姆/岩浆怪并生成蛙明灯（原版 Frog.tryEat / FrogEatEntityGoal）：
//   - 目标必须是 Size==1 的史莱姆或岩浆怪，且在青蛙 3 格内；
//   - 目标被移除，原位置变成蛙明灯；gmcs 目前只生成 ochre_froglight，
//     未按青蛙变体区分 pearlescent/verdant（已知限制）；
//   - 100 tick 冷却。
type pendingFroglight struct {
	dim     world.Dimension
	x, y, z int
	state   uint16
}

func (s *Server) tickFrogEat(frog *mob, drops *[]pendingFroglight, removals *[]int32) {
	if frog.FrogEatCooldown > 0 {
		frog.FrogEatCooldown--
		return
	}
	w := s.worldFor(frog.Dim)
	if w == nil {
		return
	}
	var target *mob
	best := 3.0
	for _, other := range s.mobs {
		if other == nil || other == frog || other.Dead || other.Dim != frog.Dim || other.Size != 1 ||
			(other.Kind != mobSlime && other.Kind != mobMagmaCube) {
			continue
		}
		dist := math.Hypot(other.X-frog.X, other.Z-frog.Z)
		if dist <= best {
			best, target = dist, other
		}
	}
	if target == nil {
		return
	}
	stateName := froglightForBiome(w, target.X, target.Z)
	state, ok := registry.BlockStateIDs[stateName]
	if !ok {
		return
	}
	delete(s.mobs, target.ID)
	*removals = append(*removals, target.ID)
	*drops = append(*drops, pendingFroglight{
		dim: frog.Dim, x: int(math.Floor(target.X)), y: int(math.Floor(target.Y)), z: int(math.Floor(target.Z)),
		state: state,
	})
	frog.FrogEatCooldown = 100
}

// froglightForBiome 返回默认蛙明灯；青蛙变体/群系颜色映射尚未实现。
func froglightForBiome(w *world.World, x, z float64) string {
	return "minecraft:ochre_froglight"
}
