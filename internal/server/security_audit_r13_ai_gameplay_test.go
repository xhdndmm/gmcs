//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestSecurityAuditR13AIBrainAndRegistryGuards(t *testing.T) {
	// nil ctx / nil server / out-of-range kind must not panic
	tickBrainMob(nil)
	tickBrainMob(&aiContext{m: &mob{Kind: mobKindCount}})
	tickBrainMob(&aiContext{s: &Server{}, m: &mob{Kind: mobKindCount + 5}})

	tickGoalMob(nil)
	tickGoalMob(&aiContext{m: &mob{Kind: mobZombie}})
	tickGoalMob(&aiContext{s: &Server{}, m: &mob{Kind: mobKindCount + 5}})

	// nil running pointer and nil goal entry in tickGoalSelector must not panic
	ctx := &aiContext{m: &mob{Kind: mobZombie}}
	tickGoalSelector(ctx, []goalSpec{{goal: nil, bit: 1}}, nil, false)
	running := uint32(1)
	tickGoalSelector(ctx, []goalSpec{{goal: nil, bit: 1}}, &running, false)
}

func TestSecurityAuditR13AISensingAndPriorityGuards(t *testing.T) {
	var nilSrv *Server
	nilSrv.senseMob(&aiContext{m: &mob{X: 0, Y: 64, Z: 0}})

	s := &Server{}
	ctx := &aiContext{
		s:           s,
		m:           &mob{X: math.NaN(), Y: 64, Z: 0},
		sensesReady: true,
	}
	s.senseMob(ctx)
	if ctx.sensesReady {
		t.Fatal("expected sensesReady to be cleared for NaN mob coordinates")
	}

	// senseBrainSensors with NaN/Inf position must not panic
	w, err := world.Open(t.TempDir(), world.FlatGenerator{})
	if err != nil {
		t.Fatalf("world.Open: %v", err)
	}
	defer w.Close()
	ctx.w = w
	ctx.m.X = math.Inf(1)
	s.senseBrainSensors(ctx)

	// aiTargetSourceCandidate rejects non-finite followRange and distances
	p := &session{writer: io.Discard}
	tctx := &aiContext{
		m:     &mob{Kind: mobZombie},
		stats: mobStats{followRange: math.NaN()},
		senses: aiSenses{
			nearest:         p,
			nearestDistance: 5,
		},
	}
	if cand, _ := aiTargetSourceCandidate(tctx, targetSourceNearest); cand != nil {
		t.Fatal("expected nil candidate when followRange is NaN")
	}
	tctx.stats.followRange = 16
	tctx.senses.nearestDistance = math.NaN()
	if cand, _ := aiTargetSourceCandidate(tctx, targetSourceNearest); cand != nil {
		t.Fatal("expected nil candidate when nearestDistance is NaN")
	}
	tctx.senses.attackerPlayer = p
	tctx.senses.attackerDistance = -1
	if cand, _ := aiTargetSourceCandidate(tctx, targetSourceAttacker); cand != nil {
		t.Fatal("expected nil candidate when attackerDistance is negative")
	}
}

func TestSecurityAuditR13AITargetSightGuards(t *testing.T) {
	w, err := world.Open(t.TempDir(), world.FlatGenerator{})
	if err != nil {
		t.Fatalf("world.Open: %v", err)
	}
	defer w.Close()
	if aiTargetSightSegmentClear(w, math.NaN(), 64, 0, 5, 64, 0) {
		t.Fatal("expected NaN start coord to return false")
	}
	if aiTargetSightSegmentClear(w, 0, 64, 0, math.Inf(1), 64, 0) {
		t.Fatal("expected Inf end coord to return false")
	}
	// Very long segment exceeding step cap must terminate promptly and return false
	if aiTargetSightSegmentClear(w, 0, 64, 0, 10000, 64, 0) {
		t.Fatal("expected overly long sight ray to be rejected by step cap")
	}
	// Out-of-bounds Y must not panic
	_ = aiTargetSightSegmentClear(w, 0, 1000, 0, 2, 1000, 0)
	_ = aiTargetSightSegmentClear(w, 0, -1000, 0, 2, -1000, 0)
}

