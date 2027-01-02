//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gmcs/internal/world"
)

// 1.21.11 Environment Attributes 迁移与求值：
//
// 原版 1.21.11 将维度类型与群系的旧字段统一迁移为环境属性（Environment Attributes）：
//   - 维度类型结构字段：
//       effects        -> skybox ("overworld"|"end"|"none") + cardinal_light ("default"|"nether")
//       fixed_time     -> has_fixed_time (bool)
//   - 维度类型旧布尔/数值字段 -> attributes：
//       ultrawarm            -> minecraft:gameplay/water_evaporates,
//                               minecraft:gameplay/fast_lava,
//                               minecraft:gameplay/default_dripstone_particle
//       bed_works            -> minecraft:gameplay/bed_rule
//       respawn_anchor_works -> minecraft:gameplay/respawn_anchor_works
//       cloud_height         -> minecraft:visual/cloud_height
//       piglin_safe          -> minecraft:gameplay/piglins_zombify（取反）
//       has_raids            -> minecraft:gameplay/can_start_raid
//       natural              -> minecraft:gameplay/nether_portal_spawns_piglin,
//                               minecraft:gameplay/can_pillager_patrol_spawn
//   - 群系环境属性命名空间：
//       minecraft:gameplay/*、minecraft:visual/*、minecraft:audio/*
//
// 求值层级遵循 1.21.11 顺序：维度基础属性 -> 激活的 Timelines 轨道 -> 群系属性覆盖。

const (
	// Gameplay 属性
	envAttrWaterEvaporates          = "minecraft:gameplay/water_evaporates"
	envAttrFastLava                 = "minecraft:gameplay/fast_lava"
	envAttrDefaultDripstoneParticle = "minecraft:gameplay/default_dripstone_particle"
	envAttrBedRule                  = "minecraft:gameplay/bed_rule"
	envAttrRespawnAnchorWorks       = "minecraft:gameplay/respawn_anchor_works"
	envAttrPiglinsZombify           = "minecraft:gameplay/piglins_zombify"
	envAttrCanStartRaid             = "minecraft:gameplay/can_start_raid"
	envAttrNetherPortalSpawnsPiglin = "minecraft:gameplay/nether_portal_spawns_piglin"
	envAttrCanPillagerPatrolSpawn   = "minecraft:gameplay/can_pillager_patrol_spawn"
	envAttrSnowGolemMelts           = "minecraft:gameplay/snow_golem_melts"
	envAttrIncreasedFireBurnout     = "minecraft:gameplay/increased_fire_burnout"
	envAttrMonstersBurn             = "minecraft:gameplay/monsters_burn"
	envAttrSkyLightLevel            = "minecraft:gameplay/sky_light_level"
	envAttrSurfaceSlimeSpawnChance  = "minecraft:gameplay/surface_slime_spawn_chance"
	envAttrCreakingActive           = "minecraft:gameplay/creaking_active"
	envAttrEyeblossomOpen           = "minecraft:gameplay/eyeblossom_open"

	// Visual 属性
	envAttrCloudHeight      = "minecraft:visual/cloud_height"
	envAttrCloudColor       = "minecraft:visual/cloud_color"
	envAttrFogColor         = "minecraft:visual/fog_color"
	envAttrSkyColor         = "minecraft:visual/sky_color"
	envAttrWaterFogColor    = "minecraft:visual/water_fog_color"
	envAttrFogStartDistance = "minecraft:visual/fog_start_distance"
	envAttrFogEndDistance   = "minecraft:visual/fog_end_distance"
	envAttrAmbientParticles = "minecraft:visual/ambient_particles"
	envAttrSunAngle         = "minecraft:visual/sun_angle"

	// Audio 属性
	envAttrAmbientSounds   = "minecraft:audio/ambient_sounds"
	envAttrBackgroundMusic = "minecraft:audio/background_music"
	envAttrMusicVolume     = "minecraft:audio/music_volume"
)

// envBedRuleConfig 对应 1.21.11 minecraft:gameplay/bed_rule 结构。
type envBedRuleConfig struct {
	CanSleep    string `json:"can_sleep,omitempty"`     // "always" | "when_dark" | "never"
	CanSetSpawn string `json:"can_set_spawn,omitempty"` // "always" | "when_dark" | "never"
	Explodes    bool   `json:"explodes,omitempty"`
}

// envAttributeModifier 表示单个环境属性条目（既支持直接值，也支持 {argument, modifier}）。
type envAttributeEntry struct {
	Modifier string          `json:"modifier,omitempty"`
	Argument json.RawMessage `json:"argument,omitempty"`
	Raw      json.RawMessage `json:"-"`

	hasBool    bool
	boolVal    bool
	hasFloat   bool
	floatVal   float64
	hasBedRule bool
	bedRule    envBedRuleConfig
}

func (e *envAttributeEntry) cacheScalars() {
	if len(e.Raw) == 0 {
		return
	}
	trimmed := bytes.TrimSpace(e.Raw)
	if len(trimmed) == 0 {
		return
	}
	switch trimmed[0] {
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(trimmed, &b); err == nil {
			e.hasBool = true
			e.boolVal = b
		}
	case '{':
		var rule envBedRuleConfig
		if err := json.Unmarshal(trimmed, &rule); err == nil &&
			(rule.CanSleep != "" || rule.CanSetSpawn != "" || rule.Explodes) {
			e.hasBedRule = true
			e.bedRule = rule
		}
	default:
		var f float64
		if err := json.Unmarshal(trimmed, &f); err == nil {
			e.hasFloat = true
			e.floatVal = f
		}
	}
}

