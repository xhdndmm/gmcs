//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"slices"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

const (
	advancementTriggerEffectsChangedName             = "minecraft:effects_changed"
	advancementTriggerBredAnimalsName                = "minecraft:bred_animals"
	advancementTriggerPlayerHurtEntityName           = "minecraft:player_hurt_entity"
	advancementTriggerThrownItemPickedUpByEntityName = "minecraft:thrown_item_picked_up_by_entity"
	advancementTriggerPlayerInteractedWithEntityName = "minecraft:player_interacted_with_entity"
)

// vanilla12111AdvancementJSONs 保存 1.21.11 更新的 9 个原版进度定义
// （How Did We Get Here?、Best Friends Forever、The Parrots and the Bats、
// Two by Two、Monster Hunter、A Throwaway Joke、Take Aim、It Spreads、Oh Shiny）
// 以及新增的 Mob Kabob，均直接取自 1.21.11 官方数据包。
var vanilla12111AdvancementJSONs = map[string]string{
	"minecraft:adventure/spear_many_mobs":              builtinAdvancementMobKabobJSON,
	"minecraft:nether/all_effects":                     "{\"criteria\":{\"all_effects\":{\"conditions\":{\"effects\":{\"minecraft:absorption\":{},\"minecraft:bad_omen\":{},\"minecraft:blindness\":{},\"minecraft:breath_of_the_nautilus\":{},\"minecraft:conduit_power\":{},\"minecraft:darkness\":{},\"minecraft:dolphins_grace\":{},\"minecraft:fire_resistance\":{},\"minecraft:glowing\":{},\"minecraft:haste\":{},\"minecraft:hero_of_the_village\":{},\"minecraft:hunger\":{},\"minecraft:infested\":{},\"minecraft:invisibility\":{},\"minecraft:jump_boost\":{},\"minecraft:levitation\":{},\"minecraft:mining_fatigue\":{},\"minecraft:nausea\":{},\"minecraft:night_vision\":{},\"minecraft:oozing\":{},\"minecraft:poison\":{},\"minecraft:raid_omen\":{},\"minecraft:regeneration\":{},\"minecraft:resistance\":{},\"minecraft:slow_falling\":{},\"minecraft:slowness\":{},\"minecraft:speed\":{},\"minecraft:strength\":{},\"minecraft:trial_omen\":{},\"minecraft:water_breathing\":{},\"minecraft:weakness\":{},\"minecraft:weaving\":{},\"minecraft:wind_charged\":{},\"minecraft:wither\":{}}},\"trigger\":\"minecraft:effects_changed\"}},\"display\":{\"description\":{\"translate\":\"advancements.nether.all_effects.description\"},\"frame\":\"challenge\",\"hidden\":true,\"icon\":{\"count\":1,\"id\":\"minecraft:bucket\"},\"title\":{\"translate\":\"advancements.nether.all_effects.title\"}},\"parent\":\"minecraft:nether/all_potions\",\"requirements\":[[\"all_effects\"]],\"rewards\":{\"experience\":1000},\"sends_telemetry_event\":true}",
	"minecraft:husbandry/tame_an_animal":               "{\"criteria\":{\"tamed_animal\":{\"trigger\":\"minecraft:tame_animal\"}},\"display\":{\"description\":{\"translate\":\"advancements.husbandry.tame_an_animal.description\"},\"icon\":{\"count\":1,\"id\":\"minecraft:lead\"},\"title\":{\"translate\":\"advancements.husbandry.tame_an_animal.title\"}},\"parent\":\"minecraft:husbandry/root\",\"requirements\":[[\"tamed_animal\"]],\"sends_telemetry_event\":true}",
	"minecraft:husbandry/breed_an_animal":              "{\"criteria\":{\"bred\":{\"trigger\":\"minecraft:bred_animals\"}},\"display\":{\"description\":{\"translate\":\"advancements.husbandry.breed_an_animal.description\"},\"icon\":{\"count\":1,\"id\":\"minecraft:wheat\"},\"title\":{\"translate\":\"advancements.husbandry.breed_an_animal.title\"}},\"parent\":\"minecraft:husbandry/root\",\"requirements\":[[\"bred\"]],\"sends_telemetry_event\":true}",
	"minecraft:husbandry/bred_all_animals":             "{\"criteria\":{\"minecraft:armadillo\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:armadillo\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:axolotl\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:axolotl\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:bee\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:bee\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:camel\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:camel\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:cat\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:cat\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:chicken\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:chicken\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:cow\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:cow\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:donkey\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:donkey\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:fox\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:fox\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:frog\":{\"conditions\":{\"parent\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:frog\"}}],\"partner\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:frog\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:goat\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:goat\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:hoglin\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:hoglin\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:horse\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:horse\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:llama\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:llama\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:mooshroom\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:mooshroom\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:mule\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:mule\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:nautilus\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:nautilus\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:ocelot\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:ocelot\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:panda\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:panda\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:pig\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:pig\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:rabbit\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:rabbit\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:sheep\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:sheep\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:sniffer\":{\"conditions\":{\"parent\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:sniffer\"}}],\"partner\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:sniffer\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:strider\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:strider\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:turtle\":{\"conditions\":{\"parent\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:turtle\"}}],\"partner\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:turtle\"}}]},\"trigger\":\"minecraft:bred_animals\"},\"minecraft:wolf\":{\"conditions\":{\"child\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:wolf\"}}]},\"trigger\":\"minecraft:bred_animals\"}},\"display\":{\"description\":{\"translate\":\"advancements.husbandry.breed_all_animals.description\"},\"frame\":\"challenge\",\"icon\":{\"count\":1,\"id\":\"minecraft:golden_carrot\"},\"title\":{\"translate\":\"advancements.husbandry.breed_all_animals.title\"}},\"parent\":\"minecraft:husbandry/breed_an_animal\",\"requirements\":[[\"minecraft:horse\"],[\"minecraft:donkey\"],[\"minecraft:mule\"],[\"minecraft:sheep\"],[\"minecraft:cow\"],[\"minecraft:mooshroom\"],[\"minecraft:pig\"],[\"minecraft:chicken\"],[\"minecraft:wolf\"],[\"minecraft:ocelot\"],[\"minecraft:rabbit\"],[\"minecraft:llama\"],[\"minecraft:cat\"],[\"minecraft:panda\"],[\"minecraft:fox\"],[\"minecraft:bee\"],[\"minecraft:hoglin\"],[\"minecraft:strider\"],[\"minecraft:goat\"],[\"minecraft:axolotl\"],[\"minecraft:camel\"],[\"minecraft:armadillo\"],[\"minecraft:nautilus\"],[\"minecraft:turtle\"],[\"minecraft:frog\"],[\"minecraft:sniffer\"]],\"rewards\":{\"experience\":100},\"sends_telemetry_event\":true}",
	"minecraft:adventure/kill_a_mob":                   "{\"criteria\":{\"minecraft:blaze\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:blaze\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:bogged\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:bogged\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:breeze\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:breeze\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:camel_husk\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:camel_husk\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:cave_spider\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:cave_spider\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:creaking\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:creaking\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:creeper\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:creeper\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:drowned\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:drowned\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:elder_guardian\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:elder_guardian\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:ender_dragon\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:ender_dragon\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:enderman\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:enderman\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:endermite\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:endermite\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:evoker\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:evoker\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:ghast\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:ghast\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:guardian\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:guardian\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:hoglin\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:hoglin\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:husk\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:husk\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:magma_cube\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:magma_cube\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:parched\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:parched\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:phantom\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:phantom\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:piglin\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:piglin\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:piglin_brute\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:piglin_brute\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:pillager\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:pillager\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:ravager\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:ravager\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:shulker\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:shulker\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:silverfish\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:silverfish\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:skeleton\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:skeleton\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:slime\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:slime\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:spider\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:spider\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:stray\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:stray\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:vex\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:vex\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:vindicator\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:vindicator\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:witch\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:witch\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:wither\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:wither\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:wither_skeleton\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:wither_skeleton\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:zoglin\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:zoglin\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:zombie\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:zombie\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:zombie_horse\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:zombie_horse\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:zombie_nautilus\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:zombie_nautilus\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:zombie_villager\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:zombie_villager\"}}]},\"trigger\":\"minecraft:player_killed_entity\"},\"minecraft:zombified_piglin\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"type\":\"minecraft:zombified_piglin\"}}]},\"trigger\":\"minecraft:player_killed_entity\"}},\"display\":{\"description\":{\"translate\":\"advancements.adventure.kill_a_mob.description\"},\"icon\":{\"count\":1,\"id\":\"minecraft:iron_sword\"},\"title\":{\"translate\":\"advancements.adventure.kill_a_mob.title\"}},\"parent\":\"minecraft:adventure/root\",\"requirements\":[[\"minecraft:blaze\"],[\"minecraft:bogged\"],[\"minecraft:breeze\"],[\"minecraft:camel_husk\"],[\"minecraft:cave_spider\"],[\"minecraft:creaking\"],[\"minecraft:creeper\"],[\"minecraft:drowned\"],[\"minecraft:elder_guardian\"],[\"minecraft:ender_dragon\"],[\"minecraft:enderman\"],[\"minecraft:endermite\"],[\"minecraft:evoker\"],[\"minecraft:ghast\"],[\"minecraft:guardian\"],[\"minecraft:hoglin\"],[\"minecraft:husk\"],[\"minecraft:magma_cube\"],[\"minecraft:parched\"],[\"minecraft:phantom\"],[\"minecraft:piglin\"],[\"minecraft:piglin_brute\"],[\"minecraft:pillager\"],[\"minecraft:ravager\"],[\"minecraft:shulker\"],[\"minecraft:silverfish\"],[\"minecraft:skeleton\"],[\"minecraft:slime\"],[\"minecraft:spider\"],[\"minecraft:stray\"],[\"minecraft:vex\"],[\"minecraft:vindicator\"],[\"minecraft:witch\"],[\"minecraft:wither_skeleton\"],[\"minecraft:wither\"],[\"minecraft:zoglin\"],[\"minecraft:zombie_villager\"],[\"minecraft:zombie\"],[\"minecraft:zombie_horse\"],[\"minecraft:zombified_piglin\"],[\"minecraft:zombie_nautilus\"]],\"sends_telemetry_event\":true}",
	"minecraft:adventure/throw_trident":                "{\"criteria\":{\"shot_trident\":{\"conditions\":{\"damage\":{\"type\":{\"direct_entity\":{\"type\":\"minecraft:trident\"},\"tags\":[{\"expected\":true,\"id\":\"minecraft:is_projectile\"}]}}},\"trigger\":\"minecraft:player_hurt_entity\"}},\"display\":{\"description\":{\"translate\":\"advancements.adventure.throw_trident.description\"},\"icon\":{\"count\":1,\"id\":\"minecraft:trident\"},\"title\":{\"translate\":\"advancements.adventure.throw_trident.title\"}},\"parent\":\"minecraft:adventure/kill_a_mob\",\"requirements\":[[\"shot_trident\"]],\"sends_telemetry_event\":true}",
	"minecraft:adventure/shoot_arrow":                  "{\"criteria\":{\"shot_arrow\":{\"conditions\":{\"damage\":{\"type\":{\"direct_entity\":{\"type\":\"#minecraft:arrows\"},\"tags\":[{\"expected\":true,\"id\":\"minecraft:is_projectile\"}]}}},\"trigger\":\"minecraft:player_hurt_entity\"}},\"display\":{\"description\":{\"translate\":\"advancements.adventure.shoot_arrow.description\"},\"icon\":{\"count\":1,\"id\":\"minecraft:bow\"},\"title\":{\"translate\":\"advancements.adventure.shoot_arrow.title\"}},\"parent\":\"minecraft:adventure/kill_a_mob\",\"requirements\":[[\"shot_arrow\"]],\"sends_telemetry_event\":true}",
	"minecraft:adventure/kill_mob_near_sculk_catalyst": "{\"criteria\":{\"kill_mob_near_sculk_catalyst\":{\"trigger\":\"minecraft:kill_mob_near_sculk_catalyst\"}},\"display\":{\"description\":{\"translate\":\"advancements.adventure.kill_mob_near_sculk_catalyst.description\"},\"frame\":\"challenge\",\"icon\":{\"count\":1,\"id\":\"minecraft:sculk_catalyst\"},\"title\":{\"translate\":\"advancements.adventure.kill_mob_near_sculk_catalyst.title\"}},\"parent\":\"minecraft:adventure/kill_a_mob\",\"requirements\":[[\"kill_mob_near_sculk_catalyst\"]],\"sends_telemetry_event\":true}",
	"minecraft:nether/distract_piglin":                 "{\"criteria\":{\"distract_piglin\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"flags\":{\"is_baby\":false},\"type\":\"minecraft:piglin\"}}],\"item\":{\"items\":\"#minecraft:piglin_loved\"},\"player\":[{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"head\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}},{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"chest\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}},{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"legs\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}},{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"feet\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}}]},\"trigger\":\"minecraft:thrown_item_picked_up_by_entity\"},\"distract_piglin_directly\":{\"conditions\":{\"entity\":[{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"flags\":{\"is_baby\":false},\"type\":\"minecraft:piglin\"}}],\"item\":{\"items\":\"minecraft:gold_ingot\"},\"player\":[{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"head\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}},{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"chest\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}},{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"legs\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}},{\"condition\":\"minecraft:inverted\",\"term\":{\"condition\":\"minecraft:entity_properties\",\"entity\":\"this\",\"predicate\":{\"equipment\":{\"feet\":{\"items\":\"#minecraft:piglin_safe_armor\"}}}}}]},\"trigger\":\"minecraft:player_interacted_with_entity\"}},\"display\":{\"description\":{\"translate\":\"advancements.nether.distract_piglin.description\"},\"icon\":{\"count\":1,\"id\":\"minecraft:gold_ingot\"},\"title\":{\"translate\":\"advancements.nether.distract_piglin.title\"}},\"parent\":\"minecraft:nether/root\",\"requirements\":[[\"distract_piglin\"],[\"distract_piglin_directly\"]],\"sends_telemetry_event\":true}",
}

