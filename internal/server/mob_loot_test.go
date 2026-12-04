//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestAdditionalMobLootDrops 覆盖此前缺失的原版生物战利品：
// 潜影贝壳、僵尸猪灵、熊猫、北极熊、海豚与远古守卫者。
func TestAdditionalMobLootDrops(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	cases := []struct {
		name       string
		kind       mobKind
		playerKill bool
		want       []string
	}{
		{"shulker", mobShulker, false, []string{"minecraft:shulker_shell"}},
		{"zombified_piglin", mobZombifiedPiglin, true, []string{"minecraft:rotten_flesh", "minecraft:gold_nugget", "minecraft:gold_ingot"}},
		{"panda", mobPanda, false, []string{"minecraft:bamboo"}},
		{"polar_bear", mobPolarBear, false, []string{"minecraft:cod", "minecraft:salmon"}},
		{"dolphin", mobDolphin, false, []string{"minecraft:cod"}},
		{"glow_squid", mobGlowSquid, false, []string{"minecraft:glow_ink_sac"}},
		{"elder_guardian", mobElderGuardian, true, []string{"minecraft:wet_sponge", "minecraft:prismarine_shard", "minecraft:cod", "minecraft:prismarine_crystals"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance.entityMu.Lock()
			clear(instance.items)
			instance.entityMu.Unlock()
			for i := 0; i < 200; i++ {
				instance.dropMobLoot(tc.kind, world.DimensionOverworld, 0.5, 64, 0.5, 0, false, tc.playerKill)
			}
			seen := make(map[string]bool)
			instance.entityMu.Lock()
			for _, drop := range instance.items {
				if name, ok := registry.ItemName(drop.Stack.ItemID); ok {
					seen[name] = true
				}
			}
			instance.entityMu.Unlock()
			for _, name := range tc.want {
				if !seen[name] {
					t.Fatalf("%s 掉落未包含 %s，实际=%v", tc.name, name, seen)
				}
			}
		})
	}
}
