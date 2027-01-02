//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"maps"
	"strconv"
	"strings"

	"gmcs/internal/registry"
)

// StructureTemplate.placeInWorld retains the liquid replaced by a template
// and resolves empty or flowing waterlogged blocks against adjacent sources.
func templateWaterSource(state SurfaceBlock) bool {
	return state.IsWater() && (state.Properties["level"] == "0" || state.Properties["level"] == "") || state.Properties["waterlogged"] == "true"
}

func updateTemplateWater(chunk *GeneratedChunk, world templateWorld, pending [][3]int, placedSources map[[3]int]bool) {
	if chunk == nil || world == nil {
		return
	}
	for len(pending) > 0 {
		remaining := pending[:0]
		for _, pos := range pending {
			x, y, z := pos[0], pos[1], pos[2]
			found := false
			for _, step := range [...][3]int{{0, 1, 0}, {0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}} {
				neighbor := [3]int{x + step[0], y + step[1], z + step[2]}
				if !placedSources[neighbor] && templateWaterSource(world.BlockAt(neighbor[0], neighbor[1], neighbor[2])) {
					found = true
					break
				}
			}
			if !found {
				remaining = append(remaining, pos)
				continue
			}
			state := chunk.BlockAt(x, y, z)
			state.Properties = maps.Clone(state.Properties)
			state.Properties["waterlogged"] = "true"
			chunk.SetBlock(x, y, z, state)
		}
		if len(remaining) == len(pending) {
			return
		}
		pending = remaining
	}
}

var templateHorizontalDirections = [...]string{"north", "east", "south", "west"}

func templateBlockHasTag(block SurfaceBlock, tag string) bool {
	id, ok := blockStateIDForPredicate(block)
	return ok && registry.BlockTagContains(tag, id)
}

// templateFaceCovers tests the requested rectangle on a collision face. Wall
// posts and arms use smaller samples on the underside of the block above.
func templateFaceCovers(state SurfaceBlock, direction int, minU, minV, maxU, maxV int) bool {
	if solidRenderBlock(state) {
		return true
	}
	id, ok := blockStateIDForPredicate(state)
	if !ok {
		return false
	}
	var mask [16]uint16
	for _, box := range registry.BlockStateShape(id) {
		u1, u2, v1, v2 := int(box.X1), int(box.X2), int(box.Y1), min(16, int(box.Y2))
		switch direction {
		case 0:
			if box.Z1 != 0 {
				continue
			}
		case 1:
			if box.X2 != 16 {
				continue
			}
			u1, u2 = int(box.Z1), int(box.Z2)
		case 2:
			if box.Z2 != 16 {
				continue
			}
		case 3:
			if box.X1 != 0 {
				continue
			}
			u1, u2 = int(box.Z1), int(box.Z2)
		case 4:
			if box.Y1 != 0 {
				continue
			}
			v1, v2 = int(box.Z1), int(box.Z2)
		}
		start, end := max(minU, u1), min(maxU, u2)
		if start >= end {
			continue
		}
		span := uint16((1<<end)-1) &^ uint16((1<<start)-1)
		for v := max(minV, v1); v < min(maxV, v2); v++ {
			mask[v] |= span
		}
	}
	want := uint16((1<<maxU)-1) &^ uint16((1<<minU)-1)
	for _, row := range mask[minV:maxV] {
		if row&want != want {
			return false
		}
	}
	return true
}

func templateDirectionalNeighbor(world templateWorld, x, y, z, dir int) SurfaceBlock {
	dx, dz := mansionDirection(dir).step()
	return world.BlockAt(x+dx, y, z+dz)
}

func templateFacing(facing string) int {
	switch facing {
	case "north":
		return 0
	case "east":
		return 1
	case "south":
		return 2
	case "west":
		return 3
	default:
		return -1
	}
}

func templateConnects(state, neighbor SurfaceBlock, dir int) bool {
	wall := strings.HasSuffix(state.Name, "_wall")
	fence := strings.HasSuffix(state.Name, "_fence")
	gate := strings.HasSuffix(neighbor.Name, "_fence_gate")
	pane := strings.HasSuffix(neighbor.Name, "_glass_pane") || neighbor.Name == "minecraft:glass_pane" || neighbor.Name == "minecraft:iron_bars"
	if gate && (wall || fence) && (templateFacing(neighbor.Properties["facing"])&1) == (dir&1) {
		return true
	}
	if wall && (strings.HasSuffix(neighbor.Name, "_wall") || pane) || !wall && !fence && pane {
		return true
	}
	if fence && strings.HasSuffix(neighbor.Name, "_fence") && (state.Name == "minecraft:nether_brick_fence") == (neighbor.Name == "minecraft:nether_brick_fence") {
		return true
	}
	// Block.isExceptionForConnection includes leaves, glass blocks, ice and barrier.
	if strings.HasSuffix(neighbor.Name, "_leaves") || strings.HasSuffix(neighbor.Name, "_glass") || neighbor.Name == "minecraft:glass" ||
		neighbor.Name == "minecraft:ice" || neighbor.Name == "minecraft:packed_ice" || neighbor.Name == "minecraft:barrier" {
		return false
	}
	return templateFaceCovers(neighbor, (dir+2)&3, 0, 0, 16, 16)
}

