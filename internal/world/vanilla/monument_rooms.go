//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// Geometry follows the 1.21.11 OceanMonumentPieces post-process order.

func (e *monumentEmitter) penthouse() {
	e.r1604FillFastID(2, -1, 2, 11, -1, 11, r1604MonumentBrickID)
	e.r1604FillFastID(0, -1, 0, 1, -1, 11, r1604MonumentRoughID)
	e.r1604FillFastID(12, -1, 0, 13, -1, 11, r1604MonumentRoughID)
	e.r1604FillFastID(2, -1, 0, 11, -1, 1, r1604MonumentRoughID)
	e.r1604FillFastID(2, -1, 12, 11, -1, 13, r1604MonumentRoughID)
	e.r1604FillFastID(0, 0, 0, 0, 0, 13, r1604MonumentBrickID)
	e.r1604FillFastID(13, 0, 0, 13, 0, 13, r1604MonumentBrickID)
	e.r1604FillFastID(1, 0, 0, 12, 0, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 0, 13, 12, 0, 13, r1604MonumentBrickID)
	for offset := 2; offset <= 11; offset += 3 {
		e.r1604SetID(0, 0, offset, r1604MonumentLanternID)
		e.r1604SetID(13, 0, offset, r1604MonumentLanternID)
		e.r1604SetID(offset, 0, 0, r1604MonumentLanternID)
	}
	e.r1604FillFastID(2, 0, 3, 4, 0, 9, r1604MonumentBrickID)
	e.r1604FillFastID(9, 0, 3, 11, 0, 9, r1604MonumentBrickID)
	e.r1604FillFastID(4, 0, 9, 9, 0, 11, r1604MonumentBrickID)
	e.r1604SetID(5, 0, 8, r1604MonumentBrickID)
	e.r1604SetID(8, 0, 8, r1604MonumentBrickID)
	e.r1604SetID(10, 0, 10, r1604MonumentBrickID)
	e.r1604SetID(3, 0, 10, r1604MonumentBrickID)
	e.r1604FillFastID(3, 0, 3, 3, 0, 7, r1604MonumentDarkID)
	e.r1604FillFastID(10, 0, 3, 10, 0, 7, r1604MonumentDarkID)
	e.r1604FillFastID(6, 0, 10, 7, 0, 10, r1604MonumentDarkID)
	x := 3
	for column := 0; column < 2; column++ {
		for z := 2; z <= 8; z += 3 {
			e.r1604FillFastID(x, 0, z, x, 2, z, r1604MonumentBrickID)
		}
		x = 10
	}
	e.r1604FillFastID(5, 0, 10, 5, 2, 10, r1604MonumentBrickID)
	e.r1604FillFastID(8, 0, 10, 8, 2, 10, r1604MonumentBrickID)
	e.r1604FillFastID(6, -1, 7, 7, -1, 8, r1604MonumentDarkID)
	e.r1604FloodFast(6, -1, 3, 7, -1, 4)
	e.elderGuardian(6, 1, 6)
}

func (e *monumentEmitter) wingRoom() {
	if e.variant == 0 {
		for offset := 0; offset < 4; offset++ {
			e.r1604FillFastID(10-offset, 3-offset, 20-offset, 12+offset, 3-offset, 20, r1604MonumentBrickID)
		}
		e.r1604FillFastID(7, 0, 6, 15, 0, 16, r1604MonumentBrickID)
		e.r1604FillFastID(6, 0, 6, 6, 3, 20, r1604MonumentBrickID)
		e.r1604FillFastID(16, 0, 6, 16, 3, 20, r1604MonumentBrickID)
		e.r1604FillFastID(7, 1, 7, 7, 1, 20, r1604MonumentBrickID)
		e.r1604FillFastID(15, 1, 7, 15, 1, 20, r1604MonumentBrickID)
		e.r1604FillFastID(7, 1, 6, 9, 3, 6, r1604MonumentBrickID)
		e.r1604FillFastID(13, 1, 6, 15, 3, 6, r1604MonumentBrickID)
		e.r1604FillFastID(8, 1, 7, 9, 1, 7, r1604MonumentBrickID)
		e.r1604FillFastID(13, 1, 7, 14, 1, 7, r1604MonumentBrickID)
		e.r1604FillFastID(9, 0, 5, 13, 0, 5, r1604MonumentBrickID)
		e.r1604FillFastID(10, 0, 7, 12, 0, 7, r1604MonumentDarkID)
		e.r1604FillFastID(8, 0, 10, 8, 0, 12, r1604MonumentDarkID)
		e.r1604FillFastID(14, 0, 10, 14, 0, 12, r1604MonumentDarkID)
		for z := 18; z >= 7; z -= 3 {
			e.r1604SetID(6, 3, z, r1604MonumentLanternID)
			e.r1604SetID(16, 3, z, r1604MonumentLanternID)
		}
		e.r1604SetID(10, 0, 10, r1604MonumentLanternID)
		e.r1604SetID(12, 0, 10, r1604MonumentLanternID)
		e.r1604SetID(10, 0, 12, r1604MonumentLanternID)
		e.r1604SetID(12, 0, 12, r1604MonumentLanternID)
		e.r1604SetID(8, 3, 6, r1604MonumentLanternID)
		e.r1604SetID(14, 3, 6, r1604MonumentLanternID)
		e.r1604SetID(4, 2, 4, r1604MonumentBrickID)
		e.r1604SetID(4, 1, 4, r1604MonumentLanternID)
		e.r1604SetID(4, 0, 4, r1604MonumentBrickID)
		e.r1604SetID(18, 2, 4, r1604MonumentBrickID)
		e.r1604SetID(18, 1, 4, r1604MonumentLanternID)
		e.r1604SetID(18, 0, 4, r1604MonumentBrickID)
		e.r1604SetID(4, 2, 18, r1604MonumentBrickID)
		e.r1604SetID(4, 1, 18, r1604MonumentLanternID)
		e.r1604SetID(4, 0, 18, r1604MonumentBrickID)
		e.r1604SetID(18, 2, 18, r1604MonumentBrickID)
		e.r1604SetID(18, 1, 18, r1604MonumentLanternID)
		e.r1604SetID(18, 0, 18, r1604MonumentBrickID)
		e.r1604SetID(9, 7, 20, r1604MonumentBrickID)
		e.r1604SetID(13, 7, 20, r1604MonumentBrickID)
		e.r1604FillFastID(6, 0, 21, 7, 4, 21, r1604MonumentBrickID)
		e.r1604FillFastID(15, 0, 21, 16, 4, 21, r1604MonumentBrickID)
		e.elderGuardian(11, 2, 16)
	} else if e.variant == 1 {
		e.r1604FillFastID(9, 3, 18, 13, 3, 20, r1604MonumentBrickID)
		e.r1604FillFastID(9, 0, 18, 9, 2, 18, r1604MonumentBrickID)
		e.r1604FillFastID(13, 0, 18, 13, 2, 18, r1604MonumentBrickID)
		x := 9
		for column := 0; column < 2; column++ {
			e.r1604SetID(x, 6, 20, r1604MonumentBrickID)
			e.r1604SetID(x, 5, 20, r1604MonumentLanternID)
			e.r1604SetID(x, 4, 20, r1604MonumentBrickID)
			x = 13
		}
		e.r1604FillFastID(7, 3, 7, 15, 3, 14, r1604MonumentBrickID)
		x = 10
		for row := 0; row < 2; row++ {
			e.r1604FillFastID(x, 0, 10, x, 6, 10, r1604MonumentBrickID)
			e.r1604FillFastID(x, 0, 12, x, 6, 12, r1604MonumentBrickID)
			e.r1604SetID(x, 0, 10, r1604MonumentLanternID)
			e.r1604SetID(x, 0, 12, r1604MonumentLanternID)
			e.r1604SetID(x, 4, 10, r1604MonumentLanternID)
			e.r1604SetID(x, 4, 12, r1604MonumentLanternID)
			x = 12
		}
		x = 8
		for column := 0; column < 2; column++ {
			e.r1604FillFastID(x, 0, 7, x, 2, 7, r1604MonumentBrickID)
			e.r1604FillFastID(x, 0, 14, x, 2, 14, r1604MonumentBrickID)
			x = 14
		}
		e.r1604FillFastID(8, 3, 8, 8, 3, 13, r1604MonumentDarkID)
		e.r1604FillFastID(14, 3, 8, 14, 3, 13, r1604MonumentDarkID)
		e.elderGuardian(11, 5, 13)
	}
}

