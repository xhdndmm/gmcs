//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件覆盖 f20 批次的末影龙/末地残差：
//   - 栖息 Y 与出口传送门/龙蛋高度按实际末地地形计算，而不是固定 70/64；
//   - 水晶治疗光束目标取龙的眼睛高度；
//   - 水晶光束按水晶位置广播，并在龙死亡后显式清除。
//
// 原版 EndDragonFight/EnderDragon 的完整路径点 AI 与光束渲染细节未逐行
// 比对 jar；这里只固定项目内可观察、可测试的行为，近似值均带中文说明。

// f20DragonEndWorld 返回测试服务器的末地世界并注册关闭。
func f20DragonEndWorld(t *testing.T, instance *Server) *world.World {
	t.Helper()
	end := instance.worldFor(world.DimensionEnd)
	if end == nil {
		t.Fatal("末地世界不可用")
	}
	t.Cleanup(func() { _ = end.Close() })
	return end
}

// f20DragonJoinedPlayer 构造一个已加入、位于指定维度的测试玩家。
func f20DragonJoinedPlayer(instance *Server, dim world.Dimension, x, y, z float64) (*session, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	player := &session{writer: buf, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: dim, x: x, y: y, z: z})
	return player, buf
}

// f20DragonReadPackets 读取缓冲区中的全部压缩帧并返回原始数据包。
func f20DragonReadPackets(t *testing.T, buf *bytes.Buffer) [][]byte {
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

// TestF20DragonPerchYFollowsTerrain 验证栖息 Y 不再固定 70：优先使用
// 已存在的出口传送门方块高度，否则使用中心列地形表面上方一格，再加固定
// 悬停偏移；无世界数据时回退旧近似值。同时验证 tickDragon 的栖息分支
// 读取 dragonEntity.PerchY。
func TestF20DragonPerchYFollowsTerrain(t *testing.T) {
	instance := newHopperTestServer(t)
	end := f20DragonEndWorld(t, instance)

	// 把末地中心列最高固体方块抬到 y=90：地形上方一格是 91，栖息 Y=97。
	if !end.SetBlock(0, 90, 0, world.StoneBlock) {
		t.Fatal("抬高末地中心地形失败")
	}
	if got := dragonPerchY(end); got != 97 {
		t.Fatalf("地形栖息 Y = %v, want 97（地形顶 90 + 传送门层 1 + 悬停 6）", got)
	}

	// 已存在的出口传送门优先于地形表面，保证重复调用/重启后的判定位姿稳定。
	portal, ok := registry.BlockStateIDs["minecraft:end_portal"]
	if !ok {
		t.Fatal("缺少 minecraft:end_portal 方块状态")
	}
	if !end.SetBlock(0, 95, 0, portal) {
		t.Fatal("放置出口传送门失败")
	}
	if got := dragonPerchY(end); got != 101 {
		t.Fatalf("已有传送门栖息 Y = %v, want 101（传送门 95 + 悬停 6）", got)
	}

	if got := dragonPerchY(nil); got != dragonPerchYFallback {
		t.Fatalf("无世界数据栖息 Y = %v, want %v", got, dragonPerchYFallback)
	}

	// LANDING 阶段飞行目标是传送门中心 (0.5, PerchY, 0.5)，必须读取 PerchY。
	light := &Server{dragonTypeID: 1}
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, Health: dragonMaxHealth, Phase: dragonPhaseLanding,
		PerchY: 97, X: 0.5, Y: 97, Z: 0.5,
	}
	light.dragon = dragon
	player, _ := f20DragonJoinedPlayer(light, world.DimensionEnd, 0, 70, 0)
	light.tickDragon([]*session{player})
	light.entityMu.Lock()
	targetY := dragon.PhaseTarget.Y
	phase := dragon.Phase
	light.entityMu.Unlock()
	if targetY != 97 {
		t.Fatalf("LANDING 传送门目标 Y = %v, want PerchY 97", targetY)
	}
	if phase != dragonPhaseSittingScanning {
		t.Fatalf("LANDING 到达后阶段 = %s, want SITTING_SCANNING", phase)
	}
	// 手工构造且未设置 PerchY 的旧实体仍回退旧近似值，避免落到世界底部。
	if got := dragonPerchAltitude(&dragonEntity{}); got != dragonPerchYFallback {
		t.Fatalf("未设置 PerchY 的实体栖息 Y = %v, want %v", got, dragonPerchYFallback)
	}
}

