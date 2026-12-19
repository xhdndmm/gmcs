//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"gmcs/internal/world"
)

// TestNeutralMobAITrace 是 Phase 3.3 中立/防御型生物迁移的行为基线。
// 与 passive trace 一样只驱动 tickMobs，golden 在迁移前录制。
//
// 更新：UPDATE_NEUTRAL_TRACE=1 go test ./internal/server -run TestNeutralMobAITrace
func TestNeutralMobAITrace(t *testing.T) {
	scenarios := []passiveTraceScenario{
		{name: "panda_aggressive", ticks: 120, setup: tracePandaAggressive},
		{name: "polar_bear_angry", ticks: 120, setup: tracePolarBearAngry},
		{name: "goat_ram", ticks: 120, setup: traceGoatRam},
		{name: "wolf_angry", ticks: 120, setup: traceWolfAngry},
		{name: "wolf_tamed", ticks: 120, setup: traceWolfTamed},
		{name: "bee_angry", ticks: 120, setup: traceBeeAngry},
		{name: "bee_idle", ticks: 120, setup: traceBeeIdle},
		{name: "iron_golem_angry", ticks: 120, setup: traceIronGolemAngry},
		{name: "iron_golem_patrol", ticks: 120, setup: traceIronGolemPatrol},
		{name: "snow_golem_angry", ticks: 120, setup: traceSnowGolemAngry},
		{name: "llama_spit", ticks: 120, setup: traceLlamaSpit},
	}

	update := os.Getenv("UPDATE_NEUTRAL_TRACE") == "1"
	got := make(map[string]string, len(scenarios))
	for _, scenario := range scenarios {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			instance, _ := scenario.setup(t)
			instance.randState.Store(aiTraceSeed)
			h := fnv.New64a()
			for tick := 0; tick < scenario.ticks; tick++ {
				instance.tickMobs(instance.playerSnapshot())
				hashNeutralTrace(t, instance, h)
			}
			got[scenario.name] = fmt.Sprintf("%016x", h.Sum64())
		})
	}

	goldenPath := filepath.Join("testdata", "ai_neutral_trace.golden")
	if update {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(got))
		for name := range got {
			names = append(names, name)
		}
		sort.Strings(names)
		var out string
		for _, name := range names {
			out += fmt.Sprintf("%s %s\n", name, got[name])
		}
		if err := os.WriteFile(goldenPath, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated %s (%d scenarios)", goldenPath, len(got))
		return
	}
	want := readNeutralGolden(t, goldenPath)
	for name, gotHash := range got {
		if wantHash, ok := want[name]; ok && wantHash != gotHash {
			t.Fatalf("中立 AI trace %s changed: got %s, want %s", name, gotHash, wantHash)
		}
		if _, ok := want[name]; !ok {
			t.Fatalf("中立 AI trace %s missing from golden", name)
		}
	}
}

func readNeutralGolden(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 golden 失败: %v", err)
	}
	out := make(map[string]string)
	for _, line := range splitLines(string(data)) {
		var name, hash string
		if _, err := fmt.Sscanf(line, "%s %s", &name, &hash); err != nil {
			t.Fatalf("解析 golden 行 %q: %v", line, err)
		}
		out[name] = hash
	}
	return out
}

type neutralSnapshot struct {
	id               int32
	kind             mobKind
	x, y, z          float64
	yaw, pitch       float32
	health           float32
	baby, sitting    bool
	noAI             bool
	target           string
	angry            bool
	wasInRange       bool
	attackCooldown   int
	hurtCooldown     int
	panicTicks       int
	wanderTicks      int
	wanderX, wanderZ float64
	stuckTicks       int
	lookTicks        int
	lookTarget       int
	ramming          bool
	ramChargeTicks   int
	ramCooldown      int
	pandaVariant     uint8
	pandaHidden      uint8
	pandaFlags       uint8
	pandaHop         float64
	pathStep         int
	pathLen          int
	path3D           bool
}

