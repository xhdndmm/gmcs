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

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// aiTraceSeed 是轨迹测试固定的随机种子：测试通过 instance.tick() 手动驱动，
// 背景 tick/天气/刷怪均已关闭，因此同一场景应逐 tick 完全可复现。
const aiTraceSeed = uint64(0x9E3779B97F4A7C15)

type aiTraceScenario struct {
	name  string
	ticks int
	setup func(t *testing.T) (*Server, *session)
}

// TestMobAITrace 记录若干 AI 场景的逐 tick 状态哈希。它是 Phase 1 架构重构的
// 行为基线：抽取 senseMob/加入 Goal 覆盖分支后，golden 必须保持不变。
//
// 更新 golden：UPDATE_AI_TRACE=1 go test ./internal/server -run TestMobAITrace
func mobTraceScenarios() []aiTraceScenario {
	scenarios := []aiTraceScenario{
		{name: "zombie_wall", ticks: 300, setup: traceZombieWall},
		{name: "skeleton_bow", ticks: 140, setup: traceSkeletonBow},
		{name: "enderman_gaze", ticks: 120, setup: traceEndermanGaze},
		{name: "creeper_cat", ticks: 90, setup: traceCreeperCat},
		{name: "creeper_swell", ticks: 50, setup: traceCreeperSwell},
		{name: "spider_day", ticks: 100, setup: traceSpiderDay},
		{name: "spider_climb", ticks: 120, setup: traceSpiderClimb},
		// Phase 4 Brain/Activity 场景：青蛙 HUNT/EAT 与蝌蚪 IDLE/PANIC。
		{name: "frog_idle", ticks: 80, setup: traceFrogIdle},
		{name: "frog_hunt", ticks: 240, setup: traceFrogHunt},
		{name: "tadpole_idle", ticks: 80, setup: traceTadpoleIdle},
		{name: "tadpole_panic", ticks: 60, setup: traceTadpolePanic},
		// Phase 6.1：鱼群 IDLE/PANIC 与河豚膨胀。
		{name: "fish_idle", ticks: 80, setup: traceFishIdle},
		{name: "fish_panic", ticks: 80, setup: traceFishPanic},
		{name: "puffer_inflate", ticks: 40, setup: tracePufferInflate},
		// Phase 6.2：史莱姆/岩浆怪跳跃活动。
		{name: "slime_jump", ticks: 60, setup: traceSlimeJump},
		{name: "magma_jump", ticks: 60, setup: traceMagmaJump},
		{name: "silverfish_wander", ticks: 60, setup: traceSilverfishWander},
		{name: "endermite_wander", ticks: 60, setup: traceEndermiteWander},
		{name: "blaze_shoot", ticks: 60, setup: traceBlazeShoot},
		{name: "ghast_shoot", ticks: 60, setup: traceGhastShoot},
		{name: "phantom_swoop", ticks: 80, setup: tracePhantomSwoop},
		{name: "witch_attack", ticks: 60, setup: traceWitchAttack},
		{name: "nautilus_dash", ticks: 60, setup: traceNautilusDash},
		{name: "zombie_nautilus_attack", ticks: 60, setup: traceZombieNautilusAttack},
		{name: "parched_bow", ticks: 60, setup: traceParchedBow},
		{name: "camel_husk_wander", ticks: 80, setup: traceCamelHuskWander},
		{name: "zombie_horse_wander", ticks: 80, setup: traceZombieHorseWander},
		{name: "copper_golem_wander", ticks: 80, setup: traceCopperGolemWander},
		{name: "zombie_attack_villager", ticks: 60, setup: traceZombieAttackVillager},
		{name: "illusioner_mirror", ticks: 80, setup: traceIllusionerMirror},
	}
	return append(scenarios, brainFamilyTraceScenarios()...)
}

