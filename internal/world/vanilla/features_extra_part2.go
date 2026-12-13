//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"strings"

	"gmcs/internal/registry"
)

func (r *Router) placeTwistingVines(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		SpreadWidth  int `json:"spread_width"`
		SpreadHeight int `json:"spread_height"`
		MaxHeight    int `json:"max_height"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	for dx := -encoded.SpreadWidth; dx <= encoded.SpreadWidth; dx++ {
		for dz := -encoded.SpreadWidth; dz <= encoded.SpreadWidth; dz++ {
			for dy := -encoded.SpreadHeight; dy <= encoded.SpreadHeight; dy++ {
				px, py, pz := x+dx, y+dy, z+dz
				if !chunk.InRange(px, py, pz) || !chunk.BlockAt(px, py, pz).IsAir() {
					continue
				}
				if !chunk.BlockAt(px, py-1, pz).IsAir() && chunk.BlockAt(px, py-1, pz).Name != "minecraft:nether_wart_block" {
					continue
				}
				if random.nextIntBounded(6) != 0 {
					continue
				}
				height := random.nextIntBounded(encoded.MaxHeight) + 1
				r.placeVineColumn(chunk, random, px, py, pz, height, "minecraft:twisting_vines_plant", "minecraft:twisting_vines", 1)
			}
		}
	}
}

func (r *Router) placeWeepingVines(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	height := random.nextIntBounded(8) + 1
	for h := 0; h < height; h++ {
		if !chunk.InRange(x, y-h, z) || !chunk.BlockAt(x, y-h, z).IsAir() {
			break
		}
		name := "minecraft:weeping_vines_plant"
		if h == height-1 {
			name = "minecraft:weeping_vines"
		}
		chunk.SetBlock(x, y-h, z, SurfaceBlock{Name: name})
	}
}

func (r *Router) placeVineColumn(chunk *GeneratedChunk, random *legacyRandom, x, y, z, height int, plant, tip string, direction int) {
	for h := 0; h < height; h++ {
		py := y + h*direction
		if !chunk.InRange(x, py, z) || !chunk.BlockAt(x, py, z).IsAir() {
			break
		}
		name := plant
		if h == height-1 {
			name = tip
		}
		chunk.SetBlock(x, py, z, SurfaceBlock{Name: name})
	}
}

func (r *Router) placeChorusPlant(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	if !strings.HasPrefix(chunk.BlockAt(x, y-1, z).Name, "minecraft:") {
		return
	}
	height := random.nextIntBounded(8) + 1
	for h := 0; h < height; h++ {
		if !chunk.InRange(x, y+h, z) {
			break
		}
		chunk.SetBlock(x, y+h, z, SurfaceBlock{Name: "minecraft:chorus_plant"})
	}
	top := y + height
	radius := random.nextIntBounded(3)
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if dx*dx+dz*dz > radius*radius {
				continue
			}
			if chunk.InRange(x+dx, top, z+dz) && chunk.BlockAt(x+dx, top, z+dz).IsAir() {
				chunk.SetBlock(x+dx, top, z+dz, SurfaceBlock{Name: "minecraft:chorus_plant"})
			}
		}
	}
	if chunk.InRange(x, top+1, z) && chunk.BlockAt(x, top+1, z).IsAir() {
		chunk.SetBlock(x, top+1, z, SurfaceBlock{Name: "minecraft:chorus_flower"})
	}
}

func (r *Router) placeEndIsland(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	if y < 1 {
		return
	}
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if dx*dx+dz*dz > 4 {
				continue
			}
			if chunk.InRange(x+dx, y, z+dz) {
				chunk.SetBlock(x+dx, y, z+dz, SurfaceBlock{Name: "minecraft:end_stone"})
			}
		}
	}
}

func (r *Router) placeEndPlatform(chunk *GeneratedChunk, x, y, z int) {
	// 原版 EndPlatformFeature：以 fixed_placement 的 y 为原点，
	// dy=-1 放黑曜石，dy=0..2 清空空气。
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := -1; dy <= 2; dy++ {
				if !chunk.InRange(x+dx, y+dy, z+dz) {
					continue
				}
				name := "minecraft:air"
				if dy == -1 {
					name = "minecraft:obsidian"
				}
				chunk.SetBlock(x+dx, y+dy, z+dz, SurfaceBlock{Name: name})
			}
		}
	}
}

func (r *Router) placeEndSpike(chunk *GeneratedChunk, raw json.RawMessage, x, y, z int) {
	// 原版 EndSpikeFeature：config.spikes 非空时使用配置的柱子；为空时
	// 回退到 SpikeFeature.getSpikesForLevel(level)，由世界种子决定 10 根
	// 黑曜石柱。之前按固定 10 格生成会在每个区块的起点制造一根假柱子。
	var encoded struct {
		Spikes []struct {
			CenterX int  `json:"centerX"`
			CenterZ int  `json:"centerZ"`
			Radius  int  `json:"radius"`
			Height  int  `json:"height"`
			Guarded bool `json:"guarded"`
		} `json:"spikes"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	if len(encoded.Spikes) == 0 {
		// 空 spikes 时原版回退到 SpikeFeature.getSpikesForLevel(level)，
		// 由世界种子决定 10 根柱子；不能在每个区块原点造一根。
		for _, spike := range endSpikesForSeed(r.seed) {
			r.placeEndSpikeInChunk(chunk, spike)
		}
		return
	}
	for _, spike := range encoded.Spikes {
		r.placeEndSpikeInChunk(chunk, endSpike{
			centerX: spike.CenterX,
			centerZ: spike.CenterZ,
			radius:  spike.Radius,
			height:  spike.Height,
			guarded: spike.Guarded,
		})
	}
}

