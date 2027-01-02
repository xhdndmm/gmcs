//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// stronghold_exact.go 按 1.21.11 反编译 StrongholdStructure（fih）与
// StrongholdPieces（fig）逐段移植要塞生成：起点重试循环、setLargeFeatureSeed、
// 11 类加权房间 + 起点楼梯 + 填充走廊、碰撞与深度约束、moveBelowSeaLevel 抬升，
// 以及逐区块 postProcess 放置与共享随机流消费。

type shPieceKind uint8

const (
	shStart shPieceKind = iota
	shStraight
	shPrisonHall
	shLeftTurn
	shRightTurn
	shRoomCrossing
	shStraightStairsDown
	shStairsDown
	shFiveCrossing
	shChestCorridor
	shLibrary
	shPortalRoom
	shFillerCorridor
)

type shDoorType uint8

const (
	shDoorOpening shDoorType = iota
	shDoorWood
	shDoorGrates
	shDoorIron
)

type strongholdPieceData struct {
	kind      shPieceKind
	dir       fortDir
	box       fortBox
	genDepth  int
	entryDoor shDoorType
	// Piece-specific flags matching StrongholdPieces NBT fields
	leftExit  bool // Straight: Left; FiveCrossing: leftLow
	rightExit bool // Straight: Right; FiveCrossing: rightLow
	leftHigh  bool // FiveCrossing: leftHigh
	rightHigh bool // FiveCrossing: rightHigh
	roomType  int  // RoomCrossing: Type (0..4)
	isSource  bool // StairsDown/Start: Source
	isTall    bool // Library: Tall
	steps     int  // FillerCorridor: Steps
}

type shWeight struct {
	kind          shPieceKind
	weight        int
	placeCount    int
	maxPlaceCount int
	minGenDepth   int // Library: >4, PortalRoom: >5
}

func (w *shWeight) doPlace(genDepth int) bool {
	if w.maxPlaceCount != 0 && w.placeCount >= w.maxPlaceCount {
		return false
	}
	if w.minGenDepth > 0 && genDepth <= w.minGenDepth {
		return false
	}
	return true
}

func (w *shWeight) isValid() bool {
	return w.maxPlaceCount == 0 || w.placeCount < w.maxPlaceCount
}

type shGenerator struct {
	weightsBuf      [11]shWeight
	r2103WeightsPtr [11]*shWeight
	weights         []*shWeight
	totalWeight     int
	imposedPiece    shPieceKind // 0 means none (shStart is never imposed)
	previous        *shWeight
	portalRoom      *strongholdPieceData
	startBox        fortBox
	pieces          []*strongholdPieceData
	r2103Boxes      []fortBox
	pending         []*strongholdPieceData
}

func (g *shGenerator) r2103AddPiece(p *strongholdPieceData) {
	g.pieces = append(g.pieces, p)
	g.r2103Boxes = append(g.r2103Boxes, p.box)
}

func newShGenerator() *shGenerator {
	g := &shGenerator{
		weightsBuf: [11]shWeight{
			{kind: shStraight, weight: 40, maxPlaceCount: 0},
			{kind: shPrisonHall, weight: 5, maxPlaceCount: 5},
			{kind: shLeftTurn, weight: 20, maxPlaceCount: 0},
			{kind: shRightTurn, weight: 20, maxPlaceCount: 0},
			{kind: shRoomCrossing, weight: 10, maxPlaceCount: 6},
			{kind: shStraightStairsDown, weight: 5, maxPlaceCount: 5},
			{kind: shStairsDown, weight: 5, maxPlaceCount: 5},
			{kind: shFiveCrossing, weight: 5, maxPlaceCount: 4},
			{kind: shChestCorridor, weight: 5, maxPlaceCount: 4},
			{kind: shLibrary, weight: 10, maxPlaceCount: 2, minGenDepth: 4},
			{kind: shPortalRoom, weight: 20, maxPlaceCount: 1, minGenDepth: 5},
		},
		pieces:     make([]*strongholdPieceData, 0, 32),
		r2103Boxes: make([]fortBox, 0, 32),
		pending:    make([]*strongholdPieceData, 0, 32),
	}
	for i := range g.weightsBuf {
		g.r2103WeightsPtr[i] = &g.weightsBuf[i]
	}
	g.weights = g.r2103WeightsPtr[:]
	return g
}

func (g *shGenerator) updatePieceWeight() bool {
	hasAny := false
	g.totalWeight = 0
	for _, w := range g.weights {
		if w.maxPlaceCount > 0 && w.placeCount < w.maxPlaceCount {
			hasAny = true
		}
		g.totalWeight += w.weight
	}
	return hasAny
}

func (g *shGenerator) findCollision(box fortBox) *strongholdPieceData {
	if len(g.r2103Boxes) == len(g.pieces) {
		for i := range g.r2103Boxes {
			if g.r2103Boxes[i].intersects(box) {
				return g.pieces[i]
			}
		}
		return nil
	}
	for _, p := range g.pieces {
		if p.box.intersects(box) {
			return p
		}
	}
	return nil
}

func shRandomSmallDoor(random *legacyRandom) shDoorType {
	switch random.nextIntBounded(5) {
	case 2:
		return shDoorWood
	case 3:
		return shDoorGrates
	case 4:
		return shDoorIron
	default:
		return shDoorOpening
	}
}

func shIsOkBox(box fortBox) bool {
	return box.minY > 10
}

func (g *shGenerator) findAndCreatePiece(kind shPieceKind, random *legacyRandom, x, y, z int, dir fortDir, genDepth int) *strongholdPieceData {
	switch kind {
	case shStraight:
		box := fortBoundBox(x, y, z, -1, -1, 0, 5, 5, 7, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shStraight, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
			leftExit:  random.nextIntBounded(2) == 0,
			rightExit: random.nextIntBounded(2) == 0,
		}
	case shPrisonHall:
		box := fortBoundBox(x, y, z, -1, -1, 0, 9, 5, 11, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shPrisonHall, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
		}
	case shLeftTurn:
		box := fortBoundBox(x, y, z, -1, -1, 0, 5, 5, 5, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shLeftTurn, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
		}
	case shRightTurn:
		box := fortBoundBox(x, y, z, -1, -1, 0, 5, 5, 5, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shRightTurn, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
		}
	case shRoomCrossing:
		box := fortBoundBox(x, y, z, -4, -1, 0, 11, 7, 11, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shRoomCrossing, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
			roomType:  random.nextIntBounded(5),
		}
	case shStraightStairsDown:
		box := fortBoundBox(x, y, z, -1, -7, 0, 5, 11, 8, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shStraightStairsDown, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
		}
	case shStairsDown:
		box := fortBoundBox(x, y, z, -1, -7, 0, 5, 11, 5, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shStairsDown, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
		}
	case shFiveCrossing:
		box := fortBoundBox(x, y, z, -4, -3, 0, 10, 9, 11, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shFiveCrossing, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
			leftExit:  random.nextBoolean(),
			leftHigh:  random.nextBoolean(),
			rightExit: random.nextBoolean(),
			rightHigh: random.nextIntBounded(3) > 0,
		}
	case shChestCorridor:
		box := fortBoundBox(x, y, z, -1, -1, 0, 5, 5, 7, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shChestCorridor, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
		}
	case shLibrary:
		box := fortBoundBox(x, y, z, -4, -1, 0, 14, 11, 15, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			box = fortBoundBox(x, y, z, -4, -1, 0, 14, 6, 15, dir)
			if !shIsOkBox(box) || g.findCollision(box) != nil {
				return nil
			}
		}
		return &strongholdPieceData{
			kind: shLibrary, dir: dir, box: box, genDepth: genDepth,
			entryDoor: shRandomSmallDoor(random),
			isTall:    (box.maxY - box.minY + 1) > 6,
		}
	case shPortalRoom:
		box := fortBoundBox(x, y, z, -4, -1, 0, 11, 8, 16, dir)
		if !shIsOkBox(box) || g.findCollision(box) != nil {
			return nil
		}
		return &strongholdPieceData{
			kind: shPortalRoom, dir: dir, box: box, genDepth: genDepth,
		}
	}
	return nil
}

