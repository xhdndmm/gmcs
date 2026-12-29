//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPrecipitationFreezeSchedulesAdjacentFluidDecay 验证降雪群系中表层水源
// 结冰后触发周围流体更新，使相邻流动水按原版流体刻节奏衰减消失。
func TestPrecipitationFreezeSchedulesAdjacentFluidDecay(t *testing.T) {
	instance := newHopperTestServer(t)
	x, _, z := farmTestSpot(t, instance)
	setColumnBiome(t, instance, x, z, world.BiomeSnowyPlains)
	w := instance.testWorld()
	groundY := snowPad(t, instance, x, z)
	// 铺设平地承托相邻流动水。
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(x+1, groundY, z, stone)
	w.SetBlock(x+1, groundY+1, z, world.AirBlock)
	w.SetBlock(x, groundY+1, z, f37WaterState(t, 0))
	w.SetBlock(x+1, groundY+1, z, f37WaterState(t, 1))

	if !instance.tryPrecipitation(w, x, z) {
		t.Fatal("降雪群系水源未结冰")
	}
	if got := w.BlockAt(x, groundY+1, z); got != registry.BlockStateIDs["minecraft:ice"] {
		t.Fatalf("结冰后方块 = %d, want ice", got)
	}
	// 推进流体刻：相邻流动水已收到更新并逐步衰减为空气。
	for tick := 0; tick < 60; tick++ {
		instance.tickFluids()
	}
	if got := w.BlockAt(x+1, groundY+1, z); got != world.AirBlock {
		t.Fatalf("水源结冰后相邻流动水未衰减为空气: got %d", got)
	}
}

// TestPrecipitationBlockLightPreventsFreezeAndSnow 验证原版 Biome.shouldFreeze /
// Biome.shouldSnow 的方块光 < 10 条件：邻近高亮度方块光源时禁止结冰与积雪，
// 移除光源后恢复正常结冰与积雪堆积。
func TestPrecipitationBlockLightPreventsFreezeAndSnow(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.rules.storeInt("minecraft:max_snow_accumulation_height", snowMaxLayers)
	x, _, z := farmTestSpot(t, instance)
	setColumnBiome(t, instance, x, z, world.BiomeSnowyPlains)
	snowX := x + 20
	setColumnBiome(t, instance, snowX, z, world.BiomeSnowyPlains)
	w := instance.testWorld()
	groundY := snowPad(t, instance, x, z)
	groundY2 := snowPad(t, instance, snowX, z)
	glowstone := registry.BlockStateIDs["minecraft:glowstone"]

	// 1. 水源旁放荧石（方块光 >= 10）：不应结冰；暗处水源正常结冰。
	w.SetBlock(x, groundY+1, z, f37WaterState(t, 0))
	w.SetBlock(x-1, groundY+1, z, glowstone)
	if light := w.LightAt(x, groundY+1, z, false); light < precipitationBlockLightLimit {
		t.Fatalf("光源旁水源方块光 = %d, want >= %d", light, precipitationBlockLightLimit)
	}
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("方块光 >= 10 时水源不应结冰")
	}
	darkX := x + 12
	setColumnBiome(t, instance, darkX, z, world.BiomeSnowyPlains)
	darkGroundY := snowPad(t, instance, darkX, z)
	w.SetBlock(darkX, darkGroundY+1, z, f37WaterState(t, 0))
	if light := w.LightAt(darkX, darkGroundY+1, z, false); light >= precipitationBlockLightLimit {
		t.Fatalf("暗处水源方块光 = %d, want < %d", light, precipitationBlockLightLimit)
	}
	if !instance.tryPrecipitation(w, darkX, z) {
		t.Fatal("暗处水源（方块光 < 10）应正常结冰")
	}

	// 2. 地面旁放荧石（方块光 >= 10）：不应生成新雪层，也不应加厚已有雪层。
	w.SetBlock(snowX+1, groundY2+1, z, glowstone)
	if instance.tryPrecipitation(w, snowX, z) {
		t.Fatal("方块光 >= 10 时不应生成新雪层")
	}
	snow1, ok := snowLayerState(1)
	if !ok {
		t.Fatal("缺少 1 层雪状态")
	}
	w.SetBlock(snowX, groundY2+1, z, snow1)
	if instance.tryPrecipitation(w, snowX, z) {
		t.Fatal("方块光 >= 10 时不应加厚已有雪层")
	}
	w.SetBlock(snowX+1, groundY2+1, z, world.AirBlock)
	if !instance.tryPrecipitation(w, snowX, z) {
		t.Fatal("移除光源后已有雪层应加厚到 2 层")
	}
	if layers, isSnow := snowLayerCount(w.BlockAt(snowX, groundY2+1, z)); !isSnow || layers != 2 {
		t.Fatalf("加厚后雪层数 = %d (isSnow=%v), want 2", layers, isSnow)
	}
}

