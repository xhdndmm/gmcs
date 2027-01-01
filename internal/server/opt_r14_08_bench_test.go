//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func BenchmarkR1408RedstoneStateTransitions(b *testing.B) {
	lampOff, ok := registry.BlockStateWithProps(lampName, map[string]string{"lit": "false"})
	if !ok {
		b.Fatal("missing lamp state")
	}
	rep, ok := registry.BlockStateWithProps(repeaterName, map[string]string{"facing": "north", "delay": "1", "locked": "false", "powered": "false"})
	if !ok {
		b.Fatal("missing repeater state")
	}
	comp, ok := registry.BlockStateWithProps(comparatorName, map[string]string{"facing": "north", "mode": "compare", "powered": "false"})
	if !ok {
		b.Fatal("missing comparator state")
	}
	obs, ok := registry.BlockStateWithProps(observerName, map[string]string{"facing": "north", "powered": "false"})
	if !ok {
		b.Fatal("missing observer state")
	}
	lever, ok := registry.BlockStateWithProps(leverName, map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	if !ok {
		b.Fatal("missing lever state")
	}
	btn, ok := registry.BlockStateWithProps(stoneButtonName, map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	if !ok {
		b.Fatal("missing button state")
	}
	r1408InitRedstoneTables()

	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		if n, ok := r1408LampToggleLit(lampOff); ok {
			sink ^= n
		}
		if n, ok := r1408RepeaterTogglePowered(rep); ok {
			sink ^= n
		}
		if n, ok := r1408RepeaterNextDelay(rep); ok {
			sink ^= n
		}
		if n, ok := r1408ComparatorTogglePowered(comp); ok {
			sink ^= n
		}
		if n, ok := r1408ObserverTogglePowered(obs); ok {
			sink ^= n
		}
		if n, ok := r1408LeverPowered(lever); ok {
			sink ^= n
		}
		if n, ok := r1408ButtonTogglePowered(btn); ok {
			sink ^= n
		}
	}
	if sink == 0xFFFF {
		b.Log(sink)
	}
}

func BenchmarkR1408RepeaterDelay(b *testing.B) {
	props := map[string]string{"delay": "3"}
	b.ReportAllocs()
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		sum += repeaterDelay(props)
	}
	if sum < 0 {
		b.Log(sum)
	}
}

func BenchmarkR1408TripwireDisarm(b *testing.B) {
	st, ok := registry.BlockStateWithProps(tripwireName, map[string]string{
		"attached": "false", "disarmed": "false", "east": "false",
		"north": "false", "powered": "false", "south": "false", "west": "false",
	})
	if !ok {
		b.Fatal("missing tripwire state")
	}
	r1408TripwireToggleDisarm(st)
	b.ReportAllocs()
	b.ResetTimer()
	cur := st
	for i := 0; i < b.N; i++ {
		if next, ok := r1408TripwireToggleDisarm(cur); ok {
			cur = next
		}
	}
	if cur == 0 {
		b.Fatal("unexpected zero state")
	}
}

func BenchmarkR1408StrippedLogBlockName(b *testing.B) {
	names := []string{
		"minecraft:oak_log",
		"minecraft:spruce_wood",
		"minecraft:crimson_stem",
		"minecraft:bamboo_block",
		"minecraft:stone",
	}
	strippedLogBlockName(names[0])
	b.ReportAllocs()
	b.ResetTimer()
	hits := 0
	for i := 0; i < b.N; i++ {
		if _, ok := strippedLogBlockName(names[i%len(names)]); ok {
			hits++
		}
	}
	if hits == 0 {
		b.Fatal("no hits")
	}
}

func BenchmarkR1408StripPrivilegedCreativeComponents(b *testing.B) {
	clean := []item.RawComponent{
		{ID: 1, Data: []byte{1}},
		{ID: 2, Data: []byte{2}},
		{ID: 3, Data: []byte{3}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	total := 0
	for i := 0; i < b.N; i++ {
		total += len(stripPrivilegedCreativeComponents(clean))
	}
	if total == 0 {
		b.Fatal("unexpected zero")
	}
}

func BenchmarkR1408WallVariantItem(b *testing.B) {
	names := []string{
		"minecraft:oak_wall_sign",
		"minecraft:oak_wall_hanging_sign",
		"minecraft:white_wall_banner",
		"minecraft:skeleton_wall_skull",
		"minecraft:stone",
	}
	b.ReportAllocs()
	b.ResetTimer()
	total := 0
	for i := 0; i < b.N; i++ {
		total += len(wallVariantItem(names[i%len(names)]))
	}
	if total == 0 {
		b.Fatal("unexpected zero")
	}
}
