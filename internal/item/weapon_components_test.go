//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"math"
	"testing"

	"gmcs/internal/registry"
)

func TestWeaponDataComponentsRoundTripAndValidation(t *testing.T) {
	spearID, err := registry.ItemID("minecraft:iron_spear")
	if err != nil {
		t.Fatalf("ItemID(iron_spear): %v", err)
	}
	base := Stack{ItemID: spearID, Count: 1}

	// 1. minecraft:attack_range
	ar := AttackRange{
		MinRange:         2.0,
		MaxRange:         4.5,
		MinCreativeRange: 2.0,
		MaxCreativeRange: 4.5,
		HitboxMargin:     0.125,
		MobFactor:        0.5,
	}
	s := base.WithAttackRange(ar)
	gotAR, present, ok := s.AttackRange()
	if !present || !ok || gotAR != ar {
		t.Fatalf("AttackRange = (%+v, %v, %v), want (%+v, true, true)", gotAR, present, ok, ar)
	}
	// Reject out-of-range hitbox_margin (> 1.0) and NaN.
	if bad := base.WithAttackRange(AttackRange{HitboxMargin: 1.5}); len(bad.Components) != 0 {
		t.Fatal("WithAttackRange should reject hitbox_margin > 1")
	}
	if bad := base.WithAttackRange(AttackRange{MaxRange: float32(math.NaN())}); len(bad.Components) != 0 {
		t.Fatal("WithAttackRange should reject NaN")
	}

	// 2. minecraft:kinetic_weapon
	kw := KineticWeapon{
		ContactCooldownTicks: 10,
		DelayTicks:           12,
		DismountConditions:   &KineticWeaponCondition{MaxDurationTicks: 70, MinSpeed: 8.0, MinRelativeSpeed: 0},
		KnockbackConditions:  &KineticWeaponCondition{MaxDurationTicks: 120, MinSpeed: 5.1, MinRelativeSpeed: 0},
		DamageConditions:     &KineticWeaponCondition{MaxDurationTicks: 185, MinSpeed: 0, MinRelativeSpeed: 4.6},
		ForwardMovement:      0.38,
		DamageMultiplier:     0.95,
		Sound:                "minecraft:item.spear.use",
		HitSound:             "minecraft:item.spear.hit",
	}
	s = base.WithKineticWeapon(kw)
	gotKW, present, ok := s.KineticWeapon()
	if !present || !ok {
		t.Fatalf("KineticWeapon = (%+v, %v, %v), want present & ok", gotKW, present, ok)
	}
	if gotKW.ContactCooldownTicks != kw.ContactCooldownTicks ||
		gotKW.DelayTicks != kw.DelayTicks ||
		gotKW.ForwardMovement != kw.ForwardMovement ||
		gotKW.DamageMultiplier != kw.DamageMultiplier ||
		gotKW.Sound != kw.Sound ||
		gotKW.HitSound != kw.HitSound ||
		gotKW.DismountConditions == nil || *gotKW.DismountConditions != *kw.DismountConditions ||
		gotKW.KnockbackConditions == nil || *gotKW.KnockbackConditions != *kw.KnockbackConditions ||
		gotKW.DamageConditions == nil || *gotKW.DamageConditions != *kw.DamageConditions {
		t.Fatalf("KineticWeapon mismatch: got %+v, want %+v", gotKW, kw)
	}
	if bad := base.WithKineticWeapon(KineticWeapon{DelayTicks: -1}); len(bad.Components) != 0 {
		t.Fatal("WithKineticWeapon should reject negative DelayTicks")
	}

	// 3. minecraft:piercing_weapon
	pw := PiercingWeapon{
		DealsKnockback: true,
		Dismounts:      false,
		Sound:          "minecraft:item.spear.attack",
		HitSound:       "minecraft:item.spear.hit",
	}
	s = base.WithPiercingWeapon(pw)
	gotPW, present, ok := s.PiercingWeapon()
	if !present || !ok || gotPW != pw {
		t.Fatalf("PiercingWeapon = (%+v, %v, %v), want (%+v, true, true)", gotPW, present, ok, pw)
	}

	// 4. minecraft:damage_type
	s = base.WithDamageType("minecraft:spear")
	gotDT, present, ok := s.DamageType()
	if !present || !ok || gotDT != "minecraft:spear" {
		t.Fatalf("DamageType = (%q, %v, %v), want (minecraft:spear, true, true)", gotDT, present, ok)
	}
	if bad := base.WithDamageType("minecraft:nonexistent_damage"); len(bad.Components) != 0 {
		t.Fatal("WithDamageType should reject unknown damage type")
	}

	// 5. minecraft:minimum_attack_charge
	s = base.WithMinimumAttackCharge(1.0)
	gotCharge, present, ok := s.MinimumAttackCharge()
	if !present || !ok || gotCharge != 1.0 {
		t.Fatalf("MinimumAttackCharge = (%v, %v, %v), want (1.0, true, true)", gotCharge, present, ok)
	}
	if bad := base.WithMinimumAttackCharge(1.5); len(bad.Components) != 0 {
		t.Fatal("WithMinimumAttackCharge should reject > 1.0")
	}

	// 6. minecraft:swing_animation
	sa := SwingAnimation{Type: SwingAnimationStab, Duration: 19}
	s = base.WithSwingAnimation(sa)
	gotSA, present, ok := s.SwingAnimation()
	if !present || !ok || gotSA != sa {
		t.Fatalf("SwingAnimation = (%+v, %v, %v), want (%+v, true, true)", gotSA, present, ok, sa)
	}
	if bad := base.WithSwingAnimation(SwingAnimation{Type: SwingAnimationStab, Duration: 0}); len(bad.Components) != 0 {
		t.Fatal("WithSwingAnimation should reject non-positive duration")
	}

	// 7. minecraft:use_effects
	ue := UseEffects{CanSprint: false, InteractVibrations: false, SpeedMultiplier: 1.0}
	s = base.WithUseEffects(ue)
	gotUE, present, ok := s.UseEffects()
	if !present || !ok || gotUE != ue {
		t.Fatalf("UseEffects = (%+v, %v, %v), want (%+v, true, true)", gotUE, present, ok, ue)
	}
	if bad := base.WithUseEffects(UseEffects{SpeedMultiplier: 2.0}); len(bad.Components) != 0 {
		t.Fatal("WithUseEffects should reject speed_multiplier > 1.0")
	}
}
