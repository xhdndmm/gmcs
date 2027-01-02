//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"maps"
	"strings"
	"sync"
)

var (
	r1702MansionIDsOnce  sync.Once
	r1702MansionCobbleID uint16
	r1702MansionChestIDs [4]uint16
)

func r1702EnsureMansionIDs() {
	r1702MansionIDsOnce.Do(func() {
		r1702MansionCobbleID = internBlock(mansionCobblestoneState)
		dirs := [4]string{"north", "east", "south", "west"}
		for i, d := range dirs {
			r1702MansionChestIDs[i] = internBlock(SurfaceBlock{
				Name:       "minecraft:chest",
				Properties: map[string]string{"facing": d, "type": "single", "waterlogged": "false"},
			})
		}
	})
}

func r1702MansionChestID(facing string) (uint16, bool) {
	switch facing {
	case "north":
		return r1702MansionChestIDs[0], true
	case "east":
		return r1702MansionChestIDs[1], true
	case "south":
		return r1702MansionChestIDs[2], true
	case "west":
		return r1702MansionChestIDs[3], true
	default:
		return 0, false
	}
}

// The layout random is GenerationContext.random. Its rotation draw precedes the
// MansionGrid recursion, room assignment and MansionPiecePlacer template draws.
func (r *structureRuntime) buildWoodlandMansion(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	rotation := templateRotation(random.nextIntBounded(4))
	pos := r.rotatedStructureHeight(originX, originZ, rotation, router)
	if pos[1] < 60 {
		return nil
	}
	return r.assembleMansion(pos, rotation, random)
}

// Structure.getLowestYIn5by5BoxOffset7Blocks samples the first occupied
// WORLD_SURFACE_WG height at the four corners of the rotated square.
func (r *structureRuntime) rotatedStructureHeight(originX, originZ int, rotation templateRotation, router *Router) [3]int {
	x, z := originX*16+7, originZ*16+7
	dx, dz := 5, 5
	switch rotation {
	case rotateClockwise90:
		dx = -5
	case rotate180:
		dx, dz = -5, -5
	case rotateCounterClockwise90:
		dz = -5
	}
	y := min(
		min(r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z), r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z+dz)),
		min(r.projectStartHeight(router, "WORLD_SURFACE_WG", x+dx, z), r.projectStartHeight(router, "WORLD_SURFACE_WG", x+dx, z+dz)),
	) - 1 // ChunkGenerator.getFirstOccupiedHeight
	return [3]int{x, y, z}
}

type mansionPlacer struct {
	runtime *structureRuntime
	random  *legacyRandom
	start   structureStart
	failed  bool
}

func mansionRotate(pos [3]int, rotation templateRotation) [3]int {
	switch rotation {
	case rotateClockwise90:
		return [3]int{-pos[2], pos[1], pos[0]}
	case rotate180:
		return [3]int{-pos[0], pos[1], -pos[2]}
	case rotateCounterClockwise90:
		return [3]int{pos[2], pos[1], -pos[0]}
	}
	return pos
}

func mansionOffset(pos [3]int, rotation templateRotation, x, y, z int) [3]int {
	offset := mansionRotate([3]int{x, y, z}, rotation)
	return [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
}

// mirror is the vanilla Mirror ordinal (0 NONE, 1 LEFT_RIGHT, 2 FRONT_BACK).
// origin is the transformed minimum. position retains the vanilla template pivot.
func (p *mansionPlacer) add(name string, pos [3]int, rotation templateRotation, mirror int) {
	name = "minecraft:woodland_mansion/" + name
	piece, ok := p.runtime.pivotTemplatePiece(name, pos, rotation, mirror, true)
	if !ok {
		p.failed = true
		return
	}
	p.start.pieces = append(p.start.pieces, piece)
}

func (r *structureRuntime) pivotTemplatePiece(name string, pos [3]int, rotation templateRotation, mirror int, placeAir bool) (structurePiece, bool) {
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return structurePiece{}, false
	}
	corner := [3]int{template.Size[0] - 1, template.Size[1] - 1, template.Size[2] - 1}
	if mirror == 1 {
		corner[2] = -corner[2]
	}
	if mirror == 2 {
		corner[0] = -corner[0]
	}
	corner = mansionRotate(corner, rotation)
	origin := [3]int{pos[0] + min(0, corner[0]), pos[1], pos[2] + min(0, corner[2])}
	piece := makePiece(r, name, template, origin[0], origin[1], origin[2], rotation, mirror == 2, "", nil)
	piece.position = pos
	piece.mansionMirrorZ = mirror == 1
	piece.groundLevelDelta = 0
	piece.placeAir = placeAir
	return piece, true
}

