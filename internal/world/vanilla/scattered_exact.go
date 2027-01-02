//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"cmp"
	"slices"
	"strings"
)

// 1.21.11 ScatteredFeaturePiece 家族的精确复刻：
//   - SwampHutPiece (fii.java)
//   - DesertPyramidPiece (fhj.java) + DesertPyramidStructure.afterPlace (fhk.java)
//   - JungleTemplePiece (fhq.java)
//
// 所有坐标变换、高度图对齐（MOTION_BLOCKING_NO_LEAVES）、方块状态属性、
// 随机流消费（含战利品箱 LootTableSeed 与沙漠神殿考古可疑沙子洗牌）均对齐
// 官方 1.21.11 反编译实现。

type scatteredPieceKind uint8

const (
	scatteredSwampHut scatteredPieceKind = iota + 1
	scatteredDesertPyramid
	scatteredJungleTemple
)

type scatteredPieceData struct {
	kind    scatteredPieceKind
	dir     fortDir
	box     fortBox
	width   int
	height  int
	depth   int
	hPos    int // 预计算的 HPos；<0 表示需要按当前地形计算
	seed    int64
	originX int
	originZ int
}

// scatteredMakeBox 对应 StructurePiece.makeBoundingBox(x, y, z, dir, w, h, d)。
func scatteredMakeBox(x, y, z int, dir fortDir, w, h, d int) fortBox {
	if dir == fortWest || dir == fortEast {
		return fortBox{minX: x, minY: y, minZ: z, maxX: x + d - 1, maxY: y + h - 1, maxZ: z + w - 1}
	}
	return fortBox{minX: x, minY: y, minZ: z, maxX: x + w - 1, maxY: y + h - 1, maxZ: z + d - 1}
}

// singlePieceLowestY 对应 SinglePieceStructure.getLowestY(context, width, depth)：
// 取四个角点 WORLD_SURFACE_WG 的最小值。
func (r *structureRuntime) singlePieceLowestY(router *Router, originX, originZ, width, depth int) int {
	x0, z0 := originX*16, originZ*16
	h0 := r.projectStartHeight(router, "WORLD_SURFACE_WG", x0, z0)
	h1 := r.projectStartHeight(router, "WORLD_SURFACE_WG", x0, z0+depth)
	h2 := r.projectStartHeight(router, "WORLD_SURFACE_WG", x0+width, z0)
	h3 := r.projectStartHeight(router, "WORLD_SURFACE_WG", x0+width, z0+depth)
	return min(min(h0, h1), min(h2, h3))
}

func (r *structureRuntime) buildSwampHut(seed int64, originX, originZ int, router *Router) *structureStart {
	if router != nil && r.singlePieceLowestY(router, originX, originZ, 7, 9) < router.setting.SeaLevel {
		return nil
	}
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	dir := fortDir(random.nextIntBounded(4))
	box := scatteredMakeBox(originX*16, 64, originZ*16, dir, 7, 7, 9)
	hPos := -1
	if router != nil {
		sum, count := 0, 0
		for z := box.minZ; z <= box.maxZ; z++ {
			for x := box.minX; x <= box.maxX; x++ {
				sum += r.projectStartHeight(router, "MOTION_BLOCKING_NO_LEAVES", x, z)
				count++
			}
		}
		if count > 0 {
			hPos = sum / count
			box.minY = hPos
			box.maxY = hPos + 7 - 1
		}
	}
	data := &scatteredPieceData{
		kind:    scatteredSwampHut,
		dir:     dir,
		box:     box,
		width:   7,
		height:  7,
		depth:   9,
		hPos:    hPos,
		seed:    seed,
		originX: originX,
		originZ: originZ,
	}
	return &structureStart{pieces: []structurePiece{{
		name:      "minecraft:swamp_hut",
		origin:    [3]int{box.minX, box.minY, box.minZ},
		size:      [3]int{box.maxX - box.minX + 1, box.maxY - box.minY + 1, box.maxZ - box.minZ + 1},
		scattered: data,
	}}}
}

func (r *structureRuntime) buildDesertPyramid(seed int64, originX, originZ int, router *Router) *structureStart {
	if router != nil && r.singlePieceLowestY(router, originX, originZ, 21, 21) < router.setting.SeaLevel {
		return nil
	}
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	dir := fortDir(random.nextIntBounded(4))
	box := scatteredMakeBox(originX*16, 64, originZ*16, dir, 21, 15, 21)
	// 沙漠神殿横跨最多 4 个区块；官方在第一个与结构相交的区块中用全 21×21 足迹的
	// MOTION_BLOCKING_NO_LEAVES 最小值作为 HPos，并减去 structureRandom.nextInt(3)。
	// 在构建阶段预计算全足迹的最低地面高度（不含 -random.nextInt(3) 偏移，偏移在
	// 确定起点区块的 structureRandom 后合并），保证 4 个区块共用完全一致的 HPos。
	hPos := -1
	if router != nil {
		minY := router.setting.MinY + router.setting.Height + 1
		found := false
		for z := box.minZ; z <= box.maxZ; z++ {
			for x := box.minX; x <= box.maxX; x++ {
				h := r.projectStartHeight(router, "MOTION_BLOCKING_NO_LEAVES", x, z)
				if h < minY {
					minY = h
					found = true
				}
			}
		}
		if found {
			// 用起点区块的 decorationSeed + structureRandom.nextInt(3) 确定垂直微调。
			decSeed := newFeatureWorldgenRandom().setDecorationSeed(seed, originX*16, originZ*16)
			sr := newFeatureRandom(0)
			step := structureGenerationStep("minecraft:surface_structures")
			idx := r.stepIndexes["minecraft:desert_pyramid"]
			sr.setSeed(decSeed + int64(idx) + int64(10000*step))
			offset := -sr.nextIntBounded(3)
			hPos = minY + offset
			box.minY = hPos
			box.maxY = hPos + 15 - 1
		}
	}
	data := &scatteredPieceData{
		kind:    scatteredDesertPyramid,
		dir:     dir,
		box:     box,
		width:   21,
		height:  15,
		depth:   21,
		hPos:    hPos,
		seed:    seed,
		originX: originX,
		originZ: originZ,
	}
	return &structureStart{pieces: []structurePiece{{
		name:      "minecraft:desert_pyramid",
		origin:    [3]int{box.minX, box.minY, box.minZ},
		size:      [3]int{box.maxX - box.minX + 1, box.maxY - box.minY + 1, box.maxZ - box.minZ + 1},
		scattered: data,
	}}}
}

func (r *structureRuntime) buildJungleTemple(seed int64, originX, originZ int, router *Router) *structureStart {
	if router != nil && r.singlePieceLowestY(router, originX, originZ, 12, 15) < router.setting.SeaLevel {
		return nil
	}
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	dir := fortDir(random.nextIntBounded(4))
	box := scatteredMakeBox(originX*16, 64, originZ*16, dir, 12, 10, 15)
	hPos := -1
	if router != nil {
		sum, count := 0, 0
		for z := box.minZ; z <= box.maxZ; z++ {
			for x := box.minX; x <= box.maxX; x++ {
				sum += r.projectStartHeight(router, "MOTION_BLOCKING_NO_LEAVES", x, z)
				count++
			}
		}
		if count > 0 {
			hPos = sum / count
			box.minY = hPos
			box.maxY = hPos + 10 - 1
		}
	}
	data := &scatteredPieceData{
		kind:    scatteredJungleTemple,
		dir:     dir,
		box:     box,
		width:   12,
		height:  10,
		depth:   15,
		hPos:    hPos,
		seed:    seed,
		originX: originX,
		originZ: originZ,
	}
	return &structureStart{pieces: []structurePiece{{
		name:      "minecraft:jungle_pyramid",
		origin:    [3]int{box.minX, box.minY, box.minZ},
		size:      [3]int{box.maxX - box.minX + 1, box.maxY - box.minY + 1, box.maxZ - box.minZ + 1},
		scattered: data,
	}}}
}

// scatteredEmitter 封装 ScatteredFeaturePiece 的局部坐标放置原语。
type scatteredEmitter struct {
	chunk *GeneratedChunk
	dir   fortDir
	box   fortBox
}

func (e *scatteredEmitter) worldPos(lx, ly, lz int) (int, int, int) {
	return pieceWorldPos(e.box, e.dir, lx, ly, lz)
}

