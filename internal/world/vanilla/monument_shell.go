//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// Geometry follows the 1.21.11 OceanMonumentPieces post-process order.

func (e *monumentEmitter) wingShell(right bool, x int) {
	if e.intersects(x, 0, x+23, 20) {
		e.fill(x+0, 0, 0, x+24, 0, 20, monumentRough)
		e.flood(x+0, 1, 0, x+24, 10, 20)
		for step := 0; step < 4; step++ {
			e.fill(x+step, step+1, step, x+step, step+1, 20, monumentBrick)
			e.fill(x+step+7, step+5, step+7, x+step+7, step+5, 20, monumentBrick)
			e.fill(x+17-step, step+5, step+7, x+17-step, step+5, 20, monumentBrick)
			e.fill(x+24-step, step+1, step, x+24-step, step+1, 20, monumentBrick)
			e.fill(x+step+1, step+1, step, x+23-step, step+1, step, monumentBrick)
			e.fill(x+step+8, step+5, step+7, x+16-step, step+5, step+7, monumentBrick)
		}
		e.fill(x+4, 4, 4, x+6, 4, 20, monumentRough)
		e.fill(x+7, 4, 4, x+17, 4, 6, monumentRough)
		e.fill(x+18, 4, 4, x+20, 4, 20, monumentRough)
		e.fill(x+11, 8, 11, x+13, 8, 20, monumentRough)
		e.set(x+12, 9, 12, monumentBrick)
		e.set(x+12, 9, 15, monumentBrick)
		e.set(x+12, 9, 18, monumentBrick)
		innerX := x + 5
		if right {
			innerX = x + 19
		}
		outerX := x + 19
		if right {
			outerX = x + 5
		}
		for z := 20; z >= 5; z -= 3 {
			e.set(innerX, 5, z, monumentBrick)
		}
		for z := 19; z >= 7; z -= 3 {
			e.set(outerX, 5, z, monumentBrick)
		}
		for step := 0; step < 4; step++ {
			lineX := x + 17 - step*3
			if right {
				lineX = x + 24 - (17 - step*3)
			}
			e.set(lineX, 5, 5, monumentBrick)
		}
		e.set(outerX, 5, 5, monumentBrick)
		e.fill(x+11, 1, 12, x+13, 7, 12, monumentRough)
		e.fill(x+12, 1, 11, x+12, 7, 13, monumentRough)
	}
}

func (e *monumentEmitter) entranceArches() {
	if e.intersects(22, 5, 35, 17) {
		e.flood(25, 0, 0, 32, 8, 20)
		for arch := 0; arch < 4; arch++ {
			e.fill(24, 2, 5+arch*4, 24, 4, 5+arch*4, monumentBrick)
			e.fill(22, 4, 5+arch*4, 23, 4, 5+arch*4, monumentBrick)
			e.set(25, 5, 5+arch*4, monumentBrick)
			e.set(26, 6, 5+arch*4, monumentBrick)
			e.set(26, 5, 5+arch*4, monumentLantern)
			e.fill(33, 2, 5+arch*4, 33, 4, 5+arch*4, monumentBrick)
			e.fill(34, 4, 5+arch*4, 35, 4, 5+arch*4, monumentBrick)
			e.set(32, 5, 5+arch*4, monumentBrick)
			e.set(31, 6, 5+arch*4, monumentBrick)
			e.set(31, 5, 5+arch*4, monumentLantern)
			e.fill(27, 6, 5+arch*4, 30, 6, 5+arch*4, monumentRough)
		}
	}
}

