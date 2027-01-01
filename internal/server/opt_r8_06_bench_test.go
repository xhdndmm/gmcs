package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR806_IsSpearStack(b *testing.B) {
	spearStack, err := item.FromName("minecraft:iron_spear", 1)
	if err != nil {
		b.Fatal(err)
	}
	swordStack, err := item.FromName("minecraft:iron_sword", 1)
	if err != nil {
		b.Fatal(err)
	}
	var count int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if isSpearStack(spearStack) {
			count++
		}
		if isSpearStack(swordStack) {
			count++
		}
	}
	if count == 0 {
		b.Fatal("unexpected zero count")
	}
}

func BenchmarkOptR806_SpearTargetInCone(b *testing.B) {
	var hits int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if spearTargetInCone(0, 65, 0, 0, 0, 1, 0, 65, 3, spearAttackReach) {
			hits++
		}
	}
	if hits == 0 {
		b.Fatal("unexpected zero hits")
	}
}

func BenchmarkOptR806_EndermanHoldableAndCarry(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	var hits int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if endermanHoldableState(dirt) {
			hits++
		}
		if endermanHoldableState(stone) {
			hits++
		}
		if endermanHoldableState(world.AirBlock) {
			hits++
		}
	}
	if hits == 0 {
		b.Fatal("unexpected zero hits")
	}
}

func BenchmarkOptR806_SilverfishCanHide(b *testing.B) {
	s := &Server{}
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	m := &mob{ID: 1, Kind: mobSilverfish, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5}
	// Ensure center chunk is loaded so BlockAtNoLoad actually scans loaded sections.
	_, _ = w.Chunk(0, 0)
	var hits int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s.silverfishCanHide(w, m) {
			hits++
		}
	}
	_ = hits
}

func BenchmarkOptR806_AllayJukeboxPlayingNear(b *testing.B) {
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	s := &Server{
		worlds: map[world.Dimension]*world.World{
			world.DimensionOverworld: w,
		},
	}
	_, _ = w.Chunk(0, 0)
	var hits int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s.jukeboxPlayingNear(world.DimensionOverworld, 0.5, 64, 0.5, mobDanceMusicRadius) {
			hits++
		}
	}
	_ = hits
}

func BenchmarkOptR806_WanderingTraderFindByHexUUID(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 16),
	}
	for i := int32(1); i <= 16; i++ {
		var u [16]byte
		u[15] = byte(i)
		s.mobs[i] = &mob{ID: i, Kind: mobWanderingTrader, UUID: u}
	}
	hexID := "00000000000000000000000000000010"
	var found int32
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		found = s.findMobIDByHexUUID(hexID, mobWanderingTrader)
	}
	if found != 16 {
		b.Fatalf("expected 16, got %d", found)
	}
}

func BenchmarkOptR806_DisplayMetadataPacket(b *testing.B) {
	s := &Server{}
	d := newDisplayEntity(42, [16]byte{1, 2, 3}, world.DimensionOverworld, displayBlock, 0, 64, 0)
	var total int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		total += len(s.displayMetadataPacket(d))
	}
	if total == 0 {
		b.Fatal("unexpected empty packet")
	}
}

func BenchmarkOptR806_DriedGhastStateLookup(b *testing.B) {
	state, ok := driedGhastState("north", 1, true)
	if !ok {
		b.Fatal("dried_ghast state missing")
	}
	stone := registry.BlockStateIDs["minecraft:stone"]
	var hits int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := driedGhastStateOf(state); ok {
			hits++
		}
		if isDriedGhastState(stone) {
			hits++
		}
	}
	if hits == 0 {
		b.Fatal("unexpected zero hits")
	}
}

func BenchmarkOptR806_TickDriedGhastsIdle(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickDriedGhasts(1)
	}
}

func BenchmarkOptR806_TickEyeOfEnders(b *testing.B) {
	s := &Server{
		eyeOfEnders: map[int32]*eyeOfEnderEntity{
			1: {
				ID: 1, Dim: world.DimensionOverworld,
				X: 0, Y: 65, Z: 0,
				TargetX: 12, TargetY: 73, TargetZ: 0,
				Life: 0,
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e := s.eyeOfEnders[1]
		e.X, e.Y, e.Z = 0, 65, 0
		e.VX, e.VY, e.VZ = 0, 0, 0
		e.Life = 0
		s.tickEyeOfEnders(nil)
	}
}

func BenchmarkOptR806_MobEquipmentPacketAndCanPickUp(b *testing.B) {
	m := &mob{ID: 7, Kind: mobZombie}
	spear, _ := item.FromName("minecraft:iron_spear", 1)
	sword, _ := item.FromName("minecraft:iron_sword", 1)
	m.Equipment[protocol.EquipmentMainHand] = sword
	var total int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		total += len(mobEquipmentPacketAlways(m))
		if mobCanPickUpItem(mobZombie, spear) {
			total++
		}
		if mobCanPickUpItem(mobSkeleton, spear) {
			total++
		}
	}
	if total == 0 {
		b.Fatal("unexpected zero")
	}
}

func BenchmarkOptR806_MobVariantsWoolAndDyeMix(b *testing.B) {
	var total int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		total += len(woolItemNameForColor(uint8(i & 15)))
		if _, ok := dyeMixResult(sheepColorBlue, sheepColorRed); ok {
			total++
		}
		if _, ok := dyeMixResult(sheepColorWhite, sheepColorCyan); ok {
			total++
		}
	}
	if total == 0 {
		b.Fatal("unexpected zero")
	}
}