func (e *scatteredEmitter) getBlock(lx, ly, lz int) SurfaceBlock {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return airState
	}
	return e.chunk.BlockAt(wx, wy, wz)
}

func (e *scatteredEmitter) placeBlock(lx, ly, lz int, state SurfaceBlock) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	e.chunk.SetBlock(wx, wy, wz, shTransformState(state, e.dir))
}

func (e *scatteredEmitter) fillBox(x1, y1, z1, x2, y2, z2 int, boundary, inside SurfaceBlock, skipAir bool) {
	b := e.box
	dir := e.dir
	wy1 := b.minY + y1
	wy2 := b.minY + y2
	var wx1, wx2, wz1, wz2 int
	switch dir {
	case fortNorth:
		wx1, wx2 = b.minX+x1, b.minX+x2
		wz1, wz2 = b.maxZ-z2, b.maxZ-z1
	case fortSouth:
		wx1, wx2 = b.minX+x1, b.minX+x2
		wz1, wz2 = b.minZ+z1, b.minZ+z2
	case fortWest:
		wx1, wx2 = b.maxX-z2, b.maxX-z1
		wz1, wz2 = b.minZ+x1, b.minZ+x2
	default: // fortEast
		wx1, wx2 = b.minX+z1, b.minX+z2
		wz1, wz2 = b.minZ+x1, b.minZ+x2
	}
	ox1, oy1, oz1, ox2, oy2, oz2 := wx1, wy1, wz1, wx2, wy2, wz2
	c := e.chunk
	cMinX := c.ChunkX * 16
	cMaxX := cMinX + 15
	cMinZ := c.ChunkZ * 16
	cMaxZ := cMinZ + 15
	cMinY := c.MinY
	cMaxY := c.MinY + c.Height - 1
	if wx1 < cMinX {
		wx1 = cMinX
	}
	if wx2 > cMaxX {
		wx2 = cMaxX
	}
	if wy1 < cMinY {
		wy1 = cMinY
	}
	if wy2 > cMaxY {
		wy2 = cMaxY
	}
	if wz1 < cMinZ {
		wz1 = cMinZ
	}
	if wz2 > cMaxZ {
		wz2 = cMaxZ
	}
	if wx1 > wx2 || wy1 > wy2 || wz1 > wz2 {
		return
	}
	bID := internBlock(shTransformState(boundary, dir))
	same := boundary.Name == inside.Name && boundary.Properties == nil && inside.Properties == nil
	if !skipAir && same {
		for y := wy1; y <= wy2; y++ {
			for x := wx1; x <= wx2; x++ {
				for z := wz1; z <= wz2; z++ {
					c.SetBlockID(x, y, z, bID)
				}
			}
		}
		return
	}
	iID := internBlock(shTransformState(inside, dir))
	for y := wy1; y <= wy2; y++ {
		yEdge := y == oy1 || y == oy2
		for x := wx1; x <= wx2; x++ {
			xyEdge := yEdge || x == ox1 || x == ox2
			for z := wz1; z <= wz2; z++ {
				if skipAir && c.BlockAt(x, y, z).IsAir() {
					continue
				}
				if xyEdge || z == oz1 || z == oz2 {
					c.SetBlockID(x, y, z, bID)
				} else {
					c.SetBlockID(x, y, z, iID)
				}
			}
		}
	}
}

func (e *scatteredEmitter) generateAirBox(x1, y1, z1, x2, y2, z2 int) {
	b := e.box
	wy1 := b.minY + y1
	wy2 := b.minY + y2
	var wx1, wx2, wz1, wz2 int
	switch e.dir {
	case fortNorth:
		wx1, wx2 = b.minX+x1, b.minX+x2
		wz1, wz2 = b.maxZ-z2, b.maxZ-z1
	case fortSouth:
		wx1, wx2 = b.minX+x1, b.minX+x2
		wz1, wz2 = b.minZ+z1, b.minZ+z2
	case fortWest:
		wx1, wx2 = b.maxX-z2, b.maxX-z1
		wz1, wz2 = b.minZ+x1, b.minZ+x2
	default: // fortEast
		wx1, wx2 = b.minX+z1, b.minX+z2
		wz1, wz2 = b.minZ+x1, b.minZ+x2
	}
	c := e.chunk
	cMinX := c.ChunkX * 16
	cMaxX := cMinX + 15
	cMinZ := c.ChunkZ * 16
	cMaxZ := cMinZ + 15
	cMinY := c.MinY
	cMaxY := c.MinY + c.Height - 1
	if wx1 < cMinX {
		wx1 = cMinX
	}
	if wx2 > cMaxX {
		wx2 = cMaxX
	}
	if wy1 < cMinY {
		wy1 = cMinY
	}
	if wy2 > cMaxY {
		wy2 = cMaxY
	}
	if wz1 < cMinZ {
		wz1 = cMinZ
	}
	if wz2 > cMaxZ {
		wz2 = cMaxZ
	}
	if wx1 > wx2 || wy1 > wy2 || wz1 > wz2 {
		return
	}
	for y := wy1; y <= wy2; y++ {
		for x := wx1; x <= wx2; x++ {
			for z := wz1; z <= wz2; z++ {
				c.SetBlockID(x, y, z, blockIDAir)
			}
		}
	}
}

func (e *scatteredEmitter) r1604GenerateBoxRandom2(x1, y1, z1, x2, y2, z2 int, random *legacyRandom, prob float32, stateA, stateB SurfaceBlock) {
	c := e.chunk
	b := e.box
	dir := e.dir
	cMinX := c.ChunkX * 16
	cMaxX := cMinX + 15
	cMinZ := c.ChunkZ * 16
	cMaxZ := cMinZ + 15
	cMinY := c.MinY
	cMaxY := c.MinY + c.Height - 1
	idA := internBlock(shTransformState(stateA, dir))
	idB := internBlock(shTransformState(stateB, dir))
	for y := y1; y <= y2; y++ {
		wy := b.minY + y
		yIn := wy >= cMinY && wy <= cMaxY
		for x := x1; x <= x2; x++ {
			for z := z1; z <= z2; z++ {
				var wx, wz int
				switch dir {
				case fortNorth:
					wx, wz = b.minX+x, b.maxZ-z
				case fortSouth:
					wx, wz = b.minX+x, b.minZ+z
				case fortWest:
					wx, wz = b.maxX-z, b.minZ+x
				default: // fortEast
					wx, wz = b.minX+z, b.minZ+x
				}
				id := idB
				if random.nextFloat() < prob {
					id = idA
				}
				if yIn && wx >= cMinX && wx <= cMaxX && wz >= cMinZ && wz <= cMaxZ {
					c.SetBlockID(wx, wy, wz, id)
				}
			}
		}
	}
}

func (e *scatteredEmitter) generateBoxRandom(x1, y1, z1, x2, y2, z2 int, skipAir bool, random *legacyRandom, sel func(*legacyRandom, int, int, int, bool) SurfaceBlock) {
	c := e.chunk
	b := e.box
	dir := e.dir
	cMinX := c.ChunkX * 16
	cMaxX := cMinX + 15
	cMinZ := c.ChunkZ * 16
	cMaxZ := cMinZ + 15
	cMinY := c.MinY
	cMaxY := c.MinY + c.Height - 1
	for y := y1; y <= y2; y++ {
		wy := b.minY + y
		yIn := wy >= cMinY && wy <= cMaxY
		yEdge := y == y1 || y == y2
		for x := x1; x <= x2; x++ {
			xyEdge := yEdge || x == x1 || x == x2
			for z := z1; z <= z2; z++ {
				var wx, wz int
				switch dir {
				case fortNorth:
					wx, wz = b.minX+x, b.maxZ-z
				case fortSouth:
					wx, wz = b.minX+x, b.minZ+z
				case fortWest:
					wx, wz = b.maxX-z, b.minZ+x
				default: // fortEast
					wx, wz = b.minX+z, b.minZ+x
				}
				in := yIn && wx >= cMinX && wx <= cMaxX && wz >= cMinZ && wz <= cMaxZ
				if skipAir && (!in || c.BlockAt(wx, wy, wz).IsAir()) {
					continue
				}
				state := sel(random, x, y, z, xyEdge || z == z1 || z == z2)
				if in {
					c.SetBlock(wx, wy, wz, shTransformState(state, dir))
				}
			}
		}
	}
}

