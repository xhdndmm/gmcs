//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// maxRegionWorkers 限制区块生成 region worker 池的最大并发度，防止高核机器上
	// 过多常驻求值会话占用过多内存。
	maxRegionWorkers = 16
	// regionWorkerIdleTimeout 是工作协程空闲自动回收时间：空闲 2 秒后归还
	// 自身持有的 Router 会话并退出，避免闲置服务器常驻协程与大缓冲。
	regionWorkerIdleTimeout = 2 * time.Second
)

// regionBatchTask 描述一次提交到 regionWorkerPool 的工作窃取批次。
// 支持多个外部调用方并发调用 runBatch 而不互相阻塞或死锁。
type regionBatchTask struct {
	count int32
	next  atomic.Int32
	wg    sync.WaitGroup
	fn    func(session *Router, idx int)
}

var regionBatchTaskPool = sync.Pool{
	New: func() any {
		return &regionBatchTask{}
	},
}

type r1701WaveScratch struct {
	ints   []int
	coords []chunkCoord
}

var r1701WaveScratchPool = sync.Pool{
	New: func() any {
		return &r1701WaveScratch{}
	},
}

// regionWorkerPool 是跨区块复用的有界区块生成工作池：
//   - 每个常驻工作协程持有一份温热的 Router 会话（复用 Evaluator/Aquifer/BiomeSource 缓冲），
//     消除原先每个区块 3 次临时起停 goroutine 池与反复 NewSession/ReleaseSession 的开销；
//   - 通过原子游标（work-stealing）动态分配区块，消除森林/洞穴/海洋生成耗时不均造成的长尾；
//   - 调用线程自身参与执行当前批次，即使池中协程全忙也能零死锁推进。
type regionWorkerPool struct {
	root *Router

	mu         sync.Mutex
	maxWorkers int // 0 表示按默认核心数/配置计算；1 表示串行退化
	running    int
	active     int
	lastActive time.Time
	closed     bool
	tasks      chan *regionBatchTask
	lifecycle  sync.WaitGroup
}

func newRegionWorkerPool(root *Router) *regionWorkerPool {
	return &regionWorkerPool{root: root}
}

func (p *regionWorkerPool) setMaxWorkers(n int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if n < 0 {
		n = 0
	}
	if n > maxRegionWorkers {
		n = maxRegionWorkers
	}
	p.maxWorkers = n
	p.mu.Unlock()
}

func (p *regionWorkerPool) workerLimitLocked() int {
	if p.closed {
		return 1
	}
	if p.maxWorkers > 0 {
		return p.maxWorkers
	}
	n := runtime.GOMAXPROCS(0)
	if p.root != nil {
		if combined := p.root.featureRegionWorkers + p.root.basePrefetchWorkers; combined > 0 && combined < n {
			n = combined
		}
	}
	if n < 1 {
		return 1
	}
	if n > maxRegionWorkers {
		return maxRegionWorkers
	}
	return n
}

func (p *regionWorkerPool) workerLimit() int {
	if p == nil {
		return 1
	}
	p.mu.Lock()
	limit := p.workerLimitLocked()
	p.mu.Unlock()
	return limit
}

// runBatch 以有界工作窃取方式并行执行 [0, count) 索引任务。
// caller 会作为第 0 执行者直接参与窃取，无需额外借出一条会话。
func (p *regionWorkerPool) runBatch(caller *Router, count int, fn func(session *Router, idx int)) {
	if count <= 0 {
		return
	}
	if p == nil || count == 1 || (caller != nil && caller.inRegionWorker) {
		for i := 0; i < count; i++ {
			fn(caller, i)
		}
		return
	}

	p.mu.Lock()
	workers := p.workerLimitLocked()
	if p.closed || workers <= 1 {
		p.mu.Unlock()
		for i := 0; i < count; i++ {
			fn(caller, i)
		}
		return
	}
	helpers := workers - 1
	if helpers > count-1 {
		helpers = count - 1
	}
	if p.tasks == nil {
		p.tasks = make(chan *regionBatchTask, maxRegionWorkers*2)
	}
	p.active++
	p.lastActive = time.Now()
	needRunning := workers - 1
	for p.running < needRunning {
		p.running++
		p.lifecycle.Add(1)
		go p.workerLoop()
	}
	tasksCh := p.tasks
	p.mu.Unlock()

	task := regionBatchTaskPool.Get().(*regionBatchTask)
	task.count = int32(count)
	task.next.Store(0)
	task.fn = fn

	// 非阻塞派发最多 helpers 个协作名额；若池中协程已被其他并发调用占满，
	// 当前调用方仍会在下方循环里窃取剩余项，绝不死锁。
	for i := 0; i < helpers; i++ {
		task.wg.Add(1)
		select {
		case tasksCh <- task:
		default:
			task.wg.Done()
			i = helpers
		}
	}

	// 调用线程直接参与窃取执行。
	for {
		idx := int(task.next.Add(1) - 1)
		if idx >= count {
			break
		}
		fn(caller, idx)
	}
	task.wg.Wait()
	task.fn = nil
	regionBatchTaskPool.Put(task)

	p.mu.Lock()
	p.active--
	p.lastActive = time.Now()
	p.mu.Unlock()
}

