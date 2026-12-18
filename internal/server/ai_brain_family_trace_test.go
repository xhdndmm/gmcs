//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// 阶段 D3：为每个 Brain 家族补充至少 2 个 trace 场景，并保证未覆盖的家族
// 无法悄悄扩增。所有场景仍通过 mobTraceScenarios() 进入统一 golden。
//
// 原始 Phase 4/6 场景只覆盖了部分家族；这里补齐每个 Brain 家族的正常/战斗、
// 恐慌/工作等状态。场景中的随机性由 newTraceServer 固定种子，且每个场景
// 只保留一个活跃 AI 生物，避免 map 遍历顺序影响 RNG。

func traceD3Land(t *testing.T, kind mobKind, near bool, yOff float64) (*Server, *session) {
	t.Helper()
	instance, player := newTraceServer(t, "TraceD3")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, kind, px+6, py+yOff, pz)
	if m == nil {
		t.Fatalf("生成 %s 失败", mobKinds[kind].name)
	}
	if kind == mobVex {
		instance.entityMu.Lock()
		m.LifeTicks = 1200
		instance.entityMu.Unlock()
	}
	if !near {
		// 玩家留在附近以保持生物 ticking chunk 与反弃用，但创造模式不可被
		// 选为攻击目标，从而得到无 FIGHT/PANIC 的稳定 IDLE/WORK 场景。
		player.gameMode.Store(uint32(config.GameModeCreative))
	}
	return instance, player
}

func traceD3AllayPlay(t *testing.T) (*Server, *session) {
	t.Helper()
	instance, player := newTraceServer(t, "TraceD3AllayPlay")
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 12)
	state, ok := jukeboxState(true)
	if !ok || !instance.testWorld().SetBlock(baseX+5, floorY+1, baseZ, state) {
		t.Fatal("放置播放中的唱片机失败")
	}
	if m := instance.addMob(world.DimensionOverworld, mobAllay,
		float64(baseX+5)+0.5, float64(floorY+2), float64(baseZ)+0.5); m == nil {
		t.Fatal("生成 Allay 失败")
	}
	return instance, player
}

func traceD3AllayWork(t *testing.T) (*Server, *session) {
	t.Helper()
	instance, player := newTraceServer(t, "TraceD3AllayWork")
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 12)
	if m := instance.addMob(world.DimensionOverworld, mobAllay,
		float64(baseX+5)+0.5, float64(floorY+2), float64(baseZ)+0.5); m == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	if target := instance.spawnItem(world.DimensionOverworld, stick,
		float64(baseX+8)+0.5, float64(floorY+1), float64(baseZ)+0.5, 0, 0, 0, 0); target == nil {
		t.Fatal("生成 Allay 目标物品失败")
	}
	return instance, player
}

func traceD3AxolotlHunt(t *testing.T) (*Server, *session) {
	t.Helper()
	instance, player := newTraceServer(t, "TraceD3AxHunt")
	if ax, px, py, pz := traceFishWaterSetup(t, instance, player, mobAxolotl, -1.5); ax == nil {
		t.Fatal("生成美西螈失败")
	} else if prey := instance.addMob(world.DimensionOverworld, mobCod, px+1.5, py+1, pz); prey == nil {
		t.Fatal("生成美西螈猎物失败")
	} else {
		instance.entityMu.Lock()
		prey.NoAI = true
		prey.PersistenceRequired = true
		// 避免猎物在 80 tick 内死亡：多生物场景下 tickMobs 的 map 遍历顺序
		// 会改变死亡后 DeadTicks 推进/移除的同一 tick 时序，令 trace 哈希抖动。
		prey.Health = 100
		instance.entityMu.Unlock()
	}
	return instance, player
}

func traceD3AxolotlPlayDead(t *testing.T) (*Server, *session) {
	t.Helper()
	instance, player := newTraceServer(t, "TraceD3AxPlay")
	ax, _, _, _ := traceFishWaterSetup(t, instance, player, mobAxolotl, 1.5)
	if ax == nil {
		t.Fatal("生成美西螈失败")
	}
	instance.entityMu.Lock()
	ax.AxolotlPlayingDead = true
	instance.entityMu.Unlock()
	return instance, player
}

func traceD3WaterKind(t *testing.T, kind mobKind, near bool) (*Server, *session) {
	t.Helper()
	instance, player := newTraceServer(t, "TraceD3Water")
	if m, _, _, _ := traceFishWaterSetup(t, instance, player, kind, 1.5); m == nil {
		t.Fatalf("生成 %s 失败", mobKinds[kind].name)
	}
	if !near {
		if kind == mobPufferfish {
			// 河豚 PANIC 读取 playerTarget（不受创造模式过滤），且 WATER_AMBIENT
			// 消失距离为 64；移到 30 格外既超过 5 格膨胀半径又保持 persisted。
			px, py, pz, _, _ := player.playerPosition()
			player.setPlayerPosition(px+30, py, pz, 0, 0)
		} else {
			player.gameMode.Store(uint32(config.GameModeCreative))
		}
	}
	return instance, player
}

