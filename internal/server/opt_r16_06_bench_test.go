package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1606GameRuleGetBool(b *testing.B) {
	var state gameRuleState
	state.reset()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := state.get("minecraft:mob_griefing"); !ok {
			b.Fatal("expected gamerule to exist")
		}
	}
}

func BenchmarkR1606GameRuleGetInt(b *testing.B) {
	var state gameRuleState
	state.reset()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := state.get("random_tick_speed"); !ok {
			b.Fatal("expected gamerule to exist")
		}
	}
}

func BenchmarkR1606GameRuleRaw(b *testing.B) {
	var state gameRuleState
	state.reset()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		raw := state.raw()
		if len(raw) == 0 {
			b.Fatal("expected non-empty raw gamerules")
		}
	}
}

func BenchmarkR1606AttributeValueDefault(b *testing.B) {
	var sess session
	sess.stateMu.Lock()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = sess.attributeValueLocked(attrMovementSpeed)
	}
	sess.stateMu.Unlock()
}

func BenchmarkR1606AttributeValueWithModifiers(b *testing.B) {
	var sess session
	sess.stateMu.Lock()
	inst := sess.attributeInstanceLocked(attrAttackDamage)
	inst.Modifiers = []attributeModifier{
		{ID: "gmcs:a", Amount: 3, Operation: attributeAdd},
		{ID: "gmcs:b", Amount: 0.25, Operation: attributeMultiplyBase},
		{ID: "gmcs:c", Amount: 0.1, Operation: attributeMultiplyTotal},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = sess.attributeValueLocked(attrAttackDamage)
	}
	sess.stateMu.Unlock()
}

func BenchmarkR1606TickEffectsEmpty(b *testing.B) {
	var sess session
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = sess.tickEffects()
	}
}

func BenchmarkR1606BuildEffectParticleColors(b *testing.B) {
	var effects [mobEffectCount]mobEffectInstance
	effects[registry.MobEffectSpeed] = mobEffectInstance{active: true, visible: true, duration: 200}
	effects[registry.MobEffectRegeneration] = mobEffectInstance{active: true, visible: true, ambient: true, duration: 200}
	effects[registry.MobEffectFireResistance] = mobEffectInstance{active: true, visible: true, duration: 200}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		colors, _ := buildEffectParticleColorsFromArray(&effects)
		if len(colors) != 3 {
			b.Fatalf("expected 3 colors, got %d", len(colors))
		}
	}
}

func BenchmarkR1606EnvironmentInBox(b *testing.B) {
	box := world.Box{MinX: -0.3, MinY: 64, MinZ: -0.3, MaxX: 0.3, MaxY: 65.8, MaxZ: 0.3}
	var w world.World
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = environmentInBox(&w, box)
	}
}
