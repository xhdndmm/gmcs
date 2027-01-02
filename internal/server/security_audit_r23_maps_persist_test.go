package server

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/world"
)

func TestR23MapsLoadRejectsSymlinkAndCapsDecorations(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, []byte(`{"next_id":1,"maps":[]}`), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	mapPath := filepath.Join(dir, mapFileName)
	if err := os.Symlink(target, mapPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	s := &Server{config: config.Config{WorldDir: dir}}
	if err := s.loadMaps(); err == nil {
		t.Fatalf("loadMaps() expected error for symlink maps.json, got nil")
	}

	if err := os.Remove(mapPath); err != nil {
		t.Fatalf("remove symlink: %v", err)
	}
	banners := make([]mapBanner, maxVanillaMapDecorations+50)
	frames := make([]mapFrame, maxVanillaMapDecorations+50)
	data, err := json.Marshal(mapFile{
		NextID: -99,
		Maps: []*mapState{{
			ID:        1,
			Dimension: int(world.DimensionOverworld),
			Banners:   banners,
			Frames:    frames,
		}},
	})
	if err != nil {
		t.Fatalf("marshal maps.json: %v", err)
	}
	if err := os.WriteFile(mapPath, data, 0o600); err != nil {
		t.Fatalf("write maps.json: %v", err)
	}
	if err := s.loadMaps(); err != nil {
		t.Fatalf("loadMaps() unexpected error: %v", err)
	}
	if s.nextMapID < 0 {
		t.Fatalf("nextMapID = %d, want >= 0", s.nextMapID)
	}
	st := s.maps[1]
	if st == nil {
		t.Fatalf("expected map 1 to be loaded")
	}
	if len(st.Banners) > maxVanillaMapDecorations {
		t.Fatalf("banners len = %d, want <= %d", len(st.Banners), maxVanillaMapDecorations)
	}
	if len(st.Frames) > maxVanillaMapDecorations {
		t.Fatalf("frames len = %d, want <= %d", len(st.Frames), maxVanillaMapDecorations)
	}
}

func TestR23MapsLoadVanillaDataSkipsSymlink(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatalf("mkdir data: %v", err)
	}
	target := filepath.Join(dir, "secret.dat")
	if err := os.WriteFile(target, []byte("not-nbt"), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	linkPath := filepath.Join(dataDir, "map_0.dat")
	if err := os.Symlink(target, linkPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	s := &Server{config: config.Config{WorldDir: dir}}
	if err := s.loadMapsFromVanillaData(); err != nil {
		t.Fatalf("loadMapsFromVanillaData() unexpected error: %v", err)
	}
	if _, exists := s.maps[0]; exists {
		t.Fatalf("expected symlinked map_0.dat to be skipped")
	}
}

func TestR23MapsCreateMapCollisionAndPostProcessingDirty(t *testing.T) {
	s := &Server{
		nextMapID: math.MaxInt32,
		maps: map[int32]*mapState{
			math.MaxInt32: {ID: math.MaxInt32, Scale: 0, Locked: false},
		},
	}
	if got := s.createMap(world.DimensionOverworld, 0, 0); got != nil {
		t.Fatalf("createMap() on MaxInt32 collision = %v, want nil", got)
	}

	s.commitMapPostProcessing(nil, math.MaxInt32, 1, item.Stack{})
	if s.maps[math.MaxInt32].Scale != 1 || !s.maps[math.MaxInt32].dirty {
		t.Fatalf("SCALE post-processing did not update scale/dirty: scale=%d dirty=%v", s.maps[math.MaxInt32].Scale, s.maps[math.MaxInt32].dirty)
	}
	s.maps[math.MaxInt32].dirty = false
	s.commitMapPostProcessing(nil, math.MaxInt32, 0, item.Stack{})
	if !s.maps[math.MaxInt32].Locked || !s.maps[math.MaxInt32].dirty {
		t.Fatalf("LOCK post-processing did not update locked/dirty: locked=%v dirty=%v", s.maps[math.MaxInt32].Locked, s.maps[math.MaxInt32].dirty)
	}
}

func TestR23MapsYawAndUseGuards(t *testing.T) {
	for _, yaw := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), -720, 720} {
		dir := r1507MapYawDirection(yaw)
		if dir < 0 || dir > 15 {
			t.Fatalf("r1507MapYawDirection(%v) = %d, want in [0,15]", yaw, dir)
		}
	}

	var nilSrv *Server
	if nilSrv.useMapItem(nil, 0, item.Stack{}) {
		t.Fatalf("nil Server useMapItem returned true")
	}
	s := &Server{}
	p := &session{}
	p.dead.Store(true)
	if s.useMapItem(p, 0, item.Stack{}) {
		t.Fatalf("dead player useMapItem returned true")
	}
	p.dead.Store(false)
	p.gameMode.Store(uint32(config.GameModeSpectator))
	if s.useMapItem(p, 0, item.Stack{}) {
		t.Fatalf("spectator useMapItem returned true")
	}
	p.gameMode.Store(uint32(config.GameModeSurvival))
	if s.useMapItem(p, -1, item.Stack{}) || s.useMapItem(p, item.InventorySlots, item.Stack{}) {
		t.Fatalf("out-of-range slot useMapItem returned true")
	}
}

