//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

// phase3DeferredKinds 是 Phase 3 明确不迁移的种类：
//   - piglin/zombified_piglin 属于 Phase 4 的 Brain/Activity 迁移；
//   - camel_husk 属于 Phase 4/5 的 1.21.11 变体；
//   - copper_golem/nautilus 属于 Phase 5 的 1.21.11 新生物；
//   - armor_stand/mannequin 是固定实体，没有 AI。
var phase3DeferredKinds = map[mobKind]bool{
	mobPiglin:          true,
	mobZombifiedPiglin: true,
	mobCamelHusk:       true,
	mobCopperGolem:     true,
	mobNautilus:        true,
	mobArmorStand:      true,
	mobMannequin:       true,
}

// TestPhase3PassiveNeutralCoverage 保证所有被动/中立生物（除明确延后）都已
// 注册到 Goal/Selector 或 Brain/Activity，防止新增 mobKind 时漏注册。
func TestPhase3PassiveNeutralCoverage(t *testing.T) {
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		stats := mobKinds[kind]
		if !stats.passive && !mobNeutralUntilProvoked(kind) {
			continue
		}
		if phase3DeferredKinds[kind] {
			continue
		}
		if mobAISpecs[kind].tick == nil {
			t.Fatalf("%s 既非 Phase 3 延后列表，也未注册 Goal/Selector 或 Brain", stats.name)
		}
	}
}
