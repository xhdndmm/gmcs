//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	// aiParallelMinMobs 是启用跨生物并行预计算的最低存活生物数量；
	// 低于此阈值直接在 tick 线程串行执行，避免无谓的同步开销。
	aiParallelMinMobs = 16
	// aiParallelMinChunk 是单个并行分区最少包含的生物数，避免过细切分。
	aiParallelMinChunk = 8
	// maxAIParallelWorkers 限制 AI 工作池的最大并发度，防止高核机器过度竞争世界读锁。
	maxAIParallelWorkers = 16
	// aiWorkerIdleTimeout 是工作协程空闲退出时间：活跃 tick（20 TPS = 50ms）
	// 期间持续复用，空闲或测试未调用 Serve 关闭时自动回收，避免 goroutine 泄漏。
	aiWorkerIdleTimeout = 2 * time.Second
)

const (
	aiStateFlagDoor uint8 = 1 << iota
	aiStateFlagFenceGate
	aiStateFlagTrapdoor
	aiStateFlagLavaCauldron
	aiStateFlagWaterCauldron
	aiStateFlagPiglinRepellent
	aiStateFlagBed
	aiStateFlagWorkstation
)

const aiStateFlagOpenableMask = aiStateFlagDoor | aiStateFlagFenceGate | aiStateFlagTrapdoor

const (
	aiOpenableFlagDoorOpen uint8 = 1 << iota
	aiOpenableFlagDoorIron
	aiOpenableFlagDoorUpper
	aiOpenableFlagFenceGateOpen
	aiOpenableFlagTrapdoorOpen
	aiOpenableFlagTrapdoorClosedBottom
)

var (
	aiStateFlagsOnce sync.Once
	aiStateFlags     []uint8
	aiOpenableFlags  []uint8
)

func getAIStateFlags() []uint8 {
	aiStateFlagsOnce.Do(func() {
		const maxStates = 1 << 16
		var tmp [maxStates]uint8
		var openTmp [maxStates]uint8
		maxIdx := 0
		for st := 1; st < maxStates; st++ {
			name, ok := registry.BlockNameByState(uint16(st))
			if !ok {
				continue
			}
			var f uint8
			var of uint8
			if _, ok := registry.PlacementDoors[name]; ok {
				f |= aiStateFlagDoor
				if isIronDoorName(name) {
					of |= aiOpenableFlagDoorIron
				}
				if entry, ok := r1607LookupDoor(uint16(st)); ok && entry.name == name && entry.variant <= 2 {
					if entry.half == 1 {
						of |= aiOpenableFlagDoorUpper
					}
					if entry.variant == 2 {
						of |= aiOpenableFlagDoorOpen
					}
				}
			}
			if _, ok := registry.PlacementFenceGates[name]; ok {
				f |= aiStateFlagFenceGate
				state := uint16(st)
				if openTable, ok := registry.PlacementFenceGatesOpen[name]; ok {
					for inWall := 0; inWall < 2; inWall++ {
						for facing := 0; facing < 4; facing++ {
							if openTable[inWall][facing] == state {
								of |= aiOpenableFlagFenceGateOpen
							}
						}
					}
				}
				if powTable, ok := registry.PlacementFenceGatesPowered[name]; ok {
					for inWall := 0; inWall < 2; inWall++ {
						for facing := 0; facing < 4; facing++ {
							if powTable[inWall][facing] == state {
								of |= aiOpenableFlagFenceGateOpen
							}
						}
					}
				}
			}
			if trapTable, ok := registry.PlacementTrapdoors[name]; ok {
				f |= aiStateFlagTrapdoor
				state := uint16(st)
				for facing := 0; facing < 4; facing++ {
					if trapTable[0][facing] == state {
						of |= aiOpenableFlagTrapdoorClosedBottom
					}
				}
				if cpTable, ok := registry.PlacementTrapdoorsClosedPowered[name]; ok {
					for facing := 0; facing < 4; facing++ {
						if cpTable[0][facing] == state {
							of |= aiOpenableFlagTrapdoorClosedBottom
						}
					}
				}
				if openTable, ok := registry.PlacementTrapdoorsOpen[name]; ok {
					for half := 0; half < 2; half++ {
						for facing := 0; facing < 4; facing++ {
							if openTable[half][facing] == state {
								of |= aiOpenableFlagTrapdoorOpen
							}
						}
					}
				}
				if powTable, ok := registry.PlacementTrapdoorsPowered[name]; ok {
					for half := 0; half < 2; half++ {
						for facing := 0; facing < 4; facing++ {
							if powTable[half][facing] == state {
								of |= aiOpenableFlagTrapdoorOpen
							}
						}
					}
				}
			}
			switch name {
			case "minecraft:lava_cauldron":
				f |= aiStateFlagLavaCauldron
			case "minecraft:water_cauldron":
				f |= aiStateFlagWaterCauldron
			}
			if piglinRepellentBlock(name) {
				f |= aiStateFlagPiglinRepellent
			}
			if _, ok := registry.PlacementBeds[name]; ok {
				f |= aiStateFlagBed
			}
			if _, ok := jobSiteProfession(name); ok {
				f |= aiStateFlagWorkstation
			}
			if f != 0 {
				tmp[st] = f
				openTmp[st] = of
				maxIdx = st
			}
		}
		if maxIdx > 0 {
			aiStateFlags = make([]uint8, maxIdx+1)
			copy(aiStateFlags, tmp[:maxIdx+1])
			aiOpenableFlags = make([]uint8, maxIdx+1)
			copy(aiOpenableFlags, openTmp[:maxIdx+1])
		}
	})
	return aiStateFlags
}

func getAIOpenableFlags() []uint8 {
	_ = getAIStateFlags()
	return aiOpenableFlags
}

func aiStateFlagOf(state uint16) uint8 {
	flags := getAIStateFlags()
	if int(state) >= len(flags) {
		return 0
	}
	return flags[state]
}

func aiOpenableFlagOf(state uint16) uint8 {
	flags := getAIOpenableFlags()
	if int(state) >= len(flags) {
		return 0
	}
	return flags[state]
}

// aiPathScratch holds worker-local reusable pathfinding state and closures so
// per-mob A* calls avoid allocating new closures for every mob each tick.
type aiPathScratch struct {
	s             *Server
	reader        aiChunkReader
	m             *mob
	amphibious    bool
	openDoors     bool
	height        int
	feetBlock     int
	rangeY0       int
	rangeLen      int
	flags         []uint8
	openableFlags []uint8

	gridFn     world.PathGrid
	openableFn world.PathOpenable
	costFn     world.PathCostFunc
}

