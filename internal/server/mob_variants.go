//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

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
	if !ok {
		return cowVariantTemperate
	}
	switch {
	case registry.WorldgenBiomeInTag("minecraft:spawns_cold_variant_farm_animals", biomeID):
		return cowVariantCold
	case registry.WorldgenBiomeInTag("minecraft:spawns_warm_variant_farm_animals", biomeID):
		return cowVariantWarm
	default:
		return cowVariantTemperate
	}
}

// wolfVariantAt 按原版 wolf_variant 的群系生成条件选择变体；未命中时
// 回退 pale（3，经典外观）。
func (s *Server) wolfVariantAt(dim world.Dimension, x, z float64) uint8 {
	biomeID, ok := s.biomeAtForVariant(dim, x, z)
	if !ok {
		return wolfVariantPale
	}
	name, _ := biomeNameByID(biomeID)
	switch {
	case name == "minecraft:snowy_taiga":
		return wolfVariantAshen
	case name == "minecraft:old_growth_pine_taiga":
		return wolfVariantBlack
	case name == "minecraft:old_growth_spruce_taiga":
		return wolfVariantChestnut
	case registry.WorldgenBiomeInTag("minecraft:is_jungle", biomeID):
		return wolfVariantRusty
	case name == "minecraft:grove":
		return wolfVariantSnowy
	case registry.WorldgenBiomeInTag("minecraft:is_savanna", biomeID):
		return wolfVariantSpotted
	case registry.WorldgenBiomeInTag("minecraft:is_badlands", biomeID):
		return wolfVariantStriped
	case name == "minecraft:forest":
		return wolfVariantWoods
	default:
		return wolfVariantPale
	}
}

// rabbitVariantAt 复刻 Rabbit.getRandomRabbitVariant：白兔群系 80% 白 /
// 20% 白斑，金兔群系固定金，其余 50% 棕 / 40% 盐 / 10% 黑。
func (s *Server) rabbitVariantAt(dim world.Dimension, x, z float64) uint8 {
	roll := s.nextInt(100)
	biomeID, ok := s.biomeAtForVariant(dim, x, z)
	if !ok {
		return rabbitDefaultVariantFromRoll(roll)
	}
	if registry.WorldgenBiomeInTag("minecraft:spawns_white_rabbits", biomeID) {
		if roll < 80 {
			return rabbitVariantWhite
		}
		return rabbitVariantWhiteSplotched
	}
	if registry.WorldgenBiomeInTag("minecraft:spawns_gold_rabbits", biomeID) {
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

// catDefaultVariantAt 在 10 个默认猫变体（black…white，不含 all_black）
// 中均匀随机；all_black 的生成条件（村庄结构/月亮亮度）尚未接入。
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
