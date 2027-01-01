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
				east, west := !floor.house(x+1, z), !floor.house(x-1, z)
				north, south := !floor.house(x, z-1), !floor.house(x, z+1)
				switch pass {
				case 0:
					p.add("roof", mansionOffset(base, rotation, 0, 3, 0), rotation, 0)
					if east {
						p.add("roof_front", mansionOffset(base, rotation, 6, 0, 0), rotation, 0)
					}
					if west {
						p.add("roof_front", mansionOffset(base, rotation, 0, 0, 7), (rotation+rotate180)&3, 0)
					}
					if north {
						p.add("roof_front", mansionOffset(base, rotation, -1, 0, 0), (rotation+rotateCounterClockwise90)&3, 0)
					}
					if south {
						p.add("roof_front", mansionOffset(base, rotation, 6, 0, 6), (rotation+rotateClockwise90)&3, 0)
					}
				case 1:
					if east {
						p.add("small_wall", mansionOffset(base, rotation, 7, 0, 0), rotation, 0)
					}
					if west {
						p.add("small_wall", mansionOffset(base, rotation, -1, 0, 6), (rotation+rotate180)&3, 0)
					}
					if north {
						p.add("small_wall", mansionOffset(base, rotation, 0, 0, -1), (rotation+rotateCounterClockwise90)&3, 0)
					}
					if south {
						p.add("small_wall", mansionOffset(base, rotation, 6, 0, 7), (rotation+rotateClockwise90)&3, 0)
					}
					if east && north {
						p.add("small_wall_corner", mansionOffset(base, rotation, 7, 0, -2), rotation, 0)
					}
					if east && south {
						p.add("small_wall_corner", mansionOffset(base, rotation, 8, 0, 7), (rotation+rotateClockwise90)&3, 0)
					}
					if west && north {
						p.add("small_wall_corner", mansionOffset(base, rotation, -2, 0, -1), (rotation+rotateCounterClockwise90)&3, 0)
					}
					if west && south {
						p.add("small_wall_corner", mansionOffset(base, rotation, -1, 0, 8), (rotation+rotate180)&3, 0)
					}
				case 2:
					if east {
						if south {
							p.add("roof_corner", mansionOffset(base, rotation, 6, 0, 6), rotation, 0)
						} else if floor.house(x+1, z+1) {
							p.add("roof_inner_corner", mansionOffset(base, rotation, 6, 0, 5), rotation, 0)
						}
						if north {
							p.add("roof_corner", mansionOffset(base, rotation, 6, 0, 0), (rotation+rotateCounterClockwise90)&3, 0)
						} else if floor.house(x+1, z-1) {
							p.add("roof_inner_corner", mansionOffset(base, rotation, 9, 0, -2), (rotation+rotateClockwise90)&3, 0)
						}
					}
					if west {
						if south {
							p.add("roof_corner", mansionOffset(base, rotation, 0, 0, 6), (rotation+rotateClockwise90)&3, 0)
						} else if floor.house(x-1, z+1) {
							p.add("roof_inner_corner", mansionOffset(base, rotation, -3, 0, 8), (rotation+rotateCounterClockwise90)&3, 0)
						}
						if north {
							p.add("roof_corner", mansionOffset(base, rotation, 0, 0, 0), (rotation+rotate180)&3, 0)
						} else if floor.house(x-1, z-1) {
							p.add("roof_inner_corner", mansionOffset(base, rotation, 0, 0, 1), (rotation+rotate180)&3, 0)
						}
					}
				}
			}
		}
	}
}
