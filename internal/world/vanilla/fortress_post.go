//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "sync"

// fortress_post.go 实现下界要塞各片段的 postProcess 方块生成。坐标参数均为
// piece 局部坐标，按 ffs.a/b 的方向映射到世界坐标；只写入当前区块内的方块，
// 与原版 StructureStart.placeInChunk 的 chunk bounding box 裁剪一致。

var (
	r1702FortIDsOnce      sync.Once
	r1702FortBricksID     uint16
	r1702FortSoulSandID   uint16
	r1702FortNetherWartID uint16
	r1702FortSpawnerID    uint16
	r1702FortGlowLichenID uint16
	r1702FortSeagrassID   uint16
	r1702FortTallSeaID    uint16
	r1702FortSlabID       uint16
	r1702FortFenceBaseID  uint16
	r1702FortFenceRotIDs  [4][16]uint16
	r1702FortStairsRotIDs [4][4]uint16
	r1702FortChestIDs     [4]uint16
)

func r1702EnsureFortressIDs() {
	r1702FortIDsOnce.Do(func() {
		r1702FortBricksID = internBlock(fortBricksBlock)
		r1702FortSoulSandID = internBlock(fortSoulSandBlock)
		r1702FortNetherWartID = internBlock(fortNetherWartBlock)
		r1702FortSpawnerID = internBlock(fortSpawnerBlock)
		r1702FortGlowLichenID = internBlock(SurfaceBlock{Name: "minecraft:glow_lichen"})
		r1702FortSeagrassID = internBlock(SurfaceBlock{Name: "minecraft:seagrass"})
		r1702FortTallSeaID = internBlock(SurfaceBlock{Name: "minecraft:tall_seagrass"})
		r1702FortSlabID = internBlock(SurfaceBlock{Name: "minecraft:nether_brick_slab"})
		r1702FortFenceBaseID = internBlock(fortFenceStates[0])
		for d := fortDir(0); d < 4; d++ {
			for mask := 0; mask < 16; mask++ {
				r1702FortFenceRotIDs[d][mask] = internBlock(shTransformState(fortFenceStates[mask], d))
			}
			for f := fortDir(0); f < 4; f++ {
				r1702FortStairsRotIDs[d][f] = internBlock(shTransformState(fortStairsStates[f], d))
			}
			r1702FortChestIDs[d] = internBlock(fortChestFacingStates[d])
		}
	})
}

func r1702FortBlockIDAt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) uint16 {
	if world != nil {
		return world.BlockIDAt(x, y, z)
	}
	return chunk.BlockIDAt(x, y, z)
}

func r1702FortSetBlockID(chunk *GeneratedChunk, world *featureWorld, x, y, z int, id uint16) {
	if world != nil {
		world.SetBlockID(x, y, z, id)
		return
	}
	chunk.SetBlockID(x, y, z, id)
}

func r1702FortReplaceableForFoundationID(entries []internedBlock, id uint16) bool {
	entry := entries[id]
	if entry.isAir || entry.hasFluid {
		return true
	}
	if id == r1702FortGlowLichenID || id == r1702FortSeagrassID || id == r1702FortTallSeaID {
		return true
	}
	switch entry.block.Name {
	case "minecraft:glow_lichen", "minecraft:seagrass", "minecraft:tall_seagrass":
		return true
	}
	return false
}

func r1702FortSolidRenderID(entries []internedBlock, id uint16) bool {
	entry := entries[id]
	if entry.isAir || entry.hasFluid {
		return false
	}
	if id == r1702FortBricksID || id == r1702FortSoulSandID {
		return true
	}
	if id == r1702FortSpawnerID || id == r1702FortNetherWartID || id == r1702FortSlabID || id == r1702FortFenceBaseID {
		return false
	}
	switch entry.block.Name {
	case "minecraft:nether_brick_fence", "minecraft:nether_brick_stairs",
		"minecraft:chest", "minecraft:nether_wart", "minecraft:spawner",
		"minecraft:nether_brick_slab":
		return false
	}
	return true
}

type fortressEmitter struct {
	chunk *GeneratedChunk
	world *featureWorld
	data  *fortressPieceData
}

func (e *fortressEmitter) worldPos(lx, ly, lz int) (int, int, int) {
	return pieceWorldPos(e.data.box, e.data.dir, lx, ly, lz)
}

func (e *fortressEmitter) setLocal(lx, ly, lz int, state SurfaceBlock) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	nfSetBlock(e.chunk, e.world, wx, wy, wz, shTransformState(state, e.data.dir))
}

func (e *fortressEmitter) r1702SetLocalID(lx, ly, lz int, id uint16) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	c := e.chunk
	if !c.InRange(wx, wy, wz) {
		return
	}
	if e.world == nil {
		if c.capture == nil && c.captureCompact == nil {
			c.setBlockIDInRange(wx, wy, wz, id)
			return
		}
		c.SetBlockID(wx, wy, wz, id)
		return
	}
	e.world.SetBlockID(wx, wy, wz, id)
}

