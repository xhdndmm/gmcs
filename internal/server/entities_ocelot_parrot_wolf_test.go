//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// behaviorTestStack 返回指定名称的单件物品堆栈。
func behaviorTestStack(t *testing.T, name string) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, 1)
	if err != nil {
		t.Fatalf("缺少物品 %s: %v", name, err)
	}
	return stack
}

// behaviorSoundID 返回 sound_event 注册表中的音效 ID。
func behaviorSoundID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		t.Fatalf("注册表缺少音效 %s", name)
	}
	return id
}

// behaviorSoundFromPacket 读取 Entity Sound Effect 包开头的音效 ID。
func behaviorSoundFromPacket(t *testing.T, packet []byte) int32 {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(packet) // 跳过 packet ID（0x72）
	if err != nil {
		t.Fatalf("解析音效包失败: %v", err)
	}
	id, _, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析音效 ID 失败: %v", err)
	}
	// 协议中的 Holder 编码为注册表 ID+1（0 表示内联数据）。
	return id - 1
}

// spawnBehaviorOcelot 在玩家旁生成一只强制成年的豹猫，避免 addMob 的 5%
// 随机幼年判定影响喂食信任测试。
func spawnBehaviorOcelot(t *testing.T, instance *Server, player *session) *mob {
	t.Helper()
	px, py, pz, _, _ := player.playerPosition()
	ocelot := instance.addMobSpawnConfigured(world.DimensionOverworld, mobOcelot,
		px+2.5, py, pz, 0, false, func(m *mob) {
			m.Baby = false
			m.AgeTicks = 0
			// 固定原地，避免服务端 AI 游荡导致交互距离抖动。
			m.NoAI = true
		})
	if ocelot == nil {
		t.Fatal("生成豹猫失败")
	}
	return ocelot
}

// TestOcelotFeedingEstablishesTrust 验证喂食生鳕鱼按原版 1/3 概率建立
// 豹猫信任，且信任不会设置 Tamed/Owner（豹猫不可驯服）。
func TestOcelotFeedingEstablishesTrust(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "OcelotFeedTrust")
	player := activeSession(t, instance, "OcelotFeedTrust")
	ocelot := spawnBehaviorOcelot(t, instance, player)
	slot := player.selectedHotbarSlot()
	cod := behaviorTestStack(t, "minecraft:cod")

	trusted := false
	for attempt := 0; attempt < 60; attempt++ {
		player.inventory.Set(slot, cod)
		instance.handleInteract(player, protocol.InteractDetails{
			TargetID: ocelot.ID, Action: protocol.InteractActionInteract, Hand: 0,
		})
		instance.entityMu.Lock()
		trusted = ocelot.Trusting
		tamed, owner := ocelot.Tamed, ocelot.Owner
		instance.entityMu.Unlock()
		if tamed || owner != "" {
			t.Fatalf("第 %d 次喂食后豹猫被驯服了（Tamed=%v Owner=%q），信任不应等同于驯服", attempt+1, tamed, owner)
		}
		if trusted {
			break
		}
	}
	if !trusted {
		t.Fatal("连续喂食生鳕鱼 60 次仍未建立信任")
	}

	// 信任状态让豹猫不按距离反弃用；信任本身不写入 entities.json，
	// 存档重载后会丢失（entities_file.go 无对应字段）。
	instance.entityMu.Lock()
	persistent := mobPersistenceRequired(ocelot)
	farAway := mobRemoveWhenFarAway(ocelot)
	instance.entityMu.Unlock()
	if !persistent {
		t.Fatal("受信任的豹猫应被视为 persistent，避免按距离消失")
	}
	if farAway {
		t.Fatal("受信任的豹猫不应按距离反弃用")
	}
}

// TestOcelotWrongFoodDoesNotTrust 验证非猫食不建立信任也不被消耗。
func TestOcelotWrongFoodDoesNotTrust(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "OcelotWrongFood")
	player := activeSession(t, instance, "OcelotWrongFood")
	ocelot := spawnBehaviorOcelot(t, instance, player)
	slot := player.selectedHotbarSlot()
	wheat := behaviorTestStack(t, "minecraft:wheat")

	for attempt := 0; attempt < 30; attempt++ {
		player.inventory.Set(slot, wheat)
		instance.handleInteract(player, protocol.InteractDetails{
			TargetID: ocelot.ID, Action: protocol.InteractActionInteract, Hand: 0,
		})
	}
	instance.entityMu.Lock()
	trusted := ocelot.Trusting
	instance.entityMu.Unlock()
	if trusted {
		t.Fatal("小麦不应建立豹猫信任")
	}
	if held := player.inventory.Get(slot); held.Count != 1 {
		t.Fatalf("非猫食不应被消耗，剩余数量 = %d", held.Count)
	}
}

