//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/world"
)

// TestVanillaLevelDatDragonFightAndGatewaysRoundTrip 验证原版 level.dat 的
// Data.DragonFight（DragonKilled/PreviouslyKilled/Gateways）双向映射：
//   - 保存时镜像进 level.dat，并保留原有未知原版字段（如 ExitPortalLocation）；
//   - 删除 level.json 后可仅凭 level.dat 完整恢复战斗状态与外岛折跃门列表；
//   - 兼容旧版 TagList（[]any）与 1.20+ TagIntArray（[]int32）两种 Gateways 编码。
func TestVanillaLevelDatDragonFightAndGatewaysRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir

	existing, err := mcnbt.Encode(mcnbt.Compound{"Data": mcnbt.Compound{
		"LevelName": "end_world",
		"DragonFight": mcnbt.Compound{
			"NeedsStateScanning": int8(0),
			"ExitPortalLocation": mcnbt.Compound{"X": int32(0), "Y": int32(64), "Z": int32(0)},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "level.dat"), existing, 0o644); err != nil {
		t.Fatal(err)
	}

	saved := &Server{config: cfg}
	saved.rules.reset()
	saved.dragonFightMu.Lock()
	saved.dragonKilled = true
	saved.dragonPreviouslyKilled = true
	saved.dragonGateways = []int{0, 3, 7, 19}
	saved.dragonFightMu.Unlock()

	if err := saved.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState: %v", err)
	}
	data, err := readVanillaLevelDat(dir)
	if err != nil {
		t.Fatalf("readVanillaLevelDat: %v", err)
	}
	df, ok := data["DragonFight"].(mcnbt.Compound)
	if !ok {
		t.Fatalf("level.dat 缺少 DragonFight: %v", data["DragonFight"])
	}
	if df["DragonKilled"] != int8(1) || df["PreviouslyKilled"] != int8(1) {
		t.Fatalf("DragonFight 标志错误: killed=%v prev=%v", df["DragonKilled"], df["PreviouslyKilled"])
	}
	wantInt32 := []int32{0, 3, 7, 19}
	if got, ok := df["Gateways"].([]int32); !ok || !reflect.DeepEqual(got, wantInt32) {
		t.Fatalf("Gateways = %#v, want %#v", df["Gateways"], wantInt32)
	}
	if _, ok := df["ExitPortalLocation"].(mcnbt.Compound); !ok {
		t.Fatal("保存 level.dat 时丢失了原有未知字段 ExitPortalLocation")
	}
	if df["NeedsStateScanning"] != int8(0) {
		t.Fatalf("NeedsStateScanning = %v, want 0", df["NeedsStateScanning"])
	}

	// 删除 level.json，验证仅靠 level.dat 恢复。
	if err := os.Remove(filepath.Join(dir, levelFileName)); err != nil {
		t.Fatal(err)
	}
	loaded := &Server{config: cfg}
	loaded.rules.reset()
	if err := loaded.loadLevelState(); err != nil {
		t.Fatalf("loadLevelState(level.dat): %v", err)
	}
	loaded.dragonFightMu.Lock()
	gotKilled := loaded.dragonKilled
	gotPrev := loaded.dragonPreviouslyKilled
	gotGateways := append([]int(nil), loaded.dragonGateways...)
	loaded.dragonFightMu.Unlock()
	if !gotKilled || !gotPrev || !reflect.DeepEqual(gotGateways, []int{0, 3, 7, 19}) {
		t.Fatalf("从 level.dat 恢复失败: killed=%v prev=%v gateways=%v", gotKilled, gotPrev, gotGateways)
	}

	// 兼容旧版 TagList 格式的 Gateways。
	legacyDat, err := mcnbt.Encode(mcnbt.Compound{"Data": mcnbt.Compound{
		"DragonFight": mcnbt.Compound{
			"DragonKilled":     int8(0),
			"PreviouslyKilled": int8(1),
			"Gateways":         []any{int32(2), int32(9)},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "level.dat"), legacyDat, 0o644); err != nil {
		t.Fatal(err)
	}
	legacyLoaded := &Server{config: cfg}
	legacyLoaded.rules.reset()
	if err := legacyLoaded.loadLevelState(); err != nil {
		t.Fatalf("loadLevelState(legacy level.dat): %v", err)
	}
	legacyLoaded.dragonFightMu.Lock()
	legacyKilled := legacyLoaded.dragonKilled
	legacyPrev := legacyLoaded.dragonPreviouslyKilled
	legacyGateways := append([]int(nil), legacyLoaded.dragonGateways...)
	legacyLoaded.dragonFightMu.Unlock()
	if legacyKilled || !legacyPrev || !reflect.DeepEqual(legacyGateways, []int{2, 9}) {
		t.Fatalf("旧版 TagList Gateways 恢复失败: killed=%v prev=%v gateways=%v",
			legacyKilled, legacyPrev, legacyGateways)
	}
}

// TestBundleSelectionInSpecializedWindows 验证所有带玩家物品栏的专用窗口
// （工作台、末影箱、切石机、锻造台、铁砧、砂轮机、附魔台、织布机、制图台）
// 均可正确映射收纳袋选中槽位，且机器槽位与讲台窗口返回 false。
func TestBundleSelectionInSpecializedWindows(t *testing.T) {
	cases := []struct {
		name        string
		setup       func(s *session)
		playerStart int
		noPlayerInv bool
	}{
		{name: "crafting_table", setup: func(s *session) { s.setOpenCraft(newCraftingState(3)) }, playerStart: 10},
		{name: "ender_chest", setup: func(s *session) { s.setOpenEnder(true) }, playerStart: 27},
		{name: "stonecutter", setup: func(s *session) { s.setStonecutter(&stonecutterState{}) }, playerStart: 2},
		{name: "smithing", setup: func(s *session) { s.setSmithing(&smithingState{}) }, playerStart: 4},
		{name: "anvil", setup: func(s *session) { s.setAnvil(&anvilState{}) }, playerStart: 3},
		{name: "grindstone", setup: func(s *session) { s.setGrindstone(&grindstoneState{}) }, playerStart: 3},
		{name: "enchanting", setup: func(s *session) { s.setEnchanting(&enchantingState{}) }, playerStart: 2},
		{name: "loom", setup: func(s *session) { s.setLoom(&loomState{}) }, playerStart: loomResultSlot + 1},
		{name: "cartography", setup: func(s *session) { s.setCartography(&cartographyState{}) }, playerStart: cartographyResultSlot + 1},
		{name: "lectern", setup: func(s *session) { s.setLectern(&lecternState{}) }, noPlayerInv: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &session{}
			tc.setup(s)

			if tc.noPlayerInv {
				for slot := int32(0); slot < 40; slot++ {
					if inv, ok := s.bundleSelectionInventorySlot(slot); ok {
						t.Fatalf("lectern slot %d should not map to inventory (got %d)", slot, inv)
					}
				}
				return
			}

			// 机器自身槽位必须拒绝。
			for slot := int32(0); slot < int32(tc.playerStart); slot++ {
				if inv, ok := s.bundleSelectionInventorySlot(slot); ok {
					t.Fatalf("machine slot %d unexpectedly mapped to inv %d", slot, inv)
				}
			}
			// 主背包第一格（offset 0 -> item.SlotMainStart = 9）。
			inv, ok := s.bundleSelectionInventorySlot(int32(tc.playerStart))
			if !ok || inv != item.SlotMainStart {
				t.Fatalf("main start slot %d -> (%d, %v), want (%d, true)", tc.playerStart, inv, ok, item.SlotMainStart)
			}
			// 快捷栏第一格（offset 27 -> 0）。
			inv, ok = s.bundleSelectionInventorySlot(int32(tc.playerStart + 27))
			if !ok || inv != 0 {
				t.Fatalf("hotbar 0 slot %d -> (%d, %v), want (0, true)", tc.playerStart+27, inv, ok)
			}
			// 快捷栏末格（offset 35 -> 8）。
			inv, ok = s.bundleSelectionInventorySlot(int32(tc.playerStart + 35))
			if !ok || inv != 8 {
				t.Fatalf("hotbar 8 slot %d -> (%d, %v), want (8, true)", tc.playerStart+35, inv, ok)
			}
			// 越界槽位必须拒绝。
			if inv, ok := s.bundleSelectionInventorySlot(int32(tc.playerStart + 36)); ok {
				t.Fatalf("out-of-range slot %d unexpectedly mapped to inv %d", tc.playerStart+36, inv)
			}
		})
	}
}

// TestMultiPassengerVehicleAndMobDisconnectDeathRace 审计多乘客载具（双人船）与
// 多乘客坐骑（骆驼）在并发断线与死亡清理时的竞态安全性：
//   - 双人船主乘客断线后，后座乘客前移为主乘客且 mountedVehicle 保持有效；
//   - 并发断线与载具/坐骑死亡清理不会产生数据竞争，所有乘客 mountedVehicle 最终归零。
func TestMultiPassengerVehicleAndMobDisconnectDeathRace(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, addr := startWave4TestServer(t, cfg)

	c1 := joinAt(t, cfg, addr, "RiderOne")
	defer c1.Close()
	c2 := joinAt(t, cfg, addr, "RiderTwo")
	defer c2.Close()

	p1 := findSession(t, instance, "RiderOne")
	p2 := findSession(t, instance, "RiderTwo")
	if p1 == nil || p2 == nil {
		t.Fatal("failed to find joined sessions")
	}

	// 1. 双人船：主乘客断线，后座自动前移。
	boatTypeID, ok := instance.vehicleTypeID("oak_boat")
	if !ok {
		t.Fatal("missing oak_boat entity type")
	}
	boat := &vehicle{
		ID:       9101,
		UUID:     newEntityUUID(),
		TypeID:   boatTypeID,
		Kind:     vehicleBoat,
		ItemName: "minecraft:oak_boat",
		Dim:      world.DimensionOverworld,
		X:        0, Y: 65, Z: 0,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[boat.ID] = boat
	f26VehicleAddPassenger(boat, p1)
	f26VehicleAddPassenger(boat, p2)
	p1.mountedVehicle.Store(boat.ID)
	p2.mountedVehicle.Store(boat.ID)
	instance.entityMu.Unlock()

	instance.clearVehiclePassenger(p1)
	if p1.mountedVehicle.Load() != 0 {
		t.Fatalf("p1 mountedVehicle = %d, want 0", p1.mountedVehicle.Load())
	}
	if p2.mountedVehicle.Load() != boat.ID {
		t.Fatalf("p2 mountedVehicle = %d, want %d", p2.mountedVehicle.Load(), boat.ID)
	}
	instance.entityMu.Lock()
	promoted := boat.Passenger == p2 && boat.Passenger2 == nil
	instance.entityMu.Unlock()
	if !promoted {
		t.Fatal("boat rear passenger was not promoted to front seat after driver disconnect")
	}
	instance.clearVehiclePassenger(p2)
	if p2.mountedVehicle.Load() != 0 {
		t.Fatalf("p2 mountedVehicle = %d, want 0", p2.mountedVehicle.Load())
	}

	// 2. 双人坐骑（骆驼）：并发断线与死亡清理，验证零数据竞争且状态归零。
	camel := instance.addMob(world.DimensionOverworld, mobCamel, 2, 65, 2)
	if camel == nil {
		t.Fatal("failed to spawn camel")
	}
	instance.entityMu.Lock()
	camel.Passenger = p1
	camel.Passenger2 = p2
	p1.mountedVehicle.Store(camel.ID)
	p2.mountedVehicle.Store(camel.ID)
	camel.Health = 0
	camel.Dead = true
	instance.entityMu.Unlock()

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		instance.clearVehiclePassenger(p1)
	}()
	go func() {
		defer wg.Done()
		instance.clearVehiclePassenger(p2)
	}()
	go func() {
		defer wg.Done()
		instance.tickMobs(instance.playerSnapshot())
	}()
	wg.Wait()

	if p1.mountedVehicle.Load() != 0 || p2.mountedVehicle.Load() != 0 {
		t.Fatalf("mountedVehicle after concurrent disconnect/death = (%d, %d), want (0, 0)",
			p1.mountedVehicle.Load(), p2.mountedVehicle.Load())
	}
	instance.entityMu.Lock()
	stillMounted := camel.Passenger != nil || camel.Passenger2 != nil
	instance.entityMu.Unlock()
	if stillMounted {
		t.Fatal("camel still has passengers after concurrent disconnect and death tick")
	}
}