// parseEnvAttributeEntry 将 JSON 原始值解析为 envAttributeEntry。
// 1.21.11 允许简写为直接标量/对象值，也允许显式写 {"argument": ..., "modifier": "override"|"add"|"multiply"}。
func parseEnvAttributeEntry(raw json.RawMessage) envAttributeEntry {
	trimmed := bytes.TrimSpace(raw)
	entry := envAttributeEntry{
		Modifier: "override",
		Raw:      append(json.RawMessage(nil), trimmed...),
	}
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var wrapped struct {
			Modifier string          `json:"modifier"`
			Argument json.RawMessage `json:"argument"`
		}
		if err := json.Unmarshal(raw, &wrapped); err == nil && len(wrapped.Argument) > 0 {
			if wrapped.Modifier != "" {
				entry.Modifier = strings.ToLower(strings.TrimSpace(wrapped.Modifier))
			}
			entry.Argument = wrapped.Argument
			entry.Raw = wrapped.Argument
		}
	}
	entry.cacheScalars()
	return entry
}

func rawEnvJSON(v any) envAttributeEntry {
	b, _ := json.Marshal(v)
	entry := envAttributeEntry{
		Modifier: "override",
		Raw:      b,
	}
	entry.cacheScalars()
	return entry
}

// dimensionTypeEnvConfig 表示单个维度的 1.21.11 环境属性与已迁移结构字段。
type dimensionTypeEnvConfig struct {
	ID            string                       `json:"-"`
	Skybox        string                       `json:"skybox,omitempty"`         // "overworld" | "end" | "none"
	CardinalLight string                       `json:"cardinal_light,omitempty"` // "default" | "nether"
	HasFixedTime  bool                         `json:"has_fixed_time,omitempty"`
	Attributes    map[string]envAttributeEntry `json:"-"`
}

// biomeEnvConfig 表示单个群系的 1.21.11 环境属性（minecraft:gameplay/*, visual/*, audio/*）。
type biomeEnvConfig struct {
	ID         string                       `json:"-"`
	Attributes map[string]envAttributeEntry `json:"-"`
}

// dimensionTypeJSONWire 同时兼容 1.21.11 新格式与旧版 dimension_type 字段，
// 在加载数据包时自动完成旧字段向 Environment Attributes 的迁移。
type dimensionTypeJSONWire struct {
	// 1.21.11 新字段
	Skybox        string                     `json:"skybox"`
	CardinalLight string                     `json:"cardinal_light"`
	HasFixedTime  *bool                      `json:"has_fixed_time"`
	Attributes    map[string]json.RawMessage `json:"attributes"`

	// 旧版待迁移字段（< 1.21.11）
	Effects            string   `json:"effects"`
	FixedTime          *int64   `json:"fixed_time"`
	Ultrawarm          *bool    `json:"ultrawarm"`
	BedWorks           *bool    `json:"bed_works"`
	RespawnAnchorWorks *bool    `json:"respawn_anchor_works"`
	CloudHeight        *float64 `json:"cloud_height"`
	PiglinSafe         *bool    `json:"piglin_safe"`
	HasRaids           *bool    `json:"has_raids"`
	Natural            *bool    `json:"natural"`
}

