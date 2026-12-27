//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"strings"
	"testing"
)

// TestRedstoneComponentsRegistered 验证 1.21.11 红石相关方块全部有状态 ID、
// 连续状态区间，并且按钮/压力板/铁轨都在对应官方方块标签中。
func TestRedstoneComponentsRegistered(t *testing.T) {
	components := []string{
		"minecraft:redstone_wire", "minecraft:redstone_torch", "minecraft:redstone_wall_torch",
		"minecraft:redstone_block", "minecraft:repeater", "minecraft:comparator",
		"minecraft:observer", "minecraft:piston", "minecraft:sticky_piston",
		"minecraft:moving_piston", "minecraft:dispenser", "minecraft:dropper",
		"minecraft:hopper", "minecraft:lever", "minecraft:tripwire", "minecraft:tripwire_hook",
		"minecraft:daylight_detector", "minecraft:redstone_lamp", "minecraft:target",
		"minecraft:note_block", "minecraft:jukebox", "minecraft:bell",
		"minecraft:sculk_sensor", "minecraft:calibrated_sculk_sensor",
		"minecraft:copper_bulb", "minecraft:crafter", "minecraft:lightning_rod",
		"minecraft:rail", "minecraft:powered_rail", "minecraft:detector_rail",
		"minecraft:activator_rail", "minecraft:redstone_ore", "minecraft:deepslate_redstone_ore",
	}
	for _, name := range components {
		state, ok := BlockStateIDs[name]
		if !ok {
			t.Fatalf("%s missing from block registry", name)
		}
		info, ok := BlockStateRangeOf(state)
		if !ok || info.Start > state || info.End < state {
			t.Fatalf("%s has invalid state range", name)
		}
		if got, ok := BlockNameByState(state); !ok || got != name {
			t.Fatalf("%s reverse lookup = %q, %v", name, got, ok)
		}
	}

	buttons, plates, rails := 0, 0, 0
	for name, state := range BlockStateIDs {
		switch {
		case strings.HasSuffix(name, "_button"):
			buttons++
			if !BlockTagContains("minecraft:buttons", state) {
				t.Fatalf("%s missing minecraft:buttons tag", name)
			}
		case strings.HasSuffix(name, "_pressure_plate"):
			plates++
			if !BlockTagContains("minecraft:pressure_plates", state) {
				t.Fatalf("%s missing minecraft:pressure_plates tag", name)
			}
		case name == "minecraft:rail" || strings.HasSuffix(name, "_rail"):
			rails++
			if !BlockTagContains("minecraft:rails", state) {
				t.Fatalf("%s missing minecraft:rails tag", name)
			}
		}
	}
	if buttons != 14 || plates != 16 || rails != 4 {
		t.Fatalf("redstone tag counts buttons=%d plates=%d rails=%d, want 14/16/4", buttons, plates, rails)
	}
}
