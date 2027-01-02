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

// seamBlendWeights 预计算 d=0..seamBlendWidth-1 的余弦平滑权重：
// d=0 -> ~0.85, d=1 -> ~0.65, d=2 -> ~0.35, d=3 -> ~0.15。
var seamBlendWeights = func() [seamBlendWidth]float64 {
	var w [seamBlendWidth]float64
	for d := 0; d < seamBlendWidth; d++ {
		w[d] = 0.5 * (1.0 + math.Cos(math.Pi*float64(d+1)/float64(seamBlendWidth+1)))
	}
	return w
}()

type seamEdgeSample struct {
	valid    bool
	solidY   int
	topState uint16
	hasWater bool
	waterY   int
}

func sampleSeamEdge(n *Chunk, fixedAxis int, maxY int, northSouth bool) [16]seamEdgeSample {
	var edge [16]seamEdgeSample
	if n == nil {
		return edge
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	for i := 0; i < 16; i++ {
		lx, lz := i, fixedAxis
		if !northSouth {
			lx, lz = fixedAxis, i
		}
		var solidValue int16
		if n.heights != nil {
			solidValue = n.heights.solid[(lz<<4)|lx]
		}
		if solidValue == 0 {
			_, solidValue = n.computeColumnLocked(lx, lz)
		}
		if solidValue <= 0 {
			continue
		}
		solidY := WorldMinY + int(solidValue) - 1
		s := seamEdgeSample{
			valid:    true,
			solidY:   solidY,
			topState: n.getBlockStateLocked(lx, solidY, lz),
		}
		// 检查紧邻旧区块地表上方是否有水体（用于湖泊/海洋接缝补水）
		for y := solidY + 1; y <= solidY+16 && y < maxY; y++ {
			st := n.getBlockStateLocked(lx, y, lz)
			if registry.IsWaterState(st) {
				s.hasWater = true
				s.waterY = y
			} else if st != AirBlock {
				break
			}
		}
		edge[i] = s
	}
	return edge
}

func setBlockStateLocked(c *Chunk, x, y, z int, state uint16) {
	sectionIndex, ok := SectionIndex(y)
	if !ok {
		return
	}
	s := c.sections[sectionIndex]
	if s == nil {
		if state == AirBlock {
			return
		}
		s = &section{}
		c.sections[sectionIndex] = s
	}
	localY := y - (WorldMinY + sectionIndex*SectionSize)
	if _, changed := s.swapBlock(blockIndex(x, localY, z), state); !changed {
		return
	}
	c.revision++
	if c.heights != nil {
		column := (z << 4) | x
		c.heights.top[column] = 0
		c.heights.solid[column] = 0
	}
}

// BlendChunkSeams 在新生成的区块与已存在的相邻旧区块之间执行边缘地形高度平滑过渡。
// 返回实际修改过的列数（0 表示无相邻旧区块或高度已一致）。
func BlendChunkSeams(chunk *Chunk, neighbors seamBlendNeighbors) int {
	if chunk == nil {
		return 0
	}
	if neighbors[0] == nil && neighbors[1] == nil && neighbors[2] == nil && neighbors[3] == nil {
		return 0
	}

	minY := chunk.Dimension().MinY()
	maxY := minY + chunk.Dimension().Height()
	stoneState := registry.BlockStateIDs["minecraft:stone"]
	waterState := registry.BlockStateIDs["minecraft:water"]
	if stoneState == 0 {
		return 0
	}

	// 预先采样四条相邻旧区块边界（每个邻居仅加一次读锁，且在锁目标区块之前完成）。
	northEdge := sampleSeamEdge(neighbors[0], 15, maxY, true)
	southEdge := sampleSeamEdge(neighbors[1], 0, maxY, true)
	westEdge := sampleSeamEdge(neighbors[2], 15, maxY, false)
	eastEdge := sampleSeamEdge(neighbors[3], 0, maxY, false)

	chunk.mu.Lock()
	defer chunk.mu.Unlock()

	modifiedCols := 0
	for lx := 0; lx < 16; lx++ {
		inInteriorX := lx >= seamBlendWidth && lx < 16-seamBlendWidth
		for lz := 0; lz < 16; lz++ {
			if inInteriorX && lz >= seamBlendWidth && lz < 16-seamBlendWidth {
				continue
			}
			var weightSum, targetSum float64
			var maxWaterY int
			hasWaterTarget := false

			if lz < seamBlendWidth {
				if s := northEdge[lx]; s.valid {
					w := seamBlendWeights[lz]
					weightSum += w
					targetSum += w * float64(s.solidY)
					if s.hasWater && (!hasWaterTarget || s.waterY > maxWaterY) {
						hasWaterTarget = true
						maxWaterY = s.waterY
					}
				}
			}
			if d := 15 - lz; d < seamBlendWidth {
				if s := southEdge[lx]; s.valid {
					w := seamBlendWeights[d]
					weightSum += w
					targetSum += w * float64(s.solidY)
					if s.hasWater && (!hasWaterTarget || s.waterY > maxWaterY) {
						hasWaterTarget = true
						maxWaterY = s.waterY
					}
				}
			}
			if lx < seamBlendWidth {
				if s := westEdge[lz]; s.valid {
					w := seamBlendWeights[lx]
					weightSum += w
					targetSum += w * float64(s.solidY)
					if s.hasWater && (!hasWaterTarget || s.waterY > maxWaterY) {
						hasWaterTarget = true
						maxWaterY = s.waterY
					}
				}
			}
			if d := 15 - lx; d < seamBlendWidth {
				if s := eastEdge[lz]; s.valid {
					w := seamBlendWeights[d]
					weightSum += w
					targetSum += w * float64(s.solidY)
					if s.hasWater && (!hasWaterTarget || s.waterY > maxWaterY) {
						hasWaterTarget = true
						maxWaterY = s.waterY
					}
				}
			}

			if weightSum <= 0 {
				continue
			}

			col := chunk.columnLocked(lx, lz)
			if !col.HasSolid {
				continue
			}
			curY := col.SolidY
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

			surfaceState := chunk.getBlockStateLocked(lx, curY, lz)
			if surfaceState == AirBlock {
				surfaceState = stoneState
			}
			fillerState := stoneState
			if curY-1 > minY {
				if below := chunk.getBlockStateLocked(lx, curY-1, lz); below != AirBlock && !registry.IsWaterState(below) {
					fillerState = below
				}
			}

			if targetY > curY {
				// 抬升地形：用次表层填充并把表层方块移至 targetY。
				for y := curY; y < targetY; y++ {
					setBlockStateLocked(chunk, lx, y, lz, fillerState)
				}
				setBlockStateLocked(chunk, lx, targetY, lz, surfaceState)
				// 清理抬升位置上方可能残留的草/花等悬空装饰。
				for y := targetY + 1; y <= targetY+3 && y < maxY; y++ {
					if st := chunk.getBlockStateLocked(lx, y, lz); st != AirBlock && !registry.IsWaterState(st) {
						setBlockStateLocked(chunk, lx, y, lz, AirBlock)
					}
				}
			} else {
				// 降低地形：削去超出部分，并在邻边有水且低于水面时补水。
				for y := curY; y > targetY; y-- {
					if hasWaterTarget && y <= maxWaterY && waterState != 0 {
						setBlockStateLocked(chunk, lx, y, lz, waterState)
					} else {
						setBlockStateLocked(chunk, lx, y, lz, AirBlock)
					}
				}
				setBlockStateLocked(chunk, lx, targetY, lz, surfaceState)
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
	w.mu.RLock()
	for i, off := range offsets {
		neighbors[i] = w.chunks[ChunkPos{X: chunk.X + off[0], Z: chunk.Z + off[1]}]
	}
	w.mu.RUnlock()
	if w.dir != "" {
		for i, off := range offsets {
			if neighbors[i] != nil {
				continue
			}
			if loaded, err := LoadChunk(w.dir, chunk.X+off[0], chunk.Z+off[1]); err == nil && loaded != nil {
				neighbors[i] = loaded
			}
		}
	}
	BlendChunkSeams(chunk, neighbors)
}