// TestMobAITrace 记录若干 AI 场景的逐 tick 状态哈希。它是 Phase 1 架构重构的
// 行为基线：抽取 senseMob/加入 Goal 覆盖分支后，golden 必须保持不变。
//
// 更新 golden：UPDATE_AI_TRACE=1 go test ./internal/server -run TestMobAITrace
func TestMobAITrace(t *testing.T) {
	scenarios := mobTraceScenarios()

	update := os.Getenv("UPDATE_AI_TRACE") == "1"
	got := make(map[string]string, len(scenarios))
	for _, scenario := range scenarios {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			instance, _ := scenario.setup(t)
			instance.randState.Store(aiTraceSeed)
			h := fnv.New64a()
			// 只驱动生物 AI，避免随机刻/天气/实体跟踪等 map 迭代顺序影响
			// RNG 消耗；玩家快照每 tick 重建，保持与 tickFrame 一致。
			for tick := 0; tick < scenario.ticks; tick++ {
				instance.tickMobs(instance.playerSnapshot())
				hashMobTrace(t, instance, h)
			}
			got[scenario.name] = fmt.Sprintf("%016x", h.Sum64())
		})
	}

	goldenPath := filepath.Join("testdata", "ai_trace.golden")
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
		t.Fatalf("读取 golden 失败（先运行 UPDATE_AI_TRACE=1 生成）：%v", err)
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
			t.Fatalf("AI 轨迹变化 %s: got %s, want %s", scenario.name, got[scenario.name], want[scenario.name])
		}
	}
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// hashMobTrace 把当前所有生物的关键 AI 状态写入哈希。生物按实体 ID 排序，
// 避免 map 迭代顺序影响结果。
func hashMobTrace(t *testing.T, instance *Server, h interface{ Write([]byte) (int, error) }) {
	t.Helper()
	instance.entityMu.Lock()
	ids := make([]int32, 0, len(instance.mobs))
	for id := range instance.mobs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	type mobSnapshot struct {
		id                            int32
		kind                          mobKind
		x, y, z                       float64
		yaw, pitch                    float32
		health                        float32
		dead                          bool
		target                        string
		hurtBy                        string
		hurtByTicks                   int
		attackCooldown, shootCooldown int
		fuse, panicTicks, wanderTicks int
		pathStep, pathLen             int
		path3D, angry                 bool
		stuckTicks, noActionTime      int
		wasInRange                    bool
		lookTicks                     int
		// Phase 4 Brain/Activity 与通用 per-mob memory 快照。
		brainActivity uint8
		brainMemory   aiBrainMemory
	}
	snaps := make([]mobSnapshot, 0, len(ids))
	for _, id := range ids {
		m := instance.mobs[id]
		if m == nil {
			continue
		}
		snaps = append(snaps, mobSnapshot{
			id: id, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch,
			health: m.Health, dead: m.Dead, target: m.TargetName, hurtBy: m.HurtByName,
			hurtByTicks: m.HurtByTicks, attackCooldown: m.AttackCooldown,
			shootCooldown: m.ShootCooldown, fuse: m.Fuse, panicTicks: m.PanicTicks,
			wanderTicks: m.WanderTicks, pathStep: m.PathStep, pathLen: len(m.Path),
			path3D: m.Path3D, angry: m.Angry, stuckTicks: m.StuckTicks,
			noActionTime: m.NoActionTime, wasInRange: m.WasInRange, lookTicks: m.LookTicks,
			brainActivity: uint8(m.AI.brainActivity),
			brainMemory:   traceBrainMemory(m),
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
		if s.dead {
			writeU64(1)
		} else {
			writeU64(0)
		}
		writeStr(s.target)
		writeStr(s.hurtBy)
		for _, v := range []int{s.hurtByTicks, s.attackCooldown, s.shootCooldown, s.fuse,
			s.panicTicks, s.wanderTicks, s.pathStep, s.pathLen, s.stuckTicks,
			s.noActionTime, s.lookTicks} {
			writeU64(uint64(int64(v)))
		}
		for _, b := range []bool{s.path3D, s.angry, s.wasInRange} {
			if b {
				writeU64(1)
			} else {
				writeU64(0)
			}
		}
		writeU64(uint64(s.brainActivity))
		writeU64(uint64(s.brainMemory.state))
		writeU64(uint64(int64(s.brainMemory.timer)))
		writeU64(uint64(int64(s.brainMemory.targetID)))
		writeU64(uint64(int64(s.brainMemory.cooldown)))
	}
}

func traceBrainMemory(m *mob) aiBrainMemory {
	spec := mobAISpecs[m.Kind]
	if spec.brain == nil || spec.brain.memory == nil {
		return aiBrainMemory{}
	}
	return spec.brain.memory(m)
}

func newTraceServer(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	instance.worldAge.Store(worldNightStart)
	// 在生成任何场景生物之前固定 RNG：addMob 可能用随机数初始化装备/冷却，
	// 而 joinServer/世界生成消耗的随机数不应影响轨迹基线。
	instance.randState.Store(aiTraceSeed)
	player := findSession(t, instance, name)
	return instance, player
}

func flattenTraceGround(instance *Server, player *session, radius int) (baseX, floorY, baseZ int) {
	px, py, pz, _, _ := player.playerPosition()
	baseX, baseZ = int(math.Floor(px)), int(math.Floor(pz))
	floorY = int(math.Floor(py)) - 1
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			instance.testWorld().SetBlock(baseX+dx, floorY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= 12; dy++ {
				instance.testWorld().SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	return
}

func traceZombieWall(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceWall")
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 12)
	// 一堵带缺口的墙，迫使僵尸走 A*。
	for dz := -8; dz <= 6; dz++ {
		for dy := 1; dy <= 3; dy++ {
			instance.testWorld().SetBlock(baseX+4, floorY+dy, baseZ+dz, world.StoneBlock)
		}
	}
	m := instance.addMob(world.DimensionOverworld, mobZombie, px+8, py, pz)
	if m == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	m.HurtByName = player.name
	m.HurtByTicks = 20000
	instance.entityMu.Unlock()
	return instance, player
}

func traceSkeletonBow(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceBow")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobSkeleton, px+8, py, pz); m == nil {
		t.Fatal("生成骷髅失败")
	}
	player.health = maxPlayerHealth
	return instance, player
}

func traceEndermanGaze(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceGaze")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	m := instance.addMob(world.DimensionOverworld, mobEnderman, px+5, py, pz)
	if m == nil {
		t.Fatal("生成末影人失败")
	}
	// 玩家视线对准末影人眼睛，触发 Enderman 的注视仇恨。
	dx := m.X - px
	dy := (m.Y + mobEyeHeight) - (py + player.eyeHeight())
	dz := m.Z - pz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	yaw := math.Atan2(-dx, dz) * 180 / math.Pi
	pitch := -math.Asin(dy/dist) * 180 / math.Pi
	player.setPlayerPosition(px, py, pz, float32(yaw), float32(pitch))
	return instance, player
}

func traceCreeperCat(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCat")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobCreeper, px+5, py, pz); m == nil {
		t.Fatal("生成苦力怕失败")
	}
	cat := instance.addMob(world.DimensionOverworld, mobCat, px+7, py, pz)
	if cat == nil {
		t.Fatal("生成猫失败")
	}
	// 猫不参与 AI，避免两个生物的 map 迭代顺序改变 RNG 消耗顺序；
	// 苦力怕的 AvoidEntityGoal 仍然能看到它。
	cat.NoAI = true
	return instance, player
}

func traceSpiderDay(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceSpider")
	instance.worldAge.Store(0) // 白天：蜘蛛保持中立
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobSpider, px+5, py, pz); m == nil {
		t.Fatal("生成蜘蛛失败")
	}
	return instance, player
}

