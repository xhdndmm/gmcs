//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "sync"

// Geometry follows the 1.21.11 OceanMonumentPieces post-process order.

var (
	r1702MonumentShellOnce sync.Once
	r1702IceID             uint16
	r1702PackedIceID       uint16
	r1702BlueIceID         uint16
)

func r1702EnsureMonumentShellIDs() {
	r1604EnsureMonumentBlockIDs()
	r1702MonumentShellOnce.Do(func() {
		r1702IceID = internBlock(SurfaceBlock{Name: "minecraft:ice"})
		r1702PackedIceID = internBlock(SurfaceBlock{Name: "minecraft:packed_ice"})
		r1702BlueIceID = internBlock(SurfaceBlock{Name: "minecraft:blue_ice"})
	})
}

func r1702SetMonumentID(e *monumentEmitter, x, y, z int, id uint16) {
	wx, wy, wz := pieceWorldPos(e.box, e.dir, x, y, z)
	c := e.chunk
	if !c.InRange(wx, wy, wz) {
		return
	}
	if c.capture == nil && c.captureCompact == nil {
		c.setBlockIDInRange(wx, wy, wz, id)
		return
	}
	c.SetBlockID(wx, wy, wz, id)
}

func r1702FillFastID(e *monumentEmitter, x1, y1, z1, x2, y2, z2 int, id uint16) {
	wx1, wy1, wz1, wx2, wy2, wz2, ok := e.clipWorldBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	c := e.chunk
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
}

