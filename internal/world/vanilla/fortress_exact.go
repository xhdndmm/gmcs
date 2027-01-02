//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// 本文件按 1.21.11 反编译 NetherFortressPieces（fhu）与 NetherFortressStructure
// （fhv）逐段移植下界要塞生成：起点位置、GenerationContext 随机流、PieceWeight
// 选择/碰撞/深度限制、所有 14 种 piece 的子节点连接、moveInsideHeights 抬升以及
// 每区块的 postProcess 方块生成。下界要塞没有 NBT 模板，全部方块由代码生成。

type fortDir uint8

const (
	fortNorth fortDir = iota // 与 Direction.Plane.HORIZONTAL.faces 顺序一致
	fortEast
	fortSouth
	fortWest
)

func (d fortDir) opposite() fortDir {
	switch d {
	case fortNorth:
		return fortSouth
	case fortSouth:
		return fortNorth
	case fortEast:
		return fortWest
	default:
		return fortEast
	}
}

func (d fortDir) clockwise() fortDir {
	return fortDir((int(d) + 1) & 3)
}

func (d fortDir) counterClockwise() fortDir {
	return fortDir((int(d) + 3) & 3)
}

func (d fortDir) name() string {
	switch d {
	case fortNorth:
		return "north"
	case fortEast:
		return "east"
	case fortSouth:
		return "south"
	default:
		return "west"
	}
}

type fortBox struct {
	minX, minY, minZ int
	maxX, maxY, maxZ int
}

func (b fortBox) width() int  { return b.maxX - b.minX + 1 }
func (b fortBox) height() int { return b.maxY - b.minY + 1 }
func (b fortBox) depth() int  { return b.maxZ - b.minZ + 1 }

func (b fortBox) intersects(o fortBox) bool {
	return b.maxX >= o.minX && b.minX <= o.maxX &&
		b.maxY >= o.minY && b.minY <= o.maxY &&
		b.maxZ >= o.minZ && b.minZ <= o.maxZ
}

func (b fortBox) contains(x, y, z int) bool {
	return x >= b.minX && x <= b.maxX && y >= b.minY && y <= b.maxY && z >= b.minZ && z <= b.maxZ
}

func (b fortBox) shiftedY(dy int) fortBox {
	b.minY += dy
	b.maxY += dy
	return b
}

// fortPieceBounds 对应 ffs.a(x,y,z,dir,sizeX,sizeY,sizeZ)：按方向轴交换水平尺寸。
func fortPieceBounds(x, y, z int, dir fortDir, sizeX, sizeY, sizeZ int) fortBox {
	if dir == fortNorth || dir == fortSouth {
		return fortBox{x, y, z, x + sizeX - 1, y + sizeY - 1, z + sizeZ - 1}
	}
	return fortBox{x, y, z, x + sizeZ - 1, y + sizeY - 1, z + sizeX - 1}
}

// fortBoundBox 对应 ffg.a(x,y,z,offX,offY,offZ,sizeX,sizeY,sizeZ,dir)。
func fortBoundBox(x, y, z int, offX, offY, offZ, sizeX, sizeY, sizeZ int, dir fortDir) fortBox {
	minY := y + offY
	maxY := minY + sizeY - 1
	switch dir {
	case fortNorth:
		return fortBox{x + offX, minY, z - sizeZ + 1 + offZ,
			x + offX + sizeX - 1, maxY, z + offZ}
	case fortWest:
		return fortBox{x - sizeZ + 1 + offZ, minY, z + offX,
			x + offZ, maxY, z + offX + sizeX - 1}
	case fortEast:
		return fortBox{x + offZ, minY, z + offX,
			x + offZ + sizeZ - 1, maxY, z + offX + sizeX - 1}
	default: // south
		return fortBox{x + offX, minY, z + offZ,
			x + offX + sizeX - 1, maxY, z + offZ + sizeZ - 1}
	}
}

type fortPieceKind uint8

const (
	fortBridgeCrossing fortPieceKind = iota
	fortBridgeEndFiller
	fortBridgeStraight
	fortCastleCorridorStairs
	fortCastleCorridorTBalcony
	fortCastleEntrance
	fortCastleSmallCorridorCrossing
	fortCastleSmallCorridorLeftTurn
	fortCastleSmallCorridor
	fortCastleSmallCorridorRightTurn
	fortCastleStalkRoom
	fortMonsterThrone
	fortRoomCrossing
	fortStairsRoom
)

// fortressPieceData 是专用下界要塞片段的 postProcess 描述；由 structurePiece
// 持久化到 structureStartStore，区块放置时按当前区块裁剪执行。
type fortressPieceData struct {
	kind     fortPieceKind
	dir      fortDir
	box      fortBox
	selfSeed int32
	hasChest bool
}