func TestSecurityAuditR13AIMobQueryGuards(t *testing.T) {
	var nilIdx *mobQueryIndex
	nilIdx.reset()
	nilIdx.deactivate()

	var nilSrv *Server
	if nilSrv.ensureMobQueryIndexLocked() != nil {
		t.Fatal("expected nil index from nil server")
	}
	if nilSrv.mobQueryStillPresentLocked(&mob{ID: 1}) {
		t.Fatal("expected false from nil server")
	}

	s := &Server{
		mobs: map[int32]*mob{
			1: {ID: 1, Kind: mobKindCount + 10}, // corrupted out-of-range kind
		},
	}
	s.tickScratch.mobQuery.reset()
	idx := s.ensureMobQueryIndexLocked()
	if idx == nil || !idx.ready {
		t.Fatal("expected ready mobQueryIndex while ignoring out-of-range kind")
	}
	s.tickScratch.mobQuery.deactivate()
}

func TestSecurityAuditR13DragonNodesGuards(t *testing.T) {
	if mthSin(math.NaN()) != 0 || mthCos(math.Inf(-1)) != 0 {
		t.Fatal("expected 0 from mthSin/mthCos on non-finite inputs")
	}
	var nilDragon *dragonEntity
	if got := nilDragon.dragonFindClosestNode(0, 80, 0, 0); got != 0 {
		t.Fatalf("expected 0 from nil dragonFindClosestNode, got %d", got)
	}
	if got := nilDragon.dragonFindPath(0, 1, 0); got != nil {
		t.Fatalf("expected nil from nil dragonFindPath, got %v", got)
	}

	d := &dragonEntity{}
	d.ensureDragonNodes(nil)
	if got := d.dragonFindClosestNode(math.NaN(), 80, 0, 0); got != 0 {
		t.Fatalf("expected 0 for NaN coords, got %d", got)
	}

	// Cycle in cameFrom must terminate instead of looping forever
	var cyclic [dragonNodeCount]int
	for i := range cyclic {
		cyclic[i] = -1
	}
	cyclic[1] = 2
	cyclic[2] = 1
	path := dragonReconstructNodePath(cyclic, 0, 1)
	if len(path) == 0 || len(path) > dragonNodeCount {
		t.Fatalf("unexpected reconstructed path length: %v", path)
	}
	// Out-of-bounds start/end must return nil
	if got := dragonReconstructNodePath(cyclic, -1, 1); got != nil {
		t.Fatalf("expected nil for negative start, got %v", got)
	}
	if got := dragonReconstructNodePath(cyclic, 0, dragonNodeCount); got != nil {
		t.Fatalf("expected nil for out-of-range end, got %v", got)
	}
}

func TestSecurityAuditR13MobVariantsGuards(t *testing.T) {
	var nilSrv *Server
	if nilSrv.sheepSpawnColorAt(world.DimensionOverworld, 0, 0) != sheepColorWhite {
		t.Fatal("expected white default sheep color for nil server")
	}
	if nilSrv.moonBrightness() != 0 {
		t.Fatal("expected 0 moonBrightness for nil server")
	}
	if nilSrv.catSpawnVariantAt(world.DimensionOverworld, math.NaN(), 0) != catVariantAllBlack {
		t.Fatal("expected default cat variant for nil server")
	}
	if nilSrv.rabbitVariantAt(world.DimensionOverworld, 0, 0) != rabbitVariantBrown {
		t.Fatal("expected brown rabbit variant for nil server")
	}
	if nilSrv.sheepOffspringColor(nil, nil) != sheepColorWhite {
		t.Fatal("expected white sheep offspring color for nil parents")
	}

	// MinInt64 worldAge must not panic in moonBrightness
	s := &Server{}
	s.worldAge.Store(math.MinInt64)
	_ = s.moonBrightness()

	// Out-of-range variants must not panic and must produce clamped metadata packets
	for _, m := range []*mob{
		{ID: 1, Kind: mobCow, CowVariant: 255},
		{ID: 2, Kind: mobPig, PigVariant: 255},
		{ID: 3, Kind: mobChicken, ChickenVariant: 255},
		{ID: 4, Kind: mobCat, CatVariant: 255},
		{ID: 5, Kind: mobWolf, WolfVariant: 255, WolfSoundVariant: 255},
		{ID: 6, Kind: mobRabbit, RabbitVariant: 250},
		{ID: 7, Kind: mobParrot, ParrotVariant: 255},
		{ID: 8, Kind: mobSheep, SheepColor: 255},
	} {
		if pkts := mobVariantMetadataPackets(m); len(pkts) == 0 {
			t.Fatalf("expected metadata packet for mob kind %d", m.Kind)
		}
	}
}