func (ps *aiPathScratch) ensureClosures() {
	if ps.gridFn != nil {
		return
	}
	ps.flags = getAIStateFlags()
	ps.openableFlags = getAIOpenableFlags()
	ps.gridFn = func(x, z int) (int, bool) {
		c := ps.reader.chunkAt(x>>4, z>>4)
		if c == nil {
			return 0, false
		}
		var rangeBuf [10]uint16
		var bodyBuf [6]uint16
		probeRange := rangeBuf[:ps.rangeLen]
		localX, localZ := x&15, z&15
		_, feet, walkable := c.SurfaceColumnProbe(localX, localZ, ps.amphibious, ps.rangeY0, probeRange, ps.height, bodyBuf[:])

		var hasOpenable uint8
		flags := ps.flags
		flagsLen := len(flags)
		for _, st := range probeRange {
			if st != world.AirBlock && int(st) < flagsLen {
				hasOpenable |= flags[st]
			}
		}
		if hasOpenable&aiStateFlagOpenableMask != 0 {
			openFlags := ps.openableFlags
			openLen := len(openFlags)
			feetBlock := ps.feetBlock
			openDoors := ps.openDoors
			if hasOpenable&aiStateFlagDoor != 0 {
				doorStart := feetBlock + 2
				for y := doorStart; y >= doorStart-4 && y >= world.WorldMinY; y-- {
					state := probeOrChunkBlock(c, localX, y, localZ, ps.rangeY0, probeRange)
					if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
						continue
					}
					var of uint8
					if int(state) < openLen {
						of = openFlags[state]
					}
					dy := y
					if of&aiOpenableFlagDoorUpper != 0 {
						dy--
						state = probeOrChunkBlock(c, localX, dy, localZ, ps.rangeY0, probeRange)
						if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
							break
						}
						if int(state) < openLen {
							of = openFlags[state]
						} else {
							of = 0
						}
					}
					if of&aiOpenableFlagDoorOpen != 0 || (openDoors && of&aiOpenableFlagDoorIron == 0) {
						return dy, true
					}
					return 0, false
				}
			}
			if hasOpenable&aiStateFlagFenceGate != 0 {
				gateStart := feetBlock + 1
				for y := gateStart; y >= gateStart-2 && y >= world.WorldMinY; y-- {
					state := probeOrChunkBlock(c, localX, y, localZ, ps.rangeY0, probeRange)
					if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagFenceGate == 0 {
						continue
					}
					if (int(state) < openLen && openFlags[state]&aiOpenableFlagFenceGateOpen != 0) || openDoors {
						return y, true
					}
					return 0, false
				}
			}
			if hasOpenable&aiStateFlagTrapdoor != 0 {
				for y := feetBlock + ps.height - 1; y >= feetBlock && y >= world.WorldMinY; y-- {
					state := probeOrChunkBlock(c, localX, y, localZ, ps.rangeY0, probeRange)
					if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagTrapdoor == 0 {
						continue
					}
					var of uint8
					if int(state) < openLen {
						of = openFlags[state]
					}
					if of&aiOpenableFlagTrapdoorOpen == 0 && of&aiOpenableFlagTrapdoorClosedBottom != 0 {
						top := float64(y) + trapdoorSlabHeight
						if top <= float64(feetBlock)+mobStepHeight {
							return y, true
						}
					}
					return 0, false
				}
			}
		}

		if !walkable {
			return 0, false
		}
		for i := 0; i < ps.height; i++ {
			var state uint16
			if i < len(bodyBuf) {
				state = bodyBuf[i]
			} else {
				state = c.GetBlockState(localX, feet+i, localZ)
			}
			if state == world.AirBlock {
				continue
			}
			if !ps.s.mobPathBodyPassable(state, ps.amphibious) {
				return 0, false
			}
		}
		return feet, true
	}
	ps.openableFn = func(x, z int) bool {
		feetBlock := ps.feetBlock
		flags := ps.flags
		flagsLen := len(flags)
		openFlags := ps.openableFlags
		openLen := len(openFlags)
		lowY := feetBlock - 3
		highY := feetBlock + 2
		var colBuf [6]uint16
		n := ps.reader.loadedColumn(x, lowY, highY, z, colBuf[:])
		if n == 0 {
			return false
		}
		doorStart := feetBlock + 2
		for y := doorStart; y >= doorStart-4 && y >= world.WorldMinY; y-- {
			idx := y - lowY
			if idx < 0 || idx >= n {
				continue
			}
			state := colBuf[idx]
			if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
				continue
			}
			var of uint8
			if int(state) < openLen {
				of = openFlags[state]
			}
			if of&aiOpenableFlagDoorUpper != 0 {
				bidx := y - 1 - lowY
				if bidx < 0 || bidx >= n {
					break
				}
				state = colBuf[bidx]
				if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
					break
				}
				if int(state) < openLen {
					of = openFlags[state]
				} else {
					of = 0
				}
			}
			return of&(aiOpenableFlagDoorIron|aiOpenableFlagDoorOpen) == 0
		}
		gateStart := feetBlock + 1
		for y := gateStart; y >= gateStart-2 && y >= world.WorldMinY; y-- {
			idx := y - lowY
			if idx < 0 || idx >= n {
				continue
			}
			state := colBuf[idx]
			if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagFenceGate == 0 {
				continue
			}
			return int(state) >= openLen || openFlags[state]&aiOpenableFlagFenceGateOpen == 0
		}
		return false
	}
	ps.costFn = func(x, z int) float64 {
		c := ps.reader.chunkAt(x>>4, z>>4)
		if c == nil {
			return 0
		}
		topState, feetState, supportState, walkable := c.SurfaceTerrainProbe(x&15, z&15)
		if !walkable {
			return mobPathStateMalus(topState)
		}
		malus := mobPathStateMalus(feetState)
		if support := mobPathStateMalus(supportState); support > malus {
			malus = support
		}
		return malus
	}
}

func (ps *aiPathScratch) prepare(s *Server, w *world.World, m *mob) {
	ps.s = s
	ps.m = m
	ps.reader.reset(w)
	ps.amphibious = mobAmphibious(m.Kind)
	ps.openDoors = mobOpensDoors(m.Kind)
	height := mobBodyHeight(m.Kind)
	if height <= 0 {
		height = 1
	}
	ps.height = height
	feetBlock := int(math.Floor(m.Y))
	ps.feetBlock = feetBlock
	ps.rangeY0 = feetBlock - 3
	maxY := feetBlock + 2
	if top := feetBlock + height - 1; top > maxY {
		maxY = top
	}
	ps.rangeLen = maxY - ps.rangeY0 + 1
	ps.ensureClosures()
}

