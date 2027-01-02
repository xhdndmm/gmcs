//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 1.21.11 生物变体（Cow/Pig/Chicken/Cat/Wolf/Rabbit/Parrot）的服务端实现。
//
// 变体编号直接使用原版同步注册表（minecraft:*_variant）的注册表顺序，
// 元数据使用 Holder / VarInt 枚举编码，持久化字段与 entities.json 一一对应。
// 自然生成按原版数据包的生成条件（群系标签、群系名）选择；Cat 的
// cats_spawn_as_black 结构与月亮亮度条件暂未实现，先在 10 个默认变体中
// 均匀随机（all_black 仍可通过繁殖继承），作为已知近似记录在 docs/TODO.md。
//
// 繁殖规则对照 1.21.11 服务端字节码：
//   - Cow/Pig/Chicken：子代 50% 继承母亲或父亲的变体；
//   - Cat/Wolf：子代变体 50% 继承双亲之一；Wolf 额外随机 7 种声音变体；
//   - Rabbit：先按出生群系随机，再 1/20 概率在父母中随机继承；
//   - Parrot：本身不能繁殖（getBreedOffspring 返回 null），仅自然生成随机；
//   - 农场动物（Cow/Pig/Chicken）：寒冷/温暖群系标签优先，其余 temperate。

const (
	cowVariantCold uint8 = iota
	cowVariantTemperate
	cowVariantWarm
	cowVariantCount
)

const (
	pigVariantCold uint8 = iota
	pigVariantTemperate
	pigVariantWarm
	pigVariantCount
)

const (
	chickenVariantCold uint8 = iota
	chickenVariantTemperate
	chickenVariantWarm
	chickenVariantCount
)

// cat_variant 注册表顺序（data_generated.go）。
const (
	catVariantAllBlack uint8 = iota
	catVariantBlack
	catVariantBritishShorthair
	catVariantCalico
	catVariantJellie
	catVariantPersian
	catVariantRagdoll
	catVariantRed
	catVariantSiamese
	catVariantTabby
	catVariantWhite
	catVariantCount
)

// wolf_variant 注册表顺序。
const (
	wolfVariantAshen uint8 = iota
	wolfVariantBlack
	wolfVariantChestnut
	wolfVariantPale
	wolfVariantRusty
	wolfVariantSnowy
	wolfVariantSpotted
	wolfVariantStriped
	wolfVariantWoods
	wolfVariantCount
)

// wolf_sound_variant 注册表顺序。
const (
	wolfSoundVariantAngry uint8 = iota
	wolfSoundVariantBig
	wolfSoundVariantClassic
	wolfSoundVariantCute
	wolfSoundVariantGrumpy
	wolfSoundVariantPuglin
	wolfSoundVariantSad
	wolfSoundVariantCount
)

// Rabbit.Variant 的线上数字 ID（默认变体按 0–5，杀手兔 99）。
const (
	rabbitVariantBrown uint8 = iota
	rabbitVariantWhite
	rabbitVariantBlack
	rabbitVariantWhiteSplotched
	rabbitVariantGold
	rabbitVariantSalt
	rabbitVariantEvil uint8 = 99
)

// Parrot.Variant 枚举顺序（RED_BLUE 0 … GRAY 4）。
const (
	parrotVariantRedBlue uint8 = iota
	parrotVariantBlue
	parrotVariantGreen
	parrotVariantYellowBlue
	parrotVariantGray
	parrotVariantCount
)

// DyeColor 注册表顺序（0 white … 15 black）。
const (
	sheepColorWhite     uint8 = 0
	sheepColorOrange    uint8 = 1
	sheepColorMagenta   uint8 = 2
	sheepColorLightBlue uint8 = 3
	sheepColorYellow    uint8 = 4
	sheepColorLime      uint8 = 5
	sheepColorPink      uint8 = 6
	sheepColorGray      uint8 = 7
	sheepColorLightGray uint8 = 8
	sheepColorCyan      uint8 = 9
	sheepColorPurple    uint8 = 10
	sheepColorBlue      uint8 = 11
	sheepColorBrown     uint8 = 12
	sheepColorGreen     uint8 = 13
	sheepColorRed       uint8 = 14
	sheepColorBlack     uint8 = 15
	sheepColorCount     uint8 = 16
)

