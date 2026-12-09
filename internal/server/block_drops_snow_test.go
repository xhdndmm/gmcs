//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 雪层（minecraft:snow，layers 1–8）与雪块的掉落测试。
//
// 规则（见 blockDrops）：
//   - 雪层无精准采集时掉落雪球，数量等于雪层数（时运不影响），
//     精准采集掉落雪层方块本身（minecraft:snow）；
//   - 雪块固定 4 个雪球（时运不影响），精准采集掉落雪块本身；
//   - SnowLayerBlock.randomTick 融化走 dropResources，与破坏共用同一张掉落表。

// snowLayerTestState 返回指定层数的雪层方块状态。
func snowLayerTestState(t *testing.T, layers int) uint16 {
	t.Helper()
	state, ok := snowLayerState(layers)
	if !ok {
		t.Fatalf("缺少 %d 层雪层状态", layers)
	}
	return state
}

// snowLayerTestEnchantedShovel 返回带单个附魔的钻石锹（雪层的正确工具）。
func snowLayerTestEnchantedShovel(t *testing.T, enchantment string, level int32) item.Stack {
	t.Helper()
	id, ok := registry.EnchantmentID(enchantment)
	if !ok {
		t.Fatalf("缺少附魔 %s", enchantment)
	}
	return item.Stack{
		ItemID:       mustItemID(t, "minecraft:diamond_shovel"),
		Count:        1,
		Enchantments: []item.EnchantmentEntry{{ID: id, Level: level}},
	}
}

// TestSnowLayerDropSnowballsPerLayer 验证雪层破坏掉落雪球、数量等于层数：
// 1/4/8 层分别掉 1/4/8 个雪球；时运 III 不改变数量；精准采集掉雪层方块本身。
func TestSnowLayerDropSnowballsPerLayer(t *testing.T) {
	instance := newHopperTestServer(t)
	silk := snowLayerTestEnchantedShovel(t, "minecraft:silk_touch", 1)
	fortune := snowLayerTestEnchantedShovel(t, "minecraft:fortune", 3)

	for _, layers := range []int{1, 4, 8} {
		state := snowLayerTestState(t, layers)
		for _, held := range []struct {
			name string
			held item.Stack
		}{
			{"空手", item.Empty()},
			{"时运 III", fortune},
		} {
			drops := instance.blockDrops(state, held.held)
			if len(drops) != 1 || drops[0].Item != "minecraft:snowball" ||
				drops[0].Count != int32(layers) {
				t.Errorf("%d 层雪层（%s）掉落 = %+v，want minecraft:snowball×%d",
					layers, held.name, drops, layers)
			}
		}
		drops := instance.blockDrops(state, silk)
		if len(drops) != 1 || drops[0].Item != "minecraft:snow" || drops[0].Count != 1 {
			t.Errorf("%d 层雪层（精准采集）掉落 = %+v，want minecraft:snow×1", layers, drops)
		}
	}
}

// TestSnowBlockDropUnaffectedBySnowLayerRule 验证雪块掉落不受雪层规则影响：
// 固定 4 个雪球（时运不影响），精准采集掉雪块本身。
func TestSnowBlockDropUnaffectedBySnowLayerRule(t *testing.T) {
	instance := newHopperTestServer(t)
	state, err := registry.BlockStateID("minecraft:snow_block")
	if err != nil {
		t.Fatal(err)
	}
	silk := snowLayerTestEnchantedShovel(t, "minecraft:silk_touch", 1)
	fortune := snowLayerTestEnchantedShovel(t, "minecraft:fortune", 3)

	for _, held := range []struct {
		name string
		held item.Stack
	}{
		{"空手", item.Empty()},
		{"时运 III", fortune},
	} {
		drops := instance.blockDrops(state, held.held)
		if len(drops) != 1 || drops[0].Item != "minecraft:snowball" || drops[0].Count != 4 {
			t.Errorf("雪块（%s）掉落 = %+v，want minecraft:snowball×4", held.name, drops)
		}
	}
	drops := instance.blockDrops(state, silk)
	if len(drops) != 1 || drops[0].Item != "minecraft:snow_block" || drops[0].Count != 1 {
		t.Errorf("雪块（精准采集）掉落 = %+v，want minecraft:snow_block×1", drops)
	}
}

// TestSnowLayerMeltDropsSnowballs 验证融化路径（SnowLayerBlock.randomTick）
// 使用与破坏相同的掉落表：4 层雪层融化生成 1 个含 4 个雪球的掉落物。
func TestSnowLayerMeltDropsSnowballs(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	snow := snowLayerTestState(t, 4)
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}

	if !w.SetBlock(baseX, floorY, baseZ, snow) {
		t.Fatal("放置雪层失败")
	}
	if !w.SetBlock(baseX+1, floorY, baseZ, glowstone) {
		t.Fatal("放置发光方块失败")
	}
	if light := w.LightAt(baseX, floorY, baseZ, false); light <= snowMeltBlockLight {
		t.Fatalf("雪层方块光 = %d，want > %d", light, snowMeltBlockLight)
	}
	if !instance.trySnowMelt(w, baseX, baseZ) {
		t.Fatal("亮处雪层应融化")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != world.AirBlock {
		t.Fatalf("融化后方块状态 = %d，want 空气", got)
	}

	snowballID := mustItemID(t, "minecraft:snowball")
	instance.entityMu.Lock()
	dropped := make([]*itemEntity, 0, len(instance.items))
	for _, e := range instance.items {
		dropped = append(dropped, e)
	}
	instance.entityMu.Unlock()
	if len(dropped) != 1 {
		t.Fatalf("融化掉落物数量 = %d，want 1：%+v", len(dropped), dropped)
	}
	if dropped[0].Stack.ItemID != snowballID || dropped[0].Stack.Count != 4 {
		t.Fatalf("融化掉落物 = 物品 %d ×%d，want %d ×4（雪球）",
			dropped[0].Stack.ItemID, dropped[0].Stack.Count, snowballID)
	}
}