// aiPrecomputed 保存单只生物在并行预计算阶段产出的只读感知与寻路结果。
// 结构体仅包含值字段与本生物独占的路径切片，写入阶段无共享写、无锁竞争。
type aiPrecomputed struct {
	// 预计算时的快照状态，用于串行回放阶段校验新鲜度。
	x, y, z    float64
	hurtByName string

	// 1) 玩家目标感知与 3D DDA 视线判定（与 senseMob/tickMobs 完全一致）。
	senses      aiSenses
	sensesReady bool

	// 2) 模拟距离提前剪枝标记。
	outOfSimDist bool

	// 3) 碰撞盒环境方块与炼药锅扫描。
	envBlocks        environmentBlocks
	envLavaCauldron  bool
	envWaterCauldron bool
	envReady         bool

	// 4) 成年僵尸家族的周围海龟蛋扫描。
	eggPos   [3]int
	eggState uint16
	eggFound bool
	eggReady bool

	// 5) 地面 A*（含 3D 洞穴回退）预计算路径。
	path         []world.PathNode
	pathFrom     world.PathNode
	pathGoal     world.PathNode
	path3D       bool
	pathComputed bool
}

// aiChunkReader 是单个工作协程在单帧分区内使用的 16 槽直接映射区块句柄缓存：
// 同一 4×4 区块邻域内的连续方块/列读取无哈希冲突，只需获取一次 World.mu.RLock，
// 大幅减少多核下世界表读锁与 map 哈希的缓存行竞争；每次方块读写仍通过
// Chunk.GetBlockState / Chunk.CopyColumn 的区块读锁保护，保证与并发方块写入完全无竞争。
type aiChunkReader struct {
	w      *world.World
	cx     [16]int
	cz     [16]int
	chunks [16]*world.Chunk
	valid  [16]bool
}

func (r *aiChunkReader) reset(w *world.World) {
	if r.w == w {
		return
	}
	r.w = w
	r.valid = [16]bool{}
}

func (r *aiChunkReader) chunkAt(cx, cz int) *world.Chunk {
	if r.w == nil {
		return nil
	}
	slot := ((cx & 3) << 2) | (cz & 3)
	if r.valid[slot] && r.cx[slot] == cx && r.cz[slot] == cz {
		return r.chunks[slot]
	}
	ch := r.w.LoadedChunk(cx, cz)
	r.cx[slot] = cx
	r.cz[slot] = cz
	r.chunks[slot] = ch
	r.valid[slot] = true
	return ch
}

func (r *aiChunkReader) blockAt(x, y, z int) uint16 {
	if _, ok := world.SectionIndex(y); !ok {
		return world.AirBlock
	}
	ch := r.chunkAt(x>>4, z>>4)
	if ch == nil {
		return world.AirBlock
	}
	return ch.GetBlockState(x&15, y, z&15)
}

func (r *aiChunkReader) loadedColumn(x, y1, y2, z int, dst []uint16) int {
	if y2 < y1 || len(dst) == 0 {
		return 0
	}
	ch := r.chunkAt(x>>4, z>>4)
	if ch == nil {
		return 0
	}
	return ch.CopyColumn(x&15, y1, y2, z&15, dst)
}

// aiPartitionRange 描述一个并行工作分区的左闭右开下标区间。
type aiPartitionRange struct {
	start int
	end   int
}

// aiBatchJob 是单帧 AI 并行预计算的只读任务上下文；直接作为 aiWorkerPool
// 的值字段复用，避免每帧闭包逃逸分配。
type aiBatchJob struct {
	s                  *Server
	batch              []*mob
	results            []aiPrecomputed
	worlds             [tickDimensionBucketCount]*world.World
	targetsByDim       *[tickDimensionBucketCount][]mobTargetPlayer
	simulationDistance float64
	mobGriefing        bool
}

// aiWorkerPool 是有界、可复用且带空闲回收的生物 AI 并行工作池。
// 调用方（tick 线程）直接承担第 0 分区，其余分区由最多 workers-1 个池内协程
// 并行执行；所有状态写入均为每生物独占的 results[i]，无数据竞争。
type aiWorkerPool struct {
	mu            sync.Mutex
	maxWorkers    atomic.Int64 // <=0 表示使用默认 clamp(GOMAXPROCS, 1, maxAIParallelWorkers)
	running       int
	closed        bool
	active        bool
	lastActive    time.Time
	tasks         chan aiPartitionRange
	wg            sync.WaitGroup
	lifecycleWG   sync.WaitGroup
	job           aiBatchJob
	callerScratch aiPathScratch
}

// workerCount 返回当前工作池允许使用的总并发度（含调用线程）。
func (p *aiWorkerPool) workerCount() int {
	configured := int(p.maxWorkers.Load())
	if configured > 0 {
		if configured > maxAIParallelWorkers {
			return maxAIParallelWorkers
		}
		return configured
	}
	n := runtime.GOMAXPROCS(0)
	if n < 1 {
		return 1
	}
	if n > maxAIParallelWorkers {
		return maxAIParallelWorkers
	}
	return n
}

// setMaxWorkers 仅用于测试控制并发度（例如单线程 vs 多线程等价性对照）。
func (p *aiWorkerPool) setMaxWorkers(n int) {
	p.maxWorkers.Store(int64(n))
}

// run 把 job 中的 batch 按分区在工作池与调用线程间并行执行，等待全部完成。
func (p *aiWorkerPool) run(job aiBatchJob) {
	n := len(job.batch)
	if n == 0 {
		return
	}
	workers := p.workerCount()
	if workers <= 1 || n < aiParallelMinMobs {
		job.runPartitionWithScratch(0, n, &p.callerScratch)
		return
	}
	numParts := (n + aiParallelMinChunk - 1) / aiParallelMinChunk
	if numParts > workers {
		numParts = workers
	}
	if numParts <= 1 {
		job.runPartitionWithScratch(0, n, &p.callerScratch)
		return
	}

	needWorkers := numParts - 1
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		job.runPartitionWithScratch(0, n, &p.callerScratch)
		return
	}
	if p.tasks == nil {
		p.tasks = make(chan aiPartitionRange, maxAIParallelWorkers)
	}
	p.active = true
	p.lastActive = time.Now()
	for p.running < needWorkers {
		p.running++
		p.lifecycleWG.Add(1)
		go p.workerLoop()
	}
	p.job = job
	chunkSize := (n + numParts - 1) / numParts
	firstEnd := chunkSize
	if firstEnd > n {
		firstEnd = n
	}

	dispatched := (n - 1) / chunkSize
	if dispatched > numParts-1 {
		dispatched = numParts - 1
	}
	if dispatched > 0 {
		p.wg.Add(dispatched)
		for part := 1; part <= dispatched; part++ {
			start := part * chunkSize
			end := start + chunkSize
			if end > n {
				end = n
			}
			p.tasks <- aiPartitionRange{start: start, end: end}
		}
	}
	p.mu.Unlock()

	// 调用线程直接执行第 0 分区，降低唤醒延迟并充分利用所有核心。
	p.job.runPartitionWithScratch(0, firstEnd, &p.callerScratch)
	if dispatched > 0 {
		p.wg.Wait()
	}

	p.mu.Lock()
	p.job = aiBatchJob{}
	p.active = false
	p.lastActive = time.Now()
	p.mu.Unlock()
}