// parseDimensionTypeEnvJSON 解析 data/<ns>/dimension_type/<id>.json，
// 自动迁移旧版字段到 1.21.11 skybox/cardinal_light/has_fixed_time 与 attributes，
// 显式提供的 1.21.11 新字段优先级高于旧版字段。
func parseDimensionTypeEnvJSON(id string, raw []byte) (dimensionTypeEnvConfig, error) {
	var wire dimensionTypeJSONWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return dimensionTypeEnvConfig{}, fmt.Errorf("dimension_type %q: %w", id, err)
	}
	cfg := dimensionTypeEnvConfig{
		ID:            normalizeNamespacedID(id),
		Skybox:        "overworld",
		CardinalLight: "default",
		Attributes:    make(map[string]envAttributeEntry),
	}

	// 1. 迁移旧版 effects -> skybox + cardinal_light
	if wire.Effects != "" {
		switch normalizeNamespacedID(wire.Effects) {
		case "minecraft:the_nether":
			cfg.Skybox = "none"
			cfg.CardinalLight = "nether"
		case "minecraft:the_end":
			cfg.Skybox = "end"
			cfg.CardinalLight = "default"
		default:
			cfg.Skybox = "overworld"
			cfg.CardinalLight = "default"
		}
	}
	// 显式新字段覆盖
	if wire.Skybox != "" {
		cfg.Skybox = strings.ToLower(strings.TrimSpace(wire.Skybox))
	}
	if wire.CardinalLight != "" {
		cfg.CardinalLight = strings.ToLower(strings.TrimSpace(wire.CardinalLight))
	}

	// 2. 迁移旧版 fixed_time -> has_fixed_time
	if wire.FixedTime != nil {
		cfg.HasFixedTime = true
	}
	if wire.HasFixedTime != nil {
		cfg.HasFixedTime = *wire.HasFixedTime
	}

	// 3. 迁移旧版布尔/数值字段 -> attributes
	if wire.Ultrawarm != nil {
		u := *wire.Ultrawarm
		cfg.Attributes[envAttrWaterEvaporates] = rawEnvJSON(u)
		cfg.Attributes[envAttrFastLava] = rawEnvJSON(u)
		if u {
			cfg.Attributes[envAttrDefaultDripstoneParticle] = rawEnvJSON("minecraft:dripping_dripstone_lava")
		} else {
			cfg.Attributes[envAttrDefaultDripstoneParticle] = rawEnvJSON("minecraft:dripping_dripstone_water")
		}
	}
	if wire.BedWorks != nil {
		if *wire.BedWorks {
			cfg.Attributes[envAttrBedRule] = rawEnvJSON(envBedRuleConfig{
				CanSleep:    "when_dark",
				CanSetSpawn: "always",
				Explodes:    false,
			})
		} else {
			cfg.Attributes[envAttrBedRule] = rawEnvJSON(envBedRuleConfig{
				CanSleep:    "never",
				CanSetSpawn: "never",
				Explodes:    true,
			})
		}
	}
	if wire.RespawnAnchorWorks != nil {
		cfg.Attributes[envAttrRespawnAnchorWorks] = rawEnvJSON(*wire.RespawnAnchorWorks)
	}
	if wire.CloudHeight != nil {
		cfg.Attributes[envAttrCloudHeight] = rawEnvJSON(*wire.CloudHeight)
	}
	if wire.PiglinSafe != nil {
		// piglin_safe=true -> piglins_zombify=false
		cfg.Attributes[envAttrPiglinsZombify] = rawEnvJSON(!*wire.PiglinSafe)
	}
	if wire.HasRaids != nil {
		cfg.Attributes[envAttrCanStartRaid] = rawEnvJSON(*wire.HasRaids)
	}
	if wire.Natural != nil {
		n := *wire.Natural
		cfg.Attributes[envAttrNetherPortalSpawnsPiglin] = rawEnvJSON(n)
		cfg.Attributes[envAttrCanPillagerPatrolSpawn] = rawEnvJSON(n)
	}

	// 4. 显式 1.21.11 attributes 覆盖所有迁移默认值
	for k, v := range wire.Attributes {
		cfg.Attributes[normalizeNamespacedID(k)] = parseEnvAttributeEntry(v)
	}
	return cfg, nil
}

// biomeEnvJSONWire 解析 data/<ns>/worldgen/biome/<id>.json 中的 attributes 与旧 effects 字段。
type biomeEnvJSONWire struct {
	Attributes map[string]json.RawMessage `json:"attributes"`
	Effects    *struct {
		FogColor      *int             `json:"fog_color"`
		SkyColor      *int             `json:"sky_color"`
		WaterFogColor *int             `json:"water_fog_color"`
		AmbientSound  string           `json:"ambient_sound"`
		Music         *json.RawMessage `json:"music"`
		MusicVolume   *float64         `json:"music_volume"`
		Particle      *json.RawMessage `json:"particle"`
	} `json:"effects"`
}

// parseBiomeEnvJSON 解析群系 JSON，将旧版 effects 迁移为 visual/*/audio/* 并合并显式 attributes。
func parseBiomeEnvJSON(id string, raw []byte) (biomeEnvConfig, error) {
	var wire biomeEnvJSONWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return biomeEnvConfig{}, fmt.Errorf("biome %q: %w", id, err)
	}
	cfg := biomeEnvConfig{
		ID:         normalizeNamespacedID(id),
		Attributes: make(map[string]envAttributeEntry),
	}
	if wire.Effects != nil {
		if wire.Effects.FogColor != nil {
			cfg.Attributes[envAttrFogColor] = rawEnvJSON(*wire.Effects.FogColor)
		}
		if wire.Effects.SkyColor != nil {
			cfg.Attributes[envAttrSkyColor] = rawEnvJSON(*wire.Effects.SkyColor)
		}
		if wire.Effects.WaterFogColor != nil {
			cfg.Attributes[envAttrWaterFogColor] = rawEnvJSON(*wire.Effects.WaterFogColor)
		}
		if wire.Effects.AmbientSound != "" {
			cfg.Attributes[envAttrAmbientSounds] = rawEnvJSON(map[string]string{
				"loop": normalizeNamespacedID(wire.Effects.AmbientSound),
			})
		}
		if wire.Effects.Music != nil {
			cfg.Attributes[envAttrBackgroundMusic] = parseEnvAttributeEntry(*wire.Effects.Music)
		}
		if wire.Effects.MusicVolume != nil {
			cfg.Attributes[envAttrMusicVolume] = rawEnvJSON(*wire.Effects.MusicVolume)
		}
		if wire.Effects.Particle != nil {
			cfg.Attributes[envAttrAmbientParticles] = parseEnvAttributeEntry(*wire.Effects.Particle)
		}
	}
	for k, v := range wire.Attributes {
		cfg.Attributes[normalizeNamespacedID(k)] = parseEnvAttributeEntry(v)
	}
	return cfg, nil
}

