//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestStructureBiomeSampleUsesStartHeight 回归结构群系判定位置：原版
// Structure.isValidBiome 在**生成点**（GenerationStub.position）上取
// getNoiseBiome，对带绝对/均匀 start_height 的地下结构，采样 y 就是
// start_height，而不是固定 y=64。
//
// 此前 biomeAllowed 一律在 y=64 采群系，导致只在深暗之域（deep_dark）出现的
// ancient_city 永远被判为“群系不允许”，整座远古城市（含其深层洞穴）缺失。
func TestStructureBiomeSampleUsesStartHeight(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	city, ok := runtime.defs["minecraft:ancient_city"]
	if !ok {
		t.Fatal("未加载 ancient_city 结构定义")
	}
	if got := runtime.biomeSampleY(router, city, 0, 0); got != -27 {
		t.Fatalf("ancient_city 群系采样 y = %d，want -27（start_height absolute）", got)
	}
	// 地表投影结构（村庄）保持 y=64，避免为每个候选多生成一次地形高度图。
	if village, ok := runtime.defs["minecraft:village_plains"]; ok {
		if got := runtime.biomeSampleY(router, village, 0, 0); got != 64 {
			t.Fatalf("village_plains 群系采样 y = %d，want 64", got)
		}
	}

	// 找一个 deep_dark 列：在 y=-27 上是 deep_dark，在 y=64 上不是。
	biomes := router.biomes
	if biomes == nil {
		t.Skip("没有 BiomeSource")
	}
	var found bool
	for x := 0; x < 8192 && !found; x += 16 {
		for z := 0; z < 8192; z += 16 {
			if biomes.BiomeAtBlock(x, -27, z) != "minecraft:deep_dark" {
				continue
			}
			if biomes.BiomeAtBlock(x, 64, z) == "minecraft:deep_dark" {
				continue
			}
			found = true
			if !runtime.biomeAllowed(city, biomes, x, -27, z) {
				t.Fatalf("deep_dark(%d,%d) 在 y=-27 应允许 ancient_city", x, z)
			}
			if runtime.biomeAllowed(city, biomes, x, 64, z) {
				t.Fatalf("deep_dark(%d,%d) 在 y=64 不应允许 ancient_city（该高度不是深暗之域）", x, z)
			}
			break
		}
	}
	if !found {
		t.Skip("种子 4321 附近没有找到 deep_dark 列")
	}
}