func (e *fortressEmitter) r1702ClipBox(x1, y1, z1, x2, y2, z2 int) (wx1, wy1, wz1, wx2, wy2, wz2, ox1, oy1, oz1, ox2, oy2, oz2 int, ok bool) {
	b := e.data.box
	wy1 = b.minY + y1
	wy2 = b.minY + y2
	switch e.data.dir {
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
	ox1, oy1, oz1, ox2, oy2, oz2 = wx1, wy1, wz1, wx2, wy2, wz2
	c := e.chunk
	cMinX := c.MinX
	cMaxX := cMinX + 15
	if wx2 < cMinX || wx1 > cMaxX {
		return 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	cMinZ := c.MinZ
	cMaxZ := cMinZ + 15
	if wz2 < cMinZ || wz1 > cMaxZ {
		return 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	cMinY := c.MinY
	cMaxY := c.MinY + c.Height - 1
	if wy2 < cMinY || wy1 > cMaxY {
		return 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, false
	}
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
	return wx1, wy1, wz1, wx2, wy2, wz2, ox1, oy1, oz1, ox2, oy2, oz2, true
}

func (e *fortressEmitter) r1702FillBoxID(x1, y1, z1, x2, y2, z2 int, id uint16) {
	wx1, wy1, wz1, wx2, wy2, wz2, _, _, _, _, _, _, ok := e.r1702ClipBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	c := e.chunk
	w := e.world
	if w == nil {
		if c.capture == nil && c.captureCompact == nil {
			for y := wy1; y <= wy2; y++ {
				for x := wx1; x <= wx2; x++ {
					for z := wz1; z <= wz2; z++ {
						c.setBlockIDInRange(x, y, z, id)
					}
				}
			}
			return
		}
		for y := wy1; y <= wy2; y++ {
			for x := wx1; x <= wx2; x++ {
				for z := wz1; z <= wz2; z++ {
					c.SetBlockID(x, y, z, id)
				}
			}
		}
		return
	}
	for y := wy1; y <= wy2; y++ {
		for x := wx1; x <= wx2; x++ {
			for z := wz1; z <= wz2; z++ {
				w.SetBlockID(x, y, z, id)
			}
		}
	}
}

func (e *fortressEmitter) fillBox(x1, y1, z1, x2, y2, z2 int, boundary, inside SurfaceBlock) {
	wx1, wy1, wz1, wx2, wy2, wz2, ox1, oy1, oz1, ox2, oy2, oz2, ok := e.r1702ClipBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	dir := e.data.dir
	bID := internBlock(shTransformState(boundary, dir))
	same := boundary.Name == inside.Name && boundary.Properties == nil && inside.Properties == nil
	if same {
		c := e.chunk
		w := e.world
		if w == nil {
			if c.capture == nil && c.captureCompact == nil {
				for y := wy1; y <= wy2; y++ {
					for x := wx1; x <= wx2; x++ {
						for z := wz1; z <= wz2; z++ {
							c.setBlockIDInRange(x, y, z, bID)
						}
					}
				}
				return
			}
			for y := wy1; y <= wy2; y++ {
				for x := wx1; x <= wx2; x++ {
					for z := wz1; z <= wz2; z++ {
						c.SetBlockID(x, y, z, bID)
					}
				}
			}
			return
		}
		for y := wy1; y <= wy2; y++ {
			for x := wx1; x <= wx2; x++ {
				for z := wz1; z <= wz2; z++ {
					w.SetBlockID(x, y, z, bID)
				}
			}
		}
		return
	}
	iID := internBlock(shTransformState(inside, dir))
	c := e.chunk
	w := e.world
	for y := wy1; y <= wy2; y++ {
		yEdge := y == oy1 || y == oy2
		for x := wx1; x <= wx2; x++ {
			xyEdge := yEdge || x == ox1 || x == ox2
			for z := wz1; z <= wz2; z++ {
				id := iID
				if xyEdge || z == oz1 || z == oz2 {
					id = bID
				}
				r1702FortSetBlockID(c, w, x, y, z, id)
			}
		}
	}
}

func fortReplaceableForFoundation(state SurfaceBlock) bool {
	if state.IsAir() || state.HasFluid() {
		return true
	}
	switch state.Name {
	case "minecraft:glow_lichen", "minecraft:seagrass", "minecraft:tall_seagrass":
		return true
	}
	return false
}

func (e *fortressEmitter) down(lx, ly, lz int, state SurfaceBlock) {
	r1702EnsureFortressIDs()
	e.r1702DownID(lx, ly, lz, internBlock(state))
}

func (e *fortressEmitter) r1702DownID(lx, ly, lz int, id uint16) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	c := e.chunk
	if !c.InRange(wx, wy, wz) {
		return
	}
	w := e.world
	minY := c.MinY + 1
	entries := blockInternSnap.Load().entries
	if w == nil && c.capture == nil && c.captureCompact == nil {
		for wy > minY && r1702FortReplaceableForFoundationID(entries, c.blocks[c.index(wx, wy, wz)]) {
			c.setBlockIDInRange(wx, wy, wz, id)
			wy--
		}
		return
	}
	for wy > minY && r1702FortReplaceableForFoundationID(entries, r1702FortBlockIDAt(c, w, wx, wy, wz)) {
		r1702FortSetBlockID(c, w, wx, wy, wz, id)
		wy--
	}
}

func (e *fortressEmitter) chest(lx, ly, lz int) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	r1702EnsureFortressIDs()
	entries := blockInternSnap.Load().entries
	if entries[r1702FortBlockIDAt(e.chunk, e.world, wx, wy, wz)].block.Name == "minecraft:chest" {
		return
	}
	chestID := r1702FortChestIDInWorld(e.chunk, e.world, entries, wx, wy, wz)
	r1702FortSetBlockID(e.chunk, e.world, wx, wy, wz, chestID)
	e.chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
		Type: "minecraft:chest", LootTable: "minecraft:chests/nether_bridge",
		Data: nbtCompound{"id": "minecraft:chest", "LootTable": "minecraft:chests/nether_bridge"},
	})
}

func (e *fortressEmitter) spawner(lx, ly, lz int) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	r1702EnsureFortressIDs()
	r1702FortSetBlockID(e.chunk, e.world, wx, wy, wz, r1702FortSpawnerID)
	e.chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
		Type: "minecraft:spawner", SpawnerEntity: "minecraft:blaze",
		SpawnerDelay: 20, SpawnerMinDelay: 200, SpawnerMaxDelay: 800,
		Data: nbtCompound{
			"id":            "minecraft:mob_spawner",
			"SpawnData":     nbtCompound{"entity": nbtCompound{"id": "minecraft:blaze"}},
			"Delay":         int32(20),
			"MinSpawnDelay": int32(200),
			"MaxSpawnDelay": int32(800),
		},
	})
}

