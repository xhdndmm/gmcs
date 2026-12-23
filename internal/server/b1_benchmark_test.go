//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// BenchmarkDragonPathfinding 衡量末影龙 24 节点 A* 寻路（含 BinaryHeap
// 与 float32 代价计算）的单次成本。
func BenchmarkDragonPathfinding(b *testing.B) {
	dragon := &dragonEntity{Dim: world.DimensionEnd, X: 0, Y: 80, Z: 0}
	dragon.ensureDragonNodes(nil)
	if len(dragon.Nodes) == 0 {
		b.Fatal("龙节点未初始化")
	}
	to := len(dragon.Nodes) - 1
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		state := dragon.findDragonPathPoints(0, to, nil, 1)
		if !state.Valid && len(state.Points) == 0 {
			b.Fatal("寻路未返回节点")
		}
	}
}

// BenchmarkDragonPartsUpdate 衡量末影龙多部位（头/颈/身体/双翼/三尾段）
// 世界坐标与历史轨迹更新成本。
func BenchmarkDragonPartsUpdate(b *testing.B) {
	instance := &Server{}
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, X: 0, Y: 80, Z: 0, Yaw: 45,
		FlightHistoryInit: true,
	}
	for i := range dragon.FlightHistoryX {
		dragon.FlightHistoryX[i] = float64(i)
		dragon.FlightHistoryZ[i] = float64(i)
	}
	dragon.FlightHistoryPosInit = true
	players := []*session{}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		actions := dragonTickActions{}
		instance.updateDragonPartsLocked(dragon, players, &actions)
	}
}

// BenchmarkGossipPropagation 衡量单个村民从另一个满 gossip 容器传输最多
// 10 条 gossip 的成本（包含条目展开与加权随机选择）。
func BenchmarkGossipPropagation(b *testing.B) {
	source := gossipContainer{}
	for i := 0; i < 8; i++ {
		key := "u:" + string(rune('a'+i))
		source.add(key, gossipMajorNegative, 25)
		source.add(key, gossipMinorPositive, 25)
		source.add(key, gossipTrading, 10)
	}
	var seed uint64 = 12345
	random := func() uint64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return seed >> 16
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var target gossipContainer
		target.transferFrom(&source, random, gossipTransferMaxCount)
	}
}

// BenchmarkMovementValidation 衡量真实会话 handleMove 的移动包校验路径：
// 限流桶、速度/加速、碰撞高度、方块穿透检查与区块更新判定。
func BenchmarkMovementValidation(b *testing.B) {
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	gameWorld := instance.worldFor(world.DimensionOverworld)
	defer gameWorld.Close()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	player := &session{
		server: instance, entityID: instance.entityIDs.Add(1),
		health: maxPlayerHealth, food: maxPlayerFood, writer: io.Discard,
	}
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)
	player.markJoined()
	now := time.Unix(1000, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		now = now.Add(20 * time.Millisecond)
		player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)
		player.handleMove(spawnX+0.2, spawnY, spawnZ, 0, 0, false, now)
	}
}
