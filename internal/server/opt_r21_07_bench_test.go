package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"testing"
)

func BenchmarkR2107FishingWaterAndOpenWater(b *testing.B) {
	states := [4]uint16{world.AirBlock, world.StoneBlock, registry.BlockStateIDs["minecraft:water"], registry.BlockStateIDs["minecraft:kelp"]}
	var sink bool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := states[i&3]
		sink = r2107IsFishingWaterFluidState(s) || fishingOpenWaterState(s)
	}
	_ = sink
}

func BenchmarkR2107SculkWaterAndKind(b *testing.B) {
	ids := r2107SculkIDs()
	states := [4]uint16{world.AirBlock, ids.sculkID, ids.waterSourceID, world.StoneBlock}
	var sink sculkBlockKind
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := states[i&3]
		if r2107IsSculkWaterState(s) {
			sink = sculkBlockNone
		} else {
			sink = sculkBlockKindOf(s)
		}
	}
	_ = sink
}

func BenchmarkR2107EndPortalFrameEyeLUT(b *testing.B) {
	lut := r2107EndPortalFrameEyeLUT()
	states := [4]uint16{world.AirBlock, world.StoneBlock, lut.minID, lut.maxID}
	var sink bool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := states[i&3]
		if lut.valid && s >= lut.minID && s <= lut.maxID {
			sink = lut.eye[s-lut.minID]
		} else {
			sink = false
		}
	}
	_ = sink
}

func BenchmarkR2107CropPlantReplaceable(b *testing.B) {
	states := [4]uint16{
		world.AirBlock,
		world.StoneBlock,
		registry.BlockStateIDs["minecraft:short_grass"],
		registry.BlockStateIDs["minecraft:dandelion"],
	}
	var sink bool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = cropPlantReplaceable(states[i&3])
	}
	_ = sink
}

func BenchmarkR2107DispenserCache(b *testing.B) {
	var sink int32
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := r2107DispenserCache()
		sink = c.spectralArrowItemID + c.sheepShearSoundID
	}
	_ = sink
}

func BenchmarkR2107PointedDripstoneStart(b *testing.B) {
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	state := registry.BlockStateIDs["minecraft:pointed_dripstone"]
	var sink bool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = isPointedDripstoneStart(w, 0, 64, 0, state)
	}
	_ = sink
}
