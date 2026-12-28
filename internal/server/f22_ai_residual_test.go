//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f22 批次 AI/袭击残差的定向测试：
//   - 监守者监听方块/投射物振动并累积 anger；
//   - 成年猪灵拾取地上金锭完成以物易物；
//   - 凋灵按 #minecraft:wither_immune_to 免疫溺水；
//   - 袭击 Boss 血条按存活袭击者数量推进，失败后立即移除；
//   - 龙息云以独立 area_effect_cloud 实体下发，过期后补发 Remove Entities。
//
// 原版依据与近似均在对应实现文件的注释中标注；本文件只锁定可测试行为。

// f22AITestServer 启动一台手动 tick 的测试服务器，并返回出生点坐标。
func f22AITestServer(t *testing.T, name string) (*Server, *session, float64, float64, float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.MaxMobs = 64
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	return instance, player, px, py, pz
}

// f22AIWardenAnger 在 entityMu 下读取监守者愤怒值。
func f22AIWardenAnger(instance *Server, warden *mob) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return warden.WardenAnger
}

// TestF22AIWardenAngerFromBlockVibration 验证监守者监听方块振动并累积 anger：
// 玩家来源的 block_destroy 每次 +35，封顶 150；监听半径外的监守者不受影响。
// 原版 Warden.handleEntityEvent 对玩家来源调用 increaseAngerAt(player, 35)；
// gmcs 的 vibrationEvent 不记录来源，按事件类型近似（见 sculk.go）。
func TestF22AIWardenAngerFromBlockVibration(t *testing.T) {
	instance, _, px, py, pz := f22AITestServer(t, "F22WardenVib")
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz)
	if warden == nil {
		t.Fatal("生成监守者失败")
	}
	instance.entityMu.Lock()
	warden.NoAI = true
	instance.entityMu.Unlock()

	vibrationX, vibrationY, vibrationZ := px+1, py+1, pz
	instance.emitVibration(world.DimensionOverworld, vibrationX, vibrationY, vibrationZ, vibrationBlockDestroy)
	if got := f22AIWardenAnger(instance, warden); got != wardenVibrationAngerFromPlayer {
		t.Fatalf("一次方块振动的愤怒 = %d, want %d", got, wardenVibrationAngerFromPlayer)
	}
	for i := 0; i < 4; i++ {
		instance.emitVibration(world.DimensionOverworld, vibrationX, vibrationY, vibrationZ, vibrationBlockDestroy)
	}
	if got := f22AIWardenAnger(instance, warden); got != wardenMaxAnger {
		t.Fatalf("重复振动后的愤怒 = %d, want 封顶 %d", got, wardenMaxAnger)
	}

	// 监听半径 16 格之外的振动不计入愤怒。
	far := instance.addMob(world.DimensionOverworld, mobWarden,
		px+wardenVibrationListenRadius+2, py, pz)
	if far == nil {
		t.Fatal("生成远处监守者失败")
	}
	instance.entityMu.Lock()
	far.NoAI = true
	instance.entityMu.Unlock()
	instance.emitVibration(world.DimensionOverworld, vibrationX, vibrationY, vibrationZ, vibrationBlockDestroy)
	if got := f22AIWardenAnger(instance, far); got != 0 {
		t.Fatalf("16 格外的监守者愤怒 = %d, want 0", got)
	}
}

// TestF22AIWardenAngerFromProjectileLanding 验证投射物落地振动（原版
// PROJECTILE_LAND）也会激怒监守者：箭矢命中方块后监守者愤怒 +10。
func TestF22AIWardenAngerFromProjectileLanding(t *testing.T) {
	instance, _, px, py, pz := f22AITestServer(t, "F22WardenProj")
	floorY := int(math.Floor(py)) - 1
	clearCorridor(instance, int(math.Floor(px)), floorY, int(math.Floor(pz)), 2, 12)
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px+8, float64(floorY+1), pz)
	if warden == nil {
		t.Fatal("生成监守者失败")
	}
	instance.entityMu.Lock()
	warden.NoAI = true
	instance.entityMu.Unlock()

	arrow := instance.spawnArrow(world.DimensionOverworld, px+3, float64(floorY+4), pz,
		0, -0.5, 0, 0, 0, 0, false, 0)
	if arrow == nil {
		t.Fatal("生成测试箭失败")
	}
	for i := 0; i < 40; i++ {
		instance.entityMu.Lock()
		_, flying := instance.arrows[arrow.ID]
		instance.entityMu.Unlock()
		if !flying {
			break
		}
		instance.tickArrows(nil)
	}
	if got := f22AIWardenAnger(instance, warden); got != wardenVibrationAngerFromEntity {
		t.Fatalf("投射物落地振动后的愤怒 = %d, want %d", got, wardenVibrationAngerFromEntity)
	}
}

