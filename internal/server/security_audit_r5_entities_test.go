package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestSecurityR5DisplayEntityBoundsAndNonFinite(t *testing.T) {
	srv := &Server{
		displays: map[int32]*displayEntity{},
	}
	if got := srv.spawnDisplay(world.DimensionOverworld, displayText, math.NaN(), 64, 0); got != nil {
		t.Fatalf("expected nil display for NaN X coord")
	}
	if got := srv.spawnDisplay(world.DimensionOverworld, displayText, 0, math.Inf(1), 0); got != nil {
		t.Fatalf("expected nil display for +Inf Y coord")
	}
	if got := srv.spawnDisplay(world.DimensionOverworld, displayText, 0, 64, math.Inf(-1)); got != nil {
		t.Fatalf("expected nil display for -Inf Z coord")
	}

	d := &displayEntity{ID: 10, Dim: world.DimensionOverworld, Kind: displayText}
	srv.displays[d.ID] = d
	ce := commandEntity{kind: commandEntityDisplay, id: d.ID, display: d}

	if err := srv.setDisplayCommandField(ce, "translation", "[1e300, 0, 0]", "set"); err == nil {
		t.Fatalf("expected error for float32-overflowing translation")
	}
	if err := srv.setDisplayCommandField(ce, "scale", "[0, 1e300, 0]", "set"); err == nil {
		t.Fatalf("expected error for float32-overflowing scale")
	}
	if err := srv.setDisplayCommandField(ce, "left_rotation", "[0, 0, 1e300, 1]", "set"); err == nil {
		t.Fatalf("expected error for float32-overflowing left_rotation")
	}
	if err := srv.setDisplayCommandField(ce, "view_range", "2000", "set"); err == nil {
		t.Fatalf("expected error for view_range above max")
	}
	if err := srv.setDisplayCommandField(ce, "shadow_radius", "100", "set"); err == nil {
		t.Fatalf("expected error for shadow_radius above max")
	}
	if err := srv.setDisplayCommandField(ce, "shadow_strength", "100", "set"); err == nil {
		t.Fatalf("expected error for shadow_strength above max")
	}
}

func TestSecurityR5PaintingFootprintGuards(t *testing.T) {
	fp := paintingFootprint{x1: 0, y1: 64, z1: 0, x2: 0, y2: 64, z2: 0}
	if paintingFootprintValid(nil, fp, 2, true) {
		t.Fatalf("expected false for nil world")
	}
	w := &world.World{}
	if paintingFootprintValid(w, fp, 0, false) {
		t.Fatalf("expected false for invalid direction 0")
	}
	if paintingFootprintValid(w, fp, 255, false) {
		t.Fatalf("expected false for out-of-range direction 255")
	}
}

func TestSecurityR5ItemEntityGuards(t *testing.T) {
	srv := &Server{
		itemsEnabled: true,
		items:        map[int32]*itemEntity{},
		worlds:       map[world.Dimension]*world.World{},
	}
	stack := item.Stack{ItemID: 1, Count: 1}
	if got := srv.spawnItem(world.DimensionOverworld, stack, math.NaN(), 64, 0, 0, 0, 0, 0); got != nil {
		t.Fatalf("expected nil item for NaN X")
	}
	if got := srv.spawnItem(world.DimensionOverworld, stack, 0, 64, 0, math.Inf(1), 0, 0, 0); got != nil {
		t.Fatalf("expected nil item for +Inf VelX")
	}

	// Fill to cap and confirm spawnItem refuses further entries.
	for i := int32(0); i < maxItemEntities; i++ {
		srv.items[i+1] = &itemEntity{ID: i + 1, Dim: world.DimensionOverworld}
	}
	if got := srv.spawnItem(world.DimensionOverworld, stack, 0, 64, 0, 0, 0, 0, 0); got != nil {
		t.Fatalf("expected nil item when at maxItemEntities cap")
	}

	// tickItems with nil world must not panic and must remove non-finite entries when world exists.
	srv2 := &Server{
		itemsEnabled: true,
		items: map[int32]*itemEntity{
			1: {ID: 1, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0},
		},
		worlds: map[world.Dimension]*world.World{},
	}
	srv2.tickItems(nil)
	if len(srv2.items) != 1 {
		t.Fatalf("expected item preserved when world is nil")
	}

	srv2.worlds[world.DimensionOverworld] = &world.World{}
	srv2.items[1].X = math.NaN()
	srv2.tickItems(nil)
	if len(srv2.items) != 0 {
		t.Fatalf("expected non-finite item entity removed during tickItems")
	}
}