func hashNeutralTrace(t *testing.T, instance *Server, h interface{ Write([]byte) (int, error) }) {
	t.Helper()
	instance.entityMu.Lock()
	ids := make([]int32, 0, len(instance.mobs))
	for id := range instance.mobs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	snaps := make([]neutralSnapshot, 0, len(ids))
	for _, id := range ids {
		m := instance.mobs[id]
		if m == nil {
			continue
		}
		lookTarget := 0
		if m.LookTarget != nil {
			lookTarget = 1
		}
		snaps = append(snaps, neutralSnapshot{
			id: id, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch,
			health: m.Health, baby: m.Baby, sitting: m.Sitting, noAI: m.NoAI,
			target: m.TargetName, angry: m.Angry, wasInRange: m.WasInRange,
			attackCooldown: m.AttackCooldown, hurtCooldown: m.HurtCooldown,
			panicTicks: m.PanicTicks, wanderTicks: m.WanderTicks,
			wanderX: m.WanderX, wanderZ: m.WanderZ, stuckTicks: m.StuckTicks,
			lookTicks: m.LookTicks, lookTarget: lookTarget,
			ramming: m.Ramming, ramChargeTicks: m.RamChargeTicks, ramCooldown: m.RamCooldown,
			pandaVariant: m.PandaVariant, pandaHidden: m.PandaHiddenVariant,
			pandaFlags: m.PandaFlags, pandaHop: m.PandaHopVelocity,
			pathStep: m.PathStep, pathLen: len(m.Path), path3D: m.Path3D,
		})
	}
	age := instance.worldAge.Load()
	instance.entityMu.Unlock()

	writeU64 := func(v uint64) {
		var buf [8]byte
		binary.LittleEndian.PutUint64(buf[:], v)
		_, _ = h.Write(buf[:])
	}
	writeBool := func(b bool) {
		if b {
			writeU64(1)
		} else {
			writeU64(0)
		}
	}
	writeU64(uint64(age))
	writeU64(uint64(len(snaps)))
	for _, s := range snaps {
		writeU64(uint64(s.id))
		writeU64(uint64(s.kind))
		writeU64(math.Float64bits(s.x))
		writeU64(math.Float64bits(s.y))
		writeU64(math.Float64bits(s.z))
		writeU64(uint64(math.Float32bits(s.yaw)))
		writeU64(uint64(math.Float32bits(s.pitch)))
		writeU64(uint64(math.Float32bits(s.health)))
		writeBool(s.baby)
		writeBool(s.sitting)
		writeBool(s.noAI)
		writeBool(s.angry)
		writeBool(s.wasInRange)
		writeBool(s.ramming)
		writeBool(s.path3D)
		writeU64(uint64(uint8(s.pandaVariant)))
		writeU64(uint64(uint8(s.pandaHidden)))
		writeU64(uint64(uint8(s.pandaFlags)))
		writeU64(math.Float64bits(s.pandaHop))
		for _, v := range []int{s.attackCooldown, s.hurtCooldown, s.panicTicks,
			s.wanderTicks, s.stuckTicks, s.lookTicks, s.lookTarget,
			s.ramChargeTicks, s.ramCooldown, s.pathStep, s.pathLen} {
			writeU64(uint64(int64(v)))
		}
		writeU64(math.Float64bits(s.wanderX))
		writeU64(math.Float64bits(s.wanderZ))
		writeU64(uint64(len(s.target)))
		_, _ = h.Write([]byte(s.target))
	}
}

func tracePandaAggressive(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TracePanda")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobPanda, px+6, py, pz)
	if m == nil {
		t.Fatal("生成熊猫失败")
	}
	instance.entityMu.Lock()
	m.PandaVariant = pandaGeneAggressive
	m.PandaHiddenVariant = pandaGeneNormal
	instance.entityMu.Unlock()
	return instance, player
}

func tracePolarBearAngry(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TracePolarBear")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobPolarBear, px+5, py, pz)
	if m == nil {
		t.Fatal("生成北极熊失败")
	}
	instance.entityMu.Lock()
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceGoatRam(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceGoat")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobGoat, px+6, py, pz)
	if m == nil {
		t.Fatal("生成山羊失败")
	}
	instance.entityMu.Lock()
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceWolfAngry(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceWolfAngry")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobWolf, px+5, py, pz)
	if m == nil {
		t.Fatal("生成狼失败")
	}
	instance.entityMu.Lock()
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceWolfTamed(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceWolfTamed")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobWolf, px+5, py, pz)
	if m == nil {
		t.Fatal("生成狼失败")
	}
	instance.entityMu.Lock()
	m.Tamed, m.Owner = true, player.name
	instance.entityMu.Unlock()
	return instance, player
}

func traceBeeAngry(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceBee")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobBee, px+5, py+2, pz)
	if m == nil {
		t.Fatal("生成蜜蜂失败")
	}
	instance.entityMu.Lock()
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceBeeIdle(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceBeeIdle")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobBee, px+5, py+2, pz); m == nil {
		t.Fatal("生成蜜蜂失败")
	}
	return instance, player
}

func traceIronGolemAngry(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceIronGolem")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobIronGolem, px+5, py, pz)
	if m == nil {
		t.Fatal("生成铁傀儡失败")
	}
	instance.entityMu.Lock()
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceIronGolemPatrol(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceGolem")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobIronGolem, px+5, py, pz); m == nil {
		t.Fatal("生成铁傀儡失败")
	}
	return instance, player
}

func traceSnowGolemAngry(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceSnowGolem")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobSnowGolem, px+5, py, pz)
	if m == nil {
		t.Fatal("生成雪傀儡失败")
	}
	instance.entityMu.Lock()
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceLlamaSpit(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceLlama")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobLlama, px+6, py, pz)
	if m == nil {
		t.Fatal("生成羊驼失败")
	}
	instance.entityMu.Lock()
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}