func (g *shGenerator) findFillerCorridorBox(x, y, z int, dir fortDir) (fortBox, bool) {
	box := fortBoundBox(x, y, z, -1, -1, 0, 5, 5, 4, dir)
	coll := g.findCollision(box)
	if coll == nil {
		return fortBox{}, false
	}
	if coll.box.minY == box.minY {
		for depth := 2; depth >= 1; depth-- {
			box = fortBoundBox(x, y, z, -1, -1, 0, 5, 5, depth, dir)
			if !coll.box.intersects(box) {
				return fortBoundBox(x, y, z, -1, -1, 0, 5, 5, depth+1, dir), true
			}
		}
	}
	return fortBox{}, false
}

func (g *shGenerator) generatePieceFromSmallDoor(random *legacyRandom, x, y, z int, dir fortDir, genDepth int) *strongholdPieceData {
	if !g.updatePieceWeight() {
		return nil
	}
	if g.imposedPiece != shStart {
		kind := g.imposedPiece
		g.imposedPiece = shStart
		if p := g.findAndCreatePiece(kind, random, x, y, z, dir, genDepth); p != nil {
			return p
		}
	}
	for attempt := 0; attempt < 5; attempt++ {
		if g.totalWeight <= 0 {
			break
		}
		n := random.nextIntBounded(g.totalWeight)
		for i := 0; i < len(g.weights); i++ {
			w := g.weights[i]
			n -= w.weight
			if n >= 0 {
				continue
			}
			if !w.doPlace(genDepth) || w == g.previous {
				break
			}
			p := g.findAndCreatePiece(w.kind, random, x, y, z, dir, genDepth)
			if p == nil {
				continue
			}
			w.placeCount++
			g.previous = w
			if !w.isValid() {
				g.weights = append(g.weights[:i], g.weights[i+1:]...)
			}
			return p
		}
	}
	if box, ok := g.findFillerCorridorBox(x, y, z, dir); ok && box.minY > 1 {
		steps := box.maxX - box.minX + 1
		if dir == fortNorth || dir == fortSouth {
			steps = box.maxZ - box.minZ + 1
		}
		return &strongholdPieceData{
			kind: shFillerCorridor, dir: dir, box: box, genDepth: genDepth,
			steps: steps,
		}
	}
	return nil
}

func (g *shGenerator) generateAndAddPiece(random *legacyRandom, x, y, z int, dir fortDir, genDepth int) {
	if genDepth > 50 {
		return
	}
	if absInt(x-g.startBox.minX) > 112 || absInt(z-g.startBox.minZ) > 112 {
		return
	}
	p := g.generatePieceFromSmallDoor(random, x, y, z, dir, genDepth+1)
	if p != nil {
		g.r2103AddPiece(p)
		g.pending = append(g.pending, p)
	}
}

func (g *shGenerator) childForward(p *strongholdPieceData, random *legacyRandom, xOff, yOff int) {
	switch p.dir {
	case fortNorth:
		g.generateAndAddPiece(random, p.box.minX+xOff, p.box.minY+yOff, p.box.minZ-1, p.dir, p.genDepth)
	case fortSouth:
		g.generateAndAddPiece(random, p.box.minX+xOff, p.box.minY+yOff, p.box.maxZ+1, p.dir, p.genDepth)
	case fortWest:
		g.generateAndAddPiece(random, p.box.minX-1, p.box.minY+yOff, p.box.minZ+xOff, p.dir, p.genDepth)
	case fortEast:
		g.generateAndAddPiece(random, p.box.maxX+1, p.box.minY+yOff, p.box.minZ+xOff, p.dir, p.genDepth)
	}
}

func (g *shGenerator) childLeft(p *strongholdPieceData, random *legacyRandom, yOff, zOff int) {
	switch p.dir {
	case fortNorth, fortSouth:
		g.generateAndAddPiece(random, p.box.minX-1, p.box.minY+yOff, p.box.minZ+zOff, fortWest, p.genDepth)
	case fortWest, fortEast:
		g.generateAndAddPiece(random, p.box.minX+zOff, p.box.minY+yOff, p.box.minZ-1, fortNorth, p.genDepth)
	}
}

func (g *shGenerator) childRight(p *strongholdPieceData, random *legacyRandom, yOff, zOff int) {
	switch p.dir {
	case fortNorth, fortSouth:
		g.generateAndAddPiece(random, p.box.maxX+1, p.box.minY+yOff, p.box.minZ+zOff, fortEast, p.genDepth)
	case fortWest, fortEast:
		g.generateAndAddPiece(random, p.box.minX+zOff, p.box.minY+yOff, p.box.maxZ+1, fortSouth, p.genDepth)
	}
}