// defaultDimensionTypeEnvConfigs 返回 1.21.11 原版 3 个主维度（及 overworld_caves）的完整环境属性。
func defaultDimensionTypeEnvConfigs() map[string]dimensionTypeEnvConfig {
	overworld := dimensionTypeEnvConfig{
		ID:            "minecraft:overworld",
		Skybox:        "overworld",
		CardinalLight: "default",
		HasFixedTime:  false,
		Attributes: map[string]envAttributeEntry{
			envAttrWaterEvaporates:          rawEnvJSON(false),
			envAttrFastLava:                 rawEnvJSON(false),
			envAttrDefaultDripstoneParticle: rawEnvJSON("minecraft:dripping_dripstone_water"),
			envAttrBedRule: rawEnvJSON(envBedRuleConfig{
				CanSleep:    "when_dark",
				CanSetSpawn: "always",
				Explodes:    false,
			}),
			envAttrRespawnAnchorWorks:       rawEnvJSON(false),
			envAttrPiglinsZombify:           rawEnvJSON(true),
			envAttrCanStartRaid:             rawEnvJSON(true),
			envAttrNetherPortalSpawnsPiglin: rawEnvJSON(true),
			envAttrCanPillagerPatrolSpawn:   rawEnvJSON(true),
			envAttrMonstersBurn:             rawEnvJSON(true),
			envAttrCloudHeight:              rawEnvJSON(192.33),
			envAttrFogColor:                 rawEnvJSON(0xC0D8FF),
			envAttrSkyColor:                 rawEnvJSON(0x78A7FF),
			envAttrWaterFogColor:            rawEnvJSON(0x050533),
			envAttrMusicVolume:              rawEnvJSON(1.0),
		},
	}

	overworldCaves := dimensionTypeEnvConfig{
		ID:            "minecraft:overworld_caves",
		Skybox:        overworld.Skybox,
		CardinalLight: overworld.CardinalLight,
		HasFixedTime:  overworld.HasFixedTime,
		Attributes:    make(map[string]envAttributeEntry, len(overworld.Attributes)),
	}
	for k, v := range overworld.Attributes {
		overworldCaves.Attributes[k] = v
	}

	nether := dimensionTypeEnvConfig{
		ID:            "minecraft:the_nether",
		Skybox:        "none",
		CardinalLight: "nether",
		HasFixedTime:  true,
		Attributes: map[string]envAttributeEntry{
			envAttrWaterEvaporates:          rawEnvJSON(true),
			envAttrFastLava:                 rawEnvJSON(true),
			envAttrDefaultDripstoneParticle: rawEnvJSON("minecraft:dripping_dripstone_lava"),
			envAttrBedRule: rawEnvJSON(envBedRuleConfig{
				CanSleep:    "never",
				CanSetSpawn: "never",
				Explodes:    true,
			}),
			envAttrRespawnAnchorWorks:       rawEnvJSON(true),
			envAttrPiglinsZombify:           rawEnvJSON(false),
			envAttrCanStartRaid:             rawEnvJSON(false),
			envAttrNetherPortalSpawnsPiglin: rawEnvJSON(false),
			envAttrCanPillagerPatrolSpawn:   rawEnvJSON(false),
			envAttrMonstersBurn:             rawEnvJSON(false),
			envAttrSkyLightLevel:            rawEnvJSON(4.0),
			envAttrFogColor:                 rawEnvJSON(0x330808),
			envAttrSkyColor:                 rawEnvJSON(0x000000),
			envAttrWaterFogColor:            rawEnvJSON(0x050533),
			envAttrMusicVolume:              rawEnvJSON(1.0),
		},
	}

	theEnd := dimensionTypeEnvConfig{
		ID:            "minecraft:the_end",
		Skybox:        "end",
		CardinalLight: "default",
		HasFixedTime:  true,
		Attributes: map[string]envAttributeEntry{
			envAttrWaterEvaporates:          rawEnvJSON(false),
			envAttrFastLava:                 rawEnvJSON(false),
			envAttrDefaultDripstoneParticle: rawEnvJSON("minecraft:dripping_dripstone_water"),
			envAttrBedRule: rawEnvJSON(envBedRuleConfig{
				CanSleep:    "never",
				CanSetSpawn: "never",
				Explodes:    true,
			}),
			envAttrRespawnAnchorWorks:       rawEnvJSON(false),
			envAttrPiglinsZombify:           rawEnvJSON(true),
			envAttrCanStartRaid:             rawEnvJSON(false),
			envAttrNetherPortalSpawnsPiglin: rawEnvJSON(false),
			envAttrCanPillagerPatrolSpawn:   rawEnvJSON(false),
			envAttrMonstersBurn:             rawEnvJSON(false),
			envAttrSkyLightLevel:            rawEnvJSON(0.0),
			envAttrFogColor:                 rawEnvJSON(0x181318),
			envAttrSkyColor:                 rawEnvJSON(0x000000),
			envAttrWaterFogColor:            rawEnvJSON(0x050533),
			envAttrMusicVolume:              rawEnvJSON(1.0),
		},
	}

	return map[string]dimensionTypeEnvConfig{
		overworld.ID:      overworld,
		overworldCaves.ID: overworldCaves,
		nether.ID:         nether,
		theEnd.ID:         theEnd,
	}
}