func (e *monumentEmitter) coreRoom() {
	e.r1604FillWaterOnlyFastID(1, 8, 0, 14, 8, 14, r1604MonumentRoughID)
	i8 := r1604MonumentBrickID
	e.r1604FillFastID(0, 7, 0, 0, 7, 15, i8)
	e.r1604FillFastID(15, 7, 0, 15, 7, 15, i8)
	e.r1604FillFastID(1, 7, 0, 15, 7, 0, i8)
	e.r1604FillFastID(1, 7, 15, 14, 7, 15, i8)
	for y := 1; y <= 6; y++ {
		material := r1604MonumentBrickID
		if y == 2 || y == 6 {
			material = r1604MonumentRoughID
		}
		for x := 0; x <= 15; x += 15 {
			e.r1604FillFastID(x, y, 0, x, y, 1, material)
			e.r1604FillFastID(x, y, 6, x, y, 9, material)
			e.r1604FillFastID(x, y, 14, x, y, 15, material)
		}
		e.r1604FillFastID(1, y, 0, 1, y, 0, material)
		e.r1604FillFastID(6, y, 0, 9, y, 0, material)
		e.r1604FillFastID(14, y, 0, 14, y, 0, material)
		e.r1604FillFastID(1, y, 15, 14, y, 15, material)
	}
	e.r1604FillFastID(6, 3, 6, 9, 6, 9, r1604MonumentDarkID)
	e.r1604FillFastID(7, 4, 7, 8, 5, 8, r1604MonumentGoldID)
	for y := 3; y <= 6; y += 3 {
		for x := 6; x <= 9; x += 3 {
			e.r1604SetID(x, y, 6, r1604MonumentLanternID)
			e.r1604SetID(x, y, 9, r1604MonumentLanternID)
		}
	}
	e.r1604FillFastID(5, 1, 6, 5, 2, 6, r1604MonumentBrickID)
	e.r1604FillFastID(5, 1, 9, 5, 2, 9, r1604MonumentBrickID)
	e.r1604FillFastID(10, 1, 6, 10, 2, 6, r1604MonumentBrickID)
	e.r1604FillFastID(10, 1, 9, 10, 2, 9, r1604MonumentBrickID)
	e.r1604FillFastID(6, 1, 5, 6, 2, 5, r1604MonumentBrickID)
	e.r1604FillFastID(9, 1, 5, 9, 2, 5, r1604MonumentBrickID)
	e.r1604FillFastID(6, 1, 10, 6, 2, 10, r1604MonumentBrickID)
	e.r1604FillFastID(9, 1, 10, 9, 2, 10, r1604MonumentBrickID)
	e.r1604FillFastID(5, 2, 5, 5, 6, 5, r1604MonumentBrickID)
	e.r1604FillFastID(5, 2, 10, 5, 6, 10, r1604MonumentBrickID)
	e.r1604FillFastID(10, 2, 5, 10, 6, 5, r1604MonumentBrickID)
	e.r1604FillFastID(10, 2, 10, 10, 6, 10, r1604MonumentBrickID)
	e.r1604FillFastID(5, 7, 1, 5, 7, 6, r1604MonumentBrickID)
	e.r1604FillFastID(10, 7, 1, 10, 7, 6, r1604MonumentBrickID)
	e.r1604FillFastID(5, 7, 9, 5, 7, 14, r1604MonumentBrickID)
	e.r1604FillFastID(10, 7, 9, 10, 7, 14, r1604MonumentBrickID)
	e.r1604FillFastID(1, 7, 5, 6, 7, 5, r1604MonumentBrickID)
	e.r1604FillFastID(1, 7, 10, 6, 7, 10, r1604MonumentBrickID)
	e.r1604FillFastID(9, 7, 5, 14, 7, 5, r1604MonumentBrickID)
	e.r1604FillFastID(9, 7, 10, 14, 7, 10, r1604MonumentBrickID)
	e.r1604FillFastID(2, 1, 2, 2, 1, 3, r1604MonumentBrickID)
	e.r1604FillFastID(3, 1, 2, 3, 1, 2, r1604MonumentBrickID)
	e.r1604FillFastID(13, 1, 2, 13, 1, 3, r1604MonumentBrickID)
	e.r1604FillFastID(12, 1, 2, 12, 1, 2, r1604MonumentBrickID)
	e.r1604FillFastID(2, 1, 12, 2, 1, 13, r1604MonumentBrickID)
	e.r1604FillFastID(3, 1, 13, 3, 1, 13, r1604MonumentBrickID)
	e.r1604FillFastID(13, 1, 12, 13, 1, 13, r1604MonumentBrickID)
	e.r1604FillFastID(12, 1, 13, 12, 1, 13, r1604MonumentBrickID)
}