func TestSecurityR5RedstoneGuards(t *testing.T) {
	srv := &Server{}
	if got := srv.daylightDetectorPower(nil, [3]int{0, 64, 0}); got != 0 {
		t.Fatalf("expected 0 for nil world in daylightDetectorPower, got %d", got)
	}
	if got := srv.containerAnalogSignal(nil, [3]int{0, 64, 0}); got != 0 {
		t.Fatalf("expected 0 for nil world in containerAnalogSignal, got %d", got)
	}
}

func TestSecurityR5DragonGuards(t *testing.T) {
	srv := &Server{
		dragonCrystals: []*endCrystal{
			{ID: 42, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0},
		},
	}
	if srv.tryAttackDragonCrystal(nil, 42) {
		t.Fatalf("expected false for nil player attacking crystal")
	}
	spectator := newTestSession([16]byte{11}, false)
	spectator.server = srv
	spectator.setGameMode(uint8(config.GameModeSpectator))
	if srv.tryAttackDragonCrystal(spectator, 42) {
		t.Fatalf("expected false for spectator attacking crystal")
	}
	adventure := newTestSession([16]byte{12}, false)
	adventure.server = srv
	adventure.setGameMode(uint8(config.GameModeAdventure))
	if srv.tryAttackDragonCrystal(adventure, 42) {
		t.Fatalf("expected false for adventure player attacking crystal")
	}
	dead := newTestSession([16]byte{13}, false)
	dead.server = srv
	dead.dead.Store(true)
	if srv.tryAttackDragonCrystal(dead, 42) {
		t.Fatalf("expected false for dead player attacking crystal")
	}

	dragon := &dragonEntity{ID: 1, Health: 200}
	srv.damageDragon(nil, dragon, float32(math.NaN()))
	srv.damageDragon(nil, dragon, float32(math.Inf(1)))
	srv.damageDragon(nil, dragon, -10)
	if dragon.Health != 200 {
		t.Fatalf("expected dragon health unchanged for invalid damage, got %v", dragon.Health)
	}
}

func TestSecurityR5SpearGuards(t *testing.T) {
	st := item.Stack{ItemID: 1, Count: 1}.WithSwingAnimation(item.SwingAnimation{
		Type:     item.SwingAnimationStab,
		Duration: 1 << 30,
	})
	if got := spearCooldownTicks(st); got != 1200 {
		t.Fatalf("expected clamped spear cooldown 1200, got %d", got)
	}

	srv := &Server{}
	p := newTestSession([16]byte{21}, false)
	p.server = srv
	if srv.syncSpearForwardMotion(p, float32(math.NaN())) {
		t.Fatalf("expected false for NaN forward motion")
	}
	if srv.syncSpearForwardMotion(p, float32(math.Inf(1))) {
		t.Fatalf("expected false for Inf forward motion")
	}
	if srv.syncSpearForwardMotion(p, -1) {
		t.Fatalf("expected false for negative forward motion")
	}

	p.setGameMode(uint8(config.GameModeSpectator))
	if got := srv.performSpearJab(p); got != 0 {
		t.Fatalf("expected 0 hits for spectator spear jab, got %d", got)
	}
	p.spearCharging = true
	if got := srv.tickPlayerSpearCharge(p, 0, 0, 0); got != 0 {
		t.Fatalf("expected 0 hits for spectator spear charge, got %d", got)
	}
	srv.firePlayerSpear(p)
}

func TestSecurityR5MobAndDamageGuards(t *testing.T) {
	srv := &Server{}
	if got := srv.addMobSpawnFull(world.DimensionOverworld, mobZombie, math.NaN(), 64, 0, 0, false, 0, 0, nil, nil); got != nil {
		t.Fatalf("expected nil mob for NaN X coord")
	}
	if got := srv.addMobSpawnFull(world.DimensionOverworld, mobZombie, 0, math.Inf(1), 0, 0, false, 0, 0, nil, nil); got != nil {
		t.Fatalf("expected nil mob for +Inf Y coord")
	}
	p := newTestSession([16]byte{31}, false)
	p.server = srv
	if srv.damagePlayerWithMessage(nil, 5, "test", 0, 0, nil, "") {
		t.Fatalf("expected false for nil player")
	}
	if srv.damagePlayerWithMessage(p, float32(math.NaN()), "test", 0, 0, nil, "") {
		t.Fatalf("expected false for NaN damage")
	}
	if srv.damagePlayerWithMessage(p, float32(math.Inf(1)), "test", 0, 0, nil, "") {
		t.Fatalf("expected false for Inf damage")
	}
	if srv.damagePlayerWithMessage(p, -5, "test", 0, 0, nil, "") {
		t.Fatalf("expected false for negative damage")
	}
}