// TestPrecipitationRainAndSnowCauldronExposureAndTypes 验证降雨与降雪对炼药锅的
// 暴露规则、分层上限（0->1->2->3）与跨类型隔离（不互相覆盖水/岩浆/细雪锅）。
func TestPrecipitationRainAndSnowCauldronExposureAndTypes(t *testing.T) {
	instance := newHopperTestServer(t)
	x, _, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	groundY := snowPad(t, instance, x, z)
	cauldron := registry.BlockStateIDs["minecraft:cauldron"]
	lavaCauldron := registry.BlockStateIDs["minecraft:lava_cauldron"]
	stone := registry.BlockStateIDs["minecraft:stone"]

	// 降雨群系：空锅 -> water_cauldron 1 -> 2 -> 3（满后不再变）。
	setColumnBiome(t, instance, x, z, world.BiomePlains)
	w.SetBlock(x, groundY+1, z, cauldron)
	for want := 1; want <= 3; want++ {
		if !instance.tryPrecipitation(w, x, z) {
			t.Fatalf("降雨第 %d 次填充水锅失败", want)
		}
		wantState, _ := cauldronWaterState(want)
		if got := w.BlockAt(x, groundY+1, z); got != wantState {
			t.Fatalf("降雨后水锅状态 = %d, want level=%d (%d)", got, want, wantState)
		}
	}
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("满水锅不应继续被降雨修改")
	}
	// 降雨不应改写岩浆锅与细雪锅。
	w.SetBlock(x, groundY+1, z, lavaCauldron)
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("降雨不应改写岩浆锅")
	}
	snow1, _ := snowCauldronState(1)
	w.SetBlock(x, groundY+1, z, snow1)
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("降雨不应改写细雪锅")
	}
	// 上方有遮挡方块时，降雨不能填充炼药锅。
	w.SetBlock(x, groundY+1, z, cauldron)
	w.SetBlock(x, groundY+3, z, stone)
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("被屋顶遮挡的炼药锅不应被降雨填充")
	}
	w.SetBlock(x, groundY+3, z, world.AirBlock)

	// 降雪群系：空锅 -> powder_snow_cauldron 1 -> 2 -> 3（满后不再变）。
	setColumnBiome(t, instance, x, z, world.BiomeSnowyPlains)
	w.SetBlock(x, groundY+1, z, cauldron)
	for want := 1; want <= 3; want++ {
		if !instance.tryPrecipitation(w, x, z) {
			t.Fatalf("降雪第 %d 次填充细雪锅失败", want)
		}
		wantState, _ := snowCauldronState(want)
		if got := w.BlockAt(x, groundY+1, z); got != wantState {
			t.Fatalf("降雪后细雪锅状态 = %d, want level=%d (%d)", got, want, wantState)
		}
	}
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("满细雪锅不应继续被降雪修改")
	}
	// 降雪不应改写水锅与岩浆锅，且有屋顶遮挡时不填充。
	water1, _ := cauldronWaterState(1)
	w.SetBlock(x, groundY+1, z, water1)
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("降雪不应改写水锅")
	}
	w.SetBlock(x, groundY+1, z, cauldron)
	w.SetBlock(x, groundY+3, z, stone)
	instance.tryPrecipitation(w, x, z)
	if got := w.BlockAt(x, groundY+1, z); got != cauldron {
		t.Fatalf("被遮挡的空锅在降雪群系被误修改: got %d, want cauldron (%d)", got, cauldron)
	}
}

// TestPrecipitationPowderSnowDoesNotAccumulateSnowLayer 验证细雪方块上方
// 不堆积雪层，且细雪本身不受方块光融雪影响。
func TestPrecipitationPowderSnowDoesNotAccumulateSnowLayer(t *testing.T) {
	instance := newHopperTestServer(t)
	x, _, z := farmTestSpot(t, instance)
	setColumnBiome(t, instance, x, z, world.BiomeSnowyPlains)
	w := instance.testWorld()
	groundY := snowPad(t, instance, x, z)
	powderSnow, ok := registry.BlockStateIDs["minecraft:powder_snow"]
	if !ok {
		t.Fatal("缺少 minecraft:powder_snow 方块状态")
	}
	w.SetBlock(x, groundY+1, z, powderSnow)
	w.SetBlock(x, groundY+2, z, world.AirBlock)
	if instance.tryPrecipitation(w, x, z) {
		t.Fatal("细雪上方不应堆积雪层")
	}
	if got := w.BlockAt(x, groundY+2, z); got != world.AirBlock {
		t.Fatalf("细雪上方应保持空气: got %d", got)
	}
	// 细雪旁放高亮度方块光源也不应被 trySnowMeltAt 融化。
	w.SetBlock(x+1, groundY+1, z, registry.BlockStateIDs["minecraft:glowstone"])
	if instance.trySnowMeltAt(w, x, groundY+1, z) {
		t.Fatal("细雪不应被方块光融化")
	}
	if got := w.BlockAt(x, groundY+1, z); got != powderSnow {
		t.Fatalf("细雪被误修改: got %d", got)
	}
}
