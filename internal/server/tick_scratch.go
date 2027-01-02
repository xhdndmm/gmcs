//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/world"

// tickDimensionBucketCount 是 world.Dimension 的枚举数量（主世界/下界/末地，
// 见 world.AllDimensions）。tick 按该数量索引维度分桶。
const tickDimensionBucketCount = 3

// tickScratch 是单线程 tick 复用的临时切片集合：避免每帧为生物/掉落物/
// 经验球的移动与结算重新分配临时切片。
//
// tick 由 tickLoop 单 goroutine 驱动，或由测试串行调用；各 tick 函数在
// 入口截断自己的缓冲（[:0]），处理完成后把结果切片写回复用（容量保留），
// 下一帧继续复用同一批底层数组。
type tickScratch struct {
	// 生物 Tick。
	attacks        []pendingAttack
	arrows         []pendingArrow
	potions        []pendingPotion
	sonicBooms     []pendingSonicBoom
	shulkerShots   []pendingShulkerShot
	summons        []pendingSummon
	fangs          []pendingEvokerFang
	priming        []pendingPriming
	explosions     []pendingExplosion
	moves          []pendingMove
	heads          []pendingMove
	removals       []int32
	insides        []insideCheck
	envs           []mobEnvironment
	ageUps         []pendingPacket
	births         []pendingBirth
	eggs           []pendingEgg
	splits         []mobSplit
	equipmentDrops []mobEquipmentDrop
	riderDismounts []pendingRiderDismount

	// 掉落物 Tick。
	itemMoves    []pendingPacket
	itemRemovals []int32
	itemUpdates  [][]byte
	itemPickups  []itemPickup
	itemInsides  []insideCheck
	// itemBuckets 是掉落物合并的空间索引（分桶桶格 2×2，仅在合并帧重建，
	// 键 = (维度, floor(x/2), floor(z/2))；底层切片跨帧复用）。
	itemBuckets map[uint64][]*itemEntity

	// 经验球 Tick。
	orbMoves    []pendingPacket
	orbRemovals []int32
	orbPickups  []xpOrbPickup
	orbInsides  []insideCheck
	orbGains    []xpGain
	// orbBuckets 是经验球合并的空间索引（同 itemBuckets）。
	orbBuckets map[uint64][]*xpOrb

	// 生物 Tick 的玩家快照，按维度分桶（每帧只构建一次，供全部生物
	// 复用；同维度生物只扫描本桶，跳过跨维度比较）。
	mobTargetsByDim [tickDimensionBucketCount][]mobTargetPlayer

	// ai 是 tickMobs 复用的 AI 上下文；每只生物重置，避免每 tick 分配。
	ai aiContext
	// mobQuery 是 tickMobs 期间按需构建的一次性生物查询索引，避免同类
	// 目标/猎物扫描退化为每 tick 每只生物的 O(N²) 全表遍历。
	mobQuery mobQueryIndex

	// 跨生物并行 AI 预计算批次缓冲（每帧复用底层数组，零分配）。
	aiBatch    []*mob
	aiResults  []aiPrecomputed
	aiBatchGen uint32
	activePre  *aiPrecomputed

	// 实体跟踪 Tick（entity_tracking.go）。
	trackAdds      []trackAddOp
	trackRemoves   []trackRemoveOp
	trackPlayers   []trackedPlayer
	trackMobs      []*mob
	trackItems     []*itemEntity
	trackArrows    []*arrowEntity
	trackTnts      []*primedTnt
	trackOrbs      []*xpOrb
	trackFrames    []*frameEntity
	trackDisplays  []*displayEntity
	trackDragons   []*dragonEntity
	trackCrystals  []*endCrystal
	trackVehicles  []*vehicle
	trackFalling   []*fallingBlock
	trackPaintings []*paintingEntity
	vehicleUpdates []vehicleUpdate
	// trackAlive 是存活实体索引（id → 维度与水平位置），跨帧复用。
	trackAlive trackedAliveIndex
	// trackRemoveIDs 复用每帧实体移除 ID 切片，避免每帧分配。
	trackRemoveIDs []int32
	// trackPlayerBuckets 是 64 格空间网格（玩家数 >= 16 时启用），将
	// 实体加入扫描从 O(E×P) / O(P²) 降至 O(E + P)。
	trackPlayerBuckets map[uint64][]int
	// trackPlayerJoinsSettled 表示上一帧已完整登记“同维度且在范围内的
	// 玩家互相可见性”，且之后没有玩家移动或跟踪集变化：本帧可跳过
	// O(玩家²) 的玩家实体加入扫描（见 tickEntityTracking）。
	trackPlayerJoinsSettled bool

	// lightResendBatch 是 tickDeferredLight 复用的延迟光照重发批次缓冲。
	lightResendBatch []lightResendEntry
}

