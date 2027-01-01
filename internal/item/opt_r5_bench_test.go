package item

import (
	"testing"
)

func BenchmarkInventoryAdd(b *testing.B) {
	b.Run("NewItemEmptySlot", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var inv Inventory
			inv.Set(0, Stack{ItemID: 1, Count: 64})
			inv.Set(1, Stack{ItemID: 2, Count: 64})
			inv.Set(2, Stack{ItemID: 3, Count: 64})
			_, _ = inv.Add(Stack{ItemID: 4, Count: 16})
		}
	})
	b.Run("NewItemIntoFullFront", func(b *testing.B) {
		var base Inventory
		for s := 0; s < 30; s++ {
			base.Set(s, Stack{ItemID: int32(s + 1), Count: 64})
		}
		slots := base.slots
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			inv := Inventory{slots: slots}
			_, _ = inv.Add(Stack{ItemID: 999, Count: 16})
		}
	})
	b.Run("MergeExisting", func(b *testing.B) {
		var base Inventory
		base.Set(15, Stack{ItemID: 10, Count: 32})
		slots := base.slots
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			inv := Inventory{slots: slots}
			_, _ = inv.Add(Stack{ItemID: 10, Count: 16})
		}
	})
}

func BenchmarkWeaponComponents(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}
	ar := AttackRange{
		MinRange: 0.5, MaxRange: 4.5,
		MinCreativeRange: 0.5, MaxCreativeRange: 5.5,
		HitboxMargin: 0.25, MobFactor: 1.0,
	}
	kw := KineticWeapon{
		ContactCooldownTicks: 10,
		DelayTicks:           5,
		DismountConditions:   &KineticWeaponCondition{MaxDurationTicks: 20, MinSpeed: 1.0, MinRelativeSpeed: 2.0},
		KnockbackConditions:  &KineticWeaponCondition{MaxDurationTicks: 40, MinSpeed: 0.5, MinRelativeSpeed: 1.0},
		DamageConditions:     &KineticWeaponCondition{MaxDurationTicks: 60, MinSpeed: 0.2, MinRelativeSpeed: 0.5},
		ForwardMovement:      0.5,
		DamageMultiplier:     1.5,
	}
	pw := PiercingWeapon{DealsKnockback: true, Dismounts: false}
	sa := SwingAnimation{Type: SwingAnimationStab, Duration: 12}
	ue := UseEffects{CanSprint: true, InteractVibrations: true, SpeedMultiplier: 0.8}

	b.Run("WithAttackRange", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = base.WithAttackRange(ar)
		}
	})
	b.Run("WithKineticWeapon", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = base.WithKineticWeapon(kw)
		}
	})
	b.Run("WithPiercingWeapon", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = base.WithPiercingWeapon(pw)
		}
	})
	b.Run("WithDamageType", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = base.WithDamageType("minecraft:generic")
		}
	})
	b.Run("WithMinimumAttackCharge", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = base.WithMinimumAttackCharge(0.5)
		}
	})
	b.Run("WithSwingAnimation", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = base.WithSwingAnimation(sa)
		}
	})
	b.Run("WithUseEffects", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = base.WithUseEffects(ue)
		}
	})
}
