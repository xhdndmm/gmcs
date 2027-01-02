//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "math"

// 出生点搜索：所有维度通用的确定性螺旋搜索。
//
// 第一阶段用生成器的 SurfaceY（纯函数，无需生成区块）粗扫候选列；
// 第二阶段对候选列生成区块并验证（地面存在、上方两格空气、无危险方块）。
// 出生点必须位于世界边界内。

// spawnHint 报告生成器给出的候选列是否值得生成区块验证。
func spawnHint(generator Generator, dimension Dimension, x, z int) bool {
	// 原版生成器的 SurfaceY 需要完整生成区块；先用廉价群系提示排除海洋，
	// 否则出生点搜索会为大量海洋候选列重复生成整块地形。
	if hint, ok := generator.(interface{ SpawnHint(int, int) bool }); ok {
		return hint.SpawnHint(x, z)
	}
	height := generator.SurfaceY(x, z)
	switch dimension {
	case DimensionNether:
		// 原版下界有 y=127 的基岩顶；SurfaceY 返回最高固体，因此这里允许
		// 顶到 127，实际出生面由 spawnGroundY 从 120 往下扫描得到。
		return height >= 5 && height <= 127
	case DimensionEnd:
		return height > 20
	default:
		return height > SeaLevel
	}
}

// FindSpawn 在原点附近搜索安全的出生点（脚部世界坐标）。
// 返回 false 表示在搜索范围内没有找到（调用方回退到原点）。
func (w *World) FindSpawn(halfSize float64) (x, y, z float64, ok bool) {
	if w == nil || w.generator == nil {
		return 0, 0, 0, false
	}

	// 第一阶段：16 格步长的螺旋粗扫（大陆度噪声周期 256 格，足以覆盖
	// 多个大陆/海洋单元；最远 2048 格）。
	const (
		step        = 16
		maxDistance = 2048
	)
	checkBorder := halfSize > 0 && !math.IsNaN(halfSize) && !math.IsInf(halfSize, 1)
	if x, y, z, found := r1902ConsiderSpawn(w, 0, 0, halfSize, checkBorder); found {
		return x, y, z, true
	}
	for radius := step; radius <= maxDistance; radius += step {
		for dx := -radius; dx <= radius; dx += step {
			if x, y, z, found := r1902ConsiderSpawn(w, dx, -radius, halfSize, checkBorder); found {
				return x, y, z, true
			}
			if x, y, z, found := r1902ConsiderSpawn(w, dx, radius, halfSize, checkBorder); found {
				return x, y, z, true
			}
		}
		for dz := -radius + step; dz <= radius-step; dz += step {
			if x, y, z, found := r1902ConsiderSpawn(w, -radius, dz, halfSize, checkBorder); found {
				return x, y, z, true
			}
			if x, y, z, found := r1902ConsiderSpawn(w, radius, dz, halfSize, checkBorder); found {
				return x, y, z, true
			}
		}
	}
	return 0, 0, 0, false
}

func r1902ConsiderSpawn(w *World, blockX, blockZ int, halfSize float64, checkBorder bool) (float64, float64, float64, bool) {
	if checkBorder && (math.Abs(float64(blockX)+0.5) > halfSize || math.Abs(float64(blockZ)+0.5) > halfSize) {
		return 0, 0, 0, false
	}
	if !spawnHint(w.generator, w.dimension, blockX, blockZ) {
		return 0, 0, 0, false
	}
	chunk, err := w.Chunk(floorDiv(blockX, SectionSize), floorDiv(blockZ, SectionSize))
	if err != nil || chunk == nil {
		return 0, 0, 0, false
	}
	groundY, found := spawnGroundY(chunk, floorMod(blockX, SectionSize), floorMod(blockZ, SectionSize), w.dimension)
	if !found {
		return 0, 0, 0, false
	}
	// 出生点的玩家碰撞盒必须既无重叠也确有支撑面：栅栏/墙/箱子/台阶
	// 之类的“地面顶面”若与玩家碰撞盒相交，原版移动校验会认为玩家处于
	// 穿墙状态而拒绝全部移动，因此这类列必须跳过。
	box := spawnPlayerBox(blockX, groundY+1, blockZ)
	top, _, supported := w.SurfaceBelow(box, 1)
	if !supported {
		return 0, 0, 0, false
	}
	feetY := int(math.Ceil(top))
	if w.Collides(spawnPlayerBox(blockX, feetY, blockZ)) {
		return 0, 0, 0, false
	}
	return float64(blockX) + 0.5, float64(feetY), float64(blockZ) + 0.5, true
}

