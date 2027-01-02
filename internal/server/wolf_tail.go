//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
)

// 狼尾巴角度。
//
// 1.21.11 的 Wolf.getTailAngle() 完全在客户端按实体状态计算：
//   - 愤怒（isAngry）时返回 1.5393804（约 0.49π，尾巴伸直）；
//   - 已驯服时返回 (0.55 - (maxHealth-health)/maxHealth × 0.4) × π
//     （满血 0.55π，濒死 0.15π）；
//   - 未驯服时返回 0.62831855（0.2π，尾巴下垂）。
//
// 狼的驯服最大生命由 wolfMaxHealth 返回（1.21.11 为 40，未驯服 8），
// 满血驯服狼的角度仍为 0.55π。
//
// 官方 1.21.11 服务端没有 DATA_TAIL_ANGLE 同步字段：Wolf 的元数据索引
// 0–23 依次为基类字段与 begging、collar、anger、variant、sound variant，
// 索引 24 已越界。客户端 SynchedEntityData 按定长数组访问索引，收到越界
// 索引会抛 ArrayIndexOutOfBoundsException 并断线，因此 gmcs 不再下发任何
// 尾巴角度元数据，只同步 LivingEntity health（索引 9，见 wolfHealthMetadata），
// 让原版客户端用 health + isTame + isAngry 自行算出同样的角度。
const (
	// wolfMaxMetadataIndex 是 1.21.11 Wolf 的有效元数据最大索引
	// （DATA_SOUND_VARIANT_ID，索引 23）；超过它的索引会让原版客户端断线。
	wolfMaxMetadataIndex uint8 = 23
	// wolfTailAngleDefault 是未驯服狼的尾巴角度（0.2π）。
	wolfTailAngleDefault float64 = 0.62831855
	// wolfTailAngleAngry 是愤怒狼的尾巴角度（约 0.49π）。
	wolfTailAngleAngry float64 = 1.5393804
)

// wolfTailAngle 返回与 1.21.11 Wolf.getTailAngle() 一致的尾巴角度。
func wolfTailAngle(m *mob) float32 {
	if m == nil || m.Kind != mobWolf {
		return 0
	}
	if m.Angry {
		return float32(wolfTailAngleAngry)
	}
	if !m.Tamed {
		return float32(wolfTailAngleDefault)
	}
	maxHealth := float64(wolfMaxHealth(m))
	if !isFiniteFloat64(maxHealth) || maxHealth <= 0 || !isFiniteFloat32(m.Health) {
		return float32(wolfTailAngleDefault)
	}
	missing := (maxHealth - float64(m.Health)) / maxHealth
	if missing < 0 {
		missing = 0
	} else if missing > 1 {
		missing = 1
	}
	return float32((0.55 - missing*0.4) * math.Pi)
}

// wolfHealthMetadata 返回狼的 LivingEntity health（索引 9）元数据包。
// 原版客户端依赖该值计算尾巴角度；gmcs 只对狼同步它，不改变其它生物的
// 现有带宽策略。
func wolfHealthMetadata(m *mob) []byte {
	if m == nil || m.Kind != mobWolf || !isFiniteFloat32(m.Health) {
		return nil
	}
	return protocol.EncodeEntityMetadataFloat(m.ID, protocol.EntityMetadataLivingHealthIndex, m.Health)
}

// wolfHealthUpdateLocked 在生命值变化时返回 health 元数据包，保证原版
// 客户端的尾巴角度能随伤害/治疗更新；未变化时返回 nil。
func wolfHealthUpdateLocked(m *mob) []byte {
	if m == nil || m.Kind != mobWolf || !isFiniteFloat32(m.Health) {
		return nil
	}
	if m.Health == m.WolfHealthSynced {
		return nil
	}
	m.WolfHealthSynced = m.Health
	return wolfHealthMetadata(m)
}
