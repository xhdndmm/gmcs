//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"gmcs/internal/registry"
)

func sortFeaturePositionsByY(positions []featurePosition) {
	sort.SliceStable(positions, func(i, j int) bool {
		return positions[i].y < positions[j].y
	})
}

// treeViewBlockAt 在树/装饰器执行时优先通过 featureWorld 读取 3×3
// 邻域（原版 WorldGenRegion），没有 world 的单元测试回退到中心区块。
// 中心区块内的写入直接落在 chunk 上，装饰器通过 featureWorld 读取越界位置。
func treeViewBlockAt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) SurfaceBlock {
	if world != nil && !chunk.InRange(x, y, z) {
		return world.BlockAt(x, y, z)
	}
	return chunk.BlockAt(x, y, z)
}

func treeViewInRange(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	if world != nil {
		return world.InRange(x, y, z)
	}
	return chunk.InRange(x, y, z)
}

// setTreeBlock 让本次写入对后续树冠和装饰器可见，并保留区块合并所需的写入记录。
func setTreeBlock(chunk *GeneratedChunk, world *featureWorld, x, y, z int, block SurfaceBlock) {
	if world != nil {
		world.SetBlock(x, y, z, block)
		return
	}
	chunk.SetBlock(x, y, z, block)
}

func (r *Router) applyTreeDecorators(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height int, leaves []featurePosition) {
	for _, decorator := range configuration.decorators {
		switch decorator.kind {
		case "minecraft:trunk_vine":
			for trunkY := y; trunkY < y+height; trunkY++ {
				for _, direction := range [][3]int{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
					if random.nextIntBounded(3) == 0 {
						continue
					}
					px, pz := x+direction[0], z+direction[2]
					if treeViewInRange(chunk, world, px, trunkY, pz) && treeViewBlockAt(chunk, world, px, trunkY, pz).IsAir() {
						properties := map[string]string{"north": "false", "south": "false", "east": "false", "west": "false", "up": "false", "down": "false"}
						switch direction {
						case [3]int{0, 0, -1}:
							properties["north"] = "true"
						case [3]int{0, 0, 1}:
							properties["south"] = "true"
						case [3]int{-1, 0, 0}:
							properties["west"] = "true"
						case [3]int{1, 0, 0}:
							properties["east"] = "true"
						}
						setTreeBlock(chunk, world, px, trunkY, pz, SurfaceBlock{Name: "minecraft:vine", Properties: properties})
					}
				}
			}
		case "minecraft:leave_vine":
			for _, leaf := range leaves {
				for _, direction := range [][3]int{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
					if random.nextFloat() >= decorator.probability {
						continue
					}
					px, pz := leaf.x+direction[0], leaf.z+direction[2]
					py := leaf.y
					if !treeViewInRange(chunk, world, px, py, pz) || !treeViewBlockAt(chunk, world, px, py, pz).IsAir() {
						continue
					}
					properties := map[string]string{"north": "false", "south": "false", "east": "false", "west": "false", "up": "false", "down": "false"}
					switch direction {
					case [3]int{0, 0, -1}:
						properties["north"] = "true"
					case [3]int{0, 0, 1}:
						properties["south"] = "true"
					case [3]int{-1, 0, 0}:
						properties["west"] = "true"
					case [3]int{1, 0, 0}:
						properties["east"] = "true"
					}
					setTreeBlock(chunk, world, px, py, pz, SurfaceBlock{Name: "minecraft:vine", Properties: properties})
					for extension := 1; extension <= 4; extension++ {
						if !treeViewInRange(chunk, world, px, py-extension, pz) || !treeViewBlockAt(chunk, world, px, py-extension, pz).IsAir() {
							break
						}
						setTreeBlock(chunk, world, px, py-extension, pz, SurfaceBlock{Name: "minecraft:vine", Properties: properties})
					}
				}
			}
		case "minecraft:cocoa":
			for trunkY := y; trunkY <= y+2 && trunkY < y+height; trunkY++ {
				if random.nextFloat() >= decorator.probability {
					continue
				}
				directions := [][3]int{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
				direction := directions[random.nextIntBounded(len(directions))]
				px, pz := x+direction[0], z+direction[2]
				if !chunk.InRange(px, trunkY, pz) || !treeViewBlockAt(chunk, world, px, trunkY, pz).IsAir() {
					continue
				}
				facing := "north"
				switch direction {
				case [3]int{0, 0, 1}:
					facing = "south"
				case [3]int{-1, 0, 0}:
					facing = "west"
				case [3]int{1, 0, 0}:
					facing = "east"
				}
				chunk.SetBlock(px, trunkY, pz, SurfaceBlock{Name: "minecraft:cocoa", Properties: map[string]string{"age": fmt.Sprintf("%d", random.nextIntBounded(3)), "facing": facing}})
			}
		case "minecraft:place_on_ground", "minecraft:alter_ground":
			if decorator.provider == nil {
				continue
			}
			// 原版 PlaceOnGroundDecorator 以最低树干层的 log 包围盒为基础，
			// 横向扩展 radius、纵向扩展 height，然后每个 try 采样目标点。
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			// TreeDecorator.Context.getLowestTrunkOrRootOfTree 优先使用
			// roots（树干下方的 dirt/根）集合；POG 的纵向包围盒从该层开始。
			if len(r.treeRoots) > 0 {
				logs = append([]featurePosition(nil), r.treeRoots...)
			}
			if len(logs) == 0 {
				continue
			}
			lowestY := logs[0].y
			for _, log := range logs[1:] {
				if log.y < lowestY {
					lowestY = log.y
				}
			}
			minX, maxX, minZ, maxZ := logs[0].x, logs[0].x, logs[0].z, logs[0].z
			for _, log := range logs {
				if log.y != lowestY {
					continue
				}
				minX = minInt(minX, log.x)
				maxX = maxInt(maxX, log.x)
				minZ = minInt(minZ, log.z)
				maxZ = maxInt(maxZ, log.z)
			}
			radius := maxInt(decorator.radius, 0)
			vertical := maxInt(decorator.height, 0)
			tries := decorator.tries
			if tries <= 0 {
				tries = 128
			}
			width := maxX - minX + 2*radius + 1
			depth := maxZ - minZ + 2*radius + 1
			for attempt := 0; attempt < tries; attempt++ {
				// 原版 PlaceOnGroundDecorator：随机点 pos 是地面，
				// target = pos.above() 必须是空气/可替换，pos 必须
				// isSolidRender()，然后把装饰物放在 target。
				tx := minX - radius + random.nextIntBounded(width)
				ty := lowestY - vertical + random.nextIntBounded(2*vertical+1)
				tz := minZ - radius + random.nextIntBounded(depth)
				targetY := ty + 1
				if !treeViewInRange(chunk, world, tx, ty, tz) || !treeViewInRange(chunk, world, tx, targetY, tz) {
					continue
				}
				ground := treeViewBlockAt(chunk, world, tx, ty, tz)
				if !solidRenderBlock(ground) {
					continue
				}
				// 官方 fcx 的目标谓词：state.isAir() || state.is(Blocks.VINE)。
				// 不是 REPLACEABLE_BY_TREES：leaf_litter/花草等目标会被拒绝。
				targetBlock := treeViewBlockAt(chunk, world, tx, targetY, tz)
				if !targetBlock.IsAir() && targetBlock.Name != "minecraft:vine" {
					continue
				}
				// 原版比较的是 heightmap 返回的“最高方块上方”位置：
				// getHeightmapPos(...).getY() <= target.getY()。
				// treeViewHeightmap 返回最高方块本身，因此上界要加一。
				if treeViewHeightmap(chunk, world, tx, tz, "MOTION_BLOCKING_NO_LEAVES")+1 > targetY {
					continue
				}
				setTreeBlock(chunk, world, tx, targetY, tz, decorator.provider.sample(random))
			}
		case "minecraft:attached_to_leaves":
			if decorator.provider == nil || len(decorator.directions) == 0 {
				continue
			}
			excluded := make(map[[3]int]struct{})
			for _, leaf := range leaves {
				direction := decorator.directions[random.nextIntBounded(len(decorator.directions))]
				dx, dy, dz := 0, 0, 0
				switch direction {
				case "down":
					dy = -1
				case "up":
					dy = 1
				case "north":
					dz = -1
				case "south":
					dz = 1
				case "west":
					dx = -1
				case "east":
					dx = 1
				default:
					continue
				}
				tx, ty, tz := leaf.x+dx, leaf.y+dy, leaf.z+dz
				if _, blocked := excluded[[3]int{tx, ty, tz}]; blocked || random.nextFloat() >= decorator.probability {
					continue
				}
				if !chunk.InRange(tx, ty, tz) || !treeCanReplace(treeViewBlockAt(chunk, world, tx, ty, tz)) {
					continue
				}
				chunk.SetBlock(tx, ty, tz, decorator.provider.sample(random))
				excluded[[3]int{tx, ty, tz}] = struct{}{}
			}
		case "minecraft:pale_moss":
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			shuffleFeaturePositions(random, logs)
			// 原版先以 ground_probability 直接执行 configured feature
			// minecraft:pale_moss_patch（不套用 placed_feature 的 placement
			// 修饰符），位置在最低树干日志的上方（BlockPos.above()）。
			if len(logs) > 0 && random.nextFloat() < decorator.groundProbability {
				lowest := logs[0]
				for _, log := range logs[1:] {
					if log.y < lowest.y {
						lowest = log
					}
				}
				if raw := r.features.configured["minecraft:pale_moss_patch"]; len(raw) > 0 {
					r.applyFeatureRef(chunk, world, random, &featureRef{
						name:   "minecraft:pale_moss_patch",
						inline: raw,
					}, lowest.x, lowest.y+1, lowest.z)
				}
			}
			for _, log := range logs {
				if random.nextFloat() >= decorator.trunkProbability {
					continue
				}
				if !chunk.InRange(log.x, log.y-1, log.z) ||
					!treeCanReplace(treeViewBlockAt(chunk, world, log.x, log.y-1, log.z)) {
					continue
				}
				addPaleMossHanger(chunk, world, random, log.x, log.y-1, log.z)
			}
			for _, leaf := range leaves {
				if random.nextFloat() >= decorator.leavesProbability {
					continue
				}
				if !chunk.InRange(leaf.x, leaf.y-1, leaf.z) ||
					!treeCanReplace(treeViewBlockAt(chunk, world, leaf.x, leaf.y-1, leaf.z)) {
					continue
				}
				addPaleMossHanger(chunk, world, random, leaf.x, leaf.y-1, leaf.z)
			}
		case "minecraft:creaking_heart":
			if random.nextFloat() >= decorator.probability {
				continue
			}
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			shuffleFeaturePositions(random, logs)
			for _, log := range logs {
				if !allNeighborsAreLogs(chunk, world, log.x, log.y, log.z) {
					continue
				}
				chunk.SetBlock(log.x, log.y, log.z, SurfaceBlock{
					Name: "minecraft:creaking_heart",
					Properties: map[string]string{
						"axis":                 "y",
						"creaking_heart_state": "dormant",
					},
				})
				break
			}
		case "minecraft:beehive":
			// 原版 BeehiveDecorator：每个树都无条件消耗一次 nextFloat；
			// 命中概率后按 logs 的最低层确定 y，候选方向为 EAST/SOUTH/WEST，
			// Util.shuffle 后选取第一个 air(pos) 且 air(pos.south()) 的位置。
			if random.nextFloat() >= decorator.probability {
				continue
			}
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			if len(logs) == 0 {
				continue
			}
			sortFeaturePositionsByY(logs)
			lowestLogY := logs[0].y
			highestLogY := logs[len(logs)-1].y
			leavesForHive := append([]featurePosition(nil), leaves...)
			sortFeaturePositionsByY(leavesForHive)
			levelY := 0
			if len(leavesForHive) > 0 {
				levelY = maxInt(leavesForHive[0].y-1, lowestLogY+1)
			} else {
				levelY = minInt(lowestLogY+1+random.nextIntBounded(3), highestLogY)
			}
			candidates := make([]featurePosition, 0, len(logs)*3)
			for _, log := range logs {
				if log.y != levelY {
					continue
				}
				for _, dir := range [][3]int{{1, 0, 0}, {0, 0, 1}, {-1, 0, 0}} {
					candidates = append(candidates, featurePosition{x: log.x + dir[0], y: log.y, z: log.z + dir[2]})
				}
			}
			if len(candidates) == 0 {
				continue
			}
			for i := len(candidates) - 1; i > 0; i-- {
				j := random.nextIntBounded(i + 1)
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
			for _, candidate := range candidates {
				if !chunk.InRange(candidate.x, candidate.y, candidate.z) ||
					!chunk.InRange(candidate.x, candidate.y, candidate.z+1) {
					continue
				}
				if !treeViewBlockAt(chunk, world, candidate.x, candidate.y, candidate.z).IsAir() ||
					!treeViewBlockAt(chunk, world, candidate.x, candidate.y, candidate.z+1).IsAir() {
					continue
				}
				chunk.SetBlock(candidate.x, candidate.y, candidate.z,
					SurfaceBlock{Name: "minecraft:bee_nest", Properties: map[string]string{"facing": "south", "honey_level": "0"}})
				count := 2 + random.nextIntBounded(2)
				bees := make([]GeneratedBee, count)
				for index := range bees {
					bees[index] = GeneratedBee{TicksInHive: random.nextIntBounded(599), MinTicksInHive: 600}
				}
				chunk.SetBlockEntity(candidate.x, candidate.y, candidate.z,
					GeneratedBlockEntity{Type: "minecraft:bee_nest", Bees: bees})
				break
			}
		}
	}
	// 原版 TreeFeature 在全部装饰器之后执行 updateLeavesDistance；
	// creaking_heart 等装饰器会替换树干日志，顺序必须保持一致。
	r.updateLeavesDistance(chunk, world, configuration, x, y, z, height, leaves)
}

// treeLogPositions 收集树干/树枝的原木位置，供 pale_moss 与 creaking_heart
// 装饰器使用。原版 TreeDecorator.Context 直接持有 trunk placer 写入的 logs 列表；
// gmcs 的树干放置器返回后不再保留该列表，因此在地物写入完成后按树干材料
// 扫描树冠下方的小范围。只用于这些需要 logs 列表的装饰器。
func (r *Router) treeLogPositions(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, x, y, z, height int) []featurePosition {
	if len(r.treeLogs) > 0 {
		return append([]featurePosition(nil), r.treeLogs...)
	}
	// 直树干只有一个 x/z；直接返回当前树干的 log，避免把邻近树的 log
	// 误当作本树 PlaceOnGroundDecorator 的最低层包围盒。
	if configuration.trunkType == "minecraft:straight_trunk_placer" {
		logs := make([]featurePosition, 0, maxInt(height, 0))
		for offset := 0; offset < height; offset++ {
			logs = append(logs, featurePosition{x: x, y: y + offset, z: z})
		}
		return logs
	}
	logs := make([]featurePosition, 0, height+4)
	seen := make(map[[3]int]struct{})
	radius := 3
	for py := y; py <= y+height+2; py++ {
		for px := x - radius; px <= x+radius; px++ {
			for pz := z - radius; pz <= z+radius; pz++ {
				if !chunk.InRange(px, py, pz) {
					continue
				}
				block := treeViewBlockAt(chunk, world, px, py, pz)
				if world != nil {
					block = world.BlockAt(px, py, pz)
				}
				if block.Name != configuration.trunk.Name && !isLogSurfaceName(block.Name) {
					continue
				}
				key := [3]int{px, py, pz}
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				logs = append(logs, featurePosition{x: px, y: py, z: pz})
			}
		}
	}
	return logs
}

func isLogSurfaceName(name string) bool {
	return strings.HasSuffix(name, "_log") || strings.HasSuffix(name, "_wood") ||
		strings.HasSuffix(name, "_stem") || strings.HasSuffix(name, "_hyphae")
}

func shuffleFeaturePositions(random *legacyRandom, positions []featurePosition) {
	for i := len(positions) - 1; i > 0; i-- {
		j := random.nextIntBounded(i + 1)
		positions[i], positions[j] = positions[j], positions[i]
	}
}

// treeViewHeightmap 是装饰器使用的邻域感知高度图；world 非空时逐格
// 通过 featureWorld 读取，保证跨区块 target 与官方 WorldGenRegion 一致。
func treeViewHeightmap(chunk *GeneratedChunk, world *featureWorld, x, z int, kind string) int {
	if world == nil {
		return chunkHeightmap(chunk, x, z, kind)
	}
	// *_WG 高度图在官方 ChunkStatus 中只维护到 surface 阶段，carvers/features
	// 不再更新它们；使用 featureWorld 冻结的快照，避免逐格扫描 384 层并
	// 受当前地物/邻区写入影响。
	switch kind {
	case "OCEAN_FLOOR_WG":
		return world.OceanFloorHeight(x, z)
	case "WORLD_SURFACE_WG":
		return world.SurfaceHeight(x, z)
	}
	if x < chunk.MinX || x >= chunk.MinX+16 || z < chunk.MinZ || z >= chunk.MinZ+16 {
		// 邻区块也必须在 3×3 范围内；world.BlockAt 会处理。
		if !world.coversChunk(x, z) {
			return chunk.MinY - 1
		}
	}
	for y := chunk.MinY + chunk.Height - 1; y >= chunk.MinY; y-- {
		block := world.BlockAt(x, y, z)
		switch kind {
		case "OCEAN_FLOOR", "OCEAN_FLOOR_WG":
			if heightmapOceanFloorSolid(block) {
				return y
			}
		case "MOTION_BLOCKING":
			// 官方 MOTION_BLOCKING = blocksMotion || 含流体。
			if heightmapOceanFloorSolid(block) || block.HasFluid() {
				return y
			}
		case "MOTION_BLOCKING_NO_LEAVES":
			if (heightmapOceanFloorSolid(block) || block.HasFluid()) && !isLeafBlock(block.Name) {
				return y
			}
		default:
			if !block.IsAir() {
				return y
			}
		}
	}
	return chunk.MinY - 1
}

// addPaleMossHanger 从指定空中位置向下挂 pale_moss_carpet；与原版
// PaleMossDecorator.addMossHanger 的 0.5 终止概率一致。
func addPaleMossHanger(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, x, y, z int) {
	for chunk.InRange(x, y, z) && treeCanReplace(treeViewBlockAt(chunk, world, x, y, z)) && random.nextFloat() >= 0.5 {
		chunk.SetBlock(x, y, z, SurfaceBlock{
			Name:       "minecraft:pale_moss_carpet",
			Properties: map[string]string{"bottom": "false"},
		})
		y--
	}
	if chunk.InRange(x, y, z) && treeCanReplace(treeViewBlockAt(chunk, world, x, y, z)) {
		chunk.SetBlock(x, y, z, SurfaceBlock{
			Name:       "minecraft:pale_moss_carpet",
			Properties: map[string]string{"bottom": "true"},
		})
	}
}

func allNeighborsAreLogs(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	for _, dir := range [][3]int{{0, 1, 0}, {0, -1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
		if !chunk.InRange(x+dir[0], y+dir[1], z+dir[2]) ||
			!isLogSurfaceName(treeViewBlockAt(chunk, world, x+dir[0], y+dir[1], z+dir[2]).Name) {
			return false
		}
	}
	return true
}

// sampleStraightFoliage 按原版 TreeFeature.place 的顺序，在树干放置前
// 采样直树干的 foliageHeight 与 foliageRadius（含 PineFoliagePlacer 的
// 额外 height 随机数）。offset 仍由各 createFoliage 在树干之后采样。
func (r *Router) sampleStraightFoliage(random *legacyRandom, configuration treeConfiguration, height int) (foliageHeight, radius int) {
	switch configuration.foliageType {
	case "minecraft:spruce_foliage_placer":
		foliageHeight = height - configuration.foliageTrunkHeight.sample(random)
		if foliageHeight < 4 {
			foliageHeight = 4
		}
	case "minecraft:pine_foliage_placer":
		foliageHeight = configuration.foliageHeightRandom.sample(random)
		if foliageHeight <= 0 {
			foliageHeight = configuration.foliageHeight
		}
		if foliageHeight <= 0 {
			foliageHeight = 3
		}
	default:
		foliageHeight = configuration.foliageHeight
		if foliageHeight <= 0 {
			foliageHeight = 3
		}
	}
	radius = configuration.foliageRadius.sample(random)
	if configuration.foliageType == "minecraft:pine_foliage_placer" {
		radius += random.nextIntBounded(maxInt(height+1, 1))
	}
	return foliageHeight, radius
}

func (r *Router) placeBlobFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	attachment := treeAttachment{x: x, y: y + height, z: z}
	baseY := attachment.y + offset
	// 原版 BlobFoliagePlacer 从 offset 层向下遍历，半径使用
	// radius + attachmentOffset - 1 - dy/2（dy 为负时半径反而增大），
	// 因此树冠顶部窄、底部宽。旧实现用 +layer/2，方向相反，树冠缩成
	// 一两层的小十字。
	for layer := 0; layer <= foliageHeight; layer++ {
		dy := offset - layer
		rowRadius := radius + attachment.radiusOffset - 1 - dy/2
		if rowRadius < 0 {
			rowRadius = 0
		}
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, x, baseY-layer, z, rowRadius, leaves, func(dx, dz int) bool {
			// 1.21.11 BlobFoliagePlacer.shouldSkipLocation 只检查正方向
			// 角点；顶层 dy==0 时固定跳过，其余层先消费一次 nextInt(2)。
			// 负方向及混合方向角点不调用随机数。
			return dx == rowRadius && dz == rowRadius && (random.nextIntBounded(2) == 0 || dy == 0)
		})
	}
}

func (r *Router) placeSpruceFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	attachment := treeAttachment{x: x, y: y + height, z: z}
	baseY := attachment.y + offset
	current := random.nextIntBounded(2)
	limit := 1
	step := 0
	for dy := 0; dy >= -foliageHeight; dy-- {
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, x, baseY+dy, z, current, leaves, func(dx, dz int) bool {
			return absInt(dx) == current && absInt(dz) == current && current > 0
		})
		if current >= limit {
			current = step
			step = 1
			if limit < radius+attachment.radiusOffset {
				limit++
			}
		} else {
			current++
		}
	}
}