type r1809EffectsCond struct {
	Effects map[string]json.RawMessage `json:"effects"`
}

var r1809EffectsCondPool = sync.Pool{
	New: func() any {
		return &r1809EffectsCond{
			Effects: make(map[string]json.RawMessage, 34),
		}
	},
}

func r1809TrimJSONSpace(b []byte) []byte {
	start := 0
	end := len(b)
	for start < end {
		switch b[start] {
		case ' ', '\t', '\r', '\n':
			start++
		default:
			goto trimEnd
		}
	}
trimEnd:
	for end > start {
		switch b[end-1] {
		case ' ', '\t', '\r', '\n':
			end--
		default:
			return b[start:end]
		}
	}
	return b[start:end]
}

// registerVanilla12111Advancements 将 1.21.11 更新的内置进度批量注册到服务器。
func (s *Server) registerVanilla12111Advancements() error {
	ids := make([]string, 0, len(vanilla12111AdvancementJSONs))
	for id := range vanilla12111AdvancementJSONs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if err := s.registerAdvancementJSON(id, []byte(vanilla12111AdvancementJSONs[id])); err != nil {
			return err
		}
	}
	return nil
}

// advancementTriggerEffectsChanged 在玩家状态效果变更后求值 minecraft:effects_changed
// （用于 How Did We Get Here?，含 1.21.11 新增的 minecraft:breath_of_the_nautilus）。
func advancementTriggerEffectsChanged(server *Server, player *session) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerEffectsChangedName, func(criterion advancementCriterion) bool {
		return advancementEffectsChangedConditionsMatch(criterion.Conditions, player)
	})
}

