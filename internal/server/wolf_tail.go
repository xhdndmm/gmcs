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
// gmcs 的狼最大生命统一为 mobKinds 的 8 点（未实现原版驯服后最大生命
// 提高到 20 的差异），因此 8 点满血驯服狼的角度就是 0.55π。
//
// 官方 1.21.11 服务端并没有 DATA_TAIL_ANGLE 同步字段（Wolf 的元数据索引
// 19–23 依次是 begging、collar、anger、variant、sound variant）。为了满足
// “同步可见元数据并在受伤/治疗时更新”的需求，gmcs 把同样的角度写入下一个
// 空闲索引 24 的 float 元数据：原版客户端会忽略未知索引，gmcs 测试与服务端
// 工具可据此观察尾巴状态。这是文档化的扩展，不是原版线上字段。
const (
	wolfTailAngleMetadataIndex uint8 = 24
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
	maxHealth := float64(mobKinds[mobWolf].health)
	if maxHealth <= 0 {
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
	if m == nil || m.Kind != mobWolf {
		return nil
	}
	return protocol.EncodeEntityMetadataFloat(m.ID, protocol.EntityMetadataLivingHealthIndex, m.Health)
}

// wolfHealthUpdateLocked 在生命值变化时返回 health 元数据包，保证原版
// 客户端的尾巴角度能随伤害/治疗更新；未变化时返回 nil。
func wolfHealthUpdateLocked(m *mob) []byte {
	if m == nil || m.Kind != mobWolf {
		return nil
	}
	if m.Health == m.WolfHealthSynced {
		return nil
	}
	m.WolfHealthSynced = m.Health
	return wolfHealthMetadata(m)
}

// wolfTailAngleUpdateLocked 在角度变化时返回 Set Entity Data 包；未变化时
// 返回 nil，保证受伤/治疗只同步一次。调用方必须持有 entityMu。
func wolfTailAngleUpdateLocked(m *mob) []byte {
	if m == nil || m.Kind != mobWolf {
		return nil
	}
	angle := wolfTailAngle(m)
	if angle == m.WolfTailAngleSynced {
		return nil
	}
	m.WolfTailAngleSynced = angle
	return protocol.EncodeEntityMetadataFloat(m.ID, wolfTailAngleMetadataIndex, angle)
}