func templateStairShape(state SurfaceBlock, world templateWorld, x, y, z int) string {
	if world == nil {
		return "straight"
	}
	dir := templateFacing(state.Properties["facing"])
	if dir < 0 {
		return "straight"
	}
	for _, corner := range [...]struct {
		offset int
		name   string
	}{{0, "outer"}, {2, "inner"}} {
		other := templateDirectionalNeighbor(world, x, y, z, (dir+corner.offset)&3)
		facing := templateFacing(other.Properties["facing"])
		if !strings.HasSuffix(other.Name, "_stairs") || other.Properties["half"] != state.Properties["half"] || facing < 0 || (facing&1) == (dir&1) {
			continue
		}
		blocker := templateDirectionalNeighbor(world, x, y, z, (facing+corner.offset+2)&3)
		if strings.HasSuffix(blocker.Name, "_stairs") && blocker.Properties["facing"] == state.Properties["facing"] && blocker.Properties["half"] == state.Properties["half"] {
			continue
		}
		if facing == (dir+3)&3 {
			return corner.name + "_left"
		}
		return corner.name + "_right"
	}
	return "straight"
}

func refreshTemplateShape(chunk *GeneratedChunk, world templateWorld, x, y, z int) {
	if chunk == nil || world == nil || !chunk.InRange(x, y, z) {
		return
	}
	state := chunk.BlockAt(x, y, z)
	switch {
	case strings.HasSuffix(state.Name, "_wall"):
		above := world.BlockAt(x, y+1, z)
		connected, tall := [4]bool{}, [4]bool{}
		arms := [4][4]int{{7, 0, 9, 9}, {7, 7, 16, 9}, {7, 7, 9, 16}, {0, 7, 9, 9}}
		var desired [4]string
		changed := false
		for dir, name := range templateHorizontalDirections {
			connected[dir] = templateConnects(state, templateDirectionalNeighbor(world, x, y, z, dir), dir)
			arm := arms[dir]
			tall[dir] = connected[dir] && templateFaceCovers(above, 4, arm[0], arm[1], arm[2], arm[3])
			val := "none"
			if tall[dir] {
				val = "tall"
			} else if connected[dir] {
				val = "low"
			}
			desired[dir] = val
			if cur, ok := state.Properties[name]; !ok || cur != val {
				changed = true
			}
		}
		up := above.Properties["up"] == "true" && strings.HasSuffix(above.Name, "_wall") || !connected[0] && !connected[1] && !connected[2] && !connected[3] || connected[0] != connected[2] || connected[1] != connected[3]
		if !up && !(tall[0] && tall[2] || tall[1] && tall[3]) {
			up = templateBlockHasTag(above, "minecraft:wall_post_override") || templateFaceCovers(above, 4, 7, 7, 9, 9)
		}
		upStr := strconv.FormatBool(up)
		if cur, ok := state.Properties["up"]; !ok || cur != upStr {
			changed = true
		}
		if !changed {
			return
		}
		props := maps.Clone(state.Properties)
		if props == nil {
			props = make(map[string]string, 5)
		}
		for dir, name := range templateHorizontalDirections {
			props[name] = desired[dir]
		}
		props["up"] = upStr
		chunk.SetBlock(x, y, z, SurfaceBlock{Name: state.Name, Properties: props})
	case strings.HasSuffix(state.Name, "_fence"), strings.HasSuffix(state.Name, "_pane"), state.Name == "minecraft:iron_bars":
		var desired [4]string
		changed := false
		for dir, name := range templateHorizontalDirections {
			val := strconv.FormatBool(templateConnects(state, templateDirectionalNeighbor(world, x, y, z, dir), dir))
			desired[dir] = val
			if cur, ok := state.Properties[name]; !ok || cur != val {
				changed = true
			}
		}
		if !changed {
			return
		}
		props := maps.Clone(state.Properties)
		if props == nil {
			props = make(map[string]string, 4)
		}
		for dir, name := range templateHorizontalDirections {
			props[name] = desired[dir]
		}
		chunk.SetBlock(x, y, z, SurfaceBlock{Name: state.Name, Properties: props})
	case strings.HasSuffix(state.Name, "_stairs"):
		shape := templateStairShape(state, world, x, y, z)
		if cur, ok := state.Properties["shape"]; ok && cur == shape {
			return
		}
		props := maps.Clone(state.Properties)
		if props == nil {
			props = make(map[string]string, 1)
		}
		props["shape"] = shape
		chunk.SetBlock(x, y, z, SurfaceBlock{Name: state.Name, Properties: props})
	case state.Name == "minecraft:chest" && state.Properties["type"] != "single":
		dir := templateFacing(state.Properties["facing"])
		if dir < 0 {
			return
		}
		if state.Properties["type"] == "left" {
			dir = (dir + 1) & 3
		} else {
			dir = (dir + 3) & 3
		}
		if templateDirectionalNeighbor(world, x, y, z, dir).Name != state.Name {
			props := maps.Clone(state.Properties)
			props["type"] = "single"
			chunk.SetBlock(x, y, z, SurfaceBlock{Name: state.Name, Properties: props})
		}
	case state.Name == "minecraft:wheat" || state.Name == "minecraft:carrots" || state.Name == "minecraft:potatoes" || state.Name == "minecraft:beetroots":
		if world.BlockAt(x, y-1, z).Name != "minecraft:farmland" {
			chunk.SetBlock(x, y, z, airState)
		}
	}
}