func (e *monumentEmitter) doubleYZRoom() {
	if e.room == nil {
		return
	}
	north := e.room.neighbors[monumentNorth]
	south := e.room
	if north == nil {
		return
	}
	upperNorth := north.neighbors[monumentUp]
	upperSouth := south.neighbors[monumentUp]
	if upperNorth == nil || upperSouth == nil {
		return
	}
	if e.room.id/25 > 0 {
		e.floor(0, 8, north.open[monumentDown])
		e.floor(0, 0, south.open[monumentDown])
	}
	if upperSouth.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 8, 1, 6, 8, 7, r1604MonumentRoughID)
	}
	if upperNorth.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 8, 8, 6, 8, 14, r1604MonumentRoughID)
	}
	for y := 1; y <= 7; y++ {
		material := r1604MonumentBrickID
		if y == 2 || y == 6 {
			material = r1604MonumentRoughID
		}
		e.r1604FillFastID(0, y, 0, 0, y, 15, material)
		e.r1604FillFastID(7, y, 0, 7, y, 15, material)
		e.r1604FillFastID(1, y, 0, 6, y, 0, material)
		e.r1604FillFastID(1, y, 15, 6, y, 15, material)
	}
	for y := 1; y <= 7; y++ {
		material := r1604MonumentDarkID
		if y == 2 || y == 6 {
			material = r1604MonumentLanternID
		}
		e.r1604FillFastID(3, y, 7, 4, y, 8, material)
	}
	if south.open[monumentSouth] {
		e.r1604FloodFast(3, 1, 0, 4, 2, 0)
	}
	if south.open[monumentEast] {
		e.r1604FloodFast(7, 1, 3, 7, 2, 4)
	}
	if south.open[monumentWest] {
		e.r1604FloodFast(0, 1, 3, 0, 2, 4)
	}
	if north.open[monumentNorth] {
		e.r1604FloodFast(3, 1, 15, 4, 2, 15)
	}
	if north.open[monumentWest] {
		e.r1604FloodFast(0, 1, 11, 0, 2, 12)
	}
	if north.open[monumentEast] {
		e.r1604FloodFast(7, 1, 11, 7, 2, 12)
	}
	if upperSouth.open[monumentSouth] {
		e.r1604FloodFast(3, 5, 0, 4, 6, 0)
	}
	if upperSouth.open[monumentEast] {
		e.r1604FloodFast(7, 5, 3, 7, 6, 4)
		e.r1604FillFastID(5, 4, 2, 6, 4, 5, r1604MonumentBrickID)
		e.r1604FillFastID(6, 1, 2, 6, 3, 2, r1604MonumentBrickID)
		e.r1604FillFastID(6, 1, 5, 6, 3, 5, r1604MonumentBrickID)
	}
	if upperSouth.open[monumentWest] {
		e.r1604FloodFast(0, 5, 3, 0, 6, 4)
		e.r1604FillFastID(1, 4, 2, 2, 4, 5, r1604MonumentBrickID)
		e.r1604FillFastID(1, 1, 2, 1, 3, 2, r1604MonumentBrickID)
		e.r1604FillFastID(1, 1, 5, 1, 3, 5, r1604MonumentBrickID)
	}
	if upperNorth.open[monumentNorth] {
		e.r1604FloodFast(3, 5, 15, 4, 6, 15)
	}
	if upperNorth.open[monumentWest] {
		e.r1604FloodFast(0, 5, 11, 0, 6, 12)
		e.r1604FillFastID(1, 4, 10, 2, 4, 13, r1604MonumentBrickID)
		e.r1604FillFastID(1, 1, 10, 1, 3, 10, r1604MonumentBrickID)
		e.r1604FillFastID(1, 1, 13, 1, 3, 13, r1604MonumentBrickID)
	}
	if upperNorth.open[monumentEast] {
		e.r1604FloodFast(7, 5, 11, 7, 6, 12)
		e.r1604FillFastID(5, 4, 10, 6, 4, 13, r1604MonumentBrickID)
		e.r1604FillFastID(6, 1, 10, 6, 3, 10, r1604MonumentBrickID)
		e.r1604FillFastID(6, 1, 13, 6, 3, 13, r1604MonumentBrickID)
	}
}

