//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// [#0000]
package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestDragonPartsIndependentBoxesAndTouchDamage(t *testing.T) {
	instance := &Server{dragonTypeID: 1}
	instance.rules.mobGriefing.Store(true)
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0, Health: dragonMaxHealth, PerchY: 70,
		Phase: dragonPhaseHoldingPattern,
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon
	dragon.recordFlightHistory(70)
	dragon.recordFlightHistory(70)
	var actions dragonTickActions
	instance.entityMu.Lock()
	instance.updateDragonPartsLocked(dragon, nil, &actions)
	instance.entityMu.Unlock()
	if dragon.Parts.Head.Y == 0 || dragon.Parts.Neck.Y == 0 || dragon.Parts.Body.Y == 0 ||
		dragon.Parts.WingL.Y == 0 || dragon.Parts.WingR.Y == 0 || dragon.Parts.Tail1.Y == 0 || dragon.Parts.Tail2.Y == 0 {
		t.Fatalf("部位坐标未初始化: %+v", dragon.Parts)
	}
	// 头/颈在前方、双翼左右展开、尾巴在后方。
	if dragon.Parts.Head.Z >= dragon.Parts.Body.Z || dragon.Parts.Tail1.Z <= dragon.Parts.Body.Z {
		t.Fatalf("头/尾方向异常: head=%+v body=%+v tail=%+v", dragon.Parts.Head, dragon.Parts.Body, dragon.Parts.Tail1)
	}
	if math.Abs(dragon.Parts.WingL.X-dragon.Parts.WingR.X) < 1 {
		t.Fatalf("双翼未左右分开: L=%+v R=%+v", dragon.Parts.WingL, dragon.Parts.WingR)
	}
	// 玩家站在尾部外侧，身体中心距 >3 仍可命中独立尾部碰撞盒。
	tailPlayer := &session{writer: &discardWriter{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	tailPlayer.joined.Store(true)
	tailPlayer.pose.Store(&playerPose{dim: world.DimensionEnd, x: dragon.Parts.Tail2.X, y: 70, z: dragon.Parts.Tail2.Z})
	if !dragonPartHitByPlayer(tailPlayer, dragon) {
		t.Fatal("尾部独立碰撞盒未被攻击命中检测")
	}

	// 双翼/头颈 touch 伤害：翼 5 点并击退，头 10 点。
	wingPlayer := &session{writer: &discardWriter{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	wingPlayer.joined.Store(true)
	wingBox := dragonMakeBox(dragon.Parts.WingL, 4, 2).grown(4, 2, 2)
	wingPlayer.pose.Store(&playerPose{dim: world.DimensionEnd, x: wingBox.MinX + 0.5, y: 70, z: wingBox.MinZ + 0.5})
	headPlayer := &session{writer: &discardWriter{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	headPlayer.joined.Store(true)
	headBox := dragonMakeBox(dragon.Parts.Head, 1, 1).grown(1, 1, 0)
	headPlayer.pose.Store(&playerPose{dim: world.DimensionEnd, x: headBox.MinX + 0.2, y: 70, z: headBox.MinZ + 0.2})
	instance.entityMu.Lock()
	instance.dragonTouchLocked(dragon, []*session{wingPlayer, headPlayer}, &actions)
	instance.entityMu.Unlock()
	for _, hit := range actions.touchHits {
		pos := hit.source
		instance.damagePlayer(hit.player, hit.damage, "dragon", hit.sourceID, instance.mobAttackDamageTypeID, &pos)
	}
	if health, _, _ := wingPlayer.healthStatus(); math.Abs(float64(health-(maxPlayerHealth-5))) > 1e-6 {
		t.Fatalf("翼碰撞伤害后生命 = %v, want %v", health, maxPlayerHealth-5)
	}
	if health, _, _ := headPlayer.healthStatus(); math.Abs(float64(health-(maxPlayerHealth-10))) > 1e-6 {
		t.Fatalf("头碰撞伤害后生命 = %v, want %v", health, maxPlayerHealth-10)
	}
}

func TestDragonCheckWallsBreaksDestructibleAndRespectsImmuneAndRule(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	end := instance.worldFor(world.DimensionEnd)
	t.Cleanup(func() { _ = end.Close(); _ = instance.testWorld().Close() })
	if _, err := end.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0, Health: dragonMaxHealth, PerchY: 70,
		Phase: dragonPhaseSittingScanning,
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon
	// 固定部位坐标以检查 checkWalls 范围。
	dragon.Parts = dragonPartsState{
		Head:  dragonVec3{X: 0, Y: 70, Z: -6},
		Neck:  dragonVec3{X: 0, Y: 70, Z: -4},
		Body:  dragonVec3{X: 0, Y: 70, Z: 0},
		WingL: dragonVec3{X: 4.5, Y: 72, Z: 0},
		WingR: dragonVec3{X: -4.5, Y: 72, Z: 0},
	}
	// 身体范围内的普通石头应被破坏；dragon_immune 的基岩保留并使龙 blocked。
	end.SetBlock(0, 70, 0, world.StoneBlock)
	end.SetBlock(1, 71, 0, registry.BlockStateIDs["minecraft:bedrock"])
	var actions dragonTickActions
	instance.entityMu.Lock()
	instance.dragonCheckWallsLocked(dragon, &actions)
	instance.entityMu.Unlock()
	if got := end.BlockAt(0, 70, 0); got != world.AirBlock {
		t.Fatalf("龙未破坏可破坏方块: %d", got)
	}
	if got := end.BlockAt(1, 71, 0); got != registry.BlockStateIDs["minecraft:bedrock"] {
		t.Fatalf("龙破坏了 dragon_immune 方块: %d", got)
	}
	if !dragon.Blocked {
		t.Fatal("撞到 dragon_immune 方块后 Blocked 应为 true")
	}
	if len(actions.blockBreaks) == 0 {
		t.Fatal("破坏方块未记录 blockBreaks 动作")
	}
	// mobGriefing=false 时不可破坏普通石头并保持 blocked。
	instance.rules.mobGriefing.Store(false)
	end.SetBlock(0, 71, 0, world.StoneBlock)
	dragon.Blocked = false
	instance.entityMu.Lock()
	instance.dragonCheckWallsLocked(dragon, &actions)
	instance.entityMu.Unlock()
	if got := end.BlockAt(0, 71, 0); got != world.StoneBlock {
		t.Fatalf("mobGriefing=false 仍破坏方块: %d", got)
	}
	if !dragon.Blocked {
		t.Fatal("mobGriefing=false 撞墙后 Blocked 应为 true")
	}
}

func TestDragonPhaseMetadataAndHeadRotationSync(t *testing.T) {
	instance := &Server{dragonTypeID: 1}
	instance.rules.mobGriefing.Store(true)
	dragon := &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0,
		Health: dragonMaxHealth, PerchY: 70, Yaw: 90, HeadYaw: 45,
		Phase: dragonPhaseSittingScanning,
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0, y: 70, z: 10})
	instance.tickDragon([]*session{player})
	payload := buf.Bytes()
	wantPhase := protocol.EncodeEntityMetadataVarInt(dragon.ID, protocol.EntityMetadataDragonPhaseIndex, int32(dragonPhaseSittingScanning))
	if !bytes.Contains(payload, wantPhase) {
		t.Fatal("dragon 同步包缺少 DATA_PHASE 元数据")
	}
	wantHead := protocol.EncodeEntityHeadRotation(dragon.ID, dragon.HeadYaw)
	if !bytes.Contains(payload, wantHead) {
		t.Fatalf("dragon 同步包缺少 Rotate Head: headYaw=%v", dragon.HeadYaw)
	}
}

func TestEndDragonFightRespawnResetFlow(t *testing.T) {
	instance := newHopperTestServer(t)
	end := instance.worldFor(world.DimensionEnd)
	if end == nil {
		t.Fatal("末地世界不可用")
	}
	t.Cleanup(func() { _ = end.Close() })
	instance.spawnEndExitPortalAndGateways()
	portalY, ok := endExitPortalY(end)
	if !ok {
		t.Fatal("缺少出口传送门")
	}
	instance.dragon = &dragonEntity{ID: 9, Dim: world.DimensionEnd, Dead: true, Phase: dragonPhaseDeath}
	// 4 颗末地水晶放在出口传送门四周。
	for i := 0; i < 4; i++ {
		angle := float64(i) * math.Pi / 2
		x := math.Round(math.Cos(angle) * 2)
		z := math.Round(math.Sin(angle) * 2)
		instance.dragonCrystals = append(instance.dragonCrystals, &endCrystal{
			ID: int32(20 + i), UUID: [16]byte{byte(20 + i)}, Dim: world.DimensionEnd,
			X: x, Y: float64(portalY + 1), Z: z,
		})
	}
	instance.resetDragonFight()
	instance.entityMu.Lock()
	dragon := instance.dragon
	crystals := len(instance.dragonCrystals)
	instance.entityMu.Unlock()
	if dragon == nil || dragon.Dead || dragon.Health != dragonMaxHealth || dragon.Phase != dragonPhaseHoldingPattern {
		t.Fatalf("重生龙状态异常: %+v", dragon)
	}
	if crystals != dragonCrystalCount {
		t.Fatalf("重生后水晶数 = %d, want %d", crystals, dragonCrystalCount)
	}
	for _, c := range instance.dragonCrystals {
		if c.Dead || c.Dim != world.DimensionEnd {
			t.Fatalf("重生水晶无效: %+v", c)
		}
	}
}
