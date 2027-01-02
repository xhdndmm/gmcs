//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "gmcs/internal/registry"

const (
	monumentDown = iota
	monumentUp
	monumentNorth
	monumentSouth
	monumentWest
	monumentEast
)

var (
	monumentRough   = SurfaceBlock{Name: "minecraft:prismarine"}
	monumentBrick   = SurfaceBlock{Name: "minecraft:prismarine_bricks"}
	monumentDark    = SurfaceBlock{Name: "minecraft:dark_prismarine"}
	monumentLantern = SurfaceBlock{Name: "minecraft:sea_lantern"}
	monumentGold    = SurfaceBlock{Name: "minecraft:gold_block"}
	monumentSponge  = SurfaceBlock{Name: "minecraft:wet_sponge"}
	monumentWater   = SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}
)

type monumentRoom struct {
	id              int
	neighbors       [6]*monumentRoom
	open            [6]bool
	claimed, source bool
	visit           int
}

func (r *monumentRoom) connect(dir int, other *monumentRoom) {
	r.neighbors[dir] = other
	other.neighbors[dir^1] = r
}

func (r *monumentRoom) openCount() int {
	count := 0
	for _, open := range r.open {
		if open {
			count++
		}
	}
	return count
}

func (r *monumentRoom) findsSource(visit int) bool {
	if r.source {
		return true
	}
	r.visit = visit
	for i, other := range r.neighbors {
		if other != nil && r.open[i] && other.visit != visit && other.findsSource(visit) {
			return true
		}
	}
	return false
}

type monumentChild struct {
	kind    string
	box     fortBox
	room    *monumentRoom
	variant int
}

type monumentLayout struct {
	dir      fortDir
	box      fortBox
	children []monumentChild
}

func (r *structureRuntime) buildOceanMonument(seed int64, originX, originZ int, _ *Router) *structureStart {
	layout := newMonumentLayout(seed, originX, originZ)
	return &structureStart{pieces: []structurePiece{{
		name:     "minecraft:ocean_monument",
		origin:   [3]int{layout.box.minX, layout.box.minY, layout.box.minZ},
		size:     [3]int{layout.box.width(), layout.box.height(), layout.box.depth()},
		monument: layout,
	}}}
}

func monumentSurroundingsAllowed(biomes *BiomeSource, x, y, z int) bool {
	if biomes == nil {
		return false
	}
	const radius = 29
	for qz := (z - radius) >> 2; qz <= (z+radius)>>2; qz++ {
		for qx := (x - radius) >> 2; qx <= (x+radius)>>2; qx++ {
			for qy := (y - radius) >> 2; qy <= (y+radius)>>2; qy++ {
				name := biomes.BiomeAt(qx, qy, qz)
				id, ok := registry.SyncEntryID("minecraft:worldgen/biome", name)
				if !ok || !registry.WorldgenBiomeInTag("minecraft:required_ocean_monument_surrounding", id) {
					return false
				}
			}
		}
	}
	return true
}

