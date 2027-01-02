//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// WoodlandMansionPieces.MansionGrid uses an 11x11 plan. Values 1..4 are
// corridors/rooms/stairs; room metadata records shape, origin, entrance and stairs.
const (
	mansionRoom1x1      = 0x10000
	mansionRoom1x2      = 0x20000
	mansionRoom2x2      = 0x40000
	mansionRoomOrigin   = 0x100000
	mansionRoomEntrance = 0x200000
	mansionRoomStairs   = 0x400000
	mansionCorridor     = 0x800000
)

type mansionDirection int

const (
	mansionNorth mansionDirection = iota
	mansionEast
	mansionSouth
	mansionWest
	mansionUp
	mansionNoDirection mansionDirection = -1
)

var r1802MansionDirStep = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

func (d mansionDirection) step() (int, int) {
	if uint(d) < 4 {
		s := r1802MansionDirStep[d]
		return s[0], s[1]
	}
	return 0, 0
}

func (d mansionDirection) clockwise() mansionDirection        { return (d + 1) & 3 }
func (d mansionDirection) counterClockwise() mansionDirection { return (d + 3) & 3 }
func (d mansionDirection) opposite() mansionDirection         { return (d + 2) & 3 }

type mansionGrid [11][11]int

func (g *mansionGrid) get(x, z int) int {
	if x < 0 || x >= 11 || z < 0 || z >= 11 {
		return 5
	}
	return g[x][z]
}

func (g *mansionGrid) set(x, z, value int) {
	if x >= 0 && x < 11 && z >= 0 && z < 11 {
		g[x][z] = value
	}
}

func (g *mansionGrid) rectangle(x1, z1, x2, z2, value int) {
	for z := z1; z <= z2; z++ {
		for x := x1; x <= x2; x++ {
			g.set(x, z, value)
		}
	}
}

func (g *mansionGrid) setIf(x, z, old, value int) {
	if g.get(x, z) == old {
		g.set(x, z, value)
	}
}

func (g *mansionGrid) adjacent(x, z, value int) bool {
	return g.get(x-1, z) == value || g.get(x+1, z) == value ||
		g.get(x, z+1) == value || g.get(x, z-1) == value
}

func r1802MansionIsHouse(value int) bool {
	return uint(value-1) < 4
}

func (g *mansionGrid) house(x, z int) bool {
	if x < 0 || x >= 11 || z < 0 || z >= 11 {
		return false
	}
	return r1802MansionIsHouse(g[x][z])
}

type mansionLayout struct {
	base, third mansionGrid
	rooms       [3]mansionGrid
	random      *legacyRandom
}

func newMansionLayout(random *legacyRandom) *mansionLayout {
	m := &mansionLayout{random: random}
	m.base.rectangle(7, 4, 8, 5, 3)
	m.base.rectangle(6, 4, 6, 5, 2)
	m.base.rectangle(9, 2, 10, 7, 5)
	m.base.rectangle(8, 2, 8, 3, 1)
	m.base.rectangle(8, 6, 8, 7, 1)
	m.base.set(6, 3, 1)
	m.base.set(6, 6, 1)
	m.base.rectangle(0, 0, 11, 1, 5)
	m.base.rectangle(0, 9, 11, 11, 5)
	m.carve(&m.base, 7, 2, mansionWest, 6)
	m.carve(&m.base, 7, 7, mansionWest, 6)
	m.carve(&m.base, 5, 3, mansionWest, 3)
	m.carve(&m.base, 5, 6, mansionWest, 3)
	for m.cleanEdges(&m.base) {
	}
	m.identifyRooms(&m.base, &m.rooms[0])
	m.identifyRooms(&m.base, &m.rooms[1])
	m.rooms[0].rectangle(8, 4, 8, 5, mansionCorridor)
	m.rooms[1].rectangle(8, 4, 8, 5, mansionCorridor)
	m.setupThirdFloor()
	m.identifyRooms(&m.third, &m.rooms[2])
	return m
}

