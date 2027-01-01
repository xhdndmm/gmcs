//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR805_FoodConsumeProfile(b *testing.B) {
	kelpID, _ := registry.ItemID("minecraft:dried_kelp")
	fleshID, _ := registry.ItemID("minecraft:rotten_flesh")
	appleID, _ := registry.ItemID("minecraft:apple")
	stoneID, _ := registry.ItemID("minecraft:stone")
	ids := [4]int32{kelpID, fleshID, appleID, stoneID}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		_, ok := foodConsumeProfileFor(ids[i&3])
		sink = sink || ok
	}
	_ = sink
}

func BenchmarkOptR805_UpdateEatingIdle(b *testing.B) {
	s := &session{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.updateEating()
	}
}

func BenchmarkOptR805_EncodeEquipmentPacket(b *testing.B) {
	swordID, _ := registry.ItemID("minecraft:diamond_sword")
	helmID, _ := registry.ItemID("minecraft:diamond_helmet")
	chestID, _ := registry.ItemID("minecraft:diamond_chestplate")
	legsID, _ := registry.ItemID("minecraft:diamond_leggings")
	bootsID, _ := registry.ItemID("minecraft:diamond_boots")
	stacks := [protocol.EquipmentSlotCount]item.Stack{
		protocol.EquipmentMainHand: {ItemID: swordID, Count: 1},
		protocol.EquipmentHead:     {ItemID: helmID, Count: 1},
		protocol.EquipmentChest:    {ItemID: chestID, Count: 1},
		protocol.EquipmentLegs:     {ItemID: legsID, Count: 1},
		protocol.EquipmentFeet:     {ItemID: bootsID, Count: 1},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		pkt := encodeEquipmentPacket(42, &stacks)
		sink += len(pkt)
	}
	_ = sink
}

func BenchmarkOptR805_EquipmentAttributeModifiers(b *testing.B) {
	swordID, _ := registry.ItemID("minecraft:diamond_sword")
	helmID, _ := registry.ItemID("minecraft:diamond_helmet")
	chestID, _ := registry.ItemID("minecraft:diamond_chestplate")
	legsID, _ := registry.ItemID("minecraft:diamond_leggings")
	bootsID, _ := registry.ItemID("minecraft:diamond_boots")
	stacks := [protocol.EquipmentSlotCount]item.Stack{
		protocol.EquipmentMainHand: {ItemID: swordID, Count: 1},
		protocol.EquipmentHead:     {ItemID: helmID, Count: 1},
		protocol.EquipmentChest:    {ItemID: chestID, Count: 1},
		protocol.EquipmentLegs:     {ItemID: legsID, Count: 1},
		protocol.EquipmentFeet:     {ItemID: bootsID, Count: 1},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		mods := equipmentAttributeModifiers(&stacks)
		sink += len(mods)
	}
	_ = sink
}

func BenchmarkOptR805_BroadcastPlayerRemove(b *testing.B) {
	srv := &Server{playerEntitiesEnabled: true}
	p := &session{entityID: 7}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.broadcastPlayerRemoveFrom(p, world.DimensionOverworld)
	}
}

func BenchmarkOptR805_TickSleepNight(b *testing.B) {
	srv := &Server{}
	srv.worldAge.Store(14000)
	p := &session{server: srv, sleeping: true}
	p.joined.Store(true)
	players := []*session{p}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.sleepTicks = 0
		srv.tickSleep(players)
	}
}

func newOptR805BenchServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	srv, err := New(cfg)
	if err != nil {
		b.Fatalf("New server: %v", err)
	}
	w := srv.worldFor(world.DimensionOverworld)
	return srv, w
}

func BenchmarkOptR805_ValidBedSpawn(b *testing.B) {
	srv, w := newOptR805BenchServer(b)
	table := registry.PlacementBeds["minecraft:red_bed"]
	footState := table[0][bedPartFoot]
	headState := table[0][bedPartHead]
	off := stairsFacingOffsets[0]
	w.SetBlock(4, 64, 4, footState)
	w.SetBlock(4+off[0], 64, 4+off[2], headState)
	point := bedSpawnPoint{Dim: world.DimensionOverworld, X: 4.5, Y: 65, Z: 4.5}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = srv.validBedSpawn(point)
	}
	_ = sink
}

func BenchmarkOptR805_TickPotionClouds(b *testing.B) {
	srv := &Server{
		potionClouds: []*potionCloud{
			{dim: world.DimensionOverworld, x: 0, y: 64, z: 0, potionID: 1, radius: 3.0, age: 15, wait: 10, duration: 600},
			{dim: world.DimensionOverworld, x: 5, y: 64, z: 5, potionID: 1, radius: 3.0, age: 25, wait: 10, duration: 600},
		},
	}
	players := []*session{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.potionClouds[0].age = 15
		srv.potionClouds[0].radius = 3.0
		srv.potionClouds[1].age = 25
		srv.potionClouds[1].radius = 3.0
		srv.tickPotionClouds(players)
	}
}

func BenchmarkOptR805_PotionDistanceSqToBox(b *testing.B) {
	box := playerBox(1.0, 64.0, 2.0)
	b.ReportAllocs()
	b.ResetTimer()
	var sink float64
	for i := 0; i < b.N; i++ {
		sink += potionDistanceSqToBox(3.5, 65.0, 4.5, box)
	}
	_ = sink
}

func BenchmarkOptR805_AxolotlBucketEntityData(b *testing.B) {
	id, _ := registry.ItemID(axolotlBucketItemName)
	b.ReportAllocs()
	b.ResetTimer()
	var sink int32
	for i := 0; i < b.N; i++ {
		data := axolotlBucketEntityData(int32(-i))
		stack := item.Stack{ItemID: id, Count: 1}.WithComponent(bucketEntityDataComponentID, data)
		sink += axolotlBucketAge(stack)
	}
	_ = sink
}

func BenchmarkOptR805_PowderSnowCauldronLevel(b *testing.B) {
	full, _ := snowCauldronState(3)
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		lvl, _ := powderSnowCauldronLevel(full)
		sink += lvl
	}
	_ = sink
}

func BenchmarkOptR805_PaintingVariantDimensions(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		w, h, _ := paintingVariantDimensions(int32(i % 20))
		sink += w + h
	}
	_ = sink
}

func BenchmarkOptR805_PaintingSupportState(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	air := world.AirBlock
	states := [2]uint16{stone, air}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = sink || paintingSupportState(states[i&1])
	}
	_ = sink
}

func BenchmarkOptR805_ChoosePaintingVariant(b *testing.B) {
	srv, w := newOptR805BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	for x := 0; x < 8; x++ {
		for y := 62; y < 70; y++ {
			w.SetBlock(x, y, 4, stone)
			w.SetBlock(x, y, 5, world.AirBlock)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int32
	for i := 0; i < b.N; i++ {
		v, _ := srv.choosePaintingVariant(w, 4, 65, 5, 3)
		sink += v
	}
	_ = sink
}