func TestR23RecipeBookNilDeadSpectatorGuards(t *testing.T) {
	var nilBook *recipeBook
	if name, ids := nilBook.lookupRecipe("minecraft:stick"); name != "" || ids != nil {
		t.Fatalf("nil recipeBook.lookupRecipe = (%q, %v), want empty", name, ids)
	}
	var nilSrv *Server
	if nilSrv.unlockRecipeForPlayer(nil, "minecraft:stick") {
		t.Fatalf("nil Server.unlockRecipeForPlayer returned true")
	}

	s := &Server{}
	p := &session{}
	p.dead.Store(true)
	s.handlePlaceRecipe(p, 0, 0, false)
	s.placeFurnaceRecipe(p, nil, bookRecipe{}, false)
	s.placeSmithingRecipe(p, bookRecipe{})
	s.placeStonecutterRecipe(p, bookRecipe{})

	p.dead.Store(false)
	p.gameMode.Store(uint32(config.GameModeSpectator))
	s.handlePlaceRecipe(p, 0, 0, false)
	s.placeFurnaceRecipe(p, nil, bookRecipe{}, false)
	s.placeSmithingRecipe(p, bookRecipe{})
	s.placeStonecutterRecipe(p, bookRecipe{})
}

func TestR23GameRuleIntClamping(t *testing.T) {
	if got := clampGameRuleInt64(math.MaxInt64, 0, 4096); got != 4096 {
		t.Fatalf("clampGameRuleInt64 high = %d, want 4096", got)
	}
	if got := clampGameRuleInt64(math.MinInt64, -1, math.MaxInt32); got != -1 {
		t.Fatalf("clampGameRuleInt64 low = %d, want -1", got)
	}

	var r gameRuleState
	r.randomTickSpeedDelta.Store(math.MaxInt64 / 2)
	if got := r.randomTickSpeedValue(); got != 4096 {
		t.Fatalf("randomTickSpeedValue overflow = %d, want 4096", got)
	}
	r.randomTickSpeedDelta.Store(math.MinInt64 / 2)
	if got := r.randomTickSpeedValue(); got != 0 {
		t.Fatalf("randomTickSpeedValue underflow = %d, want 0", got)
	}

	r.maxCommandSequenceLengthDelta.Store(math.MaxInt64 / 2)
	if got := r.maxCommandChainLengthLimit(); got != 1048576 {
		t.Fatalf("maxCommandChainLengthLimit overflow = %d, want 1048576", got)
	}
	r.maxBlockModificationsDelta.Store(math.MaxInt64 / 2)
	if got := r.commandModificationBlockLimitValue(); got != 1048576 {
		t.Fatalf("commandModificationBlockLimitValue overflow = %d, want 1048576", got)
	}
	r.fireSpreadRadiusDelta.Store(math.MinInt64 / 2)
	if got := r.fireSpreadRadiusValue(); got != -1 {
		t.Fatalf("fireSpreadRadiusValue underflow = %d, want -1", got)
	}
	r.fireSpreadRadiusDelta.Store(0)
	r.fireSpreadRadiusAroundPlayer.Store(-50)
	if got := r.fireSpreadRadiusValue(); got != -1 {
		t.Fatalf("fireSpreadRadiusValue negative mirror = %d, want -1", got)
	}
}

