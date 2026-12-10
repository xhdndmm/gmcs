//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "testing"

// TestGeneratedRegistryCountsMatchOfficialReports 固定 1.21.11 官方
// reports/blocks.json 与 reports/items.json 的条目数。重新生成注册表后
// 如果数量变化，必须先确认目标版本/数据包，而不是静默接受。
func TestGeneratedRegistryCountsMatchOfficialReports(t *testing.T) {
	if got := len(BlockStateIDs); got != 1166 {
		t.Fatalf("方块数 = %d, want 1166", got)
	}
	if got := len(blockStateNameRanges); got != 1166 {
		t.Fatalf("方块状态区间数 = %d, want 1166", got)
	}
	// 109 = 原先 107 个属性方块 + scaffolding（放置 distance/bottom/waterlogged）
	// + chiseled_bookshelf（facing 与 6 个 slot_N_occupied，供方块状态同步）。
	if got := len(BlockPropertyStates); got != 109 {
		t.Fatalf("参与属性匹配的方块数 = %d, want 109", got)
	}
	if got := len(ItemIDs); got != 1505 {
		t.Fatalf("物品数 = %d, want 1505", got)
	}
	if BlockLightStateCount != 29671 {
		t.Fatalf("方块状态数 = %d, want 29671", BlockLightStateCount)
	}
	// 状态 ID 必须连续覆盖 [0, BlockLightStateCount)，否则客户端调色板 ID
	// 与服务器注册表会把状态映射到错误方块。
	for i, r := range blockStateNameRanges {
		if i == 0 {
			if r.Start != 0 {
				t.Fatalf("首个状态区间从 %d 开始，want 0", r.Start)
			}
		} else if prev := blockStateNameRanges[i-1].End; r.Start != prev+1 {
			t.Fatalf("方块 %s 的状态区间从 %d 开始，前一段结束于 %d", r.Name, r.Start, prev)
		}
	}
	if last := blockStateNameRanges[len(blockStateNameRanges)-1]; last.End != BlockLightStateCount-1 {
		t.Fatalf("最后状态区间结束于 %d, want %d", last.End, BlockLightStateCount-1)
	}
}