var (
	fortAirState        = SurfaceBlock{Name: "minecraft:air"}
	fortBricksBlock     = SurfaceBlock{Name: "minecraft:nether_bricks"}
	fortSoulSandBlock   = SurfaceBlock{Name: "minecraft:soul_sand"}
	fortNetherWartBlock = SurfaceBlock{Name: "minecraft:nether_wart", Properties: map[string]string{"age": "0"}}
	fortLavaBlock       = SurfaceBlock{Name: "minecraft:lava"}
	fortSpawnerBlock    = SurfaceBlock{Name: "minecraft:spawner"}
	fortFenceStates     [16]SurfaceBlock
	fortStairsStates    = [4]SurfaceBlock{
		fortNorth: {Name: "minecraft:nether_brick_stairs", Properties: map[string]string{"facing": "north", "half": "bottom", "shape": "straight", "waterlogged": "false"}},
		fortEast:  {Name: "minecraft:nether_brick_stairs", Properties: map[string]string{"facing": "east", "half": "bottom", "shape": "straight", "waterlogged": "false"}},
		fortSouth: {Name: "minecraft:nether_brick_stairs", Properties: map[string]string{"facing": "south", "half": "bottom", "shape": "straight", "waterlogged": "false"}},
		fortWest:  {Name: "minecraft:nether_brick_stairs", Properties: map[string]string{"facing": "west", "half": "bottom", "shape": "straight", "waterlogged": "false"}},
	}
	fortChestFacingStates = [4]SurfaceBlock{
		fortNorth: {Name: "minecraft:chest", Properties: map[string]string{"facing": "north", "type": "single", "waterlogged": "false"}},
		fortEast:  {Name: "minecraft:chest", Properties: map[string]string{"facing": "east", "type": "single", "waterlogged": "false"}},
		fortSouth: {Name: "minecraft:chest", Properties: map[string]string{"facing": "south", "type": "single", "waterlogged": "false"}},
		fortWest:  {Name: "minecraft:chest", Properties: map[string]string{"facing": "west", "type": "single", "waterlogged": "false"}},
	}
)

func init() {
	for mask := 0; mask < 16; mask++ {
		fortFenceStates[mask] = SurfaceBlock{
			Name: "minecraft:nether_brick_fence",
			Properties: map[string]string{
				"north": fortBoolString(mask&1 != 0), "east": fortBoolString(mask&2 != 0),
				"south": fortBoolString(mask&4 != 0), "west": fortBoolString(mask&8 != 0),
				"waterlogged": "false",
			},
		}
	}
}

func fortBricksState() SurfaceBlock {
	return fortBricksBlock
}

func fortFenceState(mask int) SurfaceBlock {
	return fortFenceStates[mask&15]
}

func fortStairsState(facing fortDir) SurfaceBlock {
	return fortStairsStates[facing&3]
}

func fortSoulSandState() SurfaceBlock {
	return fortSoulSandBlock
}

func fortNetherWartState() SurfaceBlock {
	return fortNetherWartBlock
}

func fortLavaState() SurfaceBlock {
	return fortLavaBlock
}

func fortSolidRender(state SurfaceBlock) bool {
	if state.IsAir() || state.HasFluid() {
		return false
	}
	switch state.Name {
	case "minecraft:nether_brick_fence", "minecraft:nether_brick_stairs",
		"minecraft:chest", "minecraft:nether_wart", "minecraft:spawner",
		"minecraft:nether_brick_slab":
		return false
	}
	return true
}

func fortChestState(chunk *GeneratedChunk, x, y, z int) SurfaceBlock {
	return fortChestStateInWorld(chunk, nil, x, y, z)
}

