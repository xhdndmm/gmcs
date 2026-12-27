//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

func (p *mansionPlacer) roofs(pos [3]int, rotation templateRotation, floor, upper *mansionGrid) {
	// Each pass appends its full set before the next pass. The roof trim
	// overlaps the panels and the outer corner pieces in template order.
	for pass := 0; pass < 3; pass++ {
		for z := 0; z < 11; z++ {
			for x := 0; x < 11; x++ {
				if !floor.house(x, z) {
					continue
				}
				covered := upper != nil && upper.house(x, z)
				if covered != (pass == 1) {
					continue
				}
				base := mansionOffset(pos, rotation, (x-8)*8, 0, 8+(z-5)*8)
				add := func(name string, x, y, z int, local templateRotation) {
					p.add(name, mansionOffset(base, rotation, x, y, z), (rotation+local)&3, 0)
				}
				east, west := !floor.house(x+1, z), !floor.house(x-1, z)
				north, south := !floor.house(x, z-1), !floor.house(x, z+1)
				switch pass {
				case 0:
					add("roof", 0, 3, 0, rotateNone)
					if east {
						add("roof_front", 6, 0, 0, rotateNone)
					}
					if west {
						add("roof_front", 0, 0, 7, rotate180)
					}
					if north {
						add("roof_front", -1, 0, 0, rotateCounterClockwise90)
					}
					if south {
						add("roof_front", 6, 0, 6, rotateClockwise90)
					}
				case 1:
					if east {
						add("small_wall", 7, 0, 0, rotateNone)
					}
					if west {
						add("small_wall", -1, 0, 6, rotate180)
					}
					if north {
						add("small_wall", 0, 0, -1, rotateCounterClockwise90)
					}
					if south {
						add("small_wall", 6, 0, 7, rotateClockwise90)
					}
					if east && north {
						add("small_wall_corner", 7, 0, -2, rotateNone)
					}
					if east && south {
						add("small_wall_corner", 8, 0, 7, rotateClockwise90)
					}
					if west && north {
						add("small_wall_corner", -2, 0, -1, rotateCounterClockwise90)
					}
					if west && south {
						add("small_wall_corner", -1, 0, 8, rotate180)
					}
				case 2:
					if east {
						if south {
							add("roof_corner", 6, 0, 6, rotateNone)
						} else if floor.house(x+1, z+1) {
							add("roof_inner_corner", 6, 0, 5, rotateNone)
						}
						if north {
							add("roof_corner", 6, 0, 0, rotateCounterClockwise90)
						} else if floor.house(x+1, z-1) {
							add("roof_inner_corner", 9, 0, -2, rotateClockwise90)
						}
					}
					if west {
						if south {
							add("roof_corner", 0, 0, 6, rotateClockwise90)
						} else if floor.house(x-1, z+1) {
							add("roof_inner_corner", -3, 0, 8, rotateCounterClockwise90)
						}
						if north {
							add("roof_corner", 0, 0, 0, rotate180)
						} else if floor.house(x-1, z-1) {
							add("roof_inner_corner", 0, 0, 1, rotate180)
						}
					}
				}
			}
		}
	}
}
