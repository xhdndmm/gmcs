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
//   - 目标被移除，原位置变成青蛙变体对应的蛙明灯
//     （temperate → ochre、warm → pearlescent、cold → verdant）；
//   - 100 tick 冷却。
type pendingFroglight struct {
	dim     world.Dimension
	x, y, z int
	state   uint16
}

// 青蛙变体常量（服务端状态与 entities.json 存档使用）。零值故意对应
// temperate：旧存档缺字段、非青蛙生物都自然回退到最多的 temperate。
// 注意这三个数值不是原版 minecraft:frog_variant 注册表 ID（原版为
// 0 cold、1 temperate、2 warm），将来接入客户端变体元数据时需另做映射。
const (
	frogVariantTemperate uint8 = 0
	frogVariantWarm      uint8 = 1
	frogVariantCold      uint8 = 2
)

// frogVariantForBiome 按原版群系标签判定青蛙变体：命中
// minecraft:spawns_warm_variant_frogs → warm，命中
// minecraft:spawns_cold_variant_frogs → cold，其余群系回退 temperate。
// 这两个标签来自 1.21.11 原版数据（registry/data_generated.go 的 allTags），
// 在原版数据里互斥，因此判定顺序不影响结果；未登记/未知群系 ID（区块未
// 加载、空群系等）不属于任何标签，同样回退 temperate。
func frogVariantForBiome(biomeID int32) uint8 {
	switch {
	case registry.WorldgenBiomeInTag("minecraft:spawns_warm_variant_frogs", biomeID):
		return frogVariantWarm
	case registry.WorldgenBiomeInTag("minecraft:spawns_cold_variant_frogs", biomeID):
		return frogVariantCold
	default:
		return frogVariantTemperate
	}
}

// frogVariantAt 返回指定坐标所在群系对应的青蛙变体（生成青蛙时调用）。
// 维度/区块不可用或群系未知时回退 temperate。
func (s *Server) frogVariantAt(dim world.Dimension, x, z float64) uint8 {
	w := s.worldFor(dim)
	if w == nil {
		return frogVariantTemperate
	}
	biomeID, ok := w.BiomeAt(int(math.Floor(x)), int(math.Floor(z)))
	if !ok {
		return frogVariantTemperate
	}
	return frogVariantForBiome(int32(biomeID))
}

// froglightForVariant 返回青蛙变体吞食后生成的蛙明灯方块名。
func froglightForVariant(variant uint8) string {
	switch variant {
	case frogVariantWarm:
		return "minecraft:pearlescent_froglight"
	case frogVariantCold:
		return "minecraft:verdant_froglight"
	default:
		return "minecraft:ochre_froglight"
	}
}

func (s *Server) tickFrogEat(frog *mob, drops *[]pendingFroglight, removals *[]int32) {
	if frog.FrogEatCooldown > 0 {
		frog.FrogEatCooldown--
		return
	}
	if s.worldFor(frog.Dim) == nil {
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
	state, ok := registry.BlockStateIDs[froglightForVariant(frog.FrogVariant)]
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