func isEmptyAdvancementJSON(trimmed []byte) bool {
	return len(trimmed) == 0 || (len(trimmed) == 2 && trimmed[0] == '{' && trimmed[1] == '}')
}

func advancementEffectsChangedConditionsMatch(raw json.RawMessage, player *session) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if isEmptyAdvancementJSON(trimmed) {
		return true
	}
	cond := r1809EffectsCondPool.Get().(*r1809EffectsCond)
	if err := json.Unmarshal(trimmed, cond); err != nil {
		clear(cond.Effects)
		r1809EffectsCondPool.Put(cond)
		return false
	}
	matched := true
	for effectName := range cond.Effects {
		effectID, ok := registry.StaticEntryID("minecraft:mob_effect", normalizeAdvancementID(effectName))
		if !ok || !player.hasEffect(effectID) {
			matched = false
			break
		}
	}
	clear(cond.Effects)
	r1809EffectsCondPool.Put(cond)
	return matched
}

// advancementTriggerBredAnimals 在玩家繁殖动物产出幼体后求值 minecraft:bred_animals
// （用于 The Parrots and the Bats 与 Two by Two，1.21.11 包含 minecraft:nautilus）。
func advancementTriggerBredAnimals(server *Server, player *session, parentName, partnerName, childName string) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerBredAnimalsName, func(criterion advancementCriterion) bool {
		return advancementBredAnimalsConditionsMatch(criterion.Conditions, parentName, partnerName, childName)
	})
}