func (p *aiWorkerPool) runWorkerPartition(r aiPartitionRange, ps *aiPathScratch) {
	defer p.wg.Done()
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("ai worker panic recovered", "start", r.start, "end", r.end, "panic", rec)
		}
	}()
	p.job.runPartitionWithScratch(r.start, r.end, ps)
}

func (p *aiWorkerPool) workerLoop() {
	defer p.lifecycleWG.Done()
	var scratch aiPathScratch
	timer := time.NewTimer(aiWorkerIdleTimeout)
	defer timer.Stop()
	for {
		select {
		case r, ok := <-p.tasks:
			if !ok {
				return
			}
			p.runWorkerPartition(r, &scratch)
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(aiWorkerIdleTimeout)
		case <-timer.C:
			p.mu.Lock()
			if len(p.tasks) == 0 && !p.active && time.Since(p.lastActive) >= aiWorkerIdleTimeout {
				p.running--
				p.mu.Unlock()
				return
			}
			p.mu.Unlock()
			timer.Reset(aiWorkerIdleTimeout)
		}
	}
}

// close 停止所有工作协程并等待它们退出（服务器关闭时调用）。
func (p *aiWorkerPool) close() {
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
	p.lifecycleWG.Wait()
}

// runPartition 对 batch[start:end] 中的每只生物执行纯只读感知、环境扫描与寻路预计算。
func (j *aiBatchJob) runPartition(start, end int) {
	var scratch aiPathScratch
	j.runPartitionWithScratch(start, end, &scratch)
}

func (j *aiBatchJob) runPartitionWithScratch(start, end int, pathScratch *aiPathScratch) {
	s := j.s
	var reader aiChunkReader
	for i := start; i < end; i++ {
		m := j.batch[i]
		out := &j.results[i]
		*out = aiPrecomputed{
			x:          m.X,
			y:          m.Y,
			z:          m.Z,
			hurtByName: m.HurtByName,
		}
		var targets []mobTargetPlayer
		var w *world.World
		if int(m.Dim) < tickDimensionBucketCount {
			targets = j.targetsByDim[m.Dim]
			w = j.worlds[m.Dim]
		} else {
			w = s.worldFor(m.Dim)
		}
		reader.reset(w)
		stats := mobKinds[m.Kind]

		// 1) 目标选择与 3D DDA 视线判定（复用区块句柄缓存）。
		out.senses = computeMobSensesWithReader(s, &reader, m, stats, targets)
		out.sensesReady = true

		// 超出模拟距离的生物在 tickMobs 中不会进入环境与 AI 移动阶段，直接跳过。
		if out.senses.nearestPlayer != nil && out.senses.playerDistance > j.simulationDistance {
			out.outOfSimDist = true
			continue
		}

		// 2) 环境碰撞盒与炼药锅扫描（合并为单次列扫描，避免重复区块读锁）。
		if w != nil {
			out.envBlocks, out.envLavaCauldron, out.envWaterCauldron = environmentAndCauldronsWithReader(&reader, mobBox(m.X, m.Y, m.Z), m.X, m.Y, m.Z)
			out.envReady = true
		}

		if m.NoAI || w == nil {
			continue
		}

		// 3) 成年僵尸家族的海龟蛋扫描（复用区块句柄缓存）。
		if j.mobGriefing && !m.Baby && zombieFamily(m.Kind) {
			out.eggPos, out.eggState, out.eggFound = zombieTurtleEggWithReader(&reader, m)
			out.eggReady = true
		}

		// 4) 地面追击生物的 A* 寻路预计算（直线受阻且冷却到期时提前算好）。
		if !stats.stationary && !stats.flying && !stats.aquatic && m.PathCooldown <= 1 {
			aiPrecomputeGroundPath(s, w, pathScratch, m, stats, &out.senses, targets, out)
		}
	}
}

// aiTargetSightSegmentClearWithReader 是 aiTargetSightSegmentClear 的区块缓存版本。
func aiTargetSightSegmentClearWithReader(r *aiChunkReader, fromX, fromY, fromZ, toX, toY, toZ float64) bool {
	if r == nil || r.w == nil {
		return true
	}
	if math.IsNaN(fromX) || math.IsInf(fromX, 0) || math.IsNaN(fromY) || math.IsInf(fromY, 0) || math.IsNaN(fromZ) || math.IsInf(fromZ, 0) ||
		math.IsNaN(toX) || math.IsInf(toX, 0) || math.IsNaN(toY) || math.IsInf(toY, 0) || math.IsNaN(toZ) || math.IsInf(toZ, 0) {
		return false
	}
	x, y, z := int(math.Floor(fromX)), int(math.Floor(fromY)), int(math.Floor(fromZ))
	endX, endY, endZ := int(math.Floor(toX)), int(math.Floor(toY)), int(math.Floor(toZ))
	dirX, tMaxX, tDeltaX := aiTargetSightAxis(toX-fromX, fromX, x)
	dirY, tMaxY, tDeltaY := aiTargetSightAxis(toY-fromY, fromY, y)
	dirZ, tMaxZ, tDeltaZ := aiTargetSightAxis(toZ-fromZ, fromZ, z)
	for {
		axis, next := 0, tMaxX
		if tMaxY < next {
			axis, next = 1, tMaxY
		}
		if tMaxZ < next {
			axis, next = 2, tMaxZ
		}
		if next > 1 {
			return true
		}
		switch axis {
		case 0:
			x += dirX
			tMaxX += tDeltaX
		case 1:
			y += dirY
			tMaxY += tDeltaY
		default:
			z += dirZ
			tMaxZ += tDeltaZ
		}
		if registry.BlockStateCollides(r.blockAt(x, y, z)) {
			return false
		}
		if x == endX && y == endY && z == endZ {
			return true
		}
	}
}

// environmentInBoxWithReader 是 environmentInBox 的区块缓存版本，语义完全一致。
func environmentInBoxWithReader(r *aiChunkReader, box world.Box) environmentBlocks {
	blocks, _, _ := environmentAndCauldronsWithReader(r, box, math.NaN(), math.NaN(), math.NaN())
	return blocks
}