var mansionCobblestoneState = SurfaceBlock{Name: "minecraft:cobblestone"}

// WoodlandMansionStructure.afterPlace fills down from the base where any
// piece covers a non-air block, stopping at the first dry solid block.
func placeMansionFoundation(chunk *GeneratedChunk, pieces []structurePiece, floorY int) {
	cMinX, cMinZ := chunk.MinX, chunk.MinZ
	cMaxX, cMaxZ := cMinX+15, cMinZ+15
	var footprint [256]bool
	anyCovered := false
	for _, piece := range pieces {
		box := jigsawPieceBox(piece)
		if floorY < box.minY || floorY > box.maxY {
			continue
		}
		startZ, endZ := max(cMinZ, box.minZ), min(cMaxZ, box.maxZ)
		startX, endX := max(cMinX, box.minX), min(cMaxX, box.maxX)
		if startZ > endZ || startX > endX {
			continue
		}
		anyCovered = true
		for z := startZ; z <= endZ; z++ {
			row := (z - cMinZ) * 16
			for x := startX; x <= endX; x++ {
				footprint[row+x-cMinX] = true
			}
		}
	}
	if !anyCovered {
		return
	}
	minY := chunk.MinY
	maxY := minY + chunk.Height - 1
	if floorY < minY || floorY > maxY {
		return
	}
	r1702EnsureMansionIDs()
	cobbleID := r1702MansionCobbleID
	entries := blockInternSnap.Load().entries
	noCapture := chunk.capture == nil && chunk.captureCompact == nil
	for lz := 0; lz < 16; lz++ {
		z := cMinZ + lz
		row := lz * 16
		for lx := 0; lx < 16; lx++ {
			if !footprint[row+lx] {
				continue
			}
			x := cMinX + lx
			if entries[chunk.blocks[chunk.index(x, floorY, z)]].isAir {
				continue
			}
			if noCapture {
				for y := floorY - 1; y > minY; y-- {
					entry := entries[chunk.blocks[chunk.index(x, y, z)]]
					if !entry.isAir && !entry.hasFluid {
						break
					}
					chunk.setBlockIDInRange(x, y, z, cobbleID)
				}
			} else {
				for y := floorY - 1; y > minY; y-- {
					entry := entries[chunk.blocks[chunk.index(x, y, z)]]
					if !entry.isAir && !entry.hasFluid {
						break
					}
					chunk.SetBlockID(x, y, z, cobbleID)
				}
			}
		}
	}
}

func mansionRotateDirection(name string, rotation templateRotation, mirrorX, mirrorZ bool) string {
	if mirrorZ && (name == "north" || name == "south") {
		name = oppositeDirection(name)
	}
	return rotateDirection(name, rotation, mirrorX)
}

var mansionHorizontalDirs = [4]string{"north", "east", "south", "west"}

