//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "strings"

// EndCityPieces assigns overlapping pieces in each recursive group a shared
// generation depth token. A group can only meet an existing group at its parent.
type endCityPiece struct {
	piece structurePiece
	group int32
}

type endCityLayout struct {
	runtime *structureRuntime
	random  *legacyRandom
	boxes   []jigsawRect
	ship    bool
	failed  bool
}

func (r *structureRuntime) buildEndCity(seed int64, originX, originZ int, router *Router) *structureStart {
	if r == nil {
		return nil
	}
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	rotation := templateRotation(random.nextIntBounded(4))
	pos := r.rotatedStructureHeight(originX, originZ, rotation, router)
	if pos[1] < 60 {
		return nil
	}
	var boxBuf [64]jigsawRect
	layout := endCityLayout{runtime: r, random: random, boxes: boxBuf[:0]}
	first, ok := r.pivotTemplatePiece("minecraft:end_city/base_floor", pos, rotation, 0, true)
	if !ok {
		return nil
	}
	var piecesBuf [48]endCityPiece
	pieces := piecesBuf[:0]
	pieces = append(pieces, endCityPiece{piece: first})
	layout.boxes = append(layout.boxes, jigsawPieceBox(first))
	top := layout.add(&pieces, pieces[0], "second_floor_1", [3]int{-1, 0, -1}, rotation, false)
	top = layout.add(&pieces, top, "third_floor_1", [3]int{-1, 4, -1}, rotation, false)
	top = layout.add(&pieces, top, "third_roof", [3]int{-1, 8, -1}, rotation, true)
	layout.recursive(&pieces, top, 1, [3]int{}, layout.tower)
	if layout.failed {
		return nil
	}
	start := &structureStart{pieces: make([]structurePiece, len(pieces))}
	for i, p := range pieces {
		start.pieces[i] = p.piece
		start.pieces[i].generationDepth = p.group
	}
	return start
}

func placeEndCityMarker(chunk *GeneratedChunk, data nbtCompound, x, y, z int, rotation templateRotation, random *legacyRandom) {
	if chunk == nil {
		return
	}
	mode, _ := nbtStringValue(data["mode"])
	if mode != "DATA" && mode != "data" {
		return
	}
	metadata, _ := nbtStringValue(data["metadata"])
	if strings.HasPrefix(metadata, "Chest") {
		if !chunk.InRange(x, y-1, z) {
			return
		}
		entity, ok := chunk.BlockEntityAt(x, y-1, z)
		if !ok {
			return
		}
		entity.LootTable = "minecraft:chests/end_city_treasure"
		if random != nil {
			initLootBlockEntity(&entity, newLegacyRandom(random.nextLong()))
		}
		chunk.SetBlockEntity(x, y-1, z, entity)
		return
	}
	if !chunk.InRange(x, y, z) {
		return
	}
	pos := [3]float64{float64(x) + 0.5, float64(y), float64(z) + 0.5}
	if strings.HasPrefix(metadata, "Sentry") {
		chunk.AddEntity(GeneratedEntity{Type: "minecraft:shulker", Pos: pos})
	} else if strings.HasPrefix(metadata, "Elytra") {
		chunk.AddEntity(GeneratedEntity{Type: "minecraft:item_frame", Pos: pos, Item: "minecraft:elytra", Facing: rotateDirection("south", rotation, false)})
	}
}

func (g *endCityLayout) add(pieces *[]endCityPiece, parent endCityPiece, name string, offset [3]int, rotation templateRotation, air bool) endCityPiece {
	dx, dz := rotateHorizontalOffset(offset[0], offset[2], parent.piece.rotation)
	pos := parent.piece.position
	pos = [3]int{pos[0] + dx, pos[1] + offset[1], pos[2] + dz}
	piece, ok := g.runtime.pivotTemplatePiece("minecraft:end_city/"+name, pos, rotation, 0, air)
	if !ok {
		g.failed = true
		return endCityPiece{}
	}
	entry := endCityPiece{piece: piece}
	*pieces = append(*pieces, entry)
	return entry
}

type endCityBranch func(*[]endCityPiece, endCityPiece, int, [3]int) bool

func (g *endCityLayout) recursive(pieces *[]endCityPiece, parent endCityPiece, depth int, offset [3]int, build endCityBranch) bool {
	if pieces == nil || depth > 8 || g.failed {
		return false
	}
	var nextBuf [8]endCityPiece
	next := nextBuf[:0]
	if !build(&next, parent, depth, offset) {
		return false
	}
	group := g.random.nextInt()
	existingSlice := *pieces
	for len(g.boxes) < len(existingSlice) {
		g.boxes = append(g.boxes, jigsawPieceBox(existingSlice[len(g.boxes)].piece))
	}
	existingBoxes := g.boxes[:len(existingSlice)]
	var nextBoxBuf [8]jigsawRect
	var nextBoxes []jigsawRect
	if len(next) <= len(nextBoxBuf) {
		nextBoxes = nextBoxBuf[:len(next)]
	} else {
		nextBoxes = make([]jigsawRect, len(next))
	}
	for i := range next {
		next[i].group = group
		box := jigsawPieceBox(next[i].piece)
		nextBoxes[i] = box
		for j := range existingBoxes {
			if !structureBoxesOverlap(box, existingBoxes[j]) {
				continue
			}
			if existingSlice[j].group != parent.group {
				return false
			}
			break
		}
	}
	*pieces = append(*pieces, next...)
	g.boxes = append(g.boxes, nextBoxes...)
	return true
}

