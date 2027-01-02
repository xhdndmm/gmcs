//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "strings"

// mineshaft_exact.go 按 1.21.11 反编译 MineshaftStructure（fht）与
// MineshaftPieces（fhs）逐段移植废弃矿井（普通/恶地）：setLargeFeatureSeed +
// nextDouble 消费、起点房间/走廊/十字路口/楼梯递归生成与碰撞检测、高度调整
// （moveBelowSeaLevel / 恶地地表区间），以及逐区块 postProcess（流体/深暗跳过、
// 支柱/铁链、铁轨、蛛网、火把、洞穴蜘蛛刷怪笼、矿车战利品随机消费）。

type msPieceKind uint8

const (
	msRoom msPieceKind = iota
	msCorridor
	msCrossing
	msStairs
)

type mineshaftPieceData struct {
	kind         msPieceKind
	mesa         bool
	hasDir       bool
	dir          fortDir
	box          fortBox
	genDepth     int
	crossDir     fortDir   // Crossing: D
	isTwoFloored bool      // Crossing: tf
	hasRails     bool      // Corridor: hr
	hasSpiders   bool      // Corridor: sc
	numSections  int       // Corridor: Num
	entrances    []fortBox // Room: Entrances
}

type msGenerator struct {
	mesa        bool
	startBox    fortBox
	pieces      []*mineshaftPieceData
	r1504Boxes  []fortBox
	r1504AllBox fortBox
	r1504HasBox bool
}

func (g *msGenerator) r1504AddPiece(p *mineshaftPieceData) {
	b := p.box
	g.pieces = append(g.pieces, p)
	g.r1504Boxes = append(g.r1504Boxes, b)
	if !g.r1504HasBox {
		g.r1504AllBox = b
		g.r1504HasBox = true
		return
	}
	if b.minX < g.r1504AllBox.minX {
		g.r1504AllBox.minX = b.minX
	}
	if b.minY < g.r1504AllBox.minY {
		g.r1504AllBox.minY = b.minY
	}
	if b.minZ < g.r1504AllBox.minZ {
		g.r1504AllBox.minZ = b.minZ
	}
	if b.maxX > g.r1504AllBox.maxX {
		g.r1504AllBox.maxX = b.maxX
	}
	if b.maxY > g.r1504AllBox.maxY {
		g.r1504AllBox.maxY = b.maxY
	}
	if b.maxZ > g.r1504AllBox.maxZ {
		g.r1504AllBox.maxZ = b.maxZ
	}
}

func (g *msGenerator) findCollision(box fortBox) *mineshaftPieceData {
	if !g.r1504HasBox || !g.r1504AllBox.intersects(box) {
		return nil
	}
	for i := range g.r1504Boxes {
		if g.r1504Boxes[i].intersects(box) {
			return g.pieces[i]
		}
	}
	return nil
}

func (g *msGenerator) findCrossingBox(random *legacyRandom, x, y, z int, dir fortDir) (fortBox, bool) {
	topY := 2
	if random.nextIntBounded(4) == 0 {
		topY = 6
	}
	var b fortBox
	switch dir {
	case fortSouth:
		b = fortBox{minX: -1, minY: 0, minZ: 0, maxX: 3, maxY: topY, maxZ: 4}
	case fortWest:
		b = fortBox{minX: -4, minY: 0, minZ: -1, maxX: 0, maxY: topY, maxZ: 3}
	case fortEast:
		b = fortBox{minX: 0, minY: 0, minZ: -1, maxX: 4, maxY: topY, maxZ: 3}
	default: // fortNorth
		b = fortBox{minX: -1, minY: 0, minZ: -4, maxX: 3, maxY: topY, maxZ: 0}
	}
	b.minX += x
	b.maxX += x
	b.minY += y
	b.maxY += y
	b.minZ += z
	b.maxZ += z
	if g.findCollision(b) != nil {
		return fortBox{}, false
	}
	return b, true
}

func (g *msGenerator) findStairsBox(x, y, z int, dir fortDir) (fortBox, bool) {
	var b fortBox
	switch dir {
	case fortSouth:
		b = fortBox{minX: 0, minY: -5, minZ: 0, maxX: 2, maxY: 2, maxZ: 8}
	case fortWest:
		b = fortBox{minX: -8, minY: -5, minZ: 0, maxX: 0, maxY: 2, maxZ: 2}
	case fortEast:
		b = fortBox{minX: 0, minY: -5, minZ: 0, maxX: 8, maxY: 2, maxZ: 2}
	default: // fortNorth
		b = fortBox{minX: 0, minY: -5, minZ: -8, maxX: 2, maxY: 2, maxZ: 0}
	}
	b.minX += x
	b.maxX += x
	b.minY += y
	b.maxY += y
	b.minZ += z
	b.maxZ += z
	if g.findCollision(b) != nil {
		return fortBox{}, false
	}
	return b, true
}