func (p *regionWorkerPool) workerLoop() {
	defer p.lifecycle.Done()
	session := p.root.NewSession()
	session.inRegionWorker = true
	defer p.root.ReleaseSession(session)

	timer := time.NewTimer(regionWorkerIdleTimeout)
	defer timer.Stop()

	for {
		select {
		case task, ok := <-p.tasks:
			if !ok {
				return
			}
			for {
				idx := int(task.next.Add(1) - 1)
				if idx >= int(task.count) {
					break
				}
				task.fn(session, idx)
			}
			task.wg.Done()
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(regionWorkerIdleTimeout)
		case <-timer.C:
			p.mu.Lock()
			if len(p.tasks) == 0 && p.active == 0 && time.Since(p.lastActive) >= regionWorkerIdleTimeout {
				p.running--
				p.mu.Unlock()
				return
			}
			p.mu.Unlock()
			timer.Reset(regionWorkerIdleTimeout)
		}
	}
}

// close 幂等停止所有 region worker 并等待它们归还会话后退出。
func (p *regionWorkerPool) close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	if p.tasks != nil {
		close(p.tasks)
	}
	p.mu.Unlock()
	p.lifecycle.Wait()
}

// SetRegionWorkerPool 配置区块生成 region worker 池的最大并发数：
//   - 0：使用默认并发度（按 GOMAXPROCS 与配置上限夹紧到 [1, 16]）；
//   - 1：退化为单线程串行执行（用于同机 A/B benchmark 对照）。
func (r *Router) SetRegionWorkerPool(workers int) {
	if r == nil || r.regionPool == nil {
		return
	}
	r.regionPool.setMaxWorkers(workers)
}

// Close 停止 Router 持有的持久化 region worker 池并等待退出（幂等）。
func (r *Router) Close() {
	if r == nil || r.regionPool == nil {
		return
	}
	r.regionPool.close()
}

