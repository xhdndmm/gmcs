//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"sync"
)

// endSpike 是 SpikeFeature.EndSpike：中心、半径、高度与是否带铁栏笼子。
type endSpike struct {
	centerX int
	centerZ int
	radius  int
	height  int
	guarded bool
}

var endSpikeCache struct {
	mu    sync.Mutex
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
	endSpikeCache.mu.Lock()
	defer endSpikeCache.mu.Unlock()
	if endSpikeCache.byKey == nil {
		endSpikeCache.byKey = make(map[int64][]endSpike)
	}
	if spikes, ok := endSpikeCache.byKey[key]; ok {
		return spikes
	}
	random := newLegacyRandom(key)
	order := make([]int, 10)
	for i := range order {
		order[i] = i
	}
	// Util.shuffledCopy：从末尾向前，j = nextInt(i)，交换 i-1 与 j。
	for i := len(order); i > 1; i-- {
		j := random.nextIntBounded(i)
		order[i-1], order[j] = order[j], order[i-1]
	}
	spikes := make([]endSpike, 10)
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
	return spikes
}

// placeEndSpikesInChunk 复刻 SpikeFeature.placeSpike 的方块写入部分：
// 半径内的黑曜石柱、柱顶以上 y>65 的空气清理，以及 guarded 柱子的铁栏笼。
func (r *Router) placeEndSpikesInChunk(chunk *GeneratedChunk) {
	if r.setting.Name != "minecraft:end" {
		return
	}
	for _, spike := range endSpikesForSeed(r.seed) {
		r.placeEndSpikeInChunk(chunk, spike)
	}
}

func (r *Router) placeEndSpikeInChunk(chunk *GeneratedChunk, spike endSpike) {
	minX, maxX := spike.centerX-spike.radius, spike.centerX+spike.radius
	minZ, maxZ := spike.centerZ-spike.radius, spike.centerZ+spike.radius
	if maxX < chunk.MinX || minX >= chunk.MinX+16 || maxZ < chunk.MinZ || minZ >= chunk.MinZ+16 {
		return
	}
	minY := r.setting.MinY
	maxY := minY + r.setting.Height - 1
	top := spike.height + 10
	if top > maxY {
		top = maxY
	}
	for x := minX; x <= maxX; x++ {
		for z := minZ; z <= maxZ; z++ {
			for y := minY; y <= top; y++ {
				if !chunk.InRange(x, y, z) {
					continue
				}
				dx, dz := x-spike.centerX, z-spike.centerZ
				if dx*dx+dz*dz <= spike.radius*spike.radius+1 && y < spike.height {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:obsidian"})
				} else if y > 65 {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
				}
			}
		}
	}
	// 柱顶基岩与火：原版在 (centerX, height, centerZ) 放基岩，
	// height+1 放火，水晶实体随后生成。
	if chunk.InRange(spike.centerX, spike.height, spike.centerZ) {
		chunk.SetBlock(spike.centerX, spike.height, spike.centerZ, SurfaceBlock{Name: "minecraft:bedrock"})
	}
	if chunk.InRange(spike.centerX, spike.height+1, spike.centerZ) {
		chunk.SetBlock(spike.centerX, spike.height+1, spike.centerZ, SurfaceBlock{Name: "minecraft:fire"})
	}
	if !spike.guarded {
		return
	}
	// 原版在柱顶 (height..height+3) 造 5×5 铁栏；这里只关心方块名与位置，
	// 连接方向属性对客户端渲染有影响，但缺省状态仍会在客户端重新计算。
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 0; dy <= 3; dy++ {
				if absInt(dx) != 2 && absInt(dz) != 2 && dy != 3 {
					continue
				}
				x, y, z := spike.centerX+dx, spike.height+dy, spike.centerZ+dz
				if chunk.InRange(x, y, z) {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:iron_bars"})
				}
			}
		}
	}
}