// f22AIPiglinBarterItemCount 返回当前掉落物数量与金锭数量。
func f22AIPiglinBarterItemCount(instance *Server, goldIngot int32) (total, gold int) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, e := range instance.items {
		total++
		if e.Stack.ItemID == goldIngot {
			gold++
		}
	}
	return total, gold
}

// TestF22AIPiglinBartersDroppedGoldIngot 验证成年猪灵拾取地上的金锭后消耗
// 1 个金锭并生成一个 piglin_bartering 战利品（不是金锭本身）。
func TestF22AIPiglinBartersDroppedGoldIngot(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	piglin := instance.addMob(world.DimensionOverworld, mobPiglin, 8.5, float64(groundY+1), 8.5)
	if piglin == nil {
		t.Fatal("生成猪灵失败")
	}
	instance.entityMu.Lock()
	piglin.NoAI = true
	piglin.Baby = false
	piglin.AgeTicks = 0
	instance.entityMu.Unlock()

	gold, err := item.FromName("minecraft:gold_ingot", 1)
	if err != nil {
		t.Fatal(err)
	}
	entity := instance.spawnItem(world.DimensionOverworld, gold, 8.5, float64(groundY+1), 8.5, 0, 0, 0, itemPickupDelayPlayer)
	if entity == nil {
		t.Fatal("生成金锭掉落物失败")
	}
	for i := 0; i < piglinBarterAdmireTicks+1; i++ {
		instance.tickMobs(nil)
	}
	total, goldCount := f22AIPiglinBarterItemCount(instance, gold.ItemID)
	if total != 1 || goldCount != 0 {
		instance.entityMu.Lock()
		_, oldStillThere := instance.items[entity.ID]
		instance.entityMu.Unlock()
		t.Fatalf("交易后掉落物 = %d（金锭 %d，旧实体仍在=%v），want 1 个非金锭战利品",
			total, goldCount, oldStillThere)
	}
}

// TestF22AIPiglinBarterRequiresAdultGold 验证幼年猪灵与非金锭掉落物不会触发
// 以物易物。原版 PiglinAi 只让成年猪灵拾取金锭；gmcs 用同一限制。
func TestF22AIPiglinBarterRequiresAdultGold(t *testing.T) {
	t.Run("baby", func(t *testing.T) {
		instance := newHopperTestServer(t)
		groundY := hopperTestPad(t, instance, 8, 8, 4)
		piglin := instance.addMobSpawnConfigured(world.DimensionOverworld, mobPiglin,
			8.5, float64(groundY+1), 8.5, 0, true, nil)
		if piglin == nil {
			t.Fatal("生成幼年猪灵失败")
		}
		instance.entityMu.Lock()
		piglin.NoAI = true
		instance.entityMu.Unlock()
		gold, err := item.FromName("minecraft:gold_ingot", 1)
		if err != nil {
			t.Fatal(err)
		}
		instance.spawnItem(world.DimensionOverworld, gold, 8.5, float64(groundY+1), 8.5, 0, 0, 0, itemPickupDelayPlayer)
		instance.tickMobs(nil)
		total, goldCount := f22AIPiglinBarterItemCount(instance, gold.ItemID)
		if total != 1 || goldCount != 1 {
			t.Fatalf("幼年猪灵处理后掉落物 = %d（金锭 %d），want 原金锭 1 个", total, goldCount)
		}
	})
	t.Run("non-gold", func(t *testing.T) {
		instance := newHopperTestServer(t)
		groundY := hopperTestPad(t, instance, 8, 8, 4)
		piglin := instance.addMob(world.DimensionOverworld, mobPiglin, 8.5, float64(groundY+1), 8.5)
		if piglin == nil {
			t.Fatal("生成猪灵失败")
		}
		instance.entityMu.Lock()
		piglin.NoAI = true
		piglin.Baby = false
		piglin.AgeTicks = 0
		instance.entityMu.Unlock()
		stone, err := item.FromName("minecraft:stone", 1)
		if err != nil {
			t.Fatal(err)
		}
		instance.spawnItem(world.DimensionOverworld, stone, 8.5, float64(groundY+1), 8.5, 0, 0, 0, itemPickupDelayPlayer)
		instance.tickMobs(nil)
		total, _ := f22AIPiglinBarterItemCount(instance, stone.ItemID)
		if total != 1 {
			t.Fatalf("非金锭掉落物被猪灵处理：掉落物 = %d, want 1", total)
		}
	})
}