// environmentAndCauldronsWithReader 合并环境方块扫描与脚下炼药锅检测，
// 避免同一 tick 对脚下方块重复获取区块读锁与二分查表。
func environmentAndCauldronsWithReader(r *aiChunkReader, box world.Box, mx, my, mz float64) (blocks environmentBlocks, lavaCauldron, waterCauldron bool) {
	if r == nil || r.w == nil {
		return blocks, false, false
	}
	checkStand := !math.IsNaN(mx)
	standX, standY, standZ := 0, 0, 0
	standSeen := false
	var standState uint16
	if checkStand {
		standX, standY, standZ = int(math.Floor(mx)), int(math.Floor(my)), int(math.Floor(mz))
	}
	waterSeen := false
	x0, y0, z0, x1, y1, z1 := entityBlockSpan(box)
	var buf [8]uint16
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y += len(buf) {
				to := y + len(buf) - 1
				if to > y1 {
					to = y1
				}
				n := r.loadedColumn(x, y, to, z, buf[:to-y+1])
				if checkStand && x == standX && z == standZ && standY >= y && standY < y+n {
					standState = buf[standY-y]
					standSeen = true
				}
				for i := 0; i < n; i++ {
					state := buf[i]
					if state == world.AirBlock {
						continue
					}
					kind := registry.StateKindOf(state)
					switch {
					case kind&registry.StateKindFire != 0:
						blocks.fire = true
					case kind&registry.StateKindWater != 0:
						waterSeen = true
					case kind&registry.StateKindWaterlogged != 0:
						waterSeen = true
					case kind&registry.StateKindLava != 0:
						blocks.lava = true
					case kind&registry.StateKindCactus != 0:
						blocks.cactus = true
					case kind&registry.StateKindPowderSnow != 0:
						blocks.powderSnow = true
						blocks.powderSnowBlocks++
					}
					if isSweetBerryBushState(state) {
						blocks.sweetBerry = true
						if age, ok := registry.BlockStateAge(state); ok && age > blocks.sweetBerryAge {
							blocks.sweetBerryAge = age
						}
					}
				}
			}
		}
	}
	if waterSeen {
		blocks.water = boxInWater(r.w, box)
	}
	if checkStand {
		if !standSeen {
			standState = r.blockAt(standX, standY, standZ)
		}
		if standState != world.AirBlock {
			f := aiStateFlagOf(standState)
			lavaCauldron = f&aiStateFlagLavaCauldron != 0
			waterCauldron = f&aiStateFlagWaterCauldron != 0
		}
	}
	return blocks, lavaCauldron, waterCauldron
}

// standingCauldronsWithReader 是 standingCauldrons 的区块缓存版本，对空气直接短路。
func standingCauldronsWithReader(r *aiChunkReader, x, y, z float64) (lava, water bool) {
	if r == nil || r.w == nil {
		return false, false
	}
	state := r.blockAt(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))
	if state == world.AirBlock {
		return false, false
	}
	f := aiStateFlagOf(state)
	return f&aiStateFlagLavaCauldron != 0, f&aiStateFlagWaterCauldron != 0
}

// zombieTurtleEggWithReader 是 zombieTurtleEggToBreakLocked 的区块缓存版本。
func zombieTurtleEggWithReader(r *aiChunkReader, m *mob) ([3]int, uint16, bool) {
	if r == nil || r.w == nil || m == nil {
		return [3]int{}, 0, false
	}
	bounds := turtleEggStateBounds()
	lo, hi := bounds[0], bounds[1]
	if lo > hi {
		return [3]int{}, 0, false
	}
	baseX := int(math.Floor(m.X))
	baseY := int(math.Floor(m.Y))
	baseZ := int(math.Floor(m.Z))
	bestDistanceSq := math.Inf(1)
	reachSq := zombieTurtleEggReach * zombieTurtleEggReach
	var bestPos [3]int
	var bestState uint16
	var column [3]uint16
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			bx, bz := baseX+dx, baseZ+dz
			n := r.loadedColumn(bx, baseY-1, baseY+1, bz, column[:])
			for i := 0; i < n; i++ {
				state := column[i]
				if state < lo || state > hi {
					continue
				}
				by := baseY - 1 + i
				ddx := float64(bx) + 0.5 - m.X
				ddz := float64(bz) + 0.5 - m.Z
				distanceSq := ddx*ddx + ddz*ddz
				if distanceSq > reachSq || math.Abs(float64(by)-m.Y) > 1 {
					continue
				}
				if distanceSq < bestDistanceSq {
					bestDistanceSq = distanceSq
					bestPos = [3]int{bx, by, bz}
					bestState = state
				}
			}
		}
	}
	if math.IsInf(bestDistanceSq, 1) {
		return [3]int{}, 0, false
	}
	return bestPos, bestState, true
}

// computeMobSenses 执行纯只读玩家目标扫描与 3D DDA 视线判定，供并行预计算与
// senseMob 共用，保证单线程与多线程路径行为完全一致。
func computeMobSenses(s *Server, w *world.World, m *mob, stats mobStats, targets []mobTargetPlayer) aiSenses {
	var reader aiChunkReader
	reader.reset(w)
	return computeMobSensesWithReader(s, &reader, m, stats, targets)
}

