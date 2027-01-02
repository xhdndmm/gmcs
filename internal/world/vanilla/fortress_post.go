//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// fortress_post.go 实现下界要塞各片段的 postProcess 方块生成。坐标参数均为
// piece 局部坐标，按 ffs.a/b 的方向映射到世界坐标；只写入当前区块内的方块，
// 与原版 StructureStart.placeInChunk 的 chunk bounding box 裁剪一致。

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

func (e *fortressEmitter) fillBox(x1, y1, z1, x2, y2, z2 int, boundary, inside SurfaceBlock) {
	b := e.data.box
	dir := e.data.dir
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
	c := e.chunk
	cMinX := c.ChunkX * 16
	cMaxX := cMinX + 15
	cMinZ := c.ChunkZ * 16
	cMaxZ := cMinZ + 15
	cMinY := c.MinY
	cMaxY := c.MinY + c.Height - 1
	ox1, oy1, oz1, ox2, oy2, oz2 := wx1, wy1, wz1, wx2, wy2, wz2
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
	bState := shTransformState(boundary, dir)
	same := boundary.Name == inside.Name && boundary.Properties == nil && inside.Properties == nil
	w := e.world
	if same {
		if w == nil {
			for y := wy1; y <= wy2; y++ {
				for x := wx1; x <= wx2; x++ {
					for z := wz1; z <= wz2; z++ {
						c.SetBlock(x, y, z, bState)
					}
				}
			}
		} else {
			for y := wy1; y <= wy2; y++ {
				for x := wx1; x <= wx2; x++ {
					for z := wz1; z <= wz2; z++ {
						w.SetBlock(x, y, z, bState)
					}
				}
			}
		}
		return
	}
	iState := shTransformState(inside, dir)
	for y := wy1; y <= wy2; y++ {
		yEdge := y == oy1 || y == oy2
		for x := wx1; x <= wx2; x++ {
			xyEdge := yEdge || x == ox1 || x == ox2
			for z := wz1; z <= wz2; z++ {
				state := iState
				if xyEdge || z == oz1 || z == oz2 {
					state = bState
				}
				nfSetBlock(c, w, x, y, z, state)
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
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	c := e.chunk
	w := e.world
	minY := c.MinY + 1
	for wy > minY && fortReplaceableForFoundation(nfBlockAt(c, w, wx, wy, wz)) {
		nfSetBlock(c, w, wx, wy, wz, state)
		wy--
	}
}

func (e *fortressEmitter) chest(lx, ly, lz int) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) || nfBlockAt(e.chunk, e.world, wx, wy, wz).Name == "minecraft:chest" {
		return
	}
	state := fortChestStateInWorld(e.chunk, e.world, wx, wy, wz)
	nfSetBlock(e.chunk, e.world, wx, wy, wz, state)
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
	nfSetBlock(e.chunk, e.world, wx, wy, wz, fortSpawnerBlock)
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
	bricks := fortBricksState()
	air := fortAirState
	switch data.kind {
	case fortBridgeStraight: // fhu$c
		e.fillBox(0, 3, 0, 4, 4, 18, bricks, bricks)
		e.fillBox(1, 5, 0, 3, 7, 18, air, air)
		e.fillBox(0, 5, 0, 0, 5, 18, bricks, bricks)
		e.fillBox(4, 5, 0, 4, 5, 18, bricks, bricks)
		e.fillBox(0, 2, 0, 4, 2, 5, bricks, bricks)
		e.fillBox(0, 2, 13, 4, 2, 18, bricks, bricks)
		e.fillBox(0, 0, 0, 4, 1, 3, bricks, bricks)
		e.fillBox(0, 0, 15, 4, 1, 18, bricks, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 2; z++ {
				e.down(x, -1, z, bricks)
				e.down(x, -1, 18-z, bricks)
			}
		}
		f9 := fortFenceState(1 | 4)
		f10 := fortFenceState(1 | 4 | 2)
		f11 := fortFenceState(1 | 4 | 8)
		_ = f9
		e.fillBox(0, 1, 1, 0, 4, 1, f10, f10)
		e.fillBox(0, 3, 4, 0, 4, 4, f10, f10)
		e.fillBox(0, 3, 14, 0, 4, 14, f10, f10)
		e.fillBox(0, 1, 17, 0, 4, 17, f10, f10)
		e.fillBox(4, 1, 1, 4, 4, 1, f11, f11)
		e.fillBox(4, 3, 4, 4, 4, 4, f11, f11)
		e.fillBox(4, 3, 14, 4, 4, 14, f11, f11)
		e.fillBox(4, 1, 17, 4, 4, 17, f11, f11)

	case fortBridgeCrossing: // fhu$a / StartPiece
		e.fillBox(7, 3, 0, 11, 4, 18, bricks, bricks)
		e.fillBox(0, 3, 7, 18, 4, 11, bricks, bricks)
		e.fillBox(8, 5, 0, 10, 7, 18, air, air)
		e.fillBox(0, 5, 8, 18, 7, 10, air, air)
		e.fillBox(7, 5, 0, 7, 5, 7, bricks, bricks)
		e.fillBox(7, 5, 11, 7, 5, 18, bricks, bricks)
		e.fillBox(11, 5, 0, 11, 5, 7, bricks, bricks)
		e.fillBox(11, 5, 11, 11, 5, 18, bricks, bricks)
		e.fillBox(0, 5, 7, 7, 5, 7, bricks, bricks)
		e.fillBox(11, 5, 7, 18, 5, 7, bricks, bricks)
		e.fillBox(0, 5, 11, 7, 5, 11, bricks, bricks)
		e.fillBox(11, 5, 11, 18, 5, 11, bricks, bricks)
		e.fillBox(7, 2, 0, 11, 2, 5, bricks, bricks)
		e.fillBox(7, 2, 13, 11, 2, 18, bricks, bricks)
		e.fillBox(7, 0, 0, 11, 1, 3, bricks, bricks)
		e.fillBox(7, 0, 15, 11, 1, 18, bricks, bricks)
		for x := 7; x <= 11; x++ {
			for z := 0; z <= 2; z++ {
				e.down(x, -1, z, bricks)
				e.down(x, -1, 18-z, bricks)
			}
		}
		e.fillBox(0, 2, 7, 5, 2, 11, bricks, bricks)
		e.fillBox(13, 2, 7, 18, 2, 11, bricks, bricks)
		e.fillBox(0, 0, 7, 3, 1, 11, bricks, bricks)
		e.fillBox(15, 0, 7, 18, 1, 11, bricks, bricks)
		for x := 0; x <= 2; x++ {
			for z := 7; z <= 11; z++ {
				e.down(x, -1, z, bricks)
				e.down(18-x, -1, z, bricks)
			}
		}

	case fortBridgeEndFiller: // fhu$b
		r := newLegacyRandom(int64(data.selfSeed))
		for x := 0; x <= 4; x++ {
			for y := 3; y <= 4; y++ {
				z := r.nextIntBounded(8)
				e.fillBox(x, y, 0, x, y, z, bricks, bricks)
			}
		}
		z11 := r.nextIntBounded(8)
		e.fillBox(0, 5, 0, 0, 5, z11, bricks, bricks)
		z12 := r.nextIntBounded(8)
		e.fillBox(4, 5, 0, 4, 5, z12, bricks, bricks)
		for x := 0; x <= 4; x++ {
			z := r.nextIntBounded(5)
			e.fillBox(x, 2, 0, x, 2, z, bricks, bricks)
		}
		for x := 0; x <= 4; x++ {
			for y := 0; y <= 1; y++ {
				z := r.nextIntBounded(3)
				e.fillBox(x, y, 0, x, y, z, bricks, bricks)
			}
		}

	case fortRoomCrossing: // fhu$o
		e.fillBox(0, 0, 0, 6, 1, 6, bricks, bricks)
		e.fillBox(0, 2, 0, 6, 7, 6, air, air)
		e.fillBox(0, 2, 0, 1, 6, 0, bricks, bricks)
		e.fillBox(0, 2, 6, 1, 6, 6, bricks, bricks)
		e.fillBox(5, 2, 0, 6, 6, 0, bricks, bricks)
		e.fillBox(5, 2, 6, 6, 6, 6, bricks, bricks)
		e.fillBox(0, 2, 0, 0, 6, 1, bricks, bricks)
		e.fillBox(0, 2, 5, 0, 6, 6, bricks, bricks)
		e.fillBox(6, 2, 0, 6, 6, 1, bricks, bricks)
		e.fillBox(6, 2, 5, 6, 6, 6, bricks, bricks)
		f7 := fortFenceState(8 | 2)
		f8 := fortFenceState(1 | 4)
		e.fillBox(2, 6, 0, 4, 6, 0, bricks, bricks)
		e.fillBox(2, 5, 0, 4, 5, 0, f7, f7)
		e.fillBox(2, 6, 6, 4, 6, 6, bricks, bricks)
		e.fillBox(2, 5, 6, 4, 5, 6, f7, f7)
		e.fillBox(0, 6, 2, 0, 6, 4, bricks, bricks)
		e.fillBox(0, 5, 2, 0, 5, 4, f8, f8)
		e.fillBox(6, 6, 2, 6, 6, 4, bricks, bricks)
		e.fillBox(6, 5, 2, 6, 5, 4, f8, f8)
		for x := 0; x <= 6; x++ {
			for z := 0; z <= 6; z++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortStairsRoom: // fhu$p
		e.fillBox(0, 0, 0, 6, 1, 6, bricks, bricks)
		e.fillBox(0, 2, 0, 6, 10, 6, air, air)
		e.fillBox(0, 2, 0, 1, 8, 0, bricks, bricks)
		e.fillBox(5, 2, 0, 6, 8, 0, bricks, bricks)
		e.fillBox(0, 2, 1, 0, 8, 6, bricks, bricks)
		e.fillBox(6, 2, 1, 6, 8, 6, bricks, bricks)
		e.fillBox(1, 2, 6, 5, 8, 6, bricks, bricks)
		f7 := fortFenceState(8 | 2)
		f8 := fortFenceState(1 | 4)
		e.fillBox(0, 3, 2, 0, 5, 4, f8, f8)
		e.fillBox(6, 3, 2, 6, 5, 2, f8, f8)
		e.fillBox(6, 3, 4, 6, 5, 4, f8, f8)
		e.setLocal(5, 2, 5, bricks)
		e.fillBox(4, 2, 5, 4, 3, 5, bricks, bricks)
		e.fillBox(3, 2, 5, 3, 4, 5, bricks, bricks)
		e.fillBox(2, 2, 5, 2, 5, 5, bricks, bricks)
		e.fillBox(1, 2, 5, 1, 6, 5, bricks, bricks)
		e.fillBox(1, 7, 1, 5, 7, 4, bricks, bricks)
		e.fillBox(6, 8, 2, 6, 8, 4, air, air)
		e.fillBox(2, 6, 0, 4, 8, 0, bricks, bricks)
		e.fillBox(2, 5, 0, 4, 5, 0, f7, f7)
		for x := 0; x <= 6; x++ {
			for z := 0; z <= 6; z++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortMonsterThrone: // fhu$l
		e.fillBox(0, 2, 0, 6, 7, 7, air, air)
		e.fillBox(1, 0, 0, 5, 1, 7, bricks, bricks)
		e.fillBox(1, 2, 1, 5, 2, 7, bricks, bricks)
		e.fillBox(1, 3, 2, 5, 3, 7, bricks, bricks)
		e.fillBox(1, 4, 3, 5, 4, 7, bricks, bricks)
		e.fillBox(1, 2, 0, 1, 4, 2, bricks, bricks)
		e.fillBox(5, 2, 0, 5, 4, 2, bricks, bricks)
		e.fillBox(1, 5, 2, 1, 5, 3, bricks, bricks)
		e.fillBox(5, 5, 2, 5, 5, 3, bricks, bricks)
		e.fillBox(0, 5, 3, 0, 5, 8, bricks, bricks)
		e.fillBox(6, 5, 3, 6, 5, 8, bricks, bricks)
		e.fillBox(1, 5, 8, 5, 5, 8, bricks, bricks)
		f7 := fortFenceState(8 | 2)
		f8 := fortFenceState(1 | 4)
		e.setLocal(1, 6, 3, fortFenceState(8))
		e.setLocal(5, 6, 3, fortFenceState(2))
		e.setLocal(0, 6, 3, fortFenceState(2|1))
		e.setLocal(6, 6, 3, fortFenceState(8|1))
		e.fillBox(0, 6, 4, 0, 6, 7, f8, f8)
		e.fillBox(6, 6, 4, 6, 6, 7, f8, f8)
		e.setLocal(0, 6, 8, fortFenceState(2|4))
		e.setLocal(6, 6, 8, fortFenceState(8|4))
		e.fillBox(1, 6, 8, 5, 6, 8, f7, f7)
		e.setLocal(1, 7, 8, fortFenceState(2))
		e.fillBox(2, 7, 8, 4, 7, 8, f7, f7)
		e.setLocal(5, 7, 8, fortFenceState(8))
		e.setLocal(2, 8, 8, fortFenceState(2))
		e.setLocal(3, 8, 8, f7)
		e.setLocal(4, 8, 8, fortFenceState(8))
		e.spawner(3, 5, 5)
		for x := 0; x <= 6; x++ {
			for z := 0; z <= 6; z++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortCastleEntrance: // fhu$f
		e.fillBox(0, 3, 0, 12, 4, 12, bricks, bricks)
		e.fillBox(0, 5, 0, 12, 13, 12, air, air)
		e.fillBox(0, 5, 0, 1, 12, 12, bricks, bricks)
		e.fillBox(11, 5, 0, 12, 12, 12, bricks, bricks)
		e.fillBox(2, 5, 11, 4, 12, 12, bricks, bricks)
		e.fillBox(8, 5, 11, 10, 12, 12, bricks, bricks)
		e.fillBox(5, 9, 11, 7, 12, 12, bricks, bricks)
		e.fillBox(2, 5, 0, 4, 12, 1, bricks, bricks)
		e.fillBox(8, 5, 0, 10, 12, 1, bricks, bricks)
		e.fillBox(5, 9, 0, 7, 12, 1, bricks, bricks)
		e.fillBox(2, 11, 2, 10, 12, 10, bricks, bricks)
		emptyFence := fortFenceState(0)
		e.fillBox(5, 8, 0, 7, 8, 0, emptyFence, emptyFence)
		f7 := fortFenceState(8 | 2)
		f8 := fortFenceState(1 | 4)
		for i := 1; i <= 11; i += 2 {
			e.fillBox(i, 10, 0, i, 11, 0, f7, f7)
			e.fillBox(i, 10, 12, i, 11, 12, f7, f7)
			e.fillBox(0, 10, i, 0, 11, i, f8, f8)
			e.fillBox(12, 10, i, 12, 11, i, f8, f8)
			e.setLocal(i, 13, 0, bricks)
			e.setLocal(i, 13, 12, bricks)
			e.setLocal(0, 13, i, bricks)
			e.setLocal(12, 13, i, bricks)
			if i == 11 {
				continue
			}
			e.setLocal(i+1, 13, 0, f7)
			e.setLocal(i+1, 13, 12, f7)
			e.setLocal(0, 13, i+1, f8)
			e.setLocal(12, 13, i+1, f8)
		}
		e.setLocal(0, 13, 0, fortFenceState(1|2))
		e.setLocal(0, 13, 12, fortFenceState(4|2))
		e.setLocal(12, 13, 12, fortFenceState(4|8))
		e.setLocal(12, 13, 0, fortFenceState(1|8))
		for i := 3; i <= 9; i += 2 {
			fw := fortFenceState(1 | 4 | 8)
			fe := fortFenceState(1 | 4 | 2)
			e.fillBox(1, 7, i, 1, 8, i, fw, fw)
			e.fillBox(11, 7, i, 11, 8, i, fe, fe)
		}
		e.fillBox(4, 2, 0, 8, 2, 12, bricks, bricks)
		e.fillBox(0, 2, 4, 12, 2, 8, bricks, bricks)
		e.fillBox(4, 0, 0, 8, 1, 3, bricks, bricks)
		e.fillBox(4, 0, 9, 8, 1, 12, bricks, bricks)
		e.fillBox(0, 0, 4, 3, 1, 8, bricks, bricks)
		e.fillBox(9, 0, 4, 12, 1, 8, bricks, bricks)
		for x := 4; x <= 8; x++ {
			for z := 0; z <= 2; z++ {
				e.down(x, -1, z, bricks)
				e.down(x, -1, 12-z, bricks)
			}
		}
		for x := 0; x <= 2; x++ {
			for z := 4; z <= 8; z++ {
				e.down(x, -1, z, bricks)
				e.down(12-x, -1, z, bricks)
			}
		}
		e.fillBox(5, 5, 5, 7, 5, 7, bricks, bricks)
		e.fillBox(6, 1, 6, 6, 4, 6, air, air)
		e.setLocal(6, 0, 6, bricks)
		e.setLocal(6, 5, 6, fortLavaState())

	case fortCastleSmallCorridor: // fhu$i
		e.fillBox(0, 0, 0, 4, 1, 4, bricks, bricks)
		e.fillBox(0, 2, 0, 4, 5, 4, air, air)
		f7 := fortFenceState(1 | 4)
		e.fillBox(0, 2, 0, 0, 5, 4, bricks, bricks)
		e.fillBox(4, 2, 0, 4, 5, 4, bricks, bricks)
		e.fillBox(0, 3, 1, 0, 4, 1, f7, f7)
		e.fillBox(0, 3, 3, 0, 4, 3, f7, f7)
		e.fillBox(4, 3, 1, 4, 4, 1, f7, f7)
		e.fillBox(4, 3, 3, 4, 4, 3, f7, f7)
		e.fillBox(0, 6, 0, 4, 6, 4, bricks, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortCastleSmallCorridorRightTurn: // fhu$j
		e.fillBox(0, 0, 0, 4, 1, 4, bricks, bricks)
		e.fillBox(0, 2, 0, 4, 5, 4, air, air)
		f7 := fortFenceState(8 | 2)
		f8 := fortFenceState(1 | 4)
		e.fillBox(0, 2, 0, 0, 5, 4, bricks, bricks)
		e.fillBox(0, 3, 1, 0, 4, 1, f8, f8)
		e.fillBox(0, 3, 3, 0, 4, 3, f8, f8)
		e.fillBox(4, 2, 0, 4, 5, 0, bricks, bricks)
		e.fillBox(1, 2, 4, 4, 5, 4, bricks, bricks)
		e.fillBox(1, 3, 4, 1, 4, 4, f7, f7)
		e.fillBox(3, 3, 4, 3, 4, 4, f7, f7)
		if data.hasChest {
			e.chest(1, 2, 3)
		}
		e.fillBox(0, 6, 0, 4, 6, 4, bricks, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortCastleSmallCorridorLeftTurn: // fhu$h
		e.fillBox(0, 0, 0, 4, 1, 4, bricks, bricks)
		e.fillBox(0, 2, 0, 4, 5, 4, air, air)
		f7 := fortFenceState(8 | 2)
		f8 := fortFenceState(1 | 4)
		e.fillBox(4, 2, 0, 4, 5, 4, bricks, bricks)
		e.fillBox(4, 3, 1, 4, 4, 1, f8, f8)
		e.fillBox(4, 3, 3, 4, 4, 3, f8, f8)
		e.fillBox(0, 2, 0, 0, 5, 0, bricks, bricks)
		e.fillBox(0, 2, 4, 3, 5, 4, bricks, bricks)
		e.fillBox(1, 3, 4, 1, 4, 4, f7, f7)
		e.fillBox(3, 3, 4, 3, 4, 4, f7, f7)
		if data.hasChest {
			e.chest(3, 2, 3)
		}
		e.fillBox(0, 6, 0, 4, 6, 4, bricks, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortCastleCorridorStairs: // fhu$d
		stairs := fortStairsState(fortSouth)
		f8 := fortFenceState(1 | 4)
		for y := 0; y <= 9; y++ {
			y10 := max(1, 7-y)
			y11 := min(max(y10+5, 14-y), 13)
			z := y
			e.fillBox(0, 0, z, 4, y10, z, bricks, bricks)
			e.fillBox(1, y10+1, z, 3, y11-1, z, air, air)
			if y <= 6 {
				e.setLocal(1, y10+1, z, stairs)
				e.setLocal(2, y10+1, z, stairs)
				e.setLocal(3, y10+1, z, stairs)
			}
			e.fillBox(0, y11, z, 4, y11, z, bricks, bricks)
			e.fillBox(0, y10+1, z, 0, y11-1, z, bricks, bricks)
			e.fillBox(4, y10+1, z, 4, y11-1, z, bricks, bricks)
			if y&1 == 0 {
				e.fillBox(0, y10+2, z, 0, y10+3, z, f8, f8)
				e.fillBox(4, y10+2, z, 4, y10+3, z, f8, f8)
			}
			for x := 0; x <= 4; x++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortCastleCorridorTBalcony: // fhu$e
		f7 := fortFenceState(1 | 4)
		f8 := fortFenceState(8 | 2)
		e.fillBox(0, 0, 0, 8, 1, 8, bricks, bricks)
		e.fillBox(0, 2, 0, 8, 5, 8, air, air)
		e.fillBox(0, 6, 0, 8, 6, 5, bricks, bricks)
		e.fillBox(0, 2, 0, 2, 5, 0, bricks, bricks)
		e.fillBox(6, 2, 0, 8, 5, 0, bricks, bricks)
		e.fillBox(1, 3, 0, 1, 4, 0, f8, f8)
		e.fillBox(7, 3, 0, 7, 4, 0, f8, f8)
		e.fillBox(0, 2, 4, 8, 2, 8, bricks, bricks)
		e.fillBox(1, 1, 4, 2, 2, 4, air, air)
		e.fillBox(6, 1, 4, 7, 2, 4, air, air)
		e.fillBox(1, 3, 8, 7, 3, 8, f8, f8)
		e.setLocal(0, 3, 8, fortFenceState(2|4))
		e.setLocal(8, 3, 8, fortFenceState(8|4))
		e.fillBox(0, 3, 6, 0, 3, 7, f7, f7)
		e.fillBox(8, 3, 6, 8, 3, 7, f7, f7)
		e.fillBox(0, 3, 4, 0, 5, 5, bricks, bricks)
		e.fillBox(8, 3, 4, 8, 5, 5, bricks, bricks)
		e.fillBox(1, 3, 5, 2, 5, 5, bricks, bricks)
		e.fillBox(6, 3, 5, 7, 5, 5, bricks, bricks)
		e.fillBox(1, 4, 5, 1, 5, 5, f8, f8)
		e.fillBox(7, 4, 5, 7, 5, 5, f8, f8)
		for z := 0; z <= 5; z++ {
			for x := 0; x <= 8; x++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortCastleSmallCorridorCrossing: // fhu$g
		e.fillBox(0, 0, 0, 4, 1, 4, bricks, bricks)
		e.fillBox(0, 2, 0, 4, 5, 4, air, air)
		e.fillBox(0, 2, 0, 0, 5, 0, bricks, bricks)
		e.fillBox(4, 2, 0, 4, 5, 0, bricks, bricks)
		e.fillBox(0, 2, 4, 0, 5, 4, bricks, bricks)
		e.fillBox(4, 2, 4, 4, 5, 4, bricks, bricks)
		e.fillBox(0, 6, 0, 4, 6, 4, bricks, bricks)
		for x := 0; x <= 4; x++ {
			for z := 0; z <= 4; z++ {
				e.down(x, -1, z, bricks)
			}
		}

	case fortCastleStalkRoom: // fhu$k
		f7 := fortFenceState(8 | 2)
		f8 := fortFenceState(1 | 4)
		f9 := fortFenceState(1 | 4 | 8)
		f10 := fortFenceState(1 | 4 | 2)
		e.fillBox(0, 3, 0, 12, 4, 12, bricks, bricks)
		e.fillBox(0, 5, 0, 12, 13, 12, air, air)
		e.fillBox(0, 5, 0, 1, 12, 12, bricks, bricks)
		e.fillBox(11, 5, 0, 12, 12, 12, bricks, bricks)
		e.fillBox(2, 5, 11, 4, 12, 12, bricks, bricks)
		e.fillBox(8, 5, 11, 10, 12, 12, bricks, bricks)
		e.fillBox(5, 9, 11, 7, 12, 12, bricks, bricks)
		e.fillBox(2, 5, 0, 4, 12, 1, bricks, bricks)
		e.fillBox(8, 5, 0, 10, 12, 1, bricks, bricks)
		e.fillBox(5, 9, 0, 7, 12, 1, bricks, bricks)
		e.fillBox(2, 11, 2, 10, 12, 10, bricks, bricks)
		for i := 1; i <= 11; i += 2 {
			e.fillBox(i, 10, 0, i, 11, 0, f7, f7)
			e.fillBox(i, 10, 12, i, 11, 12, f7, f7)
			e.fillBox(0, 10, i, 0, 11, i, f8, f8)
			e.fillBox(12, 10, i, 12, 11, i, f8, f8)
			e.setLocal(i, 13, 0, bricks)
			e.setLocal(i, 13, 12, bricks)
			e.setLocal(0, 13, i, bricks)
			e.setLocal(12, 13, i, bricks)
			if i == 11 {
				continue
			}
			e.setLocal(i+1, 13, 0, f7)
			e.setLocal(i+1, 13, 12, f7)
			e.setLocal(0, 13, i+1, f8)
			e.setLocal(12, 13, i+1, f8)
		}
		e.setLocal(0, 13, 0, fortFenceState(1|2))
		e.setLocal(0, 13, 12, fortFenceState(4|2))
		e.setLocal(12, 13, 12, fortFenceState(4|8))
		e.setLocal(12, 13, 0, fortFenceState(1|8))
		for i := 3; i <= 9; i += 2 {
			e.fillBox(1, 7, i, 1, 8, i, f9, f9)
			e.fillBox(11, 7, i, 11, 8, i, f10, f10)
		}
		stairsN := fortStairsState(fortNorth)
		for i := 0; i <= 6; i++ {
			j := i + 4
			for x := 5; x <= 7; x++ {
				e.setLocal(x, 5+i, j, stairsN)
			}
			if j >= 5 && j <= 8 {
				e.fillBox(5, 5, j, 7, i+4, j, bricks, bricks)
			} else if j >= 9 && j <= 10 {
				e.fillBox(5, 8, j, 7, i+4, j, bricks, bricks)
			}
			if i < 1 {
				continue
			}
			e.fillBox(5, 6+i, j, 7, 9+i, j, air, air)
		}
		for x := 5; x <= 7; x++ {
			e.setLocal(x, 12, 11, stairsN)
		}
		e.fillBox(5, 6, 7, 5, 7, 7, f10, f10)
		e.fillBox(7, 6, 7, 7, 7, 7, f9, f9)
		e.fillBox(5, 13, 12, 7, 13, 12, air, air)
		e.fillBox(2, 5, 2, 3, 5, 3, bricks, bricks)
		e.fillBox(2, 5, 9, 3, 5, 10, bricks, bricks)
		e.fillBox(2, 5, 4, 2, 5, 8, bricks, bricks)
		e.fillBox(9, 5, 2, 10, 5, 3, bricks, bricks)
		e.fillBox(9, 5, 9, 10, 5, 10, bricks, bricks)
		e.fillBox(10, 5, 4, 10, 5, 8, bricks, bricks)
		stairsE := fortStairsState(fortEast)
		stairsW := fortStairsState(fortWest)
		for _, pos := range [4][2]int{{4, 2}, {4, 3}, {4, 9}, {4, 10}} {
			e.setLocal(pos[0], 5, pos[1], stairsW)
		}
		for _, pos := range [4][2]int{{8, 2}, {8, 3}, {8, 9}, {8, 10}} {
			e.setLocal(pos[0], 5, pos[1], stairsE)
		}
		soul := fortSoulSandState()
		wart := fortNetherWartState()
		e.fillBox(3, 4, 4, 4, 4, 8, soul, soul)
		e.fillBox(8, 4, 4, 9, 4, 8, soul, soul)
		e.fillBox(3, 5, 4, 4, 5, 8, wart, wart)
		e.fillBox(8, 5, 4, 9, 5, 8, wart, wart)
		e.fillBox(4, 2, 0, 8, 2, 12, bricks, bricks)
		e.fillBox(0, 2, 4, 12, 2, 8, bricks, bricks)
		e.fillBox(4, 0, 0, 8, 1, 3, bricks, bricks)
		e.fillBox(4, 0, 9, 8, 1, 12, bricks, bricks)
		e.fillBox(0, 0, 4, 3, 1, 8, bricks, bricks)
		e.fillBox(9, 0, 4, 12, 1, 8, bricks, bricks)
		for x := 4; x <= 8; x++ {
			for z := 0; z <= 2; z++ {
				e.down(x, -1, z, bricks)
				e.down(x, -1, 12-z, bricks)
			}
		}
		for x := 0; x <= 2; x++ {
			for z := 4; z <= 8; z++ {
				e.down(x, -1, z, bricks)
				e.down(12-x, -1, z, bricks)
			}
		}
	}
}
