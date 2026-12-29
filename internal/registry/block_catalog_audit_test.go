//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"math"
	"sort"
	"strings"
	"testing"
)

// TestAll1166RegisteredBlocksAcceptanceAudit 对 1.21.11 注册表全部 1,166 个方块
// 及它们的每一个合法 BlockState 执行逐方块、逐状态验收：
//   - 注册表总数精确为 1,166，且所有名称符合 minecraft:<path> 命名空间格式；
//   - 默认状态与状态区间（BlockStateRangeOf）一致且反向映射（BlockNameByState）完整；
//   - 碰撞盒边界有效（X/Z ∈ [0,16]、Y ∈ [0,24]、X1<X2、Y1<Y2、Z1<Z2）且与 BlockStateCollides 一致；
//   - 光照属性（emission/block ∈ [0,15]）、硬度（有限值且 >=0 或 -1）、活塞推反应合法；
//   - 含水状态对（BlockStateWaterloggedPair）严格满足同方块对合性（toggle(toggle(s)) == s）。
func TestAll1166RegisteredBlocksAcceptanceAudit(t *testing.T) {
	const expectedBlockCount = 1166
	if got := len(BlockStateIDs); got != expectedBlockCount {
		t.Fatalf("registered block count = %d, want %d", got, expectedBlockCount)
	}

	names := make([]string, 0, len(BlockStateIDs))
	for name := range BlockStateIDs {
		names = append(names, name)
	}
	sort.Strings(names)

	totalStates := 0
	waterloggedPairs := 0
	for _, name := range names {
		if !strings.HasPrefix(name, "minecraft:") || len(name) <= len("minecraft:") {
			t.Errorf("invalid block identifier %q", name)
			continue
		}
		defaultID, err := BlockStateID(name)
		if err != nil {
			t.Errorf("BlockStateID(%q) failed: %v", name, err)
			continue
		}
		rng, ok := BlockStateRangeOf(defaultID)
		if !ok {
			t.Errorf("BlockStateRangeOf(%q, %d) missing", name, defaultID)
			continue
		}
		if rng.Name != name || defaultID < rng.Start || defaultID > rng.End {
			t.Errorf("block %q range mismatch: default=%d range=%+v", name, defaultID, rng)
			continue
		}

		pr := PushReactionOf(name)
		if pr > PushReactionPushOnly {
			t.Errorf("block %q has invalid PushReaction %d", name, pr)
		}

		for state := rng.Start; state <= rng.End; state++ {
			totalStates++
			revName, ok := BlockNameByState(state)
			if !ok || revName != name {
				t.Errorf("BlockNameByState(%d) = (%q, %v), want (%q, true)", state, revName, ok, name)
			}

			emission, blockLight := BlockLightAttributes(state)
			if emission > 15 || blockLight > 15 {
				t.Errorf("block %q state %d invalid light attributes: emission=%d block=%d", name, state, emission, blockLight)
			}

			boxes := BlockStateShape(state)
			collides := BlockStateCollides(state)
			if collides != (len(boxes) > 0) {
				t.Errorf("block %q state %d BlockStateCollides=%v disagrees with len(BlockStateShape)=%d", name, state, collides, len(boxes))
			}
			for bi, b := range boxes {
				if b.X1 >= b.X2 || b.Y1 >= b.Y2 || b.Z1 >= b.Z2 || b.X2 > 16 || b.Z2 > 16 || b.Y2 > 24 {
					t.Errorf("block %q state %d box[%d] invalid bounds: %+v", name, state, bi, b)
				}
			}

			hardness, _ := BlockHardness(state)
			if math.IsNaN(float64(hardness)) || math.IsInf(float64(hardness), 0) || (hardness < 0 && hardness != -1) {
				t.Errorf("block %q state %d invalid hardness: %v", name, state, hardness)
			}

			if paired, hasPair := BlockStateWaterloggedPair(state); hasPair {
				waterloggedPairs++
				pairName, pairOK := BlockNameByState(paired)
				if !pairOK || pairName != name {
					t.Errorf("block %q state %d waterlogged pair %d resolved to (%q, %v)", name, state, paired, pairName, pairOK)
				}
				back, backOK := BlockStateWaterloggedPair(paired)
				if !backOK || back != state {
					t.Errorf("block %q state %d waterlogged pair not involutive: pair=%d back=(%d, %v)", name, state, paired, back, backOK)
				}
				if BlockStateWaterlogged(state) == BlockStateWaterlogged(paired) {
					t.Errorf("block %q state %d and pair %d share identical waterlogged flag", name, state, paired)
				}
			}
		}
	}

	if totalStates < expectedBlockCount {
		t.Fatalf("unexpectedly small total state count: %d", totalStates)
	}
	t.Logf("audited %d registered blocks, %d total block states, %d waterlogged pair links", len(names), totalStates, waterloggedPairs)
}
