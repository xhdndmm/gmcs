//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"

	"gmcs/internal/world/vanilla"
)

func TestBlockEntityFromVanillaCanonicalTypes(t *testing.T) {
	spawner, ok := BlockEntityFromVanilla(vanilla.GeneratedBlockEntity{
		Type:            "minecraft:spawner",
		SpawnerEntity:   "minecraft:blaze",
		SpawnerDelay:    20,
		SpawnerMinDelay: 200,
		SpawnerMaxDelay: 800,
	})
	if !ok {
		t.Fatalf("expected minecraft:spawner to map to minecraft:mob_spawner")
	}
	if spawner.SpawnerEntity != "minecraft:blaze" || spawner.SpawnerDelay != 20 {
		t.Fatalf("unexpected spawner fields: %+v", spawner)
	}

	beeNest, ok := BlockEntityFromVanilla(vanilla.GeneratedBlockEntity{
		Type: "minecraft:bee_nest",
		Bees: []vanilla.GeneratedBee{{TicksInHive: 10, MinTicksInHive: 2400}},
	})
	if !ok {
		t.Fatalf("expected minecraft:bee_nest to map to minecraft:beehive")
	}
	if len(beeNest.Bees) != 1 || beeNest.Bees[0].MinTicksInHive != 2400 {
		t.Fatalf("unexpected bee nest fields: %+v", beeNest)
	}

	gw1, ok := BlockEntityFromVanilla(vanilla.GeneratedBlockEntity{
		Type: "minecraft:end_gateway",
		Data: map[string]any{
			"ExactTeleport": true,
			"exit_portal":   []any{int32(100), int32(50), int32(-20)},
		},
	})
	if !ok || !gw1.GatewayExact || gw1.GatewayExit != [3]int{100, 50, -20} {
		t.Fatalf("expected vanilla ExactTeleport/exit_portal keys to parse, got ok=%v %+v", ok, gw1)
	}

	gw2, ok := BlockEntityFromVanilla(vanilla.GeneratedBlockEntity{
		Type: "minecraft:end_gateway",
		Data: map[string]any{
			"exact": true,
			"exit":  []any{int32(10), int32(64), int32(20)},
		},
	})
	if !ok || !gw2.GatewayExact || gw2.GatewayExit != [3]int{10, 64, 20} {
		t.Fatalf("expected legacy exact/exit keys to remain supported, got ok=%v %+v", ok, gw2)
	}
}
