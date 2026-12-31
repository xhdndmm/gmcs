package server

import (
	"math"
	"sync"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestSecurityAuditAtomicCommitBackingV01(t *testing.T) {
	s1 := item.Stack{ItemID: 1, Count: 4}
	s2 := item.Stack{ItemID: 2, Count: 1}
	s3 := item.Stack{ItemID: 1, Count: 3}

	t.Run("furnace CAS mismatch and closed", func(t *testing.T) {
		c := &containerState{}
		fs := &furnaceState{}
		fs.slots[2] = s1
		b := furnaceSlotBacking{container: c, state: fs}

		before := make([]item.Stack, b.SlotCount())
		before[2] = s1
		working := append([]item.Stack(nil), before...)
		working[2] = item.Empty()

		// Simulate concurrent modification.
		fs.slots[2] = s3
		if committed, ok := b.commitShared(before, working); ok || len(committed) != 0 {
			t.Fatalf("expected CAS mismatch abort, got ok=%v committed=%v", ok, committed)
		}

		// Restore slot, close container.
		fs.slots[2] = s1
		c.closed = true
		if _, ok := b.commitShared(before, working); ok {
			t.Fatalf("expected abort on closed furnace container")
		}
		if !fs.slots[2].Equal(s1) {
			t.Fatalf("furnace slot mutated on aborted commit: %+v", fs.slots[2])
		}
	})

	t.Run("hopper CAS mismatch and success", func(t *testing.T) {
		c := &containerState{}
		hs := &hopperState{}
		hs.slots[0] = s1
		b := hopperSlotBacking{container: c, state: hs}

		before := make([]item.Stack, b.SlotCount())
		before[0] = s1
		working := append([]item.Stack(nil), before...)
		working[0] = s2

		hs.slots[0] = s3
		if _, ok := b.commitShared(before, working); ok {
			t.Fatalf("expected hopper CAS mismatch abort")
		}
		hs.slots[0] = s1
		committed, ok := b.commitShared(before, working)
		if !ok || len(committed) != 1 || committed[0] != 0 || !hs.slots[0].Equal(s2) {
			t.Fatalf("expected hopper CAS commit success, got ok=%v committed=%v slot=%+v", ok, committed, hs.slots[0])
		}
	})

	t.Run("brewing CAS mismatch and success", func(t *testing.T) {
		c := &containerState{}
		bs := &brewingState{}
		bs.slots[0] = s1
		b := brewingSlotBacking{container: c, state: bs}

		before := make([]item.Stack, b.SlotCount())
		before[0] = s1
		working := append([]item.Stack(nil), before...)
		working[0] = item.Empty()

		bs.slots[0] = s3
		if _, ok := b.commitShared(before, working); ok {
			t.Fatalf("expected brewing CAS mismatch abort")
		}
		bs.slots[0] = s1
		committed, ok := b.commitShared(before, working)
		if !ok || len(committed) != 1 || committed[0] != 0 || !bs.slots[0].IsEmpty() {
			t.Fatalf("expected brewing CAS commit success, got ok=%v committed=%v slot=%+v", ok, committed, bs.slots[0])
		}
	})
}

func TestSecurityAuditWorkstationDimensionAndNilWorldV03(t *testing.T) {
	srv := &Server{}
	p := &session{}
	p.setDimension(world.DimensionNether)

	anvil := &anvilState{dim: world.DimensionOverworld}
	if srv.anvilStillValid(p, anvil) {
		t.Fatal("anvilStillValid should reject dimension mismatch")
	}
	grind := &grindstoneState{dim: world.DimensionOverworld}
	if srv.grindstoneStillValid(p, grind) {
		t.Fatal("grindstoneStillValid should reject dimension mismatch")
	}
	ench := &enchantingState{dim: world.DimensionOverworld}
	if srv.enchantingStillValid(p, ench) {
		t.Fatal("enchantingStillValid should reject dimension mismatch")
	}

	// Same dimension with nil world must return false instead of panicking.
	p.setDimension(world.DimensionOverworld)
	if srv.anvilStillValid(p, anvil) {
		t.Fatal("anvilStillValid should reject nil world")
	}
	if srv.grindstoneStillValid(p, grind) {
		t.Fatal("grindstoneStillValid should reject nil world")
	}
	if srv.enchantingStillValid(p, ench) {
		t.Fatal("enchantingStillValid should reject nil world")
	}

	c := &containerState{dim: world.DimensionOverworld}
	p.setDimension(world.DimensionEnd)
	if srv.containerStillValid(p, c) {
		t.Fatal("containerStillValid should reject dimension mismatch")
	}
	if srv.craftStillValid(p, &craftingState{dim: world.DimensionOverworld, hasPos: true}) {
		t.Fatal("craftStillValid should reject dimension mismatch")
	}
	if srv.stonecutterStillValid(p, &stonecutterState{dim: world.DimensionOverworld}) {
		t.Fatal("stonecutterStillValid should reject dimension mismatch")
	}
	if srv.smithingStillValid(p, &smithingState{dim: world.DimensionOverworld}) {
		t.Fatal("smithingStillValid should reject dimension mismatch")
	}
	if srv.loomStillValid(p, &loomState{dim: world.DimensionOverworld}) {
		t.Fatal("loomStillValid should reject dimension mismatch")
	}
	if srv.cartographyStillValid(p, &cartographyState{dim: world.DimensionOverworld}) {
		t.Fatal("cartographyStillValid should reject dimension mismatch")
	}
	if srv.lecternStillValid(p, &lecternState{dim: world.DimensionOverworld}) {
		t.Fatal("lecternStillValid should reject dimension mismatch")
	}
}

func TestSecurityAuditClickPickupNegativeMovedV10(t *testing.T) {
	// Overfilled slot (current.Count > limit) must not pull negative items.
	cur := item.Stack{ItemID: 1, Count: 10}
	working := []item.Stack{{ItemID: 1, Count: 70}}
	got := clickPickupLeft(working, 0, cur, 64, func(item.Stack) bool { return true })
	if got.Count != 10 || working[0].Count != 70 {
		t.Fatalf("clickPickupLeft modified overfilled stack: cursor=%+v slot=%+v", got, working[0])
	}

	// Overfilled cursor (cursor.Count > limit) must not subtract negative moved.
	backing := simpleTestBacking{slots: []item.Stack{{ItemID: 1, Count: 5}}}
	working2 := []item.Stack{{ItemID: 1, Count: 5}}
	overCursor := item.Stack{ItemID: 1, Count: 70}
	got2 := clickPickupAll(nil, backing, working2, overCursor, 64)
	if got2.Count != 70 || working2[0].Count != 5 {
		t.Fatalf("clickPickupAll modified overfilled cursor: cursor=%+v slot=%+v", got2, working2[0])
	}
}

type simpleTestBacking struct {
	slots []item.Stack
}

func (b simpleTestBacking) SlotCount() int          { return len(b.slots) }
func (b simpleTestBacking) Get(i int) item.Stack    { return b.slots[i] }
func (b simpleTestBacking) Set(i int, s item.Stack) { b.slots[i] = s }
func (b simpleTestBacking) Supported(i int) bool    { return true }

func TestSecurityAuditPistonShelfVariantsV21(t *testing.T) {
	shelves := []string{
		"minecraft:oak_shelf",
		"minecraft:spruce_shelf",
		"minecraft:birch_shelf",
		"minecraft:jungle_shelf",
		"minecraft:acacia_shelf",
		"minecraft:dark_oak_shelf",
		"minecraft:mangrove_shelf",
		"minecraft:cherry_shelf",
		"minecraft:pale_oak_shelf",
		"minecraft:bamboo_shelf",
		"minecraft:crimson_shelf",
		"minecraft:warped_shelf",
	}
	for _, name := range shelves {
		if !pistonBlockEntityName(name) {
			t.Errorf("pistonBlockEntityName(%q) = false, want true", name)
		}
	}
}

func TestSecurityAuditAllayDuplicateGuardsV22(t *testing.T) {
	srv := &Server{}
	dead := &mob{Kind: mobAllay, Dead: true}
	if srv.duplicateAllay(dead) != nil {
		t.Fatal("duplicateAllay must reject dead mob")
	}
	cooling := &mob{Kind: mobAllay, DuplicationCooldown: 10}
	if srv.duplicateAllay(cooling) != nil {
		t.Fatal("duplicateAllay must reject mob on cooldown")
	}
}

func TestSecurityAuditRecipeOutputFitsOverflowV25(t *testing.T) {
	if recipeOutputFits(item.Empty(), 1, 0) {
		t.Fatal("recipeOutputFits must reject count == 0")
	}
	if recipeOutputFits(item.Empty(), 1, -1) {
		t.Fatal("recipeOutputFits must reject negative count")
	}
	if recipeOutputFits(item.Empty(), 1, math.MaxInt32) {
		t.Fatal("recipeOutputFits must reject MaxInt32 count on empty slot")
	}
	existing := item.Stack{ItemID: 1, Count: 60}
	if recipeOutputFits(existing, 1, math.MaxInt32) {
		t.Fatal("recipeOutputFits must reject signed int32 overflow")
	}
	if !recipeOutputFits(existing, 1, 4) {
		t.Fatal("recipeOutputFits should accept exact fit")
	}
	if recipeOutputFits(existing, 1, 5) {
		t.Fatal("recipeOutputFits should reject exceeding max stack")
	}
}

func TestSecurityAuditInventorySetIfEmptyV32(t *testing.T) {
	var inv item.Inventory
	first := item.Stack{ItemID: 1, Count: 1}
	second := item.Stack{ItemID: 2, Count: 1}
	if !inv.SetIfEmpty(item.SlotHead, first) {
		t.Fatal("expected SetIfEmpty to succeed on empty slot")
	}
	if inv.SetIfEmpty(item.SlotHead, second) {
		t.Fatal("expected SetIfEmpty to fail on occupied slot")
	}
	if !inv.Get(item.SlotHead).Equal(first) {
		t.Fatalf("slot overwritten: %+v", inv.Get(item.SlotHead))
	}
}

func TestSecurityAuditFallStartYRaceV33(t *testing.T) {
	p := &session{}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func(v float64) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				p.stopElytraGliding(v + float64(j))
			}
		}(float64(i))
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				p.physicsMu.Lock()
				_ = p.fallStartY
				p.physicsMu.Unlock()
			}
		}()
	}
	wg.Wait()
}

func TestSecurityAuditPhysicsClampNaNInfV34(t *testing.T) {
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := clampPhysicsVelocity(bad); got != 0 {
			t.Fatalf("clampPhysicsVelocity(%v) = %v, want 0", bad, got)
		}
		ev := clampElytraVelocity(elytraVelocity{x: bad, y: bad, z: bad})
		if ev.x != 0 || ev.y != 0 || ev.z != 0 {
			t.Fatalf("clampElytraVelocity(%v) = %+v, want zeros", bad, ev)
		}
	}
}
