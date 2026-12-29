//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"math"

	"gmcs/internal/registry"
)

// seamBlendWidth 是新旧世界种子交界处的地形过渡带宽度（方块数）。
// 沿每条相邻旧区块边缘向内取 4 格，通过余弦平滑权重把新区块地表高度
// 渐进过渡到旧区块边缘高度，避免出现垂直悬崖接缝。
const seamBlendWidth = 4

// seamBlendNeighbors 按 [north(-Z), south(+Z), west(-X), east(+X)] 顺序保存相邻旧区块。
type seamBlendNeighbors [4]*Chunk

// BlendChunkSeams 在新生成的区块与已存在的相邻旧区块之间执行边缘地形高度平滑过渡。
// 返回实际修改过的列数（0 表示无相邻旧区块或高度已一致）。
func BlendChunkSeams(chunk *Chunk, neighbors seamBlendNeighbors) int {
	if chunk == nil {
		return 0
	}
	hasAny := false
	for _, n := range neighbors {
		if n != nil {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return 0
	}

	minY := chunk.Dimension().MinY()
	maxY := minY + chunk.Dimension().Height()
	stoneState := registry.BlockStateIDs["minecraft:stone"]
	waterState := registry.BlockStateIDs["minecraft:water"]
	if stoneState == 0 {
		return 0
	}

	// 预先采样四条相邻旧区块边界的地表高度与表层方块，避免在 16x16 循环中反复加锁。
	type edgeSample struct {
		valid    bool
		solidY   int
		topState uint16
		hasWater bool
		waterY   int
	}
	var northEdge, southEdge, westEdge, eastEdge [16]edgeSample

	sampleCol := func(n *Chunk, lx, lz int) edgeSample {
		solidY, ok := n.TopSolidY(lx, lz)
		if !ok {
			return edgeSample{}
		}
		topState := n.GetBlockState(lx, solidY, lz)
		s := edgeSample{valid: true, solidY: solidY, topState: topState}
		// 检查紧邻旧区块地表上方是否有水体（用于湖泊/海洋接缝补水）
		for y := solidY + 1; y <= solidY+16 && y < maxY; y++ {
			st := n.GetBlockState(lx, y, lz)
			if registry.IsWaterState(st) {
				s.hasWater = true
				s.waterY = y
			} else if st != AirBlock {
				break
			}
		}
		return s
	}

	if neighbors[0] != nil {
		for x := 0; x < 16; x++ {
			northEdge[x] = sampleCol(neighbors[0], x, 15)
		}
	}
	if neighbors[1] != nil {
		for x := 0; x < 16; x++ {
			southEdge[x] = sampleCol(neighbors[1], x, 0)
		}
	}
	if neighbors[2] != nil {
		for z := 0; z < 16; z++ {
			westEdge[z] = sampleCol(neighbors[2], 15, z)
		}
	}
	if neighbors[3] != nil {
		for z := 0; z < 16; z++ {
			eastEdge[z] = sampleCol(neighbors[3], 0, z)
		}
	}

	// 余弦平滑权重：d=0 -> ~0.85, d=1 -> ~0.65, d=2 -> ~0.35, d=3 -> ~0.15。
	weightAt := func(d int) float64 {
		return 0.5 * (1.0 + math.Cos(math.Pi*float64(d+1)/float64(seamBlendWidth+1)))
	}

	modifiedCols := 0
	for lx := 0; lx < 16; lx++ {
		for lz := 0; lz < 16; lz++ {
			var weightSum, targetSum float64
			var maxWaterY int
			hasWaterTarget := false

			addEdge := func(dist int, s edgeSample) {
				if dist < 0 || dist >= seamBlendWidth || !s.valid {
					return
				}
				w := weightAt(dist)
				weightSum += w
				targetSum += w * float64(s.solidY)
				if s.hasWater && (!hasWaterTarget || s.waterY > maxWaterY) {
					hasWaterTarget = true
					maxWaterY = s.waterY
				}
			}

			addEdge(lz, northEdge[lx])
			addEdge(15-lz, southEdge[lx])
			addEdge(lx, westEdge[lz])
			addEdge(15-lx, eastEdge[lz])

			if weightSum <= 0 {
				continue
			}

			curY, ok := chunk.TopSolidY(lx, lz)
			if !ok {
				continue
			}
			// 混合目标高度：随权重在当前高度与邻边平均高度间插值。
			edgeAvgY := targetSum / weightSum
			blendFactor := math.Min(1.0, weightSum)
			targetY := int(math.Round(float64(curY)*(1.0-blendFactor) + edgeAvgY*blendFactor))
			if targetY < minY+2 {
				targetY = minY + 2
			}
			if targetY >= maxY-2 {
				targetY = maxY - 2
			}
			if targetY == curY {
				continue
			}

			surfaceState := chunk.GetBlockState(lx, curY, lz)
			if surfaceState == AirBlock {
				surfaceState = stoneState
			}
			fillerState := stoneState
			if curY-1 > minY {
				if below := chunk.GetBlockState(lx, curY-1, lz); below != AirBlock && !registry.IsWaterState(below) {
					fillerState = below
				}
			}

			if targetY > curY {
				// 抬升地形：用次表层填充并把表层方块移至 targetY。
				for y := curY; y < targetY; y++ {
					chunk.SetBlockState(lx, y, lz, fillerState)
				}
				chunk.SetBlockState(lx, targetY, lz, surfaceState)
				// 清理抬升位置上方可能残留的草/花等悬空装饰。
				for y := targetY + 1; y <= targetY+3 && y < maxY; y++ {
					if st := chunk.GetBlockState(lx, y, lz); st != AirBlock && !registry.IsWaterState(st) {
						chunk.SetBlockState(lx, y, lz, AirBlock)
					}
				}
			} else {
				// 降低地形：削去超出部分，并在邻边有水且低于水面时补水。
				for y := curY; y > targetY; y-- {
					if hasWaterTarget && y <= maxWaterY && waterState != 0 {
						chunk.SetBlockState(lx, y, lz, waterState)
					} else {
						chunk.SetBlockState(lx, y, lz, AirBlock)
					}
				}
				chunk.SetBlockState(lx, targetY, lz, surfaceState)
			}
			modifiedCols++
		}
	}

	return modifiedCols
}

// blendGeneratedChunkSeams 在启用接缝混合时，查找四个正交方向已加载或已落盘的旧区块
// （绝不递归生成新区块），对新生成区块执行 BlendChunkSeams。
func (w *World) blendGeneratedChunkSeams(chunk *Chunk) {
	if w == nil || chunk == nil || !w.seamBlend.Load() {
		return
	}
	offsets := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	var neighbors seamBlendNeighbors
	for i, off := range offsets {
		nx, nz := chunk.X+off[0], chunk.Z+off[1]
		pos := ChunkPos{X: nx, Z: nz}
		w.mu.RLock()
		n := w.chunks[pos]
		w.mu.RUnlock()
		if n == nil && w.dir != "" {
			if loaded, err := LoadChunk(w.dir, nx, nz); err == nil && loaded != nil {
				n = loaded
			}
		}
		neighbors[i] = n
	}
	BlendChunkSeams(chunk, neighbors)
}