func (g *shGenerator) addChildren(p *strongholdPieceData, random *legacyRandom) {
	switch p.kind {
	case shStart, shStairsDown:
		if p.isSource {
			g.imposedPiece = shFiveCrossing
		}
		g.childForward(p, random, 1, 1)
	case shStraight:
		g.childForward(p, random, 1, 1)
		if p.leftExit {
			g.childLeft(p, random, 1, 2)
		}
		if p.rightExit {
			g.childRight(p, random, 1, 2)
		}
	case shPrisonHall, shStraightStairsDown, shChestCorridor:
		g.childForward(p, random, 1, 1)
	case shLeftTurn:
		if p.dir == fortNorth || p.dir == fortEast {
			g.childLeft(p, random, 1, 1)
		} else {
			g.childRight(p, random, 1, 1)
		}
	case shRightTurn:
		if p.dir == fortNorth || p.dir == fortEast {
			g.childRight(p, random, 1, 1)
		} else {
			g.childLeft(p, random, 1, 1)
		}
	case shRoomCrossing:
		g.childForward(p, random, 4, 1)
		g.childLeft(p, random, 1, 4)
		g.childRight(p, random, 1, 4)
	case shFiveCrossing:
		zOffA, zOffB := 3, 5
		if p.dir == fortWest || p.dir == fortNorth {
			zOffA = 8 - zOffA
			zOffB = 8 - zOffB
		}
		g.childForward(p, random, 5, 1)
		if p.leftExit {
			g.childLeft(p, random, zOffA, 1)
		}
		if p.leftHigh {
			g.childLeft(p, random, zOffB, 7)
		}
		if p.rightExit {
			g.childRight(p, random, zOffA, 1)
		}
		if p.rightHigh {
			g.childRight(p, random, zOffB, 7)
		}
	case shPortalRoom:
		g.portalRoom = p
	}
}

func (r *structureRuntime) buildStronghold(seed int64, originX, originZ int, router *Router) *structureStart {
	seaLevel := 63
	minY := -64
	if router != nil {
		if router.setting.SeaLevel != 0 {
			seaLevel = router.setting.SeaLevel
		}
		if router.setting.MinY != 0 {
			minY = router.setting.MinY
		}
	}
	random := newLegacyRandom(0)
	var gen *shGenerator
	const maxStrongholdAttempts = 1024
	for attempt := 0; attempt < maxStrongholdAttempts; attempt++ {
		random.setLargeFeatureSeed(seed+int64(attempt), originX, originZ)
		gen = newShGenerator()
		dir := fortDir(random.nextIntBounded(4))
		sx, sz := originX*16+2, originZ*16+2
		startBox := fortBox{minX: sx, minY: 64, minZ: sz, maxX: sx + 4, maxY: 74, maxZ: sz + 4}
		startPiece := &strongholdPieceData{
			kind: shStart, dir: dir, box: startBox, genDepth: 0,
			entryDoor: shDoorOpening, isSource: true,
		}
		gen.startBox = startBox
		gen.r2103AddPiece(startPiece)
		gen.addChildren(startPiece, random)
		for len(gen.pending) > 0 {
			idx := random.nextIntBounded(len(gen.pending))
			next := gen.pending[idx]
			gen.pending = append(gen.pending[:idx], gen.pending[idx+1:]...)
			gen.addChildren(next, random)
		}
		// StructurePiecesBuilder.moveBelowSeaLevel(seaLevel, minY, random, 10)
		if len(gen.pieces) > 0 {
			allBox := gen.pieces[0].box
			for _, p := range gen.pieces[1:] {
				if p.box.minX < allBox.minX {
					allBox.minX = p.box.minX
				}
				if p.box.minY < allBox.minY {
					allBox.minY = p.box.minY
				}
				if p.box.minZ < allBox.minZ {
					allBox.minZ = p.box.minZ
				}
				if p.box.maxX > allBox.maxX {
					allBox.maxX = p.box.maxX
				}
				if p.box.maxY > allBox.maxY {
					allBox.maxY = p.box.maxY
				}
				if p.box.maxZ > allBox.maxZ {
					allBox.maxZ = p.box.maxZ
				}
			}
			maxY := seaLevel - 10
			yPos := (allBox.maxY - allBox.minY + 1) + minY + 1
			if yPos < maxY {
				yPos += random.nextIntBounded(maxY - yPos)
			}
			dy := yPos - allBox.maxY
			for _, p := range gen.pieces {
				p.box.minY += dy
				p.box.maxY += dy
			}
		}
		if len(gen.pieces) > 0 && gen.portalRoom != nil {
			break
		}
	}

	start := &structureStart{pieces: make([]structurePiece, 0, len(gen.pieces))}
	for _, p := range gen.pieces {
		start.pieces = append(start.pieces, structurePiece{
			name:              "minecraft:stronghold",
			origin:            [3]int{p.box.minX, p.box.minY, p.box.minZ},
			size:              [3]int{p.box.maxX - p.box.minX + 1, p.box.maxY - p.box.minY + 1, p.box.maxZ - p.box.minZ + 1},
			terrainAdaptation: "minecraft:bury",
			beardBoxes: []beardBox{{
				MinX: p.box.minX, MinY: p.box.minY, MinZ: p.box.minZ,
				MaxX: p.box.maxX, MaxY: p.box.maxY, MaxZ: p.box.maxZ,
			}},
			stronghold: p,
		})
	}
	return start
}

// --- Post-process placement (exact mirror of StrongholdPieces.*.postProcess) ---

type shEmitter struct {
	chunk *GeneratedChunk
	data  *strongholdPieceData
}

func (e *shEmitter) worldPos(lx, ly, lz int) (int, int, int) {
	return pieceWorldPos(e.data.box, e.data.dir, lx, ly, lz)
}

func shTransformState(state SurfaceBlock, dir fortDir) SurfaceBlock {
	if len(state.Properties) == 0 {
		return state
	}
	switch dir {
	case fortSouth:
		return rotateMansionBlock(state, rotateNone, false, true)
	case fortWest:
		return rotateMansionBlock(state, rotateClockwise90, false, true)
	case fortEast:
		return rotateMansionBlock(state, rotateClockwise90, false, false)
	default: // fortNorth
		return state
	}
}

func (e *shEmitter) getBlock(lx, ly, lz int) SurfaceBlock {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return airState
	}
	return e.chunk.BlockAt(wx, wy, wz)
}

func (e *shEmitter) placeBlock(lx, ly, lz int, state SurfaceBlock) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	e.chunk.SetBlock(wx, wy, wz, shTransformState(state, e.data.dir))
}

func (e *shEmitter) fillBox(x1, y1, z1, x2, y2, z2 int, boundary, inside SurfaceBlock, skipAir bool) {
	for y := y1; y <= y2; y++ {
		for z := z1; z <= z2; z++ {
			for x := x1; x <= x2; x++ {
				if skipAir && e.getBlock(x, y, z).IsAir() {
					continue
				}
				if y == y1 || y == y2 || x == x1 || x == x2 || z == z1 || z == z2 {
					e.placeBlock(x, y, z, boundary)
				} else {
					e.placeBlock(x, y, z, inside)
				}
			}
		}
	}
}