func (g *msGenerator) findCorridorBox(random *legacyRandom, x, y, z int, dir fortDir) (fortBox, bool) {
	for sections := random.nextIntBounded(3) + 2; sections > 0; sections-- {
		length := sections * 5
		var b fortBox
		switch dir {
		case fortSouth:
			b = fortBox{minX: 0, minY: 0, minZ: 0, maxX: 2, maxY: 2, maxZ: length - 1}
		case fortWest:
			b = fortBox{minX: -(length - 1), minY: 0, minZ: 0, maxX: 0, maxY: 2, maxZ: 2}
		case fortEast:
			b = fortBox{minX: 0, minY: 0, minZ: 0, maxX: length - 1, maxY: 2, maxZ: 2}
		default: // fortNorth
			b = fortBox{minX: 0, minY: 0, minZ: -(length - 1), maxX: 2, maxY: 2, maxZ: 0}
		}
		b.minX += x
		b.maxX += x
		b.minY += y
		b.maxY += y
		b.minZ += z
		b.maxZ += z
		if g.findCollision(b) != nil {
			continue
		}
		return b, true
	}
	return fortBox{}, false
}

func (g *msGenerator) createRandomShaftPiece(random *legacyRandom, x, y, z int, dir fortDir, genDepth int) *mineshaftPieceData {
	roll := random.nextIntBounded(100)
	if roll >= 80 {
		if box, ok := g.findCrossingBox(random, x, y, z, dir); ok {
			return &mineshaftPieceData{
				kind: msCrossing, mesa: g.mesa, hasDir: false, box: box, genDepth: genDepth,
				crossDir: dir, isTwoFloored: (box.maxY - box.minY + 1) > 3,
			}
		}
	} else if roll >= 70 {
		if box, ok := g.findStairsBox(x, y, z, dir); ok {
			return &mineshaftPieceData{
				kind: msStairs, mesa: g.mesa, hasDir: true, dir: dir, box: box, genDepth: genDepth,
			}
		}
	} else {
		if box, ok := g.findCorridorBox(random, x, y, z, dir); ok {
			hasRails := random.nextIntBounded(3) == 0
			hasSpiders := !hasRails && random.nextIntBounded(23) == 0
			numSections := (box.maxX - box.minX + 1) / 5
			if dir == fortNorth || dir == fortSouth {
				numSections = (box.maxZ - box.minZ + 1) / 5
			}
			return &mineshaftPieceData{
				kind: msCorridor, mesa: g.mesa, hasDir: true, dir: dir, box: box, genDepth: genDepth,
				hasRails: hasRails, hasSpiders: hasSpiders, numSections: numSections,
			}
		}
	}
	return nil
}

func (g *msGenerator) generateAndAddPiece(random *legacyRandom, x, y, z int, dir fortDir, genDepth int) *mineshaftPieceData {
	if genDepth > 8 {
		return nil
	}
	if absInt(x-g.startBox.minX) > 80 || absInt(z-g.startBox.minZ) > 80 {
		return nil
	}
	p := g.createRandomShaftPiece(random, x, y, z, dir, genDepth+1)
	if p != nil {
		g.r1504AddPiece(p)
		g.addChildren(p, random)
	}
	return p
}