func rotateMansionBlock(state SurfaceBlock, rotation templateRotation, mirrorX, mirrorZ bool) SurfaceBlock {
	if len(state.Properties) == 0 || rotation == rotateNone && !mirrorX && !mirrorZ {
		return state
	}
	src := state.Properties
	facing := src["facing"]
	needsAxis := (rotation == rotateClockwise90 || rotation == rotateCounterClockwise90) && (src["axis"] == "x" || src["axis"] == "z")
	needsHinge := (mirrorX || mirrorZ) && (src["hinge"] == "left" || src["hinge"] == "right")
	needsShape := false
	if strings.HasSuffix(state.Name, "_stairs") &&
		(mirrorZ && (facing == "north" || facing == "south") || mirrorX && (facing == "east" || facing == "west")) {
		switch src["shape"] {
		case "inner_left", "inner_right", "outer_left", "outer_right":
			needsShape = true
		}
	}
	hasHoriz := false
	for _, name := range mansionHorizontalDirs {
		if _, ok := src[name]; ok {
			hasHoriz = true
			break
		}
	}
	if facing == "" && !hasHoriz && !needsAxis && !needsHinge && !needsShape {
		return state
	}
	props := maps.Clone(src)
	if facing != "" {
		props["facing"] = mansionRotateDirection(facing, rotation, mirrorX, mirrorZ)
	}
	if hasHoriz {
		for _, name := range mansionHorizontalDirs {
			if value, ok := src[name]; ok {
				props[mansionRotateDirection(name, rotation, mirrorX, mirrorZ)] = value
			}
		}
	}
	if needsAxis {
		if props["axis"] == "x" {
			props["axis"] = "z"
		} else {
			props["axis"] = "x"
		}
	}
	if needsHinge {
		if props["hinge"] == "left" {
			props["hinge"] = "right"
		} else {
			props["hinge"] = "left"
		}
	}
	if needsShape {
		switch props["shape"] {
		case "inner_left":
			props["shape"] = "inner_right"
		case "inner_right":
			props["shape"] = "inner_left"
		case "outer_left":
			props["shape"] = "outer_right"
		case "outer_right":
			props["shape"] = "outer_left"
		}
	}
	return SurfaceBlock{Name: state.Name, Properties: props}
}

func placeMansionMarker(chunk *GeneratedChunk, data nbtCompound, x, y, z int, rotation templateRotation, random *legacyRandom) {
	if !chunk.InRange(x, y, z) {
		return
	}
	mode, _ := nbtStringValue(data["mode"])
	if mode != "DATA" && mode != "data" {
		return
	}
	metadata, _ := nbtStringValue(data["metadata"])
	if strings.HasPrefix(metadata, "Chest") {
		if blockEntryByID(chunk.BlockIDAt(x, y, z)).block.Name == "minecraft:chest" {
			return
		}
		facing := strings.ToLower(strings.TrimPrefix(metadata, "Chest"))
		if facing == "" {
			facing = "north"
		}
		rotFacing := rotateDirection(facing, rotation, false)
		r1702EnsureMansionIDs()
		if chestID, ok := r1702MansionChestID(rotFacing); ok {
			chunk.SetBlockID(x, y, z, chestID)
		} else {
			chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:chest", Properties: map[string]string{"facing": rotFacing, "type": "single", "waterlogged": "false"}})
		}
		const loot = "minecraft:chests/woodland_mansion"
		entity := GeneratedBlockEntity{Type: "minecraft:chest", LootTable: loot}
		if random != nil {
			lootSeed := random.nextLong()
			initLootBlockEntity(&entity, newLegacyRandom(lootSeed))
		}
		chunk.SetBlockEntity(x, y, z, entity)
		return
	}
	count := 1
	var kind string
	switch metadata {
	case "Mage":
		kind = "minecraft:evoker"
	case "Warrior":
		kind = "minecraft:vindicator"
	case "Group of Allays":
		kind = "minecraft:allay"
		if random != nil {
			count += random.nextIntBounded(3)
		}
	default:
		return
	}
	for i := 0; i < count; i++ {
		chunk.AddEntity(GeneratedEntity{Type: kind, Pos: [3]float64{float64(x), float64(y), float64(z)}})
	}
	chunk.SetBlockID(x, y, z, blockIDAir)
}