var (
	shStoneBricksState    = SurfaceBlock{Name: "minecraft:stone_bricks"}
	shMossyBricksState    = SurfaceBlock{Name: "minecraft:mossy_stone_bricks"}
	shCrackedBricksState  = SurfaceBlock{Name: "minecraft:cracked_stone_bricks"}
	shInfestedBricksState = SurfaceBlock{Name: "minecraft:infested_stone_bricks"}
	shCobbleState         = SurfaceBlock{Name: "minecraft:cobblestone"}
	shOakPlanksState      = SurfaceBlock{Name: "minecraft:oak_planks"}
	shBookshelfState      = SurfaceBlock{Name: "minecraft:bookshelf"}
	shCobwebState         = SurfaceBlock{Name: "minecraft:cobweb"}
	shTorchState          = SurfaceBlock{Name: "minecraft:torch"}
	shWaterState          = SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}
	shLavaState           = SurfaceBlock{Name: "minecraft:lava", Properties: map[string]string{"level": "0"}}
	shEndPortalState      = SurfaceBlock{Name: "minecraft:end_portal"}
	shSmoothSlabState     = SurfaceBlock{Name: "minecraft:smooth_stone_slab", Properties: map[string]string{"type": "bottom", "waterlogged": "false"}}
	shDoubleSmoothSlab    = SurfaceBlock{Name: "minecraft:smooth_stone_slab", Properties: map[string]string{"type": "double", "waterlogged": "false"}}
	shStoneBrickSlabState = SurfaceBlock{Name: "minecraft:stone_brick_slab", Properties: map[string]string{"type": "bottom", "waterlogged": "false"}}
)

func shSmoothStoneNext(random *legacyRandom, isEdge bool) SurfaceBlock {
	if !isEdge {
		return caveAirState
	}
	f := random.nextFloat()
	if f < 0.2 {
		return shCrackedBricksState
	}
	if f < 0.5 {
		return shMossyBricksState
	}
	if f < 0.55 {
		return shInfestedBricksState
	}
	return shStoneBricksState
}

func (e *shEmitter) fillSmoothStone(x1, y1, z1, x2, y2, z2 int, skipAir bool, random *legacyRandom) {
	for y := y1; y <= y2; y++ {
		for z := z1; z <= z2; z++ {
			for x := x1; x <= x2; x++ {
				if skipAir && e.getBlock(x, y, z).IsAir() {
					continue
				}
				isEdge := y == y1 || y == y2 || x == x1 || x == x2 || z == z1 || z == z2
				e.placeBlock(x, y, z, shSmoothStoneNext(random, isEdge))
			}
		}
	}
}

func (e *shEmitter) maybeBox(random *legacyRandom, prob float32, x1, y1, z1, x2, y2, z2 int, boundary, inside SurfaceBlock) {
	for y := y1; y <= y2; y++ {
		for z := z1; z <= z2; z++ {
			for x := x1; x <= x2; x++ {
				if random.nextFloat() > prob {
					continue
				}
				if y == y1 || y == y2 || x == x1 || x == x2 || z == z1 || z == z2 {
					e.placeBlock(x, y, z, boundary)
				} else {
					e.placeBlock(x, y, z, inside)
				}
			}
		}
	}
}

func (e *shEmitter) maybeBlock(random *legacyRandom, prob float32, lx, ly, lz int, state SurfaceBlock) {
	if random.nextFloat() < prob {
		e.placeBlock(lx, ly, lz, state)
	}
}

func (e *shEmitter) createChest(random *legacyRandom, lx, ly, lz int, lootTable string) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) || e.chunk.BlockAt(wx, wy, wz).Name == "minecraft:chest" {
		return
	}
	state := fortChestState(e.chunk, wx, wy, wz)
	e.chunk.SetBlock(wx, wy, wz, state)
	lootSeed := random.nextLong()
	e.chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
		Type:      "minecraft:chest",
		LootTable: lootTable,
		Data:      nbtCompound{"id": "minecraft:chest", "LootTable": lootTable, "LootTableSeed": lootSeed},
	})
}

var (
	shWallTorchNorth   = SurfaceBlock{Name: "minecraft:wall_torch", Properties: map[string]string{"facing": "north"}}
	shWallTorchSouth   = SurfaceBlock{Name: "minecraft:wall_torch", Properties: map[string]string{"facing": "south"}}
	shWallTorchEast    = SurfaceBlock{Name: "minecraft:wall_torch", Properties: map[string]string{"facing": "east"}}
	shWallTorchWest    = SurfaceBlock{Name: "minecraft:wall_torch", Properties: map[string]string{"facing": "west"}}
	shLadderNorth      = SurfaceBlock{Name: "minecraft:ladder", Properties: map[string]string{"facing": "north", "waterlogged": "false"}}
	shLadderSouth      = SurfaceBlock{Name: "minecraft:ladder", Properties: map[string]string{"facing": "south", "waterlogged": "false"}}
	shLadderEast       = SurfaceBlock{Name: "minecraft:ladder", Properties: map[string]string{"facing": "east", "waterlogged": "false"}}
	shLadderWest       = SurfaceBlock{Name: "minecraft:ladder", Properties: map[string]string{"facing": "west", "waterlogged": "false"}}
	shStoneButtonNorth = SurfaceBlock{Name: "minecraft:stone_button", Properties: map[string]string{"face": "wall", "facing": "north", "powered": "false"}}
	shStoneButtonSouth = SurfaceBlock{Name: "minecraft:stone_button", Properties: map[string]string{"face": "wall", "facing": "south", "powered": "false"}}
	shStoneButtonEast  = SurfaceBlock{Name: "minecraft:stone_button", Properties: map[string]string{"face": "wall", "facing": "east", "powered": "false"}}
	shStoneButtonWest  = SurfaceBlock{Name: "minecraft:stone_button", Properties: map[string]string{"face": "wall", "facing": "west", "powered": "false"}}
)

func shWallTorch(facing string) SurfaceBlock {
	switch facing {
	case "north":
		return shWallTorchNorth
	case "south":
		return shWallTorchSouth
	case "east":
		return shWallTorchEast
	case "west":
		return shWallTorchWest
	}
	return SurfaceBlock{Name: "minecraft:wall_torch", Properties: map[string]string{"facing": facing}}
}

func shIronBars(n, ea, s, w bool) SurfaceBlock {
	return SurfaceBlock{
		Name: "minecraft:iron_bars",
		Properties: map[string]string{
			"north": fortBoolString(n), "east": fortBoolString(ea),
			"south": fortBoolString(s), "west": fortBoolString(w),
			"waterlogged": "false",
		},
	}
}

func shOakFence(n, ea, s, w bool) SurfaceBlock {
	return SurfaceBlock{
		Name: "minecraft:oak_fence",
		Properties: map[string]string{
			"north": fortBoolString(n), "east": fortBoolString(ea),
			"south": fortBoolString(s), "west": fortBoolString(w),
			"waterlogged": "false",
		},
	}
}

func shDoor(name, facing, half string) SurfaceBlock {
	return SurfaceBlock{
		Name: name,
		Properties: map[string]string{
			"facing": facing, "half": half, "hinge": "left", "open": "false", "powered": "false",
		},
	}
}

