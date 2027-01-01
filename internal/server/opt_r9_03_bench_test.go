package server

import "testing"

func BenchmarkOptR903_TickGoalSelector(b *testing.B) {
	specs := buildGoalSpecs([]aiGoal{
		&aiTestGoal{name: "high", priority: 0, flags: goalMove | goalLook, canUse: false, canContinue: true},
		&aiTestGoal{name: "mid", priority: 1, flags: goalMove, canUse: true, canContinue: true},
		&aiTestGoal{name: "low", priority: 2, flags: goalMove, canUse: true, canContinue: true},
		&aiTestGoal{name: "look", priority: 3, flags: goalLook, canUse: true, canContinue: true},
		&aiTestGoal{name: "target", priority: 0, flags: goalTarget, canUse: true, canContinue: true},
	})
	ctx := &aiContext{m: &mob{}}
	var running uint32
	tickGoalSelector(ctx, specs, &running, false)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tickGoalSelector(ctx, specs, &running, false)
	}
}

func BenchmarkOptR903_TargetPriorityLookup(b *testing.B) {
	kinds := [4]mobKind{mobZombie, mobWolf, mobSkeleton, mobIronGolem}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		order := aiTargetPriority(kinds[i&3])
		sink += len(order)
	}
	if sink == 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkOptR903_SelectAITargetPlayerIdle(b *testing.B) {
	ctx := &aiContext{
		m:     &mob{Kind: mobZombie},
		stats: mobStats{followRange: 16},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if p, _ := selectAITargetPlayer(ctx, nil); p != nil {
			b.Fatal("unexpected target")
		}
	}
}

func BenchmarkOptR903_IllusionerIdleAndMemory(b *testing.B) {
	m := &mob{Kind: mobIllusioner}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		illusionerCooldownTick(m)
		mem := illusionerBrainMemory(m)
		if mem.state != 0 {
			b.Fatal("unexpected state")
		}
	}
}

func BenchmarkOptR903_SlimeAssetCache(b *testing.B) {
	initSlimeAssetCache()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		initSlimeAssetCache()
		_ = slimeJumpSoundID
		_ = slimeJumpParticleID
	}
}

func BenchmarkOptR903_WitchSplashPotionCache(b *testing.B) {
	_ = witchCachedSplashPotionItemID()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = witchCachedSplashPotionItemID()
	}
}