type mansionWall struct {
	pos      [3]int
	rotation templateRotation
	name     string
}

func (p *mansionPlacer) wall(w *mansionWall) {
	p.add(w.name, mansionOffset(w.pos, w.rotation, 7, 0, 0), w.rotation, 0)
	w.pos = mansionOffset(w.pos, w.rotation, 0, 0, 8)
}

func (p *mansionPlacer) outerCorner(w *mansionWall) {
	w.pos = mansionOffset(w.pos, w.rotation, 0, 0, -1)
	p.add("wall_corner", w.pos, w.rotation, 0)
	w.pos = mansionOffset(w.pos, w.rotation, 6, 0, -7)
	w.rotation = (w.rotation + rotateClockwise90) & 3
}

func (p *mansionPlacer) innerCorner(w *mansionWall) {
	w.pos = mansionOffset(w.pos, w.rotation, 8, 0, 6)
	w.rotation = (w.rotation + rotateCounterClockwise90) & 3
}

func (p *mansionPlacer) traverseWalls(w *mansionWall, grid *mansionGrid, direction mansionDirection, x, z, endX, endZ int) {
	initial := direction
	for {
		dx, dz := direction.step()
		rx, rz := direction.counterClockwise().step()
		switch {
		case !grid.house(x+dx, z+dz):
			p.outerCorner(w)
			direction = direction.clockwise()
			if x != endX || z != endZ || direction != initial {
				p.wall(w)
			}
		case grid.house(x+dx+rx, z+dz+rz):
			p.innerCorner(w)
			x += dx
			z += dz
			direction = direction.counterClockwise()
		default:
			x += dx
			z += dz
			if x != endX || z != endZ || direction != initial {
				p.wall(w)
			}
		}
		if x == endX && z == endZ && direction == initial {
			return
		}
	}
}