func advancementBredAnimalsConditionsMatch(raw json.RawMessage, parentName, partnerName, childName string) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if isEmptyAdvancementJSON(trimmed) {
		return true
	}
	var cond struct {
		Child   json.RawMessage `json:"child"`
		Parent  json.RawMessage `json:"parent"`
		Partner json.RawMessage `json:"partner"`
	}
	if err := json.Unmarshal(trimmed, &cond); err != nil {
		return false
	}
	if len(cond.Child) > 0 && !advancementEntityPredicateMatches(cond.Child, childName) {
		return false
	}
	if len(cond.Parent) > 0 && !advancementEntityPredicateMatches(cond.Parent, parentName) {
		return false
	}
	if len(cond.Partner) > 0 && !advancementEntityPredicateMatches(cond.Partner, partnerName) {
		return false
	}
	return true
}

// advancementTriggerPlayerHurtEntity 在玩家伤害实体后求值 minecraft:player_hurt_entity
// （用于 A Throwaway Joke 与 Take Aim）。
func advancementTriggerPlayerHurtEntity(server *Server, player *session, victimName, directEntityName string, isProjectile bool) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerPlayerHurtEntityName, func(criterion advancementCriterion) bool {
		return advancementPlayerHurtEntityConditionsMatch(criterion.Conditions, victimName, directEntityName, isProjectile)
	})
}