func (e *monumentEmitter) facade() {
	if e.intersects(15, 20, 42, 21) {
		e.fill(15, 0, 21, 42, 0, 21, monumentRough)
		e.flood(26, 1, 21, 31, 3, 21)
		e.fill(21, 12, 21, 36, 12, 21, monumentRough)
		e.fill(17, 11, 21, 40, 11, 21, monumentRough)
		e.fill(16, 10, 21, 41, 10, 21, monumentRough)
		e.fill(15, 7, 21, 42, 9, 21, monumentRough)
		e.fill(16, 6, 21, 41, 6, 21, monumentRough)
		e.fill(17, 5, 21, 40, 5, 21, monumentRough)
		e.fill(21, 4, 21, 36, 4, 21, monumentRough)
		e.fill(22, 3, 21, 26, 3, 21, monumentRough)
		e.fill(31, 3, 21, 35, 3, 21, monumentRough)
		e.fill(23, 2, 21, 25, 2, 21, monumentRough)
		e.fill(32, 2, 21, 34, 2, 21, monumentRough)
		e.fill(28, 4, 20, 29, 4, 21, monumentBrick)
		e.set(27, 3, 21, monumentBrick)
		e.set(30, 3, 21, monumentBrick)
		e.set(26, 2, 21, monumentBrick)
		e.set(31, 2, 21, monumentBrick)
		e.set(25, 1, 21, monumentBrick)
		e.set(32, 1, 21, monumentBrick)
		for step := 0; step < 7; step++ {
			e.set(28-step, 6+step, 21, monumentDark)
			e.set(29+step, 6+step, 21, monumentDark)
		}
		for step := 0; step < 4; step++ {
			e.set(28-step, 9+step, 21, monumentDark)
			e.set(29+step, 9+step, 21, monumentDark)
		}
		e.set(28, 12, 21, monumentDark)
		e.set(29, 12, 21, monumentDark)
		for step := 0; step < 3; step++ {
			e.set(22-step*2, 8, 21, monumentDark)
			e.set(22-step*2, 9, 21, monumentDark)
			e.set(35+step*2, 8, 21, monumentDark)
			e.set(35+step*2, 9, 21, monumentDark)
		}
		e.flood(15, 13, 21, 42, 15, 21)
		e.flood(15, 1, 21, 15, 6, 21)
		e.flood(16, 1, 21, 16, 5, 21)
		e.flood(17, 1, 21, 20, 4, 21)
		e.flood(21, 1, 21, 21, 3, 21)
		e.flood(22, 1, 21, 22, 2, 21)
		e.flood(23, 1, 21, 24, 1, 21)
		e.flood(42, 1, 21, 42, 6, 21)
		e.flood(41, 1, 21, 41, 5, 21)
		e.flood(37, 1, 21, 40, 4, 21)
		e.flood(36, 1, 21, 36, 3, 21)
		e.flood(33, 1, 21, 34, 1, 21)
		e.flood(35, 1, 21, 35, 2, 21)
	}
}

func (e *monumentEmitter) centralTower() {
	if e.intersects(21, 21, 36, 36) {
		e.fill(21, 0, 22, 36, 0, 36, monumentRough)
		e.flood(21, 1, 22, 36, 23, 36)
		for step := 0; step < 4; step++ {
			e.fill(21+step, 13+step, 21+step, 36-step, 13+step, 21+step, monumentBrick)
			e.fill(21+step, 13+step, 36-step, 36-step, 13+step, 36-step, monumentBrick)
			e.fill(21+step, 13+step, 22+step, 21+step, 13+step, 35-step, monumentBrick)
			e.fill(36-step, 13+step, 22+step, 36-step, 13+step, 35-step, monumentBrick)
		}
		e.fill(25, 16, 25, 32, 16, 32, monumentRough)
		e.fill(25, 17, 25, 25, 19, 25, monumentBrick)
		e.fill(32, 17, 25, 32, 19, 25, monumentBrick)
		e.fill(25, 17, 32, 25, 19, 32, monumentBrick)
		e.fill(32, 17, 32, 32, 19, 32, monumentBrick)
		e.set(26, 20, 26, monumentBrick)
		e.set(27, 21, 27, monumentBrick)
		e.set(27, 20, 27, monumentLantern)
		e.set(26, 20, 31, monumentBrick)
		e.set(27, 21, 30, monumentBrick)
		e.set(27, 20, 30, monumentLantern)
		e.set(31, 20, 31, monumentBrick)
		e.set(30, 21, 30, monumentBrick)
		e.set(30, 20, 30, monumentLantern)
		e.set(31, 20, 26, monumentBrick)
		e.set(30, 21, 27, monumentBrick)
		e.set(30, 20, 27, monumentLantern)
		e.fill(28, 21, 27, 29, 21, 27, monumentRough)
		e.fill(27, 21, 28, 27, 21, 29, monumentRough)
		e.fill(28, 21, 30, 29, 21, 30, monumentRough)
		e.fill(30, 21, 28, 30, 21, 29, monumentRough)
	}
}

func (e *monumentEmitter) lowerShell() {
	if e.intersects(0, 21, 6, 58) {
		e.fill(0, 0, 21, 6, 0, 57, monumentRough)
		e.flood(0, 1, 21, 6, 7, 57)
		e.fill(4, 4, 21, 6, 4, 53, monumentRough)
		for step := 0; step < 4; step++ {
			e.fill(step, step+1, 21, step, step+1, 57-step, monumentBrick)
		}
		for z := 23; z < 53; z += 3 {
			e.set(5, 5, z, monumentBrick)
		}
		e.set(5, 5, 52, monumentBrick)
		for step := 0; step < 4; step++ {
			e.fill(step, step+1, 21, step, step+1, 57-step, monumentBrick)
		}
		e.fill(4, 1, 52, 6, 3, 52, monumentRough)
		e.fill(5, 1, 51, 5, 3, 53, monumentRough)
	}
	if e.intersects(51, 21, 58, 58) {
		e.fill(51, 0, 21, 57, 0, 57, monumentRough)
		e.flood(51, 1, 21, 57, 7, 57)
		e.fill(51, 4, 21, 53, 4, 53, monumentRough)
		for step := 0; step < 4; step++ {
			e.fill(57-step, step+1, 21, 57-step, step+1, 57-step, monumentBrick)
		}
		for z := 23; z < 53; z += 3 {
			e.set(52, 5, z, monumentBrick)
		}
		e.set(52, 5, 52, monumentBrick)
		e.fill(51, 1, 52, 53, 3, 52, monumentRough)
		e.fill(52, 1, 51, 52, 3, 53, monumentRough)
	}
	if e.intersects(0, 51, 57, 57) {
		e.fill(7, 0, 51, 50, 0, 57, monumentRough)
		e.flood(7, 1, 51, 50, 10, 57)
		for step := 0; step < 4; step++ {
			e.fill(step+1, step+1, 57-step, 56-step, step+1, 57-step, monumentBrick)
		}
	}
}

