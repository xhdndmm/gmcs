//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"testing"
)

// f33BiomeRouter 构造指定维度的 Router（只读使用）。
func f33BiomeRouter(t *testing.T, setting string) *Router {
	t.Helper()
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, setting, 4321)
	if err != nil {
		t.Fatal(err)
	}
	return router
}

// TestF33BiomePrecipitationBoundary 校验 Biome.getPrecipitationAt 的三态边界：
// has_precipitation=false 恒为 NONE；否则按 coldEnoughToSnow（温度严格小于
// 0.15）给出 SNOW，其余为 RAIN——温度恰好等于 0.15 仍然降雨。
func TestF33BiomePrecipitationBoundary(t *testing.T) {
	cases := []struct {
		label   string
		climate biomeClimate
		want    biomePrecipitation
	}{
		{"寒冷但无降水", biomeClimate{temperature: -0.7, hasPrecipitation: false}, biomePrecipitationNone},
		{"炎热且无降水", biomeClimate{temperature: 2, hasPrecipitation: false}, biomePrecipitationNone},
		{"温度恰好 0.15", biomeClimate{temperature: 0.15, hasPrecipitation: true}, biomePrecipitationRain},
		{"温度略低于 0.15", biomeClimate{temperature: 0.1499, hasPrecipitation: true}, biomePrecipitationSnow},
		{"温暖群系", biomeClimate{temperature: 0.8, hasPrecipitation: true}, biomePrecipitationRain},
		{"寒冷群系", biomeClimate{temperature: -0.5, hasPrecipitation: true}, biomePrecipitationSnow},
	}
	for _, c := range cases {
		// y=64 低于高度衰减阈值，且没有 FROZEN 修正器，温度即基础温度。
		if got := c.climate.precipitation(0, 64, 0); got != c.want {
			t.Fatalf("%s：precipitation = %v，want %v", c.label, got, c.want)
		}
	}
	// 真实数据：沙漠/恶地/热带草原不降水，雪原降雪，平原降雨。
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	climates := data.BiomeClimates()
	expected := map[string]biomePrecipitation{
		"minecraft:desert":       biomePrecipitationNone,
		"minecraft:badlands":     biomePrecipitationNone,
		"minecraft:savanna":      biomePrecipitationNone,
		"minecraft:snowy_plains": biomePrecipitationSnow,
		"minecraft:ice_spikes":   biomePrecipitationSnow,
		"minecraft:plains":       biomePrecipitationRain,
		"minecraft:ocean":        biomePrecipitationRain,
	}
	for name, want := range expected {
		climate, ok := climates[name]
		if !ok {
			t.Fatalf("缺少群系气候数据 %s", name)
		}
		if got := climate.precipitation(0, 64, 0); got != want {
			t.Fatalf("%s：precipitation = %v，want %v", name, got, want)
		}
	}
}

// TestF33BiomePrecipitationFrozenModifier 校验 FROZEN 温度修正器：
// 原版用 FROZEN_TEMPERATURE_NOISE 划出暖斑并把温度抬到 0.2，冰冻海洋因此
// 有既不结冰也不降雪的开口水域；暖斑外仍按基础温度（frozen_ocean = 0.0）
// 降雪。降水类型必须与高度调整温度一致。
func TestF33BiomePrecipitationFrozenModifier(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	climate, ok := data.BiomeClimates()["minecraft:frozen_ocean"]
	if !ok {
		t.Fatal("缺少 minecraft:frozen_ocean 的气候数据")
	}
	if !climate.frozen {
		t.Fatal("frozen_ocean 应带 temperature_modifier=frozen")
	}
	warmSpots, coldSpots := 0, 0
	for x := -512; x <= 512; x += 16 {
		for z := -512; z <= 512; z += 16 {
			temperature := climate.heightAdjustedTemperature(x, 64, z)
			if temperature != 0 && temperature != 0.2 {
				t.Fatalf("(%d,64,%d) 温度 = %v，want 0（基础温度）或 0.2（暖斑）", x, z, temperature)
			}
			want := biomePrecipitationSnow
			if temperature == 0.2 {
				want = biomePrecipitationRain
			}
			if got := climate.precipitation(x, 64, z); got != want {
				t.Fatalf("(%d,64,%d) 温度 %v 的降水 = %v，want %v", x, z, temperature, got, want)
			}
			if temperature == 0.2 {
				warmSpots++
			} else {
				coldSpots++
			}
		}
	}
	if warmSpots == 0 || coldSpots == 0 {
		t.Fatalf("冰冻海洋应同时出现暖斑与常规区：暖斑 %d，常规 %d", warmSpots, coldSpots)
	}
}