func (r *structureRuntime) assembleMansion(pos [3]int, rotation templateRotation, random *legacyRandom) *structureStart {
	layout := newMansionLayout(random)
	p := mansionPlacer{runtime: r, random: random}
	p.start.pieces = make([]structurePiece, 0, 256)
	ground := mansionWall{pos: pos, rotation: rotation, name: "wall_flat"}
	p.add("entrance", mansionOffset(ground.pos, ground.rotation, -9, 0, 0), ground.rotation, 0)
	ground.pos = mansionOffset(ground.pos, ground.rotation, 0, 0, 16)
	upper := mansionWall{pos: mansionOffset(ground.pos, rotation, 0, 8, 0), rotation: rotation, name: "wall_window"}
	p.traverseWalls(&ground, &layout.base, mansionSouth, 8, 5, 8, 4)
	p.traverseWalls(&upper, &layout.base, mansionSouth, 8, 5, 8, 4)
	third := mansionWall{pos: mansionOffset(ground.pos, rotation, 0, 19, 0), rotation: rotation, name: "wall_window"}
	found := false
	for z := 0; z < 11 && !found; z++ {
		for x := 10; x >= 0 && !found; x-- {
			if !layout.third.house(x, z) {
				continue
			}
			third.pos = mansionOffset(third.pos, rotation, (x-8)*8, 0, 8+(z-5)*8)
			p.wall(&third)
			p.traverseWalls(&third, &layout.third, mansionSouth, x, z, x, z)
			found = true
		}
	}
	p.roofs(mansionOffset(pos, rotation, 0, 16, 0), rotation, &layout.base, &layout.third)
	p.roofs(mansionOffset(pos, rotation, 0, 27, 0), rotation, &layout.third, nil)
	cardinalDirs := [4]mansionDirection{mansionNorth, mansionEast, mansionSouth, mansionWest}
	for floor := 0; floor < 3; floor++ {
		floorY := 8 * floor
		if floor == 2 {
			floorY += 3
		}
		floorPos := mansionOffset(pos, rotation, 0, floorY, 0)
		grid := &layout.base
		if floor == 2 {
			grid = &layout.third
		}
		rooms := &layout.rooms[floor]
		southCarpet, westCarpet := "carpet_south_2", "carpet_west_2"
		wall, door := "indoors_wall_2", "indoors_door_2"
		if floor == 0 {
			southCarpet, westCarpet = "carpet_south_1", "carpet_west_1"
			wall, door = "indoors_wall_1", "indoors_door_1"
		}
		for z := 0; z < 11; z++ {
			for x := 0; x < 11; x++ {
				if grid.get(x, z) != 1 {
					continue
				}
				at := mansionOffset(floorPos, rotation, (x-8)*8, 0, 8+(z-5)*8)
				p.add("corridor_floor", at, rotation, 0)
				if grid.get(x, z-1) == 1 || rooms.get(x, z-1)&mansionCorridor != 0 {
					p.add("carpet_north", mansionOffset(at, rotation, 1, 1, 0), rotation, 0)
				}
				if grid.get(x+1, z) == 1 || rooms.get(x+1, z)&mansionCorridor != 0 {
					p.add("carpet_east", mansionOffset(at, rotation, 5, 1, 1), rotation, 0)
				}
				if grid.get(x, z+1) == 1 || rooms.get(x, z+1)&mansionCorridor != 0 {
					p.add(southCarpet, mansionOffset(at, rotation, -1, 0, 5), rotation, 0)
				}
				if grid.get(x-1, z) == 1 || rooms.get(x-1, z)&mansionCorridor != 0 {
					p.add(westCarpet, mansionOffset(at, rotation, -1, 0, -1), rotation, 0)
				}
			}
		}
		for z := 0; z < 11; z++ {
			for x := 0; x < 11; x++ {
				stairLanding := floor == 2 && grid.get(x, z) == 3
				if grid.get(x, z) != 2 && !stairLanding {
					continue
				}
				value := rooms.get(x, z)
				shape, id := value&0xf0000, value&0xffff
				stairLanding = stairLanding && value&mansionCorridor != 0
				var exitsBuf [4]mansionDirection
				exits := exitsBuf[:0]
				if value&mansionRoomEntrance != 0 {
					for _, d := range cardinalDirs {
						dx, dz := d.step()
						if grid.get(x+dx, z+dz) == 1 {
							exits = append(exits, d)
						}
					}
				}
				entrance := mansionNoDirection
				if len(exits) > 0 {
					entrance = exits[random.nextIntBounded(len(exits))]
				} else if value&mansionRoomOrigin != 0 {
					entrance = mansionUp
				}
				at := mansionOffset(floorPos, rotation, -1+(x-8)*8, 0, 8+(z-5)*8)
				if grid.house(x-1, z) && !layout.sameRoom(x-1, z, floor, id) {
					name := wall
					if entrance == mansionWest {
						name = door
					}
					p.add(name, at, rotation, 0)
				}
				if grid.get(x+1, z) == 1 && !stairLanding {
					name := wall
					if entrance == mansionEast {
						name = door
					}
					p.add(name, mansionOffset(at, rotation, 8, 0, 0), rotation, 0)
				}
				if grid.house(x, z+1) && !layout.sameRoom(x, z+1, floor, id) {
					name := wall
					if entrance == mansionSouth {
						name = door
					}
					p.add(name, mansionOffset(at, rotation, 7, 0, 7), (rotation+1)&3, 0)
				}
				if grid.get(x, z-1) == 1 && !stairLanding {
					name := wall
					if entrance == mansionNorth {
						name = door
					}
					p.add(name, mansionOffset(at, rotation, 7, 0, -1), (rotation+1)&3, 0)
				}
				switch {
				case shape == mansionRoom1x1:
					p.room1x1(at, rotation, entrance, floor)
				case shape == mansionRoom1x2 && entrance != mansionNoDirection:
					p.room1x2(at, rotation, layout.roomDirection(x, z, floor, id), entrance, floor, value&mansionRoomStairs != 0)
				case shape == mansionRoom2x2 && entrance != mansionNoDirection && entrance != mansionUp:
					extension := entrance.clockwise()
					dx, dz := extension.step()
					if !layout.sameRoom(x+dx, z+dz, floor, id) {
						extension = extension.opposite()
					}
					p.room2x2(at, rotation, extension, entrance, floor)
				case shape == mansionRoom2x2 && entrance == mansionUp:
					p.add("2x2_s1", mansionOffset(at, rotation, 1, 0, 0), rotation, 0)
				}
			}
		}
	}
	if p.failed {
		return nil
	}
	return &p.start
}

