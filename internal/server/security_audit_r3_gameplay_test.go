package server

import (
	"io"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR3GameplayOpenLecternNilWorld(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	player := newTestSession([16]byte{1}, false)
	player.setDimension(world.DimensionOverworld)

	srv.openLectern(player, 0, 64, 0)
	if player.getLectern() != nil {
		t.Fatalf("expected lectern state to remain nil when world is missing")
	}
}

func TestSecurityR3GameplayExplosionNilWorldAndNonPositiveRadius(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
		mobs: map[int32]*mob{
			1: nil,
			2: {ID: 2, Dim: world.DimensionOverworld, Health: 20},
		},
		items: map[int32]*itemEntity{
			1: nil,
			2: {ID: 2, Dim: world.DimensionOverworld, X: 1, Y: 64, Z: 1},
		},
	}

	// Must not panic on nil world or non-positive radii.
	srv.explode(world.DimensionOverworld, 0, 64, 0, 4, 4, "TNT", false)
	srv.explode(world.DimensionOverworld, 0, 64, 0, 0, 4, "TNT", false)
	srv.explode(world.DimensionOverworld, 0, 64, 0, -2, 4, "TNT", false)
	srv.damageMobsInExplosion(world.DimensionOverworld, 0, 64, 0, 0, 4, false)
	srv.damageMobsInExplosion(world.DimensionOverworld, 0, 64, 0, -1, 4, false)
	srv.knockbackItemsInExplosion(world.DimensionOverworld, 0, 64, 0, 0)
	srv.knockbackItemsInExplosion(world.DimensionOverworld, 0, 64, 0, -3)

	if srv.mobs[2].Health != 20 {
		t.Fatalf("expected mob health unchanged for non-positive radius, got %v", srv.mobs[2].Health)
	}
	if srv.items[2].VelX != 0 || srv.items[2].VelY != 0 || srv.items[2].VelZ != 0 {
		t.Fatalf("expected item velocity unchanged for non-positive radius, got (%v, %v, %v)",
			srv.items[2].VelX, srv.items[2].VelY, srv.items[2].VelZ)
	}
}

func TestSecurityR3GameplayBeaconNilDefAndShortSlots(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	player := newTestSession([16]byte{2}, false)
	c := &containerState{dim: world.DimensionOverworld, pos: [3]int{0, 64, 0}}

	// Must not panic when container.def is nil.
	srv.activateBeaconFromSlot(player, c)
	player.setConnContainer(c)
	srv.handleSetBeaconEffect(player, 1, true, 0, false)

	// Must return false instead of panicking when slots slice is shorter than beaconPaymentSlot.
	c.def = &containerDef{IsBeacon: true}
	c.slots = nil
	if srv.consumeBeaconPayment(player, c) {
		t.Fatalf("expected consumeBeaconPayment to return false for short slots slice")
	}
}

func TestSecurityR3GameplayDropCrafterContentsActiveSlots(t *testing.T) {
	srv := &Server{
		worlds:       map[world.Dimension]*world.World{},
		items:        map[int32]*itemEntity{},
		itemsEnabled: true,
	}
	viewer := newTestSession([16]byte{3}, false)
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go io.Copy(io.Discard, c2)
	viewer.conn = c1
	viewer.writer = c1
	viewer.windowID = 7
	key := containerKey{dim: world.DimensionOverworld, x: 1, y: 64, z: 2}
	stack := item.Stack{ItemID: 1, Count: 5}
	container := &containerState{
		dim:     world.DimensionOverworld,
		pos:     [3]int{1, 64, 2},
		crafter: &crafterState{},
		slots:   []item.Stack{stack},
		viewers: map[*session]struct{}{viewer: {}},
	}
	srv.containers = map[containerKey]*containerState{key: container}
	viewer.setConnContainer(container)

	srv.dropCrafterContents(world.DimensionOverworld, 1, 64, 2)

	if _, exists := srv.containers[key]; exists {
		t.Fatalf("expected crafter runtime state to be removed")
	}
	if !container.closed {
		t.Fatalf("expected crafter container to be marked closed")
	}
	if viewer.connContainer() != nil {
		t.Fatalf("expected viewer connContainer to be cleared")
	}
	if len(srv.items) != 1 {
		t.Fatalf("expected 1 dropped item entity, got %d", len(srv.items))
	}
	for _, e := range srv.items {
		if !e.Stack.Equal(stack) {
			t.Fatalf("unexpected dropped stack: got %+v want %+v", e.Stack, stack)
		}
	}
}

func TestSecurityR3GameplayVehicleDeadAndSpectatorGuards(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
		vehicles: map[int32]*vehicle{
			10: {ID: 10, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, Storage: make([]item.Stack, 27)},
		},
		mobs: map[int32]*mob{
			20: {ID: 20, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, Tamed: true, Chest: true},
		},
	}

	dead := newTestSession([16]byte{4}, false)
	dead.dead.Store(true)
	dead.mountedVehicle.Store(20)

	spec := newTestSession([16]byte{5}, false)
	spec.gameMode.Store(uint32(config.GameModeSpectator))

	for _, tc := range []struct {
		name   string
		player *session
	}{
		{"dead", dead},
		{"spectator", spec},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if srv.tryMountVehicle(tc.player, 10) {
				t.Fatalf("expected tryMountVehicle to reject %s player", tc.name)
			}
			if srv.tryAttackVehicle(tc.player, 10) {
				t.Fatalf("expected tryAttackVehicle to reject %s player", tc.name)
			}
			if srv.tryOpenVehicleContainer(tc.player, 10) {
				t.Fatalf("expected tryOpenVehicleContainer to reject %s player", tc.name)
			}
			if srv.openChestedMobContainer(tc.player, 20) {
				t.Fatalf("expected openChestedMobContainer to reject %s player", tc.name)
			}
		})
	}
	// Must not panic or trigger jump when dead.
	srv.handleStartRidingJump(dead, 20, 100)
}

func TestSecurityR3GameplayLecternPageButtonsRequireValidState(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	player := newTestSession([16]byte{6}, false)
	state := &lecternState{
		dim:   world.DimensionOverworld,
		pos:   [3]int{0, 64, 0},
		page:  0,
		pages: 5,
	}
	player.setLectern(state)

	srv.handleLecternButton(player, lecternButtonNext)
	srv.handleLecternButton(player, lecternPageJumpStart+3)
	srv.handleLecternButton(player, lecternButtonPrev)

	page, _ := state.pageInfo()
	if page != 0 {
		t.Fatalf("expected invalid lectern to ignore page changes, got page %d", page)
	}
}

func TestSecurityR3GameplayVehiclePlaceOutOfBoundsDirection(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	player := newTestSession([16]byte{7}, false)
	if srv.tryPlaceVehicleItem(player, nil, world.DimensionOverworld, "minecraft:oak_boat", protocol.UseItemOn{Direction: 99}) {
		t.Fatalf("expected out-of-bounds direction to return false")
	}
	if srv.tryPlaceVehicleItem(player, nil, world.DimensionOverworld, "minecraft:oak_boat", protocol.UseItemOn{Direction: -1}) {
		t.Fatalf("expected negative direction to return false")
	}
}
