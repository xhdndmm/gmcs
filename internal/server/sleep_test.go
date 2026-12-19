//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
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