var (
	mansionRoom1x1A  = [5]string{"1x1_a1", "1x1_a2", "1x1_a3", "1x1_a4", "1x1_a5"}
	mansionRoom1x1AS = [4]string{"1x1_as1", "1x1_as2", "1x1_as3", "1x1_as4"}
	mansionRoom1x2A  = [9]string{"1x2_a1", "1x2_a2", "1x2_a3", "1x2_a4", "1x2_a5", "1x2_a6", "1x2_a7", "1x2_a8", "1x2_a9"}
	mansionRoom1x2B  = [5]string{"1x2_b1", "1x2_b2", "1x2_b3", "1x2_b4", "1x2_b5"}
	mansionRoom1x2S  = [2]string{"1x2_s1", "1x2_s2"}
	mansionRoom2x2A  = [4]string{"2x2_a1", "2x2_a2", "2x2_a3", "2x2_a4"}
	mansionRoom1x1B  = [5]string{"1x1_b1", "1x1_b2", "1x1_b3", "1x1_b4", "1x1_b5"}
	mansionRoom1x2C  = [4]string{"1x2_c1", "1x2_c2", "1x2_c3", "1x2_c4"}
	mansionRoom1x2D  = [5]string{"1x2_d1", "1x2_d2", "1x2_d3", "1x2_d4", "1x2_d5"}
	mansionRoom1x2SE = [1]string{"1x2_se1"}
	mansionRoom2x2B  = [5]string{"2x2_b1", "2x2_b2", "2x2_b3", "2x2_b4", "2x2_b5"}
)

func (p *mansionPlacer) roomName(floor, kind int, stairs bool) string {
	// Calls with a single alternative still consume nextInt(1), as in the
	// official SecondFloorRoomCollection.get1x2Secret.
	var choices []string
	if floor == 0 {
		switch kind {
		case 0:
			choices = mansionRoom1x1A[:]
		case 1:
			choices = mansionRoom1x1AS[:]
		case 2:
			choices = mansionRoom1x2A[:]
		case 3:
			choices = mansionRoom1x2B[:]
		case 4:
			choices = mansionRoom1x2S[:]
		case 5:
			choices = mansionRoom2x2A[:]
		}
	} else {
		switch kind {
		case 0:
			choices = mansionRoom1x1B[:]
		case 1:
			choices = mansionRoom1x1AS[:]
		case 2:
			if stairs {
				return "1x2_c_stairs"
			}
			choices = mansionRoom1x2C[:]
		case 3:
			if stairs {
				return "1x2_d_stairs"
			}
			choices = mansionRoom1x2D[:]
		case 4:
			choices = mansionRoom1x2SE[:]
		case 5:
			choices = mansionRoom2x2B[:]
		}
	}
	return choices[p.random.nextIntBounded(len(choices))]
}

