package server

import "testing"

type r1904NoopGoal struct {
	priority int
	flags    goalFlags
	canUse   bool
	cont     bool
}

func (g *r1904NoopGoal) Priority() int          { return g.priority }
func (g *r1904NoopGoal) Flags() goalFlags       { return g.flags }
func (g *r1904NoopGoal) CanUse(*aiContext) bool { return g.canUse }
func (g *r1904NoopGoal) CanContinue(*aiContext) bool {
	return g.cont
}
func (g *r1904NoopGoal) Start(*aiContext) {}
func (g *r1904NoopGoal) Tick(*aiContext)  {}
func (g *r1904NoopGoal) Stop(*aiContext)  {}

func BenchmarkR1904TickGoalSelectorSingle(b *testing.B) {
	specs := buildGoalSpecs([]aiGoal{&r1904NoopGoal{
		priority: 0,
		flags:    goalMove | goalLook | goalJump,
		canUse:   true,
		cont:     true,
	}})
	m := &mob{}
	ctx := &aiContext{m: m}
	running := uint32(1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tickGoalSelector(ctx, specs, &running, false)
	}
}

func BenchmarkR1904SelectAITargetPlayerDefault(b *testing.B) {
	p := &session{name: "Steve"}
	ctx := &aiContext{
		m:     &mob{Kind: mobSkeleton},
		stats: mobStats{followRange: 16},
		senses: aiSenses{
			nearest:         p,
			nearestDistance: 8,
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got, _ := selectAITargetPlayer(ctx, nil); got == nil {
			b.Fatal("expected target")
		}
	}
}

func BenchmarkR1904SelectAITargetPlayerWolf(b *testing.B) {
	p := &session{name: "Alex"}
	ctx := &aiContext{
		m:     &mob{Kind: mobWolf},
		stats: mobStats{followRange: 16},
		senses: aiSenses{
			ownerTarget:         p,
			ownerTargetDistance: 6,
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got, _ := selectAITargetPlayer(ctx, nil); got == nil {
			b.Fatal("expected target")
		}
	}
}

func BenchmarkR1904EnsureMobQueryIndex(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 128),
	}
	kinds := []mobKind{mobZombie, mobSkeleton, mobVillager, mobSlime, mobIronGolem, mobSpider}
	for i := 0; i < 128; i++ {
		id := int32(i + 1)
		s.mobs[id] = &mob{ID: id, Kind: kinds[i%len(kinds)]}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickScratch.mobQuery.reset()
		_ = s.ensureMobQueryIndexLocked()
	}
}

func BenchmarkR1904MobTargetsFingerprintEmpty(b *testing.B) {
	var targets []mobTargetPlayer
	var sink uint64
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink ^= mobTargetsFingerprint(targets)
	}
	_ = sink
}

func BenchmarkR1904JohnnyPreyLocked(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 64),
	}
	v := &mob{ID: 1, Kind: mobVindicator, CustomName: "Johnny", X: 0, Z: 0}
	s.mobs[1] = v
	for i := 2; i <= 64; i++ {
		kind := mobZombie
		if i%3 == 0 {
			kind = mobPillager
		}
		s.mobs[int32(i)] = &mob{ID: int32(i), Kind: kind, X: float64(i % 10), Z: float64(i / 10)}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := s.johnnyPreyLocked(v); got == nil {
			b.Fatal("expected prey")
		}
	}
}

func BenchmarkR1904SkeletonKindTable(b *testing.B) {
	kinds := []mobKind{mobSkeleton, mobStray, mobBogged, mobWitherSkeleton}
	var sink int32
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		meta := r1904SkeletonKindTable()[kinds[i&3]]
		sink += meta.potionID + meta.poisonTicks + meta.weaknessTicks
	}
	_ = sink
}