func scatteredIsReplaceable(state SurfaceBlock) bool {
	if state.IsAir() {
		return true
	}
	switch state.Name {
	case "minecraft:water", "minecraft:lava", "minecraft:bubble_column",
		"minecraft:short_grass", "minecraft:tall_grass", "minecraft:fern", "minecraft:large_fern",
		"minecraft:seagrass", "minecraft:tall_seagrass", "minecraft:kelp", "minecraft:kelp_plant",
		"minecraft:vine", "minecraft:glow_lichen", "minecraft:dead_bush", "minecraft:snow",
		"minecraft:leaf_litter", "minecraft:bush", "minecraft:firefly_bush", "minecraft:wildflowers":
		return true
	}
	return false
}

func (e *scatteredEmitter) fillColumnDown(lx, ly, lz int, state SurfaceBlock) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, e.chunk.MinY, wz) {
		return
	}
	transformedID := internBlock(shTransformState(state, e.dir))
	c := e.chunk
	minY := c.MinY + 1
	maxY := c.MinY + c.Height
	for y := wy; y > minY; y-- {
		if y >= maxY {
			continue
		}
		if !scatteredIsReplaceable(c.BlockAt(wx, y, wz)) {
			break
		}
		c.SetBlockID(wx, y, wz, transformedID)
	}
}

var (
	scatteredChestDirs = [4]struct {
		dx, dz   int
		opposite fortDir
	}{
		{0, -1, fortSouth},
		{1, 0, fortWest},
		{0, 1, fortNorth},
		{-1, 0, fortEast},
	}
	scatteredChestFacingStates = [4]SurfaceBlock{
		fortNorth: {Name: "minecraft:chest", Properties: map[string]string{"facing": "north", "type": "single", "waterlogged": "false"}},
		fortEast:  {Name: "minecraft:chest", Properties: map[string]string{"facing": "east", "type": "single", "waterlogged": "false"}},
		fortSouth: {Name: "minecraft:chest", Properties: map[string]string{"facing": "south", "type": "single", "waterlogged": "false"}},
		fortWest:  {Name: "minecraft:chest", Properties: map[string]string{"facing": "west", "type": "single", "waterlogged": "false"}},
	}
	scatteredDispenserNorth = SurfaceBlock{Name: "minecraft:dispenser", Properties: map[string]string{"facing": "north", "triggered": "false"}}
	scatteredDispenserWest  = SurfaceBlock{Name: "minecraft:dispenser", Properties: map[string]string{"facing": "west", "triggered": "false"}}
)

// reorientChest 对应 StructurePiece.reorient(level, pos, CHEST)：
// 按 NORTH/SOUTH/WEST/EAST 顺序检查相邻实心方块（遇到相邻箱子立即保持默认）。
func scatteredReorientChest(chunk *GeneratedChunk, wx, wy, wz int) SurfaceBlock {
	// Direction.Plane.HORIZONTAL 顺序：NORTH(0,-1), EAST(+1,0), SOUTH(0,+1), WEST(-1,0)
	chosen := -1
	for _, d := range scatteredChestDirs {
		nx, nz := wx+d.dx, wz+d.dz
		if !chunk.InRange(nx, wy, nz) {
			continue
		}
		nb := chunk.BlockAt(nx, wy, nz)
		if nb.Name == "minecraft:chest" {
			return scatteredChestFacingStates[fortNorth]
		}
		if chosen < 0 && !nb.IsAir() && nb.Name != "minecraft:water" && nb.Name != "minecraft:lava" && !strings.HasSuffix(nb.Name, "_leaves") {
			chosen = int(d.opposite)
		}
	}
	if chosen < 0 {
		chosen = int(fortNorth)
	}
	return scatteredChestFacingStates[chosen]
}

func (e *scatteredEmitter) createChest(lx, ly, lz int, random *legacyRandom, lootTable string) bool {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return false
	}
	if e.chunk.BlockAt(wx, wy, wz).Name == "minecraft:chest" {
		return false
	}
	state := scatteredReorientChest(e.chunk, wx, wy, wz)
	e.chunk.SetBlock(wx, wy, wz, state)
	e.chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
		Type:      "minecraft:chest",
		LootTable: lootTable,
		Data:      nbtCompound{"id": "minecraft:chest", "LootTable": lootTable, "LootTableSeed": random.nextLong()},
	})
	return true
}

func (e *scatteredEmitter) createDispenser(lx, ly, lz int, facing string, random *legacyRandom, lootTable string) bool {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return false
	}
	if e.chunk.BlockAt(wx, wy, wz).Name == "minecraft:dispenser" {
		return false
	}
	var state SurfaceBlock
	switch facing {
	case "north":
		state = scatteredDispenserNorth
	case "west":
		state = scatteredDispenserWest
	default:
		state = SurfaceBlock{Name: "minecraft:dispenser", Properties: map[string]string{
			"facing": facing, "triggered": "false",
		}}
	}
	e.chunk.SetBlock(wx, wy, wz, shTransformState(state, e.dir))
	e.chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
		Type:      "minecraft:dispenser",
		LootTable: lootTable,
		Data:      nbtCompound{"id": "minecraft:dispenser", "LootTable": lootTable, "LootTableSeed": random.nextLong()},
	})
	return true
}

