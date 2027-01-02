//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"sync"
	"sync/atomic"
)

// endSpike 是 SpikeFeature.EndSpike：中心、半径、高度与是否带铁栏笼子。
type endSpike struct {
	centerX int
	centerZ int
	radius  int
	height  int
	guarded bool
}

var (
	endSpikeObsidian = SurfaceBlock{Name: "minecraft:obsidian"}
	endSpikeBedrock  = SurfaceBlock{Name: "minecraft:bedrock"}
	endSpikeFire     = SurfaceBlock{Name: "minecraft:fire"}
	endSpikeIronBars = SurfaceBlock{Name: "minecraft:iron_bars"}
)

type r1902EndSpikeBlockIDs struct {
	obsidian uint16
	bedrock  uint16
	fire     uint16
	ironBars uint16
}

var r1902EndSpikeIDs = sync.OnceValue(func() r1902EndSpikeBlockIDs {
	return r1902EndSpikeBlockIDs{
		obsidian: internBlock(endSpikeObsidian),
		bedrock:  internBlock(endSpikeBedrock),
		fire:     internBlock(endSpikeFire),
		ironBars: internBlock(endSpikeIronBars),
	}
})

type r1902EndSpikesEntry struct {
	key    int64
	spikes []endSpike
}

var r1902LastEndSpikes atomic.Pointer[r1902EndSpikesEntry]

var endSpikeCache struct {
	mu    sync.RWMutex
	byKey map[int64][]endSpike
}

// endSpikesForSeed 复刻 SpikeFeature$SpikeCacheLoader.load：
//
//	random = RandomSource.create(seed)
//	key = random.nextLong() & 0xFFFF
//	cache key -> RandomSource.create(key) 洗牌 0..9
//
// 每个 spike 的角度为 2*(-π + 0.314159...*i)，半径 42；洗牌值决定
// radius（2 + j/3）、height（76 + j*3）与 guarded（j==1/2）。
func endSpikesForSeed(seed int64) []endSpike {
	key := newLegacyRandom(seed).nextLong() & 0xFFFF
	if last := r1902LastEndSpikes.Load(); last != nil && last.key == key {
		return last.spikes
	}
	endSpikeCache.mu.RLock()
	spikes, ok := endSpikeCache.byKey[key]
	endSpikeCache.mu.RUnlock()
	if ok {
		r1902LastEndSpikes.Store(&r1902EndSpikesEntry{key: key, spikes: spikes})
		return spikes
	}
	endSpikeCache.mu.Lock()
	defer endSpikeCache.mu.Unlock()
	if endSpikeCache.byKey == nil {
		endSpikeCache.byKey = make(map[int64][]endSpike)
	}
	if spikes, ok = endSpikeCache.byKey[key]; ok {
		r1902LastEndSpikes.Store(&r1902EndSpikesEntry{key: key, spikes: spikes})
		return spikes
	}
	random := newLegacyRandom(key)
	var order [10]int
	for i := range order {
		order[i] = i
	}
	// Util.shuffledCopy：从末尾向前，j = nextInt(i)，交换 i-1 与 j。
	for i := len(order); i > 1; i-- {
		j := random.nextIntBounded(i)
		order[i-1], order[j] = order[j], order[i-1]
	}
	spikes = make([]endSpike, 10)
	for i := 0; i < 10; i++ {
		angle := 2 * (-math.Pi + 0.3141592653589793*float64(i))
		centerX := int(math.Floor(42 * math.Cos(angle)))
		centerZ := int(math.Floor(42 * math.Sin(angle)))
		j := order[i]
		spikes[i] = endSpike{
			centerX: centerX,
			centerZ: centerZ,
			radius:  2 + j/3,
			height:  76 + j*3,
			guarded: j == 1 || j == 2,
		}
	}
	endSpikeCache.byKey[key] = spikes
	r1902LastEndSpikes.Store(&r1902EndSpikesEntry{key: key, spikes: spikes})
	return spikes
}

