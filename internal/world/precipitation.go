//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

// Precipitation 等价原版 Biome.Precipitation：某位置是否会降水、以及降的是雨还是雪。
type Precipitation uint8

const (
	// PrecipitationNone 表示该群系不降水（沙漠、热带草原、恶地等）。
	PrecipitationNone Precipitation = iota
	// PrecipitationRain 表示降雨。
	PrecipitationRain
	// PrecipitationSnow 表示降雪。
	PrecipitationSnow
)

const (
	// precipitationHeightAdjustLimit 对应原版 Biome.TEMPERATURE_ADJUSTMENT_HEIGHT (Y=80)。
	precipitationHeightAdjustLimit = 80
	// precipitationSnowThreshold 对应原版 Biome.coldEnoughToSnow (temp < 0.15)。
	precipitationSnowThreshold = float32(0.15)
)

// biomePrecipitation 是各群系在海平面（Y<=80）的基础降水类型。
var biomePrecipitation = map[uint16]Precipitation{
	biomeDesert:          PrecipitationNone,
	biomeSavanna:         PrecipitationNone,
	biomeBadlands:        PrecipitationNone,
	biomeSnowyPlains:     PrecipitationSnow,
	biomeSnowyTaiga:      PrecipitationSnow,
	biomeSnowyBeach:      PrecipitationSnow,
	biomeSnowySlopes:     PrecipitationSnow,
	biomeFrozenPeaks:     PrecipitationSnow,
	biomeGrove:           PrecipitationSnow,
	biomeDeepOcean:       PrecipitationRain,
	biomeOcean:           PrecipitationRain,
	biomeBeach:           PrecipitationRain,
	biomeStonyShore:      PrecipitationRain,
	biomeRiver:           PrecipitationRain,
	biomeForest:          PrecipitationRain,
	biomeFlowerForest:    PrecipitationRain,
	biomeBirchForest:     PrecipitationRain,
	biomeDarkForest:      PrecipitationRain,
	biomeTaiga:           PrecipitationRain,
	biomeSwamp:           PrecipitationRain,
	biomeJungle:          PrecipitationRain,
	biomeSunflowerPlains: PrecipitationRain,
	biomeMeadow:          PrecipitationRain,
	biomeStonyPeaks:      PrecipitationRain,
	BiomePlains:          PrecipitationRain,
}

// biomeBaseTemperature 是原版 1.21.11 生物群系基础温度表，用于高海拔降温修正。
var biomeBaseTemperature = map[uint16]float32{
	biomeDesert:          2.0,
	biomeSavanna:         2.0,
	biomeBadlands:        2.0,
	biomeSnowyPlains:     0.0,
	biomeSnowyTaiga:      -0.5,
	biomeSnowyBeach:      0.05,
	biomeSnowySlopes:     -0.3,
	biomeFrozenPeaks:     -0.7,
	biomeGrove:           -0.2,
	biomeStonyShore:      0.2,
	biomeTaiga:           0.25,
	biomeDeepOcean:       0.5,
	biomeOcean:           0.5,
	biomeRiver:           0.5,
	biomeMeadow:          0.5,
	biomeBirchForest:     0.6,
	biomeForest:          0.7,
	biomeFlowerForest:    0.7,
	biomeDarkForest:      0.7,
	biomeBeach:           0.8,
	biomeSwamp:           0.8,
	biomeSunflowerPlains: 0.8,
	BiomePlains:          0.8,
	biomeJungle:          0.95,
	biomeStonyPeaks:      1.0,
}

type biomeClimate struct {
	temp   float32
	precip Precipitation
}

var biomeClimateByID = func() []biomeClimate {
	var maxID uint16
	for id := range biomePrecipitation {
		if id > maxID {
			maxID = id
		}
	}
	for id := range biomeBaseTemperature {
		if id > maxID {
			maxID = id
		}
	}
	table := make([]biomeClimate, int(maxID)+1)
	for i := range table {
		table[i] = biomeClimate{temp: 0.8, precip: PrecipitationRain}
	}
	for id, p := range biomePrecipitation {
		table[id].precip = p
	}
	for id, t := range biomeBaseTemperature {
		table[id].temp = t
	}
	return table
}()

var r1902BiomeClimateLen = uint16(len(biomeClimateByID))

// HeightAdjustedTemperature 按原版 Biome.getHeightAdjustedTemperature 计算海拔修正温度：
// Y > 80 时每升高 1 格降温 0.05/40 (0.00125)。
func HeightAdjustedTemperature(biome uint16, y int) float32 {
	temp := float32(0.8)
	if biome < r1902BiomeClimateLen {
		temp = biomeClimateByID[biome].temp
	}
	if y > precipitationHeightAdjustLimit {
		temp -= float32(y-precipitationHeightAdjustLimit) * 0.05 / 40.0
	}
	return temp
}

// PrecipitationAt 返回群系在基础高度（Y<=80）的降水类型（未知群系按降雨处理）。
func PrecipitationAt(biome uint16) Precipitation {
	if biome < r1902BiomeClimateLen {
		return biomeClimateByID[biome].precip
	}
	return PrecipitationRain
}

// PrecipitationAtY 按原版 Biome.getPrecipitationAt(BlockPos) 结合高度修正温度返回降水类型。
func PrecipitationAtY(biome uint16, y int) Precipitation {
	precip := PrecipitationRain
	temp := float32(0.8)
	if biome < r1902BiomeClimateLen {
		c := biomeClimateByID[biome]
		precip = c.precip
		temp = c.temp
	}
	if precip == PrecipitationNone {
		return PrecipitationNone
	}
	if y > precipitationHeightAdjustLimit {
		temp -= float32(y-precipitationHeightAdjustLimit) * 0.05 / 40.0
	}
	if temp < precipitationSnowThreshold {
		return PrecipitationSnow
	}
	return PrecipitationRain
}

// 常用群系 ID 的导出别名（降水判定与测试使用；其它群系常量仍为包内私有）。
var (
	// BiomeSnowyPlains 是雪原。
	BiomeSnowyPlains = biomeSnowyPlains
	// BiomeSnowyTaiga 是积雪针叶林。
	BiomeSnowyTaiga = biomeSnowyTaiga
	// BiomeSnowyBeach 是积雪沙滩。
	BiomeSnowyBeach = biomeSnowyBeach
	// BiomeSnowySlopes 是积雪山坡。
	BiomeSnowySlopes = biomeSnowySlopes
	// BiomeFrozenPeaks 是冰封山峰。
	BiomeFrozenPeaks = biomeFrozenPeaks
	// BiomeGrove 是雪林。
	BiomeGrove = biomeGrove
	// BiomeTaiga 是针叶林。
	BiomeTaiga = biomeTaiga
	// BiomeStonyShore 是石岸。
	BiomeStonyShore = biomeStonyShore
	// BiomeMeadow 是草甸。
	BiomeMeadow = biomeMeadow
	// BiomeStonyPeaks 是裸岩山峰。
	BiomeStonyPeaks = biomeStonyPeaks
	// BiomeDesert 是沙漠。
	BiomeDesert = biomeDesert
	// BiomeSavanna 是热带草原。
	BiomeSavanna = biomeSavanna
	// BiomeBadlands 是恶地。
	BiomeBadlands = biomeBadlands
)

// BiomePrecipitation 是 PrecipitationAt 的别名，便于调用方按“群系”语义使用。
func BiomePrecipitation(biome uint16) Precipitation {
	return PrecipitationAt(biome)
}