// TestOcelotTrustStopsPlayerAvoidance 验证未信任的豹猫会躲避附近玩家，
// 建立信任后停止躲避。
func TestOcelotTrustStopsPlayerAvoidance(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "OcelotAvoid")
	player := activeSession(t, instance, "OcelotAvoid")
	ocelot := spawnBehaviorOcelot(t, instance, player)
	px, py, pz, _, _ := player.playerPosition()
	targets := []mobTargetPlayer{{
		player: player, dim: world.DimensionOverworld, x: px, y: py, z: pz,
	}}
	mobWorld := instance.worldFor(world.DimensionOverworld)

	instance.entityMu.Lock()
	_, handled := instance.tickOcelotAvoid(mobWorld, ocelot, targets, mobKinds[mobOcelot])
	instance.entityMu.Unlock()
	if !handled {
		t.Fatal("未信任的豹猫应躲避 8 格内的玩家")
	}

	instance.entityMu.Lock()
	ocelot.Trusting = true
	_, handled = instance.tickOcelotAvoid(mobWorld, ocelot, targets, mobKinds[mobOcelot])
	instance.entityMu.Unlock()
	if handled {
		t.Fatal("信任后的豹猫不应继续躲避玩家")
	}
}

// TestParrotImitatesHostileMobWithCooldown 验证鹦鹉模仿附近敌对生物的音效
// （僵尸 → parrot.imitate.zombie），触发后进入冷却。
func TestParrotImitatesHostileMobWithCooldown(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ParrotImitate")
	player := activeSession(t, instance, "ParrotImitate")
	px, py, pz, _, _ := player.playerPosition()
	parrot := instance.addMob(world.DimensionOverworld, mobParrot, px+2, py, pz)
	instance.addMob(world.DimensionOverworld, mobZombie, px+3.5, py, pz)
	if parrot == nil {
		t.Fatal("生成鹦鹉失败")
	}

	instance.entityMu.Lock()
	env, ok := instance.tickParrotImitationLocked(parrot)
	cooldown := parrot.ParrotImitateCooldown
	instance.entityMu.Unlock()
	if !ok {
		t.Fatal("附近的僵尸应触发鹦鹉模仿音效")
	}
	if len(env.packets) != 1 {
		t.Fatalf("模仿事件包数量 = %d，期望 1", len(env.packets))
	}
	if got, want := behaviorSoundFromPacket(t, env.packets[0]),
		behaviorSoundID(t, "minecraft:entity.parrot.imitate.zombie"); got != want {
		t.Fatalf("模仿音效 ID = %d，期望 %d（parrot.imitate.zombie）", got, want)
	}
	if cooldown <= 0 {
		t.Fatalf("模仿后应进入冷却，当前冷却 = %d", cooldown)
	}

	// 冷却期间即使敌对生物仍在附近也不应再次触发。
	instance.entityMu.Lock()
	env, ok = instance.tickParrotImitationLocked(parrot)
	instance.entityMu.Unlock()
	if ok || len(env.packets) != 0 {
		t.Fatal("冷却期间鹦鹉不应再次模仿")
	}
}

// TestParrotDoesNotImitateWhileSitting 验证坐下的鹦鹉不触发模仿音效。
func TestParrotDoesNotImitateWhileSitting(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ParrotSitting")
	player := activeSession(t, instance, "ParrotSitting")
	px, py, pz, _, _ := player.playerPosition()
	parrot := instance.addMob(world.DimensionOverworld, mobParrot, px+2, py, pz)
	instance.addMob(world.DimensionOverworld, mobZombie, px+3.5, py, pz)
	if parrot == nil {
		t.Fatal("生成鹦鹉失败")
	}

	instance.entityMu.Lock()
	parrot.Sitting = true
	parrot.ParrotImitateCooldown = 0
	env, ok := instance.tickParrotImitationLocked(parrot)
	instance.entityMu.Unlock()
	if ok || len(env.packets) != 0 {
		t.Fatal("坐下的鹦鹉不应模仿敌对生物")
	}
}