func newMonumentLayout(seed int64, originX, originZ int) *monumentLayout {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	dir := fortDir(random.nextIntBounded(4))
	layout := &monumentLayout{dir: dir,
		box: fortPieceBounds(originX*16-29, 39, originZ*16-29, dir, 58, 23, 58)}
	rooms, source, core := monumentRoomGraph(random)
	source.claimed = true
	layout.addRoom("entranceRoom", source, 1, 1, 1, 0)
	layout.addRoom("coreRoom", core, 2, 2, 2, 0)
	for _, room := range rooms {
		if room.claimed || room.id >= 75 {
			continue
		}
		east, north, up := room.neighbors[monumentEast], room.neighbors[monumentNorth], room.neighbors[monumentUp]
		switch {
		case room.open[monumentEast] && !east.claimed && room.open[monumentUp] && !up.claimed &&
			east.open[monumentUp] && !east.neighbors[monumentUp].claimed:
			room.claimed, east.claimed, up.claimed, east.neighbors[monumentUp].claimed = true, true, true, true
			layout.addRoom("doubleXYRoom", room, 2, 2, 1, 0)
		case room.open[monumentNorth] && !north.claimed && room.open[monumentUp] && !up.claimed &&
			north.open[monumentUp] && !north.neighbors[monumentUp].claimed:
			room.claimed, north.claimed, up.claimed, north.neighbors[monumentUp].claimed = true, true, true, true
			layout.addRoom("doubleYZRoom", room, 1, 2, 2, 0)
		case room.open[monumentNorth] && !north.claimed:
			room.claimed, north.claimed = true, true
			layout.addRoom("doubleZRoom", room, 1, 1, 2, 0)
		case room.open[monumentEast] && !east.claimed:
			room.claimed, east.claimed = true, true
			layout.addRoom("doubleXRoom", room, 2, 1, 1, 0)
		case room.open[monumentUp] && !up.claimed:
			room.claimed, up.claimed = true, true
			layout.addRoom("doubleYRoom", room, 1, 2, 1, 0)
		case !room.open[monumentWest] && !room.open[monumentEast] && !room.open[monumentNorth] &&
			!room.open[monumentSouth] && !room.open[monumentUp]:
			room.claimed = true
			layout.addRoom("spongeRoom", room, 1, 1, 1, 0)
		default:
			room.claimed = true
			layout.addRoom("simpleRoom", room, 1, 1, 1, random.nextIntBounded(3))
		}
	}
	// All internal room boxes are shifted by MonumentBuilding's local (9,0,22).
	anchor := monumentWorldPos(layout.box, dir, 9, 0, 22)
	for i := range layout.children {
		box := &layout.children[i].box
		box.minX += anchor[0]
		box.maxX += anchor[0]
		box.minY += anchor[1]
		box.maxY += anchor[1]
		box.minZ += anchor[2]
		box.maxZ += anchor[2]
	}
	variant := int(random.nextInt())
	for _, child := range []struct {
		kind     string
		min, max [3]int
		variant  int
	}{
		{"wingRoom", [3]int{1, 1, 1}, [3]int{23, 8, 21}, variant & 1},
		{"wingRoom", [3]int{34, 1, 1}, [3]int{56, 8, 21}, (variant + 1) & 1},
		{"penthouse", [3]int{22, 13, 22}, [3]int{35, 17, 35}, 0},
	} {
		a := monumentWorldPos(layout.box, dir, child.min[0], child.min[1], child.min[2])
		b := monumentWorldPos(layout.box, dir, child.max[0], child.max[1], child.max[2])
		layout.children = append(layout.children, monumentChild{kind: child.kind, variant: child.variant,
			box: fortBox{min(a[0], b[0]), min(a[1], b[1]), min(a[2], b[2]), max(a[0], b[0]), max(a[1], b[1]), max(a[2], b[2])}})
	}
	return layout
}

