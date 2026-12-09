//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestVanillaMobCategoriesMatch12111(t *testing.T) {
	tests := []struct {
		kind mobKind
		want vanillaMobCategory
	}{
		{mobZombie, vanillaMobMonster},
		{mobGuardian, vanillaMobMonster},
		{mobShulker, vanillaMobMonster},
		{mobZombieHorse, vanillaMobMonster},
		{mobCow, vanillaMobCreature},
		{mobPig, vanillaMobCreature},
		{mobSheep, vanillaMobCreature},
		{mobChicken, vanillaMobCreature},
		{mobRabbit, vanillaMobCreature},
		{mobBee, vanillaMobCreature},
		{mobGoat, vanillaMobCreature},
		{mobFox, vanillaMobCreature},
		{mobLlama, vanillaMobCreature},
		{mobPanda, vanillaMobCreature},
		{mobPolarBear, vanillaMobCreature},
		{mobWolf, vanillaMobCreature},
		{mobTurtle, vanillaMobCreature},
		{mobTadpole, vanillaMobCreature},
		{mobWanderingTrader, vanillaMobCreature},
		{mobCat, vanillaMobCreature},
		{mobOcelot, vanillaMobCreature},
		{mobParrot, vanillaMobCreature},
		{mobHorse, vanillaMobCreature},
		{mobDonkey, vanillaMobCreature},
		{mobMule, vanillaMobCreature},
		{mobSkeletonHorse, vanillaMobCreature},
		{mobCamel, vanillaMobCreature},
		{mobAllay, vanillaMobCreature},
		{mobFrog, vanillaMobCreature},
		{mobMooshroom, vanillaMobCreature},
		{mobSniffer, vanillaMobCreature},
		{mobArmadillo, vanillaMobCreature},
		{mobTraderLlama, vanillaMobCreature},
		{mobStrider, vanillaMobCreature},
		{mobHappyGhast, vanillaMobCreature},
		{mobBat, vanillaMobAmbient},
		{mobAxolotl, vanillaMobAxolotls},
		{mobGlowSquid, vanillaMobUndergroundWaterCreature},
		{mobSquid, vanillaMobWaterCreature},
		{mobDolphin, vanillaMobWaterCreature},
		{mobNautilus, vanillaMobWaterCreature},
		{mobCod, vanillaMobWaterAmbient},
		{mobSalmon, vanillaMobWaterAmbient},
		{mobTropicalFish, vanillaMobWaterAmbient},
		{mobPufferfish, vanillaMobWaterAmbient},
		{mobIronGolem, vanillaMobMisc},
		{mobSnowGolem, vanillaMobMisc},
		{mobVillager, vanillaMobMisc},
		{mobArmorStand, vanillaMobMisc},
		{mobCopperGolem, vanillaMobMisc},
		{mobMannequin, vanillaMobMisc},
	}
	for _, test := range tests {
		if got := mobVanillaCategoryOf(test.kind); got != test.want {
			t.Fatalf("%s category = %d, want %d", mobKinds[test.kind].name, got, test.want)
		}
	}

	if got := mobCategoryOf(mobGuardian); got != mobCategoryMonster {
		t.Fatalf("guardian quota category = %d, want monster", got)
	}
	if got := mobCategoryOf(mobTurtle); got != mobCategoryCreature {
		t.Fatalf("turtle quota category = %d, want creature", got)
	}
	if got := mobCategoryOf(mobAxolotl); got != mobCategoryWater {
		t.Fatalf("axolotl quota category = %d, want water", got)
	}
}

func TestPeacefulRemovesOnlyMonsterCategory(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Difficulty = "peaceful"
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.worldFor(world.DimensionOverworld).Close()

	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	kinds := []mobKind{
		mobZombie,
		mobShulker,
		mobBee,
		mobGoat,
		mobIronGolem,
		mobVillager,
	}
	ids := make(map[int32]mobKind, len(kinds))
	for i, kind := range kinds {
		m := instance.addMob(world.DimensionOverworld, kind, x+float64(i), y, z)
		if m == nil {
			t.Fatalf("addMob(%s) returned nil", mobKinds[kind].name)
		}
		ids[m.ID] = kind
	}
	instance.tick()

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for id, kind := range ids {
		_, exists := instance.mobs[id]
		if mobVanillaCategoryOf(kind) == vanillaMobMonster {
			if exists {
				t.Fatalf("peaceful retained monster %s", mobKinds[kind].name)
			}
		} else if !exists {
			t.Fatalf("peaceful removed non-monster %s", mobKinds[kind].name)
		}
	}
}