func (e *monumentEmitter) doubleXYRoom() {
	if e.room == nil {
		return
	}
	east := e.room.neighbors[monumentEast]
	west := e.room
	if east == nil {
		return
	}
	upperWest := west.neighbors[monumentUp]
	upperEast := east.neighbors[monumentUp]
	if upperWest == nil || upperEast == nil {
		return
	}
	if e.room.id/25 > 0 {
		e.floor(8, 0, east.open[monumentDown])
		e.floor(0, 0, west.open[monumentDown])
	}
	if upperWest.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 8, 1, 7, 8, 6, r1604MonumentRoughID)
	}
	if upperEast.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(8, 8, 1, 14, 8, 6, r1604MonumentRoughID)
	}
	for y := 1; y <= 7; y++ {
		material := r1604MonumentBrickID
		if y == 2 || y == 6 {
			material = r1604MonumentRoughID
		}
		e.r1604FillFastID(0, y, 0, 0, y, 7, material)
		e.r1604FillFastID(15, y, 0, 15, y, 7, material)
		e.r1604FillFastID(1, y, 0, 15, y, 0, material)
		e.r1604FillFastID(1, y, 7, 14, y, 7, material)
	}
	e.r1604FillFastID(2, 1, 3, 2, 7, 4, r1604MonumentBrickID)
	e.r1604FillFastID(3, 1, 2, 4, 7, 2, r1604MonumentBrickID)
	e.r1604FillFastID(3, 1, 5, 4, 7, 5, r1604MonumentBrickID)
	e.r1604FillFastID(13, 1, 3, 13, 7, 4, r1604MonumentBrickID)
	e.r1604FillFastID(11, 1, 2, 12, 7, 2, r1604MonumentBrickID)
	e.r1604FillFastID(11, 1, 5, 12, 7, 5, r1604MonumentBrickID)
	e.r1604FillFastID(5, 1, 3, 5, 3, 4, r1604MonumentBrickID)
	e.r1604FillFastID(10, 1, 3, 10, 3, 4, r1604MonumentBrickID)
	e.r1604FillFastID(5, 7, 2, 10, 7, 5, r1604MonumentBrickID)
	e.r1604FillFastID(5, 5, 2, 5, 7, 2, r1604MonumentBrickID)
	e.r1604FillFastID(10, 5, 2, 10, 7, 2, r1604MonumentBrickID)
	e.r1604FillFastID(5, 5, 5, 5, 7, 5, r1604MonumentBrickID)
	e.r1604FillFastID(10, 5, 5, 10, 7, 5, r1604MonumentBrickID)
	e.r1604SetID(6, 6, 2, r1604MonumentBrickID)
	e.r1604SetID(9, 6, 2, r1604MonumentBrickID)
	e.r1604SetID(6, 6, 5, r1604MonumentBrickID)
	e.r1604SetID(9, 6, 5, r1604MonumentBrickID)
	e.r1604FillFastID(5, 4, 3, 6, 4, 4, r1604MonumentBrickID)
	e.r1604FillFastID(9, 4, 3, 10, 4, 4, r1604MonumentBrickID)
	e.r1604SetID(5, 4, 2, r1604MonumentLanternID)
	e.r1604SetID(5, 4, 5, r1604MonumentLanternID)
	e.r1604SetID(10, 4, 2, r1604MonumentLanternID)
	e.r1604SetID(10, 4, 5, r1604MonumentLanternID)
	if west.open[monumentSouth] {
		e.r1604FloodFast(3, 1, 0, 4, 2, 0)
	}
	if west.open[monumentNorth] {
		e.r1604FloodFast(3, 1, 7, 4, 2, 7)
	}
	if west.open[monumentWest] {
		e.r1604FloodFast(0, 1, 3, 0, 2, 4)
	}
	if east.open[monumentSouth] {
		e.r1604FloodFast(11, 1, 0, 12, 2, 0)
	}
	if east.open[monumentNorth] {
		e.r1604FloodFast(11, 1, 7, 12, 2, 7)
	}
	if east.open[monumentEast] {
		e.r1604FloodFast(15, 1, 3, 15, 2, 4)
	}
	if upperWest.open[monumentSouth] {
		e.r1604FloodFast(3, 5, 0, 4, 6, 0)
	}
	if upperWest.open[monumentNorth] {
		e.r1604FloodFast(3, 5, 7, 4, 6, 7)
	}
	if upperWest.open[monumentWest] {
		e.r1604FloodFast(0, 5, 3, 0, 6, 4)
	}
	if upperEast.open[monumentSouth] {
		e.r1604FloodFast(11, 5, 0, 12, 6, 0)
	}
	if upperEast.open[monumentNorth] {
		e.r1604FloodFast(11, 5, 7, 12, 6, 7)
	}
	if upperEast.open[monumentEast] {
		e.r1604FloodFast(15, 5, 3, 15, 6, 4)
	}
}