// scatteredAverageGroundHeight 对应 ScatteredFeaturePiece.updateAverageGroundHeight(level, chunkBox, offset)。
func scatteredAverageGroundHeight(chunk *GeneratedChunk, box fortBox, offset int) (int, bool) {
	sum := 0
	count := 0
	minX := max(box.minX, chunk.ChunkX*16)
	maxX := min(box.maxX, chunk.ChunkX*16+15)
	minZ := max(box.minZ, chunk.ChunkZ*16)
	maxZ := min(box.maxZ, chunk.ChunkZ*16+15)
	for z := minZ; z <= maxZ; z++ {
		for x := minX; x <= maxX; x++ {
			sum += chunkHeightmap(chunk, x, z, "MOTION_BLOCKING_NO_LEAVES") + 1
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return sum/count + offset, true
}

func placeScatteredPiece(chunk *GeneratedChunk, piece structurePiece, random *legacyRandom) {
	data := piece.scattered
	if chunk == nil || data == nil {
		return
	}
	box := data.box
	if box.maxX < chunk.ChunkX*16 || box.minX > chunk.ChunkX*16+15 ||
		box.maxZ < chunk.ChunkZ*16 || box.minZ > chunk.ChunkZ*16+15 {
		return
	}
	switch data.kind {
	case scatteredSwampHut:
		placeSwampHutExact(chunk, data)
	case scatteredDesertPyramid:
		placeDesertPyramidExact(chunk, data, random)
	case scatteredJungleTemple:
		placeJungleTempleExact(chunk, data, random)
	}
}

func scatteredStairs(name, facing, shape string) SurfaceBlock {
	return SurfaceBlock{Name: name, Properties: map[string]string{
		"facing": facing, "half": "bottom", "shape": shape, "waterlogged": "false",
	}}
}

var (
	scatteredSprucePlanks      = SurfaceBlock{Name: "minecraft:spruce_planks"}
	scatteredOakLogY           = SurfaceBlock{Name: "minecraft:oak_log", Properties: map[string]string{"axis": "y"}}
	scatteredOakFence          = SurfaceBlock{Name: "minecraft:oak_fence", Properties: map[string]string{"east": "false", "north": "false", "south": "false", "west": "false", "waterlogged": "false"}}
	scatteredPottedRedMushroom = SurfaceBlock{Name: "minecraft:potted_red_mushroom"}
	scatteredCraftingTable     = SurfaceBlock{Name: "minecraft:crafting_table"}
	scatteredCauldron          = SurfaceBlock{Name: "minecraft:cauldron"}
	scatteredSpruceStairsN     = scatteredStairs("minecraft:spruce_stairs", "north", "straight")
	scatteredSpruceStairsE     = scatteredStairs("minecraft:spruce_stairs", "east", "straight")
	scatteredSpruceStairsW     = scatteredStairs("minecraft:spruce_stairs", "west", "straight")
	scatteredSpruceStairsS     = scatteredStairs("minecraft:spruce_stairs", "south", "straight")
	scatteredSpruceStairsNOR   = scatteredStairs("minecraft:spruce_stairs", "north", "outer_right")
	scatteredSpruceStairsNOL   = scatteredStairs("minecraft:spruce_stairs", "north", "outer_left")
	scatteredSpruceStairsSOL   = scatteredStairs("minecraft:spruce_stairs", "south", "outer_left")
	scatteredSpruceStairsSOR   = scatteredStairs("minecraft:spruce_stairs", "south", "outer_right")
	scatteredSandstone         = SurfaceBlock{Name: "minecraft:sandstone"}
	scatteredChiseledSandstone = SurfaceBlock{Name: "minecraft:chiseled_sandstone"}
	scatteredCutSandstone      = SurfaceBlock{Name: "minecraft:cut_sandstone"}
	scatteredSandstoneSlabBot  = SurfaceBlock{Name: "minecraft:sandstone_slab", Properties: map[string]string{"type": "bottom", "waterlogged": "false"}}
	scatteredOrangeTerra       = SurfaceBlock{Name: "minecraft:orange_terracotta"}
	scatteredBlueTerra         = SurfaceBlock{Name: "minecraft:blue_terracotta"}
	scatteredPressurePlate     = SurfaceBlock{Name: "minecraft:stone_pressure_plate", Properties: map[string]string{"powered": "false"}}
	scatteredTNT               = SurfaceBlock{Name: "minecraft:tnt", Properties: map[string]string{"unstable": "false"}}
	scatteredSand              = SurfaceBlock{Name: "minecraft:sand"}
	scatteredSuspiciousSand    = SurfaceBlock{Name: "minecraft:suspicious_sand", Properties: map[string]string{"dusted": "0"}}
	scatteredSandstoneStairsN  = scatteredStairs("minecraft:sandstone_stairs", "north", "straight")
	scatteredSandstoneStairsS  = scatteredStairs("minecraft:sandstone_stairs", "south", "straight")
	scatteredSandstoneStairsE  = scatteredStairs("minecraft:sandstone_stairs", "east", "straight")
	scatteredSandstoneStairsW  = scatteredStairs("minecraft:sandstone_stairs", "west", "straight")
	scatteredCobble            = SurfaceBlock{Name: "minecraft:cobblestone"}
	scatteredMossyCobble       = SurfaceBlock{Name: "minecraft:mossy_cobblestone"}
	scatteredChiseledBrick     = SurfaceBlock{Name: "minecraft:chiseled_stone_bricks"}
	scatteredCobbleStairsE     = scatteredStairs("minecraft:cobblestone_stairs", "east", "straight")
	scatteredCobbleStairsW     = scatteredStairs("minecraft:cobblestone_stairs", "west", "straight")
	scatteredCobbleStairsS     = scatteredStairs("minecraft:cobblestone_stairs", "south", "straight")
	scatteredCobbleStairsN     = scatteredStairs("minecraft:cobblestone_stairs", "north", "straight")
	scatteredHookN             = SurfaceBlock{Name: "minecraft:tripwire_hook", Properties: map[string]string{"facing": "north", "attached": "true", "powered": "false"}}
	scatteredHookS             = SurfaceBlock{Name: "minecraft:tripwire_hook", Properties: map[string]string{"facing": "south", "attached": "true", "powered": "false"}}
	scatteredHookE             = SurfaceBlock{Name: "minecraft:tripwire_hook", Properties: map[string]string{"facing": "east", "attached": "true", "powered": "false"}}
	scatteredHookW             = SurfaceBlock{Name: "minecraft:tripwire_hook", Properties: map[string]string{"facing": "west", "attached": "true", "powered": "false"}}
	scatteredTripwireEW        = jungleTripwire(false, true, false, true)
	scatteredTripwireNS        = jungleTripwire(true, false, true, false)
	scatteredRedstoneWireNS    = jungleRedstoneWire("side", "none", "side", "none")
	scatteredRedstoneWireNW    = jungleRedstoneWire("side", "none", "none", "side")
	scatteredRedstoneWireEW    = jungleRedstoneWire("none", "side", "none", "side")
	scatteredRedstoneWireSW    = jungleRedstoneWire("none", "none", "side", "side")
	scatteredRedstoneWireNUp   = jungleRedstoneWire("side", "none", "up", "none")
	scatteredRedstoneWireAll   = jungleRedstoneWire("side", "side", "side", "side")
	scatteredVineS             = jungleVine(false, false, true, false)
	scatteredVineE             = jungleVine(false, true, false, false)
	scatteredLeverWallNorth    = SurfaceBlock{Name: "minecraft:lever", Properties: map[string]string{"face": "wall", "facing": "north", "powered": "false"}}
	scatteredStickyPistonUp    = SurfaceBlock{Name: "minecraft:sticky_piston", Properties: map[string]string{"facing": "up", "extended": "false"}}
	scatteredStickyPistonWest  = SurfaceBlock{Name: "minecraft:sticky_piston", Properties: map[string]string{"facing": "west", "extended": "false"}}
	scatteredRepeaterDelay1N   = SurfaceBlock{Name: "minecraft:repeater", Properties: map[string]string{"delay": "1", "facing": "north", "locked": "false", "powered": "false"}}
)

func placeSwampHutExact(chunk *GeneratedChunk, data *scatteredPieceData) {
	box := data.box
	if data.hPos >= 0 {
		box.minY = data.hPos
		box.maxY = data.hPos + data.height - 1
	} else {
		h, ok := scatteredAverageGroundHeight(chunk, box, 0)
		if !ok {
			return
		}
		box.minY = h
		box.maxY = h + data.height - 1
	}
	e := &scatteredEmitter{chunk: chunk, dir: data.dir, box: box}
	sprucePlanks := scatteredSprucePlanks
	oakLog := scatteredOakLogY
	oakFence := scatteredOakFence
	pottedMushroom := scatteredPottedRedMushroom
	craftingTable := scatteredCraftingTable
	cauldron := scatteredCauldron

	e.fillBox(1, 1, 1, 5, 1, 7, sprucePlanks, sprucePlanks, false)
	e.fillBox(1, 4, 2, 5, 4, 7, sprucePlanks, sprucePlanks, false)
	e.fillBox(2, 1, 0, 4, 1, 0, sprucePlanks, sprucePlanks, false)
	e.fillBox(2, 2, 2, 3, 3, 2, sprucePlanks, sprucePlanks, false)
	e.fillBox(1, 2, 3, 1, 3, 6, sprucePlanks, sprucePlanks, false)
	e.fillBox(5, 2, 3, 5, 3, 6, sprucePlanks, sprucePlanks, false)
	e.fillBox(2, 2, 7, 4, 3, 7, sprucePlanks, sprucePlanks, false)
	e.fillBox(1, 0, 2, 1, 3, 2, oakLog, oakLog, false)
	e.fillBox(5, 0, 2, 5, 3, 2, oakLog, oakLog, false)
	e.fillBox(1, 0, 7, 1, 3, 7, oakLog, oakLog, false)
	e.fillBox(5, 0, 7, 5, 3, 7, oakLog, oakLog, false)
	e.placeBlock(2, 3, 2, oakFence)
	e.placeBlock(3, 3, 7, oakFence)
	e.placeBlock(1, 3, 4, airState)
	e.placeBlock(5, 3, 4, airState)
	e.placeBlock(5, 3, 5, airState)
	e.placeBlock(1, 3, 5, pottedMushroom)
	e.placeBlock(3, 2, 6, craftingTable)
	e.placeBlock(4, 2, 6, cauldron)
	e.placeBlock(1, 2, 1, oakFence)
	e.placeBlock(5, 2, 1, oakFence)

	e.fillBox(0, 4, 1, 6, 4, 1, scatteredSpruceStairsN, scatteredSpruceStairsN, false)
	e.fillBox(0, 4, 2, 0, 4, 7, scatteredSpruceStairsE, scatteredSpruceStairsE, false)
	e.fillBox(6, 4, 2, 6, 4, 7, scatteredSpruceStairsW, scatteredSpruceStairsW, false)
	e.fillBox(0, 4, 8, 6, 4, 8, scatteredSpruceStairsS, scatteredSpruceStairsS, false)
	e.placeBlock(0, 4, 1, scatteredSpruceStairsNOR)
	e.placeBlock(6, 4, 1, scatteredSpruceStairsNOL)
	e.placeBlock(0, 4, 8, scatteredSpruceStairsSOL)
	e.placeBlock(6, 4, 8, scatteredSpruceStairsSOR)

	for z := 2; z <= 7; z += 5 {
		for x := 1; x <= 5; x += 4 {
			e.fillColumnDown(x, -1, z, oakLog)
		}
	}
}

func placeDesertPyramidExact(chunk *GeneratedChunk, data *scatteredPieceData, random *legacyRandom) {
	box := data.box
	if data.hPos >= 0 {
		box.minY = data.hPos
		box.maxY = data.hPos + data.height - 1
	} else {
		// 退化路径（如测试无 router）：按当前区块内最低点计算。
		minY := chunk.MinY + chunk.Height + 1
		found := false
		minX := max(box.minX, chunk.ChunkX*16)
		maxX := min(box.maxX, chunk.ChunkX*16+15)
		minZ := max(box.minZ, chunk.ChunkZ*16)
		maxZ := min(box.maxZ, chunk.ChunkZ*16+15)
		for z := minZ; z <= maxZ; z++ {
			for x := minX; x <= maxX; x++ {
				h := chunkHeightmap(chunk, x, z, "MOTION_BLOCKING_NO_LEAVES") + 1
				if h < minY {
					minY = h
					found = true
				}
			}
		}
		if !found {
			return
		}
		offset := 0
		if random != nil {
			offset = random.nextIntBounded(3)
		}
		h := minY - offset
		box.minY = h
		box.maxY = h + data.height - 1
	}
	// 如果当前区块是起点区块，消费与官方 updateHeightPositionToLowestGroundHeight 相同的 nextInt(3)
	//（其余区块在官方中 HPos>=0 直接返回，不消费 nextInt(3)）。
	if chunk.ChunkX == data.originX && chunk.ChunkZ == data.originZ && data.hPos >= 0 && random != nil {
		_ = random.nextIntBounded(3)
	}

	e := &scatteredEmitter{chunk: chunk, dir: data.dir, box: box}
	w, d := data.width, data.depth
	sandstone := scatteredSandstone
	chiseled := scatteredChiseledSandstone
	cut := scatteredCutSandstone
	sandstoneSlab := scatteredSandstoneSlabBot
	orangeTerra := scatteredOrangeTerra
	blueTerra := scatteredBlueTerra
	pressurePlate := scatteredPressurePlate
	tnt := scatteredTNT
	sand := scatteredSand
	suspiciousSand := scatteredSuspiciousSand

	e.fillBox(0, -4, 0, w-1, 0, d-1, sandstone, sandstone, false)
	for i := 1; i <= 9; i++ {
		e.fillBox(i, i, i, w-1-i, i, d-1-i, sandstone, sandstone, false)
		e.fillBox(i+1, i, i+1, w-2-i, i, d-2-i, airState, airState, false)
	}
	for x := 0; x < w; x++ {
		for z := 0; z < d; z++ {
			e.fillColumnDown(x, -5, z, sandstone)
		}
	}

	stN := scatteredSandstoneStairsN
	stS := scatteredSandstoneStairsS
	stE := scatteredSandstoneStairsE
	stW := scatteredSandstoneStairsW

	e.fillBox(0, 0, 0, 4, 9, 4, sandstone, airState, false)
	e.fillBox(1, 10, 1, 3, 10, 3, sandstone, sandstone, false)
	e.placeBlock(2, 10, 0, stN)
	e.placeBlock(2, 10, 4, stS)
	e.placeBlock(0, 10, 2, stE)
	e.placeBlock(4, 10, 2, stW)

	e.fillBox(w-5, 0, 0, w-1, 9, 4, sandstone, airState, false)
	e.fillBox(w-4, 10, 1, w-2, 10, 3, sandstone, sandstone, false)
	e.placeBlock(w-3, 10, 0, stN)
	e.placeBlock(w-3, 10, 4, stS)
	e.placeBlock(w-5, 10, 2, stE)
	e.placeBlock(w-1, 10, 2, stW)

	e.fillBox(8, 0, 0, 12, 4, 4, sandstone, airState, false)
	e.fillBox(9, 1, 0, 11, 3, 4, airState, airState, false)
	e.placeBlock(9, 1, 1, cut)
	e.placeBlock(9, 2, 1, cut)
	e.placeBlock(9, 3, 1, cut)
	e.placeBlock(10, 3, 1, cut)
	e.placeBlock(11, 3, 1, cut)
	e.placeBlock(11, 2, 1, cut)
	e.placeBlock(11, 1, 1, cut)

	e.fillBox(4, 1, 1, 8, 3, 3, sandstone, airState, false)
	e.fillBox(4, 1, 2, 8, 2, 2, airState, airState, false)
	e.fillBox(12, 1, 1, 16, 3, 3, sandstone, airState, false)
	e.fillBox(12, 1, 2, 16, 2, 2, airState, airState, false)
	e.fillBox(5, 4, 5, w-6, 4, d-6, sandstone, sandstone, false)
	e.fillBox(9, 4, 9, 11, 4, 11, airState, airState, false)
	e.fillBox(8, 1, 8, 8, 3, 8, cut, cut, false)
	e.fillBox(12, 1, 8, 12, 3, 8, cut, cut, false)
	e.fillBox(8, 1, 12, 8, 3, 12, cut, cut, false)
	e.fillBox(12, 1, 12, 12, 3, 12, cut, cut, false)
	e.fillBox(1, 1, 5, 4, 4, 11, sandstone, sandstone, false)
	e.fillBox(w-5, 1, 5, w-2, 4, 11, sandstone, sandstone, false)
	e.fillBox(6, 7, 9, 6, 7, 11, sandstone, sandstone, false)
	e.fillBox(w-7, 7, 9, w-7, 7, 11, sandstone, sandstone, false)
	e.fillBox(5, 5, 9, 5, 7, 11, cut, cut, false)
	e.fillBox(w-6, 5, 9, w-6, 7, 11, cut, cut, false)
	e.placeBlock(5, 5, 10, airState)
	e.placeBlock(5, 6, 10, airState)
	e.placeBlock(6, 6, 10, airState)
	e.placeBlock(w-6, 5, 10, airState)
	e.placeBlock(w-6, 6, 10, airState)
	e.placeBlock(w-7, 6, 10, airState)

	e.fillBox(2, 4, 4, 2, 6, 4, airState, airState, false)
	e.fillBox(w-3, 4, 4, w-3, 6, 4, airState, airState, false)
	e.placeBlock(2, 4, 5, stN)
	e.placeBlock(2, 3, 4, stN)
	e.placeBlock(w-3, 4, 5, stN)
	e.placeBlock(w-3, 3, 4, stN)
	e.fillBox(1, 1, 3, 2, 2, 3, sandstone, sandstone, false)
	e.fillBox(w-3, 1, 3, w-2, 2, 3, sandstone, sandstone, false)
	e.placeBlock(1, 1, 2, sandstone)
	e.placeBlock(w-2, 1, 2, sandstone)
	e.placeBlock(1, 2, 2, sandstoneSlab)
	e.placeBlock(w-2, 2, 2, sandstoneSlab)
	e.placeBlock(2, 1, 2, stW)
	e.placeBlock(w-3, 1, 2, stE)

	e.fillBox(4, 3, 5, 4, 3, 17, sandstone, sandstone, false)
	e.fillBox(w-5, 3, 5, w-5, 3, 17, sandstone, sandstone, false)
	e.fillBox(3, 1, 5, 4, 2, 16, airState, airState, false)
	e.fillBox(w-6, 1, 5, w-5, 2, 16, airState, airState, false)
	for z := 5; z <= 17; z += 2 {
		e.placeBlock(4, 1, z, cut)
		e.placeBlock(4, 2, z, chiseled)
		e.placeBlock(w-5, 1, z, cut)
		e.placeBlock(w-5, 2, z, chiseled)
	}

	e.placeBlock(10, 0, 7, orangeTerra)
	e.placeBlock(10, 0, 8, orangeTerra)
	e.placeBlock(9, 0, 9, orangeTerra)
	e.placeBlock(11, 0, 9, orangeTerra)
	e.placeBlock(8, 0, 10, orangeTerra)
	e.placeBlock(12, 0, 10, orangeTerra)
	e.placeBlock(7, 0, 10, orangeTerra)
	e.placeBlock(13, 0, 10, orangeTerra)
	e.placeBlock(9, 0, 11, orangeTerra)
	e.placeBlock(11, 0, 11, orangeTerra)
	e.placeBlock(10, 0, 12, orangeTerra)
	e.placeBlock(10, 0, 13, orangeTerra)
	e.placeBlock(10, 0, 10, blueTerra)

	for x := 0; x <= w-1; x += w - 1 {
		e.placeBlock(x, 2, 1, cut)
		e.placeBlock(x, 2, 2, orangeTerra)
		e.placeBlock(x, 2, 3, cut)
		e.placeBlock(x, 3, 1, cut)
		e.placeBlock(x, 3, 2, orangeTerra)
		e.placeBlock(x, 3, 3, cut)
		e.placeBlock(x, 4, 1, orangeTerra)
		e.placeBlock(x, 4, 2, chiseled)
		e.placeBlock(x, 4, 3, orangeTerra)
		e.placeBlock(x, 5, 1, cut)
		e.placeBlock(x, 5, 2, orangeTerra)
		e.placeBlock(x, 5, 3, cut)
		e.placeBlock(x, 6, 1, orangeTerra)
		e.placeBlock(x, 6, 2, chiseled)
		e.placeBlock(x, 6, 3, orangeTerra)
		e.placeBlock(x, 7, 1, orangeTerra)
		e.placeBlock(x, 7, 2, orangeTerra)
		e.placeBlock(x, 7, 3, orangeTerra)
		e.placeBlock(x, 8, 1, cut)
		e.placeBlock(x, 8, 2, cut)
		e.placeBlock(x, 8, 3, cut)
	}
	for x := 2; x <= w-3; x += w - 3 - 2 {
		e.placeBlock(x-1, 2, 0, cut)
		e.placeBlock(x, 2, 0, orangeTerra)
		e.placeBlock(x+1, 2, 0, cut)
		e.placeBlock(x-1, 3, 0, cut)
		e.placeBlock(x, 3, 0, orangeTerra)
		e.placeBlock(x+1, 3, 0, cut)
		e.placeBlock(x-1, 4, 0, orangeTerra)
		e.placeBlock(x, 4, 0, chiseled)
		e.placeBlock(x+1, 4, 0, orangeTerra)
		e.placeBlock(x-1, 5, 0, cut)
		e.placeBlock(x, 5, 0, orangeTerra)
		e.placeBlock(x+1, 5, 0, cut)
		e.placeBlock(x-1, 6, 0, orangeTerra)
		e.placeBlock(x, 6, 0, chiseled)
		e.placeBlock(x+1, 6, 0, orangeTerra)
		e.placeBlock(x-1, 7, 0, orangeTerra)
		e.placeBlock(x, 7, 0, orangeTerra)
		e.placeBlock(x+1, 7, 0, orangeTerra)
		e.placeBlock(x-1, 8, 0, cut)
		e.placeBlock(x, 8, 0, cut)
		e.placeBlock(x+1, 8, 0, cut)
	}

	e.fillBox(8, 4, 0, 12, 6, 0, cut, cut, false)
	e.placeBlock(8, 6, 0, airState)
	e.placeBlock(12, 6, 0, airState)
	e.placeBlock(9, 5, 0, orangeTerra)
	e.placeBlock(10, 5, 0, chiseled)
	e.placeBlock(11, 5, 0, orangeTerra)

	e.fillBox(8, -14, 8, 12, -11, 12, cut, cut, false)
	e.fillBox(8, -10, 8, 12, -10, 12, chiseled, chiseled, false)
	e.fillBox(8, -9, 8, 12, -9, 12, cut, cut, false)
	e.fillBox(8, -8, 8, 12, -1, 12, sandstone, sandstone, false)
	e.fillBox(9, -11, 9, 11, -1, 11, airState, airState, false)
	e.placeBlock(10, -11, 10, pressurePlate)
	e.fillBox(9, -13, 9, 11, -13, 11, tnt, airState, false)

	e.placeBlock(8, -11, 10, airState)
	e.placeBlock(8, -10, 10, airState)
	e.placeBlock(7, -10, 10, chiseled)
	e.placeBlock(7, -11, 10, cut)
	e.placeBlock(12, -11, 10, airState)
	e.placeBlock(12, -10, 10, airState)
	e.placeBlock(13, -10, 10, chiseled)
	e.placeBlock(13, -11, 10, cut)
	e.placeBlock(10, -11, 8, airState)
	e.placeBlock(10, -10, 8, airState)
	e.placeBlock(10, -10, 7, chiseled)
	e.placeBlock(10, -11, 7, cut)
	e.placeBlock(10, -11, 12, airState)
	e.placeBlock(10, -10, 12, airState)
	e.placeBlock(10, -10, 13, chiseled)
	e.placeBlock(10, -11, 13, cut)

	// 4 个宝藏箱按 Direction.Plane.HORIZONTAL (NORTH, EAST, SOUTH, WEST) 遍历。
	horizOffsets := [4][2]int{{0, -2}, {2, 0}, {0, 2}, {-2, 0}}
	for _, off := range horizOffsets {
		e.createChest(10+off[0], -11, 10+off[1], random, "minecraft:chests/desert_pyramid")
	}

	// 1.20+ 考古地下密室（addCellar）。
	cx, cy, cz := 16, -4, 13
	// addCellarStairs
	e.placeBlock(13, -1, 17, stW)
	e.placeBlock(14, -2, 17, stW)
	e.placeBlock(15, -3, 17, stW)
	levelRand := newLegacyRandom(data.seed ^ int64(box.minX)*341873128712 ^ int64(box.minZ)*132897987541)
	flip := levelRand.nextBoolean()
	e.placeBlock(cx-4, cy+4, cz+4, sand)
	e.placeBlock(cx-3, cy+4, cz+4, sand)
	e.placeBlock(cx-2, cy+4, cz+4, sand)
	e.placeBlock(cx-1, cy+4, cz+4, sand)
	e.placeBlock(cx, cy+4, cz+4, sand)
	e.placeBlock(cx-2, cy+3, cz+4, sand)
	if flip {
		e.placeBlock(cx-1, cy+3, cz+4, sand)
		e.placeBlock(cx, cy+3, cz+4, sandstone)
	} else {
		e.placeBlock(cx-1, cy+3, cz+4, sandstone)
		e.placeBlock(cx, cy+3, cz+4, sand)
	}
	e.placeBlock(cx-1, cy+2, cz+4, sand)
	e.placeBlock(cx, cy+2, cz+4, sandstone)
	e.placeBlock(cx, cy+1, cz+4, sand)

	// addCellarRoom
	e.fillBox(cx-3, cy+1, cz-3, cx-3, cy+1, cz+2, cut, cut, true)
	e.fillBox(cx+3, cy+1, cz-3, cx+3, cy+1, cz+2, cut, cut, true)
	e.fillBox(cx-3, cy+1, cz-3, cx+3, cy+1, cz-2, cut, cut, true)
	e.fillBox(cx-3, cy+1, cz+3, cx+3, cy+1, cz+3, cut, cut, true)
	e.fillBox(cx-3, cy+2, cz-3, cx-3, cy+2, cz+2, chiseled, chiseled, true)
	e.fillBox(cx+3, cy+2, cz-3, cx+3, cy+2, cz+2, chiseled, chiseled, true)
	e.fillBox(cx-3, cy+2, cz-3, cx+3, cy+2, cz-2, chiseled, chiseled, true)
	e.fillBox(cx-3, cy+2, cz+3, cx+3, cy+2, cz+3, chiseled, chiseled, true)
	e.fillBox(cx-3, -1, cz-3, cx-3, -1, cz+2, cut, cut, true)
	e.fillBox(cx+3, -1, cz-3, cx+3, -1, cz+2, cut, cut, true)
	e.fillBox(cx-3, -1, cz-3, cx+3, -1, cz-2, cut, cut, true)
	e.fillBox(cx-3, -1, cz+3, cx+3, -1, cz+3, cut, cut, true)

	potentialSuspicious := make([][3]int, 0, 83)
	addSusp := func(lx, ly, lz int) {
		wx, wy, wz := e.worldPos(lx, ly, lz)
		potentialSuspicious = append(potentialSuspicious, [3]int{wx, wy, wz})
	}
	for y := cy + 1; y <= cy+3; y++ {
		for x := cx - 2; x <= cx+2; x++ {
			for z := cz - 2; z <= cz+2; z++ {
				addSusp(x, y, z)
			}
		}
	}
	// placeCollapsedRoof(cx-2, cy+4, cz-2, cx+2, cz+2)
	for x := cx - 2; x <= cx+2; x++ {
		for z := cz - 2; z <= cz+2; z++ {
			if levelRand.nextFloat() < 0.33 {
				e.placeBlock(x, cy+4, z, sandstone)
			} else {
				e.placeBlock(x, cy+4, z, sand)
			}
		}
	}
	rx0, ry0, rz0 := e.worldPos(cx-2, cy+4, cz-2)
	roofRand := newLegacyRandom(data.seed).ForkPositional().At(rx0, ry0, rz0)
	colX := (cx - 2) + roofRand.nextIntBounded((cx+2)-(cx-2)+1)
	colZ := (cz - 2) + roofRand.nextIntBounded((cz+2)-(cz-2)+1)
	crx, cry, crz := e.worldPos(colX, cy+4, colZ)

	e.placeBlock(cx, cy, cz, blueTerra)
	e.placeBlock(cx+1, cy, cz-1, orangeTerra)
	e.placeBlock(cx+1, cy, cz+1, orangeTerra)
	e.placeBlock(cx-1, cy, cz-1, orangeTerra)
	e.placeBlock(cx-1, cy, cz+1, orangeTerra)
	e.placeBlock(cx+2, cy, cz, orangeTerra)
	e.placeBlock(cx-2, cy, cz, orangeTerra)
	e.placeBlock(cx, cy, cz+2, orangeTerra)
	e.placeBlock(cx, cy, cz-2, orangeTerra)
	e.placeBlock(cx+3, cy, cz, orangeTerra)
	addSusp(cx+3, cy+1, cz)
	addSusp(cx+3, cy+2, cz)
	e.placeBlock(cx+4, cy+1, cz, cut)
	e.placeBlock(cx+4, cy+2, cz, chiseled)
	e.placeBlock(cx-3, cy, cz, orangeTerra)
	addSusp(cx-3, cy+1, cz)
	addSusp(cx-3, cy+2, cz)
	e.placeBlock(cx-4, cy+1, cz, cut)
	e.placeBlock(cx-4, cy+2, cz, chiseled)
	e.placeBlock(cx, cy, cz+3, orangeTerra)
	addSusp(cx, cy+1, cz+3)
	addSusp(cx, cy+2, cz+3)
	e.placeBlock(cx, cy, cz-3, orangeTerra)
	addSusp(cx, cy+1, cz-3)
	addSusp(cx, cy+2, cz-3)
	e.placeBlock(cx, cy+1, cz-4, cut)
	e.placeBlock(cx, -2, cz-4, chiseled)

	suspiciousSandID := internBlock(suspiciousSand)
	sandID := internBlock(sand)
	// DesertPyramidStructure.afterPlace (fhk.java)
	placeSusp := func(wx, wy, wz int) {
		if !chunk.InRange(wx, wy, wz) {
			return
		}
		chunk.SetBlockID(wx, wy, wz, suspiciousSandID)
		chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
			Type:      "minecraft:brushable_block",
			LootTable: "minecraft:archaeology/desert_pyramid",
			Data:      nbtCompound{"id": "minecraft:brushable_block", "LootTable": "minecraft:archaeology/desert_pyramid", "LootTableSeed": blockPosAsLong(wx, wy, wz)},
		})
	}
	placeSusp(crx, cry, crz)

	// 按 Vec3i.compareTo (Y, Z, X) 去重排序（对应 ObjectAVLTreeSet(Vec3i::compareTo)）。
	slices.SortFunc(potentialSuspicious, func(a, b [3]int) int {
		if a[1] != b[1] {
			return cmp.Compare(a[1], b[1])
		}
		if a[2] != b[2] {
			return cmp.Compare(a[2], b[2])
		}
		return cmp.Compare(a[0], b[0])
	})
	uniq := potentialSuspicious[:0]
	for _, p := range potentialSuspicious {
		if len(uniq) == 0 || uniq[len(uniq)-1] != p {
			uniq = append(uniq, p)
		}
	}
	// BoundingBox.getCenter() = (minX + xSpan/2, minY + ySpan/2, minZ + zSpan/2)
	// 注意 Java BoundingBox.getXSpan = maxX - minX + 1，getCenter = minX + (maxX - minX + 1)/2。
	centerX := box.minX + (box.maxX-box.minX+1)/2
	centerY := box.minY + (box.maxY-box.minY+1)/2
	centerZ := box.minZ + (box.maxZ-box.minZ+1)/2
	shufRand := newLegacyRandom(data.seed).ForkPositional().At(centerX, centerY, centerZ)
	// Util.shuffle(ObjectArrayList, RandomSource) = Fisher-Yates 从 n-1 到 1
	for i := len(uniq); i > 1; i-- {
		j := shufRand.nextIntBounded(i)
		uniq[i-1], uniq[j] = uniq[j], uniq[i-1]
	}
	suspCount := min(len(uniq), 5+shufRand.nextIntBounded(4))
	for i, p := range uniq {
		if i < suspCount {
			placeSusp(p[0], p[1], p[2])
		} else if chunk.InRange(p[0], p[1], p[2]) {
			chunk.SetBlockID(p[0], p[1], p[2], sandID)
		}
	}
}

