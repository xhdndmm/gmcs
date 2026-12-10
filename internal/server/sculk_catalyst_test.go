//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 幽匿催化剂蔓延（1.21.11）回归测试。
//
// 原版依据（server.jar 1.21.11 反编译 + Mojang server mappings）：
//   - SculkSpreader.createLevelSpreader() =
//     new SculkSpreader(false, #sculk_replaceable, 10, 4, 10, 5)；
//   - ChargeCursor 初始 pos = 死亡位置向上 0.5 格所在方块；
//   - attemptSpreadVein 先在死亡格铺 sculk_vein，SculkVeinBlock 再把它
//     朝向的 #sculk_replaceable 方块转换成 sculk（每次 1 charge）；
//   - SculkBlock.getRandomGrowthState：random(11)==0 生长
//     can_summon=false 的 sculk_shrieker，否则生长 sculk_sensor；
//   - SculkBlock.getDecayPenalty 按到催化剂距离平方衰减；
//   - 8 格内的催化剂会消费死亡经验，使 LivingEntity.skipDropExperience()
//     生效（dropMobLoot 返回值报告该情况）。

// placeSculkCatalystTestBlock 放置方块默认状态并断言成功。
func placeSculkCatalystTestBlock(t *testing.T, w *world.World, x, y, z int, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块默认状态：%s", name)
	}
	if !w.SetBlock(x, y, z, state) {
		t.Fatalf("放置 %s 失败：(%d,%d,%d)", name, x, y, z)
	}
	return state
}

// sculkCatalystTestSetup 在测试平台中心放置催化剂，返回平台中心与地面 Y。
func sculkCatalystTestSetup(t *testing.T, instance *Server) (*world.World, int, int, int) {
	t.Helper()
	w := instance.testWorld()
	baseX, _, baseZ := redstoneBase(instance)
	groundY := hopperTestPad(t, instance, baseX, baseZ, 6)
	placeSculkCatalystTestBlock(t, w, baseX+3, groundY+1, baseZ, sculkCatalystBlockName)
	return w, baseX, groundY, baseZ
}

// TestSculkCatalystBloomConvertsBlocksAndPlacesVeins 验证一次死亡 bloom：
// 死亡格铺出脉络、下方 stone 被转换成 sculk，且非 #sculk_replaceable 方块
// （bedrock）保持原样。
func TestSculkCatalystBloomConvertsBlocksAndPlacesVeins(t *testing.T) {
	instance := newHopperTestServer(t)
	w, x, groundY, z := sculkCatalystTestSetup(t, instance)
	// hopperTestPad 的地面顶面是 groundY；死亡实体脚部在 groundY+1。
	deathY := groundY + 1
	// 死位高度放一块 bedrock：它不在 #sculk_replaceable 中，不能被转换。
	bedrock := placeSculkCatalystTestBlock(t, w, x+1, deathY, z, "minecraft:bedrock")

	if !instance.bloomSculkCatalyst(world.DimensionOverworld,
		float64(x)+0.5, float64(deathY), float64(z)+0.5, 8) {
		t.Fatal("死亡位置 8 格内存在催化剂，bloomSculkCatalyst = false")
	}

	if got := w.BlockAt(x, groundY, z); got == world.AirBlock {
		t.Fatal("死亡格下方的 stone 未被转换成 sculk")
	} else if name, _ := registry.BlockNameByState(got); name != sculkBlockName {
		t.Fatalf("死亡格下方方块 = %s, want %s", name, sculkBlockName)
	}

	if got := w.BlockAt(x+1, deathY, z); got != bedrock {
		t.Fatalf("非 #sculk_replaceable 的 bedrock 被改写：%d -> %d", bedrock, got)
	}

	foundVein := false
	for dx := -3; dx <= 3 && !foundVein; dx++ {
		for dy := -2; dy <= 3 && !foundVein; dy++ {
			for dz := -3; dz <= 3; dz++ {
				state := w.BlockAt(x+dx, deathY+dy, z+dz)
				if name, _ := registry.BlockNameByState(state); name == sculkVeinBlockName {
					foundVein = true
					break
				}
			}
		}
	}
	if !foundVein {
		t.Fatal("bloom 未在催化剂周围铺出 sculk_vein")
	}
}

// TestSculkCatalystBloomRequiresCatalyst 验证没有催化剂时不消费经验、不写方块。
func TestSculkCatalystBloomRequiresCatalyst(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, _, baseZ := redstoneBase(instance)
	groundY := hopperTestPad(t, instance, baseX, baseZ, 6)
	deathY := groundY + 1
	before := w.BlockAt(baseX, groundY, baseZ)
	if instance.bloomSculkCatalyst(world.DimensionOverworld,
		float64(baseX)+0.5, float64(deathY), float64(baseZ)+0.5, 8) {
		t.Fatal("范围内没有催化剂，bloomSculkCatalyst = true")
	}
	if got := w.BlockAt(baseX, groundY, baseZ); got != before {
		t.Fatalf("没有催化剂时方块被改写：%d -> %d", before, got)
	}
}