func (e *monumentEmitter) clipWorldBox(x1, y1, z1, x2, y2, z2 int) (wx1, wy1, wz1, wx2, wy2, wz2 int, ok bool) {
	b := e.box
	wy1 = b.minY + y1
	wy2 = b.minY + y2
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
	cMinX := c.MinX
	cMaxX := cMinX + 15
	if wx2 < cMinX || wx1 > cMaxX {
		return 0, 0, 0, 0, 0, 0, false
	}
	cMinZ := c.MinZ
	cMaxZ := cMinZ + 15
	if wz2 < cMinZ || wz1 > cMaxZ {
		return 0, 0, 0, 0, 0, 0, false
	}
	cMinY := c.MinY
	cMaxY := c.MinY + c.Height - 1
	if wy2 < cMinY || wy1 > cMaxY {
		return 0, 0, 0, 0, 0, 0, false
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
	return wx1, wy1, wz1, wx2, wy2, wz2, true
}

func (e *monumentEmitter) fillFast(x1, y1, z1, x2, y2, z2 int, state SurfaceBlock) {
	wx1, wy1, wz1, wx2, wy2, wz2, ok := e.clipWorldBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	id := internBlock(state)
	c := e.chunk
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
}

func (e *monumentEmitter) fillWaterOnlyFast(x1, y1, z1, x2, y2, z2 int, state SurfaceBlock) {
	wx1, wy1, wz1, wx2, wy2, wz2, ok := e.clipWorldBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	id := internBlock(state)
	c := e.chunk
	entries := blockInternSnap.Load().entries
	if c.capture == nil && c.captureCompact == nil {
		for y := wy1; y <= wy2; y++ {
			for x := wx1; x <= wx2; x++ {
				for z := wz1; z <= wz2; z++ {
					if entries[c.blocks[c.index(x, y, z)]].isWater {
						c.setBlockIDInRange(x, y, z, id)
					}
				}
			}
		}
		return
	}
	for y := wy1; y <= wy2; y++ {
		for x := wx1; x <= wx2; x++ {
			for z := wz1; z <= wz2; z++ {
				if entries[c.blocks[c.index(x, y, z)]].isWater {
					c.SetBlockID(x, y, z, id)
				}
			}
		}
	}
}

func (e *monumentEmitter) floodFast(x1, y1, z1, x2, y2, z2 int) {
	wx1, wy1, wz1, wx2, wy2, wz2, ok := e.clipWorldBox(x1, y1, z1, x2, y2, z2)
	if !ok {
		return
	}
	r1702EnsureMonumentShellIDs()
	c := e.chunk
	sea := e.seaLevel
	entries := blockInternSnap.Load().entries
	iceID := r1702IceID
	packedIceID := r1702PackedIceID
	blueIceID := r1702BlueIceID
	if c.capture == nil && c.captureCompact == nil {
		for y := wy1; y <= wy2; y++ {
			replID := blockIDAir
			if y < sea {
				replID = r1604MonumentWaterID
			}
			for x := wx1; x <= wx2; x++ {
				for z := wz1; z <= wz2; z++ {
					curID := c.blocks[c.index(x, y, z)]
					if entries[curID].isWater || curID == iceID || curID == packedIceID || curID == blueIceID {
						continue
					}
					c.setBlockIDInRange(x, y, z, replID)
				}
			}
		}
		return
	}
	for y := wy1; y <= wy2; y++ {
		replID := blockIDAir
		if y < sea {
			replID = r1604MonumentWaterID
		}
		for x := wx1; x <= wx2; x++ {
			for z := wz1; z <= wz2; z++ {
				curID := c.blocks[c.index(x, y, z)]
				if entries[curID].isWater || curID == iceID || curID == packedIceID || curID == blueIceID {
					continue
				}
				c.SetBlockID(x, y, z, replID)
			}
		}
	}
}

func (e *monumentEmitter) wingShell(right bool, x int) {
	if e.intersects(x, 0, x+23, 20) {
		r1702EnsureMonumentShellIDs()
		roughID := r1604MonumentRoughID
		brickID := r1604MonumentBrickID
		r1702FillFastID(e, x+0, 0, 0, x+24, 0, 20, roughID)
		e.floodFast(x+0, 1, 0, x+24, 10, 20)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, x+step, step+1, step, x+step, step+1, 20, brickID)
			r1702FillFastID(e, x+step+7, step+5, step+7, x+step+7, step+5, 20, brickID)
			r1702FillFastID(e, x+17-step, step+5, step+7, x+17-step, step+5, 20, brickID)
			r1702FillFastID(e, x+24-step, step+1, step, x+24-step, step+1, 20, brickID)
			r1702FillFastID(e, x+step+1, step+1, step, x+23-step, step+1, step, brickID)
			r1702FillFastID(e, x+step+8, step+5, step+7, x+16-step, step+5, step+7, brickID)
		}
		r1702FillFastID(e, x+4, 4, 4, x+6, 4, 20, roughID)
		r1702FillFastID(e, x+7, 4, 4, x+17, 4, 6, roughID)
		r1702FillFastID(e, x+18, 4, 4, x+20, 4, 20, roughID)
		r1702FillFastID(e, x+11, 8, 11, x+13, 8, 20, roughID)
		r1702SetMonumentID(e, x+12, 9, 12, brickID)
		r1702SetMonumentID(e, x+12, 9, 15, brickID)
		r1702SetMonumentID(e, x+12, 9, 18, brickID)
		innerX := x + 5
		if right {
			innerX = x + 19
		}
		outerX := x + 19
		if right {
			outerX = x + 5
		}
		for z := 20; z >= 5; z -= 3 {
			r1702SetMonumentID(e, innerX, 5, z, brickID)
		}
		for z := 19; z >= 7; z -= 3 {
			r1702SetMonumentID(e, outerX, 5, z, brickID)
		}
		for step := 0; step < 4; step++ {
			lineX := x + 17 - step*3
			if right {
				lineX = x + 24 - (17 - step*3)
			}
			r1702SetMonumentID(e, lineX, 5, 5, brickID)
		}
		r1702SetMonumentID(e, outerX, 5, 5, brickID)
		r1702FillFastID(e, x+11, 1, 12, x+13, 7, 12, roughID)
		r1702FillFastID(e, x+12, 1, 11, x+12, 7, 13, roughID)
	}
}

func (e *monumentEmitter) entranceArches() {
	if e.intersects(22, 5, 35, 17) {
		r1702EnsureMonumentShellIDs()
		roughID := r1604MonumentRoughID
		brickID := r1604MonumentBrickID
		lanternID := r1604MonumentLanternID
		e.floodFast(25, 0, 0, 32, 8, 20)
		for arch := 0; arch < 4; arch++ {
			r1702FillFastID(e, 24, 2, 5+arch*4, 24, 4, 5+arch*4, brickID)
			r1702FillFastID(e, 22, 4, 5+arch*4, 23, 4, 5+arch*4, brickID)
			r1702SetMonumentID(e, 25, 5, 5+arch*4, brickID)
			r1702SetMonumentID(e, 26, 6, 5+arch*4, brickID)
			r1702SetMonumentID(e, 26, 5, 5+arch*4, lanternID)
			r1702FillFastID(e, 33, 2, 5+arch*4, 33, 4, 5+arch*4, brickID)
			r1702FillFastID(e, 34, 4, 5+arch*4, 35, 4, 5+arch*4, brickID)
			r1702SetMonumentID(e, 32, 5, 5+arch*4, brickID)
			r1702SetMonumentID(e, 31, 6, 5+arch*4, brickID)
			r1702SetMonumentID(e, 31, 5, 5+arch*4, lanternID)
			r1702FillFastID(e, 27, 6, 5+arch*4, 30, 6, 5+arch*4, roughID)
		}
	}
}