func shLadder(facing string) SurfaceBlock {
	switch facing {
	case "north":
		return shLadderNorth
	case "south":
		return shLadderSouth
	case "east":
		return shLadderEast
	case "west":
		return shLadderWest
	}
	return SurfaceBlock{Name: "minecraft:ladder", Properties: map[string]string{"facing": facing, "waterlogged": "false"}}
}

func shStairs(name, facing string) SurfaceBlock {
	return SurfaceBlock{Name: name, Properties: map[string]string{"facing": facing, "half": "bottom", "shape": "straight", "waterlogged": "false"}}
}

func shStoneButton(facing string) SurfaceBlock {
	switch facing {
	case "north":
		return shStoneButtonNorth
	case "south":
		return shStoneButtonSouth
	case "east":
		return shStoneButtonEast
	case "west":
		return shStoneButtonWest
	}
	return SurfaceBlock{Name: "minecraft:stone_button", Properties: map[string]string{"face": "wall", "facing": facing, "powered": "false"}}
}

func shEndPortalFrame(facing string, eye bool) SurfaceBlock {
	return SurfaceBlock{Name: "minecraft:end_portal_frame", Properties: map[string]string{"facing": facing, "eye": fortBoolString(eye)}}
}

func (e *shEmitter) generateSmallDoor(door shDoorType, x, y, z int) {
	switch door {
	case shDoorOpening:
		e.fillBox(x, y, z, x+2, y+2, z, caveAirState, caveAirState, false)
	case shDoorWood:
		e.placeBlock(x, y, z, shStoneBricksState)
		e.placeBlock(x, y+1, z, shStoneBricksState)
		e.placeBlock(x, y+2, z, shStoneBricksState)
		e.placeBlock(x+1, y+2, z, shStoneBricksState)
		e.placeBlock(x+2, y+2, z, shStoneBricksState)
		e.placeBlock(x+2, y+1, z, shStoneBricksState)
		e.placeBlock(x+2, y, z, shStoneBricksState)
		e.placeBlock(x+1, y, z, shDoor("minecraft:oak_door", "north", "lower"))
		e.placeBlock(x+1, y+1, z, shDoor("minecraft:oak_door", "north", "upper"))
	case shDoorGrates:
		e.placeBlock(x+1, y, z, caveAirState)
		e.placeBlock(x+1, y+1, z, caveAirState)
		e.placeBlock(x, y, z, shIronBars(false, false, false, true))
		e.placeBlock(x, y+1, z, shIronBars(false, false, false, true))
		e.placeBlock(x, y+2, z, shIronBars(false, true, false, true))
		e.placeBlock(x+1, y+2, z, shIronBars(false, true, false, true))
		e.placeBlock(x+2, y+2, z, shIronBars(false, true, false, true))
		e.placeBlock(x+2, y+1, z, shIronBars(false, true, false, false))
		e.placeBlock(x+2, y, z, shIronBars(false, true, false, false))
	case shDoorIron:
		e.placeBlock(x, y, z, shStoneBricksState)
		e.placeBlock(x, y+1, z, shStoneBricksState)
		e.placeBlock(x, y+2, z, shStoneBricksState)
		e.placeBlock(x+1, y+2, z, shStoneBricksState)
		e.placeBlock(x+2, y+2, z, shStoneBricksState)
		e.placeBlock(x+2, y+1, z, shStoneBricksState)
		e.placeBlock(x+2, y, z, shStoneBricksState)
		e.placeBlock(x+1, y, z, shDoor("minecraft:iron_door", "north", "lower"))
		e.placeBlock(x+1, y+1, z, shDoor("minecraft:iron_door", "north", "upper"))
		e.placeBlock(x+2, y+1, z+1, shStoneButton("north"))
		e.placeBlock(x+2, y+1, z-1, shStoneButton("south"))
	}
}

