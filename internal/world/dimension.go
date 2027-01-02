//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"fmt"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world/vanilla"
)

// Dimension 是 gmcs 支持的维度类型。
//
// 三个维度共用同一套内存区块模型（全局 Y = -64 起、384 格高），
// 但网络编码按各维度的实际高度范围裁剪：
//   - 主世界：min_y = -64、height = 384（24 个 section）；
//   - 下界/末地：min_y = 0、height = 256（16 个 section，对应全局
//     section 索引 [4, 20)）。
//
// 客户端根据同步注册表 dimension_type 的 min_y/height 解析区块数据，
// 因此发送越界的 section 会导致解析错位；编码路径必须使用 Dimension
// 提供的范围，不得直接使用全局 SectionCount。
type Dimension uint8

// 维度常量。
const (
	DimensionOverworld Dimension = iota
	DimensionNether
	DimensionEnd
)

const dimensionCount = 3

var (
	seaLevelOnce  sync.Once
	seaLevelCache [dimensionCount]int

	dimSettingsOnce  sync.Once
	dimSettingsCache [dimensionCount]vanilla.DimensionSettings

	dimTypeIDOnce  sync.Once
	dimTypeIDCache [dimensionCount]int32
)

var (
	r1803DimMinY        = [dimensionCount]int{WorldMinY, 0, 0}
	r1803DimHeight      = [dimensionCount]int{WorldHeight, 256, 256}
	r1803DimSections    = [dimensionCount]int{WorldHeight / SectionSize, 256 / SectionSize, 256 / SectionSize}
	r1803DimHasSkyLight = [dimensionCount]bool{true, false, true}
	r1803DimNames       = [dimensionCount]string{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"}
	r1803DimNoiseNames  = [dimensionCount]string{"minecraft:overworld", "minecraft:nether", "minecraft:end"}
)

func (d Dimension) cacheIndex() int {
	if d < dimensionCount {
		return int(d)
	}
	return int(DimensionOverworld)
}

// AllDimensions 返回全部维度（固定顺序，便于确定性遍历）。
func AllDimensions() []Dimension {
	return []Dimension{DimensionOverworld, DimensionNether, DimensionEnd}
}

// MinY 返回该维度最低方块的 Y 坐标（dimension_type 的 min_y）。
func (d Dimension) MinY() int {
	return r1803DimMinY[d.cacheIndex()]
}

// Height 返回该维度的总高度（dimension_type 的 height）。
func (d Dimension) Height() int {
	return r1803DimHeight[d.cacheIndex()]
}

// SectionCount 返回该维度需要发送/持久化的 section 数量。
func (d Dimension) SectionCount() int {
	return r1803DimSections[d.cacheIndex()]
}

// HasSkyLight 报告维度是否传播天空光。1.21.11 的 dimension_type：
// overworld=true、the_nether=false、the_end=true。末地虽然没有昼夜循环，
// 但天空光仍会从世界顶部向下传播，不能按下界处理。
// 光照路径会为每个区块调用这里，因此保持纯函数，不能每次解析 JSON。
func (d Dimension) HasSkyLight() bool {
	return r1803DimHasSkyLight[d.cacheIndex()]
}

// noiseSettingName 返回维度使用的原版噪声设置注册名。
func (d Dimension) noiseSettingName() string {
	return r1803DimNoiseNames[d.cacheIndex()]
}

// dimensionTypeName 返回维度使用的原版 dimension_type 注册名。
func (d Dimension) dimensionTypeName() string {
	return d.Name()
}

func r1803InitSeaLevel() {
	data, err := vanilla.Load()
	if err != nil {
		panic("world: 加载世界生成数据失败：" + err.Error())
	}
	for _, dim := range [...]Dimension{DimensionOverworld, DimensionNether, DimensionEnd} {
		setting, err := data.NoiseSetting(dim.noiseSettingName())
		if err != nil {
			panic("world: 读取海平面失败：" + err.Error())
		}
		seaLevelCache[dim] = setting.SeaLevel
	}
}

func r1803InitDimSettings() {
	data, err := vanilla.Load()
	if err != nil {
		panic("world: 加载世界生成数据失败：" + err.Error())
	}
	for _, dim := range [...]Dimension{DimensionOverworld, DimensionNether, DimensionEnd} {
		setting, err := data.DimensionType(dim.dimensionTypeName())
		if err != nil {
			panic("world: 读取维度设置失败：" + err.Error())
		}
		dimSettingsCache[dim] = setting
	}
}

func r1803InitDimTypeID() {
	for _, dim := range [...]Dimension{DimensionOverworld, DimensionNether, DimensionEnd} {
		id, ok := registry.SyncEntryID("minecraft:dimension_type", dim.Name())
		if !ok {
			panic("world: 同步注册表缺少维度类型 " + dim.Name())
		}
		dimTypeIDCache[dim] = id
	}
}

// SeaLevel 返回该维度噪声设置中的 sea_level（原版
// NoiseGeneratorSettings.seaLevel / ServerLevel.getSeaLevel()）。
// 主世界为 63（最高水方块位于 62），下界为 32，末地为 0。
func (d Dimension) SeaLevel() int {
	seaLevelOnce.Do(r1803InitSeaLevel)
	return seaLevelCache[d.cacheIndex()]
}

// DimensionSettings 返回该维度的原版 dimension_type 设置（刷怪亮度等）。
func (d Dimension) DimensionSettings() vanilla.DimensionSettings {
	dimSettingsOnce.Do(r1803InitDimSettings)
	return dimSettingsCache[d.cacheIndex()]
}

// SectionRange 返回该维度对应的全局 section 索引区间 [low, high)。
// 主世界为 [0, 24)；下界/末地为 [4, 20)（y = 0 对应全局 section 4）。
func (d Dimension) SectionRange() (int, int) {
	low := (d.MinY() - WorldMinY) / SectionSize
	return low, low + d.SectionCount()
}

// Name 返回维度的命名空间 ID（Login/Respawn 包的 dimension name）。
func (d Dimension) Name() string {
	return r1803DimNames[d.cacheIndex()]
}

// TypeID 返回同步注册表 minecraft:dimension_type 中该维度的条目 ID
// （Login/Respawn 包的 dimension type）。缺失属于部署错误。
func (d Dimension) TypeID() int32 {
	dimTypeIDOnce.Do(r1803InitDimTypeID)
	return dimTypeIDCache[d.cacheIndex()]
}

// ParseDimension 解析维度名（接受 "overworld"、"minecraft:overworld" 等写法，
// 大小写不敏感）；无法识别时返回 false。
func ParseDimension(name string) (Dimension, bool) {
	if len(name) > 64 {
		return 0, false
	}
	normalized := name
	if len(normalized) >= len("minecraft:") && equalFoldASCII(normalized[:len("minecraft:")], "minecraft:") {
		normalized = normalized[len("minecraft:"):]
	}
	switch len(normalized) {
	case len("overworld"):
		if equalFoldASCII(normalized, "overworld") {
			return DimensionOverworld, true
		}
	case len("the_nether"):
		if equalFoldASCII(normalized, "the_nether") {
			return DimensionNether, true
		}
	case len("nether"):
		if equalFoldASCII(normalized, "nether") {
			return DimensionNether, true
		}
	case len("the_end"):
		if equalFoldASCII(normalized, "the_end") {
			return DimensionEnd, true
		}
	case len("end"):
		if equalFoldASCII(normalized, "end") {
			return DimensionEnd, true
		}
	}
	return 0, false
}

// String 返回维度名，用于日志。
func (d Dimension) String() string {
	return d.Name()
}

// equalFoldASCII 判断 s 与全小写 ASCII 常量 target 是否大小写不敏感相等（零分配）。
func equalFoldASCII(s, target string) bool {
	if len(s) != len(target) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != target[i] {
			return false
		}
	}
	return true
}