// TestF20DragonEndPortalAndEggFollowTerrain 验证龙死亡后生成的出口传送门与
// 龙蛋高度来自中心列实际地形，而不是硬编码 64。
func TestF20DragonEndPortalAndEggFollowTerrain(t *testing.T) {
	instance := newHopperTestServer(t)
	end := f20DragonEndWorld(t, instance)
	if !end.SetBlock(0, 90, 0, world.StoneBlock) {
		t.Fatal("抬高末地中心地形失败")
	}
	if portalY, ok := endExitPortalY(end); !ok || portalY != 91 {
		t.Fatalf("出口传送门 Y = %d, ok=%v, want 91/true", portalY, ok)
	}

	instance.spawnEndExitPortalAndGateways()
	portal, ok := registry.BlockStateIDs["minecraft:end_portal"]
	if !ok {
		t.Fatal("缺少 minecraft:end_portal 方块状态")
	}
	egg, ok := registry.BlockStateIDs["minecraft:dragon_egg"]
	if !ok {
		t.Fatal("缺少 minecraft:dragon_egg 方块状态")
	}
	if got := end.BlockAt(0, 91, 0); got != portal {
		t.Fatalf("出口传送门方块 = %d, want %d（y=91）", got, portal)
	}
	if got := end.BlockAt(0, 92, 0); got != egg {
		t.Fatalf("龙蛋方块 = %d, want %d（y=92）", got, egg)
	}
	if got := end.BlockAt(0, 64, 0); got == portal {
		t.Fatal("出口传送门仍被放在硬编码 y=64")
	}
	if _, ok := endExitPortalY(nil); ok {
		t.Fatal("无世界数据时 endExitPortalY 不应返回位置")
	}
}

// TestF20DragonCrystalBeamTargetUsesEyeHeight 验证水晶光束目标是龙的眼睛
// 高度而不是脚底方块；这样客户端从水晶绘制的光束指向龙身而不是地下。
func TestF20DragonCrystalBeamTargetUsesEyeHeight(t *testing.T) {
	target := dragonBeamTarget(12.9, 70.2, -3.2)
	want := [3]int{12, 77, -4}
	if target != want {
		t.Fatalf("光束目标 = %v, want %v（眼睛高度 %v）", target, want, dragonEyeHeight)
	}
	if target[1] == 70 {
		t.Fatal("光束目标仍是脚底方块 y=70")
	}
}

// TestF20DragonCrystalBeamBroadcastNearCrystal 验证光束元数据按水晶位置
// 广播：玩家只跟踪水晶、不在龙附近时也能收到 BeamTarget。旧实现只按龙
// 位置广播（半径 64），这类玩家会一直看不到治疗光束。
func TestF20DragonCrystalBeamBroadcastNearCrystal(t *testing.T) {
	instance := &Server{dragonTypeID: 1}
	crystal := &endCrystal{ID: 11, Dim: world.DimensionEnd, X: 0, Y: 76, Z: 32}
	far := &endCrystal{ID: 12, Dim: world.DimensionEnd, X: 0, Y: 76, Z: 70}
	instance.dragonCrystals = []*endCrystal{crystal, far}
	instance.dragon = &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0,
		Health: dragonMaxHealth, PerchY: 70, Phase: dragonPhaseSittingScanning, BeamTicks: 4,
	}
	// 玩家距龙 80 格（超出 64 格广播半径），距水晶 48 格（仍在实体跟踪范围）。
	player, buf := f20DragonJoinedPlayer(instance, world.DimensionEnd, 0, 70, 80)
	instance.tickDragon([]*session{player})

	target := [3]int{0, 76, 0}
	want := protocol.EncodeEntityMetadataOptionalBlockPos(
		crystal.ID, protocol.EntityMetadataEndCrystalBeamTargetIndex, &target)
	packets := f20DragonReadPackets(t, buf)
	foundNear := false
	farWant := protocol.EncodeEntityMetadataOptionalBlockPos(
		far.ID, protocol.EntityMetadataEndCrystalBeamTargetIndex, &target)
	for _, packet := range packets {
		if bytes.Equal(packet, farWant) {
			t.Fatal("范围外水晶不应收到治疗光束目标")
		}
		if bytes.Equal(packet, want) {
			foundNear = true
		}
	}
	if !foundNear {
		t.Fatalf("水晶附近玩家未收到光束目标（读到 %d 个数据包）", len(packets))
	}
}

// TestF20DragonCrystalBeamsClearedOnDeath 验证龙死亡时向水晶附近玩家下发
// 空 BeamTarget，避免客户端继续向死亡位置绘制治疗光束。
func TestF20DragonCrystalBeamsClearedOnDeath(t *testing.T) {
	instance := &Server{dragonTypeID: 1}
	crystals := []*endCrystal{
		{ID: 11, Dim: world.DimensionEnd, X: 0, Y: 76, Z: 0},
		{ID: 12, Dim: world.DimensionEnd, X: 10, Y: 76, Z: 0},
	}
	instance.dragonCrystals = crystals
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0,
		Health: 10, PerchY: 70,
	}
	instance.dragon = dragon
	player, buf := f20DragonJoinedPlayer(instance, world.DimensionEnd, 0, 70, 0)
	players := []*session{player}
	instance.playersSnap.Store(&players)

	instance.damageDragon(player, dragon, dragonMaxHealth)
	instance.entityMu.Lock()
	dead := dragon.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("龙未被击败")
	}

	packets := f20DragonReadPackets(t, buf)
	for _, crystal := range crystals {
		want := protocol.EncodeEntityMetadataOptionalBlockPos(
			crystal.ID, protocol.EntityMetadataEndCrystalBeamTargetIndex, nil)
		found := false
		for _, packet := range packets {
			if bytes.Equal(packet, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("龙死亡后未清除水晶 %d 的光束", crystal.ID)
		}
	}
}
