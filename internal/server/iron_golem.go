//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 铁傀儡治疗（原版 IronGolem.mobInteract 的铁锭分支）：玩家手持铁锭右键
// 受伤的铁傀儡，恢复 ironGolemRepairHealth 点生命（不超过最大生命）并播放
// 修复音效；生存模式消耗 1 个铁锭，创造模式不消耗。生命已满时不做任何
// 处理（原版 mobInteract 返回 PASS，既不治疗也不消耗）。
//
// 已知近似：
//   - 音效只按注册表名查找，缺失时静默跳过；音高固定为 1（原版带
//     0.7–1.2 的随机音高）；
//   - 参考实现该分支只发送音效，没有粒子，因此 gmcs 也不广播粒子。

const (
	// ironGolemRepairHealth 是每个铁锭恢复的生命值（原版 heal(25.0F)）。
	ironGolemRepairHealth float32 = 25
	// ironGolemRepairItem 是治疗铁傀儡的物品名。
	ironGolemRepairItem = "minecraft:iron_ingot"
	// ironGolemRepairSound 是铁傀儡修复音效（原版 SoundEvents.IRON_GOLEM_REPAIR）。
	ironGolemRepairSound = "minecraft:entity.iron_golem.repair"
)

var ironGolemRepairSoundID = sync.OnceValue(func() int32 {
	id, ok := registry.StaticEntryID("minecraft:sound_event", ironGolemRepairSound)
	if !ok {
		return -1
	}
	return id
})

// repairIronGolem 给受伤的铁傀儡恢复生命并返回待广播的修复音效包。
// 返回 consumed=false 表示生命已满、本次交互不应消耗铁锭。调用方必须持有
// entityMu（读写 m.Health）。
func repairIronGolem(m *mob, maxHealth float32) (packets [][]byte, consumed bool) {
	if m == nil || m.Dead || !isFiniteFloat32(maxHealth) || maxHealth <= 0 ||
		!isFiniteFloat32(m.Health) || m.Health <= 0 || m.Health >= maxHealth {
		return nil, false
	}
	m.Health = min(maxHealth, m.Health+ironGolemRepairHealth)
	if sound := ironGolemRepairSoundID(); sound >= 0 {
		packets = append(packets, protocol.EncodeEntitySoundEffect(
			sound, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0))
	}
	return packets, true
}
