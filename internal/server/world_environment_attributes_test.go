//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestEnvironmentAttributesBuiltinDimensionsAndBiomes(t *testing.T) {
	s := &Server{config: config.Config{WorldDir: t.TempDir()}}

	// 1. 维度结构字段迁移：skybox / cardinal_light / has_fixed_time
	if got := s.envDimensionSkybox(world.DimensionOverworld); got != "overworld" {
		t.Fatalf("overworld skybox = %q, want overworld", got)
	}
	if got := s.envDimensionCardinalLight(world.DimensionOverworld); got != "default" {
		t.Fatalf("overworld cardinal_light = %q, want default", got)
	}
	if s.envDimensionHasFixedTime(world.DimensionOverworld) {
		t.Fatalf("overworld has_fixed_time = true, want false")
	}

	if got := s.envDimensionSkybox(world.DimensionNether); got != "none" {
		t.Fatalf("nether skybox = %q, want none", got)
	}
	if got := s.envDimensionCardinalLight(world.DimensionNether); got != "nether" {
		t.Fatalf("nether cardinal_light = %q, want nether", got)
	}
	if !s.envDimensionHasFixedTime(world.DimensionNether) {
		t.Fatalf("nether has_fixed_time = false, want true")
	}

	if got := s.envDimensionSkybox(world.DimensionEnd); got != "end" {
		t.Fatalf("end skybox = %q, want end", got)
	}
	if !s.envDimensionHasFixedTime(world.DimensionEnd) {
		t.Fatalf("end has_fixed_time = false, want true")
	}

	// 2. 维度 gameplay / visual 属性
	if s.envWaterEvaporates(world.DimensionOverworld) || !s.envWaterEvaporates(world.DimensionNether) || s.envWaterEvaporates(world.DimensionEnd) {
		t.Fatalf("water_evaporates mismatch across dimensions")
	}
	if s.envFastLava(world.DimensionOverworld) || !s.envFastLava(world.DimensionNether) {
		t.Fatalf("fast_lava mismatch across dimensions")
	}
	if s.envBedRule(world.DimensionOverworld).Explodes {
		t.Fatalf("overworld bed_rule.explodes = true, want false")
	}
	if !s.envBedRule(world.DimensionNether).Explodes || !s.envBedRule(world.DimensionEnd).Explodes {
		t.Fatalf("nether/end bed_rule.explodes should be true")
	}
	if s.envRespawnAnchorWorks(world.DimensionOverworld) || !s.envRespawnAnchorWorks(world.DimensionNether) || s.envRespawnAnchorWorks(world.DimensionEnd) {
		t.Fatalf("respawn_anchor_works mismatch across dimensions")
	}
	if !s.envPiglinsZombify(world.DimensionOverworld) || s.envPiglinsZombify(world.DimensionNether) || !s.envPiglinsZombify(world.DimensionEnd) {
		t.Fatalf("piglins_zombify mismatch across dimensions")
	}
	if !s.envCanStartRaid(world.DimensionOverworld) || s.envCanStartRaid(world.DimensionNether) || s.envCanStartRaid(world.DimensionEnd) {
		t.Fatalf("can_start_raid mismatch across dimensions")
	}
	if h, ok := s.envFloatAt(world.DimensionOverworld, "", envAttrCloudHeight, 0); !ok || math.Abs(h-192.33) > 1e-6 {
		t.Fatalf("overworld cloud_height = (%v, %v), want (192.33, true)", h, ok)
	}

	// 3. 群系 gameplay/*, visual/*, audio/* 属性
	if melts, ok := s.envBoolAt(world.DimensionOverworld, "minecraft:desert", envAttrSnowGolemMelts, 0); !ok || !melts {
		t.Fatalf("desert snow_golem_melts = (%v, %v), want (true, true)", melts, ok)
	}
	if vol, ok := s.envFloatAt(world.DimensionOverworld, "minecraft:pale_garden", envAttrMusicVolume, 0); !ok || vol != 0.0 {
		t.Fatalf("pale_garden music_volume = (%v, %v), want (0.0, true)", vol, ok)
	}
	if raw, ok := s.envRawAt(world.DimensionNether, "minecraft:soul_sand_valley", envAttrAmbientSounds); !ok || !strings.Contains(string(raw), "ambient.soul_sand_valley.loop") {
		t.Fatalf("soul_sand_valley ambient_sounds = (%s, %v), want loop sound", string(raw), ok)
	}
	if raw, ok := s.envRawAt(world.DimensionNether, "minecraft:crimson_forest", envAttrAmbientParticles); !ok || !strings.Contains(string(raw), "crimson_spore") {
		t.Fatalf("crimson_forest ambient_particles = (%s, %v), want crimson_spore", string(raw), ok)
	}

	// 4. 维度 -> Timelines -> 群系 层级求值
	if active, ok := s.envBoolAt(world.DimensionOverworld, "minecraft:pale_garden", envAttrCreakingActive, 13000); !ok || !active {
		t.Fatalf("creaking_active at tick 13000 = (%v, %v), want (true, true)", active, ok)
	}
	if sky, ok := s.envFloatAt(world.DimensionOverworld, "minecraft:plains", envAttrSkyLightLevel, 18000); !ok || math.Abs(sky-4.0) > 1e-6 {
		t.Fatalf("sky_light_level at midnight = (%v, %v), want (4.0, true)", sky, ok)
	}
}