func (r *Router) placePineFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	attachment := treeAttachment{x: x, y: y + height, z: z}
	baseY := attachment.y + offset
	current := 0
	for dy := 0; dy >= -foliageHeight; dy-- {
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, x, baseY+dy, z, current, leaves, func(dx, dz int) bool {
			return absInt(dx) == current && absInt(dz) == current && current > 0
		})
		if current >= 1 && dy == -foliageHeight+1 {
			current--
		} else if current < radius+attachment.radiusOffset {
			current++
		}
	}
}

func (r *Router) placeFoliageLayer(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, layerY, z, radius int, leaves *[]featurePosition) {
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if radius > 0 && absInt(dx) == radius && absInt(dz) == radius && random.nextIntBounded(2) == 0 {
				continue
			}
			target := treeViewBlockAt(chunk, world, x+dx, layerY, z+dz)
			if !treeLeafCanReplace(target) {
				continue
			}
			setTreeBlock(chunk, world, x+dx, layerY, z+dz, configuration.leaves)
			*leaves = append(*leaves, featurePosition{x: x + dx, y: layerY, z: z + dz})
		}
	}
}

// placeOre 复刻 1.21.11 OreFeature.place / placeOre（见 CFR 反编译 eys）。
func (r *Router) placeOre(world *featureWorld, random *legacyRandom, configuration oreConfiguration, originX, originY, originZ int) {
	if configuration.scattered {
		r.placeScatteredOre(world, random, configuration, originX, originY, originZ)
		return
	}
	angle := random.nextFloat() * float32(math.Pi)
	spread := float32(configuration.size) / 8
	radius := int(math.Ceil(float64((float32(configuration.size)/16*2 + 1) / 2)))
	x1 := float64(originX) + math.Sin(float64(angle))*float64(spread)
	x2 := float64(originX) - math.Sin(float64(angle))*float64(spread)
	z1 := float64(originZ) + math.Cos(float64(angle))*float64(spread)
	z2 := float64(originZ) - math.Cos(float64(angle))*float64(spread)
	y1 := float64(originY + random.nextIntBounded(3) - 2)
	y2 := float64(originY + random.nextIntBounded(3) - 2)
	// 原版 bgj.d(float) 是 ceil，不能使用 floor；包围盒与 visited 索引都依赖它。
	spreadBound := int(math.Ceil(float64(spread)))
	minX := originX - spreadBound - radius
	minY := originY - 2 - radius
	minZ := originZ - spreadBound - radius
	sizeX := 2 * (spreadBound + radius)
	sizeY := 2 * (2 + radius)
	// 原版遍历整个包围盒的 x/z，只有在全部列的地表高度都低于包围盒
	// 底部时才放弃；不能只检查源点。
	// 原版用 OCEAN_FLOOR_WG：水面/流体不算地表。用最高非流体
	// 非空气方块判断，避免水下矿石被错误跳过或过早处理。
	// 只需判断范围内是否存在高度 >= minY 的列；按区块批量读取高度数组。
	//
	// 注意高度表示差异：原版 Heightmap.getFirstAvailable/getHeight 返回
	// 最高方块 y + 1；gmcs 内部 oceanHeights 存的是最高方块 y。原版判断是
	// `minY > height` 才跳过，即 top + 1 >= minY，等价于内部 top >= minY - 1。
	// 此前直接拿 top 与 minY 比较会多跳过 minY == top + 1 的情况；一旦某一
	// 次放置的 gate 判断不同，后续位置少/多消费 size 次 nextDouble，同一区块
	// 之后的矿石 blob 会整体错位。
	if !world.AnyOceanFloorAtLeast(minX, minZ, minX+sizeX, minZ+sizeX, minY-1) {
		return
	}
	targetCount := configuration.size
	centers := make([]float64, targetCount*4)
	for i := 0; i < targetCount; i++ {
		t := float32(i) / float32(targetCount)
		centerX := lerp(float64(t), x1, x2)
		centerY := lerp(float64(t), y1, y2)
		centerZ := lerp(float64(t), z1, z2)
		ellipsoidRadius := random.nextDouble() * float64(targetCount) / 16
		// 原版这里调用的是 Mth.sin（65536 项 float 查表），不是 Math.sin。
		// 小半径椭球（size 4~12）对这点量化非常敏感，用双精度 sin 会让
		// 矿脉边缘与官方错位。
		// 注意 (Mth.sin(...) + 1.0f) 仍是 float 加法，不能先在 double 里加 1。
		centerRadius := ((float64(mthSin(float64(float32(math.Pi)*t))+1))*ellipsoidRadius + 1) / 2
		centers[i*4] = centerX
		centers[i*4+1] = centerY
		centers[i*4+2] = centerZ
		centers[i*4+3] = centerRadius
	}
	// 官方先剔除被更大的椭球完全覆盖的椭球。
	for i := 0; i < targetCount-1; i++ {
		if centers[i*4+3] <= 0 {
			continue
		}
		for j := i + 1; j < targetCount; j++ {
			if centers[j*4+3] <= 0 {
				continue
			}
			dx := centers[i*4] - centers[j*4]
			dy := centers[i*4+1] - centers[j*4+1]
			dz := centers[i*4+2] - centers[j*4+2]
			dr := centers[i*4+3] - centers[j*4+3]
			if dr*dr <= dx*dx+dy*dy+dz*dz {
				continue
			}
			if dr > 0 {
				centers[j*4+3] = -1
			} else {
				centers[i*4+3] = -1
			}
		}
	}
	visited := make([]bool, sizeX*sizeY*sizeX)
	for i := 0; i < targetCount; i++ {
		ellipsoidRadius := centers[i*4+3]
		if ellipsoidRadius < 0 {
			continue
		}
		centerX, centerY, centerZ := centers[i*4], centers[i*4+1], centers[i*4+2]
		startX := maxInt(int(math.Floor(centerX-ellipsoidRadius)), minX)
		startY := maxInt(int(math.Floor(centerY-ellipsoidRadius)), minY)
		startZ := maxInt(int(math.Floor(centerZ-ellipsoidRadius)), minZ)
		endX := maxInt(int(math.Floor(centerX+ellipsoidRadius)), startX)
		endY := maxInt(int(math.Floor(centerY+ellipsoidRadius)), startY)
		endZ := maxInt(int(math.Floor(centerZ+ellipsoidRadius)), startZ)
		for x := startX; x <= endX; x++ {
			nx := (float64(x) + 0.5 - centerX) / ellipsoidRadius
			if nx*nx >= 1 {
				continue
			}
			for y := startY; y <= endY; y++ {
				ny := (float64(y) + 0.5 - centerY) / ellipsoidRadius
				if nx*nx+ny*ny >= 1 {
					continue
				}
				for z := startZ; z <= endZ; z++ {
					nz := (float64(z) + 0.5 - centerZ) / ellipsoidRadius
					if nx*nx+ny*ny+nz*nz >= 1 {
						continue
					}
					if !world.InRange(x, y, z) {
						continue
					}
					index := x - minX + (y-minY)*sizeX + (z-minZ)*sizeX*sizeY
					if index < 0 || index >= len(visited) || visited[index] {
						continue
					}
					visited[index] = true
					current := world.BlockAt(x, y, z)
					for _, target := range configuration.targets {
						if !r.oreTargetMatches(target, current) {
							continue
						}
						if !oreTargetPlaceAllowed(random, configuration.discard, world, x, y, z) {
							continue
						}
						world.SetBlock(x, y, z, target.state)
						break
					}
				}
			}
		}
	}
}

