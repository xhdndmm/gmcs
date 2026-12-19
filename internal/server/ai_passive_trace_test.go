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

type passiveTraceScenario struct {
	name  string
	ticks int
	setup func(t *testing.T) (*Server, *session)
}

// TestPassiveMobAITrace 是 Phase 3 被动生物迁移的行为基线。场景只驱动
// tickMobs，避开随机刻/天气等 map 迭代顺序对 RNG 的影响；golden 在迁移前
// 录制，迁移后必须逐 tick 完全一致。
//
// 更新：UPDATE_PASSIVE_TRACE=1 go test ./internal/server -run TestPassiveMobAITrace
func TestPassiveMobAITrace(t *testing.T) {
	scenarios := []passiveTraceScenario{
		{name: "cow_wander", ticks: 300, setup: traceCowWander},
		{name: "cow_panic", ticks: 120, setup: traceCowPanic},
		{name: "cow_follow", ticks: 200, setup: traceCowFollow},
		{name: "cow_breed", ticks: 1, setup: traceCowBreed},
		{name: "rabbit_hop", ticks: 120, setup: traceRabbitHop},
		{name: "strider_cold", ticks: 120, setup: traceStriderCold},
		{name: "fox_sleep", ticks: 120, setup: traceFoxSleep},
		{name: "wandering_trader", ticks: 120, setup: traceWanderingTrader},
		{name: "trader_llama", ticks: 120, setup: traceTraderLlama},
		{name: "turtle_swim", ticks: 120, setup: traceTurtleSwim},
		{name: "cod_water", ticks: 120, setup: traceCodWater},
		{name: "bat_wake", ticks: 120, setup: traceBat},
		{name: "happy_ghast", ticks: 120, setup: traceHappyGhast},
		{name: "sniffer", ticks: 120, setup: traceSniffer},
		{name: "armadillo", ticks: 120, setup: traceArmadillo},
		{name: "villager", ticks: 120, setup: traceVillager},
		{name: "cat_follow", ticks: 120, setup: traceCatFollow},
		{name: "ocelot_avoid", ticks: 120, setup: traceOcelotAvoid},
		{name: "parrot_tame", ticks: 120, setup: traceParrotTame},
	}

	update := os.Getenv("UPDATE_PASSIVE_TRACE") == "1"
	got := make(map[string]string, len(scenarios))
	for _, scenario := range scenarios {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			instance, _ := scenario.setup(t)
			instance.randState.Store(aiTraceSeed)
			h := fnv.New64a()
			for tick := 0; tick < scenario.ticks; tick++ {
				instance.tickMobs(instance.playerSnapshot())
				hashPassiveTrace(t, instance, h)
			}
			got[scenario.name] = fmt.Sprintf("%016x", h.Sum64())
		})
	}

	goldenPath := filepath.Join("testdata", "ai_passive_trace.golden")
	if update {
		var out string
		for _, scenario := range scenarios {
			out += fmt.Sprintf("%s %s\n", scenario.name, got[scenario.name])
		}
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated %s", goldenPath)
		return
	}

	wantRaw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("读取 golden 失败（先运行 UPDATE_PASSIVE_TRACE=1 生成）：%v", err)
	}
	want := make(map[string]string)
	for _, line := range splitLines(string(wantRaw)) {
		var name, hash string
		if _, err := fmt.Sscanf(line, "%s %s", &name, &hash); err == nil {
			want[name] = hash
		}
	}
	for _, scenario := range scenarios {
		if got[scenario.name] != want[scenario.name] {
			t.Fatalf("被动 AI 轨迹变化 %s: got %s, want %s", scenario.name, got[scenario.name], want[scenario.name])
		}
	}
}