func placeStrongholdPiece(chunk *GeneratedChunk, piece structurePiece, random *legacyRandom) {
	if chunk == nil || piece.stronghold == nil {
		return
	}
	if random == nil {
		random = newLegacyRandom(0)
	}
	e := &shEmitter{chunk: chunk, data: piece.stronghold}
	d := piece.stronghold
	switch d.kind {
	case shStraight:
		e.fillSmoothStone(0, 0, 0, 4, 4, 6, true, random)
		e.generateSmallDoor(d.entryDoor, 1, 1, 0)
		e.generateSmallDoor(shDoorOpening, 1, 1, 6)
		torchE := shWallTorch("east")
		torchW := shWallTorch("west")
		e.maybeBlock(random, 0.1, 1, 2, 1, torchE)
		e.maybeBlock(random, 0.1, 3, 2, 1, torchW)
		e.maybeBlock(random, 0.1, 1, 2, 5, torchE)
		e.maybeBlock(random, 0.1, 3, 2, 5, torchW)
		if d.leftExit {
			e.fillBox(0, 1, 2, 0, 3, 4, caveAirState, caveAirState, false)
		}
		if d.rightExit {
			e.fillBox(4, 1, 2, 4, 3, 4, caveAirState, caveAirState, false)
		}

	case shPrisonHall:
		e.fillSmoothStone(0, 0, 0, 8, 4, 10, true, random)
		e.generateSmallDoor(d.entryDoor, 1, 1, 0)
		e.fillBox(1, 1, 10, 3, 3, 10, caveAirState, caveAirState, false)
		e.fillSmoothStone(4, 1, 1, 4, 3, 1, false, random)
		e.fillSmoothStone(4, 1, 3, 4, 3, 3, false, random)
		e.fillSmoothStone(4, 1, 7, 4, 3, 7, false, random)
		e.fillSmoothStone(4, 1, 9, 4, 3, 9, false, random)
		for y := 1; y <= 3; y++ {
			e.placeBlock(4, y, 4, shIronBars(true, false, true, false))
			e.placeBlock(4, y, 5, shIronBars(true, true, true, false))
			e.placeBlock(4, y, 6, shIronBars(true, false, true, false))
			e.placeBlock(5, y, 5, shIronBars(false, true, false, true))
			e.placeBlock(6, y, 5, shIronBars(false, true, false, true))
			e.placeBlock(7, y, 5, shIronBars(false, true, false, true))
		}
		e.placeBlock(4, 3, 2, shIronBars(true, false, true, false))
		e.placeBlock(4, 3, 8, shIronBars(true, false, true, false))
		doorLow := shDoor("minecraft:iron_door", "west", "lower")
		doorHigh := shDoor("minecraft:iron_door", "west", "upper")
		e.placeBlock(4, 1, 2, doorLow)
		e.placeBlock(4, 2, 2, doorHigh)
		e.placeBlock(4, 1, 8, doorLow)
		e.placeBlock(4, 2, 8, doorHigh)

	case shLeftTurn:
		e.fillSmoothStone(0, 0, 0, 4, 4, 4, true, random)
		e.generateSmallDoor(d.entryDoor, 1, 1, 0)
		if d.dir == fortNorth || d.dir == fortEast {
			e.fillBox(0, 1, 1, 0, 3, 3, caveAirState, caveAirState, false)
		} else {
			e.fillBox(4, 1, 1, 4, 3, 3, caveAirState, caveAirState, false)
		}

	case shRightTurn:
		e.fillSmoothStone(0, 0, 0, 4, 4, 4, true, random)
		e.generateSmallDoor(d.entryDoor, 1, 1, 0)
		if d.dir == fortNorth || d.dir == fortEast {
			e.fillBox(4, 1, 1, 4, 3, 3, caveAirState, caveAirState, false)
		} else {
			e.fillBox(0, 1, 1, 0, 3, 3, caveAirState, caveAirState, false)
		}

	case shRoomCrossing:
		e.fillSmoothStone(0, 0, 0, 10, 6, 10, true, random)
		e.generateSmallDoor(d.entryDoor, 4, 1, 0)
		e.fillBox(4, 1, 10, 6, 3, 10, caveAirState, caveAirState, false)
		e.fillBox(0, 1, 4, 0, 3, 6, caveAirState, caveAirState, false)
		e.fillBox(10, 1, 4, 10, 3, 6, caveAirState, caveAirState, false)
		switch d.roomType {
		case 0:
			e.placeBlock(5, 1, 5, shStoneBricksState)
			e.placeBlock(5, 2, 5, shStoneBricksState)
			e.placeBlock(5, 3, 5, shStoneBricksState)
			e.placeBlock(4, 3, 5, shWallTorch("west"))
			e.placeBlock(6, 3, 5, shWallTorch("east"))
			e.placeBlock(5, 3, 4, shWallTorch("south"))
			e.placeBlock(5, 3, 6, shWallTorch("north"))
			e.placeBlock(4, 1, 4, shSmoothSlabState)
			e.placeBlock(4, 1, 5, shSmoothSlabState)
			e.placeBlock(4, 1, 6, shSmoothSlabState)
			e.placeBlock(6, 1, 4, shSmoothSlabState)
			e.placeBlock(6, 1, 5, shSmoothSlabState)
			e.placeBlock(6, 1, 6, shSmoothSlabState)
			e.placeBlock(5, 1, 4, shSmoothSlabState)
			e.placeBlock(5, 1, 6, shSmoothSlabState)
		case 1:
			for i := 0; i < 5; i++ {
				e.placeBlock(3, 1, 3+i, shStoneBricksState)
				e.placeBlock(7, 1, 3+i, shStoneBricksState)
				e.placeBlock(3+i, 1, 3, shStoneBricksState)
				e.placeBlock(3+i, 1, 7, shStoneBricksState)
			}
			e.placeBlock(5, 1, 5, shStoneBricksState)
			e.placeBlock(5, 2, 5, shStoneBricksState)
			e.placeBlock(5, 3, 5, shStoneBricksState)
			e.placeBlock(5, 4, 5, shWaterState)
		case 2:
			for i := 1; i <= 9; i++ {
				e.placeBlock(1, 3, i, shCobbleState)
				e.placeBlock(9, 3, i, shCobbleState)
			}
			for i := 1; i <= 9; i++ {
				e.placeBlock(i, 3, 1, shCobbleState)
				e.placeBlock(i, 3, 9, shCobbleState)
			}
			e.placeBlock(5, 1, 4, shCobbleState)
			e.placeBlock(5, 1, 6, shCobbleState)
			e.placeBlock(5, 3, 4, shCobbleState)
			e.placeBlock(5, 3, 6, shCobbleState)
			e.placeBlock(4, 1, 5, shCobbleState)
			e.placeBlock(6, 1, 5, shCobbleState)
			e.placeBlock(4, 3, 5, shCobbleState)
			e.placeBlock(6, 3, 5, shCobbleState)
			for y := 1; y <= 3; y++ {
				e.placeBlock(4, y, 4, shCobbleState)
				e.placeBlock(6, y, 4, shCobbleState)
				e.placeBlock(4, y, 6, shCobbleState)
				e.placeBlock(6, y, 6, shCobbleState)
			}
			e.placeBlock(5, 3, 5, shWallTorch("north"))
			for i := 2; i <= 8; i++ {
				e.placeBlock(2, 3, i, shOakPlanksState)
				e.placeBlock(3, 3, i, shOakPlanksState)
				if i <= 3 || i >= 7 {
					e.placeBlock(4, 3, i, shOakPlanksState)
					e.placeBlock(5, 3, i, shOakPlanksState)
					e.placeBlock(6, 3, i, shOakPlanksState)
				}
				e.placeBlock(7, 3, i, shOakPlanksState)
				e.placeBlock(8, 3, i, shOakPlanksState)
			}
			lad := shLadder("west")
			e.placeBlock(9, 1, 3, lad)
			e.placeBlock(9, 2, 3, lad)
			e.placeBlock(9, 3, 3, lad)
			e.createChest(random, 3, 4, 8, "minecraft:chests/stronghold_crossing")
		}

	case shStraightStairsDown:
		e.fillSmoothStone(0, 0, 0, 4, 10, 7, true, random)
		e.generateSmallDoor(d.entryDoor, 1, 7, 0)
		e.generateSmallDoor(shDoorOpening, 1, 1, 7)
		st := shStairs("minecraft:cobblestone_stairs", "south")
		for i := 0; i < 6; i++ {
			e.placeBlock(1, 6-i, 1+i, st)
			e.placeBlock(2, 6-i, 1+i, st)
			e.placeBlock(3, 6-i, 1+i, st)
			if i < 5 {
				e.placeBlock(1, 5-i, 1+i, shStoneBricksState)
				e.placeBlock(2, 5-i, 1+i, shStoneBricksState)
				e.placeBlock(3, 5-i, 1+i, shStoneBricksState)
			}
		}

	case shStart, shStairsDown:
		e.fillSmoothStone(0, 0, 0, 4, 10, 4, true, random)
		e.generateSmallDoor(d.entryDoor, 1, 7, 0)
		e.generateSmallDoor(shDoorOpening, 1, 1, 4)
		e.placeBlock(2, 6, 1, shStoneBricksState)
		e.placeBlock(1, 5, 1, shStoneBricksState)
		e.placeBlock(1, 6, 1, shSmoothSlabState)
		e.placeBlock(1, 5, 2, shStoneBricksState)
		e.placeBlock(1, 4, 3, shStoneBricksState)
		e.placeBlock(1, 5, 3, shSmoothSlabState)
		e.placeBlock(2, 4, 3, shStoneBricksState)
		e.placeBlock(3, 3, 3, shStoneBricksState)
		e.placeBlock(3, 4, 3, shSmoothSlabState)
		e.placeBlock(3, 3, 2, shStoneBricksState)
		e.placeBlock(3, 2, 1, shStoneBricksState)
		e.placeBlock(3, 3, 1, shSmoothSlabState)
		e.placeBlock(2, 2, 1, shStoneBricksState)
		e.placeBlock(1, 1, 1, shStoneBricksState)
		e.placeBlock(1, 2, 1, shSmoothSlabState)
		e.placeBlock(1, 1, 2, shStoneBricksState)
		e.placeBlock(1, 1, 3, shSmoothSlabState)

	case shFiveCrossing:
		e.fillSmoothStone(0, 0, 0, 9, 8, 10, true, random)
		e.generateSmallDoor(d.entryDoor, 4, 3, 0)
		if d.leftExit {
			e.fillBox(0, 3, 1, 0, 5, 3, caveAirState, caveAirState, false)
		}
		if d.rightExit {
			e.fillBox(9, 3, 1, 9, 5, 3, caveAirState, caveAirState, false)
		}
		if d.leftHigh {
			e.fillBox(0, 5, 7, 0, 7, 9, caveAirState, caveAirState, false)
		}
		if d.rightHigh {
			e.fillBox(9, 5, 7, 9, 7, 9, caveAirState, caveAirState, false)
		}
		e.fillBox(5, 1, 10, 7, 3, 10, caveAirState, caveAirState, false)
		e.fillSmoothStone(1, 2, 1, 8, 2, 6, false, random)
		e.fillSmoothStone(4, 1, 5, 4, 4, 9, false, random)
		e.fillSmoothStone(8, 1, 5, 8, 4, 9, false, random)
		e.fillSmoothStone(1, 4, 7, 3, 4, 9, false, random)
		e.fillSmoothStone(1, 3, 5, 3, 3, 6, false, random)
		e.fillBox(1, 3, 4, 3, 3, 4, shSmoothSlabState, shSmoothSlabState, false)
		e.fillBox(1, 4, 6, 3, 4, 6, shSmoothSlabState, shSmoothSlabState, false)
		e.fillSmoothStone(5, 1, 7, 7, 1, 8, false, random)
		e.fillBox(5, 1, 9, 7, 1, 9, shSmoothSlabState, shSmoothSlabState, false)
		e.fillBox(5, 2, 7, 7, 2, 7, shSmoothSlabState, shSmoothSlabState, false)
		e.fillBox(4, 5, 7, 4, 5, 9, shSmoothSlabState, shSmoothSlabState, false)
		e.fillBox(8, 5, 7, 8, 5, 9, shSmoothSlabState, shSmoothSlabState, false)
		e.fillBox(5, 5, 7, 7, 5, 9, shDoubleSmoothSlab, shDoubleSmoothSlab, false)
		e.placeBlock(6, 5, 6, shWallTorch("south"))

	case shChestCorridor:
		e.fillSmoothStone(0, 0, 0, 4, 4, 6, true, random)
		e.generateSmallDoor(d.entryDoor, 1, 1, 0)
		e.generateSmallDoor(shDoorOpening, 1, 1, 6)
		e.fillBox(3, 1, 2, 3, 1, 4, shStoneBricksState, shStoneBricksState, false)
		e.placeBlock(3, 1, 1, shStoneBrickSlabState)
		e.placeBlock(3, 1, 5, shStoneBrickSlabState)
		e.placeBlock(3, 2, 2, shStoneBrickSlabState)
		e.placeBlock(3, 2, 4, shStoneBrickSlabState)
		for z := 2; z <= 4; z++ {
			e.placeBlock(2, 1, z, shStoneBrickSlabState)
		}
		e.createChest(random, 3, 2, 3, "minecraft:chests/stronghold_corridor")

	case shLibrary:
		height := 11
		if !d.isTall {
			height = 6
		}
		e.fillSmoothStone(0, 0, 0, 13, height-1, 14, true, random)
		e.generateSmallDoor(d.entryDoor, 4, 1, 0)
		e.maybeBox(random, 0.07, 2, 1, 1, 11, 4, 13, shCobwebState, shCobwebState)
		for z := 1; z <= 13; z++ {
			if (z-1)%4 == 0 {
				e.fillBox(1, 1, z, 1, 4, z, shOakPlanksState, shOakPlanksState, false)
				e.fillBox(12, 1, z, 12, 4, z, shOakPlanksState, shOakPlanksState, false)
				e.placeBlock(2, 3, z, shWallTorch("east"))
				e.placeBlock(11, 3, z, shWallTorch("west"))
				if d.isTall {
					e.fillBox(1, 6, z, 1, 9, z, shOakPlanksState, shOakPlanksState, false)
					e.fillBox(12, 6, z, 12, 9, z, shOakPlanksState, shOakPlanksState, false)
				}
			} else {
				e.fillBox(1, 1, z, 1, 4, z, shBookshelfState, shBookshelfState, false)
				e.fillBox(12, 1, z, 12, 4, z, shBookshelfState, shBookshelfState, false)
				if d.isTall {
					e.fillBox(1, 6, z, 1, 9, z, shBookshelfState, shBookshelfState, false)
					e.fillBox(12, 6, z, 12, 9, z, shBookshelfState, shBookshelfState, false)
				}
			}
		}
		for z := 3; z < 12; z += 2 {
			e.fillBox(3, 1, z, 4, 3, z, shBookshelfState, shBookshelfState, false)
			e.fillBox(6, 1, z, 7, 3, z, shBookshelfState, shBookshelfState, false)
			e.fillBox(9, 1, z, 10, 3, z, shBookshelfState, shBookshelfState, false)
		}
		if d.isTall {
			e.fillBox(1, 5, 1, 3, 5, 13, shOakPlanksState, shOakPlanksState, false)
			e.fillBox(10, 5, 1, 12, 5, 13, shOakPlanksState, shOakPlanksState, false)
			e.fillBox(4, 5, 1, 9, 5, 2, shOakPlanksState, shOakPlanksState, false)
			e.fillBox(4, 5, 12, 9, 5, 13, shOakPlanksState, shOakPlanksState, false)
			e.placeBlock(9, 5, 11, shOakPlanksState)
			e.placeBlock(8, 5, 11, shOakPlanksState)
			e.placeBlock(9, 5, 10, shOakPlanksState)
			fenceEW := shOakFence(false, true, false, true)
			fenceNS := shOakFence(true, false, true, false)
			e.fillBox(3, 6, 3, 3, 6, 11, fenceNS, fenceNS, false)
			e.fillBox(10, 6, 3, 10, 6, 9, fenceNS, fenceNS, false)
			e.fillBox(4, 6, 2, 9, 6, 2, fenceEW, fenceEW, false)
			e.fillBox(4, 6, 12, 7, 6, 12, fenceEW, fenceEW, false)
			e.placeBlock(3, 6, 2, shOakFence(true, true, false, false))
			e.placeBlock(3, 6, 12, shOakFence(false, true, true, false))
			e.placeBlock(10, 6, 2, shOakFence(true, false, false, true))
			for i := 0; i <= 2; i++ {
				e.placeBlock(8+i, 6, 12-i, shOakFence(false, false, true, true))
				if i != 2 {
					e.placeBlock(8+i, 6, 11-i, shOakFence(true, true, false, false))
				}
			}
			lad := shLadder("south")
			for y := 1; y <= 7; y++ {
				e.placeBlock(10, y, 13, lad)
			}
			fenceE := shOakFence(false, true, false, false)
			fenceW := shOakFence(false, false, false, true)
			e.placeBlock(6, 9, 7, fenceE)
			e.placeBlock(7, 9, 7, fenceW)
			e.placeBlock(6, 8, 7, fenceE)
			e.placeBlock(7, 8, 7, fenceW)
			fenceAll := shOakFence(true, true, true, true)
			e.placeBlock(6, 7, 7, fenceAll)
			e.placeBlock(7, 7, 7, fenceAll)
			e.placeBlock(5, 7, 7, fenceE)
			e.placeBlock(8, 7, 7, fenceW)
			e.placeBlock(6, 7, 6, shOakFence(true, true, false, false))
			e.placeBlock(6, 7, 8, shOakFence(false, true, true, false))
			e.placeBlock(7, 7, 6, shOakFence(true, false, false, true))
			e.placeBlock(7, 7, 8, shOakFence(false, false, true, true))
			e.placeBlock(5, 8, 7, shTorchState)
			e.placeBlock(8, 8, 7, shTorchState)
			e.placeBlock(6, 8, 6, shTorchState)
			e.placeBlock(6, 8, 8, shTorchState)
			e.placeBlock(7, 8, 6, shTorchState)
			e.placeBlock(7, 8, 8, shTorchState)
		}
		e.createChest(random, 3, 3, 5, "minecraft:chests/stronghold_library")
		if d.isTall {
			e.placeBlock(12, 9, 1, caveAirState)
			e.createChest(random, 12, 8, 1, "minecraft:chests/stronghold_library")
		}

	case shPortalRoom:
		e.fillSmoothStone(0, 0, 0, 10, 7, 15, false, random)
		e.generateSmallDoor(shDoorGrates, 4, 1, 0)
		e.fillSmoothStone(1, 6, 1, 1, 6, 14, false, random)
		e.fillSmoothStone(9, 6, 1, 9, 6, 14, false, random)
		e.fillSmoothStone(2, 6, 1, 8, 6, 2, false, random)
		e.fillSmoothStone(2, 6, 14, 8, 6, 14, false, random)
		e.fillSmoothStone(1, 1, 1, 2, 1, 4, false, random)
		e.fillSmoothStone(8, 1, 1, 9, 1, 4, false, random)
		e.fillBox(1, 1, 1, 1, 1, 3, shLavaState, shLavaState, false)
		e.fillBox(9, 1, 1, 9, 1, 3, shLavaState, shLavaState, false)
		e.fillSmoothStone(3, 1, 8, 7, 1, 12, false, random)
		e.fillBox(4, 1, 9, 6, 1, 11, shLavaState, shLavaState, false)
		barsNS := shIronBars(true, false, true, false)
		barsEW := shIronBars(false, true, false, true)
		for z := 3; z < 14; z += 2 {
			e.fillBox(0, 3, z, 0, 4, z, barsNS, barsNS, false)
			e.fillBox(10, 3, z, 10, 4, z, barsNS, barsNS, false)
		}
		for x := 2; x < 9; x += 2 {
			e.fillBox(x, 3, 15, x, 4, 15, barsEW, barsEW, false)
		}
		st := shStairs("minecraft:stone_brick_stairs", "north")
		e.fillSmoothStone(4, 1, 5, 6, 1, 7, false, random)
		e.fillSmoothStone(4, 2, 6, 6, 2, 7, false, random)
		e.fillSmoothStone(4, 3, 7, 6, 3, 7, false, random)
		for x := 4; x <= 6; x++ {
			e.placeBlock(x, 1, 4, st)
			e.placeBlock(x, 2, 5, st)
			e.placeBlock(x, 3, 6, st)
		}
		allEyes := true
		var eyes [12]bool
		for i := range eyes {
			eyes[i] = random.nextFloat() > 0.9
			allEyes = allEyes && eyes[i]
		}
		e.placeBlock(4, 3, 8, shEndPortalFrame("north", eyes[0]))
		e.placeBlock(5, 3, 8, shEndPortalFrame("north", eyes[1]))
		e.placeBlock(6, 3, 8, shEndPortalFrame("north", eyes[2]))
		e.placeBlock(4, 3, 12, shEndPortalFrame("south", eyes[3]))
		e.placeBlock(5, 3, 12, shEndPortalFrame("south", eyes[4]))
		e.placeBlock(6, 3, 12, shEndPortalFrame("south", eyes[5]))
		e.placeBlock(3, 3, 9, shEndPortalFrame("east", eyes[6]))
		e.placeBlock(3, 3, 10, shEndPortalFrame("east", eyes[7]))
		e.placeBlock(3, 3, 11, shEndPortalFrame("east", eyes[8]))
		e.placeBlock(7, 3, 9, shEndPortalFrame("west", eyes[9]))
		e.placeBlock(7, 3, 10, shEndPortalFrame("west", eyes[10]))
		e.placeBlock(7, 3, 11, shEndPortalFrame("west", eyes[11]))
		if allEyes {
			for z := 9; z <= 11; z++ {
				for x := 4; x <= 6; x++ {
					e.placeBlock(x, 3, z, shEndPortalState)
				}
			}
		}
		wx, wy, wz := e.worldPos(5, 3, 6)
		if chunk.InRange(wx, wy, wz) {
			chunk.SetBlock(wx, wy, wz, SurfaceBlock{Name: "minecraft:spawner"})
			chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
				Type: "minecraft:spawner", SpawnerEntity: "minecraft:silverfish",
				SpawnerDelay: 20, SpawnerMinDelay: 200, SpawnerMaxDelay: 800,
				Data: nbtCompound{"id": "minecraft:spawner"},
			})
		}

	case shFillerCorridor:
		for step := 0; step < d.steps; step++ {
			for x := 0; x <= 4; x++ {
				e.placeBlock(x, 0, step, shStoneBricksState)
				e.placeBlock(x, 4, step, shStoneBricksState)
			}
			for y := 1; y <= 3; y++ {
				e.placeBlock(0, y, step, shStoneBricksState)
				e.placeBlock(1, y, step, caveAirState)
				e.placeBlock(2, y, step, caveAirState)
				e.placeBlock(3, y, step, caveAirState)
				e.placeBlock(4, y, step, shStoneBricksState)
			}
		}
	}
}