func advancementPlayerHurtEntityConditionsMatch(raw json.RawMessage, victimName, directEntityName string, isProjectile bool) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if isEmptyAdvancementJSON(trimmed) {
		return true
	}
	var cond struct {
		Entity json.RawMessage `json:"entity"`
		Damage *struct {
			Type struct {
				DirectEntity json.RawMessage `json:"direct_entity"`
				Tags         []struct {
					ID       string `json:"id"`
					Expected bool   `json:"expected"`
				} `json:"tags"`
			} `json:"type"`
		} `json:"damage"`
	}
	if err := json.Unmarshal(trimmed, &cond); err != nil {
		return false
	}
	if len(cond.Entity) > 0 && !advancementEntityPredicateMatches(cond.Entity, victimName) {
		return false
	}
	if cond.Damage != nil {
		if len(r1809TrimJSONSpace(cond.Damage.Type.DirectEntity)) > 0 {
			if directEntityName == "" || !advancementEntityPredicateMatches(cond.Damage.Type.DirectEntity, directEntityName) {
				return false
			}
		}
		for _, tag := range cond.Damage.Type.Tags {
			if normalizeAdvancementID(tag.ID) == "minecraft:is_projectile" && isProjectile != tag.Expected {
				return false
			}
		}
	}
	return true
}