// oreTargetMatches 判断 OreConfiguration.TargetBlockState.target 的
// tag_match/block_match 谓词。
func (r *Router) oreTargetMatches(target oreTarget, block SurfaceBlock) bool {
	if target.tag != "" {
		return registry.BlockNameInTag(strings.TrimPrefix(target.tag, "#"), block.Name)
	}
	return target.block == "" || qualify(target.block) == block.Name
}

// oreTargetPlaceAllowed 复刻 OreFeature.canPlaceOre：
//
//	if (!target.test(state)) return false;
//	if (discard <= 0) return true;
//	if (discard >= 1) return !isAdjacentToAir(pos);
//	if (random.nextFloat() >= discard) return true;
//	return !isAdjacentToAir(pos);
//
// 关键点：discard 落在 (0,1) 时每个匹配目标谓词的方块都会无条件消耗一次
// nextFloat；空气判定检查六邻域是否存在空气（air/cave_air/void_air）。
func oreTargetPlaceAllowed(random *legacyRandom, discard float32, world *featureWorld, x, y, z int) bool {
	if discard <= 0 {
		return true
	}
	if discard >= 1 {
		return !world.HasAirExposure(x, y, z)
	}
	if random.nextFloat() >= discard {
		return true
	}
	return !world.HasAirExposure(x, y, z)
}

func (w *featureWorld) HasAirExposure(x, y, z int) bool {
	neighbors := [...][3]int{{x + 1, y, z}, {x - 1, y, z}, {x, y + 1, z}, {x, y - 1, z}, {x, y, z + 1}, {x, y, z - 1}}
	for _, neighbor := range neighbors {
		if !w.InRange(neighbor[0], neighbor[1], neighbor[2]) {
			continue
		}
		if w.BlockAt(neighbor[0], neighbor[1], neighbor[2]).IsAir() {
			return true
		}
	}
	return false
}

// mthSinTable 复刻 Mth.SIN：SIN[i] = (float)Math.sin(i / 10430.378350470453)。
var mthSinTable = func() [65536]float32 {
	var table [65536]float32
	for i := range table {
		table[i] = float32(math.Sin(float64(i) / 10430.378350470453))
	}
	return table
}()

// mthSin 复刻 Mth.sin(double) 的 16 位索引查表语义。
func mthSin(value float64) float32 {
	index := int(int64(value*10430.378350470453) & 0xFFFF)
	return mthSinTable[index]
}