func brainFamilyTraceScenarios() []aiTraceScenario {
	out := make([]aiTraceScenario, 0, 40)
	addLand := func(name string, kind mobKind, near bool, yOff float64) {
		specKind, specNear, specYOff := kind, near, yOff
		out = append(out, aiTraceScenario{
			name: name, ticks: 60,
			setup: func(t *testing.T) (*Server, *session) {
				return traceD3Land(t, specKind, specNear, specYOff)
			},
		})
	}
	out = append(out, aiTraceScenario{name: "allay_idle", ticks: 40, setup: func(t *testing.T) (*Server, *session) { return traceD3Land(t, mobAllay, false, 2) }})
	out = append(out, aiTraceScenario{name: "allay_work", ticks: 80, setup: traceD3AllayWork})
	out = append(out, aiTraceScenario{name: "allay_play", ticks: 40, setup: traceD3AllayPlay})
	out = append(out, aiTraceScenario{name: "axolotl_hunt", ticks: 80, setup: traceD3AxolotlHunt})
	out = append(out, aiTraceScenario{name: "axolotl_play_dead", ticks: 40, setup: traceD3AxolotlPlayDead})
	out = append(out, aiTraceScenario{name: "squid_idle", ticks: 60, setup: func(t *testing.T) (*Server, *session) { return traceD3WaterKind(t, mobSquid, true) }})
	out = append(out, aiTraceScenario{name: "glow_squid_idle", ticks: 60, setup: func(t *testing.T) (*Server, *session) { return traceD3WaterKind(t, mobGlowSquid, true) }})
	out = append(out, aiTraceScenario{name: "dolphin_idle", ticks: 60, setup: func(t *testing.T) (*Server, *session) { return traceD3WaterKind(t, mobDolphin, true) }})
	out = append(out, aiTraceScenario{name: "puffer_idle", ticks: 40, setup: func(t *testing.T) (*Server, *session) { return traceD3WaterKind(t, mobPufferfish, false) }})
	out = append(out, aiTraceScenario{name: "guardian_fight", ticks: 60, setup: func(t *testing.T) (*Server, *session) { return traceD3WaterKind(t, mobGuardian, true) }})
	out = append(out, aiTraceScenario{name: "elder_guardian_idle", ticks: 60, setup: func(t *testing.T) (*Server, *session) { return traceD3WaterKind(t, mobElderGuardian, false) }})
	addLand("slime_idle", mobSlime, false, 0)
	addLand("magma_idle", mobMagmaCube, false, 0)
	addLand("silverfish_idle", mobSilverfish, false, 0)
	addLand("endermite_idle", mobEndermite, false, 0)
	addLand("blaze_idle", mobBlaze, false, 0)
	addLand("ghast_idle", mobGhast, false, 3)
	addLand("phantom_idle", mobPhantom, false, 4)
	addLand("witch_idle", mobWitch, false, 0)
	addLand("parched_idle", mobParched, false, 0)
	addLand("illusioner_idle", mobIllusioner, false, 0)
	addLand("giant_idle", mobGiant, false, 0)
	addLand("giant_fight", mobGiant, true, 0)
	addLand("evoker_idle", mobEvoker, false, 0)
	addLand("evoker_fight", mobEvoker, true, 0)
	addLand("vex_idle", mobVex, false, 2)
	addLand("vex_fight", mobVex, true, 2)
	addLand("pillager_idle", mobPillager, false, 0)
	addLand("pillager_fight", mobPillager, true, 0)
	addLand("ravager_idle", mobRavager, false, 0)
	addLand("ravager_fight", mobRavager, true, 0)
	addLand("breeze_idle", mobBreeze, false, 0)
	addLand("breeze_fight", mobBreeze, true, 0)
	addLand("warden_idle", mobWarden, false, 0)
	addLand("warden_fight", mobWarden, true, 0)
	addLand("shulker_closed", mobShulker, false, 0)
	addLand("shulker_fight", mobShulker, true, 0)
	addLand("creaking_idle", mobCreaking, false, 0)
	addLand("creaking_fight", mobCreaking, true, 0)
	addLand("wither_idle", mobWither, false, 3)
	addLand("wither_fight", mobWither, true, 3)
	return out
}