func structureBoxesOverlap(a, b jigsawRect) bool {
	return a.minX <= b.maxX && b.minX <= a.maxX && a.minY <= b.maxY && b.minY <= a.maxY && a.minZ <= b.maxZ && b.minZ <= a.maxZ
}

func (g *endCityLayout) house(pieces *[]endCityPiece, parent endCityPiece, depth int, offset [3]int) bool {
	rot := parent.piece.rotation
	top := g.add(pieces, parent, "base_floor", offset, rot, true)
	switch g.random.nextIntBounded(3) {
	case 0:
		g.add(pieces, top, "base_roof", [3]int{-1, 4, -1}, rot, true)
	case 1:
		top = g.add(pieces, top, "second_floor_2", [3]int{-1, 0, -1}, rot, false)
		top = g.add(pieces, top, "second_roof", [3]int{-1, 8, -1}, rot, false)
		g.recursive(pieces, top, depth+1, [3]int{}, g.tower)
	case 2:
		top = g.add(pieces, top, "second_floor_2", [3]int{-1, 0, -1}, rot, false)
		top = g.add(pieces, top, "third_floor_2", [3]int{-1, 4, -1}, rot, false)
		top = g.add(pieces, top, "third_roof", [3]int{-1, 8, -1}, rot, true)
		g.recursive(pieces, top, depth+1, [3]int{}, g.tower)
	}
	return true
}

func (g *endCityLayout) tower(pieces *[]endCityPiece, parent endCityPiece, depth int, _ [3]int) bool {
	rot := parent.piece.rotation
	top := g.add(pieces, parent, "tower_base", [3]int{3 + g.random.nextIntBounded(2), -3, 3 + g.random.nextIntBounded(2)}, rot, true)
	top = g.add(pieces, top, "tower_piece", [3]int{0, 7, 0}, rot, true)
	var branch endCityPiece
	if g.random.nextIntBounded(3) == 0 {
		branch = top
	}
	height := 1 + g.random.nextIntBounded(3)
	for i := 0; i < height; i++ {
		top = g.add(pieces, top, "tower_piece", [3]int{0, 4, 0}, rot, true)
		if i < height-1 && g.random.nextBoolean() {
			branch = top
		}
	}
	if branch.piece.template != nil {
		g.bridges(pieces, branch, depth, [4][3]int{{1, -1, 0}, {6, -1, 1}, {0, -1, 5}, {5, -1, 6}})
	} else if depth != 7 {
		return g.recursive(pieces, top, depth+1, [3]int{}, g.fatTower)
	}
	g.add(pieces, top, "tower_top", [3]int{-1, 4, -1}, rot, true)
	return true
}

func (g *endCityLayout) bridges(pieces *[]endCityPiece, parent endCityPiece, depth int, offsets [4][3]int) {
	rotations := [4]templateRotation{rotateNone, rotateClockwise90, rotateCounterClockwise90, rotate180}
	for i, offset := range offsets {
		if !g.random.nextBoolean() {
			continue
		}
		end := g.add(pieces, parent, "bridge_end", offset, (parent.piece.rotation+rotations[i])&3, true)
		g.recursive(pieces, end, depth+1, [3]int{}, g.bridge)
	}
}

func (g *endCityLayout) bridge(pieces *[]endCityPiece, parent endCityPiece, depth int, _ [3]int) bool {
	rot := parent.piece.rotation
	length := 1 + g.random.nextIntBounded(4)
	end := g.add(pieces, parent, "bridge_piece", [3]int{0, 0, -4}, rot, true)
	if g.failed {
		return false
	}
	(*pieces)[len(*pieces)-1].group = -1
	dy := 0
	for i := 0; i < length; i++ {
		if g.random.nextBoolean() {
			end = g.add(pieces, end, "bridge_piece", [3]int{0, dy, -4}, rot, true)
			dy = 0
		} else if g.random.nextBoolean() {
			end = g.add(pieces, end, "bridge_steep_stairs", [3]int{0, dy, -4}, rot, true)
			dy = 4
		} else {
			end = g.add(pieces, end, "bridge_gentle_stairs", [3]int{0, dy, -8}, rot, true)
			dy = 4
		}
	}
	if g.ship || g.random.nextIntBounded(10-depth) != 0 {
		if !g.recursive(pieces, end, depth+1, [3]int{-3, dy + 1, -11}, g.house) {
			return false
		}
	} else {
		g.add(pieces, end, "ship", [3]int{-8 + g.random.nextIntBounded(8), dy, -70 + g.random.nextIntBounded(10)}, rot, true)
		g.ship = true
	}
	g.add(pieces, end, "bridge_end", [3]int{4, dy, 0}, (rot+rotate180)&3, true)
	if g.failed {
		return false
	}
	(*pieces)[len(*pieces)-1].group = -1
	return true
}

func (g *endCityLayout) fatTower(pieces *[]endCityPiece, parent endCityPiece, depth int, _ [3]int) bool {
	rot := parent.piece.rotation
	top := g.add(pieces, parent, "fat_tower_base", [3]int{-3, 4, -3}, rot, true)
	top = g.add(pieces, top, "fat_tower_middle", [3]int{0, 4, 0}, rot, true)
	for i := 0; i < 2 && g.random.nextIntBounded(3) != 0; i++ {
		top = g.add(pieces, top, "fat_tower_middle", [3]int{0, 8, 0}, rot, true)
		g.bridges(pieces, top, depth, [4][3]int{{4, -1, 0}, {12, -1, 4}, {0, -1, 8}, {8, -1, 12}})
	}
	g.add(pieces, top, "fat_tower_top", [3]int{-2, 8, -2}, rot, true)
	return true
}