// TestWolfShakesWaterOnLandWithCooldown 验证湿狼在陆地上抖水并清除湿身
// 状态、随后进入冷却；干狼不抖水。
func TestWolfShakesWaterOnLandWithCooldown(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfShake")
	player := activeSession(t, instance, "WolfShake")
	px, py, pz, _, _ := player.playerPosition()
	wolf := instance.addMob(world.DimensionOverworld, mobWolf, px+2, py, pz)
	if wolf == nil {
		t.Fatal("生成狼失败")
	}
	mobWorld := instance.worldFor(world.DimensionOverworld)

	// 干狼不抖水。
	instance.entityMu.Lock()
	env, ok := instance.tickWolfShakeLocked(mobWorld, wolf)
	instance.entityMu.Unlock()
	if ok || len(env.packets) != 0 {
		t.Fatal("干狼不应播放抖水音效")
	}

	// 湿狼在陆地上抖水：播放 entity.wolf.shake 并清除湿身状态。
	instance.entityMu.Lock()
	wolf.WolfWet = true
	wolf.WolfShakeCooldown = 0
	env, ok = instance.tickWolfShakeLocked(mobWorld, wolf)
	wet := wolf.WolfWet
	cooldown := wolf.WolfShakeCooldown
	instance.entityMu.Unlock()
	if !ok {
		t.Fatal("湿狼在陆地上应抖水")
	}
	if got, want := behaviorSoundFromPacket(t, env.packets[0]),
		behaviorSoundID(t, "minecraft:entity.wolf.shake"); got != want {
		t.Fatalf("抖水音效 ID = %d，期望 %d（entity.wolf.shake）", got, want)
	}
	if wet {
		t.Fatal("抖水后应清除湿身状态")
	}
	if cooldown <= 0 {
		t.Fatalf("抖水后应进入冷却，当前冷却 = %d", cooldown)
	}

	// 冷却剩 1 tick 时仍不抖水；冷却归零后的下一 tick 才再次抖水。
	instance.entityMu.Lock()
	wolf.WolfWet = true
	wolf.WolfShakeCooldown = 1
	env, ok = instance.tickWolfShakeLocked(mobWorld, wolf)
	instance.entityMu.Unlock()
	if ok || len(env.packets) != 0 {
		t.Fatal("抖水冷却期间不应再次播放音效")
	}
	instance.entityMu.Lock()
	env, ok = instance.tickWolfShakeLocked(mobWorld, wolf)
	instance.entityMu.Unlock()
	if !ok || len(env.packets) == 0 {
		t.Fatal("冷却结束后湿狼应再次抖水")
	}
}

func TestWolfWetInRainAndShakesDryUnderCover(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	w := instance.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	w.SetBiome(4, 4, world.BiomePlains)
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("missing stone state")
	}
	w.SetBlock(4, 63, 4, stone)
	for y := 64; y <= 90; y++ {
		w.SetBlock(4, y, 4, world.AirBlock)
	}
	wolf := &mob{ID: 55, Kind: mobWolf, Dim: world.DimensionOverworld, X: 4.5, Y: 64.0, Z: 4.5}

	// 下雨且露天时狼变湿且不抖水。
	instance.weather.raining = true
	instance.weather.rainLevel = 1.0
	instance.rainingFlag.Store(true)
	if _, shook := instance.tickWolfShakeLocked(w, wolf); shook {
		t.Fatal("wolf should not shake while exposed to rain")
	}
	if !wolf.WolfWet {
		t.Fatal("wolf should become wet when exposed to rain")
	}

	// 头顶加遮挡后（或停雨后）狼在陆地抖干并清除湿身。
	w.SetBlock(4, 68, 4, stone)
	env, shook := instance.tickWolfShakeLocked(w, wolf)
	if !shook || len(env.packets) == 0 {
		t.Fatal("wolf should shake dry under cover")
	}
	if wolf.WolfWet {
		t.Fatal("wolf should clear WolfWet after shaking dry")
	}
}
