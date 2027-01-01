//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/item"
)

func BenchmarkOptR909_ParticleRegistryLookup(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := simpleParticleRegistryID("minecraft:flame"); !ok {
			b.Fatal("expected flame particle")
		}
	}
}

func BenchmarkOptR909_PlaySoundLevelsAndResolve(b *testing.B) {
	fields := []string{"1.5", "0.9", "0.2"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		vol, pitch, minVol, err := parsePlaySoundLevels(fields)
		if err != nil {
			b.Fatal(err)
		}
		_, _, _, _, _ = resolvePlaySoundForTarget(0, 64, 0, 12, 64, 16, vol, minVol)
		_ = pitch
	}
}

func BenchmarkOptR909_FXBlockSoundGroupCached(b *testing.B) {
	names := []string{
		"minecraft:oak_planks",
		"minecraft:deepslate_bricks",
		"minecraft:grass_block",
		"minecraft:stone",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		name := names[i%len(names)]
		_ = cachedPlaceSoundNameF45(cachedBlockSoundGroupF45(name))
	}
}

func BenchmarkOptR909_FXContainerSoundName(b *testing.B) {
	names := []string{
		"minecraft:chest",
		"minecraft:barrel",
		"minecraft:ender_chest",
		"minecraft:red_shulker_box",
		"minecraft:oxidized_copper_chest",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = fxContainerSoundNameF45(names[i%len(names)], i&1 == 0)
	}
}

func BenchmarkOptR909_DialogInlineNBT(b *testing.B) {
	def := dialogDefinition{
		ID:          "minecraft:quick_actions",
		Type:        dialogTypeNotice,
		Title:       json.RawMessage(`"Server Notice"`),
		AfterAction: "close",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = encodeDialogInlineNBT(def)
	}
}

func BenchmarkOptR909_DialogTemplateSingle(b *testing.B) {
	values := map[string]string{"name": "Steve"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = expandDialogTemplate("say Hello $(name)!", values)
	}
}

func BenchmarkOptR909_ScoreboardDisplayComponent(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = scoreboardDisplayComponent("Top Players")
	}
}

func BenchmarkOptR909_FramePackets(b *testing.B) {
	s := &Server{itemFrameTypeID: 55, glowItemFrameTypeID: 56}
	frame := &frameEntity{
		ID:        100,
		ItemID:    1,
		Item:      item.Stack{ItemID: 1, Count: 1},
		Direction: 3,
		Rotation:  2,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.framePackets(frame)
	}
}

func BenchmarkOptR909_StoredRecipeOverrides(b *testing.B) {
	p := &session{
		recipeOverrides: map[string]bool{
			"minecraft:oak_planks":   true,
			"minecraft:stick":        false,
			"minecraft:crafting_box": true,
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = storedRecipeOverrides(p)
	}
}

func BenchmarkOptR909_CommandTagMatches(b *testing.B) {
	tags := []string{"alpha", "beta", "gamma", "delta"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = commandTagMatches(tags, "!omega")
	}
}