func (g *msGenerator) addChildren(p *mineshaftPieceData, random *legacyRandom) {
	depth := p.genDepth
	b := p.box
	switch p.kind {
	case msRoom:
		ySpan := (b.maxY - b.minY + 1) - 4
		if ySpan <= 0 {
			ySpan = 1
		}
		xSpan := b.maxX - b.minX + 1
		zSpan := b.maxZ - b.minZ + 1
		for off := 0; off < xSpan; off += 4 {
			off += random.nextIntBounded(xSpan)
			if off+3 > xSpan {
				break
			}
			c := g.generateAndAddPiece(random, b.minX+off, b.minY+random.nextIntBounded(ySpan)+1, b.minZ-1, fortNorth, depth)
			if c != nil {
				p.entrances = append(p.entrances, fortBox{minX: c.box.minX, minY: c.box.minY, minZ: b.minZ, maxX: c.box.maxX, maxY: c.box.maxY, maxZ: b.minZ + 1})
			}
		}
		for off := 0; off < xSpan; off += 4 {
			off += random.nextIntBounded(xSpan)
			if off+3 > xSpan {
				break
			}
			c := g.generateAndAddPiece(random, b.minX+off, b.minY+random.nextIntBounded(ySpan)+1, b.maxZ+1, fortSouth, depth)
			if c != nil {
				p.entrances = append(p.entrances, fortBox{minX: c.box.minX, minY: c.box.minY, minZ: b.maxZ - 1, maxX: c.box.maxX, maxY: c.box.maxY, maxZ: b.maxZ})
			}
		}
		for off := 0; off < zSpan; off += 4 {
			off += random.nextIntBounded(zSpan)
			if off+3 > zSpan {
				break
			}
			c := g.generateAndAddPiece(random, b.minX-1, b.minY+random.nextIntBounded(ySpan)+1, b.minZ+off, fortWest, depth)
			if c != nil {
				p.entrances = append(p.entrances, fortBox{minX: b.minX, minY: c.box.minY, minZ: c.box.minZ, maxX: b.minX + 1, maxY: c.box.maxY, maxZ: c.box.maxZ})
			}
		}
		for off := 0; off < zSpan; off += 4 {
			off += random.nextIntBounded(zSpan)
			if off+3 > zSpan {
				break
			}
			c := g.generateAndAddPiece(random, b.maxX+1, b.minY+random.nextIntBounded(ySpan)+1, b.minZ+off, fortEast, depth)
			if c != nil {
				p.entrances = append(p.entrances, fortBox{minX: b.maxX - 1, minY: c.box.minY, minZ: c.box.minZ, maxX: b.maxX, maxY: c.box.maxY, maxZ: c.box.maxZ})
			}
		}

	case msCrossing:
		switch p.crossDir {
		case fortSouth:
			g.generateAndAddPiece(random, b.minX+1, b.minY, b.maxZ+1, fortSouth, depth)
			g.generateAndAddPiece(random, b.minX-1, b.minY, b.minZ+1, fortWest, depth)
			g.generateAndAddPiece(random, b.maxX+1, b.minY, b.minZ+1, fortEast, depth)
		case fortWest:
			g.generateAndAddPiece(random, b.minX+1, b.minY, b.minZ-1, fortNorth, depth)
			g.generateAndAddPiece(random, b.minX+1, b.minY, b.maxZ+1, fortSouth, depth)
			g.generateAndAddPiece(random, b.minX-1, b.minY, b.minZ+1, fortWest, depth)
		case fortEast:
			g.generateAndAddPiece(random, b.minX+1, b.minY, b.minZ-1, fortNorth, depth)
			g.generateAndAddPiece(random, b.minX+1, b.minY, b.maxZ+1, fortSouth, depth)
			g.generateAndAddPiece(random, b.maxX+1, b.minY, b.minZ+1, fortEast, depth)
		default: // fortNorth
			g.generateAndAddPiece(random, b.minX+1, b.minY, b.minZ-1, fortNorth, depth)
			g.generateAndAddPiece(random, b.minX-1, b.minY, b.minZ+1, fortWest, depth)
			g.generateAndAddPiece(random, b.maxX+1, b.minY, b.minZ+1, fortEast, depth)
		}
		if p.isTwoFloored {
			if random.nextBoolean() {
				g.generateAndAddPiece(random, b.minX+1, b.minY+4, b.minZ-1, fortNorth, depth)
			}
			if random.nextBoolean() {
				g.generateAndAddPiece(random, b.minX-1, b.minY+4, b.minZ+1, fortWest, depth)
			}
			if random.nextBoolean() {
				g.generateAndAddPiece(random, b.maxX+1, b.minY+4, b.minZ+1, fortEast, depth)
			}
			if random.nextBoolean() {
				g.generateAndAddPiece(random, b.minX+1, b.minY+4, b.maxZ+1, fortSouth, depth)
			}
		}

	case msStairs:
		switch p.dir {
		case fortSouth:
			g.generateAndAddPiece(random, b.minX, b.minY, b.maxZ+1, fortSouth, depth)
		case fortWest:
			g.generateAndAddPiece(random, b.minX-1, b.minY, b.minZ, fortWest, depth)
		case fortEast:
			g.generateAndAddPiece(random, b.maxX+1, b.minY, b.minZ, fortEast, depth)
		default: // fortNorth
			g.generateAndAddPiece(random, b.minX, b.minY, b.minZ-1, fortNorth, depth)
		}

	case msCorridor:
		roll := random.nextIntBounded(4)
		switch p.dir {
		case fortSouth:
			if roll <= 1 {
				g.generateAndAddPiece(random, b.minX, b.minY-1+random.nextIntBounded(3), b.maxZ+1, p.dir, depth)
			} else if roll == 2 {
				g.generateAndAddPiece(random, b.minX-1, b.minY-1+random.nextIntBounded(3), b.maxZ-3, fortWest, depth)
			} else {
				g.generateAndAddPiece(random, b.maxX+1, b.minY-1+random.nextIntBounded(3), b.maxZ-3, fortEast, depth)
			}
		case fortWest:
			if roll <= 1 {
				g.generateAndAddPiece(random, b.minX-1, b.minY-1+random.nextIntBounded(3), b.minZ, p.dir, depth)
			} else if roll == 2 {
				g.generateAndAddPiece(random, b.minX, b.minY-1+random.nextIntBounded(3), b.minZ-1, fortNorth, depth)
			} else {
				g.generateAndAddPiece(random, b.minX, b.minY-1+random.nextIntBounded(3), b.maxZ+1, fortSouth, depth)
			}
		case fortEast:
			if roll <= 1 {
				g.generateAndAddPiece(random, b.maxX+1, b.minY-1+random.nextIntBounded(3), b.minZ, p.dir, depth)
			} else if roll == 2 {
				g.generateAndAddPiece(random, b.maxX-3, b.minY-1+random.nextIntBounded(3), b.minZ-1, fortNorth, depth)
			} else {
				g.generateAndAddPiece(random, b.maxX-3, b.minY-1+random.nextIntBounded(3), b.maxZ+1, fortSouth, depth)
			}
		default: // fortNorth
			if roll <= 1 {
				g.generateAndAddPiece(random, b.minX, b.minY-1+random.nextIntBounded(3), b.minZ-1, p.dir, depth)
			} else if roll == 2 {
				g.generateAndAddPiece(random, b.minX-1, b.minY-1+random.nextIntBounded(3), b.minZ, fortWest, depth)
			} else {
				g.generateAndAddPiece(random, b.maxX+1, b.minY-1+random.nextIntBounded(3), b.minZ, fortEast, depth)
			}
		}
		if depth < 8 {
			if p.dir == fortNorth || p.dir == fortSouth {
				for z := b.minZ + 3; z+3 <= b.maxZ; z += 5 {
					r := random.nextIntBounded(5)
					if r == 0 {
						g.generateAndAddPiece(random, b.minX-1, b.minY, z, fortWest, depth+1)
					} else if r == 1 {
						g.generateAndAddPiece(random, b.maxX+1, b.minY, z, fortEast, depth+1)
					}
				}
			} else {
				for x := b.minX + 3; x+3 <= b.maxX; x += 5 {
					r := random.nextIntBounded(5)
					if r == 0 {
						g.generateAndAddPiece(random, x, b.minY, b.minZ-1, fortNorth, depth+1)
					} else if r == 1 {
						g.generateAndAddPiece(random, x, b.minY, b.maxZ+1, fortSouth, depth+1)
					}
				}
			}
		}
	}
}