// TestDropMobLootReportsSculkChargeConsumption 验证 dropMobLoot 在催化剂范围内
// 返回 true（经验被转换成 sculk charge，调用方不再生成经验球）；范围外 false。
func TestDropMobLootReportsSculkChargeConsumption(t *testing.T) {
	instance := newHopperTestServer(t)
	_, x, groundY, z := sculkCatalystTestSetup(t, instance)
	deathY := groundY + 1
	if !instance.dropMobLoot(mobZombie, world.DimensionOverworld,
		float64(x)+0.5, float64(deathY), float64(z)+0.5, 0, false, true) {
		t.Fatal("催化剂范围内的僵尸死亡应报告 sculk charge 消费")
	}

	// 远离催化剂：同一区块内、8 格外且没有催化剂的位置。
	farX := x + 12
	if instance.dropMobLoot(mobZombie, world.DimensionOverworld,
		float64(farX)+0.5, float64(deathY), float64(z)+0.5, 0, false, true) {
		t.Fatal("催化剂范围外不应报告 sculk charge 消费")
	}
}

// TestSculkVeinStateLayout 验证按 blocks.json 排列构造的 sculk_vein 状态与
// 生成数据一致（状态 24969 = 全 true + waterlogged=true，25096 = 默认）。
func TestSculkVeinStateLayout(t *testing.T) {
	var none [6]bool
	state, ok := sculkVeinStateFor(none, false)
	if !ok {
		t.Fatal("sculkVeinStateFor(none,false) 失败")
	}
	if want, ok := registry.BlockStateIDs[sculkVeinBlockName]; !ok || state != want {
		t.Fatalf("sculk_vein 默认状态 = %d, want %d", state, want)
	}

	var all [6]bool
	for i := range all {
		all[i] = true
	}
	state, ok = sculkVeinStateFor(all, true)
	if !ok || state != 24969 {
		t.Fatalf("全朝向 + waterlogged 的 sculk_vein 状态 = %d ok=%v, want 24969", state, ok)
	}
	faces, waterlogged, ok := sculkVeinFaces(state)
	if !ok || !waterlogged {
		t.Fatalf("sculkVeinFaces(%d) = %v waterlogged=%v ok=%v", state, faces, waterlogged, ok)
	}
	for i, face := range faces {
		if !face {
			t.Fatalf("sculk_vein 朝向 %d 应为 true", i)
		}
	}
}

// TestSculkGrowthStateFor 验证生长状态：random(11)==0 为 can_summon=false 的
// sculk_shrieker，其余为 sculk_sensor。
func TestSculkGrowthStateFor(t *testing.T) {
	shrieker, ok := sculkGrowthStateFor(0, false)
	if !ok {
		t.Fatal("sculkGrowthStateFor(0) 失败")
	}
	canSummon, shrieking, waterlogged, ok := sculkShriekerFlags(shrieker)
	if !ok || canSummon || shrieking || waterlogged {
		t.Fatalf("生长尖啸者 = canSummon=%v shrieking=%v waterlogged=%v ok=%v, want false/false/false",
			canSummon, shrieking, waterlogged, ok)
	}

	sensor, ok := sculkGrowthStateFor(1, false)
	if !ok {
		t.Fatal("sculkGrowthStateFor(1) 失败")
	}
	if name, _ := registry.BlockNameByState(sensor); name != sculkSensorBlockName {
		t.Fatalf("非 0 roll 生长方块 = %s, want %s", name, sculkSensorBlockName)
	}
	phase, ok := sculkSensorPhaseOf(sensor)
	if !ok || phase != sculkSensorInactive {
		t.Fatalf("生长传感器相位 = %v ok=%v, want inactive", phase, ok)
	}
}

// TestSculkCatalystDecayPenalty 验证 SculkBlock.getDecayPenalty 公式。
func TestSculkCatalystDecayPenalty(t *testing.T) {
	tests := []struct {
		charge   int
		distance float64
		want     int
	}{
		{100, 4, 1},
		{100, 8, 2},
		{100, 24, 50},
		{1, 24, 1},
		{0, 24, 0},
	}
	for _, tc := range tests {
		if got := sculkCatalystDecayPenalty(tc.charge, tc.distance); got != tc.want {
			t.Errorf("sculkCatalystDecayPenalty(%d, %v) = %d, want %d",
				tc.charge, tc.distance, got, tc.want)
		}
	}
}

// TestSculkCatalystChargeForMob 验证死亡经验到 charge 的换算：幼年生物
// shouldDropExperience=false，不产生 charge。
func TestSculkCatalystChargeForMob(t *testing.T) {
	if got := sculkCatalystChargeForMob(mobZombie, false); got != int(mobKinds[mobZombie].experience) {
		t.Fatalf("成年僵尸 charge = %d, want %d", got, mobKinds[mobZombie].experience)
	}
	if got := sculkCatalystChargeForMob(mobZombie, true); got != 0 {
		t.Fatalf("幼年僵尸 charge = %d, want 0", got)
	}
	if got := sculkCatalystChargeForMob(mobBat, false); got != 0 {
		t.Fatalf("经验为 0 的蝙蝠 charge = %d, want 0", got)
	}
}