func (m *mansionLayout) carve(grid *mansionGrid, x, z int, direction mansionDirection, depth int) {
	if depth <= 0 {
		return
	}
	dx, dz := direction.step()
	grid.set(x, z, 1)
	grid.setIf(x+dx, z+dz, 0, 1)
	for attempt := 0; attempt < 8; attempt++ {
		next := mansionDirection((m.random.nextIntBounded(4) + 2) & 3)
		if next == direction.opposite() || next == mansionEast && m.random.nextBoolean() {
			continue
		}
		nx, nz := next.step()
		if grid.get(x+dx+nx, z+dz+nz) != 0 || grid.get(x+dx+2*nx, z+dz+2*nz) != 0 {
			continue
		}
		m.carve(grid, x+dx+nx, z+dz+nz, next, depth-1)
		break
	}
	rightX, rightZ := direction.clockwise().step()
	leftX, leftZ := direction.counterClockwise().step()
	for _, p := range [7][2]int{
		{x + rightX, z + rightZ}, {x + leftX, z + leftZ},
		{x + dx + rightX, z + dz + rightZ}, {x + dx + leftX, z + dz + leftZ},
		{x + 2*dx, z + 2*dz}, {x + 2*rightX, z + 2*rightZ}, {x + 2*leftX, z + 2*leftZ},
	} {
		grid.setIf(p[0], p[1], 0, 2)
	}
}

func (m *mansionLayout) cleanEdges(grid *mansionGrid) bool {
	changed := false
	for z := 0; z < 11; z++ {
		for x := 0; x < 11; x++ {
			if grid[x][z] != 0 {
				continue
			}
			var neighbors, diagonals int
			if x > 0 && x < 10 && z > 0 && z < 10 {
				if r1802MansionIsHouse(grid[x][z-1]) {
					neighbors++
				}
				if r1802MansionIsHouse(grid[x+1][z]) {
					neighbors++
				}
				if r1802MansionIsHouse(grid[x][z+1]) {
					neighbors++
				}
				if r1802MansionIsHouse(grid[x-1][z]) {
					neighbors++
				}
				if neighbors >= 3 {
					grid[x][z] = 2
					changed = true
				} else if neighbors == 2 {
					if r1802MansionIsHouse(grid[x+1][z+1]) {
						diagonals++
					}
					if r1802MansionIsHouse(grid[x-1][z+1]) {
						diagonals++
					}
					if r1802MansionIsHouse(grid[x+1][z-1]) {
						diagonals++
					}
					if r1802MansionIsHouse(grid[x-1][z-1]) {
						diagonals++
					}
					if diagonals <= 1 {
						grid[x][z] = 2
						changed = true
					}
				}
				continue
			}
			if grid.house(x, z-1) {
				neighbors++
			}
			if grid.house(x+1, z) {
				neighbors++
			}
			if grid.house(x, z+1) {
				neighbors++
			}
			if grid.house(x-1, z) {
				neighbors++
			}
			if neighbors >= 3 {
				grid[x][z] = 2
				changed = true
			} else if neighbors == 2 {
				if grid.house(x+1, z+1) {
					diagonals++
				}
				if grid.house(x-1, z+1) {
					diagonals++
				}
				if grid.house(x+1, z-1) {
					diagonals++
				}
				if grid.house(x-1, z-1) {
					diagonals++
				}
				if diagonals <= 1 {
					grid[x][z] = 2
					changed = true
				}
			}
		}
	}
	return changed
}

func (m *mansionLayout) sameRoom(x, z, floor, id int) bool {
	return m.rooms[floor].get(x, z)&0xffff == id
}

func (m *mansionLayout) roomDirection(x, z, floor, id int) mansionDirection {
	for d := mansionNorth; d <= mansionWest; d++ {
		s := r1802MansionDirStep[d]
		if m.sameRoom(x+s[0], z+s[1], floor, id) {
			return d
		}
	}
	return mansionNoDirection
}