func r1702FortChestIDInWorld(chunk *GeneratedChunk, world *featureWorld, entries []internedBlock, x, y, z int) uint16 {
	dirs := [4]fortDir{fortNorth, fortEast, fortSouth, fortWest}
	step := [4][3]int{{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
	solidDir := -1
	for i, d := range dirs {
		id := r1702FortBlockIDAt(chunk, world, x+step[i][0], y, z+step[i][2])
		if entries[id].block.Name == "minecraft:chest" {
			return r1702FortChestIDs[fortNorth]
		}
		if !r1702FortSolidRenderID(entries, id) {
			continue
		}
		if solidDir == -1 {
			solidDir = int(d)
			continue
		}
		solidDir = -1
		break
	}
	if solidDir != -1 {
		return r1702FortChestIDs[fortDir(solidDir).opposite()&3]
	}
	facing := fortNorth
	px, pz := x, z
	if r1702FortSolidRenderID(entries, r1702FortBlockIDAt(chunk, world, px+step[facing][0], y, pz+step[facing][2])) {
		facing = facing.opposite()
		px += step[facing][0]
		pz += step[facing][2]
	}
	if r1702FortSolidRenderID(entries, r1702FortBlockIDAt(chunk, world, px+step[facing][0], y, pz+step[facing][2])) {
		facing = facing.clockwise()
		px += step[facing][0]
		pz += step[facing][2]
	}
	if r1702FortSolidRenderID(entries, r1702FortBlockIDAt(chunk, world, px+step[facing][0], y, pz+step[facing][2])) {
		facing = facing.opposite()
	}
	return r1702FortChestIDs[facing&3]
}

func fortChestStateInWorld(chunk *GeneratedChunk, world *featureWorld, x, y, z int) SurfaceBlock {
	// ffs.a(dvt, BlockPos, BlockState)：先按四个水平方向寻找唯一实心邻居，
	// 否则根据默认朝向北及其后三个试探方向决定最终朝向。
	dirs := [4]fortDir{fortNorth, fortEast, fortSouth, fortWest}
	step := [4][3]int{{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
	solidDir := -1
	for i, d := range dirs {
		s := nfBlockAt(chunk, world, x+step[i][0], y, z+step[i][2])
		if s.Name == "minecraft:chest" {
			return fortChestFacingStates[fortNorth]
		}
		if !fortSolidRender(s) {
			continue
		}
		if solidDir == -1 {
			solidDir = int(d)
			continue
		}
		solidDir = -1
		break
	}
	if solidDir != -1 {
		return fortChestFacingStates[fortDir(solidDir).opposite()&3]
	}
	facing := fortNorth
	px, pz := x, z
	if fortSolidRender(nfBlockAt(chunk, world, px+step[facing][0], y, pz+step[facing][2])) {
		facing = facing.opposite()
		px += step[facing][0]
		pz += step[facing][2]
	}
	if fortSolidRender(nfBlockAt(chunk, world, px+step[facing][0], y, pz+step[facing][2])) {
		facing = facing.clockwise()
		px += step[facing][0]
		pz += step[facing][2]
	}
	if fortSolidRender(nfBlockAt(chunk, world, px+step[facing][0], y, pz+step[facing][2])) {
		facing = facing.opposite()
	}
	return fortChestFacingStates[facing&3]
}

func fortBoolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// placeFortressPiece 在一个区块上执行指定要塞片段的 postProcess。
func placeFortressPiece(chunk *GeneratedChunk, world *featureWorld, piece structurePiece) {
	if chunk == nil || piece.fortress == nil {
		return
	}
	data := *piece.fortress
	e := &fortressEmitter{chunk: chunk, world: world, data: &data}
	r1702EnsureFortressIDs()
	dir := data.dir & 3
	bricks := r1702FortBricksID
	air := blockIDAir
	fenceRot := &r1702FortFenceRotIDs[dir]
	stairsRot := &r1702FortStairsRotIDs[dir]
	switch data.kind {
	case fortBridgeStraight: // fhu$c
		e.r1702FillBoxID(0, 3, 0, 4, 4, 18, bricks)
		e.r1702FillBoxID(1, 5, 0, 3, 7, 18, air)
		e.r1702FillBoxID(0, 5, 0, 0, 5, 18, bricks)
		e.r1702FillBoxID(4, 5, 0, 4, 5, 18, bricks)
		e.r1702FillBoxID(0, 2, 0, 4, 2, 5, bricks)
		e.r1702FillBoxID(0, 2, 13, 4, 2, 18, bricks)
		e.r1702FillBoxID(0, 0, 0, 4, 1, 3, bricks)
		e.r1702FillBoxID(0, 0, 15, 4, 1, 18, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 2; z++ {
				e.r1702DownID(x, -1, z, bricks)
				e.r1702DownID(x, -1, 18-z, bricks)
			}
		}
		f9 := fenceRot[(1|4)&15]
		f10 := fenceRot[(1|4|2)&15]
		f11 := fenceRot[(1|4|8)&15]
		_ = f9
		e.r1702FillBoxID(0, 1, 1, 0, 4, 1, f10)
		e.r1702FillBoxID(0, 3, 4, 0, 4, 4, f10)
		e.r1702FillBoxID(0, 3, 14, 0, 4, 14, f10)
		e.r1702FillBoxID(0, 1, 17, 0, 4, 17, f10)
		e.r1702FillBoxID(4, 1, 1, 4, 4, 1, f11)
		e.r1702FillBoxID(4, 3, 4, 4, 4, 4, f11)
		e.r1702FillBoxID(4, 3, 14, 4, 4, 14, f11)
		e.r1702FillBoxID(4, 1, 17, 4, 4, 17, f11)

	case fortBridgeCrossing: // fhu$a / StartPiece
		e.r1702FillBoxID(7, 3, 0, 11, 4, 18, bricks)
		e.r1702FillBoxID(0, 3, 7, 18, 4, 11, bricks)
		e.r1702FillBoxID(8, 5, 0, 10, 7, 18, air)
		e.r1702FillBoxID(0, 5, 8, 18, 7, 10, air)
		e.r1702FillBoxID(7, 5, 0, 7, 5, 7, bricks)
		e.r1702FillBoxID(7, 5, 11, 7, 5, 18, bricks)
		e.r1702FillBoxID(11, 5, 0, 11, 5, 7, bricks)
		e.r1702FillBoxID(11, 5, 11, 11, 5, 18, bricks)
		e.r1702FillBoxID(0, 5, 7, 7, 5, 7, bricks)
		e.r1702FillBoxID(11, 5, 7, 18, 5, 7, bricks)
		e.r1702FillBoxID(0, 5, 11, 7, 5, 11, bricks)
		e.r1702FillBoxID(11, 5, 11, 18, 5, 11, bricks)
		e.r1702FillBoxID(7, 2, 0, 11, 2, 5, bricks)
		e.r1702FillBoxID(7, 2, 13, 11, 2, 18, bricks)
		e.r1702FillBoxID(7, 0, 0, 11, 1, 3, bricks)
		e.r1702FillBoxID(7, 0, 15, 11, 1, 18, bricks)
		for x := 7; x <= 11; x++ {
			for z := 0; z <= 2; z++ {
				e.r1702DownID(x, -1, z, bricks)
				e.r1702DownID(x, -1, 18-z, bricks)
			}
		}
		e.r1702FillBoxID(0, 2, 7, 5, 2, 11, bricks)
		e.r1702FillBoxID(13, 2, 7, 18, 2, 11, bricks)
		e.r1702FillBoxID(0, 0, 7, 3, 1, 11, bricks)
		e.r1702FillBoxID(15, 0, 7, 18, 1, 11, bricks)
		for x := 0; x <= 2; x++ {
			for z := 7; z <= 11; z++ {
				e.r1702DownID(x, -1, z, bricks)
				e.r1702DownID(18-x, -1, z, bricks)
			}
		}

	case fortBridgeEndFiller: // fhu$b
		r := newLegacyRandom(int64(data.selfSeed))
		for x := 0; x <= 4; x++ {
			for y := 3; y <= 4; y++ {
				z := r.nextIntBounded(8)
				e.r1702FillBoxID(x, y, 0, x, y, z, bricks)
			}
		}
		z11 := r.nextIntBounded(8)
		e.r1702FillBoxID(0, 5, 0, 0, 5, z11, bricks)
		z12 := r.nextIntBounded(8)
		e.r1702FillBoxID(4, 5, 0, 4, 5, z12, bricks)
		for x := 0; x <= 4; x++ {
			z := r.nextIntBounded(5)
			e.r1702FillBoxID(x, 2, 0, x, 2, z, bricks)
		}
		for x := 0; x <= 4; x++ {
			for y := 0; y <= 1; y++ {
				z := r.nextIntBounded(3)
				e.r1702FillBoxID(x, y, 0, x, y, z, bricks)
			}
		}

	case fortRoomCrossing: // fhu$o
		e.r1702FillBoxID(0, 0, 0, 6, 1, 6, bricks)
		e.r1702FillBoxID(0, 2, 0, 6, 7, 6, air)
		e.r1702FillBoxID(0, 2, 0, 1, 6, 0, bricks)
		e.r1702FillBoxID(0, 2, 6, 1, 6, 6, bricks)
		e.r1702FillBoxID(5, 2, 0, 6, 6, 0, bricks)
		e.r1702FillBoxID(5, 2, 6, 6, 6, 6, bricks)
		e.r1702FillBoxID(0, 2, 0, 0, 6, 1, bricks)
		e.r1702FillBoxID(0, 2, 5, 0, 6, 6, bricks)
		e.r1702FillBoxID(6, 2, 0, 6, 6, 1, bricks)
		e.r1702FillBoxID(6, 2, 5, 6, 6, 6, bricks)
		f7 := fenceRot[(8|2)&15]
		f8 := fenceRot[(1|4)&15]
		e.r1702FillBoxID(2, 6, 0, 4, 6, 0, bricks)
		e.r1702FillBoxID(2, 5, 0, 4, 5, 0, f7)
		e.r1702FillBoxID(2, 6, 6, 4, 6, 6, bricks)
		e.r1702FillBoxID(2, 5, 6, 4, 5, 6, f7)
		e.r1702FillBoxID(0, 6, 2, 0, 6, 4, bricks)
		e.r1702FillBoxID(0, 5, 2, 0, 5, 4, f8)
		e.r1702FillBoxID(6, 6, 2, 6, 6, 4, bricks)
		e.r1702FillBoxID(6, 5, 2, 6, 5, 4, f8)
		for x := 0; x <= 6; x++ {
			for z := 0; z <= 6; z++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortStairsRoom: // fhu$p
		e.r1702FillBoxID(0, 0, 0, 6, 1, 6, bricks)
		e.r1702FillBoxID(0, 2, 0, 6, 10, 6, air)
		e.r1702FillBoxID(0, 2, 0, 1, 8, 0, bricks)
		e.r1702FillBoxID(5, 2, 0, 6, 8, 0, bricks)
		e.r1702FillBoxID(0, 2, 1, 0, 8, 6, bricks)
		e.r1702FillBoxID(6, 2, 1, 6, 8, 6, bricks)
		e.r1702FillBoxID(1, 2, 6, 5, 8, 6, bricks)
		f7 := fenceRot[(8|2)&15]
		f8 := fenceRot[(1|4)&15]
		e.r1702FillBoxID(0, 3, 2, 0, 5, 4, f8)
		e.r1702FillBoxID(6, 3, 2, 6, 5, 2, f8)
		e.r1702FillBoxID(6, 3, 4, 6, 5, 4, f8)
		e.r1702SetLocalID(5, 2, 5, bricks)
		e.r1702FillBoxID(4, 2, 5, 4, 3, 5, bricks)
		e.r1702FillBoxID(3, 2, 5, 3, 4, 5, bricks)
		e.r1702FillBoxID(2, 2, 5, 2, 5, 5, bricks)
		e.r1702FillBoxID(1, 2, 5, 1, 6, 5, bricks)
		e.r1702FillBoxID(1, 7, 1, 5, 7, 4, bricks)
		e.r1702FillBoxID(6, 8, 2, 6, 8, 4, air)
		e.r1702FillBoxID(2, 6, 0, 4, 8, 0, bricks)
		e.r1702FillBoxID(2, 5, 0, 4, 5, 0, f7)
		for x := 0; x <= 6; x++ {
			for z := 0; z <= 6; z++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortMonsterThrone: // fhu$l
		e.r1702FillBoxID(0, 2, 0, 6, 7, 7, air)
		e.r1702FillBoxID(1, 0, 0, 5, 1, 7, bricks)
		e.r1702FillBoxID(1, 2, 1, 5, 2, 7, bricks)
		e.r1702FillBoxID(1, 3, 2, 5, 3, 7, bricks)
		e.r1702FillBoxID(1, 4, 3, 5, 4, 7, bricks)
		e.r1702FillBoxID(1, 2, 0, 1, 4, 2, bricks)
		e.r1702FillBoxID(5, 2, 0, 5, 4, 2, bricks)
		e.r1702FillBoxID(1, 5, 2, 1, 5, 3, bricks)
		e.r1702FillBoxID(5, 5, 2, 5, 5, 3, bricks)
		e.r1702FillBoxID(0, 5, 3, 0, 5, 8, bricks)
		e.r1702FillBoxID(6, 5, 3, 6, 5, 8, bricks)
		e.r1702FillBoxID(1, 5, 8, 5, 5, 8, bricks)
		f7 := fenceRot[(8|2)&15]
		f8 := fenceRot[(1|4)&15]
		e.r1702SetLocalID(1, 6, 3, fenceRot[(8)&15])
		e.r1702SetLocalID(5, 6, 3, fenceRot[(2)&15])
		e.r1702SetLocalID(0, 6, 3, fenceRot[(2|1)&15])
		e.r1702SetLocalID(6, 6, 3, fenceRot[(8|1)&15])
		e.r1702FillBoxID(0, 6, 4, 0, 6, 7, f8)
		e.r1702FillBoxID(6, 6, 4, 6, 6, 7, f8)
		e.r1702SetLocalID(0, 6, 8, fenceRot[(2|4)&15])
		e.r1702SetLocalID(6, 6, 8, fenceRot[(8|4)&15])
		e.r1702FillBoxID(1, 6, 8, 5, 6, 8, f7)
		e.r1702SetLocalID(1, 7, 8, fenceRot[(2)&15])
		e.r1702FillBoxID(2, 7, 8, 4, 7, 8, f7)
		e.r1702SetLocalID(5, 7, 8, fenceRot[(8)&15])
		e.r1702SetLocalID(2, 8, 8, fenceRot[(2)&15])
		e.r1702SetLocalID(3, 8, 8, f7)
		e.r1702SetLocalID(4, 8, 8, fenceRot[(8)&15])
		e.spawner(3, 5, 5)
		for x := 0; x <= 6; x++ {
			for z := 0; z <= 6; z++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortCastleEntrance: // fhu$f
		e.r1702FillBoxID(0, 3, 0, 12, 4, 12, bricks)
		e.r1702FillBoxID(0, 5, 0, 12, 13, 12, air)
		e.r1702FillBoxID(0, 5, 0, 1, 12, 12, bricks)
		e.r1702FillBoxID(11, 5, 0, 12, 12, 12, bricks)
		e.r1702FillBoxID(2, 5, 11, 4, 12, 12, bricks)
		e.r1702FillBoxID(8, 5, 11, 10, 12, 12, bricks)
		e.r1702FillBoxID(5, 9, 11, 7, 12, 12, bricks)
		e.r1702FillBoxID(2, 5, 0, 4, 12, 1, bricks)
		e.r1702FillBoxID(8, 5, 0, 10, 12, 1, bricks)
		e.r1702FillBoxID(5, 9, 0, 7, 12, 1, bricks)
		e.r1702FillBoxID(2, 11, 2, 10, 12, 10, bricks)
		emptyFence := fenceRot[(0)&15]
		e.r1702FillBoxID(5, 8, 0, 7, 8, 0, emptyFence)
		f7 := fenceRot[(8|2)&15]
		f8 := fenceRot[(1|4)&15]
		for i := 1; i <= 11; i += 2 {
			e.r1702FillBoxID(i, 10, 0, i, 11, 0, f7)
			e.r1702FillBoxID(i, 10, 12, i, 11, 12, f7)
			e.r1702FillBoxID(0, 10, i, 0, 11, i, f8)
			e.r1702FillBoxID(12, 10, i, 12, 11, i, f8)
			e.r1702SetLocalID(i, 13, 0, bricks)
			e.r1702SetLocalID(i, 13, 12, bricks)
			e.r1702SetLocalID(0, 13, i, bricks)
			e.r1702SetLocalID(12, 13, i, bricks)
			if i == 11 {
				continue
			}
			e.r1702SetLocalID(i+1, 13, 0, f7)
			e.r1702SetLocalID(i+1, 13, 12, f7)
			e.r1702SetLocalID(0, 13, i+1, f8)
			e.r1702SetLocalID(12, 13, i+1, f8)
		}
		e.r1702SetLocalID(0, 13, 0, fenceRot[(1|2)&15])
		e.r1702SetLocalID(0, 13, 12, fenceRot[(4|2)&15])
		e.r1702SetLocalID(12, 13, 12, fenceRot[(4|8)&15])
		e.r1702SetLocalID(12, 13, 0, fenceRot[(1|8)&15])
		for i := 3; i <= 9; i += 2 {
			fw := fenceRot[(1|4|8)&15]
			fe := fenceRot[(1|4|2)&15]
			e.r1702FillBoxID(1, 7, i, 1, 8, i, fw)
			e.r1702FillBoxID(11, 7, i, 11, 8, i, fe)
		}
		e.r1702FillBoxID(4, 2, 0, 8, 2, 12, bricks)
		e.r1702FillBoxID(0, 2, 4, 12, 2, 8, bricks)
		e.r1702FillBoxID(4, 0, 0, 8, 1, 3, bricks)
		e.r1702FillBoxID(4, 0, 9, 8, 1, 12, bricks)
		e.r1702FillBoxID(0, 0, 4, 3, 1, 8, bricks)
		e.r1702FillBoxID(9, 0, 4, 12, 1, 8, bricks)
		for x := 4; x <= 8; x++ {
			for z := 0; z <= 2; z++ {
				e.r1702DownID(x, -1, z, bricks)
				e.r1702DownID(x, -1, 12-z, bricks)
			}
		}
		for x := 0; x <= 2; x++ {
			for z := 4; z <= 8; z++ {
				e.r1702DownID(x, -1, z, bricks)
				e.r1702DownID(12-x, -1, z, bricks)
			}
		}
		e.r1702FillBoxID(5, 5, 5, 7, 5, 7, bricks)
		e.r1702FillBoxID(6, 1, 6, 6, 4, 6, air)
		e.r1702SetLocalID(6, 0, 6, bricks)
		e.r1702SetLocalID(6, 5, 6, blockIDLava)

	case fortCastleSmallCorridor: // fhu$i
		e.r1702FillBoxID(0, 0, 0, 4, 1, 4, bricks)
		e.r1702FillBoxID(0, 2, 0, 4, 5, 4, air)
		f7 := fenceRot[(1|4)&15]
		e.r1702FillBoxID(0, 2, 0, 0, 5, 4, bricks)
		e.r1702FillBoxID(4, 2, 0, 4, 5, 4, bricks)
		e.r1702FillBoxID(0, 3, 1, 0, 4, 1, f7)
		e.r1702FillBoxID(0, 3, 3, 0, 4, 3, f7)
		e.r1702FillBoxID(4, 3, 1, 4, 4, 1, f7)
		e.r1702FillBoxID(4, 3, 3, 4, 4, 3, f7)
		e.r1702FillBoxID(0, 6, 0, 4, 6, 4, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortCastleSmallCorridorRightTurn: // fhu$j
		e.r1702FillBoxID(0, 0, 0, 4, 1, 4, bricks)
		e.r1702FillBoxID(0, 2, 0, 4, 5, 4, air)
		f7 := fenceRot[(8|2)&15]
		f8 := fenceRot[(1|4)&15]
		e.r1702FillBoxID(0, 2, 0, 0, 5, 4, bricks)
		e.r1702FillBoxID(0, 3, 1, 0, 4, 1, f8)
		e.r1702FillBoxID(0, 3, 3, 0, 4, 3, f8)
		e.r1702FillBoxID(4, 2, 0, 4, 5, 0, bricks)
		e.r1702FillBoxID(1, 2, 4, 4, 5, 4, bricks)
		e.r1702FillBoxID(1, 3, 4, 1, 4, 4, f7)
		e.r1702FillBoxID(3, 3, 4, 3, 4, 4, f7)
		if data.hasChest {
			e.chest(1, 2, 3)
		}
		e.r1702FillBoxID(0, 6, 0, 4, 6, 4, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortCastleSmallCorridorLeftTurn: // fhu$h
		e.r1702FillBoxID(0, 0, 0, 4, 1, 4, bricks)
		e.r1702FillBoxID(0, 2, 0, 4, 5, 4, air)
		f7 := fenceRot[(8|2)&15]
		f8 := fenceRot[(1|4)&15]
		e.r1702FillBoxID(4, 2, 0, 4, 5, 4, bricks)
		e.r1702FillBoxID(4, 3, 1, 4, 4, 1, f8)
		e.r1702FillBoxID(4, 3, 3, 4, 4, 3, f8)
		e.r1702FillBoxID(0, 2, 0, 0, 5, 0, bricks)
		e.r1702FillBoxID(0, 2, 4, 3, 5, 4, bricks)
		e.r1702FillBoxID(1, 3, 4, 1, 4, 4, f7)
		e.r1702FillBoxID(3, 3, 4, 3, 4, 4, f7)
		if data.hasChest {
			e.chest(3, 2, 3)
		}
		e.r1702FillBoxID(0, 6, 0, 4, 6, 4, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortCastleCorridorStairs: // fhu$d
		stairs := stairsRot[fortSouth]
		f8 := fenceRot[(1|4)&15]
		for y := 0; y <= 9; y++ {
			y10 := max(1, 7-y)
			y11 := min(max(y10+5, 14-y), 13)
			z := y
			e.r1702FillBoxID(0, 0, z, 4, y10, z, bricks)
			e.r1702FillBoxID(1, y10+1, z, 3, y11-1, z, air)
			if y <= 6 {
				e.r1702SetLocalID(1, y10+1, z, stairs)
				e.r1702SetLocalID(2, y10+1, z, stairs)
				e.r1702SetLocalID(3, y10+1, z, stairs)
			}
			e.r1702FillBoxID(0, y11, z, 4, y11, z, bricks)
			e.r1702FillBoxID(0, y10+1, z, 0, y11-1, z, bricks)
			e.r1702FillBoxID(4, y10+1, z, 4, y11-1, z, bricks)
			if y&1 == 0 {
				e.r1702FillBoxID(0, y10+2, z, 0, y10+3, z, f8)
				e.r1702FillBoxID(4, y10+2, z, 4, y10+3, z, f8)
			}
			for x := 0; x <= 4; x++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortCastleCorridorTBalcony: // fhu$e
		f7 := fenceRot[(1|4)&15]
		f8 := fenceRot[(8|2)&15]
		e.r1702FillBoxID(0, 0, 0, 8, 1, 8, bricks)
		e.r1702FillBoxID(0, 2, 0, 8, 5, 8, air)
		e.r1702FillBoxID(0, 6, 0, 8, 6, 5, bricks)
		e.r1702FillBoxID(0, 2, 0, 2, 5, 0, bricks)
		e.r1702FillBoxID(6, 2, 0, 8, 5, 0, bricks)
		e.r1702FillBoxID(1, 3, 0, 1, 4, 0, f8)
		e.r1702FillBoxID(7, 3, 0, 7, 4, 0, f8)
		e.r1702FillBoxID(0, 2, 4, 8, 2, 8, bricks)
		e.r1702FillBoxID(1, 1, 4, 2, 2, 4, air)
		e.r1702FillBoxID(6, 1, 4, 7, 2, 4, air)
		e.r1702FillBoxID(1, 3, 8, 7, 3, 8, f8)
		e.r1702SetLocalID(0, 3, 8, fenceRot[(2|4)&15])
		e.r1702SetLocalID(8, 3, 8, fenceRot[(8|4)&15])
		e.r1702FillBoxID(0, 3, 6, 0, 3, 7, f7)
		e.r1702FillBoxID(8, 3, 6, 8, 3, 7, f7)
		e.r1702FillBoxID(0, 3, 4, 0, 5, 5, bricks)
		e.r1702FillBoxID(8, 3, 4, 8, 5, 5, bricks)
		e.r1702FillBoxID(1, 3, 5, 2, 5, 5, bricks)
		e.r1702FillBoxID(6, 3, 5, 7, 5, 5, bricks)
		e.r1702FillBoxID(1, 4, 5, 1, 5, 5, f8)
		e.r1702FillBoxID(7, 4, 5, 7, 5, 5, f8)
		for z := 0; z <= 5; z++ {
			for x := 0; x <= 8; x++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortCastleSmallCorridorCrossing: // fhu$g
		e.r1702FillBoxID(0, 0, 0, 4, 1, 4, bricks)
		e.r1702FillBoxID(0, 2, 0, 4, 5, 4, air)
		e.r1702FillBoxID(0, 2, 0, 0, 5, 0, bricks)
		e.r1702FillBoxID(4, 2, 0, 4, 5, 0, bricks)
		e.r1702FillBoxID(0, 2, 4, 0, 5, 4, bricks)
		e.r1702FillBoxID(4, 2, 4, 4, 5, 4, bricks)
		e.r1702FillBoxID(0, 6, 0, 4, 6, 4, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.r1702DownID(x, -1, z, bricks)
			}
		}

	case fortCastleStalkRoom: // fhu$k
		f7 := fenceRot[(8|2)&15]
		f8 := fenceRot[(1|4)&15]
		f9 := fenceRot[(1|4|8)&15]
		f10 := fenceRot[(1|4|2)&15]
		e.r1702FillBoxID(0, 3, 0, 12, 4, 12, bricks)
		e.r1702FillBoxID(0, 5, 0, 12, 13, 12, air)
		e.r1702FillBoxID(0, 5, 0, 1, 12, 12, bricks)
		e.r1702FillBoxID(11, 5, 0, 12, 12, 12, bricks)
		e.r1702FillBoxID(2, 5, 11, 4, 12, 12, bricks)
		e.r1702FillBoxID(8, 5, 11, 10, 12, 12, bricks)
		e.r1702FillBoxID(5, 9, 11, 7, 12, 12, bricks)
		e.r1702FillBoxID(2, 5, 0, 4, 12, 1, bricks)
		e.r1702FillBoxID(8, 5, 0, 10, 12, 1, bricks)
		e.r1702FillBoxID(5, 9, 0, 7, 12, 1, bricks)
		e.r1702FillBoxID(2, 11, 2, 10, 12, 10, bricks)
		for i := 1; i <= 11; i += 2 {
			e.r1702FillBoxID(i, 10, 0, i, 11, 0, f7)
			e.r1702FillBoxID(i, 10, 12, i, 11, 12, f7)
			e.r1702FillBoxID(0, 10, i, 0, 11, i, f8)
			e.r1702FillBoxID(12, 10, i, 12, 11, i, f8)
			e.r1702SetLocalID(i, 13, 0, bricks)
			e.r1702SetLocalID(i, 13, 12, bricks)
			e.r1702SetLocalID(0, 13, i, bricks)
			e.r1702SetLocalID(12, 13, i, bricks)
			if i == 11 {
				continue
			}
			e.r1702SetLocalID(i+1, 13, 0, f7)
			e.r1702SetLocalID(i+1, 13, 12, f7)
			e.r1702SetLocalID(0, 13, i+1, f8)
			e.r1702SetLocalID(12, 13, i+1, f8)
		}
		e.r1702SetLocalID(0, 13, 0, fenceRot[(1|2)&15])
		e.r1702SetLocalID(0, 13, 12, fenceRot[(4|2)&15])
		e.r1702SetLocalID(12, 13, 12, fenceRot[(4|8)&15])
		e.r1702SetLocalID(12, 13, 0, fenceRot[(1|8)&15])
		for i := 3; i <= 9; i += 2 {
			e.r1702FillBoxID(1, 7, i, 1, 8, i, f9)
			e.r1702FillBoxID(11, 7, i, 11, 8, i, f10)
		}
		stairsN := stairsRot[fortNorth]
		for i := 0; i <= 6; i++ {
			j := i + 4
			for x := 5; x <= 7; x++ {
				e.r1702SetLocalID(x, 5+i, j, stairsN)
			}
			if j >= 5 && j <= 8 {
				e.r1702FillBoxID(5, 5, j, 7, i+4, j, bricks)
			} else if j >= 9 && j <= 10 {
				e.r1702FillBoxID(5, 8, j, 7, i+4, j, bricks)
			}
			if i < 1 {
				continue
			}
			e.r1702FillBoxID(5, 6+i, j, 7, 9+i, j, air)
		}
		for x := 5; x <= 7; x++ {
			e.r1702SetLocalID(x, 12, 11, stairsN)
		}
		e.r1702FillBoxID(5, 6, 7, 5, 7, 7, f10)
		e.r1702FillBoxID(7, 6, 7, 7, 7, 7, f9)
		e.r1702FillBoxID(5, 13, 12, 7, 13, 12, air)
		e.r1702FillBoxID(2, 5, 2, 3, 5, 3, bricks)
		e.r1702FillBoxID(2, 5, 9, 3, 5, 10, bricks)
		e.r1702FillBoxID(2, 5, 4, 2, 5, 8, bricks)
		e.r1702FillBoxID(9, 5, 2, 10, 5, 3, bricks)
		e.r1702FillBoxID(9, 5, 9, 10, 5, 10, bricks)
		e.r1702FillBoxID(10, 5, 4, 10, 5, 8, bricks)
		stairsE := stairsRot[fortEast]
		stairsW := stairsRot[fortWest]
		for _, pos := range [4][2]int{{4, 2}, {4, 3}, {4, 9}, {4, 10}} {
			e.r1702SetLocalID(pos[0], 5, pos[1], stairsW)
		}
		for _, pos := range [4][2]int{{8, 2}, {8, 3}, {8, 9}, {8, 10}} {
			e.r1702SetLocalID(pos[0], 5, pos[1], stairsE)
		}
		soul := r1702FortSoulSandID
		wart := r1702FortNetherWartID
		e.r1702FillBoxID(3, 4, 4, 4, 4, 8, soul)
		e.r1702FillBoxID(8, 4, 4, 9, 4, 8, soul)
		e.r1702FillBoxID(3, 5, 4, 4, 5, 8, wart)
		e.r1702FillBoxID(8, 5, 4, 9, 5, 8, wart)
		e.r1702FillBoxID(4, 2, 0, 8, 2, 12, bricks)
		e.r1702FillBoxID(0, 2, 4, 12, 2, 8, bricks)
		e.r1702FillBoxID(4, 0, 0, 8, 1, 3, bricks)
		e.r1702FillBoxID(4, 0, 9, 8, 1, 12, bricks)
		e.r1702FillBoxID(0, 0, 4, 3, 1, 8, bricks)
		e.r1702FillBoxID(9, 0, 4, 12, 1, 8, bricks)
		for x := 4; x <= 8; x++ {
			for z := 0; z <= 2; z++ {
				e.r1702DownID(x, -1, z, bricks)
				e.r1702DownID(x, -1, 12-z, bricks)
			}
		}
		for x := 0; x <= 2; x++ {
			for z := 4; z <= 8; z++ {
				e.r1702DownID(x, -1, z, bricks)
				e.r1702DownID(12-x, -1, z, bricks)
			}
		}
	}
}
