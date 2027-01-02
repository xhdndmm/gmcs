//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var r1607BenchSink int

func BenchmarkR1607ConductorState(b *testing.B) {
	s := &Server{}
	stone := registry.BlockStateIDs["minecraft:stone"]
	glass := registry.BlockStateIDs["minecraft:glass"]
	redstoneBlock := registry.BlockStateIDs["minecraft:redstone_block"]
	states := [4]uint16{world.AirBlock, stone, glass, redstoneBlock}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		if s.conductorState(states[i&3]) {
			sum++
		}
	}
	r1607BenchSink = sum
}

func BenchmarkR1607BlockOwnSignal(b *testing.B) {
	s := &Server{}
	stone := registry.BlockStateIDs["minecraft:stone"]
	redstoneBlock := registry.BlockStateIDs["minecraft:redstone_block"]
	torch, _ := registry.BlockStateWithProps(redstoneTorchName, map[string]string{"lit": "true"})
	states := [4]uint16{world.AirBlock, stone, redstoneBlock, torch}
	pos := [3]int{0, 64, 0}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		sum += s.blockOwnSignal(nil, pos, states[i&3], "north")
	}
	r1607BenchSink = sum
}

func BenchmarkR1607IsDiodeState(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	rep, _ := registry.BlockStateWithProps(repeaterName, map[string]string{
		"delay": "1", "facing": "north", "locked": "false", "powered": "false",
	})
	states := [4]uint16{world.AirBlock, stone, rep, world.AirBlock}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		if isDiodeState(states[i&3]) {
			sum++
		}
	}
	r1607BenchSink = sum
}

func BenchmarkR1607FireIsFuel(b *testing.B) {
	s := &Server{}
	stone := registry.BlockStateIDs["minecraft:stone"]
	planks := registry.BlockStateIDs["minecraft:oak_planks"]
	logs := registry.BlockStateIDs["minecraft:oak_log"]
	states := [4]uint16{world.AirBlock, stone, planks, logs}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		if s.fireIsFuel(states[i&3]) {
			sum++
		}
	}
	r1607BenchSink = sum
}

func BenchmarkR1607DoorAndTrapdoorLookup(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	var doorState, trapState uint16
	for _, t := range registry.PlacementDoors {
		doorState = t[0][0][0]
		break
	}
	for _, t := range registry.PlacementTrapdoors {
		trapState = t[0][0]
		break
	}
	states := [4]uint16{world.AirBlock, stone, doorState, trapState}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		if _, ok := r1607LookupDoor(st); ok {
			sum++
		}
		if _, ok := r1607LookupTrapdoor(st); ok {
			sum++
		}
	}
	r1607BenchSink = sum
}

func BenchmarkR1607UseItemTableLookup(b *testing.B) {
	tbl := r1607UseItemTables()
	bowID, _ := registry.ItemID("minecraft:bow")
	shieldID, _ := registry.ItemID("minecraft:shield")
	pearlID, _ := registry.ItemID("minecraft:ender_pearl")
	stoneID, _ := registry.ItemID("minecraft:stone")
	ids := [4]int32{stoneID, bowID, shieldID, pearlID}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		id := ids[i&3]
		if id >= 0 && int(id) < len(tbl.kinds) {
			sum += int(tbl.kinds[id])
		}
	}
	r1607BenchSink = sum
}

func BenchmarkR1607GoatHornSoundID(b *testing.B) {
	hornID, _ := registry.ItemID("minecraft:goat_horn")
	stack := item.Stack{ItemID: hornID, Count: 1}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		if sid, ok := r1607GoatHornSoundID(stack); ok {
			sum += int(sid)
		}
	}
	r1607BenchSink = sum
}

func BenchmarkR1607CauldronLevelLookup(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	empty := registry.BlockStateIDs["minecraft:cauldron"]
	snow3, _ := snowCauldronState(3)
	water3, _ := cauldronWaterState(3)
	states := [4]uint16{stone, empty, snow3, water3}
	b.ResetTimer()
	sum := 0
	for i := 0; i < b.N; i++ {
		if lvl, ok := powderSnowCauldronLevel(states[i&3]); ok {
			sum += lvl
		}
	}
	r1607BenchSink = sum
}
