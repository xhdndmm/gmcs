package server

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func openOptR707World(b *testing.B) *world.World {
	b.Helper()
	w, err := world.Open(b.TempDir(), testGenerator{})
	if err != nil {
		b.Fatalf("open bench world: %v", err)
	}
	b.Cleanup(func() { _ = w.Close() })
	return w
}

func BenchmarkOptR707_OrientPlacement(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	torch := registry.BlockStateIDs["minecraft:torch"]
	ladder := registry.BlockStateIDs["minecraft:ladder"]
	stairs := registry.BlockStateIDs["minecraft:oak_stairs"]
	slab := registry.BlockStateIDs["minecraft:oak_slab"]
	trapdoor := registry.BlockStateIDs["minecraft:oak_trapdoor"]
	log := registry.BlockStateIDs["minecraft:oak_log"]
	chest := registry.BlockStateIDs["minecraft:chest"]

	cases := []struct {
		name  string
		state uint16
		use   protocol.UseItemOn
	}{
		{"minecraft:stone", stone, protocol.UseItemOn{Direction: 1}},
		{"minecraft:torch", torch, protocol.UseItemOn{Direction: 2}},
		{"minecraft:ladder", ladder, protocol.UseItemOn{Direction: 3}},
		{"minecraft:oak_stairs", stairs, protocol.UseItemOn{Direction: 2, CursorY: 0.7}},
		{"minecraft:oak_slab", slab, protocol.UseItemOn{Direction: 1}},
		{"minecraft:oak_trapdoor", trapdoor, protocol.UseItemOn{Direction: 1}},
		{"minecraft:oak_log", log, protocol.UseItemOn{Direction: 4}},
		{"minecraft:chest", chest, protocol.UseItemOn{Direction: 2}},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := cases[i%len(cases)]
		_, _, _ = orientPlacement(c.name, c.state, 90, 0, c.use)
	}
}

func BenchmarkOptR707_DoorHalfAndLower(b *testing.B) {
	w := openOptR707World(b)
	doorTable := registry.PlacementDoors["minecraft:oak_door"]
	doorOpen := registry.PlacementDoorsOpen["minecraft:oak_door"]
	lowerClosed := doorTable[0][0][0]
	upperOpen := doorOpen[1][2][1]
	w.SetBlock(0, 65, 0, lowerClosed)
	w.SetBlock(0, 65, 1, world.AirBlock)
	w.SetBlock(0, 65, 2, world.StoneBlock)
	s := &Server{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = doorHalfOf("minecraft:oak_door", lowerClosed)
		_, _ = doorHalfOf("minecraft:oak_door", upperOpen)
		_ = doorIsOpenState("minecraft:oak_door", upperOpen)
		_ = s.doorLowerAt(w, [3]int{0, 65, 0})
		_ = s.doorLowerAt(w, [3]int{0, 65, 1})
		_ = s.doorLowerAt(w, [3]int{0, 65, 2})
	}
}

func BenchmarkOptR707_StairsShape(b *testing.B) {
	w := openOptR707World(b)
	table := registry.PlacementStairsShape["minecraft:oak_stairs"]
	w.SetBlock(0, 65, 0, table[0][0][stairsStraight])
	w.SetBlock(0, 65, -1, table[0][2][stairsStraight])
	w.SetBlock(1, 65, 0, world.StoneBlock)
	s := &Server{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.stairsShapeFor(w, 0, 65, 0, 0, 0)
		_, _, _ = s.stairsPartsAt(w, 0, 65, 1)
		_, _, _, _, _ = stairsStateParts("minecraft:oak_stairs", table[0][0][stairsStraight])
	}
}

func BenchmarkOptR707_ScaffoldingDistance(b *testing.B) {
	w := openOptR707World(b)
	s0, _ := registry.BlockStateWithProps("minecraft:scaffolding", map[string]string{
		"distance": "0", "bottom": "false", "waterlogged": "false",
	})
	s1, _ := registry.BlockStateWithProps("minecraft:scaffolding", map[string]string{
		"distance": "1", "bottom": "true", "waterlogged": "false",
	})
	w.SetBlock(0, 65, 0, s0)
	w.SetBlock(1, 65, 0, s1)
	w.SetBlock(2, 65, 0, world.AirBlock)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = scaffoldingDistance(w, 2, 65, 0)
		_, _ = scaffoldingPlacementState(w, 2, 65, 0)
	}
}