// TestF22AIWitherImmuneToDrowning 验证凋灵免疫溺水，而普通生物仍会溺水。
// 原版 #minecraft:wither_immune_to 标签只含 minecraft:drown。
func TestF22AIWitherImmuneToDrowning(t *testing.T) {
	instance := newHopperTestServer(t)
	// 固定为夜晚，避免僵尸在白天阳光下燃烧干扰溺水断言。
	instance.worldAge.Store(worldNightStart)
	groundY := hopperTestPad(t, instance, 8, 8, 5)
	wither := instance.addMob(world.DimensionOverworld, mobWither, 8.5, float64(groundY+1), 8.5)
	if wither == nil {
		t.Fatal("生成凋灵失败")
	}
	gameWorld := instance.testWorld()
	if !gameWorld.SetBlock(8, groundY+1, 8, world.WaterBlock) ||
		!gameWorld.SetBlock(8, groundY+2, 8, world.WaterBlock) {
		t.Fatal("放置溺水测试用水失败")
	}
	instance.entityMu.Lock()
	wither.NoAI = true
	wither.Health = mobKinds[mobWither].health
	wither.AirTicks = 0
	wither.DrownCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	witherHealth := wither.Health
	instance.entityMu.Unlock()
	if witherHealth != mobKinds[mobWither].health {
		t.Fatalf("凋灵在水中的生命 = %v, want %v（应免疫溺水）",
			witherHealth, mobKinds[mobWither].health)
	}

	// 对照：同水域的非亡灵普通生物（苦力怕，不在 #minecraft:can_breathe_under_water 中）
	// 在氧气归零后仍受到 2 点溺水伤害（原版 1.21.11 僵尸属亡灵，天生水下呼吸）。
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, 10.5, float64(groundY+1), 8.5)
	if creeper == nil {
		t.Fatal("生成苦力怕失败")
	}
	gameWorld = instance.testWorld()
	if !gameWorld.SetBlock(10, groundY+1, 8, world.WaterBlock) ||
		!gameWorld.SetBlock(10, groundY+2, 8, world.WaterBlock) {
		t.Fatal("放置苦力怕溺水测试用水失败")
	}
	instance.entityMu.Lock()
	creeper.NoAI = true
	creeper.AirTicks = 0
	creeper.DrownCooldown = 0
	creeperHealth := creeper.Health
	instance.entityMu.Unlock()
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	after := creeper.Health
	instance.entityMu.Unlock()
	if after >= creeperHealth {
		t.Fatalf("对照苦力怕水中生命 = %v -> %v，溺水伤害未生效", creeperHealth, after)
	}
}

// f22AIRaidStart 触发一场袭击并返回当前袭击快照。
func f22AIRaidStart(t *testing.T) (*Server, *session, raidState) {
	t.Helper()
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 9, float64(groundY+1), 9)
	player.applyEffect(registry.MobEffectBadOmen, 120000, 1, false)
	if !instance.tryStartRaidFromBell(player, world.DimensionOverworld, 8, groundY+1, 8) {
		t.Fatal("未触发袭击")
	}
	raid, ok := raidTestRaid(t, instance)
	if !ok {
		t.Fatal("袭击状态缺失")
	}
	return instance, player, raid
}

// TestF22AIRaidBossBarCountsAliveRaiders 验证 Boss 血条按当前波次存活袭击者
// 数量推进，而不是只在整波清空时变化。
func TestF22AIRaidBossBarCountsAliveRaiders(t *testing.T) {
	instance, _, raid := f22AIRaidStart(t)
	instance.entityMu.Lock()
	for id := range raid.MobIDs {
		if m := instance.mobs[id]; m != nil && !m.Dead {
			m.Dead = true
			break
		}
	}
	instance.entityMu.Unlock()

	var bar *bossBarView
	bars := instance.bossBarSnapshot()
	for i := range bars {
		if bars[i].titleKey == "event.minecraft.raid" {
			bar = &bars[i]
			break
		}
	}
	if bar == nil {
		t.Fatal("袭击 Boss 血条缺失")
	}
	want := float32(len(raid.MobIDs)-1) / float32(len(raidWaves[raid.Wave]))
	if math.Abs(float64(bar.health-want)) > 1e-6 {
		t.Fatalf("一名袭击者死亡后血条 = %v, want %v", bar.health, want)
	}
}