func monumentRoomGraph(random *legacyRandom) ([]*monumentRoom, *monumentRoom, *monumentRoom) {
	var grid [75]*monumentRoom
	for x := 0; x < 5; x++ {
		for z := 0; z < 4; z++ {
			for y := 0; y < 2; y++ {
				id := 25*y + 5*z + x
				grid[id] = &monumentRoom{id: id}
			}
		}
	}
	for x := 1; x < 4; x++ {
		for z := 0; z < 2; z++ {
			id := 50 + 5*z + x
			grid[id] = &monumentRoom{id: id}
		}
	}
	steps := [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
	for x := 0; x < 5; x++ {
		for z := 0; z < 5; z++ {
			for y := 0; y < 3; y++ {
				room := grid[25*y+5*z+x]
				if room == nil {
					continue
				}
				for dir, step := range steps {
					nx, ny, nz := x+step[0], y+step[1], z+step[2]
					if nx < 0 || nx >= 5 || ny < 0 || ny >= 3 || nz < 0 || nz >= 5 {
						continue
					}
					other := grid[25*ny+5*nz+nx]
					if other == nil {
						continue
					}
					if nz != z {
						dir ^= 1
					}
					room.connect(dir, other)
				}
			}
		}
	}
	top, left, right := &monumentRoom{id: 1003, claimed: true}, &monumentRoom{id: 1001, claimed: true}, &monumentRoom{id: 1002, claimed: true}
	grid[52].connect(monumentUp, top)
	grid[25].connect(monumentSouth, left)
	grid[29].connect(monumentSouth, right)
	source := grid[2]
	source.source = true
	core := grid[10+random.nextIntBounded(4)]
	for _, room := range []*monumentRoom{core, core.neighbors[monumentEast], core.neighbors[monumentNorth],
		core.neighbors[monumentEast].neighbors[monumentNorth]} {
		room.claimed = true
		room.neighbors[monumentUp].claimed = true
	}
	rooms := make([]*monumentRoom, 0, 49)
	for _, room := range grid {
		if room == nil {
			continue
		}
		for dir, other := range room.neighbors {
			room.open[dir] = other != nil
		}
		rooms = append(rooms, room)
	}
	for dir, other := range top.neighbors {
		top.open[dir] = other != nil
	}
	for i := len(rooms); i > 1; i-- {
		j := random.nextIntBounded(i)
		rooms[i-1], rooms[j] = rooms[j], rooms[i-1]
	}
	visit := 1
	for _, room := range rooms {
		closed := 0
		for attempts := 0; closed < 2 && attempts < 5; attempts++ {
			dir := random.nextIntBounded(6)
			if !room.open[dir] {
				continue
			}
			other := room.neighbors[dir]
			room.open[dir], other.open[dir^1] = false, false
			connected := room.findsSource(visit)
			visit++
			if connected {
				connected = other.findsSource(visit)
				visit++
			}
			if connected {
				closed++
			} else {
				room.open[dir], other.open[dir^1] = true, true
			}
		}
	}
	rooms = append(rooms, top, left, right)
	return rooms, source, core
}

func (m *monumentLayout) addRoom(kind string, room *monumentRoom, sx, sy, sz, variant int) {
	if room == nil {
		return
	}
	x, z, y := room.id%5, room.id/5%5, room.id/25
	box := fortPieceBounds(0, 0, 0, m.dir, sx*8, sy*4, sz*8)
	dx, dz := x*8, z*8
	switch m.dir {
	case fortNorth:
		dz = -(z+sz)*8 + 1
	case fortWest:
		dx, dz = -(z+sz)*8+1, x*8
	case fortEast:
		dx, dz = z*8, x*8
	}
	box.minX += dx
	box.maxX += dx
	box.minY += y * 4
	box.maxY += y * 4
	box.minZ += dz
	box.maxZ += dz
	m.children = append(m.children, monumentChild{kind: kind, room: room, box: box, variant: variant})
}

type monumentEmitter struct {
	chunk    *GeneratedChunk
	random   *legacyRandom
	dir      fortDir
	box      fortBox
	room     *monumentRoom
	variant  int
	seaLevel int
}

func monumentWorldPos(box fortBox, dir fortDir, x, y, z int) [3]int {
	wx, wy, wz := pieceWorldPos(box, dir, x, y, z)
	return [3]int{wx, wy, wz}
}

func (e *monumentEmitter) set(x, y, z int, state SurfaceBlock) {
	pos := monumentWorldPos(e.box, e.dir, x, y, z)
	if e.chunk.InRange(pos[0], pos[1], pos[2]) {
		e.chunk.SetBlock(pos[0], pos[1], pos[2], state)
	}
}

func (e *monumentEmitter) block(x, y, z int) SurfaceBlock {
	pos := monumentWorldPos(e.box, e.dir, x, y, z)
	if !e.chunk.InRange(pos[0], pos[1], pos[2]) {
		return airState
	}
	return e.chunk.BlockAt(pos[0], pos[1], pos[2])
}

func (e *monumentEmitter) clippedWorldBox(x1, y1, z1, x2, y2, z2 int) (wx0, wy0, wz0, wx1, wy1, wz1 int, ok bool) {
	ax, ay, az := pieceWorldPos(e.box, e.dir, x1, y1, z1)
	bx, by, bz := pieceWorldPos(e.box, e.dir, x2, y2, z2)
	if ax <= bx {
		wx0, wx1 = ax, bx
	} else {
		wx0, wx1 = bx, ax
	}
	if ay <= by {
		wy0, wy1 = ay, by
	} else {
		wy0, wy1 = by, ay
	}
	if az <= bz {
		wz0, wz1 = az, bz
	} else {
		wz0, wz1 = bz, az
	}
	cMinX := e.chunk.MinX
	cMaxX := cMinX + 15
	if wx1 < cMinX || wx0 > cMaxX {
		return 0, 0, 0, 0, 0, 0, false
	}
	cMinZ := e.chunk.MinZ
	cMaxZ := cMinZ + 15
	if wz1 < cMinZ || wz0 > cMaxZ {
		return 0, 0, 0, 0, 0, 0, false
	}
	cMinY := e.chunk.MinY
	cMaxY := e.chunk.MinY + e.chunk.Height - 1
	if wy1 < cMinY || wy0 > cMaxY {
		return 0, 0, 0, 0, 0, 0, false
	}
	if wx0 < cMinX {
		wx0 = cMinX
	}
	if wx1 > cMaxX {
		wx1 = cMaxX
	}
	if wy0 < cMinY {
		wy0 = cMinY
	}
	if wy1 > cMaxY {
		wy1 = cMaxY
	}
	if wz0 < cMinZ {
		wz0 = cMinZ
	}
	if wz1 > cMaxZ {
		wz1 = cMaxZ
	}
	return wx0, wy0, wz0, wx1, wy1, wz1, true
}

func (e *monumentEmitter) fill(x1, y1, z1, x2, y2, z2 int, state SurfaceBlock) {
	wx0, wy0, wz0, wx1, wy1, wz1, ok := e.clippedWorldBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	for wy := wy0; wy <= wy1; wy++ {
		for wx := wx0; wx <= wx1; wx++ {
			for wz := wz0; wz <= wz1; wz++ {
				e.chunk.SetBlock(wx, wy, wz, state)
			}
		}
	}
}

func (e *monumentEmitter) fillWaterOnly(x1, y1, z1, x2, y2, z2 int, state SurfaceBlock) {
	wx0, wy0, wz0, wx1, wy1, wz1, ok := e.clippedWorldBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	for wy := wy0; wy <= wy1; wy++ {
		for wx := wx0; wx <= wx1; wx++ {
			for wz := wz0; wz <= wz1; wz++ {
				if e.chunk.BlockAt(wx, wy, wz).IsWater() {
					e.chunk.SetBlock(wx, wy, wz, state)
				}
			}
		}
	}
}

func (e *monumentEmitter) flood(x1, y1, z1, x2, y2, z2 int) {
	wx0, wy0, wz0, wx1, wy1, wz1, ok := e.clippedWorldBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	for wy := wy0; wy <= wy1; wy++ {
		target := monumentWater
		if wy >= e.seaLevel {
			target = airState
		}
		for wx := wx0; wx <= wx1; wx++ {
			for wz := wz0; wz <= wz1; wz++ {
				state := e.chunk.BlockAt(wx, wy, wz)
				switch state.Name {
				case "minecraft:water", "minecraft:ice", "minecraft:packed_ice", "minecraft:blue_ice":
					continue
				}
				e.chunk.SetBlock(wx, wy, wz, target)
			}
		}
	}
}

func (e *monumentEmitter) intersects(x1, z1, x2, z2 int) bool {
	a := monumentWorldPos(e.box, e.dir, x1, 0, z1)
	b := monumentWorldPos(e.box, e.dir, x2, 0, z2)
	return max(a[0], b[0]) >= e.chunk.MinX && min(a[0], b[0]) < e.chunk.MinX+16 &&
		max(a[2], b[2]) >= e.chunk.MinZ && min(a[2], b[2]) < e.chunk.MinZ+16
}

func (e *monumentEmitter) down(x, y, z int, state SurfaceBlock) {
	pos := monumentWorldPos(e.box, e.dir, x, y, z)
	if !e.chunk.InRange(pos[0], pos[1], pos[2]) {
		return
	}
	for pos[1] > e.chunk.MinY+1 && fortReplaceableForFoundation(e.chunk.BlockAt(pos[0], pos[1], pos[2])) {
		e.chunk.SetBlock(pos[0], pos[1], pos[2], state)
		pos[1]--
	}
}

func (e *monumentEmitter) elderGuardian(x, y, z int) {
	pos := monumentWorldPos(e.box, e.dir, x, y, z)
	if e.chunk.InRange(pos[0], pos[1], pos[2]) {
		e.chunk.AddEntity(GeneratedEntity{Type: "minecraft:elder_guardian", Pos: [3]float64{float64(pos[0]) + 0.5, float64(pos[1]), float64(pos[2]) + 0.5}})
	}
}

func placeMonumentPiece(chunk *GeneratedChunk, piece structurePiece, random *legacyRandom, seaLevel int) {
	layout := piece.monument
	if chunk == nil || layout == nil {
		return
	}
	e := monumentEmitter{chunk: chunk, box: layout.box, dir: layout.dir, random: random, seaLevel: seaLevel}
	e.flood(0, 0, 0, 58, max(seaLevel, 64)-e.box.minY, 58)
	e.wingShell(false, 0)
	e.wingShell(true, 33)
	e.entranceArches()
	e.facade()
	e.centralTower()
	e.lowerShell()
	e.middleShell()
	e.upperShell()
	for x := 0; x < 7; x++ {
		for z := 0; z < 7; {
			if z == 0 && x == 3 {
				z = 6
			}
			for dx := 0; dx < 4; dx++ {
				for dz := 0; dz < 4; dz++ {
					e.set(x*9+dx, 0, z*9+dz, monumentBrick)
					e.down(x*9+dx, -1, z*9+dz, monumentBrick)
				}
			}
			if x == 0 || x == 6 {
				z++
			} else {
				z += 6
			}
		}
	}
	for step := 0; step < 5; step++ {
		e.flood(-1-step, 2*step, -1-step, -1-step, 23, 58+step)
		e.flood(58+step, 2*step, -1-step, 58+step, 23, 58+step)
		e.flood(-step, 2*step, -1-step, 57+step, 23, -1-step)
		e.flood(-step, 2*step, 58+step, 57+step, 23, 58+step)
	}
	for _, child := range layout.children {
		box := child.box
		if box.maxX < chunk.MinX || box.minX >= chunk.MinX+16 || box.maxZ < chunk.MinZ || box.minZ >= chunk.MinZ+16 {
			continue
		}
		e.box, e.room, e.variant = box, child.room, child.variant
		switch child.kind {
		case "entranceRoom":
			e.entranceRoom()
		case "coreRoom":
			e.coreRoom()
		case "doubleXYRoom":
			e.doubleXYRoom()
		case "doubleYZRoom":
			e.doubleYZRoom()
		case "doubleZRoom":
			e.doubleZRoom()
		case "doubleXRoom":
			e.doubleXRoom()
		case "doubleYRoom":
			e.doubleYRoom()
		case "spongeRoom":
			e.spongeRoom()
		case "simpleRoom":
			e.simpleRoom()
		case "wingRoom":
			e.wingRoom()
		case "penthouse":
			e.penthouse()
		}
	}
}