// TestF33BiomeHeightAdjustedTemperatureThreshold 锁定 Biome.getHeightAdjustedTemperature
// 的高度衰减起点是**常量 y=80**：y<=80 完全不衰减，y>80 每格降低 0.00125。
// 阈值与维度 sea_level 无关（下界 sea_level=32，按 seaLevel+17 会错算成 49）。
func TestF33BiomeHeightAdjustedTemperatureThreshold(t *testing.T) {
	climate := biomeClimate{temperature: 0.2, hasPrecipitation: true}
	if got := climate.heightAdjustedTemperature(0, 80, 0); got != 0.2 {
		t.Fatalf("y=80 的温度 = %v，want 0.2（不衰减）", got)
	}
	if got := climate.heightAdjustedTemperature(0, -64, 0); got != 0.2 {
		t.Fatalf("y=-64 的温度 = %v，want 0.2（不衰减）", got)
	}
	// 用原版常量 80 直接计算 y=400 的期望温度；TEMP_NOISE 只依赖 x/z，
	// 因此同一列上不同 y 的差值只由 y 决定。
	const f33BiomeVanillaThreshold = 80
	noise := float32(biomeTemperatureNoise.Value(0, 0, false) * 8)
	want := float32(0.2) - (noise+float32(400-f33BiomeVanillaThreshold))*0.05/40
	if got := climate.heightAdjustedTemperature(0, 400, 0); math.Abs(float64(got-want)) > 1e-6 {
		t.Fatalf("y=400 的温度 = %v，want %v", got, want)
	}
	if got := climate.precipitation(0, 400, 0); got != biomePrecipitationSnow {
		t.Fatalf("y=400 的降水 = %v，want snow", got)
	}
	// 高度单调：一旦某高度冷到降雪，更高处不会回到降雨。
	snowFrom := -1
	for y := 64; y <= 400; y++ {
		snow := climate.coldEnoughToSnow(0, y, 0)
		if snow && snowFrom < 0 {
			snowFrom = y
		}
		if !snow && snowFrom >= 0 {
			t.Fatalf("y=%d 比 y=%d 更高却不再是降雪", y, snowFrom)
		}
	}
	if snowFrom < 0 {
		t.Fatal("基础温度 0.2 的群系在 y<=400 内应出现降雪高度")
	}
}

// TestF33BiomeSurfaceTemperatureMatchesClimate 校验 SurfaceRules.temperature()
// 与降水判定共用同一份 Biome.coldEnoughToSnow：原版温度条件直接调用群系的
// 该方法，两条路径不能各自维护一份公式。
func TestF33BiomeSurfaceTemperatureMatchesClimate(t *testing.T) {
	system := &SurfaceSystem{seaLevel: 63}
	climates := []biomeClimate{
		{temperature: -0.7},
		{temperature: 0.0},
		{temperature: 0.1},
		{temperature: 0.2},
		{temperature: 0.5},
		{temperature: 0.8},
		{temperature: 0.0, frozen: true},
		{temperature: 0.5, frozen: true},
	}
	ys := []int{-64, 0, 63, 79, 80, 81, 96, 120, 200, 320}
	for _, climate := range climates {
		context := &surfaceContext{system: system, climate: climate}
		for _, x := range []int{-37, 0, 13} {
			for _, z := range []int{-19, 0, 27} {
				for _, y := range ys {
					context.blockX, context.blockY, context.blockZ = x, y, z
					want := climate.coldEnoughToSnow(x, y, z)
					if got := context.coldEnoughToSnow(); got != want {
						t.Fatalf("(%d,%d,%d) surfaceContext.coldEnoughToSnow = %v，want %v", x, y, z, got, want)
					}
					if got := (temperatureCondition{}).test(context); got != want {
						t.Fatalf("(%d,%d,%d) temperature() = %v，want %v", x, y, z, got, want)
					}
					if got := context.heightAdjustedTemperature(); got != climate.heightAdjustedTemperature(x, y, z) {
						t.Fatalf("(%d,%d,%d) 温度 = %v，want %v", x, y, z, got,
							climate.heightAdjustedTemperature(x, y, z))
					}
				}
			}
		}
	}
}