func BenchmarkOptR707_TripwireLine(b *testing.B) {
	w := openOptR707World(b)
	hookNeg, _ := registry.BlockStateWithProps(tripwireHookName, map[string]string{
		"attached": "true", "facing": "east", "powered": "false",
	})
	hookPos, _ := registry.BlockStateWithProps(tripwireHookName, map[string]string{
		"attached": "true", "facing": "west", "powered": "false",
	})
	wire, _ := registry.BlockStateWithProps(tripwireName, map[string]string{
		"attached": "false", "disarmed": "false",
		"east": "true", "north": "false", "powered": "false",
		"south": "false", "west": "true",
	})
	w.SetBlock(0, 65, 0, hookNeg)
	for x := 1; x <= 6; x++ {
		w.SetBlock(x, 65, 0, wire)
	}
	w.SetBlock(7, 65, 0, hookPos)
	s := &Server{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.tripwireLineAt(w, [3]int{3, 65, 0})
	}
}

func BenchmarkOptR707_OpenablesRefresh(b *testing.B) {
	w := openOptR707World(b)
	gate := registry.PlacementFenceGates["minecraft:oak_fence_gate"][0][0]
	trap := registry.PlacementTrapdoors["minecraft:oak_trapdoor"][0][0]
	door := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	w.SetBlock(0, 65, 0, gate)
	w.SetBlock(1, 65, 0, trap)
	w.SetBlock(2, 65, 0, door)
	w.SetBlock(3, 65, 0, world.StoneBlock)
	w.SetBlock(4, 65, 0, world.AirBlock)
	s := &Server{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isFenceGateState(gate)
		_ = isTrapdoorState(trap)
		_ = isDoorState(door)
		_ = isFenceGateState(world.AirBlock)
		s.refreshOpenable(w, world.DimensionOverworld, [3]int{3, 65, 0}, world.StoneBlock)
		s.refreshOpenable(w, world.DimensionOverworld, [3]int{4, 65, 0}, world.AirBlock)
		s.refreshOpenable(w, world.DimensionOverworld, [3]int{0, 65, 0}, gate)
		s.refreshOpenable(w, world.DimensionOverworld, [3]int{1, 65, 0}, trap)
	}
}

func BenchmarkOptR707_TargetBlock(b *testing.B) {
	w := openOptR707World(b)
	t0, _ := targetBlockStateForPower(0)
	t15, _ := targetBlockStateForPower(15)
	w.SetBlock(5, 65, 0, t0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = targetBlockPowerOfState(t0)
		_, _ = targetBlockPowerOfState(t15)
		_, _ = targetBlockPowerOfState(world.AirBlock)
		_, _ = projectileFirstBlockHit(w, 0.5, 65.5, 0.5, 5.2, 65.5, 0.5)
	}
}

func BenchmarkOptR707_DripstoneSupport(b *testing.B) {
	w := openOptR707World(b)
	base := registry.BlockStateIDs[pointedDripstoneBlockName]
	tipDown, _ := pointedDripstoneStateFor(base, pointedDripstoneThicknessTip, true, false)
	w.SetBlock(0, 70, 0, world.StoneBlock)
	w.SetBlock(0, 69, 0, tipDown)
	w.SetBlock(0, 68, 0, world.AirBlock)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = pointedDripstoneCanSurvive(w, 0, 69, 0, tipDown)
		_ = pointedDripstoneThickness(w, 0, 69, 0, true, false)
		_ = pointedDripstoneCanTipGrow(w, 0, 69, 0, tipDown)
		_ = pointedDripstoneFluidEmpty(world.AirBlock)
	}
}

func BenchmarkOptR707_Vines(b *testing.B) {
	vine, _ := vineStateWithMask(vineFaceNorth | vineFaceUp)
	weep, _ := growingVinesStateWithAge(weepingVinesBlockName, 3)
	twist, _ := growingVinesStateWithAge(twistingVinesBlockName, 7)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = vineStateMask(vine)
		_, _ = vineStateWithMask(vineFaceNorth | vineFaceEast)
		_, _ = growingVinesAgeOf(weep, weepingVinesBlockName)
		_, _ = growingVinesStateWithAge(twistingVinesBlockName, 12)
		_, _ = growingVinesAgeOf(twist, twistingVinesBlockName)
		_, _ = vineStateMask(world.AirBlock)
	}
}
