//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// 苦力怕膨胀推进（CreeperSwellGoal + Creeper.tick）。
//
// 1.21.11 反编译语义：
//   - CreeperSwellGoal 在目标丢失、距离平方超过 49（7 格）或失去视线时
//     把 swellDir 置 -1；目标在 3 格内（距离平方 < 9）时置 +1。
//   - 一旦开始膨胀（swellDir > 0），Goal.canUse 继续返回 true，直到目标
//     超过 7 格或失去视线，因此 3–7 格之间会保持膨胀。
//   - Creeper.tick 每 tick 执行 swell += swellDir，并把 swell 钳制到
//     [0, maxSwell]；达到 maxSwell（30）时引爆。
//
// 现有 tickMobs 的 mobCreeper 分支在 3 格外直接把 Fuse 清零；本函数给出
// 与上述语义一致的纯状态推进，供该分支替换为“逐步衰减 + 7 格保持”。
const (
	// creeperSwellStartRange 是开始膨胀的目标距离（原版 distanceToSqr < 9）。
	creeperSwellStartRange = 3.0
	// creeperSwellKeepRange 是维持膨胀的最大目标距离（原版 distanceToSqr <= 49）。
	creeperSwellKeepRange = 7.0
)

// creeperSwellStep 推进一帧苦力怕膨胀状态，返回新的膨胀进度、本帧是否
// 刚点燃（0→>0，调用方应播放 prime 音效）以及是否达到引爆阈值。调用方
// 负责在 exploded 时移除实体并结算爆炸；本函数只修改 m.Fuse。
// 非苦力怕或已死亡的实体不改变状态。调用方必须持有 entityMu。
func creeperSwellStep(m *mob, distance float64, hasSight bool) (swell int, primed, exploded bool) {
	if m == nil || m.Kind != mobCreeper || m.Dead {
		return 0, false, false
	}
	if !isFiniteFloat64(distance) || distance < 0 {
		hasSight = false
	}
	dir := -1
	if hasSight && (distance <= creeperSwellStartRange ||
		(m.Fuse > 0 && distance <= creeperSwellKeepRange)) {
		dir = 1
	}
	wasZero := m.Fuse == 0
	m.Fuse += dir
	if m.Fuse < 0 {
		m.Fuse = 0
	}
	if m.Fuse > creeperFuseTicks {
		m.Fuse = creeperFuseTicks
	}
	return m.Fuse, wasZero && m.Fuse > 0, m.Fuse >= creeperFuseTicks
}