func TestSecurityAuditR13SpawnSafetyGuards(t *testing.T) {
	w, err := world.Open(t.TempDir(), world.FlatGenerator{})
	if err != nil {
		t.Fatalf("world.Open: %v", err)
	}
	defer w.Close()
	for _, tc := range [][3]float64{
		{math.NaN(), 64, 0},
		{0, math.Inf(1), 0},
		{0, 64, math.Inf(-1)},
		{0, 10000, 0},
		{0, -10000, 0},
	} {
		_, _, _, ok := unstickPlayerPosition(w, tc[0], tc[1], tc[2])
		if ok {
			t.Fatalf("expected unstickPlayerPosition to reject %v", tc)
		}
	}
}

func TestSecurityAuditR13SpyglassGuards(t *testing.T) {
	var nilSrv *Server
	var nilSess *session
	nilSrv.useSpyglass(nilSess, item.SlotOffhand, item.Stack{ItemID: 1, Count: 1})
	if nilSrv.stopSpyglass(nilSess) {
		t.Fatal("expected false from nil stopSpyglass")
	}
	if nilSess.isScoping() || nilSess.livingFlags() != 0 {
		t.Fatal("expected zero scoping/flags for nil session")
	}

	s := &Server{}
	p := &session{writer: io.Discard}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	spyglass := item.Stack{ItemID: 1, Count: 1}

	// Dead player cannot start scoping
	p.dead.Store(true)
	s.useSpyglass(p, item.SlotOffhand, spyglass)
	if p.isScoping() {
		t.Fatal("dead player should not enter scoping state")
	}
	p.dead.Store(false)

	// Spectator player cannot start scoping
	p.gameMode.Store(uint32(config.GameModeSpectator))
	s.useSpyglass(p, item.SlotOffhand, spyglass)
	if p.isScoping() {
		t.Fatal("spectator should not enter scoping state")
	}
	p.gameMode.Store(uint32(config.GameModeSurvival))

	// Invalid slot and empty item rejected
	s.useSpyglass(p, 200, spyglass)
	if p.isScoping() {
		t.Fatal("invalid slot should not enter scoping state")
	}
	s.useSpyglass(p, item.SlotOffhand, item.Empty())
	if p.isScoping() {
		t.Fatal("empty stack should not enter scoping state")
	}
}

func TestSecurityAuditR13VillagerTradesDynamicGuards(t *testing.T) {
	negRand := func(n int) int { return -1 }

	// Enchanted book with negative random and NaN priceMultiplier
	bookOffer, ok := buildVillagerOfferWithServer(villagerTrade{
		buy:             "minecraft:emerald",
		buyCount:        1,
		sell:            "minecraft:enchanted_book",
		sellCount:       1,
		dynamic:         "enchanted_book",
		priceMultiplier: float32(math.NaN()),
	}, negRand, nil)
	if !ok {
		t.Fatal("expected enchanted_book offer to build safely")
	}
	if !isFiniteFloat32(bookOffer.PriceMultiplier) || bookOffer.PriceMultiplier < 0 || bookOffer.PriceMultiplier > 1 {
		t.Fatalf("unexpected clamped PriceMultiplier: %v", bookOffer.PriceMultiplier)
	}
	if len(bookOffer.Sell.Enchantments) != 1 || bookOffer.Sell.Enchantments[0].Level < 1 {
		t.Fatalf("unexpected enchantments from negative random: %+v", bookOffer.Sell.Enchantments)
	}

	// Potion with negative random and huge priceMultiplier
	potionOffer, ok := buildVillagerOfferWithServer(villagerTrade{
		buy:             "minecraft:emerald",
		buyCount:        1,
		sell:            "minecraft:potion",
		sellCount:       1,
		dynamic:         "potion",
		priceMultiplier: 999,
	}, negRand, nil)
	if !ok {
		t.Fatal("expected potion offer to build safely")
	}
	if potionOffer.PriceMultiplier != 0.05 {
		t.Fatalf("expected huge PriceMultiplier to clamp to 0.05, got %v", potionOffer.PriceMultiplier)
	}
	if potionOffer.Sell.PotionID <= 0 {
		t.Fatalf("expected positive PotionID, got %d", potionOffer.Sell.PotionID)
	}
}
