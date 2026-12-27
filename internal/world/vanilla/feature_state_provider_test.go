//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

func randomStateEqual(left, right *legacyRandom) bool {
	if left.xoroshiro == nil || right.xoroshiro == nil {
		return left.xoroshiro == nil && right.xoroshiro == nil && left.seed == right.seed
	}
	return left.xoroshiro.lo == right.xoroshiro.lo && left.xoroshiro.hi == right.xoroshiro.hi
}

func cloneFeatureRandom(random *legacyRandom) *legacyRandom {
	if random.xoroshiro == nil {
		return &legacyRandom{seed: random.seed}
	}
	return &legacyRandom{xoroshiro: &Xoroshiro{
		lo: random.xoroshiro.lo,
		hi: random.xoroshiro.hi,
	}}
}

func TestSimpleStateProviderDoesNotConsumeRandom(t *testing.T) {
	provider := stateProvider{
		kind:    "minecraft:simple_state_provider",
		entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:dirt"}, weight: 1}},
	}
	random := newFeatureRandom(1234)
	before := cloneFeatureRandom(random)
	if got := provider.sample(random).Name; got != "minecraft:dirt" {
		t.Fatalf("sample=%s, want minecraft:dirt", got)
	}
	if !randomStateEqual(random, before) {
		t.Fatal("simple_state_provider consumed random state")
	}
}

func TestRotatedBlockProviderConsumesAxisRandom(t *testing.T) {
	provider := stateProvider{
		kind: "minecraft:rotated_block_provider",
		entries: []weightedState{{
			state:  SurfaceBlock{Name: "minecraft:hay_block", Properties: map[string]string{"axis": "y"}},
			weight: 1,
		}},
	}
	random := newFeatureRandom(4321)
	expected := cloneFeatureRandom(random)
	wantAxis := "z"
	if expected.nextIntBounded(2) == 0 {
		wantAxis = "x"
	}
	got := provider.sample(random)
	if got.Properties["axis"] != wantAxis {
		t.Fatalf("axis=%s, want %s", got.Properties["axis"], wantAxis)
	}
	if !randomStateEqual(random, expected) {
		t.Fatal("rotated_block_provider random consumption mismatch")
	}
}