func (e *monumentEmitter) middleShell() {
	if e.intersects(7, 21, 13, 50) {
		e.fill(7, 0, 21, 13, 0, 50, monumentRough)
		e.flood(7, 1, 21, 13, 10, 50)
		e.fill(11, 8, 21, 13, 8, 53, monumentRough)
		for step := 0; step < 4; step++ {
			e.fill(step+7, step+5, 21, step+7, step+5, 54, monumentBrick)
		}
		for z := 21; z <= 45; z += 3 {
			e.set(12, 9, z, monumentBrick)
		}
	}
	if e.intersects(44, 21, 50, 54) {
		e.fill(44, 0, 21, 50, 0, 50, monumentRough)
		e.flood(44, 1, 21, 50, 10, 50)
		e.fill(44, 8, 21, 46, 8, 53, monumentRough)
		for step := 0; step < 4; step++ {
			e.fill(50-step, step+5, 21, 50-step, step+5, 54, monumentBrick)
		}
		for z := 21; z <= 45; z += 3 {
			e.set(45, 9, z, monumentBrick)
		}
	}
	if e.intersects(8, 44, 49, 54) {
		e.fill(14, 0, 44, 43, 0, 50, monumentRough)
		e.flood(14, 1, 44, 43, 10, 50)
		for x := 12; x <= 45; x += 3 {
			e.set(x, 9, 45, monumentBrick)
			e.set(x, 9, 52, monumentBrick)
			if x != 12 && x != 18 && x != 24 && x != 33 && x != 39 && x != 45 {
				continue
			}
			e.set(x, 9, 47, monumentBrick)
			e.set(x, 9, 50, monumentBrick)
			e.set(x, 10, 45, monumentBrick)
			e.set(x, 10, 46, monumentBrick)
			e.set(x, 10, 51, monumentBrick)
			e.set(x, 10, 52, monumentBrick)
			e.set(x, 11, 47, monumentBrick)
			e.set(x, 11, 50, monumentBrick)
			e.set(x, 12, 48, monumentBrick)
			e.set(x, 12, 49, monumentBrick)
		}
		for step := 0; step < 3; step++ {
			e.fill(8+step, 5+step, 54, 49-step, 5+step, 54, monumentRough)
		}
		e.fill(11, 8, 54, 46, 8, 54, monumentBrick)
		e.fill(14, 8, 44, 43, 8, 53, monumentRough)
	}
}

func (e *monumentEmitter) upperShell() {
	if e.intersects(14, 21, 20, 43) {
		e.fill(14, 0, 21, 20, 0, 43, monumentRough)
		e.flood(14, 1, 22, 20, 14, 43)
		e.fill(18, 12, 22, 20, 12, 39, monumentRough)
		e.fill(18, 12, 21, 20, 12, 21, monumentBrick)
		for step := 0; step < 4; step++ {
			e.fill(step+14, step+9, 21, step+14, step+9, 43-step, monumentBrick)
		}
		for z := 23; z <= 39; z += 3 {
			e.set(19, 13, z, monumentBrick)
		}
	}
	if e.intersects(37, 21, 43, 43) {
		e.fill(37, 0, 21, 43, 0, 43, monumentRough)
		e.flood(37, 1, 22, 43, 14, 43)
		e.fill(37, 12, 22, 39, 12, 39, monumentRough)
		e.fill(37, 12, 21, 39, 12, 21, monumentBrick)
		for step := 0; step < 4; step++ {
			e.fill(43-step, step+9, 21, 43-step, step+9, 43-step, monumentBrick)
		}
		for z := 23; z <= 39; z += 3 {
			e.set(38, 13, z, monumentBrick)
		}
	}
	if e.intersects(15, 37, 42, 43) {
		e.fill(21, 0, 37, 36, 0, 43, monumentRough)
		e.flood(21, 1, 37, 36, 14, 43)
		e.fill(21, 12, 37, 36, 12, 39, monumentRough)
		for step := 0; step < 4; step++ {
			e.fill(15+step, step+9, 43-step, 42-step, step+9, 43-step, monumentBrick)
		}
		for x := 21; x <= 36; x += 3 {
			e.set(x, 13, 38, monumentBrick)
		}
	}
}