// GenerateRegion 使用持久化 regionWorkerPool 批量生成 [minChunkX..minChunkX+width-1] ×
// [minChunkZ..minChunkZ+height-1] 区域内的完整区块，返回按 (x 外层, z 内层) 排序的区块切片。
//
// 相比逐块调用 GenerateChunk，GenerateRegion 按四阶段去重调度：
//  1. 一次性去重并并行生成整个外扩邻域（radius=3）缺失的基础地形快照；
//  2. 并行计算 (width+2)×(height+2) 区域的独立地物结果（ensureFeatureResult）；
//  3. 并行计算 (width+2)×(height+2) 区域的顺序精炼结果（ensureRefined2FeatureResult）；
//  4. 并行组装 width×height 个最终区块（直接命中前三阶段缓存，含结构与流体后处理）。
//
// 所有阶段均为纯确定性，产出与逐块 GenerateChunk 逐方块一致。
func (r *Router) GenerateRegion(minChunkX, minChunkZ, width, height int, withStructures bool) ([]*GeneratedChunk, error) {
	if width <= 0 || height <= 0 {
		return nil, nil
	}
	const (
		maxGenerateRegionDim    = 256
		maxGenerateRegionChunks = 4096
	)
	if width > maxGenerateRegionDim || height > maxGenerateRegionDim || int64(width)*int64(height) > maxGenerateRegionChunks {
		return nil, fmt.Errorf("区域生成尺寸 %dx%d 超过安全上限", width, height)
	}
	if _, err := r.Biomes(); err != nil {
		return nil, err
	}

	total := width * height
	results := make([]*GeneratedChunk, total)

	if r.biomeFeaturesEnabled && r.features != nil && r.featureCache != nil && r.regionsEnabled {
		// 阶段 1：去重预热核心邻域（basePad=2）缺失的基础地形快照，既避免越过
		// baseChunkCache 容量上限导致提前淘汰重算，又能让阶段 2 全部命中缓存。
		if r.baseChunkCache != nil {
			const basePad = 2
			baseKeys := make([]chunkCoord, 0, (width+2*basePad)*(height+2*basePad))
			for x := minChunkX - basePad; x < minChunkX+width+basePad; x++ {
				for z := minChunkZ - basePad; z < minChunkZ+height+basePad; z++ {
					key := chunkCoord{x: x, z: z}
					if r.baseChunkCache.getCompact(key) == nil {
						baseKeys = append(baseKeys, key)
					}
				}
			}
			r.regionPool.runBatch(r, len(baseKeys), func(session *Router, idx int) {
				key := baseKeys[idx]
				session.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
					generated, _, err := session.generateBaseChunk(key.x, key.z)
					if err != nil {
						return nil
					}
					return generated
				})
			})
		}

		// 阶段 2：按 3*x+z 波前并行计算 (width+2)×(height+2) 的单遍因果地物结果：
		// 同一波前内任意两块互不依赖（collectCausalNetherPrior 仅读取 dx∈[-2,0],
		// dz∈[-2,2] 且更早的块，其 3*dx+dz <= -1），与逐块 (x,z) 递增顺序逐方块完全一致。
		minFeatX := minChunkX - 1
		maxFeatX := minChunkX + width
		minFeatZ := minChunkZ - 1
		maxFeatZ := minChunkZ + height
		totalFeat := (width + 2) * (height + 2)
		minWave := 3*minFeatX + minFeatZ
		maxWave := 3*maxFeatX + maxFeatZ
		numWaves := maxWave - minWave + 1
		waveBufPtr := r1701WaveScratchPool.Get().(*r1701WaveScratch)
		needInts := numWaves*2 + 1
		if cap(waveBufPtr.ints) < needInts {
			waveBufPtr.ints = make([]int, needInts)
		} else {
			waveBufPtr.ints = waveBufPtr.ints[:needInts]
			clear(waveBufPtr.ints)
		}
		if cap(waveBufPtr.coords) < totalFeat {
			waveBufPtr.coords = make([]chunkCoord, totalFeat)
		} else {
			waveBufPtr.coords = waveBufPtr.coords[:totalFeat]
		}
		counts := waveBufPtr.ints[:numWaves]
		offsets := waveBufPtr.ints[numWaves:]
		ordered := waveBufPtr.coords
		for x := minFeatX; x <= maxFeatX; x++ {
			base := 3*x - minWave
			for z := minFeatZ; z <= maxFeatZ; z++ {
				counts[base+z]++
			}
		}
		for i, c := range counts {
			offsets[i+1] = offsets[i] + c
		}
		copy(counts, offsets[:numWaves])
		for x := minFeatX; x <= maxFeatX; x++ {
			base := 3*x - minWave
			for z := minFeatZ; z <= maxFeatZ; z++ {
				w := base + z
				ordered[counts[w]] = chunkCoord{x: x, z: z}
				counts[w]++
			}
		}
		for w := 0; w < numWaves; w++ {
			waveKeys := ordered[offsets[w]:offsets[w+1]]
			if len(waveKeys) == 0 {
				continue
			}
			if len(waveKeys) == 1 {
				_ = r.ensureCausalNetherFeatureResult(waveKeys[0].x, waveKeys[0].z, nil)
				continue
			}
			r.regionPool.runBatch(r, len(waveKeys), func(session *Router, idx int) {
				key := waveKeys[idx]
				_ = session.ensureCausalNetherFeatureResult(key.x, key.z, nil)
			})
		}
		r1701WaveScratchPool.Put(waveBufPtr)
	}

	// 阶段 4：并行组装所有目标区块（命中缓存 + 结构 + 流体后处理）。
	var firstErr error
	var errMu sync.Mutex
	r.regionPool.runBatch(r, total, func(session *Router, idx int) {
		dx := idx / height
		dz := idx % height
		cx := minChunkX + dx
		cz := minChunkZ + dz
		chunk, err := session.generateChunkInternal(cx, cz, withStructures)
		if err != nil {
			errMu.Lock()
			if firstErr == nil {
				firstErr = fmt.Errorf("生成区块 (%d,%d) 失败：%w", cx, cz, err)
			}
			errMu.Unlock()
			return
		}
		results[idx] = chunk
	})
	if firstErr != nil {
		for _, ch := range results {
			if ch != nil {
				ch.Release()
			}
		}
		return nil, firstErr
	}
	return results, nil
}