// pendingMove 是一次实体位置/朝向同步（生物移动与头部转向）。
type pendingMove struct {
	id         int32
	dim        world.Dimension
	x, y, z    float64
	yaw, pitch float32
}

// pendingPacket 是一条待广播的实体位置包（掉落物与经验球）。
type pendingPacket struct {
	dim    world.Dimension
	packet []byte
	x, z   float64
}

// insideCheck 是一次“移动后进入方块”的压力板通知。
type insideCheck struct {
	dim world.Dimension
	box world.Box
	w   *world.World
}

// pendingBirth 是一次动物繁殖产生的幼年个体（解锁后生成，避免 addMob 重入）。
// 带变体/强度的物种在出生时先调用 configure 再发 Add Entity/元数据，避免
// 客户端先看到随机值再收到补发更新。
type pendingBirth struct {
	dim     world.Dimension
	kind    mobKind
	x, y, z float64
	// axolotlVariant/mooshroomVariant/llamaStrength 仅在对应物种的
	// 繁殖产仔中有效；llamaStrength 为 0 时由 addMob 按生成规则随机。
	axolotlVariant   uint8
	mooshroomVariant uint8
	llamaStrength    int
	// 1.21.11 其它物种繁殖变体（仅对应物种的有效）。
	cowVariant       uint8
	pigVariant       uint8
	chickenVariant   uint8
	catVariant       uint8
	wolfVariant      uint8
	wolfSoundVariant uint8
	rabbitVariant    uint8
	sheepColor       uint8
}

// pendingEgg 是一次鸡下蛋（解锁后生成掉落物，避免 spawnItem 重入 entityMu）。
type pendingEgg struct {
	dim     world.Dimension
	x, y, z float64
}

// pendingRiderDismount 是死亡坐骑的乘客清理快照。
type pendingRiderDismount struct {
	player  *session
	id      int32
	dim     world.Dimension
	x, y, z float64
	yaw     float32
}

// xpGain 是一次按玩家合并后的经验发放。
type xpGain struct {
	player *session
	amount int32
}

const (
	tickScratchSliceMaxCap = 4096
	tickScratchMapMaxLen   = 4096
)

func trimSliceCap[T any](s []T, maxCap int) []T {
	if cap(s) > maxCap {
		return nil
	}
	return s[:0]
}

