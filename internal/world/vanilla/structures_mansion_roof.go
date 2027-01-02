//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

type r2002MansionRoofCell struct {
	base  [3]int
	flags uint8
}

const (
	r2002RoofEast uint8 = 1 << iota
	r2002RoofWest
	r2002RoofNorth
	r2002RoofSouth
	r2002RoofCovered
	r2002RoofSE
	r2002RoofNE
	r2002RoofSW
)

func (p *mansionPlacer) roofs(pos [3]int, rotation templateRotation, floor, upper *mansionGrid) {
	// Precompute active house cells and exact piece count once so the three
	// ordered passes avoid redundant grid/offset work and repeated slice growth.
	var cells [121]r2002MansionRoofCell
	var diagNW [121]bool
	cellCount := 0
	totalPieces := 0
	for z := 0; z < 11; z++ {
		for x := 0; x < 11; x++ {
			if !floor.house(x, z) {
				continue
			}
			covered := upper != nil && upper.house(x, z)
			var flags uint8
			if covered {
				flags |= r2002RoofCovered
			}
			east := !floor.house(x+1, z)
			west := !floor.house(x-1, z)
			north := !floor.house(x, z-1)
			south := !floor.house(x, z+1)
			if east {
				flags |= r2002RoofEast
			}
			if west {
				flags |= r2002RoofWest
			}
			if north {
				flags |= r2002RoofNorth
			}
			if south {
				flags |= r2002RoofSouth
			}
			if covered {
				if east {
					totalPieces++
				}
				if west {
					totalPieces++
				}
				if north {
					totalPieces++
				}
				if south {
					totalPieces++
				}
				if east && north {
					totalPieces++
				}
				if east && south {
					totalPieces++
				}
				if west && north {
					totalPieces++
				}
				if west && south {
					totalPieces++
				}
			} else {
				// pass 0: roof + roof_front
				totalPieces++
				if east {
					totalPieces++
				}
				if west {
					totalPieces++
				}
				if north {
					totalPieces++
				}
				if south {
					totalPieces++
				}
				// pass 2: corners / inner corners
				if east {
					if south {
						totalPieces++
					} else if floor.house(x+1, z+1) {
						flags |= r2002RoofSE
						totalPieces++
					}
					if north {
						totalPieces++
					} else if floor.house(x+1, z-1) {
						flags |= r2002RoofNE
						totalPieces++
					}
				}
				if west {
					if south {
						totalPieces++
					} else if floor.house(x-1, z+1) {
						flags |= r2002RoofSW
						totalPieces++
					}
					if north {
						totalPieces++
					} else if floor.house(x-1, z-1) {
						diagNW[cellCount] = true
						totalPieces++
					}
				}
			}
			cells[cellCount] = r2002MansionRoofCell{
				base:  mansionOffset(pos, rotation, (x-8)*8, 0, 8+(z-5)*8),
				flags: flags,
			}
			cellCount++
		}
	}
	if totalPieces == 0 {
		return
	}
	if need := len(p.start.pieces) + totalPieces; cap(p.start.pieces) < need {
		grown := make([]structurePiece, len(p.start.pieces), need)
		copy(grown, p.start.pieces)
		p.start.pieces = grown
	}

	rot90 := (rotation + rotateClockwise90) & 3
	rot180 := (rotation + rotate180) & 3
	rot270 := (rotation + rotateCounterClockwise90) & 3

	// Each pass appends its full set before the next pass. The roof trim
	// overlaps the panels and the outer corner pieces in template order.
	for i := 0; i < cellCount; i++ {
		f := cells[i].flags
		if f&r2002RoofCovered != 0 {
			continue
		}
		base := cells[i].base
		p.add("roof", mansionOffset(base, rotation, 0, 3, 0), rotation, 0)
		if f&r2002RoofEast != 0 {
			p.add("roof_front", mansionOffset(base, rotation, 6, 0, 0), rotation, 0)
		}
		if f&r2002RoofWest != 0 {
			p.add("roof_front", mansionOffset(base, rotation, 0, 0, 7), rot180, 0)
		}
		if f&r2002RoofNorth != 0 {
			p.add("roof_front", mansionOffset(base, rotation, -1, 0, 0), rot270, 0)
		}
		if f&r2002RoofSouth != 0 {
			p.add("roof_front", mansionOffset(base, rotation, 6, 0, 6), rot90, 0)
		}
	}
	for i := 0; i < cellCount; i++ {
		f := cells[i].flags
		if f&r2002RoofCovered == 0 {
			continue
		}
		base := cells[i].base
		east := f&r2002RoofEast != 0
		west := f&r2002RoofWest != 0
		north := f&r2002RoofNorth != 0
		south := f&r2002RoofSouth != 0
		if east {
			p.add("small_wall", mansionOffset(base, rotation, 7, 0, 0), rotation, 0)
		}
		if west {
			p.add("small_wall", mansionOffset(base, rotation, -1, 0, 6), rot180, 0)
		}
		if north {
			p.add("small_wall", mansionOffset(base, rotation, 0, 0, -1), rot270, 0)
		}
		if south {
			p.add("small_wall", mansionOffset(base, rotation, 6, 0, 7), rot90, 0)
		}
		if east && north {
			p.add("small_wall_corner", mansionOffset(base, rotation, 7, 0, -2), rotation, 0)
		}
		if east && south {
			p.add("small_wall_corner", mansionOffset(base, rotation, 8, 0, 7), rot90, 0)
		}
		if west && north {
			p.add("small_wall_corner", mansionOffset(base, rotation, -2, 0, -1), rot270, 0)
		}
		if west && south {
			p.add("small_wall_corner", mansionOffset(base, rotation, -1, 0, 8), rot180, 0)
		}
	}
	for i := 0; i < cellCount; i++ {
		f := cells[i].flags
		if f&r2002RoofCovered != 0 {
			continue
		}
		base := cells[i].base
		if f&r2002RoofEast != 0 {
			if f&r2002RoofSouth != 0 {
				p.add("roof_corner", mansionOffset(base, rotation, 6, 0, 6), rotation, 0)
			} else if f&r2002RoofSE != 0 {
				p.add("roof_inner_corner", mansionOffset(base, rotation, 6, 0, 5), rotation, 0)
			}
			if f&r2002RoofNorth != 0 {
				p.add("roof_corner", mansionOffset(base, rotation, 6, 0, 0), rot270, 0)
			} else if f&r2002RoofNE != 0 {
				p.add("roof_inner_corner", mansionOffset(base, rotation, 9, 0, -2), rot90, 0)
			}
		}
		if f&r2002RoofWest != 0 {
			if f&r2002RoofSouth != 0 {
				p.add("roof_corner", mansionOffset(base, rotation, 0, 0, 6), rot90, 0)
			} else if f&r2002RoofSW != 0 {
				p.add("roof_inner_corner", mansionOffset(base, rotation, -3, 0, 8), rot270, 0)
			}
			if f&r2002RoofNorth != 0 {
				p.add("roof_corner", mansionOffset(base, rotation, 0, 0, 0), rot180, 0)
			} else if diagNW[i] {
				p.add("roof_inner_corner", mansionOffset(base, rotation, 0, 0, 1), rot180, 0)
			}
		}
	}
}
