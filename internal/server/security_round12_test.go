//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"io"
	"math"
	"net"
	"sync"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSecurityRound12SessionOutputConcurrent(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go func() {
		_, _ = io.Copy(io.Discard, c2)
	}()

	sess := &session{
		conn:   c1,
		writer: c1,
	}
	if !sess.startOutput() {
		t.Fatalf("startOutput failed")
	}

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			payload := []byte{byte(id), 1, 2, 3}
			for j := 0; j < 200; j++ {
				_ = sess.output.enqueue(payload)
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		sess.output.closeAfter([]byte{9, 9})
		sess.output.closeAfter([]byte{8, 8})
	}()
	wg.Wait()
	sess.stopOutput()
}

func TestSecurityRound12InventoryAtomicOps(t *testing.T) {
	var inv item.Inventory
	honeycombID, err := registry.ItemID("minecraft:honeycomb")
	if err != nil {
		t.Skip("minecraft:honeycomb not in registry")
	}
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Skip("minecraft:stone not in registry")
	}
	inv.Set(0, item.Stack{ItemID: honeycombID, Count: 2})
	if _, consumed := inv.ConsumeMatching(0, stoneID, 1); consumed {
		t.Fatalf("ConsumeMatching should reject mismatched item ID")
	}
	if rem, consumed := inv.ConsumeMatching(0, honeycombID, 1); !consumed || rem.Count != 1 {
		t.Fatalf("ConsumeMatching expected count=1, got consumed=%v count=%d", consumed, rem.Count)
	}

	axeID, err := registry.ItemID("minecraft:iron_axe")
	if err != nil {
		t.Skip("minecraft:iron_axe not in registry")
	}
	inv.Set(1, item.Stack{ItemID: axeID, Count: 1})
	if _, _, damaged := inv.DamageMatching(1, 1, func(cur item.Stack) bool { return cur.ItemID == stoneID }); damaged {
		t.Fatalf("DamageMatching should reject mismatched predicate")
	}
	if st, _, damaged := inv.DamageMatching(1, 1, func(cur item.Stack) bool { return cur.ItemID == axeID }); !damaged || st.Damage != 1 {
		t.Fatalf("DamageMatching expected damage=1, got damaged=%v damage=%d", damaged, st.Damage)
	}
}

func TestSecurityRound12AttributeNaN(t *testing.T) {
	player := &session{}
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID: "bad_nan", Amount: math.NaN(), Operation: attributeAdd,
	}); err == nil {
		t.Fatalf("expected error for NaN modifier")
	}
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID: "bad_inf", Amount: math.Inf(1), Operation: attributeAdd,
	}); err == nil {
		t.Fatalf("expected error for Inf modifier")
	}
}

func TestSecurityRound12EnchantOverflowAndNaN(t *testing.T) {
	if got := damageAfterArmor(float32(math.NaN()), 10, 2); got != 0 {
		t.Fatalf("damageAfterArmor(NaN) = %v, want 0", got)
	}
	if got := damageAfterArmor(float32(math.Inf(1)), 10, 2); got != 0 {
		t.Fatalf("damageAfterArmor(+Inf) = %v, want 0", got)
	}
	if got := thornsChancePercent(math.MaxInt32); got != 100 {
		t.Fatalf("thornsChancePercent(MaxInt32) = %d, want 100", got)
	}
	effID := enchants().efficiency
	if effID >= 0 {
		stack := item.Stack{ItemID: 1, Enchantments: []item.EnchantmentEntry{{ID: effID, Level: math.MaxInt32}}}
		got := miningEnchantSpeed(stack, 1)
		if math.IsNaN(float64(got)) || math.IsInf(float64(got), 0) || got <= 0 {
			t.Fatalf("miningEnchantSpeed overflowed: %v", got)
		}
	}
}