func blockPosAsLong(x, y, z int) int64 {
	return ((int64(x) & 0x3FFFFFF) << 38) | ((int64(z) & 0x3FFFFFF) << 12) | (int64(y) & 0xFFF)
}

func jungleRedstoneWire(n, e, s, w string) SurfaceBlock {
	return SurfaceBlock{Name: "minecraft:redstone_wire", Properties: map[string]string{
		"north": n, "east": e, "south": s, "west": w, "power": "0",
	}}
}

func jungleTripwire(n, e, s, w bool) SurfaceBlock {
	b := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	return SurfaceBlock{Name: "minecraft:tripwire", Properties: map[string]string{
		"attached": "true", "disarmed": "false", "powered": "false",
		"north": b(n), "east": b(e), "south": b(s), "west": b(w),
	}}
}

func jungleVine(n, e, s, w bool) SurfaceBlock {
	b := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	return SurfaceBlock{Name: "minecraft:vine", Properties: map[string]string{
		"up": "false", "north": b(n), "east": b(e), "south": b(s), "west": b(w),
	}}
}

func placeJungleTempleExact(chunk *GeneratedChunk, data *scatteredPieceData, random *legacyRandom) {
	box := data.box
	if data.hPos >= 0 {
		box.minY = data.hPos
		box.maxY = data.hPos + data.height - 1
	} else {
		h, ok := scatteredAverageGroundHeight(chunk, box, 0)
		if !ok {
			return
		}
		box.minY = h
		box.maxY = h + data.height - 1
	}
	e := &scatteredEmitter{chunk: chunk, dir: data.dir, box: box}
	w, d := data.width, data.depth
	cobble := scatteredCobble
	mossy := scatteredMossyCobble
	chiseledBrick := scatteredChiseledBrick

	e.r1604GenerateBoxRandom2(0, -4, 0, w-1, 0, d-1, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(2, 1, 2, 9, 2, 2, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(2, 1, 12, 9, 2, 12, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(2, 1, 3, 2, 2, 11, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(9, 1, 3, 9, 2, 11, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(1, 3, 1, 10, 6, 1, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(1, 3, 13, 10, 6, 13, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(1, 3, 2, 1, 6, 12, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(10, 3, 2, 10, 6, 12, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(2, 3, 2, 9, 3, 12, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(2, 6, 2, 9, 6, 12, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(3, 7, 3, 8, 7, 11, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(4, 8, 4, 7, 8, 10, random, 0.4, cobble, mossy)

	e.generateAirBox(3, 1, 3, 8, 2, 11)
	e.generateAirBox(4, 3, 6, 7, 3, 9)
	e.generateAirBox(2, 4, 2, 9, 5, 12)
	e.generateAirBox(4, 6, 5, 7, 6, 9)
	e.generateAirBox(5, 7, 6, 6, 7, 8)
	e.generateAirBox(5, 1, 2, 6, 2, 2)
	e.generateAirBox(5, 2, 12, 6, 2, 12)
	e.generateAirBox(5, 5, 1, 6, 5, 1)
	e.generateAirBox(5, 5, 13, 6, 5, 13)

	e.placeBlock(1, 5, 5, airState)
	e.placeBlock(10, 5, 5, airState)
	e.placeBlock(1, 5, 9, airState)
	e.placeBlock(10, 5, 9, airState)

	for z := 0; z <= 14; z += 14 {
		e.r1604GenerateBoxRandom2(2, 4, z, 2, 5, z, random, 0.4, cobble, mossy)
		e.r1604GenerateBoxRandom2(4, 4, z, 4, 5, z, random, 0.4, cobble, mossy)
		e.r1604GenerateBoxRandom2(7, 4, z, 7, 5, z, random, 0.4, cobble, mossy)
		e.r1604GenerateBoxRandom2(9, 4, z, 9, 5, z, random, 0.4, cobble, mossy)
	}
	e.r1604GenerateBoxRandom2(5, 6, 0, 6, 6, 0, random, 0.4, cobble, mossy)
	for x := 0; x <= 11; x += 11 {
		for z := 2; z <= 12; z += 2 {
			e.r1604GenerateBoxRandom2(x, 4, z, x, 5, z, random, 0.4, cobble, mossy)
		}
		e.r1604GenerateBoxRandom2(x, 6, 5, x, 6, 5, random, 0.4, cobble, mossy)
		e.r1604GenerateBoxRandom2(x, 6, 9, x, 6, 9, random, 0.4, cobble, mossy)
	}

	e.r1604GenerateBoxRandom2(2, 7, 2, 2, 9, 2, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(9, 7, 2, 9, 9, 2, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(2, 7, 12, 2, 9, 12, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(9, 7, 12, 9, 9, 12, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(4, 9, 4, 4, 9, 4, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(7, 9, 4, 7, 9, 4, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(4, 9, 10, 4, 9, 10, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(7, 9, 10, 7, 9, 10, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(5, 9, 7, 6, 9, 7, random, 0.4, cobble, mossy)

	stE := scatteredCobbleStairsE
	stW := scatteredCobbleStairsW
	stS := scatteredCobbleStairsS
	stN := scatteredCobbleStairsN
	e.placeBlock(5, 9, 6, stN)
	e.placeBlock(6, 9, 6, stN)
	e.placeBlock(5, 9, 8, stS)
	e.placeBlock(6, 9, 8, stS)
	e.placeBlock(4, 0, 0, stN)
	e.placeBlock(5, 0, 0, stN)
	e.placeBlock(6, 0, 0, stN)
	e.placeBlock(7, 0, 0, stN)
	e.placeBlock(4, 1, 8, stN)
	e.placeBlock(4, 2, 9, stN)
	e.placeBlock(4, 3, 10, stN)
	e.placeBlock(7, 1, 8, stN)
	e.placeBlock(7, 2, 9, stN)
	e.placeBlock(7, 3, 10, stN)
	e.r1604GenerateBoxRandom2(4, 1, 9, 4, 1, 9, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(7, 1, 9, 7, 1, 9, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(4, 1, 10, 7, 2, 10, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(5, 4, 5, 6, 4, 5, random, 0.4, cobble, mossy)
	e.placeBlock(4, 4, 5, stE)
	e.placeBlock(7, 4, 5, stW)

	for i := 0; i < 4; i++ {
		e.placeBlock(5, -i, 6+i, stS)
		e.placeBlock(6, -i, 6+i, stS)
		e.generateAirBox(5, -i, 7+i, 6, -i, 9+i)
	}
	e.generateAirBox(1, -3, 12, 10, -1, 13)
	e.generateAirBox(1, -3, 1, 3, -1, 13)
	e.generateAirBox(1, -3, 1, 9, -1, 5)
	for z := 1; z <= 13; z += 2 {
		e.r1604GenerateBoxRandom2(1, -3, z, 1, -2, z, random, 0.4, cobble, mossy)
	}
	for z := 2; z <= 12; z += 2 {
		e.r1604GenerateBoxRandom2(1, -1, z, 3, -1, z, random, 0.4, cobble, mossy)
	}
	e.r1604GenerateBoxRandom2(2, -2, 1, 5, -2, 1, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(7, -2, 1, 9, -2, 1, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(6, -3, 1, 6, -3, 1, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(6, -1, 1, 6, -1, 1, random, 0.4, cobble, mossy)

	e.placeBlock(1, -3, 8, scatteredHookE)
	e.placeBlock(4, -3, 8, scatteredHookW)
	e.placeBlock(2, -3, 8, scatteredTripwireEW)
	e.placeBlock(3, -3, 8, scatteredTripwireEW)

	wireNS := scatteredRedstoneWireNS
	e.placeBlock(5, -3, 7, wireNS)
	e.placeBlock(5, -3, 6, wireNS)
	e.placeBlock(5, -3, 5, wireNS)
	e.placeBlock(5, -3, 4, wireNS)
	e.placeBlock(5, -3, 3, wireNS)
	e.placeBlock(5, -3, 2, wireNS)
	e.placeBlock(5, -3, 1, scatteredRedstoneWireNW)
	e.placeBlock(4, -3, 1, scatteredRedstoneWireEW)
	e.placeBlock(3, -3, 1, mossy)
	e.createDispenser(3, -2, 1, "north", random, "minecraft:chests/jungle_temple_dispenser")
	e.placeBlock(3, -2, 2, scatteredVineS)

	e.placeBlock(7, -3, 1, scatteredHookN)
	e.placeBlock(7, -3, 5, scatteredHookS)
	e.placeBlock(7, -3, 2, scatteredTripwireNS)
	e.placeBlock(7, -3, 3, scatteredTripwireNS)
	e.placeBlock(7, -3, 4, scatteredTripwireNS)
	e.placeBlock(8, -3, 6, scatteredRedstoneWireEW)
	e.placeBlock(9, -3, 6, scatteredRedstoneWireSW)
	e.placeBlock(9, -3, 5, scatteredRedstoneWireNUp)
	e.placeBlock(9, -3, 4, mossy)
	e.placeBlock(9, -2, 4, wireNS)
	e.createDispenser(9, -2, 3, "west", random, "minecraft:chests/jungle_temple_dispenser")
	e.placeBlock(8, -1, 3, scatteredVineE)
	e.placeBlock(8, -2, 3, scatteredVineE)
	e.createChest(8, -3, 3, random, "minecraft:chests/jungle_temple")

	e.placeBlock(9, -3, 2, mossy)
	e.placeBlock(8, -3, 1, mossy)
	e.placeBlock(4, -3, 5, mossy)
	e.placeBlock(5, -2, 5, mossy)
	e.placeBlock(5, -1, 5, mossy)
	e.placeBlock(6, -3, 5, mossy)
	e.placeBlock(7, -2, 5, mossy)
	e.placeBlock(7, -1, 5, mossy)
	e.placeBlock(8, -3, 5, mossy)
	e.r1604GenerateBoxRandom2(9, -1, 1, 9, -1, 5, random, 0.4, cobble, mossy)

	e.generateAirBox(8, -3, 8, 10, -1, 10)
	e.placeBlock(8, -2, 11, chiseledBrick)
	e.placeBlock(9, -2, 11, chiseledBrick)
	e.placeBlock(10, -2, 11, chiseledBrick)
	lever := scatteredLeverWallNorth
	e.placeBlock(8, -2, 12, lever)
	e.placeBlock(9, -2, 12, lever)
	e.placeBlock(10, -2, 12, lever)
	e.r1604GenerateBoxRandom2(8, -3, 8, 8, -3, 10, random, 0.4, cobble, mossy)
	e.r1604GenerateBoxRandom2(10, -3, 8, 10, -3, 10, random, 0.4, cobble, mossy)
	e.placeBlock(10, -2, 9, mossy)
	e.placeBlock(8, -2, 9, wireNS)
	e.placeBlock(8, -2, 10, wireNS)
	e.placeBlock(10, -1, 9, scatteredRedstoneWireAll)
	e.placeBlock(9, -2, 8, scatteredStickyPistonUp)
	e.placeBlock(10, -2, 8, scatteredStickyPistonWest)
	e.placeBlock(10, -1, 8, scatteredStickyPistonWest)
	e.placeBlock(10, -2, 10, scatteredRepeaterDelay1N)
	e.createChest(9, -3, 10, random, "minecraft:chests/jungle_temple")
}