func TestEnvironmentAttributesLegacyMigrationAndDatapackOverride(t *testing.T) {
	// 1. 直接验证旧版 dimension_type JSON 自动迁移
	legacyDim := []byte(`{
		"effects": "minecraft:the_nether",
		"fixed_time": 18000,
		"ultrawarm": true,
		"bed_works": false,
		"respawn_anchor_works": true,
		"cloud_height": 128.5,
		"piglin_safe": true,
		"has_raids": false,
		"natural": false
	}`)
	cfg, err := parseDimensionTypeEnvJSON("custom:hell", legacyDim)
	if err != nil {
		t.Fatalf("parseDimensionTypeEnvJSON failed: %v", err)
	}
	if cfg.Skybox != "none" || cfg.CardinalLight != "nether" || !cfg.HasFixedTime {
		t.Fatalf("migrated structural fields = (%q, %q, %v), want (none, nether, true)", cfg.Skybox, cfg.CardinalLight, cfg.HasFixedTime)
	}
	if b, err := parseEnvBool(cfg.Attributes[envAttrPiglinsZombify].Raw); err != nil || b {
		t.Fatalf("piglin_safe=true should migrate to piglins_zombify=false, got (%v, %v)", b, err)
	}
	if h, err := parseEnvFloat(cfg.Attributes[envAttrCloudHeight].Raw); err != nil || math.Abs(h-128.5) > 1e-6 {
		t.Fatalf("cloud_height = (%v, %v), want (128.5, nil)", h, err)
	}

	// 2. 验证数据包加载 dimension_type 与 worldgen/biome 覆盖
	s := &Server{config: config.Config{WorldDir: t.TempDir()}}
	dimDir := filepath.Join(s.config.WorldDir, "datapacks", "env_pack", "data", "minecraft", "dimension_type")
	biomeDir := filepath.Join(s.config.WorldDir, "datapacks", "env_pack", "data", "minecraft", "worldgen", "biome")
	if err := os.MkdirAll(dimDir, 0o755); err != nil {
		t.Fatalf("mkdir dimDir: %v", err)
	}
	if err := os.MkdirAll(biomeDir, 0o755); err != nil {
		t.Fatalf("mkdir biomeDir: %v", err)
	}
	dimOverride := `{
		"skybox": "end",
		"cardinal_light": "nether",
		"has_fixed_time": true,
		"attributes": {
			"minecraft:gameplay/water_evaporates": true,
			"minecraft:gameplay/can_start_raid": false,
			"minecraft:visual/cloud_height": 256.0
		}
	}`
	if err := os.WriteFile(filepath.Join(dimDir, "overworld.json"), []byte(dimOverride), 0o644); err != nil {
		t.Fatalf("write overworld.json: %v", err)
	}
	biomeOverride := `{
		"effects": {
			"fog_color": 1118481,
			"ambient_sound": "minecraft:ambient.cave",
			"music_volume": 0.5
		},
		"attributes": {
			"minecraft:gameplay/snow_golem_melts": true,
			"minecraft:visual/cloud_height": {"argument": 16.0, "modifier": "add"}
		}
	}`
	if err := os.WriteFile(filepath.Join(biomeDir, "plains.json"), []byte(biomeOverride), 0o644); err != nil {
		t.Fatalf("write plains.json: %v", err)
	}

	s.reloadEnvironmentAttributes()

	if !s.envWaterEvaporates(world.DimensionOverworld) {
		t.Fatalf("overworld water_evaporates override did not apply")
	}
	if s.envCanStartRaid(world.DimensionOverworld) {
		t.Fatalf("overworld can_start_raid=false override did not apply")
	}
	if got := s.envDimensionSkybox(world.DimensionOverworld); got != "end" {
		t.Fatalf("overworld skybox override = %q, want end", got)
	}
	if melts, ok := s.envBoolAt(world.DimensionOverworld, "minecraft:plains", envAttrSnowGolemMelts, 0); !ok || !melts {
		t.Fatalf("plains snow_golem_melts override = (%v, %v), want (true, true)", melts, ok)
	}
	// 维度 256.0 + 群系 add 16.0 = 272.0
	if h, ok := s.envFloatAt(world.DimensionOverworld, "minecraft:plains", envAttrCloudHeight, 0); !ok || math.Abs(h-272.0) > 1e-6 {
		t.Fatalf("plains cloud_height with add modifier = (%v, %v), want (272.0, true)", h, ok)
	}
	if vol, ok := s.envFloatAt(world.DimensionOverworld, "minecraft:plains", envAttrMusicVolume, 0); !ok || math.Abs(vol-0.5) > 1e-6 {
		t.Fatalf("plains legacy effects.music_volume = (%v, %v), want (0.5, true)", vol, ok)
	}
}