func (r *structureRuntime) buildMineshaft(seed int64, originX, originZ int, def structureDefinition, router *Router) *structureStart {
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
	random.setLargeFeatureSeed(seed, originX, originZ)
	// MineshaftStructure.findGenerationPoint calls context.random().nextDouble() once!
	random.nextDouble()

	mesa := def.MineshaftType == "mesa"
	sx, sz := originX*16+2, originZ*16+2
	roomBox := fortBox{
		minX: sx, minY: 50, minZ: sz,
		maxX: sx + 7 + random.nextIntBounded(6),
		maxY: 54 + random.nextIntBounded(6),
		maxZ: sz + 7 + random.nextIntBounded(6),
	}
	room := &mineshaftPieceData{
		kind: msRoom, mesa: mesa, hasDir: false, box: roomBox, genDepth: 0,
	}
	gen := &msGenerator{
		mesa:       mesa,
		startBox:   roomBox,
		pieces:     make([]*mineshaftPieceData, 0, 32),
		r1504Boxes: make([]fortBox, 0, 32),
	}
	gen.r1504AddPiece(room)
	gen.addChildren(room, random)

	allBox := gen.r1504AllBox

	var dy int
	if mesa {
		cx := allBox.minX + (allBox.maxX-allBox.minX+1)/2
		cy := allBox.minY + (allBox.maxY-allBox.minY+1)/2
		cz := allBox.minZ + (allBox.maxZ-allBox.minZ+1)/2
		surfaceY := seaLevel
		if router != nil {
			surfaceY = r.projectStartHeight(router, "WORLD_SURFACE_WG", cx, cz) - 1
		}
		targetY := seaLevel
		if surfaceY > seaLevel {
			targetY = seaLevel + random.nextIntBounded(surfaceY-seaLevel+1)
		}
		dy = targetY - cy
	} else {
		maxY := seaLevel - 10
		yPos := (allBox.maxY - allBox.minY + 1) + minY + 1
		if yPos < maxY {
			yPos += random.nextIntBounded(maxY - yPos)
		}
		dy = yPos - allBox.maxY
	}
	for _, p := range gen.pieces {
		p.box.minY += dy
		p.box.maxY += dy
		for i := range p.entrances {
			p.entrances[i].minY += dy
			p.entrances[i].maxY += dy
		}
	}

	name := "minecraft:mineshaft"
	if mesa {
		name = "minecraft:mineshaft_mesa"
	}
	start := &structureStart{pieces: make([]structurePiece, 0, len(gen.pieces))}
	for _, p := range gen.pieces {
		start.pieces = append(start.pieces, structurePiece{
			name:      name,
			origin:    [3]int{p.box.minX, p.box.minY, p.box.minZ},
			size:      [3]int{p.box.maxX - p.box.minX + 1, p.box.maxY - p.box.minY + 1, p.box.maxZ - p.box.minZ + 1},
			mineshaft: p,
		})
	}
	return start
}

// --- Post-process placement (exact mirror of MineshaftPieces.*.postProcess) ---

type msEmitter struct {
	chunk  *GeneratedChunk
	biomes *BiomeSource
	data   *mineshaftPieceData
}

var (
	msOakLogState        = SurfaceBlock{Name: "minecraft:oak_log", Properties: map[string]string{"axis": "y"}}
	msDarkOakLogState    = SurfaceBlock{Name: "minecraft:dark_oak_log", Properties: map[string]string{"axis": "y"}}
	msOakPlanksState     = SurfaceBlock{Name: "minecraft:oak_planks"}
	msDarkOakPlanksState = SurfaceBlock{Name: "minecraft:dark_oak_planks"}
	msIronChainState     = SurfaceBlock{Name: "minecraft:iron_chain", Properties: map[string]string{"axis": "y", "waterlogged": "false"}}
	msRailNSState        = SurfaceBlock{Name: "minecraft:rail", Properties: map[string]string{"shape": "north_south", "waterlogged": "false"}}
	msRailEWState        = SurfaceBlock{Name: "minecraft:rail", Properties: map[string]string{"shape": "east_west", "waterlogged": "false"}}
	msOakFenceNone       = SurfaceBlock{Name: "minecraft:oak_fence", Properties: map[string]string{"north": "false", "east": "false", "south": "false", "west": "false", "waterlogged": "false"}}
	msOakFenceW          = SurfaceBlock{Name: "minecraft:oak_fence", Properties: map[string]string{"north": "false", "east": "false", "south": "false", "west": "true", "waterlogged": "false"}}
	msOakFenceE          = SurfaceBlock{Name: "minecraft:oak_fence", Properties: map[string]string{"north": "false", "east": "true", "south": "false", "west": "false", "waterlogged": "false"}}
	msDarkOakFenceNone   = SurfaceBlock{Name: "minecraft:dark_oak_fence", Properties: map[string]string{"north": "false", "east": "false", "south": "false", "west": "false", "waterlogged": "false"}}
	msDarkOakFenceW      = SurfaceBlock{Name: "minecraft:dark_oak_fence", Properties: map[string]string{"north": "false", "east": "false", "south": "false", "west": "true", "waterlogged": "false"}}
	msDarkOakFenceE      = SurfaceBlock{Name: "minecraft:dark_oak_fence", Properties: map[string]string{"north": "false", "east": "true", "south": "false", "west": "false", "waterlogged": "false"}}
	msNeighborOffsets    = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
)