func TestSecurityRound12PlayerRecordSanitize(t *testing.T) {
	rec := playerRecord{
		X:          math.NaN(),
		Y:          math.Inf(1),
		Z:          math.Inf(-1),
		Health:     float32(math.NaN()),
		Saturation: float32(math.Inf(1)),
		Food:       999999,
	}
	sanitizePlayerRecord(&rec)
	if !finiteFloat64(rec.X) || !finiteFloat64(rec.Y) || !finiteFloat64(rec.Z) {
		t.Fatalf("expected finite coordinates after sanitize, got (%v, %v, %v)", rec.X, rec.Y, rec.Z)
	}
	if !finiteFloat32(rec.Health) || !finiteFloat32(rec.Saturation) {
		t.Fatalf("expected finite health/saturation, got health=%v sat=%v", rec.Health, rec.Saturation)
	}
	if rec.Food > maxPlayerFood {
		t.Fatalf("expected food <= %d, got %d", maxPlayerFood, rec.Food)
	}
}

func TestSecurityRound12DisplayEntityLimits(t *testing.T) {
	if maxDisplayTextJSONSize > 64<<10 {
		t.Fatalf("maxDisplayTextJSONSize too large: %d", maxDisplayTextJSONSize)
	}
	var target float32
	if err := setInteractionDimension("100000", &target); err == nil {
		t.Fatalf("expected error for oversized interaction dimension")
	}
	if err := setInteractionDimension("NaN", &target); err == nil {
		t.Fatalf("expected error for NaN interaction dimension")
	}
	if err := setInteractionDimension("4.5", &target); err != nil || target != 4.5 {
		t.Fatalf("expected valid dimension 4.5, got err=%v target=%v", err, target)
	}
	d := &displayEntity{X: 0, Y: 0, Z: 0, Width: 1e9, Height: 1e9}
	if interactionInReach(500, 0, 0, d, 6) {
		t.Fatalf("interactionInReach should clamp oversized width/height")
	}
	dNaN := &displayEntity{X: 0, Y: 0, Z: 0, Width: float32(math.NaN()), Height: 1}
	if interactionInReach(0, 0, 0, dNaN, 6) {
		t.Fatalf("interactionInReach should reject NaN dimensions")
	}
}

func TestSecurityRound12VillagerGossipCapAndNilSafe(t *testing.T) {
	var g gossipContainer
	for i := 0; i < gossipMaxTargets+20; i++ {
		g.add(fmt.Sprintf("p:%d", i), gossipTrading, 10)
	}
	if len(g.entries) > gossipMaxTargets {
		t.Fatalf("gossip targets = %d, want <= %d", len(g.entries), gossipMaxTargets)
	}
	var dst gossipContainer
	if transferred := dst.transferFrom(&g, nil, 5); transferred != 0 {
		t.Fatalf("transferFrom with nil random = %d, want 0", transferred)
	}
	key, name := mobGossipTarget(&mob{Kind: mobKind(250)})
	if key == "" && name != "" {
		t.Fatalf("unexpected mobGossipTarget output for invalid kind")
	}
}

func TestSecurityRound12LeashServerScoped(t *testing.T) {
	s1 := &Server{}
	s2 := &Server{}
	t1 := leashKnotTableFor(s1)
	if t1 == nil {
		t.Fatalf("leashKnotTableFor returned nil")
	}
	if leashKnotTableIfExists(s2) != nil {
		t.Fatalf("separate Server instance should not share leashKnotTable")
	}
	s1.clearLeashKnots()
	if leashKnotTableIfExists(s1) != nil {
		t.Fatalf("clearLeashKnots should clear table")
	}
}

func TestSecurityRound12FluidBoxBounds(t *testing.T) {
	if _, _, _, _, _, _, ok := fluidBoxBounds(world.Box{MinX: math.NaN(), MaxX: 1, MinY: 0, MaxY: 1, MinZ: 0, MaxZ: 1}); ok {
		t.Fatalf("expected NaN box to be rejected")
	}
	if _, _, _, _, _, _, ok := fluidBoxBounds(world.Box{MinX: 0, MaxX: 1e6, MinY: 0, MaxY: 1, MinZ: 0, MaxZ: 1}); ok {
		t.Fatalf("expected oversized box to be rejected")
	}
	if _, _, _, _, _, _, ok := fluidBoxBounds(world.Box{MinX: -1.2, MinY: -70, MinZ: 0.2, MaxX: -0.2, MaxY: -53, MaxZ: 1.2}); !ok {
		t.Fatalf("expected normal tall box to be accepted")
	}
}