func (r *Router) placeEndGateway(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if !chunk.InRange(x, y, z) {
		return
	}
	chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:end_gateway"})
	entity := GeneratedBlockEntity{Type: "minecraft:end_gateway"}
	var encoded struct {
		Exact bool  `json:"exact"`
		Exit  []int `json:"exit"`
	}
	if json.Unmarshal(raw, &encoded) == nil {
		entity.Data = nbtCompound{"exact": encoded.Exact}
		if len(encoded.Exit) == 3 {
			entity.Data["exit"] = []any{int32(encoded.Exit[0]), int32(encoded.Exit[1]), int32(encoded.Exit[2])}
		}
	}
	chunk.SetBlockEntity(x, y, z, entity)
	_ = random
}

func (r *Router) placeIceberg(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		State json.RawMessage `json:"state"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	state, err := featureState(encoded.State)
	if err != nil {
		return
	}
	// IcebergFeature.place 的主要流程：上半冰体、下半冰锥和随机尖顶。
	snow := random.nextDouble() > 0.7
	angle := random.nextDouble() * 2 * math.Pi
	radiusLimit := 11 - random.nextIntBounded(5)
	p8 := 3 + random.nextIntBounded(3)
	big := random.nextDouble() > 0.7
	height := 11
	if big {
		height = random.nextIntBounded(6) + 6
	} else {
		height = random.nextIntBounded(15) + 3
		if random.nextDouble() > 0.9 {
			height += random.nextIntBounded(19) + 7
		}
	}
	lowerHeight := minInt(height+random.nextIntBounded(11), 18)
	shape := minInt(height+random.nextIntBounded(7)-random.nextIntBounded(5), 11)
	radius := 11
	if big {
		radius = radiusLimit
	}
	for dx := -radius; dx < radius; dx++ {
		for dz := -radius; dz < radius; dz++ {
			for dy := 0; dy < height; dy++ {
				var limit int
				if big {
					limit = icebergBigLimit(dy, height, shape)
				} else {
					limit = icebergShapeLimit(random, dy, height, shape)
				}
				if !big && dx >= limit {
					continue
				}
				icebergPlaceCell(chunk, random, state, x, y, z, dx, dy, dz, limit, radius, big, snow, angle)
			}
		}
	}
	for dx := -radius; dx < radius; dx++ {
		for dz := -radius; dz < radius; dz++ {
			for dy := -1; dy > -lowerHeight; dy-- {
				limit := radius
				if big {
					v := float64(radius) * (1 - float64(dy*dy)/float64(maxInt(lowerHeight, 1)*8))
					limit = int(math.Floor(v))
				}
				layer := icebergLowerLimit(random, -dy, lowerHeight, shape)
				if dx >= layer {
					continue
				}
				icebergPlaceCell(chunk, random, state, x, y, z, dx, dy, dz, limit, radius, big, snow, angle)
			}
		}
	}
	// 原版还会在部分冰体上生成尖顶；保留一个确定性的小尖顶。
	if random.nextDouble() > 0.7 {
		spike := random.nextIntBounded(6) + 2
		for dy := 1; dy <= spike; dy++ {
			if chunk.InRange(x, y+height+dy, z) {
				chunk.SetBlock(x, y+height+dy, z, state)
			}
		}
	}
	_ = p8
}

func icebergShapeLimit(random *legacyRandom, layer, height, shape int) int {
	factor := float32(3.5) - random.nextFloat()
	value := (1 - float32(layer*layer)/(float32(height)*factor)) * float32(shape)
	if height > 15+random.nextIntBounded(5) {
		adjusted := layer
		if layer < 3+random.nextIntBounded(6) {
			adjusted = layer / 2
		}
		value = (1 - float32(adjusted)/(float32(height)*factor*0.4)) * float32(shape)
	}
	return int(math.Ceil(float64(value / 2)))
}

func icebergBigLimit(layer, height, shape int) int {
	value := (1 - float32(layer*layer)/float32(maxInt(height, 1))) * float32(shape)
	return int(math.Ceil(float64(value / 2)))
}

func icebergLowerLimit(random *legacyRandom, layer, height, shape int) int {
	factor := float32(1) + random.nextFloat()/2
	value := (1 - float32(layer)/(float32(maxInt(height, 1))*factor)) * float32(shape)
	return int(math.Ceil(float64(value / 2)))
}

func icebergPlaceCell(chunk *GeneratedChunk, random *legacyRandom, state SurfaceBlock, centerX, centerY, centerZ, dx, dy, dz, limit, radius int, big, snow bool, angle float64) {
	x, y, z := centerX+dx, centerY+dy, centerZ+dz
	if !chunk.InRange(x, y, z) {
		return
	}
	var distance float64
	if big {
		if limit <= 0 {
			return
		}
		sin, cos := math.Sin(angle), math.Cos(angle)
		fx, fz := float64(dx), float64(dz)
		a := (fx*cos - fz*sin) / float64(maxInt(radius, 1))
		b := (fx*sin + fz*cos) / float64(limit)
		distance = a*a + b*b - 1
	} else {
		// IcebergFeature.a(x,z,center,radius,random)
		density := 10 * clampFloat(float64(0.2+random.nextFloat()*0.6), 0.2, 0.8) / float64(maxInt(radius, 1))
		distance = density + float64(dx*dx+dz*dz) - float64(radius*radius)
	}
	if distance >= 0 {
		return
	}
	if big && distance > -0.5 && random.nextDouble() > 0.9 {
		return
	}
	current := chunk.BlockAt(x, y, z)
	if !(current.IsAir() || current.HasFluid() || current.Name == "minecraft:ice" || current.Name == "minecraft:snow_block" || current.Name == "minecraft:packed_ice") {
		return
	}
	chunk.SetBlock(x, y, z, state)
	if snow && y > centerY && random.nextDouble() > 0.8 {
		chunk.SetBlock(x, y+1, z, SurfaceBlock{Name: "minecraft:snow_block"})
	}
}

func (r *Router) placeMonsterRoom(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	widthX := random.nextIntBounded(2) + 2
	widthZ := random.nextIntBounded(2) + 2
	minX, maxX := -widthX-1, widthX+1
	minZ, maxZ := -widthZ-1, widthZ+1
	openings := 0
	for dx := minX; dx <= maxX; dx++ {
		for dy := -1; dy <= 4; dy++ {
			for dz := minZ; dz <= maxZ; dz++ {
				px, py, pz := x+dx, y+dy, z+dz
				solid := isSolidBlock(chunk.BlockAt(px, py, pz))
				if (dy == -1 || dy == 4) && !solid {
					return
				}
				if (dx == minX || dx == maxX || dz == minZ || dz == maxZ) && dy == 0 &&
					chunk.BlockAt(px, py, pz).IsAir() && chunk.BlockAt(px, py+1, pz).IsAir() {
					openings++
				}
			}
		}
	}
	if openings < 1 || openings > 5 {
		return
	}
	for dx := minX; dx <= maxX; dx++ {
		for dy := 3; dy >= -1; dy-- {
			for dz := minZ; dz <= maxZ; dz++ {
				px, py, pz := x+dx, y+dy, z+dz
				current := chunk.BlockAt(px, py, pz)
				boundary := dx == minX || dy == -1 || dz == minZ || dx == maxX || dy == 4 || dz == maxZ
				if boundary {
					if py >= chunk.MinY && !isSolidBlock(chunk.BlockAt(px, py-1, pz)) {
						chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:cobblestone"})
						continue
					}
					if current.IsAir() || current.Name == "minecraft:chest" {
						continue
					}
					if dy == -1 && random.nextIntBounded(4) != 0 {
						chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:mossy_cobblestone"})
					} else {
						chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:cobblestone"})
					}
					continue
				}
				if current.Name == "minecraft:chest" || current.Name == "minecraft:spawner" {
					continue
				}
				chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:cave_air"})
			}
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		for slot := 0; slot < 3; slot++ {
			px := x + random.nextIntBounded(widthX*2+1) - widthX
			pz := z + random.nextIntBounded(widthZ*2+1) - widthZ
			py := y
			if !chunk.BlockAt(px, py, pz).IsAir() {
				continue
			}
			solid := 0
			for _, d := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
				if isSolidBlock(chunk.BlockAt(px+d[0], py+d[1], pz+d[2])) {
					solid++
				}
			}
			if solid == 1 {
				chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:chest"})
				// 原版 MonsterRoomFeature 给箱子写入 simple_dungeon 战利品表。
				// 原版同时用 random.nextLong() 生成 LootTableSeed；这里不消费
				// 随机数，避免改变后续箱位/房间方块布局的随机流（战利品由服务器
				// 打开容器时按自身随机源求值，BlockEntity 目前不持久化该 seed）。
				chunk.SetBlockEntity(px, py, pz, GeneratedBlockEntity{
					Type:      "minecraft:chest",
					LootTable: "minecraft:chests/simple_dungeon",
					Data: nbtCompound{
						"id":        "minecraft:chest",
						"LootTable": "minecraft:chests/simple_dungeon",
					},
				})
				break
			}
		}
	}
	chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:spawner"})
	// 原版 MonsterRoomFeature 先用 nextInt(3) 选择 skeleton/zombie/spider，
	// 再写入 MobSpawner 的 SpawnData 与 200..800 tick 的生成延迟。此前
	// 刷怪笼没有 SpawnData，服务器的 tickSpawners 会直接跳过它。
	spawnerEntity := [3]string{"minecraft:skeleton", "minecraft:zombie", "minecraft:spider"}[random.nextIntBounded(3)]
	chunk.SetBlockEntity(x, y, z, GeneratedBlockEntity{
		Type:            "minecraft:spawner",
		SpawnerEntity:   spawnerEntity,
		SpawnerDelay:    20,
		SpawnerMinDelay: 200,
		SpawnerMaxDelay: 800,
		Data: nbtCompound{
			"id": "minecraft:mob_spawner",
			"SpawnData": nbtCompound{
				"entity": nbtCompound{"id": spawnerEntity},
			},
			"Delay":         int32(20),
			"MinSpawnDelay": int32(200),
			"MaxSpawnDelay": int32(800),
		},
	})
}

func isDripstoneOpen(block SurfaceBlock) bool {
	return block.IsAir() || block.Name == "minecraft:water" || block.Name == "minecraft:lava"
}

func isDripstoneBaseBlock(block SurfaceBlock) bool {
	if block.Name == "minecraft:dripstone_block" {
		return true
	}
	state, err := registry.BlockStateID(block.Name)
	return err == nil && registry.BlockTagContains("minecraft:base_stone_overworld", state)
}

// findDripstoneSupport 从 y 沿 direction 搜索柱状结构的支撑面。
// 返回支撑方块所在 y；碰到非空气/水/岩浆或超出范围时返回 false。
func findDripstoneSupport(chunk *GeneratedChunk, x, y, z, direction, limit int) (int, bool) {
	for step := 0; step <= limit; step++ {
		py := y + direction*step
		if !chunk.InRange(x, py, z) {
			return 0, false
		}
		block := chunk.BlockAt(x, py, z)
		if isDripstoneBaseBlock(block) {
			return py, true
		}
		if !isDripstoneOpen(block) {
			return 0, false
		}
	}
	return 0, false
}

// dripstoneFloorToCeilingSearchRange 读取 configured feature 的
// floor_to_ceiling_search_range。原版 LargeDripstoneFeature 与
// DripstoneClusterFeature 用该配置限制从起点向上下搜索支撑面的步数；
// 此前两个函数都写死了近似值，忽略了数据里的 30/12。缺失或非法值
// 保留旧近似值，避免手写配置（如 TestLargeDripstoneDoesNotFloatInAir）
// 的行为变化。
func dripstoneFloorToCeilingSearchRange(raw json.RawMessage, fallback int) int {
	if len(raw) == 0 {
		return fallback
	}
	var encoded struct {
		Range int `json:"floor_to_ceiling_search_range"`
	}
	if json.Unmarshal(raw, &encoded) != nil || encoded.Range <= 0 {
		return fallback
	}
	return encoded.Range
}

func (r *Router) placeLargeDripstone(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	// 大滴水石锥只生成在洞穴内：起点必须是空气/水，并且上下至少能找到一个
	// 支撑面。此前直接以随机高度向上堆 dripstone_block，导致地表上方出现
	// 大量悬空柱，这是实际测试中“高于地面出现方块”的主要来源之一。
	if !chunk.InRange(x, y, z) || !isDripstoneOpen(chunk.BlockAt(x, y, z)) {
		return
	}
	searchRange := dripstoneFloorToCeilingSearchRange(raw, 18)
	_, hasFloor := findDripstoneSupport(chunk, x, y, z, -1, searchRange)
	_, hasCeiling := findDripstoneSupport(chunk, x, y, z, 1, searchRange)
	if !hasFloor && !hasCeiling {
		return
	}
	maxHeight := random.nextIntBounded(10) + 4
	radius := random.nextIntBounded(4) + 1
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if dx*dx+dz*dz > radius*radius {
				continue
			}
			floorY, floorOK := findDripstoneSupport(chunk, x+dx, y, z+dz, -1, searchRange)
			ceilingY, ceilingOK := findDripstoneSupport(chunk, x+dx, y, z+dz, 1, searchRange)
			if !floorOK && !ceilingOK {
				continue
			}
			height := maxHeight - random.nextIntBounded(3)
			if floorOK {
				limit := height
				if ceilingOK && floorY+limit >= ceilingY {
					limit = ceilingY - floorY - 1
				}
				for step := 1; step <= limit; step++ {
					py := floorY + step
					if !chunk.InRange(x+dx, py, z+dz) || !isDripstoneOpen(chunk.BlockAt(x+dx, py, z+dz)) {
						break
					}
					chunk.SetBlock(x+dx, py, z+dz, SurfaceBlock{Name: "minecraft:dripstone_block"})
				}
			}
			if ceilingOK {
				limit := height
				if floorOK && ceilingY-limit <= floorY {
					limit = ceilingY - floorY - 1
				}
				for step := 1; step <= limit; step++ {
					py := ceilingY - step
					if !chunk.InRange(x+dx, py, z+dz) || !isDripstoneOpen(chunk.BlockAt(x+dx, py, z+dz)) {
						break
					}
					chunk.SetBlock(x+dx, py, z+dz, SurfaceBlock{Name: "minecraft:dripstone_block"})
				}
			}
			// 尖端：地面柱向上、洞顶柱向下；只在目标为空气时放置。
			if floorOK && chunk.BlockAt(x+dx, floorY+height+1, z+dz).IsAir() &&
				(!ceilingOK || floorY+height+1 < ceilingY) {
				chunk.SetBlock(x+dx, floorY+height+1, z+dz, SurfaceBlock{Name: "minecraft:pointed_dripstone",
					Properties: map[string]string{"thickness": "tip", "vertical_direction": "up", "waterlogged": "false"}})
			}
			if ceilingOK && chunk.BlockAt(x+dx, ceilingY-height-1, z+dz).IsAir() &&
				(!floorOK || ceilingY-height-1 > floorY) {
				chunk.SetBlock(x+dx, ceilingY-height-1, z+dz, SurfaceBlock{Name: "minecraft:pointed_dripstone",
					Properties: map[string]string{"thickness": "tip", "vertical_direction": "down", "waterlogged": "false"}})
			}
		}
	}
}

func (r *Router) placeDripstoneCluster(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if !chunk.InRange(x, y, z) || !isDripstoneOpen(chunk.BlockAt(x, y, z)) {
		return
	}
	searchRange := dripstoneFloorToCeilingSearchRange(raw, 12)
	_, hasFloor := findDripstoneSupport(chunk, x, y, z, -1, searchRange)
	_, hasCeiling := findDripstoneSupport(chunk, x, y, z, 1, searchRange)
	if !hasFloor && !hasCeiling {
		return
	}
	radius := random.nextIntBounded(4) + 2
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if dx*dx+dz*dz > radius*radius {
				continue
			}
			columnFloor, floorOK := findDripstoneSupport(chunk, x+dx, y, z+dz, -1, searchRange)
			columnCeiling, ceilingOK := findDripstoneSupport(chunk, x+dx, y, z+dz, 1, searchRange)
			if !floorOK && !ceilingOK {
				continue
			}
			layers := random.nextIntBounded(3) + 1
			if floorOK {
				for layer := 1; layer <= layers; layer++ {
					py := columnFloor + layer
					if !chunk.InRange(x+dx, py, z+dz) || !isDripstoneOpen(chunk.BlockAt(x+dx, py, z+dz)) {
						break
					}
					chunk.SetBlock(x+dx, py, z+dz, SurfaceBlock{Name: "minecraft:dripstone_block"})
				}
			}
			if ceilingOK {
				for layer := 1; layer <= layers; layer++ {
					py := columnCeiling - layer
					if !chunk.InRange(x+dx, py, z+dz) || !isDripstoneOpen(chunk.BlockAt(x+dx, py, z+dz)) {
						break
					}
					chunk.SetBlock(x+dx, py, z+dz, SurfaceBlock{Name: "minecraft:dripstone_block"})
				}
			}
		}
	}
}

// pointedDripstoneConfiguration 对应 1.21.11 PointedDripstoneConfiguration
// （混淆名 fal）：四个概率分别控制更高的一节、水平扩散、半径 2/3 扩散。
// 指向型滴水石本身没有方块提供器，因此只需解析这四个字段。
type pointedDripstoneConfiguration struct {
	chanceOfTallerDripstone   float32
	chanceOfDirectionalSpread float32
	chanceOfSpreadRadius2     float32
	chanceOfSpreadRadius3     float32
}

func parsePointedDripstoneConfiguration(raw json.RawMessage) pointedDripstoneConfiguration {
	var encoded struct {
		ChanceOfTallerDripstone   float32 `json:"chance_of_taller_dripstone"`
		ChanceOfDirectionalSpread float32 `json:"chance_of_directional_spread"`
		ChanceOfSpreadRadius2     float32 `json:"chance_of_spread_radius2"`
		ChanceOfSpreadRadius3     float32 `json:"chance_of_spread_radius3"`
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &encoded)
	}
	return pointedDripstoneConfiguration{
		chanceOfTallerDripstone:   encoded.ChanceOfTallerDripstone,
		chanceOfDirectionalSpread: encoded.ChanceOfDirectionalSpread,
		chanceOfSpreadRadius2:     encoded.ChanceOfSpreadRadius2,
		chanceOfSpreadRadius3:     encoded.ChanceOfSpreadRadius3,
	}
}

// pointedDripstoneHorizontalDirections 是 Direction.Plane.HORIZONTAL 的
// 迭代顺序（NORTH、EAST、SOUTH、WEST），不能换成数组下标顺序。
var pointedDripstoneHorizontalDirections = [4][3]int{
	{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0},
}

// pointedDripstoneDirections 是 Direction.values() 的顺序：
// DOWN、UP、NORTH、SOUTH、WEST、EAST。
var pointedDripstoneDirections = [6][3]int{
	{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0},
}

// isPointedDripstoneSupport 对应 DripstoneUtils.isDripstoneBaseOrPointed：
// 滴水石方块本身，或 dripstone_replaceable_blocks 标签里的方块。
func isPointedDripstoneSupport(block SurfaceBlock) bool {
	if block.Name == "minecraft:dripstone_block" {
		return true
	}
	state, err := registry.BlockStateID(block.Name)
	return err == nil && registry.BlockTagContains("minecraft:dripstone_replaceable_blocks", state)
}

// dripstonePatchReplace 对应 DripstoneUtils.replaceBlockIfReplaceable：
// 只把 dripstone_replaceable_blocks 标签里的方块改成 dripstone_block。
func dripstonePatchReplace(chunk *GeneratedChunk, x, y, z int) {
	if !chunk.InRange(x, y, z) {
		return
	}
	block := chunk.BlockAt(x, y, z)
	if block.Name == "minecraft:dripstone_block" {
		return
	}
	state, err := registry.BlockStateID(block.Name)
	if err != nil || !registry.BlockTagContains("minecraft:dripstone_replaceable_blocks", state) {
		return
	}
	chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:dripstone_block"})
}

// pointedDripstoneTipDirection 对应 PointedDripstoneFeature.getTipDirection：
// 上方/下方都是可替换基底时用 nextBoolean 选择（true -> DOWN），
// 否则取唯一有基底的一侧。返回 +1 表示向上、-1 表示向下。
func pointedDripstoneTipDirection(chunk *GeneratedChunk, x, y, z int, random *legacyRandom) (int, bool) {
	above := isPointedDripstoneSupport(chunk.BlockAt(x, y+1, z))
	below := isPointedDripstoneSupport(chunk.BlockAt(x, y-1, z))
	switch {
	case above && below:
		if random.nextBoolean() {
			return -1, true
		}
		return 1, true
	case above:
		return -1, true
	case below:
		return 1, true
	default:
		return 0, false
	}
}

// placePointedDripstonePatch 对应 PointedDripstoneFeature.createPatchOfDripstoneBlocks：
// 先把起点（洞顶/地板）改成 dripstone_block，再按配置概率向水平方向及
// 半径 2/3 的随机方向扩散。每个方向的概率比较都会消耗一次 nextFloat，
// 即使概率为 0 也不能跳过，否则后续随机流会错位。
func placePointedDripstonePatch(chunk *GeneratedChunk, random *legacyRandom, cfg pointedDripstoneConfiguration, x, y, z int) {
	dripstonePatchReplace(chunk, x, y, z)
	for _, horizontal := range pointedDripstoneHorizontalDirections {
		if random.nextFloat() > cfg.chanceOfDirectionalSpread {
			continue
		}
		px, pz := x+horizontal[0], z+horizontal[2]
		dripstonePatchReplace(chunk, px, y, pz)
		if random.nextFloat() > cfg.chanceOfSpreadRadius2 {
			continue
		}
		direction := pointedDripstoneDirections[random.nextIntBounded(len(pointedDripstoneDirections))]
		px, py, pz := px+direction[0], y+direction[1], pz+direction[2]
		dripstonePatchReplace(chunk, px, py, pz)
		if random.nextFloat() > cfg.chanceOfSpreadRadius3 {
			continue
		}
		direction = pointedDripstoneDirections[random.nextIntBounded(len(pointedDripstoneDirections))]
		dripstonePatchReplace(chunk, px+direction[0], py+direction[1], pz+direction[2])
	}
}

// buildPointedDripstoneColumn 对应 DripstoneUtils.buildBaseToTipColumn +
// growPointedDripstone：height >= 3 时依次是 base、middle…、frustum、tip；
// height == 2 时为 frustum、tip；height == 1 时只有 tip。目标格是水时写入
// waterlogged=true。
func buildPointedDripstoneColumn(chunk *GeneratedChunk, x, y, z, direction, height int) {
	if !chunk.InRange(x, y-direction, z) || !isPointedDripstoneSupport(chunk.BlockAt(x, y-direction, z)) {
		return
	}
	cursorY := y
	for index := 0; index < height; index++ {
		if !chunk.InRange(x, cursorY, z) {
			break
		}
		current := chunk.BlockAt(x, cursorY, z)
		// DripstoneUtils.growPointedDripstone 只允许把空气/水改成滴水石；
		// 碰到实心方块必须停止，不能覆盖洞穴底板或墙体。
		if !current.IsAir() && !current.IsWater() {
			break
		}
		thickness := "tip"
		switch {
		case height >= 3 && index == 0:
			thickness = "base"
		case height >= 3 && index < height-2:
			thickness = "middle"
		case height >= 2 && index == height-2:
			thickness = "frustum"
		}
		properties := map[string]string{
			"thickness":          thickness,
			"vertical_direction": "down",
			"waterlogged":        "false",
		}
		if direction > 0 {
			properties["vertical_direction"] = "up"
		}
		if current.IsWater() {
			properties["waterlogged"] = "true"
		}
		chunk.SetBlock(x, cursorY, z, SurfaceBlock{Name: "minecraft:pointed_dripstone", Properties: properties})
		cursorY += direction
	}
}

func (r *Router) placePointedDripstone(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if !chunk.InRange(x, y, z) {
		return
	}
	// 原版 PointedDripstoneFeature 的 placed_feature 用 environment_scan
	// 把 origin 放到洞顶/地板旁，再按上下基底决定生长方向；这里按
	// getTipDirection 的顺序先解析方向，再生成 dripstone_block 扩散斑块，
	// 最后按 chance_of_taller_dripstone 决定 1/2 节，并补全 frustum/middle。
	cfg := parsePointedDripstoneConfiguration(raw)
	direction, ok := pointedDripstoneTipDirection(chunk, x, y, z, random)
	if !ok {
		return
	}
	placePointedDripstonePatch(chunk, random, cfg, x, y-direction, z)
	height := 1
	if random.nextFloat() < cfg.chanceOfTallerDripstone {
		next := chunk.BlockAt(x, y+direction, z)
		if next.IsAir() || next.IsWater() {
			height = 2
		}
	}
	buildPointedDripstoneColumn(chunk, x, y, z, direction, height)
}

func (r *Router) placeVoidStartPlatform(chunk *GeneratedChunk, x, y, z int) {
	centerX := chunk.ChunkX*16 + 8
	centerZ := chunk.ChunkZ*16 + 8
	centerY := y + 3
	for px := chunk.MinX; px < chunk.MinX+16; px++ {
		for pz := chunk.MinZ; pz < chunk.MinZ+16; pz++ {
			if maxInt(absInt(centerX-px), absInt(centerZ-pz)) > 16 {
				continue
			}
			state := SurfaceBlock{Name: "minecraft:cobblestone"}
			if px == centerX && pz == centerZ && centerY >= chunk.MinY && centerY < chunk.MinY+chunk.Height {
				state.Name = "minecraft:stone"
			}
			if chunk.InRange(px, centerY, pz) {
				chunk.SetBlock(px, centerY, pz, state)
			}
		}
	}
	_ = x
	_ = z
}

func (r *Router) placeSimpleBlockColumn(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeBlockColumn(chunk, random, raw, x, y, z)
}

func shuffleDirections(random *legacyRandom, directions [][3]int) {
	for i := len(directions) - 1; i > 0; i-- {
		j := random.nextIntBounded(i + 1)
		directions[i], directions[j] = directions[j], directions[i]
	}
}