func (e *monumentEmitter) doubleZRoom() {
	if e.room == nil {
		return
	}
	north := e.room.neighbors[monumentNorth]
	south := e.room
	if north == nil {
		return
	}
	if e.room.id/25 > 0 {
		e.floor(0, 8, north.open[monumentDown])
		e.floor(0, 0, south.open[monumentDown])
	}
	if south.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 4, 1, 6, 4, 7, r1604MonumentRoughID)
	}
	if north.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 4, 8, 6, 4, 14, r1604MonumentRoughID)
	}
	e.r1604FillFastID(0, 3, 0, 0, 3, 15, r1604MonumentBrickID)
	e.r1604FillFastID(7, 3, 0, 7, 3, 15, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 0, 7, 3, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 15, 6, 3, 15, r1604MonumentBrickID)
	e.r1604FillFastID(0, 2, 0, 0, 2, 15, r1604MonumentRoughID)
	e.r1604FillFastID(7, 2, 0, 7, 2, 15, r1604MonumentRoughID)
	e.r1604FillFastID(1, 2, 0, 7, 2, 0, r1604MonumentRoughID)
	e.r1604FillFastID(1, 2, 15, 6, 2, 15, r1604MonumentRoughID)
	e.r1604FillFastID(0, 1, 0, 0, 1, 15, r1604MonumentBrickID)
	e.r1604FillFastID(7, 1, 0, 7, 1, 15, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 0, 7, 1, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 15, 6, 1, 15, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 1, 1, 1, 2, r1604MonumentBrickID)
	e.r1604FillFastID(6, 1, 1, 6, 1, 2, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 1, 1, 3, 2, r1604MonumentBrickID)
	e.r1604FillFastID(6, 3, 1, 6, 3, 2, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 13, 1, 1, 14, r1604MonumentBrickID)
	e.r1604FillFastID(6, 1, 13, 6, 1, 14, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 13, 1, 3, 14, r1604MonumentBrickID)
	e.r1604FillFastID(6, 3, 13, 6, 3, 14, r1604MonumentBrickID)
	e.r1604FillFastID(2, 1, 6, 2, 3, 6, r1604MonumentBrickID)
	e.r1604FillFastID(5, 1, 6, 5, 3, 6, r1604MonumentBrickID)
	e.r1604FillFastID(2, 1, 9, 2, 3, 9, r1604MonumentBrickID)
	e.r1604FillFastID(5, 1, 9, 5, 3, 9, r1604MonumentBrickID)
	e.r1604FillFastID(3, 2, 6, 4, 2, 6, r1604MonumentBrickID)
	e.r1604FillFastID(3, 2, 9, 4, 2, 9, r1604MonumentBrickID)
	e.r1604FillFastID(2, 2, 7, 2, 2, 8, r1604MonumentBrickID)
	e.r1604FillFastID(5, 2, 7, 5, 2, 8, r1604MonumentBrickID)
	e.r1604SetID(2, 2, 5, r1604MonumentLanternID)
	e.r1604SetID(5, 2, 5, r1604MonumentLanternID)
	e.r1604SetID(2, 2, 10, r1604MonumentLanternID)
	e.r1604SetID(5, 2, 10, r1604MonumentLanternID)
	e.r1604SetID(2, 3, 5, r1604MonumentBrickID)
	e.r1604SetID(5, 3, 5, r1604MonumentBrickID)
	e.r1604SetID(2, 3, 10, r1604MonumentBrickID)
	e.r1604SetID(5, 3, 10, r1604MonumentBrickID)
	if south.open[monumentSouth] {
		e.r1604FloodFast(3, 1, 0, 4, 2, 0)
	}
	if south.open[monumentEast] {
		e.r1604FloodFast(7, 1, 3, 7, 2, 4)
	}
	if south.open[monumentWest] {
		e.r1604FloodFast(0, 1, 3, 0, 2, 4)
	}
	if north.open[monumentNorth] {
		e.r1604FloodFast(3, 1, 15, 4, 2, 15)
	}
	if north.open[monumentWest] {
		e.r1604FloodFast(0, 1, 11, 0, 2, 12)
	}
	if north.open[monumentEast] {
		e.r1604FloodFast(7, 1, 11, 7, 2, 12)
	}
}