func computeMobSensesWithReader(s *Server, r *aiChunkReader, m *mob, stats mobStats, targets []mobTargetPlayer) aiSenses {
	senses := aiSenses{
		nearestDistance:   math.MaxFloat64,
		nearestDistanceSq: math.MaxFloat64,
		nearestIdx:        -1,

		nearestPlayerDistanceSq: math.MaxFloat64,

		ownerAttackerDistance:   math.MaxFloat64,
		ownerAttackerDistanceSq: math.MaxFloat64,

		ownerTargetDistance:   math.MaxFloat64,
		ownerTargetDistanceSq: math.MaxFloat64,

		attackerDistance:   math.MaxFloat64,
		attackerDistanceSq: math.MaxFloat64,
		attackerIdx:        -1,

		retainedDistance:   math.MaxFloat64,
		retainedDistanceSq: math.MaxFloat64,
		retainedIdx:        -1,

		playerDistance:   math.MaxFloat64,
		playerDistanceSq: math.MaxFloat64,
	}
	if m == nil {
		return senses
	}
	effectiveFollowRange := mobTargetFollowRange(m, stats.followRange)
	followRangeSq := effectiveFollowRange * effectiveFollowRange
	followRangeSmaller := effectiveFollowRange < stats.followRange
	isTamedWolf := m.Kind == mobWolf && m.Tamed
	isUnangryPiglin := m.Kind == mobPiglin && !m.Angry
	mX, mY, mZ := m.X, m.Y, m.Z
	hasOwner := m.Tamed && m.Owner != ""
	mOwner := m.Owner
	mHurtByName := m.HurtByName
	mTargetName := m.TargetName
	hasHurtBy := mHurtByName != ""
	hasTarget := mTargetName != ""
	var worldAge int64
	if isTamedWolf {
		worldAge = s.worldAge.Load()
	}
	for i := range targets {
		target := &targets[i]
		dx := target.x - mX
		dy := target.y - mY
		dz := target.z - mZ
		horizontalDistanceSq := dx*dx + dz*dz
		distanceSq := horizontalDistanceSq + dy*dy
		if horizontalDistanceSq < senses.playerDistanceSq {
			senses.playerDistanceSq = horizontalDistanceSq
			senses.nearestPlayer = target.player
		}
		if distanceSq < senses.nearestPlayerDistanceSq {
			senses.nearestPlayerDistanceSq = distanceSq
		}
		if hasOwner && target.player.name == mOwner {
			senses.ownerPlayer = target.player
		}
		// 驯服狼的主人的最近攻击者（玩家）优先级高于普通索敌。
		if isTamedWolf && senses.ownerPlayer != nil && target.attackable {
			if target.player.entityID == senses.ownerPlayer.lastHurtEntityID.Load() &&
				worldAge-senses.ownerPlayer.lastHurtAt.Load() <= 200 {
				senses.ownerAttacker = target.player
				senses.ownerAttackerDistanceSq = horizontalDistanceSq
			}
			if target.player.entityID == senses.ownerPlayer.lastAttackEntityID.Load() &&
				worldAge-senses.ownerPlayer.lastAttackAt.Load() <= 200 {
				senses.ownerTarget = target.player
				senses.ownerTargetDistanceSq = horizontalDistanceSq
			}
		}
		if hasHurtBy && target.player.name == mHurtByName && target.attackable &&
			!(horizontalDistanceSq > 4 && target.invisible) {
			senses.attackerPlayer = target.player
			senses.attackerDistanceSq = horizontalDistanceSq
			senses.attackerIdx = i
		}
		if hasTarget && target.player.name == mTargetName && target.attackable &&
			!(horizontalDistanceSq > 4 && target.invisible) {
			senses.retained = target.player
			senses.retainedDistanceSq = horizontalDistanceSq
			senses.retainedIdx = i
		}
		// 距离先判：大多数玩家都比当前最近目标远，能跳过效果/装备查询。
		if horizontalDistanceSq < senses.nearestDistanceSq && target.attackable &&
			!(isUnangryPiglin && target.wearsGoldArmor()) &&
			!(horizontalDistanceSq > 4 && target.invisible) &&
			!(followRangeSmaller && horizontalDistanceSq > followRangeSq) {
			if horizontalDistanceSq <= followRangeSq &&
				!aiTargetSightSegmentClearWithReader(r, mX, mY+mobEyeHeight, mZ, target.x, target.y+mobEyeHeight, target.z) {
				continue
			}
			senses.nearestDistanceSq = horizontalDistanceSq
			senses.nearest = target.player
			senses.nearestIdx = i
		}
	}

	if senses.nearest != nil {
		senses.nearestDistance = math.Sqrt(senses.nearestDistanceSq)
	}
	if senses.ownerAttacker != nil {
		senses.ownerAttackerDistance = math.Sqrt(senses.ownerAttackerDistanceSq)
	}
	if senses.ownerTarget != nil {
		senses.ownerTargetDistance = math.Sqrt(senses.ownerTargetDistanceSq)
	}
	if senses.attackerPlayer != nil {
		senses.attackerDistance = math.Sqrt(senses.attackerDistanceSq)
	}
	if senses.retained != nil {
		senses.retainedDistance = math.Sqrt(senses.retainedDistanceSq)
	}
	if senses.nearestPlayer != nil {
		senses.playerDistance = math.Sqrt(senses.playerDistanceSq)
	}
	return senses
}

// aiPrecomputeGroundPath 在并行工作协程中为直线受阻的地面追击生物预计算 A* 路径
// （含高度差 > 1.5 格时的 3D 洞穴回退）。全程只读世界与生物状态，使用栈上局部
// mobPathCheck，避免接触 Server.pathCheck 产生数据竞争。
func aiPrecomputeGroundPath(s *Server, w *world.World, pathScratch *aiPathScratch, m *mob, stats mobStats,
	senses *aiSenses, targets []mobTargetPlayer, out *aiPrecomputed) {
	// 只为会主动追击玩家的敌对/激怒生物预计算追击路径，避免对和平动物白算。
	if stats.passive && !m.Angry && m.HurtByName == "" {
		return
	}
	// 解析有效玩家目标（与 tickMobs 优先级一致：attacker > retained > nearest）。
	targetIdx := senses.nearestIdx
	targetDist := senses.nearestDistance
	if senses.retainedIdx >= 0 && senses.retainedDistance <= stats.followRange {
		targetIdx = senses.retainedIdx
		targetDist = senses.retainedDistance
	}
	if senses.attackerIdx >= 0 && senses.attackerDistance <= stats.followRange {
		targetIdx = senses.attackerIdx
		targetDist = senses.attackerDistance
	}
	// 已在近战范围内时生物直接攻击而不调用 navigateMob，跳过寻路预计算。
	if targetIdx < 0 || targetIdx >= len(targets) || targetDist > stats.followRange || targetDist <= mobAttackRange {
		return
	}
	target := &targets[targetIdx]
	targetX, targetY, targetZ := target.x, target.y, target.z

	// 已有有效路径且目标未偏离 > 2 格时，navigateMob 会沿现有路径走，无需重算。
	if len(m.Path) > 0 && math.Abs(m.PathGoalX-targetX) <= 2 && math.Abs(m.PathGoalZ-targetZ) <= 2 {
		return
	}
	// 直线可走时 navigateMob 不会触发 A*，避免无谓寻路开销。
	if s.canMoveMobTowardReadOnly(w, m, targetX, targetZ, stats.walkSpeed) {
		return
	}

	from := world.PathNode{X: int(math.Floor(m.X)), Y: int(math.Floor(m.Y + 0.5)), Z: int(math.Floor(m.Z))}
	goal := world.PathNode{X: int(math.Floor(targetX)), Y: int(math.Floor(targetY + 0.5)), Z: int(math.Floor(targetZ))}
	limits := world.DefaultPathLimits()
	limits.MaxStepUp += mobJumpBoostLevel(m)
	pathScratch.prepare(s, w, m)
	var openable world.PathOpenable
	if pathScratch.openDoors {
		openable = pathScratch.openableFn
	}
	path := world.FindPathWithCosts(pathScratch.gridFn, openable, pathScratch.costFn, from, goal, limits)
	path3D := false
	if len(path) == 0 && (math.Abs(targetY-m.Y) > 1.5 ||
		s.mobInCaveOrCovered(w, from.X, from.Y, from.Z) ||
		s.mobInCaveOrCovered(w, goal.X, goal.Y, goal.Z)) {
		limits3D := world.DefaultPath3DLimits()
		limits3D.MaxNodes = 256
		limits3D.MaxRange = 32
		limits3D.MaxStepUp = 1 + mobJumpBoostLevel(m)
		limits3D.MaxFall = 3
		limits3D.GroundMode = true
		cost3D := s.mobPath3DCostForMode(w, m, mobPathModeGround3D)
		checker := mobPathCheck{s: s, w: w, kind: m.Kind, mode: mobPathModeGround3D}
		path = world.FindPath3DCheckerWithCostsInto(&checker, cost3D, from, goal, limits3D, nil)
		path3D = len(path) > 0
	}
	out.path = path
	out.pathFrom = from
	out.pathGoal = goal
	out.path3D = path3D
	out.pathComputed = true
}