// defaultBiomeEnvConfigs 返回 1.21.11 代表性群系的内置环境属性（gameplay/*, visual/*, audio/*）。
func defaultBiomeEnvConfigs() map[string]biomeEnvConfig {
	return map[string]biomeEnvConfig{
		"minecraft:plains": {
			ID: "minecraft:plains",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(false),
				envAttrFogColor:       rawEnvJSON(0xC0D8FF),
				envAttrSkyColor:       rawEnvJSON(0x78A7FF),
				envAttrWaterFogColor:  rawEnvJSON(0x050533),
				envAttrMusicVolume:    rawEnvJSON(1.0),
			},
		},
		"minecraft:desert": {
			ID: "minecraft:desert",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts:       rawEnvJSON(true),
				envAttrIncreasedFireBurnout: rawEnvJSON(false),
				envAttrFogColor:             rawEnvJSON(0xC0D8FF),
				envAttrSkyColor:             rawEnvJSON(0x6EB1FF),
				envAttrMusicVolume:          rawEnvJSON(1.0),
			},
		},
		"minecraft:savanna": {
			ID: "minecraft:savanna",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(true),
				envAttrSkyColor:       rawEnvJSON(0x6EB1FF),
			},
		},
		"minecraft:badlands": {
			ID: "minecraft:badlands",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(true),
				envAttrSkyColor:       rawEnvJSON(0x6EB1FF),
			},
		},
		"minecraft:swamp": {
			ID: "minecraft:swamp",
			Attributes: map[string]envAttributeEntry{
				envAttrIncreasedFireBurnout: rawEnvJSON(true),
				envAttrWaterFogColor:        rawEnvJSON(0x232317),
				envAttrSkyColor:             rawEnvJSON(0x78A7FF),
			},
		},
		"minecraft:pale_garden": {
			ID: "minecraft:pale_garden",
			Attributes: map[string]envAttributeEntry{
				envAttrFogColor:      rawEnvJSON(0x817770),
				envAttrSkyColor:      rawEnvJSON(0xB9B9B9),
				envAttrWaterFogColor: rawEnvJSON(0x555665),
				envAttrMusicVolume:   rawEnvJSON(0.0),
			},
		},
		"minecraft:deep_dark": {
			ID: "minecraft:deep_dark",
			Attributes: map[string]envAttributeEntry{
				envAttrBackgroundMusic: rawEnvJSON(map[string]any{
					"sound": "minecraft:music.overworld.deep_dark",
				}),
				envAttrMusicVolume: rawEnvJSON(1.0),
			},
		},
		"minecraft:nether_wastes": {
			ID: "minecraft:nether_wastes",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(true),
				envAttrFogColor:       rawEnvJSON(0x330808),
				envAttrAmbientSounds: rawEnvJSON(map[string]string{
					"loop": "minecraft:ambient.nether_wastes.loop",
				}),
				envAttrBackgroundMusic: rawEnvJSON(map[string]any{
					"sound": "minecraft:music.nether.nether_wastes",
				}),
			},
		},
		"minecraft:soul_sand_valley": {
			ID: "minecraft:soul_sand_valley",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(true),
				envAttrFogColor:       rawEnvJSON(0x1B4745),
				envAttrAmbientParticles: rawEnvJSON(map[string]any{
					"particle":    "minecraft:ash",
					"probability": 0.00625,
				}),
				envAttrAmbientSounds: rawEnvJSON(map[string]string{
					"loop": "minecraft:ambient.soul_sand_valley.loop",
				}),
			},
		},
		"minecraft:crimson_forest": {
			ID: "minecraft:crimson_forest",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(true),
				envAttrFogColor:       rawEnvJSON(0x330303),
				envAttrAmbientParticles: rawEnvJSON(map[string]any{
					"particle":    "minecraft:crimson_spore",
					"probability": 0.025,
				}),
				envAttrAmbientSounds: rawEnvJSON(map[string]string{
					"loop": "minecraft:ambient.crimson_forest.loop",
				}),
			},
		},
		"minecraft:warped_forest": {
			ID: "minecraft:warped_forest",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(true),
				envAttrFogColor:       rawEnvJSON(0x1A051A),
				envAttrAmbientParticles: rawEnvJSON(map[string]any{
					"particle":    "minecraft:warped_spore",
					"probability": 0.01428,
				}),
				envAttrAmbientSounds: rawEnvJSON(map[string]string{
					"loop": "minecraft:ambient.warped_forest.loop",
				}),
			},
		},
		"minecraft:basalt_deltas": {
			ID: "minecraft:basalt_deltas",
			Attributes: map[string]envAttributeEntry{
				envAttrSnowGolemMelts: rawEnvJSON(true),
				envAttrFogColor:       rawEnvJSON(0x685F70),
				envAttrAmbientParticles: rawEnvJSON(map[string]any{
					"particle":    "minecraft:white_ash",
					"probability": 0.118093334,
				}),
				envAttrAmbientSounds: rawEnvJSON(map[string]string{
					"loop": "minecraft:ambient.basalt_deltas.loop",
				}),
			},
		},
		"minecraft:the_end": {
			ID: "minecraft:the_end",
			Attributes: map[string]envAttributeEntry{
				envAttrFogColor:      rawEnvJSON(0xA080A0),
				envAttrSkyColor:      rawEnvJSON(0x000000),
				envAttrWaterFogColor: rawEnvJSON(0x050533),
			},
		},
	}
}