func (e *msEmitter) woodState() SurfaceBlock {
	if e.data.mesa {
		return msDarkOakLogState
	}
	return msOakLogState
}

func (e *msEmitter) planksState() SurfaceBlock {
	if e.data.mesa {
		return msDarkOakPlanksState
	}
	return msOakPlanksState
}

func (e *msEmitter) fenceState(n, ea, s, w bool) SurfaceBlock {
	if !n && !s {
		if !ea && !w {
			if e.data.mesa {
				return msDarkOakFenceNone
			}
			return msOakFenceNone
		}
		if w && !ea {
			if e.data.mesa {
				return msDarkOakFenceW
			}
			return msOakFenceW
		}
		if ea && !w {
			if e.data.mesa {
				return msDarkOakFenceE
			}
			return msOakFenceE
		}
	}
	name := "minecraft:oak_fence"
	if e.data.mesa {
		name = "minecraft:dark_oak_fence"
	}
	return SurfaceBlock{
		Name: name,
		Properties: map[string]string{
			"north": fortBoolString(n), "east": fortBoolString(ea),
			"south": fortBoolString(s), "west": fortBoolString(w),
			"waterlogged": "false",
		},
	}
}

func (e *msEmitter) worldPos(lx, ly, lz int) (int, int, int) {
	if !e.data.hasDir {
		return lx, ly, lz
	}
	return pieceWorldPos(e.data.box, e.data.dir, lx, ly, lz)
}

func (e *msEmitter) getBlock(lx, ly, lz int) SurfaceBlock {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return airState
	}
	return e.chunk.BlockAt(wx, wy, wz)
}

func (e *msEmitter) canBeReplacedBlock(b SurfaceBlock) bool {
	if b.Name == "minecraft:iron_chain" {
		return false
	}
	if e.data.mesa {
		return b.Name != "minecraft:dark_oak_planks" && b.Name != "minecraft:dark_oak_log" && b.Name != "minecraft:dark_oak_fence"
	}
	return b.Name != "minecraft:oak_planks" && b.Name != "minecraft:oak_log" && b.Name != "minecraft:oak_fence"
}

func (e *msEmitter) canBeReplaced(lx, ly, lz int) bool {
	return e.canBeReplacedBlock(e.getBlock(lx, ly, lz))
}

func (e *msEmitter) placeBlock(lx, ly, lz int, state SurfaceBlock) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	if !e.canBeReplacedBlock(e.chunk.BlockAt(wx, wy, wz)) {
		return
	}
	if e.data.hasDir {
		state = shTransformState(state, e.data.dir)
	}
	e.chunk.SetBlock(wx, wy, wz, state)
}

func (e *msEmitter) isInterior(lx, ly, lz int) bool {
	wx, wy, wz := e.worldPos(lx, ly+1, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return false
	}
	h, ok := e.chunk.HeightmapY(wx, wz, "OCEAN_FLOOR_WG")
	if !ok {
		return false
	}
	return wy < h+1
}

func (e *msEmitter) isInInvalidLocation() bool {
	cMinX, cMaxX := e.chunk.MinX, e.chunk.MinX+15
	cMinZ, cMaxZ := e.chunk.MinZ, e.chunk.MinZ+15
	cMinY, cMaxY := e.chunk.MinY, e.chunk.MinY+e.chunk.Height-1
	b := e.data.box
	minX := max(b.minX-1, cMinX)
	minY := max(b.minY-1, cMinY)
	minZ := max(b.minZ-1, cMinZ)
	maxX := min(b.maxX+1, cMaxX)
	maxY := min(b.maxY+1, cMaxY)
	maxZ := min(b.maxZ+1, cMaxZ)
	if minX > maxX || minY > maxY || minZ > maxZ {
		return false
	}
	// Check #minecraft:mineshaft_blocking (deep_dark) at midpoint
	if e.biomes != nil {
		midX, midY, midZ := (minX+maxX)/2, (minY+maxY)/2, (minZ+maxZ)/2
		if e.biomes.BiomeAt(midX, midY, midZ) == "minecraft:deep_dark" {
			return true
		}
	}
	for x := minX; x <= maxX; x++ {
		for z := minZ; z <= maxZ; z++ {
			if e.chunk.BlockAt(x, minY, z).HasFluid() || e.chunk.BlockAt(x, maxY, z).HasFluid() {
				return true
			}
		}
	}
	for x := minX; x <= maxX; x++ {
		for y := minY; y <= maxY; y++ {
			if e.chunk.BlockAt(x, y, minZ).HasFluid() || e.chunk.BlockAt(x, y, maxZ).HasFluid() {
				return true
			}
		}
	}
	for z := minZ; z <= maxZ; z++ {
		for y := minY; y <= maxY; y++ {
			if e.chunk.BlockAt(minX, y, z).HasFluid() || e.chunk.BlockAt(maxX, y, z).HasFluid() {
				return true
			}
		}
	}
	return false
}

