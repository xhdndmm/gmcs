//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// 织布机与图案复制配方的旗帜层数边界测试（F31）。
//
// 关注点：
//  1. 织布机层数上限（loomMaxBannerLayers = 6）：5 层旗帜可以织入第 6 层，
//     已满 6 层的旗帜不再产出结果，且结果计算不修改输入槽。
//  2. result 的下标防御：selected 越界时返回空结果而不是 panic。
//  3. 旗帜复制与盾牌装饰沿用同一层数上限，并继续复制图案与底色。
//
// 原版依据：LoomMenu 在旗帜图案层数 ≥ 6 时不再产出结果；旗帜复制/盾牌装饰
// 都在原版 crafting_special_* 配方中复制 banner_patterns。近似：原版合法路径
// 得不到超过 6 层的旗帜，复制配方的上限校验只影响异常/损坏组件。
// 未验证：真实客户端在第 7 层图案时的 UI 反馈（客户端不渲染该按钮）。

const (
	f31BannerServerBannerItem  = "minecraft:white_banner"
	f31BannerServerShieldItem  = "minecraft:shield"
	f31BannerServerDyeItem     = "minecraft:red_dye"
	f31BannerServerPatternItem = "minecraft:creeper_banner_pattern"
)

// f31BannerServerDyeColor 是红色染料的 DyeColor ID（14）。
const f31BannerServerDyeColor int32 = 14

// f31BannerServerPattern 是苦力怕图案物品解锁的图案注册名。
const f31BannerServerPattern = "minecraft:creeper"

// f31BannerServerStack 返回指定注册名与数量的堆栈。
func f31BannerServerStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("缺少物品 %s: %v", name, err)
	}
	return stack
}

// f31BannerServerBanner 返回一面带 layers 层图案的白色旗帜（颜色 0–15 轮换）。
func f31BannerServerBanner(t *testing.T, layers int) item.Stack {
	t.Helper()
	bannerLayers := make([]item.BannerLayer, layers)
	for i := range bannerLayers {
		bannerLayers[i] = item.BannerLayer{Pattern: f31BannerServerPattern, Color: int32(i % 16)}
	}
	return f31BannerServerStack(t, f31BannerServerBannerItem, 1).WithBannerLayers(bannerLayers)
}

// f31BannerServerLoom 返回一个已放入旗帜/染料/图案物品的织布机状态。
// 图案物品只解锁一个图案（pattern_item/creeper 标签），因此会自动选中下标 0。
func f31BannerServerLoom(t *testing.T, banner item.Stack) *loomState {
	t.Helper()
	state := &loomState{selected: -1, synced: -1}
	state.setInput(loomBannerSlot, banner)
	state.setInput(loomDyeSlot, f31BannerServerStack(t, f31BannerServerDyeItem, 2))
	state.setInput(loomPatternSlot, f31BannerServerStack(t, f31BannerServerPatternItem, 1))
	return state
}

// f31BannerServerCorruptLayers 返回一个无法解析的 banner_patterns 负载：
// 层数 1，图案 Holder 越界（同步注册表条目数 + 1），且缺少颜色字段。
func f31BannerServerCorruptLayers() []byte {
	holder := int32(len(registry.SyncEntryNames("minecraft:banner_pattern"))) + 1
	return []byte{0x01, byte(holder)}
}

// TestF31BannerLoomLayerCap 验证织布机的 6 层上限：5 层旗帜可以织入第 6 层
// （图案与染料颜色取自输入槽，结果数量为 1、不修改输入），已满 6 层的旗帜
// 无论选择状态如何都不产出结果；无法解析的 banner_patterns 同样不产出结果。
func TestF31BannerLoomLayerCap(t *testing.T) {
	banner := f31BannerServerBanner(t, loomMaxBannerLayers-1)
	state := f31BannerServerLoom(t, banner)
	result := state.result()
	if result.IsEmpty() {
		t.Fatal("5 层旗帜应能织入第 6 层")
	}
	layers, ok := result.BannerLayers()
	if !ok || len(layers) != loomMaxBannerLayers {
		t.Fatalf("结果层数 = %d (ok=%v)，期望 %d", len(layers), ok, loomMaxBannerLayers)
	}
	last := layers[len(layers)-1]
	if last.Pattern != f31BannerServerPattern || last.Color != f31BannerServerDyeColor {
		t.Fatalf("新增层 = %+v，期望 %s/%d", last, f31BannerServerPattern, f31BannerServerDyeColor)
	}
	if result.Count != 1 {
		t.Fatalf("结果数量 = %d，期望 1", result.Count)
	}
	// 结果必须是副本：输入槽的旗帜层数不变。
	if count, ok := state.input(loomBannerSlot).BannerLayerCount(); !ok || count != int32(loomMaxBannerLayers-1) {
		t.Fatalf("计算结构修改了输入旗帜：层数 = %d (ok=%v)", count, ok)
	}

	// 已满 6 层：refresh 清空选择，因此结果槽为空。
	full := f31BannerServerLoom(t, f31BannerServerBanner(t, loomMaxBannerLayers))
	if !full.result().IsEmpty() {
		t.Fatal("已满 6 层的旗帜不应产出结果")
	}
	// 即使按钮点击把 selected 重新设为 0（客户端仍可能点选），result 仍必须
	// 因层数上限拒绝产出。
	if !full.selectPattern(0) {
		t.Fatal("图案下标 0 在可选列表中，selectPattern 应成功")
	}
	if !full.result().IsEmpty() {
		t.Fatal("selected 有效但层数已达上限时不得产出结果")
	}

	// 损坏的 banner_patterns 组件不能被当成“0 层”继续织入。
	corrupt := f31BannerServerStack(t, f31BannerServerBannerItem, 1).
		WithComponent(item.ComponentBannerPatterns, f31BannerServerCorruptLayers())
	if !f31BannerServerLoom(t, corrupt).result().IsEmpty() {
		t.Fatal("无法解析的图案组件不应产出结果")
	}
}