var woolItemNames = [16]string{
	"minecraft:white_wool",
	"minecraft:orange_wool",
	"minecraft:magenta_wool",
	"minecraft:light_blue_wool",
	"minecraft:yellow_wool",
	"minecraft:lime_wool",
	"minecraft:pink_wool",
	"minecraft:gray_wool",
	"minecraft:light_gray_wool",
	"minecraft:cyan_wool",
	"minecraft:purple_wool",
	"minecraft:blue_wool",
	"minecraft:brown_wool",
	"minecraft:green_wool",
	"minecraft:red_wool",
	"minecraft:black_wool",
}

// woolItemNameForColor 返回 DyeColor 对应的羊毛物品名。
func woolItemNameForColor(color uint8) string {
	if int(color) >= len(woolItemNames) {
		return "minecraft:white_wool"
	}
	return woolItemNames[color]
}

const (
	r1706BiomeWarmFarm     uint8 = 1 << 0
	r1706BiomeColdFarm     uint8 = 1 << 1
	r1706BiomeWhiteRabbits uint8 = 1 << 2
	r1706BiomeGoldRabbits  uint8 = 1 << 3
)

type r1706BiomeVariantInfo struct {
	flags       uint8
	farmVariant uint8
	wolfVariant uint8
}

var (
	r1706BiomeVariantOnce  sync.Once
	r1706BiomeVariantTable []r1706BiomeVariantInfo
)

func r1706InitBiomeVariantTable() {
	r1706BiomeVariantOnce.Do(func() {
		names := registry.SyncEntryNames("minecraft:worldgen/biome")
		table := make([]r1706BiomeVariantInfo, len(names))
		for i, name := range names {
			id := int32(i)
			info := r1706BiomeVariantInfo{
				farmVariant: cowVariantTemperate,
				wolfVariant: wolfVariantPale,
			}
			if registry.WorldgenBiomeInTag("minecraft:spawns_warm_variant_farm_animals", id) {
				info.flags |= r1706BiomeWarmFarm
			}
			if registry.WorldgenBiomeInTag("minecraft:spawns_cold_variant_farm_animals", id) {
				info.flags |= r1706BiomeColdFarm
				info.farmVariant = cowVariantCold
			} else if info.flags&r1706BiomeWarmFarm != 0 {
				info.farmVariant = cowVariantWarm
			}
			if registry.WorldgenBiomeInTag("minecraft:spawns_white_rabbits", id) {
				info.flags |= r1706BiomeWhiteRabbits
			}
			if registry.WorldgenBiomeInTag("minecraft:spawns_gold_rabbits", id) {
				info.flags |= r1706BiomeGoldRabbits
			}
			switch {
			case name == "minecraft:snowy_taiga":
				info.wolfVariant = wolfVariantAshen
			case name == "minecraft:old_growth_pine_taiga":
				info.wolfVariant = wolfVariantBlack
			case name == "minecraft:old_growth_spruce_taiga":
				info.wolfVariant = wolfVariantChestnut
			case registry.WorldgenBiomeInTag("minecraft:is_jungle", id):
				info.wolfVariant = wolfVariantRusty
			case name == "minecraft:grove":
				info.wolfVariant = wolfVariantSnowy
			case registry.WorldgenBiomeInTag("minecraft:is_savanna", id):
				info.wolfVariant = wolfVariantSpotted
			case registry.WorldgenBiomeInTag("minecraft:is_badlands", id):
				info.wolfVariant = wolfVariantStriped
			case name == "minecraft:forest":
				info.wolfVariant = wolfVariantWoods
			}
			table[i] = info
		}
		r1706BiomeVariantTable = table
	})
}

func r1706BiomeVariantAtID(biomeID int32, ok bool) (r1706BiomeVariantInfo, bool) {
	if !ok || biomeID < 0 {
		return r1706BiomeVariantInfo{farmVariant: cowVariantTemperate, wolfVariant: wolfVariantPale}, false
	}
	r1706InitBiomeVariantTable()
	if int(biomeID) >= len(r1706BiomeVariantTable) {
		return r1706BiomeVariantInfo{farmVariant: cowVariantTemperate, wolfVariant: wolfVariantPale}, false
	}
	return r1706BiomeVariantTable[biomeID], true
}