// brainTraceKindFamily 把每个已注册 Brain mobKind 映射到其行为家族；家族
// 成员共享同一组核心 Activity 实现（例如 Cod/Salmon/TropicalFish 共用鱼群，
// Squid/GlowSquid/Dolphin 共用 aquaticIdleTick）。
var brainTraceKindFamily = map[mobKind]string{
	mobAllay:          "allay",
	mobAxolotl:        "axolotl",
	mobBlaze:          "blaze",
	mobBreeze:         "breeze",
	mobCreaking:       "creaking",
	mobElderGuardian:  "guardian",
	mobGuardian:       "guardian",
	mobEndermite:      "endermite",
	mobEvoker:         "evoker",
	mobFrog:           "frog",
	mobGhast:          "ghast",
	mobGiant:          "giant",
	mobIllusioner:     "illusioner",
	mobMagmaCube:      "slime",
	mobSlime:          "slime",
	mobNautilus:       "nautilus",
	mobZombieNautilus: "nautilus",
	mobParched:        "parched",
	mobPhantom:        "phantom",
	mobPillager:       "pillager",
	mobPufferfish:     "pufferfish",
	mobRavager:        "ravager",
	mobShulker:        "shulker",
	mobSilverfish:     "silverfish",
	mobTadpole:        "tadpole",
	mobVex:            "vex",
	mobWarden:         "warden",
	mobWitch:          "witch",
	mobWither:         "wither",
	mobCod:            "fish",
	mobSalmon:         "fish",
	mobTropicalFish:   "fish",
	mobSquid:          "aquatic",
	mobGlowSquid:      "aquatic",
	mobDolphin:        "aquatic",
}

var brainTraceFamilyScenarios = map[string][]string{
	"allay":      {"allay_idle", "allay_work", "allay_play"},
	"axolotl":    {"axolotl_hunt", "axolotl_play_dead"},
	"blaze":      {"blaze_shoot", "blaze_idle"},
	"breeze":     {"breeze_idle", "breeze_fight"},
	"creaking":   {"creaking_idle", "creaking_fight"},
	"guardian":   {"guardian_fight", "elder_guardian_idle"},
	"endermite":  {"endermite_wander", "endermite_idle"},
	"evoker":     {"evoker_idle", "evoker_fight"},
	"frog":       {"frog_idle", "frog_hunt"},
	"ghast":      {"ghast_shoot", "ghast_idle"},
	"giant":      {"giant_idle", "giant_fight"},
	"illusioner": {"illusioner_mirror", "illusioner_idle"},
	"slime":      {"slime_jump", "magma_jump", "slime_idle", "magma_idle"},
	"nautilus":   {"nautilus_dash", "zombie_nautilus_attack"},
	"parched":    {"parched_bow", "parched_idle"},
	"phantom":    {"phantom_swoop", "phantom_idle"},
	"pillager":   {"pillager_idle", "pillager_fight"},
	"pufferfish": {"puffer_inflate", "puffer_idle"},
	"ravager":    {"ravager_idle", "ravager_fight"},
	"shulker":    {"shulker_closed", "shulker_fight"},
	"silverfish": {"silverfish_wander", "silverfish_idle"},
	"tadpole":    {"tadpole_idle", "tadpole_panic"},
	"vex":        {"vex_idle", "vex_fight"},
	"warden":     {"warden_idle", "warden_fight"},
	"witch":      {"witch_attack", "witch_idle"},
	"wither":     {"wither_idle", "wither_fight"},
	"fish":       {"fish_idle", "fish_panic"},
	"aquatic":    {"squid_idle", "glow_squid_idle", "dolphin_idle"},
}

func TestBrainFamilyTraceCoverage(t *testing.T) {
	scenarios := mobTraceScenarios()
	names := make(map[string]bool, len(scenarios))
	for _, scenario := range scenarios {
		if names[scenario.name] {
			t.Fatalf("duplicate trace scenario %q", scenario.name)
		}
		names[scenario.name] = true
	}
	for family, list := range brainTraceFamilyScenarios {
		if len(list) < 2 {
			t.Fatalf("Brain 家族 %s 的 trace 场景不足 2 个: %v", family, list)
		}
		for _, name := range list {
			if !names[name] {
				t.Fatalf("Brain 家族 %s 引用了不存在的 trace 场景 %q", family, name)
			}
		}
	}
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		if mobAISpecs[kind].brain == nil {
			continue
		}
		family, ok := brainTraceKindFamily[kind]
		if !ok {
			t.Fatalf("Brain mobKind %s 未映射到 trace 家族", mobKinds[kind].name)
		}
		if _, ok := brainTraceFamilyScenarios[family]; !ok {
			t.Fatalf("Brain mobKind %s 的家族 %q 没有 trace 场景", mobKinds[kind].name, family)
		}
	}
}