type fortWeight struct {
	kind          fortPieceKind
	weight        int
	placeCount    int
	maxPlaceCount int
	allowInRow    bool
}

func (w *fortWeight) canPlace() bool {
	return w.maxPlaceCount == 0 || w.placeCount < w.maxPlaceCount
}

type fortNode struct {
	data    fortressPieceData
	depth   int
	pending *[]*fortNode
}

type fortStart struct {
	root          *fortNode
	previous      *fortWeight
	bridgeWeights []*fortWeight
	castleWeights []*fortWeight
	bridgePtrBuf  [6]*fortWeight
	castlePtrBuf  [7]*fortWeight
	bridgeBuf     [6]fortWeight
	castleBuf     [7]fortWeight
	pending       []*fortNode
}

type fortGenerator struct {
	runtime *structureRuntime
	random  *legacyRandom
	pieces  []*fortNode
}

func (g *fortGenerator) addPiece(n *fortNode) {
	g.pieces = append(g.pieces, n)
}

func (g *fortGenerator) collides(box fortBox) bool {
	for _, p := range g.pieces {
		if p.data.box.intersects(box) {
			return true
		}
	}
	return false
}

func fortPieceSpec(kind fortPieceKind) (offX, offY, offZ, sizeX, sizeY, sizeZ int) {
	switch kind {
	case fortBridgeCrossing:
		return -8, -3, 0, 19, 10, 19
	case fortBridgeEndFiller:
		return -1, -3, 0, 5, 10, 8
	case fortBridgeStraight:
		return -1, -3, 0, 5, 10, 19
	case fortCastleCorridorStairs:
		return -1, -7, 0, 5, 14, 10
	case fortCastleCorridorTBalcony:
		return -3, 0, 0, 9, 7, 9
	case fortCastleEntrance:
		return -5, -3, 0, 13, 14, 13
	case fortCastleSmallCorridorCrossing, fortCastleSmallCorridorLeftTurn,
		fortCastleSmallCorridor, fortCastleSmallCorridorRightTurn:
		return -1, 0, 0, 5, 7, 5
	case fortCastleStalkRoom:
		return -5, -3, 0, 13, 14, 13
	case fortMonsterThrone:
		return -2, 0, 0, 7, 8, 9
	case fortRoomCrossing:
		return -2, 0, 0, 7, 9, 7
	case fortStairsRoom:
		return -2, 0, 0, 7, 11, 7
	}
	return 0, 0, 0, 1, 1, 1
}

func (g *fortGenerator) createPiece(kind fortPieceKind, x, y, z int, dir fortDir, depth int) *fortNode {
	offX, offY, offZ, sx, sy, sz := fortPieceSpec(kind)
	box := fortBoundBox(x, y, z, offX, offY, offZ, sx, sy, sz, dir)
	// 原版 m.a(ffg)：box.minY > 10
	if box.minY <= 10 || g.collides(box) {
		return nil
	}
	data := fortressPieceData{kind: kind, dir: dir, box: box}
	switch kind {
	case fortBridgeEndFiller:
		data.selfSeed = g.random.nextInt()
	case fortCastleSmallCorridorRightTurn, fortCastleSmallCorridorLeftTurn:
		data.hasChest = g.random.nextIntBounded(3) == 0
	}
	return &fortNode{data: data, depth: depth}
}

// findAndCreateBridgePiece 对应 NetherBridgePiece.generatePiece + findAndCreateBridgePieceFactory。
func (g *fortGenerator) findAndCreateBridgePiece(start *fortStart, weights *[]*fortWeight,
	builder *fortGenerator, x, y, z int, dir fortDir, depth int) *fortNode {
	ws := *weights
	total := -1
	{
		has := false
		sum := 0
		for _, w := range ws {
			if w.maxPlaceCount > 0 && w.placeCount < w.maxPlaceCount {
				has = true
			}
			sum += w.weight
		}
		if has {
			total = sum
		}
	}
	canPlace := total > 0 && depth <= 30
	for attempts := 0; attempts < 5 && canPlace; attempts++ {
		roll := g.random.nextIntBounded(total)
		retry := false
		for i := 0; i < len(ws); i++ {
			w := ws[i]
			roll -= w.weight
			if roll >= 0 {
				continue
			}
			if !w.canPlace() || (w == start.previous && !w.allowInRow) {
				retry = true
				break
			}
			piece := g.createPiece(w.kind, x, y, z, dir, depth)
			if piece == nil {
				continue
			}
			w.placeCount++
			start.previous = w
			if !w.canPlace() {
				ws = append(ws[:i], ws[i+1:]...)
				*weights = ws
				i--
			}
			return piece
		}
		if retry {
			continue
		}
	}
	return g.createPiece(fortBridgeEndFiller, x, y, z, dir, depth)
}

