//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"encoding/json"
	"testing"
)

func TestParseRecipeResultComponentsSupported(t *testing.T) {
	raw := json.RawMessage(`{
		"minecraft:suspicious_stew_effects": [{"id": "minecraft:night_vision", "duration": 100}],
		"minecraft:custom_name": {"text": "Royal Blade"},
		"minecraft:damage": 12,
		"minecraft:repair_cost": 3,
		"minecraft:potion_contents": {"potion": "minecraft:healing"},
		"minecraft:dyed_color": {"rgb": 16711680},
		"minecraft:ominous_bottle_amplifier": 2,
		"minecraft:trim": {"material": "minecraft:gold", "pattern": "minecraft:sentry"},
		"minecraft:enchantments": {"levels": {"minecraft:sharpness": 3, "minecraft:unbreaking": 2}}
	}`)
	comp, err := ParseRecipeResultComponents(raw)
	if err != nil {
		t.Fatalf("ParseRecipeResultComponents: %v", err)
	}
	if comp == nil {
		t.Fatal("want non-nil ResultComponents")
	}
	if len(comp.StewEffects) != 1 || comp.StewEffects[0].Duration != 100 {
		t.Fatalf("StewEffects = %+v", comp.StewEffects)
	}
	if comp.CustomName != "Royal Blade" {
		t.Fatalf("CustomName = %q, want Royal Blade", comp.CustomName)
	}
	if !comp.HasDamage || comp.Damage != 12 {
		t.Fatalf("Damage = %d (%v), want 12", comp.Damage, comp.HasDamage)
	}
	if !comp.HasRepairCost || comp.RepairCost != 3 {
		t.Fatalf("RepairCost = %d (%v), want 3", comp.RepairCost, comp.HasRepairCost)
	}
	wantPotion, _ := PotionIDByName("minecraft:healing")
	if comp.PotionID != wantPotion+1 {
		t.Fatalf("PotionID = %d, want %d", comp.PotionID, wantPotion+1)
	}
	if !comp.HasDyedColor || comp.DyedColor != 0xFF0000 {
		t.Fatalf("DyedColor = %#x (%v), want 0xff0000", comp.DyedColor, comp.HasDyedColor)
	}
	if !comp.HasOminousBottleAmplifier || comp.OminousBottleAmplifier != 2 {
		t.Fatalf("OminousBottleAmplifier = %d (%v), want 2", comp.OminousBottleAmplifier, comp.HasOminousBottleAmplifier)
	}
	if comp.TrimMaterial != "minecraft:gold" || comp.TrimPattern != "minecraft:sentry" {
		t.Fatalf("Trim = %s/%s", comp.TrimMaterial, comp.TrimPattern)
	}
	if len(comp.Enchantments) != 2 || comp.Enchantments[0].ID >= comp.Enchantments[1].ID {
		t.Fatalf("Enchantments should be sorted by ID: %+v", comp.Enchantments)
	}
}

func TestParseRecipeResultComponentsShorthandForms(t *testing.T) {
	raw := json.RawMessage(`{
		"minecraft:custom_name": "Plain Name",
		"minecraft:potion_contents": "minecraft:swiftness",
		"minecraft:dyed_color": 255,
		"minecraft:enchantments": {"minecraft:mending": 1}
	}`)
	comp, err := ParseRecipeResultComponents(raw)
	if err != nil {
		t.Fatalf("ParseRecipeResultComponents shorthand: %v", err)
	}
	if comp.CustomName != "Plain Name" || comp.DyedColor != 255 || len(comp.Enchantments) != 1 || comp.PotionID == 0 {
		t.Fatalf("unexpected shorthand parse: %+v", comp)
	}

	if empty, err := ParseRecipeResultComponents(json.RawMessage(`{}`)); err != nil || empty != nil {
		t.Fatalf("empty components: got (%+v, %v), want (nil, nil)", empty, err)
	}
}

func TestParseRecipeResultComponentsRejectsUnsupportedAndInvalid(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"unsupported_component", `{"minecraft:attribute_modifiers": []}`},
		{"unknown_component", `{"minecraft:does_not_exist": 1}`},
		{"negative_damage", `{"minecraft:damage": -1}`},
		{"negative_repair_cost", `{"minecraft:repair_cost": -2}`},
		{"unknown_potion", `{"minecraft:potion_contents": "minecraft:no_such_potion"}`},
		{"ominous_out_of_range", `{"minecraft:ominous_bottle_amplifier": 5}`},
		{"unknown_trim_material", `{"minecraft:trim": {"material": "minecraft:dirt", "pattern": "minecraft:sentry"}}`},
		{"unknown_enchantment", `{"minecraft:enchantments": {"minecraft:not_an_enchant": 1}}`},
		{"zero_enchantment_level", `{"minecraft:enchantments": {"minecraft:sharpness": 0}}`},
		{"negative_stew_duration", `{"minecraft:suspicious_stew_effects": [{"id": "minecraft:poison", "duration": -5}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseRecipeResultComponents(json.RawMessage(tc.raw)); err == nil {
				t.Fatalf("case %s: expected error, got nil", tc.name)
			}
		})
	}
}