func dimensionTypeIDFor(dim world.Dimension) string {
	switch dim {
	case world.DimensionNether:
		return "minecraft:the_nether"
	case world.DimensionEnd:
		return "minecraft:the_end"
	default:
		return "minecraft:overworld"
	}
}

// loadDatapackEnvironmentAttributes 从 <world>/datapacks/<pack>/data/<ns>/{dimension_type,worldgen/biome}/
// 加载并合并环境属性覆盖。
func loadDatapackEnvironmentAttributes(worldDir string) (map[string]dimensionTypeEnvConfig, map[string]biomeEnvConfig) {
	dims := defaultDimensionTypeEnvConfigs()
	biomes := defaultBiomeEnvConfigs()
	if worldDir == "" {
		return dims, biomes
	}
	packsDir := filepath.Join(worldDir, "datapacks")
	packs, err := os.ReadDir(packsDir)
	if err != nil {
		return dims, biomes
	}
	names := make([]string, 0, len(packs))
	for _, entry := range packs {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, packName := range names {
		dataDir := filepath.Join(packsDir, packName, "data")
		namespaces, err := os.ReadDir(dataDir)
		if err != nil {
			continue
		}
		for _, ns := range namespaces {
			if !ns.IsDir() {
				continue
			}
			nsName := ns.Name()

			dimRoot := filepath.Join(dataDir, nsName, "dimension_type")
			_ = filepath.WalkDir(dimRoot, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
					return nil
				}
				rel, err := filepath.Rel(dimRoot, path)
				if err != nil {
					return nil
				}
				id := nsName + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json")
				raw, err := readRegularFileBounded(path, maxDatapackJSONSize)
				if err != nil {
					return nil
				}
				parsed, err := parseDimensionTypeEnvJSON(id, raw)
				if err != nil {
					slog.Warn("datapack dimension_type 解析失败，已跳过", "id", id, "err", err)
					return nil
				}
				if existing, ok := dims[parsed.ID]; ok {
					// 合并未覆盖的属性
					merged := existing
					merged.Skybox = parsed.Skybox
					merged.CardinalLight = parsed.CardinalLight
					merged.HasFixedTime = parsed.HasFixedTime
					merged.Attributes = make(map[string]envAttributeEntry, len(existing.Attributes)+len(parsed.Attributes))
					for k, v := range existing.Attributes {
						merged.Attributes[k] = v
					}
					for k, v := range parsed.Attributes {
						merged.Attributes[k] = v
					}
					dims[parsed.ID] = merged
				} else {
					dims[parsed.ID] = parsed
				}
				return nil
			})

			biomeRoot := filepath.Join(dataDir, nsName, "worldgen", "biome")
			_ = filepath.WalkDir(biomeRoot, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
					return nil
				}
				rel, err := filepath.Rel(biomeRoot, path)
				if err != nil {
					return nil
				}
				id := nsName + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json")
				raw, err := readRegularFileBounded(path, maxDatapackJSONSize)
				if err != nil {
					return nil
				}
				parsed, err := parseBiomeEnvJSON(id, raw)
				if err != nil {
					slog.Warn("datapack biome 环境属性解析失败，已跳过", "id", id, "err", err)
					return nil
				}
				if existing, ok := biomes[parsed.ID]; ok {
					merged := biomeEnvConfig{
						ID:         parsed.ID,
						Attributes: make(map[string]envAttributeEntry, len(existing.Attributes)+len(parsed.Attributes)),
					}
					for k, v := range existing.Attributes {
						merged.Attributes[k] = v
					}
					for k, v := range parsed.Attributes {
						merged.Attributes[k] = v
					}
					biomes[parsed.ID] = merged
				} else {
					biomes[parsed.ID] = parsed
				}
				return nil
			})
		}
	}
	return dims, biomes
}

func (s *Server) ensureEnvironmentAttributesLoaded() {
	if s == nil {
		return
	}
	s.envAttrsMu.RLock()
	loaded := s.envAttrsLoaded
	s.envAttrsMu.RUnlock()
	if loaded {
		return
	}
	dims, biomes := loadDatapackEnvironmentAttributes(s.config.WorldDir)
	s.envAttrsMu.Lock()
	if !s.envAttrsLoaded {
		s.envDims = dims
		s.envBiomes = biomes
		s.envAttrsLoaded = true
	}
	s.envAttrsMu.Unlock()
}

func (s *Server) reloadEnvironmentAttributes() {
	if s == nil {
		return
	}
	dims, biomes := loadDatapackEnvironmentAttributes(s.config.WorldDir)
	s.envAttrsMu.Lock()
	s.envDims = dims
	s.envBiomes = biomes
	s.envAttrsLoaded = true
	s.envAttrsMu.Unlock()
}