// spawnGroundY 返回区块内 (x, z) 列可站立的脚部 Y（地面顶面 + 1）。
// 判定：自上而下找到第一个非空气方块；它必须是安全地面（非水/岩浆/
// 树叶/原木/仙人掌），且上方至少两格空气或非固体装饰。
func spawnGroundY(chunk *Chunk, x, z int, dimension Dimension) (int, bool) {
	if chunk == nil || uint(x) >= SectionSize || uint(z) >= SectionSize {
		return 0, false
	}
	top := WorldMinY + WorldHeight - 1
	switch dimension {
	case DimensionNether:
		top = 120
	case DimensionEnd:
		top = 100
	}
	groundY := -1
	var groundState uint16
	xzOffset := (z << 4) | x
	chunk.mu.RLock()
	defer chunk.mu.RUnlock()
	if dimension == DimensionNether {
		// 下界顶部是基岩天花板，很多列从 120 往下全是净岩；不能把“第一块
		// 非空气”当出生地面。这里找最高的“实心块 + 上方两格空气”的落脚点。
		for y := top; y >= 5; {
			dy := y - WorldMinY
			if uint(dy) >= WorldHeight {
				y--
				continue
			}
			secIdx := dy >> 4
			s := chunk.sections[secIdx]
			if s == nil {
				y = WorldMinY + (secIdx << 4) - 1
				continue
			}
			state := s.storage.at(((dy & 15) << 8) | xzOffset)
			if state == AirBlock || state == LavaBlock || state == WaterBlock {
				y--
				continue
			}
			if chunk.getBlockStateLocked(x, y+1, z) == AirBlock && chunk.getBlockStateLocked(x, y+2, z) == AirBlock {
				groundY, groundState = y, state
				break
			}
			y--
		}
	} else {
		minY := dimension.MinY() + 1
		for y := top; y > minY; {
			dy := y - WorldMinY
			if uint(dy) >= WorldHeight {
				y--
				continue
			}
			secIdx := dy >> 4
			s := chunk.sections[secIdx]
			if s == nil {
				y = WorldMinY + (secIdx << 4) - 1
				continue
			}
			state := s.storage.at(((dy & 15) << 8) | xzOffset)
			if state == AirBlock {
				y--
				continue
			}
			if state == WaterBlock {
				return 0, false // 水面/湖底：不适合作为出生点
			}
			groundY, groundState = y, state
			break
		}
	}
	if groundY < 0 {
		return 0, false
	}
	switch groundState {
	case LavaBlock, MagmaBlock, CactusBlock, OakLeavesBlock, SpruceLeavesBlock,
		// 传送门方块不可作为出生点地面（避免出生在传送门结构中）。
		EndPortalBlock, EndPortalFrameBlock, NetherPortalBlock,
		AcaciaLeavesBlock, BirchLeavesBlock, DarkOakLeavesBlock, JungleLeavesBlock,
		OakLogBlock, SpruceLogBlock, AcaciaLogBlock, BirchLogBlock, DarkOakLogBlock, JungleLogBlock:
		return 0, false
	}
	if dimension == DimensionOverworld && groundY <= SeaLevel {
		return 0, false
	}
	if dimension == DimensionNether && (groundY < 5 || groundY > 120) {
		return 0, false
	}
	// 上方两格必须是可站立空间（空气；允许花/草等非碰撞装饰）。
	if state := chunk.getBlockStateLocked(x, groundY+1, z); state != AirBlock && state != ShortGrassBlock && state != DandelionBlock && state != PoppyBlock && state != CornflowerBlock {
		return 0, false
	}
	if state := chunk.getBlockStateLocked(x, groundY+2, z); state != AirBlock && !IsDecorationState(state) {
		return 0, false
	}
	return groundY, true
}

// spawnPlayerBox 返回站在方块列 (blockX, blockZ)、脚部位于 feetY 的玩家
// 碰撞盒（与原版玩家包围盒一致：底边宽 0.6、高 1.8）。
func spawnPlayerBox(blockX, feetY, blockZ int) Box {
	const half = 0.3
	cx := float64(blockX) + 0.5
	cz := float64(blockZ) + 0.5
	fy := float64(feetY)
	return Box{
		MinX: cx - half, MinY: fy, MinZ: cz - half,
		MaxX: cx + half, MaxY: fy + 1.8, MaxZ: cz + half,
	}
}

// IsDecorationState 报告状态是否是非固体装饰（花/草等），用于出生点空间判定。
func IsDecorationState(state uint16) bool {
	switch state {
	case ShortGrassBlock, DandelionBlock, PoppyBlock, CornflowerBlock, DeadBushBlock, SugarCaneBlock:
		return true
	}
	return false
}