func (e *monumentEmitter) facade() {
	if e.intersects(15, 20, 42, 21) {
		r1702EnsureMonumentShellIDs()
		roughID := r1604MonumentRoughID
		brickID := r1604MonumentBrickID
		darkID := r1604MonumentDarkID
		r1702FillFastID(e, 15, 0, 21, 42, 0, 21, roughID)
		e.floodFast(26, 1, 21, 31, 3, 21)
		r1702FillFastID(e, 21, 12, 21, 36, 12, 21, roughID)
		r1702FillFastID(e, 17, 11, 21, 40, 11, 21, roughID)
		r1702FillFastID(e, 16, 10, 21, 41, 10, 21, roughID)
		r1702FillFastID(e, 15, 7, 21, 42, 9, 21, roughID)
		r1702FillFastID(e, 16, 6, 21, 41, 6, 21, roughID)
		r1702FillFastID(e, 17, 5, 21, 40, 5, 21, roughID)
		r1702FillFastID(e, 21, 4, 21, 36, 4, 21, roughID)
		r1702FillFastID(e, 22, 3, 21, 26, 3, 21, roughID)
		r1702FillFastID(e, 31, 3, 21, 35, 3, 21, roughID)
		r1702FillFastID(e, 23, 2, 21, 25, 2, 21, roughID)
		r1702FillFastID(e, 32, 2, 21, 34, 2, 21, roughID)
		r1702FillFastID(e, 28, 4, 20, 29, 4, 21, brickID)
		r1702SetMonumentID(e, 27, 3, 21, brickID)
		r1702SetMonumentID(e, 30, 3, 21, brickID)
		r1702SetMonumentID(e, 26, 2, 21, brickID)
		r1702SetMonumentID(e, 31, 2, 21, brickID)
		r1702SetMonumentID(e, 25, 1, 21, brickID)
		r1702SetMonumentID(e, 32, 1, 21, brickID)
		for step := 0; step < 7; step++ {
			r1702SetMonumentID(e, 28-step, 6+step, 21, darkID)
			r1702SetMonumentID(e, 29+step, 6+step, 21, darkID)
		}
		for step := 0; step < 4; step++ {
			r1702SetMonumentID(e, 28-step, 9+step, 21, darkID)
			r1702SetMonumentID(e, 29+step, 9+step, 21, darkID)
		}
		r1702SetMonumentID(e, 28, 12, 21, darkID)
		r1702SetMonumentID(e, 29, 12, 21, darkID)
		for step := 0; step < 3; step++ {
			r1702SetMonumentID(e, 22-step*2, 8, 21, darkID)
			r1702SetMonumentID(e, 22-step*2, 9, 21, darkID)
			r1702SetMonumentID(e, 35+step*2, 8, 21, darkID)
			r1702SetMonumentID(e, 35+step*2, 9, 21, darkID)
		}
		e.floodFast(15, 13, 21, 42, 15, 21)
		e.floodFast(15, 1, 21, 15, 6, 21)
		e.floodFast(16, 1, 21, 16, 5, 21)
		e.floodFast(17, 1, 21, 20, 4, 21)
		e.floodFast(21, 1, 21, 21, 3, 21)
		e.floodFast(22, 1, 21, 22, 2, 21)
		e.floodFast(23, 1, 21, 24, 1, 21)
		e.floodFast(42, 1, 21, 42, 6, 21)
		e.floodFast(41, 1, 21, 41, 5, 21)
		e.floodFast(37, 1, 21, 40, 4, 21)
		e.floodFast(36, 1, 21, 36, 3, 21)
		e.floodFast(33, 1, 21, 34, 1, 21)
		e.floodFast(35, 1, 21, 35, 2, 21)
	}
}