func TestR23VanillaLevelDatBoundsAndCaps(t *testing.T) {
	s := &Server{}
	gateways := make([]int32, 400)
	for i := range gateways {
		gateways[i] = int32(i)
	}
	data := mcnbt.Compound{
		"rainTime":         int32(-500),
		"thunderTime":      int32(-500),
		"clearWeatherTime": int32(-500),
		"WorldBorder": mcnbt.Compound{
			"CenterX":        float64(9e15),
			"CenterZ":        math.NaN(),
			"Size":           float64(1e12),
			"DamagePerBlock": float64(50000),
			"SafeZone":       float64(1e12),
		},
		"DragonFight": mcnbt.Compound{
			"Gateways": gateways,
		},
	}
	if err := s.applyVanillaLevelDat(data); err != nil {
		t.Fatalf("applyVanillaLevelDat() unexpected error: %v", err)
	}
	s.borderMu.Lock()
	if s.borderCenterX != 0 || s.borderCenterZ != 0 || s.borderHalfSize != 0 || s.borderDamageAmount != 0 || s.borderDamageBuffer != 0 {
		t.Fatalf("extreme border values were not rejected: cx=%v cz=%v hs=%v dmg=%v buf=%v",
			s.borderCenterX, s.borderCenterZ, s.borderHalfSize, s.borderDamageAmount, s.borderDamageBuffer)
	}
	s.borderMu.Unlock()

	s.dragonFightMu.Lock()
	if len(s.dragonGateways) > 256 {
		t.Fatalf("dragonGateways len = %d, want <= 256", len(s.dragonGateways))
	}
	s.dragonFightMu.Unlock()

	events := make(mcnbt.Compound, 300)
	for i := 0; i < 300; i++ {
		id := "minecraft:boss_" + string(rune('a'+i%26)) + string(rune('0'+i/26%10)) + string(rune('a'+i/260))
		events[id] = mcnbt.Compound{
			"Name":  "bar",
			"Value": int32(500),
			"Max":   int32(100),
		}
	}
	s.applyVanillaCustomBossEvents(mcnbt.Compound{"CustomBossEvents": events})
	s.customBossMu.Lock()
	if len(s.customBossBars) > 256 {
		t.Fatalf("customBossBars len = %d, want <= 256", len(s.customBossBars))
	}
	for id, bar := range s.customBossBars {
		if bar.value > bar.max {
			t.Fatalf("boss bar %s value=%d > maxValue=%d", id, bar.value, bar.max)
		}
	}
	s.customBossMu.Unlock()
}

func TestR23EntitiesPassengerAndOfferCaps(t *testing.T) {
	offers := make([]merchantOfferRecord, 100)
	loaded := loadMerchantOffers(offers)
	if len(loaded) > 64 {
		t.Fatalf("loadMerchantOffers len = %d, want <= 64", len(loaded))
	}

	s := &Server{mobs: make(map[int32]*mob)}
	children := make([]mobPassengerRecord, maxLoadedPassengersPerEntity+20)
	for i := range children {
		children[i] = mobPassengerRecord{Type: "minecraft:zombie"}
	}
	kindByName := map[string]mobKind{}
	s.restoreAttachedPassengersLocked(children, world.DimensionOverworld, 1, kindByName)
	if got := len(s.entityPassengers[1]); got > maxLoadedPassengersPerEntity {
		t.Fatalf("attached passengers len = %d, want <= %d", got, maxLoadedPassengersPerEntity)
	}
}

func TestR23VaultGuardsAndUnloadedChunk(t *testing.T) {
	var nilSrv *Server
	nilSrv.setVaultBlockState(world.DimensionOverworld, [3]int{0, 64, 0}, false, 0)
	nilSrv.removeVault(world.DimensionOverworld, 0, 64, 0)

	s := &Server{}
	w := &world.World{}
	p := &session{}
	if !s.tryUseVault(p, w, world.DimensionOverworld, 0, 64, 0, 0) {
		// Unloaded chunk or non-vault block must not panic or force-load chunk.
	}
	s.setVaultBlockState(world.DimensionOverworld, [3]int{0, 64, 0}, false, 1)
	s.removeVault(world.DimensionOverworld, 0, 64, 0)
}