func (p *mansionPlacer) room1x1(at [3]int, rotation templateRotation, entrance mansionDirection, floor int) {
	local := rotateNone
	// get1x1 is drawn even when a secret room subsequently replaces its name.
	name := p.roomName(floor, 0, false)
	switch entrance {
	case mansionNorth:
		local = rotateCounterClockwise90
	case mansionWest:
		local = rotate180
	case mansionSouth:
		local = rotateClockwise90
	case mansionEast:
	default:
		name = p.roomName(floor, 1, false)
	}
	offset := [3]int{1, 0, 0}
	switch local {
	case rotateClockwise90:
		offset[0] += 6
	case rotate180:
		offset[0] += 6
		offset[2] += 6
	case rotateCounterClockwise90:
		offset[2] += 6
	}
	offset = mansionRotate(offset, rotation)
	p.add(name, [3]int{at[0] + offset[0], at[1], at[2] + offset[2]}, (rotation+local)&3, 0)
}

func (p *mansionPlacer) room1x2(at [3]int, rotation templateRotation, extension, entrance mansionDirection, floor int, stairs bool) {
	type placement struct {
		x, z         int
		rotation     templateRotation
		mirror, kind int
	}
	var choice placement
	switch {
	case entrance == mansionEast && extension == mansionSouth:
		choice = placement{1, 0, 0, 0, 2}
	case entrance == mansionEast && extension == mansionNorth:
		choice = placement{1, 6, 0, 1, 2}
	case entrance == mansionWest && extension == mansionNorth:
		choice = placement{7, 6, 2, 0, 2}
	case entrance == mansionWest && extension == mansionSouth:
		choice = placement{7, 0, 0, 2, 2}
	case entrance == mansionSouth && extension == mansionEast:
		choice = placement{1, 0, 1, 1, 2}
	case entrance == mansionSouth && extension == mansionWest:
		choice = placement{7, 0, 1, 0, 2}
	case entrance == mansionNorth && extension == mansionWest:
		choice = placement{7, 6, 1, 2, 2}
	case entrance == mansionNorth && extension == mansionEast:
		choice = placement{1, 6, 3, 0, 2}
	case entrance == mansionSouth && extension == mansionNorth:
		choice = placement{1, -8, 0, 0, 3}
	case entrance == mansionNorth && extension == mansionSouth:
		choice = placement{7, 14, 2, 0, 3}
	case entrance == mansionWest && extension == mansionEast:
		choice = placement{15, 0, 1, 0, 3}
	case entrance == mansionEast && extension == mansionWest:
		choice = placement{-7, 6, 3, 0, 3}
	case entrance == mansionUp && extension == mansionEast:
		choice = placement{15, 0, 1, 0, 4}
	case entrance == mansionUp && extension == mansionSouth:
		choice = placement{1, 0, 0, 0, 4}
	default:
		return
	}
	p.add(p.roomName(floor, choice.kind, stairs), mansionOffset(at, rotation, choice.x, 0, choice.z), (rotation+choice.rotation)&3, choice.mirror)
}

func (p *mansionPlacer) room2x2(at [3]int, rotation templateRotation, extension, entrance mansionDirection, floor int) {
	x, z, mirror := 0, 0, 0
	local := rotateNone
	switch {
	case entrance == mansionEast && extension == mansionSouth:
		x = -7
	case entrance == mansionEast && extension == mansionNorth:
		x, z, mirror = -7, 6, 1
	case entrance == mansionNorth && extension == mansionEast:
		x, z, local = 1, 14, 3
	case entrance == mansionNorth && extension == mansionWest:
		x, z, local, mirror = 7, 14, 3, 1
	case entrance == mansionSouth && extension == mansionWest:
		x, z, local = 7, -8, 1
	case entrance == mansionSouth && extension == mansionEast:
		x, z, local, mirror = 1, -8, 1, 1
	case entrance == mansionWest && extension == mansionNorth:
		x, z, local = 15, 6, 2
	case entrance == mansionWest && extension == mansionSouth:
		x, mirror = 15, 2
	}
	p.add(p.roomName(floor, 5, false), mansionOffset(at, rotation, x, 0, z), (rotation+local)&3, mirror)
}
