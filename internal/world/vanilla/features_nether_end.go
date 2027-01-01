//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
)

var chorusHorizontalDirs = [4][2]int{
	{0, -1}, // north
	{1, 0},  // east
	{0, 1},  // south
	{-1, 0}, // west
}

func chorusConnects(name string, isDown bool) bool {
	return name == "minecraft:chorus_plant" || name == "minecraft:chorus_flower" || (isDown && name == "minecraft:end_stone")
}

var chorusPlantStates = func() [64]SurfaceBlock {
	boolStr := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	var table [64]SurfaceBlock
	for mask := 0; mask < 64; mask++ {
		table[mask] = SurfaceBlock{
			Name: "minecraft:chorus_plant",
			Properties: map[string]string{
				"down":  boolStr(mask&(1<<0) != 0),
				"up":    boolStr(mask&(1<<1) != 0),
				"north": boolStr(mask&(1<<2) != 0),
				"east":  boolStr(mask&(1<<3) != 0),
				"south": boolStr(mask&(1<<4) != 0),
				"west":  boolStr(mask&(1<<5) != 0),
			},
		}
	}
	return table
}()

var chorusFlowerAge5Block = SurfaceBlock{
	Name:       "minecraft:chorus_flower",
	Properties: map[string]string{"age": "5"},
}

func chorusConnectsAt(world *featureWorld, x, y, z int, isDown bool) bool {
	id := world.BlockIDAt(x, y, z)
	if id == blockIDAir {
		return false
	}
	return chorusConnects(SurfaceBlockByID(id).Name, isDown)
}

func chorusStateWithConnections(world *featureWorld, x, y, z int) SurfaceBlock {
	var mask int
	if chorusConnectsAt(world, x, y-1, z, true) {
		mask |= 1 << 0
	}
	if chorusConnectsAt(world, x, y+1, z, false) {
		mask |= 1 << 1
	}
	if chorusConnectsAt(world, x, y, z-1, false) {
		mask |= 1 << 2
	}
	if chorusConnectsAt(world, x+1, y, z, false) {
		mask |= 1 << 3
	}
	if chorusConnectsAt(world, x, y, z+1, false) {
		mask |= 1 << 4
	}
	if chorusConnectsAt(world, x-1, y, z, false) {
		mask |= 1 << 5
	}
	return chorusPlantStates[mask]
}

func chorusAllNeighborsEmpty(world *featureWorld, x, y, z int, excludeDir int) bool {
	for i, d := range chorusHorizontalDirs {
		if i == excludeDir {
			continue
		}
		if !world.BlockAt(x+d[0], y, z+d[1]).IsAir() {
			return false
		}
	}
	return true
}

func growChorusTreeRecursive(world *featureWorld, bx, by, bz int, random *legacyRandom, ox, oz int, maxHorizDist int, iterations int) {
	height := random.nextIntBounded(4) + 1
	if iterations == 0 {
		height++
	}
	for j := 0; j < height; j++ {
		py := by + j + 1
		if !chorusAllNeighborsEmpty(world, bx, py, bz, -1) {
			return
		}
		world.SetBlock(bx, py, bz, chorusStateWithConnections(world, bx, py, bz))
		world.SetBlock(bx, py-1, bz, chorusStateWithConnections(world, bx, py-1, bz))
	}
	branched := false
	if iterations < 4 {
		branchCount := random.nextIntBounded(4)
		if iterations == 0 {
			branchCount++
		}
		for k := 0; k < branchCount; k++ {
			dirIdx := random.nextIntBounded(4)
			d := chorusHorizontalDirs[dirIdx]
			oppIdx := (dirIdx + 2) & 3
			nx, ny, nz := bx+d[0], by+height, bz+d[1]
			if absInt(nx-ox) < maxHorizDist && absInt(nz-oz) < maxHorizDist &&
				world.BlockAt(nx, ny, nz).IsAir() &&
				world.BlockAt(nx, ny-1, nz).IsAir() &&
				chorusAllNeighborsEmpty(world, nx, ny, nz, oppIdx) {
				branched = true
				world.SetBlock(nx, ny, nz, chorusStateWithConnections(world, nx, ny, nz))
				world.SetBlock(bx, ny, bz, chorusStateWithConnections(world, bx, ny, bz))
				growChorusTreeRecursive(world, nx, ny, nz, random, ox, oz, maxHorizDist, iterations+1)
			}
		}
	}
	if !branched {
		world.SetBlock(bx, by+height, bz, chorusFlowerAge5Block)
	}
}

