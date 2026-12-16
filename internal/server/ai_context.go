//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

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
}

// aiContext 是一次 mob tick 的 AI 上下文；实例复用 tickScratch.ai，每只生物
// 重置，避免每 tick 分配。goal 不得把该指针保存到 tick 之后。
type aiContext struct {
	s       *Server
	m       *mob
	w       *world.World
	stats   mobStats
	targets []mobTargetPlayer
	senses  aiSenses
	q       aiQueues

	// attemptedMove/moved 与 legacy 分支保持相同的语义，供迁移期对照。
	attemptedMove bool
	moved         bool
}

// resetAIContext 复用 tickScratch 里的上下文。调用方必须持有 entityMu（或
// 在单线程测试中独占服务器）。
func (s *Server) resetAIContext(m *mob, w *world.World, targets []mobTargetPlayer, stats mobStats) *aiContext {
	ctx := &s.tickScratch.ai
	*ctx = aiContext{s: s, m: m, w: w, stats: stats, targets: targets}
	return ctx
}

// navigate 让生物朝目标移动一步并按需排队位置同步。地面/飞行/水生分派与
// legacy 分支一致；goal 不应直接调用 navigateMob。
func (c *aiContext) navigate(x, y, z, speed float64) bool {
	if c == nil || c.m == nil || c.w == nil {
		return false
	}
	var moved bool
	switch {
	case c.stats.flying:
		moved = c.s.moveFlyingMobTowardWorld(c.w, c.m, x, y, z, speed)
	case c.stats.aquatic:
		moved = c.s.swimMob(c.w, c.m, speed)
	default:
		moved = c.s.navigateMob(c.w, c.m, x, y, z, speed)
	}
	if moved {
		c.queueMove()
	}
	return moved
}

// moveAway 让生物远离指定水平位置一步。
func (c *aiContext) moveAway(x, z, speed float64) bool {
	if c == nil || c.m == nil || c.w == nil {
		return false
	}
	moved := c.s.moveMobAway(c.w, c.m, x, z, speed)
	if moved {
		c.queueMove()
	}
	return moved
}

// queueMove 把当前位置/朝向排入移动同步队列；同时登记压力板/头部朝向。
func (c *aiContext) queueMove() {
	appendMobMove(c.m, c.w, &c.q.moves, &c.q.insides, &c.q.heads)
}

// lookAt 立即转向目标点（LookControl 的简化；后续迁移时再引入平滑/优先级）。
func (c *aiContext) lookAt(x, y, z float64) {
	if c == nil || c.m == nil {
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
	if c == nil || c.m == nil {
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
	if c == nil || c.m == nil {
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