// trimOversized 在单 tick 峰值过后释放严重膨胀的临时切片与空间索引映射，
// 防止一次性实体/爆炸尖峰导致堆内存长期驻留。
func (sc *tickScratch) trimOversized() {
	if sc == nil {
		return
	}
	sc.attacks = trimSliceCap(sc.attacks, tickScratchSliceMaxCap)
	sc.arrows = trimSliceCap(sc.arrows, tickScratchSliceMaxCap)
	sc.potions = trimSliceCap(sc.potions, tickScratchSliceMaxCap)
	sc.sonicBooms = trimSliceCap(sc.sonicBooms, tickScratchSliceMaxCap)
	sc.shulkerShots = trimSliceCap(sc.shulkerShots, tickScratchSliceMaxCap)
	sc.summons = trimSliceCap(sc.summons, tickScratchSliceMaxCap)
	sc.fangs = trimSliceCap(sc.fangs, tickScratchSliceMaxCap)
	sc.priming = trimSliceCap(sc.priming, tickScratchSliceMaxCap)
	sc.explosions = trimSliceCap(sc.explosions, tickScratchSliceMaxCap)
	sc.moves = trimSliceCap(sc.moves, tickScratchSliceMaxCap)
	sc.heads = trimSliceCap(sc.heads, tickScratchSliceMaxCap)
	sc.removals = trimSliceCap(sc.removals, tickScratchSliceMaxCap)
	sc.insides = trimSliceCap(sc.insides, tickScratchSliceMaxCap)
	sc.envs = trimSliceCap(sc.envs, tickScratchSliceMaxCap)
	sc.ageUps = trimSliceCap(sc.ageUps, tickScratchSliceMaxCap)
	sc.births = trimSliceCap(sc.births, tickScratchSliceMaxCap)
	sc.eggs = trimSliceCap(sc.eggs, tickScratchSliceMaxCap)
	sc.splits = trimSliceCap(sc.splits, tickScratchSliceMaxCap)
	sc.equipmentDrops = trimSliceCap(sc.equipmentDrops, tickScratchSliceMaxCap)
	sc.riderDismounts = trimSliceCap(sc.riderDismounts, tickScratchSliceMaxCap)

	sc.itemMoves = trimSliceCap(sc.itemMoves, tickScratchSliceMaxCap)
	sc.itemRemovals = trimSliceCap(sc.itemRemovals, tickScratchSliceMaxCap)
	sc.itemUpdates = trimSliceCap(sc.itemUpdates, tickScratchSliceMaxCap)
	sc.itemPickups = trimSliceCap(sc.itemPickups, tickScratchSliceMaxCap)
	sc.itemInsides = trimSliceCap(sc.itemInsides, tickScratchSliceMaxCap)
	if len(sc.itemBuckets) > tickScratchMapMaxLen {
		sc.itemBuckets = nil
	}

	sc.orbMoves = trimSliceCap(sc.orbMoves, tickScratchSliceMaxCap)
	sc.orbRemovals = trimSliceCap(sc.orbRemovals, tickScratchSliceMaxCap)
	sc.orbPickups = trimSliceCap(sc.orbPickups, tickScratchSliceMaxCap)
	sc.orbInsides = trimSliceCap(sc.orbInsides, tickScratchSliceMaxCap)
	sc.orbGains = trimSliceCap(sc.orbGains, tickScratchSliceMaxCap)
	if len(sc.orbBuckets) > tickScratchMapMaxLen {
		sc.orbBuckets = nil
	}

	for i := range sc.mobTargetsByDim {
		sc.mobTargetsByDim[i] = trimSliceCap(sc.mobTargetsByDim[i], tickScratchSliceMaxCap)
	}
	sc.aiBatch = trimSliceCap(sc.aiBatch, tickScratchSliceMaxCap)
	sc.aiResults = trimSliceCap(sc.aiResults, tickScratchSliceMaxCap)
	sc.activePre = nil

	sc.trackAdds = trimSliceCap(sc.trackAdds, tickScratchSliceMaxCap)
	sc.trackRemoves = trimSliceCap(sc.trackRemoves, tickScratchSliceMaxCap)
	sc.trackPlayers = trimSliceCap(sc.trackPlayers, tickScratchSliceMaxCap)
	sc.trackMobs = trimSliceCap(sc.trackMobs, tickScratchSliceMaxCap)
	sc.trackItems = trimSliceCap(sc.trackItems, tickScratchSliceMaxCap)
	sc.trackArrows = trimSliceCap(sc.trackArrows, tickScratchSliceMaxCap)
	sc.trackTnts = trimSliceCap(sc.trackTnts, tickScratchSliceMaxCap)
	sc.trackOrbs = trimSliceCap(sc.trackOrbs, tickScratchSliceMaxCap)
	sc.trackFrames = trimSliceCap(sc.trackFrames, tickScratchSliceMaxCap)
	sc.trackDisplays = trimSliceCap(sc.trackDisplays, tickScratchSliceMaxCap)
	sc.trackDragons = trimSliceCap(sc.trackDragons, tickScratchSliceMaxCap)
	sc.trackCrystals = trimSliceCap(sc.trackCrystals, tickScratchSliceMaxCap)
	sc.trackVehicles = trimSliceCap(sc.trackVehicles, tickScratchSliceMaxCap)
	sc.trackFalling = trimSliceCap(sc.trackFalling, tickScratchSliceMaxCap)
	sc.trackPaintings = trimSliceCap(sc.trackPaintings, tickScratchSliceMaxCap)
	sc.vehicleUpdates = trimSliceCap(sc.vehicleUpdates, tickScratchSliceMaxCap)
	sc.trackRemoveIDs = trimSliceCap(sc.trackRemoveIDs, tickScratchSliceMaxCap)
	if len(sc.trackPlayerBuckets) > tickScratchMapMaxLen {
		sc.trackPlayerBuckets = nil
	}
}