// sheepSpawnColorAt 复刻 1.21.11 Sheep.getRandomSheepColor：按群系
// （温暖/寒冷农场动物标签）选择权重表；每个群的最后一个条目是
// “主色 499/500 或粉色的 1/500”，外层权重 82。
func (s *Server) sheepSpawnColorAt(dim world.Dimension, x, z float64) uint8 {
	if s == nil {
		return sheepColorWhite
	}
	biomeID, ok := s.biomeAtForVariant(dim, x, z)
	info, valid := r1706BiomeVariantAtID(biomeID, ok)
	warm := valid && info.flags&r1706BiomeWarmFarm != 0
	cold := valid && info.flags&r1706BiomeColdFarm != 0
	roll := s.nextInt(100)
	var primary uint8
	switch {
	case warm:
		switch {
		case roll < 5:
			return sheepColorGray
		case roll < 10:
			return sheepColorLightGray
		case roll < 15:
			return sheepColorWhite
		case roll < 18:
			return sheepColorBlack
		default:
			primary = sheepColorBrown
		}
	case cold:
		switch {
		case roll < 5:
			return sheepColorLightGray
		case roll < 10:
			return sheepColorGray
		case roll < 15:
			return sheepColorWhite
		case roll < 18:
			return sheepColorBrown
		default:
			primary = sheepColorBlack
		}
	default:
		switch {
		case roll < 5:
			return sheepColorBlack
		case roll < 10:
			return sheepColorGray
		case roll < 15:
			return sheepColorLightGray
		case roll < 18:
			return sheepColorBrown
		default:
			primary = sheepColorWhite
		}
	}
	if s.nextInt(500) == 0 {
		return sheepColorPink
	}
	return primary
}

// dyeMixTable 是原版 1.21.11 数据包中两个染料无序合成的对称查找表，
// 存储 result+1（0 表示无配方），避免 map 哈希查询。
var dyeMixTable = func() [16][16]uint8 {
	var t [16][16]uint8
	set := func(a, b, res uint8) {
		t[a][b] = res + 1
		t[b][a] = res + 1
	}
	set(sheepColorBlue, sheepColorGreen, sheepColorCyan)
	set(sheepColorBlack, sheepColorWhite, sheepColorGray)
	set(sheepColorBlue, sheepColorWhite, sheepColorLightBlue)
	set(sheepColorGray, sheepColorWhite, sheepColorLightGray)
	set(sheepColorGreen, sheepColorWhite, sheepColorLime)
	set(sheepColorPurple, sheepColorPink, sheepColorMagenta)
	set(sheepColorRed, sheepColorYellow, sheepColorOrange)
	set(sheepColorRed, sheepColorWhite, sheepColorPink)
	set(sheepColorBlue, sheepColorRed, sheepColorPurple)
	return t
}()

var moonBrightnessTable = [8]float32{1.0, 0.75, 0.5, 0.25, 0.0, 0.25, 0.5, 0.75}

// dyeMixResult 返回两个 DyeColor 的无序合成结果。
func dyeMixResult(a, b uint8) (uint8, bool) {
	if a >= sheepColorCount || b >= sheepColorCount {
		return 0, false
	}
	if encoded := dyeMixTable[a][b]; encoded != 0 {
		return encoded - 1, true
	}
	return 0, false
}

// sheepOffspringColor 复刻 Sheep.getBreedOffspring 调用的
// DyeColor.getMixedColor：先查询染料混合配方（命中直接返回、不消耗随机数）；
// 没有配方时回退为 50% 随机取双亲之一（同色时随机结果仍是自身，仍消耗一次）。
func (s *Server) sheepOffspringColor(mother, father *mob) uint8 {
	if s == nil || mother == nil || father == nil {
		return sheepColorWhite
	}
	a, b := mother.SheepColor, father.SheepColor
	if mixed, ok := dyeMixResult(a, b); ok {
		return mixed
	}
	if s.nextRandom()&1 == 0 {
		return a
	}
	return b
}

