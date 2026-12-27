//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestDataStorageGetMergeModifyRemoveAndPersistence 验证 /data storage 的
// get（含缩放）、merge、modify（set/append/prepend/insert/from storage）、remove
// 以及跨重启 data_storage.json 持久化。
func TestDataStorageGetMergeModifyRemoveAndPersistence(t *testing.T) {
	worldDir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Op"}
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	t.Cleanup(func() { _ = s.testWorld().Close() })

	buf := &bytes.Buffer{}
	op := &session{server: s, writer: buf, name: "Op", uuid: [16]byte{1}, entityID: 1}
	op.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	op.joined.Store(true)
	src := commandSource{dim: world.DimensionOverworld, x: 0.5, y: 64, z: 0.5}

	run := func(arg string) string {
		buf.Reset()
		s.handleDataCommand(op, src, arg)
		return buf.String()
	}

	if out := run(`merge storage demo:ns {score:10,items:["a","b"],nested:{k:"v"}}`); !strings.Contains(out, "Modified storage demo:ns") {
		t.Fatalf("merge failed: %q", out)
	}
	if out := run(`get storage demo:ns score 2.5`); !strings.Contains(out, "25") {
		t.Fatalf("scaled get expected 25, got %q", out)
	}
	run(`modify storage demo:ns items append value "c"`)
	run(`modify storage demo:ns items prepend value "z"`)
	run(`modify storage demo:ns items insert 2 value "mid"`)
	run(`modify storage demo:ns copied set from storage demo:ns items[-1]`)
	run(`remove storage demo:ns nested.k`)

	if out := run(`get storage demo:ns items`); !strings.Contains(out, `["z", "a", "mid", "b", "c"]`) {
		t.Fatalf("unexpected items list: %q", out)
	}
	if out := run(`get storage demo:ns copied`); !strings.Contains(out, `"c"`) {
		t.Fatalf("unexpected copied value: %q", out)
	}
	if out := run(`get storage demo:ns nested`); !strings.Contains(out, `{}`) {
		t.Fatalf("expected nested to be empty after remove, got %q", out)
	}

	// 重启新服务器验证 data_storage.json 持久化恢复
	_ = s.testWorld().Close()
	s2, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("restarted newServer failed: %v", err)
	}
	t.Cleanup(func() { _ = s2.testWorld().Close() })

	buf2 := &bytes.Buffer{}
	op2 := &session{server: s2, writer: buf2, name: "Op", uuid: [16]byte{1}, entityID: 1}
	s2.handleDataCommand(op2, src, `get storage demo:ns copied`)
	if !strings.Contains(buf2.String(), `"c"`) {
		t.Fatalf("expected persisted storage copied=\"c\" after restart, got %q", buf2.String())
	}
}

// TestActiveRaidPersistenceAndRaiderUUIDRebinding 验证进行中袭击通过 raids.json
// 持久化，服务器重启后恢复袭击状态并按 UUID 重新绑定存活袭击者。
func TestActiveRaidPersistenceAndRaiderUUIDRebinding(t *testing.T) {
	worldDir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}

	raiderUUID := newEntityUUID()
	raider := &mob{
		ID:     s.entityIDs.Add(1),
		UUID:   raiderUUID,
		Kind:   mobPillager,
		Dim:    world.DimensionOverworld,
		X:      12.5,
		Y:      64,
		Z:      12.5,
		Health: 24,
	}
	s.entityMu.Lock()
	if s.mobs == nil {
		s.mobs = make(map[int32]*mob)
	}
	s.mobs[raider.ID] = raider
	s.entityMu.Unlock()

	s.raidMu.Lock()
	if s.raids == nil {
		s.raids = make(map[int32]*raidState)
	}
	s.raidSeq = 3
	s.raids[3] = &raidState{
		ID:           3,
		UUID:         newEntityUUID(),
		Dim:          world.DimensionOverworld,
		CenterX:      8.5,
		CenterY:      64,
		CenterZ:      8.5,
		BadOmenLevel: 2,
		Wave:         1,
		MobIDs:       map[int32]struct{}{raider.ID: {}},
		Delay:        40,
	}
	s.raidMu.Unlock()

	if err := s.saveEntities(); err != nil {
		t.Fatalf("saveEntities failed: %v", err)
	}
	if err := s.saveRaids(); err != nil {
		t.Fatalf("saveRaids failed: %v", err)
	}
	_ = s.testWorld().Close()

	// 重启新服务器并验证袭击和袭击者 UUID 重绑定
	s2, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("restarted newServer failed: %v", err)
	}
	t.Cleanup(func() { _ = s2.testWorld().Close() })

	s2.raidMu.Lock()
	restored := s2.raids[3]
	s2.raidMu.Unlock()
	if restored == nil {
		t.Fatal("expected active raid ID 3 to be restored after restart")
	}
	if restored.Wave != 1 || restored.BadOmenLevel != 2 || restored.Delay != 40 {
		t.Fatalf("unexpected restored raid fields: %+v", restored)
	}
	if len(restored.MobIDs) != 1 {
		t.Fatalf("expected 1 rebound raider mob ID, got %d", len(restored.MobIDs))
	}
	for id := range restored.MobIDs {
		s2.entityMu.Lock()
		m := s2.mobs[id]
		s2.entityMu.Unlock()
		if m == nil || m.UUID != raiderUUID {
			t.Fatalf("rebound mob %d UUID mismatch", id)
		}
	}
}

// TestDragonFightStatePersistenceAndFirstKillFlag 验证末影龙击杀后 dragon_fight
// 状态写入 level.json 并在重启后恢复（PreviouslyKilled=true，后续击杀不再视为首杀）。
func TestDragonFightStatePersistenceAndFirstKillFlag(t *testing.T) {
	worldDir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}

	d := &dragonEntity{
		ID:             s.entityIDs.Add(1),
		UUID:           newEntityUUID(),
		X:              0,
		Y:              70,
		Z:              0,
		DeathTicks:     dragonDeathAnimationTicks - 1,
		DeathXP:        12000,
		DeathFirstKill: true,
	}
	s.entityMu.Lock()
	_ = s.tickDragonDeathLocked(d, nil)
	s.entityMu.Unlock()

	if err := s.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState failed: %v", err)
	}
	_ = s.testWorld().Close()

	s2, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("restarted newServer failed: %v", err)
	}
	t.Cleanup(func() { _ = s2.testWorld().Close() })

	s2.dragonFightMu.Lock()
	killed := s2.dragonKilled
	prev := s2.dragonPreviouslyKilled
	gates := len(s2.dragonGateways)
	s2.dragonFightMu.Unlock()
	if !killed || !prev || gates != 1 {
		t.Fatalf("restored dragonFight = (killed=%v, prev=%v, gates=%d), want (true, true, 1)", killed, prev, gates)
	}
}
