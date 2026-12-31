//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSplashPotionUniformStrengthWithinRadius(t *testing.T) {
	s := newHopperTestServer(t)
	x, y, z := s.spawnPositionFor(world.DimensionOverworld)

	nearCow := f27EffectAddMob(t, s, mobCow, x+0.2, y, z)
	edgeCow := f27EffectAddMob(t, s, mobCow, x+3.5, y, z)
	farCow := f27EffectAddMob(t, s, mobCow, x+5.0, y, z)

	s.applySplashPotion(world.DimensionOverworld, x, y, z, registry.PotionPoison+1, nil)

	wantEffects := registry.PotionEffectList(registry.PotionPoison)
	if len(wantEffects) == 0 {
		t.Fatal("PotionPoison effects empty")
	}
	wantDuration := wantEffects[0].Duration

	s.entityMu.Lock()
	nearEff := nearCow.Effects[registry.MobEffectPoison]
	edgeEff := edgeCow.Effects[registry.MobEffectPoison]
	farEff := farCow.Effects[registry.MobEffectPoison]
	s.entityMu.Unlock()

	if !nearEff.active || nearEff.duration != wantDuration {
		t.Fatalf("中心附近生物中毒 = %+v, want active duration=%d", nearEff, wantDuration)
	}
	if !edgeEff.active || edgeEff.duration != wantDuration {
		t.Fatalf("半径边缘生物中毒 = %+v, want active duration=%d（1.21.6+ 不应按距离衰减）", edgeEff, wantDuration)
	}
	if farEff.active {
		t.Fatalf("半径外生物不应中毒：%+v", farEff)
	}
}
