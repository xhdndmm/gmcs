//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/registry"
)

// 监守者声波（原版 SonicBoom 行为）的数值取自 1.21.11 服务端：
//
//	range:   Warden.closerThan(target, DISTANCE_XZ = 15, DISTANCE_Y = 20)
//	charge:  SonicBoom.TICKS_BEFORE_PLAYING_SOUND = ceil(34)
//	life:    SonicBoom.DURATION = ceil(60)，即发射后还有 26 tick 行为余量
//	cooldown: SonicBoom.COOLDOWN = 40（行为结束后才可再次开始）
//	damage:  SonicBoom 固定 hurtServer(damageSources().sonicBoom(warden), 10.0)，
//	         不随难度变化；伤害类型 minecraft:sonic_boom 属于
//	         bypasses_armor / bypasses_enchantments / bypasses_shield 标签。
//
// 两次发射的最小间隔因此是 60 + 40 = 100 tick。gmcs 不建模 brain 的记忆与
// 行为生命周期，而是把这条时间线压缩成单个倒计时（mob.ShootCooldown，见
// tickMobs 的 mobWarden 分支）：发射后重置为整个周期，最后 34 tick 即原版
// 的蓄力窗口。代价是蓄力起点的动画/音效不发送（只影响表现，不影响命中结算）。
const (
	// wardenSonicBoomChargeTicks 是发射前的蓄力 tick 数。
	wardenSonicBoomChargeTicks = 34
	// wardenSonicBoomCycleTicks 是两次发射之间的间隔（DURATION + COOLDOWN）。
	wardenSonicBoomCycleTicks = 100
	// wardenSonicBoomDamage 是声波的固定 10 点伤害（不随难度缩放）。
	wardenSonicBoomDamage float32 = 10
	// wardenSonicBoomRangeXZ/wardenSonicBoomRangeY 是声波射程：水平 15、
	// 垂直 20 格。
	wardenSonicBoomRangeXZ = 15.0
	wardenSonicBoomRangeY  = 20.0
	// wardenSonicBoomMinRange 是近战与声波的分界：目标贴身时交给近战
	// （近似原版“近战距离内优先近战”的行为）。
	wardenSonicBoomMinRange = 3.0
	// wardenSonicBoomKnockbackHorizontal/KnockbackVertical 来自原版 SonicBoom：
	// 命中结算 hurt 后把方向单位向量按 (2.5, 0.5, 2.5) × (1 - 击退抗性)
	// 施加击退。
	wardenSonicBoomKnockbackHorizontal = 2.5
	wardenSonicBoomKnockbackVertical   = 0.5
)

// 监守者愤怒等级（原版 Warden 的 AngerLevelManager，server-1.21.11）：
//
//	anger <= 39            -> CALM
//	40 <= anger <= 79     -> AGITATED
//	anger >= 80（含封顶 150） -> ANGRY
//
// 原版用 increaseAngerAt 累加（封顶 MAX_ANGER=150）、每 tick 无衰减地等待
// angerDecayDelay 后才按间隔递减；gmcs 不建模“最后一个激怒来源的时间戳”，
// 而是：射程内有玩家时每 tick 按 wardenAngerGainNearby 增长，射程外每
// wardenAngerDecayInterval tick 减 1（既有近似，见 tickMobs 的 mobWarden 分支）。
// 值域与分档边界由 wardenSetAnger / wardenDecayAnger / wardenAngerLevelFor 统一，
// 避免散落的 min(150, ...) 与 `>= 80` 魔法数。
const (
	// wardenAngerCalmMax 是 CALM 档的上界（含）。
	wardenAngerCalmMax = 39
	// wardenAngerAgitatedMax 是 AGITATED 档的上界（含）。
	wardenAngerAgitatedMax = 79
	// wardenAngerGainNearby 是射程内每 tick 的愤怒增长量（gmcs 近似值）。
	wardenAngerGainNearby = 2
	// wardenAngerDecayInterval 是射程外愤怒衰减的节拍（每 20 tick 减 1）。
	wardenAngerDecayInterval = 20
)

// wardenAngerLevel 是原版 Warden.AngerLevel 的三档枚举。
type wardenAngerLevel int

const (
	wardenAngerCalm wardenAngerLevel = iota
	wardenAngerAgitated
	wardenAngerAngry
)

// wardenAngerLevelFor 把原始 anger 值映射到分档（见上方边界）。
func wardenAngerLevelFor(anger int) wardenAngerLevel {
	switch {
	case anger <= wardenAngerCalmMax:
		return wardenAngerCalm
	case anger <= wardenAngerAgitatedMax:
		return wardenAngerAgitated
	default:
		return wardenAngerAngry
	}
}

// wardenSetAnger 把 anger 限制到原版 [0, MAX_ANGER] 值域。所有写入
// m.WardenAnger 的路径都应经它（原版 AngerLevelManager.setAnger 用
// Mth.clamp(anger, 0, MAX_ANGER)）。
func wardenSetAnger(anger int) int {
	if anger < 0 {
		return 0
	}
	return min(anger, wardenMaxAnger)
}

// wardenDecayAnger 返回衰减一档后的 anger：每次只减 1，且不低于 0
// （原版 anger 归零后即为 CALM，不会变成负数）。
func wardenDecayAnger(anger int) int {
	if anger <= 0 {
		return 0
	}
	if anger > wardenMaxAnger {
		return wardenMaxAnger - 1
	}
	return anger - 1
}

// wardenSonicBoomInRange 报告目标是否位于声波的可攻击范围内。
// horizontalDistance 是生物与目标的水平距离，verticalDistance 是高度差
// （目标 Y - 监守者 Y）。原版 closerThan 按逐轴 |dx|、|dz| <= 15 判定，
// gmcs 只有水平直线距离，因此用水平欧氏距离近似该 XZ 判定。
func wardenSonicBoomInRange(horizontalDistance, verticalDistance float64) bool {
	if !isFiniteFloat64(horizontalDistance) || !isFiniteFloat64(verticalDistance) || horizontalDistance < 0 {
		return false
	}
	return horizontalDistance > wardenSonicBoomMinRange &&
		horizontalDistance <= wardenSonicBoomRangeXZ &&
		math.Abs(verticalDistance) <= wardenSonicBoomRangeY
}

var sonicBoomDamageTypeEntry = sync.OnceValues(func() (int32, bool) {
	return registry.SyncEntryID("minecraft:damage_type", "minecraft:sonic_boom")
})

// wardenSonicBoomDamageTypeID 返回 minecraft:sonic_boom 的同步注册表 ID：
// 该伤害类型带 bypasses_armor / bypasses_enchantments / bypasses_shield
// 标签，因此护甲、保护附魔与盾牌都无法减免声波伤害（原版行为）。
// 同步注册表缺项时返回 fallback，保证伤害仍然结算，只是失去穿甲特性。
func wardenSonicBoomDamageTypeID(fallback int32) int32 {
	if id, ok := sonicBoomDamageTypeEntry(); ok {
		return id
	}
	return fallback
}
