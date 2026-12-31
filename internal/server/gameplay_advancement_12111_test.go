//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

func TestVanilla12111UpdatedAdvancements(t *testing.T) {
	s := newHopperTestServer(t)
	if err := s.registerVanilla12111Advancements(); err != nil {
		t.Fatalf("registerVanilla12111Advancements: %v", err)
	}

	// 验证全部 9 个更新进度均成功加载。
	expectedIDs := []string{
		"minecraft:nether/all_effects",
		"minecraft:husbandry/tame_an_animal",
		"minecraft:husbandry/breed_an_animal",
		"minecraft:husbandry/bred_all_animals",
		"minecraft:adventure/kill_a_mob",
		"minecraft:adventure/throw_trident",
		"minecraft:adventure/shoot_arrow",
		"minecraft:adventure/kill_mob_near_sculk_catalyst",
		"minecraft:nether/distract_piglin",
	}
	for _, id := range expectedIDs {
		if _, ok := s.advancementByID(id); !ok {
			t.Fatalf("missing advancement %s", id)
		}
	}

	// 1. Best Friends Forever: 驯服鹦鹉螺触发。
	p1 := newOfflineTestSession(t, s, "AdvTame", 92, nil)
	advancementTriggerTameAnimal(s, p1, "minecraft:nautilus")
	if !s.advancementCompleted(p1, "minecraft:husbandry/tame_an_animal") {
		t.Fatal("Best Friends Forever should complete on taming nautilus")
	}

	// 2. The Parrots and the Bats & Two by Two: 繁殖鹦鹉螺触发。
	p2 := newOfflineTestSession(t, s, "AdvBreed", 93, nil)
	advancementTriggerBredAnimals(s, p2, "minecraft:nautilus", "minecraft:nautilus", "minecraft:nautilus")
	if !s.advancementCompleted(p2, "minecraft:husbandry/breed_an_animal") {
		t.Fatal("The Parrots and the Bats should complete on breeding nautilus")
	}
	advBredAll, _ := s.advancementByID("minecraft:husbandry/bred_all_animals")
	if _, ok := advBredAll.Criteria["minecraft:nautilus"]; !ok {
		t.Fatal("Two by Two missing minecraft:nautilus criterion")
	}

	// 3. Monster Hunter: 击杀 1.21.11 新敌对生物（camel_husk / parched / zombie_horse / zombie_nautilus）。
	for i, mobName := range []string{
		"minecraft:camel_husk",
		"minecraft:parched",
		"minecraft:zombie_horse",
		"minecraft:zombie_nautilus",
	} {
		p := newOfflineTestSession(t, s, "AdvKill"+string(rune('A'+i)), byte(94+i), nil)
		advancementTriggerKillEntity(s, p, mobName)
		if !s.advancementCompleted(p, "minecraft:adventure/kill_a_mob") {
			t.Errorf("Monster Hunter should complete on killing %s", mobName)
		}
	}

	// 4. A Throwaway Joke & Take Aim: 三叉戟与箭矢投射物命中。
	pProj := newOfflineTestSession(t, s, "AdvProj", 98, nil)
	advancementTriggerPlayerHurtEntity(s, pProj, "minecraft:zombie", "minecraft:trident", true)
	if !s.advancementCompleted(pProj, "minecraft:adventure/throw_trident") {
		t.Fatal("A Throwaway Joke should complete on trident projectile hit")
	}
	advancementTriggerPlayerHurtEntity(s, pProj, "minecraft:zombie", "minecraft:arrow", true)
	if !s.advancementCompleted(pProj, "minecraft:adventure/shoot_arrow") {
		t.Fatal("Take Aim should complete on arrow projectile hit")
	}

	// 5. Oh Shiny: 猪灵拾取 1.21.11 金长矛（#piglin_loved）或直接交互金锭。
	pShiny1 := newOfflineTestSession(t, s, "AdvShiny1", 99, nil)
	advancementTriggerThrownItemPickedUpByEntity(s, pShiny1, "minecraft:piglin", false, testStack(t, "minecraft:golden_spear", 1))
	if !s.advancementCompleted(pShiny1, "minecraft:nether/distract_piglin") {
		t.Fatal("Oh Shiny should complete when piglin picks up golden_spear")
	}
	pShiny2 := newOfflineTestSession(t, s, "AdvShiny2", 100, nil)
	advancementTriggerPlayerInteractedWithEntity(s, pShiny2, "minecraft:piglin", false, testStack(t, "minecraft:gold_ingot", 1))
	if !s.advancementCompleted(pShiny2, "minecraft:nether/distract_piglin") {
		t.Fatal("Oh Shiny should complete when player interacts with piglin using gold_ingot")
	}

	// 6. How Did We Get Here?: 必须包含 1.21.11 新增的 minecraft:breath_of_the_nautilus。
	pAll := newOfflineTestSession(t, s, "AdvAllEff", 101, nil)
	allEffAdv, _ := s.advancementByID("minecraft:nether/all_effects")
	// 施加除 breath_of_the_nautilus 外的全部状态效果：不应提前完成。
	for _, effName := range []string{
		"minecraft:absorption", "minecraft:bad_omen", "minecraft:blindness",
		"minecraft:conduit_power", "minecraft:darkness", "minecraft:dolphins_grace",
		"minecraft:fire_resistance", "minecraft:glowing", "minecraft:haste",
		"minecraft:hero_of_the_village", "minecraft:hunger", "minecraft:infested",
		"minecraft:invisibility", "minecraft:jump_boost", "minecraft:levitation",
		"minecraft:mining_fatigue", "minecraft:nausea", "minecraft:night_vision",
		"minecraft:oozing", "minecraft:poison", "minecraft:raid_omen",
		"minecraft:regeneration", "minecraft:resistance", "minecraft:slow_falling",
		"minecraft:slowness", "minecraft:speed", "minecraft:strength",
		"minecraft:trial_omen", "minecraft:water_breathing", "minecraft:weakness",
		"minecraft:weaving", "minecraft:wind_charged", "minecraft:wither",
	} {
		id, ok := registry.StaticEntryID("minecraft:mob_effect", effName)
		if !ok {
			t.Fatalf("missing mob effect %s", effName)
		}
		s.applyPotionEffects(pAll, []registry.PotionEffect{{ID: id, Duration: 200, Amplifier: 0}})
	}
	advancementTriggerEffectsChanged(s, pAll)
	if s.advancementCompleted(pAll, "minecraft:nether/all_effects") {
		t.Fatal("How Did We Get Here? should NOT complete without breath_of_the_nautilus")
	}
	// 补齐 breath_of_the_nautilus 后完成！
	s.applyPotionEffects(pAll, []registry.PotionEffect{{ID: registry.MobEffectBreathOfTheNautilus, Duration: 200, Amplifier: 0}})
	advancementTriggerEffectsChanged(s, pAll)
	if !s.advancementCompleted(pAll, "minecraft:nether/all_effects") {
		t.Fatalf("How Did We Get Here? should complete once breath_of_the_nautilus is also active (criteria=%d)", len(allEffAdv.Criteria))
	}
}
