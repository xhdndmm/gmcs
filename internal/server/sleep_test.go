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

// TestBedOccupiedSyncOnSleepAndWake 验证入睡时床的两格 occupied=true，
// 离开床后恢复 false。
func TestBedOccupiedSyncOnSleepAndWake(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	x, groundY, z := farmTestSpot(t, instance)
	y := groundY + 1
	table := registry.PlacementBeds["minecraft:red_bed"]
	foot := table[0][bedPartFoot]
	head := table[0][bedPartHead]
	headX, headZ := x+stairsFacingOffsets[0][0], z+stairsFacingOffsets[0][2]
	if !w.SetBlock(x, y, z, foot) || !w.SetBlock(headX, y, headZ, head) {
		t.Fatal("放置床失败")
	}
	instance.worldAge.Store(worldNightStart)
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "BedOccupied"}
	use := protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}
	if !instance.tryUseBed(player, w, world.DimensionOverworld, use, foot) {
		t.Fatal("入睡失败")
	}
	if !player.isSleeping() {
		t.Fatal("玩家未进入睡眠状态")
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatSleepInBed); got != 1 {
		t.Fatalf("sleep_in_bed = %d, want 1", got)
	}
	if got := w.BlockAt(x, y, z); got != foot-2 {
		t.Fatalf("脚格 occupied 状态 = %d，want %d", got, foot-2)
	}
	if got := w.BlockAt(headX, y, headZ); got != head-2 {
		t.Fatalf("头格 occupied 状态 = %d，want %d", got, head-2)
	}
	player.wakeUp()
	if player.isSleeping() {
		t.Fatal("离开床后仍处于睡眠状态")
	}
	if got := w.BlockAt(x, y, z); got != foot {
		t.Fatalf("唤醒后脚格 = %d，want %d", got, foot)
	}
	if got := w.BlockAt(headX, y, headZ); got != head {
		t.Fatalf("唤醒后头格 = %d，want %d", got, head)
	}
}

// TestPlayerPoseMetadataPacket 验证睡觉/起床姿态使用 Entity Pose 索引 6。
func TestPlayerPoseMetadataPacket(t *testing.T) {
	packet := playerPoseMetadata(42, playerPoseSleeping)
	if index := packetField(t, packet, 3); index != protocol.EntityMetadataPoseIndex {
		t.Fatalf("Pose 元数据索引 = %d，want %d", index, protocol.EntityMetadataPoseIndex)
	}
	if kind := packetField(t, packet, 4); kind != protocol.EntityMetadataPoseType {
		t.Fatalf("Pose 元数据类型 = %d，want %d（POSE）", kind, protocol.EntityMetadataPoseType)
	}
	if value := packetField(t, packet, 5); value != playerPoseSleeping {
		t.Fatalf("Pose 值 = %d，want %d", value, playerPoseSleeping)
	}
}

// TestBedSleepSkipsNight 验证夜间入睡后在所有玩家入睡满 100 tick 时跳到清晨。
func TestBedSleepSkipsNight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SleeperNight")
	defer instance.testWorld().Close()
	player := findSession(t, instance, "SleeperNight")
	instance.worldAge.Store(worldNightStart)
	player.setSleeping(true)
	players := instance.playerSnapshot()
	for i := 0; i < sleepNightTicks; i++ {
		instance.tickSleep(players)
	}
	if instance.isNight() {
		t.Fatal("night should be skipped after sleeping")
	}
	if player.isSleeping() {
		t.Fatal("player should wake after night skip")
	}
}

