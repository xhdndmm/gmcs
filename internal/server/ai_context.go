//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var r1804TridentItemID = sync.OnceValues(func() (int32, bool) {
	id, ok := registry.ItemIDs["minecraft:trident"]
	return id, ok
})

var r1804TamableNotZombieNautilus = sync.OnceValue(func() [mobKindCount]bool {
	var table [mobKindCount]bool
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		if isTamableMob(kind) && kind != mobZombieNautilus {
			table[kind] = true
		}
	}
	return table
})

func r1804HoldsTrident(m *mob) bool {
	if m == nil {
		return false
	}
	stack := m.Equipment[protocol.EquipmentMainHand]
	if stack.IsEmpty() {
		return false
	}
	id, ok := r1804TridentItemID()
	if !ok {
		return false
	}
	return stack.ItemID == id
}

// aiQueues 是本 tick 的副作用队列视图。goal 不能直接广播/生成/写方块，
// 只能通过这些指针 append；tickMobs 在解锁后统一 flush。
type aiQueues struct {
	attacks    []pendingAttack
	arrows     []pendingArrow
	potions    []pendingPotion
	summons    []pendingSummon
	fangs      []pendingEvokerFang
	priming    []pendingPriming
	explosions []pendingExplosion
	moves      []pendingMove
	heads      []pendingMove
	insides    []insideCheck
	envs       []mobEnvironment
	removals   []int32
	// Phase 4：Brain Frog/Tadpole 需要的通用包队列与蛙明灯队列。
	ageUps         []pendingPacket
	froglightDrops []pendingFroglight
	// Phase 3.2：嗅探兽挖掘掉落队列。
	snifferDigs []pendingSnifferDig
	// 鹦鹉自然落肩队列（LandOnOwnersShoulderGoal，解锁后执行肩部挂载）。
	shoulderMounts []pendingShoulderMount

	// Phase 2.3：僵尸家族破门需要 legacy 的进度包与移除队列。
	doorBreakPackets []pendingPacket
	zombieDoorBreaks []pendingZombieDoorBreak
	zombieEggBreaks  []pendingZombieTurtleEggBreak

	// Phase 4.2.2：Allay 拾取/装备同步队列。
	allayPickups         []pendingAllayPickup
	allayEquipmentPacket []pendingPacket

	// Phase 4.2.2：守卫者光束等范围效果队列。
	sonicBooms []pendingSonicBoom
	// Phase 4.2.2：潜影贝弹射物队列。
	shulkerShots []pendingShulkerShot
	// Phase 4.2.3：凋灵破坏方块队列。
	witherBreaks []pendingWitherBreak
	// Phase 6.1：河豚中毒目标队列。
	pufferPoison []*session
	// Phase 5.5：铜傀儡取物/投递队列。
	copperPickups    []pendingCopperPickup
	copperSources    []pendingCopperSource
	copperDeliveries []pendingCopperDelivery
	copperScans      []pendingCopperScan
	// Phase 3：legacy 尾部对所有生物都会调用末影人放置/拾取/传送；
	// 放置函数在 kind 判断前消耗一次 nextRandom，必须在 Goal 中保持同样调用。
	endermanCarryChanges []pendingEndermanBlockChange
	endermanBlockPlaces  []pendingEndermanBlockPlace
}

// aiContext 是一次 mob tick 的 AI 上下文；实例复用 tickScratch.ai，每只生物
// 重置，避免每 tick 分配。goal 不得把该指针保存到 tick 之后。
type aiContext struct {
	s           *Server
	m           *mob
	w           *world.World
	stats       mobStats
	targets     []mobTargetPlayer
	players     []*session
	senses      aiSenses
	sensesReady bool
	sensesX     float64
	sensesY     float64
	sensesZ     float64
	// sensesTargetFingerprint 捕获 ctx.targets 内容变化；同一 tick 内目标快照
	// 被替换/清空时不能复用旧感知缓存。
	sensesTargetFingerprint uint64
	eggReady                bool
	eggX                    float64
	eggY                    float64
	eggZ                    float64
	eggPos                  [3]int
	eggState                uint16
	eggFound                bool
	sensors                 aiBrainSensors
	q                       aiQueues

	// attemptedMove/moved 与 legacy 分支保持相同的语义，供迁移期对照。
	attemptedMove bool
	moved         bool
	// fluidMoved 是挂钩前由流体/气泡柱产生的位移（legacy 公共尾部分支）。
	fluidMoved bool

	// 目标选择结果（由具体目标 Goal 写入，行为 Goal 读取）。
	playerTarget         *session
	playerTargetDistance float64
	mobPrey              *mob
	// targetsResolved 表示本 tick 的目标解析结果已缓存，避免 target
	// selector 的 CanUse/CanContinue/Start/Tick 重复扫描猎物（O(n²)）。
	targetsResolved bool
}

// resetAIContext 复用 tickScratch 里的上下文。调用方必须持有 entityMu（或
// 在单线程测试中独占服务器）。
func (s *Server) resetAIContext(m *mob, w *world.World, targets []mobTargetPlayer, stats mobStats) *aiContext {
	if s == nil {
		return nil
	}
	ctx := &s.tickScratch.ai
	*ctx = aiContext{s: s, m: m, w: w, stats: stats, targets: targets}
	return ctx
}