// aiPathGrid 是 mobPathGrid 的区块缓存单锁版本：利用工作协程私有的 aiChunkReader
// 绕过 World.mu 读锁与区块哈希表，并在单次 Chunk.mu 读锁内完成门/栅栏门/活板门、
// 地表高度列与身体净空探测，彻底消除多核寻路时的锁竞争。
func (s *Server) aiPathGrid(r *aiChunkReader, m *mob) world.PathGrid {
	amphibious := mobAmphibious(m.Kind)
	openDoors := mobOpensDoors(m.Kind)
	height := mobBodyHeight(m.Kind)
	if height <= 0 {
		height = 1
	}
	feetBlock := int(math.Floor(m.Y))
	// 覆盖 mobDoorAt ([feetBlock-3 .. feetBlock+2])、mobFenceGateAt ([feetBlock-1 .. feetBlock+1])
	// 与 mobTrapdoorAt ([feetBlock .. feetBlock+height-1])。
	rangeY0 := feetBlock - 3
	maxY := feetBlock + 2
	if top := feetBlock + height - 1; top > maxY {
		maxY = top
	}
	rangeLen := maxY - rangeY0 + 1
	flags := getAIStateFlags()
	flagsLen := len(flags)
	openFlags := getAIOpenableFlags()
	openLen := len(openFlags)
	return func(x, z int) (int, bool) {
		c := r.chunkAt(x>>4, z>>4)
		if c == nil {
			return 0, false
		}
		var rangeBuf [10]uint16
		var bodyBuf [6]uint16
		probeRange := rangeBuf[:rangeLen]
		localX, localZ := x&15, z&15
		_, feet, walkable := c.SurfaceColumnProbe(localX, localZ, amphibious, rangeY0, probeRange, height, bodyBuf[:])
		var hasOpenable uint8
		for _, st := range probeRange {
			if st != world.AirBlock && int(st) < flagsLen {
				hasOpenable |= flags[st]
			}
		}
		if hasOpenable&aiStateFlagOpenableMask != 0 {
			// 1) 门（与 mobDoorAt 逻辑完全一致）。
			if hasOpenable&aiStateFlagDoor != 0 {
				doorStart := feetBlock + 2
				for y := doorStart; y >= doorStart-4 && y >= world.WorldMinY; y-- {
					state := probeOrChunkBlock(c, localX, y, localZ, rangeY0, probeRange)
					if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
						continue
					}
					var of uint8
					if int(state) < openLen {
						of = openFlags[state]
					}
					dy := y
					if of&aiOpenableFlagDoorUpper != 0 {
						dy--
						state = probeOrChunkBlock(c, localX, dy, localZ, rangeY0, probeRange)
						if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
							break
						}
						if int(state) < openLen {
							of = openFlags[state]
						} else {
							of = 0
						}
					}
					if of&aiOpenableFlagDoorOpen != 0 || (openDoors && of&aiOpenableFlagDoorIron == 0) {
						return dy, true
					}
					return 0, false
				}
			}
			// 2) 栅栏门（与 mobFenceGateAt 逻辑完全一致）。
			if hasOpenable&aiStateFlagFenceGate != 0 {
				gateStart := feetBlock + 1
				for y := gateStart; y >= gateStart-2 && y >= world.WorldMinY; y-- {
					state := probeOrChunkBlock(c, localX, y, localZ, rangeY0, probeRange)
					if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagFenceGate == 0 {
						continue
					}
					if (int(state) < openLen && openFlags[state]&aiOpenableFlagFenceGateOpen != 0) || openDoors {
						return y, true
					}
					return 0, false
				}
			}
			// 3) 活板门（与 mobTrapdoorAt 逻辑完全一致）。
			if hasOpenable&aiStateFlagTrapdoor != 0 {
				for y := feetBlock + height - 1; y >= feetBlock && y >= world.WorldMinY; y-- {
					state := probeOrChunkBlock(c, localX, y, localZ, rangeY0, probeRange)
					if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagTrapdoor == 0 {
						continue
					}
					var of uint8
					if int(state) < openLen {
						of = openFlags[state]
					}
					if of&aiOpenableFlagTrapdoorOpen == 0 && of&aiOpenableFlagTrapdoorClosedBottom != 0 {
						top := float64(y) + trapdoorSlabHeight
						if top <= float64(feetBlock)+mobStepHeight {
							return y, true
						}
					}
					return 0, false
				}
			}
		}
		if !walkable {
			return 0, false
		}
		for i := 0; i < height; i++ {
			var state uint16
			if i < len(bodyBuf) {
				state = bodyBuf[i]
			} else {
				state = c.GetBlockState(x&15, feet+i, z&15)
			}
			if state == world.AirBlock {
				continue
			}
			if !s.mobPathBodyPassable(state, amphibious) {
				return 0, false
			}
		}
		return feet, true
	}
}