// biomeNameByID 返回同步 biome 注册表 ID 对应的资源位置（如 minecraft:plains）。
func biomeNameByID(id int32) (string, bool) {
	names := registry.SyncEntryNames("minecraft:worldgen/biome")
	if id < 0 || int(id) >= len(names) {
		return "", false
	}
	return names[id], true
}

// biomeAtForVariant 返回指定坐标的群系注册表 ID（区块未加载时返回 false）。
func (s *Server) biomeAtForVariant(dim world.Dimension, x, z float64) (int32, bool) {
	w := s.worldFor(dim)
	if w == nil {
		return 0, false
	}
	biomeID, ok := w.BiomeAt(int(math.Floor(x)), int(math.Floor(z)))
	if !ok {
		return 0, false
	}
	return int32(biomeID), true
}

// farmAnimalVariantAt 按原版群系标签选择温度变体：寒冷→0、温暖→2、
// 其余（含未知群系）→ temperate(1)。三种农场动物共用同一标签。
func (s *Server) farmAnimalVariantAt(dim world.Dimension, x, z float64) uint8 {
	biomeID, ok := s.biomeAtForVariant(dim, x, z)
	info, _ := r1706BiomeVariantAtID(biomeID, ok)
	return info.farmVariant
}

// wolfVariantAt 按原版 wolf_variant 的群系生成条件选择变体；未命中时
// 回退 pale（3，经典外观）。
func (s *Server) wolfVariantAt(dim world.Dimension, x, z float64) uint8 {
	biomeID, ok := s.biomeAtForVariant(dim, x, z)
	info, _ := r1706BiomeVariantAtID(biomeID, ok)
	return info.wolfVariant
}

// rabbitVariantAt 复刻 Rabbit.getRandomRabbitVariant：白兔群系 80% 白 /
// 20% 白斑，金兔群系固定金，其余 50% 棕 / 40% 盐 / 10% 黑。
func (s *Server) rabbitVariantAt(dim world.Dimension, x, z float64) uint8 {
	if s == nil {
		return rabbitVariantBrown
	}
	roll := s.nextInt(100)
	biomeID, ok := s.biomeAtForVariant(dim, x, z)
	info, valid := r1706BiomeVariantAtID(biomeID, ok)
	if !valid {
		return rabbitDefaultVariantFromRoll(roll)
	}
	if info.flags&r1706BiomeWhiteRabbits != 0 {
		if roll < 80 {
			return rabbitVariantWhite
		}
		return rabbitVariantWhiteSplotched
	}
	if info.flags&r1706BiomeGoldRabbits != 0 {
		return rabbitVariantGold
	}
	return rabbitDefaultVariantFromRoll(roll)
}

func rabbitDefaultVariantFromRoll(roll int) uint8 {
	switch {
	case roll < 50:
		return rabbitVariantBrown
	case roll < 90:
		return rabbitVariantSalt
	default:
		return rabbitVariantBlack
	}
}

// moonBrightness 复刻原版 DimensionType.moonPhase 的亮度表：按世界天数
// 取 8 个相位，满月（相位 0）亮度 1.0。
func (s *Server) moonBrightness() float32 {
	if s == nil {
		return 0
	}
	age := s.worldAge.Load()
	if age < 0 {
		if age == math.MinInt64 {
			age = 0
		} else {
			age = -age
		}
	}
	return moonBrightnessTable[(age/worldDayLength)%int64(len(moonBrightnessTable))]
}

// catSpawnVariantAt 复刻 Cat 的变体生成条件：
//   - 落在 #minecraft:cats_spawn_as_black（swamp_hut）结构中 → all_black；
//   - 月亮亮度 >= 0.9（满月）→ all_black；
//   - 其余在 10 个默认猫变体中均匀随机。
func (s *Server) catSpawnVariantAt(dim world.Dimension, x, z float64) uint8 {
	if s == nil {
		return catVariantAllBlack
	}
	if dim == world.DimensionOverworld {
		if w := s.worldFor(dim); w != nil &&
			w.StructureContainsAt("minecraft:swamp_hut", int(math.Floor(x)), int(math.Floor(z))) {
			return catVariantAllBlack
		}
	}
	if s.moonBrightness() >= 0.9 {
		return catVariantAllBlack
	}
	return s.catDefaultVariantAt()
}