// navigate 让生物朝目标移动一步并按需排队位置同步。地面/飞行/水生分派与
// legacy 分支一致；goal 不应直接调用 navigateMob。
func (c *aiContext) navigateCore(x, y, z, speed float64) bool {
	if c == nil || c.m == nil || c.w == nil {
		return false
	}
	switch {
	case c.stats.flying:
		return c.s.moveFlyingMobTowardWorld(c.w, c.m, x, y, z, speed)
	case c.stats.aquatic:
		return c.s.swimMob(c.w, c.m, speed)
	default:
		return c.s.navigateMob(c.w, c.m, x, y, z, speed)
	}
}

// moveAwayCore 让生物远离指定水平位置一步，但不自动排队移动同步；
// 供需要自行控制同步顺序（例如卡住侧移/看向玩家尾部的）Goal 使用。
func (c *aiContext) moveAwayCore(x, z, speed float64) bool {
	if c == nil || c.m == nil || c.w == nil {
		return false
	}
	return c.s.moveMobAway(c.w, c.m, x, z, speed)
}

// sideStepCore 执行一次 legacy 卡住侧移，不自动排队移动同步。
func (c *aiContext) sideStepCore() bool {
	if c == nil || c.m == nil || c.w == nil {
		return false
	}
	return c.s.trySideStep(c.w, c.m)
}

// queueMove 把当前位置/朝向排入移动同步队列；同时登记压力板/头部朝向。
func (c *aiContext) queueMove() {
	if c == nil || c.m == nil {
		return
	}
	appendMobMove(c.m, c.w, &c.q.moves, &c.q.insides, &c.q.heads)
}

// queueLookSync 只同步朝向（legacy rotated 分支不写入 insideCheck）。
func (c *aiContext) queueLookSync() {
	if c == nil || c.m == nil {
		return
	}
	m := c.m
	c.q.moves = append(c.q.moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	if absAngleDelta(m.Yaw, m.HeadYaw) >= mobHeadYawThreshold {
		m.HeadYaw = m.Yaw
		c.q.heads = append(c.q.heads, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	}
}

// lookAt 立即转向目标点（LookControl 的简化；后续迁移时再引入平滑/优先级）。
func (c *aiContext) lookAt(x, y, z float64) {
	if c == nil || c.m == nil ||
		!isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) ||
		!isFiniteFloat64(c.m.X) || !isFiniteFloat64(c.m.Y) || !isFiniteFloat64(c.m.Z) {
		return
	}
	dx := x - c.m.X
	dy := y - (c.m.Y + mobEyeHeight)
	dz := z - c.m.Z
	c.m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
	if horizontal := math.Hypot(dx, dz); horizontal > 1e-6 {
		c.m.Pitch = float32(-math.Atan2(dy, horizontal) * 180 / math.Pi)
	}
}

// attackPlayer 排队一次近战攻击；实际伤害/击退在 entityMu 解锁后结算。
func (c *aiContext) attackPlayer(player *session, damage float32) {
	if c == nil || c.m == nil || player == nil || !isFiniteFloat32(damage) || damage <= 0 {
		return
	}
	c.q.attacks = append(c.q.attacks, pendingAttack{
		mobID: c.m.ID, dim: c.m.Dim, player: player, damage: damage,
		name: c.stats.name, kind: c.m.Kind, x: c.m.X, y: c.m.Y, z: c.m.Z,
		source: c.m,
	})
}

// shootArrow 排队一支箭/投射物；mobID 与维度由上下文自动填充。
func (c *aiContext) shootArrow(arrow pendingArrow) {
	if c == nil || c.m == nil || !isFiniteFloat32(arrow.damage) || arrow.damage <= 0 ||
		!isFiniteFloat64(arrow.x) || !isFiniteFloat64(arrow.y) || !isFiniteFloat64(arrow.z) {
		return
	}
	arrow.mobID = c.m.ID
	arrow.dim = c.m.Dim
	c.q.arrows = append(c.q.arrows, arrow)
}

// queueEnv 排队一个 mobEnvironment（元数据/掉落等）。
func (c *aiContext) queueEnv(env mobEnvironment) {
	if c == nil {
		return
	}
	c.q.envs = append(c.q.envs, env)
}

// random/nextInt 继续使用服务端确定性随机源；迁移时不得改变调用顺序。
func (c *aiContext) random() uint64 {
	if c == nil || c.s == nil {
		return 0
	}
	return c.s.nextRandom()
}

func (c *aiContext) nextInt(n int) int {
	if c == nil || c.s == nil || n <= 0 {
		return 0
	}
	return c.s.nextInt(n)
}

// randomFloat 对应 RandomSource.nextFloat()：消耗一次随机源，返回 [0, 1)。
func (c *aiContext) randomFloat() float32 {
	return float32(c.random()&0xFFFFFF) / float32(1<<24)
}

// doActivity 是 Brain Activity 的低层行为执行入口（Phase 4.1）：所有 Brain
// 行为统一经此调用，便于后续扩展 activity 级跟踪/测试而不改变具体家族。
func (c *aiContext) doActivity(fn func(*aiContext)) {
	if c == nil || fn == nil {
		return
	}
	fn(c)
}