func (g *fortGenerator) generateChildAt(start *fortStart, x, y, z int, dir fortDir, parentDepth int, useCastle bool) *fortNode {
	if absInt(x-start.root.data.box.minX) > 112 || absInt(z-start.root.data.box.minZ) > 112 {
		// 原版距离过远时直接返回 BridgeEndFiller 但不加入 builder/pending；
		// 注意仍会消费一次 piece 构造随机数（selfSeed）。
		g.createPiece(fortBridgeEndFiller, x, y, z, dir, parentDepth)
		return nil
	}
	weights := &start.bridgeWeights
	if useCastle {
		weights = &start.castleWeights
	}
	piece := g.findAndCreateBridgePiece(start, weights, g, x, y, z, dir, parentDepth+1)
	if piece == nil {
		return nil
	}
	g.addPiece(piece)
	start.pending = append(start.pending, piece)
	return piece
}

func (n *fortNode) childForward(g *fortGenerator, start *fortStart, random *legacyRandom, offX, offY int, useCastle bool) {
	_ = random
	b := n.data.box
	switch n.data.dir {
	case fortNorth:
		g.generateChildAt(start, b.minX+offX, b.minY+offY, b.minZ-1, fortNorth, n.depth, useCastle)
	case fortSouth:
		g.generateChildAt(start, b.minX+offX, b.minY+offY, b.maxZ+1, fortSouth, n.depth, useCastle)
	case fortWest:
		g.generateChildAt(start, b.minX-1, b.minY+offY, b.minZ+offX, fortWest, n.depth, useCastle)
	case fortEast:
		g.generateChildAt(start, b.maxX+1, b.minY+offY, b.minZ+offX, fortEast, n.depth, useCastle)
	}
}

func (n *fortNode) childLeft(g *fortGenerator, start *fortStart, random *legacyRandom, offX, offY int, useCastle bool) {
	_ = random
	b := n.data.box
	switch n.data.dir {
	case fortNorth, fortSouth:
		g.generateChildAt(start, b.minX-1, b.minY+offX, b.minZ+offY, fortWest, n.depth, useCastle)
	case fortWest, fortEast:
		g.generateChildAt(start, b.minX+offY, b.minY+offX, b.minZ-1, fortNorth, n.depth, useCastle)
	}
}

func (n *fortNode) childRight(g *fortGenerator, start *fortStart, random *legacyRandom, offX, offY int, useCastle bool) {
	_ = random
	b := n.data.box
	switch n.data.dir {
	case fortNorth, fortSouth:
		g.generateChildAt(start, b.maxX+1, b.minY+offX, b.minZ+offY, fortEast, n.depth, useCastle)
	case fortWest, fortEast:
		g.generateChildAt(start, b.minX+offY, b.minY+offX, b.maxZ+1, fortSouth, n.depth, useCastle)
	}
}

func (n *fortNode) addChildren(g *fortGenerator, start *fortStart, random *legacyRandom) {
	switch n.data.kind {
	case fortBridgeStraight:
		n.childForward(g, start, random, 1, 3, false)
	case fortBridgeCrossing: // 含 StartPiece
		n.childForward(g, start, random, 8, 3, false)
		n.childLeft(g, start, random, 3, 8, false)
		n.childRight(g, start, random, 3, 8, false)
	case fortRoomCrossing:
		n.childForward(g, start, random, 2, 0, false)
		n.childLeft(g, start, random, 0, 2, false)
		n.childRight(g, start, random, 0, 2, false)
	case fortStairsRoom:
		n.childRight(g, start, random, 6, 2, false)
	case fortCastleEntrance:
		n.childForward(g, start, random, 5, 3, true)
	case fortCastleSmallCorridor:
		n.childForward(g, start, random, 1, 0, true)
	case fortCastleSmallCorridorRightTurn:
		n.childRight(g, start, random, 0, 1, true)
	case fortCastleSmallCorridorLeftTurn:
		n.childLeft(g, start, random, 0, 1, true)
	case fortCastleCorridorStairs:
		n.childForward(g, start, random, 1, 0, true)
	case fortCastleCorridorTBalcony:
		offsetY := 1
		if n.data.dir == fortWest || n.data.dir == fortNorth {
			offsetY = 5
		}
		n.childLeft(g, start, random, 0, offsetY, random.nextIntBounded(8) > 0)
		n.childRight(g, start, random, 0, offsetY, random.nextIntBounded(8) > 0)
	case fortCastleSmallCorridorCrossing:
		n.childForward(g, start, random, 1, 0, true)
		n.childLeft(g, start, random, 0, 1, true)
		n.childRight(g, start, random, 0, 1, true)
	case fortCastleStalkRoom:
		n.childForward(g, start, random, 5, 3, true)
		n.childForward(g, start, random, 5, 11, true)
	case fortMonsterThrone, fortBridgeEndFiller:
		// 叶节点，无子节点。
	}
}