// TestFireworkBurstVanillaDamageLOSAndKnockback 验证烟花爆炸伤害遵循原版
// (5 + 2*stars)*(1 - d/5) 公式、受实体方块视线遮挡，并对生物施加爆炸击退。
func TestFireworkBurstVanillaDamageLOSAndKnockback(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	x, groundY, z := farmTestSpot(t, instance)
	y := float64(groundY + 1)
	// 清空测试区确保无遮挡
	for dx := -4; dx <= 4; dx++ {
		for dy := 0; dy <= 3; dy++ {
			for dz := -4; dz <= 4; dz++ {
				w.SetBlock(x+dx, groundY+1+dy, z+dz, 0)
			}
		}
	}
	// 1) 3 颗烟花之星在 2.5 格处命中无遮挡僵尸：base = 5 + 2*3 = 11，scale = 0.5 -> 5.5 伤害并带击退。
	target := instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+2.5, y, float64(z))
	if target == nil {
		t.Fatal("生成僵尸失败")
	}
	halfH := float64(mobBodyHeight(mobZombie)) * 0.5
	beforeHP := target.Health
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: float64(x), y: y + halfH, z: float64(z), explosions: 3,
	}, nil)
	gotDamage := beforeHP - target.Health
	if math.Abs(float64(gotDamage-5.5)) > 0.05 {
		t.Fatalf("3-star firework damage at 2.5 blocks = %.3f, want 5.5", gotDamage)
	}
	if target.X <= float64(x)+2.5 {
		t.Fatalf("expected positive X knockback on mob, got X=%.3f (start=%.3f)", target.X, float64(x)+2.5)
	}
	// 2) 中间放置一整面石头墙遮挡视线：应 0 伤害。
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少 stone 状态")
	}
	for dy := 0; dy <= 2; dy++ {
		w.SetBlock(x+1, groundY+1+dy, z, stone)
	}
	hpBeforeBlocked := target.Health
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: float64(x), y: y + halfH, z: float64(z), explosions: 3,
	}, nil)
	if target.Health != hpBeforeBlocked {
		t.Fatalf("solid wall should block firework LOS: hp %.2f -> %.2f", hpBeforeBlocked, target.Health)
	}
}