var (
	r1508DefaultDimEnvConfigs = sync.OnceValue(func() map[string]dimensionTypeEnvConfig {
		return defaultDimensionTypeEnvConfigs()
	})
	r1508DefaultBiomeEnvConfigs = sync.OnceValue(func() map[string]biomeEnvConfig {
		return defaultBiomeEnvConfigs()
	})
)

func (s *Server) dimensionEnvConfig(dim world.Dimension) dimensionTypeEnvConfig {
	id := dimensionTypeIDFor(dim)
	if s == nil {
		return r1508DefaultDimEnvConfigs()[id]
	}
	s.envAttrsMu.RLock()
	if s.envAttrsLoaded {
		cfg, ok := s.envDims[id]
		s.envAttrsMu.RUnlock()
		if ok {
			return cfg
		}
		return r1508DefaultDimEnvConfigs()[id]
	}
	s.envAttrsMu.RUnlock()
	s.ensureEnvironmentAttributesLoaded()
	s.envAttrsMu.RLock()
	cfg, ok := s.envDims[id]
	s.envAttrsMu.RUnlock()
	if ok {
		return cfg
	}
	return r1508DefaultDimEnvConfigs()[id]
}

func (s *Server) biomeEnvConfig(biomeID string) (biomeEnvConfig, bool) {
	if biomeID == "" {
		return biomeEnvConfig{}, false
	}
	norm := normalizeNamespacedID(biomeID)
	if s == nil {
		cfg, ok := r1508DefaultBiomeEnvConfigs()[norm]
		return cfg, ok
	}
	s.envAttrsMu.RLock()
	if s.envAttrsLoaded {
		cfg, ok := s.envBiomes[norm]
		s.envAttrsMu.RUnlock()
		return cfg, ok
	}
	s.envAttrsMu.RUnlock()
	s.ensureEnvironmentAttributesLoaded()
	s.envAttrsMu.RLock()
	cfg, ok := s.envBiomes[norm]
	s.envAttrsMu.RUnlock()
	return cfg, ok
}

// envDimensionSkybox / envDimensionCardinalLight / envDimensionHasFixedTime 返回已迁移的维度结构字段。
func (s *Server) envDimensionSkybox(dim world.Dimension) string {
	return s.dimensionEnvConfig(dim).Skybox
}

func (s *Server) envDimensionCardinalLight(dim world.Dimension) string {
	return s.dimensionEnvConfig(dim).CardinalLight
}

func (s *Server) envDimensionHasFixedTime(dim world.Dimension) bool {
	return s.dimensionEnvConfig(dim).HasFixedTime
}

func parseEnvBool(raw json.RawMessage) (bool, error) {
	var b bool
	err := json.Unmarshal(raw, &b)
	return b, err
}

func parseEnvFloat(raw json.RawMessage) (float64, error) {
	var f float64
	err := json.Unmarshal(raw, &f)
	return f, err
}

func parseEnvString(raw json.RawMessage) (string, error) {
	var str string
	err := json.Unmarshal(raw, &str)
	return str, err
}

func envEntryBool(entry envAttributeEntry) (bool, bool) {
	if entry.hasBool {
		return entry.boolVal, true
	}
	if b, err := parseEnvBool(entry.Raw); err == nil {
		return b, true
	}
	return false, false
}

func envEntryFloat(entry envAttributeEntry) (float64, bool) {
	if entry.hasFloat {
		return entry.floatVal, true
	}
	if f, err := parseEnvFloat(entry.Raw); err == nil {
		return f, true
	}
	return 0, false
}

var (
	defaultOverworldTimelines = [4]string{"minecraft:early_game", "minecraft:day", "minecraft:moon", "minecraft:villager_schedule"}
	defaultOtherTimelines     = [1]string{"minecraft:villager_schedule"}
)

func (s *Server) forEachActiveTimelineID(dim world.Dimension, fn func(tlID string)) {
	s.ensureTimelinesLoaded()
	if dim == world.DimensionOverworld {
		for _, id := range defaultOverworldTimelines {
			fn(id)
		}
	} else {
		for _, id := range defaultOtherTimelines {
			fn(id)
		}
	}
	s.timelinesMu.RLock()
	hasCustom := false
	for id := range s.timelines {
		if id != "minecraft:day" && id != "minecraft:early_game" && id != "minecraft:moon" && id != "minecraft:villager_schedule" {
			hasCustom = true
			break
		}
	}
	if !hasCustom {
		s.timelinesMu.RUnlock()
		return
	}
	var custom []string
	for id := range s.timelines {
		if id != "minecraft:day" && id != "minecraft:early_game" && id != "minecraft:moon" && id != "minecraft:villager_schedule" {
			custom = append(custom, id)
		}
	}
	s.timelinesMu.RUnlock()
	sort.Strings(custom)
	for _, id := range custom {
		fn(id)
	}
}

func applyEnvFloatModifier(base, arg float64, modifier string) float64 {
	if !isFiniteFloat64(arg) {
		return base
	}
	var out float64
	switch modifier {
	case "add":
		out = base + arg
	case "multiply":
		out = base * arg
	case "", "override":
		out = arg
	default:
		switch strings.ToLower(strings.TrimSpace(modifier)) {
		case "add":
			out = base + arg
		case "multiply":
			out = base * arg
		default:
			out = arg
		}
	}
	if !isFiniteFloat64(out) {
		return base
	}
	return out
}