func (e *monumentEmitter) centralTower() {
	if e.intersects(21, 21, 36, 36) {
		r1702EnsureMonumentShellIDs()
		roughID := r1604MonumentRoughID
		brickID := r1604MonumentBrickID
		lanternID := r1604MonumentLanternID
		r1702FillFastID(e, 21, 0, 22, 36, 0, 36, roughID)
		e.floodFast(21, 1, 22, 36, 23, 36)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, 21+step, 13+step, 21+step, 36-step, 13+step, 21+step, brickID)
			r1702FillFastID(e, 21+step, 13+step, 36-step, 36-step, 13+step, 36-step, brickID)
			r1702FillFastID(e, 21+step, 13+step, 22+step, 21+step, 13+step, 35-step, brickID)
			r1702FillFastID(e, 36-step, 13+step, 22+step, 36-step, 13+step, 35-step, brickID)
		}
		r1702FillFastID(e, 25, 16, 25, 32, 16, 32, roughID)
		r1702FillFastID(e, 25, 17, 25, 25, 19, 25, brickID)
		r1702FillFastID(e, 32, 17, 25, 32, 19, 25, brickID)
		r1702FillFastID(e, 25, 17, 32, 25, 19, 32, brickID)
		r1702FillFastID(e, 32, 17, 32, 32, 19, 32, brickID)
		r1702SetMonumentID(e, 26, 20, 26, brickID)
		r1702SetMonumentID(e, 27, 21, 27, brickID)
		r1702SetMonumentID(e, 27, 20, 27, lanternID)
		r1702SetMonumentID(e, 26, 20, 31, brickID)
		r1702SetMonumentID(e, 27, 21, 30, brickID)
		r1702SetMonumentID(e, 27, 20, 30, lanternID)
		r1702SetMonumentID(e, 31, 20, 31, brickID)
		r1702SetMonumentID(e, 30, 21, 30, brickID)
		r1702SetMonumentID(e, 30, 20, 30, lanternID)
		r1702SetMonumentID(e, 31, 20, 26, brickID)
		r1702SetMonumentID(e, 30, 21, 27, brickID)
		r1702SetMonumentID(e, 30, 20, 27, lanternID)
		r1702FillFastID(e, 28, 21, 27, 29, 21, 27, roughID)
		r1702FillFastID(e, 27, 21, 28, 27, 21, 29, roughID)
		r1702FillFastID(e, 28, 21, 30, 29, 21, 30, roughID)
		r1702FillFastID(e, 30, 21, 28, 30, 21, 29, roughID)
	}
}

func (e *monumentEmitter) lowerShell() {
	r1702EnsureMonumentShellIDs()
	roughID := r1604MonumentRoughID
	brickID := r1604MonumentBrickID
	if e.intersects(0, 21, 6, 58) {
		r1702FillFastID(e, 0, 0, 21, 6, 0, 57, roughID)
		e.floodFast(0, 1, 21, 6, 7, 57)
		r1702FillFastID(e, 4, 4, 21, 6, 4, 53, roughID)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, step, step+1, 21, step, step+1, 57-step, brickID)
		}
		for z := 23; z < 53; z += 3 {
			r1702SetMonumentID(e, 5, 5, z, brickID)
		}
		r1702SetMonumentID(e, 5, 5, 52, brickID)
		r1702FillFastID(e, 4, 1, 52, 6, 3, 52, roughID)
		r1702FillFastID(e, 5, 1, 51, 5, 3, 53, roughID)
	}
	if e.intersects(51, 21, 58, 58) {
		r1702FillFastID(e, 51, 0, 21, 57, 0, 57, roughID)
		e.floodFast(51, 1, 21, 57, 7, 57)
		r1702FillFastID(e, 51, 4, 21, 53, 4, 53, roughID)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, 57-step, step+1, 21, 57-step, step+1, 57-step, brickID)
		}
		for z := 23; z < 53; z += 3 {
			r1702SetMonumentID(e, 52, 5, z, brickID)
		}
		r1702SetMonumentID(e, 52, 5, 52, brickID)
		r1702FillFastID(e, 51, 1, 52, 53, 3, 52, roughID)
		r1702FillFastID(e, 52, 1, 51, 52, 3, 53, roughID)
	}
	if e.intersects(0, 51, 57, 57) {
		r1702FillFastID(e, 7, 0, 51, 50, 0, 57, roughID)
		e.floodFast(7, 1, 51, 50, 10, 57)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, step+1, step+1, 57-step, 56-step, step+1, 57-step, brickID)
		}
	}
}