// aiPathOpenableGrid 是 mobPathOpenableGrid 的区块缓存版本。
func (s *Server) aiPathOpenableGrid(r *aiChunkReader, m *mob) world.PathOpenable {
	if !mobOpensDoors(m.Kind) {
		return nil
	}
	feetBlock := int(math.Floor(m.Y))
	flags := getAIStateFlags()
	flagsLen := len(flags)
	openFlags := getAIOpenableFlags()
	openLen := len(openFlags)
	return func(x, z int) bool {
		lowY := feetBlock - 3
		highY := feetBlock + 2
		var colBuf [6]uint16
		n := r.loadedColumn(x, lowY, highY, z, colBuf[:])
		if n == 0 {
			return false
		}
		doorStart := feetBlock + 2
		for y := doorStart; y >= doorStart-4 && y >= world.WorldMinY; y-- {
			idx := y - lowY
			if idx < 0 || idx >= n {
				continue
			}
			state := colBuf[idx]
			if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
				continue
			}
			var of uint8
			if int(state) < openLen {
				of = openFlags[state]
			}
			if of&aiOpenableFlagDoorUpper != 0 {
				bidx := y - 1 - lowY
				if bidx < 0 || bidx >= n {
					break
				}
				state = colBuf[bidx]
				if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
					break
				}
				if int(state) < openLen {
					of = openFlags[state]
				} else {
					of = 0
				}
			}
			return of&(aiOpenableFlagDoorIron|aiOpenableFlagDoorOpen) == 0
		}
		gateStart := feetBlock + 1
		for y := gateStart; y >= gateStart-2 && y >= world.WorldMinY; y-- {
			idx := y - lowY
			if idx < 0 || idx >= n {
				continue
			}
			state := colBuf[idx]
			if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagFenceGate == 0 {
				continue
			}
			return int(state) >= openLen || openFlags[state]&aiOpenableFlagFenceGateOpen == 0
		}
		return false
	}
}

// aiPathTerrainCost 是 mobPathTerrainCost 的区块缓存单锁版本。
func (s *Server) aiPathTerrainCost(r *aiChunkReader) world.PathCostFunc {
	if r == nil || r.w == nil {
		return nil
	}
	return func(x, z int) float64 {
		c := r.chunkAt(x>>4, z>>4)
		if c == nil {
			return 0
		}
		topState, feetState, supportState, walkable := c.SurfaceTerrainProbe(x&15, z&15)
		if !walkable {
			return mobPathStateMalus(topState)
		}
		malus := mobPathStateMalus(feetState)
		if support := mobPathStateMalus(supportState); support > malus {
			malus = support
		}
		return malus
	}
}

// canMoveMobTowardReadOnly 是 moveMobToward 的只读探测版本：不修改生物位置或门状态，
// 仅用于判断直线步进是否被地形阻挡（从而决定是否需要提前计算 A* 路径）。
func (s *Server) canMoveMobTowardReadOnly(w *world.World, m *mob, targetX, targetZ, speed float64) bool {
	speed *= mobMovementMultiplier(m)
	dx, dz := targetX-m.X, targetZ-m.Z
	distSq := dx*dx + dz*dz
	if distSq < 0.05*0.05 {
		return true
	}
	distance := math.Sqrt(distSq)
	stepX := dx / distance * speed
	stepZ := dz / distance * speed
	if stepX == 0 && stepZ == 0 {
		return true
	}
	if s.canTryMoveMobReadOnly(w, m, m.X+stepX, m.Z+stepZ) {
		return true
	}
	if stepX != 0 && s.canTryMoveMobReadOnly(w, m, m.X+stepX, m.Z) {
		return true
	}
	if stepZ != 0 && s.canTryMoveMobReadOnly(w, m, m.X, m.Z+stepZ) {
		return true
	}
	return false
}

// canTryMoveMobReadOnly 检查生物能否一步移动到 (newX, newZ)（纯只读）。
func (s *Server) canTryMoveMobReadOnly(w *world.World, m *mob, newX, newZ float64) bool {
	if !s.insideBorder(newX, newZ) {
		return false
	}
	blockX, blockZ := int(math.Floor(newX)), int(math.Floor(newZ))
	groundY, ok := s.mobGroundY(w, m, blockX, blockZ, m.Y)
	if !ok {
		return false
	}
	delta := groundY - m.Y
	maxStep := 1.1 + 0.5*float64(mobJumpBoostLevel(m))
	return delta <= maxStep && delta >= -mobMaxFall
}

// prepareMobAIBatchLocked 收集本帧符合条件的存活未骑乘生物，并按分区并行执行
// 只读感知、环境扫描与寻路预计算。返回本帧的批次世代号；未触发并行批次时返回 0。
// 调用方必须持有 entityMu。
func (s *Server) prepareMobAIBatchLocked(targetsByDim *[tickDimensionBucketCount][]mobTargetPlayer,
	simulationDistance float64) uint32 {
	if len(s.mobs) < aiParallelMinMobs || s.aiPool.workerCount() <= 1 {
		return 0
	}
	scratch := &s.tickScratch
	batch := scratch.aiBatch[:0]
	hasUnangryPiglin := false
	var dimPresent [tickDimensionBucketCount]bool
	for _, m := range s.mobs {
		if m.Dead || m.Passenger != nil {
			continue
		}
		if m.Kind == mobPiglin && !m.Angry {
			hasUnangryPiglin = true
		}
		if int(m.Dim) < tickDimensionBucketCount {
			dimPresent[m.Dim] = true
		}
		batch = append(batch, m)
	}
	scratch.aiBatch = batch
	if len(batch) < aiParallelMinMobs {
		return 0
	}

	// 若批次中存在未激怒猪灵，先在单线程下预填充玩家金甲缓存，避免多线程并发写
	// mobTargetPlayer.goldState 导致数据竞争。
	if hasUnangryPiglin {
		for d := range targetsByDim {
			for i := range targetsByDim[d] {
				_ = targetsByDim[d][i].wearsGoldArmor()
			}
		}
	}

	scratch.aiBatchGen++
	if scratch.aiBatchGen == 0 {
		scratch.aiBatchGen = 1
	}
	gen := scratch.aiBatchGen

	if cap(scratch.aiResults) < len(batch) {
		scratch.aiResults = make([]aiPrecomputed, len(batch))
	} else {
		scratch.aiResults = scratch.aiResults[:len(batch)]
	}
	for i, m := range batch {
		m.aiBatchIdx = int32(i)
		m.aiBatchGen = gen
	}

	// 只解析批次中实际出现的维度，避免惰性加载未使用的下界/末地。
	var worlds [tickDimensionBucketCount]*world.World
	for d := 0; d < tickDimensionBucketCount; d++ {
		if dimPresent[d] {
			worlds[d] = s.worldFor(world.Dimension(d))
		}
	}

	s.aiPool.run(aiBatchJob{
		s:                  s,
		batch:              batch,
		results:            scratch.aiResults,
		worlds:             worlds,
		targetsByDim:       targetsByDim,
		simulationDistance: simulationDistance,
		mobGriefing:        s.rules.mobGriefing.Load(),
	})
	return gen
}

func probeOrChunkBlock(c *world.Chunk, localX, y, localZ, rangeY0 int, probeRange []uint16) uint16 {
	if idx := y - rangeY0; idx >= 0 && idx < len(probeRange) {
		return probeRange[idx]
	}
	return c.GetBlockState(localX, y, localZ)
}
