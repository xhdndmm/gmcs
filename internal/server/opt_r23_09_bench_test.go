//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"path/filepath"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR2309BenchServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	dir := filepath.Join(b.TempDir(), "world")
	w, err := world.Open(dir, world.FlatGenerator{})
	if err != nil {
		b.Fatalf("world.Open: %v", err)
	}
	b.Cleanup(func() { _ = w.Close() })
	s := &Server{
		worlds:        map[world.Dimension]*world.World{world.DimensionOverworld: w},
		hoppers:       make(map[containerKey]*hopperState),
		containers:    make(map[containerKey]*containerState),
		containerDefs: make(map[string]*containerDef),
		items:         make(map[int32]*itemEntity),
		vehicles:      make(map[int32]*vehicle),
		mobs:          make(map[int32]*mob),
		itemsEnabled:  true,
	}
	s.resolveContainerDefs()
	s.resolveHopperRegistryIDs()
	return s, w
}

func BenchmarkR2309BestNeighborSignal(b *testing.B) {
	s, w := newR2309BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	wire, ok := registry.BlockStateWithProps(wireName, map[string]string{
		"north": "side", "south": "side", "west": "none", "east": "none", "power": "7",
	})
	if !ok {
		wire = stone
	}
	w.SetBlock(0, 64, 0, stone)
	w.SetBlock(1, 64, 0, stone)
	w.SetBlock(-1, 64, 0, wire)
	w.SetBlock(0, 64, 1, stone)
	w.SetBlock(0, 64, -1, stone)
	w.SetBlock(0, 65, 0, world.AirBlock)
	w.SetBlock(0, 63, 0, stone)

	pos := [3]int{0, 64, 0}
	b.ReportAllocs()
	b.ResetTimer()
	sink := 0
	for i := 0; i < b.N; i++ {
		sink += s.bestNeighborSignal(w, pos)
	}
	if sink < 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2309ControlInputSignal(b *testing.B) {
	s, w := newR2309BenchServer(b)
	wire, ok := registry.BlockStateWithProps(wireName, map[string]string{
		"north": "side", "south": "side", "west": "none", "east": "none", "power": "9",
	})
	if !ok {
		b.Fatal("missing wire state")
	}
	rep, ok := registry.BlockStateWithProps(repeaterName, map[string]string{
		"facing": "north", "delay": "1", "locked": "false", "powered": "true",
	})
	if !ok {
		b.Fatal("missing repeater state")
	}
	w.SetBlock(0, 64, 0, wire)
	w.SetBlock(1, 64, 0, rep)

	b.ReportAllocs()
	b.ResetTimer()
	sink := 0
	for i := 0; i < b.N; i++ {
		sink += s.controlInputSignal(w, [3]int{0, 64, 0}, "north", false)
		sink += s.controlInputSignal(w, [3]int{1, 64, 0}, "north", true)
	}
	if sink < 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2309CauldronBeehiveAnalog(b *testing.B) {
	waterCauldron, _ := registry.BlockStateWithProps("minecraft:water_cauldron", map[string]string{"level": "2"})
	beehive, _ := registry.BlockStateWithProps(beehiveBlockName, map[string]string{"facing": "north", "honey_level": "4"})
	stone := registry.BlockStateIDs["minecraft:stone"]
	b.ReportAllocs()
	b.ResetTimer()
	sink := 0
	for i := 0; i < b.N; i++ {
		if v, ok := cauldronAnalogSignal(waterCauldron); ok {
			sink += v
		}
		if v, ok := cauldronAnalogSignal(stone); ok {
			sink += v
		}
		if v, ok := beehiveAnalogSignal(beehive); ok {
			sink += v
		}
		if v, ok := beehiveAnalogSignal(stone); ok {
			sink += v
		}
	}
	if sink < 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2309HopperSuctionBlocked(b *testing.B) {
	s, w := newR2309BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	beehive := registry.BlockStateIDs[beehiveBlockName]
	w.SetBlock(0, 65, 0, stone)
	w.SetBlock(1, 65, 0, world.AirBlock)
	w.SetBlock(2, 65, 0, beehive)
	b.ReportAllocs()
	b.ResetTimer()
	sink := 0
	for i := 0; i < b.N; i++ {
		if s.hopperSuctionBlocked(w, [3]int{0, 65, 0}) {
			sink++
		}
		if s.hopperSuctionBlocked(w, [3]int{1, 65, 0}) {
			sink++
		}
		if s.hopperSuctionBlocked(w, [3]int{2, 65, 0}) {
			sink++
		}
	}
	if sink < 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2309HopperTickIdle(b *testing.B) {
	s, w := newR2309BenchServer(b)
	hopper, ok := registry.BlockStateWithProps(hopperBlockName, map[string]string{
		"facing": "down", "enabled": "true",
	})
	if !ok {
		b.Fatal("missing hopper state")
	}
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 64, 0, hopper)
	w.SetBlock(0, 63, 0, stone)
	w.SetBlock(0, 65, 0, stone)
	st := s.registerHopper(world.DimensionOverworld, 0, 64, 0)
	if st == nil {
		b.Fatal("registerHopper nil")
	}
	cobble, err := registry.ItemID("minecraft:cobblestone")
	if err != nil {
		b.Fatal(err)
	}
	st.slots[0] = item.Stack{ItemID: cobble, Count: 1}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.tickHopper(st)
	}
}

func BenchmarkR2309AcquireTransferTargetNonContainer(b *testing.B) {
	s, w := newR2309BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 64, 0, stone)
	w.SetBlock(1, 64, 0, world.AirBlock)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if t := s.acquireTransferTarget(world.DimensionOverworld, [3]int{0, 64, 0}); t != nil {
			t.close()
		}
		if t := s.acquireTransferTarget(world.DimensionOverworld, [3]int{1, 64, 0}); t != nil {
			t.close()
		}
	}
}

func BenchmarkR2309CraftingResultMatch(b *testing.B) {
	logID, err := registry.ItemID("minecraft:oak_log")
	if err != nil {
		b.Fatal(err)
	}
	cobbleID, err := registry.ItemID("minecraft:cobblestone")
	if err != nil {
		b.Fatal(err)
	}
	grid2 := []item.Stack{
		{ItemID: logID, Count: 1}, {},
		{}, {},
	}
	grid3 := []item.Stack{
		{ItemID: cobbleID, Count: 1}, {ItemID: cobbleID, Count: 1}, {},
		{}, {}, {},
		{}, {}, {},
	}
	b.ReportAllocs()
	b.ResetTimer()
	sink := int32(0)
	for i := 0; i < b.N; i++ {
		sink += craftingResultOfGrid(grid2, 2).ItemID
		sink += craftingResultOfGrid(grid3, 3).ItemID
	}
	if sink < 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2309DispenserBehaviorDefault(b *testing.B) {
	s, w := newR2309BenchServer(b)
	cobbleID, err := registry.ItemID("minecraft:cobblestone")
	if err != nil {
		b.Fatal(err)
	}
	s.itemsEnabled = false // avoid unbounded entity map growth in tight loop
	stack := item.Stack{ItemID: cobbleID, Count: 64}
	pos := [3]int{0, 64, 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.dispenserBehavior(w, world.DimensionOverworld, pos, "north", stack)
	}
}