func (e *monumentEmitter) middleShell() {
	r1702EnsureMonumentShellIDs()
	roughID := r1604MonumentRoughID
	brickID := r1604MonumentBrickID
	if e.intersects(7, 21, 13, 50) {
		r1702FillFastID(e, 7, 0, 21, 13, 0, 50, roughID)
		e.floodFast(7, 1, 21, 13, 10, 50)
		r1702FillFastID(e, 11, 8, 21, 13, 8, 53, roughID)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, step+7, step+5, 21, step+7, step+5, 54, brickID)
		}
		for z := 21; z <= 45; z += 3 {
			r1702SetMonumentID(e, 12, 9, z, brickID)
		}
	}
	if e.intersects(44, 21, 50, 54) {
		r1702FillFastID(e, 44, 0, 21, 50, 0, 50, roughID)
		e.floodFast(44, 1, 21, 50, 10, 50)
		r1702FillFastID(e, 44, 8, 21, 46, 8, 53, roughID)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, 50-step, step+5, 21, 50-step, step+5, 54, brickID)
		}
		for z := 21; z <= 45; z += 3 {
			r1702SetMonumentID(e, 45, 9, z, brickID)
		}
	}
	if e.intersects(8, 44, 49, 54) {
		r1702FillFastID(e, 14, 0, 44, 43, 0, 50, roughID)
		e.floodFast(14, 1, 44, 43, 10, 50)
		for x := 12; x <= 45; x += 3 {
			r1702SetMonumentID(e, x, 9, 45, brickID)
			r1702SetMonumentID(e, x, 9, 52, brickID)
			if x != 12 && x != 18 && x != 24 && x != 33 && x != 39 && x != 45 {
				continue
			}
			r1702SetMonumentID(e, x, 9, 47, brickID)
			r1702SetMonumentID(e, x, 9, 50, brickID)
			r1702SetMonumentID(e, x, 10, 45, brickID)
			r1702SetMonumentID(e, x, 10, 46, brickID)
			r1702SetMonumentID(e, x, 10, 51, brickID)
			r1702SetMonumentID(e, x, 10, 52, brickID)
			r1702SetMonumentID(e, x, 11, 47, brickID)
			r1702SetMonumentID(e, x, 11, 50, brickID)
			r1702SetMonumentID(e, x, 12, 48, brickID)
			r1702SetMonumentID(e, x, 12, 49, brickID)
		}
		for step := 0; step < 3; step++ {
			r1702FillFastID(e, 8+step, 5+step, 54, 49-step, 5+step, 54, roughID)
		}
		r1702FillFastID(e, 11, 8, 54, 46, 8, 54, brickID)
		r1702FillFastID(e, 14, 8, 44, 43, 8, 53, roughID)
	}
}

func (e *monumentEmitter) upperShell() {
	r1702EnsureMonumentShellIDs()
	roughID := r1604MonumentRoughID
	brickID := r1604MonumentBrickID
	if e.intersects(14, 21, 20, 43) {
		r1702FillFastID(e, 14, 0, 21, 20, 0, 43, roughID)
		e.floodFast(14, 1, 22, 20, 14, 43)
		r1702FillFastID(e, 18, 12, 22, 20, 12, 39, roughID)
		r1702FillFastID(e, 18, 12, 21, 20, 12, 21, brickID)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, step+14, step+9, 21, step+14, step+9, 43-step, brickID)
		}
		for z := 23; z <= 39; z += 3 {
			r1702SetMonumentID(e, 19, 13, z, brickID)
		}
	}
	if e.intersects(37, 21, 43, 43) {
		r1702FillFastID(e, 37, 0, 21, 43, 0, 43, roughID)
		e.floodFast(37, 1, 22, 43, 14, 43)
		r1702FillFastID(e, 37, 12, 22, 39, 12, 39, roughID)
		r1702FillFastID(e, 37, 12, 21, 39, 12, 21, brickID)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, 43-step, step+9, 21, 43-step, step+9, 43-step, brickID)
		}
		for z := 23; z <= 39; z += 3 {
			r1702SetMonumentID(e, 38, 13, z, brickID)
		}
	}
	if e.intersects(15, 37, 42, 43) {
		r1702FillFastID(e, 21, 0, 37, 36, 0, 43, roughID)
		e.floodFast(21, 1, 37, 36, 14, 43)
		r1702FillFastID(e, 21, 12, 37, 36, 12, 39, roughID)
		for step := 0; step < 4; step++ {
			r1702FillFastID(e, 15+step, step+9, 43-step, 42-step, step+9, 43-step, brickID)
		}
		for x := 21; x <= 36; x += 3 {
			r1702SetMonumentID(e, x, 13, 38, brickID)
		}
	}
}
