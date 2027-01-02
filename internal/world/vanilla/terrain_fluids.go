//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"slices"
	"strconv"
)

// NoiseBasedChunkGenerator records the positions that need a postprocessing
// spread. Keep the positions in the base snapshot until decoration is finished.
func (c *GeneratedChunk) markTerrainFluid(x, y, z int) {
	c.terrainFluids = append(c.terrainFluids, uint32(c.index(x, y, z)))
}

// The official sweep sorts by section first, then traverses noise cells in
// x/z order, layers from top to bottom, and x/z within each layer.
func (c *GeneratedChunk) orderTerrainFluids(cellWidth int) {
	if len(c.terrainFluids) <= 1 {
		return
	}
	if cellWidth <= 0 {
		cellWidth = 4
	}
	if cellWidth == 4 {
		slices.SortFunc(c.terrainFluids, func(a, b uint32) int {
			ax, az, ay := int(a&15), int((a>>4)&15), int(a>>8)
			bx, bz, by := int(b&15), int((b>>4)&15), int(b>>8)
			ar := (ay>>4)<<12 | ((ax>>2)<<2|az>>2)<<8 | (15-(ay&15))<<4 | (ax&3)<<2 | (az & 3)
			br := (by>>4)<<12 | ((bx>>2)<<2|bz>>2)<<8 | (15-(by&15))<<4 | (bx&3)<<2 | (bz & 3)
			return ar - br
		})
		return
	}
	cellsPerSide := 16 / cellWidth
	cellArea := cellWidth * cellWidth
	stripStride := 16 * cellArea
	slices.SortFunc(c.terrainFluids, func(a, b uint32) int {
		ax, az, ay := int(a&15), int((a>>4)&15), int(a>>8)
		bx, bz, by := int(b&15), int((b>>4)&15), int(b>>8)
		ar := (ay>>4)*4096 + ((ax/cellWidth)*cellsPerSide+az/cellWidth)*stripStride +
			(15-ay%16)*cellArea + (ax%cellWidth)*cellWidth + az%cellWidth
		br := (by>>4)*4096 + ((bx/cellWidth)*cellsPerSide+bz/cellWidth)*stripStride +
			(15-by%16)*cellArea + (bx%cellWidth)*cellWidth + bz%cellWidth
		return ar - br
	})
}

var terrainFluidSides = [...][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

type terrainFluid struct {
	name       string
	dropOff    int
	slopeLimit int
}

// LevelChunk.postProcessGeneration calls FluidState.spread once at each
// marked position. Newly spread fluid does not get another immediate turn.
func (r *Router) postProcessTerrainFluids(chunk *GeneratedChunk) {
	if r == nil || chunk == nil {
		return
	}
	if !r.setting.AquifersEnabled && len(chunk.terrainFluids) == 0 {
		return
	}
	water := terrainFluid{name: "minecraft:water", dropOff: 1, slopeLimit: 4}
	lava := terrainFluid{name: "minecraft:lava", dropOff: 2, slopeLimit: 2}
	if r.setting.Name == "minecraft:nether" {
		lava.dropOff, lava.slopeLimit = 1, 4
	}
	// Reconstruct the side writes from static neighbor snapshots. The overlay
	// keeps them visible to later reads without mutating cached neighbors.
	world := &featureWorld{router: r, source: chunk, overlay: make(map[biomeKey]uint16)}
	world.chunks[1][1] = chunk
	spread := func(x, y, z int) {
		state := world.BlockAt(x, y, z)
		switch {
		case state.IsWater():
			water.spread(world, x, y, z)
		case state.IsLava():
			lava.spread(world, x, y, z)
		}
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if dx != 0 && dz != 0 {
				continue
			}
			if dx == 0 && dz == 0 {
				for _, index := range chunk.terrainFluids {
					spread(chunk.MinX+int(index&15), chunk.MinY+int(index>>8), chunk.MinZ+int((index>>4)&15))
				}
				continue
			}
			minX, minZ := chunk.MinX+dx*16, chunk.MinZ+dz*16
			neighbor, ok := world.chunkAt(minX, minZ).(*baseChunk)
			if !ok || neighbor == nil {
				continue
			}
			for _, index := range neighbor.terrainFluids {
				x, z := minX+int(index&15), minZ+int((index>>4)&15)
				if chunk.InRange(x-dx, chunk.MinY, z-dz) {
					spread(x, neighbor.minY+int(index>>8), z)
				}
			}
		}
	}
	chunk.terrainFluids = nil
}

var terrainFluidLevelStrings = [16]string{
	"0", "1", "2", "3", "4", "5", "6", "7",
	"8", "9", "10", "11", "12", "13", "14", "15",
}

