package item

import (
	"testing"
)

func TestSecurityR5WithSuspiciousStewEffectsCap(t *testing.T) {
	effects := make([]StewEffect, 100)
	for i := range effects {
		effects[i] = StewEffect{Effect: 1, Duration: int32(i + 10)}
	}
	st := Stack{ItemID: 1, Count: 1}.WithSuspiciousStewEffects(effects)
	got, ok := st.SuspiciousStewEffects()
	if !ok {
		t.Fatalf("expected SuspiciousStewEffects to decode after capping")
	}
	if len(got) != 64 {
		t.Fatalf("expected 64 stew effects after cap, got %d", len(got))
	}
}

func TestSecurityR5WithFireworksCap(t *testing.T) {
	explosions := make([]FireworkExplosion, 300)
	for i := range explosions {
		explosions[i] = FireworkExplosion{Shape: 0}
	}
	st := Stack{ItemID: 1, Count: 1}.WithFireworks(FireworkRocket{
		Flight:     1,
		Explosions: explosions,
	})
	got, ok := st.Fireworks()
	if !ok {
		t.Fatalf("expected Fireworks to decode after capping")
	}
	if len(got.Explosions) != 256 {
		t.Fatalf("expected 256 firework explosions after cap, got %d", len(got.Explosions))
	}
}