// traceCreeperSwell 是 Phase 2.5 的苦力怕膨胀/爆炸基线：玩家在触发距离内。
func traceCreeperSwell(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceSwell")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 8)
	if m := instance.addMob(world.DimensionOverworld, mobCreeper, px+2.5, py, pz); m == nil {
		t.Fatal("生成苦力怕失败")
	}
	return instance, player
}

// traceSpiderClimb 是 Phase 2.6 的蜘蛛攀爬基线：窄通道尽头的墙迫使蜘蛛
// 贴墙抬升，玩家在墙的另一侧作为仇恨目标。
func traceSpiderClimb(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceClimb")
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 10)
	w := instance.testWorld()
	for dz := -2; dz <= 8; dz++ {
		for dy := 1; dy <= 5; dy++ {
			w.SetBlock(baseX-1, floorY+dy, baseZ+dz, world.StoneBlock)
			w.SetBlock(baseX+1, floorY+dy, baseZ+dz, world.StoneBlock)
		}
	}
	for dx := -1; dx <= 1; dx++ {
		for dy := 1; dy <= 4; dy++ {
			w.SetBlock(baseX+dx, floorY+dy, baseZ+3, world.StoneBlock)
		}
		for dy := 1; dy <= 5; dy++ {
			w.SetBlock(baseX+dx, floorY+dy, baseZ+8, world.StoneBlock)
		}
	}
	m := instance.addMob(world.DimensionOverworld, mobSpider, px+2, py, pz+4)
	if m == nil {
		t.Fatal("生成蜘蛛失败")
	}
	instance.entityMu.Lock()
	m.HurtByName = player.name
	m.HurtByTicks = 20000
	m.Angry = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceFrogIdle(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceFrogIdle")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 8)
	if m := instance.addMob(world.DimensionOverworld, mobFrog, px+2, py, pz); m == nil {
		t.Fatal("生成青蛙失败")
	}
	return instance, player
}