// TestF31BannerLoomSelectionBounds 验证 result 对 selected 的上下界防御：
// 越界下标返回空结果（不 panic），合法下标仍能产出带图案的结果。
func TestF31BannerLoomSelectionBounds(t *testing.T) {
	state := f31BannerServerLoom(t, f31BannerServerBanner(t, 0))
	if state.result().IsEmpty() {
		t.Fatal("合法输入应产出结果")
	}
	for _, selected := range []int32{1, 2, 99, -3} {
		state.mu.Lock()
		state.selected = selected
		state.mu.Unlock()
		if !state.result().IsEmpty() {
			t.Fatalf("selected = %d 越界时应返回空结果", selected)
		}
	}
	state.mu.Lock()
	state.selected = 0
	state.mu.Unlock()
	if layers, ok := state.result().BannerLayers(); !ok || len(layers) != 1 {
		t.Fatalf("恢复合法下标后应产出 1 层图案：%+v (ok=%v)", layers, ok)
	}
}

// TestF31BannerCopyRecipeLayerCap 验证图案复制配方沿用织布机层数上限：
// 6 层旗帜可以复制到盾牌/另一面旗帜，7 层旗帜（异常组件）被拒绝；
// 复制结果保留全部图案与底色，并保持既有“每个非空格消耗 1 个”的扣料。
func TestF31BannerCopyRecipeLayerCap(t *testing.T) {
	shield := f31BannerServerStack(t, f31BannerServerShieldItem, 1)
	shield.Damage = 7
	shieldID := shield.ItemID

	grid := make([]item.Stack, 9)
	grid[0] = shield
	grid[4] = f31BannerServerBanner(t, loomMaxBannerLayers)
	recipe, ok := shieldDecorationRecipe(grid)
	if !ok {
		t.Fatal("6 层旗帜 + 盾牌应匹配盾牌装饰配方")
	}
	layers, layersOK := recipe.result.BannerLayers()
	if !layersOK || len(layers) != loomMaxBannerLayers {
		t.Fatalf("盾牌图案 = %d 层 (ok=%v)，期望 %d", len(layers), layersOK, loomMaxBannerLayers)
	}
	if recipe.result.ItemID != shieldID || recipe.result.Count != 1 || recipe.result.Damage != 7 {
		t.Fatalf("盾牌结果 = %+v，期望保留盾牌 ID/数量 1/耐久 7", recipe.result)
	}
	if color, ok := recipe.result.BaseColor(); !ok || color != 0 {
		t.Fatalf("盾牌底色 = %d (ok=%v)，期望白色 0", color, ok)
	}
	for slot, count := range recipe.consume {
		want := int32(0)
		if slot == 0 || slot == 4 {
			want = 1
		}
		if count != want {
			t.Fatalf("槽位 %d 消耗 = %d，期望 %d", slot, count, want)
		}
	}

	// 7 层旗帜（只能来自异常组件）不得再复制到盾牌。
	over := make([]item.Stack, 9)
	over[0] = shield
	over[4] = f31BannerServerBanner(t, loomMaxBannerLayers+1)
	if _, ok := shieldDecorationRecipe(over); ok {
		t.Fatal("超过层数上限的旗帜不应匹配盾牌装饰配方")
	}

	// 旗帜复制：6 层 + 同色空白旗帜可以复制，7 层被拒绝。
	duplicate := make([]item.Stack, 9)
	duplicate[0] = f31BannerServerBanner(t, loomMaxBannerLayers)
	duplicate[1] = f31BannerServerStack(t, f31BannerServerBannerItem, 1)
	recipe, ok = bannerDuplicateRecipe(duplicate)
	if !ok {
		t.Fatal("6 层旗帜 + 同色空白旗帜应匹配旗帜复制配方")
	}
	if layers, ok := recipe.result.BannerLayers(); !ok || len(layers) != loomMaxBannerLayers || recipe.result.Count != 1 {
		t.Fatalf("旗帜复制结果 = %d 层 数量 %d (ok=%v)", len(layers), recipe.result.Count, ok)
	}
	over = make([]item.Stack, 9)
	over[0] = f31BannerServerBanner(t, loomMaxBannerLayers+1)
	over[1] = f31BannerServerStack(t, f31BannerServerBannerItem, 1)
	if _, ok := bannerDuplicateRecipe(over); ok {
		t.Fatal("超过层数上限的旗帜不应匹配旗帜复制配方")
	}
}
