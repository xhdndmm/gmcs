//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strings"
	"sync"
)

// 巨型蘑菇与暖水海洋珊瑚。它们不是 placed_feature 的直接配置，而是
// 通过 mushroom_island_vegetation / warm_ocean_vegetation 的 selector
// 内嵌 anonymous configured feature 引用；此前这些内嵌类型未注册运行时而
// 被静默跳过，导致蘑菇岛和暖水海洋缺少标志性方块。

type hugeMushroomConfiguration struct {
	capState      SurfaceBlock
	stemState     SurfaceBlock
	foliageRadius int
}

func parseHugeMushroomConfiguration(raw json.RawMessage) (*hugeMushroomConfiguration, error) {
	var encoded struct {
		CapProvider struct {
			State json.RawMessage `json:"state"`
		} `json:"cap_provider"`
		StemProvider struct {
			State json.RawMessage `json:"state"`
		} `json:"stem_provider"`
		FoliageRadius int `json:"foliage_radius"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	capState, err := parseFeatureSurfaceBlock(encoded.CapProvider.State)
	if err != nil {
		return nil, err
	}
	stemState, err := parseFeatureSurfaceBlock(encoded.StemProvider.State)
	if err != nil {
		return nil, err
	}
	return &hugeMushroomConfiguration{capState: capState, stemState: stemState, foliageRadius: encoded.FoliageRadius}, nil
}

func (r *Router) placeHugeMushroom(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, kind string, raw json.RawMessage, x, y, z int) {
	config, err := parseHugeMushroomConfiguration(raw)
	if err != nil || config.foliageRadius <= 0 {
		return
	}
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	entries := blockInternSnap.Load().entries
	// 原版 HugeMushroomFeature 通过 WorldGenRegion 读写，可跨区块写入蘑菇帽。
	// 这里用 featureWorld（3×3 邻域 + overlay/capture），避免边缘蘑菇帽被当前
	// 区块边界裁掉一半。
	if !world.InRange(x, y, z) || !r1802BlockEntrySafe(&entries, world.BlockIDAt(x, y, z)).isAir {
		return
	}
	switch r1802BlockEntrySafe(&entries, world.BlockIDAt(x, y-1, z)).block.Name {
	case "minecraft:grass_block", "minecraft:dirt", "minecraft:coarse_dirt",
		"minecraft:mycelium", "minecraft:podzol", "minecraft:moss_block",
		"minecraft:rooted_dirt", "minecraft:mud", "minecraft:stone":
	default:
		return
	}
	isRed := strings.Contains(kind, "red")
	height := 4 + random.nextIntBounded(3)
	if isRed {
		height = 3 + random.nextIntBounded(3)
	}
	// HugeMushroomFeature.isValidPosition 要求整个树干列都是空气；
	// 否则建筑/洞穴顶会被蘑菇茎直接覆盖。
	for dy := 0; dy < height; dy++ {
		if !world.InRange(x, y+dy, z) || !r1802BlockEntrySafe(&entries, world.BlockIDAt(x, y+dy, z)).isAir {
			return
		}
	}
	stemID := internBlock(config.stemState)
	capID := internBlock(config.capState)
	for dy := 0; dy < height; dy++ {
		world.SetBlockID(x, y+dy, z, stemID)
	}
	capY := y + height - 1
	radius := config.foliageRadius
	if isRed {
		radius = 2
	}
	// 原版蘑菇帽是下宽上窄的圆顶；brown 的最下一层更大，red 更接近半球。
	for layer := 0; layer <= 2; layer++ {
		layerRadius := radius - layer
		if layerRadius < 0 {
			continue
		}
		cy := capY + layer
		for dx := -layerRadius; dx <= layerRadius; dx++ {
			for dz := -layerRadius; dz <= layerRadius; dz++ {
				if layerRadius > 0 && absInt(dx) == layerRadius && absInt(dz) == layerRadius {
					// 去掉最外圈四角，形成蘑菇帽而不是方盒。
					continue
				}
				px, pz := x+dx, z+dz
				if !world.InRange(px, cy, pz) {
					continue
				}
				current := r1802BlockEntrySafe(&entries, world.BlockIDAt(px, cy, pz))
				if current.isAir || current.hasFluid || current.block.Name == "minecraft:short_grass" ||
					current.block.Name == "minecraft:fern" {
					world.SetBlockID(px, cy, pz, capID)
				}
			}
		}
	}
	if config.foliageRadius > 0 && world.InRange(x, capY+3, z) {
		world.SetBlockID(x, capY+3, z, capID)
	}
}

type coralVariant struct {
	block SurfaceBlock
	fan   SurfaceBlock
}

var coralVariants = [5]coralVariant{
	{
		block: SurfaceBlock{Name: "minecraft:tube_coral_block"},
		fan:   SurfaceBlock{Name: "minecraft:tube_coral_fan", Properties: map[string]string{"waterlogged": "true"}},
	},
	{
		block: SurfaceBlock{Name: "minecraft:brain_coral_block"},
		fan:   SurfaceBlock{Name: "minecraft:brain_coral_fan", Properties: map[string]string{"waterlogged": "true"}},
	},
	{
		block: SurfaceBlock{Name: "minecraft:bubble_coral_block"},
		fan:   SurfaceBlock{Name: "minecraft:bubble_coral_fan", Properties: map[string]string{"waterlogged": "true"}},
	},
	{
		block: SurfaceBlock{Name: "minecraft:fire_coral_block"},
		fan:   SurfaceBlock{Name: "minecraft:fire_coral_fan", Properties: map[string]string{"waterlogged": "true"}},
	},
	{
		block: SurfaceBlock{Name: "minecraft:horn_coral_block"},
		fan:   SurfaceBlock{Name: "minecraft:horn_coral_fan", Properties: map[string]string{"waterlogged": "true"}},
	},
}

var (
	r1802CoralIDsOnce  sync.Once
	r1802CoralBlockIDs [5]uint16
	r1802CoralFanIDs   [5]uint16
)

func r1802InitCoralIDs() {
	r1802CoralIDsOnce.Do(func() {
		for i := range coralVariants {
			r1802CoralBlockIDs[i] = internBlock(coralVariants[i].block)
			r1802CoralFanIDs[i] = internBlock(coralVariants[i].fan)
		}
	})
}

func (r *Router) placeCoral(chunk *GeneratedChunk, random *legacyRandom, kind string, x, y, z int) {
	if !chunk.InRange(x, y, z) {
		return
	}
	entries := blockInternSnap.Load().entries
	if !r1802BlockEntrySafe(&entries, chunk.BlockIDAt(x, y, z)).isWater {
		return
	}
	below := r1802BlockEntrySafe(&entries, chunk.BlockIDAt(x, y-1, z))
	if below.isAir || below.hasFluid {
		return
	}
	r1802InitCoralIDs()
	variantIdx := random.nextIntBounded(len(coralVariants))
	blockID := r1802CoralBlockIDs[variantIdx]
	fanID := r1802CoralFanIDs[variantIdx]

	placeFan := func(px, py, pz int) {
		if chunk.InRange(px, py, pz) && r1802BlockEntrySafe(&entries, chunk.BlockIDAt(px, py, pz)).isWater {
			chunk.SetBlockID(px, py, pz, fanID)
		}
	}
	placeBlock := func(px, py, pz int) bool {
		// CoralFeature.setBlock 只在目标格仍是水时写入；珊瑚不能长到
		// 水面以上的空气里，否则浅海珊瑚树会留下悬空方块。
		if chunk.InRange(px, py, pz) && r1802BlockEntrySafe(&entries, chunk.BlockIDAt(px, py, pz)).isWater {
			chunk.SetBlockID(px, py, pz, blockID)
			return true
		}
		return false
	}

	switch kind {
	case "minecraft:coral_tree":
		height := 1 + random.nextIntBounded(3)
		for dy := 0; dy < height; dy++ {
			if !placeBlock(x, y+dy, z) {
				break
			}
		}
		// 顶部向随机水平方向伸出一段，附一个珊瑚扇。
		dx, dz := 0, 0
		if random.nextBoolean() {
			dx = 1 - random.nextIntBounded(2)*2
		} else {
			dz = 1 - random.nextIntBounded(2)*2
		}
		for step := 1; step <= 2; step++ {
			placeBlock(x+dx*step, y+height-1+step/2, z+dz*step)
		}
		placeFan(x+dx*3, y+height, z+dz*3)
		placeFan(x-dx, y+height-1, z-dz)
	case "minecraft:coral_claw":
		arms := 2 + random.nextIntBounded(3)
		for i := 0; i < arms; i++ {
			dx := random.nextIntBounded(3) - 1
			dz := random.nextIntBounded(3) - 1
			h := 1 + random.nextIntBounded(3)
			for dy := 0; dy < h; dy++ {
				placeBlock(x+dx, y+dy, z+dz)
			}
			placeFan(x+dx, y+h, z+dz)
		}
	case "minecraft:coral_mushroom":
		radius := 1 + random.nextIntBounded(2)
		placeBlock(x, y, z)
		for dy := 1; dy <= 2; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					if absInt(dx)+absInt(dz) <= radius+1 {
						placeBlock(x+dx, y+dy, z+dz)
					}
				}
			}
		}
		placeFan(x+radius, y+2, z)
		placeFan(x-radius, y+2, z)
	}
}
