//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestNeutralMobTable(t *testing.T) {
	neutral := []mobKind{
		mobPiglin, mobZombifiedPiglin, mobIronGolem, mobSnowGolem,
		mobBee, mobGoat, mobLlama, mobTraderLlama, mobPanda,
		mobPolarBear, mobWolf,
	}
	for _, kind := range neutral {
		if !mobNeutralUntilProvoked(kind) {
			t.Fatalf("mob %s should be neutral before provocation", mobKinds[kind].name)
		}
	}
	if mobNeutralUntilProvoked(mobZombie) {
		t.Fatal("zombie must be hostile")
	}
}

func TestTraderLlamaNeutral(t *testing.T) {
	if !mobNeutralUntilProvoked(mobTraderLlama) {
		t.Fatal("trader llama should be neutral")
	}
}