func traceFrogHunt(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceFrogHunt")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobFrog, px+2, py, pz); m == nil {
		t.Fatal("生成青蛙失败")
	}
	slime := instance.addMob(world.DimensionOverworld, mobSlime, px+7, py, pz)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 1
	slime.NoAI = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceTadpoleWaterSetup(t *testing.T, instance *Server, player *session) (*mob, float64, float64, float64) {
	t.Helper()
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 4)
	w := instance.testWorld()
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 1; dy <= 3; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	m := instance.addMob(world.DimensionOverworld, mobTadpole, float64(baseX)+0.5, float64(floorY+2), float64(baseZ)+0.5)
	if m == nil {
		t.Fatal("生成蝌蚪失败")
	}
	return m, px, py, pz
}

func traceTadpoleIdle(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceTadIdle")
	traceTadpoleWaterSetup(t, instance, player)
	return instance, player
}

func traceTadpolePanic(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceTadPanic")
	m, px, _, pz := traceTadpoleWaterSetup(t, instance, player)
	instance.entityMu.Lock()
	m.PanicTicks = 100
	m.PanicX, m.PanicZ = px, pz
	instance.entityMu.Unlock()
	return instance, player
}

// traceFishWaterSetup 构造一个小水池并在池中生成指定鱼类。
func traceFishWaterSetup(t *testing.T, instance *Server, player *session, kind mobKind, offsetX float64) (*mob, float64, float64, float64) {
	t.Helper()
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 4)
	w := instance.testWorld()
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 1; dy <= 3; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	m := instance.addMob(world.DimensionOverworld, kind, px+offsetX, float64(floorY+2), pz)
	if m == nil {
		t.Fatalf("生成鱼失败: %d", kind)
	}
	return m, px, py, pz
}

func traceFishIdle(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceFishIdle")
	traceFishWaterSetup(t, instance, player, mobCod, 0)
	return instance, player
}

func traceFishPanic(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceFishPanic")
	m, _, _, _ := traceFishWaterSetup(t, instance, player, mobCod, 0)
	instance.entityMu.Lock()
	m.PanicTicks = 100
	m.HurtByName = player.name
	m.HurtByTicks = 20000
	instance.entityMu.Unlock()
	return instance, player
}

func tracePufferInflate(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TracePuffer")
	traceFishWaterSetup(t, instance, player, mobPufferfish, 1.5)
	return instance, player
}

func traceSlimeJump(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceSlime")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobSlime, px+6, py, pz); m == nil {
		t.Fatal("生成史莱姆失败")
	}
	return instance, player
}

func traceMagmaJump(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceMagma")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobMagmaCube, px+6, py, pz); m == nil {
		t.Fatal("生成岩浆怪失败")
	}
	return instance, player
}

func traceSilverfishWander(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceSilverfish")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobSilverfish, px+5, py, pz); m == nil {
		t.Fatal("生成蠹虫失败")
	}
	return instance, player
}