func (r *Router) placeEndSpikeInChunk(chunk *GeneratedChunk, spike endSpike) {
	if r == nil || chunk == nil {
		return
	}
	minX, maxX := spike.centerX-spike.radius, spike.centerX+spike.radius
	minZ, maxZ := spike.centerZ-spike.radius, spike.centerZ+spike.radius
	if maxX < chunk.MinX || minX >= chunk.MinX+16 || maxZ < chunk.MinZ || minZ >= chunk.MinZ+16 {
		return
	}
	startX := max(minX, chunk.MinX)
	endX := min(maxX, chunk.MinX+15)
	startZ := max(minZ, chunk.MinZ)
	endZ := min(maxZ, chunk.MinZ+15)

	minY := max(r.setting.MinY, chunk.MinY)
	maxY := min(r.setting.MinY+r.setting.Height-1, chunk.MinY+chunk.Height-1)
	top := spike.height + 10
	if top > maxY {
		top = maxY
	}
	radiusSqPlus1 := spike.radius*spike.radius + 1
	obsidianTop := spike.height - 1
	if obsidianTop > top {
		obsidianTop = top
	}
	airStart := 66
	if airStart < minY {
		airStart = minY
	}
	obsidianAirStart := spike.height
	if obsidianAirStart < airStart {
		obsidianAirStart = airStart
	}

	ids := r1902EndSpikeIDs()
	noCapture := chunk.capture == nil && chunk.captureCompact == nil
	if noCapture {
		for x := startX; x <= endX; x++ {
			dx := x - spike.centerX
			dx2 := dx * dx
			for z := startZ; z <= endZ; z++ {
				dz := z - spike.centerZ
				if dx2+dz*dz <= radiusSqPlus1 {
					for y := minY; y <= obsidianTop; y++ {
						chunk.setBlockIDInRange(x, y, z, ids.obsidian)
					}
					for y := obsidianAirStart; y <= top; y++ {
						chunk.setBlockIDInRange(x, y, z, blockIDAir)
					}
				} else {
					for y := airStart; y <= top; y++ {
						chunk.setBlockIDInRange(x, y, z, blockIDAir)
					}
				}
			}
		}
	} else {
		for x := startX; x <= endX; x++ {
			dx := x - spike.centerX
			dx2 := dx * dx
			for z := startZ; z <= endZ; z++ {
				dz := z - spike.centerZ
				if dx2+dz*dz <= radiusSqPlus1 {
					for y := minY; y <= obsidianTop; y++ {
						chunk.SetBlockID(x, y, z, ids.obsidian)
					}
					for y := obsidianAirStart; y <= top; y++ {
						chunk.SetBlockID(x, y, z, blockIDAir)
					}
				} else {
					for y := airStart; y <= top; y++ {
						chunk.SetBlockID(x, y, z, blockIDAir)
					}
				}
			}
		}
	}
	// 柱顶基岩与火：原版在 (centerX, height, centerZ) 放基岩，
	// height+1 放火，水晶实体随后生成。
	if chunk.InRange(spike.centerX, spike.height, spike.centerZ) {
		if noCapture {
			chunk.setBlockIDInRange(spike.centerX, spike.height, spike.centerZ, ids.bedrock)
		} else {
			chunk.SetBlockID(spike.centerX, spike.height, spike.centerZ, ids.bedrock)
		}
	}
	if chunk.InRange(spike.centerX, spike.height+1, spike.centerZ) {
		if noCapture {
			chunk.setBlockIDInRange(spike.centerX, spike.height+1, spike.centerZ, ids.fire)
		} else {
			chunk.SetBlockID(spike.centerX, spike.height+1, spike.centerZ, ids.fire)
		}
	}
	if !spike.guarded {
		return
	}
	// 原版在柱顶 (height..height+3) 造 5×5 铁栏；这里只关心方块名与位置，
	// 连接方向属性对客户端渲染有影响，但缺省状态仍会在客户端重新计算。
	cMinX := max(-2, chunk.MinX-spike.centerX)
	cMaxX := min(2, chunk.MinX+15-spike.centerX)
	cMinZ := max(-2, chunk.MinZ-spike.centerZ)
	cMaxZ := min(2, chunk.MinZ+15-spike.centerZ)
	cMinY := max(0, chunk.MinY-spike.height)
	cMaxY := min(3, chunk.MinY+chunk.Height-1-spike.height)
	for dx := cMinX; dx <= cMaxX; dx++ {
		edgeX := dx == -2 || dx == 2
		x := spike.centerX + dx
		for dz := cMinZ; dz <= cMaxZ; dz++ {
			edgeXZ := edgeX || dz == -2 || dz == 2
			z := spike.centerZ + dz
			for dy := cMinY; dy <= cMaxY; dy++ {
				if !edgeXZ && dy != 3 {
					continue
				}
				if noCapture {
					chunk.setBlockIDInRange(x, spike.height+dy, z, ids.ironBars)
				} else {
					chunk.SetBlockID(x, spike.height+dy, z, ids.ironBars)
				}
			}
		}
	}
}
