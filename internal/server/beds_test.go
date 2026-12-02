//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestBedSetsRespawnPointAndRestores 验证右键床设置重生点、记录随
// players.json 数据结构往返，以及重生时使用床坐标。
func TestBedSetsRespawnPointAndRestores(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Sleeper")
	player := findSession(t, instance, "Sleeper")
	w := instance.testWorld()

	x, groundY, z := findDigTarget(t, instance)
	table := registry.PlacementBeds["minecraft:white_bed"]
	foot := table[0][bedPartFoot] // facing=north
	head := table[0][bedPartHead]
	headZ := z + stairsFacingOffsets[0][2]
	if !w.SetBlock(x, groundY+1, z, foot) || !w.SetBlock(x, groundY+1, headZ, head) {
		t.Fatal("failed to place bed")
	}

	sendUseItemOn(t, conn, x, groundY+1, z, 1)
	expectSystemChat(t, conn, "已设置重生点。")
	bed, ok := player.bedSpawnSnapshot()
	if !ok {
		t.Fatal("bed spawn point not set")
	}
	if bed.Dim != world.DimensionOverworld || math.Abs(bed.X-(float64(x)+0.5)) > 1e-9 ||
		math.Abs(bed.Z-(float64(z)+0.5)) > 1e-9 || math.Abs(bed.Y-float64(groundY+2)) > 1e-9 {
		t.Fatalf("bed spawn = %+v, want (%d.5,%d,%d.5)", bed, x, groundY+2, z)
	}

	record := playerRecordFromSession(player)
	if record.Spawn == nil || record.Spawn.Dimension != "minecraft:overworld" {
		t.Fatalf("persisted spawn = %+v, want overworld", record.Spawn)
	}
	var restored session
	restored.applyPlayerRecord(record)
	restoredBed, ok := restored.bedSpawnSnapshot()
	if !ok || restoredBed != bed {
		t.Fatalf("restored spawn = %+v (ok=%v), want %+v", restoredBed, ok, bed)
	}

	// 死亡后重生应回到床，而不是世界出生点。
	if !instance.damagePlayer(player, maxPlayerHealth, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("lethal damage should apply")
	}
	respawn := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientCommand)
	respawn = protocol.AppendVarInt(respawn, 0)
	if err := protocol.WritePacketWithCompression(conn, respawn, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDRespawn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDGameEvent)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetCenterChunk)
	expectPlayPacket(t, conn, protocol.PlayPacketIDChunkData)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)
	rx, ry, rz, _, _ := player.playerPosition()
	if math.Abs(rx-bed.X) > 1e-9 || math.Abs(ry-bed.Y) > 1e-9 || math.Abs(rz-bed.Z) > 1e-9 {
		t.Fatalf("respawn position = (%v,%v,%v), want (%v,%v,%v)", rx, ry, rz, bed.X, bed.Y, bed.Z)
	}
}

// TestBrokenBedFallsBackToWorldSpawn 验证床被破坏后重生点失效并回退。
func TestBrokenBedFallsBackToWorldSpawn(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BrokenBed")
	player := findSession(t, instance, "BrokenBed")
	w := instance.testWorld()
	x, groundY, z := findDigTarget(t, instance)
	table := registry.PlacementBeds["minecraft:white_bed"]
	foot, head := table[0][bedPartFoot], table[0][bedPartHead]
	headZ := z + stairsFacingOffsets[0][2]
	if !w.SetBlock(x, groundY+1, z, foot) || !w.SetBlock(x, groundY+1, headZ, head) {
		t.Fatal("failed to place bed")
	}
	player.setBedSpawn(bedSpawnPoint{Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(groundY + 2), Z: float64(z) + 0.5})
	if !instance.validBedSpawn(mustBedSpawn(t, player)) {
		t.Fatal("fresh bed should be valid")
	}
	w.SetBlock(x, groundY+1, z, world.AirBlock)
	if instance.validBedSpawn(mustBedSpawn(t, player)) {
		t.Fatal("broken bed should invalidate spawn")
	}
}

func mustBedSpawn(t *testing.T, player *session) bedSpawnPoint {
	t.Helper()
	bed, ok := player.bedSpawnSnapshot()
	if !ok {
		t.Fatal("bed spawn missing")
	}
	return bed
}
