package world

import (
	"math"
	"strings"
	"testing"

	"gmcs/internal/world/vanilla"
)

func TestSecurityR12DimensionGuards(t *testing.T) {
	if dim, ok := ParseDimension("MINECRAFT:OVERWORLD"); !ok || dim != DimensionOverworld {
		t.Fatalf("expected case-insensitive prefix match for MINECRAFT:OVERWORLD, got %v %v", dim, ok)
	}
	if _, ok := ParseDimension(strings.Repeat("a", 65)); ok {
		t.Fatal("expected oversized dimension name to be rejected")
	}
	if _, ok := ParseDimension("../the_nether"); ok {
		t.Fatal("expected path-like dimension name to be rejected")
	}
	if dir := DimensionDir(Dimension(255)); dir != "" {
		t.Fatalf("expected empty dir for unknown dimension, got %q", dir)
	}
}

func TestSecurityR12BlockEntityCapsAndBounds(t *testing.T) {
	bees := make([]vanilla.GeneratedBee, maxBlockEntityBees+10)
	for i := range bees {
		bees[i] = vanilla.GeneratedBee{TicksInHive: math.MaxInt, MinTicksInHive: math.MinInt}
	}
	items := make([]vanilla.GeneratedItem, maxBlockEntityItems+10)
	for i := range items {
		items[i] = vanilla.GeneratedItem{Name: "minecraft:stone", Count: 1}
	}
	items[0].Count = 0
	items[1].Count = -5

	be, ok := BlockEntityFromVanilla(vanilla.GeneratedBlockEntity{
		Type:            "minecraft:beehive",
		SpawnerDelay:    math.MaxInt,
		SpawnerMinDelay: math.MinInt,
		Bees:            bees,
		Items:           items,
	})
	if !ok {
		t.Fatal("expected beehive conversion to succeed")
	}
	if len(be.Bees) != maxBlockEntityBees {
		t.Fatalf("expected bees capped at %d, got %d", maxBlockEntityBees, len(be.Bees))
	}
	if be.Bees[0].TicksInHive != math.MaxInt32 || be.Bees[0].MinTicksInHive != math.MinInt32 {
		t.Fatalf("expected clamped bee ticks, got %+v", be.Bees[0])
	}
	if be.SpawnerDelay != math.MaxInt32 || be.SpawnerMinDelay != math.MinInt32 {
		t.Fatalf("expected clamped spawner delays, got %d / %d", be.SpawnerDelay, be.SpawnerMinDelay)
	}
	if len(be.Items) > maxBlockEntityItems {
		t.Fatalf("expected items capped at %d, got %d", maxBlockEntityItems, len(be.Items))
	}

	gw, ok := BlockEntityFromVanilla(vanilla.GeneratedBlockEntity{
		Type: "minecraft:end_gateway",
		Data: map[string]any{"exit_portal": []any{10, 9999, 20}},
	})
	if !ok {
		t.Fatal("expected end_gateway conversion to succeed")
	}
	if gw.GatewayExit != ([3]int{}) {
		t.Fatalf("expected out-of-bounds gateway exit Y to be rejected, got %v", gw.GatewayExit)
	}

	merged := MergePlacedBlockEntity(BlockEntity{TypeID: be.TypeID}, BlockEntity{
		TypeID: be.TypeID,
		Bees:   make([]BeeEntry, maxBlockEntityBees+5),
		Items:  make([]ContainerItem, maxBlockEntityItems+5),
	})
	if len(merged.Bees) != maxBlockEntityBees || len(merged.Items) != maxBlockEntityItems {
		t.Fatalf("expected merged slices capped, got bees=%d items=%d", len(merged.Bees), len(merged.Items))
	}
}