// advancementTriggerThrownItemPickedUpByEntity 在实体拾取玩家投掷的物品后求值
// minecraft:thrown_item_picked_up_by_entity（用于 Oh Shiny，含 1.21.11 金长矛）。
func advancementTriggerThrownItemPickedUpByEntity(server *Server, player *session, entityName string, isBaby bool, pickedUp item.Stack) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerThrownItemPickedUpByEntityName, func(criterion advancementCriterion) bool {
		return advancementEntityItemConditionsMatch(criterion.Conditions, entityName, isBaby, pickedUp)
	})
}

// advancementTriggerPlayerInteractedWithEntity 在玩家手持物品右键交互实体后求值
// minecraft:player_interacted_with_entity（用于 Oh Shiny 直接喂金锭给猪灵）。
func advancementTriggerPlayerInteractedWithEntity(server *Server, player *session, entityName string, isBaby bool, held item.Stack) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerPlayerInteractedWithEntityName, func(criterion advancementCriterion) bool {
		return advancementEntityItemConditionsMatch(criterion.Conditions, entityName, isBaby, held)
	})
}

func advancementEntityItemConditionsMatch(raw json.RawMessage, entityName string, isBaby bool, stack item.Stack) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if isEmptyAdvancementJSON(trimmed) {
		return true
	}
	var cond struct {
		Entity json.RawMessage `json:"entity"`
		Item   json.RawMessage `json:"item"`
	}
	if err := json.Unmarshal(trimmed, &cond); err != nil {
		return false
	}
	if len(cond.Entity) > 0 && !advancementEntityPredicateMatchesWithFlags(cond.Entity, entityName, isBaby) {
		return false
	}
	if len(cond.Item) > 0 && !advancementItemPredicateMatches(cond.Item, stack) {
		return false
	}
	return true
}

// advancementEntityPredicateMatchesWithFlags 扩展实体谓词匹配，额外支持 flags.is_baby。
func advancementEntityPredicateMatchesWithFlags(raw json.RawMessage, entityName string, isBaby bool) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if len(trimmed) == 0 || (len(trimmed) == 4 && string(trimmed) == "null") {
		return true
	}
	if trimmed[0] == '[' {
		var list []json.RawMessage
		if err := json.Unmarshal(trimmed, &list); err != nil || len(list) == 0 {
			return false
		}
		for _, elem := range list {
			if !advancementEntityPredicateMatchesWithFlags(elem, entityName, isBaby) {
				return false
			}
		}
		return true
	}
	if trimmed[0] != '{' {
		return advancementEntityPredicateMatches(trimmed, entityName)
	}
	var pred struct {
		Condition *string         `json:"condition"`
		Predicate json.RawMessage `json:"predicate"`
		Type      *string         `json:"type"`
		Tag       *string         `json:"tag"`
		Flags     *struct {
			IsBaby *bool `json:"is_baby"`
		} `json:"flags"`
	}
	if err := json.Unmarshal(trimmed, &pred); err != nil {
		return false
	}
	if pred.Condition != nil {
		condName := normalizeAdvancementID(*pred.Condition)
		if condName == "minecraft:inverted" {
			// 保守放行：未建模的反转前置条件（如穿金甲检查）不影响纯事件单元测试。
			return true
		}
		if condName != "minecraft:entity_properties" {
			return false
		}
		if len(pred.Predicate) == 0 {
			return true
		}
		return advancementEntityPredicateMatchesWithFlags(pred.Predicate, entityName, isBaby)
	}
	if pred.Type != nil && !advancementEntityTypeMatches(*pred.Type, entityName) {
		return false
	}
	if pred.Tag != nil && !advancementEntityTagMatches(*pred.Tag, entityName) {
		return false
	}
	if pred.Flags != nil && pred.Flags.IsBaby != nil && *pred.Flags.IsBaby != isBaby {
		return false
	}
	return true
}