func (e *monumentEmitter) doubleXRoom() {
	if e.room == nil {
		return
	}
	east := e.room.neighbors[monumentEast]
	west := e.room
	if east == nil {
		return
	}
	if e.room.id/25 > 0 {
		e.floor(8, 0, east.open[monumentDown])
		e.floor(0, 0, west.open[monumentDown])
	}
	if west.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 4, 1, 7, 4, 6, r1604MonumentRoughID)
	}
	if east.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(8, 4, 1, 14, 4, 6, r1604MonumentRoughID)
	}
	e.r1604FillFastID(0, 3, 0, 0, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(15, 3, 0, 15, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 0, 15, 3, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 7, 14, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(0, 2, 0, 0, 2, 7, r1604MonumentRoughID)
	e.r1604FillFastID(15, 2, 0, 15, 2, 7, r1604MonumentRoughID)
	e.r1604FillFastID(1, 2, 0, 15, 2, 0, r1604MonumentRoughID)
	e.r1604FillFastID(1, 2, 7, 14, 2, 7, r1604MonumentRoughID)
	e.r1604FillFastID(0, 1, 0, 0, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(15, 1, 0, 15, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 0, 15, 1, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 7, 14, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(5, 1, 0, 10, 1, 4, r1604MonumentBrickID)
	e.r1604FillFastID(6, 2, 0, 9, 2, 3, r1604MonumentRoughID)
	e.r1604FillFastID(5, 3, 0, 10, 3, 4, r1604MonumentBrickID)
	e.r1604SetID(6, 2, 3, r1604MonumentLanternID)
	e.r1604SetID(9, 2, 3, r1604MonumentLanternID)
	if west.open[monumentSouth] {
		e.r1604FloodFast(3, 1, 0, 4, 2, 0)
	}
	if west.open[monumentNorth] {
		e.r1604FloodFast(3, 1, 7, 4, 2, 7)
	}
	if west.open[monumentWest] {
		e.r1604FloodFast(0, 1, 3, 0, 2, 4)
	}
	if east.open[monumentSouth] {
		e.r1604FloodFast(11, 1, 0, 12, 2, 0)
	}
	if east.open[monumentNorth] {
		e.r1604FloodFast(11, 1, 7, 12, 2, 7)
	}
	if east.open[monumentEast] {
		e.r1604FloodFast(15, 1, 3, 15, 2, 4)
	}
}

func (e *monumentEmitter) doubleYRoom() {
	if e.room == nil {
		return
	}
	upper := e.room.neighbors[monumentUp]
	if upper == nil {
		return
	}
	if e.room.id/25 > 0 {
		e.floor(0, 0, e.room.open[monumentDown])
	}
	if upper.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 8, 1, 6, 8, 6, r1604MonumentRoughID)
	}
	e.r1604FillFastID(0, 4, 0, 0, 4, 7, r1604MonumentBrickID)
	e.r1604FillFastID(7, 4, 0, 7, 4, 7, r1604MonumentBrickID)
	e.r1604FillFastID(1, 4, 0, 6, 4, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 4, 7, 6, 4, 7, r1604MonumentBrickID)
	e.r1604FillFastID(2, 4, 1, 2, 4, 2, r1604MonumentBrickID)
	e.r1604FillFastID(1, 4, 2, 1, 4, 2, r1604MonumentBrickID)
	e.r1604FillFastID(5, 4, 1, 5, 4, 2, r1604MonumentBrickID)
	e.r1604FillFastID(6, 4, 2, 6, 4, 2, r1604MonumentBrickID)
	e.r1604FillFastID(2, 4, 5, 2, 4, 6, r1604MonumentBrickID)
	e.r1604FillFastID(1, 4, 5, 1, 4, 5, r1604MonumentBrickID)
	e.r1604FillFastID(5, 4, 5, 5, 4, 6, r1604MonumentBrickID)
	e.r1604FillFastID(6, 4, 5, 6, 4, 5, r1604MonumentBrickID)
	room := e.room
	for y := 1; y <= 5; y += 4 {
		z := 0
		if room.open[monumentSouth] {
			e.r1604FillFastID(2, y, z, 2, y+2, z, r1604MonumentBrickID)
			e.r1604FillFastID(5, y, z, 5, y+2, z, r1604MonumentBrickID)
			e.r1604FillFastID(3, y+2, z, 4, y+2, z, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(0, y, z, 7, y+2, z, r1604MonumentBrickID)
			e.r1604FillFastID(0, y+1, z, 7, y+1, z, r1604MonumentRoughID)
		}
		z = 7
		if room.open[monumentNorth] {
			e.r1604FillFastID(2, y, z, 2, y+2, z, r1604MonumentBrickID)
			e.r1604FillFastID(5, y, z, 5, y+2, z, r1604MonumentBrickID)
			e.r1604FillFastID(3, y+2, z, 4, y+2, z, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(0, y, z, 7, y+2, z, r1604MonumentBrickID)
			e.r1604FillFastID(0, y+1, z, 7, y+1, z, r1604MonumentRoughID)
		}
		x := 0
		if room.open[monumentWest] {
			e.r1604FillFastID(x, y, 2, x, y+2, 2, r1604MonumentBrickID)
			e.r1604FillFastID(x, y, 5, x, y+2, 5, r1604MonumentBrickID)
			e.r1604FillFastID(x, y+2, 3, x, y+2, 4, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(x, y, 0, x, y+2, 7, r1604MonumentBrickID)
			e.r1604FillFastID(x, y+1, 0, x, y+1, 7, r1604MonumentRoughID)
		}
		x = 7
		if room.open[monumentEast] {
			e.r1604FillFastID(x, y, 2, x, y+2, 2, r1604MonumentBrickID)
			e.r1604FillFastID(x, y, 5, x, y+2, 5, r1604MonumentBrickID)
			e.r1604FillFastID(x, y+2, 3, x, y+2, 4, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(x, y, 0, x, y+2, 7, r1604MonumentBrickID)
			e.r1604FillFastID(x, y+1, 0, x, y+1, 7, r1604MonumentRoughID)
		}
		room = upper
	}
}

func (e *monumentEmitter) spongeRoom() {
	if e.room == nil {
		return
	}
	if e.room.id/25 > 0 {
		e.floor(0, 0, e.room.open[monumentDown])
	}
	if e.room.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 4, 1, 6, 4, 6, r1604MonumentRoughID)
	}
	for x := 1; x <= 6; x++ {
		for z := 1; z <= 6; z++ {
			if e.random.nextIntBounded(3) == 0 {
				continue
			}
			bottom := 3
			if e.random.nextIntBounded(4) == 0 {
				bottom = 2
			}
			material := r1604MonumentSpongeID
			e.r1604FillFastID(x, bottom, z, x, 3, z, material)
		}
	}
	e.r1604FillFastID(0, 1, 0, 0, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(7, 1, 0, 7, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 0, 6, 1, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 7, 6, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(0, 2, 0, 0, 2, 7, r1604MonumentDarkID)
	e.r1604FillFastID(7, 2, 0, 7, 2, 7, r1604MonumentDarkID)
	e.r1604FillFastID(1, 2, 0, 6, 2, 0, r1604MonumentDarkID)
	e.r1604FillFastID(1, 2, 7, 6, 2, 7, r1604MonumentDarkID)
	e.r1604FillFastID(0, 3, 0, 0, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(7, 3, 0, 7, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 0, 6, 3, 0, r1604MonumentBrickID)
	e.r1604FillFastID(1, 3, 7, 6, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(0, 1, 3, 0, 2, 4, r1604MonumentDarkID)
	e.r1604FillFastID(7, 1, 3, 7, 2, 4, r1604MonumentDarkID)
	e.r1604FillFastID(3, 1, 0, 4, 2, 0, r1604MonumentDarkID)
	e.r1604FillFastID(3, 1, 7, 4, 2, 7, r1604MonumentDarkID)
	if e.room.open[monumentSouth] {
		e.r1604FloodFast(3, 1, 0, 4, 2, 0)
	}
}

func (e *monumentEmitter) simpleRoom() {
	if e.room == nil {
		return
	}
	if e.room.id/25 > 0 {
		e.floor(0, 0, e.room.open[monumentDown])
	}
	if e.room.neighbors[monumentUp] == nil {
		e.r1604FillWaterOnlyFastID(1, 4, 1, 6, 4, 6, r1604MonumentRoughID)
	}
	pillar := e.variant != 0 && e.random.nextBoolean() && !e.room.open[monumentDown] && !e.room.open[monumentUp] && e.room.openCount() > 1
	if e.variant == 0 {
		e.r1604FillFastID(0, 1, 0, 2, 1, 2, r1604MonumentBrickID)
		e.r1604FillFastID(0, 3, 0, 2, 3, 2, r1604MonumentBrickID)
		e.r1604FillFastID(0, 2, 0, 0, 2, 2, r1604MonumentRoughID)
		e.r1604FillFastID(1, 2, 0, 2, 2, 0, r1604MonumentRoughID)
		e.r1604SetID(1, 2, 1, r1604MonumentLanternID)
		e.r1604FillFastID(5, 1, 0, 7, 1, 2, r1604MonumentBrickID)
		e.r1604FillFastID(5, 3, 0, 7, 3, 2, r1604MonumentBrickID)
		e.r1604FillFastID(7, 2, 0, 7, 2, 2, r1604MonumentRoughID)
		e.r1604FillFastID(5, 2, 0, 6, 2, 0, r1604MonumentRoughID)
		e.r1604SetID(6, 2, 1, r1604MonumentLanternID)
		e.r1604FillFastID(0, 1, 5, 2, 1, 7, r1604MonumentBrickID)
		e.r1604FillFastID(0, 3, 5, 2, 3, 7, r1604MonumentBrickID)
		e.r1604FillFastID(0, 2, 5, 0, 2, 7, r1604MonumentRoughID)
		e.r1604FillFastID(1, 2, 7, 2, 2, 7, r1604MonumentRoughID)
		e.r1604SetID(1, 2, 6, r1604MonumentLanternID)
		e.r1604FillFastID(5, 1, 5, 7, 1, 7, r1604MonumentBrickID)
		e.r1604FillFastID(5, 3, 5, 7, 3, 7, r1604MonumentBrickID)
		e.r1604FillFastID(7, 2, 5, 7, 2, 7, r1604MonumentRoughID)
		e.r1604FillFastID(5, 2, 7, 6, 2, 7, r1604MonumentRoughID)
		e.r1604SetID(6, 2, 6, r1604MonumentLanternID)
		if e.room.open[monumentSouth] {
			e.r1604FillFastID(3, 3, 0, 4, 3, 0, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(3, 3, 0, 4, 3, 1, r1604MonumentBrickID)
			e.r1604FillFastID(3, 2, 0, 4, 2, 0, r1604MonumentRoughID)
			e.r1604FillFastID(3, 1, 0, 4, 1, 1, r1604MonumentBrickID)
		}
		if e.room.open[monumentNorth] {
			e.r1604FillFastID(3, 3, 7, 4, 3, 7, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(3, 3, 6, 4, 3, 7, r1604MonumentBrickID)
			e.r1604FillFastID(3, 2, 7, 4, 2, 7, r1604MonumentRoughID)
			e.r1604FillFastID(3, 1, 6, 4, 1, 7, r1604MonumentBrickID)
		}
		if e.room.open[monumentWest] {
			e.r1604FillFastID(0, 3, 3, 0, 3, 4, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(0, 3, 3, 1, 3, 4, r1604MonumentBrickID)
			e.r1604FillFastID(0, 2, 3, 0, 2, 4, r1604MonumentRoughID)
			e.r1604FillFastID(0, 1, 3, 1, 1, 4, r1604MonumentBrickID)
		}
		if e.room.open[monumentEast] {
			e.r1604FillFastID(7, 3, 3, 7, 3, 4, r1604MonumentBrickID)
		} else {
			e.r1604FillFastID(6, 3, 3, 7, 3, 4, r1604MonumentBrickID)
			e.r1604FillFastID(7, 2, 3, 7, 2, 4, r1604MonumentRoughID)
			e.r1604FillFastID(6, 1, 3, 7, 1, 4, r1604MonumentBrickID)
		}
	} else if e.variant == 1 {
		e.r1604FillFastID(2, 1, 2, 2, 3, 2, r1604MonumentBrickID)
		e.r1604FillFastID(2, 1, 5, 2, 3, 5, r1604MonumentBrickID)
		e.r1604FillFastID(5, 1, 5, 5, 3, 5, r1604MonumentBrickID)
		e.r1604FillFastID(5, 1, 2, 5, 3, 2, r1604MonumentBrickID)
		e.r1604SetID(2, 2, 2, r1604MonumentLanternID)
		e.r1604SetID(2, 2, 5, r1604MonumentLanternID)
		e.r1604SetID(5, 2, 5, r1604MonumentLanternID)
		e.r1604SetID(5, 2, 2, r1604MonumentLanternID)
		e.r1604FillFastID(0, 1, 0, 1, 3, 0, r1604MonumentBrickID)
		e.r1604FillFastID(0, 1, 1, 0, 3, 1, r1604MonumentBrickID)
		e.r1604FillFastID(0, 1, 7, 1, 3, 7, r1604MonumentBrickID)
		e.r1604FillFastID(0, 1, 6, 0, 3, 6, r1604MonumentBrickID)
		e.r1604FillFastID(6, 1, 7, 7, 3, 7, r1604MonumentBrickID)
		e.r1604FillFastID(7, 1, 6, 7, 3, 6, r1604MonumentBrickID)
		e.r1604FillFastID(6, 1, 0, 7, 3, 0, r1604MonumentBrickID)
		e.r1604FillFastID(7, 1, 1, 7, 3, 1, r1604MonumentBrickID)
		e.r1604SetID(1, 2, 0, r1604MonumentRoughID)
		e.r1604SetID(0, 2, 1, r1604MonumentRoughID)
		e.r1604SetID(1, 2, 7, r1604MonumentRoughID)
		e.r1604SetID(0, 2, 6, r1604MonumentRoughID)
		e.r1604SetID(6, 2, 7, r1604MonumentRoughID)
		e.r1604SetID(7, 2, 6, r1604MonumentRoughID)
		e.r1604SetID(6, 2, 0, r1604MonumentRoughID)
		e.r1604SetID(7, 2, 1, r1604MonumentRoughID)
		if !e.room.open[monumentSouth] {
			e.r1604FillFastID(1, 3, 0, 6, 3, 0, r1604MonumentBrickID)
			e.r1604FillFastID(1, 2, 0, 6, 2, 0, r1604MonumentRoughID)
			e.r1604FillFastID(1, 1, 0, 6, 1, 0, r1604MonumentBrickID)
		}
		if !e.room.open[monumentNorth] {
			e.r1604FillFastID(1, 3, 7, 6, 3, 7, r1604MonumentBrickID)
			e.r1604FillFastID(1, 2, 7, 6, 2, 7, r1604MonumentRoughID)
			e.r1604FillFastID(1, 1, 7, 6, 1, 7, r1604MonumentBrickID)
		}
		if !e.room.open[monumentWest] {
			e.r1604FillFastID(0, 3, 1, 0, 3, 6, r1604MonumentBrickID)
			e.r1604FillFastID(0, 2, 1, 0, 2, 6, r1604MonumentRoughID)
			e.r1604FillFastID(0, 1, 1, 0, 1, 6, r1604MonumentBrickID)
		}
		if !e.room.open[monumentEast] {
			e.r1604FillFastID(7, 3, 1, 7, 3, 6, r1604MonumentBrickID)
			e.r1604FillFastID(7, 2, 1, 7, 2, 6, r1604MonumentRoughID)
			e.r1604FillFastID(7, 1, 1, 7, 1, 6, r1604MonumentBrickID)
		}
	} else if e.variant == 2 {
		e.r1604FillFastID(0, 1, 0, 0, 1, 7, r1604MonumentBrickID)
		e.r1604FillFastID(7, 1, 0, 7, 1, 7, r1604MonumentBrickID)
		e.r1604FillFastID(1, 1, 0, 6, 1, 0, r1604MonumentBrickID)
		e.r1604FillFastID(1, 1, 7, 6, 1, 7, r1604MonumentBrickID)
		e.r1604FillFastID(0, 2, 0, 0, 2, 7, r1604MonumentDarkID)
		e.r1604FillFastID(7, 2, 0, 7, 2, 7, r1604MonumentDarkID)
		e.r1604FillFastID(1, 2, 0, 6, 2, 0, r1604MonumentDarkID)
		e.r1604FillFastID(1, 2, 7, 6, 2, 7, r1604MonumentDarkID)
		e.r1604FillFastID(0, 3, 0, 0, 3, 7, r1604MonumentBrickID)
		e.r1604FillFastID(7, 3, 0, 7, 3, 7, r1604MonumentBrickID)
		e.r1604FillFastID(1, 3, 0, 6, 3, 0, r1604MonumentBrickID)
		e.r1604FillFastID(1, 3, 7, 6, 3, 7, r1604MonumentBrickID)
		e.r1604FillFastID(0, 1, 3, 0, 2, 4, r1604MonumentDarkID)
		e.r1604FillFastID(7, 1, 3, 7, 2, 4, r1604MonumentDarkID)
		e.r1604FillFastID(3, 1, 0, 4, 2, 0, r1604MonumentDarkID)
		e.r1604FillFastID(3, 1, 7, 4, 2, 7, r1604MonumentDarkID)
		if e.room.open[monumentSouth] {
			e.r1604FloodFast(3, 1, 0, 4, 2, 0)
		}
		if e.room.open[monumentNorth] {
			e.r1604FloodFast(3, 1, 7, 4, 2, 7)
		}
		if e.room.open[monumentWest] {
			e.r1604FloodFast(0, 1, 3, 0, 2, 4)
		}
		if e.room.open[monumentEast] {
			e.r1604FloodFast(7, 1, 3, 7, 2, 4)
		}
	}
	if pillar {
		e.r1604FillFastID(3, 1, 3, 4, 1, 4, r1604MonumentBrickID)
		e.r1604FillFastID(3, 2, 3, 4, 2, 4, r1604MonumentRoughID)
		e.r1604FillFastID(3, 3, 3, 4, 3, 4, r1604MonumentBrickID)
	}
}

func (e *monumentEmitter) entranceRoom() {
	if e.room == nil {
		return
	}
	e.r1604FillFastID(0, 3, 0, 2, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(5, 3, 0, 7, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(0, 2, 0, 1, 2, 7, r1604MonumentBrickID)
	e.r1604FillFastID(6, 2, 0, 7, 2, 7, r1604MonumentBrickID)
	e.r1604FillFastID(0, 1, 0, 0, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(7, 1, 0, 7, 1, 7, r1604MonumentBrickID)
	e.r1604FillFastID(0, 1, 7, 7, 3, 7, r1604MonumentBrickID)
	e.r1604FillFastID(1, 1, 0, 2, 3, 0, r1604MonumentBrickID)
	e.r1604FillFastID(5, 1, 0, 6, 3, 0, r1604MonumentBrickID)
	if e.room.open[monumentNorth] {
		e.r1604FloodFast(3, 1, 7, 4, 2, 7)
	}
	if e.room.open[monumentWest] {
		e.r1604FloodFast(0, 1, 3, 1, 2, 4)
	}
	if e.room.open[monumentEast] {
		e.r1604FloodFast(6, 1, 3, 7, 2, 4)
	}
}

func (e *monumentEmitter) floor(x, z int, hasOpening bool) {
	if hasOpening {
		e.r1604FillFastID(x+0, 0, z+0, x+2, 0, z+8-1, r1604MonumentRoughID)
		e.r1604FillFastID(x+5, 0, z+0, x+8-1, 0, z+8-1, r1604MonumentRoughID)
		e.r1604FillFastID(x+3, 0, z+0, x+4, 0, z+2, r1604MonumentRoughID)
		e.r1604FillFastID(x+3, 0, z+5, x+4, 0, z+8-1, r1604MonumentRoughID)
		e.r1604FillFastID(x+3, 0, z+2, x+4, 0, z+2, r1604MonumentBrickID)
		e.r1604FillFastID(x+3, 0, z+5, x+4, 0, z+5, r1604MonumentBrickID)
		e.r1604FillFastID(x+2, 0, z+3, x+2, 0, z+4, r1604MonumentBrickID)
		e.r1604FillFastID(x+5, 0, z+3, x+5, 0, z+4, r1604MonumentBrickID)
	} else {
		e.r1604FillFastID(x+0, 0, z+0, x+8-1, 0, z+8-1, r1604MonumentRoughID)
	}
}