// NewGenerator 按维度创建地形生成器。主世界只使用原版算法生成器；
// 下界/末地仍使用对应的维度生成器。
func NewGenerator(dimension Dimension, seed int64) (Generator, error) {
	switch dimension {
	case DimensionNether:
		generator, err := NewVanillaDimensionGenerator(DimensionNether, "minecraft:nether", seed)
		if err != nil {
			return nil, fmt.Errorf("初始化下界原版生成器失败：%w", err)
		}
		return generator, nil
	case DimensionEnd:
		generator, err := NewVanillaDimensionGenerator(DimensionEnd, "minecraft:end", seed)
		if err != nil {
			return nil, fmt.Errorf("初始化末地原版生成器失败：%w", err)
		}
		return generator, nil
	default:
		generator, err := NewVanillaGenerator(seed)
		if err != nil {
			return nil, fmt.Errorf("初始化主世界原版生成器失败：%w", err)
		}
		return generator, nil
	}
}

// DimensionScale 返回该维度与世界坐标的换算比例（下界 1:8）。
// factor 表示“主世界坐标 = 本维度坐标 × factor”。
func (d Dimension) DimensionScale() float64 {
	if d == DimensionNether {
		return 8
	}
	return 1
}

// dimensionDir 返回维度在世界目录下的子目录名（主世界使用世界目录本身）。
func dimensionDir(d Dimension) string {
	switch d {
	case DimensionNether:
		return "the_nether"
	case DimensionEnd:
		return "the_end"
	default:
		return ""
	}
}

// DimensionDir 返回维度在世界目录下的子目录名（主世界为空字符串，
// 表示直接使用世界目录）。
func DimensionDir(d Dimension) string {
	return dimensionDir(d)
}

// MustDimension 在解析失败时返回错误（供配置/命令使用）。
func ParseDimensionOrError(name string) (Dimension, error) {
	dimension, ok := ParseDimension(name)
	if !ok {
		return 0, fmt.Errorf("未知维度 %q（可用：overworld、the_nether、the_end）", name)
	}
	return dimension, nil
}
