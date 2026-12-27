//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"sort"
	"testing"
)

// TestBiomeAuditMatrix 校验全部 65 个群系的气候数据、噪声参数覆盖与
// 代表性群系边界（温度/降水/温度修正器），防止数据提取或解析静默丢失。
func TestBiomeAuditMatrix(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	climates := data.BiomeClimates()
	if len(data.Biomes) != 65 {
		t.Fatalf("embedded biome count = %d, want 65", len(data.Biomes))
	}
	if len(climates) != len(data.Biomes) {
		t.Fatalf("parsed biome climates = %d, want %d", len(climates), len(data.Biomes))
	}
	for name, c := range climates {
		if math.IsNaN(float64(c.temperature)) || math.IsInf(float64(c.temperature), 0) {
			t.Fatalf("%s temperature invalid: %v", name, c.temperature)
		}
		if math.IsNaN(float64(c.downfall)) || math.IsInf(float64(c.downfall), 0) {
			t.Fatalf("%s downfall invalid: %v", name, c.downfall)
		}
		if c.downfall < 0 || c.downfall > 1 {
			t.Fatalf("%s downfall = %v, want 0..1", name, c.downfall)
		}
		if c.temperature < -2 || c.temperature > 3 {
			t.Fatalf("%s temperature = %v out of supported range", name, c.temperature)
		}
	}
	// 参数表：主世界覆盖所有主世界群系，下界参数覆盖 5 个下界群系。
	overworldPoints, err := loadBiomeParameters(BiomeParameterFileName)
	if err != nil {
		t.Fatal(err)
	}
	netherPoints, err := loadBiomeParameters(BiomeParameterNetherFileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateBiomeParameterClimates(BiomeParameterFileName, overworldPoints, climates); err != nil {
		t.Fatal(err)
	}
	if err := validateBiomeParameterClimates(BiomeParameterNetherFileName, netherPoints, climates); err != nil {
		t.Fatal(err)
	}
	overworldSet := make(map[string]struct{})
	for _, point := range overworldPoints {
		for dimension, span := range point.spans {
			if span.min > span.max {
				t.Fatalf("point %s dimension %d span min>max: %v", point.biome, dimension, span)
			}
		}
		overworldSet[point.biome] = struct{}{}
	}
	netherSet := make(map[string]struct{})
	for _, point := range netherPoints {
		netherSet[point.biome] = struct{}{}
	}
	endNames := []string{
		"minecraft:the_end", "minecraft:end_barrens", "minecraft:end_highlands",
		"minecraft:end_midlands", "minecraft:small_end_islands",
	}
	// 65 个注册群系中，参数表覆盖主世界可采样群系 54 + 下界 5 + 末地 5，
	// 以及不参与多噪声参数表的 minecraft:the_void。
	assigned := map[string]struct{}{"minecraft:the_void": {}}
	for name := range overworldSet {
		assigned[name] = struct{}{}
	}
	for name := range netherSet {
		assigned[name] = struct{}{}
	}
	for _, name := range endNames {
		assigned[qualify(name)] = struct{}{}
	}
	for name := range climates {
		if _, ok := assigned[name]; !ok {
			t.Fatalf("biome %s is not covered by any dimension biome source", name)
		}
	}
	if len(overworldSet) != 54 || len(netherSet) != 5 {
		t.Fatalf("biome source coverage = overworld %d nether %d end %d, want 54/5/5(+the_void)",
			len(overworldSet), len(netherSet), len(endNames))
	}
	for _, name := range endNames {
		if _, ok := climates[qualify(name)]; !ok {
			t.Fatalf("missing end biome climate %s", name)
		}
		if climates[qualify(name)].hasPrecipitation {
			t.Fatalf("end biome %s must not have precipitation", name)
		}
	}
	for name := range netherSet {
		if climates[name].hasPrecipitation {
			t.Fatalf("nether biome %s must not have precipitation", name)
		}
	}
	// 群系专属地物/雕刻器池必须覆盖所有群系；未知引用由数据校验兜底。
	biomeNames := make([]string, 0, len(climates))
	for name := range climates {
		biomeNames = append(biomeNames, name)
	}
	sort.Strings(biomeNames)
	for _, name := range biomeNames {
		if _, ok := data.BiomeFeatures[name]; !ok {
			t.Fatalf("biome %s has no feature table", name)
		}
		if _, ok := data.BiomeCarvers[name]; !ok {
			t.Fatalf("biome %s has no carver table", name)
		}
	}
	// 代表性气候边界：沙漠干热、雪原冰冻、下界无降水、末地无降水。
	checkClimate := func(name string, temperature, downfall float32, precip, frozen bool) {
		t.Helper()
		c, ok := climates[qualify(name)]
		if !ok {
			t.Fatalf("missing biome %s", name)
		}
		if c.temperature != temperature || c.downfall != downfall ||
			c.hasPrecipitation != precip || c.frozen != frozen {
			t.Fatalf("%s climate = {temp:%v downfall:%v precip:%v frozen:%v}, want {%v %v %v %v}",
				name, c.temperature, c.downfall, c.hasPrecipitation, c.frozen,
				temperature, downfall, precip, frozen)
		}
	}
	checkClimate("minecraft:plains", 0.8, 0.4, true, false)
	checkClimate("minecraft:desert", 2.0, 0.0, false, false)
	checkClimate("minecraft:snowy_plains", 0.0, 0.5, true, false)
	checkClimate("minecraft:frozen_ocean", 0.0, 0.5, true, true)
	checkClimate("minecraft:nether_wastes", 2.0, 0.0, false, false)
	checkClimate("minecraft:the_end", 0.5, 0.5, false, false)
	if got, ok := climates["minecraft:the_void"]; !ok || got.hasPrecipitation {
		t.Fatalf("the_void climate must exist without precipitation")
	}
}