func (r *structureRuntime) buildFortress(seed int64, originX, originZ int, _ structureDefinition, _ *Router) *structureStart {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	x := originX*16 + 2
	z := originZ*16 + 2
	dir := fortDir(random.nextIntBounded(4))

	startNode := &fortNode{
		data: fortressPieceData{
			kind: fortBridgeCrossing,
			dir:  dir,
			box:  fortPieceBounds(x, 64, z, dir, 19, 10, 19),
		},
		depth: 0,
	}
	start := &fortStart{
		root: startNode,
		bridgeBuf: [6]fortWeight{
			{kind: fortBridgeStraight, weight: 30, maxPlaceCount: 0, allowInRow: true},
			{kind: fortBridgeCrossing, weight: 10, maxPlaceCount: 4},
			{kind: fortRoomCrossing, weight: 10, maxPlaceCount: 4},
			{kind: fortStairsRoom, weight: 10, maxPlaceCount: 3},
			{kind: fortMonsterThrone, weight: 5, maxPlaceCount: 2},
			{kind: fortCastleEntrance, weight: 5, maxPlaceCount: 1},
		},
		castleBuf: [7]fortWeight{
			{kind: fortCastleSmallCorridor, weight: 25, maxPlaceCount: 0, allowInRow: true},
			{kind: fortCastleSmallCorridorCrossing, weight: 15, maxPlaceCount: 5},
			{kind: fortCastleSmallCorridorRightTurn, weight: 5, maxPlaceCount: 10},
			{kind: fortCastleSmallCorridorLeftTurn, weight: 5, maxPlaceCount: 10},
			{kind: fortCastleCorridorStairs, weight: 10, maxPlaceCount: 3, allowInRow: true},
			{kind: fortCastleCorridorTBalcony, weight: 7, maxPlaceCount: 2},
			{kind: fortCastleStalkRoom, weight: 5, maxPlaceCount: 2},
		},
		pending: make([]*fortNode, 0, 32),
	}
	start.bridgeWeights = start.bridgePtrBuf[:]
	start.castleWeights = start.castlePtrBuf[:]
	for i := range start.bridgeBuf {
		start.bridgeWeights[i] = &start.bridgeBuf[i]
	}
	for i := range start.castleBuf {
		start.castleWeights[i] = &start.castleBuf[i]
	}

	gen := &fortGenerator{runtime: r, random: random, pieces: make([]*fortNode, 0, 64)}
	gen.addPiece(startNode)
	startNode.addChildren(gen, start, random)
	const maxFortressPieces = 512
	for len(start.pending) > 0 && len(gen.pieces) < maxFortressPieces {
		idx := random.nextIntBounded(len(start.pending))
		child := start.pending[idx]
		start.pending = append(start.pending[:idx], start.pending[idx+1:]...)
		child.addChildren(gen, start, random)
	}

	// StructurePiecesBuilder.moveInsideHeights(random, 48, 70)
	union := gen.pieces[0].data.box
	for _, p := range gen.pieces[1:] {
		b := p.data.box
		if b.minX < union.minX {
			union.minX = b.minX
		}
		if b.minY < union.minY {
			union.minY = b.minY
		}
		if b.minZ < union.minZ {
			union.minZ = b.minZ
		}
		if b.maxX > union.maxX {
			union.maxX = b.maxX
		}
		if b.maxY > union.maxY {
			union.maxY = b.maxY
		}
		if b.maxZ > union.maxZ {
			union.maxZ = b.maxZ
		}
	}
	rangeVal := (70 - 48 + 1) - union.height()
	targetY := 48
	if rangeVal > 1 {
		targetY = 48 + random.nextIntBounded(rangeVal)
	}
	shift := targetY - union.minY
	if shift != 0 {
		for _, p := range gen.pieces {
			p.data.box = p.data.box.shiftedY(shift)
		}
	}

	result := &structureStart{pieces: make([]structurePiece, 0, len(gen.pieces))}
	for _, p := range gen.pieces {
		data := p.data
		b := data.box
		result.pieces = append(result.pieces, structurePiece{
			name:     "minecraft:fortress",
			fortress: &data,
			origin:   [3]int{b.minX, b.minY, b.minZ},
			size:     [3]int{b.width(), b.height(), b.depth()},
		})
	}
	return result
}