// catDefaultVariantAt 在 10 个默认猫变体（black…white，不含 all_black）
// 中均匀随机。
func (s *Server) catDefaultVariantAt() uint8 {
	return catVariantBlack + uint8(s.nextInt(int(catVariantCount-catVariantBlack)))
}

// catOffspringVariant / wolfOffspringVariant / farmOffspringVariant 复刻
// 原版 getBreedOffspring 的 50% 继承母亲或父亲变体（RandomSource.nextBoolean
// 对应 next(1) 的最低位）。
func randomParentVariant(s *Server, motherVariant, fatherVariant uint8) uint8 {
	if s.nextRandom()&1 == 0 {
		return motherVariant
	}
	return fatherVariant
}

// rabbitOffspringVariant 复刻 Rabbit.getBreedOffspring：先按出生群系随机，
// 再以 1/20 概率在双亲中随机继承（父方随机条件使用 nextBoolean）。
func (s *Server) rabbitOffspringVariant(mother, father *mob, dim world.Dimension, x, z float64) uint8 {
	variant := s.rabbitVariantAt(dim, x, z)
	if s.nextInt(20) != 0 {
		return variant
	}
	if father != nil && father.Kind == mobRabbit && s.nextRandom()&1 == 0 {
		return father.RabbitVariant
	}
	return mother.RabbitVariant
}

// mobVariantMetadataPackets 返回生物当前变体的 Set Entity Data 包（非变异
// 生物返回 nil）；在 mobMetadataPackets 中与其它元数据一起发送，确保
// 生成和迟到跟踪的客户端都拿到正确外观。
func mobVariantMetadataPackets(m *mob) [][]byte {
	if m == nil {
		return nil
	}
	switch m.Kind {
	case mobCow:
		return [][]byte{protocol.EncodeEntityMetadataRegistryHolder(m.ID,
			protocol.EntityMetadataCowVariantIndex, protocol.EntityMetadataCowVariantType, int32(m.CowVariant))}
	case mobPig:
		return [][]byte{protocol.EncodeEntityMetadataRegistryHolder(m.ID,
			protocol.EntityMetadataPigVariantIndex, protocol.EntityMetadataPigVariantType, int32(m.PigVariant))}
	case mobChicken:
		return [][]byte{protocol.EncodeEntityMetadataRegistryHolder(m.ID,
			protocol.EntityMetadataChickenVariantIndex, protocol.EntityMetadataChickenVariantType, int32(m.ChickenVariant))}
	case mobCat:
		return [][]byte{protocol.EncodeEntityMetadataRegistryHolder(m.ID,
			protocol.EntityMetadataCatVariantIndex, protocol.EntityMetadataCatVariantType, int32(m.CatVariant))}
	case mobWolf:
		return [][]byte{
			protocol.EncodeEntityMetadataRegistryHolder(m.ID,
				protocol.EntityMetadataWolfVariantIndex, protocol.EntityMetadataWolfVariantType, int32(m.WolfVariant)),
			protocol.EncodeEntityMetadataRegistryHolder(m.ID,
				protocol.EntityMetadataWolfSoundVariantIndex, protocol.EntityMetadataWolfSoundVariantType, int32(m.WolfSoundVariant)),
		}
	case mobRabbit:
		return [][]byte{protocol.EncodeEntityMetadataVarInt(m.ID,
			protocol.EntityMetadataRabbitVariantIndex, int32(m.RabbitVariant))}
	case mobParrot:
		return [][]byte{protocol.EncodeEntityMetadataVarInt(m.ID,
			protocol.EntityMetadataParrotVariantIndex, int32(m.ParrotVariant))}
	case mobSheep:
		return [][]byte{protocol.EncodeEntityMetadataByte(m.ID, 17, m.SheepColor)}
	default:
		return nil
	}
}

// uint8Ptr 返回值的指针，用于 entities.json 的可选变体字段。
func uint8Ptr(value uint8) *uint8 { return &value }

// validRabbitVariant 判断持久化的兔子变体是否是合法的线上 ID。
func validRabbitVariant(value uint8) bool {
	return value <= rabbitVariantSalt || value == rabbitVariantEvil
}