// TestF33BiomeSurfaceLegacyBiomeSampleY 校验地表构建的列群系采样高度：
// legacy_random_source 维度（下界/末地）在 y=0 采样，主世界用列顶。
func TestF33BiomeSurfaceLegacyBiomeSampleY(t *testing.T) {
	if got := (&SurfaceSystem{}).biomeSampleY(70); got != 70 {
		t.Fatalf("主世界列顶采样高度 = %d，want 70", got)
	}
	if got := (&SurfaceSystem{legacy: true}).biomeSampleY(70); got != 0 {
		t.Fatalf("legacy 维度采样高度 = %d，want 0", got)
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	overworld, err := data.NoiseSetting("minecraft:overworld")
	if err != nil {
		t.Fatal(err)
	}
	nether, err := data.NoiseSetting("minecraft:nether")
	if err != nil {
		t.Fatal(err)
	}
	if overworld.LegacyRandomSource {
		t.Fatal("主世界不应使用 legacy 随机源")
	}
	if !nether.LegacyRandomSource {
		t.Fatal("下界应使用 legacy 随机源")
	}
}

// TestF33BiomeParameterClimateCoverage 校验多噪声参数表与群系气候表的对应关系：
// 参数表引用的每个群系都必须有气候数据，否则 BiomeSource.Climate 会静默回退
// 到零值气候（温度 0、无降水），把降水与地表温度规则带到错误分支。
func TestF33BiomeParameterClimateCoverage(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	climates := data.BiomeClimates()
	for _, setting := range []string{"minecraft:overworld", "minecraft:nether"} {
		fileName := biomeParameterFileName(setting)
		points, err := loadBiomeParameters(fileName)
		if err != nil {
			t.Fatalf("%s：%v", setting, err)
		}
		if len(points) == 0 {
			t.Fatalf("%s 没有群系参数点", setting)
		}
		if err := validateBiomeParameterClimates(fileName, points, climates); err != nil {
			t.Fatalf("%s：%v", setting, err)
		}
	}
	// 参数表引用了未知群系时必须在构建期报错，而不是静默使用零值气候。
	missing := []biomeParameterPoint{{biome: "minecraft:not_a_biome"}}
	if err := validateBiomeParameterClimates("test", missing, climates); err == nil {
		t.Fatal("参数表引用未知群系时应报错")
	}
	if err := validateBiomeParameterClimates("test", missing,
		map[string]biomeClimate{"minecraft:not_a_biome": {}}); err != nil {
		t.Fatalf("气候数据齐全时不应报错：%v", err)
	}
}

// TestF33BiomeSurfaceBiomeReferenceValidation 校验地表规则的 biome 条件只能在
// 解析期引用数据包已有的群系：原版 codec 解析 biome_is 时就解析注册表引用，
// 未知群系直接失败，不会留下“永远匹配不到”的条件。
func TestF33BiomeSurfaceBiomeReferenceValidation(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	noises := NewNoiseRegistry(data, 4321)
	known := map[string]struct{}{"minecraft:plains": {}}

	condition, problems := parseSurfaceCondition(noises, known, "test",
		json.RawMessage(`{"type":"minecraft:biome","biome_is":["minecraft:plains"]}`))
	if len(problems) > 0 {
		t.Fatalf("已知群系条件解析失败：%v", problems[0])
	}
	context := &surfaceContext{biomeName: "minecraft:plains", hasBiome: true}
	if !condition.test(context) {
		t.Fatal("已知群系条件应匹配")
	}
	context.biomeName = "minecraft:desert"
	if condition.test(context) {
		t.Fatal("非条件内的群系不应匹配")
	}

	if _, problems := parseSurfaceCondition(noises, known, "test",
		json.RawMessage(`{"type":"minecraft:biome","biome_is":["minecraft:not_a_biome"]}`)); len(problems) == 0 {
		t.Fatal("未知群系应在解析期报错")
	}

	// 真实数据的三条地表规则（主世界/下界/末地）都要能通过引用校验。
	biomes := make(map[string]struct{}, len(data.Biomes))
	for name := range data.Biomes {
		biomes[qualify(name)] = struct{}{}
	}
	for _, setting := range []string{"minecraft:overworld", "minecraft:nether", "minecraft:end"} {
		noiseSetting, err := data.NoiseSetting(setting)
		if err != nil {
			t.Fatalf("%s：%v", setting, err)
		}
		var raw struct {
			SurfaceRule json.RawMessage `json:"surface_rule"`
		}
		if err := json.Unmarshal(noiseSetting.Raw, &raw); err != nil {
			t.Fatalf("%s：%v", setting, err)
		}
		if len(raw.SurfaceRule) == 0 {
			t.Fatalf("%s 缺少 surface_rule", setting)
		}
		registry := NewNoiseRegistryWithSetting(data, 4321, noiseSetting.LegacyRandomSource)
		if _, problems := parseSurfaceRule(registry, biomes, setting+"/surface_rule", raw.SurfaceRule); len(problems) > 0 {
			t.Fatalf("%s 地表规则解析失败：%v", setting, problems[0])
		}
	}

	// Router.surfaceRule 的群系集合来自数据包，主世界规则必须解析成功。
	router := f33BiomeRouter(t, "minecraft:overworld")
	if _, err := router.surfaceRule(); err != nil {
		t.Fatalf("主世界地表规则解析失败：%v", err)
	}
}