func traceEndermiteWander(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceEndermite")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobEndermite, px+5, py, pz); m == nil {
		t.Fatal("生成末影螨失败")
	}
	return instance, player
}

func traceBlazeShoot(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceBlaze")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobBlaze, px+10, py, pz); m == nil {
		t.Fatal("生成烈焰人失败")
	}
	return instance, player
}

func traceGhastShoot(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceGhast")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobGhast, px+10, py+3, pz); m == nil {
		t.Fatal("生成恶魂失败")
	}
	return instance, player
}

func tracePhantomSwoop(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TracePhantom")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobPhantom, px+10, py+4, pz+6); m == nil {
		t.Fatal("生成幻翼失败")
	}
	return instance, player
}

func traceWitchAttack(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceWitch")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobWitch, px+8, py, pz); m == nil {
		t.Fatal("生成女巫失败")
	}
	return instance, player
}

func traceNautilusDash(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceNautilus")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 8)
	n := instance.addMob(world.DimensionOverworld, mobNautilus, px+3, py, pz)
	if n == nil {
		t.Fatal("生成鹦鹉螺失败")
	}
	instance.entityMu.Lock()
	n.Tamed = true
	n.NautilusDashCooldown = nautilusDashCooldownTicks - 1
	n.NautilusDashing = true
	n.NautilusDashVelX, n.NautilusDashVelY, n.NautilusDashVelZ = 0.4, 0.1, 0
	instance.entityMu.Unlock()
	return instance, player
}

func traceZombieNautilusAttack(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceZNaut")
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := int(px), int(py)-1, int(pz)
	w := instance.testWorld()
	for dx := -1; dx <= 4; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 1; dy <= 2; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	zn := instance.addMob(world.DimensionOverworld, mobZombieNautilus, float64(baseX)+0.5, float64(floorY+1), float64(baseZ)+0.5)
	puffer := instance.addMob(world.DimensionOverworld, mobPufferfish, float64(baseX+3)+0.5, float64(floorY+1), float64(baseZ)+0.5)
	if zn == nil || puffer == nil {
		t.Fatal("生成僵尸鹦鹉螺/河豚失败")
	}
	instance.entityMu.Lock()
	puffer.NoAI = true
	puffer.PersistenceRequired = true
	// 固定猎物生命避免 60 tick 内死亡；否则多 mob 的 map 遍历顺序会改变
	// 死亡 DeadTicks/移除发生的 tick，使 zombie_nautilus_attack golden 抖动。
	puffer.Health = 100
	instance.entityMu.Unlock()
	return instance, player
}

func traceParchedBow(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceParched")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobParched, px+8, py, pz); m == nil {
		t.Fatal("生成干尸失败")
	}
	return instance, player
}

func traceCamelHuskWander(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCamelHusk")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobCamelHusk, px+4, py, pz); m == nil {
		t.Fatal("生成骆驼尸壳失败")
	}
	return instance, player
}

func traceZombieHorseWander(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceZombieHorse")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobZombieHorse, px+4, py, pz); m == nil {
		t.Fatal("生成僵尸马失败")
	}
	return instance, player
}

func traceCopperGolemWander(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceCopper")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobCopperGolem, px+4, py, pz); m == nil {
		t.Fatal("生成铜傀儡失败")
	}
	return instance, player
}

func traceZombieAttackVillager(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceZombieVil")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	villager := instance.addMob(world.DimensionOverworld, mobVillager, px+5, py, pz)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+3, py, pz)
	if villager == nil || zombie == nil {
		t.Fatal("生成村民/僵尸失败")
	}
	instance.entityMu.Lock()
	villager.NoAI = true
	villager.PersistenceRequired = true
	zombie.PersistenceRequired = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceIllusionerMirror(t *testing.T) (*Server, *session) {
	instance, player := newTraceServer(t, "TraceIllusioner")
	instance.difficulty.Store(uint32(config.DifficultyHard))
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	if m := instance.addMob(world.DimensionOverworld, mobIllusioner, px+6, py, pz); m == nil {
		t.Fatal("生成幻术师失败")
	}
	return instance, player
}