// placeChorusPlantInWorld 复刻原版 ChorusPlantFeature + ChorusFlowerBlock.generatePlant。
func (r *Router) placeChorusPlantInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	if !world.BlockAt(x, y, z).IsAir() || world.BlockAt(x, y-1, z).Name != "minecraft:end_stone" {
		return
	}
	world.SetBlock(x, y, z, chorusStateWithConnections(world, x, y, z))
	growChorusTreeRecursive(world, x, y, z, random, x, z, 8, 0)
}

// placeEndIslandInWorld 复刻原版 EndIslandFeature.place：
// 从半径 f = nextInt(3) + 4.0f 开始逐层向下收缩（每层 f -= nextInt(2) + 0.5f），
// 直到 f <= 0.5f，在 (dx^2 + dz^2 <= (f+1)^2) 范围内放置末地石。
func (r *Router) placeEndIslandInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	f := float32(random.nextIntBounded(3)) + 4.0
	for dy := 0; f > 0.5; dy-- {
		minOff := int(math.Floor(float64(-f)))
		maxOff := int(math.Ceil(float64(f)))
		lim := (f + 1.0) * (f + 1.0)
		for dx := minOff; dx <= maxOff; dx++ {
			for dz := minOff; dz <= maxOff; dz++ {
				if float32(dx*dx+dz*dz) <= lim {
					world.SetBlock(x+dx, y+dy, z+dz, SurfaceBlock{Name: "minecraft:end_stone"})
				}
			}
		}
		f -= float32(random.nextIntBounded(2)) + 0.5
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

func (r *Router) placeEndGateway(chunk *GeneratedChunk, world *featureWorld, raw json.RawMessage, x, y, z int) {
	if !chunk.InRange(x, y, z) {
		return
	}
	// EndGatewayFeature builds a 3x5x3 bedrock cross and clears the rest
	// of the volume. The gateway itself is the center of the opening.
	for dy := -2; dy <= 2; dy++ {
		for dz := -1; dz <= 1; dz++ {
			for dx := -1; dx <= 1; dx++ {
				state := airState
				center := dx == 0 && dz == 0
				switch {
				case dy == 0 && center:
					state = SurfaceBlock{Name: "minecraft:end_gateway"}
				case absInt(dy) == 2 && center, absInt(dy) == 1 && (dx == 0 || dz == 0):
					state = SurfaceBlock{Name: "minecraft:bedrock"}
				}
				if world != nil {
					world.SetBlock(x+dx, y+dy, z+dz, state)
				} else {
					chunk.SetBlock(x+dx, y+dy, z+dz, state)
				}
			}
		}
	}
	entity := GeneratedBlockEntity{Type: "minecraft:end_gateway"}
	var encoded struct {
		Exact bool  `json:"exact"`
		Exit  []int `json:"exit"`
	}
	if json.Unmarshal(raw, &encoded) == nil {
		entity.Data = nbtCompound{"ExactTeleport": encoded.Exact, "exact": encoded.Exact}
		if len(encoded.Exit) == 3 {
			exitVal := []any{int32(encoded.Exit[0]), int32(encoded.Exit[1]), int32(encoded.Exit[2])}
			entity.Data["exit_portal"] = exitVal
			entity.Data["exit"] = exitVal
		}
	}
	chunk.SetBlockEntity(x, y, z, entity)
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
	lowerHeight := min(height+random.nextIntBounded(11), 18)
	shape := min(height+random.nextIntBounded(7)-random.nextIntBounded(5), 11)
	radius := 11
	if big {
		radius = radiusLimit
	}
	var sinA, cosA float64
	if big {
		sinA, cosA = math.Sin(angle), math.Cos(angle)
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
				icebergPlaceCell(chunk, random, state, x, y, z, dx, dy, dz, limit, radius, big, snow, sinA, cosA)
			}
		}
	}
	for dx := -radius; dx < radius; dx++ {
		for dz := -radius; dz < radius; dz++ {
			for dy := -1; dy > -lowerHeight; dy-- {
				limit := radius
				if big {
					v := float64(radius) * (1 - float64(dy*dy)/float64(max(lowerHeight, 1)*8))
					limit = int(math.Floor(v))
				}
				layer := icebergLowerLimit(random, -dy, lowerHeight, shape)
				if dx >= layer {
					continue
				}
				icebergPlaceCell(chunk, random, state, x, y, z, dx, dy, dz, limit, radius, big, snow, sinA, cosA)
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
	value := (1 - float32(layer*layer)/float32(max(height, 1))) * float32(shape)
	return int(math.Ceil(float64(value / 2)))
}

func icebergLowerLimit(random *legacyRandom, layer, height, shape int) int {
	factor := float32(1) + random.nextFloat()/2
	value := (1 - float32(layer)/(float32(max(height, 1))*factor)) * float32(shape)
	return int(math.Ceil(float64(value / 2)))
}

func icebergPlaceCell(chunk *GeneratedChunk, random *legacyRandom, state SurfaceBlock, centerX, centerY, centerZ, dx, dy, dz, limit, radius int, big, snow bool, sinA, cosA float64) {
	x, y, z := centerX+dx, centerY+dy, centerZ+dz
	if !chunk.InRange(x, y, z) {
		return
	}
	var distance float64
	if big {
		if limit <= 0 {
			return
		}
		fx, fz := float64(dx), float64(dz)
		a := (fx*cosA - fz*sinA) / float64(max(radius, 1))
		b := (fx*sinA + fz*cosA) / float64(limit)
		distance = a*a + b*b - 1
	} else {
		// IcebergFeature.a(x,z,center,radius,random)
		density := 10 * clampFloat(float64(0.2+random.nextFloat()*0.6), 0.2, 0.8) / float64(max(radius, 1))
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

var monsterRoomChestDirs = [4]struct{ dx, dy, dz int }{
	{1, 0, 0},
	{-1, 0, 0},
	{0, 0, 1},
	{0, 0, -1},
}

var monsterRoomChestBlocks = [4]SurfaceBlock{
	{Name: "minecraft:chest", Properties: map[string]string{"facing": "west"}},
	{Name: "minecraft:chest", Properties: map[string]string{"facing": "east"}},
	{Name: "minecraft:chest", Properties: map[string]string{"facing": "north"}},
	{Name: "minecraft:chest", Properties: map[string]string{"facing": "south"}},
}

func (r *Router) placeMonsterRoom(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	r.placeMonsterRoomInWorld(chunk, r.newFeatureWorld(chunk), random, x, y, z)
}

// placeMonsterRoomInWorld 按原版 WorldGenRegion 语义在 3×3 内读取支撑/
// 开口并写入房间方块；旧实现只读写源区块，跨区块房间会被裁掉。
func (r *Router) placeMonsterRoomInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	widthX := random.nextIntBounded(2) + 2
	widthZ := random.nextIntBounded(2) + 2
	minX, maxX := -widthX-1, widthX+1
	minZ, maxZ := -widthZ-1, widthZ+1
	// 先校验地板 (dy=-1) 与天花板 (dy=4)，任意非固体立即返回；
	// 再只扫描 dy=0 外墙统计开口数，避免对未使用的内部与 dy=1..3 格调用 BlockAt。
	for dx := minX; dx <= maxX; dx++ {
		px := x + dx
		for dz := minZ; dz <= maxZ; dz++ {
			pz := z + dz
			if !isSolidBlock(world.BlockAt(px, y-1, pz)) || !isSolidBlock(world.BlockAt(px, y+4, pz)) {
				return
			}
		}
	}
	openings := 0
	for dx := minX; dx <= maxX; dx++ {
		px := x + dx
		for dz := minZ; dz <= maxZ; dz++ {
			if dx != minX && dx != maxX && dz != minZ && dz != maxZ {
				continue
			}
			pz := z + dz
			if world.BlockAt(px, y, pz).IsAir() && world.BlockAt(px, y+1, pz).IsAir() {
				openings++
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
				current := world.BlockAt(px, py, pz)
				boundary := dx == minX || dy == -1 || dz == minZ || dx == maxX || dy == 4 || dz == maxZ
				if boundary {
					if py >= chunk.MinY && !isSolidBlock(world.BlockAt(px, py-1, pz)) {
						world.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:cave_air"})
						continue
					}
					if !isSolidBlock(current) || current.Name == "minecraft:chest" {
						continue
					}
					if dy == -1 && random.nextIntBounded(4) != 0 {
						world.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:mossy_cobblestone"})
					} else {
						world.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:cobblestone"})
					}
					continue
				}
				if current.Name == "minecraft:chest" || current.Name == "minecraft:spawner" {
					continue
				}
				world.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:cave_air"})
			}
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		for slot := 0; slot < 3; slot++ {
			px := x + random.nextIntBounded(widthX*2+1) - widthX
			pz := z + random.nextIntBounded(widthZ*2+1) - widthZ
			py := y
			if !world.BlockAt(px, py, pz).IsAir() {
				continue
			}
			solid := 0
			facingIdx := 2
			for i, d := range monsterRoomChestDirs {
				if isSolidBlock(world.BlockAt(px+d.dx, py+d.dy, pz+d.dz)) {
					solid++
					facingIdx = i
				}
			}
			if solid == 1 {
				world.SetBlock(px, py, pz, monsterRoomChestBlocks[facingIdx])
				// 原版 MonsterRoomFeature 在成功放置箱子后调用 RandomizableContainer.setBlockEntityLootTable，
				// 以 random.nextLong() 生成 LootTableSeed。这个 nextLong 会推进后续 attempt 的随机流；
				// 外层 attempt 仍继续，每个房间最多放置 2 个箱子（每次 attempt 一个）。
				lootSeed := random.nextLong()
				chunk.SetBlockEntity(px, py, pz, GeneratedBlockEntity{
					Type:      "minecraft:chest",
					LootTable: "minecraft:chests/simple_dungeon",
					Data: nbtCompound{
						"id":            "minecraft:chest",
						"LootTable":     "minecraft:chests/simple_dungeon",
						"LootTableSeed": lootSeed,
					},
				})
				break
			}
		}
	}
	world.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:spawner"})
	// 原版 MonsterRoomFeature 先用 nextInt(3) 选择 skeleton/zombie/spider，
	// 再写入 MobSpawner 的 SpawnData 与 200..800 tick 的生成延迟。此前
	// 刷怪笼没有 SpawnData，服务器的 tickSpawners 会直接跳过它。
	spawnerEntity := [4]string{"minecraft:skeleton", "minecraft:zombie", "minecraft:zombie", "minecraft:spider"}[random.nextIntBounded(4)]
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

func (r *Router) placeVoidStartPlatform(chunk *GeneratedChunk, x, y, z int) {
	centerX := chunk.ChunkX*16 + 8
	centerZ := chunk.ChunkZ*16 + 8
	centerY := y + 3
	for px := chunk.MinX; px < chunk.MinX+16; px++ {
		for pz := chunk.MinZ; pz < chunk.MinZ+16; pz++ {
			if max(absInt(centerX-px), absInt(centerZ-pz)) > 16 {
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