// envBoolAt 按“维度基础属性 -> 激活 Timelines -> 群系属性”顺序求值布尔环境属性。
func (s *Server) envBoolAt(dim world.Dimension, biomeID, attrID string, dayTime int64) (bool, bool) {
	normAttr := normalizeNamespacedID(attrID)
	var val bool
	var found bool

	dimCfg := s.dimensionEnvConfig(dim)
	if entry, ok := dimCfg.Attributes[normAttr]; ok {
		if b, ok := envEntryBool(entry); ok {
			val, found = b, true
		}
	}
	if s != nil {
		s.forEachActiveTimelineID(dim, func(tlID string) {
			if tv, ok := s.timelineBoolAt(tlID, normAttr, dayTime, val); ok {
				val, found = tv, true
			}
		})
	}
	if bCfg, ok := s.biomeEnvConfig(biomeID); ok {
		if entry, ok := bCfg.Attributes[normAttr]; ok {
			if b, ok := envEntryBool(entry); ok {
				val, found = b, true
			}
		}
	}
	return val, found
}

// envFloatAt 按“维度基础属性 -> 激活 Timelines -> 群系属性”顺序求值浮点环境属性（支持 override/add/multiply）。
func (s *Server) envFloatAt(dim world.Dimension, biomeID, attrID string, dayTime int64) (float64, bool) {
	normAttr := normalizeNamespacedID(attrID)
	var val float64
	var found bool

	applyEntry := func(entry envAttributeEntry) {
		v, ok := envEntryFloat(entry)
		if !ok || !isFiniteFloat64(v) {
			return
		}
		if !found {
			val, found = v, true
			return
		}
		val = applyEnvFloatModifier(val, v, entry.Modifier)
	}

	dimCfg := s.dimensionEnvConfig(dim)
	if entry, ok := dimCfg.Attributes[normAttr]; ok {
		applyEntry(entry)
	}
	if s != nil {
		s.forEachActiveTimelineID(dim, func(tlID string) {
			if tv, ok := s.timelineFloatAt(tlID, normAttr, dayTime, val); ok && isFiniteFloat64(tv) {
				val, found = tv, true
			}
		})
	}
	if bCfg, ok := s.biomeEnvConfig(biomeID); ok {
		if entry, ok := bCfg.Attributes[normAttr]; ok {
			applyEntry(entry)
		}
	}
	if found && !isFiniteFloat64(val) {
		return 0, false
	}
	return val, found
}

// envRawAt 按“维度基础属性 -> 群系属性”顺序返回复杂对象型环境属性（如 ambient_sounds/background_music/bed_rule）。
func (s *Server) envRawAt(dim world.Dimension, biomeID, attrID string) (json.RawMessage, bool) {
	normAttr := normalizeNamespacedID(attrID)
	var raw json.RawMessage
	var found bool

	dimCfg := s.dimensionEnvConfig(dim)
	if entry, ok := dimCfg.Attributes[normAttr]; ok {
		raw, found = entry.Raw, true
	}
	if bCfg, ok := s.biomeEnvConfig(biomeID); ok {
		if entry, ok := bCfg.Attributes[normAttr]; ok {
			raw, found = entry.Raw, true
		}
	}
	return raw, found
}

// 语义便捷查询函数（直接驱动服务端玩法逻辑）：

func (s *Server) envWaterEvaporates(dim world.Dimension) bool {
	if v, ok := s.envBoolAt(dim, "", envAttrWaterEvaporates, 0); ok {
		return v
	}
	return dim == world.DimensionNether
}

func (s *Server) envFastLava(dim world.Dimension) bool {
	if v, ok := s.envBoolAt(dim, "", envAttrFastLava, 0); ok {
		return v
	}
	return dim == world.DimensionNether
}

func (s *Server) envBedRule(dim world.Dimension) envBedRuleConfig {
	dimCfg := s.dimensionEnvConfig(dim)
	if entry, ok := dimCfg.Attributes[envAttrBedRule]; ok {
		if entry.hasBedRule {
			return entry.bedRule
		}
		var rule envBedRuleConfig
		if err := json.Unmarshal(entry.Raw, &rule); err == nil {
			return rule
		}
	}
	if dim == world.DimensionOverworld {
		return envBedRuleConfig{CanSleep: "when_dark", CanSetSpawn: "always", Explodes: false}
	}
	return envBedRuleConfig{CanSleep: "never", CanSetSpawn: "never", Explodes: true}
}

func (s *Server) envRespawnAnchorWorks(dim world.Dimension) bool {
	if v, ok := s.envBoolAt(dim, "", envAttrRespawnAnchorWorks, 0); ok {
		return v
	}
	return dim == world.DimensionNether
}

func (s *Server) envPiglinsZombify(dim world.Dimension) bool {
	if v, ok := s.envBoolAt(dim, "", envAttrPiglinsZombify, 0); ok {
		return v
	}
	return dim != world.DimensionNether
}

func (s *Server) envCanStartRaid(dim world.Dimension) bool {
	if v, ok := s.envBoolAt(dim, "", envAttrCanStartRaid, 0); ok {
		return v
	}
	return dim == world.DimensionOverworld
}