func (m *mansionLayout) setupThirdFloor() {
	var candidatesBuf [121][2]int
	candidates := candidatesBuf[:0]
	second := &m.rooms[1]
	for z := 0; z < 11; z++ {
		for x := 0; x < 11; x++ {
			value := second[x][z]
			if value&0xf0000 == mansionRoom1x2 && value&mansionRoomEntrance != 0 {
				candidates = append(candidates, [2]int{x, z})
			}
		}
	}
	if len(candidates) == 0 {
		m.third.rectangle(0, 0, 11, 11, 5)
		return
	}
	choice := candidates[m.random.nextIntBounded(len(candidates))]
	x, z := choice[0], choice[1]
	value := second.get(x, z)
	second.set(x, z, value|mansionRoomStairs)
	dx, dz := m.roomDirection(x, z, 1, value&0xffff).step()
	endX, endZ := x+dx, z+dz
	for pz := 0; pz < 11; pz++ {
		for px := 0; px < 11; px++ {
			if !m.base.house(px, pz) {
				m.third[px][pz] = 5
			} else if px == x && pz == z {
				m.third[px][pz] = 3
			} else if px == endX && pz == endZ {
				m.third[px][pz] = 3
				m.rooms[2][px][pz] = mansionCorridor
			}
		}
	}
	var dirBuf [4]mansionDirection
	directions := dirBuf[:0]
	for d := mansionNorth; d <= mansionWest; d++ {
		s := r1802MansionDirStep[d]
		if m.third.get(endX+s[0], endZ+s[1]) == 0 {
			directions = append(directions, d)
		}
	}
	if len(directions) == 0 {
		m.third.rectangle(0, 0, 11, 11, 5)
		second.set(x, z, value)
		return
	}
	direction := directions[m.random.nextIntBounded(len(directions))]
	dx, dz = direction.step()
	m.carve(&m.third, endX+dx, endZ+dz, direction, 4)
	for m.cleanEdges(&m.third) {
	}
}

func (m *mansionLayout) identifyRooms(grid, rooms *mansionGrid) {
	var cellsBuf [121][2]int
	cells := cellsBuf[:0]
	for z := 0; z < 11; z++ {
		for x := 0; x < 11; x++ {
			if grid[x][z] == 2 {
				cells = append(cells, [2]int{x, z})
			}
		}
	}
	for i := len(cells); i > 1; i-- {
		j := m.random.nextIntBounded(i)
		cells[i-1], cells[j] = cells[j], cells[i-1]
	}
	id := 10
	for _, cell := range cells {
		x, z := cell[0], cell[1]
		if rooms.get(x, z) != 0 {
			continue
		}
		minX, maxX, minZ, maxZ := x, x, z, z
		shape := mansionRoom1x1
		eFree := rooms.get(x+1, z) == 0 && grid.get(x+1, z) == 2
		sFree := rooms.get(x, z+1) == 0 && grid.get(x, z+1) == 2
		wFree := rooms.get(x-1, z) == 0 && grid.get(x-1, z) == 2
		nFree := rooms.get(x, z-1) == 0 && grid.get(x, z-1) == 2
		switch {
		case eFree && sFree && rooms.get(x+1, z+1) == 0 && grid.get(x+1, z+1) == 2:
			maxX++
			maxZ++
			shape = mansionRoom2x2
		case wFree && sFree && rooms.get(x-1, z+1) == 0 && grid.get(x-1, z+1) == 2:
			minX--
			maxZ++
			shape = mansionRoom2x2
		case wFree && nFree && rooms.get(x-1, z-1) == 0 && grid.get(x-1, z-1) == 2:
			minX--
			minZ--
			shape = mansionRoom2x2
		case eFree:
			maxX++
			shape = mansionRoom1x2
		case sFree:
			maxZ++
			shape = mansionRoom1x2
		case wFree:
			minX--
			shape = mansionRoom1x2
		case nFree:
			minZ--
			shape = mansionRoom1x2
		}
		originX, originZ := maxX, maxZ
		if m.random.nextBoolean() {
			originX = minX
		}
		if m.random.nextBoolean() {
			originZ = minZ
		}
		entrance := mansionRoomEntrance
		if !grid.adjacent(originX, originZ, 1) {
			if originX == minX {
				originX = maxX
			} else {
				originX = minX
			}
			if originZ == minZ {
				originZ = maxZ
			} else {
				originZ = minZ
			}
			if !grid.adjacent(originX, originZ, 1) {
				if originZ == minZ {
					originZ = maxZ
				} else {
					originZ = minZ
				}
				if !grid.adjacent(originX, originZ, 1) {
					if originX == minX {
						originX = maxX
					} else {
						originX = minX
					}
					if originZ == minZ {
						originZ = maxZ
					} else {
						originZ = minZ
					}
					if !grid.adjacent(originX, originZ, 1) {
						entrance = 0
						originX = minX
						originZ = minZ
					}
				}
			}
		}
		for pz := minZ; pz <= maxZ; pz++ {
			for px := minX; px <= maxX; px++ {
				flags := shape | id
				if px == originX && pz == originZ {
					flags |= mansionRoomOrigin | entrance
				}
				rooms.set(px, pz, flags)
			}
		}
		id++
	}
}