func parseFluidLevel(s string) int {
	if len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
		return int(s[0] - '0')
	}
	if len(s) == 2 && s[0] >= '1' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9' {
		return int(s[0]-'0')*10 + int(s[1]-'0')
	}
	if len(s) == 0 {
		return 0
	}
	level, _ := strconv.Atoi(s)
	return level
}

func fluidLevelString(level int) string {
	if level >= 0 && level < len(terrainFluidLevelStrings) {
		return terrainFluidLevelStrings[level]
	}
	return strconv.Itoa(level)
}

func (f terrainFluid) level(state SurfaceBlock) (int, bool) {
	if state.Name == f.name {
		return parseFluidLevel(state.Properties["level"]), true
	}
	return 0, f.name == "minecraft:water" && state.Properties["waterlogged"] == "true"
}

func (f terrainFluid) canReceive(c *featureWorld, x, y, z int) bool {
	if !c.InRange(x, y, z) {
		return false
	}
	state := c.BlockAt(x, y, z)
	if level, ok := f.level(state); ok {
		return level != 0
	}
	return state.IsAir()
}

func (f terrainFluid) isHole(c *featureWorld, x, y, z int) bool {
	if !c.InRange(x, y-1, z) {
		return false
	}
	below := c.BlockAt(x, y-1, z)
	_, sameFluid := f.level(below)
	return below.IsAir() || sameFluid
}

func (f terrainFluid) slope(c *featureWorld, x, y, z, depth, back int) int {
	best := 1000
	for dir, d := range terrainFluidSides {
		if dir == back {
			continue
		}
		nx, nz := x+d[0], z+d[1]
		if !f.canReceive(c, nx, y, nz) {
			continue
		}
		if f.isHole(c, nx, y, nz) {
			return depth
		}
		limit := f.slopeLimit
		if limit > 16 {
			limit = 16
		}
		if depth < limit {
			best = min(best, f.slope(c, nx, y, nz, depth+1, (dir+2)&3))
		}
	}
	return best
}

func (f terrainFluid) place(c *featureWorld, x, y, z, level int) {
	c.SetBlock(x, y, z, SurfaceBlock{Name: f.name, Properties: map[string]string{"level": fluidLevelString(level)}})
}

func (f terrainFluid) neighbors(c *featureWorld, x, y, z int) (sources, amount int) {
	for _, d := range terrainFluidSides {
		if level, ok := f.level(c.BlockAt(x+d[0], y, z+d[1])); ok {
			if level < 0 {
				level = 0
			}
			if level == 0 {
				sources++
			}
			amount = max(amount, 8-level%8)
		}
	}
	return sources, amount
}

func (f terrainFluid) incomingLevel(c *featureWorld, x, y, z int) int {
	sources, amount := f.neighbors(c, x, y, z)
	if f.name == "minecraft:water" && sources >= 2 {
		below := c.BlockAt(x, y-1, z)
		level, water := f.level(below)
		if water && level == 0 || surfaceBlockFullCollision(below) {
			return 0
		}
	}
	if _, ok := f.level(c.BlockAt(x, y+1, z)); ok {
		return 8
	}
	if amount <= f.dropOff {
		return -1
	}
	return 8 - amount + f.dropOff
}

func (f terrainFluid) spread(c *featureWorld, x, y, z int) {
	level, _ := f.level(c.BlockAt(x, y, z))
	if f.canReceive(c, x, y-1, z) {
		incoming := f.incomingLevel(c, x, y-1, z)
		f.place(c, x, y-1, z, incoming)
		sources, _ := f.neighbors(c, x, y, z)
		if sources < 3 {
			return
		}
	} else if level != 0 && f.isHole(c, x, y, z) {
		return
	}
	if level < 8 && level+f.dropOff >= 8 {
		return
	}
	best := 1000
	levels := [4]int{-1, -1, -1, -1}
	for dir, d := range terrainFluidSides {
		nx, nz := x+d[0], z+d[1]
		if !f.canReceive(c, nx, y, nz) {
			continue
		}
		incoming := f.incomingLevel(c, nx, y, nz)
		if incoming < 0 {
			continue
		}
		score := 0
		if !f.isHole(c, nx, y, nz) {
			score = f.slope(c, nx, y, nz, 1, (dir+2)&3)
		}
		if score < best {
			best = score
			levels = [4]int{-1, -1, -1, -1}
		}
		if score == best {
			levels[dir] = incoming
		}
	}
	for dir, incoming := range levels {
		if incoming < 0 {
			continue
		}
		d := terrainFluidSides[dir]
		f.place(c, x+d[0], y, z+d[1], incoming)
	}
}