// TestF22AIRaidFailureRemovesBossBarImmediately 验证袭击失败当 tick 就移除
// Boss 血条（而不是等下一帧 tickMobs 的常规同步）。
func TestF22AIRaidFailureRemovesBossBarImmediately(t *testing.T) {
	instance, player, startedRaid := f22AIRaidStart(t)
	instance.syncBossBars([]*session{player})
	player.bossMu.Lock()
	before := len(player.bossBars)
	player.bossMu.Unlock()
	if before != 1 {
		t.Fatalf("袭击开始后玩家血条 = %d, want 1", before)
	}

	px, py, pz, _, _ := player.playerPosition()
	player.setPlayerPosition(px+200, py, pz+200, 0, 0)
	instance.raidMu.Lock()
	for _, raid := range instance.raids {
		raid.EmptyTicks = raidFailTicks - 1
	}
	instance.raidMu.Unlock()
	instance.tickRaids([]*session{player})

	player.bossMu.Lock()
	after := len(player.bossBars)
	player.bossMu.Unlock()
	if after != 0 {
		t.Fatalf("袭击失败后仍有 %d 条 Boss 血条, want 0", after)
	}
	// 失败清理：当前波次剩余的袭击者必须从 s.mobs 移除，避免失败后继续
	// 攻击/残留在世界中。
	raid, ok := raidTestRaid(t, instance)
	if ok {
		t.Fatalf("袭击失败后 raid 状态仍存在: %+v", raid)
	}
	instance.entityMu.Lock()
	remaining := 0
	for id := range startedRaid.MobIDs {
		if m := instance.mobs[id]; m != nil && !m.Dead {
			remaining++
		}
	}
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("袭击失败后仍有 %d 名袭击者存活", remaining)
	}
}

// f22AIDragonCloudPlayer 构造一名已加入的测试玩家。
func f22AIDragonCloudPlayer(instance *Server, dim world.Dimension, x, y, z float64) (*session, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	player := &session{writer: buf, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: dim, x: x, y: y, z: z})
	return player, buf
}

// f22AIReadPackets 读取缓冲区中的全部压缩帧。
func f22AIReadPackets(t *testing.T, buf *bytes.Buffer) [][]byte {
	t.Helper()
	var packets [][]byte
	for buf.Len() > 0 {
		packet, err := protocol.ReadPacketWithCompression(buf, compressionThreshold)
		if err != nil {
			t.Fatalf("读取广播数据包: %v", err)
		}
		packets = append(packets, packet)
	}
	return packets
}

// f22AIContainsPacket 报告 packets 中是否有与 want 完全一致的数据包。
func f22AIContainsPacket(packets [][]byte, want []byte) bool {
	for _, packet := range packets {
		if bytes.Equal(packet, want) {
			return true
		}
	}
	return false
}

// TestF22AIDragonBreathCloudClientEntityAndExpiry 验证龙息云以独立
// minecraft:area_effect_cloud 实体加入实体跟踪（Add Entity + 半径/DRAGON_BREATH
// 粒子元数据），并在云过期后向已跟踪玩家补发 Remove Entities。
func TestF22AIDragonBreathCloudClientEntityAndExpiry(t *testing.T) {
	instance := newHopperTestServer(t)
	if _, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:area_effect_cloud"); !ok {
		t.Skip("area_effect_cloud entity type missing")
	}
	if _, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:dragon_breath"); !ok {
		t.Skip("dragon_breath particle missing")
	}
	player, buf := f22AIDragonCloudPlayer(instance, world.DimensionEnd, 0, 70, 0)
	cloud := &dragonBreathCloud{
		ID: 77, UUID: [16]byte{77}, dim: world.DimensionEnd,
		x: 0, y: 70, z: 0, radius: dragonBreathCloudRadius,
		remaining: dragonBreathCloudDuration, ownerID: 9,
	}
	instance.entityMu.Lock()
	instance.dragon = &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd,
		X: 0, Y: 70, Z: 0, Health: dragonMaxHealth,
		BreathClouds: []*dragonBreathCloud{cloud},
	}
	instance.entityMu.Unlock()

	instance.tickEntityTracking([]*session{player})
	packets := f22AIReadPackets(t, buf)
	for _, want := range dragonBreathCloudAddPackets(cloud) {
		if !f22AIContainsPacket(packets, want) {
			t.Fatalf("客户端没有收到龙息云实体包（读到 %d 个包）", len(packets))
		}
	}

	// 把云推进到过期：tickDragonBreath 会从龙状态里移除它，实体跟踪下一帧
	// 发现活跃集合缺少该 ID 后补发 Remove Entities。
	instance.entityMu.Lock()
	cloud.remaining = 1
	instance.entityMu.Unlock()
	instance.tickDragonBreath(nil)
	instance.entityMu.Lock()
	remainingClouds := len(instance.dragon.BreathClouds)
	instance.entityMu.Unlock()
	if remainingClouds != 0 {
		t.Fatalf("过期后仍保留 %d 片龙息云, want 0", remainingClouds)
	}

	buf.Reset()
	instance.tickEntityTracking([]*session{player})
	removePackets := f22AIReadPackets(t, buf)
	wantRemove := protocol.EncodeRemoveEntities([]int32{cloud.ID})
	if !f22AIContainsPacket(removePackets, wantRemove) {
		t.Fatalf("龙息云过期后没有补发 Remove Entities（读到 %d 个包）", len(removePackets))
	}
}
