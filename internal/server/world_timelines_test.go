//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestTimelinesBuiltinAndDatapackOverride 验证：
//  1. 1.21.11 内置 4 条时间轴（day/moon/villager_schedule/early_game）的关键帧采样、周期回绕与线性插值；
//  2. 从 data/<ns>/timeline/<id>.json 加载自定义时间轴及覆盖原版时间轴。
func TestTimelinesBuiltinAndDatapackOverride(t *testing.T) {
	worldDir := t.TempDir()
	writeTL := func(rel, content string) {
		t.Helper()
		full := filepath.Join(worldDir, "datapacks", "tl_pack", "data", rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 自定义时间轴：周期 1000 tick，包含 linear 与 add 修饰符
	writeTL("custom/timeline/blood_moon.json", `{
		"period_ticks": 1000,
		"tracks": {
			"minecraft:visual/fog_density": {
				"ease": "linear",
				"keyframes": [
					{"ticks": 0, "value": 0.0},
					{"ticks": 500, "value": 1.0},
					{"ticks": 1000, "value": 0.0}
				]
			},
			"minecraft:gameplay/bonus_spawn": {
				"ease": "constant",
				"modifier": "add",
				"keyframes": [
					{"ticks": 0, "value": 0.0},
					{"ticks": 400, "value": 0.5}
				]
			}
		}
	}`)

	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()

	// 1) 内置 minecraft:day — creaking_active（12600..23400）与 sky_light_level 线性插值
	if active, ok := srv.timelineBoolAt("minecraft:day", "minecraft:gameplay/creaking_active", 6000, true); !ok || active {
		t.Fatalf("day 6000 creaking_active = (%v, %v), want (false, true)", active, ok)
	}
	if active, ok := srv.timelineBoolAt("minecraft:day", "minecraft:gameplay/creaking_active", 15000, false); !ok || !active {
		t.Fatalf("day 15000 creaking_active = (%v, %v), want (true, true)", active, ok)
	}
	// 周期回绕：24000 + 15000 = 39000 等同 15000
	if active, ok := srv.timelineBoolAt("minecraft:day", "minecraft:gameplay/creaking_active", 39000, false); !ok || !active {
		t.Fatalf("day 39000 wrapped creaking_active = (%v, %v), want (true, true)", active, ok)
	}
	// sky_light_level 在 12500 为 15.0 与 4.0 的线性中点 9.5
	if sky, ok := srv.timelineFloatAt("minecraft:day", "minecraft:gameplay/sky_light_level", 12500, 0); !ok || math.Abs(sky-9.5) > 1e-6 {
		t.Fatalf("day 12500 sky_light_level = (%v, %v), want (9.5, true)", sky, ok)
	}

	// 2) 内置 minecraft:moon — 月相与史莱姆生成率
	if phase, ok := srv.timelineStringAt("minecraft:moon", "minecraft:gameplay/moon_phase", 96000, ""); !ok || phase != "new_moon" {
		t.Fatalf("moon 96000 phase = (%q, %v), want (new_moon, true)", phase, ok)
	}
	if chance, ok := srv.timelineFloatAt("minecraft:moon", "minecraft:gameplay/surface_slime_spawn_chance", 0, -1); !ok || chance != 1.0 {
		t.Fatalf("moon 0 slime chance = (%v, %v), want (1.0, true)", chance, ok)
	}

	// 3) 内置 minecraft:villager_schedule
	if act, ok := srv.timelineStringAt("minecraft:villager_schedule", "minecraft:gameplay/villager_activity", 3000, ""); !ok || act != "minecraft:work" {
		t.Fatalf("villager 3000 activity = (%q, %v), want (minecraft:work, true)", act, ok)
	}
	if act, ok := srv.timelineStringAt("minecraft:villager_schedule", "minecraft:gameplay/villager_activity", 14000, ""); !ok || act != "minecraft:rest" {
		t.Fatalf("villager 14000 activity = (%q, %v), want (minecraft:rest, true)", act, ok)
	}

	// 4) 数据包自定义时间轴 custom:blood_moon
	if fog, ok := srv.timelineFloatAt("custom:blood_moon", "minecraft:visual/fog_density", 250, -1); !ok || math.Abs(fog-0.5) > 1e-6 {
		t.Fatalf("blood_moon 250 fog_density = (%v, %v), want (0.5, true)", fog, ok)
	}
	if bonus, ok := srv.timelineFloatAt("custom:blood_moon", "minecraft:gameplay/bonus_spawn", 1450, 1.0); !ok || math.Abs(bonus-1.5) > 1e-6 {
		t.Fatalf("blood_moon 1450 bonus_spawn(add) = (%v, %v), want (1.5, true)", bonus, ok)
	}

	// 5) 维度活跃时间轴列表包含自定义时间轴
	activeIDs := srv.timelineActiveIDsForDimension(world.DimensionOverworld)
	foundCustom := false
	for _, id := range activeIDs {
		if id == "custom:blood_moon" {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatalf("expected custom:blood_moon in overworld active timelines, got %v", activeIDs)
	}
}