// TestBedSleepPoseFacingAndDynamicTracking64To80 验证床躺姿/朝向服务端建模、
// DATA_SLEEPING_POS_ID（索引 14）元数据以及骑乘挽具快乐恶魂与玩家在 64/80 格
// 追踪边界的动态元数据同步与移除。
func TestBedSleepPoseFacingAndDynamicTracking64To80(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	x, groundY, z := farmTestSpot(t, instance)
	y := groundY + 1
	// 放置朝南（facing=1）的红床
	table := registry.PlacementBeds["minecraft:red_bed"]
	foot := table[1][bedPartFoot]
	head := table[1][bedPartHead]
	headX, headZ := x+stairsFacingOffsets[1][0], z+stairsFacingOffsets[1][2]
	if !w.SetBlock(x, y, z, foot) || !w.SetBlock(headX, y, headZ, head) {
		t.Fatal("放置床失败")
	}
	instance.worldAge.Store(worldNightStart)

	var sleeperBuf, observerBuf bytes.Buffer
	sleeper := &session{server: instance, writer: &sleeperBuf, name: "BedPoseSleeper", entityID: 101, uuid: [16]byte{1}}
	sleeper.joined.Store(true)
	sleeper.setDimension(world.DimensionOverworld)
	observer := &session{server: instance, writer: &observerBuf, name: "BedObserver", entityID: 102, uuid: [16]byte{2}}
	observer.joined.Store(true)
	observer.setDimension(world.DimensionOverworld)
	observer.setPlayerPosition(float64(x)+100, float64(y), float64(z), 0, 0)
	instance.mu.Lock()
	instance.players[sleeper.uuid] = sleeper
	instance.players[observer.uuid] = observer
	instance.mu.Unlock()

	if !instance.tryUseBed(sleeper, w, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}, foot) {
		t.Fatal("入睡失败")
	}
	sx, sy, sz, syaw, _ := sleeper.playerPosition()
	if sx != float64(headX)+0.5 || math.Abs(sy-(float64(y)+0.6875)) > 1e-6 || sz != float64(headZ)+0.5 {
		t.Fatalf("sleeping pos = (%.2f,%.4f,%.2f), want (%.2f,%.4f,%.2f)",
			sx, sy, sz, float64(headX)+0.5, float64(y)+0.6875, float64(headZ)+0.5)
	}
	if syaw != 180 {
		t.Fatalf("south-facing bed sleep yaw = %.1f, want 180", syaw)
	}
	if pkt := playerSleepingPosPacket(sleeper); pkt == nil {
		t.Fatal("expected non-nil DATA_SLEEPING_POS_ID packet while sleeping")
	}

	// 生成装备挽具且有乘客的快乐恶魂，置于床附近
	ghast := instance.addMob(world.DimensionOverworld, mobHappyGhast, float64(x)+2, float64(y)+2, float64(z))
	if ghast == nil {
		t.Fatal("生成快乐恶魂失败")
	}
	harnessID, err := registry.ItemID("minecraft:blue_harness")
	if err != nil {
		t.Fatalf("缺少 blue_harness 物品 ID: %v", err)
	}
	instance.entityMu.Lock()
	ghast.Equipment[protocol.EquipmentBody] = item.Stack{ItemID: harnessID, Count: 1}
	ghast.Passenger = sleeper
	instance.entityMu.Unlock()

	// 观察者在 100 格处：超出 64 格，不追踪
	instance.tickEntityTracking(instance.playerSnapshot())
	if instance.ensureTrackerLocked(observer).ids.has(ghast.ID) || instance.ensureTrackerLocked(observer).ids.has(sleeper.entityID) {
		t.Fatal("100 格外不应开始追踪坐骑或玩家")
	}

	// 观察者走近到 60 格（<= 64）：应开始追踪并收到 AddEntity + 挽具 SetEquipment + SetPassengers + 玩家动态元数据
	observerBuf.Reset()
	observer.setPlayerPosition(float64(x)+60, float64(y), float64(z), 0, 0)
	instance.tickEntityTracking(instance.playerSnapshot())
	if !instance.ensureTrackerLocked(observer).ids.has(ghast.ID) || !instance.ensureTrackerLocked(observer).ids.has(sleeper.entityID) {
		t.Fatal("60 格内应同时追踪挽具快乐恶魂与睡眠玩家")
	}
	metaPackets := mobMetadataPackets(ghast)
	var hasEquipment, hasPassengers bool
	for _, pkt := range metaPackets {
		id, err := protocol.ReadVarInt(bytes.NewReader(pkt))
		if err != nil {
			continue
		}
		if id == int32(protocol.PlayPacketIDSetEquipment) {
			hasEquipment = true
		}
		if id == int32(protocol.PlayPacketIDSetPassengers) {
			hasPassengers = true
		}
	}
	if !hasEquipment || !hasPassengers {
		t.Fatalf("mobMetadataPackets for harnessed mounted ghast: hasEquipment=%v hasPassengers=%v", hasEquipment, hasPassengers)
	}

	// 观察者退到 75 格（64 < d <= 80 滞回区间）：保持追踪不移除
	observer.setPlayerPosition(float64(x)+75, float64(y), float64(z), 0, 0)
	instance.tickEntityTracking(instance.playerSnapshot())
	if !instance.ensureTrackerLocked(observer).ids.has(ghast.ID) || !instance.ensureTrackerLocked(observer).ids.has(sleeper.entityID) {
		t.Fatal("75 格处于 64..80 滞回区间内，不应移除实体")
	}

	// 观察者退到 85 格（> 80）：触发 RemoveEntities 并移出跟踪集
	observer.setPlayerPosition(float64(x)+85, float64(y), float64(z), 0, 0)
	instance.tickEntityTracking(instance.playerSnapshot())
	if instance.ensureTrackerLocked(observer).ids.has(ghast.ID) || instance.ensureTrackerLocked(observer).ids.has(sleeper.entityID) {
		t.Fatal("85 格超出 80 格移除阈值，应移出跟踪集")
	}

	sleeper.wakeUp()
	if pkt := playerSleepingPosPacket(sleeper); pkt != nil {
		t.Fatal("起床后 DATA_SLEEPING_POS_ID 应清除")
	}
}
