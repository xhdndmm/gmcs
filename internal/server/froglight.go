//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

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

// mobTadpoleGrowTicks 是蝌蚪长成青蛙所需的成长 tick（原版 Tadpole.age
// 从 0 累计到 24000、约 20 分钟后 ageUp）。mob.TadpoleAge 使用同样的
// “已成长 tick”语义，测试可直接改写该字段而不必真的推进 24000 tick。
const mobTadpoleGrowTicks = 24000

// pendingTadpoleGrowth 是一只成长完成的蝌蚪。与疣猪兽/僵尸村民转化相同：
// 旧实体在 entityMu 内移除并排队，锁外广播 Destroy 后再生成青蛙。
// 自定义名与朝向随转化保留；青蛙变体由生成时的群系判定（frogVariantAt）。
type pendingTadpoleGrowth struct {
	id      int32
	dim     world.Dimension
	x, y, z float64
	yaw     float32
	pitch   float32
	name    string
	// nameVisible 对应 CustomNameVisible（原版自定义名可见性）。
	nameVisible bool
}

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

type froglightStateTable struct {
	states [3]uint16
	ok     [3]bool
}

var froglightStates = sync.OnceValue(func() froglightStateTable {
	var t froglightStateTable
	for v := uint8(0); v < 3; v++ {
		if st, ok := registry.BlockStateIDs[froglightForVariant(v)]; ok {
			t.states[v] = st
			t.ok[v] = true
		}
	}
	return t
})

func (s *Server) tickFrogEat(frog *mob, drops *[]pendingFroglight, removals *[]int32) {
	if frog.FrogEatCooldown > 0 {
		frog.FrogEatCooldown--
		return
	}
	if s.worldFor(frog.Dim) == nil {
		return
	}
	idx := s.ensureMobQueryIndexLocked()
	var target *mob
	bestSq := 3.0 * 3.0
	if idx != nil {
		for _, other := range idx.frogPrey {
			if other == nil || other == frog || other.Dead || other.Dim != frog.Dim || other.Size != 1 ||
				(other.Kind != mobSlime && other.Kind != mobMagmaCube) || !s.mobQueryStillPresentLocked(other) {
				continue
			}
			dx, dz := other.X-frog.X, other.Z-frog.Z
			distSq := dx*dx + dz*dz
			if distSq <= bestSq {
				bestSq, target = distSq, other
			}
		}
	} else {
		for _, other := range s.mobs {
			if other == nil || other == frog || other.Dead || other.Dim != frog.Dim || other.Size != 1 ||
				(other.Kind != mobSlime && other.Kind != mobMagmaCube) {
				continue
			}
			dx, dz := other.X-frog.X, other.Z-frog.Z
			distSq := dx*dx + dz*dz
			if distSq <= bestSq {
				bestSq, target = distSq, other
			}
		}
	}
	if target == nil {
		return
	}
	variant := frog.FrogVariant
	if variant > frogVariantCold {
		variant = frogVariantTemperate
	}
	ft := froglightStates()
	if !ft.ok[variant] {
		return
	}
	delete(s.mobs, target.ID)
	*removals = append(*removals, target.ID)
	*drops = append(*drops, pendingFroglight{
		dim: frog.Dim, x: int(math.Floor(target.X)), y: int(math.Floor(target.Y)), z: int(math.Floor(target.Z)),
		state: ft.states[variant],
	})
	frog.FrogEatCooldown = 100
}

// applyTadpoleGrowth 把成长完成的蝌蚪替换成青蛙：调用方已广播旧蝌蚪的
// Destroy 包。青蛙在蝌蚪原位置生成，addMobSpawn 会按该位置的群系写入
// FrogVariant（见 frogVariantAt）；原版 Tadpole.ageUp 生成的青蛙固定为
// 成年，因此 configure 覆盖掉 addMob 的随机幼年判定，并恢复朝向与自定义名。
func (s *Server) applyTadpoleGrowth(growth pendingTadpoleGrowth) {
	s.untrackEntityEverywhere(growth.id)
	s.addMobSpawnConfigured(growth.dim, mobFrog, growth.x, growth.y, growth.z, 0, false, func(frog *mob) {
		frog.Yaw = growth.yaw
		frog.Pitch = growth.pitch
		frog.Baby = false
		frog.AgeTicks = 0
		frog.CustomName = growth.name
		frog.CustomNameVisible = growth.nameVisible
	})
}