func hashPassiveTrace(t *testing.T, instance *Server, h interface{ Write([]byte) (int, error) }) {
	t.Helper()
	instance.entityMu.Lock()
	ids := make([]int32, 0, len(instance.mobs))
	for id := range instance.mobs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	type passiveSnapshot struct {
		id                                 int32
		kind                               mobKind
		x, y, z                            float64
		yaw, pitch                         float32
		health                             float32
		baby, sitting, noAI                bool
		ageTicks, loveTicks, breedCooldown int
		panicTicks                         int
		panicX, panicZ                     float64
		wanderTicks                        int
		wanderX, wanderZ                   float64
		stuckTicks, lookTicks, lookTarget  int
		target                             string
		hurtCooldown, attackCooldown       int
		pathStep, pathLen                  int
		path3D                             bool
	}
	snaps := make([]passiveSnapshot, 0, len(ids))
	for _, id := range ids {
		m := instance.mobs[id]
		if m == nil {
			continue
		}
		lookTarget := 0
		if m.LookTarget != nil {
			lookTarget = 1
		}
		snaps = append(snaps, passiveSnapshot{
			id: id, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch,
			health: m.Health, baby: m.Baby, sitting: m.Sitting, noAI: m.NoAI,
			ageTicks: m.AgeTicks, loveTicks: m.LoveTicks, breedCooldown: m.BreedCooldown,
			panicTicks: m.PanicTicks, panicX: m.PanicX, panicZ: m.PanicZ,
			wanderTicks: m.WanderTicks, wanderX: m.WanderX, wanderZ: m.WanderZ,
			stuckTicks: m.StuckTicks, lookTicks: m.LookTicks, lookTarget: lookTarget,
			target: m.TargetName, hurtCooldown: m.HurtCooldown, attackCooldown: m.AttackCooldown,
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
	writeStr := func(s string) {
		writeU64(uint64(len(s)))
		_, _ = h.Write([]byte(s))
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
		for _, v := range []int{s.ageTicks, s.loveTicks, s.breedCooldown, s.panicTicks,
			s.wanderTicks, s.stuckTicks, s.lookTicks, s.lookTarget, s.hurtCooldown,
			s.attackCooldown, s.pathStep, s.pathLen} {
			writeU64(uint64(int64(v)))
		}
		writeU64(math.Float64bits(s.panicX))
		writeU64(math.Float64bits(s.panicZ))
		writeU64(math.Float64bits(s.wanderX))
		writeU64(math.Float64bits(s.wanderZ))
		writeStr(s.target)
		writeBool(s.path3D)
	}
}

func traceCowWander(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCowWander")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobCow, px+5, py, pz); m == nil {
		t.Fatal("生成牛失败")
	}
	return instance, player
}

func traceCowPanic(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCowPanic")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobCow, px+5, py, pz)
	if m == nil {
		t.Fatal("生成牛失败")
	}
	instance.entityMu.Lock()
	m.PanicTicks = mobPanicTicks
	m.PanicX, m.PanicZ = px, pz
	instance.entityMu.Unlock()
	return instance, player
}

func traceCowFollow(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCowFollow")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 14)
	adult := instance.addMob(world.DimensionOverworld, mobCow, px+8, py, pz)
	baby := instance.addMob(world.DimensionOverworld, mobCow, px+2, py, pz)
	if adult == nil || baby == nil {
		t.Fatal("生成牛失败")
	}
	// 成年牛保持静止且不消耗 RNG，幼牛跟随母牛；避免两只生物 map 迭代
	// 顺序影响轨迹。
	adult.NoAI = true
	baby.Baby = true
	baby.AgeTicks = 24000
	return instance, player
}

func traceCowBreed(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCowBreed")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	active := instance.addMob(world.DimensionOverworld, mobCow, px+4, py, pz)
	partner := instance.addMob(world.DimensionOverworld, mobCow, px+5, py, pz)
	if active == nil || partner == nil {
		t.Fatal("生成牛失败")
	}
	instance.entityMu.Lock()
	active.LoveTicks = mobLoveTicks
	partner.LoveTicks = mobLoveTicks
	partner.NoAI = true // 伙伴不参与 AI，保证产仔位置与 RNG 顺序确定
	instance.entityMu.Unlock()
	return instance, player
}

func traceRabbitHop(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceRabbitHop")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobRabbit, px+5, py, pz); m == nil {
		t.Fatal("生成兔子失败")
	}
	return instance, player
}

func traceStriderCold(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceStriderCold")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobStrider, px+5, py, pz); m == nil {
		t.Fatal("生成炽足兽失败")
	}
	return instance, player
}

func traceFoxSleep(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceFoxSleep")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	m := instance.addMob(world.DimensionOverworld, mobFox, px+5, py, pz)
	if m == nil {
		t.Fatal("生成狐狸失败")
	}
	instance.entityMu.Lock()
	m.FoxSleeping = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceWanderingTrader(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceWander")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobWanderingTrader, px+5, py, pz); m == nil {
		t.Fatal("生成流浪商人失败")
	}
	return instance, player
}

func traceTraderLlama(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceTraderLlama")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobTraderLlama, px+5, py, pz); m == nil {
		t.Fatal("生成商队羊驼失败")
	}
	return instance, player
}

func traceWaterPool(instance *Server, baseX, floorY, baseZ int) {
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		panic("missing water state")
	}
	for dx := 3; dx <= 8; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 1; dy <= 4; dy++ {
				instance.testWorld().SetBlock(baseX+dx, floorY+dy, baseZ+dz, water)
			}
		}
	}
}

func traceTurtleSwim(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceTurtleSwim")
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 10)
	traceWaterPool(instance, baseX, floorY, baseZ)
	if m := instance.addMob(world.DimensionOverworld, mobTurtle, px+5, py, pz); m == nil {
		t.Fatal("生成海龟失败")
	}
	return instance, player
}

func traceCodWater(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCodWater")
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 10)
	traceWaterPool(instance, baseX, floorY, baseZ)
	if m := instance.addMob(world.DimensionOverworld, mobCod, px+5, py, pz); m == nil {
		t.Fatal("生成鳕鱼失败")
	}
	return instance, player
}

func traceBat(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceBat")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobBat, px+5, py+2, pz); m == nil {
		t.Fatal("生成蝙蝠失败")
	}
	return instance, player
}

func traceHappyGhast(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceHappyGhast")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobHappyGhast, px+5, py+3, pz); m == nil {
		t.Fatal("生成快乐恶魂失败")
	}
	return instance, player
}

func traceSniffer(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceSniffer")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobSniffer, px+5, py, pz); m == nil {
		t.Fatal("生成嗅探兽失败")
	}
	return instance, player
}

func traceArmadillo(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceArmadillo")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobArmadillo, px+5, py, pz); m == nil {
		t.Fatal("生成犰狳失败")
	}
	return instance, player
}

func traceVillager(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceVillager")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobVillager, px+5, py, pz); m == nil {
		t.Fatal("生成村民失败")
	}
	return instance, player
}

func traceCatFollow(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCatFollow")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobCat, px+5, py, pz)
	if m == nil {
		t.Fatal("生成猫失败")
	}
	instance.entityMu.Lock()
	m.Tamed, m.Owner = true, player.name
	instance.entityMu.Unlock()
	return instance, player
}

func traceOcelotAvoid(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceOcelot")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobOcelot, px+2, py, pz); m == nil {
		t.Fatal("生成豹猫失败")
	}
	return instance, player
}

func traceParrotTame(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceParrot")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobParrot, px+5, py+2, pz)
	if m == nil {
		t.Fatal("生成鹦鹉失败")
	}
	instance.entityMu.Lock()
	m.Tamed, m.Owner = true, player.name
	instance.entityMu.Unlock()
	return instance, player
}