func (e *msEmitter) fillBox(x1, y1, z1, x2, y2, z2 int, boundary, inside SurfaceBlock, skipAir bool) {
	fillPieceBox(x1, y1, z1, x2, y2, z2, boundary, inside, skipAir, e.getBlock, e.placeBlock)
}

func (e *msEmitter) maybeBox(random *legacyRandom, prob float32, x1, y1, z1, x2, y2, z2 int, boundary, inside SurfaceBlock, skipAir, onlyInterior bool) {
	for y := y1; y <= y2; y++ {
		for z := z1; z <= z2; z++ {
			for x := x1; x <= x2; x++ {
				if random.nextFloat() > prob {
					continue
				}
				if skipAir && e.getBlock(x, y, z).IsAir() {
					continue
				}
				if onlyInterior && !e.isInterior(x, y, z) {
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

func (e *msEmitter) maybeBlock(random *legacyRandom, prob float32, lx, ly, lz int, state SurfaceBlock) {
	if random.nextFloat() < prob {
		e.placeBlock(lx, ly, lz, state)
	}
}

func (e *msEmitter) upperHalfSphere(x1, y1, z1, x2, y2, z2 int, state SurfaceBlock) {
	spanX := float32(x2 - x1 + 1)
	spanY := float32(y2 - y1 + 1)
	spanZ := float32(z2 - z1 + 1)
	midX := float32(x1) + spanX/2.0
	midZ := float32(z1) + spanZ/2.0
	for y := y1; y <= y2; y++ {
		dy := float32(y-y1) / spanY
		for x := x1; x <= x2; x++ {
			dx := (float32(x) - midX) / (spanX * 0.5)
			for z := z1; z <= z2; z++ {
				dz := (float32(z) - midZ) / (spanZ * 0.5)
				if dx*dx+dy*dy+dz*dz <= 1.05 {
					e.placeBlock(x, y, z, state)
				}
			}
		}
	}
}

func msFaceSturdy(state SurfaceBlock) bool {
	if state.IsAir() || state.HasFluid() {
		return false
	}
	switch state.Name {
	case "minecraft:stone", "minecraft:deepslate", "minecraft:dirt", "minecraft:cobblestone",
		"minecraft:cobbled_deepslate", "minecraft:oak_planks", "minecraft:dark_oak_planks",
		"minecraft:granite", "minecraft:diorite", "minecraft:andesite", "minecraft:tuff",
		"minecraft:terracotta", "minecraft:gravel", "minecraft:sandstone", "minecraft:red_sandstone",
		"minecraft:sand", "minecraft:red_sand", "minecraft:netherrack":
		return true
	case "minecraft:oak_fence", "minecraft:dark_oak_fence", "minecraft:iron_chain",
		"minecraft:iron_bars", "minecraft:chest", "minecraft:mob_spawner", "minecraft:spawner",
		"minecraft:cobweb", "minecraft:rail", "minecraft:torch", "minecraft:wall_torch":
		return false
	}
	if templateNonMotionBlocking(state.Name) {
		return false
	}
	if strings.HasSuffix(state.Name, "_slab") && state.Properties["type"] == "bottom" {
		return false
	}
	if strings.HasSuffix(state.Name, "_stairs") && state.Properties["half"] != "top" {
		return false
	}
	if strings.HasSuffix(state.Name, "_fence") || strings.HasSuffix(state.Name, "_wall") ||
		strings.HasSuffix(state.Name, "_pane") || strings.HasSuffix(state.Name, "_door") ||
		strings.HasSuffix(state.Name, "_trapdoor") {
		return false
	}
	return true
}

func msIsFallingBlock(name string) bool {
	switch name {
	case "minecraft:sand", "minecraft:red_sand", "minecraft:gravel", "minecraft:suspicious_sand", "minecraft:suspicious_gravel":
		return true
	}
	return false
}

func (e *msEmitter) tryPlaceFloor(lx, ly, lz int, state SurfaceBlock) {
	if !e.isInterior(lx, ly, lz) {
		return
	}
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	if !msFaceSturdy(e.chunk.BlockAt(wx, wy, wz)) {
		e.chunk.SetBlock(wx, wy, wz, state)
	}
}

func (e *msEmitter) isSupportingBox(x1, x2, y, z int) bool {
	for x := x1; x <= x2; x++ {
		if e.getBlock(x, y+1, z).IsAir() {
			return false
		}
	}
	return true
}

func (e *msEmitter) hasPillarSupport(lx, ly, lz int) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	wood := e.woodState()
	fence := e.fenceState(false, false, false, false)
	dist := 1
	checkDown := true
	checkUp := true
	minY := e.chunk.MinY
	maxY := e.chunk.MinY + e.chunk.Height
	for checkDown || checkUp {
		if checkDown {
			cy := wy - dist
			if cy >= minY {
				st := e.chunk.BlockAt(wx, cy, wz)
				rep := fortReplaceableForFoundation(st) && st.Name != "minecraft:lava"
				if !rep && msFaceSturdy(st) {
					for y := cy + 1; y < wy; y++ {
						e.chunk.SetBlock(wx, y, wz, wood)
					}
					return
				}
				checkDown = dist <= 20 && rep && cy > minY+1
			} else {
				checkDown = false
			}
		}
		if checkUp {
			cy := wy + dist
			if cy < maxY {
				st := e.chunk.BlockAt(wx, cy, wz)
				rep := fortReplaceableForFoundation(st)
				if !rep && msFaceSturdy(st) && !msIsFallingBlock(st.Name) {
					if wy+1 < maxY {
						e.chunk.SetBlock(wx, wy+1, wz, fence)
					}
					for y := wy + 2; y < cy; y++ {
						e.chunk.SetBlock(wx, y, wz, msIronChainState)
					}
					return
				}
				checkUp = dist <= 50 && rep && cy < maxY-1
			} else {
				checkUp = false
			}
		}
		dist++
	}
}

func (e *msEmitter) placeDoubleSupport(lx, ly, lz int) {
	planksName := e.planksState().Name
	if e.getBlock(lx, ly, lz).Name == planksName {
		e.hasPillarSupport(lx, ly, lz)
	}
	if e.getBlock(lx+2, ly, lz).Name == planksName {
		e.hasPillarSupport(lx+2, ly, lz)
	}
}

func (e *msEmitter) placeSupport(x1, y1, z, y2, x2 int, random *legacyRandom) {
	if !e.isSupportingBox(x1, x2, y2, z) {
		return
	}
	planks := e.planksState()
	e.fillBox(x1, y1, z, x1, y2-1, z, e.fenceState(false, false, false, true), caveAirState, false)
	e.fillBox(x2, y1, z, x2, y2-1, z, e.fenceState(false, true, false, false), caveAirState, false)
	if random.nextIntBounded(4) == 0 {
		e.fillBox(x1, y2, z, x1, y2, z, planks, caveAirState, false)
		e.fillBox(x2, y2, z, x2, y2, z, planks, caveAirState, false)
	} else {
		e.fillBox(x1, y2, z, x2, y2, z, planks, caveAirState, false)
		e.maybeBlock(random, 0.05, x1+1, y2, z-1, shWallTorch("south"))
		e.maybeBlock(random, 0.05, x1+1, y2, z+1, shWallTorch("north"))
	}
}

func (e *msEmitter) hasSurroundingWalls(lx, ly, lz, minNeighbors int) bool {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	count := 0
	for _, o := range msNeighborOffsets {
		nx, ny, nz := wx+o[0], wy+o[1], wz+o[2]
		if e.chunk.InRange(nx, ny, nz) && msFaceSturdy(e.chunk.BlockAt(nx, ny, nz)) {
			count++
			if count >= minNeighbors {
				return true
			}
		}
	}
	return false
}

func (e *msEmitter) maybePlaceCobweb(random *legacyRandom, prob float32, lx, ly, lz int) {
	if e.isInterior(lx, ly, lz) && random.nextFloat() < prob && e.hasSurroundingWalls(lx, ly, lz, 2) {
		e.placeBlock(lx, ly, lz, shCobwebState)
	}
}

func (e *msEmitter) createChestMinecart(random *legacyRandom, lx, ly, lz int) {
	wx, wy, wz := e.worldPos(lx, ly, lz)
	if !e.chunk.InRange(wx, wy, wz) {
		return
	}
	if !e.chunk.BlockAt(wx, wy, wz).IsAir() {
		return
	}
	if wy-1 < e.chunk.MinY || e.chunk.BlockAt(wx, wy-1, wz).IsAir() {
		return
	}
	rail := msRailEWState
	if random.nextBoolean() {
		rail = msRailNSState
	}
	e.placeBlock(lx, ly, lz, rail)
	// Consume LootTableSeed on chest minecart entity to keep shared random aligned.
	_ = random.nextLong()
}

func (e *msEmitter) placeCrossingPillar(x, y1, z, y2 int) {
	if !e.getBlock(x, y2+1, z).IsAir() {
		e.fillBox(x, y1, z, x, y2, z, e.planksState(), caveAirState, false)
	}
}

func placeMineshaftPiece(chunk *GeneratedChunk, piece structurePiece, biomes *BiomeSource, random *legacyRandom) {
	if piece.mineshaft == nil {
		return
	}
	if random == nil {
		random = newLegacyRandom(0)
	}
	e := &msEmitter{chunk: chunk, biomes: biomes, data: piece.mineshaft}
	if e.isInInvalidLocation() {
		return
	}
	d := piece.mineshaft
	b := d.box
	planks := e.planksState()

	switch d.kind {
	case msRoom:
		e.fillBox(b.minX, b.minY+1, b.minZ, b.maxX, min(b.minY+3, b.maxY), b.maxZ, caveAirState, caveAirState, false)
		for _, ent := range d.entrances {
			e.fillBox(ent.minX, ent.maxY-2, ent.minZ, ent.maxX, ent.maxY, ent.maxZ, caveAirState, caveAirState, false)
		}
		e.upperHalfSphere(b.minX, b.minY+4, b.minZ, b.maxX, b.maxY, b.maxZ, caveAirState)

	case msCrossing:
		if d.isTwoFloored {
			e.fillBox(b.minX+1, b.minY, b.minZ, b.maxX-1, b.minY+2, b.maxZ, caveAirState, caveAirState, false)
			e.fillBox(b.minX, b.minY, b.minZ+1, b.maxX, b.minY+2, b.maxZ-1, caveAirState, caveAirState, false)
			e.fillBox(b.minX+1, b.maxY-2, b.minZ, b.maxX-1, b.maxY, b.maxZ, caveAirState, caveAirState, false)
			e.fillBox(b.minX, b.maxY-2, b.minZ+1, b.maxX, b.maxY, b.maxZ-1, caveAirState, caveAirState, false)
			e.fillBox(b.minX+1, b.minY+3, b.minZ+1, b.maxX-1, b.minY+3, b.maxZ-1, caveAirState, caveAirState, false)
		} else {
			e.fillBox(b.minX+1, b.minY, b.minZ, b.maxX-1, b.maxY, b.maxZ, caveAirState, caveAirState, false)
			e.fillBox(b.minX, b.minY, b.minZ+1, b.maxX, b.maxY, b.maxZ-1, caveAirState, caveAirState, false)
		}
		e.placeCrossingPillar(b.minX+1, b.minY, b.minZ+1, b.maxY)
		e.placeCrossingPillar(b.minX+1, b.minY, b.maxZ-1, b.maxY)
		e.placeCrossingPillar(b.maxX-1, b.minY, b.minZ+1, b.maxY)
		e.placeCrossingPillar(b.maxX-1, b.minY, b.maxZ-1, b.maxY)
		floorY := b.minY - 1
		for x := b.minX; x <= b.maxX; x++ {
			for z := b.minZ; z <= b.maxZ; z++ {
				e.tryPlaceFloor(x, floorY, z, planks)
			}
		}

	case msStairs:
		e.fillBox(0, 5, 0, 2, 7, 1, caveAirState, caveAirState, false)
		e.fillBox(0, 0, 7, 2, 2, 8, caveAirState, caveAirState, false)
		for i := 0; i < 5; i++ {
			yLow := 5 - i
			if i < 4 {
				yLow--
			}
			e.fillBox(0, yLow, 2+i, 2, 7-i, 2+i, caveAirState, caveAirState, false)
		}

	case msCorridor:
		maxZ := d.numSections*5 - 1
		e.fillBox(0, 0, 0, 2, 1, maxZ, caveAirState, caveAirState, false)
		e.maybeBox(random, 0.8, 0, 2, 0, 2, 2, maxZ, caveAirState, caveAirState, false, false)
		if d.hasSpiders {
			e.maybeBox(random, 0.6, 0, 0, 0, 2, 1, maxZ, shCobwebState, caveAirState, false, true)
		}
		placedSpawner := false
		for sec := 0; sec < d.numSections; sec++ {
			z := 2 + sec*5
			e.placeSupport(0, 0, z, 2, 2, random)
			e.maybePlaceCobweb(random, 0.1, 0, 2, z-1)
			e.maybePlaceCobweb(random, 0.1, 2, 2, z-1)
			e.maybePlaceCobweb(random, 0.1, 0, 2, z+1)
			e.maybePlaceCobweb(random, 0.1, 2, 2, z+1)
			e.maybePlaceCobweb(random, 0.05, 0, 2, z-2)
			e.maybePlaceCobweb(random, 0.05, 2, 2, z-2)
			e.maybePlaceCobweb(random, 0.05, 0, 2, z+2)
			e.maybePlaceCobweb(random, 0.05, 2, 2, z+2)
			if random.nextIntBounded(100) == 0 {
				e.createChestMinecart(random, 2, 0, z-1)
			}
			if random.nextIntBounded(100) == 0 {
				e.createChestMinecart(random, 0, 0, z+1)
			}
			if d.hasSpiders && !placedSpawner {
				sz := z - 1 + random.nextIntBounded(3)
				wx, wy, wz := e.worldPos(1, 0, sz)
				if chunk.InRange(wx, wy, wz) && e.isInterior(1, 0, sz) {
					placedSpawner = true
					chunk.SetBlock(wx, wy, wz, SurfaceBlock{Name: "minecraft:spawner"})
					chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
						Type: "minecraft:spawner", SpawnerEntity: "minecraft:cave_spider",
						SpawnerDelay: 20, SpawnerMinDelay: 200, SpawnerMaxDelay: 800,
						Data: nbtCompound{"id": "minecraft:spawner"},
					})
				}
			}
		}
		for x := 0; x <= 2; x++ {
			for z := 0; z <= maxZ; z++ {
				e.tryPlaceFloor(x, -1, z, planks)
			}
		}
		e.placeDoubleSupport(0, -1, 2)
		if d.numSections > 1 {
			e.placeDoubleSupport(0, -1, maxZ-2)
		}
		if d.hasRails {
			rail := msRailNSState
			for z := 0; z <= maxZ; z++ {
				below := e.getBlock(1, -1, z)
				if !msFaceSturdy(below) {
					continue
				}
				prob := float32(0.9)
				if e.isInterior(1, 0, z) {
					prob = 0.7
				}
				e.maybeBlock(random, prob, 1, 0, z, rail)
			}
		}
	}
}
